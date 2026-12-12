package devicelist

import (
	"iter"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// Store is the device-certificate storage shared by the list model and the
// broadcaster.
type Store interface {
	SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error
	LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error)
	LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error
	DeleteDevice(id types.PeerID) error
	BlockDevice(id types.PeerID) error
	DeviceBlocked(id types.PeerID) (bool, error)
	DeviceListVersion(account types.GhostID) (uint64, error)
	SaveDeviceListVersion(account types.GhostID, version uint64) error
	SaveRuntime(key string, value []byte) error
}

// Contacts enumerates saved contacts and resolves their pinned account keys.
type Contacts interface {
	All() iter.Seq[contacts.Contact]
	Saved(id types.GhostID) bool
	AccountPub(id types.GhostID) ([]byte, bool, error)
}

// Acker acknowledges a verified control message to its transport peer.
type Acker interface {
	SendAck(msgID string, to types.PeerID, peer types.GhostID) error
}

// Revoker queues a signed destroy frame for a revoked device.
type Revoker interface {
	QueueRevoke(target types.PeerID, recipients []types.PeerID) error
}

// Chat stores a control message in the durable outgoing queue.
type Chat interface {
	QueueDeviceList(to types.GhostID, payload []byte) (string, error)
}

// Dispatcher wakes the outbox worker after a control message is stored.
type Dispatcher interface {
	Dispatch(msg core.Msg)
}
