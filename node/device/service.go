// Package device owns device certificates, the device control stream and the
// cert-on-demand receive session.
package device

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// deviceRequestTimeout bounds one device control request.
const deviceRequestTimeout = 10 * time.Second

// logger reports device control failures that have no caller to return them to.
var logger = logging.New("device")

// Service serves CERT_REQUIRED requests and asks other devices for their
// certificate. It owns the local certificate, so it can answer a request even
// when the rest of the node is busy.
type Service struct {
	host      host.Host
	cert      *protocol.GhostDeviceCert
	accountID types.GhostID
}

// NewService returns the device identity control service. The local certificate
// must belong to the host and be signed by its account key.
func NewService(h host.Host, cert *protocol.GhostDeviceCert) (*Service, error) {
	if h == nil {
		return nil, errors.New("host is nil")
	}
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return nil, fmt.Errorf("invalid local device cert: %w", err)
	}
	if entry.DeviceID != types.PeerID(h.ID().String()) {
		return nil, errors.New("local device cert does not match the host peer id")
	}
	return &Service{host: h, cert: cert, accountID: entry.AccountID}, nil
}

// Handle serves one device control stream that only needs the local
// certificate. A full node registers Session.HandleControl, which also accepts
// unsolicited certificates.
func (d *Service) Handle(s network.Stream) {
	defer func() { _ = s.Close() }()
	_ = s.SetDeadline(time.Now().Add(protocol.ReadTimeout))

	ctl, err := protocol.ReadDeviceControl(s)
	if err != nil {
		logger.Fail("failed to read device control", "error", err)
		return
	}
	logger.Info("device control received", "peer", s.Conn().RemotePeer(), "type", ctl.GetType().String())

	switch ctl.GetType() {
	case protocol.GhostDeviceControl_CERT_REQUIRED:
		d.handleCertRequired(s, ctl)
	default:
		logger.Warn("unsupported device control", "type", ctl.GetType().String())
	}
}

// handleCertRequired answers a certificate request with the local certificate.
func (d *Service) handleCertRequired(s network.Stream, ctl *protocol.GhostDeviceControl) {
	if ctl.GetAccountId() != string(d.accountID) {
		logger.Warn("device cert requested for another account", "account", ctl.GetAccountId())
		return
	}

	if _, err := protocol.WriteDeviceControl(s, &protocol.GhostDeviceControl{
		Type:      protocol.GhostDeviceControl_DEVICE_CERT,
		AccountId: string(d.accountID),
		Cert:      d.cert,
	}); err != nil {
		logger.Warn("failed to write device cert", "error", err)
		return
	}
	logger.Success("device cert sent", "peer", s.Conn().RemotePeer(), "account", d.accountID)
}

// Request asks the peer for its device certificate for accountID.
func (d *Service) Request(
	ctx context.Context,
	peerID types.PeerID,
	accountID types.GhostID,
) (*protocol.GhostDeviceCert, error) {
	remote, err := peerID.Decode()
	if err != nil {
		return nil, fmt.Errorf("failed to decode device peer id: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, deviceRequestTimeout)
	defer cancel()

	s, err := d.host.NewStream(ctx, remote, protocol.DeviceControlStreamID)
	if err != nil {
		return nil, fmt.Errorf("failed to open device control stream: %w", err)
	}
	defer func() { _ = s.Close() }()
	_ = s.SetDeadline(time.Now().Add(deviceRequestTimeout))

	if _, err := protocol.WriteDeviceControl(s, &protocol.GhostDeviceControl{
		Type:      protocol.GhostDeviceControl_CERT_REQUIRED,
		AccountId: string(accountID),
	}); err != nil {
		return nil, fmt.Errorf("failed to write device control: %w", err)
	}
	logger.Info("device cert requested", "peer", peerID, "account", accountID)

	ctl, err := protocol.ReadDeviceControl(s)
	if err != nil {
		return nil, fmt.Errorf("failed to read device control response: %w", err)
	}
	if ctl.GetType() != protocol.GhostDeviceControl_DEVICE_CERT || ctl.GetCert() == nil {
		return nil, errors.New("unexpected device control response")
	}
	logger.Success("device cert received", "peer", peerID, "account", accountID)
	return ctl.GetCert(), nil
}
