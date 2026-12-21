package wire_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"math/rand"
	"path/filepath"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// animField is a value the test writes at an offset from the block's hash.
type animField struct {
	off int
	v   uint32
}

// animLayout is the per-schema offsets the tests write and read.
type animLayout struct {
	schema                       wire.AnimSchema
	length, vars                 int
	loco, lean, gait, aim, blend int
}

var (
	animS2 = animLayout{wire.AnimY11S2, 717, 182, 68, 184, 188, 340, 464}
	animS3 = animLayout{wire.AnimY11S3, 722, 184, 64, 136, 144, 348, 484}
)

// animBlockBytes builds [len u16] and a block of length bytes from the hash: [hash u32][n1 u32]
// [n1 bytes][trailer u32][16 bytes], with n1 = length − 28 and the fields written at their offsets.
func animBlockBytes(hash uint32, length int, n1 uint32, trailer uint32, fields ...animField) []byte {
	b := make([]byte, 2+length)
	binary.LittleEndian.PutUint16(b, uint16(length))
	blk := b[2:]
	binary.LittleEndian.PutUint32(blk, hash)
	binary.LittleEndian.PutUint32(blk[4:], n1)
	for _, f := range fields {
		binary.LittleEndian.PutUint32(blk[f.off:], f.v)
	}
	if t := 8 + int(n1); t+4 <= length {
		binary.LittleEndian.PutUint32(blk[t:], trailer)
	}
	return b
}

// goodAnimBlock is a well-formed block of l with the given fields.
func goodAnimBlock(l animLayout, fields ...animField) []byte {
	return animBlockBytes(uint32(l.schema), l.length, uint32(l.length-28), 16, fields...)
}

func zerosCRC(n int) uint32 { return crc32.ChecksumIEEE(make([]byte, 16*n)) }

func TestFindAnimBlock_Synthetic(t *testing.T) {
	if got := zerosCRC(182); got != uint32(wire.AnimY11S2) || wire.AnimY11S2.String() != "AC52FD93" {
		t.Errorf("CRC-32 of 2,912 zero bytes %08X; AnimY11S2 %08X prints %s, want AC52FD93", got, uint32(wire.AnimY11S2), wire.AnimY11S2)
	}
	if got := zerosCRC(184); got != uint32(wire.AnimY11S3) || wire.AnimY11S3.String() != "0A010524" {
		t.Errorf("CRC-32 of 2,944 zero bytes %08X; AnimY11S3 %08X prints %s, want 0A010524", got, uint32(wire.AnimY11S3), wire.AnimY11S3)
	}

	junk := bytes.Repeat([]byte{0xEE}, 37)
	p := concat(junk, goodAnimBlock(animS3))
	b, ok := wire.FindAnimBlock(p)
	if want := (wire.AnimBlock{Offset: 39, Len: 722, Vars: 184, Schema: wire.AnimY11S3}); !ok || b != want {
		t.Fatalf("found %+v, %v; want %+v, true", b, ok, want)
	}
	if got, ok := wire.FindAnimBlock(concat(p, junk)); !ok || got.Offset != 39 {
		t.Errorf("with a tail: %+v, %v", got, ok)
	}
	if got, ok := wire.FindAnimBlock(concat(p, goodAnimBlock(animS2))); !ok || got.Offset != 39 || got.Schema != wire.AnimY11S3 {
		t.Errorf("two blocks: %+v, %v; want the first", got, ok)
	}

	good := []struct {
		name string
		data []byte
		want wire.AnimBlock
	}{
		{"length prefix begins the payload", goodAnimBlock(animS2),
			wire.AnimBlock{Offset: 2, Len: 717, Vars: 182, Schema: wire.AnimY11S2}},
		{"minimum length fills the payload", animBlockBytes(zerosCRC(1), 100, 72, 16),
			wire.AnimBlock{Offset: 2, Len: 100, Vars: 1, Schema: wire.AnimSchema(zerosCRC(1))}},
		{"maximum variable count", animBlockBytes(zerosCRC(512), 722, 694, 16),
			wire.AnimBlock{Offset: 2, Len: 722, Vars: 512, Schema: wire.AnimSchema(zerosCRC(512))}},
	}
	for _, tc := range good {
		if got, ok := wire.FindAnimBlock(tc.data); !ok || got != tc.want {
			t.Errorf("%s: found %+v, %v; want %+v, true", tc.name, got, ok, tc.want)
		}
	}

	long := goodAnimBlockN(723) // a consistent 723-byte block
	bad := []struct {
		name string
		p    []byte
	}{
		{"n1 one more", concat(junk, animBlockBytes(uint32(wire.AnimY11S3), 722, 695, 16))},
		{"n1 one less", concat(junk, animBlockBytes(uint32(wire.AnimY11S3), 722, 693, 16))},
		{"trailer 17", concat(junk, animBlockBytes(uint32(wire.AnimY11S3), 722, 694, 17))},
		{"len one past the payload", concat(junk, long[:len(long)-1])},
		{"hash not in the table", concat(junk, animBlockBytes(0xDEADBEEF, 722, 694, 16))},
		{"len 99", concat(junk, animBlockBytes(zerosCRC(1), 99, 71, 16))},
		{"empty", nil},
		{"header only", concat(junk, goodAnimBlock(animS3)[:12])},
	}
	for _, tc := range bad {
		if got, ok := wire.FindAnimBlock(tc.p); ok {
			t.Errorf("%s: found %+v", tc.name, got)
		}
	}

	n179 := animBlockBytes(zerosCRC(179), 717, 689, 16)
	got, ok := wire.FindAnimBlock(concat(junk, n179))
	if !ok || got.Vars != 179 || got.Offset != 39 || got.Len != 717 {
		t.Fatalf("N-179 block: %+v, %v", got, ok)
	}
	if s, ok := wire.ReadAnimState(concat(junk, n179), got); ok {
		t.Errorf("N-179 block read as %+v", s)
	}
}

// goodAnimBlockN is a well-formed Y11S3-hash block of length bytes.
func goodAnimBlockN(length int) []byte {
	return animBlockBytes(uint32(wire.AnimY11S3), length, uint32(length-28), 16)
}

// animFields writes a distinct value at every offset ReadAnimState reads.
func animFields(l animLayout, death, stance, class, side, zone, loco, gait, aim uint32, lean, blend float32) []animField {
	return []animField{
		{16, death}, {28, stance}, {44, class}, {56, side}, {60, zone},
		{l.loco, loco}, {l.lean, math.Float32bits(lean)}, {l.gait, gait}, {l.aim, aim}, {l.blend, math.Float32bits(blend)},
	}
}

func TestReadAnimState_Synthetic(t *testing.T) {
	for _, l := range []animLayout{animS2, animS3} {
		p := concat([]byte{0xC0, 0x1F, 1, 2, 3}, goodAnimBlock(l, animFields(l, 3, 2, 9, 4, 17, 5, 4, 1, -90, 0.25)...))
		b, ok := wire.FindAnimBlock(p)
		if !ok || b.Schema != l.schema {
			t.Fatalf("%s: block %+v, %v", l.schema, b, ok)
		}
		s, ok := wire.ReadAnimState(p, b)
		want := wire.AnimState{Schema: l.schema, Lean: -90, AimBlend: 0.25, Aim: true,
			DeathWord: 3, Stance: 2, Locomotion: 5, Gait: 4, DamageClass: 9, HitSide: 4, HitZone: 17}
		if !ok || s != want {
			t.Errorf("%s: read %+v, %v; want %+v", l.schema, s, ok, want)
		}
		if s.Dead() || s.Downed() {
			t.Errorf("%s: locomotion 5 is dead %v, downed %v", l.schema, s.Dead(), s.Downed())
		}

		// Each schema reads its own offsets: a Y11S2 block's locomotion is not at the Y11S3 offset.
		other := animS3
		if l == animS3 {
			other = animS2
		}
		q := concat([]byte{0}, goodAnimBlock(l, animField{other.loco, 6}, animField{16, 256}))
		if s, ok := wire.ReadAnimState(q, mustFind(t, q)); !ok || s.Locomotion != 0 || s.Dead() {
			t.Errorf("%s: locomotion written at the other schema's offset read as %+v", l.schema, s)
		}

		// A block whose length is not its schema's is not read.
		wrongLen := concat([]byte{0}, animBlockBytes(uint32(l.schema), l.length+4, uint32(l.length+4-28), 16))
		if s, ok := wire.ReadAnimState(wrongLen, mustFind(t, wrongLen)); ok {
			t.Errorf("%s: a %d-byte block read as %+v", l.schema, l.length+4, s)
		}
		// A block that does not lie in p, or whose bytes are not its schema's hash, is not read.
		if s, ok := wire.ReadAnimState(p[:len(p)-1], b); ok {
			t.Errorf("%s: a block one byte past the payload read as %+v", l.schema, s)
		}
		for name, fake := range map[string]wire.AnimBlock{
			"negative":       {Offset: -1, Len: b.Len, Vars: b.Vars, Schema: b.Schema},
			"not the hash":   {Offset: b.Offset - 1, Len: b.Len, Vars: b.Vars, Schema: b.Schema},
			"other schema":   {Offset: b.Offset, Len: b.Len, Vars: b.Vars, Schema: other.schema},
			"zero":           {},
			"vars not its N": {Offset: b.Offset, Len: b.Len, Vars: b.Vars + 1, Schema: b.Schema},
		} {
			if s, ok := wire.ReadAnimState(p, fake); ok {
				t.Errorf("%s: %s read as %+v", l.schema, name, s)
			}
		}
	}

	for _, tc := range []struct {
		loco, death  uint32
		dead, downed bool
	}{
		{6, 256, true, false},
		{6, 0, false, false},
		{0, 256, false, false},
		{6, 257, false, false},
		{7, 0, false, true},
		{7, 256, false, true},
		{0, 0, false, false},
	} {
		s := wire.AnimState{Locomotion: tc.loco, DeathWord: tc.death}
		if s.Dead() != tc.dead || s.Downed() != tc.downed {
			t.Errorf("locomotion %d death word %d: dead %v downed %v, want %v %v", tc.loco, tc.death, s.Dead(), s.Downed(), tc.dead, tc.downed)
		}
	}
}

func mustFind(t *testing.T, p []byte) wire.AnimBlock {
	t.Helper()
	b, ok := wire.FindAnimBlock(p)
	if !ok {
		t.Fatal("block not found")
	}
	return b
}

// animFixture is a Y11 fixture's season schema and the figures measured on it.
type animFixture struct {
	schema       wire.AnimSchema
	charUpdates  int // tag-60 updates of character handles; 0 when not pinned
	charBlocks   int
	nonCharBlock int // blocks in non-character updates
	nonCharTotal int // non-character updates; 0 when not pinned
}

var animFixtures = map[string]animFixture{
	"Y11S2/custom_early_plant.rec":     {schema: wire.AnimY11S2},
	"Y11S2/custom_solid_snake.rec":     {schema: wire.AnimY11S2, nonCharBlock: 7, nonCharTotal: 78065},
	"Y11S3/custom_clubhouse_short.rec": {schema: wire.AnimY11S3},
	"Y11S3/custom_fortress_plant.rec":  {schema: wire.AnimY11S3},
	"Y11S3/custom_lair_plant_stop.rec": {schema: wire.AnimY11S3, charUpdates: 39525, charBlocks: 39515},
}

// animUpdates returns the payloads of the round's tag-60 Entity updates, split into those of the
// characters the Controller channel gives a header player and the others.
func animUpdates(t *testing.T, path string) (chars, others [][]byte) {
	t.Helper()
	ids, b := controllerAccounts(t, path)
	l, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	pre, ok := wire.ParsePrelude(b)
	if !ok {
		t.Fatal("no prelude")
	}
	link := wire.LinkControllers(b, l, pre, ids)
	if len(link.Characters) == 0 {
		t.Fatal("no character linked")
	}
	if _, err := wire.DecodeMovement(b, l, func(g wire.Group) error {
		for _, r := range g.Records {
			if r.Tag[0] != 0x60 {
				continue
			}
			if _, ok := link.Characters[r.Entity]; ok {
				chars = append(chars, r.Payload)
			} else {
				others = append(others, r.Payload)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return chars, others
}

// plausible reports whether the stance and lean are in their observed sets.
func plausible(stance uint32, lean float32) bool {
	return stance <= 2 && (lean == -90 || lean == 0 || lean == 90)
}

// TestReadAnimState_Fixtures checks the block on every committed Y11 fixture (contract rules 5–7):
// at least 99.9 % of the character updates hold a block of the season's schema, every one reads with
// stance, lean and gait in their observed sets, and non-character updates almost never hold one.
// Controls: the same fields read one byte later, and the payload shuffled, score far below.
func TestReadAnimState_Fixtures(t *testing.T) {
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		key := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		fx, ok := animFixtures[key]
		if !ok {
			t.Errorf("%s: no expectation for this fixture", key)
			continue
		}
		t.Run(key, func(t *testing.T) {
			lay := animS2
			if fx.schema == wire.AnimY11S3 {
				lay = animS3
			}
			chars, others := animUpdates(t, path)
			var blocks, wrongSchema, read, implausible, shiftAny, nonZero, shiftPlausible, shuffled int
			rng := rand.New(rand.NewSource(103))
			for _, p := range chars {
				b, ok := wire.FindAnimBlock(p)
				if !ok {
					continue
				}
				blocks++
				if b.Schema != fx.schema {
					wrongSchema++
					continue
				}
				s, ok := wire.ReadAnimState(p, b)
				if !ok {
					continue
				}
				read++
				if !plausible(s.Stance, s.Lean) || s.Gait > 5 || s.AimBlend < 0 || s.AimBlend > 1 {
					implausible++
				}
				// Control: the same fields read one byte later. A zero word reads as zero at any
				// offset, so the control scores the samples whose stance or lean is not zero, on
				// which the real read is in the observed sets by the check above.
				st := binary.LittleEndian.Uint32(p[b.Offset+28+1:])
				ln := math.Float32frombits(binary.LittleEndian.Uint32(p[b.Offset+lay.lean+1:]))
				if plausible(st, ln) {
					shiftAny++
				}
				if s.Stance != 0 || s.Lean != 0 {
					nonZero++
					if plausible(st, ln) && (st != 0 || ln != 0) {
						shiftPlausible++
					}
				}
				// Control: the payload's bytes shuffled.
				q := bytes.Clone(p)
				rng.Shuffle(len(q), func(i, j int) { q[i], q[j] = q[j], q[i] })
				if _, ok := wire.FindAnimBlock(q); ok {
					shuffled++
				}
			}
			var nonChar int
			for _, p := range others {
				if _, ok := wire.FindAnimBlock(p); ok {
					nonChar++
				}
			}
			t.Logf("character updates %d, blocks %d (%.3f%%), other schema %d, read %d, implausible %d; one byte later: in the sets %.2f%% of all, non-zero and in the sets %.2f%% of %d non-zero; shuffled found %d; non-character blocks %d of %d",
				len(chars), blocks, pct(blocks, len(chars)), wrongSchema, read, implausible, pct(shiftAny, read), pct(shiftPlausible, nonZero), nonZero, shuffled, nonChar, len(others))

			if len(chars) == 0 || pct(read, len(chars)) < 99.9 {
				t.Errorf("%d of %d character updates hold a readable %s block, want ≥ 99.9%%", read, len(chars), fx.schema)
			}
			if wrongSchema != 0 || read != blocks {
				t.Errorf("%d blocks of another schema; %d of %d blocks read", wrongSchema, read, blocks)
			}
			if implausible != 0 {
				t.Errorf("%d samples outside the observed stance, lean, gait or blend sets", implausible)
			}
			if fx.charUpdates != 0 && (len(chars) != fx.charUpdates || blocks != fx.charBlocks) {
				t.Errorf("blocks in %d of %d character updates, want %d of %d", blocks, len(chars), fx.charBlocks, fx.charUpdates)
			}
			if fx.nonCharTotal != 0 && len(others) != fx.nonCharTotal {
				t.Errorf("%d non-character updates, want %d", len(others), fx.nonCharTotal)
			}
			if nonChar != fx.nonCharBlock {
				t.Errorf("%d blocks in non-character updates, want %d", nonChar, fx.nonCharBlock)
			}
			if pct(nonChar, len(others)) > 0.02 {
				t.Errorf("non-character blocks %.4f%%, want ≤ 0.02%%", pct(nonChar, len(others)))
			}
			if nonZero == 0 || pct(shiftPlausible, nonZero) >= 5 {
				t.Errorf("one byte later: %d of %d non-zero samples read a non-zero value in the sets, want < 5%%", shiftPlausible, nonZero)
			}
			if shuffled != 0 {
				t.Errorf("a block found in %d shuffled payloads", shuffled)
			}
		})
	}
}

func FuzzFindAnimBlock(f *testing.F) {
	f.Add(concat(bytes.Repeat([]byte{0xEE}, 37), goodAnimBlock(animS3)))
	f.Add(goodAnimBlock(animS2))
	f.Add(animBlockBytes(zerosCRC(179), 717, 689, 16))
	f.Add([]byte{0xC0, 0x1F})
	f.Fuzz(func(t *testing.T, p []byte) {
		b, ok := wire.FindAnimBlock(p)
		if !ok {
			return
		}
		if b.Offset < 2 || b.Len < 100 || b.Offset+b.Len > len(p) || b.Vars < 1 || b.Vars > 512 {
			t.Fatalf("block %+v outside a %d-byte payload", b, len(p))
		}
		if uint32(b.Schema) != binary.LittleEndian.Uint32(p[b.Offset:]) || int(binary.LittleEndian.Uint16(p[b.Offset-2:])) != b.Len ||
			uint32(b.Schema) != zerosCRC(b.Vars) {
			t.Fatalf("block %+v does not match its header", b)
		}
		if s, ok := wire.ReadAnimState(p, b); ok && s.Schema != b.Schema {
			t.Fatalf("read schema %s from a %s block", s.Schema, b.Schema)
		}
	})
}

func FuzzReadAnimState(f *testing.F) {
	p := concat([]byte{0}, goodAnimBlock(animS2))
	f.Add(p, 3, 717, 182, uint32(wire.AnimY11S2))
	f.Add(p, 3, 722, 184, uint32(wire.AnimY11S3))
	f.Add(p, -5, 717, 182, uint32(wire.AnimY11S2))
	f.Add(p, 1<<30, 1<<30, 182, uint32(wire.AnimY11S2))
	f.Add([]byte{}, 0, 0, 0, uint32(0))
	f.Fuzz(func(t *testing.T, p []byte, off, ln, vars int, schema uint32) {
		b := wire.AnimBlock{Offset: off, Len: ln, Vars: vars, Schema: wire.AnimSchema(schema)}
		s, ok := wire.ReadAnimState(p, b)
		if !ok {
			if s != (wire.AnimState{}) {
				t.Fatalf("rejected block returned %+v", s)
			}
			return
		}
		if s.Schema != wire.AnimY11S2 && s.Schema != wire.AnimY11S3 {
			t.Fatalf("read schema %s", s.Schema)
		}
		if off < 0 || off+ln > len(p) {
			t.Fatalf("read a block %+v outside a %d-byte payload", b, len(p))
		}
	})
}
