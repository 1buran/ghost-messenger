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

// ErrDeleted is returned when the body of a message was wiped by a deletion.
var ErrDeleted = errors.New("message deleted")

// ErrNotSent reports a successful local change that needs no matching remote
// control message: the message never left the outgoing queue, or it is an
// incoming message.
var ErrNotSent = errors.New("message was not sent")

// Direction is the direction of a stored message relative to the local user.
// The numeric values are explicit because they are persisted in msg:meta.
type Direction uint8

const (
	// Incoming is a message received from the peer.
	Incoming Direction = 0
	// Outgoing is a message sent to the peer.
	Outgoing Direction = 1
)

// Status is the local state of a stored message. Incoming messages use
// Received, Deleted or Redacted; the other values describe outgoing messages.
// The numeric values are explicit because they are persisted in msg:meta.
type Status uint8

const (
	// Unknown is the zero value; it is not a valid stored status.
	Unknown Status = 0
	// Queued is an outgoing message waiting for the sender worker. The numeric
	// value is the former Pending value, so old records are read as queued.
	Queued Status = 1
	// Pending is a deprecated alias for Queued. It is kept for old call sites;
	// new code uses Queued.
	Pending = Queued
	// WaitForAck means the transport wrote the message; delivery is not
	// confirmed yet. The numeric value is the former Sent value.
	WaitForAck Status = 2
	// Sent is a deprecated alias for WaitForAck.
	Sent = WaitForAck
	// Failed means the last send attempt failed permanently or the queue entry
	// expired; the UI paints its left rail with the alert red.
	Failed Status = 3
	// Delivered means the peer acknowledged the message. It is terminal.
	Delivered Status = 4
	// Received is an incoming message.
	Received Status = 5
	// Sending means a worker claimed the message and is writing it.
	Sending Status = 6
	// Deleted means the message payload was wiped by its author or a local
	// removal. It is terminal.
	Deleted Status = 7
	// Redacted means the payload was replaced by its author's edit. The message
	// keeps its original ID, sender and timestamp; the new payload is rendered
	// with a redacted marker.
	Redacted Status = 8
	// RedactedDelivered means the payload was replaced by an edit and the peer
	// acknowledged the EDIT. It is the delivered form of Redacted and is
	// outgoing-only.
	RedactedDelivered Status = 9
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return s >= Queued && s <= RedactedDelivered }

// String returns the status name.
func (s Status) String() string {
	switch s {
	case Unknown:
		return "unknown"
	case Queued:
		return "queued"
	case WaitForAck:
		return "waiting_for_ack"
	case Failed:
		return "failed"
	case Delivered:
		return "delivered"
	case Received:
		return "received"
	case Sending:
		return "sending"
	case Deleted:
		return "deleted"
	case Redacted:
		return "redacted"
	case RedactedDelivered:
		return "redacted_delivered"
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
