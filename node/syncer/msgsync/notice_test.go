package msgsync

import (
	"sync"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeNoticeStore struct {
	mu     sync.Mutex
	values map[string]string
}

func (f *fakeNoticeStore) SaveRuntime(key string, value []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.values == nil {
		f.values = make(map[string]string)
	}
	f.values[key] = string(value)
	return nil
}

func (f *fakeNoticeStore) LoadRuntime(key string) ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.values[key]
	return []byte(value), ok, nil
}

func (f *fakeNoticeStore) DeleteRuntime(key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, key)
	return nil
}

func (f *fakeNoticeStore) ScanRuntime(prefix string, fn func(key, value []byte) bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, value := range f.values {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			if !fn([]byte(key), []byte(value)) {
				break
			}
		}
	}
	return nil
}

func TestNoticeKeyRoundTrip(t *testing.T) {
	t.Parallel()

	peer := types.PeerID("device-1")
	chat := types.GhostID("account-a:account-b")
	key := noticeKey(peer, chat)
	gotPeer, gotChat, ok := parseNoticeKey(key)
	if !ok || gotPeer != peer || gotChat != chat {
		t.Fatalf("❌ parsed = (%q, %q, %v), want (%q, %q, true)", gotPeer, gotChat, ok, peer, chat)
	}
}

func TestQueueNoticeCoalesces(t *testing.T) {
	t.Parallel()

	store := &fakeNoticeStore{}
	syncer := &Syncer{noticeStore: store}
	peer := types.PeerID("device-1")
	chat := types.GhostID("account-a:account-b")

	syncer.queueNotice(peer, chat)
	syncer.queueNotice(peer, chat)

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.values) != 1 {
		t.Fatalf("❌ queued notices = %d, want 1", len(store.values))
	}
}
