package wire_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// preludeBlock is [len u32][0 u32][payload].
func preludeBlock(payload []byte) []byte {
	return concat(le32(uint32(len(payload))), le32(0), payload)
}

// preludeTrailer is [0 u32][N u32][x u32][z u32].
func preludeTrailer(n, x, z uint32) []byte { return concat(le32(0), le32(n), le32(x), le32(z)) }

func TestParsePrelude_Synthetic(t *testing.T) {
	filler := bytes.Repeat([]byte{0xaa}, 40)
	blocks := concat(preludeBlock([]byte{1, 2, 3, 4, 5, 6}), preludeBlock(nil), preludeBlock([]byte{7, 8, 9, 10, 11}))
	good := concat(blocks, preludeTrailer(77, 3, 0), filler)

	p, ok := wire.ParsePrelude(good)
	if !ok {
		t.Fatal("good buffer does not parse")
	}
	if len(p.Blocks) != 3 || p.End != 35 || p.LastTick != 77 {
		t.Fatalf("got %+v", p)
	}
	want := []wire.PreludeBlock{{8, 14}, {22, 22}, {30, 35}}
	for i, w := range want {
		if p.Blocks[i] != w {
			t.Errorf("block %d = %+v, want %+v", i, p.Blocks[i], w)
		}
	}
	if got := p.Payload(good, 1); len(got) != 0 {
		t.Errorf("Payload(1) = %x, want empty", got)
	}
	if got := p.Payload(good, 2); !bytes.Equal(got, []byte{7, 8, 9, 10, 11}) {
		t.Errorf("Payload(2) = %x", got)
	}

	for _, tc := range []struct {
		name string
		b    []byte
	}{
		{"trailer x is 2", concat(blocks, preludeTrailer(77, 2, 0), filler)},
		{"N is 0", concat(blocks, preludeTrailer(0, 3, 0), filler)},
		{"u32 after x is 1", concat(blocks, preludeTrailer(77, 3, 1), filler)},
		{"cut inside the second block", good[:18]},
		{"cut inside the trailer", good[:35+8]},
		{"empty buffer", nil},
		{"first block runs past the buffer", concat(le32(1000), le32(0), filler)},
	} {
		if p, ok := wire.ParsePrelude(tc.b); ok {
			t.Errorf("%s: parsed %+v", tc.name, p)
		}
	}
}

func TestParsePrelude_TooManyBlocks(t *testing.T) {
	var b []byte
	for i := 0; i < 65; i++ {
		b = append(b, preludeBlock([]byte{1})...)
	}
	b = concat(b, preludeTrailer(77, 65, 0), make([]byte, 40))
	if _, ok := wire.ParsePrelude(b); ok {
		t.Fatal("a chain of 65 blocks parsed")
	}
}

type preludeFixture struct {
	season, name string
	sizes        []int
	end          int
	lastTick     uint32
}

var preludeFixtures = []preludeFixture{
	{"Y11S3", "custom_lair_plant_stop.rec", []int{6, 4, 47722, 261, 0, 582, 1952, 114, 265, 33460}, 84446, 38033},
	{"Y11S2", "custom_early_plant.rec", []int{6, 47144, 90, 221, 1952, 364, 31350, 24, 0, 59, 20}, 81318, 12565},
	{"Y9S1", "custom_1.rec", []int{43982, 6, 254, 605, 214, 59, 0, 214081}, 259265, 44364},
}

func TestParsePrelude_Fixtures(t *testing.T) {
	for _, fx := range preludeFixtures {
		t.Run(fx.season+"/"+fx.name, func(t *testing.T) {
			b := decompress(t, fixture(t, fx.season, fx.name))
			p, ok := wire.ParsePrelude(b)
			if !ok {
				t.Fatal("does not parse")
			}
			var sizes []int
			for i := range p.Blocks {
				sizes = append(sizes, len(p.Payload(b, i)))
			}
			if !equalInts(sizes, fx.sizes) || p.End != fx.end || p.LastTick != fx.lastTick {
				t.Fatalf("sizes %v end %d lastTick %d; want %v %d %d", sizes, p.End, p.LastTick, fx.sizes, fx.end, fx.lastTick)
			}
		})
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestParsePrelude_Legacy: on the Y8S1 and Y8S2 fixtures Walk returns what it returned at 6d126a6
// (ErrNoEnvelopes with the whole buffer as prelude), whatever ParsePrelude says.
func TestParsePrelude_Legacy(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y8S1", "Y8S2") {
		b := decompress(t, path)
		p, ok := wire.ParsePrelude(b)
		t.Logf("%s: ParsePrelude ok=%v blocks=%d", filepath.Base(path), ok, len(p.Blocks))
		l, err := wire.Walk(b)
		if !errors.Is(err, wire.ErrNoEnvelopes) || l.Size != len(b) || l.Prelude != len(b) ||
			len(l.Channels) != 0 || len(l.Gaps) != 0 || l.PreludeBlocks != nil {
			t.Errorf("%s: Walk = %v, size %d prelude %d channels %d gaps %d preludeBlocks %d (buffer %d)",
				filepath.Base(path), err, l.Size, l.Prelude, len(l.Channels), len(l.Gaps), len(l.PreludeBlocks), len(b))
		}
	}
}

// TestWalk_PreludeBoundary: the walk starts right after the prelude, and the layout equals the one
// dissect-lab segments printed at 6d126a6.
func TestWalk_PreludeBoundary(t *testing.T) {
	type counts struct{ channels, envelopes, unplaced int }
	at6d126a6 := map[string]counts{
		"Y9S1/custom_1.rec":                {7, 16134, 259330},
		"Y11S2/custom_early_plant.rec":     {11, 9572, 81334},
		"Y11S2/custom_solid_snake.rec":     {11, 17955, 84780},
		"Y11S3/custom_clubhouse_short.rec": {10, 18666, 83758},
		"Y11S3/custom_fortress_plant.rec":  {10, 22489, 83138},
		"Y11S3/custom_lair_plant_stop.rec": {10, 20023, 84462},
	}
	paths := fixtureRecs(t, "Y9S1", "Y11S2", "Y11S3")
	if len(paths) != len(at6d126a6) {
		t.Fatalf("%d fixtures, %d baselines", len(paths), len(at6d126a6))
	}
	for _, path := range paths {
		key := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		b := decompress(t, path)
		p, ok := wire.ParsePrelude(b)
		if !ok {
			t.Errorf("%s: ParsePrelude failed", key)
			continue
		}
		l, err := wire.Walk(b)
		if err != nil {
			t.Errorf("%s: Walk: %v", key, err)
			continue
		}
		env := 0
		for _, c := range l.Channels {
			env += len(c.Envelopes)
		}
		got := counts{len(l.Channels), env, l.UnplacedBytes()}
		if l.Prelude != p.End+4 || len(l.PreludeBlocks) != len(p.Blocks) || got != at6d126a6[key] {
			t.Errorf("%s: prelude %d (want %d), preludeBlocks %d (want %d), %+v (want %+v)",
				key, l.Prelude, p.End+4, len(l.PreludeBlocks), len(p.Blocks), got, at6d126a6[key])
		}
	}
}

// TestWalk_PreludeBoundary_Local runs the boundary check over uncommitted rounds. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':' (as dissect/test does).
func TestWalk_PreludeBoundary_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var rounds, parsed, agree int
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			name := filepath.Base(dir) + "/" + filepath.Base(file)
			b, code := decompressHeader(t, file)
			rounds++
			p, ok := wire.ParsePrelude(b)
			if !ok {
				if code >= dissect.Y11S2 {
					t.Errorf("%s: ParsePrelude failed on code version %d", name, code)
				}
				continue
			}
			parsed++
			l, err := wire.Walk(b)
			t.Logf("%s: blocks %d end %d lastTick %d; Walk prelude %d err %v", name, len(p.Blocks), p.End, p.LastTick, l.Prelude, err)
			if err != nil || l.Prelude != p.End+4 {
				t.Errorf("%s: Layout.Prelude %d, want %d (err %v)", name, l.Prelude, p.End+4, err)
				continue
			}
			agree++
		}
	}
	t.Logf("rounds %d, prelude parsed %d, Layout.Prelude == Prelude.End+4 on %d", rounds, parsed, agree)
}

// decompressHeader is decompress that also returns the header's code version.
func decompressHeader(t *testing.T, path string) ([]byte, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatalf("NewReader(%s): %v", path, err)
	}
	return r.Data(), r.Header.CodeVersion
}

// TestWalk_PreludeFallback: a buffer whose block chain parses but has no valid channel header at
// End+4 is walked by the search from offset 0, with PreludeBlocks nil.
func TestWalk_PreludeFallback(t *testing.T) {
	id := [8]byte{0xa9, 0x8f, 0xdd, 0x0b, 1, 2, 3, 4}
	pre := concat(preludeBlock([]byte{1, 2, 3}), preludeTrailer(77, 1, 0))
	filler := bytes.Repeat([]byte{0xee}, 50) // not a header at End+4
	channel := concat(channelHeaderN(id, testLead, 1, 0), envBytes(5, []byte{9, 9, 9}), terminator(testLead))
	b := concat(pre, filler, channel)
	p, ok := wire.ParsePrelude(b)
	if !ok {
		t.Fatal("the chain does not parse")
	}
	l, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	first := len(pre) + len(filler)
	if l.Prelude != first || l.PreludeBlocks != nil || len(l.Channels) != 1 || l.Channels[0].Start != first || p.End+4 == first {
		t.Fatalf("prelude %d (want %d), preludeBlocks %v, channels %d", l.Prelude, first, l.PreludeBlocks, len(l.Channels))
	}
	// The same channel right at End+4 is found from the prelude: the trailer's [N][x][0] are the
	// header's first 12 bytes (lead, free byte = block count, zeros).
	hdr := channelHeaderN(id, testLead, 1, 0)
	hdr[4] = 1
	b2 := concat(preludeBlock([]byte{1, 2, 3}), le32(0), hdr, envBytes(5, []byte{9, 9, 9}), terminator(testLead))
	p2, ok := wire.ParsePrelude(b2)
	if !ok {
		t.Fatal("b2: the chain does not parse")
	}
	l2, err := wire.Walk(b2)
	if err != nil || l2.Prelude != p2.End+4 || len(l2.PreludeBlocks) != 1 {
		t.Fatalf("b2: err %v prelude %d (want %d) preludeBlocks %d", err, l2.Prelude, p2.End+4, len(l2.PreludeBlocks))
	}
}
