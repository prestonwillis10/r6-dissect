// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestCharacters_Local.
// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestParseControllerEntry_Fixtures.
// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseControllerEntry_Watching.

package wire

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// ControllerLayout names one bit assignment of the Controller channel entry.
type ControllerLayout int

// ControllerY11S2 is the layout of Y11S2 build 9838928 and Y11S3:
//
//	entry   = [n u8] n × element                 ends exactly at the payload end
//	element = [account u64][flags u16]           flags & 0xC000 == 0
//	          1 byte for each set bit of 0x0008 0x0010 0x0020 0x0040 0x0080, in that order
//	          [observed u64 handle]   if 0x0100   null: back in the own character
//	          [yaw f32][pitch f32]    if 0x1000   radians
//	          8 bytes, skipped        if 0x0200
//	          [character u64 handle]  if 0x0400
//	          [spectated u64 account] if 0x0800
//	          [cnt u32] cnt × 9 bytes if 0x2000
const ControllerY11S2 ControllerLayout = 1 // Y11S2 build 9838928 and Y11S3

// ControllerY11S4 is the layout of Y11S4 build 10050079:
//
//	entry   = [n u8] n × element                 ends exactly at the payload end
//	element = [account u64][flags u16]           flags & 0xF080 == 0
//	          1 byte for each set bit of 0x0008 0x0010 0x0020, in that order
//	          [observed u64 handle]   if 0x0040   null: back in the own character
//	          [yaw f32][pitch f32]    if 0x0400   radians
//	          [character u64 handle]  if 0x0100
//	          [spectated u64 account] if 0x0200
//	          [cnt u32] cnt × 9 bytes if 0x0800
const ControllerY11S4 ControllerLayout = 2

// controllerLayouts lists every layout DetectControllerLayout tries.
var controllerLayouts = []ControllerLayout{ControllerY11S2, ControllerY11S4}

func (l ControllerLayout) String() string {
	switch l {
	case ControllerY11S2:
		return "Y11S2"
	case ControllerY11S4:
		return "Y11S4"
	default:
		return "unknown"
	}
}

// ControllerElement is one element of a Controller channel entry. Only the fields the port uses are
// kept; the parse still checks every field's length. Each Has* is true exactly when its flag is set.
type ControllerElement struct {
	Account uint64 // equals a header player's ID
	Flags   uint16
	// Observed is the entity the account looks through (a drone, a camera, or
	// another character); null when the account is back in its own character.
	Observed    Handle
	HasObserved bool
	// Yaw and Pitch are in radians. Measured for range and smoothness only.
	Yaw, Pitch float32
	HasAngles  bool
	Character  Handle // the entity the account controls; zero when absent
	// HasCharacter is true when the character field is present.
	HasCharacter bool
	// Spectated is an account id (likely the account a dead player spectates).
	Spectated    uint64
	HasSpectated bool
}

// controllerListItemLen is the size of one item of the optional list.
const controllerListItemLen = 9

// ParseControllerEntry parses one Controller channel entry under l. ok is false when the entry is
// empty, when a field runs past the payload, when a flag the layout does not allow is set, when the
// entry does not end exactly at the payload end, or when l is not a known layout. The result is nil
// whenever ok is false.
func ParseControllerEntry(p []byte, l ControllerLayout) ([]ControllerElement, bool) {
	if len(p) == 0 {
		return nil, false
	}
	var shift uint
	var reserved, oneByte uint16
	switch l {
	case ControllerY11S2:
		reserved, oneByte = 0xC000, 0x00F8
	case ControllerY11S4:
		// Two fewer one-byte fields move each later field down two bits.
		reserved, oneByte, shift = 0xF080, 0x0038, 2
	default:
		return nil, false
	}
	n := int(p[0])
	q := 1
	// need reports whether k more bytes fit; k is never negative.
	need := func(k int) bool { return k <= len(p)-q }
	els := make([]ControllerElement, 0, n)
	for i := 0; i < n; i++ {
		if !need(10) {
			return nil, false
		}
		e := ControllerElement{
			Account: binary.LittleEndian.Uint64(p[q:]),
			Flags:   binary.LittleEndian.Uint16(p[q+8:]),
		}
		q += 10
		f := e.Flags
		if f&reserved != 0 {
			return nil, false
		}
		skip := bits.OnesCount16(f & oneByte)
		if !need(skip) {
			return nil, false
		}
		q += skip
		if f&(0x0100>>shift) != 0 {
			if !need(8) {
				return nil, false
			}
			e.Observed, e.HasObserved = handleAt(p, q), true
			q += 8
		}
		if f&(0x1000>>shift) != 0 {
			if !need(8) {
				return nil, false
			}
			e.Yaw = math.Float32frombits(binary.LittleEndian.Uint32(p[q:]))
			e.Pitch = math.Float32frombits(binary.LittleEndian.Uint32(p[q+4:]))
			e.HasAngles = true
			q += 8
		}
		if l == ControllerY11S2 && f&0x0200 != 0 {
			if !need(8) {
				return nil, false
			}
			q += 8
		}
		if f&(0x0400>>shift) != 0 {
			if !need(8) {
				return nil, false
			}
			e.Character, e.HasCharacter = handleAt(p, q), true
			q += 8
		}
		if f&(0x0800>>shift) != 0 {
			if !need(8) {
				return nil, false
			}
			e.Spectated, e.HasSpectated = binary.LittleEndian.Uint64(p[q:]), true
			q += 8
		}
		if f&(0x2000>>shift) != 0 {
			if !need(4) {
				return nil, false
			}
			cnt := binary.LittleEndian.Uint32(p[q:])
			q += 4
			// Compare in uint64 so that a huge count cannot overflow the product.
			if uint64(cnt)*controllerListItemLen > uint64(len(p)-q) {
				return nil, false
			}
			q += int(cnt) * controllerListItemLen
		}
		els = append(els, e)
	}
	if q != len(p) {
		return nil, false
	}
	return els, true
}

// DetectControllerLayout returns the one layout under which every non-empty payload parses
// exactly; false when none or more than one does, or when no payload is non-empty.
func DetectControllerLayout(payloads [][]byte) (ControllerLayout, bool) {
	var found ControllerLayout
	matches := 0
	for _, l := range controllerLayouts {
		ok, nonEmpty := true, 0
		for _, p := range payloads {
			if len(p) == 0 {
				continue
			}
			nonEmpty++
			if _, ok = ParseControllerEntry(p, l); !ok {
				break
			}
		}
		if ok && nonEmpty > 0 {
			found, matches = l, matches+1
		}
	}
	if matches != 1 {
		return 0, false
	}
	return found, true
}
