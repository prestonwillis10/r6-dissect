package dissect

// TimelineEffects is the effects of the FX channel whose asset is in the section's table, and the
// blood effects that tell who was hit. Filled by rec-extract section 06; nil until then.
type TimelineEffects struct {
	Events []TimelineEffect `json:"events"` // only assets in the section's own table
	// Hits are the blood effects: who was hit. Absent when the recording has no blood effect at all.
	Hits []TimelineHit `json:"hits,omitempty"`
}

// TimelineEffect is one effect.
type TimelineEffect struct {
	Tick            uint32   `json:"tick"`
	TimeSeconds     *float64 `json:"timeSeconds,omitempty"`
	EndTick         *uint32  `json:"endTick,omitempty"`
	DurationSeconds *float64 `json:"durationSeconds,omitempty"`
	Asset           string   `json:"asset"`       // 16 hex digits
	Kind            string   `json:"kind"`        // from the section's table: "frag", "smoke", …
	HasPosition     bool     `json:"hasPosition"` // false: the record gave no position, and x, y, z are 0
	X               float32  `json:"x"`
	Y               float32  `json:"y"`
	Z               float32  `json:"z"`
	Entity          string   `json:"entity,omitempty"` // owner entity, when the record names one
}

// TimelineHit is one blood effect on a player's character.
type TimelineHit struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Victim      string   `json:"victim"`
	Entity      string   `json:"entity"`
}
