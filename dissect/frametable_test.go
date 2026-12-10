package dissect

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// frameTablePrefix builds a file prefix in the layout parseFrameTable reads: magic, version, label,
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
	first, seconds, ok := parseFrameTable(validFrameTablePrefix().bytes())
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
		if _, s, ok := parseFrameTable(p.bytes()); ok || s != nil {
			t.Errorf("%s: ok %v seconds %v, want no table", name, ok, s)
		}
	}

	raw := validFrameTablePrefix().bytes()
	// The label's length field sits after magic and version: point it past the buffer.
	long := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(long[12:], uint64(len(raw)))
	if _, _, ok := parseFrameTable(long); ok {
		t.Error("string length past the buffer parsed")
	}
	huge := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint64(huge[12:], math.MaxUint64)
	if _, _, ok := parseFrameTable(huge); ok {
		t.Error("string length 2^64-1 parsed")
	}
	// Cut inside the table: drop the trailing zstd bytes and half of the last entry.
	if _, _, ok := parseFrameTable(raw[:len(raw)-8-6]); ok {
		t.Error("file cut inside the table parsed")
	}
	for n := 0; n < len(raw)-8; n++ {
		if _, _, ok := parseFrameTable(raw[:n]); ok {
			t.Errorf("prefix cut at %d parsed", n)
		}
	}
	if _, _, ok := parseFrameTable([]byte("dissect")); ok {
		t.Error("bare magic parsed")
	}
	if _, _, ok := parseFrameTable([]byte{0x28, 0xB5, 0x2F, 0xFD, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}); ok {
		t.Error("zstd-first file parsed")
	}
}

func TestParseFrameTable_Fixtures(t *testing.T) {
	for _, tc := range []struct {
		path   string
		frames int
		span   float64
	}{
		{"test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec", 38034, 195.947},
		{"test/data/replays/valid/Y11S2/custom_early_plant.rec", 12566, 104.614},
	} {
		raw, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		first, seconds, ok := parseFrameTable(raw)
		if !ok {
			t.Fatalf("%s: no table", tc.path)
		}
		span := seconds[len(seconds)-1] - seconds[0]
		if first != 0 || len(seconds) != tc.frames || math.Abs(span-tc.span) > 0.001 {
			t.Errorf("%s: first %d frames %d span %.4f, want 0, %d, %.3f", tc.path, first, len(seconds), span, tc.frames, tc.span)
		}
	}

	var others []string
	for _, season := range []string{"Y8S1", "Y8S2", "Y9S1"} {
		m, err := filepath.Glob(filepath.Join("test/data/replays/valid", season, "*.rec"))
		if err != nil {
			t.Fatal(err)
		}
		others = append(others, m...)
	}
	sort.Strings(others)
	if len(others) == 0 {
		t.Fatal("no Y8/Y9 fixtures")
	}
	for _, p := range others {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		first, seconds, ok := parseFrameTable(raw)
		t.Logf("%s: ok %v first %d frames %d", p, ok, first, len(seconds))
	}
}

func FuzzParseFrameTable(f *testing.F) {
	f.Add(validFrameTablePrefix().bytes())
	p := validFrameTablePrefix()
	p.count = 0xFFFFFFFF
	f.Add(p.bytes())
	f.Add([]byte("dissect\x00"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		first, seconds, ok := parseFrameTable(raw)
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
