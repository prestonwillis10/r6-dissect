package test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
)

// TestBans_Local checks the bans of uncommitted match folders. Set R6_DISSECT_REPLAY_DIRS to a list
// of match folders separated by ':'. In every round of build Y11S2 or later the ban view model is
// read; no banned operator is on that round's roster; no ban is of the side its own team plays; and
// within a folder a team's list changes only by growing or at a side swap.
func TestBans_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var rounds, gated, read, named, bans, ownSide int
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		type teamList struct {
			role dissect.TeamRole
			list []string
		}
		var prev [2]*teamList
		for _, file := range files {
			r := readRound(t, file)
			name := filepath.Base(file)
			rounds++
			out := r.Output()
			if r.Header.CodeVersion >= dissect.Y11S2 {
				gated++
				if out.Bans == nil {
					t.Errorf("%s: ban view model not read (code version %d)", name, r.Header.CodeVersion)
				}
			}
			if out.Bans == nil {
				prev = [2]*teamList{}
				continue
			}
			read++
			if len(*out.Bans) > 0 {
				named++
			}
			roster := map[dissect.Operator]bool{}
			for _, p := range r.Header.Players {
				roster[p.Operator] = true
			}
			var lists [2]teamList
			for i := range lists {
				lists[i].role = r.Header.Teams[i].Role
			}
			for _, b := range *out.Bans {
				bans++
				if b.Side == r.Header.Teams[b.TeamIndex].Role {
					ownSide++
					t.Errorf("%s: team %d plays %s and banned %v (portrait %d) of that side", name, b.TeamIndex, b.Side, b.Operator, b.PortraitID)
				}
				if b.Operator == nil {
					t.Errorf("%s: ban %+v has no operator", name, b)
					lists[b.TeamIndex].list = append(lists[b.TeamIndex].list, fmt.Sprint(b.PortraitID))
					continue
				}
				lists[b.TeamIndex].list = append(lists[b.TeamIndex].list, b.Operator.String())
				if roster[*b.Operator] {
					t.Errorf("%s: banned %s is on the roster", name, b.Operator)
				}
			}
			for i := range lists {
				if p := prev[i]; p != nil && p.role == lists[i].role && !isPrefix(p.list, lists[i].list) {
					t.Errorf("%s: team %d list %v -> %v without a side swap", name, i, p.list, lists[i].list)
				}
				prev[i] = &lists[i]
			}
			for _, w := range r.Warnings {
				if w.Listener == "bans" || w.Listener == "wirePass" {
					t.Errorf("%s: warning %+v", name, w)
				}
			}
		}
	}
	t.Logf("rounds %d (%d of build Y11S2 or later), bans read in %d, an operator named in %d, %d bans, %d on the banning team's own side",
		rounds, gated, read, named, bans, ownSide)
}

// isPrefix reports whether a is a prefix of b.
func isPrefix(a, b []string) bool {
	if len(a) > len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
