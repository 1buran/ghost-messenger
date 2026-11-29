package pairing

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

func TestSessionsAddAndGet(t *testing.T) {
	s := newSessions()
	secret := testSecret(1)
	session := &pairing{
		peer:    types.PeerID("peer-a"),
		expires: time.Now().Add(time.Minute),
		state:   waitHelloAck,
	}

	if err := s.add(secret, session); err != nil {
		t.Fatal("❌", err)
	}
	got, key, err := s.get(secret)
	if err != nil {
		t.Fatal("❌", err)
	}
	if got.peer != session.peer {
		t.Fatalf("❌ peer = %q, want %q", got.peer, session.peer)
	}
	wantKey, _ := pairingKey(secret)
	if key != wantKey {
		t.Fatalf("❌ key = %v, want %v", key, wantKey)
	}
}

func TestSessionsRejectBadSecret(t *testing.T) {
	s := newSessions()
	session := &pairing{expires: time.Now().Add(time.Minute), state: waitHelloAck}

	if err := s.add([]byte("short"), session); !errors.Is(err, ErrJoinSecret) {
		t.Fatalf("❌ add() error = %v, want %v", err, ErrJoinSecret)
	}
	if _, _, err := s.get([]byte("short")); !errors.Is(err, ErrJoinSecret) {
		t.Fatalf("❌ get() error = %v, want %v", err, ErrJoinSecret)
	}
}

func TestSessionsDropExpired(t *testing.T) {
	s := newSessions()
	secret := testSecret(2)
	if err := s.add(secret, &pairing{
		expires: time.Now().Add(-time.Second),
		state:   waitHelloAck,
	}); err != nil {
		t.Fatal("❌", err)
	}

	if _, _, err := s.get(secret); !errors.Is(err, ErrJoinExpired) {
		t.Fatalf("❌ get() error = %v, want %v", err, ErrJoinExpired)
	}
	if _, _, err := s.get(secret); !errors.Is(err, ErrNoPending) {
		t.Fatalf("❌ second get() error = %v, want %v", err, ErrNoPending)
	}
}

func TestSessionsResetReplacesAll(t *testing.T) {
	s := newSessions()
	first := testSecret(3)
	second := testSecret(4)
	if err := s.add(first, &pairing{expires: time.Now().Add(time.Minute), state: waitHelloAck}); err != nil {
		t.Fatal("❌", err)
	}
	if err := s.reset(second, &pairing{expires: time.Now().Add(time.Minute), state: waitHello}); err != nil {
		t.Fatal("❌", err)
	}

	if _, _, err := s.get(first); !errors.Is(err, ErrNoPending) {
		t.Fatalf("❌ old session error = %v, want %v", err, ErrNoPending)
	}
	if _, _, err := s.get(second); err != nil {
		t.Fatalf("❌ new session error = %v", err)
	}
}

func TestSessionsTransition(t *testing.T) {
	s := newSessions()
	secret := testSecret(5)
	if err := s.add(secret, &pairing{expires: time.Now().Add(time.Minute), state: waitHelloAck}); err != nil {
		t.Fatal("❌", err)
	}
	from, key, err := s.get(secret)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := s.transition(key, from, nil, nil); !errors.Is(err, ErrBadPairingResponse) {
		t.Fatalf("❌ nil transition error = %v, want %v", err, ErrBadPairingResponse)
	}
	if err := s.transition(key, from, waitComplete, func(session *pairing) {
		session.name = "Phone"
	}); err != nil {
		t.Fatal("❌", err)
	}

	got, _, err := s.get(secret)
	if err != nil {
		t.Fatal("❌", err)
	}
	if got.state != waitComplete || got.name != "Phone" {
		t.Fatalf("❌ session = %+v", got)
	}
	if err := s.transition(key, from, masterDone, nil); !errors.Is(err, ErrBadPairingResponse) {
		t.Fatalf("❌ stale transition error = %v, want %v", err, ErrBadPairingResponse)
	}
}

func TestSessionsDeleteIfState(t *testing.T) {
	s := newSessions()
	secret := testSecret(6)
	session := &pairing{expires: time.Now().Add(time.Minute), state: waitHelloAck}
	if err := s.add(secret, session); err != nil {
		t.Fatal("❌", err)
	}

	s.deleteIfState(secret, session, waitComplete)
	if _, _, err := s.get(secret); err != nil {
		t.Fatalf("❌ session was deleted with a wrong state: %v", err)
	}

	s.deleteIfState(secret, session, waitHelloAck)
	if _, _, err := s.get(secret); !errors.Is(err, ErrNoPending) {
		t.Fatalf("❌ session was not deleted: %v", err)
	}
}

func TestSessionsDeleteIfPeer(t *testing.T) {
	s := newSessions()
	secret := testSecret(7)
	session := &pairing{
		peer:    types.PeerID("peer-a"),
		expires: time.Now().Add(time.Minute),
		state:   waitHelloAck,
	}
	if err := s.add(secret, session); err != nil {
		t.Fatal("❌", err)
	}
	_, key, err := s.get(secret)
	if err != nil {
		t.Fatal("❌", err)
	}

	if s.deleteIfPeer(key, types.PeerID("peer-b")) {
		t.Fatal("❌ session was deleted by a foreign peer")
	}
	if !s.deleteIfPeer(key, types.PeerID("peer-a")) {
		t.Fatal("❌ session was not deleted by its peer")
	}
	if _, _, err := s.get(secret); !errors.Is(err, ErrNoPending) {
		t.Fatalf("❌ session was not deleted: %v", err)
	}
}

func TestSessionsConcurrentAccess(t *testing.T) {
	s := newSessions()
	const workers = 32
	secrets := make([][]byte, workers)
	for i := range secrets {
		secret := testSecret(byte(i + 1))
		secrets[i] = secret
		if err := s.add(secret, &pairing{
			peer:    types.PeerID(fmt.Sprintf("peer-%d", i)),
			expires: time.Now().Add(time.Minute),
			state:   waitHelloAck,
		}); err != nil {
			t.Fatal("❌", err)
		}
	}

	var wg sync.WaitGroup
	wg.Add(workers)
	for _, secret := range secrets {
		go func() {
			defer wg.Done()
			from, key, err := s.get(secret)
			if err != nil {
				t.Errorf("get() error = %v", err)
				return
			}
			if err := s.update(key, func(session *pairing) error {
				session.name = "Phone"
				return nil
			}); err != nil {
				t.Errorf("update() error = %v", err)
				return
			}
			if !s.deleteIfPeer(key, from.peer) {
				t.Errorf("deleteIfPeer() = false for %q", from.peer)
			}
		}()
	}
	wg.Wait()
}

func testSecret(value byte) []byte {
	return bytes.Repeat([]byte{value}, tokenSecretSize)
}
