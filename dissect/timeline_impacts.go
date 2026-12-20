package dissect

// TimelineImpacts is the bullet impacts of the Decal channel. Filled by rec-extract section 11; nil
// until then.
type TimelineImpacts struct {
	Events []TimelineImpact `json:"events"`
}

// TimelineImpact is one bullet impact.
type TimelineImpact struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Asset       string   `json:"asset"`
	X           float32  `json:"x"`
	Y           float32  `json:"y"`
	Z           float32  `json:"z"`
	Entity      string   `json:"entity,omitempty"` // what was hit, when the record names one
	Victim      string   `json:"victim,omitempty"` // when that entity is a player's character
}
