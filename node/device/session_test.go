package device_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/types"
)

func TestSessionRequestsCertificateAndDrainsPending(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	account := newTestKey(t)
	localAccount := newTestKey(t)
	remoteDevice := newTestKey(t)
	localDevice := newTestKey(t)
	remoteCert := issueTestCert(t, account, remoteDevice.GetPublic())
	localCert := issueTestCert(t, localAccount, localDevice.GetPublic())

	local := newTestHost(t, localDevice)
	remote := newTestHost(t, remoteDevice)
	remoteService, err := device.NewService(remote, remoteCert)
	if err != nil {
		t.Fatal("❌", err)
	}
	remote.SetStreamHandler(protocol.DeviceControlStreamID, remoteService.Handle)
	connectTestHosts(t, local, remote)

	localService, err := device.NewService(local, localCert)
	if err != nil {
		t.Fatal("❌", err)
	}

	store, err := storage.InitStore(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	accountID, err := identity.AccountID(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	remotePeerID := types.PeerID(remote.ID().String())
	roster := contacts.NewService(store)
	if err := roster.Add(accountID, remotePeerID, false); err != nil {
		t.Fatal("❌", err)
	}
	accountPub, err := crypto.MarshalPublicKey(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := roster.PinAccount(accountID, accountPub); err != nil {
		t.Fatal("❌", err)
	}

	dispatcher := core.NewDispatcher()
	received := make(chan core.Msg, 1)
	dispatcher.RegisterConsumer(captureModel{msgs: received})
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	go dispatcher.Run(runCtx)

	session, err := device.NewSession(localService, store, identity.NewRepo(), roster, dispatcher, nil)
	if err != nil {
		t.Fatal("❌", err)
	}

	msg := &protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "123e4567-e89b-12d3-a456-426614174000",
		SenderId:  string(accountID),
		Text:      "hello",
		Timestamp: 1,
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	sign, err := remoteDevice.Sign(payload)
	if err != nil {
		t.Fatal("❌", err)
	}
	in := &protocol.Incoming{
		Message: msg,
		Payload: payload,
		Peer:    remote.ID(),
		Sign:    sign,
	}

	if !session.Buffer(in) {
		t.Fatal("❌ Buffer() = false, want true")
	}
	entry, err := session.RequestCert(ctx, remotePeerID, accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	session.Drain(remotePeerID, entry)

	select {
	case got := <-received:
		if got != in {
			t.Fatalf("❌ dispatched %+v, want the pending message", got)
		}
	case <-ctx.Done():
		t.Fatal("❌ timed out waiting for the pending message")
	}

	cert, ok, err := store.LoadDevice(remotePeerID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || cert.GetBody().GetAccountId() != string(accountID) {
		t.Fatalf("❌ stored device cert = %+v (ok=%v), want account %s", cert, ok, accountID)
	}

	entry, ok, err = session.Entry(remotePeerID, accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || entry.DeviceID != remotePeerID {
		t.Fatalf("❌ session entry = %+v (ok=%v), want device %s", entry, ok, remotePeerID)
	}
}

func TestSessionAcceptsLateDeviceCert(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	account := newTestKey(t)
	localAccount := newTestKey(t)
	remoteDevice := newTestKey(t)
	localDevice := newTestKey(t)
	remoteCert := issueTestCert(t, account, remoteDevice.GetPublic())
	localCert := issueTestCert(t, localAccount, localDevice.GetPublic())

	local := newTestHost(t, localDevice)
	remote := newTestHost(t, remoteDevice)
	connectTestHosts(t, local, remote)

	localService, err := device.NewService(local, localCert)
	if err != nil {
		t.Fatal("❌", err)
	}

	store, err := storage.InitStore(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	accountID, err := identity.AccountID(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	remotePeerID := types.PeerID(remote.ID().String())
	roster := contacts.NewService(store)

	dispatcher := core.NewDispatcher()
	received := make(chan core.Msg, 1)
	dispatcher.RegisterConsumer(captureModel{msgs: received})
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	go dispatcher.Run(runCtx)

	session, err := device.NewSession(localService, store, identity.NewRepo(), roster, dispatcher, nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	local.SetStreamHandler(protocol.DeviceControlStreamID, session.HandleControl)

	msg := &protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "123e4567-e89b-12d3-a456-426614174002",
		SenderId:  string(accountID),
		Text:      "late cert",
		Timestamp: 1,
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	sign, err := remoteDevice.Sign(payload)
	if err != nil {
		t.Fatal("❌", err)
	}
	in := &protocol.Incoming{
		Message: msg,
		Payload: payload,
		Peer:    remote.ID(),
		Sign:    sign,
	}
	if !session.Buffer(in) {
		t.Fatal("❌ Buffer() = false, want true")
	}

	stream, err := remote.NewStream(ctx, local.ID(), protocol.DeviceControlStreamID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := protocol.WriteDeviceControl(stream, &protocol.GhostDeviceControl{
		Type:      protocol.GhostDeviceControl_DEVICE_CERT,
		AccountId: string(accountID),
		Cert:      remoteCert,
	}); err != nil {
		t.Fatal("❌", err)
	}
	_ = stream.Close()

	select {
	case got := <-received:
		if got != in {
			t.Fatalf("❌ dispatched %+v, want the pending message", got)
		}
	case <-ctx.Done():
		t.Fatal("❌ timed out waiting for the late certificate")
	}

	cert, ok, err := store.LoadDevice(remotePeerID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || cert.GetBody().GetAccountId() != string(accountID) {
		t.Fatalf("❌ stored device cert = %+v (ok=%v), want account %s", cert, ok, accountID)
	}

	entry, ok, err := session.Entry(remotePeerID, accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || entry.DeviceID != remotePeerID {
		t.Fatalf("❌ session entry = %+v (ok=%v), want device %s", entry, ok, remotePeerID)
	}
}
