package devices

import (
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestRepoBlocksRevokedDevices(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	blocked, err := repo.Blocked("peer-1")
	if err != nil || blocked {
		t.Fatalf("❌ initial Blocked = %v/%v, want false/nil", blocked, err)
	}
	if err := repo.Block("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	blocked, err = repo.Blocked("peer-1")
	if err != nil || !blocked {
		t.Fatalf("❌ Blocked = %v/%v, want true/nil", blocked, err)
	}
}

func TestRepoStoresDeviceListVersion(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	version, err := repo.ListVersion("account-1")
	if err != nil || version != 0 {
		t.Fatalf("❌ initial version = %d/%v, want 0/nil", version, err)
	}
	if err := repo.SaveListVersion("account-1", 7); err != nil {
		t.Fatal("❌", err)
	}
	version, err = repo.ListVersion("account-1")
	if err != nil || version != 7 {
		t.Fatalf("❌ version = %d/%v, want 7/nil", version, err)
	}
}

func TestRepoQueuesAndDeletesRevoke(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	if err := repo.QueueRevoke("peer-1", []byte("frame")); err != nil {
		t.Fatal("❌", err)
	}
	var got []byte
	if err := repo.LoadRevokes(func(id types.PeerID, frame []byte) bool {
		if id != "peer-1" {
			t.Fatalf("❌ revoke id = %s, want peer-1", id)
		}
		got = append([]byte(nil), frame...)
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if string(got) != "frame" {
		t.Fatalf("❌ frame = %q, want frame", got)
	}
	if err := repo.DeleteRevoke("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.LoadRevokes(func(types.PeerID, []byte) bool {
		t.Fatal("❌ revoke still queued")
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
}

func TestRepoListSkipsRevocationKeys(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	cert := &protocol.GhostDeviceCert{
		Body: &protocol.GhostDevice{AccountId: "account-1", DeviceName: "device"},
		Sign: []byte("signature"),
	}
	if err := repo.Save("peer-1", cert); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Block("peer-2"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveListVersion("account-1", 3); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.QueueRevoke("peer-3", []byte("frame")); err != nil {
		t.Fatal("❌", err)
	}

	count := 0
	if err := repo.List(func(types.PeerID, *protocol.GhostDeviceCert) bool {
		count++
		return true
	}); err != nil {
		t.Fatalf("❌ List() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("❌ List() saw %d devices, want 1", count)
	}
}

func TestRepoDeleteCertificateKeepsRevocationState(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	cert := &protocol.GhostDeviceCert{
		Body: &protocol.GhostDevice{AccountId: "account-1", DeviceName: "device"},
		Sign: []byte("signature"),
	}
	if err := repo.Save("peer-1", cert); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Block("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.SaveListVersion("account-1", 3); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.QueueRevoke("peer-1", []byte("frame")); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Delete("peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err := repo.Load("peer-1"); err != nil || ok {
		t.Fatalf("❌ certificate still present: ok=%v err=%v", ok, err)
	}
	if blocked, err := repo.Blocked("peer-1"); err != nil || !blocked {
		t.Fatalf("❌ blocklist lost: blocked=%v err=%v", blocked, err)
	}
	if version, err := repo.ListVersion("account-1"); err != nil || version != 3 {
		t.Fatalf("❌ list version lost: version=%d err=%v", version, err)
	}
	if err := repo.LoadRevokes(func(id types.PeerID, _ []byte) bool {
		if id != "peer-1" {
			t.Fatalf("❌ revoke id = %s, want peer-1", id)
		}
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
}
