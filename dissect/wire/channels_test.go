package wire_test

import (
	"encoding/binary"
	"hash/crc32"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func TestChannelName(t *testing.T) {
	for _, name := range []string{"Entity", "Sound", "FX", "HUD", "Controller", "Decal", "Marker", "Timeline", "World", "CameraEffect", "Deferred"} {
		var id [8]byte
		binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte(name+"Channel")))
		id[5] = 0x7f // the upper four bytes do not take part
		if got := wire.ChannelName(id); got != name {
			t.Errorf("ChannelName(%x) = %q, want %q", id, got, name)
		}
	}
	if got := wire.ChannelName([8]byte{0xa9, 0x8f, 0xdd, 0x0b}); got != "HUD" {
		t.Errorf("a9 8f dd 0b = %q, want HUD", got)
	}
	if got := wire.ChannelName([8]byte{1, 2, 3, 4}); got != "" {
		t.Errorf("unknown id = %q", got)
	}
	if got := wire.ChannelName([8]byte{}); got != "" {
		t.Errorf("zero id = %q", got)
	}
}

func TestLayoutChannel_Fixture(t *testing.T) {
	l, err := wire.Walk(decompress(t, fixture(t, "Y11S3", "custom_fortress_plant.rec")))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := l.Channel("HUD"); !ok || c.Kind != wire.PayloadTLV {
		t.Errorf("HUD: ok=%v kind=%v", ok, c.Kind)
	}
	if c, ok := l.Channel("Entity"); !ok || c.Kind != wire.PayloadMovement {
		t.Errorf("Entity: ok=%v kind=%v", ok, c.Kind)
	}
	if _, ok := l.Channel("NoSuch"); ok {
		t.Error("Channel(NoSuch) found")
	}
	if len(l.Channels) != 10 {
		t.Fatalf("%d channels", len(l.Channels))
	}
	for i, c := range l.Channels {
		if wire.ChannelName(c.ID) == "" {
			t.Errorf("channel %d (%x) has no name", i, c.ID)
		}
	}
}
