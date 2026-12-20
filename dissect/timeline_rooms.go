package dissect

// TimelineRooms is the rooms players were in, read from the HUD. Changes are filled by rec-extract
// section 08, Floors and the "lookup" changes by section 09. Nil until then.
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

// TimelineRoomChange is one change of the room a player is in.
type TimelineRoomChange struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Room        string   `json:"room"`
	Via         string   `json:"via"`    // "body" | "device"
	Status      string   `json:"status"` // "observed" (HUD text) | "lookup" (position in a room cell)
}
