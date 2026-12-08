package migrations

import (
	"github.com/1buran/ghost-messenger/devicelist"
	"github.com/1buran/ghost-messenger/storage"
)

// MigrateAnnounceDeviceList marks the one-time device-list broadcast pass.
func MigrateAnnounceDeviceList(store *storage.Storage) error {
	return store.SaveRuntime(devicelist.AnnouncePendingKey, []byte("1"))
}
