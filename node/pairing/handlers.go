package pairing

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// handler owns pairing frame parsing and state transitions.
type handler struct {
	sessions   *sessions
	sender     *sender
	store      Store
	accountKey crypto.PrivKey
	local      types.PeerID
	notifier   Notifier
	announcer  DeviceAnnouncer
	syncer     ContactsSyncer
}

func newHandler(
	sessions *sessions,
	sender *sender,
	store Store,
	accountKey crypto.PrivKey,
	local types.PeerID,
	notifier Notifier,
	announcer DeviceAnnouncer,
	syncer ContactsSyncer,
) *handler {
	return &handler{
		sessions:   sessions,
		sender:     sender,
		store:      store,
		accountKey: accountKey,
		local:      local,
		notifier:   notifier,
		announcer:  announcer,
		syncer:     syncer,
	}
}

func (h *handler) notifySucceeded(peer types.PeerID) {
	if h.notifier != nil {
		h.notifier.PairingSucceeded(peer)
	}
}

func (h *handler) notifyFailed(peer types.PeerID) {
	if h.notifier != nil {
		h.notifier.PairingFailed(peer)
	}
}

func (h *handler) notifyDevices() {
	if h.notifier != nil {
		h.notifier.Devices()
	}
}

func (h *handler) announceDevices() {
	if h.announcer == nil {
		return
	}
	if err := h.announcer.Broadcast(); err != nil {
		logger.Warn("failed to broadcast the account device list", "error", err)
	}
}

// pullContacts asks the account master for the roster before the device
// completes pairing. The snapshot arrives later on a separate inbound stream.
func (h *handler) pullContacts(remote types.PeerID) {
	if h.syncer == nil {
		return
	}
	if err := h.syncer.PullContacts(remote); err != nil {
		logger.Warn("failed to request contacts after pairing", "device", remote, "error", err)
	}
}

func (h *handler) notifyContactsStatus() {
	if h.syncer != nil {
		h.syncer.NotifyStatus()
	}
}

// Handle serves one short inbound pairing stream. It reads exactly one frame
// and dispatches it to a narrow handler; handlers never read from the stream.
func (h *handler) Handle(stream network.Stream) {
	_ = stream.SetDeadline(time.Now().Add(pairingStageTimeout))
	remote := types.PeerID(stream.Conn().RemotePeer().String())

	frame, err := protocol.ReadPairDevices(stream)
	_ = stream.Close()
	if err != nil {
		logger.Warn("failed to read pairing frame", "error", err)
		return
	}
	if err := h.handleFrame(remote, frame); err != nil {
		logger.Warn("pairing failed", "peer", remote, "error", err)
	}
}

func (h *handler) handleFrame(remote types.PeerID, frame *protocol.GhostPairDevices) error {
	session, key, err := h.sessions.get(frame.GetSecret())
	if err != nil {
		return err
	}
	next, err := h.allow(session, remote, frame.GetType())
	if err != nil {
		return err
	}

	switch frame.GetType() {
	case protocol.GhostPairDevices_PAIR_HELLO:
		return h.handleHello(remote, key, session, next, frame)
	case protocol.GhostPairDevices_PAIR_ACK:
		return h.handleAck(remote, key, session, next, frame)
	case protocol.GhostPairDevices_PAIR_ACCEPT:
		return h.handleAccept(remote, key, session, next, frame)
	case protocol.GhostPairDevices_PAIR_COMPLETE:
		return h.handleComplete(remote, key, session, next, frame)
	case protocol.GhostPairDevices_PAIR_ERROR:
		return h.handleError(remote, key)
	default:
		return ErrBadPairingResponse
	}
}

// allow validates the frame against the session state. The state type owns
// role-specific transition rules.
func (h *handler) allow(
	session pairing,
	remote types.PeerID,
	typ protocol.GhostPairDevices_Type,
) (state, error) {
	if session.peer != "" && session.peer != remote {
		return nil, ErrBadPairingResponse
	}
	if typ == protocol.GhostPairDevices_PAIR_ERROR {
		if session.peer == "" {
			return nil, ErrBadPairingResponse
		}
		return nil, nil
	}
	return session.state.allowTransition(typ)
}

func (h *handler) handleHello(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	frame *protocol.GhostPairDevices,
) error {
	accountID, accountPub, err := helloAccount(frame)
	if err != nil {
		h.sender.reject(remote, frame.GetSecret())
		h.notifyFailed(remote)
		return err
	}

	if err := h.sessions.transition(key, from, next, func(session *pairing) {
		session.peer = remote
		session.accountID = accountID
		session.accountPub = accountPub
	}); err != nil {
		return err
	}

	if err := h.sender.ack(remote, frame.GetSecret()); err != nil {
		h.notifyFailed(remote)
		return err
	}
	return nil
}

func (h *handler) handleAck(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	frame *protocol.GhostPairDevices,
) error {
	switch from.state {
	case waitHelloAck:
		return h.handleHelloAck(remote, key, from, next, frame)
	case waitCompleteAck, deviceDone:
		return h.handleCompleteAck(remote, key, from, next)
	default:
		return ErrBadPairingResponse
	}
}

func (h *handler) handleHelloAck(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	frame *protocol.GhostPairDevices,
) error {
	cert, err := h.issueCert(remote, from.name, from.desktop)
	if err != nil {
		h.notifyFailed(remote)
		return err
	}
	if err := h.sessions.transition(key, from, next, nil); err != nil {
		return err
	}
	// Refresh the account nodes before the joiner can request its snapshot, so the
	// new certificate is already an active node when the request is authorized.
	if refresher, ok := h.syncer.(interface{ RefreshNodes() error }); ok && h.accountKey != nil {
		if err := refresher.RefreshNodes(); err != nil {
			logger.Warn("failed to refresh account nodes", "error", err)
		}
	}
	if err := h.sender.accept(remote, frame.GetSecret(), cert); err != nil {
		h.notifyFailed(remote)
		return err
	}
	h.notifyDevices()
	h.announceDevices()
	return nil
}

func (h *handler) handleCompleteAck(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
) error {
	if from.state == deviceDone {
		return nil
	}
	if err := h.sessions.transition(key, from, next, nil); err != nil {
		return err
	}
	logger.Success("paired with account", "account", from.accountID)
	h.notifySucceeded(remote)
	h.notifyContactsStatus()
	return nil
}

func (h *handler) handleAccept(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	frame *protocol.GhostPairDevices,
) error {
	own, err := h.verifyCertificate(from, frame)
	if err != nil {
		h.sender.reject(remote, frame.GetSecret())
		h.notifyFailed(remote)
		return err
	}

	if err := h.store.SaveDevice(h.local, own.Cert); err != nil {
		h.sender.reject(remote, frame.GetSecret())
		h.notifyFailed(remote)
		return fmt.Errorf("failed to save pairing certificate: %w", err)
	}

	if err := h.sessions.transition(key, from, next, func(session *pairing) {
		session.cert = own.Cert
	}); err != nil {
		return err
	}
	h.pullContacts(remote)
	if err := h.sender.complete(remote, frame.GetSecret()); err != nil {
		h.notifyFailed(remote)
		return err
	}
	return nil
}

func (h *handler) handleComplete(
	remote types.PeerID,
	key [tokenSecretSize]byte,
	from pairing,
	next state,
	frame *protocol.GhostPairDevices,
) error {
	first := from.state == waitComplete
	if err := h.sessions.transition(key, from, next, nil); err != nil {
		return err
	}
	if first {
		logger.Success("paired with device", "device", remote)
		h.notifySucceeded(remote)
	}
	if err := h.sender.ack(remote, frame.GetSecret()); err != nil {
		return err
	}
	return nil
}

func (h *handler) handleError(remote types.PeerID, key [tokenSecretSize]byte) error {
	if h.sessions.deleteIfPeer(key, remote) {
		logger.Warn("pairing rejected by peer", "peer", remote)
		h.notifyFailed(remote)
	}
	return nil
}

func (h *handler) issueCert(
	remote types.PeerID,
	name string,
	desktop bool,
) (*protocol.GhostDeviceCert, error) {
	peerID, err := remote.Decode()
	if err != nil {
		return nil, fmt.Errorf("failed to decode joining peer id: %w", err)
	}
	devicePub, err := peerID.ExtractPublicKey()
	if err != nil {
		return nil, fmt.Errorf("failed to extract joining device key: %w", err)
	}
	cert, err := identity.IssueCert(h.accountKey, devicePub, name, desktop, time.Now())
	if err != nil {
		return nil, fmt.Errorf("failed to issue device cert: %w", err)
	}
	if err := h.store.SaveDevice(remote, cert); err != nil {
		return nil, fmt.Errorf("failed to save device cert: %w", err)
	}
	return cert, nil
}

func (h *handler) verifyCertificate(
	session pairing,
	frame *protocol.GhostPairDevices,
) (identity.Entry, error) {
	entry, err := h.verifyAccountCert(session, frame.GetCert())
	if err != nil {
		return identity.Entry{}, err
	}
	if entry.DeviceID != h.local {
		return identity.Entry{}, errors.New("pairing certificate device mismatch")
	}
	return entry, nil
}

func (h *handler) verifyAccountCert(
	session pairing,
	cert *protocol.GhostDeviceCert,
) (identity.Entry, error) {
	entry, err := identity.VerifyCert(cert)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to verify pairing certificate: %w", err)
	}
	if entry.AccountID != session.accountID {
		return identity.Entry{}, fmt.Errorf("pairing certificate account mismatch: %s", entry.AccountID)
	}
	accountPub, err := crypto.MarshalPublicKey(entry.AccountPub)
	if err != nil {
		return identity.Entry{}, fmt.Errorf("failed to marshal certificate account key: %w", err)
	}
	if !bytes.Equal(accountPub, session.accountPub) {
		return identity.Entry{}, errors.New("pairing certificate account key mismatch")
	}
	return entry, nil
}

func helloAccount(frame *protocol.GhostPairDevices) (types.GhostID, []byte, error) {
	accountID := types.GhostID(frame.GetAccountId())
	if accountID == "" || len(frame.GetAccountPub()) == 0 {
		return "", nil, ErrBadPairingHello
	}
	accountPub, err := crypto.UnmarshalPublicKey(frame.GetAccountPub())
	if err != nil {
		return "", nil, ErrBadPairingHello
	}
	derived, err := identity.AccountID(accountPub)
	if err != nil || derived != accountID {
		return "", nil, ErrBadPairingHello
	}
	return accountID, append([]byte(nil), frame.GetAccountPub()...), nil
}
