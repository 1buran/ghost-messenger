package device_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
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
