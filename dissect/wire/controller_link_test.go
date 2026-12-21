package wire_test

import (
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// ctlElem is one synthetic Controller element: an account with a byte and a character handle (flags 0x0480),
// or, when noChar is set, flags 0x0008 and one byte instead.
type ctlElem struct {
	account uint64
	ch      wire.Handle
	noChar  bool
}

// ctlEntry builds one Controller entry in the ControllerY11S2 layout.
func ctlEntry(els ...ctlElem) []byte {
	out := []byte{byte(len(els))}
	for _, e := range els {
		out = append(out, le64(e.account)...)
		if e.noChar {
			out = append(out, le16(0x0008)...)
			out = append(out, 1)
			continue
		}
		out = append(out, le16(0x0480)...)
		out = append(out, 0) // 0x0080 is specific to the older layout
		out = append(out, e.ch[:]...)
	}
	return out
}

// ctlStream gives the payloads ticks 10, 20, 30, ...
func ctlStream(payloads ...[]byte) []wire.Envelope {
	out := make([]wire.Envelope, len(payloads))
	for i, p := range payloads {
		out[i] = wire.Envelope{Tick: uint32(10 * (i + 1)), Payload: p}
	}
	return out
}

var (
	chA = h("a100000000000010")
	chB = h("b200000000000010")
	chC = h("c300000000000010")
	chD = h("d400000000000010")
)

var linkAccounts = []uint64{101, 102, 103, 104}

func TestLinkControllerEntries(t *testing.T) {
	notAnEntry := []byte{0xff, 0xff}
	// A prelude block that parses as an entry but names none of the accounts is not the prelude entry.
	strangers := ctlEntry(ctlElem{account: 999, ch: chD})

	cases := []struct {
		name           string
		prelude        [][]byte
		stream         [][]byte
		want           map[wire.Handle]int
		wantCollisions []wire.Handle
		wantDetected   bool
	}{
		{
			name:         "prelude entry and two stream entries give three characters",
			prelude:      [][]byte{notAnEntry, strangers, ctlEntry(ctlElem{account: 101, ch: chA}), ctlEntry(ctlElem{account: 104, ch: chD})},
			stream:       [][]byte{nil, ctlEntry(ctlElem{account: 102, ch: chB}), {}, ctlEntry(ctlElem{account: 103, ch: chC}, ctlElem{account: 101, noChar: true})},
			want:         map[wire.Handle]int{chA: 0, chB: 1, chC: 2},
			wantDetected: true,
		},
		{
			name:         "a second handle for the same account gives two characters of that account",
			stream:       [][]byte{ctlEntry(ctlElem{account: 102, ch: chB}), ctlEntry(ctlElem{account: 102, ch: chC}, ctlElem{account: 102, ch: chB})},
			want:         map[wire.Handle]int{chB: 1, chC: 1},
			wantDetected: true,
		},
		{
			name:           "the same handle for two accounts is dropped for good and listed once",
			prelude:        [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:         [][]byte{ctlEntry(ctlElem{account: 102, ch: chA}), ctlEntry(ctlElem{account: 103, ch: chA}), ctlEntry(ctlElem{account: 101, ch: chA}, ctlElem{account: 104, ch: chD})},
			want:           map[wire.Handle]int{chD: 3},
			wantCollisions: []wire.Handle{chA},
			wantDetected:   true,
		},
		{
			name:         "an account that is not in the list is ignored",
			stream:       [][]byte{ctlEntry(ctlElem{account: 999, ch: chA}, ctlElem{account: 103, ch: chC})},
			want:         map[wire.Handle]int{chC: 2},
			wantDetected: true,
		},
		{
			name:         "a null handle is ignored",
			stream:       [][]byte{ctlEntry(ctlElem{account: 101}, ctlElem{account: 103, ch: chC})},
			want:         map[wire.Handle]int{chC: 2},
			wantDetected: true,
		},
		{
			name:    "an undetectable layout gives no characters and no collisions",
			prelude: [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:  [][]byte{ctlEntry(ctlElem{account: 102, ch: chB}), append(ctlEntry(ctlElem{account: 103, ch: chC}), 0)},
			want:    map[wire.Handle]int{},
		},
		{
			name:    "no stream entries give no characters",
			prelude: [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:  [][]byte{nil, {}},
			want:    map[wire.Handle]int{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := wire.LinkControllerEntries(c.prelude, ctlStream(c.stream...), linkAccounts)
			if got.Detected != c.wantDetected {
				t.Errorf("Detected = %v, want %v", got.Detected, c.wantDetected)
			}
			if !reflect.DeepEqual(got.Characters, c.want) {
				t.Errorf("Characters = %v, want %v", got.Characters, c.want)
			}
			if !reflect.DeepEqual(got.Collisions, c.wantCollisions) {
				t.Errorf("Collisions = %v, want %v", got.Collisions, c.wantCollisions)
			}
		})
	}
}

func TestLinkControllerEntries_Counts(t *testing.T) {
	good := ctlEntry(ctlElem{account: 101, ch: chA})
	got := wire.LinkControllerEntries(nil, ctlStream(good, nil, good, append(good[:len(good):len(good)], 0)), linkAccounts)
	if got.Entries != 3 || got.Parsed != 2 || got.Detected || got.Layout != 0 {
		t.Errorf("Entries %d Parsed %d Detected %v Layout %v; want 3 2 false 0", got.Entries, got.Parsed, got.Detected, got.Layout)
	}
	got = wire.LinkControllerEntries(nil, ctlStream(good, nil, good), linkAccounts)
	if got.Entries != 2 || got.Parsed != 2 || !got.Detected || got.Layout != wire.ControllerY11S2 {
		t.Errorf("Entries %d Parsed %d Detected %v Layout %v; want 2 2 true Y11S2", got.Entries, got.Parsed, got.Detected, got.Layout)
	}
}

func TestLinkControllerEntries_PreludeChoice(t *testing.T) {
	stream := ctlStream(ctlEntry(ctlElem{account: 102, ch: chB}))
	prelude := [][]byte{ctlEntry(ctlElem{account: 999, ch: chD}), ctlEntry(ctlElem{account: 101, ch: chA}), ctlEntry(ctlElem{account: 103, ch: chC})}
	got := wire.LinkControllerEntries(prelude, stream, linkAccounts)
	if got.PreludeBlock != 1 {
		t.Errorf("PreludeBlock = %d, want 1 (the first block that parses and names an account)", got.PreludeBlock)
	}
	if want := (map[wire.Handle]int{chA: 0, chB: 1}); !reflect.DeepEqual(got.Characters, want) {
		t.Errorf("Characters = %v, want %v (only the chosen prelude block counts)", got.Characters, want)
	}
	if got := wire.LinkControllerEntries(nil, stream, linkAccounts); got.PreludeBlock != -1 {
		t.Errorf("no prelude: PreludeBlock = %d, want -1", got.PreludeBlock)
	}
}

func TestLinkControllerEntries_ZeroAccount(t *testing.T) {
	// A header player whose id was not read (0) must not claim an element with account 0.
	got := wire.LinkControllerEntries(nil, ctlStream(ctlEntry(ctlElem{account: 0, ch: chA}, ctlElem{account: 102, ch: chB})), []uint64{0, 102})
	if want := (map[wire.Handle]int{chB: 1}); !reflect.DeepEqual(got.Characters, want) {
		t.Errorf("Characters = %v, want %v", got.Characters, want)
	}
}

func TestLinkControllerEntries_Assignments(t *testing.T) {
	prelude := [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})}
	stream := ctlStream(
		ctlEntry(ctlElem{account: 101, ch: chA}, ctlElem{account: 102, ch: chB}), // tick 10: 101 repeats, 102 is new
		ctlEntry(ctlElem{account: 101, ch: chC}, ctlElem{account: 999, ch: chD}), // tick 20: 101 changes; 999 is not an account
		ctlEntry(ctlElem{account: 101, ch: chA}),                                 // tick 30: 101 goes back to its first handle
	)
	got := wire.LinkControllerEntries(prelude, stream, linkAccounts)
	want := []wire.ControllerAssignment{
		{Tick: 0, Prelude: true, Account: 101, Flags: 0x0480, Character: chA},
		{Tick: 10, Account: 102, Flags: 0x0480, Character: chB},
		{Tick: 20, Account: 101, Flags: 0x0480, Character: chC},
		{Tick: 20, Account: 999, Flags: 0x0480, Character: chD},
		{Tick: 30, Account: 101, Flags: 0x0480, Character: chA},
	}
	if !reflect.DeepEqual(got.Assignments, want) {
		t.Errorf("Assignments =\n%+v\nwant\n%+v", got.Assignments, want)
	}
}

func TestLinkControllers_Fixtures(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		ids, b := controllerAccounts(t, path)
		lay, err := wire.Walk(b)
		if err != nil {
			t.Fatal(err)
		}
		pre, ok := wire.ParsePrelude(b)
		if !ok {
			t.Fatalf("%s: no prelude", path)
		}
		got := wire.LinkControllers(b, lay, pre, ids)
		owners := map[int]bool{}
		for _, i := range got.Characters {
			owners[i] = true
		}
		prelude := 0
		for _, a := range got.Assignments {
			if a.Prelude {
				prelude++
			}
		}
		if !got.Detected || got.Parsed != got.Entries || got.PreludeBlock < 0 || prelude == 0 || len(owners) != len(ids) || len(got.Collisions) != 0 {
			t.Errorf("%s: detected %v entries %d parsed %d preludeBlock %d prelude assignments %d owners %d of %d collisions %d",
				path, got.Detected, got.Entries, got.Parsed, got.PreludeBlock, prelude, len(owners), len(ids), len(got.Collisions))
		}
	}
}
