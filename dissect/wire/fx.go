// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseFXEntry_Fixtures.

package wire

import (
	"encoding/binary"
	"encoding/hex"
	"math"
)

// FXAsset is the asset id of an FX start record in file byte order.
type FXAsset [8]byte

func (a FXAsset) String() string { return hex.EncodeToString(a[:]) }

// FXParamPosition is the parameter id of the vector record that carries an effect's position (x, y, z
// in metres, z up; w unused).
var FXParamPosition = FieldID{0x56, 0x95, 0xb5, 0x31}

// FXStart is one start record: a live effect instance begins.
//
//	[asset 8][owner handle 8][instance u32][word20 u32][target handle 8][word32 u32]
//
// A null Owner or Target names nothing. Word20 and Word32 are kept as read; their meaning is not shown.
type FXStart struct {
	Asset          FXAsset
	Owner, Target  Handle
	Instance       uint32
	Word20, Word32 uint32
}

// FXEnd is one end record: the live instance it names ends. The flag bytes are kept as read.
type FXEnd struct {
	Instance uint32
	Flags    [3]byte
}

// FXVector is one vector parameter record of a live instance.
type FXVector struct {
	Instance uint32
	Param    FieldID
	Value    [4]float32
}

// FXEntry is one parsed FX channel entry. Ints, Floats, Quats, Points and Typed count records that
// were parsed and skipped.
type FXEntry struct {
	Mask                               byte
	Starts                             []FXStart
	Vectors                            []FXVector
	Ends                               []FXEnd
	Ints, Floats, Quats, Points, Typed int
}

// Section bits of an FX entry's mask, and the order their sections follow the mask in.
const (
	fxStart  = 0x01
	fxEnd    = 0x02
	fxInt    = 0x04
	fxFloat  = 0x08
	fxVector = 0x10
	fxQuat   = 0x20
	fxPoints = 0x40
	fxTyped  = 0x80
)

var fxSectionOrder = [...]byte{fxStart, fxInt, fxFloat, fxVector, fxQuat, fxEnd, fxPoints, fxTyped}

// Fixed record sizes in bytes.
const (
	fxStartLen  = 36
	fxIntLen    = 12 // [instance u32][param id 4][4 bytes]
	fxFloatLen  = 12 // [instance u32][param id 4][f32]
	fxVectorLen = 24 // [instance u32][param id 4][x y z w f32]
	fxQuatLen   = 24 // [instance u32][param id 4][x y z w f32]
	fxEndLen    = 7
	fxPointsLen = 12 // [instance u32][param id 4][k u32], then k points
	fxPointLen  = 16
	fxTypedMin  = 6 // the shortest typed record
)

// fxTypedLen is the length of a typed record by its type byte, the type byte included. Other types
// are not known and fail the entry.
var fxTypedLen = [...]int{1: 34, 2: 6, 3: 41}

// ParseFXEntry parses one FX channel entry under the Y11 grammar:
//
//	entry = [mask u8], then for each set bit, in the order start, int, float, vector, quat, end,
//	        points, typed: [n u32] and n records
//	start  0x01  36 B  see FXStart
//	int    0x04  12 B  [instance u32][param id 4][4 B]
//	float  0x08  12 B  [instance u32][param id 4][f32]
//	vector 0x10  24 B  [instance u32][param id 4][x y z w f32]
//	quat   0x20  24 B  [instance u32][param id 4][x y z w f32]
//	end    0x02   7 B  [instance u32][3 flag bytes]
//	points 0x40        [instance u32][param id 4][k u32] and k × 16 B
//	typed  0x80        [type u8]…: type 1 is 34 B, type 2 is 6 B, type 3 is 41 B, type byte included
//
// ok is true only when the entry ends on its last byte. A count larger than the bytes left can hold
// fails before anything is allocated for it.
func ParseFXEntry(p []byte) (FXEntry, bool) {
	if len(p) == 0 {
		return FXEntry{}, false
	}
	e := FXEntry{Mask: p[0]}
	c := fxCursor{b: p, q: 1}
	for _, bit := range fxSectionOrder {
		if e.Mask&bit == 0 {
			continue
		}
		n, ok := c.u32()
		if !ok {
			return FXEntry{}, false
		}
		if !c.section(&e, bit, n) {
			return FXEntry{}, false
		}
	}
	if c.q != len(p) {
		return FXEntry{}, false
	}
	return e, true
}

// fxCursor reads an FX entry forward.
type fxCursor struct {
	b []byte
	q int
}

func (c *fxCursor) left() int { return len(c.b) - c.q }

func (c *fxCursor) u32() (uint32, bool) {
	if c.left() < 4 {
		return 0, false
	}
	v := binary.LittleEndian.Uint32(c.b[c.q:])
	c.q += 4
	return v, true
}

// take returns the next n bytes, or nil when fewer are left.
func (c *fxCursor) take(n int) []byte {
	if n < 0 || c.left() < n {
		return nil
	}
	out := c.b[c.q : c.q+n : c.q+n]
	c.q += n
	return out
}

// fits reports whether n records of at least size bytes each can fit in the bytes left.
func (c *fxCursor) fits(n uint32, size int) bool { return uint64(n)*uint64(size) <= uint64(c.left()) }

// section reads the n records of one mask bit into e.
func (c *fxCursor) section(e *FXEntry, bit byte, n uint32) bool {
	switch bit {
	case fxStart:
		if !c.fits(n, fxStartLen) {
			return false
		}
		e.Starts = make([]FXStart, n)
		for i := range e.Starts {
			r := c.take(fxStartLen)
			s := &e.Starts[i]
			copy(s.Asset[:], r)
			s.Owner = handleAt(r, 8)
			s.Instance = binary.LittleEndian.Uint32(r[16:])
			s.Word20 = binary.LittleEndian.Uint32(r[20:])
			s.Target = handleAt(r, 24)
			s.Word32 = binary.LittleEndian.Uint32(r[32:])
		}
	case fxVector:
		if !c.fits(n, fxVectorLen) {
			return false
		}
		e.Vectors = make([]FXVector, n)
		for i := range e.Vectors {
			r := c.take(fxVectorLen)
			v := &e.Vectors[i]
			v.Instance = binary.LittleEndian.Uint32(r)
			copy(v.Param[:], r[4:8])
			for k := range v.Value {
				v.Value[k] = math.Float32frombits(binary.LittleEndian.Uint32(r[8+4*k:]))
			}
		}
	case fxEnd:
		if !c.fits(n, fxEndLen) {
			return false
		}
		e.Ends = make([]FXEnd, n)
		for i := range e.Ends {
			r := c.take(fxEndLen)
			e.Ends[i].Instance = binary.LittleEndian.Uint32(r)
			copy(e.Ends[i].Flags[:], r[4:])
		}
	case fxInt:
		e.Ints = int(n)
		return c.take(fxBytes(n, fxIntLen)) != nil
	case fxFloat:
		e.Floats = int(n)
		return c.take(fxBytes(n, fxFloatLen)) != nil
	case fxQuat:
		e.Quats = int(n)
		return c.take(fxBytes(n, fxQuatLen)) != nil
	case fxPoints:
		if !c.fits(n, fxPointsLen) {
			return false
		}
		for range n {
			if c.take(8) == nil {
				return false
			}
			k, ok := c.u32()
			if !ok || c.take(fxBytes(k, fxPointLen)) == nil {
				return false
			}
		}
		e.Points = int(n)
	case fxTyped:
		if !c.fits(n, fxTypedMin) {
			return false
		}
		for range n {
			if c.left() < 1 {
				return false
			}
			t := int(c.b[c.q])
			if t >= len(fxTypedLen) || fxTypedLen[t] == 0 || c.take(fxTypedLen[t]) == nil {
				return false
			}
		}
		e.Typed = int(n)
	}
	return true
}

// fxBytes is n records of size bytes, or -1 when that does not fit an int (take then fails).
func fxBytes(n uint32, size int) int {
	v := uint64(n) * uint64(size)
	if v > math.MaxInt32 {
		return -1
	}
	return int(v)
}
