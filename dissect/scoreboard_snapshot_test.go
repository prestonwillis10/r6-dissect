package dissect

import "testing"

// writeSnapshotScore is writeScore with the round-start snapshot marker (0xa3) instead of 0x23.
func writeSnapshotScore(t *testing.T, r *Reader, id [4]byte, score uint32) {
	t.Helper()
	y10s4Entry(r, id, score)
	r.b[0] = 0xa3
	if err := readScoreboardScore(r); err != nil {
		t.Fatal(err)
	}
}

// A player whose only score row in a round is the round-start snapshot keeps that score.
func TestScoreboardY10S4_SnapshotScoreKept(t *testing.T) {
	r := ghostReader(t, true, true)
	writeSnapshotScore(t, r, ghostEntity("a3"), 930)
	idx := r.PlayerIndexByUsername("a3")
	if got := r.PlayerStats()[idx].Score; got != 930 {
		t.Errorf("a3 score %d, want 930", got)
	}
}

// A snapshot restates a cumulative score; it is not a +100 defuser or +50 revive bonus.
func TestScoreboardY10S4_SnapshotIsNotABonus(t *testing.T) {
	r := ghostReader(t, true, true)
	r.clock.started = true
	a3 := r.PlayerIndexByUsername("a3")
	writeScore(t, r, ghostEntity("a3"), 880)
	writeSnapshotScore(t, r, ghostEntity("a3"), 930) // +50 apart
	if len(r.scoreRevives) != 0 {
		t.Errorf("scoreRevives %+v, want none", r.scoreRevives)
	}
	if got := r.PlayerStats()[a3].Score; got != 930 {
		t.Errorf("a3 score %d, want 930", got)
	}
	if r.lastPlayerScores[a3] != 930 {
		t.Errorf("lastPlayerScores %d, want 930", r.lastPlayerScores[a3])
	}
}

// Unrelated marker bytes are still ignored.
func TestScoreboardY10S4_UnknownMarkerIgnored(t *testing.T) {
	r := ghostReader(t, true, true)
	y10s4Entry(r, ghostEntity("a3"), 777)
	r.b[0] = 0x24
	if err := readScoreboardScore(r); err != nil {
		t.Fatal(err)
	}
	if got := r.PlayerStats()[r.PlayerIndexByUsername("a3")].Score; got == 777 {
		t.Errorf("marker 0x24 row was accepted")
	}
}
