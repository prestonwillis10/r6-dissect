// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseBombRecord_Fixtures.

package wire

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// BombComponent is the bomb component body carried by a bomb's Entity records (Y11S2 build 9838928
// and Y11S3):
//
//	body = [mask u8] 1 byte for each set bit of mask, in bit order, then one 00 byte
//	       0x01 active (0 or 1), 0x02 round flag, 0x04 slot, 0x08 global field
//
// A field is valid only when its bit is set in Mask. Bits above 0x08 are not part of the layout.
type BombComponent struct{ Mask, Active, RoundFlag, Slot, Global byte }

// Bomb component mask bits.
const (
	BombActive    byte = 0x01
	BombRoundFlag byte = 0x02
	BombSlot      byte = 0x04
	BombGlobal    byte = 0x08
)

// BombPlanted is the bit of BombComponent.Global set once the defuser was planted in the round.
// Seen set in every round of ours with a plant completed before the round ended, in no other, and
// never cleared.
const BombPlanted byte = 0x02

// ParseBombComponent parses a component body that ends exactly at the end of b. ok is false when the
// mask is 0 or has a bit above 0x08, when b is not exactly the mask, its field bytes and the 00 tail,
// or when Active is above 1.
func ParseBombComponent(b []byte) (BombComponent, bool) {
	if len(b) == 0 {
		return BombComponent{}, false
	}
	m := b[0]
	if m == 0 || m&^0x0F != 0 || len(b) != 2+bits.OnesCount8(m) || b[len(b)-1] != 0 {
		return BombComponent{}, false
	}
	c := BombComponent{Mask: m}
	fields := b[1 : len(b)-1] // one byte per set bit, in bit order
	if m&BombActive != 0 {
		c.Active, fields = fields[0], fields[1:]
	}
	if m&BombRoundFlag != 0 {
		c.RoundFlag, fields = fields[0], fields[1:]
	}
	if m&BombSlot != 0 {
		c.Slot, fields = fields[0], fields[1:]
	}
	if m&BombGlobal != 0 {
		c.Global = fields[0]
	}
	if c.Active > 1 {
		return BombComponent{}, false
	}
	return c, true
}

// BombRecord is a bomb's long Entity record: one per bomb entity, early in the round.
type BombRecord struct {
	Active  bool
	Slot    int // 1 or 2; not A or B, and not tied to the order of the header's site string
	X, Y, Z float32
}

// bombRecordLen is the payload length of the long record (L = 47 with the tag).
const bombRecordLen = 43

// ParseBombRecord parses the long record of a map bomb. The payload is 43 bytes:
//
//	[0:2]   C0 1F                mask 0x80|0x40, sub-mask 0x1F
//	[2:14]  x, y, z f32 metres   finite
//	[14:18] 00 00 00 00
//	[18:38] not read
//	[38:43] component body with mask exactly 0x07, round flag FF, slot 1 or 2
//
// The tag's first byte is 0x60. Any other shape is not a bomb record.
func ParseBombRecord(tag [4]byte, p []byte) (BombRecord, bool) {
	if tag[0] != 0x60 || len(p) != bombRecordLen || p[0] != 0xC0 || p[1] != 0x1F {
		return BombRecord{}, false
	}
	if binary.LittleEndian.Uint32(p[14:]) != 0 {
		return BombRecord{}, false
	}
	c, ok := ParseBombComponent(p[38:])
	if !ok || c.Mask != BombActive|BombRoundFlag|BombSlot || c.RoundFlag != 0xFF || (c.Slot != 1 && c.Slot != 2) {
		return BombRecord{}, false
	}
	r := BombRecord{Active: c.Active == 1, Slot: int(c.Slot)}
	for i, dst := range []*float32{&r.X, &r.Y, &r.Z} {
		v := math.Float32frombits(binary.LittleEndian.Uint32(p[2+4*i:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return BombRecord{}, false
		}
		*dst = v
	}
	return r, true
}

// ParseBombUpdate parses a component update on a bomb entity: the tag's first byte is 0x60, the
// payload is [40] then a component body to its last byte. Other update shapes on the same entity
// (seen: 80 08 00 80|C0) are not read and give ok false.
func ParseBombUpdate(tag [4]byte, p []byte) (BombComponent, bool) {
	if tag[0] != 0x60 || len(p) < 1 || p[0] != 0x40 {
		return BombComponent{}, false
	}
	return ParseBombComponent(p[1:])
}
