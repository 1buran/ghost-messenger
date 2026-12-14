package node

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/types"
)

type captureModel struct {
	msgs chan core.Msg
}

func (m captureModel) Update(msg core.Msg) core.Effect {
	m.msgs <- msg
	return nil
}

func newTestKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	return priv
}

func newTestHost(t *testing.T, priv crypto.PrivKey) host.Host {
	t.Helper()

	h, err := libp2p.New(
		libp2p.Identity(priv),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
	)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func issueTestCert(t *testing.T, account crypto.PrivKey, device crypto.PubKey) *protocol.GhostDeviceCert {
	t.Helper()

	cert, err := identity.IssueCert(account, device, "test device", false, time.Unix(1, 0))
	if err != nil {
		t.Fatal("❌", err)
	}
	return cert
}

func connectTestHosts(t *testing.T, from, to host.Host) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := from.Connect(ctx, peer.AddrInfo{ID: to.ID(), Addrs: to.Addrs()}); err != nil {
		t.Fatal("❌", err)
	}
}

func TestGhostMessageStreamHandlerRequestsCertificate(t *testing.T) {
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
	local.SetStreamHandler(protocol.ChatStreamID,
		GhostMessageStreamHandler(ctx, roster, dispatcher, session, nil))

	msg := &protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "123e4567-e89b-12d3-a456-426614174001",
		SenderId:  string(accountID),
		Text:      "hello over the stream",
		Timestamp: 1,
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}

	stream, err := remote.NewStream(ctx, local.ID(), protocol.ChatStreamID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if _, err := protocol.WritePayload(stream, payload, remoteDevice); err != nil {
		t.Fatal("❌", err)
	}
	_ = stream.Close()

	select {
	case got := <-received:
		in, ok := got.(*protocol.Incoming)
		if !ok || in.Message.GetId() != msg.GetId() {
			t.Fatalf("❌ dispatched %#v, want the streamed message", got)
		}
	case <-ctx.Done():
		t.Fatal("❌ timed out waiting for the streamed message")
	}

	if _, ok, err := store.LoadDevice(remotePeerID); err != nil || !ok {
		t.Fatalf("❌ LoadDevice() = (%v, %v), want a stored cert", ok, err)
	}
}
