package test

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

// hudWidths is the value width of each field the HUD stats tracker reads.
var hudWidths = map[wire.FieldID]int{
	wire.FieldHealth: 4, wire.FieldMaxHealth: 4, wire.FieldPlayerLifeState: 4, wire.FieldDamageTakenEvent: 1,
	wire.FieldAmmoInWeapon: 4, wire.FieldMagazineSize: 4, wire.FieldIsReloading: 1, wire.FieldAmmo: 4,
	wire.FieldTeam0RoundState: 4, wire.FieldTeam1RoundState: 4,
}

// wireHUD is an independent recount from dissect/wire tokens over every ammunition object of a
// player, replaced or not: each object whose references, followed up from the one that last targeted
// it, reach a PlayerViewModel object bound to a header player, with every stream write made while
// that binding holds. The tracker counts only the writes its player owns at their tick; on the
// rounds read the two must agree, so no shot is lost to a replaced object.
type wireHUD struct {
	shots     [][3]int   // per header index: rounds fired from the primary, secondary and ability slots
	shotTicks [][]uint32 // per header index: the ticks of its counted falls
	events    int        // falls of 1 to 5 counted as shots
	rawFalls  int        // falls of 1 to 5, resets included
	large     int        // falls over 5 that are not resets
	resets    int        // falls undone by a rise in their tick, or with a MagazineSize write there
	shared    int        // ammunition objects referenced by two objects
	values    int        // values of a read field on a resolved object
	badWidth  int        // of those, values of another width
}

type hudTok struct {
	tick    uint32
	prelude bool
	t       wire.Token
}

func recountHUD(b []byte, players []dissect.Player) (wireHUD, error) {
	lay, err := wire.Walk(b)
	if err != nil {
		return wireHUD{}, err
	}
	pre, _ := wire.ParsePrelude(b)
	g := wire.NewGraph()
	var toks []hudTok
	referrers := map[wire.Handle]map[wire.Handle]bool{} // target → every object that referenced it
	keep := func(tick uint32, prelude bool, t wire.Token) {
		g.Add(tick, t)
		if t.Op.IsRef() && !t.Target.IsNull() {
			if referrers[t.Target] == nil {
				referrers[t.Target] = map[wire.Handle]bool{}
			}
			referrers[t.Target][t.Object] = true
		}
		if t.Op.IsValue() {
			if _, read := hudWidths[t.Field]; read || t.Field == wire.FieldOnlinePlayerID {
				toks = append(toks, hudTok{tick, prelude, wire.Token{Object: t.Object, Field: t.Field, Value: append([]byte(nil), t.Value...)}})
			}
		}
	}
	wire.DecodePreludeTLV(b, pre, func(t wire.Token) error { keep(0, true, t); return nil })
	if _, err := wire.DecodeTLV(b, lay, func(tick uint32, t wire.Token) error { keep(tick, false, t); return nil }); err != nil {
		return wireHUD{}, err
	}

	// Bind: a PlayerViewModel object carrying a header player's account id. A second, different
	// account ends the binding at its tick; the writes from that tick on belong to no one.
	held := map[uint64]int{}
	for _, p := range players {
		held[p.ID]++
	}
	type binding struct {
		player int
		ended  bool
		end    uint32
	}
	bound := map[wire.Handle]*binding{}
	accounts := map[wire.Handle]uint64{}
	for _, x := range toks {
		if x.t.Field != wire.FieldOnlinePlayerID || len(x.t.Value) != 8 {
			continue
		}
		obj, id := x.t.Object, binary.LittleEndian.Uint64(x.t.Value)
		if id == 0 {
			continue
		}
		if prev, seen := accounts[obj]; seen {
			if b := bound[obj]; prev != id && b != nil && !b.ended {
				b.ended, b.end = true, x.tick
			}
			continue
		}
		accounts[obj] = id
		if c, _ := g.Class(obj); c != wire.ClassPlayerViewModel || held[id] != 1 {
			continue
		}
		for i, p := range players {
			if p.ID == id {
				bound[obj] = &binding{player: i}
			}
		}
	}
	// Walk up from every object: the references that last targeted it and each object above, to a
	// bound PlayerViewModel object within 16 steps. The lowest slot field on the way is its slot.
	slotOf := map[wire.FieldID]int{wire.FieldPrimaryWeaponVM: 0, wire.FieldSecondaryWeaponVM: 1, wire.FieldOperatorAbilityVM: 2, wire.FieldSecondaryGadgetVM: 3}
	type owner struct {
		player, slot int // slot: 0 primary, 1 secondary, 2 ability, 3 secondary gadget, -1 none
		b            *binding
	}
	ownerOf := func(obj wire.Handle) (owner, bool) {
		o := owner{slot: -1}
		for range 16 {
			e, ok := g.Parent(obj)
			if !ok {
				return owner{}, false
			}
			if s, isSlot := slotOf[e.Field]; isSlot && o.slot < 0 {
				o.slot = s
			}
			if obj = e.Owner; bound[obj] != nil {
				o.player, o.b = bound[obj].player, bound[obj]
				return o, true
			}
		}
		return owner{}, false
	}
	owners := map[wire.Handle]owner{}
	out := wireHUD{shots: make([][3]int, len(players)), shotTicks: make([][]uint32, len(players))}
	for _, x := range toks {
		if _, seen := owners[x.t.Object]; !seen {
			if o, ok := ownerOf(x.t.Object); ok {
				owners[x.t.Object] = o
				if c, _ := g.Class(x.t.Object); c == wire.ClassWeaponAmmoViewModel && len(referrers[x.t.Object]) > 1 {
					out.shared++
				}
			}
		}
	}

	type write struct{ tick, v uint32 }
	mags, magSizes := map[wire.Handle][]write{}, map[wire.Handle]map[uint32]bool{}
	for _, x := range toks {
		o, resolved := owners[x.t.Object]
		width, read := hudWidths[x.t.Field]
		if !resolved || !read {
			continue
		}
		out.values++
		if len(x.t.Value) != width {
			out.badWidth++
			continue
		}
		c, _ := g.Class(x.t.Object)
		if x.prelude || o.slot < 0 || c != wire.ClassWeaponAmmoViewModel || o.b.ended && x.tick >= o.b.end {
			continue
		}
		switch x.t.Field {
		case wire.FieldAmmoInWeapon:
			mags[x.t.Object] = append(mags[x.t.Object], write{x.tick, binary.LittleEndian.Uint32(x.t.Value)})
		case wire.FieldMagazineSize:
			if magSizes[x.t.Object] == nil {
				magSizes[x.t.Object] = map[uint32]bool{}
			}
			magSizes[x.t.Object][x.tick] = true
		}
	}
	for obj, ws := range mags {
		o := owners[obj]
		excused := magSizes[obj]
		if excused == nil {
			excused = map[uint32]bool{}
		}
		for k := 1; k < len(ws); k++ {
			if ws[k].v > ws[k-1].v {
				excused[ws[k].tick] = true
			}
		}
		for k := 1; k < len(ws); k++ {
			a, b := ws[k-1].v, ws[k].v
			if b >= a {
				continue
			}
			n := a - b
			if n <= 5 {
				out.rawFalls++
			}
			switch {
			case excused[ws[k].tick]:
				out.resets++
			case n > 5:
				out.large++
			default:
				out.events++
				if o.slot < 3 {
					out.shots[o.player][o.slot] += int(n)
				}
				out.shotTicks[o.player] = append(out.shotTicks[o.player], ws[k].tick)
			}
		}
	}
	return out, nil
}

// hudRound is one round read with the timeline on, its HUD stats and the independent recount.
type hudRound struct {
	r     *dissect.Reader
	tl    *dissect.Timeline
	stats []dissect.PlayerRoundStats
	wire  wireHUD
}

func readHUDRound(t *testing.T, path string, timeline bool) hudRound {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if timeline {
		r.EnableTimeline()
	}
	b := r.Data() // only available before Read
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	out := hudRound{r: r, stats: r.PlayerStats()}
	if r.Header.CodeVersion < dissect.Y11S2 {
		return out
	}
	if timeline {
		if out.tl, err = r.Timeline(); err != nil {
			t.Fatalf("timeline: %v", err)
		}
	}
	if out.wire, err = recountHUD(b, r.Header.Players); err != nil {
		t.Fatalf("recount: %v", err)
	}
	return out
}

// hudScore is what checkHUDRound counted on one round; rot* are the negative controls, the same
// matches with every player's facts given to the next header player.
type hudScore struct {
	problems                                             []string
	deaths, deathsMatched, rotDeaths                     int
	downs, downsMatched, rotDowns                        int
	kills, killerFired, rotKillerFired                   int
	hits, gadgets, abilities, reloads, shots             int
	events, rawFalls, large, resets, values, bad, shared int
	overHealFalls                                        int            // health falls that start above maxHealth
	codes                                                map[string]int // "won 4", "lost 2", …
	census                                               map[string]int // the census of resultCodes
}

func (s *hudScore) add(o hudScore) {
	s.deaths, s.deathsMatched, s.rotDeaths = s.deaths+o.deaths, s.deathsMatched+o.deathsMatched, s.rotDeaths+o.rotDeaths
	s.downs, s.downsMatched, s.rotDowns = s.downs+o.downs, s.downsMatched+o.downsMatched, s.rotDowns+o.rotDowns
	s.kills, s.killerFired, s.rotKillerFired = s.kills+o.kills, s.killerFired+o.killerFired, s.rotKillerFired+o.rotKillerFired
	s.hits, s.gadgets, s.abilities, s.reloads, s.shots = s.hits+o.hits, s.gadgets+o.gadgets, s.abilities+o.abilities, s.reloads+o.reloads, s.shots+o.shots
	s.events, s.rawFalls, s.large, s.resets = s.events+o.events, s.rawFalls+o.rawFalls, s.large+o.large, s.resets+o.resets
	s.values, s.bad, s.shared = s.values+o.values, s.bad+o.bad, s.shared+o.shared
	s.overHealFalls += o.overHealFalls
	if s.codes == nil {
		s.codes = map[string]int{}
	}
	for k, v := range o.codes {
		s.codes[k] += v
	}
	if s.census == nil {
		s.census = map[string]int{}
	}
	for k, v := range o.census {
		s.census[k] += v
	}
}

// counts prints a count map as {key: n, …} in key order.
func counts(m map[string]int) string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%s: %d", k, v))
	}
	sort.Strings(out)
	return "{" + strings.Join(out, ", ") + "}"
}

func (s hudScore) String() string {
	return fmt.Sprintf("deaths %d of %d within 0.5 s (rotated %d); downs %d of %d (rotated %d); killer fired within 3 s before %d of %d kills (rotated %d); "+
		"hits %d, gadgets %d, abilities %d, reloads %d, shots %d; shot events %d of %d falls of 1-5 (%d resets, %d larger falls); "+
		"%d values read, %d of another width; %d ammunition objects two objects reference; %d health falls from above maxHealth; codes %s",
		s.deathsMatched, s.deaths, s.rotDeaths, s.downsMatched, s.downs, s.rotDowns, s.killerFired, s.kills, s.rotKillerFired,
		s.hits, s.gadgets, s.abilities, s.reloads, s.shots, s.events, s.rawFalls, s.resets, s.large, s.values, s.bad, s.shared,
		s.overHealFalls, counts(s.codes))
}

// resultCodes reads the header's result codes: "won N" and "lost N" counts, the census of each code
// by the team's role and, for the winner, the header's winCondition and whether the feed holds a
// completed plant ("won 4 Defense DisabledDefuser plant", "lost 2 Attack"), and the codes that break
// the rules every round we hold keeps: each team has a code, a loser's is 2 and a winner's 3 to 5.
// The census is a count, not a meaning: 4 and 5 are seen beside more than one role and winCondition.
func resultCodes(teams []dissect.Team, feed []dissect.MatchUpdate) (codes, census map[string]int, problems []string) {
	codes, census = map[string]int{}, map[string]int{}
	orNone := func(s string) string {
		if s == "" {
			return "none"
		}
		return s
	}
	plant := "no plant"
	for _, u := range feed {
		if u.Type == dissect.DefuserPlantComplete {
			plant = "plant"
		}
	}
	for k, team := range teams {
		if team.ResultCode == nil {
			problems = append(problems, fmt.Sprintf("team %d has no resultCode", k))
			continue
		}
		c := *team.ResultCode
		if team.Won {
			codes[fmt.Sprintf("won %d", c)]++
			census[fmt.Sprintf("won %d %s %s %s", c, orNone(string(team.Role)), orNone(string(team.WinCondition)), plant)]++
			if c < 3 || c > 5 {
				problems = append(problems, fmt.Sprintf("team %d won with code %d", k, c))
			}
		} else {
			codes[fmt.Sprintf("lost %d", c)]++
			census[fmt.Sprintf("lost %d %s", c, orNone(string(team.Role)))]++
			if c != 2 {
				problems = append(problems, fmt.Sprintf("team %d lost with code %d", k, c))
			}
		}
	}
	return codes, census, problems
}

// healthFallNeedsHit reports whether a player's health falling from one sample to the next needs a
// damage pulse. Health above maxHealth (over-heal) decays on its own with no pulse, so a fall that
// starts above the starting sample's maxHealth does not; every other fall does.
func healthFallNeedsHit(from, to dissect.TimelineHealthSample) bool {
	return to.Health < from.Health && from.Health <= from.MaxHealth
}

// unhitFalls returns, in header order, the players with a health fall that needs a hit while their
// hud row counts none (or they have no row), and the number of falls from above maxHealth.
func unhitFalls(samples []dissect.TimelineHealthSample, index map[string]int, stats []dissect.PlayerRoundStats) (players []int, overHeal int) {
	prev := map[int]dissect.TimelineHealthSample{}
	needs := map[int]bool{}
	for _, x := range samples {
		i, ok := index[x.Player]
		if !ok {
			continue
		}
		if p, seen := prev[i]; seen && x.Health < p.Health {
			if healthFallNeedsHit(p, x) {
				needs[i] = true
			} else {
				overHeal++
			}
		}
		prev[i] = x
	}
	for i := range needs {
		if i >= len(stats) || stats[i].HUD == nil || stats[i].HUD.HitsTaken == 0 {
			players = append(players, i)
		}
	}
	sort.Ints(players)
	return players, overHeal
}

// checkHUDShots verifies the wire recount and each row's slot sum.
func checkHUDShots(h hudRound, bad func(string, ...any)) {
	for i, st := range h.stats {
		u := st.HUD
		if u == nil {
			bad("P%d has no hud row", i+1)
			continue
		}
		if u.ShotsPrimary+u.ShotsSecondary+u.ShotsAbility != u.ShotsFired {
			bad("P%d: slots %d+%d+%d, shotsFired %d", i+1, u.ShotsPrimary, u.ShotsSecondary, u.ShotsAbility, u.ShotsFired)
		}
		if w := h.wire.shots[i]; w != [3]int{u.ShotsPrimary, u.ShotsSecondary, u.ShotsAbility} {
			bad("P%d: shots by slot %d %d %d, the recount %v", i+1, u.ShotsPrimary, u.ShotsSecondary, u.ShotsAbility, w)
		}
	}
}

// checkHUDRound checks one Y11 round: a hud row per player whose slots sum to shotsFired and whose
// shots, per slot, equal the recount over every ammunition object of the player (wireHUD); a result
// code per team that agrees with the header; a dead sample per Kill or Death victim and a downed one
// per DBNO within 0.5 s; a hit for each player whose health drops in the action phase from at most
// maxHealth (a fall from above it is over-heal decay, which takes no hit). It counts the figures of
// the Acceptance floors.
func checkHUDRound(h hudRound) (s hudScore) {
	bad := func(format string, a ...any) { s.problems = append(s.problems, fmt.Sprintf(format, a...)) }
	r, tl := h.r, h.tl
	n := len(r.Header.Players)
	index := map[string]int{}
	for i, p := range r.Header.Players {
		index[p.Username] = i
	}
	checkHUDShots(h, bad)
	for _, st := range h.stats {
		if u := st.HUD; u != nil {
			s.hits, s.gadgets, s.abilities, s.reloads, s.shots = s.hits+u.HitsTaken, s.gadgets+u.GadgetsUsed, s.abilities+u.AbilityUses, s.reloads+u.Reloads, s.shots+u.ShotsFired
		}
	}
	s.events, s.rawFalls, s.large, s.resets = h.wire.events, h.wire.rawFalls, h.wire.large, h.wire.resets
	s.values, s.bad, s.shared = h.wire.values, h.wire.badWidth, h.wire.shared
	if s.bad > 0 || s.values == 0 {
		bad("%d of %d values read have another width than their field's", s.bad, s.values)
	}
	// Result codes.
	var codeProblems []string
	s.codes, s.census, codeProblems = resultCodes(r.Header.Teams[:], r.MatchFeedback)
	s.problems = append(s.problems, codeProblems...)
	// Health samples.
	if tl.Health == nil {
		bad("no health samples")
		return s
	}
	tps := tl.Clock.TicksPerSecond
	if tps <= 0 {
		bad("no tick rate")
		return s
	}
	seconds := func(tick uint32, ts *float64) float64 {
		if ts != nil {
			return *ts
		}
		return float64(tick) / tps
	}
	entries := map[string][][]float64{"dead": make([][]float64, n), "downed": make([][]float64, n)} // per state, per player: entry times
	prev := make([]*dissect.TimelineHealthSample, n)
	starts := 0
	for k := range tl.Health.Samples {
		x := &tl.Health.Samples[k]
		i, ok := index[x.Player]
		if !ok {
			bad("a sample names no header player")
			continue
		}
		if prev[i] == nil {
			starts++
		}
		if (prev[i] == nil || prev[i].State != x.State) && entries[x.State] != nil {
			entries[x.State][i] = append(entries[x.State][i], seconds(x.Tick, x.TimeSeconds))
		}
		prev[i] = x
	}
	if starts != n {
		bad("%d players have samples, want %d", starts, n)
	}
	unhit, overHeal := unhitFalls(tl.Health.Samples, index, h.stats)
	s.overHealFalls = overHeal
	for _, i := range unhit {
		bad("P%d: health drops in the action phase from at most maxHealth and no hit is counted", i+1)
	}
	near := func(times []float64, at, within float64) bool {
		for _, x := range times {
			if math.Abs(x-at) <= within {
				return true
			}
		}
		return false
	}
	match := func(state string, victim string, at float64, count, matched, rotated *int) {
		i, ok := index[victim]
		if !ok {
			return
		}
		*count++
		if near(entries[state][i], at, 0.5) {
			*matched++
		}
		if near(entries[state][(i+1)%n], at, 0.5) {
			*rotated++
		}
	}
	for _, e := range tl.Events {
		at := seconds(e.Tick, e.TimeSeconds)
		switch e.Type {
		case dissect.Kill:
			match("dead", e.Target, at, &s.deaths, &s.deathsMatched, &s.rotDeaths)
			if i, ok := index[e.Actor]; ok {
				s.kills++
				fired := func(j int) bool {
					for _, tick := range h.wire.shotTicks[j] {
						if tick <= e.Tick && float64(e.Tick-tick)/tps <= 3 {
							return true
						}
					}
					return false
				}
				if fired(i) {
					s.killerFired++
				}
				if fired((i + 1) % n) {
					s.rotKillerFired++
				}
			}
		case dissect.Death:
			match("dead", e.Actor, at, &s.deaths, &s.deathsMatched, &s.rotDeaths)
		case dissect.DBNO:
			match("downed", e.Target, at, &s.downs, &s.downsMatched, &s.rotDowns)
		}
	}
	if s.deathsMatched != s.deaths || s.downsMatched != s.downs {
		bad("deaths %d of %d and downs %d of %d have a sample within 0.5 s", s.deathsMatched, s.deaths, s.downsMatched, s.downs)
	}
	return s
}

// controlsHold reports whether the negative controls score far below the real matches: at most a
// quarter for the life states, at most half for the killer's shots.
func (s hudScore) controlsHold() bool {
	return s.rotDeaths*4 <= s.deathsMatched && s.rotDowns*4 <= s.downsMatched && s.rotKillerFired*2 <= s.killerFired
}

func TestHUDStats_Fixtures(t *testing.T) {
	winner := map[string][2]int{ // result codes of the winning and the losing team
		"custom_early_plant.rec":     {4, 2},
		"custom_solid_snake.rec":     {4, 2},
		"custom_fortress_plant.rec":  {4, 2},
		"custom_clubhouse_short.rec": {3, 2},
		"custom_lair_plant_stop.rec": {3, 2},
	}
	paths := timelineFixtures(t, "Y11S2", "Y11S3")
	if len(paths) != len(winner) {
		t.Fatalf("%d Y11 fixtures, want %d", len(paths), len(winner))
	}
	var total hudScore
	for _, path := range paths {
		name := filepath.Base(path)
		h := readHUDRound(t, path, true)
		s := checkHUDRound(h)
		for _, p := range s.problems {
			t.Errorf("%s: %s", name, p)
		}
		if len(h.stats) != 10 {
			t.Errorf("%s: %d stats rows, want 10", name, len(h.stats))
		}
		want := winner[name]
		for _, team := range h.r.Header.Teams {
			w := want[1]
			if team.Won {
				w = want[0]
			}
			if team.ResultCode == nil || *team.ResultCode != w {
				t.Errorf("%s: a team that won %v has code %v, want %d", name, team.Won, team.ResultCode, w)
			}
		}
		for _, w := range h.r.Warnings {
			t.Errorf("%s: warning %s: %s", name, w.Listener, w.Error)
		}
		t.Logf("%s: %s", name, s)
		total.add(s)
	}
	t.Logf("all: %s", total)
	if total.shots == 0 || total.gadgets == 0 || total.abilities == 0 {
		t.Errorf("summed over the fixtures: %d shots, %d gadget uses, %d ability uses; want each above 0", total.shots, total.gadgets, total.abilities)
	}
	if total.deaths == 0 || total.downs == 0 || total.kills == 0 || !total.controlsHold() {
		t.Errorf("negative controls: rotated players match %d of %d deaths, %d of %d downs and %d of %d kills; want far below the real %d, %d and %d",
			total.rotDeaths, total.deaths, total.rotDowns, total.downs, total.rotKillerFired, total.kills, total.deathsMatched, total.downsMatched, total.killerFired)
	}
}

// hudFieldNames names the fields of hudWidths in failure messages.
var hudFieldNames = map[wire.FieldID]string{
	wire.FieldHealth: "Health", wire.FieldMaxHealth: "MaxHealth", wire.FieldPlayerLifeState: "PlayerLifeState",
	wire.FieldDamageTakenEvent: "DamageTakenEvent", wire.FieldAmmoInWeapon: "AmmoInWeapon",
	wire.FieldMagazineSize: "MagazineSize", wire.FieldIsReloading: "IsReloading", wire.FieldAmmo: "Ammo",
	wire.FieldTeam0RoundState: "Team0RoundState", wire.FieldTeam1RoundState: "Team1RoundState",
}

// TestHUDStats_FieldWidthCensus counts, on each of the five Y11 fixtures, every value written to a
// field the HUD stats tracker reads, on any object, prelude included, and fails on a value whose
// width is not the field's. TeamNRoundState sits on no resolved object, so the recount in
// TestHUDStats_Fixtures never reaches it; here each fixture must also hold a stream write of both,
// and the header's result codes must be the last of those writes.
func TestHUDStats_FieldWidthCensus(t *testing.T) {
	type census struct{ values, stream, bad int }
	paths := timelineFixtures(t, "Y11S2", "Y11S3")
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	seen := map[wire.FieldID]int{} // values per field over all fixtures
	for _, path := range paths {
		name := filepath.Base(path)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		r, err := dissect.NewReader(f)
		if err != nil {
			f.Close()
			t.Fatal(err)
		}
		b := r.Data() // only available before Read
		err = r.Read()
		f.Close()
		if !dissect.Ok(err) {
			t.Fatalf("%s: %v", name, err)
		}
		lay, err := wire.Walk(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pre, _ := wire.ParsePrelude(b)
		got := map[wire.FieldID]*census{}
		lastState := map[wire.FieldID]uint32{} // the last stream write of each round state
		count := func(prelude bool, tk wire.Token) {
			width, read := hudWidths[tk.Field]
			if !read || !tk.Op.IsValue() {
				return
			}
			c := got[tk.Field]
			if c == nil {
				c = &census{}
				got[tk.Field] = c
			}
			c.values++
			if len(tk.Value) != width {
				c.bad++
				return
			}
			if !prelude {
				c.stream++
				if width == 4 {
					lastState[tk.Field] = binary.LittleEndian.Uint32(tk.Value)
				}
			}
		}
		wire.DecodePreludeTLV(b, pre, func(tk wire.Token) error { count(true, tk); return nil })
		if _, err := wire.DecodeTLV(b, lay, func(_ uint32, tk wire.Token) error { count(false, tk); return nil }); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for field, c := range got {
			seen[field] += c.values
			if c.bad > 0 {
				t.Errorf("%s: %d of %d %s values have another width than %d", name, c.bad, c.values, hudFieldNames[field], hudWidths[field])
			}
		}
		for n, field := range []wire.FieldID{wire.FieldTeam0RoundState, wire.FieldTeam1RoundState} {
			c := got[field]
			if c == nil || c.stream == 0 {
				t.Errorf("%s: no stream write of %s", name, hudFieldNames[field])
				continue
			}
			team := r.Header.Teams[n]
			if team.ResultCode == nil {
				t.Errorf("%s: team %d has no code, the last %s write is %d", name, n, hudFieldNames[field], lastState[field])
			} else if uint32(*team.ResultCode) != lastState[field] {
				t.Errorf("%s: team %d has code %d, the last %s write is %d", name, n, *team.ResultCode, hudFieldNames[field], lastState[field])
			}
		}
	}
	for field := range hudWidths {
		if seen[field] == 0 {
			t.Errorf("no %s value on any fixture", hudFieldNames[field])
		}
	}
}

// TestHUDStats_OlderSeasonsOmitted: before Y11S2 no hud row, no result code and no HUD stats warning.
func TestHUDStats_OlderSeasonsOmitted(t *testing.T) {
	for _, path := range timelineFixtures(t, "Y8S1", "Y8S2", "Y9S1") {
		r := readRound(t, path)
		name := filepath.Base(path)
		for i, st := range r.PlayerStats() {
			if st.HUD != nil {
				t.Errorf("%s: P%d has a hud row", name, i+1)
			}
		}
		for k, team := range r.Header.Teams {
			if team.ResultCode != nil {
				t.Errorf("%s: team %d has resultCode %d", name, k, *team.ResultCode)
			}
		}
		for _, w := range r.Warnings {
			if w.Listener == "hudStats" {
				t.Errorf("%s: warning %s", name, w.Error)
			}
		}
	}
}

// TestHUDStats_Recount_Local checks the shot recount independently of timeline coverage.
func TestHUDStats_Recount_Local(t *testing.T) {
	rounds, rows := 0, 0
	for i, path := range hudLocalFiles(t) {
		h := readHUDRound(t, path, false)
		if h.r.Header.CodeVersion < dissect.Y11S2 {
			continue
		}
		rounds++
		rows += len(h.stats)
		checkHUDShots(h, func(format string, args ...any) {
			t.Errorf("round %d: %s", i+1, fmt.Sprintf(format, args...))
		})
	}
	t.Logf("compared shot counts for %d players across %d rounds", rows, rounds)
}

// TestHUDStats_Local checks the Acceptance floors on the uncommitted rounds (R6_DISSECT_REPLAY_DIRS,
// match folders separated by ':'). Measured on our 42 real rounds: deaths 316 of 316 and downs 73 of
// 73 within 0.5 s; codes lost 2 ×42, won 3 ×34, 4 ×7, 5 ×1; hits taken ≥ 1,007; gadget uses ≥ 262;
// ability uses ≥ 458; reloads ≥ 2,117; shot events ≥ 16,368 of 17,229 falls of 1 to 5; the killer
// fired within 3 s before ≥ 264 of 314 kills. It also logs the result code census by role and
// winCondition, which pins no meaning per code.
func TestHUDStats_Local(t *testing.T) {
	files := hudLocalFiles(t)
	var total hudScore
	rounds := 0
	for _, file := range files {
		h := readHUDRound(t, file, true)
		if h.r.Header.CodeVersion < dissect.Y11S2 {
			continue
		}
		rounds++
		s := checkHUDRound(h)
		for _, p := range s.problems {
			t.Errorf("round %d: %s", rounds, p) // rounds are numbered; file names are not printed
		}
		total.add(s)
	}
	t.Logf("%d rounds at Y11S2 or later: %s", rounds, total)
	t.Logf("result code census by role, winCondition and a completed plant in the feed: %s", counts(total.census))
	floors := []struct {
		name      string
		got, want int
	}{
		{"rounds", rounds, 42},
		{"deaths matched", total.deathsMatched, 316}, {"downs matched", total.downsMatched, 73},
		{"lost 2", total.codes["lost 2"], 42}, {"won 3", total.codes["won 3"], 34}, {"won 4", total.codes["won 4"], 7}, {"won 5", total.codes["won 5"], 1},
		{"hits taken", total.hits, 1007}, {"gadget uses", total.gadgets, 262}, {"ability uses", total.abilities, 458},
		{"reloads", total.reloads, 2117}, {"shot events", total.events, 16368}, {"killer fired within 3 s", total.killerFired, 264},
	}
	for _, f := range floors {
		if f.got < f.want {
			t.Errorf("%s: %d, want at least %d", f.name, f.got, f.want)
		}
	}
	if total.codes["lost 2"] != rounds || total.deathsMatched != total.deaths || total.downsMatched != total.downs {
		t.Errorf("want every loser at 2 and every death and down matched: %s", total)
	}
	if !total.controlsHold() {
		t.Errorf("negative controls do not score far below the real matches: %s", total)
	}
}

// hudLocalFiles returns the .rec files of the match folders in R6_DISSECT_REPLAY_DIRS (separated by
// ':'), each folder's in name order, and skips when the variable is unset.
func hudLocalFiles(t *testing.T) []string {
	t.Helper()
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var files []string
	for _, dir := range strings.Split(dirs, ":") {
		m, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(m) == 0 {
			t.Fatal("no .rec files in a folder of R6_DISSECT_REPLAY_DIRS")
		}
		sort.Strings(m)
		files = append(files, m...)
	}
	return files
}

// TestHUDStats_ResultsAndFalls_Local holds on any set of rounds in R6_DISSECT_REPLAY_DIRS, so it runs
// on rounds whose other figures TestHUDStats_Local does not pin. It logs the result code census
// by role and winCondition on Y11S2+ rounds, with or without a timeline. On rounds with health
// samples it checks that each health fall from
// at most maxHealth comes with a hit, and counts the falls from above it and the deaths whose first
// dead sample keeps a health above 0. A round without a timeline is listed with its reason.
func TestHUDStats_ResultsAndFalls_Local(t *testing.T) {
	census := map[string]int{}
	rounds, timelines, overHeal, deaths, keptHealth := 0, 0, 0, 0, 0
	var skipped []string
	for _, file := range hudLocalFiles(t) {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		r, err := dissect.NewReader(f)
		if err != nil {
			f.Close()
			t.Fatalf("round %d: %v", rounds+1, err)
		}
		r.EnableTimeline()
		err = r.Read()
		f.Close()
		if !dissect.Ok(err) {
			t.Fatalf("round %d: %v", rounds+1, err)
		}
		if r.Header.CodeVersion < dissect.Y11S2 {
			continue
		}
		rounds++
		_, c, _ := resultCodes(r.Header.Teams[:], r.MatchFeedback)
		for k, v := range c {
			census[k] += v
		}
		tl, err := r.Timeline()
		switch {
		case err != nil:
			skipped = append(skipped, fmt.Sprintf("round %d: %v", rounds, err))
			continue
		case tl.Health == nil:
			skipped = append(skipped, fmt.Sprintf("round %d: no health samples", rounds))
			continue
		}
		timelines++
		index := map[string]int{}
		for i, p := range r.Header.Players {
			index[p.Username] = i
		}
		unhit, o := unhitFalls(tl.Health.Samples, index, r.PlayerStats())
		overHeal += o
		for _, i := range unhit {
			t.Errorf("round %d: P%d: health drops in the action phase from at most maxHealth and no hit is counted", rounds, i+1)
		}
		dead := map[string]bool{}
		for _, x := range tl.Health.Samples {
			if x.State == "dead" && !dead[x.Player] {
				dead[x.Player] = true
				deaths++
				if x.Health > 0 {
					keptHealth++
				}
			}
		}
	}
	t.Logf("%d rounds at Y11S2 or later; result code census by role, winCondition and a completed plant in the feed: %s", rounds, counts(census))
	t.Logf("health falls checked on %d timelines: %d falls from above maxHealth; the first dead sample keeps a health above 0 in %d of %d deaths",
		timelines, overHeal, keptHealth, deaths)
	for _, s := range skipped {
		t.Logf("checked for codes only, %s", s)
	}
	if rounds == 0 || timelines == 0 {
		t.Errorf("%d rounds and %d timelines with health samples, want both above 0", rounds, timelines)
	}
}

// TestHUDStats_HealthFalls drives the health-fall check on both sides of maxHealth: a fall that starts
// above it is over-heal decay and needs no hit; a fall that starts at or below it needs one, whatever
// came before it.
func TestHUDStats_HealthFalls(t *testing.T) {
	alive := func(health, maxHealth int) dissect.TimelineHealthSample {
		return dissect.TimelineHealthSample{Player: "p", Health: health, MaxHealth: maxHealth, State: "alive"}
	}
	cases := []struct {
		name      string
		samples   []dissect.TimelineHealthSample
		hits      int
		unhit     bool // the player is reported
		overHeals int
	}{
		{"no fall", []dissect.TimelineHealthSample{alive(100, 100), alive(100, 100), alive(120, 100)}, 0, false, 0},
		{"fall from maxHealth", []dissect.TimelineHealthSample{alive(100, 100), alive(99, 100)}, 0, true, 0},
		{"fall from below maxHealth", []dissect.TimelineHealthSample{alive(60, 100), alive(40, 100)}, 0, true, 0},
		{"fall from one above maxHealth", []dissect.TimelineHealthSample{alive(101, 100), alive(100, 100)}, 0, false, 1},
		{"decay from over-heal to maxHealth", []dissect.TimelineHealthSample{alive(100, 100), alive(130, 100), alive(120, 100), alive(110, 100), alive(100, 100)}, 0, false, 3},
		{"decay, then a fall from maxHealth", []dissect.TimelineHealthSample{alive(120, 100), alive(100, 100), alive(90, 100)}, 0, true, 1},
		{"fall from maxHealth before over-heal", []dissect.TimelineHealthSample{alive(100, 100), alive(80, 100), alive(130, 100), alive(120, 100)}, 0, true, 1},
		{"maxHealth of the starting sample", []dissect.TimelineHealthSample{alive(120, 120), alive(110, 100)}, 0, true, 0},
		{"fall from maxHealth with a hit", []dissect.TimelineHealthSample{alive(100, 100), alive(65, 100)}, 1, false, 0},
		{"death keeping health", []dissect.TimelineHealthSample{alive(100, 100), alive(65, 100),
			{Player: "p", Health: 65, MaxHealth: 100, State: "dead"}}, 0, true, 0},
	}
	for _, c := range cases {
		stats := []dissect.PlayerRoundStats{{HUD: &dissect.PlayerHUDStats{HitsTaken: c.hits}}}
		unhit, overHeal := unhitFalls(c.samples, map[string]int{"p": 0}, stats)
		if (len(unhit) == 1) != c.unhit || len(unhit) > 1 || overHeal != c.overHeals {
			t.Errorf("%s: players %v, %d falls from above maxHealth; want reported %v, %d", c.name, unhit, overHeal, c.unhit, c.overHeals)
		}
	}
	// A player with no hud row has no hit counted.
	if unhit, _ := unhitFalls([]dissect.TimelineHealthSample{alive(100, 100), alive(50, 100)}, map[string]int{"p": 0}, []dissect.PlayerRoundStats{{}}); len(unhit) != 1 {
		t.Errorf("no hud row: players %v, want P1 reported", unhit)
	}
}

// TestHUDStats_ResultCensus: the census keys each code by role, and the winner's by winCondition and
// a completed plant in the feed, so one code seen beside two outcomes stays two rows; the rule
// checks report a missing code, a loser not at 2 and a winner outside 3 to 5.
func TestHUDStats_ResultCensus(t *testing.T) {
	code := func(c int) *int { return &c }
	plant := []dissect.MatchUpdate{{Type: dissect.Kill}, {Type: dissect.DefuserPlantComplete}}
	rounds := []struct {
		teams []dissect.Team
		feed  []dissect.MatchUpdate
	}{
		{[]dissect.Team{{Role: dissect.Defense, ResultCode: code(2)}, {Won: true, Role: dissect.Attack, WinCondition: dissect.KilledOpponents, ResultCode: code(4)}}, plant},
		{[]dissect.Team{{Won: true, Role: dissect.Defense, WinCondition: dissect.DisabledDefuser, ResultCode: code(4)}, {Role: dissect.Attack, ResultCode: code(2)}}, plant},
		{[]dissect.Team{{Won: true, Role: dissect.Defense, WinCondition: dissect.Time, ResultCode: code(5)}, {Role: dissect.Attack, ResultCode: code(2)}}, nil},
		{[]dissect.Team{{Won: true, Role: dissect.Defense, WinCondition: dissect.KilledOpponents, ResultCode: code(5)}, {Role: dissect.Attack, ResultCode: code(2)}}, nil},
	}
	codes, census := map[string]int{}, map[string]int{}
	for k, r := range rounds {
		c, s, problems := resultCodes(r.teams, r.feed)
		if len(problems) != 0 {
			t.Errorf("round %d: %v, want no problem", k+1, problems)
		}
		for key, n := range c {
			codes[key] += n
		}
		for key, n := range s {
			census[key] += n
		}
	}
	wantCodes := map[string]int{"won 4": 2, "won 5": 2, "lost 2": 4}
	wantCensus := map[string]int{
		"won 4 Attack KilledOpponents plant": 1, "won 4 Defense DisabledDefuser plant": 1,
		"won 5 Defense Time no plant": 1, "won 5 Defense KilledOpponents no plant": 1,
		"lost 2 Defense": 1, "lost 2 Attack": 3,
	}
	if counts(codes) != counts(wantCodes) {
		t.Errorf("codes %s, want %s", counts(codes), counts(wantCodes))
	}
	if counts(census) != counts(wantCensus) {
		t.Errorf("census %s, want %s", counts(census), counts(wantCensus))
	}
	_, _, problems := resultCodes([]dissect.Team{{ResultCode: code(3)}, {Won: true, ResultCode: code(6)}, {Won: true}}, nil)
	want := []string{"team 0 lost with code 3", "team 1 won with code 6", "team 2 has no resultCode"}
	if strings.Join(problems, "; ") != strings.Join(want, "; ") {
		t.Errorf("problems %q, want %q", problems, want)
	}
}
