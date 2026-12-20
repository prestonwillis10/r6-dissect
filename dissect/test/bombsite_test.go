package test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// bombWant is one active bomb of a committed fixture, measured on the fixture.
type bombWant struct {
	entity  string
	x, y, z float32
}

// bombFixture is what each committed Y11 fixture holds: the active bombs in slot order and the tick
// of the first global field with bit 0x02 on them (0: never set).
type bombFixture struct {
	path    string
	slots   [2]bombWant
	planted uint32
}

var bombFixtures = []bombFixture{
	{"Y11S2/custom_early_plant.rec", [2]bombWant{{"acbdd65961000000", 70.2, 3.59, 32.3}, {"21c4d65961000000", 64.5, 15.71, 32.3}}, 12148},
	{"Y11S2/custom_solid_snake.rec", [2]bombWant{{"b1d5d65961000000", 36.7, 0.2, 36.7}, {"a3d9d65961000000", 47.3, -3.7, 36.7}}, 17514},
	{"Y11S3/custom_clubhouse_short.rec", [2]bombWant{{"8e5ea2ce5e000000", -58.098, 87.471, 4.303}, {"a94da2ce5e000000", -57.85, 79.367, 4.302}}, 0},
	{"Y11S3/custom_fortress_plant.rec", [2]bombWant{{"550a46e05c000000", -62.03, 84.93, 27.0}, {"531d46e05c000000", -51.97, 83.3, 27.0}}, 45865},
	{"Y11S3/custom_lair_plant_stop.rec", [2]bombWant{{"aa6e3a4c61000000", 56.3, 6.1, 35.2}, {"3e763a4c61000000", 83.097, 6.193, 35.202}}, 0},
}

// near reports whether a and b differ by at most 0.001 m.
func near(a, b float32) bool { return math.Abs(float64(a)-float64(b)) <= 0.001 }

// tickRecord is an Entity channel record with its envelope tick.
type tickRecord struct {
	tick uint32
	rec  wire.Record
}

// entityRecords returns every Entity channel record of a round file in buffer order.
func entityRecords(t *testing.T, path string) []tickRecord {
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
	b := r.Data()
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var out []tickRecord
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			out = append(out, tickRecord{g.Envelope.Tick, rec})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// rotate returns p moved left by one byte, its first byte last.
func rotate(p []byte) []byte {
	if len(p) == 0 {
		return nil
	}
	return append(append([]byte{}, p[1:]...), p[0])
}

// TestParseBombRecord_Fixtures requires, on each committed Y11 fixture, eight bomb entities with one
// long record each, two of them active with slots 1 and 2 at the measured positions. Control (rule
// 5): every Entity record payload rotated by one byte matches no bomb record.
func TestParseBombRecord_Fixtures(t *testing.T) {
	for _, fx := range bombFixtures {
		t.Run(filepath.Base(fx.path), func(t *testing.T) {
			recs := entityRecords(t, filepath.Join("data/replays/valid", fx.path))
			byEntity := map[wire.Handle][]wire.BombRecord{}
			matched, rotated := 0, 0
			for _, tr := range recs {
				if br, ok := wire.ParseBombRecord(tr.rec.Tag, tr.rec.Payload); ok {
					matched++
					byEntity[tr.rec.Entity] = append(byEntity[tr.rec.Entity], br)
				}
				if _, ok := wire.ParseBombRecord(tr.rec.Tag, rotate(tr.rec.Payload)); ok {
					rotated++
				}
			}
			t.Logf("%d Entity records; %d bomb records on %d entities; %d match rotated", len(recs), matched, len(byEntity), rotated)
			if matched != 8 || len(byEntity) != 8 {
				t.Errorf("%d bomb records on %d entities, want 8 on 8", matched, len(byEntity))
			}
			if rotated != 0 {
				t.Errorf("control: %d rotated payloads match, want 0", rotated)
			}
			var active [3][]string
			for h, brs := range byEntity {
				br := brs[0]
				if !br.Active {
					continue
				}
				active[br.Slot] = append(active[br.Slot], h.String())
				w := fx.slots[br.Slot-1]
				if h.String() != w.entity {
					continue
				}
				if !near(br.X, w.x) || !near(br.Y, w.y) || !near(br.Z, w.z) {
					t.Errorf("slot %d %s at (%v, %v, %v), want (%v, %v, %v)", br.Slot, h, br.X, br.Y, br.Z, w.x, w.y, w.z)
				}
			}
			for slot := 1; slot <= 2; slot++ {
				if len(active[slot]) != 1 || active[slot][0] != fx.slots[slot-1].entity {
					t.Errorf("active slot %d: %v, want [%s]", slot, active[slot], fx.slots[slot-1].entity)
				}
			}
		})
	}
}
