// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestParseFrameTable_Fixtures.

package dissect

import (
	"bytes"
	"encoding/binary"
	"math"
)

// The frame time table sits in the file prefix, before the first compressed frame (container version 8):
//
//	"dissect\0" [version u32] [label str] [firstFrame u32] [lastFrame u32]
//	[pairs u64] pairs × ([key str][value str])       str = [len u64][bytes]
//	[opaque u64] [count u32] count × ([frame u32][seconds f64])
//
// A frame is a tick of the envelopes in the decompressed buffer.
const (
	frameTableVersion  = 8
	frameTableMaxStr   = 1 << 20 // bytes per str
	frameTableMaxPairs = 4096
	frameTableMaxCount = 4 << 20 // entries
	frameTableEntryLen = 12      // [frame u32][seconds f64]
)

var frameTableMagic = []byte("dissect\x00")

// frameTableCursor reads little-endian values from the file prefix; any read past the end sets bad.
type frameTableCursor struct {
	b   []byte
	p   int
	bad bool
}

func (c *frameTableCursor) take(n uint64) []byte {
	if c.bad || n > uint64(len(c.b)-c.p) {
		c.bad = true
		return nil
	}
	out := c.b[c.p : c.p+int(n)]
	c.p += int(n)
	return out
}

func (c *frameTableCursor) u32() uint32 {
	if b := c.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (c *frameTableCursor) u64() uint64 {
	if b := c.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// skipStr skips one [len u64][bytes] string; it fails above frameTableMaxStr or past the buffer.
func (c *frameTableCursor) skipStr() {
	n := c.u64()
	if n > frameTableMaxStr {
		c.bad = true
		return
	}
	c.take(n)
}

// ParseFrameTable is parseFrameTable for tools outside the package (dissect-lab); raw is the whole
// .rec file as stored on disk, not the decompressed buffer.
func ParseFrameTable(raw []byte) (first uint32, seconds []float64, ok bool) {
	return parseFrameTable(raw)
}

// parseFrameTable reads the table from the raw file. seconds[i] belongs to frame first+i.
// ok is false, with first 0 and seconds nil, unless every check holds: the magic, version 8, every
// string at most 1 MiB and inside the buffer, at most 4,096 pairs, count == lastFrame − firstFrame + 1
// and at most 4,194,304 with count × 12 bytes left, frames consecutive from firstFrame, and every
// seconds value finite and not below the one before it.
func parseFrameTable(raw []byte) (first uint32, seconds []float64, ok bool) {
	if !bytes.HasPrefix(raw, frameTableMagic) {
		return 0, nil, false
	}
	c := &frameTableCursor{b: raw, p: len(frameTableMagic)}
	if c.u32() != frameTableVersion || c.bad {
		return 0, nil, false
	}
	c.skipStr() // label
	firstFrame, lastFrame := c.u32(), c.u32()
	pairs := c.u64()
	if c.bad || firstFrame > lastFrame || pairs > frameTableMaxPairs {
		return 0, nil, false
	}
	for i := uint64(0); i < pairs && !c.bad; i++ {
		c.skipStr()
		c.skipStr()
	}
	c.u64() // opaque
	count := c.u32()
	if c.bad || count == 0 || count > frameTableMaxCount || uint64(count) != uint64(lastFrame-firstFrame)+1 ||
		uint64(count)*frameTableEntryLen > uint64(len(raw)-c.p) {
		return 0, nil, false
	}
	entries := c.take(uint64(count) * frameTableEntryLen)
	seconds = make([]float64, count)
	for i := range seconds {
		e := entries[i*frameTableEntryLen:]
		s := math.Float64frombits(binary.LittleEndian.Uint64(e[4:]))
		if binary.LittleEndian.Uint32(e) != firstFrame+uint32(i) || math.IsNaN(s) || math.IsInf(s, 0) ||
			(i > 0 && s < seconds[i-1]) {
			return 0, nil, false
		}
		seconds[i] = s
	}
	return firstFrame, seconds, true
}
