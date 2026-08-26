package identity

import (
	"testing"

	"github.com/1buran/ghost-messenger/ghost/types"
)

type fakeRoster struct {
	alias   string
	setID   types.GhostID
	peerMap map[types.PeerID]types.GhostID
}

func (f *fakeRoster) SetAlias(id types.GhostID, alias string) {
	f.setID, f.alias = id, alias
}

func (f *fakeRoster) ID(id types.PeerID) types.GhostID {
	if f.peerMap == nil {
		return ""
	}
	return f.peerMap[id]
}

type fakeNetwork struct {
	peers []types.PeerID
	bots  []types.PeerID
}

func (f *fakeNetwork) ConnectedPeers() (peers, bots []types.PeerID) {
	return f.peers, f.bots
}

type fakeChat struct {
	meetAlias string
	meetTo    types.GhostID
}

func (f *fakeChat) SendMeet(alias string, to types.GhostID) {
	f.meetAlias, f.meetTo = alias, to
}

func TestServiceGetters(t *testing.T) {
	t.Parallel()

	s := NewService(&fakeRoster{}, &fakeNetwork{}, &fakeChat{}, "me", "Alice")

	if s.Alias() != "Alice" {
		t.Fatalf("❌ Alias() = %q, want Alice", s.Alias())
	}
	if s.PeerID() != "me" {
		t.Fatalf("❌ PeerID() = %q, want me", s.PeerID())
	}
}

func TestServiceSetAlias(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{}
	s := NewService(roster, &fakeNetwork{}, &fakeChat{}, "me", "Old")

	s.SetAlias("New")

	if s.Alias() != "New" {
		t.Fatalf("❌ Alias() = %q, want New", s.Alias())
	}
	if roster.setID != "me" || roster.alias != "New" {
		t.Fatalf("❌ roster.SetAlias(%q, %q), want (me, New)", roster.setID, roster.alias)
	}
}

func TestServiceBroadcastAlias(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{peerMap: map[types.PeerID]types.GhostID{
		"peer-1": "ghost-1",
		"peer-2": "ghost-2",
	}}
	network := &fakeNetwork{peers: []types.PeerID{"peer-1", "peer-2"}}
	chat := &fakeChat{}

	s := NewService(roster, network, chat, "me", "Alice")
	s.BroadcastAlias()

	if chat.meetTo != "ghost-2" {
		t.Fatalf("❌ last SendMeet to = %q, want ghost-2", chat.meetTo)
	}
	if chat.meetAlias != "Alice" {
		t.Fatalf("❌ SendMeet alias = %q, want Alice", chat.meetAlias)
	}
}

func TestServiceBroadcastAliasWithoutPeers(t *testing.T) {
	t.Parallel()

	chat := &fakeChat{}
	s := NewService(&fakeRoster{}, &fakeNetwork{}, chat, "me", "Alice")

	s.BroadcastAlias()

	if chat.meetAlias != "" || chat.meetTo != "" {
		t.Fatalf("❌ SendMeet called with (%q, %q), want no calls", chat.meetAlias, chat.meetTo)
	}
}
