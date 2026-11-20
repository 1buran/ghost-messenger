package messages

import (
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type deleteStore struct {
	raw      map[string][]byte
	statuses map[string]Status
	attempt  map[string]bool
	marked   map[string][]byte
}

func (s *deleteStore) RawMessage(id []byte) ([]byte, error) {
	if s.statuses[string(id)] == Deleted {
		return nil, ErrDeleted
	}
	body, ok := s.raw[string(id)]
	if !ok {
		return nil, ErrNotFound
	}
	return body, nil
}

func (s *deleteStore) MarkMessageDeleted(id, data []byte) error {
	key := string(id)
	if s.statuses[key] == Deleted {
		return ErrDeleted
	}
	needsRemote := true
	switch s.statuses[key] {
	case Received:
		needsRemote = false
	case Queued:
		needsRemote = s.attempt[key]
	}
	s.statuses[key] = Deleted
	s.marked[key] = data
	if needsRemote {
		return nil
	}
	return ErrNotSent
}

func newDeleteStore(t *testing.T, id string, target *protocol.GhostMessage, status Status, attempt bool) *deleteStore {
	t.Helper()

	body, err := proto.Marshal(target)
	if err != nil {
		t.Fatal("❌", err)
	}
	return &deleteStore{
		raw:      map[string][]byte{id: body},
		statuses: map[string]Status{id: status},
		attempt:  map[string]bool{id: attempt},
		marked:   make(map[string][]byte),
	}
}

func TestDeleteWipesTheAuthorsMessage(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)
	author := types.GhostID("peer-1")

	deletion, err := Delete(store, id, &author)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Delete error = %v, want ErrNotSent for an incoming message", err)
	}
	if deletion.MessageID != id || deletion.SenderID != "peer-1" ||
		!deletion.Timestamp.Equal(time.Unix(target.GetTimestamp(), 0)) {
		t.Fatalf("❌ Deletion = %+v, want the original message identity", deletion)
	}

	wiped := new(protocol.GhostMessage)
	if err := proto.Unmarshal(store.marked[id], wiped); err != nil {
		t.Fatal("❌", err)
	}
	if wiped.GetId() != id || wiped.GetSenderId() != "peer-1" || wiped.GetTimestamp() != target.GetTimestamp() {
		t.Fatalf("❌ wiped identity = %+v, want the original id, sender and timestamp", wiped)
	}
	if wiped.GetType() != protocol.GhostMessage_TEXT || wiped.GetText() != "" || len(wiped.GetBlob()) != 0 {
		t.Fatalf("❌ wiped payload = %+v, want an empty text body", wiped)
	}
}

func TestDeleteRejectsAnotherAuthor(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)
	author := types.GhostID("peer-2")

	if _, err := Delete(store, id, &author); !errors.Is(err, ErrSenderMismatch) {
		t.Fatalf("❌ Delete error = %v, want ErrSenderMismatch", err)
	}
	if len(store.marked) != 0 {
		t.Fatal("❌ a message of another author was wiped")
	}
}

func TestDeleteWithoutAuthorWipesAnyMessage(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)

	_, err := Delete(store, id, nil)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Delete error = %v, want ErrNotSent", err)
	}
}

func TestDeleteKeepsTheQueueFastPath(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Queued, false)

	_, err := Delete(store, id, nil)
	if !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Delete error = %v, want ErrNotSent for a never-sent message", err)
	}
}

func TestDeleteNeedsRemoteAfterAnAttempt(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("me", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Queued, true)

	if _, err := Delete(store, id, nil); err != nil {
		t.Fatalf("❌ Delete error = %v, want nil for an attempted message", err)
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "secret")
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)
	store.statuses[id] = Deleted
	author := types.GhostID("peer-1")

	_, err := Delete(store, id, &author)
	if !errors.Is(err, ErrDeleted) {
		t.Fatalf("❌ Delete error = %v, want ErrDeleted", err)
	}
}

func TestDeleteAcceptsFileMessage(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_FILE, "")
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)
	author := types.GhostID("peer-1")

	if _, err := Delete(store, id, &author); !errors.Is(err, ErrNotSent) {
		t.Fatalf("❌ Delete FILE error = %v, want ErrNotSent", err)
	}
}

func TestDeleteRejectsControlMessages(t *testing.T) {
	t.Parallel()

	const id = "123e4567-e89b-12d3-a456-426614174001"
	target := protocol.NewTextMessage("peer-1", protocol.GhostMessage_ACK, id)
	target.Id = id
	store := newDeleteStore(t, id, target, Received, false)
	author := types.GhostID("peer-1")

	if _, err := Delete(store, id, &author); err == nil {
		t.Fatal("❌ Delete accepted an ACK message")
	}
	if len(store.marked) != 0 {
		t.Fatal("❌ a control message was wiped")
	}
}

func TestDeleteMissingMessage(t *testing.T) {
	t.Parallel()

	store := newDeleteStore(t, "other", protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "x"), Received, false)
	_, err := Delete(store, "123e4567-e89b-12d3-a456-426614174001", nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("❌ Delete error = %v, want ErrNotFound", err)
	}
}
