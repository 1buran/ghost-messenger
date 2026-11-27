package peers

import (
	"slices"
	"testing"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/types"
)

func newTestDB(t *testing.T) *badger.DB {
	t.Helper()

	db, err := badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLogger(nil))
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestEncryptPeerID(t *testing.T) {
	t.Parallel()

	id1 := EncryptPeerID("peer-1")
	id2 := EncryptPeerID("peer-1")
	other := EncryptPeerID("peer-2")

	if id1 != id2 {
		t.Fatalf("❌ EncryptPeerID is not deterministic: %q != %q", id1, id2)
	}
	if id1 == other {
		t.Fatalf("❌ EncryptPeerID(peer-1) == EncryptPeerID(peer-2) == %q", id1)
	}
	if len(id1) != 11 {
		t.Fatalf("❌ EncryptPeerID length = %d, want 11", len(id1))
	}
}

func TestRepoKeys(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if got := repo.Key("ghost-1", ":alias"); got != "peer:ghost-1:alias" {
		t.Fatalf("❌ Key = %q, want peer:ghost-1:alias", got)
	}
	if got := repo.KeyBot("ghost-1"); got != "peer:ghost-1:bot" {
		t.Fatalf("❌ KeyBot = %q, want peer:ghost-1:bot", got)
	}
	if got := repo.KeyNode("ghost-1"); got != "peer:ghost-1:node" {
		t.Fatalf("❌ KeyNode = %q, want peer:ghost-1:node", got)
	}
	if got := repo.KeyAlias("ghost-1"); got != "peer:ghost-1:alias" {
		t.Fatalf("❌ KeyAlias = %q, want peer:ghost-1:alias", got)
	}
	if got := repo.KeyAccountPub("ghost-1"); got != "peer:ghost-1:account_pub" {
		t.Fatalf("❌ KeyAccountPub = %q, want peer:ghost-1:account_pub", got)
	}
	if got := repo.KeyTag("ghost-1", "Gym"); got != "peer:ghost-1:tag:Gym" {
		t.Fatalf("❌ KeyTag = %q, want peer:ghost-1:tag:Gym", got)
	}
}

func TestRepoSaveAndRead(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Save("peer-1", true); err != nil {
		t.Fatal("❌", err)
	}

	id := EncryptPeerID("peer-1")
	if !repo.Exists(id) {
		t.Fatal("❌ Exists = false, want true")
	}
	if got := repo.Alias(id); got != "ghost-"+string(id) {
		t.Fatalf("❌ Alias = %q, want the internal placeholder", got)
	}
	if !repo.BotFlag(id) {
		t.Fatal("❌ BotFlag = false, want true")
	}
	node, err := repo.Node(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if node != "peer-1" {
		t.Fatalf("❌ Node = %q, want peer-1", node)
	}
	if got := repo.AliasPeer("peer-1"); got != "ghost-"+string(id) {
		t.Fatalf("❌ AliasPeer = %q, want the internal placeholder", got)
	}
	if got := repo.AliasPeer(""); got != "" {
		t.Fatalf("❌ AliasPeer(empty) = %q, want empty", got)
	}
}

func TestRepoSetAliasAndDelete(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Save("peer-1", true); err != nil {
		t.Fatal("❌", err)
	}
	id := EncryptPeerID("peer-1")

	if err := repo.SetAlias(id, "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if got := repo.Alias(id); got != "Alice" {
		t.Fatalf("❌ Alias = %q, want Alice", got)
	}

	if err := repo.Delete(id); err != nil {
		t.Fatal("❌", err)
	}
	if repo.Exists(id) {
		t.Fatal("❌ Exists = true after Delete, want false")
	}
	if repo.BotFlag(id) {
		t.Fatal("❌ BotFlag = true after Delete, want false")
	}
	if _, err := repo.Node(id); err == nil {
		t.Fatal("❌ Node succeeded after Delete, want an error")
	}
	if got := repo.Alias(id); got != "ghost-"+string(id) {
		t.Fatalf("❌ Alias after Delete = %q, want the internal placeholder", got)
	}
}

func TestRepoDeleteEmptyIDIsNoop(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Delete(""); err != nil {
		t.Fatalf("❌ Delete(empty) error = %v, want nil", err)
	}
}

func TestRepoLoad(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Save("peer-1", true); err != nil {
		t.Fatal("❌", err)
	}
	if err := repo.Save("peer-2", false); err != nil {
		t.Fatal("❌", err)
	}

	id1, id2 := EncryptPeerID("peer-1"), EncryptPeerID("peer-2")
	if err := repo.SetAlias(id2, "Bob"); err != nil {
		t.Fatal("❌", err)
	}

	var got []struct {
		id    types.GhostID
		alias string
		bot   bool
	}
	err := repo.Load(func(id types.GhostID, alias string, bot bool) bool {
		got = append(got, struct {
			id    types.GhostID
			alias string
			bot   bool
		}{id, alias, bot})
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}

	if len(got) != 2 {
		t.Fatalf("❌ Load returned %d peers, want 2", len(got))
	}
	for _, p := range got {
		switch p.id {
		case id1:
			if !p.bot || p.alias != "ghost-"+string(id1) {
				t.Fatalf("❌ peer-1 = %+v, want bot=true and internal alias", p)
			}
		case id2:
			if p.bot || p.alias != "Bob" {
				t.Fatalf("❌ peer-2 = %+v, want bot=false and alias Bob", p)
			}
		default:
			t.Fatalf("❌ unexpected peer ID %q", p.id)
		}
	}
}

func TestRepoTags(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))

	if err := repo.Save("peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	id := EncryptPeerID("peer-1")

	for _, tag := range []string{"Gym", "Alice", "alias"} {
		if err := repo.SaveTag(id, tag); err != nil {
			t.Fatal("❌", err)
		}
	}

	tags, err := repo.LoadTags(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	want := []string{"Alice", "Gym", "alias"} // key order
	if !slices.Equal(tags, want) {
		t.Fatalf("❌ LoadTags = %v, want %v", tags, want)
	}

	// A tag named "alias" ends with the alias suffix but is not a contact.
	peers := 0
	if err := repo.Load(func(types.GhostID, string, bool) bool {
		peers++
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if peers != 1 {
		t.Fatalf("❌ Load returned %d peers, want 1", peers)
	}

	if err := repo.DeleteTag(id, "Gym"); err != nil {
		t.Fatal("❌", err)
	}
	tags, err = repo.LoadTags(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Equal(tags, []string{"Alice", "alias"}) {
		t.Fatalf("❌ LoadTags after DeleteTag = %v, want [Alice alias]", tags)
	}

	if err := repo.Delete(id); err != nil {
		t.Fatal("❌", err)
	}
	tags, err = repo.LoadTags(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(tags) != 0 {
		t.Fatalf("❌ LoadTags after Delete = %v, want none", tags)
	}
}

func TestRepoSaveAs(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	if err := repo.SaveAs("account-1", "peer-1", false); err != nil {
		t.Fatal("❌", err)
	}
	if !repo.Exists("account-1") {
		t.Fatal("❌ Exists(account-1) = false, want true")
	}
	node, err := repo.Node("account-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if node != "peer-1" {
		t.Fatalf("❌ Node = %q, want peer-1", node)
	}
	if err := repo.SaveAs("", "peer-2", false); err == nil {
		t.Fatal("❌ SaveAs with an empty account id succeeded, want error")
	}
	if err := repo.SaveAs("account-2", "", false); err == nil {
		t.Fatal("❌ SaveAs with an empty node succeeded, want error")
	}
}

func TestRepoAccountPub(t *testing.T) {
	t.Parallel()

	repo := New(newTestDB(t))
	if _, ok, err := repo.AccountPub("account-1"); err != nil || ok {
		t.Fatalf("❌ AccountPub() before Save = (%v, %v), want (false, nil)", ok, err)
	}
	want := []byte("account-public-key")
	if err := repo.SaveAccountPub("account-1", want); err != nil {
		t.Fatal("❌", err)
	}
	got, ok, err := repo.AccountPub("account-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("❌ AccountPub() = (%v, %v), want (%v, true)", got, ok, want)
	}

	got[0] = 'X'
	again, ok, err := repo.AccountPub("account-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !slices.Equal(again, want) {
		t.Fatalf("❌ AccountPub() after caller mutation = (%v, %v), want (%v, true)", again, ok, want)
	}

	if err := repo.Delete("account-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok, err := repo.AccountPub("account-1"); err != nil || ok {
		t.Fatalf("❌ AccountPub() after Delete = (%v, %v), want (false, nil)", ok, err)
	}

	if err := repo.SaveAccountPub("", want); err == nil {
		t.Fatal("❌ SaveAccountPub with an empty account id succeeded, want error")
	}
}
