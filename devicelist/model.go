package devicelist

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// logger reports rejected device lists and storage failures.
var logger = logging.New("devicelist")

// deviceListRoster resolves the pinned account key of a saved contact.
type deviceListRoster interface {
	Saved(id types.GhostID) bool
	AccountPub(id types.GhostID) ([]byte, bool, error)
}

// deviceListStore persists verified device certificates.
type deviceListStore interface {
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
}

// deviceListAcker acknowledges a verified control message to its transport peer.
type deviceListAcker interface {
	SendAck(msgID string, to types.PeerID, peer types.GhostID) error
}

// Model applies durable account device lists received from contacts.
// It verifies the list against the pinned account key before storing any
// certificate and acknowledges only after the list is applied.
type Model struct {
	roster deviceListRoster
	store  deviceListStore
	ack    deviceListAcker
}

// NewModel returns a model or an error when a dependency is nil.
func NewModel(
	roster deviceListRoster,
	store deviceListStore,
	ack deviceListAcker,
) (*Model, error) {
	switch {
	case roster == nil:
		return nil, errors.New("device list roster is nil")
	case store == nil:
		return nil, errors.New("device list store is nil")
	case ack == nil:
		return nil, errors.New("device list acker is nil")
	}
	return &Model{roster: roster, store: store, ack: ack}, nil
}

// Update implements core.Model.
func (m *Model) Update(msg core.Msg) core.Effect {
	in, ok := msg.(*protocol.Incoming)
	if !ok || in == nil || in.Message == nil || in.Message.GetType() != protocol.GhostMessage_DEVICE_LIST {
		return nil
	}
	return func() core.Msg {
		m.apply(in)
		return nil
	}
}

func (m *Model) apply(in *protocol.Incoming) {
	from := in.Message.SenderID()
	if !m.roster.Saved(from) {
		logger.Warn("ignored device list from an unknown peer", "peer", from)
		return
	}

	accountPub, ok, err := m.roster.AccountPub(from)
	if err != nil {
		logger.Warn("failed to load the contact account key", "peer", from, "error", err)
		return
	}
	if !ok {
		logger.Warn("contact account key is not pinned", "peer", from)
		return
	}
	pub, err := crypto.UnmarshalPublicKey(accountPub)
	if err != nil {
		logger.Warn("failed to decode the contact account key", "peer", from, "error", err)
		return
	}
	accountID, err := identity.AccountID(pub)
	if err != nil {
		logger.Warn("failed to derive the contact account id", "error", err)
		return
	}
	if accountID != from {
		logger.Warn("device list account does not match the sender", "peer", from, "account", accountID)
		return
	}

	list := new(protocol.GhostDeviceList)
	if err := proto.Unmarshal(in.Message.GetBlob(), list); err != nil {
		logger.Warn("failed to decode the device list", "peer", from, "error", err)
		return
	}
	entries, err := VerifyDeviceList(list, pub)
	if err != nil {
		logger.Warn("failed to verify the device list", "peer", from, "error", err)
		return
	}
	if len(entries) != len(list.GetDevices()) {
		logger.Warn("device list entry count mismatch", "peer", from)
		return
	}

	for i, entry := range entries {
		if err := m.store.SaveDevice(entry.DeviceID, list.GetDevices()[i]); err != nil {
			logger.Warn("failed to store a device certificate", "device", entry.DeviceID, "error", err)
			return
		}
	}

	to := types.PeerID(in.Peer.String())
	if to == "" {
		logger.Warn("device list sender has no transport peer", "peer", from)
		return
	}
	if err := m.ack.SendAck(in.Message.GetId(), to, in.Message.SenderID()); err != nil {
		logger.Warn("failed to acknowledge the device list", "peer", to, "error", err)
		return
	}
	logger.Debug("applied the account device list", "peer", from, "devices", len(entries))
}
