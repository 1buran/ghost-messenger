package messages

import (
	"errors"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/presence"
	"github.com/1buran/ghost-messenger/types"
)

type fakeQueueSource struct {
	ids    map[types.GhostID][][]byte
	err    error
	result SweepResult
	serr   error
	now    time.Time
	ttl    time.Duration
	send   time.Duration
	ack    time.Duration
}

func (f *fakeQueueSource) LoadQueuedMessageIDs(peer types.GhostID) ([][]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.ids[peer], nil
}

func (f *fakeQueueSource) SweepMessageQueue(now time.Time, ttl, sending, ack time.Duration) (SweepResult, error) {
	f.now = now
	f.ttl = ttl
	f.send = sending
	f.ack = ack
	return f.result, f.serr
}

type recordingDeliverer struct {
	delivered []string
	attempts  []string
	failOn    string
}

func (d *recordingDeliverer) Deliver(id []byte) error {
	d.attempts = append(d.attempts, string(id))
	if d.failOn != "" && string(id) == d.failOn {
		return errors.New("send failed")
	}
	d.delivered = append(d.delivered, string(id))
	return nil
}

type fakeFailedNotifier struct {
	ids []string
}

func (f *fakeFailedNotifier) NotifyFailed(id string) {
	f.ids = append(f.ids, id)
}

func newWorkerWithNotifierForTest(t *testing.T, source *fakeQueueSource, deliverer *recordingDeliverer, notify *fakeFailedNotifier) *Worker {
	t.Helper()

	worker, err := NewWorker(source, deliverer, notify)
	if err != nil {
		t.Fatal("❌", err)
	}
	return worker
}

func newWorkerForTest(t *testing.T, source *fakeQueueSource, deliverer *recordingDeliverer) *Worker {
	t.Helper()

	return newWorkerWithNotifierForTest(t, source, deliverer, &fakeFailedNotifier{})
}

func TestWorkerDeliversMessageQueued(t *testing.T) {
	t.Parallel()

	deliverer := &recordingDeliverer{}
	worker := newWorkerForTest(t, &fakeQueueSource{}, deliverer)

	eff := worker.Update(MessageQueued{ID: "id-1"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 1 || deliverer.delivered[0] != "id-1" {
		t.Fatalf("❌ delivered %v, want [id-1]", deliverer.delivered)
	}
}

func TestWorkerDeliversMessagesQueued(t *testing.T) {
	t.Parallel()

	deliverer := &recordingDeliverer{}
	worker := newWorkerForTest(t, &fakeQueueSource{}, deliverer)

	eff := worker.Update(MessagesQueued{Messages: []SavedMessage{
		{Peer: "peer-1", ID: "id-1"},
		{Peer: "peer-1", ID: "id-2"},
	}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 2 ||
		deliverer.delivered[0] != "id-1" ||
		deliverer.delivered[1] != "id-2" {
		t.Fatalf("❌ delivered %v, want [id-1 id-2]", deliverer.delivered)
	}
}

func TestWorkerDeliversBatchPerPeer(t *testing.T) {
	t.Parallel()

	deliverer := &recordingDeliverer{failOn: "id-1"}
	worker := newWorkerForTest(t, &fakeQueueSource{}, deliverer)

	eff := worker.Update(MessagesQueued{Messages: []SavedMessage{
		{Peer: "peer-1", ID: "id-1"},
		{Peer: "peer-2", ID: "id-2"},
	}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 1 || deliverer.delivered[0] != "id-2" {
		t.Fatalf("❌ delivered %v, want [id-2]", deliverer.delivered)
	}
	if len(deliverer.attempts) != sendAttempts+1 || deliverer.attempts[sendAttempts] != "id-2" {
		t.Fatalf("❌ attempts = %v, want %d attempts of id-1 and then id-2", deliverer.attempts, sendAttempts)
	}
}

func TestWorkerDrainsPeerOnPresenceOnline(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{ids: map[types.GhostID][][]byte{
		"peer-1": {[]byte("id-1"), []byte("id-2")},
	}}
	deliverer := &recordingDeliverer{}
	worker := newWorkerForTest(t, source, deliverer)

	eff := worker.Update(presence.Changes{{Peer: "peer-1", Online: true}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 2 ||
		deliverer.delivered[0] != "id-1" ||
		deliverer.delivered[1] != "id-2" {
		t.Fatalf("❌ delivered %v, want [id-1 id-2]", deliverer.delivered)
	}
}

func TestWorkerContinuesOtherPeersAfterFailure(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{ids: map[types.GhostID][][]byte{
		"peer-1": {[]byte("id-1")},
		"peer-2": {[]byte("id-2")},
	}}
	deliverer := &recordingDeliverer{failOn: "id-1"}
	worker := newWorkerForTest(t, source, deliverer)

	eff := worker.Update(presence.Changes{
		{Peer: "peer-1", Online: true},
		{Peer: "peer-2", Online: true},
	})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 1 || deliverer.delivered[0] != "id-2" {
		t.Fatalf("❌ delivered %v, want [id-2]", deliverer.delivered)
	}
	if len(deliverer.attempts) != sendAttempts+1 || deliverer.attempts[sendAttempts] != "id-2" {
		t.Fatalf("❌ attempts = %v, want %d attempts of id-1 and then id-2", deliverer.attempts, sendAttempts)
	}
}

func TestWorkerIgnoresPresenceOffline(t *testing.T) {
	t.Parallel()

	worker := newWorkerForTest(t, &fakeQueueSource{}, &recordingDeliverer{})
	if eff := worker.Update(presence.Changes{{Peer: "peer-1", Online: false}}); eff != nil {
		t.Fatal("❌ expected no effect for an offline change")
	}
}

func TestWorkerStopsDrainingOnRetryableError(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{ids: map[types.GhostID][][]byte{
		"peer-1": {[]byte("id-1"), []byte("id-2")},
	}}
	deliverer := &recordingDeliverer{failOn: "id-1"}
	worker := newWorkerForTest(t, source, deliverer)

	eff := worker.Update(presence.Changes{{Peer: "peer-1", Online: true}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(deliverer.delivered) != 0 {
		t.Fatalf("❌ delivered %v, want none after the first failure", deliverer.delivered)
	}
	if len(deliverer.attempts) != sendAttempts {
		t.Fatalf("❌ attempts = %v, want %d", deliverer.attempts, sendAttempts)
	}
}

func TestWorkerSweepsOnTimer(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{
		result: SweepResult{
			Expired: []string{"old"},
			Ready: []ReadyQueue{{
				Peer: "peer-1",
				IDs:  [][]byte{[]byte("id-1")},
			}},
		},
	}
	deliverer := &recordingDeliverer{}
	notify := &fakeFailedNotifier{}
	worker := newWorkerWithNotifierForTest(t, source, deliverer, notify)

	eff := worker.Update(core.Timer{Label: SweepInterval})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if source.ttl != QueueTTL || source.send != SendingTimeout || source.ack != AckTimeout {
		t.Fatalf("❌ timeouts = (%v, %v, %v), want (%v, %v, %v)",
			source.ttl, source.send, source.ack, QueueTTL, SendingTimeout, AckTimeout)
	}
	if source.now.IsZero() {
		t.Fatal("❌ sweep time is zero")
	}
	if len(notify.ids) != 1 || notify.ids[0] != "old" {
		t.Fatalf("❌ expired = %v, want [old]", notify.ids)
	}
	if len(deliverer.delivered) != 1 || deliverer.delivered[0] != "id-1" {
		t.Fatalf("❌ delivered %v, want [id-1]", deliverer.delivered)
	}
}

func TestWorkerRecoversSending(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{}
	worker := newWorkerForTest(t, source, &recordingDeliverer{})

	eff := worker.Update(RecoverQueue{})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if source.send != 0 {
		t.Fatalf("❌ sending timeout = %v, want 0 for recovery", source.send)
	}
}

func TestWorkerIgnoresOtherTimers(t *testing.T) {
	t.Parallel()

	worker := newWorkerForTest(t, &fakeQueueSource{}, &recordingDeliverer{})
	if eff := worker.Update(core.Timer{Label: "other"}); eff != nil {
		t.Fatal("❌ expected no effect for another timer")
	}
}

func TestWorkerHandlesSweepError(t *testing.T) {
	t.Parallel()

	source := &fakeQueueSource{serr: errors.New("sweep failed")}
	worker := newWorkerForTest(t, source, &recordingDeliverer{})

	eff := worker.Update(core.Timer{Label: SweepInterval})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if msg := eff(); msg != nil {
		t.Fatalf("❌ effect returned %T, want nil", msg)
	}
}

func TestNewWorkerRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	if _, err := NewWorker(nil, &recordingDeliverer{}, &fakeFailedNotifier{}); err == nil {
		t.Fatal("❌ expected an error for a nil queue store")
	}
	if _, err := NewWorker(&fakeQueueSource{}, nil, &fakeFailedNotifier{}); err == nil {
		t.Fatal("❌ expected an error for a nil deliverer")
	}
	if _, err := NewWorker(&fakeQueueSource{}, &recordingDeliverer{}, nil); err == nil {
		t.Fatal("❌ expected an error for a nil notifier")
	}
}
