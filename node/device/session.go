package device

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Store is the persistent device certificate storage used by the
// cert-on-demand receive path.
type Store interface {
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	DeleteDevice(id types.PeerID) error
	BlockDevice(id types.PeerID) error
	DeviceBlocked(id types.PeerID) (bool, error)
}

// ErrDeviceRevoked reports a certificate for a device blocked by revoke.
var ErrDeviceRevoked = errors.New("device is revoked")

// Session owns the cert-on-demand receive state: verified device entries,
// pending messages and certificate requests.
type Session struct {
	control    *Service
	store      Store
	repo       *identity.Repo
	roster     *contacts.Service
	dispatcher *core.Dispatcher
	wipe       func()
	revoked    atomic.Bool
	revokeOnce sync.Once
	pending    *pendingMessages
}

// NewSession returns the device session used by the chat stream handler.
func NewSession(
	control *Service,
	store Store,
	repo *identity.Repo,
	roster *contacts.Service,
	dispatcher *core.Dispatcher,
	wipe func(),
) (*Session, error) {
	switch {
	case control == nil:
		return nil, errors.New("device control is nil")
	case store == nil:
		return nil, errors.New("device store is nil")
	case repo == nil:
		return nil, errors.New("device repo is nil")
	case roster == nil:
		return nil, errors.New("roster is nil")
	case dispatcher == nil:
		return nil, errors.New("dispatcher is nil")
	}
	return &Session{
		control:    control,
		store:      store,
		repo:       repo,
		roster:     roster,
		dispatcher: dispatcher,
		wipe:       wipe,
		pending:    newPendingMessages(),
	}, nil
}

// HandleControl serves one device control stream: it answers certificate
// requests and accepts unsolicited certificates that arrive after a failed
// request.
func (s *Session) HandleControl(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(protocol.ReadTimeout))

	ctl, err := protocol.ReadDeviceControl(stream)
	if err != nil {
		logger.Fail("failed to read device control", "error", err)
		return
	}
	logger.Info("device control received",
		"peer", stream.Conn().RemotePeer(), "type", ctl.GetType().String())

	switch ctl.GetType() {
	case protocol.GhostDeviceControl_CERT_REQUIRED:
		s.control.handleCertRequired(stream, ctl)
	case protocol.GhostDeviceControl_DEVICE_CERT:
		s.acceptIncomingCert(stream.Conn().RemotePeer(), ctl)
	case protocol.GhostDeviceControl_REVOKE:
		s.handleRevoke(stream.Conn().RemotePeer(), ctl)
	default:
		logger.Warn("unsupported device control", "type", ctl.GetType().String())
	}
}

func (s *Session) handleRevoke(remote peer.ID, ctl *protocol.GhostDeviceControl) {
	revoke := ctl.GetRevoke()
	if revoke == nil {
		logger.Warn("device revoke frame has no body")
		return
	}
	if revoke.GetAccountId() != string(s.control.accountID) || ctl.GetAccountId() != string(s.control.accountID) {
		logger.Warn("device revoke targets another account", "account", revoke.GetAccountId())
		return
	}
	pub, err := crypto.UnmarshalPublicKey(s.control.cert.GetBody().GetAccountPub())
	if err != nil {
		logger.Warn("failed to decode local account key", "error", err)
		return
	}
	if err := identity.VerifyRevoke(pub, revoke, ctl.GetSign()); err != nil {
		logger.Warn("rejected device revoke", "error", err)
		return
	}
	masterID, err := identity.DevicePeerID(pub)
	if err != nil || types.PeerID(remote.String()) != masterID {
		logger.Warn("device revoke is not from the account owner", "peer", remote)
		return
	}
	if revoke.GetDeviceId() != s.control.host.ID().String() {
		// Other account devices receive the same signed frame so they can
		// remove the revoked certificate and block its automatic re-import.
		if err := s.store.BlockDevice(types.PeerID(revoke.GetDeviceId())); err != nil {
			logger.Warn("failed to block revoked device", "device", revoke.GetDeviceId(), "error", err)
			return
		}
		if err := s.store.DeleteDevice(types.PeerID(revoke.GetDeviceId())); err != nil {
			logger.Warn("failed to delete revoked device", "device", revoke.GetDeviceId(), "error", err)
			return
		}
		logger.Success("revoked account device removed", "device", revoke.GetDeviceId())
		return
	}
	logger.Warn("device revoked by the account owner; destroying local data")
	s.markRevoked()
}

// Revoked reports whether this device was cancelled by the account owner.
func (s *Session) Revoked() bool {
	return s != nil && s.revoked.Load()
}

// markRevoked starts the injected wipe once. A master passes no wipe callback,
// so it never destroys itself even if a REVOKE frame names it.
func (s *Session) markRevoked() {
	if s == nil || s.wipe == nil {
		return
	}
	s.revokeOnce.Do(func() {
		s.revoked.Store(true)
		go s.wipe()
	})
}

func (s *Session) acceptIncomingCert(remote peer.ID, ctl *protocol.GhostDeviceControl) {
	cert := ctl.GetCert()
	if cert == nil {
		logger.Warn("device cert frame has no certificate", "peer", remote)
		return
	}

	accountID := types.GhostID(ctl.GetAccountId())
	if accountID == "" {
		accountID = types.GhostID(cert.GetBody().GetAccountId())
	}
	peerID := types.PeerID(remote.String())

	// An unsolicited certificate may pin an account key. Accept it only for a
	// saved contact or when this device already has a message waiting for it.
	if !s.roster.Saved(accountID) && !s.pending.has(peerID, accountID) {
		logger.Warn("ignored unsolicited device cert", "peer", peerID, "account", accountID)
		return
	}

	entry, err := s.AcceptCert(cert, accountID, peerID)
	if err != nil {
		logger.Fail("failed to accept device cert", "peer", peerID, "account", accountID, "error", err)
		return
	}

	logger.Success("device cert accepted", "peer", peerID, "account", accountID)
	s.Drain(peerID, entry)
}

func (s *Session) verifyCert(
	cert *protocol.GhostDeviceCert,
	accountID types.GhostID,
	expectedDevice types.PeerID,
) (identity.Entry, error) {
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return identity.Entry{}, err
	}
	if entry.AccountID != accountID {
		return identity.Entry{}, identity.ErrAccountMismatch
	}
	if expectedDevice != "" && entry.DeviceID != expectedDevice {
		return identity.Entry{}, identity.ErrTransportMismatch
	}
	s.repo.Save(entry)
	return entry, nil
}

// AcceptCert verifies cert against the account trust anchor, persists it and
// returns its verified entry. expectedDevice is the transport PeerID that
// presented the certificate. An unknown account is pinned on first use (TOFU);
// the MEET handshake still decides whether to save the contact.
func (s *Session) AcceptCert(
	cert *protocol.GhostDeviceCert,
	accountID types.GhostID,
	expectedDevice types.PeerID,
) (identity.Entry, error) {
	entry, err := s.verifyCert(cert, accountID, expectedDevice)
	if err != nil {
		return identity.Entry{}, err
	}
	blocked, err := s.store.DeviceBlocked(entry.DeviceID)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to check device block: %w", err)
	}
	if blocked {
		return identity.Entry{}, ErrDeviceRevoked
	}
	if err := s.checkPinned(entry, accountID); err != nil {
		return identity.Entry{}, err
	}
	if err := s.store.SaveDevice(entry.DeviceID, cert); err != nil {
		logger.Warn("failed to persist device cert", "device", entry.DeviceID, "error", err)
	}
	return entry, nil
}

// Entry returns the verified device entry for a transport PeerID and account.
func (s *Session) Entry(peerID types.PeerID, accountID types.GhostID) (identity.Entry, bool, error) {
	blocked, err := s.store.DeviceBlocked(peerID)
	if err != nil {
		return identity.Entry{}, false, fmt.Errorf("failed to check device block: %w", err)
	}
	if blocked {
		return identity.Entry{}, false, ErrDeviceRevoked
	}
	if entry, ok := s.repo.Get(accountID, peerID); ok {
		if entry.DeviceID != peerID {
			return identity.Entry{}, false, identity.ErrTransportMismatch
		}
		if err := s.checkPinned(entry, accountID); err != nil {
			return identity.Entry{}, false, err
		}
		return entry, true, nil
	}

	cert, ok, err := s.store.LoadDevice(peerID)
	if err != nil {
		return identity.Entry{}, false, err
	}
	if !ok {
		return identity.Entry{}, false, nil
	}
	entry, err := s.verifyCert(cert, accountID, peerID)
	if err != nil {
		return identity.Entry{}, false, err
	}
	if err := s.checkPinned(entry, accountID); err != nil {
		return identity.Entry{}, false, err
	}
	return entry, true, nil
}

// Buffer queues a transport-authenticated, cert-less message and reports
// whether the caller should request a certificate now.
func (s *Session) Buffer(in *protocol.Incoming) bool {
	return s.pending.add(in)
}

// RequestCert requests and verifies the device certificate for peerID and
// persists it. It does not dispatch pending messages; the caller does that with
// Drain once it has authenticated the message at hand. The context bounds the
// control stream request.
func (s *Session) RequestCert(
	ctx context.Context,
	peerID types.PeerID,
	accountID types.GhostID,
) (identity.Entry, error) {
	cert, err := s.control.Request(ctx, peerID, accountID)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to request device cert: %w", err)
	}

	entry, err := s.AcceptCert(cert, accountID, peerID)
	if err != nil {
		s.pending.drop(peerID)
		return identity.Entry{}, fmt.Errorf("failed to verify requested device cert: %w", err)
	}
	return entry, nil
}

// Drain verifies and dispatches the buffered messages of a device after its
// certificate has been accepted.
func (s *Session) Drain(peerID types.PeerID, entry identity.Entry) {
	for _, in := range s.pending.take(peerID) {
		if err := identity.VerifyEntry(in, entry); err != nil {
			logger.Fail("failed to verify pending message", "peer", peerID, "error", err)
			continue
		}
		s.dispatcher.Dispatch(in)
	}
}

// todo: cache the pin-check result in identity.Entry so the hot path avoids
// marshaling and comparing the account public key on every message.
func (s *Session) checkPinned(entry identity.Entry, accountID types.GhostID) error {
	if entry.AccountID != accountID {
		return identity.ErrAccountMismatch
	}

	pinned, ok, err := s.roster.AccountPub(accountID)
	if err != nil {
		return err
	}
	certPub, err := crypto.MarshalPublicKey(entry.AccountPub)
	if err != nil {
		return fmt.Errorf("failed to marshal device account key: %w", err)
	}
	if ok {
		if !bytes.Equal(pinned, certPub) {
			return identity.ErrAccountMismatch
		}
		return nil
	}

	if err := s.roster.PinAccount(accountID, certPub); err != nil {
		return fmt.Errorf("failed to pin account key: %w", err)
	}
	return nil
}
