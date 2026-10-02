package ghost

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeAndroidListener struct {
	alias string
	text  string
	peer  string
	calls int
}

func (f *fakeAndroidListener) OnIncomingMessage(alias, text, peer string) {
	f.alias, f.text, f.peer = alias, text, peer
	f.calls++
}

func TestAndroidMessageAdapterFansOutToTheListener(t *testing.T) {
	t.Parallel()

	listener := &fakeAndroidListener{}
	adapter := androidMessageAdapter{listener: listener}

	adapter.OnIncomingMessage("Alice", "hi", types.GhostID("peer-1"))

	if listener.calls != 1 || listener.alias != "Alice" || listener.text != "hi" || listener.peer != "peer-1" {
		t.Fatalf("❌ listener got %d call(s) with (%q, %q, %q), want (Alice, hi, peer-1)",
			listener.calls, listener.alias, listener.text, listener.peer)
	}
}

// TestAndroidMessageAdapterWithoutAListenerDoesNotPanic covers the web client: it
// starts the node with no listener, and the node announces messages nobody
// listens to.
func TestAndroidMessageAdapterWithoutAListenerDoesNotPanic(t *testing.T) {
	t.Parallel()

	androidMessageAdapter{}.OnIncomingMessage("Alice", "hi", types.GhostID("peer-1")) // must not panic
}
