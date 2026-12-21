package data

import _ "embed"

// Items is the item catalog shipped with the parser.
//
//go:embed items.tsv
var Items []byte

// RoomCells is the room at each place of the maps in it (dissect.RoomAt).
//
//go:embed room_cells.txt
var RoomCells []byte

// Floors is the floor heights of the maps in it (dissect.FloorAt).
//
//go:embed floors.tsv
var Floors []byte

// Sites is the bomb site of each pair of active bombs in it.
//
//go:embed sites.tsv
var Sites []byte
