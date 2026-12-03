package dissect

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

var y7TimePattern = []byte{0x1E, 0xF1, 0x11, 0xAB} // readY7Time, before Y8S1

// y7Packets returns n pre-Y8S1 time packets (pattern, length byte, clock text) whose clock text is
// clock(i), a different string on every tick.
func y7Packets(n int, clock func(i int) string) []byte {
	var b []byte
	for i := 0; i < n; i++ {
		s := clock(i)
		b = append(b, y7TimePattern...)
		b = append(b, byte(len(s)))
		b = append(b, s...)
		b = append(b, 0, 0, 0, 0)
	}
	return b
}

// A clock that never parses is one problem, not one per tick: 50 failing ticks, each with
// different clock text, give one warning with count 50, and no clock text in its message.
func TestReadY7Time_UnparsableClockIsOneWarning(t *testing.T) {
	cases := map[string]func(i int) string{
		"float":        func(i int) string { return fmt.Sprintf("x%02d", i) },
		"minutes":      func(i int) string { return fmt.Sprintf("q%02d:30", i) },
		"seconds":      func(i int) string { return fmt.Sprintf("1:z%02d", i) },
		"out of range": func(i int) string { return fmt.Sprintf("99999999999999999999%02d:10", i) },
	}
	for name, clock := range cases {
		t.Run(name, func(t *testing.T) {
			quiet(t)
			r := scanReader(y7Packets(50, clock))
			r.Listen(y7TimePattern, readY7Time)
			if err := r.Read(); err != nil {
				t.Fatal(err)
			}
			if len(r.Warnings) != 1 || r.Warnings[0].Count != 50 {
				t.Fatalf("want one warning with count 50, got %d warnings: %+v", len(r.Warnings), r.Warnings)
			}
			msg := r.Warnings[0].Error
			for _, text := range []string{"x0", "q0", "z0", "9999", "parsing"} {
				if strings.Contains(msg, text) {
					t.Fatalf("warning message %q embeds clock text %q", msg, text)
				}
			}
		})
	}
}

func TestReadY7Time_ErrorKeepsStrconvCause(t *testing.T) {
	for clock, want := range map[string]error{"x00": strconv.ErrSyntax, "1:zz": strconv.ErrSyntax, "99999999999999999999:10": strconv.ErrRange} {
		r := scanReader(y7Packets(1, func(int) string { return clock }))
		r.offset = len(y7TimePattern)
		err := readY7Time(r)
		if !errors.Is(err, want) {
			t.Errorf("%q: got %v, want errors.Is %v", clock, err, want)
		}
	}
}
