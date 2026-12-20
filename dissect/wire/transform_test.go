package wire_test

import (
	"math"
	"math/rand"
	"path/filepath"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var updateTag = [4]byte{0x60, 0x73, 0x85, 0xfe}

func f32s(vs ...float32) []byte {
	var out []byte
	for _, v := range vs {
		out = append(out, le32(math.Float32bits(v))...)
	}
	return out
}

// half-angle of a 45° turn about z
var (
	s225 = float32(math.Sin(math.Pi / 8))
	c225 = float32(math.Cos(math.Pi / 8))
)

// transformPayload builds an update payload: M, S, then the position and zero word when S&1, then
// the quaternion when S&2, then tail.
func transformPayload(m, s byte, pos [3]float32, zero uint32, q [4]float32, tail ...byte) []byte {
	p := []byte{m, s}
	if s&1 != 0 {
		p = append(p, f32s(pos[0], pos[1], pos[2])...)
		p = append(p, le32(zero)...)
	}
	if s&2 != 0 {
		p = append(p, f32s(q[0], q[1], q[2], q[3])...)
	}
	return append(p, tail...)
}

func TestParseTransform_Synthetic(t *testing.T) {
	pos := [3]float32{1.5, -2.25, 31.25}
	q := [4]float32{0, 0, s225, c225}
	both := transformPayload(0xb8, 0x03, pos, 0, q)
	full := wire.Transform{HasPosition: true, X: 1.5, Y: -2.25, Z: 31.25, HasRotation: true, Quat: q}
	for _, tc := range []struct {
		name string
		tag  [4]byte
		p    []byte
		want wire.Transform
	}{
		{"b8 03", updateTag, both, full},
		{"dc 13 attachment bit", updateTag, transformPayload(0xdc, 0x13, pos, 0, q, 1, 2, 3, 4, 5), full},
		{"c0 02 quaternion at 2", updateTag, transformPayload(0xc0, 0x02, pos, 0, q), wire.Transform{HasRotation: true, Quat: q}},
		{"80 01 position only", updateTag, transformPayload(0x80, 0x01, pos, 0, q), wire.Transform{HasPosition: true, X: 1.5, Y: -2.25, Z: 31.25}},
		{"origin parses", updateTag, transformPayload(0x80, 0x01, [3]float32{}, 0, q), wire.Transform{HasPosition: true}},
	} {
		got, ok := wire.ParseTransform(tc.tag, tc.p)
		if !ok || got != tc.want {
			t.Errorf("%s: %+v ok %v, want %+v", tc.name, got, ok, tc.want)
		}
	}

	nan := float32(math.NaN())
	long := [4]float32{0, 0, s225 * 1.01, c225 * 1.01}
	for _, tc := range []struct {
		name string
		tag  [4]byte
		p    []byte
	}{
		{"tag 61", [4]byte{0x61, 0x73, 0x85, 0xfe}, both},
		{"M 38", updateTag, append([]byte{0x38}, both[1:]...)},
		{"S 20", updateTag, transformPayload(0xb8, 0x20, pos, 0, q)},
		{"S 23", updateTag, transformPayload(0xb8, 0x23, pos, 0, q)},
		{"S 04", updateTag, transformPayload(0xb8, 0x04, pos, 0, q, make([]byte, 16)...)},
		{"zero word 1", updateTag, transformPayload(0xb8, 0x03, pos, 1, q)},
		{"quaternion length 1.01", updateTag, transformPayload(0xb8, 0x03, pos, 0, long)},
		{"x NaN", updateTag, transformPayload(0xb8, 0x03, [3]float32{nan, 0, 0}, 0, q)},
		{"cut at 13", updateTag, both[:13]},
		{"cut at 33", updateTag, both[:33]},
		{"no S", updateTag, []byte{0xb8}},
		{"empty", updateTag, nil},
	} {
		if got, ok := wire.ParseTransform(tc.tag, tc.p); ok {
			t.Errorf("%s: parsed %+v", tc.name, got)
		}
	}
}

func TestTransformYaw(t *testing.T) {
	for _, tc := range []struct {
		q    [4]float32
		want float32
	}{
		{[4]float32{0, 0, 0, 1}, 90},
		{[4]float32{0, 0, s225, c225}, 135},
		{[4]float32{0, 0, 1, 0}, -90},
		{[4]float32{0, 0, -s225, c225}, 45},
		{[4]float32{0, 0, float32(math.Sin(math.Pi / 4)), float32(math.Cos(math.Pi / 4))}, 180},
		// a small x tips 1 − 2(x² + z²) just below 0: atan2 gives −179.9999986°, which is −180 in float32
		{[4]float32{1.5e-4, 0, float32(math.Sin(math.Pi / 4)), float32(math.Cos(math.Pi / 4))}, 180},
	} {
		got := wire.Transform{HasRotation: true, Quat: tc.q}.Yaw()
		if math.Abs(float64(got-tc.want)) > 1e-4 {
			t.Errorf("yaw of %v = %v, want %v", tc.q, got, tc.want)
		}
		if got <= -180 || got > 180 {
			t.Errorf("yaw of %v = %v, outside (−180, 180]", tc.q, got)
		}
	}
}

// inRange is the plausibility box of a character position: |x|, |y| ≤ 2000, |z| ≤ 500, not the origin.
func inRange(x, y, z float32) bool {
	return math.Abs(float64(x)) <= 2000 && math.Abs(float64(y)) <= 2000 && math.Abs(float64(z)) <= 500 && (x != 0 || y != 0 || z != 0)
}

// transformRecords returns the payloads of the fixture's Entity update records with M&0x80.
func transformRecords(t *testing.T, path string) [][]byte {
	t.Helper()
	b := decompress(t, path)
	l, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	if _, err := wire.DecodeMovement(b, l, func(g wire.Group) error {
		for _, r := range g.Records {
			if r.Tag[0] == 0x60 && len(r.Payload) > 0 && r.Payload[0]&0x80 != 0 {
				out = append(out, r.Payload)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func pct(n, d int) float64 { return 100 * float64(n) / float64(d) }

// TestParseTransform_Fixtures checks the layout on every committed Y11 fixture (contract rules 5
// and 6): every update record with M&0x80 has S&0xE0 clear, every one with S&3 parses, and the
// positions are in range; shifted and shuffled payloads parse far less often.
func TestParseTransform_Fixtures(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			recs := transformRecords(t, path)
			var carrying, parsed, positions, in, highS int
			var posRecs [][]byte
			for _, p := range recs {
				if len(p) < 2 {
					t.Fatalf("update record with M&0x80 and no S byte: % x", p)
				}
				s := p[1]
				if s&0xe0 != 0 {
					highS++
				}
				if s&3 == 0 {
					continue
				}
				carrying++
				tr, ok := wire.ParseTransform(updateTag, p)
				if !ok {
					if carrying-parsed <= 3 {
						t.Errorf("record with M %02x S %02x does not parse: % x", p[0], s, p[:min(len(p), 40)])
					}
					continue
				}
				parsed++
				if s&1 != 0 {
					positions++
					posRecs = append(posRecs, p)
					if inRange(tr.X, tr.Y, tr.Z) {
						in++
					}
				}
			}
			t.Logf("records with M&0x80 %d; with S&3 %d, parsed %d; positions %d, in range %.3f%%",
				len(recs), carrying, parsed, positions, pct(in, positions))
			if highS != 0 {
				t.Errorf("%d records with S&0xE0 set", highS)
			}
			if carrying == 0 || parsed != carrying {
				t.Errorf("%d of %d records with S&3 parse", parsed, carrying)
			}
			if positions == 0 || pct(in, positions) < 99.5 {
				t.Errorf("positions in range %d of %d, want ≥ 99.5%%", in, positions)
			}

			// Negative controls on the position records.
			for _, k := range []int{1, 2, 4} {
				var ok, kin, kz int
				for _, p := range posRecs {
					q := append(append([]byte{}, p[:2]...), p[2+k:]...)
					if _, good := wire.ParseTransform(updateTag, q); good {
						ok++
					}
					if len(q) >= 14 {
						x := math.Float32frombits(le32At(q, 2))
						y := math.Float32frombits(le32At(q, 6))
						z := math.Float32frombits(le32At(q, 10))
						if inRange(x, y, z) {
							kin++
						}
						if z == 0 {
							kz++
						}
					}
				}
				t.Logf("shift %d: parse %.1f%%, in range %.1f%%, z exactly 0 %.1f%%", k, pct(ok, len(posRecs)), pct(kin, len(posRecs)), pct(kz, len(posRecs)))
				if pct(ok, len(posRecs)) > 60 {
					t.Errorf("shift %d: %.1f%% parse, want ≤ 60%%", k, pct(ok, len(posRecs)))
				}
				if k == 4 && (pct(kin, len(posRecs)) < 99 || pct(kz, len(posRecs)) < 99) {
					t.Errorf("shift 4: in range %.1f%%, z exactly 0 %.1f%%, want ≥ 99%% each", pct(kin, len(posRecs)), pct(kz, len(posRecs)))
				}
			}
			rng := rand.New(rand.NewSource(85))
			shuffled := 0
			for _, p := range posRecs {
				q := append([]byte{}, p...)
				rng.Shuffle(len(q)-2, func(i, j int) { q[2+i], q[2+j] = q[2+j], q[2+i] })
				if _, good := wire.ParseTransform(updateTag, q); good {
					shuffled++
				}
			}
			t.Logf("shuffled: parse %.1f%%", pct(shuffled, len(posRecs)))
			if pct(shuffled, len(posRecs)) > 20 {
				t.Errorf("shuffled: %.1f%% parse, want ≤ 20%%", pct(shuffled, len(posRecs)))
			}
		})
	}
}

func le32At(b []byte, i int) uint32 {
	return uint32(b[i]) | uint32(b[i+1])<<8 | uint32(b[i+2])<<16 | uint32(b[i+3])<<24
}

func FuzzParseTransform(f *testing.F) {
	pos := [3]float32{1.5, -2.25, 31.25}
	q := [4]float32{0, 0, s225, c225}
	f.Add(byte(0x60), transformPayload(0xb8, 0x03, pos, 0, q))
	f.Add(byte(0x60), transformPayload(0xc0, 0x02, pos, 0, q))
	f.Add(byte(0x60), transformPayload(0x80, 0x01, pos, 0, q, 9, 9))
	f.Add(byte(0x61), []byte{0x80, 0x01})
	f.Fuzz(func(t *testing.T, tag0 byte, p []byte) {
		tr, ok := wire.ParseTransform([4]byte{tag0, 0x73, 0x85, 0xfe}, p)
		if !ok {
			return
		}
		end := 2
		if tr.HasPosition {
			end += 16
		}
		if tr.HasRotation {
			end += 16
		}
		if end > len(p) || (!tr.HasPosition && !tr.HasRotation) {
			t.Fatalf("parsed %+v from %d bytes", tr, len(p))
		}
		for _, v := range []float32{tr.X, tr.Y, tr.Z, tr.Quat[0], tr.Quat[1], tr.Quat[2], tr.Quat[3]} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("parsed a value that is not finite: %+v", tr)
			}
		}
		if y := tr.Yaw(); tr.HasRotation && (y <= -180 || y > 180) {
			t.Fatalf("yaw %v outside (−180, 180]", y)
		}
	})
}
