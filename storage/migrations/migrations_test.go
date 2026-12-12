package migrations

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/storage"
	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

func newTestStore(t *testing.T) *storage.Storage {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	store, err := storage.InitStore(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestMigrateRosterAliasesToSubkey(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := dbutil.Save(store.Database(), "peer:oldpeer", []byte("OldAlias")); err != nil {
		t.Fatal("❌", err)
	}

	if err := MigrateRosterAliasesToSubkey(store); err != nil {
		t.Fatal("❌", err)
	}

	got, err := dbutil.Load(store.Database(), "peer:oldpeer:alias")
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(got) != "OldAlias" {
		t.Fatalf("❌ migrated alias = %q, want OldAlias", got)
	}
	if _, err := dbutil.Load(store.Database(), "peer:oldpeer"); err == nil {
		t.Fatal("❌ old alias key still exists after migration")
	}
}

func TestMigrateBotSpecUseInternalIDs(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	peerID := strings.Repeat("1", 52) // not an internal 11-char ID

	if err := dbutil.Save(store.Database(), "spec:"+peerID, []byte("spec")); err != nil {
		t.Fatal("❌", err)
	}

	if err := MigrateBotSpecUseInternalIDs(store); err != nil {
		t.Fatal("❌", err)
	}

	id := store.GhostID(types.PeerID(peerID))
	got, err := dbutil.Load(store.Database(), "spec:"+string(id))
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(got) != "spec" {
		t.Fatalf("❌ migrated spec = %q, want spec", got)
	}
	if _, err := dbutil.Load(store.Database(), "spec:"+peerID); err == nil {
		t.Fatal("❌ old spec key still exists after migration")
	}
}

func TestMigrateRosterUseInternalIDs(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	peerID := strings.Repeat("1", 52)

	if err := dbutil.Save(store.Database(), "peer:"+peerID+":alias", []byte("Alice")); err != nil {
		t.Fatal("❌", err)
	}
	if err := dbutil.Save(store.Database(), "peer:"+peerID+":bot", []byte("1")); err != nil {
		t.Fatal("❌", err)
	}

	if err := MigrateRosterUseInternalIDs(store); err != nil {
		t.Fatal("❌", err)
	}

	id := store.GhostID(types.PeerID(peerID))
	alias, err := dbutil.Load(store.Database(), "peer:"+string(id)+":alias")
	if err != nil {
		t.Fatal("❌", err)
	}
	if string(alias) != "Alice" {
		t.Fatalf("❌ migrated alias = %q, want Alice", alias)
	}
	if _, err := dbutil.Load(store.Database(), "peer:"+string(id)+":node"); err != nil {
		t.Fatal("❌ migrated node key is missing")
	}
	if _, err := dbutil.Load(store.Database(), "peer:"+string(id)+":bot"); err != nil {
		t.Fatal("❌ migrated bot key is missing")
	}
	if _, err := dbutil.Load(store.Database(), "peer:"+peerID+":alias"); err == nil {
		t.Fatal("❌ old alias key still exists after migration")
	}
}

func TestRunMarksMigrationsApplied(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	Run(store)

	for _, id := range []string{
		"migrate_roster_aliases_to_subkey",
		"migrate_roster_use_internal_ids",
		"migrate_bot_spec_use_internal_ids",
		"migrate_announce_device_list",
	} {
		marker := "migrations:" + id + ":applied"
		data, err := dbutil.Load(store.Database(), marker)
		if err != nil {
			t.Fatalf("❌ marker %q was not saved: %v", marker, err)
		}
		if string(data) != "1" {
			t.Fatalf("❌ marker %q = %q, want 1", marker, data)
		}
	}

	// Running again must skip the already-applied migrations without errors.
	Run(store)
}

func TestMigrateApplyMsglogAcks(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	id := "e082b123-b323-4ec2-b758-52d7c9e317ad"
	if _, err := store.SaveMessage("peer-a", []byte(id), []byte("message"), messages.WaitForAck, messages.Outgoing); err != nil {
		t.Fatal("❌", err)
	}

	ack := protocol.NewTextMessage("peer-a", protocol.GhostMessage_ACK, id)
	ackData, err := proto.Marshal(ack)
	if err != nil {
		t.Fatal("❌", err)
	}
	eventData, err := proto.Marshal(&protocol.GhostMessagesLog{
		ChatId:   "peer-a:peer-b",
		DeviceId: "device-a",
		Payload:  ackData,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := dbutil.Save(store.Database(), "msg:log:test-event", eventData); err != nil {
		t.Fatal("❌", err)
	}

	if err := MigrateApplyMsglogAcks(store); err != nil {
		t.Fatal("❌", err)
	}
	message, err := store.Message([]byte(id))
	if err != nil {
		t.Fatal("❌", err)
	}
	if message.Status != messages.Delivered {
		t.Fatalf("❌ status = %v, want Delivered", message.Status)
	}
}

func TestMigrateDeviceCertKeys(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	keys := map[string][]byte{
		"device:peer-1":         []byte("old-cert"),
		"device:certs:peer-2":   []byte("new-cert"),
		"device:blocked:peer-3": []byte("1"),
	}
	for key, value := range keys {
		if err := dbutil.Save(store.Database(), key, value); err != nil {
			t.Fatalf("❌ save %s: %v", key, err)
		}
	}

	if err := MigrateDeviceCertKeys(store); err != nil {
		t.Fatalf("❌ migration: %v", err)
	}

	for key, want := range map[string]string{
		"device:certs:peer-1":   "old-cert",
		"device:certs:peer-2":   "new-cert",
		"device:blocked:peer-3": "1",
	} {
		got, err := dbutil.Load(store.Database(), key)
		if err != nil {
			t.Fatalf("❌ load %s: %v", key, err)
		}
		if string(got) != want {
			t.Fatalf("❌ %s = %q, want %q", key, got, want)
		}
	}
	if _, err := dbutil.Load(store.Database(), "device:peer-1"); err == nil {
		t.Fatal("❌ old certificate key still exists")
	}
}
