package migrations

import (
	"fmt"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/storage/dbutil"
)

// migrationLogger returns a logger scoped to a single migration.
func migrationLogger(name string) *logging.Logger {
	return logging.New("migrations").With("migration", name)
}

type migration struct {
	id string
	fn func(s *storage.Storage) error
}

// Run applies every pending migration to store.
func Run(store *storage.Storage) {
	all := []migration{
		{id: "migrate_roster_aliases_to_subkey", fn: MigrateRosterAliasesToSubkey},
		{id: "migrate_roster_use_internal_ids", fn: MigrateRosterUseInternalIDs},
		{id: "migrate_bot_spec_use_internal_ids", fn: MigrateBotSpecUseInternalIDs},
		{id: "migrate_announce_device_list", fn: MigrateAnnounceDeviceList},
		{id: "migrate_apply_msglog_acks", fn: MigrateApplyMsglogAcks},
		{id: "migrate_device_cert_keys", fn: MigrateDeviceCertKeys},
	}

	for _, m := range all {
		log := migrationLogger(m.id)
		applied := fmt.Sprintf("migrations:%s:applied", m.id)
		// todo: guard against store == nil (InitStore error) and don't ignore
		// the error when saving the applied marker: a failed marker write makes
		// the migration re-run on every start (must be idempotent then).
		if data, err := dbutil.Load(store.Database(), applied); err == nil && string(data) == "1" {
			log.Success("already applied")
			continue
		}

		log.WithPrefix("🚀").Info("running")
		if err := m.fn(store); err != nil {
			log.Fail("failed", "error", err)
			return
		}

		_ = dbutil.Save(store.Database(), applied, []byte("1"))
		log.WithPrefix("✅").Info("done")
	}
}
