package messages

import (
	"errors"
	"fmt"

	"github.com/1buran/ghost-messenger/types"
)

// ErrDuplicate is returned by the storage when a message with the same ID is
// already stored.
var ErrDuplicate = errors.New("message already stored")

// ErrNotFound is returned when a message with the given ID is not stored.
var ErrNotFound = errors.New("message not found")

// Direction is the direction of a stored message relative to the local user.
// The numeric values are explicit because they are persisted in msg:meta.
type Direction uint8

const (
	// Incoming is a message received from the peer.
	Incoming Direction = 0
	// Outgoing is a message sent to the peer.
	Outgoing Direction = 1
)

// Status is the local delivery state of a stored message. Incoming messages
// use Received; the other values describe outgoing messages. The numeric values
// are explicit because they are persisted in msg:meta.
type Status uint8

const (
	// Unknown is the zero value; it is not a valid stored status.
	Unknown Status = 0
	// Pending is an outgoing message recorded before the send attempt finished.
	Pending Status = 1
	// Sent means the transport wrote the message; delivery is not confirmed.
	Sent Status = 2
	// Failed means the last send attempt failed; the message can be retried and
	// the UI paints its left rail with the alert red.
	Failed Status = 3
	// Delivered means the peer acknowledged the message. It is terminal.
	Delivered Status = 4
	// Received is an incoming message.
	Received Status = 5
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return s >= Pending && s <= Received }

// String returns the status name.
func (s Status) String() string {
	switch s {
	case Unknown:
		return "unknown"
	case Pending:
		return "pending"
	case Sent:
		return "sent"
	case Failed:
		return "failed"
	case Delivered:
		return "delivered"
	case Received:
		return "received"
	default:
		return fmt.Sprintf("status(%d)", s)
	}
}

// Message is one encoded message returned by a storage page.
type Message struct {
	// Cursor is an opaque page cursor.
	Cursor []byte
	// Timestamp is the message time in Unix nanoseconds.
	Timestamp int64
	// Peer is the counterpart of the message.
	Peer types.GhostID
	// Direction is the message direction.
	Direction Direction
	// Status is the delivery status.
	Status Status
	// Data is the encoded protocol message.
	Data []byte
	// Reactions holds the current reaction of each author, keyed by GhostID.
	Reactions map[types.GhostID]string
}
