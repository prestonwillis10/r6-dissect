package dissect

// frameSecondsAt returns the seconds since the first frame of the recording at tick, from the
// frame time table (wire.ParseFrameTable) the reader kept. ok is false when the replay has no table
// or the table does not cover tick.
func (r *Reader) frameSecondsAt(tick uint32) (float64, bool) {
	if len(r.frameSeconds) == 0 || tick < r.frameFirst || uint64(tick-r.frameFirst) >= uint64(len(r.frameSeconds)) {
		return 0, false
	}
	return r.frameSeconds[tick-r.frameFirst] - r.frameSeconds[0], true
}
