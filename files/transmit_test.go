package files

import (
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/core"
)

func TestNewProgress(t *testing.T) {
	t.Parallel()

	dispatcher := core.NewDispatcher()
	var calls []string
	notify := &fakeNotifier{calls: &calls, progress: make(chan TransmitComplete, 1)}
	model, err := NewModel(
		&fakeFileRepo{calls: &calls},
		&fakeAcker{calls: &calls},
		notify,
		&fakeAliaser{calls: &calls},
	)
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}
	dispatcher.RegisterConsumer(model)
	go dispatcher.Run(t.Context())

	progress, err := NewProgress(dispatcher)
	if err != nil {
		t.Fatalf("❌ failed to create progress: %v", err)
	}

	progress.Progress("file-1", 42, 100)
	if got := waitProgress(t, notify.progress); got != (TransmitComplete{ID: "file-1", Percent: 42}) {
		t.Fatalf("❌ progress = %+v, want file-1/42", got)
	}

	progress.Progress("file-1", 100, 100)
	if got := waitProgress(t, notify.progress); got.Percent != 100 {
		t.Fatalf("❌ progress = %+v, want 100", got)
	}
}

func TestNewProgressRejectsNilDispatcher(t *testing.T) {
	t.Parallel()

	if _, err := NewProgress(nil); err == nil {
		t.Fatal("❌ nil dispatcher accepted")
	}
}

func waitProgress(t *testing.T, got <-chan TransmitComplete) TransmitComplete {
	t.Helper()

	select {
	case update := <-got:
		return update
	case <-time.After(time.Second):
		t.Fatal("❌ timed out waiting for progress")
		return TransmitComplete{}
	}
}
