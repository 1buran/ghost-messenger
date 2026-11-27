package identity

import (
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/cache"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const maxDeviceEntries = 1024

// Entry is a verified device certificate with its derived account and device
// IDs.
type Entry struct {
	AccountID  types.GhostID
	AccountPub crypto.PubKey
	DeviceID   types.PeerID
	DevicePub  crypto.PubKey
	Cert       *protocol.GhostDeviceCert
}

type entryKey struct {
	accountID types.GhostID
	deviceID  types.PeerID
}

// Repo is an in-memory repository of verified device entries. It is safe for
// concurrent use.
type Repo struct {
	entries *cache.Cache[entryKey, Entry]
}

// NewRepo returns an empty device repository.
func NewRepo() *Repo {
	return &Repo{entries: cache.NewCache[entryKey, Entry](maxDeviceEntries)}
}

// Get returns the verified entry for an account and device PeerID. It is the
// lookup used by cert-less messages, where the transport PeerID is the only
// device identity on the wire.
func (r *Repo) Get(accountID types.GhostID, deviceID types.PeerID) (Entry, bool) {
	if accountID == "" || deviceID == "" {
		return Entry{}, false
	}
	return r.entries.Get(entryKey{accountID: accountID, deviceID: deviceID})
}

// Save stores a verified entry, replacing an older entry for the same account
// and device.
func (r *Repo) Save(entry Entry) {
	if entry.AccountID == "" || entry.DeviceID == "" {
		return
	}
	r.entries.Set(entryKey{accountID: entry.AccountID, deviceID: entry.DeviceID}, entry)
}

// Matches reports whether the entry was issued by the expected account.
func (e Entry) Matches(accountID types.GhostID, accountPub crypto.PubKey) bool {
	if e.AccountID != accountID || accountPub == nil {
		return false
	}
	pinned, err := peer.IDFromPublicKey(accountPub)
	if err != nil {
		return false
	}
	cert, err := peer.IDFromPublicKey(e.AccountPub)
	if err != nil {
		return false
	}
	return pinned == cert
}
