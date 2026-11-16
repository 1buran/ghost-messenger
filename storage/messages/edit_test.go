package messages

import (
	"bytes"
	"errors"
	"testing"

	msg "github.com/1buran/ghost-messenger/messages"
)

func TestMarkEditedReplacesPayloadAndKeepsReactions(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveReaction("id-1", "peer-a", "heart"); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkEdited(id, []byte("edited")); err != nil {
		t.Fatalf("❌ MarkEdited error = %v, want nil", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Redacted {
		t.Fatalf("❌ status = %v, want Redacted", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}

	body, err := repo.RawMessage(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("edited")) {
		t.Fatalf("❌ RawMessage = %q, want the edited body", body)
	}

	loaded, err := repo.Message(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if loaded.Status != msg.Redacted || !bytes.Equal(loaded.Data, []byte("edited")) {
		t.Fatalf("❌ Message = %+v, want a Redacted row with the edited body", loaded)
	}
	if loaded.Reactions["peer-a"] != "heart" {
		t.Fatalf("❌ reactions = %v, want the preserved heart", loaded.Reactions)
	}
}

func TestMarkEditedQueuedNeverSentKeepsQueue(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	err := repo.MarkEdited(id, []byte("edited"))
	if !errors.Is(err, msg.ErrNotSent) {
		t.Fatalf("❌ MarkEdited error = %v, want ErrNotSent", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ queue keys = %d, want the original queue entry", n)
	}
	body, err := repo.RawMessage(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("edited")) {
		t.Fatalf("❌ RawMessage = %q, want the edited body", body)
	}
}

func TestMarkEditedQueuedAfterFailedAttemptKeepsQueue(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend(id); err != nil || !started {
		t.Fatalf("❌ StartSend started=%v error=%v, want a started send", started, err)
	}
	if err := repo.Requeue(id); err != nil {
		t.Fatal("❌", err)
	}

	err := repo.MarkEdited(id, []byte("edited"))
	if !errors.Is(err, msg.ErrNotSent) {
		t.Fatalf("❌ MarkEdited error = %v, want ErrNotSent after a failed attempt", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ queue keys = %d, want the original queue entry", n)
	}
	body, err := repo.RawMessage(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("edited")) {
		t.Fatalf("❌ RawMessage = %q, want the edited body", body)
	}
}

func TestMarkEditedSendingKeepsQueue(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend(id); err != nil || !started {
		t.Fatalf("❌ StartSend started=%v error=%v, want a started send", started, err)
	}

	err := repo.MarkEdited(id, []byte("edited"))
	if !errors.Is(err, msg.ErrNotSent) {
		t.Fatalf("❌ MarkEdited error = %v, want ErrNotSent while sending", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Sending {
		t.Fatalf("❌ status = %v, want Sending", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ queue keys = %d, want the original queue entry", n)
	}
	body, err := repo.RawMessage(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("edited")) {
		t.Fatalf("❌ RawMessage = %q, want the edited body", body)
	}
}

func TestMarkEditedIncomingNeedsNoRemote(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}

	err := repo.MarkEdited(id, []byte("edited"))
	if !errors.Is(err, msg.ErrNotSent) {
		t.Fatalf("❌ MarkEdited error = %v, want ErrNotSent", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Redacted {
		t.Fatalf("❌ status = %v, want Redacted", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}
}

func TestMarkDeliveredKeepsRedacted(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkEdited(id, []byte("edited")); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkDelivered(id, "peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Redacted {
		t.Fatalf("❌ status after ACK = %v, want Redacted", got)
	}
}

func TestMarkEditDeliveredKeepsRedactedMarker(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkEdited(id, []byte("edited")); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkEditDelivered(id, "peer-a"); err != nil {
		t.Fatalf("❌ MarkEditDelivered error = %v, want nil", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.RedactedDelivered {
		t.Fatalf("❌ status = %v, want RedactedDelivered", got)
	}

	if err := repo.MarkEditDelivered(id, "peer-a"); err != nil {
		t.Fatalf("❌ duplicate MarkEditDelivered error = %v, want nil", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.RedactedDelivered {
		t.Fatalf("❌ status after duplicate ACK = %v, want RedactedDelivered", got)
	}
}

func TestMarkEditedRejectsDeletedAndMissing(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkDeleted(id, []byte("wiped")); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkEdited(id, []byte("edited")); !errors.Is(err, msg.ErrDeleted) {
		t.Fatalf("❌ MarkEdited(deleted) error = %v, want ErrDeleted", err)
	}
	if err := repo.MarkEdited([]byte("missing"), []byte("edited")); !errors.Is(err, msg.ErrNotFound) {
		t.Fatalf("❌ MarkEdited(missing) error = %v, want ErrNotFound", err)
	}
}

func TestMessageRejectsDeletedAndMissing(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if _, err := repo.Save("peer-a", id, []byte("old"), msg.Delivered, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.MarkDeleted(id, []byte("wiped")); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Message(id); !errors.Is(err, msg.ErrDeleted) {
		t.Fatalf("❌ Message(deleted) error = %v, want ErrDeleted", err)
	}
	if _, err := repo.Message([]byte("missing")); !errors.Is(err, msg.ErrNotFound) {
		t.Fatalf("❌ Message(missing) error = %v, want ErrNotFound", err)
	}
}
