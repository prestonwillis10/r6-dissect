package dissect

// TimelineWatching is the time players spent on drones and cameras, read from the Controller
// channel. Filled by rec-extract section 05; nil until then.
type TimelineWatching struct {
	Sessions []TimelineWatchSession `json:"sessions"` // one per change of observed device
	Totals   []TimelineWatchTotal   `json:"totals"`   // one per player
}

// TimelineWatchSession is one stretch of a player observing one device.
type TimelineWatchSession struct {
	Player       string     `json:"player"`
	Entity       string     `json:"entity"`
	StartTick    uint32     `json:"startTick"`
	EndTick      uint32     `json:"endTick"`
	StartSeconds *float64   `json:"startSeconds,omitempty"`
	EndSeconds   *float64   `json:"endSeconds,omitempty"`
	Phase        RoundPhase `json:"phase"`
	AfterDeath   bool       `json:"afterDeath"`
}

// TimelineWatchTotal is one player's watching time over the round.
type TimelineWatchTotal struct {
	Player            string  `json:"player"`
	PrepSeconds       float64 `json:"prepSeconds"`
	ActionSeconds     float64 `json:"actionSeconds"`
	AfterDeathSeconds float64 `json:"afterDeathSeconds"`
	Sessions          int     `json:"sessions"`
	Devices           int     `json:"devices"`
}
