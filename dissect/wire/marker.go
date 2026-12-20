// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseMarkerEntry_Fixtures.

package wire

import (
	"encoding/binary"
	"math"
)

// MarkerRecord is one 55-byte ping record of a Marker channel entry. Bytes +12..+15 and +53..+54 are
// not read.
type MarkerRecord struct {
	X, Y, Z    float32 // +0: metres, z up
	Ref        Handle  // +16: the pinger's account bytes (Flag 0) or a character handle (Flag != 0)
	TargetType [8]byte // +24: 0, or the icon asset id of the thing pinged
	Flag       uint32  // +32: 0 a player ping; 1 or 2 a spot
	Audience   uint32  // +36: 3 attack, 4 defense, 5 all, 0
	Source     uint32  // +40
	Number     uint32  // +44: 1..5 on player pings, 0 on spots
	Kind       uint32  // +48: 3, 6 (spot), 1, 2
	Cleared    byte    // +52: non-zero when the ping is removed
}

// Account returns Ref as a little-endian u64, the form of Header.Players[i].ID.
func (m MarkerRecord) Account() uint64 { return binary.LittleEndian.Uint64(m.Ref[:]) }

// MarkerEntry is one parsed Marker channel entry: its ping records and the action u32 at +0 of each
// 42-byte tracked record (the other 38 bytes of a tracked record are not read).
type MarkerEntry struct {
	Records []MarkerRecord
	Actions []uint32
}

const (
	markerRecordLen  = 55
	markerTrackedLen = 42
)

// ParseMarkerEntry parses one Marker channel entry (an envelope payload or the channel's prelude
// block):
//
//	entry = [n u16] n × record(55 B) [m u16] m × tracked(42 B)    len == 2 + 55n + 2 + 42m
//
// ok is false unless the entry has exactly that length; a count that runs past the entry fails
// before anything is allocated.
func ParseMarkerEntry(p []byte) (MarkerEntry, bool) {
	if len(p) < 4 {
		return MarkerEntry{}, false
	}
	n := int(binary.LittleEndian.Uint16(p))
	q := 2 + n*markerRecordLen
	if q+2 > len(p) {
		return MarkerEntry{}, false
	}
	m := int(binary.LittleEndian.Uint16(p[q:]))
	if len(p)-q-2 != m*markerTrackedLen {
		return MarkerEntry{}, false
	}
	var e MarkerEntry
	if n > 0 {
		e.Records = make([]MarkerRecord, n)
	}
	for i := range e.Records {
		r := p[2+i*markerRecordLen:]
		e.Records[i] = MarkerRecord{
			X:        f32At(r, 0),
			Y:        f32At(r, 4),
			Z:        f32At(r, 8),
			Ref:      handleAt(r, 16),
			Flag:     binary.LittleEndian.Uint32(r[32:]),
			Audience: binary.LittleEndian.Uint32(r[36:]),
			Source:   binary.LittleEndian.Uint32(r[40:]),
			Number:   binary.LittleEndian.Uint32(r[44:]),
			Kind:     binary.LittleEndian.Uint32(r[48:]),
			Cleared:  r[52],
		}
		copy(e.Records[i].TargetType[:], r[24:32])
	}
	if m > 0 {
		e.Actions = make([]uint32, m)
	}
	for i := range e.Actions {
		e.Actions[i] = binary.LittleEndian.Uint32(p[q+2+i*markerTrackedLen:])
	}
	return e, true
}

// f32At reads a little-endian f32 at b[o:]; the caller guarantees bounds.
func f32At(b []byte, o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[o:])) }
