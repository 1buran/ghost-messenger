// This file owns the NEARBY section: it renders the discovery scan result and
// publishes the whole list when it changes.

package ui

import (
	"errors"
	"sync/atomic"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

// NearbyModel renders NEARBY updates. It implements core.Model.
type NearbyModel struct {
	roster *contacts.Service
	meet   meetSource
	ignore types.GhostID
	notify NearbyNotifier

	snapshot atomic.Pointer[nearbySnapshot]

	peers   []types.PeerID // last scan result, owned by Update
	scanned bool           // whether a scan has completed, owned by Update
}

type nearbySnapshot struct {
	rows    []NearbyView
	scanned bool
}

type nearbyRendered struct {
	rows []NearbyView
}

// NewNearbyModel returns a NearbyModel or an error when a required dependency
// is nil.
func NewNearbyModel(
	roster *contacts.Service,
	meet meetSource,
	ignore types.GhostID,
	notify NearbyNotifier,
) (*NearbyModel, error) {
	switch {
	case roster == nil:
		return nil, errors.New("roster is nil")
	case meet == nil:
		return nil, errors.New("meet source is nil")
	case notify == nil:
		return nil, errors.New("nearby notifier is nil")
	}
	return &NearbyModel{
		roster: roster,
		meet:   meet,
		ignore: ignore,
		notify: notify,
	}, nil
}

// Update implements core.Model.
func (m *NearbyModel) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case NearbyUpdate:
		m.peers = append([]types.PeerID(nil), msg.Peers...)
		m.scanned = true
		return m.render(m.peers)

	case NearbyInvalidate:
		if !m.scanned {
			return nil
		}
		return m.render(m.peers)

	case nearbyRendered:
		rows := append([]NearbyView(nil), msg.rows...)
		m.snapshot.Store(&nearbySnapshot{rows: rows, scanned: true})
		return func() core.Msg {
			m.notify.NotifyNearby(renderNearby(rows))
			return nil
		}
	}
	return nil
}

// Nearby returns the last NEARBY rows and whether a scan has completed.
func (m *NearbyModel) Nearby() (rows []NearbyView, scanned bool) {
	snapshot := m.snapshot.Load()
	if snapshot == nil {
		return nil, false
	}
	return append([]NearbyView(nil), snapshot.rows...), snapshot.scanned
}

func (m *NearbyModel) render(peers []types.PeerID) core.Effect {
	return func() core.Msg {
		return nearbyRendered{rows: NearbyViews(m.roster, peers, m.ignore, m.meet)}
	}
}
