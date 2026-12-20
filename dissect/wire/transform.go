// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestParseTransform_Fixtures.

package wire

import (
	"encoding/binary"
	"math"
)

// Transform is the position and rotation at the start of an Entity update record.
type Transform struct {
	HasPosition bool
	X, Y, Z     float32 // metres, z up
	HasRotation bool
	Quat        [4]float32 // x, y, z, w
}

// updateTag is the first tag byte of an Entity update record.
const updateTag = 0x60

// Bits of the update record's mask byte M (Payload[0]) and sub-mask S (Payload[1]).
const (
	updateHasTransform = 0x80 // M: S follows
	transformPosition  = 0x01 // S: x, y, z f32 and a zero u32
	transformRotation  = 0x02 // S: quaternion x, y, z, w f32
	transformUnknown   = 0xe0 // S: never set on our replays
)

// ParseTransform reads the transform prefix of an Entity update record. ok is false when tag[0] != 0x60, M&0x80
// or S&3 is clear, S&0xE0 is set, a field runs short, the zero word is not 0, a value is not finite, or
// ||q| − 1| > 1e-3. (0, 0, 0) parses; callers drop it. The bits after S&3 (4, 8, 0x10) describe fields that
// follow the transform and are not read.
func ParseTransform(tag [4]byte, payload []byte) (Transform, bool) {
	if tag[0] != updateTag || len(payload) < 2 || payload[0]&updateHasTransform == 0 {
		return Transform{}, false
	}
	s := payload[1]
	if s&(transformPosition|transformRotation) == 0 || s&transformUnknown != 0 {
		return Transform{}, false
	}
	var t Transform
	p := payload[2:]
	if s&transformPosition != 0 {
		if len(p) < 16 || binary.LittleEndian.Uint32(p[12:]) != 0 {
			return Transform{}, false
		}
		t.HasPosition = true
		t.X, t.Y, t.Z = f32At(p, 0), f32At(p, 4), f32At(p, 8)
		if !finite(t.X, t.Y, t.Z) {
			return Transform{}, false
		}
		p = p[16:]
	}
	if s&transformRotation != 0 {
		if len(p) < 16 {
			return Transform{}, false
		}
		t.HasRotation = true
		for i := range t.Quat {
			t.Quat[i] = f32At(p, 4*i)
		}
		q := t.Quat
		if !finite(q[:]...) {
			return Transform{}, false
		}
		n := math.Sqrt(float64(q[0])*float64(q[0]) + float64(q[1])*float64(q[1]) + float64(q[2])*float64(q[2]) + float64(q[3])*float64(q[3]))
		if math.Abs(n-1) > 1e-3 {
			return Transform{}, false
		}
	}
	return t, true
}

// Yaw is the heading of local +Y in degrees, counter-clockwise from world +X, in (−180, 180].
func (t Transform) Yaw() float32 {
	x, y, z, w := float64(t.Quat[0]), float64(t.Quat[1]), float64(t.Quat[2]), float64(t.Quat[3])
	deg := float32(math.Atan2(1-2*(x*x+z*z), 2*(x*y-w*z)) * 180 / math.Pi)
	if deg <= -180 {
		deg += 360
	}
	return deg
}

func f32At(b []byte, i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[i:])) }

func finite(vs ...float32) bool {
	for _, v := range vs {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}
