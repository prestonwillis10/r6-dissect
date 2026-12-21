package wire_test

import (
	"encoding/binary"
	"math"
	"math/rand"
	"path/filepath"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func f32le(v float32) []byte { return binary.LittleEndian.AppendUint32(nil, math.Float32bits(v)) }

// fxStartRec is one 36-byte start record: asset, owner, instance, word20, target, word32.
func fxStartRec(asset [8]byte, owner wire.Handle, instance, w20 uint32, target wire.Handle, w32 uint32) []byte {
	return concat(asset[:], owner[:], le32(instance), le32(w20), target[:], le32(w32))
}

// fxVecRec is one 24-byte vector (or quaternion) record.
func fxVecRec(instance uint32, param wire.FieldID, x, y, z, w float32) []byte {
	return concat(le32(instance), param[:], f32le(x), f32le(y), f32le(z), f32le(w))
}

// fxEndRec is one 7-byte end record.
func fxEndRec(instance uint32, flags [3]byte) []byte { return concat(le32(instance), flags[:]) }

// fxPointsRec is one points record with k 16-byte points.
func fxPointsRec(instance uint32, param wire.FieldID, k int) []byte {
	return concat(le32(instance), param[:], le32(uint32(k)), make([]byte, 16*k))
}

// fxTyped is one typed record of the given type, type byte included: 34, 6 or 41 bytes.
func fxTyped(typ byte) []byte {
	n := map[byte]int{1: 34, 2: 6, 3: 41}[typ]
	if n == 0 {
		n = 6
	}
	out := make([]byte, n)
	out[0] = typ
	return out
}

var (
	fxAssetSmoke = [8]byte{0x17, 0xf4, 0x0c, 0x4a, 0x06, 0, 0, 0}
	fxOwner      = wire.Handle{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	fxTarget     = wire.Handle{0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x01}
)

// fxSyntheticStartPosEnd is mask 0x13: one start, one position vector, one end.
func fxSyntheticStartPosEnd() []byte {
	return concat([]byte{0x13},
		le32(1), fxStartRec(fxAssetSmoke, fxOwner, 42, 7, fxTarget, 9),
		le32(1), fxVecRec(42, wire.FXParamPosition, 1.5, -2.25, 3, 1),
		le32(1), fxEndRec(43, [3]byte{1, 2, 3}))
}

// fxSyntheticPointsTyped is mask 0xC0: one points record of k = 2, then typed records 1, 2, 3.
func fxSyntheticPointsTyped() []byte {
	return concat([]byte{0xc0},
		le32(1), fxPointsRec(5, wire.FieldID{1, 2, 3, 4}, 2),
		le32(3), fxTyped(1), fxTyped(2), fxTyped(3))
}

func TestParseFXEntry_Synthetic(t *testing.T) {
	e, ok := wire.ParseFXEntry(fxSyntheticStartPosEnd())
	if !ok {
		t.Fatal("mask 0x13 does not parse")
	}
	wantStart := wire.FXStart{Asset: wire.FXAsset(fxAssetSmoke), Owner: fxOwner, Target: fxTarget, Instance: 42, Word20: 7, Word32: 9}
	if e.Mask != 0x13 || len(e.Starts) != 1 || e.Starts[0] != wantStart {
		t.Errorf("mask %#x starts %+v, want one %+v", e.Mask, e.Starts, wantStart)
	}
	if e.Starts[0].Asset.String() != "17f40c4a06000000" {
		t.Errorf("asset string %s", e.Starts[0].Asset)
	}
	wantVec := wire.FXVector{Instance: 42, Param: wire.FXParamPosition, Value: [4]float32{1.5, -2.25, 3, 1}}
	if len(e.Vectors) != 1 || e.Vectors[0] != wantVec {
		t.Errorf("vectors %+v, want %+v", e.Vectors, wantVec)
	}
	if want := (wire.FXEnd{Instance: 43, Flags: [3]byte{1, 2, 3}}); len(e.Ends) != 1 || e.Ends[0] != want {
		t.Errorf("ends %+v, want %+v", e.Ends, want)
	}
	if e.Ints != 0 || e.Floats != 0 || e.Quats != 0 || e.Points != 0 || e.Typed != 0 {
		t.Errorf("skipped counts %+v", e)
	}

	e, ok = wire.ParseFXEntry(fxSyntheticPointsTyped())
	if !ok || e.Points != 1 || e.Typed != 3 || len(e.Starts)+len(e.Vectors)+len(e.Ends) != 0 {
		t.Errorf("mask 0xC0: ok %v %+v, want Points 1 Typed 3", ok, e)
	}

	// The int, float and quaternion sections sit between start and vector (ints, floats) and between
	// vector and end (quaternions); each record is skipped and counted.
	all := concat([]byte{0x3f},
		le32(1), fxStartRec(fxAssetSmoke, fxOwner, 1, 0, wire.Handle{}, 0),
		le32(2), make([]byte, 24), // two ints
		le32(1), make([]byte, 12), // one float
		le32(1), fxVecRec(1, wire.FieldID{9, 9, 9, 9}, 0, 0, 0, 0),
		le32(3), make([]byte, 72), // three quaternions
		le32(1), fxEndRec(1, [3]byte{}))
	e, ok = wire.ParseFXEntry(all)
	if !ok || e.Ints != 2 || e.Floats != 1 || e.Quats != 3 || len(e.Starts) != 1 || len(e.Vectors) != 1 || len(e.Ends) != 1 {
		t.Errorf("mask 0x3F: ok %v %+v", ok, e)
	}
	if e, ok := wire.ParseFXEntry([]byte{0}); !ok || e.Mask != 0 {
		t.Errorf("mask 0 alone: ok %v %+v", ok, e)
	}
	if e, ok := wire.ParseFXEntry(concat([]byte{0x01}, le32(0))); !ok || len(e.Starts) != 0 {
		t.Errorf("a start section of n = 0: ok %v %+v", ok, e)
	}

	good := fxSyntheticStartPosEnd()
	bad := map[string][]byte{
		"empty":            nil,
		"trailing byte":    concat(good, []byte{0}),
		"missing byte":     good[:len(good)-1],
		"n = 0xFFFFFFFF":   concat([]byte{0x01}, le32(0xffffffff), fxStartRec(fxAssetSmoke, fxOwner, 1, 0, fxTarget, 0)),
		"n past the end":   concat([]byte{0x02}, le32(2), fxEndRec(1, [3]byte{})),
		"no count":         []byte{0x01, 0, 0},
		"k past the end":   concat([]byte{0x40}, le32(1), le32(5), []byte{1, 2, 3, 4}, le32(3), make([]byte, 32)),
		"k = 0xFFFFFFFF":   concat([]byte{0x40}, le32(1), le32(5), []byte{1, 2, 3, 4}, le32(0xffffffff)),
		"typed 0":          concat([]byte{0x80}, le32(1), fxTyped(0)),
		"typed 4":          concat([]byte{0x80}, le32(1), fxTyped(4)),
		"typed cut":        concat([]byte{0x80}, le32(1), fxTyped(3)[:40]),
		"typed n too big":  concat([]byte{0x80}, le32(0xffffffff), fxTyped(2)),
		"points then junk": concat(fxSyntheticPointsTyped(), []byte{0xc0}),
	}
	for name, p := range bad {
		if e, ok := wire.ParseFXEntry(p); ok {
			t.Errorf("%s: parses as %+v", name, e)
		}
	}
}

// fxFixture is what TestParseFXEntry_Fixtures expects of one committed Y11 round, measured on it.
type fxFixture struct {
	season, name  string
	entries       int // non-empty FX envelopes
	preludeStarts int // starts in the FX prelude block
	over16        int // non-empty envelopes over 16 bytes (the shuffle control's population)
}

var fxFixtures = []fxFixture{
	{"Y11S2", "custom_early_plant.rec", 905, 24, 633},
	{"Y11S2", "custom_solid_snake.rec", 3817, 24, 3750},
	{"Y11S3", "custom_clubhouse_short.rec", 1642, 21, 1315},
	{"Y11S3", "custom_fortress_plant.rec", 2452, 24, 2098},
	{"Y11S3", "custom_lair_plant_stop.rec", 2029, 24, 1654},
}

// TestParseFXEntry_Fixtures is contract rule 6 for the FX channel: every non-empty entry of every
// committed Y11 round, and its FX prelude block, parses to its last byte. Rule 5: the same parse on
// the same payloads with their bytes shuffled succeeds on fewer than 1 in 1,000 of those over 16 bytes.
func TestParseFXEntry_Fixtures(t *testing.T) {
	if got := len(fixtureRecs(t, "Y11S2", "Y11S3")); got != len(fxFixtures) {
		t.Fatalf("%d committed Y11 fixtures, the table lists %d", got, len(fxFixtures))
	}
	for _, fx := range fxFixtures {
		t.Run(fx.name, func(t *testing.T) {
			rr := loadRegistryRound(t, fixture(t, fx.season, fx.name))
			c, ok := rr.lay.Channel("FX")
			if !ok {
				t.Fatal("no FX channel")
			}
			entries, parsed := 0, 0
			var payloads [][]byte
			for _, e := range c.Envelopes {
				if len(e.Payload) == 0 {
					continue
				}
				entries++
				if _, ok := wire.ParseFXEntry(e.Payload); ok {
					parsed++
				} else {
					t.Errorf("tick %d: %d-byte entry does not parse", e.Tick, len(e.Payload))
				}
				if len(e.Payload) > 16 {
					payloads = append(payloads, e.Payload)
				}
			}
			if entries != fx.entries || parsed != entries {
				t.Errorf("%d of %d non-empty FX entries parse, want all of %d", parsed, entries, fx.entries)
			}

			pre, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "FX")
			if !ok {
				t.Fatal("no FX prelude block")
			}
			pe, ok := wire.ParseFXEntry(pre)
			if !ok || len(pe.Starts) != fx.preludeStarts {
				t.Errorf("FX prelude block: ok %v, %d starts, want %d", ok, len(pe.Starts), fx.preludeStarts)
			}

			// Control (rule 5).
			if len(payloads) != fx.over16 {
				t.Errorf("%d entries over 16 bytes, want %d", len(payloads), fx.over16)
			}
			rng := rand.New(rand.NewSource(1))
			shuffled := 0
			for _, p := range payloads {
				q := append([]byte(nil), p...)
				rng.Shuffle(len(q), func(i, j int) { q[i], q[j] = q[j], q[i] })
				if _, ok := wire.ParseFXEntry(q); ok {
					shuffled++
				}
			}
			if shuffled*1000 >= len(payloads) {
				t.Errorf("control: %d of %d shuffled entries parse, want under 1 in 1,000", shuffled, len(payloads))
			}
			t.Logf("%s: %d of %d entries parse; %d prelude starts; control: %d of %d shuffled parse",
				filepath.Base(fx.name), parsed, entries, len(pe.Starts), shuffled, len(payloads))
		})
	}
}

func FuzzParseFXEntry(f *testing.F) {
	f.Add(fxSyntheticStartPosEnd())
	f.Add(fxSyntheticPointsTyped())
	f.Add([]byte{0})
	f.Add([]byte{0x80, 1, 0, 0, 0, 2, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, p []byte) {
		if _, ok := wire.ParseFXEntry(p); !ok {
			return
		}
		if e, ok := wire.ParseFXEntry(append(append([]byte(nil), p...), 0)); ok {
			t.Errorf("%x parses, and so does it with one byte more: %+v", p, e)
		}
	})
}
