package messages

import "github.com/1buran/ghost-messenger/types"

// Key layout:
//
//	msg:body:<nano>:<uuid>              message body (raw protobuf)
//	msg:peer:<ghostID>:<nano>:<uuid>    direct conversation index (empty value)
//	msg:chan:<name>:<nano>:<uuid>       group chat index (reserved, not implemented)
//	msg:meta:<uuid>                     [status][direction][peer][nano:19]
//
// <nano> is a fixed-width Unix nanosecond timestamp; it sorts the keys by the
// local storage time. <nano>:<uuid> is the shared suffix that joins an index
// key to its body key. The global feed is a reverse scan of msg:body:, so it
// needs no separate index. The metadata is keyed by the message UUID and
// carries the peer, status, direction and fixed-width nano; the full suffix is
// rebuilt from the nano and the key's UUID, so it replaces a separate seen
// index; a status update does not rewrite a possibly large body.
var (
	bodyPrefix = []byte("msg:body:")
	peerPrefix = []byte("msg:peer:")
	metaPrefix = []byte("msg:meta:")
)

const (
	nanoWidth = 19
	digits    = "0123456789"
)

func bodyKey(suffix []byte) []byte {
	key := make([]byte, 0, len(bodyPrefix)+len(suffix))
	key = append(key, bodyPrefix...)
	return append(key, suffix...)
}

func peerKey(peer types.GhostID, suffix []byte) []byte {
	peerBytes := []byte(peer)
	key := make([]byte, 0, len(peerPrefix)+len(peerBytes)+1+len(suffix))
	key = append(key, peerPrefix...)
	key = append(key, peerBytes...)
	key = append(key, ':')
	return append(key, suffix...)
}

func peerKeyPrefix(peer types.GhostID) []byte {
	peerBytes := []byte(peer)
	key := make([]byte, 0, len(peerPrefix)+len(peerBytes)+1)
	key = append(key, peerPrefix...)
	key = append(key, peerBytes...)
	return append(key, ':')
}

func metaKey(id []byte) []byte {
	key := make([]byte, 0, len(metaPrefix)+len(id))
	key = append(key, metaPrefix...)
	return append(key, id...)
}

// seekKey returns the full key to seek to for a reverse page. Without a cursor
// it points past every possible suffix, because suffixes are ASCII.
func seekKey(prefix, before []byte) []byte {
	key := make([]byte, 0, len(prefix)+len(before)+1)
	key = append(key, prefix...)
	if len(before) == 0 {
		return append(key, 0xFF)
	}
	return append(key, before...)
}

// appendNano appends ns as a zero-padded decimal number, so that lexicographic
// order of the keys matches numeric order.
func appendNano(dst []byte, ns int64) []byte {
	var buf [nanoWidth]byte
	i := len(buf)
	for ns > 0 && i > 0 {
		i--
		buf[i] = digits[ns%10]
		ns /= 10
	}
	for i > 0 {
		i--
		buf[i] = '0'
	}
	return append(dst, buf[:]...)
}
