package test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// chanPairWindow is dissect's chanPairWindowTicks: the test pairs channel records with our events
// the way the attribution step does.
const chanPairWindow = 250

// chanRound is one round read with the timeline on, with its Timeline channel.
type chanRound struct {
	r                *dissect.Reader
	tl               *dissect.Timeline
	events           []wire.ChanEvent
	entries, parsed  int
	pnum             map[uint64]string // account → "P1".."P10"
	name             map[uint64]string // account → username
	pnumOf           map[string]string // username → "P1".."P10"
	timelineErrorMsg string
}

func readChanRound(t *testing.T, file string) chanRound {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	r.EnableTimeline()
	b := r.Data()
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatalf("%s: %v", file, err)
	}
	c := chanRound{r: r, pnum: map[uint64]string{}, name: map[uint64]string{}, pnumOf: map[string]string{}}
	for i, p := range r.Header.Players {
		pn := fmt.Sprintf("P%d", i+1)
		if _, dup := c.pnum[p.ID]; !dup && p.ID != 0 {
			c.pnum[p.ID], c.name[p.ID] = pn, p.Username
		}
		c.pnumOf[p.Username] = pn
	}
	if l, err := wire.Walk(b); err == nil {
		c.events, c.entries, c.parsed = wire.TimelineEvents(l)
	}
	if c.tl, err = r.Timeline(); err != nil {
		c.timelineErrorMsg = err.Error()
	}
	return c
}

// pairByTarget pairs each channel event of kinds, in tick order, with the nearest timeline event
// of typ not yet taken whose target is the channel target, within chanPairWindow ticks; -1 when
// none. same(e, ev) further restricts the candidates when it is not nil.
func (c chanRound) pairByTarget(kinds map[wire.ChanEventKind]bool, typ dissect.MatchUpdateType,
	same func(wire.ChanEvent, dissect.TimelineEvent) bool) map[int]int {
	out := map[int]int{}
	taken := map[int]bool{}
	for i, e := range c.events { // sorted by tick
		if !kinds[e.Kind] {
			continue
		}
		out[i] = -1
		best, bestDist := -1, uint32(0)
		for j, ev := range c.tl.Events {
			if taken[j] || ev.Type != typ || (same == nil && ev.Target != c.name[e.Target]) || (same != nil && !same(e, ev)) {
				continue
			}
			dist := ev.Tick - e.Tick
			if ev.Tick < e.Tick {
				dist = e.Tick - ev.Tick
			}
			if dist <= chanPairWindow && (best < 0 || dist < bestDist) {
				best, bestDist = j, dist
			}
		}
		if best >= 0 {
			taken[best] = true
			out[i] = best
		}
	}
	return out
}

// fallbackDowner is the name resolveHealthEvents gives the DBNO at feedback index i, recomputed from
// the events the attribution step does not change: the killer of the next Kill of the target, or ""
// when a DBNO or Revive of the target or the target's Death comes first.
func fallbackDowner(fb []dissect.MatchUpdate, i int) string {
	d := fb[i]
	for _, u := range fb[i+1:] {
		switch {
		case (u.Type == dissect.DBNO || u.Type == dissect.Revive) && u.Target == d.Target:
			return ""
		case u.Type == dissect.Kill && u.Target == d.Target:
			return u.Username
		case u.Type == dissect.Death && u.Username == d.Target:
			return ""
		}
	}
	return ""
}

// TestSelfDownTeamKill_Local checks uncommitted rounds for a DBNO whose downer is the downed player:
// it is not a team kill, so the round feedback has TeamKill false and the timeline event has no
// teamKill key. Set R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. Failures name
// a round by its folder and file position, not by its file name.
func TestSelfDownTeamKill_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var rounds, timelines, downs, selfDowns, teamDowns, timelineDowns, timelineSelfDowns, timelineTeamDowns int
	for m, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in folder %d", m+1)
		}
		sort.Strings(files)
		for n, file := range files {
			where := fmt.Sprintf("folder %d, round file %d", m+1, n+1)
			f, err := os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			r, err := dissect.NewReader(f)
			if err != nil {
				f.Close()
				t.Fatalf("%s: %v", where, err)
			}
			r.EnableTimeline()
			err = r.Read()
			f.Close()
			if !dissect.Ok(err) {
				t.Fatalf("%s: %v", where, err)
			}
			rounds++
			for i, u := range r.MatchFeedback {
				if u.Type != dissect.DBNO {
					continue
				}
				downs++
				switch {
				case u.Username != "" && u.Username == u.Target:
					selfDowns++
					if u.TeamKill {
						t.Errorf("%s: feedback event %d, a self-down, is marked teamKill", where, i)
					}
				case u.TeamKill:
					teamDowns++
				}
			}
			tl, err := r.Timeline()
			if err != nil {
				continue
			}
			timelines++
			for _, e := range tl.Events {
				if e.Type != dissect.DBNO {
					continue
				}
				timelineDowns++
				_, tk := e.Data["teamKill"]
				switch {
				case e.Actor != "" && e.Actor == e.Target:
					timelineSelfDowns++
					if tk {
						t.Errorf("%s: timeline event %d, a self-down, carries teamKill", where, e.Seq)
					}
				case tk:
					timelineTeamDowns++
				}
			}
		}
	}
	t.Logf("rounds %d: DBNO %d, self-downs %d, teamKill on another player's down %d", rounds, downs, selfDowns, teamDowns)
	t.Logf("timelines %d: DBNO %d, self-downs %d, teamKill on another player's down %d", timelines, timelineDowns, timelineSelfDowns, timelineTeamDowns)
}

// TestChanEvents_Local reads the Timeline channel of uncommitted rounds. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. It fails when an entry of a
// round of build Y11S2 or later does not parse, when a channel down or revive has no event of ours,
// when an event paired with a channel record names another player after the attribution step, or
// when a figure falls below the floor measured on our 42 rounds.
func TestChanEvents_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var rounds, gated, entries, parsed int
	var kills, selfKills, suicides, killsPaired, killsSame, selfPaired int
	var downs, downsPaired, downsChanged, downsAgree, revives, revivesPaired, revivesSelf, revivesAgree int
	var changes []string
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			name := filepath.Base(file)
			c := readChanRound(t, file)
			rounds++
			if c.r.Header.CodeVersion < dissect.Y11S2 {
				t.Logf("%s: code version %d, %d of %d entries parse", name, c.r.Header.CodeVersion, c.parsed, c.entries)
				continue
			}
			gated++
			entries += c.entries
			parsed += c.parsed
			t.Logf("%s: %d of %d entries parse, %d events", name, c.parsed, c.entries, len(c.events))
			if c.entries == 0 || c.parsed != c.entries {
				t.Errorf("%s: %d of %d entries parse", name, c.parsed, c.entries)
				continue
			}
			if c.tl == nil {
				t.Errorf("%s: no timeline: %s", name, c.timelineErrorMsg)
				continue
			}
			for _, e := range c.events {
				for _, a := range []uint64{e.Actor, e.Target} {
					if _, ok := c.pnum[a]; a != 0 && !ok {
						t.Errorf("%s: %+v names an account that is not a header player", name, e)
					}
				}
			}

			// Kills: the channel's against our Kill events (and its self-kills against our Death events).
			isSelf := func(e wire.ChanEvent) bool { return e.Kind == wire.ChanSuicide || e.Actor == e.Target }
			killPairs := c.pairByTarget(map[wire.ChanEventKind]bool{wire.ChanKill: true, wire.ChanTeamKill: true}, dissect.Kill,
				func(e wire.ChanEvent, ev dissect.TimelineEvent) bool {
					return !isSelf(e) && ev.Target == c.name[e.Target]
				})
			selfPairs := c.pairByTarget(map[wire.ChanEventKind]bool{wire.ChanKill: true, wire.ChanTeamKill: true, wire.ChanSuicide: true}, dissect.Death,
				func(e wire.ChanEvent, ev dissect.TimelineEvent) bool {
					return isSelf(e) && ev.Actor == c.name[e.Target]
				})
			for i, e := range c.events {
				switch {
				case e.Kind == wire.ChanSuicide:
					suicides++
					if selfPairs[i] >= 0 {
						selfPaired++
					}
				case (e.Kind == wire.ChanKill || e.Kind == wire.ChanTeamKill) && e.Actor == e.Target:
					kills++
					selfKills++
					if selfPairs[i] >= 0 {
						selfPaired++
					}
				case e.Kind == wire.ChanKill || e.Kind == wire.ChanTeamKill:
					kills++
					if j := killPairs[i]; j >= 0 {
						killsPaired++
						if c.tl.Events[j].Actor == c.name[e.Actor] {
							killsSame++
						}
					}
				}
			}

			// Downs and revives: after the step, the paired event names the channel's actor.
			downPairs := c.pairByTarget(map[wire.ChanEventKind]bool{wire.ChanDown: true}, dissect.DBNO, nil)
			revivePairs := c.pairByTarget(map[wire.ChanEventKind]bool{wire.ChanRevive: true}, dissect.Revive, nil)
			for i, e := range c.events {
				switch e.Kind {
				case wire.ChanDown:
					downs++
					j := downPairs[i]
					if j < 0 {
						t.Errorf("%s: channel down at tick %d of %s by %s has no DBNO", name, e.Tick, c.pnum[e.Target], c.pnum[e.Actor])
						continue
					}
					downsPaired++
					ev := c.tl.Events[j]
					if ev.Actor == c.name[e.Actor] {
						downsAgree++
					} else {
						t.Errorf("%s: DBNO at tick %d of %s names %q, the channel %s", name, ev.Tick, c.pnum[e.Target], c.pnumOf[ev.Actor], c.pnum[e.Actor])
					}
					if old := fallbackDowner(c.r.MatchFeedback, ev.Seq); old != c.name[e.Actor] {
						downsChanged++
						was := "-"
						if old != "" {
							was = c.pnumOf[old]
						}
						changes = append(changes, fmt.Sprintf("%s, %d, %s, %s, %s", name, e.Tick, c.pnum[e.Target], was, c.pnum[e.Actor]))
					}
				case wire.ChanRevive:
					revives++
					if e.Actor == e.Target {
						revivesSelf++
					}
					j := revivePairs[i]
					if j < 0 {
						t.Errorf("%s: channel revive at tick %d of %s has no Revive", name, e.Tick, c.pnum[e.Target])
						continue
					}
					revivesPaired++
					if ev := c.tl.Events[j]; ev.Actor == c.name[e.Actor] {
						revivesAgree++
					} else {
						t.Errorf("%s: Revive at tick %d of %s names %q, the channel %s", name, ev.Tick, c.pnum[e.Target], c.pnumOf[ev.Actor], c.pnum[e.Actor])
					}
				}
			}
		}
	}
	t.Logf("rounds %d (%d of build Y11S2 or later); entries %d, parsed %d", rounds, gated, entries, parsed)
	t.Logf("kill and team-kill records %d (actor equal to target %d), kind-3 suicides %d; others paired with our Kill %d, same killer %d; self-kills and suicides paired with our Death %d",
		kills, selfKills, suicides, killsPaired, killsSame, selfPaired)
	t.Logf("downs %d, paired %d, agree after the step %d, changed by the step %d", downs, downsPaired, downsAgree, downsChanged)
	t.Logf("revives %d (self %d), paired %d, agree after the step %d", revives, revivesSelf, revivesPaired, revivesAgree)
	t.Logf("changes (round, tick, target, old attacker, new attacker):")
	for _, ch := range changes {
		t.Log("  " + ch)
	}
	// Floors measured on our 42 rounds.
	for _, f := range []struct {
		what      string
		got, want int
	}{
		{"entries", entries, 283},
		{"parsed entries", parsed, 283},
		{"kill and team-kill records", kills, 316},
		{"self-kills", selfKills, 2},
		{"self-kills with our Death", selfPaired, 2},
		{"kills naming our killer", killsSame, 308},
		{"downs", downs, 67},
		{"revives", revives, 3},
		{"self-revives", revivesSelf, 1},
		{"downs changed by the step", downsChanged, 6},
	} {
		if f.got < f.want {
			t.Errorf("%s: %d, floor %d", f.what, f.got, f.want)
		}
	}
}
