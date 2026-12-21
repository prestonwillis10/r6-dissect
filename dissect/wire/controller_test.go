package wire_test

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func le64(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

// hb is h as a byte slice.
func hb(hexs string) []byte {
	x := h(hexs)
	return x[:]
}

// controllerSynthetic is one entry with two elements: account 0x1111 with flags 0x0418 (one byte
// for 0x0008, one for 0x0010, then the 0x0400 handle) and account 0x2222 with flags 0x2000 and a
// two-item list.
func controllerSynthetic() []byte {
	return concat(
		[]byte{2},
		le64(0x1111), le16(0x0418), []byte{3, 1}, hb("a1a2a3a4a5a6a7a8"),
		le64(0x2222), le16(0x2000), le32(2), make([]byte, 9), make([]byte, 9),
	)
}

func TestParseControllerEntry_Synthetic(t *testing.T) {
	p := controllerSynthetic()
	els, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2)
	if !ok {
		t.Fatal("synthetic entry did not parse")
	}
	want := []wire.ControllerElement{
		{Account: 0x1111, Flags: 0x0418, Character: h("a1a2a3a4a5a6a7a8"), HasCharacter: true},
		{Account: 0x2222, Flags: 0x2000},
	}
	if len(els) != len(want) {
		t.Fatalf("got %d elements, want %d", len(els), len(want))
	}
	for i := range want {
		if els[i] != want[i] {
			t.Errorf("element %d = %+v, want %+v", i, els[i], want[i])
		}
	}

	// A one-element entry carrying every fixed-size field: 5 one-byte fields and five 8-byte fields.
	all := concat([]byte{1}, le64(7), le16(0x1F00|0x00F8), make([]byte, 5),
		le64(1), le64(2), le64(3), hb("0102030405060708"), le64(5))
	els, ok = wire.ParseControllerEntry(all, wire.ControllerY11S2)
	if !ok || len(els) != 1 || els[0].Character != h("0102030405060708") || !els[0].HasCharacter {
		t.Errorf("every-field entry: ok=%v els=%+v", ok, els)
	}

	bad := map[string][]byte{
		"empty":           nil,
		"trailing byte":   concat(p, []byte{0}),
		"missing byte":    p[:len(p)-1],
		"flags 0x4000":    concat([]byte{1}, le64(1), le16(0x4000)),
		"flags 0x8000":    concat([]byte{1}, le64(1), le16(0x8000)),
		"n too large":     concat([]byte{3}, p[1:]),
		"list 0xFFFFFFFF": concat([]byte{1}, le64(1), le16(0x2000), le32(0xFFFFFFFF), make([]byte, 18)),
		"list short":      concat([]byte{1}, le64(1), le16(0x2000), le32(2), make([]byte, 17)),
		"handle short":    concat([]byte{1}, le64(1), le16(0x0400), make([]byte, 7)),
	}
	for name, b := range bad {
		if els, ok := wire.ParseControllerEntry(b, wire.ControllerY11S2); ok {
			t.Errorf("%s: parsed to %+v, want rejected", name, els)
		}
	}
	if _, ok := wire.ParseControllerEntry(p, wire.ControllerLayout(0)); ok {
		t.Error("layout 0 accepted an entry")
	}
	if _, ok := wire.ParseControllerEntry(p, wire.ControllerLayout(99)); ok {
		t.Error("layout 99 accepted an entry")
	}
}

func controllerY11S4AllFields() []byte {
	return concat([]byte{1}, le64(7), le16(0x0F78), []byte{3, 1, 2},
		hb("1112131415161718"), le32(math.Float32bits(0.5)), le32(math.Float32bits(-0.25)),
		hb("2122232425262728"), le64(42), le32(1), le64(43), []byte{2})
}

func TestParseControllerEntry_Y11S4(t *testing.T) {
	observed := hb("1112131415161718")
	character := hb("2122232425262728")
	angles := concat(le32(math.Float32bits(0.5)), le32(math.Float32bits(-0.25)))
	cases := []struct {
		name string
		flag uint16
		body []byte
		want wire.ControllerElement
	}{
		{name: "first byte", flag: 0x0008, body: []byte{3}},
		{name: "second byte", flag: 0x0010, body: []byte{1}},
		{name: "third byte", flag: 0x0020, body: []byte{2}},
		{name: "observed", flag: 0x0040, body: observed, want: wire.ControllerElement{
			Observed: h("1112131415161718"), HasObserved: true,
		}},
		{name: "angles", flag: 0x0400, body: angles, want: wire.ControllerElement{
			Yaw: 0.5, Pitch: -0.25, HasAngles: true,
		}},
		{name: "character", flag: 0x0100, body: character, want: wire.ControllerElement{
			Character: h("2122232425262728"), HasCharacter: true,
		}},
		{name: "spectated", flag: 0x0200, body: le64(42), want: wire.ControllerElement{
			Spectated: 42, HasSpectated: true,
		}},
		{name: "list", flag: 0x0800, body: concat(le32(1), le64(43), []byte{2})},
	}
	check := func(t *testing.T, p []byte, want wire.ControllerElement) {
		t.Helper()
		got, ok := wire.ParseControllerEntry(p, wire.ControllerY11S4)
		if !ok || len(got) != 1 || got[0] != want {
			t.Fatalf("got %+v, ok=%v, want %+v", got, ok, want)
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := concat([]byte{1}, le64(7), le16(c.flag), c.body)
			c.want.Account, c.want.Flags = 7, c.flag
			check(t, p, c.want)
		})
	}
	all := controllerY11S4AllFields()
	t.Run("all fields in wire order", func(t *testing.T) {
		check(t, all, wire.ControllerElement{
			Account: 7, Flags: 0x0F78,
			Observed: h("1112131415161718"), HasObserved: true,
			Yaw: 0.5, Pitch: -0.25, HasAngles: true,
			Character: h("2122232425262728"), HasCharacter: true,
			Spectated: 42, HasSpectated: true,
		})
	})
	bad := map[string][]byte{
		"reserved 0x0080": concat([]byte{1}, le64(7), le16(0x0080)),
		"reserved 0x1000": concat([]byte{1}, le64(7), le16(0x1000)),
		"reserved 0x2000": concat([]byte{1}, le64(7), le16(0x2000)),
		"reserved 0x4000": concat([]byte{1}, le64(7), le16(0x4000)),
		"reserved 0x8000": concat([]byte{1}, le64(7), le16(0x8000)),
		"trailing byte":   concat(all, []byte{0}),
		"short list":      all[:len(all)-1],
		"huge list":       concat([]byte{1}, le64(7), le16(0x0800), le32(0xFFFFFFFF)),
		"shifted":         all[1:],
	}
	for name, p := range bad {
		t.Run(name, func(t *testing.T) {
			if got, ok := wire.ParseControllerEntry(p, wire.ControllerY11S4); ok || got != nil {
				t.Errorf("rejected entry: got %+v, ok=%v", got, ok)
			}
		})
	}
}

func TestDetectControllerLayout_Y11S4(t *testing.T) {
	older, newer := controllerSynthetic(), controllerY11S4AllFields()
	// 0x0100 carries an eight-byte handle in both layouts, for different fields.
	shared := concat([]byte{1}, le64(7), le16(0x0100), hb("2122232425262728"))
	for _, c := range []struct {
		name        string
		payload     []byte
		want, other wire.ControllerLayout
	}{
		{"Y11S2", older, wire.ControllerY11S2, wire.ControllerY11S4},
		{"Y11S4", newer, wire.ControllerY11S4, wire.ControllerY11S2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := wire.ParseControllerEntry(c.payload, c.other); ok {
				t.Errorf("entry for %v also parsed as %v", c.want, c.other)
			}
			if got, ok := wire.DetectControllerLayout([][]byte{shared, nil, c.payload}); !ok || got != c.want {
				t.Errorf("detected %v, ok=%v, want %v", got, ok, c.want)
			}
			if got := c.want.String(); got != c.name {
				t.Errorf("layout string = %q, want %q", got, c.name)
			}
		})
	}
	for _, l := range []wire.ControllerLayout{wire.ControllerY11S2, wire.ControllerY11S4} {
		if _, ok := wire.ParseControllerEntry(shared, l); !ok {
			t.Errorf("shared entry did not parse as %v", l)
		}
	}
	if l, ok := wire.DetectControllerLayout([][]byte{shared}); ok {
		t.Errorf("ambiguous entries detected as %v", l)
	}
	if l, ok := wire.DetectControllerLayout([][]byte{older, newer}); ok {
		t.Errorf("mixed layouts detected as %v", l)
	}
}

func TestDetectControllerLayout(t *testing.T) {
	p := controllerSynthetic()
	if l, ok := wire.DetectControllerLayout([][]byte{p, nil, p}); !ok || l != wire.ControllerY11S2 {
		t.Errorf("good payloads: got %v %v, want ControllerY11S2 true", l, ok)
	}
	if _, ok := wire.DetectControllerLayout([][]byte{p, concat(p, []byte{0})}); ok {
		t.Error("a payload that does not parse still detected a layout")
	}
	if _, ok := wire.DetectControllerLayout([][]byte{nil, {}}); ok {
		t.Error("only empty payloads detected a layout")
	}
	if _, ok := wire.DetectControllerLayout(nil); ok {
		t.Error("no payloads detected a layout")
	}
}

// controllerAccounts returns the header player ids, in header order, and the decompressed buffer of
// one round.
func controllerAccounts(t *testing.T, path string) ([]uint64, []byte) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatalf("NewReader(%s): %v", path, err)
	}
	ids := make([]uint64, len(r.Header.Players))
	for i, p := range r.Header.Players {
		ids[i] = p.ID
	}
	return ids, r.Data()
}

// controllerRound returns the header player ids, the Controller stream payloads and the prelude
// block payloads of one round.
func controllerRound(t *testing.T, path string) (ids map[uint64]bool, stream, prelude [][]byte) {
	t.Helper()
	accounts, b := controllerAccounts(t, path)
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("Walk(%s): %v", path, err)
	}
	ids = map[uint64]bool{}
	for _, a := range accounts {
		ids[a] = true
	}
	c, ok := lay.Channel("Controller")
	if !ok {
		t.Fatalf("%s: no Controller channel", path)
	}
	for _, e := range c.Envelopes {
		stream = append(stream, e.Payload)
	}
	for _, blk := range lay.PreludeBlocks {
		prelude = append(prelude, b[blk.Start:blk.End])
	}
	return ids, stream, prelude
}

func TestParseControllerEntry_Fixtures(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			ids, stream, prelude := controllerRound(t, path)
			nonEmpty := 0
			for i, p := range stream {
				if len(p) == 0 {
					continue
				}
				nonEmpty++
				if _, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2); !ok {
					t.Errorf("stream entry %d (%d bytes) does not parse", i, len(p))
				}
			}
			if nonEmpty == 0 {
				t.Fatal("no non-empty Controller entries")
			}
			if l, ok := wire.DetectControllerLayout(stream); !ok || l != wire.ControllerY11S2 {
				t.Errorf("DetectControllerLayout = %v %v, want ControllerY11S2 true", l, ok)
			}
			named := 0
			for _, p := range prelude {
				els, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2)
				if !ok {
					continue
				}
				for _, e := range els {
					if ids[e.Account] {
						named++
						break
					}
				}
			}
			if named != 1 {
				t.Errorf("%d prelude blocks parse as an entry naming a header player, want 1", named)
			}
			t.Logf("%d non-empty entries, %d prelude blocks", nonEmpty, len(prelude))
		})
	}
}

func lef32(v float32) []byte { return binary.LittleEndian.AppendUint32(nil, math.Float32bits(v)) }

func TestParseControllerEntry_Watching(t *testing.T) {
	// flags 0x1D40: the 0x0040 byte, then the observed handle (0x0100), the angles (0x1000), the
	// character handle (0x0400) and the spectated account (0x0800), in that order.
	observed := hb("0102030405060708")
	angles := concat(lef32(1.5), lef32(-0.25))
	tail := concat(hb("1112131415161718"), le64(0x0A0B0C0D0E0F1011))
	p := concat([]byte{1}, le64(0x77), le16(0x1D40), []byte{9}, observed, angles, tail)
	els, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2)
	want := wire.ControllerElement{
		Account: 0x77, Flags: 0x1D40,
		Observed: h("0102030405060708"), HasObserved: true,
		Yaw: 1.5, Pitch: -0.25, HasAngles: true,
		Character: h("1112131415161718"), HasCharacter: true,
		Spectated: 0x0A0B0C0D0E0F1011, HasSpectated: true,
	}
	if !ok || len(els) != 1 || els[0] != want {
		t.Fatalf("0x1D40 entry: ok=%v els=%+v, want %+v", ok, els, want)
	}

	els, ok = wire.ParseControllerEntry(concat([]byte{1}, le64(0x77), le16(0x0400), hb("1112131415161718")), wire.ControllerY11S2)
	if !ok || len(els) != 1 || els[0].HasObserved || els[0].HasAngles || els[0].HasSpectated || !els[0].HasCharacter {
		t.Errorf("0x0400 entry: ok=%v els=%+v, want only HasCharacter", ok, els)
	}

	// The observed handle comes before the angles: the same bytes with the two blocks swapped read
	// other values for both.
	swapped := concat([]byte{1}, le64(0x77), le16(0x1D40), []byte{9}, angles, observed, tail)
	els, ok = wire.ParseControllerEntry(swapped, wire.ControllerY11S2)
	if !ok || len(els) != 1 {
		t.Fatalf("swapped entry: ok=%v els=%+v", ok, els)
	}
	if els[0].Observed == want.Observed || els[0].Yaw == want.Yaw {
		t.Errorf("swapped entry still reads Observed %v Yaw %v", els[0].Observed, els[0].Yaw)
	}
}

// entityHandles returns every entity that has an Entity record in the stream or in the Entity
// channel's prelude block.
func entityHandles(t *testing.T, rr registryRound) map[wire.Handle]bool {
	t.Helper()
	out := map[wire.Handle]bool{}
	add := func(g wire.Group) error {
		for _, rec := range g.Records {
			out[rec.Entity] = true
		}
		return nil
	}
	if _, err := wire.DecodeMovement(rr.b, rr.lay, add); err != nil {
		t.Fatal(err)
	}
	if p, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Entity"); ok {
		if g, ok := wire.ParseGroup(wire.Envelope{Payload: p}); ok {
			_ = add(g)
		}
	}
	return out
}

// reversed is h with its bytes in the opposite order.
func reversed(x wire.Handle) wire.Handle {
	var r wire.Handle
	for i := range x {
		r[i] = x[len(x)-1-i]
	}
	return r
}

func TestParseControllerEntry_FixtureAngles(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			rr := loadRegistryRound(t, path)
			entities := entityHandles(t, rr)
			var entries [][]byte
			if p, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Controller"); ok {
				entries = append(entries, p)
			} else {
				t.Fatal("no Controller prelude block")
			}
			c, _ := rr.lay.Channel("Controller")
			for _, e := range c.Envelopes {
				if len(e.Payload) > 0 {
					entries = append(entries, e.Payload)
				}
			}
			angles, observed, null, missing, reversedHits := 0, 0, 0, 0, 0
			for i, p := range entries {
				els, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2)
				if !ok {
					t.Fatalf("entry %d does not parse", i)
				}
				for _, e := range els {
					if e.HasAngles {
						angles++
						for _, a := range [...]float32{e.Yaw, e.Pitch} {
							if math.IsNaN(float64(a)) || math.Abs(float64(a)) > math.Pi {
								t.Errorf("entry %d: angle %v outside ±π (yaw %v pitch %v)", i, a, e.Yaw, e.Pitch)
							}
						}
					}
					if !e.HasObserved {
						continue
					}
					if e.Observed.IsNull() {
						null++
						continue
					}
					observed++
					if !entities[e.Observed] {
						missing++
						t.Errorf("entry %d: observed %v has no Entity record", i, e.Observed)
					}
					if entities[reversed(e.Observed)] {
						reversedHits++
					}
				}
			}
			if observed == 0 || angles == 0 {
				t.Fatalf("%d non-null observed, %d angle pairs: nothing to check", observed, angles)
			}
			// Control: the same handles read in the opposite byte order name almost no entity.
			if reversedHits*100 > observed {
				t.Errorf("control: %d of %d observed handles reversed still name an entity", reversedHits, observed)
			}
			t.Logf("%d entries, %d angle pairs, %d observed (%d null), %d without an Entity record, control %d",
				len(entries), angles, observed, null, missing, reversedHits)
		})
	}
}

func TestDetectControllerLayout_ShiftedControl(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			_, stream, _ := controllerRound(t, path)
			var shifted [][]byte
			total, parsed := 0, 0
			for _, p := range stream {
				if len(p) < 2 {
					continue
				}
				total++
				shifted = append(shifted, p[1:])
				if _, ok := wire.ParseControllerEntry(p[1:], wire.ControllerY11S2); ok {
					parsed++
				}
			}
			if total == 0 {
				t.Fatal("no Controller entries")
			}
			if l, ok := wire.DetectControllerLayout(shifted); ok {
				t.Errorf("payloads shifted by one byte detected %v", l)
			}
			if parsed*100 > total {
				t.Errorf("%d of %d shifted payloads still parse", parsed, total)
			}
			t.Logf("%d of %d shifted payloads parse", parsed, total)
		})
	}
}

func FuzzParseControllerEntry(f *testing.F) {
	f.Add(controllerSynthetic())
	f.Add(controllerY11S4AllFields())
	f.Add([]byte{})
	f.Add([]byte{1})
	f.Add(concat([]byte{1}, le64(1), le16(0x2000), le32(0xFFFFFFFF)))
	f.Add(concat([]byte{1}, le64(7), le16(0x1FF8), make([]byte, 45)))
	f.Fuzz(func(t *testing.T, p []byte) {
		for _, grammar := range []struct {
			layout                                 wire.ControllerLayout
			observed, angles, spectated, character uint16
		}{
			{wire.ControllerY11S2, 0x0100, 0x1000, 0x0800, 0x0400},
			{wire.ControllerY11S4, 0x0040, 0x0400, 0x0200, 0x0100},
		} {
			els, ok := wire.ParseControllerEntry(p, grammar.layout)
			if !ok {
				if els != nil {
					t.Fatalf("%v: rejected entry returned %d elements", grammar.layout, len(els))
				}
				continue
			}
			// A successful parse consumes the entire payload, so a trailing byte must fail.
			if len(els) != int(p[0]) {
				t.Fatalf("%v: %d elements, count byte %d", grammar.layout, len(els), p[0])
			}
			if _, ok := wire.ParseControllerEntry(append(p[:len(p):len(p)], 0), grammar.layout); ok {
				t.Fatalf("%v: entry of %d bytes still parses with a trailing byte", grammar.layout, len(p))
			}
			for i, e := range els {
				if e.HasObserved != (e.Flags&grammar.observed != 0) || e.HasAngles != (e.Flags&grammar.angles != 0) ||
					e.HasSpectated != (e.Flags&grammar.spectated != 0) || e.HasCharacter != (e.Flags&grammar.character != 0) {
					t.Fatalf("%v: element %d: Has* %+v do not match flags %#04x", grammar.layout, i, e, e.Flags)
				}
			}
		}
	})
}
