package ghost

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeAppListener struct {
	alias string
	text  string
	peer  string
	calls int
}

func (f *fakeAppListener) OnIncomingMessage(alias, text, peer string) {
	f.alias, f.text, f.peer = alias, text, peer
	f.calls++
}

func TestMessageAdapterFansOutToTheListener(t *testing.T) {
	t.Parallel()

	listener := &fakeAppListener{}
	adapter := messageAdapter{listener: listener}

	adapter.OnIncomingMessage("Alice", "hi", types.GhostID("peer-1"))

	if listener.calls != 1 || listener.alias != "Alice" || listener.text != "hi" || listener.peer != "peer-1" {
		t.Fatalf("❌ listener got %d call(s) with (%q, %q, %q), want (Alice, hi, peer-1)",
			listener.calls, listener.alias, listener.text, listener.peer)
	}
}

// TestMessageAdapterWithoutAListenerDoesNotPanic covers the plain web client:
// it starts the node with no listener, and the node announces messages nobody
// listens to.
func TestMessageAdapterWithoutAListenerDoesNotPanic(t *testing.T) {
	t.Parallel()

	messageAdapter{}.OnIncomingMessage("Alice", "hi", types.GhostID("peer-1")) // must not panic
}
