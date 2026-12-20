package wire_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
	"reflect"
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

// registryPrefix builds a version-8 file prefix in the layout ParseRegistry reads.
type registryPrefix struct {
	version  uint32
	times    int      // time entries
	hist     int      // history rows
	dirSizes []uint64 // one history dir row per size; the backings follow with these sizes
	rows     [][]byte // registry rows, 25 bytes each
	count    uint32   // the registry count written; len(rows) when 0
}

func (p registryPrefix) bytes() []byte {
	le64 := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }
	str := func(s string) []byte { return concat(le64(uint64(len(s))), []byte(s)) }
	b := concat([]byte("dissect\x00"), le32(p.version), str("label"), le32(0), le32(uint32(p.times-1)),
		le64(2), str("version"), str("Y11S3"), str("map"), str("1"), le64(0x1122334455667788), le32(uint32(p.times)))
	for i := 0; i < p.times; i++ {
		b = concat(b, le32(uint32(i)), le64(math.Float64bits(float64(i)/100)))
	}
	b = concat(b, le32(0), le32(uint32(p.hist)), bytes.Repeat([]byte{0x11}, 24*p.hist), le32(uint32(len(p.dirSizes))))
	for i, n := range p.dirSizes {
		b = concat(b, le32(uint32(i)), le64(0), le64(n), bytes.Repeat([]byte{0x22}, 16))
	}
	for _, n := range p.dirSizes {
		if n < 1<<20 {
			b = concat(b, bytes.Repeat([]byte{0x33}, int(n)))
		}
	}
	count := p.count
	if count == 0 {
		count = uint32(len(p.rows))
	}
	b = concat(b, le32(count))
	for _, r := range p.rows {
		b = concat(b, r)
	}
	return b
}

// registryRow builds one 25-byte registry row; name is a channel name, or "" for kind 0xdeadbeef.
func registryRow(name string, key uint64, first, last uint32) []byte {
	kind := uint32(0xdeadbeef)
	if name != "" {
		kind = crc32.ChecksumIEEE([]byte(name + "Channel"))
	}
	return concat(binary.LittleEndian.AppendUint64(nil, key), le32(kind), le32(first), le32(last), []byte{1}, le32(7))
}

func validRegistryPrefix() registryPrefix {
	return registryPrefix{
		version: 8, times: 3, hist: 1, dirSizes: []uint64{5},
		rows: [][]byte{registryRow("HUD", 11, 0, 900), registryRow("Controller", 12, 0, 901), registryRow("", 13, 434, 902)},
	}
}

func TestParseRegistry_Synthetic(t *testing.T) {
	rows, ok := wire.ParseRegistry(validRegistryPrefix().bytes())
	want := []wire.RegistryRow{
		{Kind: "HUD", Key: 11, First: 0, Last: 900},
		{Kind: "Controller", Key: 12, First: 0, Last: 901},
		{Kind: "", Key: 13, First: 434, Last: 902},
	}
	if !ok || !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows %+v ok %v, want %+v", rows, ok, want)
	}

	good := validRegistryPrefix().bytes()
	v7 := validRegistryPrefix()
	v7.version = 7
	tooMany := validRegistryPrefix()
	tooMany.rows = nil
	for i := 0; i < 65; i++ {
		tooMany.rows = append(tooMany.rows, registryRow("HUD", uint64(i), 0, 1))
	}
	pastEnd := validRegistryPrefix()
	pastEnd.dirSizes = []uint64{1 << 40}
	noRows := validRegistryPrefix()
	noRows.rows = nil
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"version 7", v7.bytes()},
		{"a truncated registry row", good[:len(good)-1]},
		{"registry count 65", tooMany.bytes()},
		{"a history size past the end", pastEnd.bytes()},
		{"no registry row", noRows.bytes()},
		{"no magic", good[1:]},
	} {
		if rows, ok := wire.ParseRegistry(tc.raw); ok || rows != nil {
			t.Errorf("%s: parsed %+v", tc.name, rows)
		}
	}
}

func TestParseRegistry_Fixtures(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y9S1", "Y11S2", "Y11S3") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rows, ok := wire.ParseRegistry(raw)
		pre, preOK := wire.ParsePrelude(decompress(t, path))
		var kinds []string
		for _, r := range rows {
			kinds = append(kinds, r.Kind)
		}
		t.Logf("%s: %d rows %v, %d blocks", filepath.Base(path), len(rows), kinds, len(pre.Blocks))
		if !ok || !preOK || len(rows) != len(pre.Blocks) || pre.WithRegistry(rows).Registry == nil {
			t.Errorf("%s: registry ok %v, %d rows %v; %d prelude blocks", filepath.Base(path), ok, len(rows), kinds, len(pre.Blocks))
		}
		// Control: the same parse one byte off (a byte inserted inside the label length) does not
		// give a registry that fits.
		shifted := concat(raw[:12], []byte{0}, raw[12:])
		if rows, ok := wire.ParseRegistry(shifted); ok && pre.WithRegistry(rows).Registry != nil {
			t.Errorf("%s: the prefix shifted by one byte still gives a registry that fits", filepath.Base(path))
		}
	}
	for _, path := range fixtureRecs(t, "Y8S1", "Y8S2") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if rows, ok := wire.ParseRegistry(raw); ok || rows != nil {
			t.Errorf("%s: a registry on a container-7 file (%d rows)", filepath.Base(path), len(rows))
		}
	}
}

// registryRound is one Y11 fixture with its registry attached to the prelude.
type registryRound struct {
	name   string
	raw, b []byte
	lay    wire.Layout
	pre    wire.Prelude
	rows   []wire.RegistryRow
}

func loadRegistryRound(t *testing.T, path string) registryRound {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b := decompress(t, path)
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("%s: Walk: %v", path, err)
	}
	pre, ok := wire.ParsePrelude(b)
	rows, rowsOK := wire.ParseRegistry(raw)
	if !ok || !rowsOK {
		t.Fatalf("%s: prelude ok %v registry ok %v", path, ok, rowsOK)
	}
	pre = pre.WithRegistry(rows)
	if pre.Registry == nil {
		t.Fatalf("%s: the registry does not fit the prelude", path)
	}
	return registryRound{name: filepath.Base(path), raw: raw, b: b, lay: lay, pre: pre, rows: rows}
}

// sameSlice reports whether a and b are the same bytes of the same buffer.
func sameSlice(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func TestChannelPayload_Fixtures(t *testing.T) {
	paths := fixtureRecs(t, "Y11S2", "Y11S3")
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	firsts := map[string]map[string]uint32{
		"custom_clubhouse_short.rec": {"Marker": 4590},
		"custom_early_plant.rec":     {"Decal": 434},
	}
	for _, path := range paths {
		rr := loadRegistryRound(t, path)
		ids, _ := controllerAccounts(t, path)

		hud, hudFirst, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "HUD")
		block, _, tlvOK := wire.DecodePreludeTLV(rr.b, rr.pre, nil)
		if !ok || !tlvOK || !sameSlice(hud, rr.pre.Payload(rr.b, block)) || hudFirst != 0 {
			t.Errorf("%s: HUD payload ok %v (%d bytes, first %d); DecodePreludeTLV block %d", rr.name, ok, len(hud), hudFirst, block)
		}
		ctl, ctlFirst, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Controller")
		link := wire.LinkControllers(rr.b, rr.lay, rr.pre, ids)
		if !ok || link.PreludeBlock < 0 || !sameSlice(ctl, rr.pre.Payload(rr.b, link.PreludeBlock)) || ctlFirst != 0 {
			t.Errorf("%s: Controller payload ok %v (%d bytes, first %d); LinkControllers block %d", rr.name, ok, len(ctl), ctlFirst, link.PreludeBlock)
		}

		for _, row := range rr.rows {
			c, inLayout := rr.lay.Channel(row.Kind)
			payload, first, ok := rr.pre.ChannelPayload(rr.b, rr.lay, row.Kind)
			if ok != inLayout {
				t.Errorf("%s %s: ok %v, channel in layout %v", rr.name, row.Kind, ok, inLayout)
				continue
			}
			if !ok {
				continue
			}
			if first != row.First {
				t.Errorf("%s %s: first %d, row first %d", rr.name, row.Kind, first, row.First)
			}
			if len(c.Envelopes) > 0 && first > c.Envelopes[0].Tick {
				t.Errorf("%s %s: first %d after the first envelope tick %d", rr.name, row.Kind, first, c.Envelopes[0].Tick)
			}
			if want, pinned := firsts[rr.name][row.Kind]; pinned && first != want {
				t.Errorf("%s %s: first %d, want %d", rr.name, row.Kind, first, want)
			}
			env := uint32(0)
			if len(c.Envelopes) > 0 {
				env = c.Envelopes[0].Tick
			}
			t.Logf("%s %-12s block %5d bytes, first %5d, first envelope %5d", rr.name, row.Kind, len(payload), first, env)
		}

		switch rr.name {
		case "custom_lair_plant_stop.rec":
			if m, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Marker"); !ok || len(m) != 114 || m[0] != 0x02 || m[1] != 0x00 {
				t.Errorf("%s: Marker payload ok %v, %d bytes % x…; want 114 bytes starting 02 00", rr.name, ok, len(m), m[:min(len(m), 2)])
			}
		case "custom_early_plant.rec":
			if m, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "Marker"); !ok || len(m) != 59 {
				t.Errorf("%s: Marker payload ok %v, %d bytes; want 59", rr.name, ok, len(m))
			}
		}

		// No registry, a registry whose row count is not the block count, or a channel absent from
		// the layout: ok false.
		if _, _, ok := rr.pre.WithRegistry(nil).ChannelPayload(rr.b, rr.lay, "HUD"); ok {
			t.Errorf("%s: a payload without a registry", rr.name)
		}
		if _, _, ok := rr.pre.WithRegistry(rr.rows[:len(rr.rows)-1]).ChannelPayload(rr.b, rr.lay, "HUD"); ok {
			t.Errorf("%s: a payload from a registry one row short", rr.name)
		}
		var noHUD wire.Layout
		for _, c := range rr.lay.Channels {
			if wire.ChannelName(c.ID) != "HUD" {
				noHUD.Channels = append(noHUD.Channels, c)
			}
		}
		if _, _, ok := rr.pre.ChannelPayload(rr.b, noHUD, "HUD"); ok {
			t.Errorf("%s: a HUD payload from a layout without a HUD channel", rr.name)
		}
		if _, _, ok := rr.pre.ChannelPayload(rr.b, rr.lay, "NoSuch"); ok {
			t.Errorf("%s: a payload for an unknown channel", rr.name)
		}
	}
}

func TestWithRegistry(t *testing.T) {
	pre := wire.Prelude{Blocks: []wire.PreludeBlock{{0, 1}, {1, 2}}}
	hud, ctl := wire.RegistryRow{Kind: "HUD"}, wire.RegistryRow{Kind: "Controller"}
	if got := pre.WithRegistry([]wire.RegistryRow{hud, ctl}).Registry; len(got) != 2 {
		t.Errorf("two named rows for two blocks: %+v", got)
	}
	for name, rows := range map[string][]wire.RegistryRow{
		"one row short":    {hud},
		"one row too many": {hud, ctl, {Kind: "FX"}},
		"an unnamed kind":  {hud, {}},
		"a kind twice":     {hud, hud},
	} {
		if got := pre.WithRegistry(rows).Registry; got != nil {
			t.Errorf("%s: Registry %+v", name, got)
		}
	}
}

// TestChannelHeaderFreeWord logs, for each channel of each Y11 fixture, whether bytes 33..36 of its
// 45-byte header equal the registry First. It decides nothing that ships: First comes from the
// registry only.
func TestChannelHeaderFreeWord(t *testing.T) {
	equal, total := 0, 0
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		rr := loadRegistryRound(t, path)
		for _, row := range rr.rows {
			c, ok := rr.lay.Channel(row.Kind)
			if !ok {
				continue
			}
			word := binary.LittleEndian.Uint32(rr.b[c.Start+33:])
			total++
			if word == row.First {
				equal++
			}
			t.Logf("%s %-12s header u32 at 33 = %d, registry first = %d", rr.name, row.Kind, word, row.First)
		}
	}
	t.Logf("header u32 at 33 equals the registry first on %d of %d channels", equal, total)
}

func FuzzParseRegistry(f *testing.F) {
	good := validRegistryPrefix().bytes()
	f.Add(good)
	f.Add(good[:len(good)-1])
	p := validRegistryPrefix()
	p.dirSizes = []uint64{1 << 40}
	f.Add(p.bytes())
	f.Add([]byte("dissect\x00"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		rows, ok := wire.ParseRegistry(raw)
		if !ok {
			if rows != nil {
				t.Fatalf("not ok but %d rows", len(rows))
			}
			return
		}
		// Each row came from 25 bytes of input, and there are 1 to 64 of them.
		if len(rows) == 0 || len(rows) > 64 || len(rows)*25 > len(raw) {
			t.Fatalf("%d rows from %d bytes", len(rows), len(raw))
		}
	})
}
