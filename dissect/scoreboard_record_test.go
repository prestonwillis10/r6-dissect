package dissect

import (
	"bytes"
	"errors"
	"testing"
)

// A scoreboard entity record, as in the round-start snapshot: the long-form kills row names the
// entity, the fields after it are short form, and one of them is the score.
var (
	scoreHash   = [4]byte{0xEC, 0xDA, 0x4F, 0x80}
	assistsHash = [4]byte{0x4D, 0x73, 0x7F, 0x9E}
)

func killsRow(id [4]byte, kills uint32) []byte {
	b := append([]byte{0x23}, id[:]...)
	b = append(b, 0, 0, 0, 0)
	b = append(b, scoreboardKillsField...)
	return append(b, u32(kills)...)
}

func shortField(hash [4]byte, typ byte, value ...byte) []byte {
	return append(append(append([]byte{0x22}, hash[:]...), typ), value...)
}

func scoreField(score uint32) []byte {
	return append(append([]byte{0x22}, scoreHash[:]...), u32(score)...)
}

// recordFields are the fields between the kills row and the score in the corpus's records.
func recordFields() []byte {
	return bytes.Join([][]byte{
		shortField([4]byte{0xCD, 0x9C, 0x5D, 0x72}, 0x04, 1, 0, 0, 0),
		shortField(assistsHash, 0x04, 0, 0, 0, 0),
		shortField([4]byte{0x31, 0xA3, 0xD4, 0xD2}, 0x04, 3, 0, 0, 0),
	}, nil)
}

func record(id [4]byte, score uint32) []byte {
	b := append(killsRow(id, 1), recordFields()...)
	return append(b, scoreField(score)...)
}

// recordTail is what follows a record's score in the corpus.
var recordTail = shortField([4]byte{0x83, 0x10, 0xF4, 0xF4}, 0x04, 0, 0, 0, 0)

// feed reads b the way Read does: every scoreboard field pattern, in byte order, calls its
// listener with the offset just after the pattern. It returns the listeners' errors.
func feed(t *testing.T, r *Reader, b []byte) error {
	t.Helper()
	r.b = b
	listeners := []struct {
		pattern []byte
		fn      func(*Reader) error
	}{
		{scoreboardKillsField, readScoreboardKills},
		{scoreHash[:], readScoreboardScore},
		{assistsHash[:], readScoreboardAssists},
	}
	var errs []error
	for i := range b {
		for _, l := range listeners {
			if bytes.HasPrefix(b[i:], l.pattern) {
				r.offset = i + len(l.pattern)
				errs = append(errs, l.fn(r))
			}
		}
	}
	return errors.Join(errs...)
}

func mustFeed(t *testing.T, r *Reader, b []byte) {
	t.Helper()
	if err := feed(t, r, b); err != nil {
		t.Fatal(err)
	}
}

func scoreOf(r *Reader, name string) int {
	return r.PlayerStats()[r.PlayerIndexByUsername(name)].Score
}

// (i) The score field of a record is the score of the entity its kills row names.
func TestScoreboardRecord_ScoreTakesKillsRowID(t *testing.T) {
	r := ghostReader(t, true, false)
	mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...))
	if got := scoreOf(r, "a3"); got != 930 {
		t.Errorf("a3 score %d, want 930", got)
	}
	for _, p := range r.Header.Players {
		if p.Username != "a3" && scoreOf(r, p.Username) != 0 {
			t.Errorf("%s score %d, want 0", p.Username, scoreOf(r, p.Username))
		}
	}
}

// (ii) A score field the walk from the kills row does not land on exactly is dropped.
func TestScoreboardRecord_InexactWalkDropped(t *testing.T) {
	id := ghostEntity("a3")
	cases := map[string][]byte{
		"gap byte":      bytes.Join([][]byte{killsRow(id, 1), recordFields(), {0x00}, scoreField(930)}, nil),
		"unknown type":  bytes.Join([][]byte{killsRow(id, 1), shortField([4]byte{1, 2, 3, 4}, 0x05, 0, 0, 0, 0), scoreField(930)}, nil),
		"overrun":       bytes.Join([][]byte{killsRow(id, 1), shortField([4]byte{1, 2, 3, 4}, 0x08, 0, 0, 0, 0), scoreField(930)}, nil),
		"no kills row":  bytes.Join([][]byte{recordFields(), scoreField(930)}, nil),
		"out of reach":  bytes.Join([][]byte{killsRow(id, 1), bytes.Repeat(recordFields(), 9), scoreField(930)}, nil),
		"not 22-prefix": bytes.Join([][]byte{killsRow(id, 1), recordFields(), {0x21}, scoreHash[:], u32(930)}, nil),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			r := ghostReader(t, true, false)
			mustFeed(t, r, append(b, recordTail...))
			if got := scoreOf(r, "a3"); got != 0 {
				t.Errorf("a3 score %d, want the row dropped", got)
			}
		})
	}
}

// The walk steps over each value by its size, so 0x22 bytes inside values do not break it, and a
// score pattern inside a value is not a field.
func TestScoreboardRecord_WalkStepsOverValues(t *testing.T) {
	r := ghostReader(t, true, false)
	b := bytes.Join([][]byte{
		killsRow(ghostEntity("a3"), 1),
		shortField([4]byte{1, 2, 3, 4}, 0x04, 0x22, 0x22, 0x22, 0x22),
		// an 8-byte value holding 22 ECDA4F80 04 7B: the listener fires inside it
		shortField([4]byte{5, 6, 7, 8}, 0x08, 0x22, 0xEC, 0xDA, 0x4F, 0x80, 0x04, 0x7B, 0x00),
		shortField([4]byte{9, 9, 9, 9}, 0x01, 0x22),
		scoreField(930),
		recordTail,
	}, nil)
	mustFeed(t, r, b)
	if got := scoreOf(r, "a3"); got != 930 {
		t.Errorf("a3 score %d, want 930 (the record's own score field)", got)
	}
}

// A record cut at either end of the buffer is dropped without a panic.
func TestScoreboardRecord_CutRecord(t *testing.T) {
	full := record(ghostEntity("a3"), 930)
	t.Run("cut in the score value", func(t *testing.T) {
		r := ghostReader(t, true, false)
		if err := feed(t, r, full[:len(full)-2]); err == nil {
			t.Error("want the read error a cut value gives on every scoreboard field")
		}
		if got := scoreOf(r, "a3"); got != 0 {
			t.Errorf("a3 score %d, want 0", got)
		}
	})
	t.Run("cut in the kills row", func(t *testing.T) {
		r := ghostReader(t, true, false)
		mustFeed(t, r, append(full[3:], recordTail...))
		if got := scoreOf(r, "a3"); got != 0 {
			t.Errorf("a3 score %d, want 0", got)
		}
	})
}

// Back-to-back records each keep their own sbID, and a record whose kills row is missing does
// not take the one of the record before it.
func TestScoreboardRecord_BackToBack(t *testing.T) {
	// the bytes between two records in the corpus: the next entity's link
	link := []byte{0x22, 0xEB, 0xF6, 0x16, 0x50, 0x08, 0, 0, 0, 0, 0, 0, 0, 0, 0x1B, 1, 2, 3, 4, 0, 0, 0, 0}
	link = append(append(append(link, scoreboardEntityField...), 9, 9, 9, 9, 0, 0, 0, 0), scoreboardEntityClass...)

	r := ghostReader(t, true, false)
	mustFeed(t, r, bytes.Join([][]byte{record(ghostEntity("a3"), 930), link, record(ghostEntity("a4"), 640), recordTail}, nil))
	if a3, a4 := scoreOf(r, "a3"), scoreOf(r, "a4"); a3 != 930 || a4 != 640 {
		t.Errorf("scores a3 %d a4 %d, want 930 and 640", a3, a4)
	}

	for name, between := range map[string][]byte{"with a link": link, "adjacent": nil} {
		t.Run("second without kills row, "+name, func(t *testing.T) {
			r := ghostReader(t, true, false)
			second := append(append([]byte{}, between...), recordFields()...)
			if between == nil {
				// right after the first record's score, the walk from its kills row would land:
				// a second record always starts with its own kills row, so put an unknown field
				second = append([]byte{0x1B}, second...)
			}
			mustFeed(t, r, bytes.Join([][]byte{record(ghostEntity("a3"), 930), second, scoreField(640), recordTail}, nil))
			if got := scoreOf(r, "a3"); got != 930 {
				t.Errorf("a3 score %d, want 930 (the second score must not take a3's sbID)", got)
			}
		})
	}
}

// emptyRecordReader is a Y10S4 round before any player packet; addPlayer is one's arrival.
func emptyRecordReader(t *testing.T) *Reader {
	t.Helper()
	r := linkReader()
	r.Header.Players = nil
	r.readPlayerOrder = nil
	r.Header.Teams[0].Role = Attack
	r.Header.Teams[1].Role = Defense
	return r
}

func addPlayer(r *Reader, name string, team int, link bool) {
	id := ghostEntity(name)
	r.Header.Players = append(r.Header.Players, Player{
		Username: name, TeamIndex: team, Operator: Recruit,
		DissectID: []byte{id[0] + 4, id[1], id[2], id[3]},
	})
	idx := len(r.Header.Players) - 1
	r.readPlayerOrder = append(r.readPlayerOrder, idx)
	r.trackPlayerObject(ghostObject(name), r.Header.Players[idx])
	if link {
		r.scoreboardEntityOwner[id] = ghostObject(name)
	}
}

// (iii) A record read before its player's packet is applied once the sbID maps: at the next
// mapping in a round with links, at the round end in a round without (the zip is provisional).
func TestScoreboardRecord_HeldUntilMapped(t *testing.T) {
	for _, links := range []bool{true, false} {
		r := emptyRecordReader(t)
		mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...))
		if len(r.Scoreboard.Players) != 0 {
			t.Fatalf("links=%v: rows %+v before any player, want none", links, r.Scoreboard.Players)
		}
		addPlayer(r, "a3", 0, links)
		addPlayer(r, "d0", 1, links)
		// the next scoreboard row maps the sbIDs
		mustFeed(t, r, append(record(ghostEntity("d0"), 410), recordTail...))
		want := map[bool]int{true: 930, false: 0}[links]
		if got := scoreOf(r, "a3"); got != want {
			t.Errorf("links=%v: a3 score %d after the next mapping, want %d", links, got, want)
		}
		r.reconcileKillsFromScoreboard()
		if got := scoreOf(r, "a3"); got != 930 {
			t.Errorf("links=%v: a3 score %d at round end, want 930", links, got)
		}
		if got := r.lastPlayerScores[r.PlayerIndexByUsername("a3")]; got != 930 {
			t.Errorf("links=%v: a3 baseline %d, want 930", links, got)
		}
	}
}

// (iv) A live row read after the held record wins, whether it maps or still waits.
func TestScoreboardRecord_LiveRowWins(t *testing.T) {
	t.Run("live row mapped", func(t *testing.T) {
		r := emptyRecordReader(t)
		mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...))
		addPlayer(r, "a3", 0, true)
		writeScore(t, r, ghostEntity("a3"), 980)
		r.reconcileKillsFromScoreboard()
		if got := scoreOf(r, "a3"); got != 980 {
			t.Errorf("a3 score %d, want the live 980", got)
		}
	})
	t.Run("live row before the mapping", func(t *testing.T) {
		r := emptyRecordReader(t)
		mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...))
		writeScore(t, r, ghostEntity("a3"), 980)
		addPlayer(r, "a3", 0, true)
		r.reconcileKillsFromScoreboard()
		if got := scoreOf(r, "a3"); got != 980 {
			t.Errorf("a3 score %d, want the live 980", got)
		}
	})
	t.Run("live row without a record is not held", func(t *testing.T) {
		r := emptyRecordReader(t)
		writeScore(t, r, ghostEntity("a3"), 980) // an sbID with no held record is not held
		addPlayer(r, "a3", 0, true)
		r.reconcileKillsFromScoreboard()
		if got := scoreOf(r, "a3"); got != 0 {
			t.Errorf("a3 score %d, want 0: a live row without a record is not held", got)
		}
	})
}

// (v) A record restates the cumulative score: neither a held nor a mapped one is a +100 planter
// or +50 revive bonus, but it is the baseline the next live row is measured from.
func TestScoreboardRecord_NoBonus(t *testing.T) {
	plant := func(r *Reader) {
		r.MatchFeedback = append(r.MatchFeedback, MatchUpdate{Type: DefuserPlantComplete})
		r.pendingDefuserPlantIdx = len(r.MatchFeedback) - 1
		r.pendingDefuserIsPlant = true
	}
	t.Run("mapped record", func(t *testing.T) {
		r := emptyRecordReader(t)
		r.clock.started = true
		addPlayer(r, "a3", 0, true)
		writeScore(t, r, ghostEntity("a3"), 830)
		plant(r)
		mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...)) // +100
		mustFeed(t, r, append(record(ghostEntity("a3"), 980), recordTail...)) // +50
		if u := r.MatchFeedback[0]; u.Username != "" || r.pendingDefuserPlantIdx != 0 {
			t.Errorf("planter %q (pending %d), want none from a record", u.Username, r.pendingDefuserPlantIdx)
		}
		if len(r.scoreRevives) != 0 {
			t.Errorf("scoreRevives %+v, want none from a record", r.scoreRevives)
		}
		if got := scoreOf(r, "a3"); got != 980 {
			t.Errorf("a3 score %d, want 980", got)
		}
	})
	t.Run("held record is the baseline", func(t *testing.T) {
		r := emptyRecordReader(t)
		r.clock.started = true
		mustFeed(t, r, append(record(ghostEntity("a3"), 930), recordTail...))
		addPlayer(r, "a3", 0, true)
		plant(r)
		writeScore(t, r, ghostEntity("a3"), 1030) // +100 from the held 930
		if u := r.MatchFeedback[0]; u.Username != "a3" {
			t.Errorf("planter %q, want a3 (+100 from the held record's 930)", u.Username)
		}
		if len(r.scoreRevives) != 0 {
			t.Errorf("scoreRevives %+v, want none", r.scoreRevives)
		}
	})
}
