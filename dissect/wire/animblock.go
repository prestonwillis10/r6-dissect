// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestReadAnimState_Fixtures.

package wire

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math/bits"
)

// AnimSchema names the layout of a character state block: the block's hash, read as a
// little-endian u32. It is the CRC-32 (IEEE) of 16·N zero bytes, N the schema's variable count.
type AnimSchema uint32

// The schemas of the seasons we hold replays of.
const (
	AnimY11S2 AnimSchema = 0x93FD52AC // wire AC52FD93, N 182, block length 717 (build 9838928)
	AnimY11S3 AnimSchema = 0x2405010A // wire 0A010524, N 184, block length 722
)

// String prints the hash in wire order.
func (s AnimSchema) String() string { return fmt.Sprintf("%08X", bits.ReverseBytes32(uint32(s))) }

// animMaxVars bounds the variable count a hash may name.
const animMaxVars = 512

// animMinLen is the shortest block FindAnimBlock accepts.
const animMinLen = 100

// animVars maps the hash of every variable count 1..animMaxVars to the count. It is built once,
// one 16-byte step of the CRC at a time.
var animVars = func() map[uint32]int {
	m := make(map[uint32]int, animMaxVars)
	var zeros [16]byte
	var h uint32
	for n := 1; n <= animMaxVars; n++ {
		h = crc32.Update(h, crc32.IEEETable, zeros[:])
		m[h] = n
	}
	return m
}()

// AnimBlock is a character state block found in an Entity update payload. Offset is that of the
// hash; the block is the Len bytes from it.
type AnimBlock struct {
	Offset, Len, Vars int
	Schema            AnimSchema
}

// FindAnimBlock returns the first block of p whose header checks:
//
//	[len u16][hash u32][n1 u32][n1 bytes][16 u32][16 bytes]    len bytes from the hash, n1 = len − 28
//
// with len at least 100, the block inside p, and the hash the CRC-32 of 16·N zero bytes for N in
// 1..512. A schema found here is not necessarily one ReadAnimState reads.
func FindAnimBlock(p []byte) (AnimBlock, bool) {
	for i := 2; i+animMinLen <= len(p); i++ {
		n := int(binary.LittleEndian.Uint16(p[i-2:]))
		if n < animMinLen || n > len(p)-i {
			continue
		}
		if binary.LittleEndian.Uint32(p[i+4:]) != uint32(n-28) || binary.LittleEndian.Uint32(p[i+n-20:]) != 16 {
			continue
		}
		h := binary.LittleEndian.Uint32(p[i:])
		if vars, ok := animVars[h]; ok {
			return AnimBlock{Offset: i, Len: n, Vars: vars, Schema: AnimSchema(h)}, true
		}
	}
	return AnimBlock{}, false
}

// animLayout is where a schema keeps the fields read, as offsets from the hash. The death word,
// stance, damage class, hit side and hit zone are at the same offsets in both schemas.
type animLayout struct {
	length, vars                 int
	loco, lean, gait, aim, blend int
}

const (
	animDeathOff  = 16
	animStanceOff = 28
	animClassOff  = 44
	animSideOff   = 56
	animZoneOff   = 60
)

var animLayouts = map[AnimSchema]animLayout{
	AnimY11S2: {length: 717, vars: 182, loco: 68, lean: 184, gait: 188, aim: 340, blend: 464},
	AnimY11S3: {length: 722, vars: 184, loco: 64, lean: 136, gait: 144, aim: 348, blend: 484},
}

// AnimState is the part of a character state block that is read. Every field is a u32 or f32
// little-endian word at its schema's offset.
type AnimState struct {
	Schema         AnimSchema
	Lean, AimBlend float32 // lean −90, 0 or 90 on our replays; blend in [0, 1]
	Aim            bool    // the aim word is not 0 (0 or 1 on our replays)

	DeathWord   uint32 // 256 on exactly the samples with locomotion 6
	Stance      uint32 // 0, 1 or 2 on our replays
	Locomotion  uint32 // 6 dead, 7 downed
	Gait        uint32 // 0..5 on our replays
	DamageClass uint32 // of the last hit taken
	HitSide     uint32 // of the last hit taken
	HitZone     uint32 // of the last hit taken; 1 and 17 are the head
}

// ReadAnimState reads the block b of p. It is false unless b lies in p, starts at its schema's hash
// and is of a schema we hold replays of, with that schema's length and variable count (season gate).
func ReadAnimState(p []byte, b AnimBlock) (AnimState, bool) {
	l, ok := animLayouts[b.Schema]
	if !ok || b.Len != l.length || b.Vars != l.vars || b.Offset < 0 || b.Offset > len(p)-l.length {
		return AnimState{}, false
	}
	blk := p[b.Offset : b.Offset+l.length]
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(blk[off:]) }
	if AnimSchema(u(0)) != b.Schema {
		return AnimState{}, false
	}
	return AnimState{
		Schema:      b.Schema,
		Lean:        f32At(blk, l.lean),
		AimBlend:    f32At(blk, l.blend),
		Aim:         u(l.aim) != 0,
		DeathWord:   u(animDeathOff),
		Stance:      u(animStanceOff),
		Locomotion:  u(l.loco),
		Gait:        u(l.gait),
		DamageClass: u(animClassOff),
		HitSide:     u(animSideOff),
		HitZone:     u(animZoneOff),
	}, true
}

// Dead reports the dead state: locomotion 6 with the death word 256.
func (s AnimState) Dead() bool { return s.Locomotion == 6 && s.DeathWord == 256 }

// Downed reports the downed state: locomotion 7.
func (s AnimState) Downed() bool { return s.Locomotion == 7 }
