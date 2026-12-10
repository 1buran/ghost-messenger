package messages

import "github.com/1buran/ghost-messenger/types"

// Key layout:
//
//	msg:body:<uuid>              message body (raw protobuf)
//	msg:peer:<ghostID>:<uuid>    direct conversation index (empty value)
//	msg:chan:<name>:<uuid>       group chat index (reserved, not implemented)
//	msg:meta:<uuid>              [status][direction][peer]
//	msg:queue:<ghostID>:<uuid>   outgoing queue index (attempt time value)
//	msg:react:<uuid>:<ghostID>   reaction state by author
//
// The UUID is the UUIDv7 protocol message id. It sorts by creation time and is
// the only ordering key of the projection. The queue value keeps the last send
// attempt time; the body and metadata stay keyed by the message id.
var (
	bodyPrefix    = []byte("msg:body:")
	peerPrefix    = []byte("msg:peer:")
	metaPrefix    = []byte("msg:meta:")
	queuePrefix   = []byte("msg:queue:")
	reactPrefix   = []byte("msg:react:")
	syncAckPrefix = []byte("msg:sync:ack:")
	deletedPrefix = []byte("msg:deleted:")
	editVerPrefix = []byte("msg:editver:")
)

const (
	nanoWidth = 19
	digits    = "0123456789"
)

// msg:body:<uuid>
func bodyKey(id []byte) []byte {
	key := make([]byte, 0, len(bodyPrefix)+len(id))
	key = append(key, bodyPrefix...)
	return append(key, id...)
}

// msg:peer:<peerID types.GhostID>:<uuid>
func peerKey(peerID types.GhostID, id []byte) []byte {
	peerBytes := []byte(peerID)
	key := make([]byte, 0, len(peerPrefix)+len(peerBytes)+1+len(id))
	key = append(key, peerPrefix...)
	key = append(key, peerBytes...)
	key = append(key, ':')
	return append(key, id...)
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

// msg:queue:<peerID types.GhostID>:<uuid>
func queueKey(peerID types.GhostID, id []byte) []byte {
	peerBytes := []byte(peerID)
	key := make([]byte, 0, len(queuePrefix)+len(peerBytes)+1+len(id))
	key = append(key, queuePrefix...)
	key = append(key, peerBytes...)
	key = append(key, ':')
	return append(key, id...)
}

// msg:queue:<peerID types.GhostID>:
func queueKeyPrefix(peerID types.GhostID) []byte {
	return queueKey(peerID, nil)
}

// msg:editver:<msgID []byte> stores the UUIDv7 id of the newest edit.
func editVersionKey(id []byte) []byte {
	key := make([]byte, 0, len(editVerPrefix)+len(id))
	key = append(key, editVerPrefix...)
	return append(key, id...)
}

// msg:deleted:<msgID []byte> is a permanent tombstone: a DELETE wins even
// when the base message arrives later.
func deletedKey(id []byte) []byte {
	key := make([]byte, 0, len(deletedPrefix)+len(id))
	key = append(key, deletedPrefix...)
	return append(key, id...)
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

// appendNano encodes the queue attempt time. Message ordering no longer uses
// timestamps; only the queue timeout keeps this value.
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
