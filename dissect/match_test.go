package dissect

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a second callback on the same pattern joins the first instead of adding the pattern again.
func TestMatchReaderListen_SamePattern(t *testing.T) {
	m := &MatchReader{}
	p := []byte{0x01, 0x02}
	m.Listen(p, func(*Reader) error { return nil })
	m.Listen(p, func(*Reader) error { return nil })
	if len(m.queries) != 1 || len(m.listeners[0]) != 2 {
		t.Fatalf("want 1 pattern with 2 callbacks, got %d patterns, %d callbacks", len(m.queries), len(m.listeners[0]))
	}
}

func newTestMatchFolder(t *testing.T, files map[string][]byte, mode os.FileMode) *MatchReader {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, mode); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	m, err := NewMatchReader(root)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRoundAt_OutOfRange(t *testing.T) {
	m := newTestMatchFolder(t, map[string][]byte{"R01.rec": {}, "R02.rec": {}}, 0o644)
	for _, i := range []int{-1, 2, 100} {
		r, err := m.RoundAt(i)
		if r != nil || !errors.Is(err, ErrInvalidFile) {
			t.Errorf("RoundAt(%d) = %v, %v; want nil, ErrInvalidFile", i, r, err)
		}
	}
}

func TestWriteJSON_SkippedRoundErrorHasNoDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a mode 000 file")
	}
	m := newTestMatchFolder(t, map[string][]byte{"R01.rec": {}, "R02.rec": {}}, 0o000)
	_ = m.Read()
	var buf bytes.Buffer
	if err := m.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var out struct {
		SkippedRounds []struct {
			File  string `json:"file"`
			Error string `json:"error"`
		} `json:"skippedRounds"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.SkippedRounds) != 2 {
		t.Fatalf("skippedRounds = %+v, want 2", out.SkippedRounds)
	}
	for _, s := range out.SkippedRounds {
		if !strings.Contains(s.Error, s.File) || strings.Contains(s.Error, "/") || !strings.Contains(s.Error, "permission denied") {
			t.Errorf("error = %q, want the file name, the cause, and no directory", s.Error)
		}
	}
	msg := m.SkippedRounds()[0].Error()
	if strings.Contains(strings.TrimPrefix(msg, "dissect: round file R01.rec"), "/") || !strings.Contains(msg, "permission denied") {
		t.Errorf("RoundError.Error() = %q leaks a directory", msg)
	}
}
