package migrations

import (
	"fmt"

	"github.com/1buran/ghost-messenger/ghost/storage"
)

type migration struct {
	id string
	fn func(s *storage.Storage) error
}

func Run(store *storage.Storage, logInfo func(string), logError func(string)) {
	all := []migration{
		{id: "migrate_roster_aliases_to_subkey", fn: MigrateRosterAliasesToSubkey},
	}

	for _, m := range all {
		applied := fmt.Sprintf("migrations:%s:applied", m.id)
		if data, err := store.LoadData(applied); err == nil && string(data) == "1" {
			logInfo(fmt.Sprintf("✓ Data migration %s", m.id))
			continue
		}

		logInfo("🚀 [MIGRATION] Running: " + m.id)
		if err := m.fn(store); err != nil {
			logError(fmt.Sprintf("✕ %s, error: %v", m.id, err))
			return
		}

		store.SaveData(applied, []byte("1"))
		logInfo(fmt.Sprintf("✅ [MIGRATION] %s done", m.id))
	}
}
