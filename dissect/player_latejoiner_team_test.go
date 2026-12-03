package dissect

import (
	"bytes"
	"testing"
)

// lateJoinerRound reads failureFixture with a copy of its first player record appended after
// the tenth. The copy has a new username and dissect id, so readPlayer creates a player for it.
// op, when non-zero, overwrites the copy's operator id (the u64 after the 22 A9 26 0B E4 tag).
func lateJoinerRound(t *testing.T, op uint64) (r *Reader, late Player) {
	t.Helper()
	const lateName = "LateJoiner01"
	clean := openFixture(t, failureFixture)
	var starts []int
	for off := 0; ; off++ {
		i := bytes.Index(clean.b[off:], playerPattern)
		if i < 0 {
			break
		}
		off += i
		starts = append(starts, off)
	}
	if len(starts) != 10 {
		t.Fatalf("fixture has %d player records, want 10", len(starts))
	}
	rec := bytes.Clone(clean.b[starts[0]:starts[1]])
	nameLen := int(rec[len(playerPattern)])
	nameAt := len(playerPattern) + 1
	copy(rec[nameAt:nameAt+nameLen], bytes.Repeat([]byte(lateName), 2)[:nameLen])
	idMarker := playerMarkersClassic.id
	at := bytes.Index(rec, idMarker)
	if at < 0 {
		t.Fatal("no id marker in record 0")
	}
	copy(rec[at+len(idMarker):], []byte{0xEE, 0xEE, 0xEE, 0xEE})
	if op != 0 {
		opTag := []byte{0x22, 0xA9, 0x26, 0x0B, 0xE4}
		oa := bytes.Index(rec, opTag)
		if oa < 0 {
			t.Fatal("no operator tag in record 0")
		}
		for i := 0; i < 8; i++ {
			rec[oa+len(opTag)+1+i] = byte(op >> (8 * i))
		}
	}
	r = openFixture(t, failureFixture)
	// insert the copy after the tenth record's start plus one record length, which falls in the
	// tenth record's trailing data and so after all ten player records
	tenthEnd := starts[9] + len(rec)
	r.b = append(r.b[:tenthEnd:tenthEnd], append(rec, r.b[tenthEnd:]...)...)
	if err := r.Read(); err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Header.Players {
		if p.Username == lateName[:nameLen] {
			late = p
		}
	}
	if late.Username == "" {
		t.Fatalf("late joiner not created; players: %d", len(r.Header.Players))
	}
	return r, late
}

func TestLateJoiner_TeamFollowsOperatorRole(t *testing.T) {
	r, late := lateJoinerRound(t, 0)
	role := late.Operator.Role()
	want := r.getTeamByRole(role)
	if want < 0 {
		t.Fatalf("no team has role %q", role)
	}
	if late.TeamIndex != want {
		t.Errorf("late %s joiner (%s): TeamIndex = %d, want %d (the %s team)", role, late.Username, late.TeamIndex, want, role)
	}
}

// A late joiner whose operator says nothing about the side (Recruit) keeps the positional team.
func TestLateJoiner_RecruitKeepsPositionalTeam(t *testing.T) {
	_, late := lateJoinerRound(t, uint64(Recruit))
	if late.Operator != Recruit {
		t.Fatalf("late joiner operator = %v, want Recruit", late.Operator)
	}
	if late.TeamIndex != 1 {
		t.Errorf("late Recruit joiner: TeamIndex = %d, want 1 (the positional fallback)", late.TeamIndex)
	}
}

// a Defense late joiner goes to the Defense team (team 1 in this fixture), so a fix that always
// picks team 0 goes red here (rev-64 F1).
func TestLateJoiner_DefenseJoinerFollowsRole(t *testing.T) {
	r, late := lateJoinerRound(t, uint64(Smoke))
	if late.Operator.Role() != Defense {
		t.Fatalf("late joiner operator %v has role %q, want Defense", late.Operator, late.Operator.Role())
	}
	if want := r.getTeamByRole(Defense); late.TeamIndex != want {
		t.Errorf("late Defense joiner: TeamIndex = %d, want %d (the Defense team)", late.TeamIndex, want)
	}
}
