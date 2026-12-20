// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestParsePrelude_Fixtures.

package wire

import (
	"bytes"
	"encoding/binary"
)

// PreludeBlock is the payload bounds of one prelude block in the buffer.
type PreludeBlock struct{ Start, End int }

// Prelude is the block chain at the start of the decompressed buffer:
//
//	buffer  = block{x} trailer channel*
//	block   = [len u32][0 u32][payload: len bytes]    len may be 0
//	trailer = [0 u32][N u32][x u32][0 u32]            N = last tick, N > 0; x = number of blocks
//
// The trailer's [N][x][0] is also where Walk's first 45-byte channel header begins (End + 4).
type Prelude struct {
	Blocks   []PreludeBlock
	End      int // offset just past the last block; the trailer starts here
	LastTick uint32
	// Registry is the channel registry of the file prefix (ParseRegistry): row i describes block i.
	// Nil when it was not read or does not fit the blocks (see WithRegistry).
	Registry []RegistryRow
}

// maxPreludeBlocks bounds the chain; the files we hold have 8 to 11 blocks.
const maxPreludeBlocks = 64

const preludeTrailerLen = 16

// ParsePrelude parses the block chain forward from offset 0. Blocks follow one another while the
// u32 at +4 is 0 and the block leaves room for the trailer; the chain ends at the first position
// where that u32 is not 0. ok is true only when at least one block parsed and the 16 bytes there
// are a trailer whose block count equals the number of blocks. It never scans for the start.
func ParsePrelude(b []byte) (Prelude, bool) {
	var p Prelude
	q := 0
	for len(b)-q >= 8 && binary.LittleEndian.Uint32(b[q+4:]) == 0 {
		n := int(binary.LittleEndian.Uint32(b[q:]))
		if n > len(b)-q-8-preludeTrailerLen {
			return Prelude{}, false
		}
		if len(p.Blocks) == maxPreludeBlocks {
			return Prelude{}, false
		}
		p.Blocks = append(p.Blocks, PreludeBlock{Start: q + 8, End: q + 8 + n})
		q += 8 + n
	}
	if len(p.Blocks) == 0 || len(b)-q < preludeTrailerLen {
		return Prelude{}, false
	}
	t := b[q : q+preludeTrailerLen]
	last := binary.LittleEndian.Uint32(t[4:])
	if binary.LittleEndian.Uint32(t) != 0 || last == 0 ||
		binary.LittleEndian.Uint32(t[8:]) != uint32(len(p.Blocks)) || binary.LittleEndian.Uint32(t[12:]) != 0 {
		return Prelude{}, false
	}
	p.End, p.LastTick = q, last
	return p, true
}

// Payload returns the payload of block i, a slice of b.
func (p Prelude) Payload(b []byte, i int) []byte {
	blk := p.Blocks[i]
	return b[blk.Start:blk.End:blk.End]
}

// RegistryRow is one row of the channel registry in the file prefix. Row i describes prelude block i.
type RegistryRow struct {
	Kind        string // the channel name ("HUD", "Controller", ...); "" when the CRC is unknown
	Key         uint64
	First, Last uint32 // First is the frame the channel opens at: 0 for a channel that exists from the start
}

// Bounds and sizes of the file prefix that ParseRegistry reads.
const (
	registryMaxRows   = 64 // the files we hold have 8 to 11 channels
	registryMaxAux    = 1 << 16
	registryAuxLen    = 20
	registryHistLen   = 24
	registryDirLen    = 36 // [bid u32][off u64][size u64][16 bytes]
	registryDirSizeAt = 12 // offset of the size u64 in a dir row
	registryRowLen    = 25 // [key u64][kind u32][first u32][last u32][flag u8][bid u32]
)

// ParseRegistry reads the channel registry from the raw file (the .rec as stored on disk, not the
// decompressed buffer). Container version 8 lays the file prefix out as
//
//	"dissect\0" [version u32 = 8] [label str] [first u32] [last u32] [pairs u64] pairs × ([key str][value str])
//	[opaque u64] [n u32] n × time (12 bytes)
//	[n u32] n × aux (20 bytes)
//	[n u32] n × history (24 bytes)
//	[n u32] n × history dir (36 bytes: [bid u32][off u64][size u64][16 bytes])
//	the history backings: the sum of the dir rows' sizes
//	[n u32] n × registry ([key u64][kind u32][first u32][last u32][flag u8][bid u32])
//
// where str = [len u64][bytes] and kind is the CRC-32 of "<Name>Channel". ok is false unless the
// magic and version 8 match, every string is at most 1 MiB, there are at most 4,096 pairs, at most
// 4,194,304 time entries, at most 65,536 aux, history and dir rows and 1 to 64 registry rows, and
// every read stays inside raw.
func ParseRegistry(raw []byte) ([]RegistryRow, bool) {
	if !bytes.HasPrefix(raw, frameTableMagic) {
		return nil, false
	}
	c := &frameTableCursor{b: raw, p: len(frameTableMagic)}
	if c.u32() != frameTableVersion {
		return nil, false
	}
	c.skipStr() // label
	c.u32()     // first frame
	c.u32()     // last frame
	pairs := c.u64()
	if c.bad || pairs > frameTableMaxPairs {
		return nil, false
	}
	for i := uint64(0); i < pairs && !c.bad; i++ {
		c.skipStr()
		c.skipStr()
	}
	c.u64() // opaque
	times := c.u32()
	if times > frameTableMaxCount {
		return nil, false
	}
	c.take(uint64(times) * frameTableEntryLen)
	for _, rowLen := range []uint64{registryAuxLen, registryHistLen} {
		n := c.u32()
		if n > registryMaxAux {
			return nil, false
		}
		c.take(uint64(n) * rowLen)
	}
	dirs := c.u32()
	if c.bad || dirs > registryMaxAux {
		return nil, false
	}
	var sizes []uint64
	for i := uint32(0); i < dirs && !c.bad; i++ {
		if row := c.take(registryDirLen); row != nil {
			sizes = append(sizes, binary.LittleEndian.Uint64(row[registryDirSizeAt:]))
		}
	}
	for _, n := range sizes {
		c.take(n)
	}
	n := c.u32()
	if c.bad || n == 0 || n > registryMaxRows {
		return nil, false
	}
	rows := make([]RegistryRow, n)
	for i := range rows {
		row := c.take(registryRowLen)
		if row == nil {
			return nil, false
		}
		rows[i] = RegistryRow{
			Kind:  channelNames[binary.LittleEndian.Uint32(row[8:])],
			Key:   binary.LittleEndian.Uint64(row),
			First: binary.LittleEndian.Uint32(row[12:]),
			Last:  binary.LittleEndian.Uint32(row[16:]),
		}
	}
	return rows, true
}

// WithRegistry returns p with Registry set to rows when rows describe p's blocks: one row per block,
// every Kind named and no Kind twice. Otherwise it returns p with Registry nil.
func (p Prelude) WithRegistry(rows []RegistryRow) Prelude {
	p.Registry = nil
	if len(rows) == 0 || len(rows) != len(p.Blocks) {
		return p
	}
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if r.Kind == "" || seen[r.Kind] {
			return p
		}
		seen[r.Kind] = true
	}
	p.Registry = rows
	return p
}

// ChannelPayload returns the prelude block of channel, which holds the channel's first state (rule 8
// of the rec-extract design), and the frame it is stamped with: the registry row's First, the
// channel's opening frame, which is later than 0 for a channel that starts mid-round. The frame comes
// only from the registry, never from the channel header. ok is false when Registry is nil, l has no
// such channel, or the block lies outside b.
func (p Prelude) ChannelPayload(b []byte, l Layout, channel string) (payload []byte, first uint32, ok bool) {
	if p.Registry == nil {
		return nil, 0, false
	}
	if _, inLayout := l.Channel(channel); !inLayout {
		return nil, 0, false
	}
	for i, r := range p.Registry {
		if r.Kind != channel {
			continue
		}
		if i >= len(p.Blocks) {
			return nil, 0, false
		}
		if blk := p.Blocks[i]; blk.Start < 0 || blk.Start > blk.End || blk.End > len(b) {
			return nil, 0, false
		}
		return p.Payload(b, i), r.First, true
	}
	return nil, 0, false
}
