package messages

import (
	"testing"

	msg "github.com/1buran/ghost-messenger/messages"
)

func TestDeferredAckAppliesAfterMessageSave(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	id := []byte("id-1")
	if err := repo.DeferAck(id, "peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.ApplyDeferredAcks(id); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Save("peer-a", id, []byte("one"), msg.WaitForAck, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.ApplyDeferredAcks(id); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Delivered {
		t.Fatalf("❌ status = %v, want Delivered", got)
	}
}
