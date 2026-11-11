package messages

// MessageQueued tells the delivery worker that one message is stored and can
// be sent.
type MessageQueued struct {
	ID string
}

// MessagesQueued is a batch of stored messages from one outbox effect. The
// peer is carried per message so the worker stops only that peer's queue.
type MessagesQueued struct {
	Messages []SavedMessage
}
