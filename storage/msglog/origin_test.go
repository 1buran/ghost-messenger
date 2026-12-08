package msglog

import (
	"testing"

	"github.com/dgraph-io/badger/v4"
)

func TestOriginGenStableAndNonZero(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	origin := originRepo{db: repo.db}
	first, err := origin.gen()
	if err != nil {
		t.Fatal("❌", err)
	}
	if first == 0 {
		t.Fatal("❌ OriginGen returned zero")
	}

	second, err := origin.gen()
	if err != nil {
		t.Fatal("❌", err)
	}
	if second != first {
		t.Fatalf("❌ OriginGen changed from %d to %d", first, second)
	}
}

func TestOriginGenRejectsMalformed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value []byte
	}{
		{name: "short", value: []byte("short")},
		{name: "zero", value: make([]byte, originGenWidth)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := newTestRepo(t)
			if err := repo.db.Update(func(txn *badger.Txn) error {
				return txn.Set(originGenKey, tt.value)
			}); err != nil {
				t.Fatal("❌", err)
			}
			origin := originRepo{db: repo.db}
			if _, err := origin.gen(); err == nil {
				t.Fatal("❌ OriginGen succeeded, want error")
			}
		})
	}
}
