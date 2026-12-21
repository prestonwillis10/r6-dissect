package dissect

// TimelineWatching is the time players spent looking through something other than their own
// character, read from the Controller channel's observed entity (watching.go). The channel does not
// say what the entity is: a drone, a camera, or another player's character (a Skopos body). Nil when
// the channel's layout is not recognised, it has no prelude entry (or that entry is empty or does not
// parse), the clock has no known phase, or the frame time table does not cover both the prelude
// entry's frame and the round end.
type TimelineWatching struct {
	Sessions []TimelineWatchSession `json:"sessions"` // one per change of observed device
	Totals   []TimelineWatchTotal   `json:"totals"`   // one per player
}

// TimelineWatchSession is one stretch of a player observing one entity, from the tick the entity
// was first named to the tick another value replaced it, or the round end (the World end entry,
// else clock.tickLast). Phase is the clock phase at StartTick (the first phase for a session that
// starts before it). AfterDeath is true when the session started at or after the player's death; a
// session the player was in when they died keeps false.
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

// TimelineWatchTotal is one player's watching time over the round, in header order. Each session
// is cut at the Prep, Action and death ticks: PrepSeconds is time from Prep to Action while alive,
// ActionSeconds time from Action on (PostPlant included) while alive, AfterDeathSeconds time after
// the death. Time before Prep (the first clock phase) counts nowhere. Devices counts distinct
// entities.
type TimelineWatchTotal struct {
	Player            string  `json:"player"`
	PrepSeconds       float64 `json:"prepSeconds"`
	ActionSeconds     float64 `json:"actionSeconds"`
	AfterDeathSeconds float64 `json:"afterDeathSeconds"`
	Sessions          int     `json:"sessions"`
	Devices           int     `json:"devices"`
}
