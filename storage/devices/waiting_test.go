package devices

import (
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestRepoWaitingCertificates(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	cert := &protocol.GhostDeviceCert{
		Body: &protocol.GhostDevice{AccountId: "account-1", DeviceName: "bot"},
		Sign: []byte("signature"),
	}
	if err := repo.SaveWaitingCert("account-1", "peer-1", cert); err != nil {
		t.Fatal("❌", err)
	}

	var got []string
	if err := repo.ListWaitingCerts(
		func(account types.GhostID, device types.PeerID, gotCert *protocol.GhostDeviceCert) bool {
			got = append(got, string(account)+":"+string(device)+":"+gotCert.GetBody().GetDeviceName())
			return true
		},
	); err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || got[0] != "account-1:peer-1:bot" {
		t.Fatalf("❌ ListWaitingCerts() = %v", got)
	}

	if err := repo.DeleteWaitingCert("account-1", "peer-1"); err != nil {
		t.Fatal("❌", err)
	}
	count := 0
	if err := repo.ListWaitingCerts(
		func(types.GhostID, types.PeerID, *protocol.GhostDeviceCert) bool {
			count++
			return true
		},
	); err != nil {
		t.Fatal("❌", err)
	}
	if count != 0 {
		t.Fatalf("❌ waiting certs after delete = %d, want 0", count)
	}
}
