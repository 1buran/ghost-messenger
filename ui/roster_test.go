package ui

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

func TestRosterModelReactsToItsTimer(t *testing.T) {
	t.Parallel()
	model := NewRosterModel(nil, nil, nil, "me")

	if eff := model.Update("not a timer"); eff != nil {
		t.Fatal("❌ expected no effect for non-timer messages")
	}

	if eff := model.Update(core.NewTimer("other", time.Second)); eff != nil {
		t.Fatal("❌ expected no effect for timers with another label")
	}

	timer := core.NewTimer(RosterRefreshInterval, time.Second)
	if eff := model.Update(timer); eff == nil {
		t.Fatal("❌ expected an effect for the roster timer")
	}
}

// fakePeers is a peerSource with a fixed answer.
type fakePeers struct {
	peers []types.PeerID
	bots  []types.PeerID
}

func (f fakePeers) ConnectedPeers() (peers, bots []types.PeerID) {
	return f.peers, f.bots
}

// fakeStore is the contact storage behind contacts.Service, in memory. The peer
// id is its own ghost id here: the real repository encrypts it, which the roster
// does not care about.
type fakeStore struct {
	nodes   map[types.GhostID]types.PeerID
	alias   map[types.GhostID]string
	bots    map[types.GhostID]bool
	specs   map[types.GhostID][]byte
	pending map[types.GhostID]bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		nodes:   map[types.GhostID]types.PeerID{},
		alias:   map[types.GhostID]string{},
		bots:    map[types.GhostID]bool{},
		specs:   map[types.GhostID][]byte{},
		pending: map[types.GhostID]bool{},
	}
}

func (f *fakeStore) RmbotPending(id types.GhostID) bool { return f.pending[id] }

func (f *fakeStore) Alias(id types.GhostID) string     { return f.alias[id] }
func (f *fakeStore) AliasPeer(id types.PeerID) string  { return f.alias[types.GhostID(id)] }
func (f *fakeStore) DeletePeer(id types.GhostID) error { return nil }
func (f *fakeStore) DeleteMessages(id types.GhostID) error {
	return nil
}
func (f *fakeStore) SaveAlias(id types.GhostID, alias string) error {
	f.alias[id] = alias
	return nil
}
func (f *fakeStore) MarkPeerAsBot(id types.GhostID) error {
	f.bots[id] = true
	return nil
}
func (f *fakeStore) LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error {
	for id, alias := range f.alias {
		if !fn(id, alias, f.bots[id]) {
			break
		}
	}
	return nil
}
func (f *fakeStore) BotFlag(id types.GhostID) bool { return f.bots[id] }
func (f *fakeStore) SavePeer(id types.PeerID, bot bool) error {
	ghost := types.GhostID(id)
	f.nodes[ghost] = id
	f.alias[ghost] = "ghost-" + string(ghost)
	if bot {
		f.bots[ghost] = true
	}
	return nil
}
func (f *fakeStore) PeerSaved(id types.GhostID) bool                 { return f.nodes[id] != "" }
func (f *fakeStore) PeerNode(id types.GhostID) (types.PeerID, error) { return f.nodes[id], nil }
func (f *fakeStore) GhostID(id types.PeerID) types.GhostID           { return types.GhostID(id) }
func (f *fakeStore) SaveRoom(room string) error                      { return nil }
func (f *fakeStore) DeleteRoom(room string) error                    { return nil }

func (f *fakeStore) DeleteSpec(id types.GhostID) error {
	delete(f.specs, id)
	return nil
}
func (f *fakeStore) LoadSpec(id types.GhostID) ([]byte, error) { return f.specs[id], nil }
func (f *fakeStore) UpdateSpec(id types.GhostID, bs64 []byte) error {
	f.specs[id] = bs64
	return nil
}

// htmlSink keeps the last roster the model rendered.
type htmlSink struct {
	last []byte
}

func (s *htmlSink) NotifyContactsUpdate(text []byte) { s.last = append([]byte(nil), text...) }

// A bot serves the message protocol as well, so ConnectedPeers returns it in both
// lists. Storing it as a plain contact hid the command menu in the UI.
func TestRosterModelStoresABotThatAlsoServesMessages(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	peers := fakePeers{
		peers: []types.PeerID{"peer-bot"},
		bots:  []types.PeerID{"peer-bot"},
	}
	sink := &htmlSink{}

	NewRosterModel(peers, contacts.NewService(store), sink, "me").refresh()

	if !store.bots["peer-bot"] {
		t.Fatal("❌ the peer that announced the bot protocol is not marked as a bot")
	}
	if !strings.Contains(string(sink.last), "is-bot") {
		t.Fatalf("❌ the rendered entry is not a bot entry: %s", sink.last)
	}
}

func TestRosterHTMLHidesPendingRmbot(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	store.pending["peer-1"] = true

	if html := RosterHTML(contacts.NewService(store), nil, nil, "me"); len(html) != 0 {
		t.Fatalf("❌ a contact queued for removal is still rendered: %s", html)
	}
}

// A contact that is already stored has to be upgraded in place: Add rewrites the
// alias, so the roster must not re-add a contact it knows.
func TestRosterModelUpgradesASavedContactToBot(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-bot", false); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveAlias("peer-bot", "Custom Alias"); err != nil {
		t.Fatal("❌", err)
	}

	peers := fakePeers{
		peers: []types.PeerID{"peer-bot"},
		bots:  []types.PeerID{"peer-bot"},
	}
	sink := &htmlSink{}

	NewRosterModel(peers, contacts.NewService(store), sink, "me").refresh()

	if !store.bots["peer-bot"] {
		t.Fatal("❌ the stored contact was not upgraded to a bot")
	}
	if store.alias["peer-bot"] != "Custom Alias" {
		t.Fatalf("❌ the alias was rewritten: %q", store.alias["peer-bot"])
	}
	if !strings.Contains(string(sink.last), "is-bot") {
		t.Fatalf("❌ the rendered entry is not a bot entry: %s", sink.last)
	}
}

// A stopped bot has no manifest left, and the rendered entry has to say so: the
// client draws the base command menu (/start) from an empty data-spec, the
// inverse of the manifest it draws from a filled one.
func TestRosterModelRendersABotWithoutItsSpec(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	service := contacts.NewService(store)
	if err := store.SavePeer("peer-bot", true); err != nil {
		t.Fatal("❌", err)
	}
	spec := base64.StdEncoding.EncodeToString([]byte("[COMMANDS]\n/start: start the bot"))
	service.UpdateBotSpec("peer-bot", []byte(spec))

	sink := &htmlSink{}
	NewRosterModel(fakePeers{}, service, sink, "me").refresh()

	if !strings.Contains(string(sink.last), `data-spec="`+spec+`"`) {
		t.Fatalf("❌ the manifest is not in the rendered entry: %s", sink.last)
	}

	service.DeleteBotSpec("peer-bot")
	NewRosterModel(fakePeers{}, service, sink, "me").refresh()

	if !strings.Contains(string(sink.last), `data-spec=""`) {
		t.Fatalf("❌ the deleted manifest is still rendered: %s", sink.last)
	}
}

// The client asks for the list with a plain request when it has just connected —
// the stream carries changes, not the state — so the rendering it gets has to be
// the one the model pushes: the same contacts, the same online marks, and the
// node itself left out.
func TestRosterHTMLRendersTheListTheStreamPushes(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	for _, peer := range []types.PeerID{"alice", "bot", "carol", "me"} {
		if err := store.SavePeer(peer, peer == "bot"); err != nil {
			t.Fatal("❌", err)
		}
	}

	html := string(RosterHTML(
		contacts.NewService(store),
		[]types.PeerID{"alice"},
		[]types.PeerID{"bot"},
		"me",
	))

	for _, want := range []string{`id="peer-alice"`, `id="peer-bot"`, `id="peer-carol"`, `is-bot`} {
		if !strings.Contains(html, want) {
			t.Fatalf("❌ %s is missing from the rendered roster: %s", want, html)
		}
	}
	if strings.Contains(html, `id="peer-me"`) {
		t.Fatalf("❌ the node rendered itself in its own roster: %s", html)
	}

	// Alice is connected and so is the bot — a bot announces itself in both
	// lists — while Carol is a contact that is not around right now.
	if strings.Count(html, "online") != 2 {
		t.Fatalf("❌ the online marks do not match the connected peers: %s", html)
	}
	if strings.Count(html, "is-bot") != 1 {
		t.Fatalf("❌ the bot flag is not on the bot alone: %s", html)
	}
}
