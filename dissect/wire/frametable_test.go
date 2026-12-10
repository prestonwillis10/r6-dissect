package wire_test

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// frameTablePrefix builds a file prefix in the layout ParseFrameTable reads: magic, version, label,
// frame range, pairs, the opaque u64, the count and the (frame, seconds) entries.
type frameTablePrefix struct {
	version     uint32
	first, last uint32
	pairs       [][2]string
	count       uint32
	frames      []uint32
	seconds     []float64
}

func (p frameTablePrefix) bytes() []byte {
	le32 := func(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
	le64 := func(b []byte, v uint64) []byte { return binary.LittleEndian.AppendUint64(b, v) }
	str := func(b []byte, s string) []byte { return append(le64(b, uint64(len(s))), s...) }
	b := []byte("dissect\x00")
	b = le32(b, p.version)
	b = str(b, "label")
	b = le32(b, p.first)
	b = le32(b, p.last)
	b = le64(b, uint64(len(p.pairs)))
	for _, kv := range p.pairs {
		b = str(b, kv[0])
		b = str(b, kv[1])
	}
	b = le64(b, 0x1122334455667788)
	b = le32(b, p.count)
	for i := range p.frames {
		b = le32(b, p.frames[i])
		b = le64(b, math.Float64bits(p.seconds[i]))
	}
	// the compressed frames follow the table in a real file
	return append(b, 0x28, 0xB5, 0x2F, 0xFD, 0, 0, 0, 0)
}

func validFrameTablePrefix() frameTablePrefix {
	return frameTablePrefix{
		version: 8, first: 3, last: 7,
		pairs:   [][2]string{{"version", "Y11S3"}, {"map", "1"}},
		count:   5,
		frames:  []uint32{3, 4, 5, 6, 7},
		seconds: []float64{0, 0.005, 0.01, 0.01, 0.02},
	}
}

func TestParseFrameTable_Synthetic(t *testing.T) {
	first, seconds, ok := wire.ParseFrameTable(validFrameTablePrefix().bytes())
	if !ok || first != 3 || len(seconds) != 5 || seconds[1] != 0.005 || seconds[4] != 0.02 {
		t.Fatalf("valid prefix: first %d seconds %v ok %v", first, seconds, ok)
	}

	bad := map[string]func(p *frameTablePrefix){
		"version 7":             func(p *frameTablePrefix) { p.version = 7 },
		"count 6, 5 present":    func(p *frameTablePrefix) { p.count, p.last = 6, 8 },
		"count 0xFFFFFFFF":      func(p *frameTablePrefix) { p.count = 0xFFFFFFFF },
		"count != range":        func(p *frameTablePrefix) { p.last = 8 },
		"frame out of order":    func(p *frameTablePrefix) { p.frames[2], p.frames[3] = 6, 5 },
		"seconds go down":       func(p *frameTablePrefix) { p.seconds[3] = 0.009 },
		"NaN":                   func(p *frameTablePrefix) { p.seconds[2] = math.NaN() },
		"+Inf":                  func(p *frameTablePrefix) { p.seconds[4] = math.Inf(1) },
		"first after last":      func(p *frameTablePrefix) { p.first, p.last = 8, 3 },
		"too many pairs":        func(p *frameTablePrefix) { p.pairs = make([][2]string, 4097) },
		"frames start too late": func(p *frameTablePrefix) { p.frames = []uint32{4, 5, 6, 7, 8} },
	}
	for name, mutate := range bad {
		p := validFrameTablePrefix()
		p.frames = append([]uint32(nil), p.frames...)
		p.seconds = append([]float64(nil), p.seconds...)
		mutate(&p)
		if _, s, ok := wire.ParseFrameTable(p.bytes()); ok || s != nil {
			t.Errorf("%s: ok %v seconds %v, want no table", name, ok, s)
		}
	}

	raw := validFrameTablePrefix().bytes()
	// The label's length field sits after magic and version: point it past the buffer.
	long := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(long[12:], uint64(len(raw)))
	if _, _, ok := wire.ParseFrameTable(long); ok {
		t.Error("string length past the buffer parsed")
	}
	huge := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(huge[12:], math.MaxUint64)
	if _, _, ok := wire.ParseFrameTable(huge); ok {
		t.Error("string length 2^64-1 parsed")
	}
	// Cut inside the table: drop the trailing zstd bytes and half of the last entry.
	if _, _, ok := wire.ParseFrameTable(raw[:len(raw)-8-6]); ok {
		t.Error("file cut inside the table parsed")
	}
	for n := 0; n < len(raw)-8; n++ {
		if _, _, ok := wire.ParseFrameTable(raw[:n]); ok {
			t.Errorf("prefix cut at %d parsed", n)
		}
	}
	if _, _, ok := wire.ParseFrameTable([]byte("dissect")); ok {
		t.Error("bare magic parsed")
	}
	if _, _, ok := wire.ParseFrameTable([]byte{0x28, 0xB5, 0x2F, 0xFD, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}); ok {
		t.Error("zstd-first file parsed")
	}
}

func TestParseFrameTable_Fixtures(t *testing.T) {
	for _, tc := range []struct {
		season, name string
		frames       int
		span         float64
	}{
		{"Y11S3", "custom_lair_plant_stop.rec", 38034, 195.947},
		{"Y11S2", "custom_early_plant.rec", 12566, 104.614},
		{"Y9S1", "custom_1.rec", 44365, 174.377},
	} {
		raw, err := os.ReadFile(fixture(t, tc.season, tc.name))
		if err != nil {
			t.Fatal(err)
		}
		first, seconds, ok := wire.ParseFrameTable(raw)
		if !ok {
			t.Fatalf("%s: no table", tc.name)
		}
		span := seconds[len(seconds)-1] - seconds[0]
		if first != 0 || len(seconds) != tc.frames || math.Abs(span-tc.span) > 0.001 {
			t.Errorf("%s: first %d frames %d span %.4f, want 0, %d, %.3f", tc.name, first, len(seconds), span, tc.frames, tc.span)
		}
	}

	// The table's last frame is the last tick the prelude trailer announces.
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		first, seconds, ok := wire.ParseFrameTable(raw)
		pre, preOK := wire.ParsePrelude(decompress(t, path))
		if !ok || !preOK || first != 0 || uint32(len(seconds))-1 != pre.LastTick {
			t.Errorf("%s: table ok %v first %d frames %d; prelude ok %v last tick %d", filepath.Base(path), ok, first, len(seconds), preOK, pre.LastTick)
		}
	}

	// Container version 7 (Y8) keeps its table inside the compressed data: no table, no panic.
	for _, path := range fixtureRecs(t, "Y8S1", "Y8S2") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, seconds, ok := wire.ParseFrameTable(raw); ok || seconds != nil {
			t.Errorf("%s: table on a container-7 file (%d values)", filepath.Base(path), len(seconds))
		}
	}
}

func FuzzParseFrameTable(f *testing.F) {
	f.Add(validFrameTablePrefix().bytes())
	p := validFrameTablePrefix()
	p.count = 0xFFFFFFFF
	f.Add(p.bytes())
	f.Add([]byte("dissect\x00"))
	valid := validFrameTablePrefix().bytes()
	f.Add(valid[:len(valid)-8-6]) // cut inside the last entry
	f.Fuzz(func(t *testing.T, raw []byte) {
		first, seconds, ok := wire.ParseFrameTable(raw)
		if !ok {
			if seconds != nil || first != 0 {
				t.Fatalf("no table but first %d seconds %d", first, len(seconds))
			}
			return
		}
		// Each value came from 12 bytes of input.
		if len(seconds)*12 > len(raw) {
			t.Fatalf("%d values from %d bytes", len(seconds), len(raw))
		}
		for i := 1; i < len(seconds); i++ {
			if seconds[i] < seconds[i-1] || math.IsNaN(seconds[i]) {
				t.Fatalf("seconds[%d] = %v after %v", i, seconds[i], seconds[i-1])
			}
		}
	})
}
