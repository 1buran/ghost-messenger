package migrations

import (
	"fmt"
	"log/slog"

	"github.com/1buran/ghost-messenger/ghost/storage"
	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
)

// component identifies the migrations package in structured logs.
const component = "migrations"

// migrationLogger returns a logger scoped to a single migration.
func migrationLogger(name string) *slog.Logger {
	return slog.Default().With("component", component, "migration", name)
}

type migration struct {
	id string
	fn func(s *storage.Storage) error
}

func Run(store *storage.Storage, logInfo func(string), logError func(string)) {
	all := []migration{
		{id: "migrate_roster_aliases_to_subkey", fn: MigrateRosterAliasesToSubkey},
		{id: "migrate_roster_use_internal_ids", fn: MigrateRosterUseInternalIDs},
		{id: "migrate_bot_spec_use_internal_ids", fn: MigrateBotSpecUseInternalIDs},
	}

	for _, m := range all {
		applied := fmt.Sprintf("migrations:%s:applied", m.id)
		// todo: guard against store == nil (InitStore error) and don't ignore
		// the error when saving the applied marker: a failed marker write makes
		// the migration re-run on every start (must be idempotent then).
		if data, err := dbutil.Load(store.Database(), applied); err == nil && string(data) == "1" {
			logInfo("✓ Data migration " + m.id)
			continue
		}

		logInfo("🚀 [MIGRATION] Running: " + m.id)
		if err := m.fn(store); err != nil {
			logError(fmt.Sprintf("✕ %s, error: %v", m.id, err))
			return
		}

		_ = dbutil.Save(store.Database(), applied, []byte("1"))
		logInfo(fmt.Sprintf("✅ [MIGRATION] %s done", m.id))
	}
}
