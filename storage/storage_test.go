package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	libp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"

	"github.com/1buran/ghost-messenger/identity"
	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/sweeper"
	"github.com/1buran/ghost-messenger/types"
)

func newTestStore(t *testing.T) *Storage {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	store, err := InitStore(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal("❌", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestInitStoreAndRoomsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.SaveRoom("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveRoom("ghost-room-two"); err != nil {
		t.Fatal("❌", err)
	}

	rooms, err := store.LoadRooms()
	if err != nil {
		t.Fatal("❌", err)
	}
	slices.Sort(rooms)
	if !slices.Equal(rooms, []string{"ghost-room-one", "ghost-room-two"}) {
		t.Fatalf("❌ LoadRooms = %v, want [ghost-room-one ghost-room-two]", rooms)
	}

	if err := store.DeleteRoom("ghost-room-one"); err != nil {
		t.Fatal("❌", err)
	}
	rooms, err = store.LoadRooms()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Equal(rooms, []string{"ghost-room-two"}) {
		t.Fatalf("❌ LoadRooms after DeleteRoom = %v, want [ghost-room-two]", rooms)
	}
}

func TestReactionsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	msgID := "123e4567-e89b-12d3-a456-426614174001"

	if _, err := store.SaveMessage("peer-1", []byte(msgID), []byte("body"), msg.Received, msg.Incoming); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveReaction(msgID, "peer-1", "heart"); err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveReaction(msgID, "me", "joy"); err != nil {
		t.Fatal("❌", err)
	}

	got, err := store.LoadMessages("peer-1", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 {
		t.Fatalf("❌ loaded %d messages, want 1", len(got))
	}
	if got[0].Reactions["peer-1"] != "heart" || got[0].Reactions["me"] != "joy" {
		t.Fatalf("❌ reactions = %v, want peer-1=heart me=joy", got[0].Reactions)
	}
}

func TestReactionLoadAndDelete(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	msgID := "123e4567-e89b-12d3-a456-426614174001"

	if err := store.SaveReaction(msgID, "me", "heart"); err != nil {
		t.Fatal("❌", err)
	}
	code, ok, err := store.Reaction(msgID, "me")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || code != "heart" {
		t.Fatalf("❌ Reaction = (%q, %v), want (heart, true)", code, ok)
	}

	if err := store.DeleteReaction(msgID, "me"); err != nil {
		t.Fatal("❌", err)
	}
	if code, ok, err := store.Reaction(msgID, "me"); err != nil {
		t.Fatal("❌", err)
	} else if ok || code != "" {
		t.Fatalf("❌ Reaction after DeleteReaction = (%q, %v), want (\"\", false)", code, ok)
	}
}

func TestQuickReactionCodesRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	want := []string{"thumbsup", "heart", "joy", "poop", "hundred", "handshake", "thumbsdown", "heart_on_fire"}

	if err := store.SaveQuickReactionCodes(want); err != nil {
		t.Fatal("❌", err)
	}
	got, ok, err := store.LoadQuickReactionCodes()
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("❌ LoadQuickReactionCodes = (%v, %v), want (%v, true)", got, ok, want)
	}
}

func TestAccountNode(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	nodes := []*protocol.GhostNode{{PeerId: "peer-1", Cert: &protocol.GhostDeviceCert{}}}
	if err := store.SaveNodes(1, nodes); err != nil {
		t.Fatal("❌", err)
	}
	if !store.AccountNode("peer-1") {
		t.Fatal("❌ AccountNode(peer-1) = false, want true")
	}
	if store.AccountNode("peer-2") {
		t.Fatal("❌ AccountNode(peer-2) = true, want false")
	}
}

func TestContactNodes(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	accountKey, _, err := libp2pcrypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	accountID, err := identity.AccountID(accountKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	otherKey, _, err := libp2pcrypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal("❌", err)
	}
	otherAccountID, err := identity.AccountID(otherKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}

	device := func(account libp2pcrypto.PrivKey, name string) (types.PeerID, *protocol.GhostDeviceCert) {
		key, _, err := libp2pcrypto.GenerateEd25519Key(rand.Reader)
		if err != nil {
			t.Fatal("❌", err)
		}
		id, err := identity.DevicePeerID(key.GetPublic())
		if err != nil {
			t.Fatal("❌", err)
		}
		cert, err := identity.IssueCert(account, key.GetPublic(), name, false, time.Now())
		if err != nil {
			t.Fatal("❌", err)
		}
		return id, cert
	}

	firstID, firstCert := device(accountKey, "first")
	secondID, secondCert := device(accountKey, "second")
	otherID, otherCert := device(otherKey, "other")
	for id, cert := range map[types.PeerID]*protocol.GhostDeviceCert{
		firstID: firstCert, secondID: secondCert, otherID: otherCert,
	} {
		if err := store.SaveDevice(id, cert); err != nil {
			t.Fatal("❌", err)
		}
	}
	if err := store.SavePeerAs(accountID, firstID, false); err != nil {
		t.Fatal("❌", err)
	}
	accountPub, err := libp2pcrypto.MarshalPublicKey(accountKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	masterID, err := identity.DevicePeerID(accountKey.GetPublic())
	if err != nil {
		t.Fatal("❌", err)
	}
	if err := store.SaveAccountPub(accountID, accountPub); err != nil {
		t.Fatal("❌", err)
	}

	nodes, err := store.ContactNodes(accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(nodes) != 3 ||
		!slices.Contains(nodes, firstID) ||
		!slices.Contains(nodes, secondID) ||
		!slices.Contains(nodes, masterID) {
		t.Fatalf("❌ ContactNodes = %v, want first, second and master", nodes)
	}
	if _, ok := store.cacheContactNodes.Get(accountID); !ok {
		t.Fatal("❌ ContactNodes was not cached")
	}
	if nodes, err := store.ContactNodes(otherAccountID); err != nil || !slices.Equal(nodes, []types.PeerID{otherID}) {
		t.Fatalf("❌ other ContactNodes = (%v, %v), want [%s]", nodes, err, otherID)
	}

	thirdID, thirdCert := device(accountKey, "third")
	if err := store.SaveDevice(thirdID, thirdCert); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok := store.cacheContactNodes.Get(accountID); ok {
		t.Fatal("❌ SaveDevice did not invalidate the contact-node cache")
	}
	nodes, err = store.ContactNodes(accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(nodes) != 4 || nodes[0] != firstID ||
		!slices.Contains(nodes, secondID) || !slices.Contains(nodes, thirdID) ||
		!slices.Contains(nodes, masterID) {
		t.Fatalf("❌ ContactNodes after SaveDevice = %v, want first, second, third and master", nodes)
	}

	// An expired entry is a fallback: the next lookup reloads the DB list.
	store.cacheContactNodes.Set(accountID, contactNodesEntry{
		nodes:   []types.PeerID{"stale"},
		expires: time.Now().Add(-time.Second),
	})
	nodes, err = store.ContactNodes(accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if slices.Contains(nodes, "stale") || len(nodes) != 4 {
		t.Fatalf("❌ ContactNodes after TTL = %v, want the current list", nodes)
	}

	if err := store.SavePeerAs(accountID, secondID, false); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok := store.cacheContactNodes.Get(accountID); ok {
		t.Fatal("❌ SavePeerAs did not invalidate the contact-node cache")
	}
	nodes, err = store.ContactNodes(accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(nodes) == 0 || nodes[0] != secondID || !slices.Contains(nodes, masterID) {
		t.Fatalf("❌ ContactNodes after SavePeerAs = %v, want %s first and master", nodes, secondID)
	}
	if err := store.SaveAccountPub(accountID, accountPub); err != nil {
		t.Fatal("❌", err)
	}
	if _, ok := store.cacheContactNodes.Get(accountID); ok {
		t.Fatal("❌ SaveAccountPub did not invalidate the contact-node cache")
	}
	nodes, err = store.ContactNodes(accountID)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !slices.Contains(nodes, masterID) {
		t.Fatalf("❌ ContactNodes after SaveAccountPub = %v, want master", nodes)
	}
}

func TestPeersRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.SavePeer("peer-1", true); err != nil {
		t.Fatal("❌", err)
	}
	id := store.GhostID("peer-1")

	if !store.PeerSaved(id) {
		t.Fatal("❌ PeerSaved = false, want true")
	}
	if !store.BotFlag(id) || !store.IsPeerBot(id) {
		t.Fatal("❌ BotFlag = false, want true")
	}
	if got := store.Alias(id); got != "ghost-"+string(id) {
		t.Fatalf("❌ Alias = %q, want the internal placeholder", got)
	}
	if got := store.AliasPeer("peer-1"); got != "ghost-"+string(id) {
		t.Fatalf("❌ AliasPeer = %q, want the internal placeholder", got)
	}

	if err := store.SaveAlias(id, "Alice"); err != nil {
		t.Fatal("❌", err)
	}
	if got := store.Alias(id); got != "Alice" {
		t.Fatalf("❌ Alias = %q, want Alice", got)
	}

	node, err := store.PeerNode(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if node != "peer-1" {
		t.Fatalf("❌ PeerNode = %q, want peer-1", node)
	}

	if err := store.DeletePeer(id); err != nil {
		t.Fatal("❌", err)
	}
	if store.PeerSaved(id) {
		t.Fatal("❌ PeerSaved = true after DeletePeer, want false")
	}
}

func TestSpecsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	if err := store.UpdateSpec("ghost-1", []byte("spec")); err != nil {
		t.Fatal("❌", err)
	}

	got, err := store.LoadSpec("ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(got, []byte("spec")) {
		t.Fatalf("❌ LoadSpec = %q, want spec", got)
	}

	if err := store.DeleteSpec("ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := store.LoadSpec("ghost-1"); err == nil {
		t.Fatal("❌ LoadSpec succeeded after DeleteSpec, want error")
	}
}

func TestEventsRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	id, err := store.TrackEvent("news:text:", "topic:", []byte("news"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if id == "" {
		t.Fatal("❌ TrackEvent returned an empty ID")
	}

	var got [][]byte
	err = store.IterEvents([]byte("news:text:"), []byte("topic:"), nil, func(_, data []byte) bool {
		got = append(got, data)
		return true
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(got) != 1 || !bytes.Equal(got[0], []byte("news")) {
		t.Fatalf("❌ IterEvents data = %q, want [news]", got)
	}
}

func TestMessagesRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)

	suffix, err := store.SaveMessage("peer-a", []byte("id-1"), []byte("one"), msg.Pending, msg.Outgoing)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(suffix) == 0 {
		t.Fatal("❌ SaveMessage returned an empty cursor")
	}

	items, err := store.LoadMessages("peer-a", nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(items) != 1 || !bytes.Equal(items[0].Data, []byte("one")) {
		t.Fatalf("❌ LoadMessages = %v, want [one]", items)
	}

	if err := store.UpdateMessageStatus([]byte("id-1"), func(msg.Status) msg.Status {
		return msg.Sent
	}); err != nil {
		t.Fatal("❌", err)
	}

	feed, err := store.FeedMessages(nil, 10)
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(feed) != 1 || feed[0].Status != msg.Sent {
		t.Fatalf("❌ FeedMessages = %+v, want one Sent item", feed)
	}

	body, err := store.RawMessage([]byte("id-1"))
	if err != nil {
		t.Fatal("❌", err)
	}
	if !bytes.Equal(body, []byte("one")) {
		t.Fatalf("❌ RawMessage = %q, want one", body)
	}
}

func TestRmbotRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	id := types.GhostID("ghost-1")

	if err := store.StageRmbot(id); err != nil {
		t.Fatal("❌", err)
	}
	if !store.RmbotPending(id) {
		t.Fatal("❌ RmbotPending = false after StageRmbot")
	}
	state, ok, err := store.RmbotState(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || state != sweeper.StatePending {
		t.Fatalf("❌ RmbotState = (%v, %v), want (pending, true)", state, ok)
	}

	if confirmed, err := store.ConfirmRmbot(id); err != nil || !confirmed {
		t.Fatalf("❌ ConfirmRmbot = (%v, %v), want (true, nil)", confirmed, err)
	}
	state, _, err = store.RmbotState(id)
	if err != nil {
		t.Fatal("❌", err)
	}
	if state != sweeper.StateConfirmed {
		t.Fatalf("❌ RmbotState = %v, want confirmed", state)
	}

	var loaded []types.GhostID
	if err := store.LoadRmbots(func(id types.GhostID, _ sweeper.State) bool {
		loaded = append(loaded, id)
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(loaded) != 1 || loaded[0] != id {
		t.Fatalf("❌ LoadRmbots = %v, want [%s]", loaded, id)
	}

	if err := store.DeleteRmbot(id); err != nil {
		t.Fatal("❌", err)
	}
	if store.RmbotPending(id) {
		t.Fatal("❌ RmbotPending = true after DeleteRmbot")
	}
}

func TestRuntimeRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	key := "sweeper:rmbot:ghost-1:start"

	if err := store.SaveRuntime(key, []byte("123")); err != nil {
		t.Fatal("❌", err)
	}
	value, ok, err := store.LoadRuntime(key)
	if err != nil {
		t.Fatal("❌", err)
	}
	if !ok || !bytes.Equal(value, []byte("123")) {
		t.Fatalf("❌ LoadRuntime = (%q, %v), want (123, true)", value, ok)
	}
	if has, err := store.HasRuntimePrefix("sweeper:rmbot:"); err != nil || !has {
		t.Fatalf("❌ HasRuntimePrefix = (%v, %v), want (true, nil)", has, err)
	}
	if ok, err := store.AcquireRuntime("sweeper:lock", time.Minute); err != nil || !ok {
		t.Fatalf("❌ AcquireRuntime = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := store.AcquireRuntime("sweeper:lock", time.Minute); err != nil || ok {
		t.Fatalf("❌ second AcquireRuntime = (%v, %v), want (false, nil)", ok, err)
	}
	if err := store.DeleteRuntime("sweeper:lock"); err != nil {
		t.Fatal("❌", err)
	}

	var keys [][]byte
	if err := store.ScanRuntime("sweeper:rmbot:", func(key, _ []byte) bool {
		keys = append(keys, append([]byte(nil), key...))
		return true
	}); err != nil {
		t.Fatal("❌", err)
	}
	if len(keys) != 1 || !bytes.Equal(keys[0], []byte(key)) {
		t.Fatalf("❌ ScanRuntime keys = %q, want [%s]", keys, key)
	}

	if err := store.DeleteRuntimePrefix("sweeper:rmbot:ghost-1:"); err != nil {
		t.Fatal("❌", err)
	}
	if has, err := store.HasRuntimePrefix("sweeper:rmbot:"); err != nil || has {
		t.Fatalf("❌ HasRuntimePrefix = (%v, %v), want (false, nil) after DeleteRuntimePrefix", has, err)
	}
}
