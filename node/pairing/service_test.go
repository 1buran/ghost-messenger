package pairing_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/pairing"
	"github.com/1buran/ghost-messenger/types"
)

func TestPairIssuesCertificate(t *testing.T) {
	fixture := newPairFixture(t)
	joinerID := types.PeerID(fixture.joinerHost.ID().String())

	link, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}
	token := mustParseToken(t, link)
	if token.PeerID != joinerID {
		t.Fatalf("❌ token peer = %q, want %q", token.PeerID, joinerID)
	}

	if err := fixture.master.Pair(context.Background(), link); err != nil {
		t.Fatal("❌", err)
	}

	joinerCert := fixture.joinerStore.waitCert(t, joinerID)
	fixture.masterStore.waitCert(t, joinerID)
	select {
	case <-fixture.masterNotifier.devices:
	case <-time.After(3 * time.Second):
		t.Fatal("❌ master did not refresh the device roster")
	}
	select {
	case <-fixture.masterAnnouncer.called:
	case <-time.After(3 * time.Second):
		t.Fatal("❌ master did not broadcast the device list")
	}

	joinerEntry, err := identity.VerifyCert(joinerCert)
	if err != nil {
		t.Fatal("❌", err)
	}
	if joinerEntry.AccountID != fixture.accountID {
		t.Fatalf("❌ certificate account = %q, want %q", joinerEntry.AccountID, fixture.accountID)
	}
	if joinerEntry.DeviceID != joinerID {
		t.Fatalf("❌ certificate device = %q, want %q", joinerEntry.DeviceID, joinerID)
	}
	if !joinerEntry.Cert.GetBody().GetDesktop() {
		t.Fatal("❌ certificate lost the desktop flag from the join token")
	}

	if got := waitNotification(t, fixture.masterNotifier.succeeded); got != joinerID {
		t.Fatalf("❌ master pairing notification = %q, want %q", got, joinerID)
	}
	masterID := types.PeerID(fixture.masterHost.ID().String())
	if got := waitNotification(t, fixture.joinerNotifier.succeeded); got != masterID {
		t.Fatalf("❌ joiner pairing notification = %q, want %q", got, masterID)
	}
	select {
	case got := <-fixture.joinerContacts.called:
		if got != masterID {
			t.Fatalf("❌ contact pull peer = %q, want %q", got, masterID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("❌ joiner did not pull contacts before completing pairing")
	}
	select {
	case <-fixture.joinerContacts.status:
	case <-time.After(3 * time.Second):
		t.Fatal("❌ joiner did not publish the contact sync status")
	}

	// ACCEPT carries only the joining device certificate; the secondary does
	// not store a separate master certificate.
	if ids := fixture.joinerStore.ids(); len(ids) != 1 || ids[0] != joinerID {
		t.Fatalf("❌ joiner store = %v, want only %s", ids, joinerID)
	}
}

func TestPairCompletesWhenSyncContactsFails(t *testing.T) {
	fixture := newPairFixture(t)
	fixture.joinerContacts.setErr(errors.New("contact pull failed"))
	joinerID := types.PeerID(fixture.joinerHost.ID().String())

	link, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := fixture.master.Pair(context.Background(), link); err != nil {
		t.Fatal("❌", err)
	}
	fixture.joinerStore.waitCert(t, joinerID)
	waitNotification(t, fixture.joinerNotifier.succeeded)
}

func TestPairRejectsWrongSecret(t *testing.T) {
	fixture := newPairFixture(t)
	joinerID := types.PeerID(fixture.joinerHost.ID().String())

	link, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}
	token := mustParseToken(t, link)
	token.Secret[0] ^= 0xff

	if err := fixture.master.Pair(context.Background(), token.String()); err != nil {
		t.Fatal("❌", err)
	}
	fixture.joinerStore.waitNoCert(t, joinerID)
	fixture.masterStore.waitNoCert(t, joinerID)

	// A bad attempt must not poison the join state: the original link still
	// completes.
	if err := fixture.master.Pair(context.Background(), link); err != nil {
		t.Fatal("❌", err)
	}
	fixture.joinerStore.waitCert(t, joinerID)
	fixture.masterStore.waitCert(t, joinerID)
}

func TestPairRequiresMaster(t *testing.T) {
	fixture := newPairFixture(t)
	link, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := fixture.joiner.Pair(context.Background(), link); !errors.Is(err, pairing.ErrNotMaster) {
		t.Fatalf("❌ Pair() error = %v, want %v", err, pairing.ErrNotMaster)
	}
}

func TestStartJoinRequiresNoAccount(t *testing.T) {
	fixture := newPairFixture(t)

	if _, err := fixture.master.StartJoin("Phone"); !errors.Is(err, pairing.ErrHasAccount) {
		t.Fatalf("❌ StartJoin() error = %v, want %v", err, pairing.ErrHasAccount)
	}
}

func TestStartJoinReplacesPreviousLink(t *testing.T) {
	fixture := newPairFixture(t)
	joinerID := types.PeerID(fixture.joinerHost.ID().String())

	first, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}
	second, err := fixture.joiner.StartJoin("Tablet")
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := fixture.master.Pair(context.Background(), first); err != nil {
		t.Fatal("❌", err)
	}
	fixture.joinerStore.waitNoCert(t, joinerID)
	fixture.masterStore.waitNoCert(t, joinerID)

	if err := fixture.master.Pair(context.Background(), second); err != nil {
		t.Fatal("❌", err)
	}
	cert := fixture.joinerStore.waitCert(t, joinerID)
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		t.Fatal("❌", err)
	}
	if name := entry.Cert.GetBody().GetDeviceName(); name != "Tablet" {
		t.Fatalf("❌ certificate device name = %q, want %q", name, "Tablet")
	}
}

func TestNewServiceRejectsInvalidConfig(t *testing.T) {
	h := newTestHost(t, newTestKey(t))
	key := newTestKey(t)
	otherKey := newTestKey(t)
	otherAccountID, err := identity.AccountID(otherKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	if _, err := pairing.NewService(nil, "", nil, newFakeStore(), nil, nil, nil, false); err == nil {
		t.Fatal("❌ NewService accepted a nil host")
	}
	if _, err := pairing.NewService(h, "", nil, nil, nil, nil, nil, false); err == nil {
		t.Fatal("❌ NewService accepted a nil store")
	}
	if _, err := pairing.NewService(h, "", key, newFakeStore(), nil, nil, nil, false); err == nil {
		t.Fatal("❌ NewService accepted a master without an account id")
	}
	if _, err := pairing.NewService(h, otherAccountID, key, newFakeStore(), nil, nil, nil, false); err == nil {
		t.Fatal("❌ NewService accepted a mismatched account id")
	}
}

func TestPairRejectsMalformedLink(t *testing.T) {
	fixture := newPairFixture(t)

	if err := fixture.master.Pair(context.Background(), "not a pairing link"); err == nil {
		t.Fatal("❌ Pair accepted a malformed link")
	}
}

func TestValidateLink(t *testing.T) {
	fixture := newPairFixture(t)

	if err := fixture.master.ValidateLink("not a pairing link"); err == nil {
		t.Fatal("❌ ValidateLink accepted a malformed link")
	}

	link, err := fixture.joiner.StartJoin("Phone")
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := fixture.joiner.ValidateLink(link); !errors.Is(err, pairing.ErrNotMaster) {
		t.Fatalf("❌ ValidateLink() error = %v, want %v", err, pairing.ErrNotMaster)
	}
}
