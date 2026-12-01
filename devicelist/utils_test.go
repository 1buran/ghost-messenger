package devicelist_test

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/protocol"
)

func TestDeviceListRoundTrip(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	deviceA := newKey(t)
	deviceB := newKey(t)
	list := mustDeviceList(t, account, 7, deviceA, deviceB)

	entries, err := devicelist.VerifyDeviceList(list, account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(entries) != 2 {
		t.Fatalf("❌ entries = %d, want 2", len(entries))
	}
	for i, entry := range entries {
		if entry.AccountPub == nil || entry.DevicePub == nil || entry.DeviceID == "" {
			t.Fatalf("❌ entry %d is incomplete: %+v", i, entry)
		}
	}
}

func TestDeviceListRejectsTampering(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	list := mustDeviceList(t, account, 7, newKey(t))

	list.Version++
	if _, err := devicelist.VerifyDeviceList(list, account.GetPublic()); !errors.Is(err, devicelist.ErrDeviceListSignature) {
		t.Fatalf("❌ VerifyDeviceList() error = %v, want %v", err, devicelist.ErrDeviceListSignature)
	}
}

func TestDeviceListRejectsAnotherAccount(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	other := newKey(t)
	cert := certFor(t, account, newKey(t))

	list, err := devicelist.IssueDeviceList(other, []*protocol.GhostDeviceCert{cert}, 1)
	if !errors.Is(err, devicelist.ErrDeviceListAccount) {
		t.Fatalf("❌ IssueDeviceList() error = %v, want %v", err, devicelist.ErrDeviceListAccount)
	}
	if list != nil {
		t.Fatalf("❌ IssueDeviceList() = %+v, want nil", list)
	}
}

func TestDeviceListRejectsDuplicates(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	cert := certFor(t, account, newKey(t))

	if _, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{cert, proto.Clone(cert).(*protocol.GhostDeviceCert)}, 1); !errors.Is(err, devicelist.ErrDeviceListDuplicate) {
		t.Fatalf("❌ IssueDeviceList() error = %v, want %v", err, devicelist.ErrDeviceListDuplicate)
	}
}

func TestDeviceListRejectsInvalidShape(t *testing.T) {
	t.Parallel()

	account := newKey(t)
	if _, err := devicelist.IssueDeviceList(account, nil, 1); !errors.Is(err, devicelist.ErrDeviceListSize) {
		t.Fatalf("❌ empty list error = %v, want %v", err, devicelist.ErrDeviceListSize)
	}
	if _, err := devicelist.IssueDeviceList(account, []*protocol.GhostDeviceCert{certFor(t, account, newKey(t))}, 0); !errors.Is(err, devicelist.ErrDeviceListVersion) {
		t.Fatalf("❌ zero version error = %v, want %v", err, devicelist.ErrDeviceListVersion)
	}
}

func mustDeviceList(t *testing.T, account crypto.PrivKey, version uint64, devices ...crypto.PrivKey) *protocol.GhostDeviceList {
	t.Helper()

	certs := make([]*protocol.GhostDeviceCert, 0, len(devices))
	for _, device := range devices {
		certs = append(certs, certFor(t, account, device))
	}
	list, err := devicelist.IssueDeviceList(account, certs, version)
	if err != nil {
		t.Fatal("❌", err)
	}
	return list
}
