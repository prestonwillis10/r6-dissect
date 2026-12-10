package test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
)

type wantBan struct {
	team, slot int
	op         dissect.Operator
	side       dissect.TeamRole
}

// TestBans_Fixtures reads the bans of the Y11 fixtures through the Reader, and checks that the
// older fixtures, which have no ban view model, have no bans key and no warning.
func TestBans_Fixtures(t *testing.T) {
	const a, d = dissect.Attack, dissect.Defense
	cases := map[string][]wantBan{
		"Y11S2/custom_early_plant.rec": {
			{0, 0, dissect.Kaid, d}, {0, 1, dissect.Bandit, d}, {1, 0, dissect.Ying, a}, {1, 1, dissect.Deimos, a}},
		"Y11S2/custom_solid_snake.rec": {
			{0, 0, dissect.Kaid, d}, {0, 1, dissect.Bandit, d}, {1, 0, dissect.Ying, a}, {1, 1, dissect.Deimos, a}},
		"Y11S3/custom_clubhouse_short.rec": {
			{0, 0, dissect.SolidSnake, a}, {0, 1, dissect.Grim, a}, {0, 2, dissect.Dokkaebi, a},
			{1, 0, dissect.Kaid, d}, {1, 1, dissect.Bandit, d}, {1, 2, dissect.Mira, d}},
		"Y11S3/custom_fortress_plant.rec": {},
		"Y11S3/custom_lair_plant_stop.rec": {
			{0, 0, dissect.Kaid, d}, {0, 1, dissect.Bandit, d}, {0, 2, dissect.Wamai, d},
			{1, 0, dissect.SolidSnake, a}, {1, 1, dissect.Deimos, a}, {1, 2, dissect.Blitz, a}},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			r := readRound(t, filepath.Join("data/replays/valid", name))
			got := r.Output().Bans
			if got == nil {
				t.Fatal("bans absent")
			}
			if *got == nil || len(*got) != len(want) {
				t.Fatalf("bans %+v, want %d (a non-nil list)", *got, len(want))
			}
			for i, w := range want {
				b := (*got)[i]
				if b.TeamIndex != w.team || b.Slot != w.slot || b.Side != w.side || b.Operator == nil || *b.Operator != w.op {
					t.Errorf("ban %d = %+v (operator %v), want %+v", i, b, b.Operator, w)
				}
				if role := r.Header.Teams[b.TeamIndex].Role; role == b.Side {
					t.Errorf("ban %d: team %d plays %s and banned an operator of that side", i, b.TeamIndex, role)
				}
			}
			if len(r.Warnings) != 0 {
				t.Errorf("warnings %+v", r.Warnings)
			}
		})
	}
	older, err := filepath.Glob("data/replays/valid/Y[89]*/*.rec")
	if err != nil || len(older) == 0 {
		t.Fatalf("no Y8/Y9 fixtures: %v", err)
	}
	for _, path := range older {
		t.Run(strings.TrimPrefix(path, "data/replays/valid/"), func(t *testing.T) {
			r := readRound(t, path)
			if r.Output().Bans != nil {
				t.Errorf("bans %+v, want the key absent", *r.Output().Bans)
			}
			if len(r.Warnings) != 0 {
				t.Errorf("warnings %+v", r.Warnings)
			}
		})
	}
}
