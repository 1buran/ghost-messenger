package contacts

// Operation is the replicated operation of one contact state.
type Operation uint8

const (
	// OperationUpdate replaces the whole contact record.
	OperationUpdate Operation = iota
	// OperationDelete marks the contact as deleted. The contact stays hidden,
	// and an older update cannot make it visible again.
	OperationDelete
)

// State is the replicated contact value. UpdatedAt is a UnixNano timestamp of
// the last local change; the newest state wins per contact.
type State struct {
	Record    Record
	Operation Operation
	UpdatedAt int64
}

// Deleted reports whether the contact is marked as deleted.
func (s State) Deleted() bool {
	return s.Operation == OperationDelete
}

// After reports whether s is newer than other. Equal timestamps are treated as
// the same state and ignored by the caller.
func (s State) After(other State) bool {
	return s.UpdatedAt > other.UpdatedAt
}
