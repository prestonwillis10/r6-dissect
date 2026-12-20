// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestChannelName.

package wire

import (
	"encoding/binary"
	"hash/crc32"
)

// channelNames maps a channel kind, the CRC-32 (IEEE) of "<Name>Channel", to Name.
var channelNames = func() map[uint32]string {
	m := map[uint32]string{}
	for _, n := range []string{"Entity", "Sound", "FX", "HUD", "Controller", "Decal", "Marker", "Timeline", "World", "CameraEffect", "Deferred"} {
		m[crc32.ChecksumIEEE([]byte(n+"Channel"))] = n
	}
	return m
}()

// ChannelName returns the name of the channel whose header id is id ("HUD", "Entity", ...), or ""
// when it is unknown. The first four bytes of the id, little-endian, are the CRC-32 of the name
// followed by "Channel". Our "tlv" channel is HUD and our "movement" channel is Entity.
func ChannelName(id [8]byte) string {
	return channelNames[binary.LittleEndian.Uint32(id[:4])]
}

// Channel returns the first channel named name, in buffer order.
func (l Layout) Channel(name string) (Channel, bool) {
	for _, c := range l.Channels {
		if c.HasHeader && ChannelName(c.ID) == name {
			return c, true
		}
	}
	return Channel{}, false
}
