package msglog

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	msglog "github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func newTestRepo(t *testing.T) *Repo {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db)
}

func TestFindEventNotFound(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	event := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "hello")
	message := testMessage(t, event)
	idKey := eventIDKey(message.GetId())
	origin := OriginKey{Account: "account-a", Device: "device-a", Gen: 11}
	key := eventKey("peer-a", origin, 1)
	check := func(chat types.GhostID) {
		t.Helper()

		err := repo.db.View(func(txn *badger.Txn) error {
			_, err := findEvent(txn, chat, message.GetId())
			return err
		})
		if !errors.Is(err, msglog.ErrEventNotFound) {
			t.Fatalf("❌ findEvent(%q) error = %v, want not found", chat, err)
		}
	}

	check("peer-a")

	if err := repo.db.Update(func(txn *badger.Txn) error {
		return txn.Set(idKey, key)
	}); err != nil {
		t.Fatal("❌", err)
	}
	check("peer-a")

	mismatched := &protocol.GhostMessagesLog{
		ChatId:   "peer-b",
		DeviceId: event.GetDeviceId(),
		Payload:  event.GetPayload(),
		Sign:     event.GetSign(),
	}
	data, err := proto.Marshal(mismatched)
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.db.Update(func(txn *badger.Txn) error {
		return txn.Set(key, data)
	}); err != nil {
		t.Fatal("❌", err)
	}
	check("peer-a")
}

func TestRepoAppendLoadAndDuplicate(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	repo := log.repo
	event1 := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "first")
	event2 := testEvent(t, "peer-a", "account-a", "device-a", 11, 2, "second")
	other := testEvent(t, "peer-b", "account-b", "device-b", 22, 1, "other")

	appendLog(t, log, event1)
	appendLog(t, log, event2)
	appendLog(t, log, event1)
	appendLog(t, log, other)
	log.restart(t)

	events, err := repo.Load("peer-a", nil, nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 2 || !proto.Equal(events[0], event1) || !proto.Equal(events[1], event2) {
		t.Fatalf("❌ Load = %v, want first and second", events)
	}

	seen := map[OriginKey]uint64{{Account: "account-a", Device: "device-a", Gen: 11}: 1}
	events, err = repo.Load("peer-a", seen, nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 1 || !proto.Equal(events[0], event2) {
		t.Fatalf("❌ Load after seen 1 = %v, want second", events)
	}

	have := HaveSet{{Account: "account-a", Device: "device-a", Gen: 11}: {2: {}}}
	events, err = repo.Load("peer-a", nil, have, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 1 || !proto.Equal(events[0], event1) {
		t.Fatalf("❌ Load skipping have 2 = %v, want first", events)
	}
}

func TestRepoHave(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	first := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "first")
	second := testEvent(t, "peer-a", "account-a", "device-a", 11, 2, "second")
	third := testEvent(t, "peer-a", "account-a", "device-a", 11, 3, "third")
	other := testEvent(t, "peer-a", "account-b", "device-b", 22, 1, "other")
	appendLog(t, log, first)
	appendLog(t, log, second)
	appendLog(t, log, third)
	appendLog(t, log, other)
	log.restart(t)

	origin := OriginKey{Account: "account-a", Device: "device-a", Gen: 11}
	seen := map[OriginKey]uint64{origin: 1}
	have, err := log.repo.Have("peer-a", seen)
	if err != nil {
		t.Fatal("❌", err)
	}
	if have.Has(origin, 1) || !have.Has(origin, 2) || !have.Has(origin, 3) {
		t.Fatalf("❌ have origin = %v, want 2 and 3", have)
	}
	otherOrigin := OriginKey{Account: "account-b", Device: "device-b", Gen: 22}
	if !have.Has(otherOrigin, 1) {
		t.Fatalf("❌ have other origin = %v, want 1", have)
	}
}

func TestRepoLoadMultipleOrigins(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	first := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "first")
	second := testEvent(t, "peer-a", "account-a", "device-a", 11, 2, "second")
	other := testEvent(t, "peer-a", "account-b", "device-b", 22, 1, "other")
	appendLog(t, log, first)
	appendLog(t, log, second)
	appendLog(t, log, other)
	log.restart(t)

	seen := map[OriginKey]uint64{{Account: "account-a", Device: "device-a", Gen: 11}: 1}
	events, err := log.repo.Load("peer-a", seen, nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 2 || !proto.Equal(events[0], second) || !proto.Equal(events[1], other) {
		t.Fatalf("❌ Load = %v, want second and other", events)
	}

	have := HaveSet{{Account: "account-a", Device: "device-a", Gen: 11}: {2: {}}}
	events, err = log.repo.Load("peer-a", nil, have, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 2 || !proto.Equal(events[0], first) || !proto.Equal(events[1], other) {
		t.Fatalf("❌ Load skipping have = %v, want first and other", events)
	}

	events, err = log.repo.Load("peer-a", nil, nil, 1)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 1 || !proto.Equal(events[0], first) {
		t.Fatalf("❌ Load limit 1 = %v, want first", events)
	}
}

func TestRepoConcurrentAppend(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	repo := log.repo
	const count = 16
	events := make([]*protocol.GhostMessagesLog, count)
	for i := range count {
		events[i] = testEvent(t, "peer-a", "account-a", "device-a", 11, uint64(i+1), strconv.Itoa(i))
	}

	errs := make(chan error, count)
	var wg sync.WaitGroup
	for _, event := range events {
		wg.Go(func() {
			errs <- log.Append(event)
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal("❌", err)
		}
	}
	log.restart(t)

	loaded, err := repo.Load("peer-a", nil, nil, count)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != count {
		t.Fatalf("❌ Load = %d events, want %d", len(loaded), count)
	}
}

func TestRepoConcurrentDuplicateAppend(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	repo := log.repo
	const count = 16
	event := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "same")

	errs := make(chan error, count)
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			errs <- log.Append(event)
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal("❌", err)
		}
	}
	log.restart(t)

	loaded, err := repo.Load("peer-a", nil, nil, count)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("❌ Load = %d events, want 1", len(loaded))
	}
}

func TestRepoRejectsInvalidEvent(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	valid := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "hello")
	noGen := testEvent(t, "peer-a", "account-a", "device-a", 0, 1, "hello")
	noSeq := testEvent(t, "peer-a", "account-a", "device-a", 11, 0, "hello")

	tests := []struct {
		name  string
		event *protocol.GhostMessagesLog
	}{
		{name: "nil", event: nil},
		{name: "chat", event: &protocol.GhostMessagesLog{DeviceId: "device-a", Payload: valid.GetPayload(), Sign: valid.GetSign()}},
		{name: "device", event: &protocol.GhostMessagesLog{ChatId: "peer-a", Payload: valid.GetPayload(), Sign: valid.GetSign()}},
		{name: "payload", event: &protocol.GhostMessagesLog{ChatId: "peer-a", DeviceId: "device-a", Sign: valid.GetSign()}},
		{name: "sign", event: &protocol.GhostMessagesLog{ChatId: "peer-a", DeviceId: "device-a", Payload: valid.GetPayload()}},
		{name: "not a message", event: &protocol.GhostMessagesLog{ChatId: "peer-a", DeviceId: "device-a", Payload: []byte("bad"), Sign: valid.GetSign()}},
		{name: "gen", event: noGen},
		{name: "seq", event: noSeq},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := log.Append(tt.event); err == nil {
				t.Fatal("❌ Append succeeded, want error")
			}
		})
	}
}

func TestEvent(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	event := testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "hello")
	appendLog(t, log, event)
	log.restart(t)
	message := testMessage(t, event)

	stored, err := log.Event("peer-a", message.GetId())
	if err != nil {
		t.Fatal("❌", err)
	}
	if !proto.Equal(stored, event) {
		t.Fatalf("❌ Event = %v, want the stored event", stored)
	}
	if _, err := log.Event("peer-b", message.GetId()); !errors.Is(err, msglog.ErrEventNotFound) {
		t.Fatalf("❌ Event(other chat) error = %v, want not found", err)
	}
	if _, err := log.Event("peer-a", "missing"); !errors.Is(err, msglog.ErrEventNotFound) {
		t.Fatalf("❌ Event(missing) error = %v, want not found", err)
	}
}

func TestRepoCreate(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	ids := []string{uuid.NewV7().String(), uuid.NewV7().String()}
	var seqs []uint64
	created := make([]*protocol.GhostMessagesLog, 0, 2)
	for _, id := range ids {
		event, err := log.Create("peer-a", "device-a", "account-a", id, func(gen, seq uint64) (*protocol.GhostMessagesLog, error) {
			seqs = append(seqs, seq)
			return buildTestEventID("peer-a", "account-a", "device-a", id, gen, seq, "created")
		})
		if err != nil {
			t.Fatal("❌", err)
		}
		if event.GetPayload() == nil {
			t.Fatal("❌ created event has no payload")
		}
		created = append(created, event)
	}
	if len(seqs) != 2 || seqs[0] != 1 || seqs[1] != 2 {
		t.Fatalf("❌ created sequences = %v, want [1 2]", seqs)
	}

	duplicate, err := log.Create("peer-a", "device-a", "account-a", ids[0], func(gen, seq uint64) (*protocol.GhostMessagesLog, error) {
		return buildTestEventID("peer-a", "account-a", "device-a", ids[0], gen, seq, "created")
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if !proto.Equal(duplicate, created[0]) {
		t.Fatalf("❌ duplicate create = %v, want the first stored event", duplicate)
	}

	replaced, err := log.Create("peer-a", "device-a", "account-a", ids[0], func(gen, seq uint64) (*protocol.GhostMessagesLog, error) {
		return buildTestEventID("peer-a", "account-a", "device-a", ids[0], gen, seq, "edited")
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if proto.Equal(replaced, created[0]) {
		t.Fatal("❌ changed payload did not replace the stored event")
	}
	if got := testMessage(t, replaced).GetText(); got != "edited" {
		t.Fatalf("❌ replaced text = %q, want edited", got)
	}
	if len(seqs) != 2 {
		t.Fatalf("❌ replacement allocated a new sequence: %v", seqs)
	}
	log.restart(t)

	events, err := log.repo.Load("peer-a", nil, nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(events) != 2 {
		t.Fatalf("❌ Load = %d events, want 2", len(events))
	}
}

// testLog owns a running log writer and can restart it after draining.
type testLog struct {
	*Log

	repo     *Repo
	observer func(types.GhostID)
}

func newTestLog(t *testing.T) *testLog {
	t.Helper()

	log := &testLog{repo: newTestRepo(t)}
	log.start(t)
	t.Cleanup(func() {
		if log.Log != nil {
			log.Shutdown()
		}
	})
	return log
}

func (l *testLog) start(t *testing.T) {
	t.Helper()

	l.Log = NewLog(l.repo, l.observer)
	go l.Run(t.Context())
}

// restart drains the current writer and starts a new one on the same repo.
func (l *testLog) restart(t *testing.T) {
	t.Helper()

	l.Shutdown()
	l.start(t)
}

func appendLog(t *testing.T, log *testLog, event *protocol.GhostMessagesLog) {
	t.Helper()

	if err := log.Append(event); err != nil {
		t.Fatal("❌", err)
	}
}

func testEvent(
	t *testing.T,
	chat, account, device string,
	gen, seq uint64,
	text string,
) *protocol.GhostMessagesLog {
	t.Helper()

	event, err := buildTestEvent(chat, account, device, gen, seq, text)
	if err != nil {
		t.Fatal("❌", err)
	}
	return event
}

func buildTestEvent(
	chat, account, device string,
	gen, seq uint64,
	text string,
) (*protocol.GhostMessagesLog, error) {
	return buildTestEventID(chat, account, device, "", gen, seq, text)
}

func buildTestEventID(
	chat, account, device, messageID string,
	gen, seq uint64,
	text string,
) (*protocol.GhostMessagesLog, error) {
	message := protocol.NewTextMessage(types.GhostID(account), protocol.GhostMessage_TEXT, text)
	if messageID != "" {
		message.Id = messageID
	}
	message.OriginGen = gen
	message.OriginSeq = seq
	payload, err := proto.Marshal(message)
	if err != nil {
		return nil, err
	}
	return &protocol.GhostMessagesLog{
		ChatId:   chat,
		DeviceId: device,
		Payload:  payload,
		Sign:     []byte("signature"),
	}, nil
}

func testMessage(t *testing.T, event *protocol.GhostMessagesLog) *protocol.GhostMessage {
	t.Helper()

	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		t.Fatal("❌", err)
	}
	return message
}

func TestObserverRunsForAppendNotAppendWait(t *testing.T) {
	t.Parallel()

	log := newTestLog(t)
	notified := make(chan types.GhostID, 2)
	log.observer = func(chat types.GhostID) { notified <- chat }
	log.restart(t)

	appendLog(t, log, testEvent(t, "peer-a", "account-a", "device-a", 11, 1, "first"))
	select {
	case chat := <-notified:
		if chat != "peer-a" {
			t.Fatalf("❌ observer chat = %q, want peer-a", chat)
		}
	case <-time.After(time.Second):
		t.Fatal("❌ observer was not called")
	}

	if err := log.AppendWait(testEvent(t, "peer-a", "account-a", "device-a", 11, 2, "second")); err != nil {
		t.Fatal("❌", err)
	}
	select {
	case chat := <-notified:
		t.Fatalf("❌ AppendWait notified chat %q", chat)
	case <-time.After(20 * time.Millisecond):
	}
}
