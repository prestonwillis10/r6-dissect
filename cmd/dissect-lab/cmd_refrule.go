package main

import "github.com/redraskal/r6-dissect/dissect/wire"

func init() { register("refrule", (*lab).refrule) }

// refRuleLine is the result of refrule: which object an unnamed value token after a reference op
// belongs to. The target rule makes the reference target the current object. The owner rule
// keeps the reference owner as the current object. For each rule, fieldsMultiClass* counts
// the fields whose tokens land on objects of more than one class (wire.Graph.Class).
// A lower count favors that rule.
type refRuleLine struct {
	TokensAfterRef         int    `json:"tokensAfterRef"`         // unnamed value tokens after a reference op in their block
	TokensDiffer           int    `json:"tokensDiffer"`           // of those, the ones whose object differs between the rules
	FieldsTarget           int    `json:"fieldsTarget"`           // fields with at least one classed object, target rule
	FieldsOwner            int    `json:"fieldsOwner"`            // the same, owner rule
	FieldsMultiClassTarget int    `json:"fieldsMultiClassTarget"` // fields on more than one class, target rule
	FieldsMultiClassOwner  int    `json:"fieldsMultiClassOwner"`  // the same, owner rule
	Supported              string `json:"supported"`              // "target", "owner" or "tie"
}

// refrule measures the reference-op receiver rule over the HUD prelude block and the HUD stream.
func (l *lab) refrule(args []string) error {
	path, err := l.parse("refrule", args, nil)
	if err != nil {
		return err
	}
	b, lay, err := loadLayout(path)
	if err != nil {
		return err
	}
	blocks := hudBlocks(b, lay)
	g := wire.NewGraph()
	for _, blk := range blocks {
		_ = wire.DecodeBlock(b, blk, func(t wire.Token) error { g.Add(0, t); return nil }) // errors: the block's tokens up to the error still count
	}
	type hit struct {
		field         wire.FieldID
		target, owner wire.Handle
	}
	var hits []hit
	for _, blk := range blocks {
		var target, owner wire.Handle
		afterRef := false
		_ = wire.DecodeBlock(b, blk, func(t wire.Token) error {
			switch {
			case t.Op == wire.OpBatch, t.Op == wire.OpValueNamed, t.Op == wire.OpValueNamedIndexed:
				target, owner, afterRef = t.Object, t.Object, false
			case t.Op.IsRef():
				if t.Op == wire.OpRefNamed || t.Op == wire.OpRefNamedIndexed {
					target, owner = t.Object, t.Object
				}
				if !t.Target.IsNull() {
					target = t.Target
				}
				afterRef = true
			case afterRef: // OpValue, OpValueIndexed: no explicit receiver
				hits = append(hits, hit{t.Field, target, owner})
			}
			return nil
		})
	}
	ln := refRuleLine{TokensAfterRef: len(hits)}
	byTarget := map[wire.FieldID]map[wire.ClassID]bool{}
	byOwner := map[wire.FieldID]map[wire.ClassID]bool{}
	add := func(m map[wire.FieldID]map[wire.ClassID]bool, f wire.FieldID, h wire.Handle) {
		c, ok := g.Class(h)
		if !ok {
			return
		}
		if m[f] == nil {
			m[f] = map[wire.ClassID]bool{}
		}
		m[f][c] = true
	}
	for _, h := range hits {
		if h.target != h.owner {
			ln.TokensDiffer++
		}
		add(byTarget, h.field, h.target)
		add(byOwner, h.field, h.owner)
	}
	multi := func(m map[wire.FieldID]map[wire.ClassID]bool) (n int) {
		for _, cs := range m {
			if len(cs) > 1 {
				n++
			}
		}
		return n
	}
	ln.FieldsTarget, ln.FieldsOwner = len(byTarget), len(byOwner)
	ln.FieldsMultiClassTarget, ln.FieldsMultiClassOwner = multi(byTarget), multi(byOwner)
	switch {
	case ln.FieldsMultiClassTarget < ln.FieldsMultiClassOwner:
		ln.Supported = "target"
	case ln.FieldsMultiClassOwner < ln.FieldsMultiClassTarget:
		ln.Supported = "owner"
	default:
		ln.Supported = "tie"
	}
	return l.emit(ln)
}

// hudBlocks returns the TLV blocks of the HUD prelude block (when the buffer has one) and of every
// TLV envelope, in buffer order. A payload that breaks the slot grammar contributes the blocks
// before the break, as wire.DecodeTLV does.
func hudBlocks(b []byte, lay wire.Layout) []wire.Block {
	var out []wire.Block
	if pre, ok := wire.ParsePrelude(b); ok {
		if i, _, ok := wire.DecodePreludeTLV(b, pre, nil); ok {
			pb := pre.Blocks[i]
			bs, _ := wire.Blocks(wire.Envelope{Start: pb.Start - 12, End: pb.End, Payload: pre.Payload(b, i)})
			out = append(out, bs...)
		}
	}
	for _, c := range lay.ChannelsOf(wire.PayloadTLV) {
		for _, e := range c.Envelopes {
			bs, _ := wire.Blocks(e)
			out = append(out, bs...)
		}
	}
	return out
}
