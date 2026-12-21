package dissect

// TimelinePings is the pings and spots of the Marker channel (pings.go): the channel's prelude block
// first, at the channel's opening frame, then the stream in buffer order, with re-sent and cleared
// records left out. Nil when the round has no Marker channel or any of its entries does not parse
// exactly; an empty list means the channel was read and held nothing.
type TimelinePings struct {
	Events []TimelinePing `json:"events"`
}

// TimelinePing is one ping or spot. A "ping" names its pinger; a "spot" names whose character was
// marked, and no record names who spotted it.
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
