package wire_test

import (
	"encoding/binary"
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

func FuzzParseControllerEntry(f *testing.F) {
	f.Add(controllerSynthetic())
	f.Add([]byte{})
	f.Add([]byte{1})
	f.Add(concat([]byte{1}, le64(1), le16(0x2000), le32(0xFFFFFFFF)))
	f.Add(concat([]byte{1}, le64(7), le16(0x1FF8), make([]byte, 45)))
	f.Fuzz(func(t *testing.T, p []byte) {
		els, ok := wire.ParseControllerEntry(p, wire.ControllerY11S2)
		if !ok {
			if els != nil {
				t.Fatalf("rejected entry returned %d elements", len(els))
			}
			return
		}
		// The parse reads the same bytes whatever follows them, so success means it consumed the whole
		// payload exactly when one more byte makes it fail.
		if len(els) != int(p[0]) {
			t.Fatalf("%d elements, count byte %d", len(els), p[0])
		}
		if _, ok := wire.ParseControllerEntry(append(p[:len(p):len(p)], 0), wire.ControllerY11S2); ok {
			t.Fatalf("entry of %d bytes still parses with a trailing byte", len(p))
		}
	})
}
