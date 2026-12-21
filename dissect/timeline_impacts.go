package dissect

// TimelineImpacts is every decal of the Decal channel (impacts.go): bullet, blood and the unnamed
// families, the channel's prelude block first, at the channel's opening frame, then the stream in
// buffer order. Nil when the round has no Decal channel or any of its entries does not parse exactly;
// an empty list means the channel was read and held nothing.
type TimelineImpacts struct {
	Events []TimelineImpact `json:"events"`
}

// TimelineImpact is one decal. Asset is its asset id (the u32 at hex digits 8..15, little-endian, is
// its family: 2 bullet, 3 blood spatter, 6 blood trail on our replays). Entity is the handle it
// landed on; Victim is set only when that handle is a player's character. No record names a shooter,
// and blood decals sit on the world surface, not on the player hit.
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
