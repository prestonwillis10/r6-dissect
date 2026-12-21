package wire_test

import (
	"encoding/binary"
	"math"
	"math/rand"
	"slices"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// markerRecordBytes builds one 55-byte Marker ping record.
func markerRecordBytes(x, y, z float32, ref [8]byte, target [8]byte, flag, audience, source, number, kind uint32, cleared byte) []byte {
	f := func(v float32) []byte { return le32(math.Float32bits(v)) }
	return concat(f(x), f(y), f(z), []byte{0xaa, 0xbb, 0xcc, 0xdd}, ref[:], target[:],
		le32(flag), le32(audience), le32(source), le32(number), le32(kind), []byte{cleared, 0xee, 0xff})
}

// markerTrackedBytes builds one 42-byte tracked record with the given action.
func markerTrackedBytes(action uint32) []byte {
	rest := make([]byte, 38)
	for i := range rest {
		rest[i] = byte(i + 1)
	}
	return concat(le32(action), rest)
}

func TestParseMarkerEntry_Synthetic(t *testing.T) {
	account := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	ping := markerRecordBytes(1.5, -2, 3, account, [8]byte{}, 0, 3, 7, 2, 3, 0)
	if len(ping) != 55 {
		t.Fatalf("record builder gives %d bytes", len(ping))
	}
	entry := concat(le16(1), ping, le16(1), markerTrackedBytes(1))
	if len(entry) != 101 {
		t.Fatalf("entry is %d bytes, want 101", len(entry))
	}
	e, ok := wire.ParseMarkerEntry(entry)
	if !ok || len(e.Records) != 1 || !slices.Equal(e.Actions, []uint32{1}) {
		t.Fatalf("101-byte entry: ok %v, %d records, actions %v", ok, len(e.Records), e.Actions)
	}
	r := e.Records[0]
	if r.X != 1.5 || r.Y != -2 || r.Z != 3 || r.Flag != 0 || r.Kind != 3 || r.Number != 2 || r.Audience != 3 || r.Source != 7 ||
		r.Cleared != 0 || r.TargetType != [8]byte{} || r.Ref != wire.Handle(account) || r.Account() != 0x0807060504030201 {
		t.Errorf("record %+v, account %016x", r, r.Account())
	}

	target := [8]byte{0x22, 0x6a, 0xe8, 0x12, 0x30}
	spot := markerRecordBytes(0, 0, 0, [8]byte{9}, target, 2, 5, 0, 0, 6, 1)
	e, ok = wire.ParseMarkerEntry(concat(le16(2), ping, spot, le16(0)))
	if !ok || len(e.Records) != 2 || len(e.Actions) != 0 {
		t.Fatalf("two records: ok %v, %+v", ok, e)
	}
	if s := e.Records[1]; s.Flag != 2 || s.Kind != 6 || s.Audience != 5 || s.Cleared != 1 || s.TargetType != target || s.Ref != (wire.Handle{9}) {
		t.Errorf("second record %+v", s)
	}

	if e, ok := wire.ParseMarkerEntry([]byte{0, 0, 0, 0}); !ok || len(e.Records) != 0 || len(e.Actions) != 0 {
		t.Errorf("[0 0 0 0]: ok %v, %+v", ok, e)
	}

	for name, p := range map[string][]byte{
		"one trailing byte":      concat(entry, []byte{0}),
		"one byte short":         entry[:len(entry)-1],
		"n = 2 with one record":  concat(le16(2), ping, le16(0)),
		"a 112-byte record":      concat(le16(1), make([]byte, 112), le16(0)),
		"m = 2 with one tracked": concat(le16(1), ping, le16(2), markerTrackedBytes(1)),
		"three bytes":            {0, 0, 0},
		"two bytes":              {0, 0},
		"empty":                  {},
		"n runs past the entry":  concat(le16(0xffff), ping, le16(0)),
	} {
		if e, ok := wire.ParseMarkerEntry(p); ok {
			t.Errorf("%s: parsed %+v", name, e)
		}
	}
}

func TestParseMarkerEntry_Fixtures(t *testing.T) {
	paths := fixtureRecs(t, "Y11S2", "Y11S3")
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	baselineN := map[string]int{"custom_early_plant.rec": 1, "custom_lair_plant_stop.rec": 2}
	rng := rand.New(rand.NewSource(1))
	var entries, parsed, records, shuffledParsed, shuffledAccounts int
	for _, path := range paths {
		rr := loadRegistryRound(t, path)
		ids, _ := controllerAccounts(t, path)
		accounts := map[uint64]bool{}
		for _, id := range ids {
			accounts[id] = true
		}

		base, first, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Marker")
		if !ok {
			t.Errorf("%s: no Marker baseline", rr.name)
			continue
		}
		be, bok := wire.ParseMarkerEntry(base)
		if !bok || len(be.Records) == 0 {
			t.Errorf("%s: Marker baseline (%d bytes) ok %v, %d records", rr.name, len(base), bok, len(be.Records))
		}
		if n, pinned := baselineN[rr.name]; pinned && len(be.Records) != n {
			t.Errorf("%s: baseline has %d records, want %d", rr.name, len(be.Records), n)
		}
		if rr.name == "custom_clubhouse_short.rec" && first != 4590 {
			t.Errorf("%s: Marker first %d, want 4590", rr.name, first)
		}

		var fileEntries, fileParsed, fileRecords int
		for _, c := range rr.lay.Channels {
			if !c.HasHeader || wire.ChannelName(c.ID) != "Marker" {
				continue
			}
			for _, env := range c.Envelopes {
				if len(env.Payload) == 0 {
					continue
				}
				fileEntries++
				e, ok := wire.ParseMarkerEntry(env.Payload)
				if !ok {
					t.Errorf("%s: Marker entry at tick %d (%d bytes) does not parse", rr.name, env.Tick, len(env.Payload))
				} else {
					fileParsed++
					fileRecords += len(e.Records)
					for _, r := range e.Records {
						if r.Flag == 0 && !accounts[r.Account()] {
							t.Errorf("%s: a flag-0 record at tick %d whose ref is not a header account", rr.name, env.Tick)
						}
					}
				}

				// Control: the same bytes shuffled.
				s := slices.Clone(env.Payload)
				rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
				if se, ok := wire.ParseMarkerEntry(s); ok {
					shuffledParsed++
					for _, r := range se.Records {
						if r.Flag == 0 && accounts[r.Account()] {
							shuffledAccounts++
						}
					}
				}
			}
		}
		if fileEntries == 0 {
			t.Errorf("%s: no Marker entries", rr.name)
		}
		t.Logf("%s: baseline %d bytes, %d records, first %d; %d of %d entries parse, %d records",
			rr.name, len(base), len(be.Records), first, fileParsed, fileEntries, fileRecords)
		entries += fileEntries
		parsed += fileParsed
		records += fileRecords
	}
	t.Logf("all: %d of %d entries parse, %d records; shuffled control: %d parse, %d flag-0 records with a header account",
		parsed, entries, records, shuffledParsed, shuffledAccounts)
	if parsed != entries {
		t.Errorf("%d of %d Marker entries parse", parsed, entries)
	}
	if shuffledParsed*20 > entries {
		t.Errorf("shuffled control: %d of %d entries parse, want at most 5%%", shuffledParsed, entries)
	}
	if shuffledAccounts != 0 {
		t.Errorf("shuffled control: %d flag-0 records carry a header account", shuffledAccounts)
	}
}

func FuzzParseMarkerEntry(f *testing.F) {
	ping := markerRecordBytes(1, 2, 3, [8]byte{1}, [8]byte{2}, 0, 3, 0, 1, 3, 0)
	f.Add([]byte{0, 0, 0, 0})
	f.Add(concat(le16(1), ping, le16(0)))
	f.Add(concat(le16(1), ping, le16(1), markerTrackedBytes(2)))
	f.Add(concat(le16(0xffff), le16(0xffff)))
	f.Add(concat(le16(1), ping, le16(0), []byte{0}))
	f.Fuzz(func(t *testing.T, p []byte) {
		e, ok := wire.ParseMarkerEntry(p)
		if !ok {
			return
		}
		if want := 2 + 55*len(e.Records) + 2 + 42*len(e.Actions); len(p) != want {
			t.Fatalf("parsed %d bytes as %d records and %d tracked (%d bytes)", len(p), len(e.Records), len(e.Actions), want)
		}
		if n := int(binary.LittleEndian.Uint16(p)); n != len(e.Records) {
			t.Fatalf("n %d, %d records", n, len(e.Records))
		}
	})
}
