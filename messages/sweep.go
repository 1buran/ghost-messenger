package messages

import (
	"time"

	"github.com/1buran/ghost-messenger/types"
)

const (
	// QueueTTL is how long an outgoing message may stay undelivered.
	QueueTTL = 15 * 24 * time.Hour
	// SendingTimeout is how long a message may stay claimed by a sender before
	// the sweep returns it to the queue.
	SendingTimeout = 2 * time.Minute
	// AckTimeout is how long a written message may wait for an ACK before the
	// sweep returns it to the queue.
	AckTimeout = 5 * time.Minute
	// SweepInterval is the core.Timer label for the outgoing queue sweep.
	SweepInterval = "queue1m"
)

// ReadyQueue is the IDs of one peer's messages that are ready to be sent now.
type ReadyQueue struct {
	Peer types.GhostID
	IDs  [][]byte
}

// SweepResult is the outcome of one outgoing queue sweep.
type SweepResult struct {
	// Expired are the message IDs that failed because they sat in the queue
	// longer than QueueTTL.
	Expired []string
	// Ready are the messages that were just requeued after Sending or WaitForAck
	// timed out. Plain Queued messages wait for the peer to appear online.
	Ready []ReadyQueue
}

// RecoverQueue asks the queue worker to return messages left in Sending by a
// previous run to the queue and to start delivering the queue.
type RecoverQueue struct{}
