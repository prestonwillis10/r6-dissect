package dissect

// TimelineRooms is the rooms players were in. The "observed" changes are the room names the HUD
// showed (rec-extract section 08, Y11S2): it is nil when the round wrote no non-empty name, as on
// Y11S3. Floors and the "lookup" changes are filled by section 09.
type TimelineRooms struct {
	Changes []TimelineRoomChange  `json:"changes"`
	Floors  []TimelineFloorChange `json:"floors,omitempty"`
}

// TimelineFloorChange is one change of the floor a player is on.
type TimelineFloorChange struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Floor       string   `json:"floor"`
	Status      string   `json:"status"`
}

// TimelineRoomChange is one change of the room a player is in. An "observed" change is a new room
// name the HUD showed for the player's body (Via "body") or for the drone or camera the player looks
// through (Via "device"), as the game wrote it; Room "" means the HUD stopped showing a room (at death,
// mostly). Names written before the action phase are kept, at tick 0 for the prelude.
type TimelineRoomChange struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Room        string   `json:"room"`
	Via         string   `json:"via"`    // "body" | "device"
	Status      string   `json:"status"` // "observed" (HUD text) | "lookup" (position in a room cell)
}
