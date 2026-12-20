package handshake

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/1buran/ghost-messenger/types"
)

type meetRoster struct {
	aliases map[types.GhostID]string
	peerMap map[types.PeerID]types.GhostID
	saved   map[types.GhostID]bool
	bots    map[types.GhostID]bool
	added   []types.PeerID
	setID   types.GhostID
	setName string
}

func (f *meetRoster) Add(id types.GhostID, node types.PeerID, bot bool) error {
	f.added = append(f.added, node)
	f.saved[id] = true
	if bot {
		if f.bots == nil {
			f.bots = make(map[types.GhostID]bool)
		}
		f.bots[id] = true
	}
	return nil
}

func (f *meetRoster) Alias(id types.GhostID) string { return f.aliases[id] }

func (f *meetRoster) ID(peer types.PeerID) types.GhostID { return f.peerMap[peer] }

func (f *meetRoster) Saved(id types.GhostID) bool { return f.saved[id] }

func (f *meetRoster) SetAlias(id types.GhostID, alias string) {
	f.setID, f.setName = id, alias
	f.aliases[id] = alias
}

func (f *meetRoster) SetBot(id types.GhostID) {
	if f.bots == nil {
		f.bots = make(map[types.GhostID]bool)
	}
	f.bots[id] = true
}

type fakeProtocolDiscovery map[types.PeerID]bool

func (f fakeProtocolDiscovery) SupportsBot(node types.PeerID) bool { return f[node] }

type meetChat struct {
	kinds    []string
	alias    string
	sent     []types.PeerID
	acks     []types.PeerID
	err      error
	requests atomic.Int32
}

func (f *meetChat) record(kind, alias string, to types.PeerID) {
	f.kinds = append(f.kinds, kind)
	f.alias = alias
	f.sent = append(f.sent, to)
}

func (f *meetChat) SendMeetRequest(alias string, to types.PeerID) error {
	f.record("request", alias, to)
	f.requests.Add(1)
	return f.err
}

func (f *meetChat) SendMeetAccept(alias string, to types.PeerID) error {
	f.record("accept", alias, to)
	return f.err
}

func (f *meetChat) SendMeetDecline(alias string, to types.PeerID) error {
	f.record("decline", alias, to)
	return f.err
}

func (f *meetChat) SendMeetAck(to types.PeerID) error {
	f.acks = append(f.acks, to)
	return f.err
}

type fakeConnector struct {
	sent     []types.PeerID
	failures int
	attempts atomic.Int32
}

func (f *fakeConnector) Connect(_ context.Context, node types.PeerID) error {
	f.attempts.Add(1)
	f.sent = append(f.sent, node)
	if f.failures > 0 {
		f.failures--
		return errors.New("connection failed")
	}
	return nil
}

type meetRequest struct {
	node  types.PeerID
	alias string
}

type fakeMeetRepo struct {
	incoming  map[types.GhostID]meetRequest
	order     []types.GhostID
	outgoing  map[types.GhostID]types.PeerID
	delivered map[types.GhostID]bool
	accepts   map[types.GhostID]types.PeerID
}

func newFakeMeetRepo() *fakeMeetRepo {
	return &fakeMeetRepo{
		incoming:  make(map[types.GhostID]meetRequest),
		outgoing:  make(map[types.GhostID]types.PeerID),
		delivered: make(map[types.GhostID]bool),
		accepts:   make(map[types.GhostID]types.PeerID),
	}
}

func (f *fakeMeetRepo) SaveInMeet(id types.GhostID, node types.PeerID, alias string) error {
	if _, ok := f.incoming[id]; !ok {
		f.order = append(f.order, id)
	}
	f.incoming[id] = meetRequest{node: node, alias: alias}
	return nil
}

func (f *fakeMeetRepo) PopInMeet(id types.GhostID) (types.PeerID, string, bool, error) {
	req, ok := f.incoming[id]
	if !ok {
		return "", "", false, nil
	}
	if err := f.DeleteInMeet(id); err != nil {
		return "", "", false, err
	}
	return req.node, req.alias, true, nil
}

func (f *fakeMeetRepo) NextInMeet() (types.GhostID, types.PeerID, string, bool, error) {
	if len(f.order) == 0 {
		return "", "", "", false, nil
	}
	id := f.order[0]
	req := f.incoming[id]
	return id, req.node, req.alias, true, nil
}

func (f *fakeMeetRepo) EachInMeet(fn func(id types.GhostID, alias string) bool) error {
	for _, id := range f.order {
		req := f.incoming[id]
		if !fn(id, req.alias) {
			break
		}
	}
	return nil
}

func (f *fakeMeetRepo) DeleteInMeet(id types.GhostID) error {
	delete(f.incoming, id)
	for i, queued := range f.order {
		if queued == id {
			f.order = append(f.order[:i], f.order[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeMeetRepo) SaveOutMeet(id types.GhostID, node types.PeerID) error {
	f.outgoing[id] = node
	f.delivered[id] = false
	return nil
}

func (f *fakeMeetRepo) EachOutMeet(fn func(id types.GhostID, node types.PeerID, delivered bool) bool) error {
	for id, node := range f.outgoing {
		if !fn(id, node, f.delivered[id]) {
			break
		}
	}
	return nil
}

func (f *fakeMeetRepo) MarkOutMeetDelivered(id types.GhostID) (bool, error) {
	if _, ok := f.outgoing[id]; !ok {
		return false, nil
	}
	f.delivered[id] = true
	return true, nil
}

func (f *fakeMeetRepo) PopOutMeet(id types.GhostID) (bool, error) {
	if _, ok := f.outgoing[id]; !ok {
		return false, nil
	}
	delete(f.outgoing, id)
	delete(f.delivered, id)
	return true, nil
}

func (f *fakeMeetRepo) IsRequestedMeet(id types.GhostID) (bool, error) {
	_, ok := f.outgoing[id]
	return ok, nil
}

func (f *fakeMeetRepo) DeleteInOutMeet(id types.GhostID) error {
	delete(f.outgoing, id)
	delete(f.delivered, id)
	return f.DeleteInMeet(id)
}

func (f *fakeMeetRepo) SaveAcceptMeet(id types.GhostID, node types.PeerID) error {
	f.accepts[id] = node
	return nil
}

func (f *fakeMeetRepo) EachAcceptMeet(fn func(id types.GhostID, node types.PeerID) bool) error {
	for id, node := range f.accepts {
		if !fn(id, node) {
			break
		}
	}
	return nil
}

func (f *fakeMeetRepo) DeleteAcceptMeet(id types.GhostID) error {
	delete(f.accepts, id)
	return nil
}

type fakeDeviceList struct {
	sent []types.GhostID
	err  error
}

func (f *fakeDeviceList) Send(to types.GhostID) error {
	f.sent = append(f.sent, to)
	return f.err
}

func newTestHandshake(t *testing.T, roster *meetRoster, chat *meetChat, repo *fakeMeetRepo) *handshake {
	t.Helper()

	return newTestHandshakeWithConnector(t, roster, chat, repo, &fakeConnector{})
}

func newTestHandshakeWithConnector(
	t *testing.T,
	roster *meetRoster,
	chat *meetChat,
	repo *fakeMeetRepo,
	connector Connector,
) *handshake {
	t.Helper()

	s, err := New(roster, chat, repo, connector, "me", func() string { return roster.aliases["me"] })
	if err != nil {
		t.Fatal("❌", err)
	}
	return s
}

func TestRequestStoresOutgoing(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}

	if !s.IsRequested("ghost-1") {
		t.Fatal("❌ IsRequested = false after Request, want true")
	}
	if len(chat.kinds) != 0 {
		t.Fatalf("❌ meet calls = %v, want no synchronous send", chat.kinds)
	}

	if err := s.deliver(context.Background(), "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "request" || chat.alias != "Alice" {
		t.Fatalf("❌ meet calls = %v (alias %q), want one request as Alice", chat.kinds, chat.alias)
	}
	if len(chat.sent) != 1 || chat.sent[0] != "peer-1" {
		t.Fatalf("❌ request sent to %v, want peer-1", chat.sent)
	}
}

func TestRequestSupersedesIncoming(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	repo := newFakeMeetRepo()
	if err := repo.SaveInMeet("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	s := newTestHandshake(t, roster, &meetChat{}, repo)

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}

	if !s.IsRequested("ghost-1") {
		t.Fatal("❌ the outgoing request was not stored")
	}
	if _, _, ok := s.NextIncoming(); ok {
		t.Fatal("❌ the incoming request survived the request")
	}
}

func TestMeetStateSurvivesRestart(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{
			"peer-1": "ghost-1",
			"peer-2": "ghost-2",
		},
		saved: make(map[types.GhostID]bool),
	}
	repo := newFakeMeetRepo()

	first := newTestHandshake(t, roster, &meetChat{}, repo)
	if err := first.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := first.PeerRequested("ghost-2", "peer-2", "Bob"); err != nil {
		t.Fatal("❌", err)
	}

	restarted := newTestHandshake(t, roster, &meetChat{}, repo)
	if !restarted.IsRequested("ghost-1") {
		t.Fatal("❌ the outgoing request did not survive a restart")
	}
	id, alias, ok := restarted.NextIncoming()
	if !ok || id != "ghost-2" || alias != "Bob" {
		t.Fatalf("❌ NextIncoming after restart = (%q, %q, %v), want ghost-2/Bob", id, alias, ok)
	}
}

func TestPeerRequestedFromAnUnknownPeer(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	result, err := s.PeerRequested("ghost-1", "peer-1", "Alice")
	if err != nil {
		t.Fatal("❌", err)
	}
	if result != RequestStored {
		t.Fatalf("❌ PeerRequested = %v, want RequestStored", result)
	}
	if len(chat.acks) != 1 || chat.acks[0] != "peer-1" {
		t.Fatalf("❌ meet acks = %v, want peer-1", chat.acks)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none before the user accepts", roster.added)
	}

	id, alias, ok := s.NextIncoming()
	if !ok || id != "ghost-1" || alias != "Alice" {
		t.Fatalf("❌ NextIncoming = (%q, %q, %v), want ghost-1/Alice", id, alias, ok)
	}

	listed := make(map[types.GhostID]string)
	if err := s.EachIncoming(func(id types.GhostID, alias string) bool {
		listed[id] = alias
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(listed) != 1 || listed["ghost-1"] != "Alice" {
		t.Fatalf("❌ EachIncoming = %v, want ghost-1/Alice", listed)
	}
}

func TestPeerRequestedFromAContact(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   map[types.GhostID]bool{"ghost-1": true},
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	result, err := s.PeerRequested("ghost-1", "peer-1", "Bob")
	if err != nil {
		t.Fatal("❌", err)
	}
	if result != RequestFromKnownContact {
		t.Fatalf("❌ PeerRequested = %v, want RequestFromKnownContact", result)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none for a saved contact", roster.added)
	}
	if roster.setID != "ghost-1" || roster.setName != "Bob" {
		t.Fatalf("❌ SetAlias(%q, %q), want (ghost-1, Bob)", roster.setID, roster.setName)
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "accept" {
		t.Fatalf("❌ meet calls = %v, want [accept]", chat.kinds)
	}
}

func TestPeerRequestedAtBothSides(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	result, err := s.PeerRequested("ghost-1", "peer-1", "Alice")
	if err != nil {
		t.Fatal("❌", err)
	}
	if result != RequestMutuallyAccepted {
		t.Fatalf("❌ PeerRequested = %v, want RequestMutuallyAccepted", result)
	}
	if len(roster.added) != 1 || roster.added[0] != "peer-1" {
		t.Fatalf("❌ Add calls = %v, want [peer-1]", roster.added)
	}
	if s.IsRequested("ghost-1") {
		t.Fatal("❌ the outgoing request was not cleared")
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "accept" {
		t.Fatalf("❌ meet calls = %v, want only the accept", chat.kinds)
	}
}

func TestPeerAccepted(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	accepted, err := s.PeerAccepted("ghost-1", "peer-1", "Alice")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !accepted {
		t.Fatal("❌ PeerAccepted = false, want true")
	}
	if len(roster.added) != 1 || roster.added[0] != "peer-1" {
		t.Fatalf("❌ Add calls = %v, want [peer-1]", roster.added)
	}
	if s.IsRequested("ghost-1") {
		t.Fatal("❌ the outgoing request was not cleared")
	}
	if len(chat.kinds) != 0 {
		t.Fatalf("❌ meet calls = %v, want no synchronous send", chat.kinds)
	}
	if accepted, err = s.PeerAccepted("ghost-1", "peer-1", "Alice"); err != nil || accepted {
		t.Fatalf("❌ second PeerAccepted = (%v, %v), want (false, nil)", accepted, err)
	}
}

func TestPeerAcceptedMarksBot(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())
	s.SetProtocolDiscovery(fakeProtocolDiscovery{"peer-1": true})

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	accepted, err := s.PeerAccepted("ghost-1", "peer-1", "Bot")
	if err != nil || !accepted {
		t.Fatalf("❌ PeerAccepted = (%v, %v), want (true, nil)", accepted, err)
	}
	if !roster.bots["ghost-1"] {
		t.Fatal("❌ the bot protocol did not mark the contact as a bot on add")
	}
}

func TestPeerAcceptedKeepsAnImportedContact(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   map[types.GhostID]bool{"ghost-1": true},
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	accepted, err := s.PeerAccepted("ghost-1", "peer-1", "Bob")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !accepted {
		t.Fatal("❌ PeerAccepted = false, want true")
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none for an imported contact", roster.added)
	}
	if roster.setID != "ghost-1" || roster.setName != "Bob" {
		t.Fatalf("❌ SetAlias(%q, %q), want (ghost-1, Bob)", roster.setID, roster.setName)
	}
}

func TestPeerAcceptedWithoutARequestIsIgnored(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())

	accepted, err := s.PeerAccepted("ghost-1", "peer-1", "Alice")
	if err != nil {
		t.Fatal("❌", err)
	}
	if accepted {
		t.Fatal("❌ PeerAccepted accepted an unsolicited accept")
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none", roster.added)
	}
}

func TestPeerDeclined(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	declined, err := s.PeerDeclined("ghost-1", "peer-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !declined {
		t.Fatal("❌ PeerDeclined = false, want true")
	}
	if s.IsRequested("ghost-1") {
		t.Fatal("❌ the outgoing request was not cleared")
	}
	if declined, err = s.PeerDeclined("ghost-1", "peer-1"); err != nil || declined {
		t.Fatalf("❌ second PeerDeclined = (%v, %v), want (false, nil)", declined, err)
	}
}

func TestPeerUpdated(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   map[types.GhostID]bool{"ghost-1": true},
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())

	updated, err := s.PeerUpdated("ghost-1", "Bob")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !updated {
		t.Fatal("❌ PeerUpdated = false, want true")
	}
	if roster.setID != "ghost-1" || roster.setName != "Bob" {
		t.Fatalf("❌ SetAlias(%q, %q), want (ghost-1, Bob)", roster.setID, roster.setName)
	}

	updated, err = s.PeerUpdated("ghost-2", "Eve")
	if err != nil {
		t.Fatal("❌", err)
	}
	if updated {
		t.Fatal("❌ PeerUpdated updated an unknown peer")
	}
}

func TestAcceptIncoming(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if _, err := s.PeerRequested("ghost-1", "peer-1", "Bob"); err != nil {
		t.Fatal("❌", err)
	}
	if err := s.AcceptIncoming("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(roster.added) != 1 || roster.added[0] != "peer-1" {
		t.Fatalf("❌ Add calls = %v, want [peer-1]", roster.added)
	}
	if roster.setID != "ghost-1" || roster.setName != "Bob" {
		t.Fatalf("❌ SetAlias(%q, %q), want (ghost-1, Bob)", roster.setID, roster.setName)
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "accept" {
		t.Fatalf("❌ meet calls = %v, want [accept]", chat.kinds)
	}
	if _, _, ok := s.NextIncoming(); ok {
		t.Fatal("❌ the incoming request survived the accept")
	}
	if err := s.AcceptIncoming("ghost-1"); !errors.Is(err, ErrNoMeetRequest) {
		t.Fatalf("❌ second AcceptIncoming = %v, want ErrNoMeetRequest", err)
	}
}

func TestAcceptIncomingRetriesOfflinePeer(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{err: errors.New("peer is offline")}
	repo := newFakeMeetRepo()
	if err := repo.SaveInMeet("ghost-1", "peer-1", "Bob"); err != nil {
		t.Fatal("❌", err)
	}
	s := newTestHandshake(t, roster, chat, repo)

	if err := s.AcceptIncoming("ghost-1"); err != nil {
		t.Fatalf("❌ AcceptIncoming() error = %v, want nil", err)
	}
	if repo.accepts["ghost-1"] != "peer-1" {
		t.Fatalf("❌ pending accept = %q, want peer-1", repo.accepts["ghost-1"])
	}

	chat.err = nil
	if err := s.deliverAccept(context.Background(), "ghost-1", "peer-1"); err != nil {
		t.Fatalf("❌ retried accept error = %v", err)
	}
	if _, ok := repo.accepts["ghost-1"]; ok {
		t.Fatal("❌ delivered accept was not cleared")
	}
	if len(chat.kinds) != 2 || chat.kinds[1] != "accept" {
		t.Fatalf("❌ meet calls = %v, want the retried accept", chat.kinds)
	}
}

func TestPeerAcceptedMatchesOutgoingRequestByNode(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "legacy-1"},
		saved:   make(map[types.GhostID]bool),
	}
	s := newTestHandshake(t, roster, &meetChat{}, newFakeMeetRepo())

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if !s.Pending("peer-1") {
		t.Fatal("❌ Pending(peer-1) = false after Request, want true")
	}

	accepted, err := s.PeerAccepted("account-1", "peer-1", "Bob")
	if err != nil || !accepted {
		t.Fatalf("❌ PeerAccepted = (%v, %v), want (true, nil)", accepted, err)
	}
	if !roster.saved["account-1"] {
		t.Fatal("❌ the accepted account was not saved")
	}
	if s.IsRequested("legacy-1") || s.Pending("peer-1") {
		t.Fatal("❌ the outgoing request survived the accept")
	}
}

func TestPeerDeliveredMovesRequestToAccountID(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "legacy-1"},
		saved:   make(map[types.GhostID]bool),
	}
	repo := newFakeMeetRepo()
	s := newTestHandshake(t, roster, &meetChat{}, repo)

	if err := s.Request("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := s.PeerDelivered("account-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if s.IsRequested("legacy-1") {
		t.Fatal("❌ the legacy outgoing request survived the ack")
	}
	if !s.IsRequested("account-1") || !repo.delivered["account-1"] {
		t.Fatal("❌ the delivered request did not move to the account ID")
	}
}

func TestAcceptIncomingKeepsAnImportedContact(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if _, err := s.PeerRequested("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	roster.saved["ghost-1"] = true
	roster.setName = ""

	if err := s.AcceptIncoming("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none for an imported contact", roster.added)
	}
	if roster.setName != "" {
		t.Fatalf("❌ SetAlias(%q), want the imported alias to stay", roster.setName)
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "accept" {
		t.Fatalf("❌ meet calls = %v, want [accept]", chat.kinds)
	}
}

func TestDeclineIncoming(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	chat := &meetChat{}
	s := newTestHandshake(t, roster, chat, newFakeMeetRepo())

	if _, err := s.PeerRequested("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if err := s.DeclineIncoming("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(roster.added) != 0 {
		t.Fatalf("❌ Add calls = %v, want none", roster.added)
	}
	if len(chat.kinds) != 1 || chat.kinds[0] != "decline" || chat.sent[0] != "peer-1" {
		t.Fatalf("❌ meet calls = %v %v, want one decline to peer-1", chat.kinds, chat.sent)
	}
	if _, _, ok := s.NextIncoming(); ok {
		t.Fatal("❌ the incoming request survived the decline")
	}
}

// blockingConnector reports the first attempt and waits for the context, so a
// Run test can observe the startup sweep without racing on the fakes.
type blockingConnector struct {
	started chan types.PeerID
}

func (c *blockingConnector) Connect(ctx context.Context, node types.PeerID) error {
	c.started <- node
	<-ctx.Done()
	return ctx.Err()
}

func TestRunResumesStoredRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		roster := &meetRoster{
			aliases: map[types.GhostID]string{"me": "Alice"},
			peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
			saved:   make(map[types.GhostID]bool),
		}
		repo := newFakeMeetRepo()
		if err := repo.SaveOutMeet("ghost-1", "peer-1"); err != nil {
			t.Fatal("❌", err)
		}
		conn := &blockingConnector{started: make(chan types.PeerID, 1)}
		s := newTestHandshakeWithConnector(t, roster, &meetChat{}, repo, conn)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.Run(ctx)

		select {
		case node := <-conn.started:
			if node != "peer-1" {
				t.Fatalf("❌ resumed %q, want peer-1", node)
			}
		case <-time.After(time.Second):
			t.Fatal("❌ Run did not resume the stored request")
		}
	})
}

func TestRunRetriesFailedDelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Let the log throttler watcher expire inside the bubble, even when the
		// test fails before the final sleep.
		t.Cleanup(func() { time.Sleep(6 * time.Minute) })

		roster := &meetRoster{
			aliases: map[types.GhostID]string{"me": "Alice"},
			peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
			saved:   make(map[types.GhostID]bool),
		}
		chat := &meetChat{}
		repo := newFakeMeetRepo()
		if err := repo.SaveOutMeet("ghost-1", "peer-1"); err != nil {
			t.Fatal("❌", err)
		}
		conn := &fakeConnector{failures: 1}
		s := newTestHandshakeWithConnector(t, roster, chat, repo, conn)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.Run(ctx)

		synctest.Wait()
		if got := conn.attempts.Load(); got != 1 {
			t.Fatalf("❌ delivery attempts = %d, want 1", got)
		}

		time.Sleep(retryBase - time.Second)
		synctest.Wait()
		if got := conn.attempts.Load(); got != 1 {
			t.Fatalf("❌ delivery attempts = %d before backoff expired, want 1", got)
		}

		time.Sleep(time.Second)
		synctest.Wait()
		if got := conn.attempts.Load(); got != 2 {
			t.Fatalf("❌ delivery attempts = %d, want 2", got)
		}
		if got := chat.requests.Load(); got != 1 {
			t.Fatalf("❌ meet requests = %d, want 1", got)
		}
	})
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{1, 30 * time.Second},
		{2, time.Minute},
		{3, 2 * time.Minute},
		{4, 4 * time.Minute},
		{5, 8 * time.Minute},
		{6, 15 * time.Minute},
		{7, 15 * time.Minute},
	}
	for _, c := range cases {
		if got := retryDelay(c.attempts); got != c.want {
			t.Fatalf("retryDelay(%d) = %v, want %v", c.attempts, got, c.want)
		}
	}
}

func TestPeerDelivered(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	repo := newFakeMeetRepo()
	if err := repo.SaveOutMeet("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	s := newTestHandshake(t, roster, &meetChat{}, repo)

	if err := s.PeerDelivered("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if !repo.delivered["ghost-1"] {
		t.Fatal("❌ the acknowledged request is not marked delivered")
	}
	if !s.IsRequested("ghost-1") {
		t.Fatal("❌ a delivered request must stay until the answer")
	}

	if err := s.PeerDelivered("ghost-2", "peer-2"); err != nil {
		t.Fatal("❌ an ACK without a pending request failed:", err)
	}
}

func TestRunSkipsDeliveredRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		roster := &meetRoster{
			aliases: map[types.GhostID]string{"me": "Alice"},
			peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
			saved:   make(map[types.GhostID]bool),
		}
		repo := newFakeMeetRepo()
		if err := repo.SaveOutMeet("ghost-1", "peer-1"); err != nil {
			t.Fatal("❌", err)
		}
		if marked, err := repo.MarkOutMeetDelivered("ghost-1"); err != nil || !marked {
			t.Fatalf("❌ MarkOutMeetDelivered = (%v, %v), want (true, nil)", marked, err)
		}
		conn := &fakeConnector{}
		s := newTestHandshakeWithConnector(t, roster, &meetChat{}, repo, conn)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.Run(ctx)

		synctest.Wait()
		if got := conn.attempts.Load(); got != 0 {
			t.Fatalf("❌ delivery attempts = %d, want none for a delivered request", got)
		}
	})
}

func TestAcceptedContactReceivesDeviceList(t *testing.T) {
	t.Parallel()

	roster := &meetRoster{
		aliases: map[types.GhostID]string{"me": "Alice"},
		peerMap: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		saved:   make(map[types.GhostID]bool),
	}
	repo := newFakeMeetRepo()
	if err := repo.SaveInMeet("ghost-1", "peer-1", "Bob"); err != nil {
		t.Fatal("❌", err)
	}
	s := newTestHandshake(t, roster, &meetChat{}, repo)
	devices := &fakeDeviceList{}
	s.SetDeviceList(devices)

	if err := s.AcceptIncoming("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(devices.sent) != 1 || devices.sent[0] != "ghost-1" {
		t.Fatalf("❌ device list sent to %v, want ghost-1", devices.sent)
	}
}
