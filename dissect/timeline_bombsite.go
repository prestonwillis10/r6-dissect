package dissect

// TimelineBombSite is the round's two active bombs and whether one was planted, read from the Entity
// channel (dissect/bombsite.go) in Bomb and QuickMatchBomb rounds from Y11S2 build 9838928; nil when
// the round's bombs were not recognised. Slot 1 and 2 are not A and B. Site, SiteStatus and
// TimelineBomb.Room are section 09's ("lookup"); empty until it fills them.
type TimelineBombSite struct {
	Bombs          []TimelineBomb `json:"bombs"` // the two active bombs
	Planted        bool           `json:"planted"`
	PlantedTick    *uint32        `json:"plantedTick,omitempty"`
	PlantedSeconds *float64       `json:"plantedSeconds,omitempty"`
	Site           string         `json:"site,omitempty"`
	SiteStatus     string         `json:"siteStatus,omitempty"`
}

// TimelineBomb is one active bomb entity.
type TimelineBomb struct {
	Entity string  `json:"entity"`
	Slot   int     `json:"slot"`
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Z      float32 `json:"z"`
	Room   string  `json:"room,omitempty"`
}
