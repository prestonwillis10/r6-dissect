package dissect

import "testing"

func TestFrameSecondsAt(t *testing.T) {
	r := &Reader{frameFirst: 3, frameSeconds: []float64{10, 10.5, 11, 11, 12}}
	for _, tc := range []struct {
		tick uint32
		want float64
		ok   bool
	}{
		{2, 0, false},
		{3, 0, true},
		{4, 0.5, true},
		{7, 2, true},
		{8, 0, false},
		{0xFFFFFFFF, 0, false},
	} {
		got, ok := r.frameSecondsAt(tc.tick)
		if got != tc.want || ok != tc.ok {
			t.Errorf("tick %d: %v %v, want %v %v", tc.tick, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := (&Reader{}).frameSecondsAt(0); ok {
		t.Error("no table: tick 0 has a time")
	}
}

func TestFrameTable_ReleasedAfterRead(t *testing.T) {
	quiet(t)
	r := openRec(t, wirePassFixture("Y11S3", "custom_lair_plant_stop.rec"))
	if r.frameFirst != 0 || len(r.frameSeconds) != 38034 {
		t.Fatalf("after NewReader: first %d, %d values", r.frameFirst, len(r.frameSeconds))
	}
	if s, ok := r.frameSecondsAt(38033); !ok || s < 195.946 || s > 195.948 {
		t.Fatalf("last frame: %v %v", s, ok)
	}
	if err := r.Read(); err != nil {
		t.Fatal(err)
	}
	if r.frameSeconds != nil || r.frameFirst != 0 {
		t.Fatalf("after Read: first %d, %d values kept", r.frameFirst, len(r.frameSeconds))
	}

	// A container-7 file (table inside the compressed data) has none.
	legacy := openRec(t, wirePassFixture("Y8S1", "quick_1.rec"))
	if legacy.frameSeconds != nil {
		t.Fatalf("Y8S1: %d values", len(legacy.frameSeconds))
	}
}
