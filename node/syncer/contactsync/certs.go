package contactsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const certsSyncDomain = "ghost/certs-sync/v1\x00"

var certsLogger = logging.New("certsync")

// HandleCerts reads one certificate sync frame and dispatches it.
//
// Certificate sync is an additive, update-only delta exchange between active
// account devices: a requester sends the fingerprints it already has and
// receives only missing certificates. Neither side deletes certificates based
// on this exchange; revocation and removal are handled by the existing signed
// device list and nodes sync mechanics. Blocked devices are still skipped by
// applyCert and promoteWaitingCert, so a stale certificate cannot resurrect
// them.
func (s *Syncer) HandleCerts(stream network.Stream) {
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(contactsSyncTimeout))
	ctx, cancel := context.WithTimeout(context.Background(), contactsSyncTimeout)
	defer cancel()

	remote := types.PeerID(stream.Conn().RemotePeer().String())
	frame, err := protocol.ReadSyncCerts(stream)
	if err != nil {
		certsLogger.Warn("sync certs incoming frame failed", "from", remote, "error", err)
		return
	}

	switch frame.GetType() {
	case protocol.GhostCertsSync_REQUEST:
		s.handleCertsRequest(ctx, remote, frame)
	case protocol.GhostCertsSync_CERTS:
		s.handleCerts(remote, frame)
	default:
		certsLogger.Warn("sync certs incoming frame unsupported", "from", remote, "type", frame.GetType())
	}
}

func (s *Syncer) handleCertsRequest(
	ctx context.Context,
	remote types.PeerID,
	frame *protocol.GhostCertsSync,
) {
	_, remoteEntry, err := s.authorize(remote)
	if err != nil {
		certsLogger.Warn("sync certs incoming request failed", "from", remote, "error", err)
		return
	}
	if err := verifyCertsFrame(frame, remoteEntry.DevicePub); err != nil {
		certsLogger.Warn("sync certs incoming request failed", "from", remote, "error", err)
		return
	}
	states, err := s.roster.States()
	if err != nil {
		certsLogger.Warn("sync certs incoming request failed", "from", remote, "error", err)
		return
	}
	known := make(map[string]struct{}, len(frame.GetKnownCerts()))
	for _, fingerprint := range frame.GetKnownCerts() {
		known[string(fingerprint)] = struct{}{}
	}
	certs := make([]*protocol.GhostDeviceCert, 0)
	for _, cert := range s.contactDeviceCerts(states) {
		fingerprint, err := identity.CertFingerprint(cert)
		if err != nil {
			continue
		}
		if _, ok := known[string(fingerprint)]; ok {
			continue
		}
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return
	}
	if err := s.sendCerts(ctx, remote, certs); err != nil {
		certsLogger.Warn("sync certs outgoing response failed", "to", remote, "error", err)
		return
	}
	certsLogger.Success("sync certs outgoing response", "to", remote, "sent", len(certs))
}

func (s *Syncer) handleCerts(remote types.PeerID, frame *protocol.GhostCertsSync) {
	_, remoteEntry, err := s.authorize(remote)
	if err != nil {
		certsLogger.Warn("sync certs incoming response failed", "from", remote, "error", err)
		return
	}
	if err := verifyCertsFrame(frame, remoteEntry.DevicePub); err != nil {
		certsLogger.Warn("sync certs incoming response failed", "from", remote, "error", err)
		return
	}
	states, err := s.roster.States()
	if err != nil {
		certsLogger.Warn("sync certs incoming response failed", "from", remote, "error", err)
		return
	}
	received := len(frame.GetCerts())
	saved := 0
	for _, cert := range frame.GetCerts() {
		changed, err := s.applyCert(states, cert)
		if err != nil {
			certsLogger.Warn("sync certs incoming response failed", "from", remote, "error", err)
			continue
		}
		if changed {
			saved++
		}
	}
	if received > 0 {
		certsLogger.Success("sync certs incoming response",
			"from", remote, "received", received, "applied", saved)
	}
	if saved > 0 {
		s.certsStored()
	}
}

func (s *Syncer) applyCert(
	states []contacts.State,
	cert *protocol.GhostDeviceCert,
) (bool, error) {
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return false, fmt.Errorf("invalid device cert: %w", err)
	}
	blocked, err := s.devices.Blocked(entry.DeviceID)
	if err != nil {
		return false, fmt.Errorf("failed to check device block: %w", err)
	}
	if blocked {
		certsLogger.Debug("sync certs certificate skipped",
			"account", entry.AccountID, "device", entry.DeviceID, "reason", "blocked")
		return false, nil
	}
	record, ok := activeContact(states, entry.AccountID)
	if !ok {
		if err := s.devices.SaveWaitingCert(entry.AccountID, entry.DeviceID, cert); err != nil {
			return false, fmt.Errorf("failed to save waiting device cert: %w", err)
		}
		certsLogger.Warn("sync certs waiting for contact",
			"account", entry.AccountID, "device", entry.DeviceID)
		return false, nil
	}
	accountPub, err := crypto.MarshalPublicKey(entry.AccountPub)
	if err != nil {
		return false, fmt.Errorf("failed to marshal contact account key: %w", err)
	}
	if !bytes.Equal(accountPub, record.AccountPub) {
		certsLogger.Warn("sync certs certificate rejected",
			"account", entry.AccountID, "device", entry.DeviceID,
			"reason", "account key mismatch")
		return false, nil
	}
	if err := s.devices.Save(entry.DeviceID, cert); err != nil {
		return false, fmt.Errorf("failed to save device cert: %w", err)
	}
	certsLogger.Debug("sync certs certificate applied", "account", entry.AccountID, "device", entry.DeviceID)
	return true, nil
}

func (s *Syncer) promoteWaitingCerts() {
	type waitingCert struct {
		account types.GhostID
		device  types.PeerID
		cert    *protocol.GhostDeviceCert
	}
	var waiting []waitingCert
	if err := s.devices.ListWaitingCerts(
		func(account types.GhostID, device types.PeerID, cert *protocol.GhostDeviceCert) bool {
			waiting = append(waiting, waitingCert{account: account, device: device, cert: cert})
			return true
		},
	); err != nil {
		certsLogger.Warn("sync certs waiting failed", "error", err)
		return
	}
	if len(waiting) == 0 {
		return
	}
	states, err := s.roster.States()
	if err != nil {
		certsLogger.Warn("sync certs waiting failed", "error", err)
		return
	}
	saved := 0
	for _, item := range waiting {
		changed, remove := s.promoteWaitingCert(states, item.account, item.device, item.cert)
		if remove {
			if err := s.devices.DeleteWaitingCert(item.account, item.device); err != nil {
				certsLogger.Warn("sync certs promote failed",
					"account", item.account, "device", item.device, "error", err)
			}
		}
		if changed {
			saved++
		}
	}
	if saved > 0 {
		s.certsStored()
	}
}

func (s *Syncer) promoteWaitingCert(
	states []contacts.State,
	account types.GhostID,
	device types.PeerID,
	cert *protocol.GhostDeviceCert,
) (saved bool, remove bool) {
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		certsLogger.Warn("sync certs promote failed",
			"account", account, "device", device, "error", err)
		return false, true
	}
	if entry.AccountID != account || entry.DeviceID != device {
		certsLogger.Warn("sync certs waiting rejected",
			"account", account, "device", device)
		return false, true
	}
	blocked, err := s.devices.Blocked(device)
	if err != nil {
		certsLogger.Warn("sync certs promote failed",
			"account", account, "device", device, "error", err)
		return false, false
	}
	if blocked {
		certsLogger.Debug("sync certs waiting skipped",
			"account", account, "device", device, "reason", "blocked")
		return false, true
	}
	record, ok := activeContact(states, account)
	if !ok {
		return false, false
	}
	accountPub, err := crypto.MarshalPublicKey(entry.AccountPub)
	if err != nil {
		certsLogger.Warn("sync certs promote failed",
			"account", account, "device", device, "error", err)
		return false, false
	}
	if !bytes.Equal(accountPub, record.AccountPub) {
		certsLogger.Warn("sync certs waiting rejected",
			"account", account, "device", device, "reason", "account key mismatch")
		return false, true
	}
	if err := s.devices.Save(device, cert); err != nil {
		certsLogger.Warn("sync certs promote failed",
			"account", account, "device", device, "error", err)
		return false, false
	}
	certsLogger.Success("sync certs promoted", "account", account, "device", device)
	return true, true
}

func (s *Syncer) certsStored() {
	if s.certsApplied != nil {
		s.certsApplied()
	}
}

func activeContact(states []contacts.State, account types.GhostID) (contacts.Record, bool) {
	for _, state := range states {
		if state.Operation == contacts.OperationUpdate && state.Record.ID == account {
			return state.Record, true
		}
	}
	return contacts.Record{}, false
}

func (s *Syncer) requestCerts(ctx context.Context, peer types.PeerID) error {
	known, err := s.knownCertFingerprints()
	if err != nil {
		return err
	}
	frame := &protocol.GhostCertsSync{
		Type:       protocol.GhostCertsSync_REQUEST,
		KnownCerts: known,
	}
	return s.sendCertsFrame(ctx, peer, frame)
}

func (s *Syncer) knownCertFingerprints() ([][]byte, error) {
	states, err := s.roster.States()
	if err != nil {
		return nil, fmt.Errorf("failed to load contact states: %w", err)
	}
	seen := make(map[string]struct{})
	known := make([][]byte, 0)
	add := func(cert *protocol.GhostDeviceCert) {
		fingerprint, err := identity.CertFingerprint(cert)
		if err != nil {
			return
		}
		if _, ok := seen[string(fingerprint)]; ok {
			return
		}
		seen[string(fingerprint)] = struct{}{}
		known = append(known, fingerprint)
	}
	for _, cert := range s.contactDeviceCerts(states) {
		add(cert)
	}
	if err := s.devices.ListWaitingCerts(
		func(_ types.GhostID, _ types.PeerID, cert *protocol.GhostDeviceCert) bool {
			add(cert)
			return true
		},
	); err != nil {
		return nil, fmt.Errorf("failed to load waiting certificates: %w", err)
	}
	sort.Slice(known, func(i, j int) bool { return bytes.Compare(known[i], known[j]) < 0 })
	return known, nil
}

func (s *Syncer) sendCerts(
	ctx context.Context,
	peer types.PeerID,
	certs []*protocol.GhostDeviceCert,
) error {
	frame := &protocol.GhostCertsSync{
		Type:  protocol.GhostCertsSync_CERTS,
		Certs: certs,
	}
	return s.sendCertsFrame(ctx, peer, frame)
}

func (s *Syncer) sendCertsFrame(
	ctx context.Context,
	peer types.PeerID,
	frame *protocol.GhostCertsSync,
) error {
	signed, err := signCertsFrame(frame, s.deviceKey)
	if err != nil {
		return err
	}
	return s.sendFrame(ctx, peer, protocol.SyncCertsStreamID, func(w io.Writer) (int, error) {
		return protocol.WriteSyncCerts(w, signed)
	})
}

func signCertsFrame(
	frame *protocol.GhostCertsSync,
	key crypto.PrivKey,
) (*protocol.GhostCertsSync, error) {
	if key == nil {
		return nil, errors.New("certs frame signing key is nil")
	}
	body := proto.Clone(frame).(*protocol.GhostCertsSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal certs frame: %w", err)
	}
	sign, err := key.Sign(append([]byte(certsSyncDomain), raw...))
	if err != nil {
		return nil, fmt.Errorf("failed to sign certs frame: %w", err)
	}
	body.Sign = sign
	return body, nil
}

func verifyCertsFrame(frame *protocol.GhostCertsSync, pub crypto.PubKey) error {
	body := proto.Clone(frame).(*protocol.GhostCertsSync)
	body.Sign = nil
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal certs frame: %w", err)
	}
	ok, err := pub.Verify(append([]byte(certsSyncDomain), raw...), frame.GetSign())
	if err != nil || !ok {
		return errors.New("certs frame signature verification failed")
	}
	return nil
}
