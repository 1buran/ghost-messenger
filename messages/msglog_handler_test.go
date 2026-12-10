package messages

import (
	"testing"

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
}

type savedProjection struct {
	peer      types.GhostID
	status    Status
	direction Direction
}

func (f *projectionFake) SaveMessage(peer types.GhostID, _, data []byte, status Status, direction Direction) ([]byte, error) {
	f.saved = savedProjection{peer: peer, status: status, direction: direction}
	return []byte("cursor"), nil
}

func (f *projectionFake) RawMessage([]byte) ([]byte, error) { return nil, ErrNotFound }
func (f *projectionFake) Message([]byte) (Message, error)   { return Message{}, ErrNotFound }
func (f *projectionFake) MarkMessageDeleted(_, _ []byte) error {
	return ErrNotFound
}
func (f *projectionFake) MarkMessageEdited(_, _ []byte) error { return ErrNotFound }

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

func TestMsglogHandlerSavesIncomingMessage(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	handler, err := NewMsglogHandler(store, "account-a")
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
	handler, err := NewMsglogHandler(store, "account-a")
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
	handler, err := NewMsglogHandler(store, "account-a")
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
}

func TestMsglogHandlerAcknowledgesMessage(t *testing.T) {
	t.Parallel()

	store := &projectionFake{}
	handler, err := NewMsglogHandler(store, "account-a")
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
