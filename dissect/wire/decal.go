// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseDecalEntry_Fixtures.

package wire

import "encoding/binary"

// DecalRecord is one 82-byte decal of a Decal channel entry. Bytes +16..+31 and +56..+81 are not read.
type DecalRecord struct {
	Target     Handle  // +0: the handle the decal landed on
	Asset      [8]byte // +8: the decal asset; the u32 at +12 is its family
	X, Y, Z    float32 // +32: metres, z up
	NX, NY, NZ float32 // +44: the surface normal, a unit vector
}

// Family returns the u32 at +12 of the record (Asset[4:8], little-endian): 2 bullet, 3 blood spatter
// and 6 blood trail on our replays; other values are not named.
func (d DecalRecord) Family() uint32 { return binary.LittleEndian.Uint32(d.Asset[4:]) }

// DecalEntry is one parsed Decal channel entry: its decals and the number of zone records after them
// (the zone records' contents are not read).
type DecalEntry struct {
	Decals []DecalRecord
	Zones  int
}

const (
	decalRecordLen = 82
	// Caps on the counts; our replays' maxima were not measured.
	decalMaxRecords = 4096
	decalMaxZones   = 32
)

// ParseDecalEntry parses one Decal channel entry (an envelope payload or the channel's prelude block):
//
//	entry = [n u32] n × decal(82 B) [ [z u32] z × zone ]    the zone list only when bytes remain
//	zone  = [action u8] then 28 bytes when action is 1, 12 bytes when it is 0
//
// ok is false unless the walk ends exactly at len(p), n <= 4096, z <= 32 and every zone action is 0
// or 1. A count that runs past the entry fails before anything is allocated.
func ParseDecalEntry(p []byte) (DecalEntry, bool) {
	if len(p) < 4 {
		return DecalEntry{}, false
	}
	n := binary.LittleEndian.Uint32(p)
	if n > decalMaxRecords {
		return DecalEntry{}, false
	}
	q := 4 + int(n)*decalRecordLen
	if q > len(p) {
		return DecalEntry{}, false
	}
	zones := 0
	if q < len(p) {
		if len(p)-q < 4 {
			return DecalEntry{}, false
		}
		z := binary.LittleEndian.Uint32(p[q:])
		if z > decalMaxZones {
			return DecalEntry{}, false
		}
		q += 4
		for range z {
			if q >= len(p) {
				return DecalEntry{}, false
			}
			switch p[q] {
			case 1:
				q += 1 + 28
			case 0:
				q += 1 + 12
			default:
				return DecalEntry{}, false
			}
		}
		if q != len(p) {
			return DecalEntry{}, false
		}
		zones = int(z)
	}
	var e DecalEntry
	if n > 0 {
		e.Decals = make([]DecalRecord, n)
	}
	for i := range e.Decals {
		r := p[4+i*decalRecordLen:]
		e.Decals[i] = DecalRecord{
			Target: handleAt(r, 0),
			X:      f32At(r, 32), Y: f32At(r, 36), Z: f32At(r, 40),
			NX: f32At(r, 44), NY: f32At(r, 48), NZ: f32At(r, 52),
		}
		copy(e.Decals[i].Asset[:], r[8:16])
	}
	e.Zones = zones
	return e, true
}
