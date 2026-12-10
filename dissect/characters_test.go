package dissect

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

// ctlElem is one synthetic Controller element: an account with a character handle (flags 0x0400)
// or, when ch is the zero handle and noChar is set, with flags 0x0008 and one byte instead.
type ctlElem struct {
	account uint64
	ch      wire.Handle
	noChar  bool
}

// ctlEntry builds one Controller entry in the ControllerY11S2 layout.
func ctlEntry(els ...ctlElem) []byte {
	out := []byte{byte(len(els))}
	for _, e := range els {
		out = binary.LittleEndian.AppendUint64(out, e.account)
		if e.noChar {
			out = binary.LittleEndian.AppendUint16(out, 0x0008)
			out = append(out, 1)
			continue
		}
		out = binary.LittleEndian.AppendUint16(out, 0x0400)
		out = append(out, e.ch[:]...)
	}
	return out
}

var (
	chA = wire.Handle{0xa1, 0, 0, 0, 0, 0, 0, 0x10}
	chB = wire.Handle{0xb2, 0, 0, 0, 0, 0, 0, 0x10}
	chC = wire.Handle{0xc3, 0, 0, 0, 0, 0, 0, 0x10}
	chD = wire.Handle{0xd4, 0, 0, 0, 0, 0, 0, 0x10}
)

func characterPlayers() []Player {
	return []Player{{ID: 101, Username: "P1"}, {ID: 102, Username: "P2"}, {ID: 103, Username: "P3"}, {ID: 104, Username: "P4"}}
}

func TestLinkCharacters(t *testing.T) {
	players := characterPlayers()
	notAnEntry := []byte{0xff, 0xff}
	// A prelude block that parses as an entry but names no header player is not the Controller entry.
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
			name:         "a second handle for the same player gives two characters with that owner",
			stream:       [][]byte{ctlEntry(ctlElem{account: 102, ch: chB}), ctlEntry(ctlElem{account: 102, ch: chC}, ctlElem{account: 102, ch: chB})},
			want:         map[wire.Handle]int{chB: 1, chC: 1},
			wantDetected: true,
		},
		{
			name:           "the same handle for two players is dropped and reported once",
			prelude:        [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:         [][]byte{ctlEntry(ctlElem{account: 102, ch: chA}), ctlEntry(ctlElem{account: 103, ch: chA}), ctlEntry(ctlElem{account: 101, ch: chA}, ctlElem{account: 104, ch: chD})},
			want:           map[wire.Handle]int{chD: 3},
			wantCollisions: []wire.Handle{chA},
			wantDetected:   true,
		},
		{
			name:         "an account that is not in the header is ignored",
			stream:       [][]byte{ctlEntry(ctlElem{account: 999, ch: chA}, ctlElem{account: 103, ch: chC})},
			want:         map[wire.Handle]int{chC: 2},
			wantDetected: true,
		},
		{
			name:   "a null handle is ignored",
			stream: [][]byte{ctlEntry(ctlElem{account: 101}, ctlElem{account: 103, ch: chC})},
			want:   map[wire.Handle]int{chC: 2}, wantDetected: true,
		},
		{
			name:    "an undetectable layout gives no characters and no collisions",
			prelude: [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:  [][]byte{ctlEntry(ctlElem{account: 102, ch: chB}), append(ctlEntry(ctlElem{account: 103, ch: chC}), 0)},
			want:    map[wire.Handle]int{},
		},
		{
			name:    "no stream entries gives no characters",
			prelude: [][]byte{ctlEntry(ctlElem{account: 101, ch: chA})},
			stream:  [][]byte{nil, {}},
			want:    map[wire.Handle]int{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := linkCharacters(players, c.prelude, c.stream)
			if got.detected != c.wantDetected {
				t.Errorf("detected = %v, want %v", got.detected, c.wantDetected)
			}
			if !reflect.DeepEqual(got.characters, c.want) {
				t.Errorf("characters = %v, want %v", got.characters, c.want)
			}
			if !reflect.DeepEqual(got.collisions, c.wantCollisions) {
				t.Errorf("collisions = %v, want %v", got.collisions, c.wantCollisions)
			}
		})
	}
}

func TestLinkCharacters_PreludeChoice(t *testing.T) {
	players := characterPlayers()
	stream := [][]byte{ctlEntry(ctlElem{account: 102, ch: chB})}
	prelude := [][]byte{ctlEntry(ctlElem{account: 999, ch: chD}), ctlEntry(ctlElem{account: 101, ch: chA}), ctlEntry(ctlElem{account: 103, ch: chC})}
	got := linkCharacters(players, prelude, stream)
	if got.preludeBlock != 1 {
		t.Errorf("preludeBlock = %d, want 1 (the first block that parses and names a header player)", got.preludeBlock)
	}
	if want := (map[wire.Handle]int{chA: 0, chB: 1}); !reflect.DeepEqual(got.characters, want) {
		t.Errorf("characters = %v, want %v (only the chosen prelude block counts)", got.characters, want)
	}
	if got := linkCharacters(players, nil, stream); got.preludeBlock != -1 {
		t.Errorf("no prelude: preludeBlock = %d, want -1", got.preludeBlock)
	}
}

func TestLinkCharacters_ZeroIDPlayer(t *testing.T) {
	// A header player whose ID was not read (0) must not claim an element with account 0.
	players := []Player{{Username: "P1"}, {ID: 102, Username: "P2"}}
	got := linkCharacters(players, nil, [][]byte{ctlEntry(ctlElem{account: 0, ch: chA}, ctlElem{account: 102, ch: chB})})
	if want := (map[wire.Handle]int{chB: 1}); !reflect.DeepEqual(got.characters, want) {
		t.Errorf("characters = %v, want %v", got.characters, want)
	}
}
