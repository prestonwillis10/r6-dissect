package dissect

import (
	"sort"
	"strings"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(37, true, newRoomTracker) }

// HUD ids the room names are read from. Their names are not confirmed (decision 1 of the rec-extract
// design), so they stay numbers named by role: the field by which a PlayerViewModel object, and the
// object of the device the player looks through, reference a location object (class 41360CE6); the
// PlayerViewModel field that references that device object (class D135E272); and the location
// object's text, the room name the HUD shows ("" when it shows none). The text field is the one the
// spawn tracker reads on vote objects (fieldVoteValue); the chain below keeps the two apart.
var (
	fieldLocation = wire.FieldID{0x9d, 0xeb, 0xe8, 0xa7} // 9DEBE8A7
	fieldDevice   = wire.FieldID{0xfb, 0x2c, 0xe4, 0x69} // FB2CE469
	fieldRoomName = wire.FieldID{0xaf, 0x98, 0x99, 0xca} // AF9899CA
)

// Where a room name was shown: the TimelineRoomChange.Via values.
const (
	viaBody   = "body"
	viaDevice = "device"
)

// roomLinks is what the tracker needs from section 02; *hudPlayers satisfies it.
type roomLinks interface {
	graph() *wire.Graph
	playerObject(i int) (wire.Handle, bool)
}

// roomWrite is one index-0 AF9899CA text set, and the chain it resolved to when it was written.
type roomWrite struct {
	tick     uint32 // 0 for the prelude
	obj      wire.Handle
	value    []byte // the token's value; aliases the buffer it was decoded from (for roomTrackerHook)
	at       int    // offset of value in that buffer (for roomTrackerHook)
	room     string // roomName of the token
	resolved bool   // obj was a player's body or device location object
	player   int    // header index, when resolved
	device   bool   // the device chain, when resolved
}

// roomTracker lists, per player, each change of the room name the HUD shows for the player's body
// and for the device the player looks through (Y11S2; Y11S3 writes only empty names). A name is
// taken only through the exact chains
//
//	body:   PlayerViewModel -fieldLocation-> location object
//	device: PlayerViewModel -fieldDevice-> object -fieldLocation-> location object
//
// resolved when the name is written (for the prelude block, when the block ends). Timeline-only
// (order 37).
type roomTracker struct {
	links   roomLinks
	players int
	pass    *wirePass // nil in tests that pass links directly
	writes  []roomWrite
}

// roomTrackerHook, when set (tests only), sees each room tracker in finish.
var roomTrackerHook func(*roomTracker)

// newRoomTracker is inert when p.players is nil.
func newRoomTracker(p *wirePass) wireTracker {
	if p.players == nil {
		return inertTracker{}
	}
	t := newRoomTrackerWith(p.players, len(p.r.Header.Players))
	t.pass = p
	return t
}

func newRoomTrackerWith(l roomLinks, players int) *roomTracker {
	return &roomTracker{links: l, players: players}
}

// discarded reports whether the HUD players tracker panicked, which leaves its binding half-built.
func (t *roomTracker) discarded() bool { return t.pass != nil && t.pass.players == nil }

func (t *roomTracker) hud(tick uint32, prelude bool, tok wire.Token) {
	name, ok := roomName(tok)
	if !ok || t.discarded() {
		return
	}
	w := roomWrite{tick: tick, obj: tok.Object, value: tok.Value, at: valueOffset(tok), room: name}
	if prelude {
		w.tick = 0 // resolved in preludeDone
	} else {
		w.player, w.device, w.resolved = t.resolve(tok.Object)
	}
	t.writes = append(t.writes, w)
}

// preludeDone resolves the names of the prelude block. The block is one snapshot at tick 0 that
// writes each player's location objects and names before the player's account id, so its names
// resolve through the binding the whole block makes (as hudPlayers.boundFromPrelude counts it).
func (t *roomTracker) preludeDone(*wirePass) {
	if t.discarded() {
		return
	}
	for i := range t.writes {
		w := &t.writes[i]
		w.player, w.device, w.resolved = t.resolve(w.obj)
	}
}

// valueOffset returns the offset of an op-26 or op-27 token's value in the buffer it was decoded from.
func valueOffset(tok wire.Token) int {
	n := 1 + 4 + 4 + 1 // op, field, index, length
	if tok.Op == wire.OpValueNamedIndexed {
		n += 8
	}
	return tok.Offset + n
}

// resolve returns the player and the chain a location object belongs to now.
func (t *roomTracker) resolve(loc wire.Handle) (player int, device bool, ok bool) {
	g := t.links.graph()
	e, ok := g.Parent(loc)
	if !ok || e.Field != fieldLocation {
		return 0, false, false
	}
	if i, ok := t.playerOwning(e.Owner); ok {
		return i, false, true
	}
	d, ok := g.Parent(e.Owner)
	if !ok || d.Field != fieldDevice {
		return 0, false, false
	}
	if i, ok := t.playerOwning(d.Owner); ok {
		return i, true, true
	}
	return 0, false, false
}

// playerOwning returns the header index whose PlayerViewModel object is obj.
func (t *roomTracker) playerOwning(obj wire.Handle) (int, bool) {
	for i := 0; i < t.players; i++ {
		if o, ok := t.links.playerObject(i); ok && o == obj {
			return i, true
		}
	}
	return 0, false
}

// roomName returns the text of an index-0 AF9899CA set (op 26 or 27); false for any other token.
// Bytes that are not UTF-8 become U+FFFD; the text is otherwise kept as written.
func roomName(tok wire.Token) (string, bool) {
	if tok.Op != wire.OpValueIndexed && tok.Op != wire.OpValueNamedIndexed ||
		tok.Field != fieldRoomName || !tok.HasIndex || tok.Index != 0 {
		return "", false
	}
	return strings.ToValidUTF8(string(tok.Value), "\uFFFD"), true
}

func (t *roomTracker) finish(p *wirePass) {
	if roomTrackerHook != nil {
		roomTrackerHook(t)
	}
	if p.tl == nil || t.discarded() {
		return
	}
	names := make([]string, len(p.r.Header.Players))
	for i, pl := range p.r.Header.Players {
		names[i] = pl.Username
	}
	if ch := t.changes(names, p.r.frameSecondsAt); len(ch) > 0 {
		p.tl.Rooms = &TimelineRooms{Changes: ch}
	}
}

// changes returns the room changes: per player and chain, the names in the order written, without
// the empty names before the first non-empty one and without a name equal to the one before it;
// then sorted by tick, header index, body before device. An empty name after a non-empty one is
// kept: the HUD stopped showing a room. With no non-empty name the list is empty.
func (t *roomTracker) changes(usernames []string, secondsAt func(uint32) (float64, bool)) []TimelineRoomChange {
	type chain struct {
		player int
		device bool
	}
	last := map[chain]string{}
	var kept []roomWrite
	for _, s := range t.writes {
		if !s.resolved {
			continue
		}
		c := chain{s.player, s.device}
		prev, seen := last[c]
		if (!seen && s.room == "") || (seen && s.room == prev) {
			continue
		}
		last[c] = s.room
		kept = append(kept, s)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if a.tick != b.tick {
			return a.tick < b.tick
		}
		if a.player != b.player {
			return a.player < b.player
		}
		return !a.device && b.device
	})
	out := make([]TimelineRoomChange, 0, len(kept))
	for _, s := range kept {
		c := TimelineRoomChange{Tick: s.tick, Room: s.room, Via: viaBody, Status: "observed"}
		if s.device {
			c.Via = viaDevice
		}
		if s.player < len(usernames) {
			c.Player = usernames[s.player]
		}
		if sec, ok := secondsAt(s.tick); ok {
			c.TimeSeconds = &sec
		}
		out = append(out, c)
	}
	return out
}
