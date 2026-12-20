package dissect

import "encoding/json"

// RoundOutput is the JSON shape of one round. The CLI single-round output, each entry of the
// match output's rounds and the FFI single-round export all marshal this one type, so the three
// stay byte-equal.
type RoundOutput struct {
	Header
	MatchFeedback []MatchUpdate      `json:"matchFeedback"`
	PlayerStats   []PlayerRoundStats `json:"stats"`
	// Bans is nil (key absent) when the replay has no ban view model or the wire pass did not run,
	// and points to an empty list when the view model is there and no operator is banned.
	Bans *[]OperatorBan `json:"bans,omitempty"`
	// set only when the timeline was enabled and could not be built
	TimelineError *TimelineError `json:"timelineError,omitempty"`
	Warnings      []ReadWarning  `json:"warnings,omitempty"`
}

// OperatorBan is one operator ban in force in the round.
type OperatorBan struct {
	TeamIndex int      `json:"teamIndex"` // header team that made the ban
	Side      TeamRole `json:"side"`      // side of the banned operator
	Slot      int      `json:"slot"`      // 0..2, position in that team's list
	// Operator marshals as players[].operator does; nil when the portrait is unknown.
	Operator   *Operator `json:"operator,omitempty"`
	PortraitID uint64    `json:"portraitID"`
	// operatorName names an Operator the operator table does not know (a season newer than this
	// build), as MatchUpdate.operatorName does; "" otherwise.
	operatorName string
}

// MarshalJSON prints an operator newer than the operator table with operatorName, as Player and
// MatchUpdate do; any other ban marshals exactly as the plain struct does.
func (b OperatorBan) MarshalJSON() ([]byte, error) {
	type plain OperatorBan
	if b.Operator == nil || b.operatorName == "" || b.Operator.Known() {
		return json.Marshal(plain(b))
	}
	return json.Marshal(struct {
		plain
		Operator stringerIntMarshal `json:"operator"`
	}{plain(b), stringerIntMarshal{Name: b.operatorName, ID: int(*b.Operator)}})
}

// Output returns the round's output after Read.
func (r *Reader) Output() RoundOutput {
	out := RoundOutput{
		Header:        r.Header,
		MatchFeedback: r.MatchFeedback,
		PlayerStats:   r.PlayerStats(),
		TimelineError: r.timelineErr,
		Warnings:      r.Warnings,
	}
	if r.bansRead {
		bans := r.bans
		if bans == nil {
			bans = []OperatorBan{}
		}
		out.Bans = &bans
	}
	return out
}
