// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestParsePrelude_Fixtures.

package wire

import "encoding/binary"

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
