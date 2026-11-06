package ui

import (
	"errors"

	"github.com/1buran/ghost-messenger/types"
)

// PendingMeetView is one PENDING MEETS row passed to the templates.
type PendingMeetView struct {
	ID    types.GhostID
	Alias string
}

// pendingSource lists the incoming meet requests that wait for an answer.
type pendingSource interface {
	EachIncoming(fn func(id types.GhostID, alias string) bool) error
}

// PendingMeetsView renders the PENDING MEETS list.
type PendingMeetsView struct {
	source pendingSource
}

// NewPendingMeetsView returns a PendingMeetsView or an error when the source is
// nil.
func NewPendingMeetsView(source pendingSource) (*PendingMeetsView, error) {
	if source == nil {
		return nil, errors.New("pending meet source is nil")
	}
	return &PendingMeetsView{source: source}, nil
}

// Pending renders the list of incoming meet requests that have not been
// accepted or declined yet.
func (v *PendingMeetsView) Pending() []byte {
	rows := make([]PendingMeetView, 0)
	if err := v.source.EachIncoming(func(id types.GhostID, alias string) bool {
		rows = append(rows, PendingMeetView{ID: id, Alias: alias})
		return true
	}); err != nil {
		logger.Warn("failed to read the pending meet requests", "error", err)
		return nil
	}
	return renderTemplate("pending-list", rows)
}
