package dissect

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var bombTestTag = [4]byte{0x60, 0x73, 0x85, 0xfe}

// bombLong builds the long record of a bomb entity.
func bombLong(h wire.Handle, active bool, slot byte, x float32) wire.Record {
	p := make([]byte, 43)
	p[0], p[1] = 0xC0, 0x1F
	binary.LittleEndian.PutUint32(p[2:], math.Float32bits(x))
	binary.LittleEndian.PutUint32(p[6:], math.Float32bits(-x))
	binary.LittleEndian.PutUint32(p[10:], math.Float32bits(10))
	copy(p[34:], []byte{0x00, 0x00, 0xC0, 0x00})
	act := byte(0)
	if active {
		p[34], act = 1, 1
	}
	copy(p[38:], []byte{0x07, act, 0xFF, slot, 0x00})
	return wire.Record{Entity: h, Tag: bombTestTag, Payload: p}
}

// bombRec is a record on h with payload p.
func bombRec(h wire.Handle, p ...byte) wire.Record {
	return wire.Record{Entity: h, Tag: bombTestTag, Payload: p}
}

// bombGlobal is the update `40 08 g 00` on h.
func bombGlobal(h wire.Handle, g byte) wire.Record { return bombRec(h, 0x40, 0x08, g, 0x00) }

// bombSitePass is a timeline-on wire pass of a Bomb round at Y11S2 build 9838928, with a frame table
// of 0.01 s per tick from tick 0.
func bombSitePass() *wirePass {
	r := &Reader{}
	r.Header.GameMode, r.Header.CodeVersion = Bomb, Y11S2
	r.frameSeconds = make([]float64, 1000)
	for i := range r.frameSeconds {
		r.frameSeconds[i] = 5 + float64(i)/100
	}
	return &wirePass{r: r, characters: map[wire.Handle]int{}, tl: &Timeline{}}
}

// bombSiteRun feeds recs to a new tracker, at the tick given beside each, then finishes it.
func bombSiteRun(t *testing.T, p *wirePass, recs []bombAt) *TimelineBombSite {
	t.Helper()
	tr, ok := newBombSiteTracker(p).(entityTracker)
	if !ok {
		t.Fatal("the tracker does not read the Entity channel")
	}
	for _, r := range recs {
		tr.entity(r.tick, r.rec)
	}
	tr.finish(p)
	return p.tl.BombSite
}

// bombSiteText prints a bombSite with its pointers followed.
func bombSiteText(b *TimelineBombSite) string {
	if b == nil {
		return "no bombSite"
	}
	tick, sec := "-", "-"
	if b.PlantedTick != nil {
		tick = fmt.Sprint(*b.PlantedTick)
	}
	if b.PlantedSeconds != nil {
		sec = fmt.Sprint(*b.PlantedSeconds)
	}
	return fmt.Sprintf("bombs %+v, planted %v at tick %s (%s s), site %q %q", b.Bombs, b.Planted, tick, sec, b.Site, b.SiteStatus)
}

type bombAt struct {
	tick uint32
	rec  wire.Record
}

// eightBombs is the long records of eight bombs: hnd(10)..hnd(17), the active pair hnd(12) at slot 2
// then hnd(15) at slot 1, the others inactive with slots 1 and 2 alternating.
func eightBombs() []bombAt {
	var out []bombAt
	for i := 10; i < 18; i++ {
		var rec wire.Record
		switch i {
		case 12:
			rec = bombLong(hnd(i), true, 2, 2)
		case 15:
			rec = bombLong(hnd(i), true, 1, 1)
		default:
			rec = bombLong(hnd(i), false, byte(1+i%2), float32(i))
		}
		out = append(out, bombAt{5, rec})
	}
	return out
}

func TestBombSiteTracker(t *testing.T) {
	slot1, slot2 := hnd(15), hnd(12)
	with := func(extra ...bombAt) []bombAt { return append(eightBombs(), extra...) }

	t.Run("planted at the first global field with bit 02", func(t *testing.T) {
		p := bombSitePass()
		got := bombSiteRun(t, p, with(
			bombAt{100, bombGlobal(slot1, 0x01)}, bombAt{100, bombGlobal(slot2, 0x01)},
			bombAt{200, bombGlobal(slot1, 0x03)}, bombAt{200, bombGlobal(slot2, 0x03)},
			bombAt{300, bombRec(slot1, 0x40, 0x02, 0x00, 0x00)}, bombAt{300, bombRec(slot2, 0x40, 0x02, 0x00, 0x00)},
		))
		if got == nil {
			t.Fatal("no bombSite")
		}
		want := []TimelineBomb{
			{Entity: slot1.String(), Slot: 1, X: 1, Y: -1, Z: 10},
			{Entity: slot2.String(), Slot: 2, X: 2, Y: -2, Z: 10},
		}
		if len(got.Bombs) != 2 || got.Bombs[0] != want[0] || got.Bombs[1] != want[1] {
			t.Errorf("bombs %+v, want %+v", got.Bombs, want)
		}
		if !got.Planted || got.PlantedTick == nil || *got.PlantedTick != 200 {
			t.Errorf("got %s, want planted at 200", bombSiteText(got))
		}
		if got.PlantedSeconds == nil || math.Abs(*got.PlantedSeconds-2) > 1e-9 {
			t.Errorf("plantedSeconds %v, want 2", got.PlantedSeconds)
		}
		if got.Site != "" || got.SiteStatus != "" {
			t.Errorf("site %q status %q, want both empty (section 09)", got.Site, got.SiteStatus)
		}
	})

	t.Run("the earliest bit 02 on either active bomb", func(t *testing.T) {
		got := bombSiteRun(t, bombSitePass(), with(
			bombAt{100, bombGlobal(slot1, 0x01)}, bombAt{150, bombGlobal(slot2, 0x03)}, bombAt{180, bombGlobal(slot1, 0x03)},
		))
		if got == nil || !got.Planted || *got.PlantedTick != 150 {
			t.Fatalf("got %s; want planted at 150", bombSiteText(got))
		}
	})

	t.Run("round flag and global field without bit 02", func(t *testing.T) {
		got := bombSiteRun(t, bombSitePass(), with(bombAt{100, bombRec(slot1, 0x40, 0x0A, 0x00, 0x09, 0x00)}))
		if got == nil || got.Planted || got.PlantedTick != nil || got.PlantedSeconds != nil {
			t.Fatalf("got %s; want a bombSite not planted", bombSiteText(got))
		}
	})

	t.Run("planted, then synthetic detonation and disable values", func(t *testing.T) {
		got := bombSiteRun(t, bombSitePass(), with(
			bombAt{100, bombGlobal(slot2, 0x01)}, bombAt{200, bombGlobal(slot2, 0x03)},
			bombAt{300, bombGlobal(slot2, 0x07)}, bombAt{400, bombGlobal(slot2, 0x01)},
		))
		if got == nil || !got.Planted || *got.PlantedTick != 200 {
			t.Fatalf("got %s; want planted at 200", bombSiteText(got))
		}
	})

	t.Run("a tick outside the frame table has no seconds", func(t *testing.T) {
		got := bombSiteRun(t, bombSitePass(), with(bombAt{5000, bombGlobal(slot1, 0x03)}))
		if got == nil || !got.Planted || *got.PlantedTick != 5000 || got.PlantedSeconds != nil {
			t.Fatalf("got %s; want planted at 5000 without seconds", bombSiteText(got))
		}
	})

	notPlanted := []struct {
		name string
		recs []bombAt
	}{
		{"bit 02 only on an inactive bomb", with(bombAt{90, bombGlobal(slot1, 0x01)}, bombAt{100, bombGlobal(hnd(13), 0x03)})},
		{"bit 02 only on an unknown handle", with(bombAt{90, bombGlobal(slot1, 0x01)}, bombAt{100, bombGlobal(hnd(40), 0x03)})},
		{"bit 02 before the long record", append([]bombAt{{1, bombGlobal(slot1, 0x03)}}, with(bombAt{90, bombGlobal(slot1, 0x01)})...)},
		{"the 80 08 form", with(bombAt{90, bombGlobal(slot1, 0x01)}, bombAt{100, bombRec(slot1, 0x80, 0x08, 0x00, 0x80)}, bombAt{110, bombRec(slot2, 0x80, 0x08, 0x00, 0xC0)})},
		{"bit 02 in a malformed update", with(bombAt{90, bombGlobal(slot1, 0x01)}, bombAt{100, bombRec(slot1, 0x40, 0x08, 0x03)})},
		{"bit 02 under another tag", with(bombAt{90, bombGlobal(slot1, 0x01)}, bombAt{100, wire.Record{Entity: slot1, Tag: [4]byte{0x61, 0x73, 0x85, 0xfe}, Payload: []byte{0x40, 0x08, 0x03, 0x00}}})},
	}
	for _, tc := range notPlanted {
		t.Run(tc.name, func(t *testing.T) {
			got := bombSiteRun(t, bombSitePass(), tc.recs)
			if got == nil || got.Planted || got.PlantedTick != nil {
				t.Fatalf("got %s; want a bombSite not planted", bombSiteText(got))
			}
		})
	}

	t.Run("an identical second long record keeps the bomb", func(t *testing.T) {
		got := bombSiteRun(t, bombSitePass(), with(bombAt{50, bombLong(slot1, true, 1, 1)}, bombAt{90, bombGlobal(slot1, 0x01)}))
		if got == nil || len(got.Bombs) != 2 {
			t.Fatalf("got %s; want two bombs", bombSiteText(got))
		}
	})

	noKey := []struct {
		name string
		recs []bombAt
	}{
		{"three active", with(bombAt{6, bombLong(hnd(30), true, 1, 3)}, bombAt{90, bombGlobal(slot1, 0x01)})},
		{"one active", append(eightBombs()[:2], bombAt{6, bombLong(slot1, true, 1, 1)}, bombAt{90, bombGlobal(slot1, 0x01)})},
		{"two of slot 1", append(eightBombs()[:2], bombAt{6, bombLong(slot1, true, 1, 1)}, bombAt{6, bombLong(slot2, true, 1, 2)}, bombAt{90, bombGlobal(slot1, 0x01)})},
		{"no global field read", with(bombAt{90, bombRec(slot1, 0x40, 0x02, 0x00, 0x00)})},
		{"global field only on an inactive bomb", with(bombAt{90, bombGlobal(hnd(13), 0x01)})},
		{"a different second long record drops an active bomb", with(bombAt{50, bombLong(slot1, true, 1, 7)}, bombAt{90, bombGlobal(slot1, 0x01)})},
		{"no record", nil},
	}
	for _, tc := range noKey {
		t.Run(tc.name, func(t *testing.T) {
			p := bombSitePass()
			if got := bombSiteRun(t, p, tc.recs); got != nil {
				t.Fatalf("got %s; want no bombSite", bombSiteText(got))
			}
			if len(p.r.Warnings) != 0 {
				t.Errorf("warnings %v, want none", p.r.Warnings)
			}
		})
	}

	t.Run("no timeline", func(t *testing.T) {
		p := bombSitePass()
		p.tl = nil
		tr := newBombSiteTracker(p).(entityTracker)
		for _, r := range with(bombAt{90, bombGlobal(slot1, 0x03)}) {
			tr.entity(r.tick, r.rec)
		}
		tr.finish(p) // must not panic on a nil timeline
	})
}

func TestBombSiteTracker_Gates(t *testing.T) {
	cases := []struct {
		name string
		mode GameMode
		code int
		on   bool
	}{
		{"Bomb at Y11S2", Bomb, Y11S2, true},
		{"QuickMatchBomb at Y11S2", QuickMatchBomb, Y11S2, true},
		{"Bomb at Y11S3", Bomb, 9950954, true},
		{"Hostage", Hostage, Y11S2, false},
		{"SecureArea", SecureArea, Y11S2, false},
		{"Bomb at Y11S1", Bomb, Y11S1, false},
		{"Bomb at an earlier Y11S2 build", Bomb, Y11S2 - 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := bombSitePass()
			p.r.Header.GameMode, p.r.Header.CodeVersion = tc.mode, tc.code
			tr := newBombSiteTracker(p)
			et, isEntity := tr.(entityTracker)
			if isEntity != tc.on {
				t.Fatalf("reads the Entity channel %v, want %v", isEntity, tc.on)
			}
			if isEntity {
				for _, r := range append(eightBombs(), bombAt{90, bombGlobal(hnd(15), 0x03)}) {
					et.entity(r.tick, r.rec)
				}
			}
			tr.hud(0, true, wire.Token{})
			tr.finish(p)
			if (p.tl.BombSite != nil) != tc.on {
				t.Errorf("bombSite %+v, want present %v", p.tl.BombSite, tc.on)
			}
		})
	}
}

func TestBombSiteTracker_Registered(t *testing.T) {
	for _, reg := range wireTrackers {
		if reg.order != 75 {
			continue
		}
		if !reg.timelineOnly {
			t.Error("order 75 is not timeline-only")
		}
		if _, ok := reg.make(bombSitePass()).(*bombSiteTracker); !ok {
			t.Error("order 75 is not the bomb-site tracker")
		}
		return
	}
	t.Fatal("no tracker at order 75")
}
