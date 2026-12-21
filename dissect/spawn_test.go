package dissect

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// spawnSetup is a synthetic round for the spawn tracker: P1 attacks (team 0), P2 defends (team 1).
// Each has a bound PlayerViewModel object; box is P1's vote object, box2 P2's.
type spawnSetup struct {
	p            *wirePass
	hp           wireTracker
	sp           wireTracker
	obj, obj2    wire.Handle
	box, box2    wire.Handle
	noAction     bool
	preludeClock bool // the prelude also writes the round clock, as real files do
	boxClass     wire.ClassID
	noBox        bool
	noPlayers    bool
	actionTick   uint32
}

func newSpawnSetup() *spawnSetup {
	return &spawnSetup{obj: hnd(70), obj2: hnd(71), box: hnd(72), box2: hnd(73), boxClass: classSpawnVote, actionTick: 100}
}

// prelude builds the pass and plays the prelude: bindings, vote references and the vote texts.
func (s *spawnSetup) prelude(texts ...string) {
	s.p = hudPass(Y11S2, 101, 102)
	s.p.r.Header.Players[0].TeamIndex, s.p.r.Header.Players[1].TeamIndex = 0, 1
	s.p.r.Header.Teams[0].Role, s.p.r.Header.Teams[1].Role = Attack, Defense
	s.p.r.Header.Players[0].Spawn, s.p.r.Header.Players[1].Spawn = "classic", "site"
	s.hp = newHUDPlayers(s.p)
	if s.noPlayers {
		s.p.players = nil
	}
	s.sp = newSpawnTracker(s.p)
	for i, o := range []wire.Handle{s.obj, s.obj2} {
		s.feed(0, refTok(testRoot, testField, o, wire.ClassPlayerViewModel))
		s.feed(0, accountTok(o, uint64(101+i)))
	}
	if !s.noBox {
		s.feed(0, refTok(s.obj, fieldSpawnVote, s.box, s.boxClass))
		s.feed(0, refTok(s.obj2, fieldSpawnVote, s.box2, classSpawnVote))
	}
	for _, text := range texts {
		s.vote(0, text)
		s.feed(0, valTok(s.box2, fieldVoteValue, []byte("D"+text)))
	}
	if s.preludeClock {
		s.feed(0, clockTok(fieldRoundTimer, 179))
		s.feed(0, clockTok(fieldRoundClockMs, 179000))
	}
	// the clock: prep from tick 2, action from actionTick
	s.feed(1, clockTok(fieldRoundTimer, 44))
	s.feed(2, clockTok(fieldRoundClockMs, 44000))
	s.feed(5, clockTok(fieldRoundClockMs, 43000))
}

func (s *spawnSetup) feed(tick uint32, t wire.Token) {
	s.hp.hud(tick, tick == 0, t)
	s.sp.hud(tick, tick == 0, t)
}

func (s *spawnSetup) vote(tick uint32, text string) { s.raw(tick, []byte(text)) }

// newObject binds a new PlayerViewModel object, hnd(74), to P1 at tick, with its own vote object,
// hnd(75).
func (s *spawnSetup) newObject(tick uint32) {
	s.feed(tick, refTok(testRoot, testField, hnd(74), wire.ClassPlayerViewModel))
	s.feed(tick, accountTok(hnd(74), 101))
	s.feed(tick, refTok(hnd(74), fieldSpawnVote, hnd(75), classSpawnVote))
}

func (s *spawnSetup) raw(tick uint32, v []byte) { s.feed(tick, valTok(s.box, fieldVoteValue, v)) }

// run plays the action start and the later votes, then finishes; it returns both spawns.
func (s *spawnSetup) run(later func()) (attacker, defender string) {
	if !s.noAction {
		s.feed(s.actionTick, clockTok(fieldRoundClockMs, 179000))
		s.feed(s.actionTick+20, clockTok(fieldRoundClockMs, 178800))
	}
	if later != nil {
		later()
	}
	s.hp.finish(s.p)
	s.sp.finish(s.p)
	return s.p.r.Header.Players[0].Spawn, s.p.r.Header.Players[1].Spawn
}

func TestSpawnTracker(t *testing.T) {
	cases := []struct {
		name  string
		setup func(s *spawnSetup)
		later func(s *spawnSetup)
		want  string
	}{
		{"the last text before the action phase", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.vote(150, "C")
		}, "B"},
		{"a text at the action tick counts", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.vote(100, "AT")
			s.vote(101, "C")
		}, "AT"},
		{"an 8-byte id, an empty value and a control byte are not texts", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.raw(60, []byte{1, 2, 3, 4, 5, 6, 7, 8})
			s.raw(61, nil)
			s.raw(62, []byte("Ga\x07te"))
			s.raw(63, []byte{0xff, 0xfe})
		}, "B"},
		{"the prelude text when nothing changed", nil, nil, "A"},
		{"an attacker without a vote object", func(s *spawnSetup) { s.noBox = true }, func(s *spawnSetup) { s.vote(50, "B") }, "classic"},
		{"a vote object of another class", func(s *spawnSetup) { s.boxClass = testClass }, func(s *spawnSetup) { s.vote(50, "B") }, "classic"},
		{"a round with no Action phase", func(s *spawnSetup) { s.noAction = true }, func(s *spawnSetup) { s.vote(50, "B") }, "classic"},
		{"clock values in the prelude start no phase", func(s *spawnSetup) { s.preludeClock = true }, func(s *spawnSetup) { s.vote(50, "B") }, "B"},
		{"no HUD players", func(s *spawnSetup) { s.noPlayers = true }, func(s *spawnSetup) { s.vote(50, "B") }, "classic"},
		{"a vote change before a second account in the action phase counts", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.feed(150, accountTok(s.obj, 999))
		}, "B"},
		{"a vote from the second account's tick on is no one's", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.vote(70, "C") // in that tick, written before it
			s.feed(70, accountTok(s.obj, 999))
			s.vote(80, "D")
		}, "B"},
		{"a vote before a second account counts beside a new object bound later", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.feed(60, accountTok(s.obj, 999))
			s.newObject(70)
		}, "B"},
		{"a later vote on the new object counts", nil, func(s *spawnSetup) {
			s.vote(50, "B")
			s.feed(60, accountTok(s.obj, 999))
			s.newObject(70)
			s.feed(80, valTok(hnd(75), fieldVoteValue, []byte("E")))
		}, "E"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSpawnSetup()
			if c.setup != nil {
				c.setup(s)
			}
			s.prelude("A")
			var later func()
			if c.later != nil {
				later = func() { c.later(s) }
			}
			att, def := s.run(later)
			if att != c.want || def != "site" {
				t.Errorf("attacker %q defender %q; want %q and the classic %q", att, def, c.want, "site")
			}
		})
	}
}

// withoutTracker returns the registry without the tracker of the given order.
func withoutTracker(order int) []wireTrackerReg {
	var kept []wireTrackerReg
	for _, reg := range wireTrackers {
		if reg.order != order {
			kept = append(kept, reg)
		}
	}
	return kept
}

// spawnDiff is one round read with and without the spawn tracker.
type spawnDiff struct {
	code                int      // the round's code version
	changes             []string // "old→new" per changed spawn, sorted
	defenderChanged     bool
	otherDiff           bool // the round JSON differs outside the spawns
	attackers, resolved int  // attackers, and those whose spawn the tracker read from a vote
}

// spawnChanges reads path with and without the spawn tracker (order 16).
func spawnChanges(t *testing.T, path string) (d spawnDiff) {
	t.Helper()
	saved := wireTrackers
	defer func() { wireTrackers = saved }()
	var tracker *spawnTracker
	wireTrackers = slices.Clone(saved)
	for i, reg := range wireTrackers {
		if reg.order == 16 {
			mk := reg.make
			wireTrackers[i].make = func(p *wirePass) wireTracker {
				tr := mk(p)
				tracker, _ = tr.(*spawnTracker)
				return tr
			}
		}
	}
	with := readFixtureRound(t, path, false)
	wireTrackers = withoutTracker(16)
	without := readFixtureRound(t, path, false)

	d.code = with.Header.CodeVersion
	if tracker != nil {
		d.resolved = tracker.resolved
	}
	for i := range with.Header.Players {
		a, b := &without.Header.Players[i], &with.Header.Players[i]
		role := with.Header.Teams[b.TeamIndex].Role
		if role == Attack {
			d.attackers++
		}
		if a.Spawn == b.Spawn {
			continue
		}
		if role != Attack {
			d.defenderChanged = true
		}
		d.changes = append(d.changes, a.Spawn+"→"+b.Spawn)
		a.Spawn = b.Spawn
	}
	sort.Strings(d.changes)
	j1, _ := json.Marshal(with.Output())
	j2, _ := json.Marshal(without.Output())
	d.otherDiff = string(j1) != string(j2)
	return d
}

func TestSpawn_Fixtures(t *testing.T) {
	want := map[string][]string{
		"custom_early_plant.rec":     {"Generator→Helipad", "Helipad→Park", "Helipad→Park", "RANDOM→Park"},
		"custom_solid_snake.rec":     {"Generator→Helipad"},
		"custom_clubhouse_short.rec": nil,
		"custom_fortress_plant.rec":  {"Garden→Stable"},
		"custom_lair_plant_stop.rec": {"Dock→Lift", "Gate→Shooting Range"},
	}
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != len(want) {
		t.Fatalf("%d Y11 fixtures, want %d", len(paths), len(want))
	}
	total := 0
	for _, path := range paths {
		name := filepath.Base(path)
		d := spawnChanges(t, path)
		total += len(d.changes)
		if !reflect.DeepEqual(d.changes, want[name]) || d.defenderChanged || d.otherDiff || d.resolved != d.attackers || d.attackers != 5 {
			t.Errorf("%s: changes %q (want %q), a defender changed %v, other differences %v, %d of %d attackers resolved",
				name, d.changes, want[name], d.defenderChanged, d.otherDiff, d.resolved, d.attackers)
		}
	}
	if total != 8 {
		t.Errorf("%d spawn changes, want 8", total)
	}
}

// TestSpawn_Local requires, on the uncommitted rounds, every attacker's spawn read from the vote and
// nothing else changed: measured on our 42 real rounds, 210 of 210 attackers resolved, 61 changed
// (36 at Y11S2, 25 at Y11S3), no defender changed.
func TestSpawn_Local(t *testing.T) {
	files := localRounds(t)
	rounds, attackers, resolved, defenders, random := 0, 0, 0, 0, 0
	changed := map[int]int{} // by code version
	for _, file := range files {
		d := spawnChanges(t, file)
		if d.code < Y11S2 {
			continue
		}
		rounds++
		attackers, resolved = attackers+d.attackers, resolved+d.resolved
		changed[d.code] += len(d.changes)
		for _, c := range d.changes {
			if strings.HasPrefix(c, "RANDOM→") {
				random++
			}
		}
		if d.defenderChanged {
			defenders++
		}
		if d.otherDiff {
			t.Errorf("round %d: the round JSON differs outside the spawns", rounds) // rounds are numbered; file names are not printed
		}
	}
	n, y11s2 := 0, changed[Y11S2]
	for _, c := range changed {
		n += c
	}
	t.Logf("%d rounds; %d of %d attackers resolved; %d changed (%d at Y11S2 build %d, %d later), %d of them from RANDOM; %d rounds with a defender changed",
		rounds, resolved, attackers, n, y11s2, Y11S2, n-y11s2, random, defenders)
	if rounds < 42 || attackers < 210 || resolved != attackers || n < 61 || (rounds == 42 && n != 61) || defenders != 0 {
		t.Errorf("want 42 rounds, 210 of 210 attackers resolved, 61 changed and no defender changed; got %d rounds, %d of %d, %d changed, %d with a defender changed",
			rounds, resolved, attackers, n, defenders)
	}
}
