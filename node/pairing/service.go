// Package pairing issues a device certificate to another device of the same
// account. The joining device shows a one-time link; the account master scans
// it and starts a short, one-frame exchange over inbound pairing streams. The
// account key never leaves the master.
package pairing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

var (
	// ErrNotMaster reports an operation that needs the account private key.
	ErrNotMaster = errors.New("this device does not hold the account key")
	// ErrHasAccount reports a join attempt from a device that already has one.
	ErrHasAccount = errors.New("this device already belongs to an account")
	// ErrNoPending reports a frame without a matching pairing session.
	ErrNoPending = errors.New("pairing session not found")
	// ErrJoinExpired reports an expired join token or pairing session.
	ErrJoinExpired = errors.New("pairing token expired")
	// ErrJoinSecret reports an invalid pairing secret.
	ErrJoinSecret = errors.New("invalid pairing secret")
	// ErrNoAddresses reports a host that has no listen addresses for a token.
	ErrNoAddresses = errors.New("host has no listen addresses")
	// ErrSelfPairing reports an attempt to pair a device with itself.
	ErrSelfPairing = errors.New("cannot pair a device with itself")
	// ErrBadPairingHello reports a malformed pairing hello.
	ErrBadPairingHello = errors.New("invalid pairing hello")
	// ErrBadPairingResponse reports an unexpected frame or transition.
	ErrBadPairingResponse = errors.New("unexpected pairing response")
)

// logger reports pairing failures that have no caller to return them to.
var logger = logging.New("pairing")

// Store persists device certificates.
type Store interface {
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
}

// Notifier reports asynchronous pairing results to the UI.
type Notifier interface {
	PairingSucceeded(peer types.PeerID)
	PairingFailed(peer types.PeerID)
	Devices()
}

// DeviceAnnouncer broadcasts the account device list after the master saves a
// newly paired certificate. A secondary has no account key and passes nil.
type DeviceAnnouncer interface {
	Broadcast() error
}

// ContactsSyncer asks the account master for the contact snapshot. The request
// is sent asynchronously; the snapshot arrives on a separate inbound stream.
// A device that joins an account uses it before completing pairing; the master
// does not call it.
type ContactsSyncer interface {
	PullContacts(peer types.PeerID) error
	NotifyStatus()
}

// Service pairs another device with the local account. A device without the
// account key can still join another account, but it cannot issue certificates.
// One pairing stage is one inbound stream carrying one frame; the service never
// holds a stream open waiting for a reply.
type Service struct {
	host       host.Host
	accountID  types.GhostID
	accountKey crypto.PrivKey
	master     bool
	desktop    bool

	sessions *sessions
	sender   *sender
	handler  *handler
}

// NewService returns the pairing service. accountKey is nil on a device that
// does not hold the account private key. An empty accountID with a nil
// accountKey means the device is still choosing an account to join. announcer
// is set only on the account master; desktop marks the local web or desktop
// client in its join token.
func NewService(
	h host.Host,
	accountID types.GhostID,
	accountKey crypto.PrivKey,
	store Store,
	notifier Notifier,
	announcer DeviceAnnouncer,
	syncer ContactsSyncer,
	desktop bool,
) (*Service, error) {
	switch {
	case h == nil:
		return nil, errors.New("host is nil")
	case store == nil:
		return nil, errors.New("pairing store is nil")
	}

	if accountKey != nil {
		if accountID == "" {
			return nil, errors.New("account id is empty")
		}
		derived, err := identity.AccountID(accountKey.GetPublic())
		if err != nil {
			return nil, err
		}
		if derived != accountID {
			return nil, errors.New("account key does not match the account id")
		}
	}

	sessions := newSessions()
	sender := newSender(h)
	handler := newHandler(
		sessions, sender, store, accountKey, types.PeerID(h.ID().String()), notifier, announcer, syncer,
	)

	return &Service{
		host:       h,
		accountID:  accountID,
		accountKey: accountKey,
		master:     accountKey != nil,
		desktop:    desktop,
		sessions:   sessions,
		sender:     sender,
		handler:    handler,
	}, nil
}

// StartJoin returns a one-time ghost://pair/device link. The previous join
// token and pairing state are replaced.
func (s *Service) StartJoin(name string) (string, error) {
	if s.accountID != "" {
		return "", ErrHasAccount
	}
	addrs := selectTokenAddrs(s.host.Addrs())
	if len(addrs) == 0 {
		return "", ErrNoAddresses
	}

	secret := make([]byte, tokenSecretSize)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("failed to generate pairing secret: %w", err)
	}
	token, err := NewToken(types.PeerID(s.host.ID().String()), name, s.desktop, addrs, secret)
	if err != nil {
		return "", err
	}
	session := &pairing{
		expires: time.Now().Add(pairingTTL),
		state:   waitHello,
	}
	if err := s.sessions.reset(secret, session); err != nil {
		return "", err
	}

	return token.String(), nil
}

// ValidateLink reports whether raw can start a pairing attempt on this device.
func (s *Service) ValidateLink(raw string) error {
	_, err := s.parseToken(raw)
	return err
}

// parseToken checks the local role and decodes the one-time link.
func (s *Service) parseToken(raw string) (Token, error) {
	if !s.master {
		return Token{}, ErrNotMaster
	}
	token, err := ParseToken(raw)
	if err != nil {
		return Token{}, err
	}
	if token.PeerID == types.PeerID(s.host.ID().String()) {
		return Token{}, ErrSelfPairing
	}
	return token, nil
}

// Pair stores a pairing session and sends PAIR_HELLO on one short stream. It
// does not wait for the reply: ACK and COMPLETE arrive later through Handle, so
// a broken stream cannot reset the handshake.
func (s *Service) Pair(ctx context.Context, raw string) error {
	token, err := s.parseToken(raw)
	if err != nil {
		return err
	}
	accountPub, err := crypto.MarshalPublicKey(s.accountKey.GetPublic())
	if err != nil {
		return fmt.Errorf("failed to marshal account key: %w", err)
	}

	session := &pairing{
		peer:      token.PeerID,
		name:      token.Name,
		desktop:   token.Desktop,
		accountID: s.accountID,
		expires:   time.Now().Add(pairingTTL),
		state:     waitHelloAck,
	}
	if err := s.sessions.add(token.Secret, session); err != nil {
		return err
	}
	if err := s.sender.hello(ctx, token.PeerID, token.Addrs, &protocol.GhostPairDevices{
		Type:       protocol.GhostPairDevices_PAIR_HELLO,
		Secret:     token.Secret,
		AccountId:  string(s.accountID),
		AccountPub: accountPub,
	}); err != nil {
		s.sessions.deleteIfState(token.Secret, session, waitHelloAck)
		return err
	}
	return nil
}

// Handle serves one short inbound pairing stream. It reads exactly one frame
// and dispatches it to a narrow handler.
func (s *Service) Handle(stream network.Stream) {
	s.handler.Handle(stream)
}
