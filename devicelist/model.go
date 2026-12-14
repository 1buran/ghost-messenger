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

// Model applies durable account device lists received from contacts.
// It verifies the list against the pinned account key before storing any
// certificate and acknowledges only after the list is applied.
type Model struct {
	contacts Contacts
	store    Store
	ack      Acker
	meet     MeetPending
}

// MeetPending reports whether an outgoing MEET request to the node waits for
// an answer. A peer that accepted the request may send its device list before
// the requester has saved it as a contact.
type MeetPending interface {
	Pending(node types.PeerID) bool
}

// SetMeetPending installs the optional pending-MEET check.
func (m *Model) SetMeetPending(meet MeetPending) { m.meet = meet }

// NewModel returns a model or an error when a dependency is nil.
func NewModel(
	contacts Contacts,
	store Store,
	ack Acker,
) (*Model, error) {
	switch {
	case contacts == nil:
		return nil, errors.New("device list contacts are nil")
	case store == nil:
		return nil, errors.New("device list store is nil")
	case ack == nil:
		return nil, errors.New("device list acker is nil")
	}
	return &Model{contacts: contacts, store: store, ack: ack}, nil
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

func (m *Model) acknowledge(in *protocol.Incoming) {
	to := types.PeerID(in.Peer.String())
	if to == "" {
		logger.Warn("device list sender has no transport peer", "peer", in.Message.SenderID())
		return
	}
	if err := m.ack.SendAck(in.Message.GetId(), to, in.Message.SenderID()); err != nil {
		logger.Warn("failed to acknowledge the device list", "peer", to, "error", err)
	}
}

func (m *Model) apply(in *protocol.Incoming) {
	from := in.Message.SenderID()
	node := types.PeerID(in.Peer.String())
	if !m.contacts.Saved(from) && (m.meet == nil || !m.meet.Pending(node)) {
		logger.Warn("ignored device list from an unknown peer", "peer", from)
		return
	}

	accountPub, ok, err := m.contacts.AccountPub(from)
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

	version, err := m.store.DeviceListVersion(from)
	if err != nil {
		logger.Warn("failed to load device list version", "peer", from, "error", err)
		return
	}
	if list.GetVersion() <= version {
		logger.Debug("ignored an older device list", "peer", from, "version", list.GetVersion())
		m.acknowledge(in)
		return
	}

	allowed := make(map[types.PeerID]struct{}, len(entries))
	for i, entry := range entries {
		blocked, err := m.store.DeviceBlocked(entry.DeviceID)
		if err != nil {
			logger.Warn("failed to load device block", "device", entry.DeviceID, "error", err)
			return
		}
		if blocked {
			// Revocation is permanent for this peer ID; a stale signed list must
			// not resurrect the certificate.
			_ = m.store.DeleteDevice(entry.DeviceID)
			continue
		}
		if err := m.store.SaveDevice(entry.DeviceID, list.GetDevices()[i]); err != nil {
			logger.Warn("failed to store a device certificate", "device", entry.DeviceID, "error", err)
			return
		}
		allowed[entry.DeviceID] = struct{}{}
	}

	// The signed list is authoritative. A certificate absent from it means the
	// device was revoked: remove it locally and block automatic re-import, so a
	// stale certificate cannot resurrect the device through TOFU. Collect the
	// IDs first: deleting inside the LoadDevices read transaction would open a
	// write transaction while the iterator is still holding its read timestamp.
	var revokedIDs []types.PeerID
	err = m.store.LoadDevices(func(id types.PeerID, cert *protocol.GhostDeviceCert) bool {
		body := cert.GetBody()
		if body == nil || body.GetAccountId() != string(from) {
			return true
		}
		if _, ok := allowed[id]; ok {
			return true
		}
		revokedIDs = append(revokedIDs, id)
		return true
	})
	if err != nil {
		logger.Warn("failed to apply revoked devices", "peer", from, "error", err)
		return
	}
	for _, id := range revokedIDs {
		if err := m.store.BlockDevice(id); err != nil {
			logger.Warn("failed to block revoked device", "device", id, "error", err)
			return
		}
		if err := m.store.DeleteDevice(id); err != nil {
			logger.Warn("failed to delete revoked device", "device", id, "error", err)
			return
		}
	}
	if err := m.store.SaveDeviceListVersion(from, list.GetVersion()); err != nil {
		logger.Warn("failed to save device list version", "peer", from, "error", err)
		return
	}
	m.acknowledge(in)
	logger.Success("device list applied", "peer", from, "devices", len(entries), "version", list.GetVersion())
}
