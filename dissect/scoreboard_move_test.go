package dissect

import "testing"

// movedHealthReader has a removed player (ghost, Operator 0) first, so every later player moves
// down one. The health transitions and the defuser run are recorded before deriveTeamRoles, for
// the players at the old indices 2 (a2, defuser) and 3 (a3, downed), as a packet read before the
// removal would leave them.
func movedHealthReader() *Reader {
	r := &Reader{
		healthState:            map[int]uint32{0: healthStateDowned, 3: healthStateDowned},
		pendingDefuserPlantIdx: -1,
		lastDefuserPlayerIndex: -1,
		Header: Header{Players: []Player{
			{Username: "ghost", TeamIndex: 0},
			{Username: "a1", TeamIndex: 0, Operator: Recruit},
			{Username: "a2", TeamIndex: 0, Operator: Recruit},
			{Username: "a3", TeamIndex: 0, Operator: Recruit},
			{Username: "d1", TeamIndex: 1, Operator: Recruit},
		}},
	}
	r.healthTransitions = []healthTransition{
		tr(0, healthStateDowned, 5), // the removed player
		tr(3, healthStateDowned, 10),
		tr(3, healthStateWounded, 20),
	}
	r.MatchFeedback = []MatchUpdate{
		down("ghost", 5, 0),
		down("a3", 10, 1),
		kill("a2", "d1", 25),
	}
	r.scoreRevives = []scoreRevive{{player: 2, elapsed: 20}}
	r.defuserRun = defuserRun{active: true, plant: true, playerIndex: 2, announced: true, phase: ActionPhase, elapsed: 30}
	return r
}

// A health transition and a defuser run recorded before deriveTeamRoles removes a player who is
// not last must name the same players afterwards.
func TestDeriveTeamRoles_MovesHealthAndDefuserState(t *testing.T) {
	r := movedHealthReader()
	r.deriveTeamRoles()
	if len(r.Header.Players) != 4 {
		t.Fatalf("%d players, want 4", len(r.Header.Players))
	}

	if len(r.healthTransitions) != 3 {
		t.Fatalf("%d health transitions, want all 3 kept", len(r.healthTransitions))
	}
	r.resolveHealthEvents()
	revives := findType(r, Revive)
	if len(revives) != 1 || revives[0].Target != "a3" || revives[0].Username != "a2" {
		t.Errorf("want a2 to revive a3, got %+v", revives)
	}
	for _, d := range findType(r, DBNO) {
		if d.Target == "a3" && d.Username != "" {
			t.Errorf("a3's down was revived, so it has no downer; got %q", d.Username)
		}
	}
	if got := r.healthState; len(got) != 1 || got[2] != healthStateDowned {
		t.Errorf("healthState %v, want only a3 (now index 2) downed", got)
	}

	r.completeDefuserRun()
	plants := findType(r, DefuserPlantComplete)
	if len(plants) != 1 || plants[0].Username != "a2" {
		t.Errorf("want the plant completed by a2, got %+v", plants)
	}
}

func TestDeriveTeamRoles_DefuserRunOfRemovedPlayer(t *testing.T) {
	r := movedHealthReader()
	r.defuserRun.playerIndex = 0
	r.deriveTeamRoles()
	if r.defuserRun.playerIndex != -1 {
		t.Errorf("defuserRun.playerIndex %d, want -1 for a removed player", r.defuserRun.playerIndex)
	}
	r.stopDefuserRun(false) // must not panic or name a shifted player
	if got := findType(r, DefuserPlantStop); len(got) != 0 {
		t.Errorf("no stop expected, got %+v", got)
	}
}
