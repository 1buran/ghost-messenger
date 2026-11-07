package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/types"
)

// fakePeers is a peerSource with a fixed answer.
type fakePeers struct {
	peers []types.PeerID
	bots  []types.PeerID
}

func (f fakePeers) ConnectedPeers() (peers, bots []types.PeerID) {
	return f.peers, f.bots
}

// fakeMeet is a meetSource with a fixed answer.
type fakeMeet struct {
	requested map[types.GhostID]bool
}

func (f fakeMeet) IsRequested(id types.GhostID) bool { return f.requested[id] }

// fakeStore is the contact storage behind contacts.Service, in memory. The peer
// id is its own ghost id here: the real repository encrypts it, which the roster
// does not care about.
type fakeStore struct {
	nodes   map[types.GhostID]types.PeerID
	alias   map[types.GhostID]string
	bots    map[types.GhostID]bool
	specs   map[types.GhostID][]byte
	pending map[types.GhostID]bool
	tags    map[types.GhostID][]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		nodes:   map[types.GhostID]types.PeerID{},
		alias:   map[types.GhostID]string{},
		bots:    map[types.GhostID]bool{},
		specs:   map[types.GhostID][]byte{},
		pending: map[types.GhostID]bool{},
		tags:    map[types.GhostID][]string{},
	}
}

func (f *fakeStore) RmbotPending(id types.GhostID) bool { return f.pending[id] }
func (f *fakeStore) Alias(id types.GhostID) string      { return f.alias[id] }
func (f *fakeStore) AliasPeer(id types.PeerID) string   { return f.alias[types.GhostID(id)] }
func (f *fakeStore) DeletePeer(id types.GhostID) error  { return nil }

func (f *fakeStore) DeleteMessages(types.GhostID) error { return nil }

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
func (f *fakeStore) SaveRoom(string) error                           { return nil }
func (f *fakeStore) DeleteRoom(string) error                         { return nil }

func (f *fakeStore) DeleteSpec(id types.GhostID) error {
	delete(f.specs, id)
	return nil
}
func (f *fakeStore) LoadSpec(id types.GhostID) ([]byte, error) { return f.specs[id], nil }
func (f *fakeStore) UpdateSpec(id types.GhostID, bs64 []byte) error {
	f.specs[id] = bs64
	return nil
}
func (f *fakeStore) LoadTags(id types.GhostID) ([]string, error) { return f.tags[id], nil }
func (f *fakeStore) SaveTag(id types.GhostID, tag string) error {
	f.tags[id] = append(f.tags[id], tag)
	return nil
}
func (f *fakeStore) DeleteTag(id types.GhostID, tag string) error {
	tags := f.tags[id][:0]
	for _, item := range f.tags[id] {
		if item != tag {
			tags = append(tags, item)
		}
	}
	f.tags[id] = tags
	return nil
}

// htmlSink keeps the last frames the models published.
type htmlSink struct {
	presence [][]byte
	nearby   []byte
}

func (s *htmlSink) NotifyPresence(html []byte) {
	s.presence = append(s.presence, append([]byte(nil), html...))
}

func (s *htmlSink) NotifyNearby(html []byte) {
	s.nearby = append([]byte(nil), html...)
}

func mustRosterView(t *testing.T, peers peerSource, roster *contacts.Service, ignore types.GhostID) *RosterView {
	t.Helper()

	view, err := NewRosterView(roster, peers, nil, ignore)
	if err != nil {
		t.Fatal("❌", err)
	}
	return view
}

func mustPresence(t *testing.T, peers peerSource, roster *contacts.Service, notify PresenceNotifier) *PresenceMonitor {
	t.Helper()

	monitor, err := NewPresenceMonitor(peers, roster, notify)
	if err != nil {
		t.Fatal("❌", err)
	}
	return monitor
}

func mustNearby(
	t *testing.T,
	roster *contacts.Service,
	meet meetSource,
	ignore types.GhostID,
	notify NearbyNotifier,
) *NearbyModel {
	t.Helper()

	model, err := NewNearbyModel(roster, meet, ignore, notify)
	if err != nil {
		t.Fatal("❌", err)
	}
	return model
}

func scanPresence(t *testing.T, m *PresenceMonitor) {
	t.Helper()

	eff := m.Update(core.Timer{Label: PresenceRefreshInterval})
	if eff == nil {
		t.Fatal("❌ expected a presence scan effect")
	}
	msg := eff()
	if msg == nil {
		return
	}
	eff = m.Update(msg)
	if eff != nil {
		eff()
	}
}

func updateNearby(t *testing.T, m *NearbyModel, peers []types.PeerID) {
	t.Helper()

	eff := m.Update(NearbyUpdate{Peers: peers})
	if eff == nil {
		t.Fatal("❌ expected a nearby render effect")
	}
	msg := eff()
	if msg == nil {
		return
	}
	eff = m.Update(msg)
	if eff != nil {
		eff()
	}
}

func TestRosterViewRendersContactsAndEmptyNearby(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	service := contacts.NewService(store)
	view := mustRosterView(t, fakePeers{peers: []types.PeerID{"peer-1"}}, service, "me")

	full := string(view.Render())
	for _, want := range []string{
		`id="presence-events"`,
		`sse-swap="Presence"`,
		`id="panel-contacts"`,
		`id="panel-nearby"`,
		`id="panel-pending"`,
		`id="peer-list"`,
		`id="nearby-list"`,
		`id="pending-list"`,
		`hx-get="/roster/pending"`,
		`sse-swap="Nearby"`,
		`id="peer-peer-1"`,
		"online",
		"Scanning for nearbys",
	} {
		if !strings.Contains(full, want) {
			t.Fatalf("❌ roster HTML is missing %q: %s", want, full)
		}
	}

	contactsHTML := string(view.Contacts())
	if !strings.Contains(contactsHTML, `id="peer-peer-1"`) {
		t.Fatalf("❌ contacts HTML is missing the contact: %s", contactsHTML)
	}
	if strings.Contains(contactsHTML, `id="nearby-list"`) {
		t.Fatalf("❌ contacts HTML contains the nearby container: %s", contactsHTML)
	}
}

func TestRosterViewDoesNotStoreNearbys(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	view := mustRosterView(t, fakePeers{
		peers: []types.PeerID{"peer-1"},
		bots:  []types.PeerID{"peer-bot"},
	}, contacts.NewService(store), "me")

	_ = view.Render()
	if len(store.nodes) != 0 {
		t.Fatalf("❌ stored peers = %v, want none: a nearby peer must not be saved", store.nodes)
	}
}

func TestContactViewRendersBotSpecAsBase64(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-bot", true); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.UpdateSpec("peer-bot", []byte("c3BlYw==")); err != nil {
		t.Fatal("❌", err)
	}

	view := mustRosterView(t, fakePeers{bots: []types.PeerID{"peer-bot"}}, contacts.NewService(store), "me")
	html := string(view.Contacts())
	if !strings.Contains(html, `data-spec="c3BlYw=="`) {
		t.Fatalf("❌ bot spec is not rendered as base64: %s", html)
	}
}

func TestContactViewRendersTags(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveTag("peer-1", "Gym"); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveTag("peer-1", "Gram"); err != nil {
		t.Fatal("❌", err)
	}

	view := mustRosterView(t, fakePeers{peers: []types.PeerID{"peer-1"}}, contacts.NewService(store), "me")
	html := string(view.Contacts())
	for _, want := range []string{`data-lucide="tags"`, "Gym Gram"} {
		if !strings.Contains(html, want) {
			t.Fatalf("❌ contact tags are missing %q: %s", want, html)
		}
	}
}

func TestNearbyListFiltersSavedAndCapsAtTwenty(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-saved", false); err != nil {
		t.Fatal("❌", err)
	}
	nearby := []types.PeerID{"peer-saved"}
	for i := 1; i <= NearbyLimit+5; i++ {
		nearby = append(nearby, types.PeerID(fmt.Sprintf("peer-%d", i)))
	}

	html := string(renderNearby(NearbyViews(contacts.NewService(store), nearby, "me", fakeMeet{})))
	if got := strings.Count(html, "is-nearby"); got != NearbyLimit {
		t.Fatalf("❌ rendered %d nearby peers, want %d", got, NearbyLimit)
	}
	if strings.Contains(html, "peer-saved") {
		t.Fatalf("❌ a saved contact leaked into NEARBY: %s", html)
	}
}

func TestNearbyListRendersRequestedNearbys(t *testing.T) {
	t.Parallel()

	html := string(renderNearby(NearbyViews(
		contacts.NewService(newFakeStore()),
		[]types.PeerID{"peer-1"},
		"me",
		fakeMeet{requested: map[types.GhostID]bool{"peer-1": true}},
	)))
	if !strings.Contains(html, "Requested") || !strings.Contains(html, "disabled") {
		t.Fatalf("❌ requested nearby peer = %s, want a disabled Requested button", html)
	}
}

func TestPresenceMonitorEmitsOnlyChanges(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	if err := store.SavePeer("peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	peers := &fakePeers{peers: []types.PeerID{"peer-1"}}
	sink := &htmlSink{}
	monitor := mustPresence(t, peers, contacts.NewService(store), sink)

	scanPresence(t, monitor)
	if len(sink.presence) != 1 {
		t.Fatalf("❌ presence frames = %d, want 1", len(sink.presence))
	}
	online := string(sink.presence[0])
	if !strings.Contains(online, `hx-swap-oob="outerHTML"`) || !strings.Contains(online, "online") {
		t.Fatalf("❌ online presence row = %s", online)
	}

	scanPresence(t, monitor)
	if len(sink.presence) != 1 {
		t.Fatalf("❌ duplicate presence frame for an unchanged state: %d", len(sink.presence))
	}

	peers.peers = nil
	scanPresence(t, monitor)
	if len(sink.presence) != 2 {
		t.Fatalf("❌ presence frames = %d, want an offline frame", len(sink.presence))
	}
	if offline := string(sink.presence[1]); strings.Contains(offline, "online") && !strings.Contains(offline, "peer-id-box") {
		t.Fatalf("❌ offline presence row = %s", offline)
	}
}

func TestNearbyModelRendersOnScanChange(t *testing.T) {
	t.Parallel()

	sink := &htmlSink{}
	model := mustNearby(t, contacts.NewService(newFakeStore()), fakeMeet{}, "me", sink)

	updateNearby(t, model, []types.PeerID{"peer-1"})
	if !strings.Contains(string(sink.nearby), `id="nearby-peer-1"`) {
		t.Fatalf("❌ nearby HTML = %s, want the discovered nearby peer", sink.nearby)
	}

	first := string(sink.nearby)
	updateNearby(t, model, []types.PeerID{"peer-1"})
	if string(sink.nearby) != first {
		t.Fatalf("❌ nearby HTML changed without a new scan result")
	}

	updateNearby(t, model, []types.PeerID{"peer-2"})
	if !strings.Contains(string(sink.nearby), `id="nearby-peer-2"`) {
		t.Fatalf("❌ nearby HTML = %s, want the new nearby peer", sink.nearby)
	}
}

func invalidateNearby(t *testing.T, m *NearbyModel) {
	t.Helper()

	eff := m.Update(NearbyInvalidate{})
	if eff == nil {
		t.Fatal("❌ expected a nearby render effect")
	}
	msg := eff()
	if msg == nil {
		return
	}
	eff = m.Update(msg)
	if eff != nil {
		eff()
	}
}

func TestNearbyModelRerendersOnInvalidate(t *testing.T) {
	t.Parallel()

	meet := fakeMeet{requested: map[types.GhostID]bool{}}
	sink := &htmlSink{}
	model := mustNearby(t, contacts.NewService(newFakeStore()), meet, "me", sink)

	updateNearby(t, model, []types.PeerID{"peer-1"})
	if strings.Contains(string(sink.nearby), ">Requested</span>") {
		t.Fatalf("❌ nearby HTML = %s, want an active Meet button", sink.nearby)
	}

	meet.requested["peer-1"] = true
	invalidateNearby(t, model)
	if !strings.Contains(string(sink.nearby), ">Requested</span>") {
		t.Fatalf("❌ nearby HTML = %s, want the requested state", sink.nearby)
	}
}

func TestNewRosterModelsRejectNilDependencies(t *testing.T) {
	t.Parallel()

	store := contacts.NewService(newFakeStore())
	sink := &htmlSink{}

	if _, err := NewRosterView(nil, fakePeers{}, nil, "me"); err == nil {
		t.Fatal("❌ NewRosterView accepted a nil roster")
	}
	if _, err := NewRosterView(store, nil, nil, "me"); err == nil {
		t.Fatal("❌ NewRosterView accepted a nil peer source")
	}
	if _, err := NewPresenceMonitor(nil, store, sink); err == nil {
		t.Fatal("❌ NewPresenceMonitor accepted a nil peer source")
	}
	if _, err := NewPresenceMonitor(fakePeers{}, nil, sink); err == nil {
		t.Fatal("❌ NewPresenceMonitor accepted a nil roster")
	}
	if _, err := NewPresenceMonitor(fakePeers{}, store, nil); err == nil {
		t.Fatal("❌ NewPresenceMonitor accepted a nil notifier")
	}
	if _, err := NewNearbyModel(nil, fakeMeet{}, "me", sink); err == nil {
		t.Fatal("❌ NewNearbyModel accepted a nil roster")
	}
	if _, err := NewNearbyModel(store, nil, "me", sink); err == nil {
		t.Fatal("❌ NewNearbyModel accepted a nil meet source")
	}
	if _, err := NewNearbyModel(store, fakeMeet{}, "me", nil); err == nil {
		t.Fatal("❌ NewNearbyModel accepted a nil notifier")
	}
}
