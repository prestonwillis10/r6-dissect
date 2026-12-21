package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestRun_BombSite(t *testing.T) {
	path := fixture(t, "Y11S2", "custom_early_plant.rec")
	var out, errb bytes.Buffer
	if code := run([]string{"bombsite", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 1 {
		t.Fatalf("%d lines: %s", len(lines), clip(out.String()))
	}
	var got struct {
		Map struct {
			ID int64 `json:"id"`
		} `json:"map"`
		GameMode struct {
			Name string `json:"name"`
		} `json:"gamemode"`
		BombSite *struct {
			Bombs []struct {
				Entity string `json:"entity"`
				Slot   int    `json:"slot"`
			} `json:"bombs"`
			Planted     bool    `json:"planted"`
			PlantedTick *uint32 `json:"plantedTick"`
		} `json:"bombSite"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Map.ID != 418119057546 || got.GameMode.Name != "Bomb" {
		t.Errorf("map %d, gamemode %q; want 418119057546, Bomb", got.Map.ID, got.GameMode.Name)
	}
	bs := got.BombSite
	if bs == nil || len(bs.Bombs) != 2 || bs.Bombs[0].Entity != "acbdd65961000000" || bs.Bombs[0].Slot != 1 ||
		bs.Bombs[1].Entity != "21c4d65961000000" || bs.Bombs[1].Slot != 2 || !bs.Planted || bs.PlantedTick == nil || *bs.PlantedTick != 12148 {
		t.Fatalf("bombSite: %s", lines[0])
	}

	out.Reset()
	if code := run([]string{"bombsite", "--updates", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines = nonEmptyLines(out.String())
	if len(lines) != 11 {
		t.Fatalf("%d lines with --updates, want 1 + 10: %s", len(lines), clip(out.String()))
	}
	long := 0
	var prev uint32
	for _, ln := range lines[1:] {
		var u struct {
			Tick    uint32 `json:"tick"`
			Entity  string `json:"entity"`
			Len     int    `json:"len"`
			Payload string `json:"payload"`
		}
		if err := json.Unmarshal([]byte(ln), &u); err != nil {
			t.Fatal(err)
		}
		p, err := hex.DecodeString(u.Payload)
		if err != nil || len(p)+4 != u.Len || (u.Entity != bs.Bombs[0].Entity && u.Entity != bs.Bombs[1].Entity) || u.Tick < prev {
			t.Errorf("update line %s", ln)
		}
		prev = u.Tick
		if u.Len == 47 {
			long++
		}
	}
	if long != 2 {
		t.Errorf("%d long records among the updates, want 2", long)
	}
}
