package dissect

import wire "github.com/redraskal/r6-dissect/dissect/wire"

// fxAssets is this package's own table of FX assets listed in effects.events. The labels ("smoke",
// "explosion", …) are ours, chosen from how each effect behaves on our replays; they are not the
// game's names for these assets, which the replay does not carry. Each row's evidence is measured
// on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954): starts, rounds that have
// one, starts that ended, and the lifetime (end minus start through the frame table) at p10 / p50 /
// p90. TestEffects_Local checks the starts and the 14 s and 6.5 s medians.
var fxAssets = map[wire.FXAsset]string{
	// 340 starts in 42 rounds, 340 ended, 5.58 / 8.99 / 9.02 s. One per reinforcement counter start,
	// 0 to 200 ticks after it; its owner is the new wall (see pairWalls).
	fxWallAsset: "reinforcement",
	// 31 starts in 17 rounds, 28 ended, 13.99 / 14.01 / 14.03 s: a 14 s life.
	{0x17, 0xf4, 0x0c, 0x4a, 0x06, 0x00, 0x00, 0x00}: "smoke",
	// 66 starts in 28 rounds, 64 ended, 6.49 / 6.51 / 6.53 s: a 6.5 s life.
	{0x86, 0x2c, 0x0c, 0x4c, 0x09, 0x00, 0x00, 0x00}: "explosion",
	// 22 starts in 9 rounds, 21 ended, 6.50 / 6.52 / 6.53 s: a 6.5 s life.
	{0xb7, 0xdc, 0x84, 0x8f, 0x10, 0x00, 0x00, 0x00}: "explosion",
	// 20 starts in 15 rounds, 19 ended, 5.00 / 5.01 / 5.03 s: a 5.0 s life.
	{0x17, 0xf8, 0x57, 0x10, 0x03, 0x00, 0x00, 0x00}: "explosion",
	// 117 starts in 30 rounds, 110 ended, 1.82 / 1.86 / 19.84 s: a 1.85 s or a 19.8 s life; what the
	// two lives are is not shown.
	{0xc9, 0x27, 0xcc, 0x09, 0x34, 0x00, 0x00, 0x00}: "fire",
}

// fxWallAsset is the effect that starts on a reinforcement wall as it is placed; its owner is the wall.
var fxWallAsset = wire.FXAsset{0xe9, 0xe0, 0x55, 0x4d, 0x00, 0x00, 0x00, 0x00}

// fxBloodAsset is the blood effect. Its target is the character hit (813 of 813 starts on our rounds
// and fixtures; its owner is null), and the hit player is downed or killed within 1 s after 53.1 % of
// them against 0.7 % at random times. It starts 702 times in our 23 Y11S3 rounds and never in our 19
// Y11S2 rounds. It names no attacker.
var fxBloodAsset = wire.FXAsset{0xd5, 0x6d, 0x41, 0x58, 0x00, 0x00, 0x00, 0x00}

// fxKind returns the table's label for asset a.
func fxKind(a wire.FXAsset) (string, bool) {
	k, ok := fxAssets[a]
	return k, ok
}
