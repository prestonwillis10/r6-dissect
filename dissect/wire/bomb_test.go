package wire_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var bombTag = [4]byte{0x60, 0x73, 0x85, 0xfe}

// bombRecordPayload builds the 43-byte payload of a bomb's long record.
func bombRecordPayload(x, y, z float32, active bool, slot byte) []byte {
	p := make([]byte, 43)
	p[0], p[1] = 0xC0, 0x1F
	binary.LittleEndian.PutUint32(p[2:], math.Float32bits(x))
	binary.LittleEndian.PutUint32(p[6:], math.Float32bits(y))
	binary.LittleEndian.PutUint32(p[10:], math.Float32bits(z))
	copy(p[34:], []byte{0x00, 0x00, 0xC0, 0x00})
	act := byte(0)
	if active {
		p[34], act = 1, 1
	}
	copy(p[38:], []byte{0x07, act, 0xFF, slot, 0x00})
	return p
}

func TestParseBombComponent(t *testing.T) {
	good := []struct {
		name string
		in   []byte
		want wire.BombComponent
	}{
		{"long record body", []byte{0x07, 0x01, 0xFF, 0x02, 0x00}, wire.BombComponent{Mask: 7, Active: 1, RoundFlag: 0xFF, Slot: 2}},
		{"global field", []byte{0x08, 0x03, 0x00}, wire.BombComponent{Mask: 8, Global: 3}},
		{"round flag and global field", []byte{0x0A, 0x00, 0x09, 0x00}, wire.BombComponent{Mask: 0x0A, RoundFlag: 0, Global: 9}},
		{"round flag", []byte{0x02, 0x00, 0x00}, wire.BombComponent{Mask: 2}},
	}
	for _, tc := range good {
		got, ok := wire.ParseBombComponent(tc.in)
		if !ok || got != tc.want {
			t.Errorf("%s: % x gives %+v, %v; want %+v, true", tc.name, tc.in, got, ok, tc.want)
		}
	}
	bad := []struct {
		name string
		in   []byte
	}{
		{"mask bit 0x10", []byte{0x17, 0x01, 0xFF, 0x02, 0x00, 0x00}},
		{"no tail", []byte{0x08, 0x03}},
		{"non-zero tail", []byte{0x08, 0x03, 0x01}},
		{"active 2", []byte{0x07, 0x02, 0xFF, 0x01, 0x00}},
		{"one trailing byte", []byte{0x08, 0x03, 0x00, 0x00}},
		{"no field", []byte{0x00, 0x00}},
		{"empty", nil},
	}
	for _, tc := range bad {
		if got, ok := wire.ParseBombComponent(tc.in); ok {
			t.Errorf("%s: % x parsed as %+v", tc.name, tc.in, got)
		}
	}
}

func TestParseBombRecord_Synthetic(t *testing.T) {
	p := bombRecordPayload(1.5, -2, 3, true, 1)
	got, ok := wire.ParseBombRecord(bombTag, p)
	if want := (wire.BombRecord{Active: true, Slot: 1, X: 1.5, Y: -2, Z: 3}); !ok || got != want {
		t.Fatalf("got %+v, %v; want %+v, true", got, ok, want)
	}
	if got, ok := wire.ParseBombRecord(bombTag, bombRecordPayload(4, 5, 6, false, 2)); !ok || got.Active || got.Slot != 2 {
		t.Errorf("inactive slot 2 record: got %+v, %v", got, ok)
	}

	mutate := func(f func(p []byte) []byte) []byte { return f(bytes.Clone(p)) }
	bad := []struct {
		name string
		tag  [4]byte
		p    []byte
	}{
		{"tag 62", [4]byte{0x62, 0x73, 0x85, 0xfe}, p},
		{"length 42", bombTag, p[:42]},
		{"length 44", bombTag, append(bytes.Clone(p), 0)},
		{"C0 1E", bombTag, mutate(func(p []byte) []byte { p[1] = 0x1E; return p })},
		{"mask 80 without 40", bombTag, mutate(func(p []byte) []byte { p[0] = 0x80; return p })},
		{"slot 0", bombTag, mutate(func(p []byte) []byte { p[41] = 0; return p })},
		{"slot 3", bombTag, mutate(func(p []byte) []byte { p[41] = 3; return p })},
		{"round flag 00", bombTag, mutate(func(p []byte) []byte { p[40] = 0; return p })},
		{"active 2", bombTag, mutate(func(p []byte) []byte { p[39] = 2; return p })},
		{"component mask 0F", bombTag, mutate(func(p []byte) []byte { return append(p[:38], 0x0F, 1, 0xFF, 1, 0, 0) })},
		{"non-zero tail", bombTag, mutate(func(p []byte) []byte { p[42] = 1; return p })},
		{"NaN x", bombTag, mutate(func(p []byte) []byte {
			binary.LittleEndian.PutUint32(p[2:], math.Float32bits(float32(math.NaN())))
			return p
		})},
		{"infinite z", bombTag, mutate(func(p []byte) []byte {
			binary.LittleEndian.PutUint32(p[10:], math.Float32bits(float32(math.Inf(1))))
			return p
		})},
	}
	for i := 14; i < 18; i++ {
		bad = append(bad, struct {
			name string
			tag  [4]byte
			p    []byte
		}{"non-zero byte in 14..17", bombTag, mutate(func(p []byte) []byte { p[i] = 1; return p })})
	}
	for _, tc := range bad {
		if got, ok := wire.ParseBombRecord(tc.tag, tc.p); ok {
			t.Errorf("%s: parsed as %+v", tc.name, got)
		}
	}
}

func TestParseBombUpdate(t *testing.T) {
	good := []struct {
		in   []byte
		want wire.BombComponent
	}{
		{[]byte{0x40, 0x08, 0x03, 0x00}, wire.BombComponent{Mask: 8, Global: 3}},
		{[]byte{0x40, 0x02, 0x00, 0x00}, wire.BombComponent{Mask: 2}},
		{[]byte{0x40, 0x0A, 0x00, 0x09, 0x00}, wire.BombComponent{Mask: 0x0A, Global: 9}},
	}
	for _, tc := range good {
		if got, ok := wire.ParseBombUpdate(bombTag, tc.in); !ok || got != tc.want {
			t.Errorf("% x gives %+v, %v; want %+v", tc.in, got, ok, tc.want)
		}
	}
	bad := []struct {
		name string
		tag  [4]byte
		in   []byte
	}{
		{"the 80 08 form", bombTag, []byte{0x80, 0x08, 0x00, 0x80}},
		{"tag 61", [4]byte{0x61, 0x73, 0x85, 0xfe}, []byte{0x40, 0x08, 0x03, 0x00}},
		{"mask 40 and 80", bombTag, []byte{0xC0, 0x08, 0x03, 0x00}},
		{"no component", bombTag, []byte{0x40}},
		{"empty", bombTag, nil},
		{"trailing byte", bombTag, []byte{0x40, 0x08, 0x03, 0x00, 0x00}},
	}
	for _, tc := range bad {
		if got, ok := wire.ParseBombUpdate(tc.tag, tc.in); ok {
			t.Errorf("%s: % x parsed as %+v", tc.name, tc.in, got)
		}
	}
}

func FuzzParseBombComponent(f *testing.F) {
	f.Add([]byte{0x07, 0x01, 0xFF, 0x02, 0x00})
	f.Add([]byte{0x08, 0x03, 0x00})
	f.Add([]byte{0x0A, 0x00, 0x09, 0x00})
	f.Add([]byte{0x0F, 0x01, 0xFF, 0x01, 0x07, 0x00})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		c, ok := wire.ParseBombComponent(b)
		if !ok {
			if c != (wire.BombComponent{}) {
				t.Fatalf("rejected body returned %+v", c)
			}
			return
		}
		if len(b) != 2+bits.OnesCount8(c.Mask) {
			t.Fatalf("% x parsed with mask %02x but is %d bytes long", b, c.Mask, len(b))
		}
		if _, more := wire.ParseBombComponent(append(bytes.Clone(b), 0)); more {
			t.Fatalf("% x parses with one more byte", b)
		}
	})
}

func FuzzParseBombRecord(f *testing.F) {
	f.Add(bombTag[:], bombRecordPayload(1.5, -2, 3, true, 1))
	f.Add(bombTag[:], bombRecordPayload(70.2, 3.59, 32.3, false, 2))
	f.Add([]byte{0x60, 0, 0, 0}, []byte{})
	f.Fuzz(func(t *testing.T, tag, p []byte) {
		var tg [4]byte
		copy(tg[:], tag)
		r, ok := wire.ParseBombRecord(tg, p)
		if !ok {
			return
		}
		if len(p) != 43 || (r.Slot != 1 && r.Slot != 2) {
			t.Fatalf("accepted a %d-byte payload with slot %d", len(p), r.Slot)
		}
		for _, v := range []float32{r.X, r.Y, r.Z} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("accepted a non-finite position %+v", r)
			}
		}
	})
}

func FuzzParseBombUpdate(f *testing.F) {
	f.Add(bombTag[:], []byte{0x40, 0x08, 0x03, 0x00})
	f.Add(bombTag[:], []byte{0x40, 0x0A, 0x00, 0x09, 0x00})
	f.Add(bombTag[:], []byte{0x80, 0x08, 0x00, 0xC0})
	f.Fuzz(func(t *testing.T, tag, p []byte) {
		var tg [4]byte
		copy(tg[:], tag)
		c, ok := wire.ParseBombUpdate(tg, p)
		if !ok {
			return
		}
		if body, bodyOK := wire.ParseBombComponent(p[1:]); !bodyOK || body != c || p[0] != 0x40 {
			t.Fatalf("% x accepted as an update but its body does not parse alone", p)
		}
		if _, more := wire.ParseBombUpdate(tg, append(bytes.Clone(p), 0)); more {
			t.Fatalf("% x parses with one more byte", p)
		}
	})
}
