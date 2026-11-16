package messages

import (
	"errors"
	"fmt"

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
	nano      []byte
}

func bodyBySuffix(txn *badger.Txn, suffix []byte) ([]byte, error) {
	item, err := txn.Get(bodyKey(suffix))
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

// parseMeta decodes [status][direction][peer][nano:19]. The nano is fixed-width
// at the end, so the peer is read up to it; the suffix is rebuilt from the nano
// and the message ID when the body key is needed.
func parseMeta(value, id []byte) (meta, error) {
	if len(value) < 2+nanoWidth+1 { // status + direction + peer + nano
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
	peer := value[2 : len(value)-nanoWidth]
	if len(peer) == 0 {
		return meta{}, errors.New("message meta has an empty peer")
	}
	nano := value[len(value)-nanoWidth:]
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
		nano:      nano,
	}, nil
}

func appendMeta(dst []byte, status msg.Status, direction msg.Direction, peer types.GhostID, nano []byte) ([]byte, error) {
	if peer == "" || len(nano) != nanoWidth {
		return nil, errors.New("message meta has an empty peer or an invalid nano")
	}
	if !status.Valid() {
		return nil, fmt.Errorf("message status %d is unknown", status)
	}
	if direction > msg.Outgoing {
		return nil, fmt.Errorf("message direction %d is unknown", direction)
	}

	dst = append(dst, byte(status), byte(direction))
	dst = append(dst, peer...)
	return append(dst, nano...), nil
}

// idFromSuffix returns the UUID part of <nano>:<uuid>.
func idFromSuffix(suffix []byte) []byte {
	if len(suffix) <= nanoWidth+1 || suffix[nanoWidth] != ':' {
		return nil
	}
	return suffix[nanoWidth+1:]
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
