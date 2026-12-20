package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func runHUD(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"hud"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

type hudTestLine struct {
	Tick   *uint32  `json:"tick"`
	Player *string  `json:"player"`
	Object *string  `json:"object"`
	Value  *string  `json:"value"`
	U32    *uint32  `json:"u32"`
	F32    *float32 `json:"f32"`
}

func TestRun_HUD(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_lair_plant_stop.rec")
	names := headerUsernames(t, path)
	plabel := regexp.MustCompile(`^P([1-9]|10)$`)
	hex16 := regexp.MustCompile(`^[0-9a-f]{16}$`)
	parse := func(ln string) hudTestLine {
		t.Helper()
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
		var h hudTestLine
		if err := json.Unmarshal([]byte(ln), &h); err != nil {
			t.Fatal(err)
		}
		if h.Tick == nil || h.Player == nil || h.Object == nil || h.Value == nil ||
			!plabel.MatchString(*h.Player) || !hex16.MatchString(*h.Object) {
			t.Fatalf("bad line: %s", ln)
		}
		return h
	}

	lines := runHUD(t, "--field", "Health", path)
	prelude, players := 0, map[string]bool{}
	for _, ln := range lines {
		h := parse(ln)
		if len(*h.Value) != 8 || h.U32 == nil || h.F32 == nil {
			t.Errorf("a 4-byte Health value without u32 and f32: %s", ln)
		}
		if *h.Tick == 0 {
			prelude++
		}
		players[*h.Player] = true
	}
	if len(lines) == 0 || prelude != 10 || len(players) != 10 {
		t.Errorf("%d Health lines, %d from the prelude, %d players; want 10 prelude lines for 10 players", len(lines), prelude, len(players))
	}
	if byHex := runHUD(t, "--field", "252676C9", path); strings.Join(byHex, "\n") != strings.Join(lines, "\n") {
		t.Error("--field 252676C9 differs from --field Health")
	}

	// ReplayUserName names the bound player itself: every value prints as the line's own P label.
	names10 := runHUD(t, path, "--field", "ReplayUserName")
	for _, ln := range names10 {
		if h := parse(ln); *h.Value != *h.Player {
			t.Errorf("ReplayUserName of %s prints %s", *h.Player, *h.Value)
		}
	}
	if len(names10) < 10 {
		t.Errorf("%d ReplayUserName lines, want at least 10", len(names10))
	}

	sum := runHUD(t, "--summary", path)
	var s struct{ Players, Bound, BoundFromPrelude, Writes int }
	if len(sum) != 1 || json.Unmarshal([]byte(sum[0]), &s) != nil {
		t.Fatalf("summary %q", sum)
	}
	if s.Players != 10 || s.Bound != 10 || s.BoundFromPrelude != 10 || s.Writes == 0 {
		t.Errorf("summary %s, want 10 players, 10 bound, 10 bound from the prelude", sum[0])
	}
	if !strings.HasPrefix(sum[0], `{"players":10,"bound":10,"boundFromPrelude":10,`) {
		t.Errorf("summary %s does not start with the plan's keys", sum[0])
	}
	var hs struct{ Writes int }
	if err := json.Unmarshal([]byte(runHUD(t, "--summary", "--field", "Health", path)[0]), &hs); err != nil || hs.Writes != len(lines) {
		t.Errorf("--summary --field Health counts %d writes, the lines are %d", hs.Writes, len(lines))
	}

	for _, bad := range [][]string{{path}, {"--field", "NoSuchName", path}, {"--field", "PlayerViewModel", path}, {"--field", "abc", path}} {
		var out, errb bytes.Buffer
		if code := run(append([]string{"hud"}, bad...), &out, &errb); code == 0 {
			t.Errorf("hud %v exits 0", bad)
		}
	}
}
