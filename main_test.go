package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/redraskal/r6-dissect/dissect"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const earlyPlant = "dissect/test/data/replays/valid/Y11S2/custom_early_plant.rec"

func TestMain(m *testing.M) {
	zerolog.SetGlobalLevel(zerolog.Disabled)
	os.Exit(m.Run())
}

func openMatchFolder(t *testing.T, files map[string][]byte) *os.File {
	t.Helper()
	dir := t.TempDir()
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// tempRec writes b to a .rec file and opens it: writeRound needs a named file.
func tempRec(t *testing.T, b []byte) *os.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), "round.rec")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(earlyPlant)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// lastByteFailure returns the fixture with its round data cut right after the last
// clock pattern, so readTime fails on the last byte of the round.
func lastByteFailure(t *testing.T) []byte {
	t.Helper()
	raw := fixture(t)
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if _, err := r.Write(&data); err != nil {
		t.Fatal(err)
	}
	b := data.Bytes()
	clock := []byte{0x1F, 0x07, 0xEF, 0xC9}
	last := bytes.LastIndex(b, clock)
	headerEnd := bytes.Index(raw, []byte{0x28, 0xB5, 0x2F, 0xFD})
	if last < 0 || headerEnd < 0 {
		t.Fatal("no clock packet or no zstd frame in the fixture")
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	return enc.EncodeAll(b[:last+len(clock)], bytes.Clone(raw[:headerEnd]))
}

// the readTime warning of a lastByteFailure round
var lastByteWarning = dissect.ReadWarning{Listener: "readTime", Pattern: "1F 07 EF C9", Error: "EOF", Count: 1}

func hasWarning(ws []dissect.ReadWarning, want dissect.ReadWarning) bool {
	for _, w := range ws {
		w.FirstOffset = 0
		if w == want {
			return true
		}
	}
	return false
}

func TestWriteRound_ListenerFailureIsInWarnings(t *testing.T) {
	var buf bytes.Buffer
	if err := writeRound(tempRec(t, lastByteFailure(t)), &buf, ""); err != nil {
		t.Fatalf("writeRound: %v", err)
	}
	var out struct {
		Warnings []dissect.ReadWarning `json:"warnings"`
		Teams    []struct {
			Won bool `json:"won"`
		} `json:"teams"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !hasWarning(out.Warnings, lastByteWarning) {
		t.Fatalf("warnings = %+v, want %+v", out.Warnings, lastByteWarning)
	}
	if len(out.Teams) != 2 || out.Teams[0].Won == out.Teams[1].Won {
		t.Fatalf("teams = %+v, want one winner: the round end must still run", out.Teams)
	}
}

func TestWriteRound_CleanRoundHasNoWarningsKey(t *testing.T) {
	var buf bytes.Buffer
	if err := writeRound(tempRec(t, fixture(t)), &buf, ""); err != nil {
		t.Fatalf("writeRound: %v", err)
	}
	if bytes.Contains(buf.Bytes(), []byte(`"warnings"`)) {
		t.Fatal(`clean round JSON contains "warnings"`)
	}
}

func TestWriteMatch_ListenerFailureIsInWarnings(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": lastByteFailure(t), "R02.rec": fixture(t)})
	var buf bytes.Buffer
	if err := writeMatch(in, JSON, &buf, ""); err != nil {
		t.Fatalf("writeMatch: %v", err)
	}
	var out struct {
		Rounds []struct {
			Warnings []dissect.ReadWarning `json:"warnings"`
		} `json:"rounds"`
		SkippedRounds json.RawMessage `json:"skippedRounds"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rounds) != 2 || out.SkippedRounds != nil {
		t.Fatalf("rounds = %d, skippedRounds = %s; want 2 rounds and none skipped", len(out.Rounds), out.SkippedRounds)
	}
	if !hasWarning(out.Rounds[0].Warnings, lastByteWarning) {
		t.Fatalf("round 1 warnings = %+v, want %+v", out.Rounds[0].Warnings, lastByteWarning)
	}
	if out.Rounds[1].Warnings != nil {
		t.Fatalf("round 2 warnings = %+v, want none", out.Rounds[1].Warnings)
	}
}

func TestWriteMatch_SkipsEmptyRoundFile(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": fixture(t), "R02.rec": {}})
	var buf bytes.Buffer
	if err := writeMatch(in, JSON, &buf, ""); err != nil {
		t.Fatalf("writeMatch: %v", err)
	}
	var out struct {
		Rounds        []json.RawMessage `json:"rounds"`
		SkippedRounds []struct {
			File string `json:"file"`
		} `json:"skippedRounds"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rounds) != 1 || len(out.SkippedRounds) != 1 || out.SkippedRounds[0].File != "R02.rec" {
		t.Fatalf("rounds=%d skipped=%+v", len(out.Rounds), out.SkippedRounds)
	}
}

func TestWriteMatch_FailsWhenNoRoundIsReadable(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": {}, "R02.rec": {}})
	var buf bytes.Buffer
	if err := writeMatch(in, JSON, &buf, ""); err == nil {
		t.Fatal("writeMatch = nil, want error")
	}
	if buf.Len() != 0 {
		t.Errorf("wrote %d bytes, want 0", buf.Len())
	}
}

func TestPrintHead_EmptyFirstRoundFile(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": {}, "R02.rec": fixture(t)})
	err := printHead(in)
	var re *dissect.RoundError
	if !errors.As(err, &re) {
		t.Fatalf("printHead = %v, want *RoundError", err)
	}
}

const (
	validDir   = "dissect/test/data/replays/valid"
	clubhouse  = validDir + "/Y11S3/custom_clubhouse_short.rec"
	legacyRec  = validDir + "/Y8S1/quick_1.rec"
	y11s3Rec   = validDir + "/Y11S3"
	sidecarExt = ".timeline.json"
)

func openFixture(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func decodeMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWriteRound_Sidecar(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "made", "on", "demand")
	var out bytes.Buffer
	if err := writeRound(openFixture(t, clubhouse), &out, dir); err != nil {
		t.Fatal(err)
	}
	round := decodeMap(t, out.Bytes())
	if _, has := round["timelineError"]; has {
		t.Fatal(round["timelineError"])
	}
	if _, has := round["timeline"]; has {
		t.Fatal("timeline must not be embedded")
	}
	b, err := os.ReadFile(filepath.Join(dir, "custom_clubhouse_short"+sidecarExt))
	if err != nil {
		t.Fatal(err)
	}
	var tl dissect.Timeline
	if json.Unmarshal(b, &tl) != nil || tl.Version != 1 || len(tl.Events) == 0 {
		t.Fatal("bad sidecar")
	}
	if bytes.Contains(bytes.TrimRight(b, "\n"), []byte("\n")) {
		t.Fatal("sidecar must not be indented")
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755) {
		t.Fatal(fi, err) // Windows reports 0o777 for every directory
	}
	if len(round["matchFeedback"].([]any)) != len(tl.Events) {
		t.Fatal("round and sidecar disagree on the event count")
	}
	if tl.Reinforcements == nil || tl.Reinforcements.Used != 10 {
		t.Fatalf("reinforcements %+v", tl.Reinforcements)
	}
	if !bytes.Contains(b, []byte(`"reinforcements":{"team":0,`)) {
		t.Fatal("sidecar lacks the reinforcements section")
	}
	if _, has := round["reinforcements"]; has {
		t.Fatal("the round JSON must not carry reinforcements")
	}
}

func TestWriteRound_LegacyGetsTimelineError(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := writeRound(openFixture(t, legacyRec), &out, dir); err != nil {
		t.Fatal(err)
	}
	round := decodeMap(t, out.Bytes())
	te, ok := round["timelineError"].(map[string]any)
	if !ok || te["reason"] == "" {
		t.Fatal(round["timelineError"])
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("no sidecar on error, found %d entries", len(entries))
	}
}

func TestWriteRound_NoFlagNoField(t *testing.T) {
	var out bytes.Buffer
	if err := writeRound(openFixture(t, legacyRec), &out, ""); err != nil {
		t.Fatal(err)
	}
	if _, has := decodeMap(t, out.Bytes())["timelineError"]; has {
		t.Fatal("timelineError without --timeline")
	}
}

func TestWriteMatch_Sidecars(t *testing.T) {
	folder := t.TempDir()
	recs, err := filepath.Glob(filepath.Join(y11s3Rec, "*.rec"))
	if err != nil || len(recs) != 3 {
		t.Fatal(recs, err)
	}
	for _, p := range recs {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, filepath.Base(p)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	var out, plain bytes.Buffer
	if err := writeMatch(openFixture(t, folder), JSON, &out, dir); err != nil {
		t.Fatal(err)
	}
	if err := writeMatch(openFixture(t, folder), JSON, &plain, ""); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Fatalf("%d sidecars", len(entries))
	}
	for _, p := range recs {
		base := filepath.Base(p)
		if _, err := os.Stat(filepath.Join(dir, base[:len(base)-len(".rec")]+sidecarExt)); err != nil {
			t.Error(err)
		}
	}
	match := decodeMap(t, out.Bytes())
	if _, has := match["timeline"]; has || len(match["rounds"].([]any)) != 3 {
		t.Fatal("match JSON shape")
	}
	if !bytes.Equal(out.Bytes(), plain.Bytes()) {
		t.Fatal("match JSON changed by --timeline")
	}
}

func TestWriteMatch_ExcelIgnoresTimeline(t *testing.T) {
	folder := t.TempDir()
	b, err := os.ReadFile(clubhouse)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "r1.rec"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "tl")
	if err := writeMatch(openFixture(t, folder), Excel, io.Discard, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("excel run wrote a timeline", err)
	}
}

func TestSidecarPath(t *testing.T) {
	got := sidecarPath("out", filepath.Join("a b", "Match-R01.rec"))
	if want := filepath.Join("out", "Match-R01.timeline.json"); got != want {
		t.Fatal(got)
	}
}

func TestWriteMatch_LegacyRoundGetsTimelineError(t *testing.T) {
	folder := t.TempDir()
	for name, src := range map[string]string{"a_legacy.rec": legacyRec, "b_modern.rec": clubhouse} {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	var out bytes.Buffer
	if err := writeMatch(openFixture(t, folder), JSON, &out, dir); err != nil {
		t.Fatal(err)
	}
	rounds := decodeMap(t, out.Bytes())["rounds"].([]any)
	if _, has := rounds[0].(map[string]any)["timelineError"]; !has {
		t.Error("legacy round has no timelineError")
	}
	if _, has := rounds[1].(map[string]any)["timelineError"]; has {
		t.Error("modern round has a timelineError")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || entries[0].Name() != "b_modern.timeline.json" {
		t.Fatal(entries)
	}
}

// matchRound0 returns the bytes of the first entry of a match JSON's rounds.
func matchRound0(t *testing.T, b []byte) []byte {
	t.Helper()
	var m struct {
		Rounds []json.RawMessage `json:"rounds"`
	}
	if err := json.Unmarshal(b, &m); err != nil || len(m.Rounds) == 0 {
		t.Fatalf("match JSON: %v, %d rounds", err, len(m.Rounds))
	}
	return m.Rounds[0]
}

// The CLI single-round output and the round in the CLI match output are the same bytes
// (candidate 20 of PR #53). The FFI half is TestReadJSON_SingleEqualsMatchRound in exports;
// both match outputs marshal MatchReader.Data.
func TestWriteRound_EqualsMatchRound(t *testing.T) {
	legacy, err := os.ReadFile(legacyRec)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		rec      []byte
		timeline bool
		key      string // a key the round must carry, so the case is not vacuous
	}{
		{"clean", fixture(t), false, "matchFeedback"},
		{"warnings", lastByteFailure(t), false, "warnings"},
		{"timelineError", legacy, true, "timelineError"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := ""
			if tc.timeline {
				dir = t.TempDir()
			}
			var single, match bytes.Buffer
			if err := writeRound(tempRec(t, tc.rec), &single, dir); err != nil {
				t.Fatal(err)
			}
			if err := writeMatch(openMatchFolder(t, map[string][]byte{"R01.rec": tc.rec}), JSON, &match, dir); err != nil {
				t.Fatal(err)
			}
			got := bytes.TrimSuffix(single.Bytes(), []byte("\n"))
			want := matchRound0(t, match.Bytes())
			if !bytes.Equal(got, want) {
				t.Fatalf("single (%d bytes) != match round (%d bytes)", len(got), len(want))
			}
			if _, has := decodeMap(t, got)[tc.key]; !has {
				t.Fatalf("round has no %q", tc.key)
			}
		})
	}
}

// A round file that cannot be read is skipped; --timeline still writes the other rounds'
// sidecars (C-RT-14: the sidecar loop must not dereference the skipped round).
func TestWriteMatch_TimelineSkipsUnreadableRound(t *testing.T) {
	dir := t.TempDir()
	in := openMatchFolder(t, map[string][]byte{"R01.rec": fixture(t), "R02.rec": {}})
	var buf bytes.Buffer
	if err := writeMatch(in, JSON, &buf, dir); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "R01"+sidecarExt {
		t.Fatalf("want one sidecar R01%s, got %v", sidecarExt, entries)
	}
}

// captureStderr runs fn with the CLI's default log level (ErrorLevel) and returns what the
// logger wrote, as non-empty lines.
func captureStderr(t *testing.T, fn func()) []string {
	t.Helper()
	var buf bytes.Buffer
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	log.Logger = zerolog.New(&buf)
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	defer func() { log.Logger = oldLogger; zerolog.SetGlobalLevel(oldLevel) }()
	fn()
	var lines []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestWriteRound_WarningsPrintOneStderrLine(t *testing.T) {
	var quiet, loud bytes.Buffer
	if err := writeRound(tempRec(t, lastByteFailure(t)), &quiet, ""); err != nil { // level Disabled (TestMain)
		t.Fatal(err)
	}
	lines := captureStderr(t, func() {
		if err := writeRound(tempRec(t, lastByteFailure(t)), &loud, ""); err != nil {
			t.Fatal(err)
		}
	})
	if len(lines) != 1 || !strings.Contains(lines[0], "round: 2 distinct listener warnings (4 failed packets") {
		t.Fatalf("stderr lines = %q, want exactly one summary line", lines)
	}
	if !bytes.Equal(quiet.Bytes(), loud.Bytes()) {
		t.Fatal("stdout JSON differs when the stderr line is printed")
	}
}

func TestWriteRound_CleanRoundPrintsNoStderrLine(t *testing.T) {
	lines := captureStderr(t, func() {
		if err := writeRound(tempRec(t, fixture(t)), io.Discard, ""); err != nil {
			t.Fatal(err)
		}
	})
	if len(lines) != 0 {
		t.Fatalf("stderr lines = %q, want none", lines)
	}
}

func TestWriteMatch_OneStderrLinePerWarningRound(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": fixture(t), "R02.rec": lastByteFailure(t), "R03.rec": fixture(t)})
	var buf bytes.Buffer
	lines := captureStderr(t, func() {
		if err := writeMatch(in, JSON, &buf, ""); err != nil {
			t.Fatal(err)
		}
	})
	if len(lines) != 1 || !strings.Contains(lines[0], "R02.rec: 2 distinct") {
		t.Fatalf("stderr lines = %q, want one line naming R02.rec", lines)
	}
}

// A skipped earlier file must not shift the name: the warning round is still R02.rec (rev-68 F2).
func TestWriteMatch_WarningLineNamesFileAfterSkippedRound(t *testing.T) {
	in := openMatchFolder(t, map[string][]byte{"R01.rec": []byte("garbage"), "R02.rec": lastByteFailure(t), "R03.rec": fixture(t)})
	var buf bytes.Buffer
	lines := captureStderr(t, func() {
		if err := writeMatch(in, JSON, &buf, ""); err != nil {
			t.Fatal(err)
		}
	})
	var warn []string
	for _, l := range lines {
		if strings.Contains(l, "distinct listener warnings") {
			warn = append(warn, l)
		}
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "R02.rec: 2 distinct") {
		t.Fatalf("warning lines = %q (all stderr %q), want one naming R02.rec", warn, lines)
	}
}

// The console writer (the CLI's stderr format) must render the summary with a level, not "???" (rev-68 F1).
func TestWriteRound_WarningLineHasConsoleLevel(t *testing.T) {
	var buf bytes.Buffer
	oldLogger, oldLevel := log.Logger, zerolog.GlobalLevel()
	log.Logger = zerolog.New(zerolog.ConsoleWriter{Out: &buf, NoColor: true})
	zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	defer func() { log.Logger = oldLogger; zerolog.SetGlobalLevel(oldLevel) }()
	if err := writeRound(tempRec(t, lastByteFailure(t)), io.Discard, ""); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); !strings.Contains(got, "WRN round: 2 distinct") || strings.Contains(got, "???") {
		t.Fatalf("console stderr = %q, want a WRN summary line", got)
	}
}

func TestPrintSchema_KnownNames(t *testing.T) {
	for _, name := range []string{"round", "match", "timeline"} {
		var stdout, stderr bytes.Buffer
		if code := printSchema(&stdout, &stderr, name, 0); code != 0 {
			t.Errorf("%s: exit %d, stderr %q", name, code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("%s: stderr %q", name, stderr.String())
		}
		want, err := os.ReadFile(filepath.Join("docs", "schema", name+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stdout.Bytes(), want) {
			t.Errorf("%s: stdout differs from docs/schema/%s.schema.json", name, name)
		}
	}
}

func TestPrintSchema_UnknownName(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := printSchema(&stdout, &stderr, "rounds", 0); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout %q, want empty", stdout.String())
	}
	if want := "unknown schema \"rounds\": want round, match or timeline\n"; stderr.String() != want {
		t.Errorf("stderr %q, want %q", stderr.String(), want)
	}
}

func TestPrintSchema_WithInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := printSchema(&stdout, &stderr, "round", 1); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout %q, want empty", stdout.String())
	}
	if want := "--schema takes no input\n"; stderr.String() != want {
		t.Errorf("stderr %q, want %q", stderr.String(), want)
	}
}
