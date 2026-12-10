package messages

import (
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// meta is the per-message metadata stored under msg:meta.
type meta struct {
	status    msg.Status
	direction msg.Direction
	peer      types.GhostID
}

func bodyBySuffix(txn *badger.Txn, id []byte) ([]byte, error) {
	item, err := txn.Get(bodyKey(id))
	if err != nil {
		return nil, err
	}
	return item.ValueCopy(nil)
}

func metaByID(txn *badger.Txn, id []byte) (meta, error) {
	item, err := txn.Get(metaKey(id))
	if err != nil {
		return meta{}, err
	}
	value, err := item.ValueCopy(nil)
	if err != nil {
		return meta{}, err
	}
	return parseMeta(value, id)
}

// parseMeta decodes [status][direction][peer].
func parseMeta(value, id []byte) (meta, error) {
	if len(value) < 3 {
		return meta{}, fmt.Errorf("message meta has invalid length %d", len(value))
	}
	if len(id) == 0 {
		return meta{}, errors.New("message id is empty")
	}
	status := msg.Status(value[0])
	if !status.Valid() {
		return meta{}, fmt.Errorf("message status %d is unknown", status)
	}
	direction := msg.Direction(value[1])
	if direction > msg.Outgoing {
		return meta{}, fmt.Errorf("message direction %d is unknown", direction)
	}
	peer := value[2:]
	if len(peer) == 0 {
		return meta{}, errors.New("message meta has an empty peer")
	}
	if direction == msg.Incoming {
		switch status {
		case msg.Received, msg.Deleted, msg.Redacted:
		default:
			return meta{}, errors.New("incoming message must be received, deleted or redacted")
		}
	}
	if direction == msg.Outgoing && status == msg.Received {
		return meta{}, errors.New("outgoing message cannot be received")
	}
	return meta{
		status:    status,
		direction: direction,
		peer:      types.GhostID(peer),
	}, nil
}

func appendMeta(dst []byte, status msg.Status, direction msg.Direction, peer types.GhostID) ([]byte, error) {
	if peer == "" {
		return nil, errors.New("message meta has an empty peer")
	}
	if !status.Valid() {
		return nil, fmt.Errorf("message status %d is unknown", status)
	}
	if direction > msg.Outgoing {
		return nil, fmt.Errorf("message direction %d is unknown", direction)
	}
	dst = append(dst, byte(status), byte(direction))
	return append(dst, peer...), nil
}

// idFromSuffix returns the message id carried by an index suffix.
func idFromSuffix(suffix []byte) []byte {
	if len(suffix) == 0 {
		return nil
	}
	return suffix
}

// idTime returns the UUIDv7 creation time. It is used only for queue TTLs; the
// projection itself does not carry a timestamp.
func idTime(id []byte) time.Time {
	u, err := uuid.Parse(string(id))
	if err != nil {
		return time.Now()
	}
	ms := int64(u[0])<<40 |
		int64(u[1])<<32 |
		int64(u[2])<<24 |
		int64(u[3])<<16 |
		int64(u[4])<<8 |
		int64(u[5])
	return time.UnixMilli(ms)
}

func normalizeLimit(limit int) int {
	switch {
	case limit <= 0:
		return defaultLimit
	case limit > maxLimit:
		return maxLimit
	default:
		return limit
	}
}
