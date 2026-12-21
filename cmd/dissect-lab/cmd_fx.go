package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("fx", (*lab).fx)
}

// fxWallAssetID is the wall effect of a reinforcement placement (dissect/fx_assets.go).
const fxWallAssetID = "e9e0554d00000000"

// fxNoPositionZ is the z of a position vector that gives no position.
const fxNoPositionZ = -100

// fxLabLife is one effect instance as the lab pairs it: by live instance id, the prelude block first.
type fxLabLife struct {
	tick, end      uint32
	prelude, ended bool
	start          wire.FXStart
	hasPos         bool
	pos            [3]float32
}

// fxLine is one effect instance.
type fxLine struct {
	Tick            uint32   `json:"tick"` // the prelude block's frame for a prelude life
	Prelude         bool     `json:"prelude"`
	Asset           string   `json:"asset"`
	Instance        uint32   `json:"instance"`
	Owner           string   `json:"owner,omitempty"`        // absent when null
	Target          string   `json:"target,omitempty"`       // absent when null
	TargetPlayer    string   `json:"targetPlayer,omitempty"` // P1..P10: the header player the Controller channel ties the target to
	X               *float32 `json:"x,omitempty"`            // x, y, z: the first position given; absent when none (or z = −100)
	Y               *float32 `json:"y,omitempty"`
	Z               *float32 `json:"z,omitempty"`
	EndTick         *uint32  `json:"endTick,omitempty"`
	DurationSeconds *float64 `json:"durationSeconds,omitempty"`
}

// fxSummary counts one round's FX channel, re-read here, beside the sidecar's effects.
type fxSummary struct {
	Entries       int `json:"entries"` // non-empty stream entries
	Parsed        int `json:"parsed"`
	PreludeStarts int `json:"preludeStarts"`
	Starts        int `json:"starts"` // stream starts
	Ends          int `json:"ends"`   // stream ends
	UnknownEnds   int `json:"unknownEnds"`
	Restarts      int `json:"restarts"`
	// From the sidecar: effects.events, effects.hits, the reinforcement start events, those whose
	// object is the owner of a wall effect starting at or after them, and the ticks and seconds from
	// each such start to its wall effect.
	Effects          bool      `json:"effects"`
	Events           int       `json:"events"`
	Hits             int       `json:"hits"`
	WallStarts       int       `json:"wallStarts"`
	WallsPaired      int       `json:"wallsPaired"`
	WallDelayTicks   []uint32  `json:"wallDelayTicks"`
	WallDelaySeconds []float64 `json:"wallDelaySeconds"`
}

// fxAssetLine is one asset's lives in the stream.
type fxAssetLine struct {
	Asset  string   `json:"asset"`
	Kind   string   `json:"kind,omitempty"` // the sidecar's kind, when the asset is in its table
	Starts int      `json:"starts"`
	Ended  int      `json:"ended"`
	P10    *float64 `json:"p10,omitempty"` // lifetime seconds of the ended lives
	P50    *float64 `json:"p50,omitempty"`
	P90    *float64 `json:"p90,omitempty"`
}

// fx prints one line per FX effect instance of the round, prelude block first; --summary prints one
// line of counts; --assets prints one line per asset of the stream. The channel is re-read here with
// wire.ParseFXEntry and paired by live instance id (an end closes the live instance it names; a start
// of a live id takes it over), seconds come from the frame table and target players from the
// Controller channel, so the command cross-checks the dissect effects tracker. Entries that do not
// parse are counted and skipped.
func (l *lab) fx(args []string) error {
	var summary, assets bool
	path, err := l.parse("fx", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the lives")
		fs.BoolVar(&assets, "assets", false, "print one line per asset instead of the lives")
	})
	if err != nil {
		return err
	}
	if summary && assets {
		return usageError("fx takes --summary or --assets, not both")
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	pre, _ := wire.ParsePrelude(b)
	rows, _ := wire.ParseRegistry(raw)
	pre = pre.WithRegistry(rows)
	block, first, ok := pre.ChannelPayload(b, lay, "FX")
	if !ok {
		return fmt.Errorf("%s: no FX prelude block", path)
	}
	c, _ := lay.Channel("FX")
	lives, s, err := fxLabRead(block, first, c.Envelopes)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	tableFirst, table, hasTable := wire.ParseFrameTable(raw)
	seconds := func(tick uint32) (float64, bool) {
		if !hasTable || tick < tableFirst || uint64(tick-tableFirst) >= uint64(len(table)) {
			return 0, false
		}
		return table[tick-tableFirst] - table[0], true
	}
	duration := func(lf fxLabLife) (float64, bool) {
		s0, ok0 := seconds(lf.tick)
		s1, ok1 := seconds(lf.end)
		return s1 - s0, lf.ended && ok0 && ok1
	}

	switch {
	case summary:
		return l.emit(fxSummaryOf(s, lives, tl, seconds))
	case assets:
		return l.fxAssets(lives, tl, duration)
	}

	accounts := make([]uint64, len(r.Header.Players))
	for i, p := range r.Header.Players {
		accounts[i] = p.ID
	}
	link := wire.LinkControllers(b, lay, pre, accounts)
	for _, lf := range lives {
		ln := fxLine{Tick: lf.tick, Prelude: lf.prelude, Asset: lf.start.Asset.String(), Instance: lf.start.Instance}
		if !lf.start.Owner.IsNull() {
			ln.Owner = lf.start.Owner.String()
		}
		if !lf.start.Target.IsNull() {
			ln.Target = lf.start.Target.String()
			if i, ok := link.Characters[lf.start.Target]; ok {
				ln.TargetPlayer = fmt.Sprintf("P%d", i+1)
			}
		}
		if lf.hasPos {
			ln.X, ln.Y, ln.Z = &lf.pos[0], &lf.pos[1], &lf.pos[2]
		}
		if lf.ended {
			end := lf.end
			ln.EndTick = &end
			if d, ok := duration(lf); ok {
				ln.DurationSeconds = &d
			}
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// fxLabRead pairs the FX lives of the prelude block (stamped with first) and the stream. It fails only
// when the prelude block does not parse; a stream entry that does not parse is counted and skipped.
func fxLabRead(block []byte, first uint32, envs []wire.Envelope) ([]fxLabLife, fxSummary, error) {
	var s fxSummary
	var lives []fxLabLife
	live := map[uint32]int{}
	apply := func(tick uint32, prelude bool, e wire.FXEntry) {
		for _, st := range e.Starts {
			if _, on := live[st.Instance]; on {
				s.Restarts++
			}
			if prelude {
				s.PreludeStarts++
			} else {
				s.Starts++
			}
			live[st.Instance] = len(lives)
			lives = append(lives, fxLabLife{tick: tick, prelude: prelude, start: st})
		}
		for _, v := range e.Vectors {
			if i, on := live[v.Instance]; on && v.Param == wire.FXParamPosition && !lives[i].hasPos && v.Value[2] != fxNoPositionZ {
				lives[i].hasPos, lives[i].pos = true, [3]float32{v.Value[0], v.Value[1], v.Value[2]}
			}
		}
		for _, x := range e.Ends {
			if !prelude {
				s.Ends++
			}
			if i, on := live[x.Instance]; on {
				lives[i].end, lives[i].ended = tick, true
				delete(live, x.Instance)
			} else {
				s.UnknownEnds++
			}
		}
	}
	if len(block) > 0 {
		e, ok := wire.ParseFXEntry(block)
		if !ok {
			return nil, s, fmt.Errorf("the FX prelude block does not parse")
		}
		apply(first, true, e)
	}
	for _, env := range envs {
		if len(env.Payload) == 0 {
			continue
		}
		s.Entries++
		if e, ok := wire.ParseFXEntry(env.Payload); ok {
			s.Parsed++
			apply(env.Tick, false, e)
		}
	}
	return lives, s, nil
}

// fxSummaryOf fills the sidecar half of the summary.
func fxSummaryOf(s fxSummary, lives []fxLabLife, tl *dissect.Timeline, seconds func(uint32) (float64, bool)) fxSummary {
	s.WallDelayTicks, s.WallDelaySeconds = []uint32{}, []float64{}
	if tl.Effects != nil {
		s.Effects, s.Events, s.Hits = true, len(tl.Effects.Events), len(tl.Effects.Hits)
	}
	if tl.Reinforcements == nil {
		return s
	}
	walls := map[string][]uint32{} // owner → ticks of its wall effects
	for _, lf := range lives {
		if !lf.prelude && lf.start.Asset.String() == fxWallAssetID && !lf.start.Owner.IsNull() {
			walls[lf.start.Owner.String()] = append(walls[lf.start.Owner.String()], lf.tick)
		}
	}
	for _, e := range tl.Reinforcements.Events {
		if e.Kind != "start" {
			continue
		}
		s.WallStarts++
		for _, wt := range walls[e.Object] {
			if wt < e.Tick {
				continue
			}
			s.WallsPaired++
			s.WallDelayTicks = append(s.WallDelayTicks, wt-e.Tick)
			s0, ok0 := seconds(e.Tick)
			s1, ok1 := seconds(wt)
			if ok0 && ok1 {
				s.WallDelaySeconds = append(s.WallDelaySeconds, s1-s0)
			}
			break
		}
	}
	return s
}

// fxAssets prints one line per asset of the stream, the most started first.
func (l *lab) fxAssets(lives []fxLabLife, tl *dissect.Timeline, duration func(fxLabLife) (float64, bool)) error {
	kinds := map[string]string{}
	if tl.Effects != nil {
		for _, e := range tl.Effects.Events {
			kinds[e.Asset] = e.Kind
		}
	}
	byAsset := map[string]*fxAssetLine{}
	lifetimes := map[string][]float64{}
	var order []string
	for _, lf := range lives {
		if lf.prelude {
			continue
		}
		id := lf.start.Asset.String()
		a, ok := byAsset[id]
		if !ok {
			a = &fxAssetLine{Asset: id, Kind: kinds[id]}
			byAsset[id] = a
			order = append(order, id)
		}
		a.Starts++
		if lf.ended {
			a.Ended++
			if d, ok := duration(lf); ok {
				lifetimes[id] = append(lifetimes[id], d)
			}
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if byAsset[order[i]].Starts != byAsset[order[j]].Starts {
			return byAsset[order[i]].Starts > byAsset[order[j]].Starts
		}
		return order[i] < order[j]
	})
	for _, id := range order {
		a := byAsset[id]
		if d := lifetimes[id]; len(d) > 0 {
			sort.Float64s(d)
			at := func(q float64) *float64 { v := d[int(q*float64(len(d)-1))]; return &v }
			a.P10, a.P50, a.P90 = at(0.1), at(0.5), at(0.9)
		}
		if err := l.emit(a); err != nil {
			return err
		}
	}
	return nil
}
