package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
	"github.com/rs/zerolog"
)

func init() {
	register("timebase", (*lab).timebase)
}

type worldLine struct {
	Tick       uint32  `json:"tick"`
	DurationMs *uint32 `json:"durationMs,omitempty"`
	Round      *uint8  `json:"round,omitempty"`
	Phase      *uint16 `json:"phase,omitempty"`
}

// timebaseLine is the one line timebase prints. The table fields are absent when the file has no
// version-8 frame time table in its prefix.
type timebaseLine struct {
	Container      uint32      `json:"container"` // version after "dissect\0" (file prefix, else the decompressed buffer); 0 when neither has it
	Table          bool        `json:"table"`
	Frames         int         `json:"frames,omitempty"`
	FirstFrame     *uint32     `json:"firstFrame,omitempty"`
	LastFrame      *uint32     `json:"lastFrame,omitempty"`
	SpanSeconds    *float64    `json:"spanSeconds,omitempty"`
	TicksPerSecond *float64    `json:"ticksPerSecond,omitempty"` // (frames − 1) / span, two decimals
	LastTick       uint32      `json:"lastTick"`                 // highest envelope tick in the walked buffer
	TicksOutside   int         `json:"ticksOutside"`             // envelopes whose tick is not in the table (0 without a table)
	WalkError      string      `json:"walkError,omitempty"`      // wire.Walk failed: no ticks and no World entries
	WorldEntries   int         `json:"worldEntries"`
	WorldParsed    int         `json:"worldParsed"`
	World          []worldLine `json:"world"`
}

// containerVersion returns the u32 after "dissect\0" at the start of b.
func containerVersion(b []byte) (uint32, bool) {
	if len(b) < 12 || !bytes.HasPrefix(b, []byte("dissect\x00")) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b[8:]), true
}

func (l *lab) timebase(args []string) error {
	path, err := l.parse("timebase", args, nil)
	if err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return usageError("dissect-lab works on one round file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	zerolog.SetGlobalLevel(zerolog.Disabled)
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	b := r.Data()
	line := timebaseLine{World: []worldLine{}}
	// Older layouts (Y8) do not walk; the table and the container version are still reported.
	lay, err := wire.Walk(b)
	if err != nil {
		line.WalkError = err.Error()
	}
	if v, ok := containerVersion(raw); ok {
		line.Container = v
	} else if v, ok := containerVersion(b); ok {
		line.Container = v
	}
	first, seconds, ok := dissect.ParseFrameTable(raw)
	if ok {
		last := first + uint32(len(seconds)) - 1
		span := seconds[len(seconds)-1] - seconds[0]
		line.Table, line.Frames, line.FirstFrame, line.LastFrame, line.SpanSeconds = true, len(seconds), &first, &last, &span
		if span > 0 {
			tps := math.Round(float64(len(seconds)-1)/span*100) / 100
			line.TicksPerSecond = &tps
		}
	}
	for _, c := range lay.Channels {
		for _, e := range c.Envelopes {
			line.LastTick = max(line.LastTick, e.Tick)
			if ok && (e.Tick < first || uint64(e.Tick-first) >= uint64(len(seconds))) {
				line.TicksOutside++
			}
		}
	}
	events, entries, parsed := wire.WorldEvents(lay)
	line.WorldEntries, line.WorldParsed = entries, parsed
	for _, ev := range events {
		w := worldLine{Tick: ev.Tick}
		if ev.HasDuration {
			w.DurationMs = &ev.DurationMs
		}
		if ev.HasRound {
			w.Round = &ev.Round
		}
		if ev.HasPhase {
			w.Phase = &ev.Phase
		}
		line.World = append(line.World, w)
	}
	return l.emit(line)
}
