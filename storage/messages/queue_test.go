package messages

import (
	"errors"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"

	msg "github.com/1buran/ghost-messenger/messages"
)

func statusOf(t *testing.T, repo *Repo, id string) msg.Status {
	t.Helper()

	var status msg.Status
	err := repo.db.View(func(txn *badger.Txn) error {
		m, err := metaByID(txn, []byte(id))
		if err != nil {
			return err
		}
		status = m.status
		return nil
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	return status
}

func readyMessageIDs(t *testing.T, result msg.SweepResult, peer string) []string {
	t.Helper()

	for _, queue := range result.Ready {
		if string(queue.Peer) != peer {
			continue
		}
		ids := make([]string, 0, len(queue.IDs))
		for _, id := range queue.IDs {
			ids = append(ids, string(id))
		}
		return ids
	}
	return nil
}

func TestSaveCreatesQueueIndexForOutgoing(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("out-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ outgoing queue keys = %d, want 1", n)
	}

	if _, err := repo.Save("peer-a", []byte("in-1"), []byte("two"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ queue keys after an incoming message = %d, want 1", n)
	}
}

func TestStartSendClaimsOnlyOnce(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	item, started, err := repo.StartSend([]byte("id-1"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if !started {
		t.Fatal("❌ StartSend did not claim a queued message")
	}
	if string(item.ID) != "id-1" || item.Peer != "peer-a" {
		t.Fatalf("❌ claimed %+v, want id-1 and peer-a", item)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Sending {
		t.Fatalf("❌ status = %v, want Sending", got)
	}

	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || started {
		t.Fatalf("❌ second StartSend = (%v, %v), want (false, nil)", started, err)
	}
}

func TestQueuedIDsReturnsOnlyQueuedMessages(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Save("peer-a", []byte("018f0000-0000-7000-8000-000000000002"), []byte("two"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := repo.Save("peer-b", []byte("018f0000-0000-7000-8000-000000000003"), []byte("three"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend([]byte("018f0000-0000-7000-8000-000000000002")); err != nil || !started {
		t.Fatalf("❌ StartSend(018f0000-0000-7000-8000-000000000002) = (%v, %v), want (true, nil)", started, err)
	}

	ids, err := repo.QueuedIDs("peer-a")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(ids) != 1 || string(ids[0]) != "id-1" {
		t.Fatalf("❌ QueuedIDs(peer-a) = %q, want [id-1]", ids)
	}
}

func TestRequeueAndWaitForAck(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	if _, _, err := repo.StartSend([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Requeue([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status after requeue = %v, want Queued", got)
	}

	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || !started {
		t.Fatalf("❌ StartSend after requeue = (%v, %v), want (true, nil)", started, err)
	}
	if err := repo.MarkWaitForAck([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.WaitForAck {
		t.Fatalf("❌ status = %v, want WaitForAck", got)
	}

	if err := repo.Requeue([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status after ack-timeout requeue = %v, want Queued", got)
	}
}

func TestFailRemovesQueueIndex(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Fail([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Failed {
		t.Fatalf("❌ status = %v, want Failed", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}
}

func TestMarkDeliveredVerifiesPeerAndRemovesQueueIndex(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.MarkDelivered([]byte("id-1"), "peer-b"); !errors.Is(err, msg.ErrSenderMismatch) {
		t.Fatalf("❌ MarkDelivered from a wrong peer = %v, want ErrSenderMismatch", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status after a wrong ACK = %v, want Queued", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 1 {
		t.Fatalf("❌ queue keys after a wrong ACK = %d, want 1", n)
	}

	if err := repo.MarkDelivered([]byte("id-1"), "peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Delivered {
		t.Fatalf("❌ status = %v, want Delivered", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys after ACK = %d, want 0", n)
	}
}

func TestDeleteRemovesQueueIndex(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Delete("peer-a"); err != nil {
		t.Fatal("❌", err)
	}
	if n := countPrefix(t, repo, queuePrefix); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}
}

func TestSweepQueueExpiresMessages(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("018f0000-0000-7000-8000-000000000001"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	result, err := repo.SweepQueue(time.Now().Add(48*time.Hour), 24*time.Hour, time.Minute, time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(result.Expired) != 1 || result.Expired[0] != "018f0000-0000-7000-8000-000000000001" {
		t.Fatalf("❌ expired = %v, want [018f0000-0000-7000-8000-000000000001]", result.Expired)
	}
	if len(result.Ready) != 0 {
		t.Fatalf("❌ ready = %v, want none", result.Ready)
	}
	if got := statusOf(t, repo, "018f0000-0000-7000-8000-000000000001"); got != msg.Failed {
		t.Fatalf("❌ status = %v, want Failed", got)
	}
	if n := countPrefix(t, repo, queueKeyPrefix("peer-a")); n != 0 {
		t.Fatalf("❌ queue keys = %d, want 0", n)
	}
}

func TestSweepQueueLeavesQueuedForPresence(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	result, err := repo.SweepQueue(time.Now(), time.Hour, time.Minute, time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(result.Ready) != 0 {
		t.Fatalf("❌ ready = %v, want none", result.Ready)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
}

func TestSweepQueueRequeuesStaleSending(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || !started {
		t.Fatalf("❌ StartSend = (%v, %v), want (true, nil)", started, err)
	}

	result, err := repo.SweepQueue(time.Now().Add(3*time.Minute), time.Hour, 2*time.Minute, time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	ids := readyMessageIDs(t, result, "peer-a")
	if len(ids) != 1 || ids[0] != "id-1" {
		t.Fatalf("❌ ready = %v, want [id-1]", ids)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
}

func TestSweepQueueKeepsFreshSending(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || !started {
		t.Fatalf("❌ StartSend = (%v, %v), want (true, nil)", started, err)
	}

	result, err := repo.SweepQueue(time.Now().Add(time.Minute), time.Hour, 2*time.Minute, time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(result.Ready) != 0 {
		t.Fatalf("❌ ready = %v, want none", result.Ready)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Sending {
		t.Fatalf("❌ status = %v, want Sending", got)
	}
}

func TestSweepQueueRequeuesStaleWaitForAck(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || !started {
		t.Fatalf("❌ StartSend = (%v, %v), want (true, nil)", started, err)
	}
	if err := repo.MarkWaitForAck([]byte("id-1")); err != nil {
		t.Fatal("❌", err)
	}

	result, err := repo.SweepQueue(time.Now().Add(6*time.Minute), time.Hour, 2*time.Minute, 5*time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	ids := readyMessageIDs(t, result, "peer-a")
	if len(ids) != 1 || ids[0] != "id-1" {
		t.Fatalf("❌ ready = %v, want [id-1]", ids)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
}

func TestSweepQueueRecoversSendingAtStartup(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.Save("peer-a", []byte("id-1"), []byte("one"), msg.Queued, msg.Outgoing); err != nil {
		t.Fatal("❌", err)
	}
	if _, started, err := repo.StartSend([]byte("id-1")); err != nil || !started {
		t.Fatalf("❌ StartSend = (%v, %v), want (true, nil)", started, err)
	}

	result, err := repo.SweepQueue(time.Now(), time.Hour, 0, time.Minute)
	if err != nil {
		t.Fatal("❌", err)
	}
	ids := readyMessageIDs(t, result, "peer-a")
	if len(ids) != 1 || ids[0] != "id-1" {
		t.Fatalf("❌ ready = %v, want [id-1]", ids)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.Queued {
		t.Fatalf("❌ status = %v, want Queued", got)
	}
}

func TestSweepQueueRejectsInvalidTimeouts(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.SweepQueue(time.Now(), 0, time.Minute, time.Minute); err == nil {
		t.Fatal("❌ expected an error for a zero ttl")
	}
	if _, err := repo.SweepQueue(time.Now(), time.Hour, -time.Second, time.Minute); err == nil {
		t.Fatal("❌ expected an error for a negative sending timeout")
	}
	if _, err := repo.SweepQueue(time.Now(), time.Hour, time.Minute, -time.Second); err == nil {
		t.Fatal("❌ expected an error for a negative ack timeout")
	}
}

func TestSaveSyncedDoesNotEnterQueue(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if _, err := repo.SaveSynced(
		"peer-a", []byte("id-1"), []byte("one"), msg.WaitForAck, msg.Outgoing,
	); err != nil {
		t.Fatal("❌", err)
	}
	ids, err := repo.QueuedIDs("peer-a")
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(ids) != 0 {
		t.Fatalf("❌ queued IDs = %q, want none", ids)
	}
	if got := statusOf(t, repo, "id-1"); got != msg.WaitForAck {
		t.Fatalf("❌ status = %v, want WaitForAck", got)
	}
}
