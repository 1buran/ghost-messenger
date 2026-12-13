package contacts

import (
	"bytes"
	"crypto/rand"
	"slices"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

type fakeRepo struct {
	aliasByID   map[types.GhostID]string
	aliasByPeer map[types.PeerID]string
	ghostByPeer map[types.PeerID]types.GhostID
	nodeByID    map[types.GhostID]types.PeerID
	saved       map[types.GhostID]bool
	bot         map[types.GhostID]bool
	accountPubs map[types.GhostID][]byte
	spec        map[types.GhostID][]byte
	peers       []struct {
		id    types.GhostID
		alias string
		bot   bool
	}

	deletedPeer     types.GhostID
	deletedMessages types.GhostID
	savedAlias      types.GhostID
	aliasVal        string
	botMarked       types.GhostID
	savedPeer       types.PeerID
	savedBot        bool
	savedRoom       string
	deletedRoom     string
	deletedSpec     types.GhostID
	updatedSpec     types.GhostID
	specData        []byte
	tags            map[types.GhostID][]string
	savedTag        types.GhostID
	savedTagVal     string
	deletedTag      types.GhostID
	deletedTagVal   string
}

func (f *fakeRepo) Alias(id types.GhostID) string { return f.aliasByID[id] }
func (f *fakeRepo) AliasPeer(id types.PeerID) string {
	return f.aliasByPeer[id]
}
func (f *fakeRepo) DeleteMessages(id types.GhostID) error {
	f.deletedMessages = id
	return nil
}
func (f *fakeRepo) RmbotPending(types.GhostID) bool { return false }
func (f *fakeRepo) DeletePeer(id types.GhostID) error {
	f.deletedPeer = id
	delete(f.saved, id)
	delete(f.nodeByID, id)
	delete(f.bot, id)
	delete(f.tags, id)
	delete(f.accountPubs, id)
	return nil
}
func (f *fakeRepo) MarkPeerAsBot(id types.GhostID) error {
	f.botMarked = id
	return nil
}
func (f *fakeRepo) SaveAlias(id types.GhostID, alias string) error {
	f.savedAlias, f.aliasVal = id, alias
	return nil
}
func (f *fakeRepo) LoadPeers(fn func(id types.GhostID, alias string, bot bool) bool) error {
	for _, p := range f.peers {
		if !fn(p.id, p.alias, p.bot) {
			break
		}
	}
	return nil
}
func (f *fakeRepo) BotFlag(id types.GhostID) bool { return f.bot[id] }
func (f *fakeRepo) SavePeer(id types.PeerID, bot bool) error {
	f.savedPeer, f.savedBot = id, bot
	return nil
}
func (f *fakeRepo) SavePeerAs(id types.GhostID, node types.PeerID, bot bool) error {
	f.savedPeer, f.savedBot = node, bot
	f.saved[id] = true
	f.nodeByID[id] = node
	return nil
}
func (f *fakeRepo) SaveAccountPub(id types.GhostID, pub []byte) error {
	if f.accountPubs == nil {
		f.accountPubs = make(map[types.GhostID][]byte)
	}
	f.accountPubs[id] = bytes.Clone(pub)
	return nil
}
func (f *fakeRepo) AccountPub(id types.GhostID) ([]byte, bool, error) {
	pub, ok := f.accountPubs[id]
	return bytes.Clone(pub), ok, nil
}
func (f *fakeRepo) PeerSaved(id types.GhostID) bool { return f.saved[id] }
func (f *fakeRepo) PeerNode(id types.GhostID) (types.PeerID, error) {
	return f.nodeByID[id], nil
}
func (f *fakeRepo) ContactNodes(id types.GhostID) ([]types.PeerID, error) {
	node := f.nodeByID[id]
	if node == "" {
		return nil, nil
	}
	return []types.PeerID{node}, nil
}
func (f *fakeRepo) GhostID(id types.PeerID) types.GhostID { return f.ghostByPeer[id] }
func (f *fakeRepo) DeviceAccount(types.PeerID) (types.GhostID, bool) {
	return "", false
}
func (f *fakeRepo) SaveRoom(room string) error {
	f.savedRoom = room
	return nil
}
func (f *fakeRepo) DeleteRoom(room string) error {
	f.deletedRoom = room
	return nil
}
func (f *fakeRepo) DeleteSpec(id types.GhostID) error {
	f.deletedSpec = id
	return nil
}
func (f *fakeRepo) LoadSpec(id types.GhostID) ([]byte, error) { return f.spec[id], nil }
func (f *fakeRepo) UpdateSpec(id types.GhostID, bs64 []byte) error {
	f.updatedSpec, f.specData = id, bs64
	return nil
}
func (f *fakeRepo) LoadTags(id types.GhostID) ([]string, error) { return f.tags[id], nil }
func (f *fakeRepo) SaveTag(id types.GhostID, tag string) error {
	f.savedTag, f.savedTagVal = id, tag
	if f.tags == nil {
		f.tags = make(map[types.GhostID][]string)
	}
	if !slices.Contains(f.tags[id], tag) {
		f.tags[id] = append(f.tags[id], tag)
	}
	return nil
}
func (f *fakeRepo) DeleteTag(id types.GhostID, tag string) error {
	f.deletedTag, f.deletedTagVal = id, tag
	f.tags[id] = slices.DeleteFunc(f.tags[id], func(item string) bool { return item == tag })
	return nil
}

func newTestService() (*Service, *fakeRepo) {
	repo := &fakeRepo{
		aliasByID:   map[types.GhostID]string{"ghost-1": "Alice"},
		aliasByPeer: map[types.PeerID]string{"peer-1": "Alice"},
		ghostByPeer: map[types.PeerID]types.GhostID{"peer-1": "ghost-1"},
		nodeByID:    map[types.GhostID]types.PeerID{"ghost-1": "peer-1"},
		saved:       map[types.GhostID]bool{"ghost-1": true},
		bot:         map[types.GhostID]bool{"ghost-1": true},
		spec:        map[types.GhostID][]byte{"ghost-1": []byte("spec")},
	}
	return NewService(repo), repo
}

func TestServiceReadMethods(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()

	if got := svc.PeerID("ghost-1"); got != "peer-1" {
		t.Fatalf("❌ PeerID() = %q, want peer-1", got)
	}
	if !svc.Saved("ghost-1") {
		t.Fatal("❌ Saved(ghost-1) = false, want true")
	}
	if !svc.Bot("ghost-1") {
		t.Fatal("❌ Bot(ghost-1) = false, want true")
	}
	if got := svc.Alias("ghost-1"); got != "Alice" {
		t.Fatalf("❌ Alias() = %q, want Alice", got)
	}
	if got := svc.AliasPeer("peer-1"); got != "Alice" {
		t.Fatalf("❌ AliasPeer() = %q, want Alice", got)
	}
	if got := svc.ID("peer-1"); got != "ghost-1" {
		t.Fatalf("❌ ID() = %q, want ghost-1", got)
	}
	if got := svc.LoadBotSpec("ghost-1"); !slices.Equal(got, []byte("spec")) {
		t.Fatalf("❌ LoadBotSpec() = %q, want spec", got)
	}
	if got := svc.LoadBotSpec("missing"); got != nil {
		t.Fatalf("❌ LoadBotSpec(missing) = %q, want nil", got)
	}
	_ = repo
}

func TestServiceAdd(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	node, err := identity.DevicePeerID(key.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := svc.Add("ghost-2", node, true); err != nil {
		t.Fatal("❌", err)
	}
	if repo.nodeByID["ghost-2"] != node || !repo.saved["ghost-2"] || !repo.savedBot {
		t.Fatalf("❌ Add(ghost-2, %s, true) was not saved", node)
	}
}

func TestServicePeerAddressMatch(t *testing.T) {
	t.Parallel()

	peerID := peer.ID("peer-1")
	repo := &fakeRepo{ghostByPeer: map[types.PeerID]types.GhostID{
		types.PeerID(peerID.String()): "ghost-1",
	}}
	svc := NewService(repo)

	if !svc.PeerAddressMatch(peerID, "ghost-1") {
		t.Fatal("❌ PeerAddressMatch(peer-1, ghost-1) = false, want true")
	}
	if svc.PeerAddressMatch(peerID, "ghost-2") {
		t.Fatal("❌ PeerAddressMatch(peer-1, ghost-2) = true, want false")
	}
}

func TestServiceDelete(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	repo.bot["ghost-9"] = true

	if err := svc.Delete("ghost-9"); err != nil {
		t.Fatal("❌", err)
	}
	if repo.deletedMessages != "ghost-9" || repo.deletedSpec != "ghost-9" || repo.deletedPeer != "ghost-9" {
		t.Fatalf("❌ delete cascade = (messages %q, spec %q, peer %q), want ghost-9 three times",
			repo.deletedMessages, repo.deletedSpec, repo.deletedPeer)
	}
}

func TestServiceDeleteRemovesLocalFiles(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	files := &fakeFiles{}
	svc.SetFileStore(files)

	if err := svc.Delete("ghost-9"); err != nil {
		t.Fatal("❌", err)
	}
	if files.deleted != "ghost-9" {
		t.Fatalf("❌ DeletePeer(%q), want ghost-9", files.deleted)
	}
	if repo.deletedMessages != "ghost-9" {
		t.Fatalf("❌ DeleteMessages(%q), want ghost-9", repo.deletedMessages)
	}
}

func TestServiceDeleteSkipsSpecForRegularContact(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()

	if err := svc.Delete("ghost-9"); err != nil {
		t.Fatal("❌", err)
	}
	if repo.deletedSpec != "" {
		t.Fatalf("❌ DeleteSpec(%q) for a contact without a bot spec", repo.deletedSpec)
	}
	if repo.deletedMessages != "ghost-9" || repo.deletedPeer != "ghost-9" {
		t.Fatalf("❌ delete cascade = (messages %q, peer %q), want ghost-9 twice",
			repo.deletedMessages, repo.deletedPeer)
	}
}

func TestServiceMutations(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()

	svc.SetAlias("ghost-1", "Bob")
	svc.SetBot("ghost-1")
	svc.JoinRoom("ghost-room-test")
	svc.ExitRoom("ghost-room-test")
	svc.UpdateBotSpec("ghost-1", []byte("new-spec"))
	svc.DeleteBotSpec("ghost-1")

	if repo.savedAlias != "ghost-1" || repo.aliasVal != "Bob" {
		t.Fatalf("❌ SaveAlias(%q, %q), want (ghost-1, Bob)", repo.savedAlias, repo.aliasVal)
	}
	if repo.botMarked != "ghost-1" {
		t.Fatalf("❌ MarkPeerAsBot(%q), want ghost-1", repo.botMarked)
	}
	if repo.savedRoom != "ghost-room-test" || repo.deletedRoom != "ghost-room-test" {
		t.Fatalf("❌ room ops = (%q, %q), want (ghost-room-test, ghost-room-test)",
			repo.savedRoom, repo.deletedRoom)
	}
	if repo.updatedSpec != "ghost-1" || string(repo.specData) != "new-spec" {
		t.Fatalf("❌ UpdateSpec(%q, %q), want (ghost-1, new-spec)", repo.updatedSpec, repo.specData)
	}
	if repo.deletedSpec != "ghost-1" {
		t.Fatalf("❌ DeleteSpec(%q), want ghost-1", repo.deletedSpec)
	}
}

func TestServiceAll(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	repo.peers = []struct {
		id    types.GhostID
		alias string
		bot   bool
	}{
		{id: "ghost-1", alias: "Alice", bot: false},
		{id: "ghost-2", alias: "Bob", bot: true},
	}

	var got []Contact
	for contact := range svc.All() {
		got = append(got, contact)
	}

	if len(got) != 2 {
		t.Fatalf("❌ All() returned %d contacts, want 2", len(got))
	}
	if got[0].ID != "ghost-1" || got[0].Alias != "Alice" || got[0].Bot {
		t.Fatalf("❌ first contact = %+v, want (ghost-1, Alice, false)", got[0])
	}
	if got[1].ID != "ghost-2" || got[1].Alias != "Bob" || !got[1].Bot {
		t.Fatalf("❌ second contact = %+v, want (ghost-2, Bob, true)", got[1])
	}
}

func TestServiceTags(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	repo.tags = map[types.GhostID][]string{"ghost-1": {"Gym", "Gram"}}

	tags, err := svc.Tags("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Equal(tags, []string{"Gym", "Gram"}) {
		t.Fatalf("❌ Tags() = %v, want [Gym Gram]", tags)
	}

	if err := svc.AddTag("ghost-1", "Work"); err != nil {
		t.Fatal("❌", err)
	}
	if repo.savedTag != "ghost-1" || repo.savedTagVal != "Work" {
		t.Fatalf("❌ SaveTag(%q, %q), want (ghost-1, Work)", repo.savedTag, repo.savedTagVal)
	}

	if err := svc.DeleteTag("ghost-1", "Gym"); err != nil {
		t.Fatal("❌", err)
	}
	tags, err = svc.Tags("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if slices.Contains(tags, "Gym") {
		t.Fatalf("❌ DeleteTag left Gym in %v", tags)
	}
}

type fakeFiles struct {
	deleted types.GhostID
}

func (f *fakeFiles) DeletePeer(id types.GhostID) error {
	f.deleted = id
	return nil
}

func TestServiceAccountPubFallsBackToNode(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	priv, pub, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	node, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatal("❌", err)
	}
	repo.nodeByID["ghost-1"] = types.PeerID(node.String())

	got, ok, err := svc.AccountPub("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok {
		t.Fatal("❌ AccountPub() = false, want true")
	}
	want, err := crypto.MarshalPublicKey(pub)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("❌ AccountPub() = %x, want %x", got, want)
	}
}

func TestUpdateBotSpecUpdatesContactState(t *testing.T) {
	t.Parallel()

	svc, repo := newTestService()
	spec := []byte("W0NPTU1BTkRTXQovc3RhcnQ6IHN0YXJ0Cg==")
	svc.UpdateBotSpec("ghost-1", spec)
	state, ok, err := repo.LoadContactState("ghost-1")
	if err != nil || !ok {
		t.Fatalf("❌ LoadContactState = (_, %v, %v)", ok, err)
	}
	if !bytes.Equal(state.Record.Spec, spec) {
		t.Fatalf("❌ state spec = %q, want %q", state.Record.Spec, spec)
	}
}
