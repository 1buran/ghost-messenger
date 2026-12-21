package msgsync

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

type fakeLoader struct {
	chat   types.GhostID
	seen   map[storemsglog.OriginKey]uint64
	have   storemsglog.HaveSet
	limit  int
	events []*protocol.GhostMessagesLog
	err    error
}

func (f *fakeLoader) Load(
	chat types.GhostID,
	seen map[storemsglog.OriginKey]uint64,
	have storemsglog.HaveSet,
	limit int,
) ([]*protocol.GhostMessagesLog, error) {
	f.chat = chat
	f.seen = seen
	f.have = have
	f.limit = limit
	return f.events, f.err
}

type fakeDevices struct {
	entries map[types.PeerID]identity.Entry
	blocked map[types.PeerID]bool
	err     error
}

func (f *fakeDevices) Verified(id types.PeerID) (identity.Entry, bool, error) {
	if f.err != nil {
		return identity.Entry{}, false, f.err
	}
	entry, ok := f.entries[id]
	return entry, ok, nil
}

func (f *fakeDevices) Blocked(id types.PeerID) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.blocked[id], nil
}

type fakeCerts struct {
	entry   identity.Entry
	err     error
	peer    types.PeerID
	account types.GhostID
}

func (f *fakeCerts) RequestCert(
	_ context.Context,
	peer types.PeerID,
	account types.GhostID,
) (identity.Entry, error) {
	f.peer, f.account = peer, account
	return f.entry, f.err
}

func newTestService(
	t *testing.T,
	loader Loader,
	devices Devices,
	certs CertRequester,
	account types.GhostID,
) *Service {
	t.Helper()

	service, err := New(loader, devices, certs, account)
	if err != nil {
		t.Fatal("❌", err)
	}
	return service
}

func TestResponseLoadsSeenAndHave(t *testing.T) {
	t.Parallel()

	event := &protocol.GhostMessagesLog{ChatId: "account-a:account-b"}
	loader := &fakeLoader{events: []*protocol.GhostMessagesLog{event}}
	devices := &fakeDevices{entries: map[types.PeerID]identity.Entry{
		"device-b1": {AccountID: "account-b", DeviceID: "device-b1"},
	}}
	service := newTestService(t, loader.Load, devices, &fakeCerts{}, "account-a")

	response, err := service.Response(context.Background(), "device-b1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b",
		Limit:  10,
		Seen: []*protocol.OriginCursor{{
			AccountId: "account-b", DeviceId: "device-b1", Gen: 1, Seq: 5,
		}},
		Have: []*protocol.OriginCursor{{
			AccountId: "account-b", DeviceId: "device-b1", Gen: 1, Seq: 7,
		}},
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(response.GetEvents()) != 1 || response.GetEvents()[0] != event {
		t.Fatalf("❌ events = %v, want the loaded event", response.GetEvents())
	}
	origin := storemsglog.OriginKey{Account: "account-b", Device: "device-b1", Gen: 1}
	if loader.chat != "account-a:account-b" || loader.limit != 10 {
		t.Fatalf("❌ Load(%q, limit=%d), want chat and limit", loader.chat, loader.limit)
	}
	if loader.seen[origin] != 5 || !loader.have.Has(origin, 7) {
		t.Fatalf("❌ seen/have = %v/%v", loader.seen, loader.have)
	}
}

func TestResponseTrimsPageToFrameSize(t *testing.T) {
	t.Parallel()

	event := func(size int) *protocol.GhostMessagesLog {
		return &protocol.GhostMessagesLog{
			ChatId:   "account-a:account-b",
			DeviceId: "device-b1",
			Payload:  bytes.Repeat([]byte{1}, size),
			Sign:     []byte("sign"),
		}
	}
	first, second, third := event(3<<20), event(3<<20), event(3<<20)
	loader := &fakeLoader{events: []*protocol.GhostMessagesLog{first, second, third}}
	devices := &fakeDevices{entries: map[types.PeerID]identity.Entry{
		"device-b1": {AccountID: "account-b", DeviceID: "device-b1"},
	}}
	service := newTestService(t, loader.Load, devices, &fakeCerts{}, "account-a")

	response, err := service.Response(context.Background(), "device-b1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b",
		Limit:  50,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(response.GetEvents()) != 2 || response.GetEvents()[0] != first || response.GetEvents()[1] != second {
		t.Fatalf("❌ events = %d, want the first two events", len(response.GetEvents()))
	}
	if size := proto.Size(response); size > protocol.MaxMessageSize {
		t.Fatalf("❌ response size = %d, want <= %d", size, protocol.MaxMessageSize)
	}
}

func TestResponseRejectsOversizedEvent(t *testing.T) {
	t.Parallel()

	event := &protocol.GhostMessagesLog{
		ChatId:   "account-a:account-b",
		DeviceId: "device-b1",
		Payload:  bytes.Repeat([]byte{1}, protocol.MaxMessageSize),
		Sign:     []byte("sign"),
	}
	loader := &fakeLoader{events: []*protocol.GhostMessagesLog{event}}
	devices := &fakeDevices{entries: map[types.PeerID]identity.Entry{
		"device-b1": {AccountID: "account-b", DeviceID: "device-b1"},
	}}
	service := newTestService(t, loader.Load, devices, &fakeCerts{}, "account-a")

	if _, err := service.Response(context.Background(), "device-b1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b",
		Limit:  50,
	}); err == nil {
		t.Fatal("❌ oversized event was accepted")
	}
}

func TestResponseRejectsUnauthorizedPeer(t *testing.T) {
	t.Parallel()

	loader := &fakeLoader{}
	devices := &fakeDevices{entries: map[types.PeerID]identity.Entry{
		"device-c1": {AccountID: "account-c", DeviceID: "device-c1"},
	}}
	service := newTestService(t, loader.Load, devices, &fakeCerts{}, "account-a")

	_, err := service.Response(context.Background(), "device-c1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b",
		Limit:  10,
	})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("❌ error = %v, want ErrUnauthorized", err)
	}
	if loader.chat != "" {
		t.Fatal("❌ unauthorized request reached the loader")
	}
}

func TestResponseRejectsInvalidCursor(t *testing.T) {
	t.Parallel()

	loader := &fakeLoader{}
	devices := &fakeDevices{entries: map[types.PeerID]identity.Entry{
		"device-b1": {AccountID: "account-b", DeviceID: "device-b1"},
	}}
	service := newTestService(t, loader.Load, devices, &fakeCerts{}, "account-a")

	_, err := service.Response(context.Background(), "device-b1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b",
		Seen:   []*protocol.OriginCursor{{AccountId: "account-b"}},
	})
	if err == nil {
		t.Fatal("❌ invalid cursor was accepted")
	}
	if loader.chat != "" {
		t.Fatal("❌ invalid request reached the loader")
	}
}

func TestResponseRequestsMissingCertificate(t *testing.T) {
	t.Parallel()

	loader := &fakeLoader{events: []*protocol.GhostMessagesLog{{ChatId: "account-a:account-b"}}}
	devices := &fakeDevices{}
	certs := &fakeCerts{entry: identity.Entry{AccountID: "account-b", DeviceID: "device-b1"}}
	service := newTestService(t, loader.Load, devices, certs, "account-a")

	if _, err := service.Response(context.Background(), "device-b1", &protocol.SyncMessagesRequest{
		ChatId: "account-a:account-b", Limit: 10,
	}); err != nil {
		t.Fatal("❌", err)
	}
	if certs.peer != "device-b1" || certs.account != "account-b" {
		t.Fatalf("❌ requested cert for %q/%q, want device-b1/account-b", certs.peer, certs.account)
	}
}

func TestNewRejectsNilDependencies(t *testing.T) {
	t.Parallel()

	loader := &fakeLoader{}
	if _, err := New(nil, &fakeDevices{}, &fakeCerts{}, "account-a"); err == nil {
		t.Fatal("❌ New(nil loader) succeeded")
	}
	if _, err := New(loader.Load, nil, &fakeCerts{}, "account-a"); err == nil {
		t.Fatal("❌ New(nil devices) succeeded")
	}
	if _, err := New(loader.Load, &fakeDevices{}, &fakeCerts{}, ""); err == nil {
		t.Fatal("❌ New(empty account) succeeded")
	}
}
