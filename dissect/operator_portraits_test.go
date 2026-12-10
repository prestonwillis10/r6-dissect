package dissect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestOperatorPortraits_Goldens checks the portrait table against every player of every committed
// golden: the header's rolePortrait resolves to that player's operator id.
func TestOperatorPortraits_Goldens(t *testing.T) {
	files, err := filepath.Glob("test/data/replays/valid/*/*.rec.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no goldens found")
	}
	seen := map[uint64]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			Header struct {
				Players []struct {
					Operator struct {
						ID uint64 `json:"id"`
					} `json:"operator"`
					RolePortrait uint64 `json:"rolePortrait"`
				} `json:"players"`
			} `json:"header"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, p := range g.Header.Players {
			if p.RolePortrait == 0 {
				continue
			}
			seen[p.RolePortrait] = true
			op, ok := OperatorByPortrait(p.RolePortrait)
			if !ok {
				t.Errorf("%s: portrait %d not in the table (operator %d)", f, p.RolePortrait, p.Operator.ID)
				continue
			}
			if uint64(op) != p.Operator.ID {
				t.Errorf("%s: portrait %d = %s (%d), golden operator %d", f, p.RolePortrait, op, uint64(op), p.Operator.ID)
			}
		}
	}
	if len(seen) < 44 {
		t.Errorf("checked %d distinct portraits, want at least 44", len(seen))
	}
}

// TestOperatorPortraits_Unique checks that the table is one to one and that 0 is not a portrait.
func TestOperatorPortraits_Unique(t *testing.T) {
	if op, ok := OperatorByPortrait(0); ok {
		t.Errorf("OperatorByPortrait(0) = %s, want not found", op)
	}
	byOp := map[Operator]uint64{}
	for id, op := range operatorPortraits {
		if !op.Known() {
			t.Errorf("portrait %d maps to %d, not an Operator constant", id, uint64(op))
		}
		if prev, dup := byOp[op]; dup {
			t.Errorf("%s has two portraits: %d and %d", op, prev, id)
		}
		byOp[op] = id
	}
}

// TestOperatorPortraits_FixtureBans pins the portraits of the operators banned in the Y11 fixtures.
func TestOperatorPortraits_FixtureBans(t *testing.T) {
	for id, want := range map[uint64]Operator{
		27880706822:  Kapkan,
		161289666206: Kaid,
		27880706734:  Bandit,
		104189663764: Wamai,
		39149215469:  Mira,
		39149215505:  Ying,
		374667786359: Deimos,
		27880706745:  Blitz,
		374667788040: Grim,
		39149215649:  Dokkaebi,
		433090053400: SolidSnake,
	} {
		got, ok := OperatorByPortrait(id)
		if !ok || got != want {
			t.Errorf("OperatorByPortrait(%d) = %s, %v; want %s", id, got, ok, want)
		}
	}
}
