package meet

import (
	"bytes"
	"sync"
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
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

func TestIncomingRoundTripAndOrder(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	if err := repo.SaveIn("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveIn("ghost-2", "peer-2", "Bob"); err != nil {
		t.Fatal("❌", err)
	}

	id, node, alias, ok, err := repo.NextIn()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || id != "ghost-1" || node != "peer-1" || alias != "Alice" {
		t.Fatalf("❌ NextIn = (%q, %q, %q, %v), want (ghost-1, peer-1, Alice, true)",
			id, node, alias, ok)
	}

	node, alias, ok, err = repo.PopIn("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || node != "peer-1" || alias != "Alice" {
		t.Fatalf("❌ PopIn = (%q, %q, %v), want (peer-1, Alice, true)", node, alias, ok)
	}

	if _, _, ok, err = repo.PopIn("ghost-1"); err != nil || ok {
		t.Fatalf("❌ second PopIn = (%v, %v), want (false, nil)", ok, err)
	}

	if _, _, _, ok, err = repo.NextIn(); err != nil || !ok {
		t.Fatalf("❌ NextIn after take = (%v, %v), want (true, nil)", ok, err)
	}

	if err := repo.DeleteIn("ghost-2"); err != nil {
		t.Fatal("❌", err)
	}
	if _, _, _, ok, err = repo.NextIn(); err != nil || ok {
		t.Fatalf("❌ NextIn after delete = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestEachInMeetReturnsTheAlias(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveIn("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveIn("ghost-2", "peer-2", "Bob"); err != nil {
		t.Fatal("❌", err)
	}

	got := make(map[types.GhostID]string)
	if err := repo.EachInMeet(func(id types.GhostID, alias string) bool {
		got[id] = alias
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}

	if len(got) != 2 || got["ghost-1"] != "Alice" || got["ghost-2"] != "Bob" {
		t.Fatalf("❌ EachInMeet = %v, want ghost-1/Alice and ghost-2/Bob", got)
	}
}

// PopIn must be the single transition: two concurrent accepts cannot
// both save the same peer.
func TestPopInIsAtomic(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveIn("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		acks int
	)
	for range 10 {
		wg.Go(func() {
			_, _, ok, err := repo.PopIn("ghost-1")
			if err != nil {
				t.Errorf("❌ PopIn: %v", err)
				return
			}
			if ok {
				mu.Lock()
				acks++
				mu.Unlock()
			}
		})
	}
	wg.Wait()

	if acks != 1 {
		t.Fatalf("❌ %d accepts succeeded, want exactly 1", acks)
	}
}

func TestOutgoingConsume(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	if ok, err := repo.IsRequested("ghost-1"); err != nil || ok {
		t.Fatalf("❌ IsRequested before mark = (%v, %v), want (false, nil)", ok, err)
	}
	if err := repo.SaveOut("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if ok, err := repo.IsRequested("ghost-1"); err != nil || !ok {
		t.Fatalf("❌ IsRequested after mark = (%v, %v), want (true, nil)", ok, err)
	}

	if ok, err := repo.PopOut("ghost-1"); err != nil || !ok {
		t.Fatalf("❌ PopOut = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := repo.PopOut("ghost-1"); err != nil || ok {
		t.Fatalf("❌ second PopOut = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestEachOutMeetReturnsThePeer(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveOut("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveOut("ghost-2", "peer-2"); err != nil {
		t.Fatal("❌", err)
	}

	got := make(map[types.GhostID]types.PeerID)
	if err := repo.EachOutMeet(func(id types.GhostID, node types.PeerID, delivered bool) bool {
		if delivered {
			t.Fatalf("❌ %s is marked delivered right after SaveOut", id)
		}
		got[id] = node
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}

	if len(got) != 2 || got["ghost-1"] != "peer-1" || got["ghost-2"] != "peer-2" {
		t.Fatalf("❌ EachOutMeet = %v, want ghost-1/peer-1 and ghost-2/peer-2", got)
	}
}

func TestMarkOutDelivered(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveOut("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}

	delivered := false
	if err := repo.EachOutMeet(func(_ types.GhostID, _ types.PeerID, got bool) bool {
		delivered = got
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if delivered {
		t.Fatal("❌ a fresh request is marked delivered")
	}

	marked, err := repo.MarkOutDelivered("ghost-1")
	if err != nil || !marked {
		t.Fatalf("❌ MarkOutDelivered = (%v, %v), want (true, nil)", marked, err)
	}

	delivered = false
	if err := repo.EachOutMeet(func(_ types.GhostID, _ types.PeerID, got bool) bool {
		delivered = got
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if !delivered {
		t.Fatal("❌ the acknowledged request is not marked delivered")
	}
	if ok, err := repo.IsRequested("ghost-1"); err != nil || !ok {
		t.Fatalf("❌ IsRequested after delivery = (%v, %v), want (true, nil)", ok, err)
	}

	if ok, err := repo.PopOut("ghost-1"); err != nil || !ok {
		t.Fatalf("❌ PopOut = (%v, %v), want (true, nil)", ok, err)
	}
	if marked, err = repo.MarkOutDelivered("ghost-1"); err != nil || marked {
		t.Fatalf("❌ MarkOutDelivered after PopOut = (%v, %v), want (false, nil)", marked, err)
	}
}

func TestDeleteInOutDropsBothDirections(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveIn("ghost-1", "peer-1", "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveOut("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}

	if err := repo.DeleteInOut("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}

	if _, _, _, ok, err := repo.NextIn(); err != nil || ok {
		t.Fatalf("❌ NextIn after DeleteInOut = (%v, %v), want (false, nil)", ok, err)
	}
	if ok, err := repo.IsRequested("ghost-1"); err != nil || ok {
		t.Fatalf("❌ IsRequested after DeleteInOut = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestDeletingAMissingRequestIsNotAnError(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)

	if err := repo.DeleteIn("ghost-1"); err != nil {
		t.Fatalf("❌ DeleteIn on a missing request: %v", err)
	}
	if err := repo.DeleteInOut("ghost-1"); err != nil {
		t.Fatalf("❌ DeleteInOut on a missing request: %v", err)
	}
}

func TestNextInRejectsMalformedValue(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := dbutil.Save(repo.db, inPrefix+"ghost-1", []byte("no-separator")); err != nil {
		t.Fatal("❌", err)
	}

	if _, _, _, _, err := repo.NextIn(); err == nil {
		t.Fatal("❌ NextIn accepted a malformed value")
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	t.Parallel()

	value := encode("peer-1", "Alice|with|bars\nand a newline")
	node, alias, err := decode(value)
	if err != nil {
		t.Fatal("❌", err)
	}
	if node != "peer-1" || alias != "Alice|with|bars\nand a newline" {
		t.Fatalf("❌ decode = (%q, %q), want the original values", node, alias)
	}
	if !bytes.HasPrefix(value, []byte("peer-1\n")) {
		t.Fatalf("❌ encode = %q, want the peer first", value)
	}
}

func TestAcceptRoundTrip(t *testing.T) {
	t.Parallel()

	repo := newTestRepo(t)
	if err := repo.SaveAccept("ghost-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}

	got := make(map[types.GhostID]types.PeerID)
	if err := repo.EachAccept(func(id types.GhostID, node types.PeerID) bool {
		got[id] = node
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || got["ghost-1"] != "peer-1" {
		t.Fatalf("❌ EachAccept = %v, want ghost-1 -> peer-1", got)
	}

	if err := repo.DeleteAccept("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	got = make(map[types.GhostID]types.PeerID)
	if err := repo.EachAccept(func(id types.GhostID, node types.PeerID) bool {
		got[id] = node
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 0 {
		t.Fatalf("❌ EachAccept after delete = %v, want empty", got)
	}
	if err := repo.DeleteAccept("ghost-1"); err != nil {
		t.Fatalf("❌ DeleteAccept on a missing accept: %v", err)
	}
}
