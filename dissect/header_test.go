package dissect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func headerPlayer(id, name, hero string) []headerEntry {
	return []headerEntry{{"playerid", id}, {"playername", name}, {"team", "0"}, {"heroname", hero}}
}

func concatEntries(parts ...[]headerEntry) []headerEntry {
	var all []headerEntry
	for _, p := range parts {
		all = append(all, p...)
	}
	return all
}

func checkPlayers(t *testing.T, players []Player, want ...string) {
	t.Helper()
	if len(players) != len(want) {
		t.Fatalf("want %d players, got %d: %+v", len(want), len(players), players)
	}
	for i, p := range players {
		if p.Username != want[i] || p.ID == 0 || p.HeroName == 0 {
			t.Fatalf("player %d: want %s with id and heroname, got %+v", i, want[i], p)
		}
	}
}

// Y11S2+: half the players come before the match properties.
func TestSplitHeaderEntries_Y11S2Order(t *testing.T) {
	entries := concatEntries(
		headerPlayer("1", "p1", "11"), headerPlayer("2", "p2", "12"),
		[]headerEntry{{"version", "Y11S2"}, {"gmsetting", "1"}, {"gmsetting", "2"}, {"maxnbplayersperteam", "5"}, {"id", "match"}},
		headerPlayer("3", "p3", "13"), headerPlayer("4", "p4", "14"),
		[]headerEntry{{"teamscore0", "0"}, {"teamscore1", "1"}},
	)
	props, gm, players, err := splitHeaderEntries(entries)
	if err != nil {
		t.Fatal(err)
	}
	checkPlayers(t, players, "p1", "p2", "p3", "p4")
	if len(gm) != 2 || gm[0] != 1 || gm[1] != 2 {
		t.Fatalf("want gmSettings [1 2], got %v", gm)
	}
	if props["version"] != "Y11S2" || props["id"] != "match" || props["teamscore1"] != "1" {
		t.Fatalf("props: %v", props)
	}
}

// Y11S3 adds starttime after the match id.
func TestSplitHeaderEntries_Y11S3StartTime(t *testing.T) {
	entries := concatEntries(
		headerPlayer("1", "p1", "11"), headerPlayer("2", "p2", "12"),
		[]headerEntry{{"version", "Y11S3"}, {"gmsetting", "1"}, {"id", "match"}, {"starttime", "123"}},
		headerPlayer("3", "p3", "13"), headerPlayer("4", "p4", "14"),
		[]headerEntry{{"teamscore0", "0"}, {"teamscore1", "1"}},
	)
	props, _, players, err := splitHeaderEntries(entries)
	if err != nil {
		t.Fatal(err)
	}
	checkPlayers(t, players, "p1", "p2", "p3", "p4")
	if props["starttime"] != "123" {
		t.Fatalf("want starttime as a match property, got %v", props)
	}
}

func TestSplitHeaderEntries_Y9Order(t *testing.T) {
	entries := concatEntries(
		[]headerEntry{{"version", "Y9S1"}, {"gmsetting", "7"}, {"gmsetting", "8"}},
		headerPlayer("1", "p1", "11"), headerPlayer("2", "p2", "12"),
		[]headerEntry{{"id", "match"}, {"teamscore0", "0"}, {"teamscore1", "1"}},
	)
	props, gm, players, err := splitHeaderEntries(entries)
	if err != nil {
		t.Fatal(err)
	}
	checkPlayers(t, players, "p1", "p2")
	if len(gm) != 2 || props["id"] != "match" {
		t.Fatalf("gmSettings %v, props %v", gm, props)
	}
}

// a player key added by a future season must not split the player.
func TestSplitHeaderEntries_UnknownPlayerKey(t *testing.T) {
	entries := []headerEntry{
		{"version", "Y12S1"},
		{"playerid", "1"}, {"playername", "p1"}, {"newplayerkey", "x"}, {"team", "0"}, {"heroname", "11"},
		{"id", "match"}, {"teamscore0", "0"}, {"teamscore1", "1"},
	}
	_, _, players, err := splitHeaderEntries(entries)
	if err != nil {
		t.Fatal(err)
	}
	checkPlayers(t, players, "p1")
}

// TestHeader_TimestampFromStartTime exercises the serialized header of each
// replay through the same reader used by the CLI.
func TestHeader_TimestampFromStartTime(t *testing.T) {
	tests := []struct {
		season    string
		fixture   string
		timestamp string
		local     bool
	}{
		{"Y11S3", "custom_clubhouse_short.rec", "2026-10-18T23:55:48Z", false},
		{"Y11S2", "custom_early_plant.rec", "2026-08-25T20:55:05Z", true},
	}
	for _, tt := range tests {
		t.Run(tt.season, func(t *testing.T) {
			f, err := os.Open(filepath.Join("test", "data", "replays", "valid", tt.season, tt.fixture))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			r, err := NewReader(f)
			if err != nil {
				t.Fatal(err)
			}

			encoded, err := json.Marshal(r.Header)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["timestamp"]); got != strconv.Quote(tt.timestamp) {
				t.Errorf("timestamp = %s, want %q", got, tt.timestamp)
			}
			got, present := fields["timestampLocal"]
			if tt.local {
				if string(got) != "true" {
					t.Errorf("timestampLocal = %q, want true", string(got))
				}
			} else if present {
				t.Errorf("timestampLocal = %s, want omitted", got)
			}
		})
	}
}

func TestHeader_TimestampFromStartTimeValue(t *testing.T) {
	props := map[string]string{"datetime": "2026-10-18-19-55-48", "starttime": "1792367748554"}
	got, local, err := headerTimestamp(props)
	want := time.Date(2026, time.October, 18, 23, 55, 48, 0, time.UTC)
	if err != nil || local || got != want {
		t.Fatalf("headerTimestamp = (%v, %v, %v), want (%v, false, nil)", got, local, err, want)
	}
}

func TestHeader_TimestampLocalWithoutStartTime(t *testing.T) {
	props := map[string]string{"datetime": "2026-10-18-19-55-48"}
	got, local, err := headerTimestamp(props)
	want := time.Date(2026, time.October, 18, 19, 55, 48, 0, time.UTC)
	if err != nil || !local || got != want {
		t.Fatalf("headerTimestamp = (%v, %v, %v), want (%v, true, nil)", got, local, err, want)
	}
}

func TestHeader_TimestampBadStartTime(t *testing.T) {
	for _, starttime := range []string{"", "abc", "0", "-5"} {
		props := map[string]string{"datetime": "2026-10-18-19-55-48", "starttime": starttime}
		got, local, err := headerTimestamp(props)
		want := time.Date(2026, time.October, 18, 19, 55, 48, 0, time.UTC)
		if err != nil || !local || got != want {
			t.Errorf("headerTimestamp with starttime %q = (%v, %v, %v), want (%v, true, nil)", starttime, got, local, err, want)
		}
	}

	if _, _, err := headerTimestamp(map[string]string{"datetime": "bad", "starttime": "abc"}); err == nil {
		t.Error("headerTimestamp accepted an invalid datetime with no usable starttime")
	}
}

func TestHeader_TimestampJSONRange(t *testing.T) {
	tests := []struct {
		name      string
		starttime string
		timestamp string
		local     bool
	}{
		{"last_millisecond", "253402300799999", "9999-12-31T23:59:59Z", false},
		{"first_unsupportable_millisecond", "253402300800000", "2026-10-18T19:55:48Z", true},
		{"max_int64", "9223372036854775807", "2026-10-18T19:55:48Z", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			props := map[string]string{"datetime": "2026-10-18-19-55-48", "starttime": tt.starttime}
			ts, local, err := headerTimestamp(props)
			if err != nil {
				t.Fatal(err)
			}

			data := RoundOutput{Header: Header{Timestamp: ts, TimestampLocal: local}}
			encoded, err := json.Marshal(data)
			if err != nil {
				t.Fatalf("encode round: %v", err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["timestamp"]); got != strconv.Quote(tt.timestamp) {
				t.Errorf("timestamp = %s, want %q", got, tt.timestamp)
			}
			got, present := fields["timestampLocal"]
			if tt.local && string(got) != "true" {
				t.Errorf("timestampLocal = %q, want true", string(got))
			} else if !tt.local && present {
				t.Errorf("timestampLocal = %s, want omitted", got)
			}
		})
	}
}
