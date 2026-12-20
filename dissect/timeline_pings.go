package dissect

// TimelinePings is the pings and spots of the Marker channel. Filled by rec-extract section 11; nil
// until then.
type TimelinePings struct {
	Events []TimelinePing `json:"events"`
}

// TimelinePing is one ping or spot.
type TimelinePing struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player,omitempty"` // the pinger; omitted on a "spot", which names no pinger
	Kind        string   `json:"kind"`             // "ping" | "spot"
	X           float32  `json:"x"`
	Y           float32  `json:"y"`
	Z           float32  `json:"z"`
	TargetType  string   `json:"targetType,omitempty"` // asset id of the thing pinged, 16 hex digits
	Victim      string   `json:"victim,omitempty"`     // "spot" only: whose character was marked
}
