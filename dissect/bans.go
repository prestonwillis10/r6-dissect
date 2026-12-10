package dissect

import "github.com/redraskal/r6-dissect/dissect/wire"

// The HUD ban view model (spec section 4.3). Field ids are in wire byte order; the comment gives the
// number and a name as a label only.
var (
	fieldTeam0Bans     = wire.FieldID{0x56, 0x1e, 0x4c, 0x23} // 0x234C1E56 Team0Bans: reference array, index 0..2
	fieldTeam1Bans     = wire.FieldID{0xe6, 0x37, 0x2c, 0x1e} // 0x1E2C37E6 Team1Bans: reference array, index 0..2
	fieldBanState      = wire.FieldID{0x60, 0x39, 0xd5, 0xb5} // 0xB5D53960 BanState: u32, 0 empty, 3 used
	fieldBanResult     = wire.FieldID{0x32, 0x3d, 0xdc, 0xaa} // 0xAADC3D32 ResultType: u32, 1 banned, 2 no operator
	fieldBanOperator   = wire.FieldID{0xd7, 0xc5, 0xd0, 0x2e} // 0x2ED0C5D7: slot → operator object
	fieldBanIsAttacker = wire.FieldID{0xb3, 0x6f, 0x6a, 0x4a} // 0x4A6A6FB3 IsAttacker: u8, 1 for an attacker
	fieldBanPortrait   = wire.FieldID{0x21, 0x13, 0xa4, 0x79} // 0x79A41321 OperatorPortraitSmall: u64 rolePortrait id
)

const (
	banStateUsed      = 3
	banResultOperator = 1
)

// banWrite is where a write came from: the HUD prelude block, or a stream envelope at tick. seq orders
// writes in token order; 0 means no write.
type banWrite struct {
	seq     int
	prelude bool
	tick    uint32
}

// banTracker follows the HUD ban view model through the prelude and stream tokens. Every rule is
// "latest write wins": a slot's object, a slot's state and result, a slot's operator object and that
// object's side and portrait are each replaced by a later token.
type banTracker struct {
	seen     bool // a list reference was read: the replay has the view model
	seq      int
	slot     [2][3]wire.Handle
	slotSrc  [2][3]banWrite
	state    map[wire.Handle]uint32
	result   map[wire.Handle]uint32
	opOf     map[wire.Handle]wire.Handle
	attacker map[wire.Handle]byte
	portrait map[wire.Handle]uint64
	src      map[wire.Handle]banWrite // latest write of a slot or operator object field
}

func makeBanTracker() *banTracker {
	return &banTracker{
		state:    map[wire.Handle]uint32{},
		result:   map[wire.Handle]uint32{},
		opOf:     map[wire.Handle]wire.Handle{},
		attacker: map[wire.Handle]byte{},
		portrait: map[wire.Handle]uint64{},
		src:      map[wire.Handle]banWrite{},
	}
}

// hud takes one HUD token: the prelude block's tokens first (prelude true, tick 0), then the stream's.
func (b *banTracker) hud(tick uint32, prelude bool, t wire.Token) {
	next := func() banWrite {
		b.seq++
		return banWrite{seq: b.seq, prelude: prelude, tick: tick}
	}
	switch t.Field {
	case fieldTeam0Bans, fieldTeam1Bans:
		if !t.Op.IsRef() || !t.HasIndex || t.Index > 2 || t.Target.IsNull() {
			return
		}
		team := 0
		if t.Field == fieldTeam1Bans {
			team = 1
		}
		b.seen = true
		b.slot[team][t.Index] = t.Target
		b.slotSrc[team][t.Index] = next()
	case fieldBanOperator:
		if !t.Op.IsRef() {
			return
		}
		b.opOf[t.Object] = t.Target
		b.src[t.Object] = next()
	case fieldBanState, fieldBanResult:
		v, ok := t.Uint32()
		if !t.Op.IsValue() || !ok {
			return
		}
		if t.Field == fieldBanState {
			b.state[t.Object] = v
		} else {
			b.result[t.Object] = v
		}
		b.src[t.Object] = next()
	case fieldBanIsAttacker:
		if !t.Op.IsValue() || len(t.Value) != 1 {
			return
		}
		b.attacker[t.Object] = t.Value[0]
		b.src[t.Object] = next()
	case fieldBanPortrait:
		v, ok := t.Uint64()
		if !t.Op.IsValue() || !ok {
			return
		}
		b.portrait[t.Object] = v
		b.src[t.Object] = next()
	}
}

// BanSlot is the latest state of one ban slot that a list reference named.
type BanSlot struct {
	Team, Slot  int      // header team index (the list), position 0..2 in its list
	State       uint32   // 0 empty, 3 used
	Result      uint32   // 1 an operator was banned, 2 used with no operator
	Portrait    uint64   // portrait id of the slot's operator object; 0 when it has none
	Attacker    bool     // the operator object's IsAttacker is 1
	Operator    Operator // operatorByPortrait(Portrait), when HasOperator
	HasOperator bool     //
	Prelude     bool     // the latest write to this slot came from the HUD prelude block
	Tick        uint32   // otherwise, the tick of the stream envelope it came in
}

// Banned reports whether the slot is a ban to list: used, an operator banned, and a portrait.
func (s BanSlot) Banned() bool {
	return s.State == banStateUsed && s.Result == banResultOperator && s.Portrait != 0
}

// slots returns whether the view model was seen and, in team-then-slot order, the slots a list
// reference named. A slot's source is the latest of the writes to its list entry, to its slot object
// and to its operator object.
func (b *banTracker) slots() (seen bool, out []BanSlot) {
	for team := 0; team < 2; team++ {
		for i := 0; i < 3; i++ {
			h := b.slot[team][i]
			if h.IsNull() {
				continue
			}
			s := BanSlot{Team: team, Slot: i, State: b.state[h], Result: b.result[h]}
			w := b.slotSrc[team][i]
			if sw := b.src[h]; sw.seq > w.seq {
				w = sw
			}
			if op, ok := b.opOf[h]; ok && !op.IsNull() {
				s.Portrait = b.portrait[op]
				s.Attacker = b.attacker[op] == 1
				if ow := b.src[op]; ow.seq > w.seq {
					w = ow
				}
			}
			if s.Portrait != 0 {
				s.Operator, s.HasOperator = operatorByPortrait(s.Portrait)
			}
			s.Prelude, s.Tick = w.prelude, w.tick
			out = append(out, s)
		}
	}
	return b.seen, out
}

// BanProbe runs the ban state machine for dissect-lab: feed it the HUD prelude tokens
// (wire.DecodePreludeTLV) and then the stream tokens (wire.DecodeTLV). It is a research surface; the
// round output gets its bans from the reader, not from a probe.
type BanProbe struct{ t *banTracker }

// NewBanProbe returns an empty probe.
func NewBanProbe() *BanProbe { return &BanProbe{t: makeBanTracker()} }

// HUD takes one token; prelude is true for the HUD prelude block's tokens (tick 0).
func (p *BanProbe) HUD(tick uint32, prelude bool, t wire.Token) { p.t.hud(tick, prelude, t) }

// Slots returns whether the ban view model was seen and the latest state of each named slot.
func (p *BanProbe) Slots() (seen bool, slots []BanSlot) { return p.t.slots() }
