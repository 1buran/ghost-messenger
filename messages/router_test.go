package messages

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/handshake"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// fakeMeeter records the MEET handshake call and returns fixed outcomes.
type fakeMeeter struct {
	requestResult handshake.RequestResult
	accepted      bool
	declined      bool
	delivered     bool
	updated       bool
	err           error
	from          types.GhostID
	node          types.PeerID
	alias         string
	calls         []string
	pending       map[types.PeerID]bool
}

func (f *fakeMeeter) PeerRequested(from types.GhostID, node types.PeerID, alias string) (handshake.RequestResult, error) {
	f.from, f.node, f.alias = from, node, alias
	f.calls = append(f.calls, "request")
	return f.requestResult, f.err
}

func (f *fakeMeeter) PeerAccepted(from types.GhostID, node types.PeerID, alias string) (bool, error) {
	f.from, f.node, f.alias = from, node, alias
	f.calls = append(f.calls, "accept")
	return f.accepted, f.err
}

func (f *fakeMeeter) PeerDeclined(from types.GhostID, node types.PeerID) (bool, error) {
	f.from, f.node = from, node
	f.calls = append(f.calls, "decline")
	return f.declined, f.err
}

func (f *fakeMeeter) PeerDelivered(from types.GhostID, node types.PeerID) error {
	f.from, f.node = from, node
	f.delivered = true
	f.calls = append(f.calls, "delivered")
	return f.err
}

func (f *fakeMeeter) PeerUpdated(from types.GhostID, alias string) (bool, error) {
	f.from, f.alias = from, alias
	f.calls = append(f.calls, "update")
	return f.updated, f.err
}

func (f *fakeMeeter) Pending(node types.PeerID) bool { return f.pending[node] }

type fakeRoster struct {
	aliases     map[types.GhostID]string
	saved       map[types.GhostID]bool
	rooms       []string
	exitedRooms []string
	specs       map[types.GhostID][]byte
	deletedSpec types.GhostID
	botMarked   types.GhostID
}

func (f *fakeRoster) Alias(id types.GhostID) string {
	if alias, ok := f.aliases[id]; ok {
		return alias
	}
	return "ghost-" + string(id)
}
func (f *fakeRoster) Saved(id types.GhostID) bool             { return f.saved[id] }
func (f *fakeRoster) SetAlias(id types.GhostID, alias string) { f.aliases[id] = alias }
func (f *fakeRoster) SetBot(id types.GhostID)                 { f.botMarked = id }
func (f *fakeRoster) JoinRoom(room string)                    { f.rooms = append(f.rooms, room) }
func (f *fakeRoster) ExitRoom(room string)                    { f.exitedRooms = append(f.exitedRooms, room) }
func (f *fakeRoster) DeleteBotSpec(id types.GhostID)          { f.deletedSpec = id }
func (f *fakeRoster) UpdateBotSpec(id types.GhostID, bs64 []byte) {
	f.specs[id] = bs64
}

type fakeRmbot struct {
	confirmed []types.GhostID
}

func (f *fakeRmbot) Confirm(id types.GhostID) bool {
	f.confirmed = append(f.confirmed, id)
	return true
}

type fakeAcker struct {
	called     bool
	editCalled bool
	msgID      string
	to         types.PeerID
}

func (f *fakeAcker) SendAck(msgID string, to types.PeerID, peer types.GhostID) error {
	f.called, f.msgID, f.to = true, msgID, to
	return nil
}

func (f *fakeAcker) SendEditAck(msgID string, to types.PeerID, peer types.GhostID) error {
	f.editCalled, f.msgID, f.to = true, msgID, to
	return nil
}

type savedMessage struct {
	peer      types.GhostID
	direction Direction
	status    Status
	data      []byte
	msg       *protocol.GhostMessage
}

type fakeStore struct {
	records []savedMessage
	err     error

	statuses   map[string]Status
	peers      map[string]types.GhostID
	directions map[string]Direction
	statusErr  error

	attempted map[string]bool
	raw       map[string][]byte
}

func (f *fakeStore) SaveMessage(peer types.GhostID, id, data []byte, status Status, direction Direction) ([]byte, error) {
	msg := &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, err
	}
	if f.statuses == nil {
		f.statuses = make(map[string]Status)
	}
	if f.peers == nil {
		f.peers = make(map[string]types.GhostID)
	}
	if f.raw == nil {
		f.raw = make(map[string][]byte)
	}
	if f.directions == nil {
		f.directions = make(map[string]Direction)
	}
	f.records = append(f.records, savedMessage{peer: peer, direction: direction, status: status, data: data, msg: msg})
	f.statuses[msg.GetId()] = status
	f.peers[msg.GetId()] = peer
	f.directions[msg.GetId()] = direction
	f.raw[msg.GetId()] = data
	return []byte("suffix"), f.err
}

func (f *fakeStore) RawMessage(id []byte) ([]byte, error) {
	if f.statuses[string(id)] == Deleted {
		return nil, ErrDeleted
	}
	body, ok := f.raw[string(id)]
	if !ok {
		return nil, ErrNotFound
	}
	return body, nil
}

func (f *fakeStore) Message(id []byte) (Message, error) {
	body, ok := f.raw[string(id)]
	switch {
	case f.statuses[string(id)] == Deleted:
		return Message{}, ErrDeleted
	case !ok:
		return Message{}, ErrNotFound
	}
	return Message{
		Peer:      f.peers[string(id)],
		Direction: f.directions[string(id)],
		Status:    f.statuses[string(id)],
		Data:      body,
	}, nil
}

func (f *fakeStore) MarkMessageEdited(id, data []byte) error {
	key := string(id)
	if f.statuses[key] == Deleted {
		return ErrDeleted
	}
	if _, ok := f.raw[key]; !ok {
		return ErrNotFound
	}
	f.raw[key] = data

	status := f.statuses[key]
	switch status {
	case Received:
		f.statuses[key] = Redacted
		return ErrNotSent
	case Queued:
		if !f.attempted[key] {
			return ErrNotSent
		}
	}
	f.statuses[key] = Redacted
	return nil
}

func (f *fakeStore) MarkMessageDeleted(id, data []byte) error {
	key := string(id)
	if f.statuses == nil {
		f.statuses = make(map[string]Status)
	}
	if f.statuses[key] == Deleted {
		return ErrDeleted
	}
	if _, ok := f.raw[key]; !ok {
		return ErrNotFound
	}
	needsRemote := true
	switch f.statuses[key] {
	case Received:
		needsRemote = false
	case Queued:
		needsRemote = f.attempted[key]
	}
	f.statuses[key] = Deleted
	f.raw[key] = data
	if needsRemote {
		return nil
	}
	return ErrNotSent
}

func (f *fakeStore) MarkMessageDelivered(id []byte, from types.GhostID) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	key := string(id)
	if want, ok := f.peers[key]; ok && want != from {
		return ErrSenderMismatch
	}
	if f.statuses == nil {
		f.statuses = make(map[string]Status)
	}
	if f.statuses[key] == Received || f.statuses[key] == Redacted || f.statuses[key] == RedactedDelivered {
		return nil
	}
	f.statuses[key] = Delivered
	return nil
}

func (f *fakeStore) MarkEditDelivered(id []byte, from types.GhostID) error {
	key := string(id)
	if want, ok := f.peers[key]; ok && want != from {
		return ErrSenderMismatch
	}
	if f.directions[key] != Outgoing || f.statuses[key] != Redacted {
		return nil
	}
	f.statuses[key] = RedactedDelivered
	return nil
}

type fakeNotifier struct {
	recvID   string
	recvFrom string
	recvText string
	recvPeer types.GhostID

	htmlID   string
	htmlFrom string
	htmlText string

	imageID    string
	imageFrom  string
	imageBs64  string
	imageTitle string

	forwardID    string
	forwardFrom  string
	forwardNote  string
	forwardInner *protocol.GhostMessage

	reactionID         string
	reactionFrom       string
	reactionCode       string
	reactionDeleteID   string
	reactionDeleteFrom string

	incomingAlias string
	incomingText  string
	incomingPeer  types.GhostID

	meetText  string
	meetReqID types.GhostID
	meetReqAs string
	subText   string
	unsubText string
	ackID     string
	deletedID string

	deletedPeer     types.GhostID
	deletedAlias    string
	deletedTime     time.Time
	deletedOutgoing bool

	edited      Message
	editedAlias string
	editedSet   bool

	spec     []byte
	specPeer types.GhostID
	specSet  bool

	infoText string
}

func (f *fakeNotifier) NotifyRecv(msgID, from string, text any, peer types.GhostID) {
	f.recvID, f.recvFrom, f.recvText, f.recvPeer = msgID, from, fmt.Sprint(text), peer
}
func (f *fakeNotifier) NotifyRecvHTML(msgID, from, text string, peer types.GhostID) {
	f.htmlID, f.htmlFrom, f.htmlText = msgID, from, text
}
func (f *fakeNotifier) NotifyImage(msgID, from, bs64, title string, peer types.GhostID) {
	f.imageID, f.imageFrom, f.imageBs64, f.imageTitle = msgID, from, bs64, title
}
func (f *fakeNotifier) NotifyForwardFrom(msgID, from, note string, inner *protocol.GhostMessage, peer types.GhostID) {
	f.forwardID, f.forwardFrom, f.forwardNote, f.forwardInner = msgID, from, note, inner
}
func (f *fakeNotifier) NotifyReaction(messageID, from, code string) {
	f.reactionID, f.reactionFrom, f.reactionCode = messageID, from, code
}
func (f *fakeNotifier) NotifyReactionDelete(messageID, from string) {
	f.reactionDeleteID, f.reactionDeleteFrom = messageID, from
}
func (f *fakeNotifier) NotifyIncomingMessage(alias, text string, peer types.GhostID) {
	f.incomingAlias, f.incomingText, f.incomingPeer = alias, text, peer
}
func (f *fakeNotifier) NotifyMeet(text string) { f.meetText = text }
func (f *fakeNotifier) NotifyMeetRequest(peer types.GhostID, alias string) {
	f.meetReqID, f.meetReqAs = peer, alias
}
func (f *fakeNotifier) NotifySubscribe(text string) { f.subText = text }
func (f *fakeNotifier) NotifyUnsubscribe(text string) {
	f.unsubText = text
}
func (f *fakeNotifier) NotifyAck(messageID string) { f.ackID = messageID }
func (f *fakeNotifier) NotifyDeleted(
	messageID string,
	peer types.GhostID,
	alias string,
	ts time.Time,
	outgoing bool,
) {
	f.deletedID, f.deletedPeer, f.deletedAlias, f.deletedTime, f.deletedOutgoing =
		messageID, peer, alias, ts, outgoing
}
func (f *fakeNotifier) NotifyEdited(msg Message, alias string) {
	f.edited, f.editedAlias, f.editedSet = msg, alias, true
}
func (f *fakeNotifier) NotifySpec(peer types.GhostID, bs64 []byte) {
	f.spec, f.specPeer, f.specSet = bs64, peer, true
}
func (f *fakeNotifier) NotifyInfo(text string) { f.infoText = text }

const testUUID = "123e4567-e89b-12d3-a456-426614174000"

func incoming(msg *protocol.GhostMessage) *protocol.Incoming {
	return &protocol.Incoming{Message: msg, Peer: peer.ID("peer-node")}
}

func TestRouterDispatchesTextToTextHandler(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_TEXT,
		Id:       testUUID,
		Text:     "<b>hi</b>\nline2",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.recvFrom != "Alice" {
		t.Fatalf("❌ recvFrom = %q, want Alice", notifier.recvFrom)
	}
	if !strings.Contains(notifier.recvText, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("❌ recvText does not contain escaped text: %s", notifier.recvText)
	}
	if notifier.incomingAlias != "Alice" || notifier.incomingText != "<b>hi</b>\nline2" || notifier.incomingPeer != "peer-1" {
		t.Fatalf("❌ NotifyIncomingMessage(%q, %q, %q), want the raw body (Alice, <b>hi</b>\\nline2, peer-1)",
			notifier.incomingAlias, notifier.incomingText, notifier.incomingPeer)
	}
}

func TestRouterDispatchesReaction(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	msgID := "123e4567-e89b-12d3-a456-426614174001"

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_REACTION,
		Id:       testUUID,
		Text:     msgID,
		Blob:     []byte("heart"),
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.reactionID != msgID || notifier.reactionFrom != "peer-1" || notifier.reactionCode != "heart" {
		t.Fatalf("❌ NotifyReaction(%q, %q, %q), want (%q, peer-1, heart)",
			notifier.reactionID, notifier.reactionFrom, notifier.reactionCode, msgID)
	}
}

func TestRouterDispatchesReactionRemoval(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	msgID := "123e4567-e89b-12d3-a456-426614174001"

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_REACTION_DELETE,
		Id:       testUUID,
		Text:     msgID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.reactionDeleteID != msgID || notifier.reactionDeleteFrom != "peer-1" {
		t.Fatalf("❌ NotifyReactionDelete(%q, %q), want (%q, peer-1)",
			notifier.reactionDeleteID, notifier.reactionDeleteFrom, msgID)
	}
}

func TestRouterDeletesMessageFromItsAuthor(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	store := &fakeStore{}
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	data, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.SaveMessage("peer-1", []byte(target.GetId()), data, Received, Incoming); err != nil {
		t.Fatal("❌", err)
	}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     target.GetId(),
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[target.GetId()]; got != Deleted {
		t.Fatalf("❌ stored status = %v, want Deleted", got)
	}
	if notifier.deletedID != target.GetId() ||
		notifier.deletedPeer != "peer-1" ||
		notifier.deletedAlias != "Alice" ||
		notifier.deletedOutgoing ||
		!notifier.deletedTime.Equal(time.Unix(target.GetTimestamp(), 0)) {
		t.Fatalf("❌ NotifyDeleted(%+v), want the incoming row data", notifier)
	}
}

func TestRouterDeletesLocalFileBeforeMessage(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	store := &fakeStore{}
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_FILE, "")
	data, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.SaveMessage("peer-1", []byte(target.GetId()), data, Received, Incoming); err != nil {
		t.Fatal("❌", err)
	}

	files := &fakeFileRepo{}
	router, err := NewRouter(roster, &fakeNotifier{}, &fakeRmbot{}, &fakeMeeter{}, store, files)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     target.GetId(),
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(files.deleted) != 1 || files.deleted[0] != target.GetId() {
		t.Fatalf("❌ deleted files = %v, want [%s]", files.deleted, target.GetId())
	}
}

func TestRouterRejectsDeleteFromAnotherAuthor(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice", "peer-2": "Bob"},
		saved:   map[types.GhostID]bool{"peer-1": true, "peer-2": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	store := &fakeStore{}
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	data, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.SaveMessage("peer-1", []byte(target.GetId()), data, Received, Incoming); err != nil {
		t.Fatal("❌", err)
	}

	files := &fakeFileRepo{}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, files)
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     target.GetId(),
		SenderId: "peer-2",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[target.GetId()]; got != Received {
		t.Fatalf("❌ stored status = %v, want Received", got)
	}
	if len(files.deleted) != 0 {
		t.Fatalf("❌ deleted files = %v, want none", files.deleted)
	}
	if notifier.deletedID != "" {
		t.Fatalf("❌ NotifyDeleted(%q), want no notification", notifier.deletedID)
	}
}

func TestRouterIgnoresDeleteOfUnknownMessage(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     "123e4567-e89b-12d3-a456-426614174099",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.deletedID != "" {
		t.Fatalf("❌ NotifyDeleted(%q), want no notification", notifier.deletedID)
	}
}

func TestRouterIgnoresDeleteWithInvalidID(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     "not-a-uuid",
		SenderId: "peer-1",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an invalid target ID")
	}
	if notifier.deletedID != "" {
		t.Fatal("❌ NotifyDeleted was called for an invalid target ID")
	}
}

func TestRouterEditsMessageFromItsAuthor(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	store := &fakeStore{}
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	data, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.SaveMessage("peer-1", []byte(target.GetId()), data, Received, Incoming); err != nil {
		t.Fatal("❌", err)
	}
	replacement, err := EditPayload(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT,
		Id:       testUUID,
		Text:     target.GetId(),
		Blob:     replacement,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[target.GetId()]; got != Redacted {
		t.Fatalf("❌ stored status = %v, want Redacted", got)
	}
	edited := new(protocol.GhostMessage)
	if err := proto.Unmarshal(store.raw[target.GetId()], edited); err != nil {
		t.Fatal("❌", err)
	}
	if edited.GetId() != target.GetId() || edited.GetSenderId() != "peer-1" ||
		edited.GetTimestamp() != target.GetTimestamp() || edited.GetType() != protocol.GhostMessage_TEXT ||
		edited.GetText() != "new" {
		t.Fatalf("❌ edited body = %+v, want the original identity and the new text", edited)
	}
	if !notifier.editedSet || notifier.editedAlias != "Alice" || notifier.edited.Status != Redacted {
		t.Fatalf("❌ NotifyEdited(%+v, %q), want a redacted incoming row for Alice",
			notifier.edited, notifier.editedAlias)
	}
}

func TestRouterRejectsEditFromAnotherAuthor(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice", "peer-2": "Bob"},
		saved:   map[types.GhostID]bool{"peer-1": true, "peer-2": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	store := &fakeStore{}
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	data, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.SaveMessage("peer-1", []byte(target.GetId()), data, Received, Incoming); err != nil {
		t.Fatal("❌", err)
	}
	replacement, err := EditPayload(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "hijacked",
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT,
		Id:       testUUID,
		Text:     target.GetId(),
		Blob:     replacement,
		SenderId: "peer-2",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[target.GetId()]; got != Received {
		t.Fatalf("❌ stored status = %v, want Received", got)
	}
	if notifier.editedSet {
		t.Fatalf("❌ NotifyEdited(%+v), want no notification", notifier.edited)
	}
}

func TestRouterIgnoresEditOfUnknownMessage(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	replacement, err := EditPayload(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT,
		Id:       testUUID,
		Text:     "123e4567-e89b-12d3-a456-426614174099",
		Blob:     replacement,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.editedSet {
		t.Fatalf("❌ NotifyEdited(%+v), want no notification", notifier.edited)
	}
}

func TestRouterIgnoresInvalidEdit(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	for name, msg := range map[string]*protocol.GhostMessage{
		"bad target ID": {
			Type:     protocol.GhostMessage_EDIT,
			Id:       testUUID,
			Text:     "not-a-uuid",
			Blob:     []byte("payload"),
			SenderId: "peer-1",
		},
		"bad payload": {
			Type:     protocol.GhostMessage_EDIT,
			Id:       testUUID,
			Text:     testUUID,
			Blob:     []byte("not a message"),
			SenderId: "peer-1",
		},
		"empty payload": {
			Type:     protocol.GhostMessage_EDIT,
			Id:       testUUID,
			Text:     testUUID,
			SenderId: "peer-1",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if eff := router.Update(incoming(msg)); eff != nil {
				t.Fatal("❌ expected no effect for an invalid edit")
			}
			if notifier.editedSet {
				t.Fatalf("❌ NotifyEdited(%+v), want no notification", notifier.edited)
			}
		})
	}
}

func TestRouterIgnoresInvalidReaction(t *testing.T) {
	t.Parallel()

	tests := map[string]*protocol.GhostMessage{
		"bad message ID": {
			Type:     protocol.GhostMessage_REACTION,
			Id:       testUUID,
			Text:     "not-a-uuid",
			Blob:     []byte("heart"),
			SenderId: "peer-1",
		},
		"bad code": {
			Type:     protocol.GhostMessage_REACTION,
			Id:       testUUID,
			Text:     testUUID,
			Blob:     []byte("hello"),
			SenderId: "peer-1",
		},
	}

	for name, msg := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			router, _, notifier := newTestRouter(t)
			if eff := router.Update(incoming(msg)); eff != nil {
				t.Fatal("❌ expected no effect for an invalid reaction")
			}
			if notifier.reactionID != "" {
				t.Fatalf("❌ NotifyReaction was called with %q", notifier.reactionID)
			}
		})
	}
}

func TestRouterUpdatesANameFromAContact(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "old"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	meet := &fakeMeeter{updated: true}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET_UPDATE,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "update" {
		t.Fatalf("❌ meet calls = %v, want [update]", meet.calls)
	}
	if meet.from != "peer-1" || meet.alias != "Alice" {
		t.Fatalf("❌ PeerUpdated(%q, %q), want (peer-1, Alice)", meet.from, meet.alias)
	}
	if !strings.Contains(notifier.meetText, "Alice") {
		t.Fatalf("❌ meet notification = %q, want it to mention Alice", notifier.meetText)
	}
}

// The old MEET from a saved contact is the legacy alias update.
func TestRouterLegacyMeetFromAContactIsAnUpdate(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "old"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	meet := &fakeMeeter{updated: true}
	router, err := NewRouter(roster, &fakeNotifier{}, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "update" {
		t.Fatalf("❌ meet calls = %v, want [update] for the legacy MEET", meet.calls)
	}
}

// The old MEET from an unknown peer is still a meet request, so old clients can
// start the handshake while they are being upgraded.
func TestRouterLegacyMeetFromAnUnknownPeerIsARequest(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{},
		saved:   map[types.GhostID]bool{},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	meet := &fakeMeeter{requestResult: handshake.RequestStored}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "request" {
		t.Fatalf("❌ meet calls = %v, want [request] for the legacy MEET", meet.calls)
	}
	if notifier.meetReqID != "peer-1" || notifier.meetReqAs != "Alice" {
		t.Fatalf("❌ NotifyMeetRequest(%q, %q), want (peer-1, Alice)", notifier.meetReqID, notifier.meetReqAs)
	}
}

func TestRouterAsksAboutAMeetRequestFromAnUnknownPeer(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{},
		saved:   map[types.GhostID]bool{},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	meet := &fakeMeeter{requestResult: handshake.RequestStored}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET_REQUEST,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "request" {
		t.Fatalf("❌ meet calls = %v, want [request]", meet.calls)
	}
	wantNode := types.PeerID(peer.ID("peer-node").String())
	if meet.from != "peer-1" || meet.node != wantNode || meet.alias != "Alice" {
		t.Fatalf("❌ PeerRequested(%q, %q, %q), want (peer-1, %q, Alice)",
			meet.from, meet.node, meet.alias, wantNode)
	}
	if notifier.meetReqID != "peer-1" || notifier.meetReqAs != "Alice" {
		t.Fatalf("❌ NotifyMeetRequest(%q, %q), want (peer-1, Alice)", notifier.meetReqID, notifier.meetReqAs)
	}
	if notifier.meetText != "" {
		t.Fatalf("❌ NotifyMeet(%q) for an unknown peer, want only the prompt", notifier.meetText)
	}
}

func TestRouterHandlesMeetAccept(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{},
		saved:   map[types.GhostID]bool{},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	meet := &fakeMeeter{accepted: true}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET_ACCEPT,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "accept" {
		t.Fatalf("❌ meet calls = %v, want [accept]", meet.calls)
	}
	if !strings.Contains(notifier.meetText, "accepted") {
		t.Fatalf("❌ meet notification = %q, want an acceptance", notifier.meetText)
	}
}

func TestRouterHandlesMeetDecline(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{},
		saved:   map[types.GhostID]bool{},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	meet := &fakeMeeter{declined: true}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET_DECLINE,
		Text:     "Alice",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(meet.calls) != 1 || meet.calls[0] != "decline" {
		t.Fatalf("❌ meet calls = %v, want [decline]", meet.calls)
	}
	if !strings.Contains(notifier.meetText, "declined") {
		t.Fatalf("❌ meet notification = %q, want a decline", notifier.meetText)
	}
}

// A peer that is not a contact cannot write into the history, but its MEET is
// exactly how it asks to become one.
func TestRouterDropsMessagesFromUnknownPeers(t *testing.T) {
	t.Parallel()

	router, roster, notifier := newTestRouter(t)
	roster.saved = map[types.GhostID]bool{}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_TEXT,
		Id:       testUUID,
		Text:     "hi",
		SenderId: "peer-1",
	}))
	if eff != nil {
		t.Fatal("❌ expected no effect for a message from an unknown peer")
	}
	if notifier.recvID != "" || notifier.recvText != "" {
		t.Fatalf("❌ the message was rendered: id=%q text=%q", notifier.recvID, notifier.recvText)
	}
}

func TestRouterAllowsMessagesFromPendingMeetPeer(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	node := types.PeerID(peer.ID("peer-node").String())
	meet := &fakeMeeter{pending: map[types.PeerID]bool{node: true}}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_TEXT,
		Id:       testUUID,
		Text:     "hello",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect for a peer with a pending meet request")
	}
	drain(t, router, eff)
	if notifier.recvID != testUUID || notifier.recvText == "" {
		t.Fatalf("❌ recv = (%q, %q), want the pending meet peer message", notifier.recvID, notifier.recvText)
	}
}

func newTestRouter(t *testing.T) (*Router, *fakeRoster, *fakeNotifier) {
	t.Helper()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}

	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	return router, roster, notifier
}

func drain(t *testing.T, model core.Model, eff core.Effect) {
	t.Helper()
	for eff != nil {
		next := eff()
		if next == nil {
			return
		}
		eff = model.Update(next)
	}
}

func TestNewRouterRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	if _, err := NewRouter(nil, &fakeNotifier{}, &fakeRmbot{}, &fakeMeeter{}, &fakeStore{}, nil); err == nil {
		t.Fatal("❌ NewRouter(nil roster) succeeded, want error")
	}
	if _, err := NewRouter(&fakeRoster{}, nil, &fakeRmbot{}, &fakeMeeter{}, &fakeStore{}, nil); err == nil {
		t.Fatal("❌ NewRouter(nil notify) succeeded, want error")
	}
	if _, err := NewRouter(&fakeRoster{}, &fakeNotifier{}, nil, &fakeMeeter{}, &fakeStore{}, nil); err == nil {
		t.Fatal("❌ NewRouter(nil rmbot) succeeded, want error")
	}
	if _, err := NewRouter(&fakeRoster{}, &fakeNotifier{}, &fakeRmbot{}, nil, &fakeStore{}, nil); err == nil {
		t.Fatal("❌ NewRouter(nil meet) succeeded, want error")
	}
	if _, err := NewRouter(&fakeRoster{}, &fakeNotifier{}, &fakeRmbot{}, &fakeMeeter{}, nil, nil); err == nil {
		t.Fatal("❌ NewRouter(nil message state) succeeded, want error")
	}
}

func TestRouterIgnoresUnknownMessages(t *testing.T) {
	t.Parallel()

	router, _, _ := newTestRouter(t)

	if eff := router.Update("not a message"); eff != nil {
		t.Fatal("❌ expected no effect for non-GhostMessage input")
	}
	if eff := router.Update(incoming(&protocol.GhostMessage{Type: protocol.GhostMessage_Type(999)})); eff != nil {
		t.Fatal("❌ expected no effect for an unknown GhostMessage type")
	}
}

func TestRouterDropsUnknownMessages(t *testing.T) {
	t.Parallel()

	router, roster, _ := newTestRouter(t)
	roster.saved = map[types.GhostID]bool{}

	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_Type(999),
		SenderId: "peer-1",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an unknown type from an unknown peer")
	}
}

func TestRouterDispatchesHTML(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_HTML,
		Id:       testUUID,
		Text:     "<b>hi</b>",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.htmlFrom != "Alice" || notifier.htmlText != "<b>hi</b>" {
		t.Fatalf("❌ NotifyRecvHTML(%q, %q), want (Alice, <b>hi</b>)", notifier.htmlFrom, notifier.htmlText)
	}
	if notifier.incomingText != "<b>hi</b>" {
		t.Fatalf("❌ incoming message = %q, want the body as it arrived", notifier.incomingText)
	}
}

func TestRouterDispatchesImage(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_IMAGE,
		Id:       testUUID,
		Blob:     []byte{1, 2, 3},
		Text:     "pic",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.imageFrom != "Alice" || notifier.imageBs64 != "AQID" || notifier.imageTitle != "pic" {
		t.Fatalf("❌ NotifyImage(%q, %q, %q), want (Alice, AQID, pic)",
			notifier.imageFrom, notifier.imageBs64, notifier.imageTitle)
	}
	if notifier.incomingAlias != "Alice" || notifier.incomingText != "pic" || notifier.incomingPeer != "peer-1" {
		t.Fatalf("❌ NotifyIncomingMessage(%q, %q, %q), want the image title (Alice, pic, peer-1)",
			notifier.incomingAlias, notifier.incomingText, notifier.incomingPeer)
	}
}

// TestRouterAnnouncesAnImageWithoutACaption covers the one message that has no
// text to announce: a photo sent without a caption still has to say something in
// the notification shade.
func TestRouterAnnouncesAnImageWithoutACaption(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_IMAGE,
		Id:       testUUID,
		Blob:     []byte{1, 2, 3},
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.incomingText != "Photo" {
		t.Fatalf("❌ incoming message = %q, want the fallback Photo", notifier.incomingText)
	}
}

func TestRouterDispatchesSubscribe(t *testing.T) {
	t.Parallel()

	router, roster, notifier := newTestRouter(t)

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_SUBSCRIBE,
		Id:       testUUID,
		Text:     "ghost-room-news",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(roster.rooms) != 1 || roster.rooms[0] != "ghost-room-news" {
		t.Fatalf("❌ JoinRoom(%v), want [ghost-room-news]", roster.rooms)
	}
	if !strings.Contains(notifier.subText, "ghost-room-news") {
		t.Fatalf("❌ subscribe notification = %q, want it to mention the room", notifier.subText)
	}
}

func TestRouterIgnoresSubscribeWithInvalidRoom(t *testing.T) {
	t.Parallel()

	router, roster, _ := newTestRouter(t)

	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type: protocol.GhostMessage_SUBSCRIBE,
		Text: "not-a-room",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an invalid room")
	}
	if len(roster.rooms) != 0 {
		t.Fatal("❌ JoinRoom was called for an invalid room")
	}
}

func TestRouterDispatchesUnsubscribe(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	notifier := &fakeNotifier{}
	rmbot := &fakeRmbot{}

	router, err := NewRouter(roster, notifier, rmbot, &fakeMeeter{}, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_UNSUBSCRIBE,
		Id:       testUUID,
		Text:     "ghost-room-news",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if len(roster.exitedRooms) != 1 || roster.exitedRooms[0] != "ghost-room-news" {
		t.Fatalf("❌ ExitRoom(%v), want [ghost-room-news]", roster.exitedRooms)
	}
	if roster.deletedSpec != "peer-1" {
		t.Fatalf("❌ DeleteBotSpec(%q), want peer-1", roster.deletedSpec)
	}
	if len(rmbot.confirmed) != 1 || rmbot.confirmed[0] != "peer-1" {
		t.Fatalf("❌ Confirm(%v), want [peer-1]", rmbot.confirmed)
	}
	if !notifier.specSet || len(notifier.spec) != 0 {
		t.Fatalf("❌ the spec was not reset: specSet=%v spec=%q, want an empty payload",
			notifier.specSet, notifier.spec)
	}
	if !strings.Contains(notifier.unsubText, "ghost-room-news") {
		t.Fatalf("❌ unsubscribe notification = %q, want it to mention the room", notifier.unsubText)
	}
}

// TestRouterResetsTheBotMenuWhenTheBotStops covers the client side of /stop as
// one business rule: the manifest arrives on BOT/MANIFEST, and the unsubscribe
// control drops it and tells the UI, so the open chat falls back to the base
// command menu (/start). Without the notification the chat keeps the commands
// of the bot that stopped — the roster refresh does not reach an open chat.
func TestRouterResetsTheBotMenuWhenTheBotStops(t *testing.T) {
	t.Parallel()

	router, roster, notifier := newTestRouter(t)

	// the manifest of a running bot, like the one /start sends
	manifest := &protocol.GhostBotManifest{
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/help", Type: protocol.GhostBot_HELP},
		},
	}
	payload, err := proto.Marshal(&protocol.GhostBot{
		Type:     protocol.GhostBot_MANIFEST,
		Manifest: manifest,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_BOT,
		Blob:     payload,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect for the manifest")
	}
	drain(t, router, eff)

	if len(roster.specs["peer-1"]) == 0 {
		t.Fatal("❌ the manifest was not stored")
	}
	if !bytes.Equal(roster.specs["peer-1"], notifier.spec) {
		t.Fatalf("❌ stored %q, published %q, want the same manifest",
			roster.specs["peer-1"], notifier.spec)
	}

	// the bot stops: the manifest goes and the UI is told to reset the menu
	eff = router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_UNSUBSCRIBE,
		Id:       testUUID,
		Text:     "ghost-room-news",
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect for UNSUBSCRIBE")
	}
	drain(t, router, eff)

	if roster.deletedSpec != "peer-1" {
		t.Fatalf("❌ DeleteBotSpec(%q), want peer-1", roster.deletedSpec)
	}
	if !notifier.specSet || len(notifier.spec) != 0 {
		t.Fatalf("❌ the menu was not reset: specSet=%v spec=%q, want an empty spec",
			notifier.specSet, notifier.spec)
	}
}

func TestRouterDispatchesAck(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{saved: map[types.GhostID]bool{"peer-1": true}}
	store := &fakeStore{peers: map[string]types.GhostID{testUUID: "peer-1"}}
	notifier := &fakeNotifier{}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_ACK,
		Text:     testUUID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[testUUID]; got != Delivered {
		t.Fatalf("❌ message status = %v, want Delivered", got)
	}
	if notifier.ackID != testUUID {
		t.Fatalf("❌ NotifyAck(%q), want %q", notifier.ackID, testUUID)
	}
}

func TestRouterEditAckReleasesTarget(t *testing.T) {
	t.Parallel()

	const editID = "123e4567-e89b-12d3-a456-426614174002"
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "new")
	target.Id = testUUID
	targetData, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	control := protocol.NewEditMessage("peer-1", testUUID, []byte("replacement"))
	control.Id = editID
	controlData, err := proto.Marshal(control)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeStore{
		raw:        map[string][]byte{testUUID: targetData, editID: controlData},
		statuses:   map[string]Status{testUUID: Redacted, editID: WaitForAck},
		peers:      map[string]types.GhostID{testUUID: "peer-1", editID: "peer-1"},
		directions: map[string]Direction{testUUID: Outgoing, editID: Outgoing},
	}
	notifier := &fakeNotifier{}
	router, err := NewRouter(&fakeRoster{saved: map[types.GhostID]bool{"peer-1": true}},
		notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT_ACK,
		Text:     editID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if got := store.statuses[editID]; got != Delivered {
		t.Fatalf("❌ EDIT status = %v, want Delivered", got)
	}
	if got := store.statuses[testUUID]; got != RedactedDelivered {
		t.Fatalf("❌ edited message status = %v, want RedactedDelivered", got)
	}
	if notifier.ackID != testUUID {
		t.Fatalf("❌ NotifyAck(%q), want the edited message %q", notifier.ackID, testUUID)
	}

	// A duplicate ACK must still repaint the row: its first frame may have
	// raced with the Edit frame and been replaced.
	notifier.ackID = ""
	eff = router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT_ACK,
		Text:     editID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect for the duplicate ACK")
	}
	drain(t, router, eff)
	if notifier.ackID != testUUID {
		t.Fatalf("❌ duplicate NotifyAck(%q), want the edited message %q", notifier.ackID, testUUID)
	}
}

func TestRouterIgnoresAckFromWrongPeer(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{saved: map[types.GhostID]bool{"peer-1": true}}
	store := &fakeStore{peers: map[string]types.GhostID{testUUID: "peer-2"}}
	notifier := &fakeNotifier{}
	router, err := NewRouter(roster, notifier, &fakeRmbot{}, &fakeMeeter{}, store, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_ACK,
		Text:     testUUID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.ackID != "" {
		t.Fatalf("❌ NotifyAck(%q) for an ACK from a wrong peer", notifier.ackID)
	}
	if _, ok := store.statuses[testUUID]; ok {
		t.Fatalf("❌ a wrong-peer ACK stored status %v", store.statuses[testUUID])
	}
}

func TestRouterMeetAckMarksDelivered(t *testing.T) {
	t.Parallel()

	roster := &fakeRoster{
		aliases: map[types.GhostID]string{"peer-1": "Alice"},
		saved:   map[types.GhostID]bool{"peer-1": true},
		specs:   make(map[types.GhostID][]byte),
	}
	meet := &fakeMeeter{}
	router, err := NewRouter(roster, &fakeNotifier{}, &fakeRmbot{}, meet, &fakeStore{}, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET_ACK,
		SenderId: "ghost-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if !meet.delivered || meet.from != "ghost-1" {
		t.Fatalf("❌ PeerDelivered call = (%v, %q), want (true, ghost-1)", meet.delivered, meet.from)
	}
}

func TestRouterIgnoresAckWithInvalidID(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)

	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type: protocol.GhostMessage_ACK,
		Text: "not-a-uuid",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an invalid ACK id")
	}
	if notifier.ackID != "" {
		t.Fatal("❌ NotifyAck was called for an invalid ACK id")
	}
}

func TestRouterDispatchesSpec(t *testing.T) {
	t.Parallel()

	manifest := &protocol.GhostBotManifest{
		Room: "ghost-room-bot-test",
		Commands: []*protocol.GhostBotManifest_Command{
			{Name: "/start", Desc: "start the bot", Type: protocol.GhostBot_START},
			{Name: "/ping", Arg: "text", Desc: "ping", Type: protocol.GhostBot_CUSTOM},
		},
	}
	payload, err := proto.Marshal(&protocol.GhostBot{
		Type:     protocol.GhostBot_MANIFEST,
		Manifest: manifest,
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	router, roster, notifier := newTestRouter(t)
	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_BOT,
		Blob:     payload,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if roster.botMarked != "peer-1" {
		t.Fatalf("❌ SetBot(%q), want peer-1: a spec declares its sender a bot", roster.botMarked)
	}
	if !notifier.specSet {
		t.Fatal("❌ NotifySpec was not called")
	}
	if notifier.specPeer != "peer-1" {
		t.Fatalf("❌ NotifySpec peer = %q, want peer-1", notifier.specPeer)
	}
	if !bytes.Equal(roster.specs["peer-1"], notifier.spec) {
		t.Fatal("❌ roster spec and notified spec differ")
	}
	got, err := protocol.UnmarshalBotManifest(notifier.spec)
	if err != nil {
		t.Fatalf("❌ NotifySpec sent an invalid manifest: %v", err)
	}
	if !proto.Equal(got, manifest) {
		t.Fatal("❌ notified manifest differs from the received one")
	}
	if notifier.infoText == "" {
		t.Fatal("❌ NotifyInfo was not called")
	}
}

func TestRouterIgnoresInvalidBotFrames(t *testing.T) {
	t.Parallel()

	valid := &protocol.GhostBotManifest_Command{
		Name: "/start",
		Type: protocol.GhostBot_START,
	}
	tests := []struct {
		name  string
		frame *protocol.GhostBot
		blob  []byte
	}{
		{
			name: "malformed frame",
			blob: []byte("not a frame"),
		},
		{
			name: "missing manifest",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_MANIFEST,
			},
		},
		{
			name: "session frame from the bot",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_START,
			},
		},
		{
			name: "command without slash",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_MANIFEST,
				Manifest: &protocol.GhostBotManifest{Commands: []*protocol.GhostBotManifest_Command{
					{Name: "start", Type: protocol.GhostBot_START},
				}},
			},
		},
		{
			name: "duplicate command",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_MANIFEST,
				Manifest: &protocol.GhostBotManifest{Commands: []*protocol.GhostBotManifest_Command{
					valid, valid,
				}},
			},
		},
		{
			name: "unknown kind",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_MANIFEST,
				Manifest: &protocol.GhostBotManifest{Commands: []*protocol.GhostBotManifest_Command{
					{Name: "/start", Type: protocol.GhostBot_Type(99)},
				}},
			},
		},
		{
			name: "room too long",
			frame: &protocol.GhostBot{
				Type: protocol.GhostBot_MANIFEST,
				Manifest: &protocol.GhostBotManifest{
					Room:     strings.Repeat("x", 257),
					Commands: []*protocol.GhostBotManifest_Command{valid},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blob := tt.blob
			if tt.frame != nil {
				var err error
				blob, err = proto.Marshal(tt.frame)
				if err != nil {
					t.Fatal("❌", err)
				}
			}

			router, roster, notifier := newTestRouter(t)
			if eff := router.Update(incoming(&protocol.GhostMessage{
				Type:     protocol.GhostMessage_BOT,
				Blob:     blob,
				SenderId: "peer-1",
			})); eff != nil {
				t.Fatal("❌ expected no effect")
			}
			if roster.botMarked != "" {
				t.Fatalf("❌ SetBot(%q) was called", roster.botMarked)
			}
			if notifier.specSet {
				t.Fatal("❌ NotifySpec was called")
			}
		})
	}
}

func TestRouterIgnoresMeetWithInvalidAlias(t *testing.T) {
	t.Parallel()

	router, roster, _ := newTestRouter(t)

	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type: protocol.GhostMessage_MEET_REQUEST,
		Text: "abcd",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an invalid alias")
	}
	if roster.aliases["peer-1"] != "Alice" {
		t.Fatalf("❌ alias was changed to %q, want Alice", roster.aliases["peer-1"])
	}
}

func TestRouterDispatchesForward(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	inner := &protocol.GhostMessage{Type: protocol.GhostMessage_HTML, Text: "<div>digest</div>"}
	payload, err := proto.Marshal(inner)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_FORWARD,
		Id:       testUUID,
		Text:     "Forwarded from Alice · 15:25",
		Blob:     payload,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, router, eff)

	if notifier.forwardID != testUUID || notifier.forwardFrom != "Alice" {
		t.Fatalf("❌ NotifyForwardFrom(%q, %q), want (%q, Alice)", notifier.forwardID, notifier.forwardFrom, testUUID)
	}
	if notifier.forwardNote != "Forwarded from Alice · 15:25" {
		t.Fatalf("❌ forward note = %q", notifier.forwardNote)
	}
	if notifier.forwardInner == nil || notifier.forwardInner.GetText() != inner.GetText() {
		t.Fatalf("❌ forward inner = %v, want %q", notifier.forwardInner, inner.GetText())
	}
	if notifier.incomingText != inner.GetText() {
		t.Fatalf("❌ incoming preview = %q, want the inner body", notifier.incomingText)
	}
}

func TestRouterRejectsNestedForward(t *testing.T) {
	t.Parallel()

	router, _, notifier := newTestRouter(t)
	nested, err := proto.Marshal(&protocol.GhostMessage{Type: protocol.GhostMessage_FORWARD, Text: "nested"})
	if err != nil {
		t.Fatal("❌", err)
	}

	if eff := router.Update(incoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_FORWARD,
		Id:       testUUID,
		Text:     "Forwarded",
		Blob:     nested,
		SenderId: "peer-1",
	})); eff != nil {
		t.Fatal("❌ expected no effect for a nested FORWARD")
	}
	if notifier.forwardID != "" {
		t.Fatalf("❌ NotifyForwardFrom was called with %q", notifier.forwardID)
	}
}

type fakeFileRepo struct {
	deleted []string
}

func (f *fakeFileRepo) Delete(id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}
