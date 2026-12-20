package main

import (
	"encoding/binary"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

// ctlObserved is a Controller entry in the Y11S2 layout with one element: the account looking through
// the handle (flags 0x0100).
func ctlObserved(account uint64, observed wire.Handle) []byte {
	out := []byte{1}
	out = binary.LittleEndian.AppendUint64(out, account)
	out = binary.LittleEndian.AppendUint16(out, 0x0100)
	return append(out, observed[:]...)
}

// TestControllerEntries_PreludeTick checks the tick the Controller prelude entry is read at: the first
// frame of its registry row, which real Controller fixtures all have at 0.
func TestControllerEntries_PreludeTick(t *testing.T) {
	hud := []byte{0xff, 0xff, 0xff}
	obs := wire.Handle{0xa1, 0, 0, 0, 0, 0, 0, 0x10}
	prelude := ctlObserved(101, obs)
	b := append(append([]byte{}, hud...), prelude...)
	pre := wire.Prelude{Blocks: []wire.PreludeBlock{
		{Start: 0, End: len(hud)},
		{Start: len(hud), End: len(b)},
	}}
	link := wire.ControllerLink{Detected: true, Layout: wire.ControllerY11S2, PreludeBlock: 1}
	stream := []wire.Envelope{
		{Tick: 10, Payload: ctlObserved(101, wire.Handle{})},
		{Tick: 15}, // empty: skipped
		{Tick: 20, Payload: ctlObserved(102, obs)},
	}
	rows := func(controllerFirst uint32) []wire.RegistryRow {
		return []wire.RegistryRow{{Kind: "HUD"}, {Kind: "Controller", First: controllerFirst}}
	}

	cases := []struct {
		name     string
		registry []wire.RegistryRow
		link     wire.ControllerLink
		want     []uint32 // the tick of each entry
	}{
		{"opens mid-round", rows(412), link, []uint32{412, 10, 20}},
		{"opens at the start", rows(0), link, []uint32{0, 10, 20}},
		{"no registry", nil, link, []uint32{0, 10, 20}},
		{"row of another channel", []wire.RegistryRow{{Kind: "HUD"}, {Kind: "Entity", First: 412}}, link, []uint32{0, 10, 20}},
		{"registry shorter than the block index", rows(412)[:1], link, []uint32{0, 10, 20}},
		{"no prelude entry", rows(412), wire.ControllerLink{Detected: true, Layout: wire.ControllerY11S2, PreludeBlock: -1}, []uint32{10, 20}},
		{"layout not detected", rows(412), wire.ControllerLink{PreludeBlock: 1}, nil},
	}
	for _, tc := range cases {
		p := pre
		p.Registry = tc.registry
		got := controllerEntries(b, p, tc.link, stream)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %d entries, want %d", tc.name, len(got), len(tc.want))
			continue
		}
		for i, en := range got {
			if en.tick != tc.want[i] {
				t.Errorf("%s: entry %d at tick %d, want %d", tc.name, i, en.tick, tc.want[i])
			}
			if len(en.els) != 1 {
				t.Errorf("%s: entry %d has %d elements, want 1", tc.name, i, len(en.els))
			}
		}
	}
}
