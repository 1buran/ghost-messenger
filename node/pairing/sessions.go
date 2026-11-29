package pairing

import (
	"sync"
	"time"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// pairingTTL bounds a join token and every pairing session.
const pairingTTL = 5 * time.Minute

type pairing struct {
	peer       types.PeerID
	name       string
	desktop    bool
	accountID  types.GhostID
	accountPub []byte
	cert       *protocol.GhostDeviceCert
	expires    time.Time
	state      state
}

// sessions is the single owner of all pairing state.
type sessions struct {
	mu    sync.Mutex
	items map[[tokenSecretSize]byte]*pairing
}

func newSessions() *sessions {
	return &sessions{items: make(map[[tokenSecretSize]byte]*pairing)}
}

func (s *sessions) reset(secret []byte, session *pairing) error {
	key, ok := pairingKey(secret)
	if !ok {
		return ErrJoinSecret
	}

	s.mu.Lock()
	clear(s.items)
	s.items[key] = session
	s.mu.Unlock()
	return nil
}

func (s *sessions) add(secret []byte, session *pairing) error {
	key, ok := pairingKey(secret)
	if !ok {
		return ErrJoinSecret
	}
	now := time.Now()

	s.mu.Lock()
	s.pruneLocked(now)
	s.items[key] = session
	s.mu.Unlock()
	return nil
}

func (s *sessions) get(secret []byte) (pairing, [tokenSecretSize]byte, error) {
	key, ok := pairingKey(secret)
	if !ok {
		return pairing{}, key, ErrJoinSecret
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.items[key]
	if session == nil {
		return pairing{}, key, ErrNoPending
	}
	if time.Now().After(session.expires) {
		delete(s.items, key)
		return pairing{}, key, ErrJoinExpired
	}
	return *session, key, nil
}

func (s *sessions) transition(
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	update func(*pairing),
) error {
	if next == nil {
		return ErrBadPairingResponse
	}
	return s.update(key, func(session *pairing) error {
		if session.state != from.state {
			return ErrBadPairingResponse
		}
		session.state = next
		if update != nil {
			update(session)
		}
		return nil
	})
}

func (s *sessions) update(
	key [tokenSecretSize]byte,
	update func(*pairing) error,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.items[key]
	if session == nil {
		return ErrNoPending
	}
	if time.Now().After(session.expires) {
		delete(s.items, key)
		return ErrJoinExpired
	}
	return update(session)
}

func (s *sessions) deleteIfState(secret []byte, session *pairing, st state) {
	key, ok := pairingKey(secret)
	if !ok {
		return
	}

	s.mu.Lock()
	current := s.items[key]
	if current == session && current.state == st {
		delete(s.items, key)
	}
	s.mu.Unlock()
}

func (s *sessions) deleteIfPeer(key [tokenSecretSize]byte, remote types.PeerID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.items[key]
	if session == nil || session.peer != remote {
		return false
	}
	delete(s.items, key)
	return true
}

func (s *sessions) pruneLocked(now time.Time) {
	for key, session := range s.items {
		if now.After(session.expires) {
			delete(s.items, key)
		}
	}
}

func pairingKey(secret []byte) ([tokenSecretSize]byte, bool) {
	var key [tokenSecretSize]byte
	if len(secret) != tokenSecretSize {
		return key, false
	}
	copy(key[:], secret)
	return key, true
}
