package wire

import (
	"bytes"
	"sort"
)

// ControllerAssignment is an element of a Controller entry that gives an account a character
// handle different from the one the account's previous such element gave (its first, and every
// change after it).
type ControllerAssignment struct {
	Tick      uint32 // 0 for the Controller prelude entry
	Prelude   bool   // from the Controller prelude entry
	Account   uint64
	Flags     uint16
	Character Handle
}

// ControllerLink is what the Controller channel of one round says about which entity each account
// controls (see LinkControllerEntries).
type ControllerLink struct {
	Entries  int // non-empty stream entries
	Parsed   int // of those, the most that parse under one known layout (== Entries when Detected)
	Layout   ControllerLayout
	Detected bool // false when no layout parses every non-empty stream entry; nothing below is set then
	// PreludeBlock is the index of the prelude block read as the Controller prelude entry; -1 when none.
	PreludeBlock int
	// Characters maps every handle ever given to one of the accounts to that account's index.
	Characters map[Handle]int
	// Collisions are the handles given to two different accounts, sorted by bytes. They are not in
	// Characters.
	Collisions []Handle
	// Assignments lists every change of an account's handle in buffer order, the prelude entry first.
	// It includes accounts that are not in the list and handles that collided.
	Assignments []ControllerAssignment
}

// LinkControllers is LinkControllerEntries on the prelude blocks of pre and the envelopes of l's
// Controller channel.
func LinkControllers(b []byte, l Layout, pre Prelude, accounts []uint64) ControllerLink {
	prelude := make([][]byte, len(pre.Blocks))
	for i := range pre.Blocks {
		prelude[i] = pre.Payload(b, i)
	}
	var stream []Envelope
	if c, ok := l.Channel("Controller"); ok {
		stream = c.Envelopes
	}
	return LinkControllerEntries(prelude, stream, accounts)
}

// LinkControllerEntries links character handles to accounts. prelude is the payload of every prelude
// block in buffer order; stream is the Controller channel's envelopes in buffer order; accounts are
// the header players' ids (index i of the result is accounts[i]; a zero id is no one).
//
// The layout is the one under which every non-empty stream entry parses (DetectControllerLayout);
// without one nothing is linked. The Controller prelude entry is the first prelude block that parses
// under that layout and names one of the accounts. It is read first, then the stream entries in
// order. Each element with a non-null character handle whose account is in accounts records
// handle → account index. A handle recorded for two different accounts is dropped for good and listed
// in Collisions.
func LinkControllerEntries(prelude [][]byte, stream []Envelope, accounts []uint64) ControllerLink {
	out := ControllerLink{PreludeBlock: -1, Characters: map[Handle]int{}}
	payloads := make([][]byte, len(stream))
	for i, e := range stream {
		payloads[i] = e.Payload
		if len(e.Payload) > 0 {
			out.Entries++
		}
	}
	for _, l := range controllerLayouts {
		n := 0
		for _, p := range payloads {
			if _, ok := ParseControllerEntry(p, l); ok {
				n++
			}
		}
		out.Parsed = max(out.Parsed, n)
	}
	l, ok := DetectControllerLayout(payloads)
	if !ok {
		return out
	}
	out.Layout, out.Detected = l, true

	index := make(map[uint64]int, len(accounts))
	for i, a := range accounts {
		if _, dup := index[a]; !dup && a != 0 {
			index[a] = i
		}
	}

	current := map[uint64]Handle{} // each account's last handle
	dropped := map[Handle]bool{}
	apply := func(tick uint32, prelude bool, els []ControllerElement) {
		for _, e := range els {
			if !e.HasCharacter || e.Character.IsNull() {
				continue
			}
			if h, seen := current[e.Account]; !seen || h != e.Character {
				current[e.Account] = e.Character
				out.Assignments = append(out.Assignments, ControllerAssignment{
					Tick: tick, Prelude: prelude, Account: e.Account, Flags: e.Flags, Character: e.Character,
				})
			}
			ai, ok := index[e.Account]
			if !ok || dropped[e.Character] {
				continue
			}
			if prev, seen := out.Characters[e.Character]; seen && prev != ai {
				delete(out.Characters, e.Character)
				dropped[e.Character] = true
				out.Collisions = append(out.Collisions, e.Character)
				continue
			}
			out.Characters[e.Character] = ai
		}
	}

	for i, p := range prelude {
		els, ok := ParseControllerEntry(p, l)
		if ok && namesAccount(els, index) {
			out.PreludeBlock = i
			apply(0, true, els)
			break
		}
	}
	for _, e := range stream {
		if len(e.Payload) == 0 {
			continue
		}
		els, _ := ParseControllerEntry(e.Payload, l) // parses: the layout was detected on these payloads
		apply(e.Tick, false, els)
	}
	sort.Slice(out.Collisions, func(i, j int) bool {
		return bytes.Compare(out.Collisions[i][:], out.Collisions[j][:]) < 0
	})
	return out
}

// namesAccount reports whether any element's account is in index.
func namesAccount(els []ControllerElement, index map[uint64]int) bool {
	for _, e := range els {
		if _, ok := index[e.Account]; ok {
			return true
		}
	}
	return false
}
