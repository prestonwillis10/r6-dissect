package dissect

// TimelineHealth is every player's health over the round, read from the HUD. Filled by rec-extract
// section 03; nil until then.
type TimelineHealth struct {
	Samples []TimelineHealthSample `json:"samples"`
}

// TimelineHealthSample is one change of a player's health or life state.
type TimelineHealthSample struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Health      int      `json:"health"`
	MaxHealth   int      `json:"maxHealth"`
	State       string   `json:"state"` // "alive" | "downed" | "dead"
}
