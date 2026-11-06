package identity

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeRoster struct {
	aliases map[types.GhostID]string
	peerMap map[types.PeerID]types.GhostID
	saved   map[types.GhostID]bool
	setID   types.GhostID
	alias   string
}

func (f *fakeRoster) Add(types.PeerID, bool) error { return nil }

func (f *fakeRoster) Alias(id types.GhostID) string { return f.aliases[id] }

func (f *fakeRoster) ID(peer types.PeerID) types.GhostID { return f.peerMap[peer] }

func (f *fakeRoster) Saved(id types.GhostID) bool { return f.saved[id] }

func (f *fakeRoster) SetAlias(id types.GhostID, alias string) {
	f.setID, f.alias = id, alias
	if f.aliases == nil {
		f.aliases = make(map[types.GhostID]string)
	}
	f.aliases[id] = alias
}

type fakeNetwork struct {
	peers []types.PeerID
}

func (f *fakeNetwork) ConnectedPeers() ([]types.PeerID, []types.PeerID) {
	return f.peers, nil
}

type fakeChat struct {
	alias string
	sent  []types.GhostID
}

func (f *fakeChat) SendMeetUpdate(alias string, to types.GhostID) {
	f.alias, f.sent = alias, append(f.sent, to)
}

func TestServiceIdentity(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{aliases: map[types.GhostID]string{"me": "Alice"}}
	s := NewService(roster, &fakeNetwork{}, &fakeChat{}, "me")

	if s.PeerID() != "me" {
		t.Fatalf("❌ PeerID = %q, want me", s.PeerID())
	}
	if s.Alias() != "Alice" {
		t.Fatalf("❌ Alias = %q, want Alice", s.Alias())
	}

	s.SetAlias("Bob")
	if roster.setID != "me" || roster.alias != "Bob" {
		t.Fatalf("❌ SetAlias(%q, %q), want (me, Bob)", roster.setID, roster.alias)
	}
	if s.Alias() != "Bob" {
		t.Fatalf("❌ Alias after SetAlias = %q, want Bob", s.Alias())
	}
}

func TestServiceBroadcastAliasWithoutPeers(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{aliases: map[types.GhostID]string{"me": "Alice"}}
	chat := &fakeChat{}
	s := NewService(roster, &fakeNetwork{}, chat, "me")

	s.BroadcastAlias()

	if len(chat.sent) != 0 {
		t.Fatalf("❌ meet updates = %v, want none", chat.sent)
	}
}

func TestServiceBroadcastAliasSkipsUnknownPeers(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{
			"peer-1": "ghost-1",
			"peer-2": "ghost-2",
		},
		saved: map[types.GhostID]bool{"ghost-1": true},
	}
	network := &fakeNetwork{peers: []types.PeerID{"peer-1", "peer-2"}}
	chat := &fakeChat{}

	NewService(roster, network, chat, "me").BroadcastAlias()

	if len(chat.sent) != 1 || chat.sent[0] != "ghost-1" {
		t.Fatalf("❌ meet updates = %v, want only the saved contact ghost-1", chat.sent)
	}
	if chat.alias != "Alice" {
		t.Fatalf("❌ announced alias = %q, want Alice", chat.alias)
	}
}
