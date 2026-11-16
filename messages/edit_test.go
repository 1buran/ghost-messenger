package messages

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeEditStore struct {
	msg     Message
	loadErr error
	markErr error
	marked  []byte
}

func (s *fakeEditStore) Message([]byte) (Message, error) {
	if s.loadErr != nil {
		return Message{}, s.loadErr
	}
	return s.msg, nil
}

func (s *fakeEditStore) MarkMessageEdited(_ []byte, data []byte) error {
	s.marked = data
	if s.markErr != nil {
		return s.markErr
	}
	s.msg.Data = data
	s.msg.Status = Redacted
	if s.msg.Direction == Incoming {
		return ErrNotSent
	}
	return nil
}

func newEditStore(t *testing.T, target *protocol.GhostMessage, status Status, direction Direction) *fakeEditStore {
	t.Helper()

	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	return &fakeEditStore{msg: Message{
		Peer:      target.SenderID(),
		Direction: direction,
		Status:    status,
		Data:      body,
	}}
}

func TestEditReplacesTheAuthorsPayload(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	target.Id = id
	store := newEditStore(t, target, Received, Incoming)
	author := types.GhostID("peer-1")

	edited, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	}, author)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Edit error = %v, want ErrNotSent for an incoming message", err)
	}
	if edited.Status != Redacted || edited.Direction != Incoming || edited.Peer != "peer-1" {
		t.Fatalf("❌ edited message = %+v, want a redacted incoming row", edited)
	}

	stored := new(protocol.GhostMessage)
	if err := proto.Unmarshal(store.marked, stored); err != nil {
		t.Fatal("❌", err)
	}
	if stored.GetId() != id || stored.GetSenderId() != "peer-1" ||
		stored.GetTimestamp() != target.GetTimestamp() || stored.GetType() != protocol.GhostMessage_TEXT ||
		stored.GetText() != "new" {
		t.Fatalf("❌ stored body = %+v, want the original identity and the new text", stored)
	}
}

func TestEditChangesThePayloadType(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	target.Id = id
	store := newEditStore(t, target, Received, Incoming)
	author := types.GhostID("peer-1")

	_, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_IMAGE,
		Blob: []byte{1, 2, 3},
		Text: "caption",
	}, author)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Edit error = %v, want ErrNotSent for an incoming message", err)
	}

	stored := new(protocol.GhostMessage)
	if err := proto.Unmarshal(store.marked, stored); err != nil {
		t.Fatal("❌", err)
	}
	if stored.GetType() != protocol.GhostMessage_IMAGE || len(stored.GetBlob()) != 3 || stored.GetText() != "caption" {
		t.Fatalf("❌ stored body = %+v, want the image payload", stored)
	}
}

func TestEditOutgoingQueuedStaysQueued(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "old")
	target.Id = id
	store := newEditStore(t, target, Queued, Outgoing)
	store.markErr = ErrNotSent
	author := types.GhostID("me")

	edited, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	}, author)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Edit error = %v, want ErrNotSent for a never-sent message", err)
	}
	if edited.Status != Queued {
		t.Fatalf("❌ edited status = %v, want Queued", edited.Status)
	}
}

func TestEditRejectsAnotherAuthor(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	target.Id = id
	store := newEditStore(t, target, Received, Incoming)
	author := types.GhostID("peer-2")

	if _, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "hijacked",
	}, author); !errors.Is(err, ErrSenderMismatch) {
		t.Fatalf("❌ Edit error = %v, want ErrSenderMismatch", err)
	}
	if len(store.marked) != 0 {
		t.Fatal("❌ a message of another author was edited")
	}
}

func TestEditRejectsControlMessages(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_ACK, id)
	target.Id = id
	store := newEditStore(t, target, Received, Incoming)
	author := types.GhostID("peer-1")

	if _, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	}, author); err == nil {
		t.Fatal("❌ Edit accepted an ACK message")
	}
	if len(store.marked) != 0 {
		t.Fatal("❌ a control message was edited")
	}
}

func TestEditRejectsDeletedAndMissing(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	author := types.GhostID("peer-1")
	store := &fakeEditStore{loadErr: ErrDeleted}
	if _, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	}, author); !errors.Is(err, ErrDeleted) {
		t.Fatalf("❌ Edit(deleted) error = %v, want ErrDeleted", err)
	}

	store = &fakeEditStore{loadErr: ErrNotFound}
	if _, err := Edit(store, id, &protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	}, author); !errors.Is(err, ErrNotFound) {
		t.Fatalf("❌ Edit(missing) error = %v, want ErrNotFound", err)
	}
}

func TestEditRejectsInvalidReplacement(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "old")
	target.Id = id
	author := types.GhostID("peer-1")

	for name, replacement := range map[string]*protocol.GhostMessage{
		"nil":       nil,
		"empty":     {Type: protocol.GhostMessage_TEXT, Text: "  "},
		"control":   {Type: protocol.GhostMessage_DELETE, Text: id},
		"empty img": {Type: protocol.GhostMessage_IMAGE},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := newEditStore(t, target, Received, Incoming)
			if _, err := Edit(store, id, replacement, author); err == nil {
				t.Fatal("❌ Edit accepted an invalid replacement")
			}
			if len(store.marked) != 0 {
				t.Fatal("❌ an invalid replacement was stored")
			}
		})
	}
}

func TestEditPayloadStripsIdentity(t *testing.T) {
	t.Parallel()

	payload, err := EditPayload(&protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "other",
		SenderId:  "peer-1",
		Timestamp: 42,
		Text:      "new",
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(payload, inner); err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetId() != "" || inner.GetSenderId() != "" || inner.GetTimestamp() != 0 {
		t.Fatalf("❌ payload identity = (%q, %q, %d), want it stripped",
			inner.GetId(), inner.GetSenderId(), inner.GetTimestamp())
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "new" {
		t.Fatalf("❌ payload = %+v, want the new text", inner)
	}
}

func TestEditContentDecodesAndValidates(t *testing.T) {
	t.Parallel()

	payload, err := EditPayload(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT,
		Text: "new",
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	inner, err := EditContent(payload)
	if err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "new" || inner.GetId() != "" {
		t.Fatalf("❌ EditContent = %+v, want content-only new text", inner)
	}

	for name, blob := range map[string][]byte{
		"empty":   nil,
		"garbage": []byte("not a message"),
		"unknown": mustMarshal(t, &protocol.GhostMessage{Type: protocol.GhostMessage_ACK, Text: "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := EditContent(blob); err == nil {
				t.Fatal("❌ EditContent accepted an invalid payload")
			}
		})
	}
}
