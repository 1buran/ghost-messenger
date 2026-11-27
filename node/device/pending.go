package device

import (
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// The pending buffer is bounded per peer and in total; entries expire after
// pendingTTL and certificate requests are rate-limited per peer.
const (
	pendingTTL          = time.Minute
	maxPendingPerPeer   = 16
	maxPendingTotal     = 128
	certRequestCooldown = 30 * time.Second
)

type pendingMessage struct {
	in *protocol.Incoming
	at time.Time
}

type pendingMessages struct {
	mu        sync.Mutex
	byPeer    map[types.PeerID][]pendingMessage
	requested map[types.PeerID]time.Time
	total     int
}

func newPendingMessages() *pendingMessages {
	return &pendingMessages{
		byPeer:    make(map[types.PeerID][]pendingMessage),
		requested: make(map[types.PeerID]time.Time),
	}
}

// add queues an already transport-authenticated, cert-less message and reports
// whether a certificate request should be sent now.
func (p *pendingMessages) add(in *protocol.Incoming) bool {
	peerID := types.PeerID(in.Peer.String())

	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	p.pruneLocked(now)

	if len(p.byPeer[peerID]) >= maxPendingPerPeer {
		p.dropOldestLocked(peerID)
	}
	if p.total >= maxPendingTotal {
		logger.Warn("pending device message limit reached", "peer", peerID)
		return false
	}
	p.byPeer[peerID] = append(p.byPeer[peerID], pendingMessage{in: in, at: now})
	p.total++

	if last, ok := p.requested[peerID]; ok && now.Sub(last) < certRequestCooldown {
		return false
	}
	p.requested[peerID] = now
	return true
}

// has reports whether peerID has a pending message from accountID.
func (p *pendingMessages) has(peerID types.PeerID, accountID types.GhostID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.pruneLocked(time.Now())
	for _, msg := range p.byPeer[peerID] {
		if msg.in.Message.SenderID() == accountID {
			return true
		}
	}
	return false
}

// take returns and removes the pending messages for the peer.
func (p *pendingMessages) take(peerID types.PeerID) []*protocol.Incoming {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.pruneLocked(time.Now())
	msgs := p.byPeer[peerID]
	delete(p.byPeer, peerID)
	delete(p.requested, peerID)
	p.total -= len(msgs)

	out := make([]*protocol.Incoming, 0, len(msgs))
	for _, msg := range msgs {
		out = append(out, msg.in)
	}
	return out
}

// drop removes every pending message for the peer.
func (p *pendingMessages) drop(peerID types.PeerID) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.total -= len(p.byPeer[peerID])
	delete(p.byPeer, peerID)
	delete(p.requested, peerID)
}

func (p *pendingMessages) dropOldestLocked(peerID types.PeerID) {
	msgs := p.byPeer[peerID]
	if len(msgs) == 0 {
		return
	}
	p.byPeer[peerID] = msgs[1:]
	p.total--
}

func (p *pendingMessages) pruneLocked(now time.Time) {
	for peerID, msgs := range p.byPeer {
		keep := msgs[:0]
		for _, msg := range msgs {
			if now.Sub(msg.at) <= pendingTTL {
				keep = append(keep, msg)
				continue
			}
			p.total--
		}
		if len(keep) == 0 {
			delete(p.byPeer, peerID)
			continue
		}
		p.byPeer[peerID] = keep
	}
}
