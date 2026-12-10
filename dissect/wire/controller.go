// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestParseControllerEntry_Fixtures.

package wire

import "encoding/binary"

// ControllerLayout names one bit assignment of the Controller channel entry.
type ControllerLayout int

// ControllerY11S2 is the layout of Y11S2 build 9838928 and Y11S3:
//
//	entry   = [n u8] n × element                 ends exactly at the payload end
//	element = [account u64][flags u16]           flags & 0xC000 == 0
//	          1 byte for each set bit of 0x0008 0x0010 0x0020 0x0040 0x0080, in that order
//	          8 bytes if 0x0100; 8 bytes if 0x1000; 8 bytes if 0x0200
//	          8 bytes if 0x0400   (the character entity handle)
//	          8 bytes if 0x0800
//	          [cnt u32] cnt × 9 bytes if 0x2000
const ControllerY11S2 ControllerLayout = 1 // Y11S2 build 9838928 and Y11S3

// controllerLayouts lists every layout DetectControllerLayout tries.
var controllerLayouts = []ControllerLayout{ControllerY11S2}

func (l ControllerLayout) String() string {
	switch l {
	case ControllerY11S2:
		return "Y11S2"
	default:
		return "unknown"
	}
}

// ControllerElement is one element of a Controller channel entry. Only the fields the port uses are
// kept; the parse still checks every field's length.
type ControllerElement struct {
	Account      uint64 // equals a header player's ID
	Flags        uint16
	Character    Handle // the 0x0400 field: the entity the account controls; zero when absent
	HasCharacter bool
}

// controllerListItemLen is the size of one item of the 0x2000 list.
const controllerListItemLen = 9

// ParseControllerEntry parses one Controller channel entry under l. ok is false when the entry is
// empty, when a field runs past the payload, when a flag the layout does not allow is set, when the
// entry does not end exactly at the payload end, or when l is not a known layout. The result is nil
// whenever ok is false.
func ParseControllerEntry(p []byte, l ControllerLayout) ([]ControllerElement, bool) {
	if l != ControllerY11S2 || len(p) == 0 {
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
		if f&0xC000 != 0 {
			return nil, false
		}
		skip := 0
		for _, bit := range [...]uint16{0x0008, 0x0010, 0x0020, 0x0040, 0x0080} {
			if f&bit != 0 {
				skip++
			}
		}
		for _, bit := range [...]uint16{0x0100, 0x1000, 0x0200} {
			if f&bit != 0 {
				skip += 8
			}
		}
		if !need(skip) {
			return nil, false
		}
		q += skip
		if f&0x0400 != 0 {
			if !need(8) {
				return nil, false
			}
			e.Character, e.HasCharacter = handleAt(p, q), true
			q += 8
		}
		if f&0x0800 != 0 {
			if !need(8) {
				return nil, false
			}
			q += 8
		}
		if f&0x2000 != 0 {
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
