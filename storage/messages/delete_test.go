package messages

import (
	"bytes"
	"errors"
	"testing"

	msg "github.com/1buran/ghost-messenger/messages"
)

func TestMarkDeletedWipesPayloadQueueAndReactions(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("secret"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveReaction("id-1", "peer-a", "heart"); err != nil {
		t.Fatal("❌", err)
	}

	wiped := []byte("wiped")
	err := repo.MarkDeleted(id, wiped)
	if !errors.Is(err, msg.ErrNotSent) {
		t.Fatalf("❌ MarkDeleted error = %v, want ErrNotSent for a never-sent message", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Deleted {
		t.Fatalf("❌ status = %v, want Deleted", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}
	if n := countPrefix(t, repo, reactKeyPrefix(id)); n != 0 {
		t.Fatalf("❌ reaction keys = %d, want 0", n)
	}
	if _, err := repo.RawMessage(id); !errors.Is(err, msg.ErrDeleted) {
		t.Fatalf("❌ RawMessage error = %v, want ErrDeleted", err)
	}

	items, err := repo.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || items[0].Status != msg.Deleted || !bytes.Equal(items[0].Data, wiped) {
		t.Fatalf("❌ loaded after delete = %+v, want one Deleted row with the wiped body", items)
	}

	err = repo.MarkDeleted(id, wiped)
	if !errors.Is(err, msg.ErrDeleted) {
		t.Fatalf("❌ second MarkDeleted error = %v, want ErrDeleted", err)
	}
}

func TestMarkDeletedNeedsRemoteAfterAnAttempt(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("secret"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend(id); err != nil || !started {
		t.Fatalf("❌ StartSend = (%v, %v), want (true, nil)", started, err)
	}
	if err := repo.Requeue(id); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkDeleted(id, []byte("wiped")); err != nil {
		t.Fatalf("❌ MarkDeleted error = %v, want nil for an attempted message", err)
	}
}

func TestMarkDeletedIncomingNeedsRemote(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("secret"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkDeleted(id, []byte("wiped")); err != nil {
		t.Fatalf("❌ MarkDeleted error = %v, want nil for an incoming message", err)
	}
}

func TestDeletedIsTerminal(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("secret"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkDeleted(id, []byte("wiped")); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkDelivered(id, "peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Fail(id); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Deleted {
		t.Fatalf("❌ status after ACK and fail = %v, want Deleted", got)
	}
}

func TestDeleteTombstoneBlocksLaterSave(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if err := repo.DeferDelete(id); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Save("peer-a", id, []byte("late"), msg.WaitForAck, msg.Outgoing); !errors.Is(err, msg.ErrDeleted) {
		t.Fatalf("❌ Save after delete = %v, want ErrDeleted", err)
	}
}

func TestSaveDeletedStoresPlaceholderAfterTombstone(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if err := repo.DeferDelete(id); err != nil {
		t.Fatal("❌", err)
	}
	wiped := []byte("wiped")
	if err := repo.SaveDeleted("peer-a", id, wiped, msg.Incoming); err != nil {
		t.Fatalf("❌ SaveDeleted error = %v", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Deleted {
		t.Fatalf("❌ status = %v, want Deleted", got)
	}
	items, err := repo.Load("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || items[0].Status != msg.Deleted || !bytes.Equal(items[0].Data, wiped) {
		t.Fatalf("❌ loaded after SaveDeleted = %+v, want one Deleted row with the wiped body", items)
	}
	if err := repo.SaveDeleted("peer-a", id, wiped, msg.Incoming); !errors.Is(err, msg.ErrDuplicate) {
		t.Fatalf("❌ second SaveDeleted error = %v, want ErrDuplicate", err)
	}
}
