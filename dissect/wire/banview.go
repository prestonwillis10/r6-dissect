// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestBanView_Fixtures.

package wire

// The HUD ban view model. Field ids are in wire byte order; the comment gives the number and a
// name as a label only.
var (
	fieldBanList0      = FieldID{0x56, 0x1e, 0x4c, 0x23} // 0x234C1E56 Team0Bans: reference array, index 0..2
	fieldBanList1      = FieldID{0xe6, 0x37, 0x2c, 0x1e} // 0x1E2C37E6 Team1Bans: reference array, index 0..2
	fieldBanState      = FieldID{0x60, 0x39, 0xd5, 0xb5} // 0xB5D53960 BanState: u32, 0 empty, 3 used
	fieldBanResult     = FieldID{0x32, 0x3d, 0xdc, 0xaa} // 0xAADC3D32 ResultType: u32, 1 banned, 2 no operator
	fieldBanOperator   = FieldID{0xd7, 0xc5, 0xd0, 0x2e} // 0x2ED0C5D7: slot → operator object
	fieldBanIsAttacker = FieldID{0xb3, 0x6f, 0x6a, 0x4a} // 0x4A6A6FB3 IsAttacker: u8
	fieldBanPortrait   = FieldID{0x21, 0x13, 0xa4, 0x79} // 0x79A41321 OperatorPortraitSmall: u64
)

const (
	banStateUsed      = 3
	banResultOperator = 1
)

// banWrite is where a write came from: the HUD prelude block, or a stream envelope at tick. seq
// orders writes in token order; 0 means no write.
type banWrite struct {
	seq     int
	prelude bool
	tick    uint32
}

// BanView follows the HUD ban view model through the HUD prelude tokens and then the stream
// tokens. Two reference arrays (list 0 and list 1, index 0..2) point at slot objects; a slot has a
// state, a result and a reference to an operator object, which has an is-attacker byte and a portrait
// id (the id space of the header's rolePortrait). Every rule is "latest write wins": a list entry, a
// slot's state, result and operator reference, and an operator object's is-attacker byte and
// portrait are each replaced by a later token. A null operator reference clears the slot's operator.
type BanView struct {
	seen     bool // a list reference was read: the replay has the view model
	seq      int
	slot     [2][3]Handle
	slotSrc  [2][3]banWrite
	state    map[Handle]uint32
	result   map[Handle]uint32
	opOf     map[Handle]Handle
	attacker map[Handle]byte
	portrait map[Handle]uint64
	src      map[Handle]banWrite // latest write to a tracked field of a slot or operator object
}

// NewBanView returns a view with nothing observed.
func NewBanView() *BanView {
	return &BanView{
		state:    map[Handle]uint32{},
		result:   map[Handle]uint32{},
		opOf:     map[Handle]Handle{},
		attacker: map[Handle]byte{},
		portrait: map[Handle]uint64{},
		src:      map[Handle]banWrite{},
	}
}

// Observe takes one HUD token: the prelude block's tokens first (prelude true, tick 0), then the
// stream's in buffer order. Tokens of other fields, and tokens of a ban field with the wrong op or
// value length, are ignored. A list token is used only when it is a reference with an index 0..2
// and a non-null target.
func (v *BanView) Observe(tick uint32, prelude bool, t Token) {
	next := func() banWrite {
		v.seq++
		return banWrite{seq: v.seq, prelude: prelude, tick: tick}
	}
	switch t.Field {
	case fieldBanList0, fieldBanList1:
		if !t.Op.IsRef() || !t.HasIndex || t.Index > 2 || t.Target.IsNull() {
			return
		}
		list := 0
		if t.Field == fieldBanList1 {
			list = 1
		}
		v.seen = true
		v.slot[list][t.Index] = t.Target
		v.slotSrc[list][t.Index] = next()
	case fieldBanOperator:
		if !t.Op.IsRef() {
			return
		}
		v.opOf[t.Object] = t.Target
		v.src[t.Object] = next()
	case fieldBanState, fieldBanResult:
		u, ok := t.Uint32()
		if !t.Op.IsValue() || !ok {
			return
		}
		if t.Field == fieldBanState {
			v.state[t.Object] = u
		} else {
			v.result[t.Object] = u
		}
		v.src[t.Object] = next()
	case fieldBanIsAttacker:
		if !t.Op.IsValue() || len(t.Value) != 1 {
			return
		}
		v.attacker[t.Object] = t.Value[0]
		v.src[t.Object] = next()
	case fieldBanPortrait:
		u, ok := t.Uint64()
		if !t.Op.IsValue() || !ok {
			return
		}
		v.portrait[t.Object] = u
		v.src[t.Object] = next()
	}
}

// BanSlot is the latest state of one slot that a list reference named.
type BanSlot struct {
	List, Slot   int    // the list (0 or 1) and the position 0..2 in it
	State        uint32 // 0 empty, 3 used
	Result       uint32 // 1 an operator was banned, 2 used with no operator
	Portrait     uint64 // portrait id of the slot's operator object; 0 when it has none
	Attacker     bool   // the operator object's is-attacker byte is 1
	AttackerSeen bool   // the operator object's is-attacker byte was written
	Prelude      bool   // the latest write to this slot came from the HUD prelude block
	Tick         uint32 // otherwise, the tick of the stream envelope it came in
}

// Banned reports whether the slot holds a ban: used, an operator banned, and a portrait.
func (s BanSlot) Banned() bool {
	return s.State == banStateUsed && s.Result == banResultOperator && s.Portrait != 0
}

// Slots returns whether the view model was seen and, list 0 then list 1 and slot 0..2, the slots a
// list reference named. A slot's source is the latest of the writes to its list entry, its slot
// object and its operator object.
func (v *BanView) Slots() (seen bool, slots []BanSlot) {
	for list := 0; list < 2; list++ {
		for i := 0; i < 3; i++ {
			h := v.slot[list][i]
			if h.IsNull() {
				continue
			}
			s := BanSlot{List: list, Slot: i, State: v.state[h], Result: v.result[h]}
			w := v.slotSrc[list][i]
			if sw := v.src[h]; sw.seq > w.seq {
				w = sw
			}
			if op := v.opOf[h]; !op.IsNull() {
				s.Portrait = v.portrait[op]
				a, ok := v.attacker[op]
				s.Attacker, s.AttackerSeen = a == 1, ok
				if ow := v.src[op]; ow.seq > w.seq {
					w = ow
				}
			}
			s.Prelude, s.Tick = w.prelude, w.tick
			slots = append(slots, s)
		}
	}
	return v.seen, slots
}
