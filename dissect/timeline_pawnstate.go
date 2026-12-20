package dissect

// TimelinePawnState is each player's time in each stance. Filled by rec-extract section 10 part B;
// nil until then.
type TimelinePawnState struct {
	Stance []TimelineStanceTotal `json:"stance"`
}

// TimelineStanceTotal is one player's stance totals over the round.
type TimelineStanceTotal struct {
	Player        string  `json:"player"`
	StandSeconds  float64 `json:"standSeconds"`
	CrouchSeconds float64 `json:"crouchSeconds"`
	ProneSeconds  float64 `json:"proneSeconds"`
	LeanSeconds   float64 `json:"leanSeconds"`
	AimSeconds    float64 `json:"aimSeconds"`
}
