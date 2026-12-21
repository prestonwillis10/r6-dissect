package dissect

// TimelineEffects is the effects of the FX channel whose asset is in the section's table, and the
// blood effects that tell who was hit. Filled by rec-extract section 06 (dissect/effects.go) when the
// timeline is on; nil, and absent, when the round has no FX channel or prelude block, or any FX entry
// does not parse. Effects the FX prelude block started (the round's opening state) are not listed.
type TimelineEffects struct {
	Events []TimelineEffect `json:"events"` // only assets in the section's own table (dissect/fx_assets.go), by tick
	// Hits are the blood effects on a player's character: who was hit and when, never who fired.
	// In the JSON the key is absent whenever no blood effect hits a linked player's character: that is
	// both a recording with no blood effect at all (our Y11S2 rounds) and one whose blood effects sit on
	// no linked character. In memory the two differ: nil means no blood effect was read, and an empty
	// slice means some was read but none hit a linked character (omitempty drops both).
	Hits []TimelineHit `json:"hits,omitempty"`
}

// TimelineEffect is one effect, from its start record to the end record of the same live instance.
type TimelineEffect struct {
	Tick            uint32   `json:"tick"`
	TimeSeconds     *float64 `json:"timeSeconds,omitempty"`
	EndTick         *uint32  `json:"endTick,omitempty"`         // absent when the effect never ended
	DurationSeconds *float64 `json:"durationSeconds,omitempty"` // end minus start through the frame table
	Asset           string   `json:"asset"`                     // 16 hex digits
	Kind            string   `json:"kind"`                      // our label from the section's table: "reinforcement", "smoke", "explosion" or "fire"
	HasPosition     bool     `json:"hasPosition"`               // false: the record gave no position (or z exactly −100), and x, y, z are 0
	X               float32  `json:"x"`
	Y               float32  `json:"y"`
	Z               float32  `json:"z"`
	Entity          string   `json:"entity,omitempty"` // owner entity, when the record names one
}

// TimelineHit is one blood effect on a player's character. Victim is the header player the
// Controller channel ties that character to. AfterDeath is true when the effect starts at a tick
// later than the victim's Kill event: blood on the body, not a hit on a living player. A hit at the
// Kill event's tick, and a hit on a victim with no Kill event, are not after death.
type TimelineHit struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Victim      string   `json:"victim"`
	Entity      string   `json:"entity"`
	AfterDeath  bool     `json:"afterDeath,omitempty"`
}
