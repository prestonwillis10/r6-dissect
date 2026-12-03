package dissect

import "testing"

// A mapping call before the first scoreboard link zips; the links that arrive afterwards must
// replace that provisional mapping.
func TestEnsureScoreboardMapping_ZipBeforeFirstLinkIsProvisional(t *testing.T) {
	r := linkReader()
	// the sbIDs were first seen in a different order than the players were read
	r.pendingSBIDs = [][4]byte{sbID(entB), sbID(entA), sbID(entC)}
	r.ensureScoreboardMapping()
	if got := r.scoreboardIDToPlayer[sbID(entB)]; got != 0 {
		t.Fatalf("setup: the zip mapped entB to %d, want 0", got)
	}
	r.link(entA, objA)
	r.link(entB, objB)
	r.link(entC, objC)
	r.ensureScoreboardMapping()
	for ent, want := range map[uint64]int{entA: 0, entB: 1, entC: 2} {
		if got, ok := r.scoreboardIDToPlayer[sbID(ent)]; !ok || got != want {
			t.Errorf("sbID of %#x maps to %d (found %v), want the linked player %d", ent, got, ok, want)
		}
	}
}

// readPlayerOrder holds a player twice: the zip must not map two sbIDs to that player, and the
// reconcile outcome must not depend on map iteration order.
func TestZipScoreboardMapping_RepeatedPlayerMapsOnce(t *testing.T) {
	s1, s2, s3 := [4]byte{1}, [4]byte{2}, [4]byte{3}
	for run := 0; run < 400; run++ {
		r := &Reader{
			scoreboardIDToPlayer:   map[[4]byte]int{},
			scoreboardInitialKills: map[[4]byte]uint32{s1: 0, s2: 1, s3: 0},
			scoreboardFinalKills:   map[int]uint32{0: 1, 1: 1},
			pendingSBIDs:           [][4]byte{s1, s2, s3},
			readPlayerOrder:        []int{0, 0, 1},
		}
		r.Header.Players = []Player{{Username: "A"}, {Username: "B"}, {Username: "E", TeamIndex: 1}}
		r.MatchFeedback = []MatchUpdate{{Type: Kill, Username: "A", Target: "E"}}
		r.reconcileKillsFromScoreboard()

		seen := map[int]int{}
		for _, idx := range r.scoreboardIDToPlayer {
			seen[idx]++
		}
		for idx, n := range seen {
			if n > 1 {
				t.Fatalf("run %d: %d sbIDs map to player %d: %v", run, n, idx, r.scoreboardIDToPlayer)
			}
		}
		if got := feedKillers(r); got != "A>E " {
			t.Fatalf("run %d: kill feed %q, want A>E", run, got)
		}
	}
}
