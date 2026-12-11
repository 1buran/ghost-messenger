package messages

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type projectionFake struct {
	saved         savedProjection
	reactionMsg   string
	reactionFrom  types.GhostID
	reactionCode  string
	delivered     string
	deliveredFrom types.GhostID
	raw           []byte
	message       Message
	messageErr    error
	editErr       error
	deleteErr     error
	editControls  map[string]string
}

type savedProjection struct {
	peer      types.GhostID
	status    Status
	direction Direction
}

type fakeStateNotifier struct {
	edits           []Message
	deletes         []string
	reactions       []string
	reactionDeletes []string
	acks            []string
}

func (f *fakeStateNotifier) SyncedEdit(_ types.GhostID, message Message) {
	f.edits = append(f.edits, message)
}

func (f *fakeStateNotifier) SyncedDelete(_ types.GhostID, messageID string, _ time.Time, _ bool) {
	f.deletes = append(f.deletes, messageID)
}

func (f *fakeStateNotifier) SyncedReaction(_ types.GhostID, messageID, from, code string) {
	f.reactions = append(f.reactions, messageID+"|"+from+"|"+code)
}

func (f *fakeStateNotifier) SyncedReactionDelete(_ types.GhostID, messageID, from string) {
	f.reactionDeletes = append(f.reactionDeletes, messageID+"|"+from)
}

func (f *fakeStateNotifier) SyncedAck(messageID string) {
	f.acks = append(f.acks, messageID)
}

func (f *projectionFake) SaveMessage(peer types.GhostID, _, data []byte, status Status, direction Direction) ([]byte, error) {
	f.saved = savedProjection{peer: peer, status: status, direction: direction}
	return []byte("cursor"), nil
}

func (f *projectionFake) RawMessage([]byte) ([]byte, error) {
	if f.raw != nil {
		return f.raw, nil
	}
	return nil, ErrNotFound
}

func (f *projectionFake) Message([]byte) (Message, error) {
	if f.message.Data != nil {
		return f.message, f.messageErr
	}
	return Message{}, ErrNotFound
}

func (f *projectionFake) MarkMessageDeleted(_, _ []byte) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return ErrNotFound
}

func (f *projectionFake) MarkMessageEdited(_, _ []byte) error {
	if f.editErr != nil {
		return f.editErr
	}
	return ErrNotFound
}

func (f *projectionFake) MarkMessageDelivered(id []byte, from types.GhostID) error {
	f.delivered = string(id)
	f.deliveredFrom = from
	return nil
}

func (f *projectionFake) MarkEditDelivered([]byte, types.GhostID) error { return nil }
func (f *projectionFake) DeferMessageAck([]byte, types.GhostID) error   { return nil }
func (f *projectionFake) ApplyDeferredMessageAcks([]byte) error         { return nil }
func (f *projectionFake) DeferMessageDelete([]byte) error               { return nil }
func (f *projectionFake) EditVersion([]byte) (string, bool, error) {
	return "", false, nil
}
func (f *projectionFake) SetEditVersion([]byte, string) error { return nil }
func (f *projectionFake) UnqueueMessage([]byte) error         { return nil }

func (f *projectionFake) SaveEditControl(editID, target string) error {
	if f.editControls == nil {
		f.editControls = make(map[string]string)
	}
	f.editControls[editID] = target
	return nil
}

func (f *projectionFake) EditControlTarget(editID string) (string, error) {
	if target := f.editControls[editID]; target != "" {
		return target, nil
	}
	return "", ErrNotFound
}

func (f *projectionFake) SaveSyncedMessage(
	peer types.GhostID,
	_, data []byte,
	status Status,
	direction Direction,
) ([]byte, error) {
	f.saved = savedProjection{peer: peer, status: status, direction: direction}
	return []byte("cursor"), nil
}

func (f *projectionFake) SaveReaction(msgID string, from types.GhostID, code string) error {
	f.reactionMsg = msgID
	f.reactionFrom = from
	f.reactionCode = code
	return nil
}

func (f *projectionFake) DeleteReaction(string, types.GhostID) error { return nil }
func (f *projectionFake) SaveReactionEvent(msgID string, from types.GhostID, code string, _ string) error {
	f.reactionMsg = msgID
	f.reactionFrom = from
	f.reactionCode = code
	return nil
}
func (f *projectionFake) DeleteReactionEvent(msgID string, from types.GhostID, _ string) error {
	f.reactionMsg = msgID
	f.reactionFrom = from
	f.reactionCode = ""
	return nil
}

func (f *projectionFake) Reaction(msgID string, from types.GhostID) (string, bool, error) {
	if f.reactionMsg != msgID || f.reactionFrom != from || f.reactionCode == "" {
		return "", false, nil
	}
	return f.reactionCode, true, nil
}

func TestMsglogHandlerSavesIncomingMessage(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	handler, err := NewMsglogHandler(store, "account-a", new(fakeStateNotifier))
	if err != nil {
		t.Fatal("❌", err)
	}
	message := protocol.NewTextMessage("account-b", protocol.GhostMessage_TEXT, "hello")
	message.OriginGen = 1
	message.OriginSeq = 1
	payload, err := proto.Marshal(message)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := handler.Handle("account-b", message, payload); err != nil {
		t.Fatal("❌", err)
	}
	if store.saved.peer != "account-b" || store.saved.status != Received || store.saved.direction != Incoming {
		t.Fatalf("❌ saved = %+v", store.saved)
	}
}

func TestMsglogHandlerSavesOwnMessageAsOutgoing(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	handler, err := NewMsglogHandler(store, "account-a", new(fakeStateNotifier))
	if err != nil {
		t.Fatal("❌", err)
	}
	message := protocol.NewTextMessage("account-a", protocol.GhostMessage_TEXT, "hello")
	payload, err := proto.Marshal(message)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := handler.Handle("account-b", message, payload); err != nil {
		t.Fatal("❌", err)
	}
	if store.saved.status != WaitForAck || store.saved.direction != Outgoing {
		t.Fatalf("❌ saved = %+v", store.saved)
	}
}

func TestMsglogHandlerAppliesReaction(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	notifier := new(fakeStateNotifier)
	handler, err := NewMsglogHandler(store, "account-a", notifier)
	if err != nil {
		t.Fatal("❌", err)
	}
	message := protocol.NewTextMessage("account-b", protocol.GhostMessage_REACTION, "00000000-0000-4000-8000-000000000001")
	message.Blob = []byte("heart")

	if err := handler.Handle("account-b", message, nil); err != nil {
		t.Fatal("❌", err)
	}
	if store.reactionMsg != message.GetText() || store.reactionCode != "heart" || store.reactionFrom != "account-b" {
		t.Fatalf("❌ reaction = %q/%q/%q", store.reactionMsg, store.reactionCode, store.reactionFrom)
	}
	if len(notifier.reactions) != 1 || notifier.reactions[0] != message.GetText()+"|account-b|heart" {
		t.Fatalf("❌ reaction notifications = %v", notifier.reactions)
	}
}

func TestMsglogHandlerTreatsIncomingEditAsApplied(t *testing.T) {
	t.Parallel()

	target := "00000000-0000-4000-8000-000000000001"
	original := protocol.NewTextMessage("account-b", protocol.GhostMessage_TEXT, "before")
	original.Id = target
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &projectionFake{
		message: Message{Data: data, Direction: Incoming, Status: Received},
		editErr: ErrNotSent,
	}
	notifier := new(fakeStateNotifier)
	handler, err := NewMsglogHandler(store, "account-a", notifier)
	if err != nil {
		t.Fatal("❌", err)
	}
	edit := protocol.NewTextMessage("account-b", protocol.GhostMessage_EDIT, target)
	edit.Id = "00000000-0000-4000-8000-000000000002"
	edit.Blob, err = EditPayload(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "after",
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := handler.Handle("account-b", edit, nil); err != nil {
		t.Fatalf("❌ Handle(edit) error = %v", err)
	}
	if len(notifier.edits) != 1 || notifier.edits[0].Data == nil {
		t.Fatalf("❌ edit notifications = %+v", notifier.edits)
	}
}

func TestMsglogHandlerTreatsIncomingDeleteAsApplied(t *testing.T) {
	t.Parallel()

	target := "00000000-0000-4000-8000-000000000001"
	original := protocol.NewTextMessage("account-b", protocol.GhostMessage_TEXT, "before")
	original.Id = target
	data, err := proto.Marshal(original)
	if err != nil {
		t.Fatal("❌", err)
	}
	store := &projectionFake{raw: data, deleteErr: ErrNotSent}
	notifier := new(fakeStateNotifier)
	handler, err := NewMsglogHandler(store, "account-a", notifier)
	if err != nil {
		t.Fatal("❌", err)
	}
	deletion := protocol.NewTextMessage("account-b", protocol.GhostMessage_DELETE, target)
	deletion.Id = "00000000-0000-4000-8000-000000000003"
	if err := handler.Handle("account-b", deletion, nil); err != nil {
		t.Fatalf("❌ Handle(delete) error = %v", err)
	}
	if len(notifier.deletes) != 1 || notifier.deletes[0] != target {
		t.Fatalf("❌ delete notifications = %v", notifier.deletes)
	}
}

func TestMsglogHandlerAcknowledgesMessage(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	handler, err := NewMsglogHandler(store, "account-a", new(fakeStateNotifier))
	if err != nil {
		t.Fatal("❌", err)
	}
	target := "00000000-0000-4000-8000-000000000001"
	message := protocol.NewTextMessage("account-b", protocol.GhostMessage_ACK, target)

	if err := handler.Handle("account-b", message, nil); err != nil {
		t.Fatal("❌", err)
	}
	if store.delivered != target || store.deliveredFrom != "account-b" {
		t.Fatalf("❌ delivered = %q from %q", store.delivered, store.deliveredFrom)
	}
}

func TestMsglogHandlerNotifiesSyncedAck(t *testing.T) {
	t.Parallel()

	target := "00000000-0000-4000-8000-000000000001"
	store := &projectionFake{}
	notifier := new(fakeStateNotifier)
	handler, err := NewMsglogHandler(store, "account-a", notifier)
	if err != nil {
		t.Fatal("❌", err)
	}
	ack := protocol.NewTextMessage("account-b", protocol.GhostMessage_ACK, target)
	if err := handler.Handle("account-b", ack, nil); err != nil {
		t.Fatalf("❌ Handle(ack) error = %v", err)
	}
	if len(notifier.acks) != 1 || notifier.acks[0] != target {
		t.Fatalf("❌ ack notifications = %v", notifier.acks)
	}
}

func TestNewMsglogHandlerRejectsNilNotifier(t *testing.T) {
	t.Parallel()

	if _, err := NewMsglogHandler(&projectionFake{}, "account-a", nil); err == nil {
		t.Fatal("❌ expected an error for nil notifier")
	}
}

func TestMsglogHandlerResolvesSyncedEditAck(t *testing.T) {
	t.Parallel()

	target := "00000000-0000-4000-8000-000000000001"
	editID := "00000000-0000-4000-8000-000000000002"
	store := &projectionFake{editControls: map[string]string{editID: target}}
	notifier := new(fakeStateNotifier)
	handler, err := NewMsglogHandler(store, "account-a", notifier)
	if err != nil {
		t.Fatal("❌", err)
	}
	ack := protocol.NewTextMessage("account-b", protocol.GhostMessage_EDIT_ACK, editID)
	if err := handler.Handle("account-b", ack, nil); err != nil {
		t.Fatalf("❌ Handle(edit ack) error = %v", err)
	}
	if len(notifier.acks) != 1 || notifier.acks[0] != target {
		t.Fatalf("❌ ack notifications = %v", notifier.acks)
	}
}
