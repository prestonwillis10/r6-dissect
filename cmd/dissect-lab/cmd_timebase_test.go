package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRun_Timebase(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"timebase", fixture(t, "Y11S3", "custom_lair_plant_stop.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 1 {
		t.Fatalf("%d lines: %s", len(lines), clip(out.String()))
	}
	var got struct {
		Container      uint32  `json:"container"`
		Table          bool    `json:"table"`
		Frames         int     `json:"frames"`
		FirstFrame     uint32  `json:"firstFrame"`
		LastFrame      uint32  `json:"lastFrame"`
		SpanSeconds    float64 `json:"spanSeconds"`
		TicksPerSecond float64 `json:"ticksPerSecond"`
		LastTick       uint32  `json:"lastTick"`
		TicksOutside   int     `json:"ticksOutside"`
		WorldEntries   int     `json:"worldEntries"`
		WorldParsed    int     `json:"worldParsed"`
		World          []struct {
			Tick       uint32  `json:"tick"`
			DurationMs *uint32 `json:"durationMs"`
			Phase      *uint16 `json:"phase"`
		} `json:"world"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Container != 8 || !got.Table || got.Frames != 38034 || got.FirstFrame != 0 || got.LastFrame != 38033 ||
		got.SpanSeconds < 195.946 || got.SpanSeconds > 195.948 || got.TicksPerSecond != 194.1 ||
		got.LastTick != 38032 || got.TicksOutside != 0 || got.WorldEntries != 4 || got.WorldParsed != 4 {
		t.Errorf("%+v", got)
	}
	if len(got.World) != 4 {
		t.Fatalf("world %+v", got.World)
	}
	end := got.World[3]
	if end.Tick != 37448 || end.DurationMs == nil || *end.DurationMs != 3000 || end.Phase == nil || *end.Phase != 0x10 {
		t.Errorf("end entry %+v", end)
	}
	if first := got.World[0]; first.Tick != 12 || first.DurationMs == nil || *first.DurationMs != 45000 || first.Phase != nil {
		t.Errorf("first entry %+v", first)
	}

	// (frames − 1) / span: 12565 / 104.614 s rounds to 120.11 (12566 / 104.614 s would be 120.12).
	out.Reset()
	if code := run([]string{"timebase", fixture(t, "Y11S2", "custom_early_plant.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	var early map[string]any
	if err := json.Unmarshal(out.Bytes(), &early); err != nil {
		t.Fatal(err)
	}
	if early["ticksPerSecond"] != 120.11 || early["frames"] != float64(12566) {
		t.Errorf("early_plant: %v", early)
	}

	// A file whose table lives inside the compressed data (container 7 or earlier) reports no table.
	out.Reset()
	if code := run([]string{"timebase", fixture(t, "Y8S1", "quick_1.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	var legacy map[string]any
	if err := json.Unmarshal(out.Bytes(), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy["table"] != false || legacy["container"] != float64(7) || legacy["walkError"] == nil {
		t.Errorf("Y8S1: %v", legacy)
	}
	for _, k := range []string{"frames", "spanSeconds", "ticksPerSecond"} {
		if _, ok := legacy[k]; ok {
			t.Errorf("Y8S1 has %q without a table: %v", k, legacy)
		}
	}
}
