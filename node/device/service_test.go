package device_test

import (
	"context"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestServiceRequestReturnsCertificate(t *testing.T) {
	account := newTestKey(t)
	remoteDevice := newTestKey(t)
	localDevice := newTestKey(t)
	remoteCert := issueTestCert(t, account, remoteDevice.GetPublic())
	localCert := issueTestCert(t, account, localDevice.GetPublic())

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
	accountID, err := identity.AccountID(account.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := localService.Request(ctx, types.PeerID(remote.ID().String()), accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if got.GetBody().GetDeviceName() != remoteCert.GetBody().GetDeviceName() {
		t.Fatalf("❌ device cert = %+v, want %+v", got, remoteCert)
	}
}
