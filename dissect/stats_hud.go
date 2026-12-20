package dissect

// PlayerHUDStats is what one player's HUD view model counted this round. It is declared by
// rec-extract section 02 and filled by section 03, which sets Player.hud from its tracker's finish;
// it is nil, and "hud" absent from the round JSON, until then.
type PlayerHUDStats struct {
	ShotsFired     int `json:"shotsFired"` // rounds that left a magazine, all slots
	ShotsPrimary   int `json:"shotsPrimary"`
	ShotsSecondary int `json:"shotsSecondary"`
	ShotsAbility   int `json:"shotsAbility"`
	Reloads        int `json:"reloads"`
	GadgetsUsed    int `json:"gadgetsUsed"` // falls of the secondary gadget count in the action phase
	AbilityUses    int `json:"abilityUses"` // falls of the operator ability's charge count in the action phase
	HitsTaken      int `json:"hitsTaken"`   // damage pulses
}

// hudStatsOf returns the HUD stats of Header.Players[i], nil when none were read.
func (r *Reader) hudStatsOf(i int) *PlayerHUDStats {
	if i < 0 || i >= len(r.Header.Players) {
		return nil
	}
	return r.Header.Players[i].hud
}
