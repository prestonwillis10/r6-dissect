package dissect

// RoundOutput is the JSON shape of one round. The CLI single-round output, each entry of the
// match output's rounds and the FFI single-round export all marshal this one type, so the three
// stay byte-equal.
type RoundOutput struct {
	Header
	MatchFeedback []MatchUpdate      `json:"matchFeedback"`
	PlayerStats   []PlayerRoundStats `json:"stats"`
	// set only when the timeline was enabled and could not be built
	TimelineError *TimelineError `json:"timelineError,omitempty"`
	Warnings      []ReadWarning  `json:"warnings,omitempty"`
}

// Output returns the round's output after Read.
func (r *Reader) Output() RoundOutput {
	return RoundOutput{
		Header:        r.Header,
		MatchFeedback: r.MatchFeedback,
		PlayerStats:   r.PlayerStats(),
		TimelineError: r.timelineErr,
		Warnings:      r.Warnings,
	}
}
