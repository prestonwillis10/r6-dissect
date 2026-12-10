package dissect

import (
	"bytes"
	"sort"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

// characterLink is what the Controller channel says about which world entity each header player
// controls (see linkCharacters).
type characterLink struct {
	layout   wire.ControllerLayout
	detected bool // false when no layout parses every non-empty stream entry; nothing else is set then
	// preludeBlock is the index of the prelude block used as the Controller prelude entry; -1 when none.
	preludeBlock int
	// characters maps every handle ever assigned to a player to that player's index in Header.Players.
	characters map[wire.Handle]int
	// collisions are the handles assigned to two different players, sorted by bytes. They are not in
	// characters.
	collisions []wire.Handle
}

// linkCharacters reads the character handles of the Controller channel. prelude is the payload of
// every prelude block in buffer order; stream is the payload of every Controller channel envelope in
// buffer order. The layout is the one under which every non-empty stream entry parses
// (wire.DetectControllerLayout); without one nothing is linked. The Controller prelude entry is the
// first prelude block that parses under that layout and names a header player. It is applied first,
// then the stream entries in order. Each element with a non-null character handle whose account is a
// header player's ID records handle → player index. A handle recorded for two different players is
// dropped for good and listed in collisions. Elements of other accounts are ignored.
func linkCharacters(players []Player, prelude, stream [][]byte) characterLink {
	out := characterLink{preludeBlock: -1, characters: map[wire.Handle]int{}}
	l, ok := wire.DetectControllerLayout(stream)
	if !ok {
		return out
	}
	out.layout, out.detected = l, true

	index := make(map[uint64]int, len(players))
	for i, p := range players {
		if p.ID == 0 {
			continue // ID not read; account 0 is no one
		}
		if _, dup := index[p.ID]; !dup {
			index[p.ID] = i
		}
	}

	var entries [][]wire.ControllerElement
	for i, p := range prelude {
		els, ok := wire.ParseControllerEntry(p, l)
		if !ok {
			continue
		}
		if namesPlayer(els, index) {
			out.preludeBlock = i
			entries = append(entries, els)
			break
		}
	}
	for _, p := range stream {
		if len(p) == 0 {
			continue
		}
		els, _ := wire.ParseControllerEntry(p, l) // parses: the layout was detected on these payloads
		entries = append(entries, els)
	}

	dropped := map[wire.Handle]bool{}
	for _, els := range entries {
		for _, e := range els {
			if !e.HasCharacter || e.Character.IsNull() {
				continue
			}
			pi, ok := index[e.Account]
			if !ok || dropped[e.Character] {
				continue
			}
			if prev, seen := out.characters[e.Character]; seen && prev != pi {
				delete(out.characters, e.Character)
				dropped[e.Character] = true
				out.collisions = append(out.collisions, e.Character)
				continue
			}
			out.characters[e.Character] = pi
		}
	}
	sort.Slice(out.collisions, func(i, j int) bool {
		return bytes.Compare(out.collisions[i][:], out.collisions[j][:]) < 0
	})
	return out
}

// namesPlayer reports whether any element's account is a header player.
func namesPlayer(els []wire.ControllerElement, index map[uint64]int) bool {
	for _, e := range els {
		if _, ok := index[e.Account]; ok {
			return true
		}
	}
	return false
}
