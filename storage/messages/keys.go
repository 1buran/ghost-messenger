package messages

import "github.com/1buran/ghost-messenger/types"

// Key layout:
//
//	msg:body:<nano>:<uuid>              message body (raw protobuf)
//	msg:peer:<ghostID>:<nano>:<uuid>    direct conversation index (empty value)
//	msg:chan:<name>:<nano>:<uuid>       group chat index (reserved, not implemented)
//	msg:meta:<uuid>                     [status][direction][peer][nano:19]
//	msg:queue:<ghostID>:<nano>:<uuid>   outgoing queue index (attempt nano value)
//	msg:react:<uuid>:<ghostID>          reaction code by author
//
// <nano> is a fixed-width Unix nanosecond timestamp; it sorts the keys by the
// local storage time. <nano>:<uuid> is the shared suffix that joins an index
// key to its body key. The global feed is a reverse scan of msg:body:, so it
// needs no separate index. The metadata is keyed by the message UUID and
// carries the peer, status, direction and fixed-width nano; the full suffix is
// rebuilt from the nano and the key's UUID, so it replaces a separate seen
// index; a status update does not rewrite a possibly large body. Reactions are
// state attached to a message: one key per author, loaded by the message UUID.
// The queue index exists for every outgoing message until it is delivered or
// failed; its value is the last attempt time, or empty before the first one.
var (
	bodyPrefix    = []byte("msg:body:")
	peerPrefix    = []byte("msg:peer:")
	metaPrefix    = []byte("msg:meta:")
	queuePrefix   = []byte("msg:queue:")
	reactPrefix   = []byte("msg:react:")
	syncAckPrefix = []byte("msg:sync:ack:")
)

const (
	nanoWidth = 19
	digits    = "0123456789"
)

// tsUUID - <nano:19>:<uuid>

// msg:body:<tsUUID []byte>
func bodyKey(tsUUID []byte) []byte {
	key := make([]byte, 0, len(bodyPrefix)+len(tsUUID))
	key = append(key, bodyPrefix...)
	return append(key, tsUUID...)
}

// msg:peer:<peerID types.GhostID>:<tsUUID []byte>
func peerKey(peerID types.GhostID, tsUUID []byte) []byte {
	peerBytes := []byte(peerID)
	key := make([]byte, 0, len(peerPrefix)+len(peerBytes)+1+len(tsUUID))
	key = append(key, peerPrefix...)
	key = append(key, peerBytes...)
	key = append(key, ':')
	return append(key, tsUUID...)
}

// msg:peer:<peerID types.GhostID>:
func peerKeyPrefix(peerID types.GhostID) []byte {
	peerBytes := []byte(peerID)
	key := make([]byte, 0, len(peerPrefix)+len(peerBytes)+1)
	key = append(key, peerPrefix...)
	key = append(key, peerBytes...)
	return append(key, ':')
}

// msg:meta:<msgID []byte>
func metaKey(msgID []byte) []byte {
	key := make([]byte, 0, len(metaPrefix)+len(msgID))
	key = append(key, metaPrefix...)
	return append(key, msgID...)
}

// msg:queue:<peerID types.GhostID>:<tsUUID []byte>
func queueKey(peerID types.GhostID, tsUUID []byte) []byte {
	peerBytes := []byte(peerID)
	key := make([]byte, 0, len(queuePrefix)+len(peerBytes)+1+len(tsUUID))
	key = append(key, queuePrefix...)
	key = append(key, peerBytes...)
	key = append(key, ':')
	return append(key, tsUUID...)
}

// msg:queue:<peerID types.GhostID>:
func queueKeyPrefix(peerID types.GhostID) []byte {
	return queueKey(peerID, nil)
}

// messageSuffix builds <nano:19>:<uuid> from the meta parts.
func messageSuffix(nano, id []byte) []byte {
	suffix := make([]byte, 0, len(nano)+1+len(id))
	suffix = append(suffix, nano...)
	suffix = append(suffix, ':')
	return append(suffix, id...)
}

// msg:sync:ack:<msgID []byte>:<sender types.GhostID>
func syncAckKey(id []byte, from types.GhostID) []byte {
	key := make([]byte, 0, len(syncAckPrefix)+len(id)+1+len(from))
	key = append(key, syncAckPrefix...)
	key = append(key, id...)
	key = append(key, ':')
	return append(key, from...)
}

func syncAckPrefixFor(id []byte) []byte {
	return syncAckKey(id, "")
}

// msg:react:<msgID []byte>:<authorID types.GhostID>
func reactKey(msgID []byte, authorID types.GhostID) []byte {
	authorBytes := []byte(authorID)
	key := make([]byte, 0, len(reactPrefix)+len(msgID)+1+len(authorBytes))
	key = append(key, reactPrefix...)
	key = append(key, msgID...)
	key = append(key, ':')
	return append(key, authorBytes...)
}

// msg:react:<msgID []byte>:
func reactKeyPrefix(msgID []byte) []byte {
	key := make([]byte, 0, len(reactPrefix)+len(msgID)+1)
	key = append(key, reactPrefix...)
	key = append(key, msgID...)
	return append(key, ':')
}

// <dst []byte>+<nano:19>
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
