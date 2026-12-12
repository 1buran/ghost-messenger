package device

import (
	"sync"
	"testing"
	"time"
)

func TestSessionMarkRevokedRunsWipeOnce(t *testing.T) {
	t.Parallel()

	var calls int
	var mu sync.Mutex
	session := &Session{wipe: func() {
		mu.Lock()
		calls++
		mu.Unlock()
	}}
	if session.Revoked() {
		t.Fatal("❌ new session is already revoked")
	}
	session.markRevoked()
	session.markRevoked()
	deadline := time.Now().Add(time.Second)
	for {
		mu.Lock()
		got := calls
		mu.Unlock()
		if got == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("❌ wipe calls = %d, want 1", got)
		}
		time.Sleep(time.Millisecond)
	}
	if !session.Revoked() {
		t.Fatal("❌ session is not revoked")
	}
}

func TestSessionWithoutWipeIgnoresRevoke(t *testing.T) {
	t.Parallel()

	session := new(Session)
	session.markRevoked()
	if session.Revoked() {
		t.Fatal("❌ session without wipe became revoked")
	}
}
