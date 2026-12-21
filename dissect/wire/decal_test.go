package wire_test

import (
	"encoding/binary"
	"math"
	"math/rand"
	"slices"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// decalRecordBytes builds one 82-byte decal record; the unread bytes are filled with a pattern.
func decalRecordBytes(target, asset [8]byte, x, y, z, nx, ny, nz float32) []byte {
	f := func(v float32) []byte { return le32(math.Float32bits(v)) }
	pad := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(0x40 + i)
		}
		return b
	}
	return concat(target[:], asset[:], pad(16), f(x), f(y), f(z), f(nx), f(ny), f(nz), pad(26))
}

// decalZoneBytes builds one zone record: action 1 carries 28 more bytes, action 0 carries 12.
func decalZoneBytes(action byte) []byte {
	if action == 1 {
		return concat([]byte{1}, make([]byte, 28))
	}
	return concat([]byte{action}, make([]byte, 12))
}

func TestParseDecalEntry_Synthetic(t *testing.T) {
	t1, t2 := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}, [8]byte{0x11}
	bullet := [8]byte{0x52, 0x5f, 0x7f, 0x4d, 0x02, 0, 0, 0}
	blood := [8]byte{0x4c, 0xeb, 0x1c, 0xf5, 0x03, 0, 0, 0}
	d1 := decalRecordBytes(t1, bullet, 1.5, -2, 3, 0, 0, 1)
	d2 := decalRecordBytes(t2, blood, 10, 20, -0.5, 1, 0, 0)
	if len(d1) != 82 {
		t.Fatalf("record builder gives %d bytes", len(d1))
	}
	two := concat(le32(2), d1, d2)
	if len(two) != 168 {
		t.Fatalf("two decals are %d bytes, want 168", len(two))
	}
	e, ok := wire.ParseDecalEntry(two)
	if !ok || len(e.Decals) != 2 || e.Zones != 0 {
		t.Fatalf("two decals: ok %v, %d decals, %d zones", ok, len(e.Decals), e.Zones)
	}
	want := []wire.DecalRecord{
		{Target: wire.Handle(t1), Asset: bullet, X: 1.5, Y: -2, Z: 3, NX: 0, NY: 0, NZ: 1},
		{Target: wire.Handle(t2), Asset: blood, X: 10, Y: 20, Z: -0.5, NX: 1, NY: 0, NZ: 0},
	}
	if !slices.Equal(e.Decals, want) {
		t.Errorf("decals %+v, want %+v", e.Decals, want)
	}
	if e.Decals[0].Family() != 2 || e.Decals[1].Family() != 3 {
		t.Errorf("families %d, %d; want 2, 3", e.Decals[0].Family(), e.Decals[1].Family())
	}

	withZones := concat(le32(1), d1, le32(2), decalZoneBytes(1), decalZoneBytes(0))
	if len(withZones) != 132 {
		t.Fatalf("one decal and two zones are %d bytes, want 132", len(withZones))
	}
	if e, ok := wire.ParseDecalEntry(withZones); !ok || len(e.Decals) != 1 || e.Zones != 2 || e.Decals[0] != want[0] {
		t.Errorf("one decal and two zones: ok %v, %+v", ok, e)
	}
	if e, ok := wire.ParseDecalEntry(concat(le32(0), le32(1), decalZoneBytes(0))); !ok || len(e.Decals) != 0 || e.Zones != 1 {
		t.Errorf("a zone-only entry: ok %v, %+v", ok, e)
	}
	if e, ok := wire.ParseDecalEntry(le32(0)); !ok || len(e.Decals) != 0 || e.Zones != 0 {
		t.Errorf("an empty list: ok %v, %+v", ok, e)
	}

	for name, p := range map[string][]byte{
		"zone action 2":                     concat(le32(1), d1, le32(1), decalZoneBytes(2)),
		"z = 33":                            concat(le32(0), le32(33), slices.Repeat(decalZoneBytes(0), 33)),
		"n = 4097":                          concat(le32(4097), slices.Repeat(d1, 4097)),
		"1 byte after the decals":           concat(two, []byte{0}),
		"2 bytes after the decals":          concat(two, []byte{0, 0}),
		"3 bytes after the decals":          concat(two, []byte{0, 0, 0}),
		"one trailing byte after the zones": concat(withZones, []byte{0}),
		"a zone cut short":                  withZones[:len(withZones)-1],
		"z larger than the zones present":   concat(le32(1), d1, le32(3), decalZoneBytes(1), decalZoneBytes(0)),
		"n larger than the decals present":  concat(le32(3), d1, d2),
		"n = 0xffffffff":                    concat(le32(0xffffffff), d1),
		"three bytes":                       {0, 0, 0},
		"empty":                             {},
	} {
		if e, ok := wire.ParseDecalEntry(p); ok {
			t.Errorf("%s: parsed %d decals, %d zones", name, len(e.Decals), e.Zones)
		}
	}
}

func TestParseDecalEntry_Fixtures(t *testing.T) {
	paths := fixtureRecs(t, "Y11S2", "Y11S3")
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	rng := rand.New(rand.NewSource(1))
	var entries, parsed, decals, zones, shuffledParsed, shiftedParsed int
	families := map[uint32]int{}
	for _, path := range paths {
		rr := loadRegistryRound(t, path)
		base, first, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Decal")
		if !ok {
			t.Errorf("%s: no Decal baseline", rr.name)
			continue
		}
		be, bok := wire.ParseDecalEntry(base)
		if !bok {
			t.Errorf("%s: Decal baseline (%d bytes) does not parse", rr.name, len(base))
		}
		if rr.name == "custom_early_plant.rec" && first != 434 {
			t.Errorf("%s: Decal first %d, want 434", rr.name, first)
		}
		checkDecals := func(where string, ds []wire.DecalRecord) {
			for _, d := range ds {
				if d.Target.IsNull() {
					t.Errorf("%s %s: a decal with a zero target", rr.name, where)
				}
				if n := math.Sqrt(float64(d.NX*d.NX + d.NY*d.NY + d.NZ*d.NZ)); math.Abs(n-1) > 1e-3 {
					t.Errorf("%s %s: normal of length %.4f", rr.name, where, n)
				}
				families[d.Family()]++
			}
		}
		checkDecals("baseline", be.Decals)

		var fileEntries, fileParsed, fileDecals int
		for _, c := range rr.lay.Channels {
			if !c.HasHeader || wire.ChannelName(c.ID) != "Decal" {
				continue
			}
			for _, env := range c.Envelopes {
				if len(env.Payload) == 0 {
					continue
				}
				fileEntries++
				e, ok := wire.ParseDecalEntry(env.Payload)
				if !ok {
					t.Errorf("%s: Decal entry at tick %d (%d bytes) does not parse", rr.name, env.Tick, len(env.Payload))
				} else {
					fileParsed++
					fileDecals += len(e.Decals)
					zones += e.Zones
					checkDecals("stream", e.Decals)
				}

				// Controls: the same bytes shuffled, and shifted by one byte either way.
				s := slices.Clone(env.Payload)
				rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
				if _, ok := wire.ParseDecalEntry(s); ok {
					shuffledParsed++
				}
				if _, ok := wire.ParseDecalEntry(env.Payload[1:]); ok {
					shiftedParsed++
				}
				if _, ok := wire.ParseDecalEntry(concat([]byte{0}, env.Payload)); ok {
					shiftedParsed++
				}
			}
		}
		if fileEntries == 0 {
			t.Errorf("%s: no Decal entries", rr.name)
		}
		t.Logf("%s: baseline %d bytes, %d decals, %d zones, first %d; %d of %d entries parse, %d decals",
			rr.name, len(base), len(be.Decals), be.Zones, first, fileParsed, fileEntries, fileDecals)
		entries += fileEntries
		parsed += fileParsed
		decals += fileDecals
	}
	t.Logf("all: %d of %d entries parse, %d decals, %d zone records; families %v; controls: shuffled %d parse, shifted %d parse",
		parsed, entries, decals, zones, families, shuffledParsed, shiftedParsed)
	if parsed != entries {
		t.Errorf("%d of %d Decal entries parse", parsed, entries)
	}
	if shuffledParsed*100 > entries {
		t.Errorf("shuffled control: %d of %d entries parse, want at most 1%%", shuffledParsed, entries)
	}
	if shiftedParsed != 0 {
		t.Errorf("shifted control: %d shifted payloads parse, want 0", shiftedParsed)
	}
}

func FuzzParseDecalEntry(f *testing.F) {
	d := decalRecordBytes([8]byte{1}, [8]byte{2, 0, 0, 0, 2}, 1, 2, 3, 0, 0, 1)
	f.Add(le32(0))
	f.Add(concat(le32(1), d))
	f.Add(concat(le32(1), d, le32(2), decalZoneBytes(1), decalZoneBytes(0)))
	f.Add(concat(le32(1), d, le32(1), decalZoneBytes(1), []byte{0}))
	f.Add(concat(le32(0xffffffff), le32(0xffffffff)))
	f.Add(concat(le32(0), le32(32), decalZoneBytes(1)))
	f.Fuzz(func(t *testing.T, p []byte) {
		e, ok := wire.ParseDecalEntry(p)
		if !ok {
			return
		}
		end := 4 + 82*len(e.Decals)
		if n := int(binary.LittleEndian.Uint32(p)); n != len(e.Decals) {
			t.Fatalf("n %d, %d decals", n, len(e.Decals))
		}
		if end < len(p) {
			if z := int(binary.LittleEndian.Uint32(p[end:])); z != e.Zones {
				t.Fatalf("z %d, %d zones", z, e.Zones)
			}
			end += 4
			for range e.Zones {
				if p[end] == 1 {
					end += 29
				} else {
					end += 13
				}
			}
		} else if e.Zones != 0 {
			t.Fatalf("%d zones with no zone list", e.Zones)
		}
		if end != len(p) {
			t.Fatalf("the walk ends at %d of %d bytes", end, len(p))
		}
	})
}
