package dissect

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// outputDecl is one type the rec-extract series declares, with its fields in contract order.
type outputDecl struct {
	v      any
	fields []string
}

// outputDecls are the 20 types of contract sections 6.2 and 6.3, fields in contract order.
var outputDecls = []outputDecl{
	{PlayerHUDStats{}, []string{"ShotsFired", "ShotsPrimary", "ShotsSecondary", "ShotsAbility", "Reloads", "GadgetsUsed", "AbilityUses", "HitsTaken"}},
	{TimelineHealth{}, []string{"Samples"}},
	{TimelineHealthSample{}, []string{"Tick", "TimeSeconds", "Player", "Health", "MaxHealth", "State"}},
	{TimelineWatching{}, []string{"Sessions", "Totals"}},
	{TimelineWatchSession{}, []string{"Player", "Entity", "StartTick", "EndTick", "StartSeconds", "EndSeconds", "Phase", "AfterDeath"}},
	{TimelineWatchTotal{}, []string{"Player", "PrepSeconds", "ActionSeconds", "AfterDeathSeconds", "Sessions", "Devices"}},
	{TimelineEffects{}, []string{"Events", "Hits"}},
	{TimelineEffect{}, []string{"Tick", "TimeSeconds", "EndTick", "DurationSeconds", "Asset", "Kind", "HasPosition", "X", "Y", "Z", "Entity"}},
	{TimelineHit{}, []string{"Tick", "TimeSeconds", "Victim", "Entity", "AfterDeath"}},
	{TimelineBombSite{}, []string{"Bombs", "Planted", "PlantedTick", "PlantedSeconds", "Site", "SiteStatus"}},
	{TimelineBomb{}, []string{"Entity", "Slot", "X", "Y", "Z", "Room"}},
	{TimelineRooms{}, []string{"Changes", "Floors"}},
	{TimelineFloorChange{}, []string{"Tick", "TimeSeconds", "Player", "Floor", "Status"}},
	{TimelineRoomChange{}, []string{"Tick", "TimeSeconds", "Player", "Room", "Via", "Status"}},
	{TimelinePawnState{}, []string{"Stance"}},
	{TimelineStanceTotal{}, []string{"Player", "StandSeconds", "CrouchSeconds", "ProneSeconds", "LeanSeconds", "AimSeconds"}},
	{TimelinePings{}, []string{"Events"}},
	{TimelinePing{}, []string{"Tick", "TimeSeconds", "Player", "Kind", "X", "Y", "Z", "TargetType", "Victim"}},
	{TimelineImpacts{}, []string{"Events"}},
	{TimelineImpact{}, []string{"Tick", "TimeSeconds", "Asset", "X", "Y", "Z", "Entity", "Victim"}},
}

// outputOmitEmpty is every field of outputDecls that carries omitempty (type.field); no other does.
// Every *float64 and *uint32 field is in it.
var outputOmitEmpty = map[string]bool{
	"TimelineHealthSample.TimeSeconds":  true,
	"TimelineWatchSession.StartSeconds": true, "TimelineWatchSession.EndSeconds": true,
	"TimelineEffects.Hits":       true,
	"TimelineEffect.TimeSeconds": true, "TimelineEffect.EndTick": true, "TimelineEffect.DurationSeconds": true,
	"TimelineEffect.Entity":        true,
	"TimelineHit.TimeSeconds":      true,
	"TimelineHit.AfterDeath":       true,
	"TimelineBombSite.PlantedTick": true, "TimelineBombSite.PlantedSeconds": true,
	"TimelineBombSite.Site": true, "TimelineBombSite.SiteStatus": true,
	"TimelineBomb.Room":               true,
	"TimelineRooms.Floors":            true,
	"TimelineFloorChange.TimeSeconds": true,
	"TimelineRoomChange.TimeSeconds":  true,
	"TimelinePing.TimeSeconds":        true,
	"TimelinePing.Player":             true,
	"TimelinePing.TargetType":         true,
	"TimelinePing.Victim":             true,
	"TimelineImpact.TimeSeconds":      true,
	"TimelineImpact.Entity":           true,
	"TimelineImpact.Victim":           true,
}

// lowerCamel lowers the first letter of a Go field name: "BombSite" → "bombSite", "X" → "x".
func lowerCamel(name string) string { return strings.ToLower(name[:1]) + name[1:] }

func TestOutputDeclarations_Tags(t *testing.T) {
	if len(outputDecls) != 20 {
		t.Fatalf("%d declared types, want 20", len(outputDecls))
	}
	used := map[string]bool{}
	for _, d := range outputDecls {
		typ := reflect.TypeOf(d.v)
		var got []string
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			got = append(got, f.Name)
			key := typ.Name() + "." + f.Name
			want := lowerCamel(f.Name)
			if outputOmitEmpty[key] {
				want += ",omitempty"
				used[key] = true
			}
			if tag := f.Tag.Get("json"); tag != want {
				t.Errorf("%s: json tag %q, want %q", key, tag, want)
			}
			if k := f.Type.Kind(); k == reflect.Pointer && !outputOmitEmpty[key] {
				t.Errorf("%s: a pointer field without omitempty", key)
			}
		}
		if !reflect.DeepEqual(got, d.fields) {
			t.Errorf("%s fields %v, want %v", typ.Name(), got, d.fields)
		}
	}
	for key := range outputOmitEmpty {
		if !used[key] {
			t.Errorf("%s is listed omitempty but is not a declared field", key)
		}
	}

	tags := []struct {
		v     any
		field string
		json  string
		deep  string
	}{
		{Team{}, "ResultCode", "resultCode,omitempty", ""},
		{PlayerRoundStats{}, "HUD", "hud,omitempty", ""},
		{Player{}, "hud", "-", "-"},
		{Header{}, "TimestampLocal", "timestampLocal,omitempty", ""},
		{Header{}, "registry", "", "-"},
	}
	for _, c := range tags {
		f, ok := reflect.TypeOf(c.v).FieldByName(c.field)
		if !ok {
			t.Errorf("%T has no field %s", c.v, c.field)
			continue
		}
		if f.Tag.Get("json") != c.json || f.Tag.Get("deep") != c.deep {
			t.Errorf("%T.%s: tags json %q deep %q, want %q and %q", c.v, c.field, f.Tag.Get("json"), f.Tag.Get("deep"), c.json, c.deep)
		}
	}
	if f, _ := reflect.TypeOf(Team{}).FieldByName("ResultCode"); f.Type != reflect.TypeOf((*int)(nil)) {
		t.Errorf("Team.ResultCode is %v, want *int", f.Type)
	}
	if f, _ := reflect.TypeOf(PlayerRoundStats{}).FieldByName("HUD"); f.Type != reflect.TypeOf((*PlayerHUDStats)(nil)) {
		t.Errorf("PlayerRoundStats.HUD is %v, want *PlayerHUDStats", f.Type)
	}

	// Timeline gains Health … Impacts right after Reinforcements, in contract order.
	tl := reflect.TypeOf(Timeline{})
	var names []string
	for i := 0; i < tl.NumField(); i++ {
		names = append(names, tl.Field(i).Name)
	}
	wantTL := []string{"Version", "Clock", "Entities", "Events", "Positions", "Reinforcements",
		"Health", "Watching", "Effects", "BombSite", "Rooms", "PawnState", "Pings", "Impacts", "Coverage"}
	if !reflect.DeepEqual(names, wantTL) {
		t.Errorf("Timeline fields %v, want %v", names, wantTL)
	}
	wantTypes := map[string]any{
		"Health": (*TimelineHealth)(nil), "Watching": (*TimelineWatching)(nil), "Effects": (*TimelineEffects)(nil),
		"BombSite": (*TimelineBombSite)(nil), "Rooms": (*TimelineRooms)(nil), "PawnState": (*TimelinePawnState)(nil),
		"Pings": (*TimelinePings)(nil), "Impacts": (*TimelineImpacts)(nil),
	}
	for name, v := range wantTypes {
		f, _ := tl.FieldByName(name)
		if f.Type != reflect.TypeOf(v) {
			t.Errorf("Timeline.%s is %v, want %T", name, f.Type, v)
		}
		if want := lowerCamel(name) + ",omitempty"; f.Tag.Get("json") != want {
			t.Errorf("Timeline.%s: json tag %q, want %q", name, f.Tag.Get("json"), want)
		}
	}
}

func TestOutputDeclarations_NoNewKeys(t *testing.T) {
	keys := []string{"resultCode", "hud", "health", "watching", "effects", "bombSite", "rooms", "pawnState", "pings", "impacts"}
	for _, v := range []any{Team{}, PlayerRoundStats{}, Timeline{}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for _, k := range keys {
			if _, ok := m[k]; ok {
				t.Errorf("%T at its zero value marshals key %q", v, k)
			}
		}
	}
}

func TestHUDStatsHook(t *testing.T) {
	h := threeVThree()
	set := &PlayerHUDStats{ShotsFired: 7, AbilityUses: 1}
	h.Players[1].hud = set
	r := &Reader{Header: h}
	stats := r.PlayerStats()
	for i, s := range stats {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		has := strings.Contains(string(b), `"hud":`)
		switch {
		case i == 1 && (s.HUD != set || !has || !strings.Contains(string(b), `"shotsFired":7`)):
			t.Errorf("row %d: HUD %+v, JSON %s; want the hand-set stats", i, s.HUD, b)
		case i != 1 && (s.HUD != nil || has):
			t.Errorf("row %d: HUD %+v, JSON %s; want the key absent", i, s.HUD, b)
		}
	}
}
