package dissect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// hudPass is a wire pass over no buffer with header players whose ids are given.
func hudPass(code int, ids ...uint64) *wirePass {
	r := &Reader{}
	r.Header.CodeVersion = code
	for i, id := range ids {
		r.Header.Players = append(r.Header.Players, Player{ID: id, Username: "P" + string(rune('1'+i))})
	}
	return &wirePass{r: r, characters: map[wire.Handle]int{}}
}

// refTok is a reference token: owner's field points at target of class.
func refTok(owner wire.Handle, field wire.FieldID, target wire.Handle, class wire.ClassID) wire.Token {
	return wire.Token{Op: wire.OpRefNamed, Object: owner, Field: field, Target: target, Class: class}
}

// valTok is a value token on obj.
func valTok(obj wire.Handle, field wire.FieldID, value []byte) wire.Token {
	return wire.Token{Op: wire.OpValueNamed, Object: obj, Field: field, Value: value}
}

func accountTok(obj wire.Handle, id uint64) wire.Token {
	return valTok(obj, wire.FieldOnlinePlayerID, binary.LittleEndian.AppendUint64(nil, id))
}

// hnd builds a distinct test handle from n.
func hnd(n int) wire.Handle {
	var h wire.Handle
	binary.LittleEndian.PutUint32(h[:], uint32(n))
	h[7] = 0x77
	return h
}

var (
	testRoot  = hnd(1)
	testField = wire.FieldID{0xf0, 0xf1, 0xf2, 0xf3}
	testClass = wire.ClassID{0xc0, 0xc1, 0xc2, 0xc3}
)

func TestHUDPlayers(t *testing.T) {
	t.Run("a tracker panic discards the binding", func(t *testing.T) {
		p := hudPass(Y11S2, 101)
		tracker := newHUDPlayers(p)
		p.players.g = nil // Adding a reference to the unavailable graph panics.
		run := &wireRun{p: p}
		active := &activeTracker{t: tracker, name: "hudPlayers"}
		run.hud(active, 0, true, refTok(testRoot, testField, hnd(80), wire.ClassPlayerViewModel))
		if !active.off || p.players != nil || len(p.r.Warnings) != 1 {
			t.Errorf("tracker disabled: %v, binding present: %v, warnings: %d", active.off, p.players != nil, len(p.r.Warnings))
		}
	})
	t.Run("a bound object, its child and grandchild resolve to the player", func(t *testing.T) {
		p := hudPass(Y11S2, 101, 102, 103)
		tr := newHUDPlayers(p)
		h := p.players
		if h == nil || tr != wireTracker(h) {
			t.Fatal("p.players is not the tracker")
		}
		obj, child, grandchild := hnd(10), hnd(11), hnd(12)
		tr.hud(0, true, refTok(testRoot, testField, obj, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(obj, 102))
		tr.hud(0, true, refTok(obj, testField, child, testClass))
		tr.(preludeFinisher).preludeDone(p)
		tr.hud(50, false, refTok(child, testField, grandchild, testClass))
		for _, x := range []wire.Handle{obj, child, grandchild} {
			if i, ok := h.playerOf(x); !ok || i != 1 {
				t.Errorf("playerOf(%s) = %d, %v; want 1", x, i, ok)
			}
		}
		if got, ok := h.playerObject(1); !ok || got != obj {
			t.Errorf("playerObject(1) = %s, %v", got, ok)
		}
		if _, ok := h.playerObject(0); ok {
			t.Error("playerObject(0) found an object")
		}
		if _, ok := h.playerOf(testRoot); ok {
			t.Error("the root resolves to a player")
		}
		if h.boundFromPrelude != 1 || len(h.graph().Children(obj)) != 1 {
			t.Errorf("boundFromPrelude %d, %d children of the object", h.boundFromPrelude, len(h.graph().Children(obj)))
		}
		if len(p.r.Warnings) != 0 {
			t.Errorf("warnings %+v", p.r.Warnings)
		}
	})
	t.Run("an unknown account, an id of 0 and a wrong class bind no one", func(t *testing.T) {
		p := hudPass(Y11S2+1, 101, 102)
		tr := newHUDPlayers(p)
		unknown, zero, wrong := hnd(20), hnd(21), hnd(22)
		tr.hud(0, true, refTok(testRoot, testField, unknown, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(unknown, 999))
		tr.hud(0, true, refTok(testRoot, testField, zero, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(zero, 0))
		tr.hud(0, true, refTok(testRoot, testField, wrong, testClass))
		tr.hud(0, true, accountTok(wrong, 101))
		tr.hud(0, true, valTok(hnd(23), wire.FieldOnlinePlayerID, []byte{101, 0, 0, 0})) // not 8 bytes
		for _, x := range []wire.Handle{unknown, zero, wrong, hnd(23)} {
			if i, ok := p.players.playerOf(x); ok {
				t.Errorf("playerOf(%s) = %d", x, i)
			}
		}
		for i := range 2 {
			if _, ok := p.players.playerObject(i); ok {
				t.Errorf("playerObject(%d) found an object", i)
			}
		}
	})
	t.Run("a chain of 16 steps resolves, 17 does not", func(t *testing.T) {
		p := hudPass(Y11S2, 101)
		tr := newHUDPlayers(p)
		obj := hnd(30)
		tr.hud(0, true, refTok(testRoot, testField, obj, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(obj, 101))
		prev := obj
		chain := []wire.Handle{}
		for i := 1; i <= 17; i++ {
			next := hnd(30 + i)
			tr.hud(uint32(i), false, refTok(prev, testField, next, testClass))
			chain = append(chain, next)
			prev = next
		}
		if i, ok := p.players.playerOf(chain[15]); !ok || i != 0 {
			t.Errorf("16 steps: playerOf = %d, %v", i, ok)
		}
		if i, ok := p.players.playerOf(chain[16]); ok {
			t.Errorf("17 steps: playerOf = %d", i)
		}
	})
	t.Run("a second account ends the binding at its tick, with one warning", func(t *testing.T) {
		p := hudPass(Y11S2, 101, 102)
		tr := newHUDPlayers(p)
		h := p.players
		obj, child, other := hnd(40), hnd(41), hnd(42)
		tr.hud(0, true, refTok(testRoot, testField, obj, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(obj, 101))
		tr.hud(0, true, accountTok(obj, 101)) // the same account again is no conflict
		tr.hud(5, false, refTok(obj, testField, child, testClass))
		if i, ok := h.playerOf(child); !ok || i != 0 {
			t.Errorf("before the second account: playerOf(child) = %d, %v; want 0", i, ok)
		}
		tr.hud(9, false, accountTok(obj, 102))
		tr.hud(9, false, accountTok(obj, 101))
		tr.hud(0, true, refTok(testRoot, testField, other, wire.ClassPlayerViewModel))
		tr.hud(10, false, accountTok(other, 999))
		tr.hud(11, false, accountTok(other, 102))
		// From the second account's tick on, the object and its subtree belong to no one.
		for _, x := range []wire.Handle{obj, child, other} {
			if i, ok := h.playerOf(x); ok {
				t.Errorf("playerOf(%s) = %d", x, i)
			}
		}
		for i := range 2 {
			if _, ok := h.playerObject(i); ok {
				t.Errorf("playerObject(%d) found an object", i)
			}
		}
		// What the object carried before that tick stays with the first account's player.
		bs := h.bindings(0)
		if len(bs) != 1 || bs[0].obj != obj || bs[0].player != 0 || !bs[0].ended || bs[0].end != 9 {
			t.Fatalf("bindings(0) = %+v; want obj alone, player 0, ended at 9", bs)
		}
		b := bs[0]
		for tick, want := range map[uint32]bool{0: true, 5: true, 8: true, 9: false, 10: false} {
			if b.covers(tick) != want {
				t.Errorf("a write at tick %d belongs to player 0: %v, want %v", tick, !want, want)
			}
		}
		if got, ok := h.bindingOf(obj); !ok || got != b {
			t.Errorf("bindingOf(obj) = %+v, %v; want %+v", got, ok, b)
		}
		for _, x := range []wire.Handle{child, other} {
			if got, ok := h.bindingOf(x); ok {
				t.Errorf("bindingOf(%s) = %+v", x, got)
			}
		}
		if bs := h.bindings(1); len(bs) != 0 {
			t.Errorf("the second account's player has bindings: %+v", bs)
		}
		if len(p.r.Warnings) != 2 || !strings.Contains(p.r.Warnings[0].Error, "two accounts") {
			t.Errorf("warnings %+v, want one per handle", p.r.Warnings)
		}
	})
	t.Run("a second account in the prelude leaves no binding", func(t *testing.T) {
		p := hudPass(Y11S2, 101, 102)
		tr := newHUDPlayers(p)
		obj := hnd(43)
		tr.hud(0, true, refTok(testRoot, testField, obj, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(obj, 101))
		tr.hud(0, true, accountTok(obj, 102))
		tr.(preludeFinisher).preludeDone(p)
		if bs := p.players.bindings(0); len(bs) != 0 {
			t.Errorf("bindings(0) = %+v", bs)
		}
		if b, ok := p.players.bindingOf(obj); ok {
			t.Errorf("bindingOf(obj) = %+v", b)
		}
		if p.players.boundFromPrelude != 0 || len(p.r.Warnings) != 1 {
			t.Errorf("boundFromPrelude %d, warnings %+v; want 0 and one", p.players.boundFromPrelude, p.r.Warnings)
		}
	})
	t.Run("an ended binding keeps its ticks beside the player's objects bound now", func(t *testing.T) {
		p := hudPass(Y11S2, 101)
		tr := newHUDPlayers(p)
		ended, first, later := hnd(44), hnd(45), hnd(46)
		for _, o := range []wire.Handle{ended, first} {
			tr.hud(0, true, refTok(testRoot, testField, o, wire.ClassPlayerViewModel))
			tr.hud(0, true, accountTok(o, 101))
		}
		tr.hud(9, false, accountTok(ended, 999))
		tr.hud(12, false, refTok(testRoot, testField, later, wire.ClassPlayerViewModel))
		tr.hud(12, false, accountTok(later, 101))
		// The ended binding first, then playerObject's choice (the first object bound now), as without
		// a conflict.
		want := []binding{{obj: ended, player: 0, ended: true, end: 9}, {obj: first, player: 0}}
		if got := p.players.bindings(0); !slices.Equal(got, want) {
			t.Errorf("bindings(0) = %+v, want %+v", got, want)
		}
		for obj, w := range map[wire.Handle]binding{ended: want[0], first: want[1], later: {obj: later, player: 0}} {
			if got, ok := p.players.bindingOf(obj); !ok || got != w {
				t.Errorf("bindingOf(%s) = %+v, %v; want %+v", obj, got, ok, w)
			}
		}
	})
	t.Run("without a conflict the bindings are playerObject's choice alone", func(t *testing.T) {
		p := hudPass(Y11S2, 101)
		tr := newHUDPlayers(p)
		first, second := hnd(47), hnd(48)
		for _, o := range []wire.Handle{first, second} {
			tr.hud(0, true, refTok(testRoot, testField, o, wire.ClassPlayerViewModel))
			tr.hud(0, true, accountTok(o, 101))
		}
		if got, want := p.players.bindings(0), []binding{{obj: first, player: 0}}; !slices.Equal(got, want) {
			t.Errorf("bindings(0) = %+v, want %+v", got, want)
		}
	})
	t.Run("an id two header players hold binds no one", func(t *testing.T) {
		p := hudPass(Y11S2, 101, 101, 102)
		tr := newHUDPlayers(p)
		obj := hnd(50)
		tr.hud(0, true, refTok(testRoot, testField, obj, wire.ClassPlayerViewModel))
		tr.hud(0, true, accountTok(obj, 101))
		if i, ok := p.players.playerOf(obj); ok {
			t.Errorf("playerOf = %d", i)
		}
	})
	t.Run("before Y11S2 the tracker is off", func(t *testing.T) {
		p := hudPass(Y11S1, 101)
		tr := newHUDPlayers(p)
		tr.hud(0, true, accountTok(hnd(60), 101))
		tr.finish(p)
		if p.players != nil {
			t.Error("p.players is set")
		}
	})
}

// hudToken is a HUD token a test tracker recorded, with its tick.
type hudToken struct {
	tick    uint32
	prelude bool
	t       wire.Token
}

// recordHUD registers, for one test, a tracker at order 1000 that records every HUD token, and a
// hook that keeps each pass's hudPlayers. Each read appends one entry to both.
func recordHUD(t *testing.T) (toks *[][]hudToken, passes *[]*wirePass) {
	t.Helper()
	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	wireTrackers = slices.Clone(saved) // registerWireTracker sorts in place
	toks, passes = &[][]hudToken{}, &[]*wirePass{}
	registerWireTracker(1000, false, func(*wirePass) wireTracker {
		*toks = append(*toks, nil)
		return &recordTracker{out: toks}
	})
	setWirePassHook(t, func(p *wirePass) { *passes = append(*passes, p) })
	return toks, passes
}

type recordTracker struct{ out *[][]hudToken }

func (r *recordTracker) hud(tick uint32, prelude bool, t wire.Token) {
	t.Value = bytes.Clone(t.Value)
	last := len(*r.out) - 1
	(*r.out)[last] = append((*r.out)[last], hudToken{tick, prelude, t})
}

func (*recordTracker) finish(*wirePass) {}

// checkHUDPlayers checks the binding of one round read with recordHUD and returns what is wrong:
// ten header players, each bound by the prelude to its own PlayerViewModel object whose
// ReplayUserName is the player's username, and every PlayerViewModel object that carries an account
// carrying a header player's id. matched and total count those objects.
func checkHUDPlayers(r *Reader, toks []hudToken, p *wirePass) (problems []string, matched, total int) {
	h := p.players
	if h == nil {
		return []string{"p.players is nil"}, 0, 0
	}
	if n := len(r.Header.Players); h.boundFromPrelude != 10 || n != 10 {
		problems = append(problems, fmt.Sprintf("%d players, %d bound from the prelude; want 10 and 10", n, h.boundFromPrelude))
	}
	names := map[wire.Handle]string{}
	accounts := map[wire.Handle]uint64{}
	for _, x := range toks {
		switch {
		case !x.t.Op.IsValue():
		case x.t.Field == wire.FieldReplayUserName:
			names[x.t.Object] = string(x.t.Value)
		case x.t.Field == wire.FieldOnlinePlayerID && len(x.t.Value) == 8:
			accounts[x.t.Object] = binary.LittleEndian.Uint64(x.t.Value)
		}
	}
	seen := map[wire.Handle]bool{}
	for i, pl := range r.Header.Players {
		obj, ok := h.playerObject(i)
		if !ok || seen[obj] {
			problems = append(problems, fmt.Sprintf("player %d: object found %v, bound to another player before %v", i, ok, seen[obj]))
			continue
		}
		seen[obj] = true
		if names[obj] != pl.Username {
			problems = append(problems, fmt.Sprintf("player %d: ReplayUserName is not the header username", i))
		}
	}
	ids := map[uint64]bool{}
	for _, pl := range r.Header.Players {
		ids[pl.ID] = true
	}
	for obj, id := range accounts {
		if c, _ := h.graph().Class(obj); c != wire.ClassPlayerViewModel || id == 0 {
			continue
		}
		total++
		if ids[id] {
			matched++
		}
	}
	if matched != total || total != 10 {
		problems = append(problems, fmt.Sprintf("%d of %d player objects carry a header id; want 10 of 10", matched, total))
	}
	for _, w := range r.Warnings {
		if strings.Contains(w.Error, "hud players") {
			problems = append(problems, "warning: "+w.Error)
		}
	}
	return problems, matched, total
}

func TestHUDPlayers_Fixtures(t *testing.T) {
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	toks, passes := recordHUD(t)
	for k, path := range paths {
		name := filepath.Base(path)
		r := readFixtureRound(t, path, false)
		p := (*passes)[k]
		problems, matched, total := checkHUDPlayers(r, (*toks)[k], p)
		for _, s := range problems {
			t.Errorf("%s: %s", name, s)
		}
		if p.prelude.Registry == nil {
			t.Errorf("%s: the pass's prelude has no registry", name)
		}
		if p.players != nil {
			t.Logf("%s: %d bound from the prelude; %d of %d player objects carry a header id", name, p.players.boundFromPrelude, matched, total)
		}
	}
}

// localRounds returns the .rec files of the match folders in R6_DISSECT_REPLAY_DIRS (separated by
// ':'), sorted per folder; it skips the test when the variable is unset.
func localRounds(t *testing.T) []string {
	t.Helper()
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var out []string
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in a folder of R6_DISSECT_REPLAY_DIRS")
		}
		sort.Strings(files)
		out = append(out, files...)
	}
	return out
}

// TestHUDPlayers_Local requires, on the uncommitted rounds, that every Y11S2 and later round binds
// its ten players from the prelude, and that every account written on a player object equals the
// bound player's header id: 42 of 42 rounds and 420 of 420 ids on our rounds.
func TestHUDPlayers_Local(t *testing.T) {
	files := localRounds(t)
	toks, passes := recordHUD(t)
	rounds, good, matched, total := 0, 0, 0, 0
	for _, file := range files {
		before := len(*passes)
		r := readFixtureRound(t, file, false)
		if r.Header.CodeVersion < Y11S2 || len(*passes) != before+1 {
			continue
		}
		rounds++
		last := len(*toks) - 1
		problems, m, n := checkHUDPlayers(r, (*toks)[last], (*passes)[before])
		(*toks)[last], (*passes)[before] = nil, nil // release the round
		matched, total = matched+m, total+n
		if len(problems) == 0 {
			good++
		}
		for _, s := range problems {
			t.Errorf("round %d: %s", rounds, s) // rounds are numbered; file names are not printed
		}
	}
	t.Logf("%d rounds at Y11S2 or later; %d bind 10 players from the prelude; %d of %d player objects carry a header id",
		rounds, good, matched, total)
	if rounds < 42 || good != rounds || matched != total || total != 10*rounds {
		t.Errorf("%d of %d rounds, %d of %d ids; want 42 of 42 and 420 of 420", good, rounds, matched, total)
	}
}
