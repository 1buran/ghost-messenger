package chat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeChannel struct {
	msg       *protocol.GhostMessage
	data      []byte
	to        types.PeerID
	err       error
	connected map[types.PeerID]bool
	attempts  []types.PeerID
	signed    bool
	sign      []byte
}

func (f *fakeChannel) Send(_ context.Context, data []byte, to types.PeerID) error {
	f.attempts = append(f.attempts, to)
	f.data = data
	f.msg = &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, f.msg); err != nil {
		return err
	}
	f.to = to
	return f.err
}

func (f *fakeChannel) SendSigned(ctx context.Context, data, sign []byte, to types.PeerID) error {
	f.signed = true
	f.sign = append([]byte(nil), sign...)
	return f.Send(ctx, data, to)
}

func (f *fakeChannel) Sign([]byte) ([]byte, error) { return []byte("signature"), nil }

func (f *fakeChannel) Connected(id types.PeerID) bool {
	if f.connected == nil {
		return true
	}
	return f.connected[id]
}

type permanentSendFailure struct{}

func (permanentSendFailure) Error() string   { return "permanent send failure" }
func (permanentSendFailure) Permanent() bool { return true }

type fakeRepo struct {
	peer  types.PeerID
	nodes []types.PeerID
	alias string
	saved map[types.GhostID]bool
}

func (f *fakeRepo) PeerID(types.GhostID) types.PeerID { return f.peer }
func (f *fakeRepo) PeerIDs(types.GhostID) ([]types.PeerID, error) {
	if f.nodes != nil {
		return f.nodes, nil
	}
	return []types.PeerID{f.peer}, nil
}
func (f *fakeRepo) Alias(types.GhostID) string { return f.alias }
func (f *fakeRepo) Saved(id types.GhostID) bool {
	if f.saved == nil {
		return true
	}
	return f.saved[id]
}

type fakeNotifier struct {
	sendID    string
	sendText  any
	sendTo    types.GhostID
	sendAlias string

	imageID    string
	imageBs64  string
	imageTitle string
	imageTo    types.GhostID
	imageAlias string

	file      htmlpart.File
	fileTo    types.GhostID
	fileAlias string

	forwardID    string
	forwardNote  string
	forwardInner *protocol.GhostMessage
	forwardTo    types.GhostID
	forwardAlias string

	reactionID         string
	reactionFrom       string
	reactionCode       string
	reactionDeleteID   string
	reactionDeleteFrom string

	alertText string
	failedID  string

	deletedID       string
	deletedPeer     types.GhostID
	deletedAlias    string
	deletedTime     time.Time
	deletedOutgoing bool

	edited      messages.Message
	editedAlias string
	editedSet   bool
}

func (f *fakeNotifier) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	f.sendID, f.sendText, f.sendTo, f.sendAlias = msgID, text, to, alias
}

func (f *fakeNotifier) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	f.imageID, f.imageBs64, f.imageTitle, f.imageTo, f.imageAlias = msgID, bs64, title, to, alias
}

func (f *fakeNotifier) NotifySendFile(file htmlpart.File, to types.GhostID, alias string) {
	f.file, f.fileTo, f.fileAlias = file, to, alias
}

func (f *fakeNotifier) NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string) {
	f.forwardID, f.forwardNote, f.forwardInner, f.forwardTo, f.forwardAlias = msgID, note, inner, to, alias
}

func (f *fakeNotifier) NotifyReaction(messageID, from, code string) {
	f.reactionID, f.reactionFrom, f.reactionCode = messageID, from, code
}

func (f *fakeNotifier) NotifyReactionDelete(messageID, from string) {
	f.reactionDeleteID, f.reactionDeleteFrom = messageID, from
}

func (f *fakeNotifier) NotifyAlert(text string) { f.alertText = text }

func (f *fakeNotifier) NotifyFailed(msgID string) { f.failedID = msgID }

func (f *fakeNotifier) NotifyDeleted(
	msgID string,
	peer types.GhostID,
	alias string,
	ts time.Time,
	outgoing bool,
) {
	f.deletedID, f.deletedPeer, f.deletedAlias, f.deletedTime, f.deletedOutgoing =
		msgID, peer, alias, ts, outgoing
}

func (f *fakeNotifier) NotifyEdited(msg messages.Message, alias string) {
	f.edited, f.editedAlias, f.editedSet = msg, alias, true
}

type savedMessage struct {
	peer      types.GhostID
	direction messages.Direction
	status    messages.Status
	data      []byte
	msg       *protocol.GhostMessage
}

type savedReaction struct {
	msgID string
	from  types.GhostID
	code  string
}

type fakeStore struct {
	records []savedMessage
	err     error

	reactions   []savedReaction
	reactionErr error

	statuses   map[string]messages.Status
	peers      map[string]types.GhostID
	directions map[string]messages.Direction
	statusErr  error

	attempted map[string]bool
	raw       map[string][]byte
}

func (f *fakeStore) SaveMessage(peer types.GhostID, id, data []byte, status messages.Status, direction messages.Direction) ([]byte, error) {
	msg := &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, err
	}
	if f.statuses == nil {
		f.statuses = make(map[string]messages.Status)
	}
	if f.peers == nil {
		f.peers = make(map[string]types.GhostID)
	}
	if f.directions == nil {
		f.directions = make(map[string]messages.Direction)
	}
	f.records = append(f.records, savedMessage{peer: peer, direction: direction, status: status, data: data, msg: msg})
	f.statuses[msg.GetId()] = status
	f.peers[msg.GetId()] = peer
	f.directions[msg.GetId()] = direction
	f.raw[msg.GetId()] = data
	return []byte("suffix"), f.err
}

func (f *fakeStore) RawMessage(id []byte) ([]byte, error) {
	if f.statuses[string(id)] == messages.Deleted {
		return nil, messages.ErrDeleted
	}
	body, ok := f.raw[string(id)]
	if !ok {
		return nil, errors.New("message not found")
	}
	return body, nil
}

func (f *fakeStore) Message(id []byte) (messages.Message, error) {
	body, ok := f.raw[string(id)]
	switch {
	case f.statuses[string(id)] == messages.Deleted:
		return messages.Message{}, messages.ErrDeleted
	case !ok:
		return messages.Message{}, messages.ErrNotFound
	}
	return messages.Message{
		Peer:      f.peers[string(id)],
		Direction: f.directions[string(id)],
		Status:    f.statuses[string(id)],
		Data:      body,
	}, nil
}

func (f *fakeStore) MarkMessageEdited(id, data []byte) error {
	key := string(id)
	if f.statuses[key] == messages.Deleted {
		return messages.ErrDeleted
	}
	if _, ok := f.raw[key]; !ok {
		return messages.ErrNotFound
	}
	f.raw[key] = data

	switch f.statuses[key] {
	case messages.Received:
		f.statuses[key] = messages.Redacted
		return messages.ErrNotSent
	case messages.Queued, messages.Sending:
		return messages.ErrNotSent
	}
	f.statuses[key] = messages.Redacted
	return nil
}

func (f *fakeStore) MarkMessageDeleted(id, data []byte) error {
	key := string(id)
	if f.statuses == nil {
		f.statuses = make(map[string]messages.Status)
	}
	if f.statuses[key] == messages.Deleted {
		return messages.ErrDeleted
	}
	if _, ok := f.raw[key]; !ok {
		return messages.ErrNotFound
	}
	needsRemote := true
	if f.statuses[key] == messages.Queued {
		needsRemote = f.attempted[key]
	}
	f.statuses[key] = messages.Deleted
	f.raw[key] = data
	if needsRemote {
		return nil
	}
	return messages.ErrNotSent
}

func (f *fakeStore) StartMessageSend(id []byte) (messages.QueuedMessage, bool, error) {
	if f.statusErr != nil {
		return messages.QueuedMessage{}, false, f.statusErr
	}
	key := string(id)
	if f.statuses[key] != messages.Queued {
		return messages.QueuedMessage{}, false, nil
	}
	f.statuses[key] = messages.Sending
	if f.attempted == nil {
		f.attempted = make(map[string]bool)
	}
	f.attempted[key] = true
	return messages.QueuedMessage{ID: append([]byte(nil), id...), Peer: f.peers[key]}, true, nil
}

func (f *fakeStore) AwaitMessageAck(id []byte) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	key := string(id)
	if f.statuses[key] == messages.Sending || f.statuses[key] == messages.Queued {
		f.statuses[key] = messages.WaitForAck
	}
	return nil
}

func (f *fakeStore) RequeueMessage(id []byte) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	key := string(id)
	if f.statuses[key] == messages.Sending || f.statuses[key] == messages.WaitForAck {
		f.statuses[key] = messages.Queued
	}
	return nil
}

func (f *fakeStore) UnqueueMessage([]byte) error { return nil }

func (f *fakeStore) FailMessage(id []byte) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	key := string(id)
	switch f.statuses[key] {
	case messages.Delivered, messages.Received, messages.Failed:
		return nil
	}
	f.statuses[key] = messages.Failed
	return nil
}

func (f *fakeStore) Reaction(msgID string, from types.GhostID) (string, bool, error) {
	if f.reactionErr != nil {
		return "", false, f.reactionErr
	}
	for _, reaction := range slices.Backward(f.reactions) {

		if reaction.msgID != msgID || reaction.from != from {
			continue
		}
		if reaction.code == "" {
			return "", false, nil
		}
		return reaction.code, true, nil
	}
	return "", false, nil
}

func (f *fakeStore) SaveReactionEvent(msgID string, from types.GhostID, code string, _ string) error {
	f.reactions = append(f.reactions, savedReaction{msgID: msgID, from: from, code: code})
	return f.reactionErr
}

func (f *fakeStore) DeleteReactionEvent(msgID string, from types.GhostID, _ string) error {
	f.reactions = append(f.reactions, savedReaction{msgID: msgID, from: from})
	return f.reactionErr
}

type fakeLog struct {
	event     *protocol.GhostMessagesLog
	messageID string
	err       error
	created   uint64
}

func (f *fakeLog) Create(
	chat types.GhostID,
	device types.PeerID,
	account types.GhostID,
	messageID string,
	build msglog.Builder,
) (*protocol.GhostMessagesLog, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.event != nil && f.messageID == messageID {
		return f.event, nil
	}
	event, err := build(1, f.created+1)
	if err != nil {
		return nil, err
	}
	f.created++
	f.event = event
	f.messageID = messageID
	return event, nil
}

func newTestService() (Service, *fakeChannel, *fakeRepo, *fakeNotifier, *fakeStore) {
	channel := &fakeChannel{}
	repo := &fakeRepo{peer: "peer-1", alias: "Alice"}
	notify := &fakeNotifier{}
	rec := &fakeStore{raw: make(map[string][]byte)}
	svc := NewService("me", "Me", channel, repo, time.Second, notify, rec, nil, "device-1", nil)
	return svc, channel, repo, notify, rec
}

func TestServiceCreatesOutgoingLogOnDelivery(t *testing.T) {
	t.Parallel()

	svc, channel, repo, _, _ := newTestService()
	repo.nodes = []types.PeerID{"node-1"}
	channel.connected = map[types.PeerID]bool{"node-1": true}
	log := &fakeLog{}
	svc.create = log.Create

	id, err := svc.SaveText("hello", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if log.event != nil {
		t.Fatal("❌ queued message was logged before delivery")
	}
	if err := svc.Deliver([]byte(id)); err != nil {
		t.Fatal("❌", err)
	}
	if log.created != 1 || log.event == nil {
		t.Fatal("❌ outgoing messages log entry was not created")
	}
	event := log.event
	if event.GetChatId() != "ghost-1:me" ||
		event.GetDeviceId() != "device-1" ||
		string(event.GetSign()) != "signature" {
		t.Fatalf("❌ messages log entry = %+v, want ghost-1:me, device-1 and signature", event)
	}
	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		t.Fatal("❌", err)
	}
	if message.GetId() != id || message.GetOriginGen() == 0 || message.GetOriginSeq() == 0 {
		t.Fatalf("❌ messages log message = %+v, want ID and origin metadata", message)
	}
	if !channel.signed || string(channel.sign) != "signature" {
		t.Fatalf("❌ sent sign = %q, signed=%v, want the created proof", channel.sign, channel.signed)
	}
	if !bytes.Equal(channel.data, event.GetPayload()) {
		t.Fatal("❌ sent and created payloads differ")
	}
}

func TestServiceRetriesWithCreatedEvent(t *testing.T) {
	t.Parallel()

	svc, channel, repo, _, rec := newTestService()
	repo.nodes = []types.PeerID{"node-1"}
	channel.connected = map[types.PeerID]bool{}
	log := &fakeLog{}
	svc.create = log.Create

	id, err := svc.SaveText("hello", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if log.event != nil {
		t.Fatal("❌ queued message was logged before delivery")
	}

	_ = svc.Deliver([]byte(id))
	if log.created != 1 || log.event == nil {
		t.Fatal("❌ first delivery did not create the event")
	}
	if len(channel.attempts) != 0 {
		t.Fatalf("❌ attempts while offline = %v, want none", channel.attempts)
	}

	channel.connected["node-1"] = true
	if err := svc.Deliver([]byte(id)); err != nil {
		t.Fatal("❌", err)
	}
	if log.created != 1 {
		t.Fatalf("❌ retry created the event again: %d", log.created)
	}
	if !channel.signed || string(channel.sign) != "signature" {
		t.Fatalf("❌ retry sign = %q, signed=%v, want the created proof", channel.sign, channel.signed)
	}
	if got := rec.statuses[id]; got != messages.WaitForAck {
		t.Fatalf("❌ message status = %v, want WaitForAck", got)
	}
}

func TestServiceSendText(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()

	id, err := svc.SendText("<b>hi</b>\nline2", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if id == "" {
		t.Fatal("❌ SendText returned an empty message ID")
	}
	if channel.to != "peer-1" {
		t.Fatalf("❌ channel.to = %q, want peer-1", channel.to)
	}
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_TEXT {
		t.Fatalf("❌ channel.msg = %v, want a TEXT message", channel.msg)
	}
	if got := channel.msg.GetText(); got != "<b>hi</b>\nline2" {
		t.Fatalf("❌ channel message text = %q, want the original text", got)
	}
	if got := fmt.Sprint(notify.sendText); !strings.Contains(got, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("❌ NotifySend text = %s, want escaped text", got)
	}
	if notify.sendTo != "ghost-1" || notify.sendAlias != "Alice" {
		t.Fatalf("❌ NotifySend(%q, %q), want (ghost-1, Alice)", notify.sendTo, notify.sendAlias)
	}
	if len(rec.records) != 1 || !bytes.Equal(rec.records[0].data, channel.data) {
		t.Fatal("❌ stored and sent message payloads differ")
	}
}

func TestServiceQueueDeviceListStoresDurableControl(t *testing.T) {
	t.Parallel()

	svc, _, _, notify, rec := newTestService()
	log := &fakeLog{}
	svc.create = log.Create
	payload := []byte("signed-device-list")

	id, err := svc.QueueDeviceList("ghost-1", payload)
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ QueueDeviceList returned an empty message ID")
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ stored records = %d, want 1", len(rec.records))
	}
	record := rec.records[0]
	if record.msg.GetType() != protocol.GhostMessage_DEVICE_LIST {
		t.Fatalf("❌ message type = %v, want DEVICE_LIST", record.msg.GetType())
	}
	if !bytes.Equal(record.msg.GetBlob(), payload) {
		t.Fatal("❌ stored device list payload changed")
	}
	if record.status != messages.Queued || record.direction != messages.Outgoing {
		t.Fatalf("❌ stored status = %v, direction = %v", record.status, record.direction)
	}
	if notify.sendID != "" {
		t.Fatalf("❌ a control message was rendered in the chat: %q", notify.sendID)
	}
	if log.event != nil {
		t.Fatal("❌ DEVICE_LIST reached the messages log")
	}
}

func TestServiceSendTextWithoutStore(t *testing.T) {
	t.Parallel()

	channel := &fakeChannel{}
	repo := &fakeRepo{peer: "peer-1", alias: "Alice"}
	notify := &fakeNotifier{}
	svc := NewService("me", "Me", channel, repo, time.Second, notify, nil, nil, "device-1", nil)

	id, err := svc.SendText("hi", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ SendText returned an empty message ID")
	}
	if channel.to != "peer-1" {
		t.Fatalf("❌ channel.to = %q, want peer-1", channel.to)
	}
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_TEXT {
		t.Fatalf("❌ channel.msg = %v, want a TEXT message", channel.msg)
	}
	if notify.sendID != id || notify.sendTo != "ghost-1" {
		t.Fatalf("❌ NotifySend = (%q, %q), want (%q, ghost-1)", notify.sendID, notify.sendTo, id)
	}
}

func TestServiceSendRawHTMLWithoutStore(t *testing.T) {
	t.Parallel()

	channel := &fakeChannel{}
	repo := &fakeRepo{peer: "peer-1", alias: "Alice"}
	svc := NewService("me", "Me", channel, repo, time.Second, &fakeNotifier{}, nil, nil, "device-1", nil)

	id, err := svc.SendRawHTML("<b>hi</b>", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ SendRawHTML returned an empty message ID")
	}
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_HTML {
		t.Fatalf("❌ channel.msg = %v, want an HTML message", channel.msg)
	}
	if channel.msg.GetText() != "<b>hi</b>" {
		t.Fatalf("❌ channel message text = %q, want <b>hi</b>", channel.msg.GetText())
	}
}

func TestServiceSetReaction(t *testing.T) {
	t.Parallel()

	svc, _, _, notify, rec := newTestService()
	msgID := "123e4567-e89b-12d3-a456-426614174001"

	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")
	target.Id = msgID
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[msgID] = body

	id, err := svc.SetReaction(msgID, "heart", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ SetReaction returned an empty message ID")
	}

	if len(rec.records) != 1 {
		t.Fatalf("❌ records = %+v, want one queued reaction", rec.records)
	}
	record := rec.records[0]
	if record.msg.GetType() != protocol.GhostMessage_REACTION {
		t.Fatalf("❌ queued type = %v, want REACTION", record.msg.GetType())
	}
	if id != record.msg.GetId() {
		t.Fatalf("❌ SetReaction returned %q, want %q", id, record.msg.GetId())
	}
	if record.msg.GetText() != msgID || string(record.msg.GetBlob()) != "heart" {
		t.Fatalf("❌ reaction = (%q, %q), want (%q, heart)",
			record.msg.GetText(), record.msg.GetBlob(), msgID)
	}
	if record.peer != "ghost-1" || record.direction != messages.Outgoing || record.status != messages.Queued {
		t.Fatalf("❌ queued record = %+v, want a queued outgoing control for ghost-1", record)
	}
	if notify.reactionID != msgID || notify.reactionFrom != "me" || notify.reactionCode != "heart" {
		t.Fatalf("❌ NotifyReaction(%q, %q, %q), want (%q, me, heart)",
			notify.reactionID, notify.reactionFrom, notify.reactionCode, msgID)
	}
	if len(rec.reactions) != 1 {
		t.Fatalf("❌ reactions = %+v, want one saved reaction", rec.reactions)
	}
	if got := rec.reactions[0]; got.msgID != msgID || got.from != "me" || got.code != "heart" {
		t.Fatalf("❌ SaveReaction = %+v, want (%q, me, heart)", got, msgID)
	}
}

func TestServiceToggleReaction(t *testing.T) {
	t.Parallel()

	svc, _, _, notify, rec := newTestService()
	msgID := "123e4567-e89b-12d3-a456-426614174003"

	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")
	target.Id = msgID
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[msgID] = body

	if _, err := svc.ToggleReaction(msgID, "heart", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(rec.records) != 1 || rec.records[0].msg.GetType() != protocol.GhostMessage_REACTION ||
		rec.records[0].msg.GetText() != msgID || string(rec.records[0].msg.GetBlob()) != "heart" {
		t.Fatalf("❌ first toggle records = %+v, want REACTION %q with heart", rec.records, msgID)
	}
	if notify.reactionCode != "heart" {
		t.Fatalf("❌ NotifyReaction code = %q, want heart", notify.reactionCode)
	}

	if _, err := svc.ToggleReaction(msgID, "heart", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(rec.records) != 2 || rec.records[1].msg.GetType() != protocol.GhostMessage_REACTION_DELETE ||
		rec.records[1].msg.GetText() != msgID {
		t.Fatalf("❌ second toggle records = %+v, want REACTION_DELETE %q", rec.records, msgID)
	}
	if notify.reactionDeleteID != msgID || notify.reactionDeleteFrom != "me" {
		t.Fatalf("❌ NotifyReactionDelete(%q, %q), want (%q, me)",
			notify.reactionDeleteID, notify.reactionDeleteFrom, msgID)
	}

	if _, err := svc.ToggleReaction(msgID, "joy", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(rec.records) != 3 || rec.records[2].msg.GetType() != protocol.GhostMessage_REACTION ||
		string(rec.records[2].msg.GetBlob()) != "joy" {
		t.Fatalf("❌ third toggle records = %+v, want REACTION with joy", rec.records)
	}
	for i, record := range rec.records {
		if record.peer != "ghost-1" || record.direction != messages.Outgoing || record.status != messages.Queued {
			t.Fatalf("❌ record %d = %+v, want a queued outgoing control for ghost-1", i, record)
		}
	}

	want := []savedReaction{
		{msgID: msgID, from: "me", code: "heart"},
		{msgID: msgID, from: "me"},
		{msgID: msgID, from: "me", code: "joy"},
	}
	if !slices.Equal(rec.reactions, want) {
		t.Fatalf("❌ reactions = %+v, want %+v", rec.reactions, want)
	}
}

func TestServiceSetReactionRejectsOwnMessage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	msgID := "123e4567-e89b-12d3-a456-426614174002"

	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "mine")
	target.Id = msgID
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[msgID] = body

	if _, err := svc.SetReaction(msgID, "heart", "ghost-1"); err == nil {
		t.Fatal("❌ SetReaction of an own message succeeded, want error")
	}
	if channel.msg != nil {
		t.Fatal("❌ a reaction to an own message reached the network")
	}
	if notify.reactionID != "" || len(rec.reactions) != 0 || len(rec.records) != 0 {
		t.Fatal("❌ a reaction to an own message was saved, queued or shown")
	}
}

func TestServiceSendRawHTML(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	_, err := svc.SendRawHTML("<b>hi</b>\n<b>there</b>", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_HTML {
		t.Fatalf("❌ channel.msg = %v, want an HTML message", channel.msg)
	}
	if got := channel.msg.GetText(); strings.Contains(got, "\n") {
		t.Fatalf("❌ channel message text contains a newline: %q", got)
	}
	if got := fmt.Sprint(notify.sendText); got != "<b>hi</b><b>there</b>" {
		t.Fatalf("❌ NotifySend text = %s, want newlines removed", got)
	}
}

func TestServiceSendImage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	svc.SendImage([]byte{1, 2, 3}, "pic", "ghost-1")

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_IMAGE {
		t.Fatalf("❌ channel.msg = %v, want an IMAGE message", channel.msg)
	}
	if len(channel.msg.GetBlob()) != 3 {
		t.Fatalf("❌ blob length = %d, want 3", len(channel.msg.GetBlob()))
	}
	if notify.imageBs64 != "AQID" || notify.imageTitle != "pic" || notify.imageTo != "ghost-1" {
		t.Fatalf("❌ NotifySendImage(%q, %q, %q), want (AQID, pic, ghost-1)",
			notify.imageBs64, notify.imageTitle, notify.imageTo)
	}
}

func TestServiceRecordsUserMessages(t *testing.T) {
	t.Parallel()

	svc, _, _, _, rec := newTestService()

	if _, err := svc.SendText("hello", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := svc.SendRawHTML("<b>hi</b>", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	svc.SendImage([]byte{1, 2, 3}, "pic", "ghost-1")

	if len(rec.records) != 3 {
		t.Fatalf("❌ recorded %d messages, want 3", len(rec.records))
	}

	kinds := []protocol.GhostMessage_Type{
		protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
	}
	for i, want := range kinds {
		entry := rec.records[i]
		if entry.peer != "ghost-1" || entry.direction != messages.Outgoing {
			t.Fatalf("❌ record %d = %+v, want ghost-1 and Outgoing", i, entry)
		}
		if entry.status != messages.Pending {
			t.Fatalf("❌ record %d status = %v, want Pending", i, entry.status)
		}
		if entry.msg.GetType() != want {
			t.Fatalf("❌ record %d type = %v, want %v", i, entry.msg.GetType(), want)
		}
		if got := rec.statuses[entry.msg.GetId()]; got != messages.Sent {
			t.Fatalf("❌ message %d status = %v, want Sent", i, got)
		}
	}
}

func TestServiceRequeuesRetryableSend(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	channel.err = errors.New("send refused for status test")

	if _, err := svc.SendText("hello", "ghost-1"); err != nil {
		t.Fatal("❌ SendText returned an error for a postponed message:", err)
	}
	if len(rec.records) != 1 || rec.records[0].status != messages.Queued {
		t.Fatalf("❌ records = %+v, want one Queued record", rec.records)
	}
	if got := rec.statuses[rec.records[0].msg.GetId()]; got != messages.Queued {
		t.Fatalf("❌ message status = %v, want Queued", got)
	}
	if notify.failedID != "" {
		t.Fatalf("❌ NotifyFailed(%q), want none for a postponed message", notify.failedID)
	}
	if notify.alertText != "" {
		t.Fatalf("❌ NotifyAlert(%q), want none for a postponed message", notify.alertText)
	}
}

func TestServiceDeliversToConnectedContactNode(t *testing.T) {
	t.Parallel()

	svc, channel, repo, _, rec := newTestService()
	repo.nodes = []types.PeerID{"dead-node", "live-node"}
	channel.connected = map[types.PeerID]bool{"live-node": true}

	id, err := svc.SendText("hello", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(channel.attempts) != 1 || channel.attempts[0] != "live-node" {
		t.Fatalf("❌ attempts = %v, want only live-node", channel.attempts)
	}
	if got := rec.statuses[id]; got != messages.WaitForAck {
		t.Fatalf("❌ message status = %v, want WaitForAck", got)
	}
}

func TestServicePostponesWhenNoContactNodeIsConnected(t *testing.T) {
	t.Parallel()

	svc, channel, repo, notify, rec := newTestService()
	repo.nodes = []types.PeerID{"dead-a", "dead-b"}
	channel.connected = map[types.PeerID]bool{}

	id, err := svc.SendText("hello", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(channel.attempts) != 0 {
		t.Fatalf("❌ attempts = %v, want none", channel.attempts)
	}
	if got := rec.statuses[id]; got != messages.Queued {
		t.Fatalf("❌ message status = %v, want Queued", got)
	}
	if notify.alertText != "" {
		t.Fatalf("❌ NotifyAlert(%q), want none for a postponed message", notify.alertText)
	}
}

func TestServiceFailsPermanentSend(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	channel.err = permanentSendFailure{}

	if _, err := svc.SendText("hello", "ghost-1"); err != nil {
		t.Fatal("❌ SendText returned an error for a failed message:", err)
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ records = %+v, want one record", rec.records)
	}
	if got := rec.statuses[rec.records[0].msg.GetId()]; got != messages.Failed {
		t.Fatalf("❌ message status = %v, want Failed", got)
	}
	if notify.failedID != rec.records[0].msg.GetId() {
		t.Fatalf("❌ NotifyFailed(%q), want %q", notify.failedID, rec.records[0].msg.GetId())
	}
	if notify.alertText != "permanent send failure" {
		t.Fatalf("❌ NotifyAlert(%q), want the permanent error", notify.alertText)
	}
}

func TestServiceControlMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		call     func(Service, *fakeChannel) (string, error)
		wantType protocol.GhostMessage_Type
		wantText string
	}{
		{
			name: "meet request",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetRequest("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_REQUEST,
			wantText: "Alice",
		},
		{
			name: "meet accept",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetAccept("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_ACCEPT,
			wantText: "Alice",
		},
		{
			name: "meet decline",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetDecline("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_DECLINE,
			wantText: "Alice",
		},
		{
			name: "meet update",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendMeetUpdate("Alice", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_MEET_UPDATE,
			wantText: "Alice",
		},
		{
			name: "bot frame",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendBotFrame(&protocol.GhostBot{
					Type:     protocol.GhostBot_MANIFEST,
					Manifest: &protocol.GhostBotManifest{},
				}, "ghost-1")
			},
			wantType: protocol.GhostMessage_BOT,
		},
		{
			name: "subscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendSubscribe("ghost-room-test", "ghost-1")
			},
			wantType: protocol.GhostMessage_SUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "unsubscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendUnsubscribe("ghost-room-test", "ghost-1"), nil
			},
			wantType: protocol.GhostMessage_UNSUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "bot stop",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendBotStop("peer-1", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_TEXT,
			wantText: "/stop",
		},
		{
			name: "ack",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendAck("msg-1", "peer-1", "ghost-1")
			},
			wantType: protocol.GhostMessage_ACK,
			wantText: "msg-1",
		},
		{
			name: "edit ack",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendEditAck("edit-1", "peer-1", "ghost-1")
			},
			wantType: protocol.GhostMessage_EDIT_ACK,
			wantText: "edit-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, _, rec := newTestService()

			_, err := tt.call(svc, channel)
			if err != nil {
				t.Fatal("❌", err)
			}
			if len(rec.records) != 0 {
				t.Fatalf("❌ control message was recorded: %+v", rec.records)
			}
			if len(rec.statuses) != 0 {
				t.Fatalf("❌ control message status was recorded: %+v", rec.statuses)
			}
			if channel.msg == nil || channel.msg.GetType() != tt.wantType {
				t.Fatalf("❌ channel.msg type = %v, want %v", channel.msg.GetType(), tt.wantType)
			}
			if got := channel.msg.GetText(); got != tt.wantText {
				t.Fatalf("❌ channel message text = %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestServiceSendBotStopUsesCapturedPeer(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	svc.SendBotStop("peer-2", "ghost-1")

	if channel.to != "peer-2" {
		t.Fatalf("❌ sent to %q, want the captured peer peer-2", channel.to)
	}
	if notify.alertText != "" {
		t.Fatalf("❌ alert = %q, want none for the best-effort stop", notify.alertText)
	}
}

func TestServiceAckUsesTransportPeerWithoutAlert(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()
	channel.err = errors.New("no addresses")

	err := svc.SendAck("msg-1", "peer-2", "ghost-1")
	if err == nil {
		t.Fatal("❌ SendAck succeeded, want the transport error")
	}
	if channel.to != "peer-2" {
		t.Fatalf("❌ sent to %q, want the transport peer peer-2", channel.to)
	}
	if notify.alertText != "" {
		t.Fatalf("❌ alert = %q, want none for a failed best-effort ACK", notify.alertText)
	}
}

func TestServiceSendFailureAlerts(t *testing.T) {
	t.Parallel()

	var (
		mu     sync.Mutex
		frames []string
	)
	logging.SetSink(func(_ slog.Level, text string) {
		mu.Lock()
		defer mu.Unlock()
		frames = append(frames, text)
	})
	t.Cleanup(func() { logging.SetSink(nil) })

	tests := []struct {
		name      string
		err       error
		wantAlert string
	}{
		{name: "wrapped error", err: fmt.Errorf("❌ send failed: %w", errors.New("boom")), wantAlert: "boom"},
		{name: "plain error", err: errors.New("boom"), wantAlert: "boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, notify, _ := newTestService()
			channel.err = tt.err

			err := svc.SendMeetRequest("Alice", "peer-1")
			if err == nil {
				t.Fatal("❌ SendMeetRequest succeeded, want error")
			}
			if notify.alertText != tt.wantAlert {
				t.Fatalf("❌ NotifyAlert(%q), want %q", notify.alertText, tt.wantAlert)
			}

			mu.Lock()
			defer mu.Unlock()
			var logged bool
			for _, frame := range frames {
				if strings.Contains(frame, "✕ failed to send message") &&
					strings.Contains(frame, tt.err.Error()) {
					logged = true
				}
			}
			if !logged {
				t.Fatalf("❌ no failure log frame, frames = %q", frames)
			}
		})
	}
}

func TestServiceForwardsText(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	at := time.Date(2026, time.October, 20, 15, 25, 0, 0, time.Local)
	raw, err := proto.Marshal(&protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "source-id",
		Text:      "hello",
		SenderId:  "peer-1",
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	wantNote := messages.ForwardNote("Alice", at.Unix())
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ channel.msg = %v, want a FORWARD message", channel.msg)
	}
	if got := channel.msg.GetText(); got != wantNote {
		t.Fatalf("❌ forward note = %q, want %q", got, wantNote)
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(channel.msg.GetBlob(), inner); err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "hello" {
		t.Fatalf("❌ inner = %v %q, want TEXT hello", inner.GetType(), inner.GetText())
	}
	if inner.GetId() != "" || inner.GetSenderId() != "" || inner.GetTimestamp() != 0 {
		t.Fatalf("❌ inner metadata leaked: id=%q sender=%q ts=%d", inner.GetId(), inner.GetSenderId(), inner.GetTimestamp())
	}
	if notify.forwardID == "" || notify.forwardNote != wantNote || notify.forwardTo != "ghost-1" {
		t.Fatalf("❌ NotifySendForward = (%q, %q, %q), want a note and ghost-1", notify.forwardID, notify.forwardNote, notify.forwardTo)
	}
	if len(rec.records) != 1 || rec.records[0].msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ records = %+v, want one FORWARD", rec.records)
	}
}

func TestServiceSaveQuickForwardSendsForwardThenComment(t *testing.T) {
	t.Parallel()

	const sourceID = "123e4567-e89b-12d3-a456-426614174000"

	svc, _, _, notify, rec := newTestService()
	at := time.Date(2026, time.October, 20, 15, 25, 0, 0, time.Local)
	raw, err := proto.Marshal(&protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        sourceID,
		Text:      "hello",
		SenderId:  "peer-1",
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[sourceID] = raw
	rec.peers = map[string]types.GhostID{sourceID: "ghost-1"}
	rec.statuses = map[string]messages.Status{sourceID: messages.Received}

	const target = types.GhostID("ghost-2")
	saved := svc.SaveQuickForward(sourceID, "comment", target)
	if len(saved) != 2 {
		t.Fatalf("❌ SaveQuickForward returned %d messages, want forward and comment", len(saved))
	}
	if len(rec.records) != 2 {
		t.Fatalf("❌ stored %d messages, want forward and comment", len(rec.records))
	}
	if rec.records[0].msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ first stored message = %v, want FORWARD", rec.records[0].msg.GetType())
	}
	if rec.records[1].msg.GetType() != protocol.GhostMessage_TEXT || rec.records[1].msg.GetText() != "comment" {
		t.Fatalf("❌ second stored message = %v %q, want TEXT comment", rec.records[1].msg.GetType(), rec.records[1].msg.GetText())
	}
	if rec.records[0].peer != target || rec.records[1].peer != target {
		t.Fatalf("❌ stored peers = (%q, %q), want %q for both", rec.records[0].peer, rec.records[1].peer, target)
	}
	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(rec.records[0].msg.GetBlob(), inner); err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "hello" {
		t.Fatalf("❌ inner = %v %q, want TEXT hello", inner.GetType(), inner.GetText())
	}
	if notify.forwardTo != target || notify.sendTo != target {
		t.Fatalf("❌ notifications = (%q, %q), want %q for both", notify.forwardTo, notify.sendTo, target)
	}
	for _, item := range saved {
		if item.Peer != target {
			t.Fatalf("❌ SavedMessage peer = %q, want %q", item.Peer, target)
		}
	}
}

func TestServiceSaveQuickForwardWithoutComment(t *testing.T) {
	t.Parallel()

	const sourceID = "123e4567-e89b-12d3-a456-426614174000"

	svc, _, _, _, rec := newTestService()
	raw, err := proto.Marshal(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Id:   sourceID,
		Text: "hello",
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[sourceID] = raw
	rec.peers = map[string]types.GhostID{sourceID: "ghost-1"}
	rec.statuses = map[string]messages.Status{sourceID: messages.Received}

	saved := svc.SaveQuickForward(sourceID, "   ", "ghost-1")
	if len(saved) != 1 {
		t.Fatalf("❌ SaveQuickForward returned %d messages, want one forward", len(saved))
	}
	if len(rec.records) != 1 || rec.records[0].msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ records = %+v, want one FORWARD", rec.records)
	}
}

func TestServiceSaveQuickForwardFallsBackToComment(t *testing.T) {
	t.Parallel()

	const missingID = "123e4567-e89b-12d3-a456-426614174001"

	svc, _, _, notify, rec := newTestService()
	saved := svc.SaveQuickForward(missingID, "comment", "ghost-1")
	if len(saved) != 1 || saved[0].Peer != "ghost-1" {
		t.Fatalf("❌ SaveQuickForward = %+v, want one comment for ghost-1", saved)
	}
	if len(rec.records) != 1 || rec.records[0].msg.GetType() != protocol.GhostMessage_TEXT ||
		rec.records[0].msg.GetText() != "comment" {
		t.Fatalf("❌ records = %+v, want one TEXT comment", rec.records)
	}
	if notify.forwardID != "" {
		t.Fatalf("❌ NotifySendForward was called with %q", notify.forwardID)
	}
	if notify.sendTo != "ghost-1" {
		t.Fatalf("❌ NotifySend to = %q, want ghost-1", notify.sendTo)
	}
}

func TestServiceFlattensForward(t *testing.T) {
	t.Parallel()

	svc, channel, _, _, rec := newTestService()
	inner := &protocol.GhostMessage{Type: protocol.GhostMessage_HTML, Text: "<div>digest</div>"}
	innerPayload, err := proto.Marshal(inner)
	if err != nil {
		t.Fatal("❌", err)
	}
	source := &protocol.GhostMessage{
		Type: protocol.GhostMessage_FORWARD,
		Text: "Forwarded from Alice · 15:25",
		Blob: innerPayload,
	}
	raw, err := proto.Marshal(source)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ channel.msg = %v, want a FORWARD message", channel.msg)
	}
	if got := channel.msg.GetText(); got != source.GetText() {
		t.Fatalf("❌ forward note = %q, want the original %q", got, source.GetText())
	}
	forwarded := new(protocol.GhostMessage)
	if err := proto.Unmarshal(channel.msg.GetBlob(), forwarded); err != nil {
		t.Fatal("❌", err)
	}
	if forwarded.GetType() != protocol.GhostMessage_HTML || forwarded.GetText() != inner.GetText() {
		t.Fatalf("❌ forwarded inner = %v %q, want HTML %q", forwarded.GetType(), forwarded.GetText(), inner.GetText())
	}
}

func TestServiceSkipsUnsupportedForward(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	raw, err := proto.Marshal(&protocol.GhostMessage{Type: protocol.GhostMessage_ACK, Text: "id"})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	if channel.msg != nil {
		t.Fatalf("❌ channel.msg = %v, want no message", channel.msg)
	}
	if len(rec.records) != 0 {
		t.Fatalf("❌ records = %+v, want none", rec.records)
	}
	if notify.forwardID != "" {
		t.Fatalf("❌ NotifySendForward was called with %q", notify.forwardID)
	}
}

func TestServiceSaveFile(t *testing.T) {
	t.Parallel()

	svc, _, _, notify, rec := newTestService()
	const id = "123e4567-e89b-42d3-a456-426614174000"
	desc := &protocol.GhostFileTransfer{
		Name: "film.mkv",
		Size: 18_000_000_000,
		Mime: "video/x-matroska",
	}

	saved, err := svc.SaveFile(id, desc, "the film", "ghost-1")
	if err != nil {
		t.Fatalf("❌ SaveFile failed: %v", err)
	}
	if saved != id {
		t.Fatalf("❌ saved id = %q, want %q", saved, id)
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ saved %d messages, want 1", len(rec.records))
	}
	if rec.records[0].msg.GetType() != protocol.GhostMessage_FILE {
		t.Fatalf("❌ saved type = %s, want FILE", rec.records[0].msg.GetType())
	}
	if notify.file.ID != id || notify.file.Size != "18.00 GB" || notify.file.Caption != "the film" {
		t.Fatalf("❌ notified file = %+v", notify.file)
	}
	if notify.fileTo != "ghost-1" {
		t.Fatalf("❌ notified peer = %q, want ghost-1", notify.fileTo)
	}

	if _, err := svc.SaveFile("not-a-uuid", desc, "", "ghost-1"); err == nil {
		t.Fatal("❌ SaveFile accepted an invalid id")
	}
}

func TestServiceSaveTextRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	svc, _, repo, notify, rec := newTestService()
	repo.saved = map[types.GhostID]bool{}

	id, err := svc.SaveText("hello", "ghost-1")
	if err == nil {
		t.Fatal("❌ expected an error for an unknown contact")
	}
	if id == "" {
		t.Fatal("❌ SaveText returned an empty message ID")
	}
	if len(rec.records) != 0 {
		t.Fatalf("❌ saved %d messages, want none", len(rec.records))
	}
	if notify.sendID != "" {
		t.Fatalf("❌ NotifySend(%q), want none", notify.sendID)
	}
}

func TestServiceSetReactionRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	svc, _, repo, notify, rec := newTestService()
	repo.saved = map[types.GhostID]bool{}

	if _, err := svc.SetReaction("123e4567-e89b-12d3-a456-426614174001", "heart", "ghost-1"); err == nil {
		t.Fatal("❌ expected an error for an unknown contact")
	}
	if len(rec.reactions) != 0 {
		t.Fatalf("❌ saved %d reactions, want none", len(rec.reactions))
	}
	if len(rec.records) != 0 {
		t.Fatalf("❌ queued %d control messages, want none", len(rec.records))
	}
	if notify.reactionID != "" {
		t.Fatalf("❌ NotifyReaction(%q), want none", notify.reactionID)
	}
}

func TestServiceDeletesQueuedMessageLocally(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "secret")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Queued}
	rec.peers = map[string]types.GhostID{target.GetId(): "ghost-1"}

	id, err := svc.DeleteMessage(target.GetId(), "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id != "" {
		t.Fatalf("❌ DeleteMessage returned %q, want no DELETE for a never-sent message", id)
	}
	if rec.statuses[target.GetId()] != messages.Deleted {
		t.Fatalf("❌ status = %v, want Deleted", rec.statuses[target.GetId()])
	}
	if notify.deletedID != target.GetId() ||
		notify.deletedPeer != "ghost-1" ||
		notify.deletedAlias != "Alice" ||
		!notify.deletedOutgoing ||
		!notify.deletedTime.Equal(time.Unix(target.GetTimestamp(), 0)) {
		t.Fatalf("❌ NotifyDeleted(%+v), want the outgoing row data", notify)
	}
	if len(rec.records) != 0 || channel.msg != nil {
		t.Fatal("❌ a local deletion reached the queue or the network")
	}
}

func TestServiceQueuesDeleteForDeliveredMessage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "secret")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Delivered}
	rec.peers = map[string]types.GhostID{target.GetId(): "ghost-1"}

	id, err := svc.DeleteMessage(target.GetId(), "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ DeleteMessage returned no DELETE for a delivered message")
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ saved %d messages, want the DELETE only", len(rec.records))
	}
	deletion := rec.records[0]
	if deletion.msg.GetType() != protocol.GhostMessage_DELETE || deletion.msg.GetText() != target.GetId() {
		t.Fatalf("❌ queued %v with text %q, want DELETE of %q", deletion.msg.GetType(), deletion.msg.GetText(), target.GetId())
	}
	if deletion.status != messages.Queued || deletion.direction != messages.Outgoing || deletion.peer != "ghost-1" {
		t.Fatalf("❌ queued %+v, want a queued outgoing DELETE for ghost-1", deletion)
	}
	if id != deletion.msg.GetId() {
		t.Fatalf("❌ DeleteMessage returned %q, want %q", id, deletion.msg.GetId())
	}
	if notify.deletedID != target.GetId() ||
		notify.deletedPeer != "ghost-1" ||
		notify.deletedAlias != "Alice" ||
		!notify.deletedOutgoing ||
		!notify.deletedTime.Equal(time.Unix(target.GetTimestamp(), 0)) {
		t.Fatalf("❌ NotifyDeleted(%+v), want the outgoing row data", notify)
	}
	if channel.msg != nil {
		t.Fatal("❌ the delete was sent synchronously, want the queue worker to do it")
	}
}

func TestServiceQueuesDeleteForIncomingMessage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	log := &fakeLog{}
	svc.create = log.Create
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Received}
	rec.peers = map[string]types.GhostID{target.GetId(): "peer-1"}

	id, err := svc.DeleteMessage(target.GetId(), "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ DeleteMessage returned no DELETE for an incoming message")
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ saved %d messages, want the DELETE only", len(rec.records))
	}
	deletion := rec.records[0]
	if deletion.msg.GetType() != protocol.GhostMessage_DELETE || deletion.msg.GetText() != target.GetId() {
		t.Fatalf("❌ queued %v with text %q, want DELETE of %q",
			deletion.msg.GetType(), deletion.msg.GetText(), target.GetId())
	}
	if deletion.status != messages.Queued || deletion.direction != messages.Outgoing || deletion.peer != "ghost-1" {
		t.Fatalf("❌ queued %+v, want a queued outgoing DELETE for ghost-1", deletion)
	}
	if id != deletion.msg.GetId() {
		t.Fatalf("❌ DeleteMessage returned %q, want %q", id, deletion.msg.GetId())
	}
	if channel.msg != nil {
		t.Fatal("❌ the delete was sent synchronously, want the queue worker to do it")
	}
	if rec.statuses[target.GetId()] != messages.Deleted {
		t.Fatalf("❌ status = %v, want Deleted", rec.statuses[target.GetId()])
	}
	if notify.deletedID != target.GetId() ||
		notify.deletedPeer != "ghost-1" ||
		notify.deletedAlias != "Alice" ||
		notify.deletedOutgoing {
		t.Fatalf("❌ NotifyDeleted(%+v), want the incoming row data", notify)
	}
	if log.event != nil {
		t.Fatal("❌ the DELETE was logged before delivery")
	}

	if err := svc.Deliver([]byte(id)); err != nil {
		t.Fatalf("❌ Deliver(delete) error = %v", err)
	}
	if log.created != 1 || log.event == nil {
		t.Fatal("❌ the DELETE msglog entry was not created on delivery")
	}
	logged := new(protocol.GhostMessage)
	if err := proto.Unmarshal(log.event.GetPayload(), logged); err != nil {
		t.Fatalf("❌ failed to decode logged DELETE: %v", err)
	}
	if logged.GetType() != protocol.GhostMessage_DELETE ||
		logged.GetSenderId() != "me" ||
		logged.GetText() != target.GetId() {
		t.Fatalf("❌ logged message = %+v, want a DELETE of %q", logged, target.GetId())
	}
}

func TestServiceDeletesLocalFileWithMessage(t *testing.T) {
	t.Parallel()

	svc, _, _, _, rec := newTestService()
	files := &fakeFileStore{}
	svc.files = files

	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_FILE, "")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Received}
	rec.peers = map[string]types.GhostID{target.GetId(): "peer-1"}

	if _, err := svc.DeleteMessage(target.GetId(), "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if len(files.deleted) != 1 || files.deleted[0] != target.GetId() {
		t.Fatalf("❌ deleted files = %v, want [%s]", files.deleted, target.GetId())
	}
}

func TestServiceEditsDeliveredMessage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "old")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Delivered}
	rec.peers = map[string]types.GhostID{target.GetId(): "ghost-1"}
	rec.directions = map[string]messages.Direction{target.GetId(): messages.Outgoing}

	replacement := &protocol.GhostMessage{Type: protocol.GhostMessage_TEXT, Text: "new"}
	id, err := svc.EditMessage(target.GetId(), replacement, "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ EditMessage returned no EDIT for a delivered message")
	}
	if len(rec.records) != 1 {
		t.Fatalf("❌ saved %d messages, want the EDIT only", len(rec.records))
	}
	edit := rec.records[0]
	if edit.msg.GetType() != protocol.GhostMessage_EDIT || edit.msg.GetText() != target.GetId() {
		t.Fatalf("❌ queued %v with text %q, want EDIT of %q",
			edit.msg.GetType(), edit.msg.GetText(), target.GetId())
	}
	if edit.status != messages.Queued || edit.direction != messages.Outgoing || edit.peer != "ghost-1" {
		t.Fatalf("❌ queued %+v, want a queued outgoing EDIT for ghost-1", edit)
	}
	if id != edit.msg.GetId() {
		t.Fatalf("❌ EditMessage returned %q, want %q", id, edit.msg.GetId())
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(edit.msg.GetBlob(), inner); err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "new" {
		t.Fatalf("❌ EDIT payload = %+v, want the replacement text", inner)
	}

	stored := new(protocol.GhostMessage)
	if err := proto.Unmarshal(rec.raw[target.GetId()], stored); err != nil {
		t.Fatal("❌", err)
	}
	if stored.GetId() != target.GetId() || stored.GetSenderId() != "me" ||
		stored.GetTimestamp() != target.GetTimestamp() || stored.GetText() != "new" {
		t.Fatalf("❌ stored body = %+v, want the original identity and the new text", stored)
	}
	if rec.statuses[target.GetId()] != messages.Redacted {
		t.Fatalf("❌ status = %v, want Redacted", rec.statuses[target.GetId()])
	}
	if !notify.editedSet || notify.editedAlias != "Alice" || notify.edited.Status != messages.Redacted {
		t.Fatalf("❌ NotifyEdited(%+v, %q), want a redacted outgoing row for Alice",
			notify.edited, notify.editedAlias)
	}
	if channel.msg != nil {
		t.Fatal("❌ the edit was sent synchronously, want the queue worker to do it")
	}
}

func TestServiceEditsQueuedMessageInPlace(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "old")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Queued}
	rec.peers = map[string]types.GhostID{target.GetId(): "ghost-1"}
	rec.directions = map[string]messages.Direction{target.GetId(): messages.Outgoing}
	// A failed send attempt leaves the message queued; the edit stays in place.
	rec.attempted = map[string]bool{target.GetId(): true}

	id, err := svc.EditMessage(target.GetId(),
		&protocol.GhostMessage{Type: protocol.GhostMessage_TEXT, Text: "new"}, "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if id != target.GetId() {
		t.Fatalf("❌ EditMessage returned %q, want the original ID for a never-sent message", id)
	}
	if len(rec.records) != 0 || channel.msg != nil {
		t.Fatal("❌ an in-place edit reached the queue or the network")
	}
	if rec.statuses[target.GetId()] != messages.Queued {
		t.Fatalf("❌ status = %v, want Queued", rec.statuses[target.GetId()])
	}
	if !notify.editedSet || notify.editedAlias != "Alice" || notify.edited.Status != messages.Queued {
		t.Fatalf("❌ NotifyEdited(%+v, %q), want a queued outgoing row for Alice",
			notify.edited, notify.editedAlias)
	}
	stored := new(protocol.GhostMessage)
	if err := proto.Unmarshal(rec.raw[target.GetId()], stored); err != nil {
		t.Fatal("❌", err)
	}
	if stored.GetText() != "new" {
		t.Fatalf("❌ stored text = %q, want new", stored.GetText())
	}
}

func TestServiceEditRejectsIncomingMessage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "theirs")
	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw[target.GetId()] = body
	rec.statuses = map[string]messages.Status{target.GetId(): messages.Received}
	rec.peers = map[string]types.GhostID{target.GetId(): "ghost-1"}
	rec.directions = map[string]messages.Direction{target.GetId(): messages.Incoming}

	if _, err := svc.EditMessage(target.GetId(),
		&protocol.GhostMessage{Type: protocol.GhostMessage_TEXT, Text: "mine now"}, "ghost-1"); err == nil {
		t.Fatal("❌ EditMessage accepted an incoming message")
	}
	if len(rec.records) != 0 || channel.msg != nil || notify.editedSet {
		t.Fatal("❌ a rejected edit reached storage, the network or the UI")
	}
	if rec.statuses[target.GetId()] != messages.Received {
		t.Fatalf("❌ status = %v, want Received", rec.statuses[target.GetId()])
	}
}

type fakeFileStore struct {
	deleted []string
}

func (f *fakeFileStore) Delete(fileID string) error {
	f.deleted = append(f.deleted, fileID)
	return nil
}

func TestServiceAckCreatesLogEntry(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()
	log := &fakeLog{}
	svc.create = log.Create

	if err := svc.SendAck("msg-1", "peer-1", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if log.event == nil {
		t.Fatal("❌ ack was not written to msglog")
	}
	event := log.event
	if event.GetChatId() != "ghost-1:me" || event.GetDeviceId() != "device-1" ||
		string(event.GetSign()) != "signature" {
		t.Fatalf("❌ ack log entry = %+v", event)
	}
	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		t.Fatal("❌", err)
	}
	if message.GetType() != protocol.GhostMessage_ACK || message.GetText() != "msg-1" {
		t.Fatalf("❌ ack payload = %+v", message)
	}
	if !channel.signed || string(channel.sign) != "signature" {
		t.Fatal("❌ ack was not sent with the stored signature")
	}
	if notify.alertText != "" {
		t.Fatalf("❌ alert = %q, want none", notify.alertText)
	}
}
