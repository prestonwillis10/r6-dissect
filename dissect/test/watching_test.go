package test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// watchRoles returns each player's team role, by username.
func watchRoles(r *dissect.Reader) map[string]dissect.TeamRole {
	out := map[string]dissect.TeamRole{}
	for _, p := range r.Header.Players {
		out[p.Username] = r.Header.Teams[p.TeamIndex].Role
	}
	return out
}

// watchDeathTicks returns each player's death tick, as Reader.isDead counts a death.
func watchDeathTicks(tl *dissect.Timeline) map[string]uint32 {
	out := map[string]uint32{}
	for _, e := range tl.Events {
		name := ""
		switch e.Type {
		case dissect.Kill:
			name = e.Target
		case dissect.Death:
			name = e.Actor
		default:
			continue
		}
		if t, seen := out[name]; !seen || e.Tick < t {
			out[name] = e.Tick
		}
	}
	return out
}

// watchPhase returns the first clock phase of kind ph.
func watchPhase(tl *dissect.Timeline, ph dissect.RoundPhase) (dissect.TimelinePhase, bool) {
	for _, p := range tl.Clock.Phases {
		if p.Phase == ph {
			return p, true
		}
	}
	return dissect.TimelinePhase{}, false
}

func TestTimeline_Watching(t *testing.T) {
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), withFile(path, func(f *os.File, t *testing.T) {
			r, tl, err := readWithTimeline(t, f)
			if err != nil {
				t.Fatal(err)
			}
			w := tl.Watching
			if w == nil {
				t.Fatal("no watching key")
			}
			if len(w.Totals) != 10 {
				t.Fatalf("%d totals, want 10", len(w.Totals))
			}
			if tl.Clock.End == nil {
				t.Fatal("no clock end")
			}
			prep, okPrep := watchPhase(tl, dissect.PrepPhase)
			action, okAction := watchPhase(tl, dissect.ActionPhase)
			if !okPrep || !okAction || prep.TimeSeconds == nil {
				t.Fatalf("phases %+v", tl.Clock.Phases)
			}
			own := map[string]string{} // character entity → owner
			for _, e := range tl.Entities {
				if e.Kind == "character" {
					own[e.ID] = e.Owner
				}
			}
			spans := map[string]float64{}
			for _, s := range w.Sessions {
				if s.Entity == (wire.Handle{}).String() || own[s.Entity] == s.Player {
					t.Errorf("session on its own character or null: %+v", s)
				}
				if s.StartTick >= s.EndTick || s.EndTick > tl.Clock.End.Tick {
					t.Errorf("session ticks %d..%d, end %d", s.StartTick, s.EndTick, tl.Clock.End.Tick)
				}
				if s.StartSeconds == nil || s.EndSeconds == nil {
					t.Fatalf("session without seconds: %+v", s)
				}
				if d := *s.EndSeconds - max(*s.StartSeconds, *prep.TimeSeconds); d > 0 {
					spans[s.Player] += d
				}
			}
			roles := watchRoles(r)
			deaths := watchDeathTicks(tl)
			for _, tot := range w.Totals {
				sum := tot.PrepSeconds + tot.ActionSeconds + tot.AfterDeathSeconds
				if math.Abs(sum-spans[tot.Player]) > 0.001 {
					t.Errorf("player totals %.4f, spans after Prep %.4f", sum, spans[tot.Player])
				}
				death, dead := deaths[tot.Player]
				switch roles[tot.Player] {
				case dissect.Attack:
					if (!dead || death >= action.Tick) && tot.PrepSeconds < 22.5 {
						t.Errorf("an attacker alive at Action has prepSeconds %.3f", tot.PrepSeconds)
					}
				case dissect.Defense:
					if tot.PrepSeconds >= 22.5 {
						t.Errorf("a defender has prepSeconds %.3f", tot.PrepSeconds)
					}
				default:
					t.Errorf("a player without a role")
				}
			}
			t.Logf("%d sessions", len(w.Sessions))

			// The round JSON is the one a read without the timeline gives.
			if _, err := f.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			plain, err := dissect.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := plain.Read(); !dissect.Ok(err) {
				t.Fatal(err)
			}
			a, errA := json.Marshal(r.Output())
			b, errB := json.Marshal(plain.Output())
			if errA != nil || errB != nil || !bytes.Equal(a, b) {
				t.Errorf("round JSON with the timeline differs from the plain read (%v %v)", errA, errB)
			}
		}))
	}
}

// TestWatching_Local checks the watching key and the Controller fields it reads on uncommitted match
// folders. Set R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'.
func TestWatching_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var (
		rounds, watching, entries, parsedEntries, elements  int
		angles, badAngles, observed, nullObserved, noEntity int
		spectated, spectatedHeader                          int
		ownBody, otherBody, ownSessions                     int
		sessions, afterDeath                                [2]int // attackers, defenders
		prepAttackers, prepAttackersOver, prepDefendersOver int
		prepDefenders, prepDefendersZero                    int
		prepAttackerSeconds                                 []float64
		actionAliveAtk, actionAliveDef                      []float64
	)
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in a folder of R6_DISSECT_REPLAY_DIRS")
		}
		sort.Strings(files)
		for _, file := range files {
			rounds++
			name := filepath.Base(file)
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			r, err := dissect.NewReader(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			b := r.Data()
			r.EnableTimeline()
			if err := r.Read(); !dissect.Ok(err) {
				t.Fatalf("%s: %v", name, err)
			}
			tl, err := r.Timeline()
			if err != nil {
				t.Errorf("%s: timeline: %v", name, err)
				continue
			}

			// The Controller channel: every entry parses; every angle is within ±π; every observed
			// entity has an Entity record.
			lay, err := wire.Walk(b)
			if err != nil {
				t.Fatalf("%s: Walk: %v", name, err)
			}
			c, _ := lay.Channel("Controller")
			stream := make([][]byte, len(c.Envelopes))
			for i, e := range c.Envelopes {
				stream[i] = e.Payload
			}
			controllerLayout, ok := wire.DetectControllerLayout(stream)
			if !ok {
				t.Errorf("%s: no Controller layout detected", name)
				continue
			}
			pre, _ := wire.ParsePrelude(b)
			if rows, ok := wire.ParseRegistry(raw); ok {
				pre = pre.WithRegistry(rows)
			}
			ents := map[wire.Handle]bool{}
			add := func(g wire.Group) error {
				for _, rec := range g.Records {
					ents[rec.Entity] = true
				}
				return nil
			}
			if _, err := wire.DecodeMovement(b, lay, add); err != nil {
				t.Fatal(err)
			}
			if p, _, ok := pre.ChannelPayload(b, lay, "Entity"); ok {
				if g, ok := wire.ParseGroup(wire.Envelope{Payload: p}); ok {
					_ = add(g)
				}
			}
			accounts := map[uint64]bool{}
			owner := map[uint64]string{} // account → username
			for _, p := range r.Header.Players {
				accounts[p.ID] = true
				owner[p.ID] = p.Username
			}
			own := map[string]string{} // character entity → owner
			for _, e := range tl.Entities {
				if e.Kind == "character" {
					own[e.ID] = e.Owner
				}
			}
			var payloads [][]byte
			if p, _, ok := pre.ChannelPayload(b, lay, "Controller"); ok {
				payloads = append(payloads, p)
			} else {
				t.Errorf("%s: no Controller prelude block", name)
			}
			for i, p := range stream {
				if len(p) == 0 {
					continue
				}
				entries++
				if _, ok := wire.ParseControllerEntry(p, controllerLayout); ok {
					parsedEntries++
				} else {
					t.Errorf("%s: stream entry %d does not parse", name, i)
				}
				payloads = append(payloads, p)
			}
			for _, p := range payloads {
				els, ok := wire.ParseControllerEntry(p, controllerLayout)
				if !ok {
					continue
				}
				for _, e := range els {
					elements++
					if e.HasAngles {
						angles++
						if math.IsNaN(float64(e.Yaw)) || math.IsNaN(float64(e.Pitch)) ||
							math.Abs(float64(e.Yaw)) > math.Pi || math.Abs(float64(e.Pitch)) > math.Pi {
							badAngles++
						}
					}
					if e.HasSpectated {
						spectated++
						if accounts[e.Spectated] {
							spectatedHeader++
						}
					}
					if e.HasObserved {
						if e.Observed.IsNull() {
							nullObserved++
						} else {
							observed++
							if !ents[e.Observed] {
								noEntity++
							}
							if o, isChar := own[e.Observed.String()]; isChar {
								if o == owner[e.Account] {
									ownBody++
								} else {
									otherBody++
								}
							}
						}
					}
				}
			}

			w := tl.Watching
			if w == nil {
				t.Errorf("%s: no watching key", name)
				continue
			}
			watching++
			prep, okPrep := watchPhase(tl, dissect.PrepPhase)
			action, okAction := watchPhase(tl, dissect.ActionPhase)
			if !okPrep || !okAction || prep.TimeSeconds == nil || action.TimeSeconds == nil {
				t.Errorf("%s: phases %+v", name, tl.Clock.Phases)
				continue
			}
			prepLen := *action.TimeSeconds - *prep.TimeSeconds
			roles := watchRoles(r)
			deaths := watchDeathTicks(tl)
			for _, s := range w.Sessions {
				if own[s.Entity] == s.Player {
					ownSessions++
				}
				side := 0
				if roles[s.Player] == dissect.Defense {
					side = 1
				}
				sessions[side]++
				if s.AfterDeath {
					afterDeath[side]++
				}
			}
			for _, tot := range w.Totals {
				death, dead := deaths[tot.Player]
				if dead && death < action.Tick {
					continue
				}
				frac := tot.PrepSeconds / prepLen
				switch roles[tot.Player] {
				case dissect.Attack:
					prepAttackers++
					prepAttackerSeconds = append(prepAttackerSeconds, tot.PrepSeconds)
					if frac > 0.5 {
						prepAttackersOver++
					}
					if tot.ActionSeconds > 0 {
						actionAliveAtk = append(actionAliveAtk, tot.ActionSeconds)
					}
				case dissect.Defense:
					prepDefenders++
					if frac > 0.5 {
						prepDefendersOver++
					}
					if tot.PrepSeconds == 0 {
						prepDefendersZero++
					}
					if tot.ActionSeconds > 0 {
						actionAliveDef = append(actionAliveDef, tot.ActionSeconds)
					}
				}
			}
		}
	}
	medianOf := func(v []float64) float64 {
		if len(v) == 0 {
			return math.NaN()
		}
		s := append([]float64(nil), v...)
		sort.Float64s(s)
		if len(s)%2 == 1 {
			return s[len(s)/2]
		}
		return (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	maxOf := func(v []float64) float64 {
		m := math.NaN()
		for _, x := range v {
			if math.IsNaN(m) || x > m {
				m = x
			}
		}
		return m
	}
	minOf := func(v []float64) float64 {
		m := math.NaN()
		for _, x := range v {
			if math.IsNaN(m) || x < m {
				m = x
			}
		}
		return m
	}
	medPrep := medianOf(prepAttackerSeconds)
	t.Logf("rounds %d, watching %d; Controller entries %d of %d parse, %d elements", rounds, watching, parsedEntries, entries, elements)
	t.Logf("angles %d (%d outside ±π); observed %d non-null, %d null, %d without an Entity record; spectated %d, %d a header account",
		angles, badAngles, observed, nullObserved, noEntity, spectated, spectatedHeader)
	t.Logf("observed characters: %d the player's own, %d another player's; sessions on the own character %d", ownBody, otherBody, ownSessions)
	t.Logf("sessions: attackers %d (%d after death), defenders %d (%d after death)", sessions[0], afterDeath[0], sessions[1], afterDeath[1])
	t.Logf("prep, alive attackers: %d of %d above 0.5, median %.3f s (%.3f–%.3f)", prepAttackersOver, prepAttackers, medPrep,
		minOf(prepAttackerSeconds), maxOf(prepAttackerSeconds))
	t.Logf("prep, alive defenders: %d of %d above 0.5, %d exactly 0", prepDefendersOver, prepDefenders, prepDefendersZero)
	t.Logf("action, alive, device time: attackers %d (median %.1f s, max %.1f), defenders %d (median %.1f s, max %.1f)",
		len(actionAliveAtk), medianOf(actionAliveAtk), maxOf(actionAliveAtk), len(actionAliveDef), medianOf(actionAliveDef), maxOf(actionAliveDef))

	if rounds == 0 {
		t.Fatal("no rounds")
	}
	if parsedEntries != entries || entries == 0 {
		t.Errorf("%d of %d Controller entries parse, want all", parsedEntries, entries)
	}
	if watching != rounds {
		t.Errorf("watching on %d of %d rounds, want all", watching, rounds)
	}
	if prepAttackers == 0 || prepAttackersOver != prepAttackers {
		t.Errorf("%d of %d alive attackers above 0.5 of prep, want all", prepAttackersOver, prepAttackers)
	}
	if !(medPrep >= 44 && medPrep <= 45.1) {
		t.Errorf("median prep device time of alive attackers %.3f s, want 44–45.1", medPrep)
	}
	if prepDefendersOver != 0 {
		t.Errorf("%d alive defenders above 0.5 of prep, want none", prepDefendersOver)
	}
	if noEntity != 0 || observed == 0 {
		t.Errorf("%d of %d observed entities without an Entity record, want none", noEntity, observed)
	}
	if ownSessions != 0 {
		t.Errorf("%d sessions on the player's own character, want none (%d such elements)", ownSessions, ownBody)
	}
	if badAngles != 0 || angles == 0 {
		t.Errorf("%d of %d angle pairs outside ±π, want none", badAngles, angles)
	}
}
