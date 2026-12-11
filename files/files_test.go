package files

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"path/filepath"
	"sync"
	"testing"
	"uuid"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
)

func TestSaveFileTransferAndFind(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	contacts := fakeContacts{types.GhostID(from.String()): true}
	repo, dir := newRepo(t, store, contacts)

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "film.mkv", 18<<30, sum[:], "the film")

	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}
	if ft.ID != in.Message.GetId() {
		t.Fatalf("❌ id = %q, want %q", ft.ID, in.Message.GetId())
	}
	if ft.Peer != types.GhostID(from.String()) {
		t.Fatalf("❌ peer = %q, want %q", ft.Peer, from)
	}
	if ft.Name != "film.mkv" {
		t.Fatalf("❌ name = %q, want film.mkv", ft.Name)
	}
	if ft.Size != 18<<30 {
		t.Fatalf("❌ size = %d, want %d", ft.Size, 18<<30)
	}
	if ft.Caption != "the film" {
		t.Fatalf("❌ caption = %q, want the film", ft.Caption)
	}
	if !bytes.Equal(ft.SHA, sum[:]) {
		t.Fatalf("❌ sha = %x, want %x", ft.SHA, sum)
	}

	found, err := repo.Find(ft.ID)
	if err != nil {
		t.Fatalf("❌ failed to find file transfer: %v", err)
	}
	if found.ID != ft.ID {
		t.Fatalf("❌ found id = %q, want %q", found.ID, ft.ID)
	}
	if found.Peer != from {
		t.Fatalf("❌ found peer = %q, want %q", found.Peer, from)
	}
	if found.PeerKey != from.String() {
		t.Fatalf("❌ found peer key = %q, want %q", found.PeerKey, from)
	}
	if len(found.Peers) != 1 || found.Peers[0] != from {
		t.Fatalf("❌ allowed peers = %v, want [%s]", found.Peers, from)
	}
	if found.Path != filepath.Join(dir, ft.ID) {
		t.Fatalf("❌ found path = %q, want %q", found.Path, filepath.Join(dir, ft.ID))
	}
	if found.Size != ft.Size {
		t.Fatalf("❌ found size = %d, want %d", found.Size, ft.Size)
	}
	if !bytes.Equal(found.SHA, sum[:]) {
		t.Fatalf("❌ found sha = %x, want %x", found.SHA, sum)
	}
}

func TestSaveFileTransferRejectsUnknownContact(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")

	if _, err := repo.SaveFileTransfer(in); err == nil {
		t.Fatal("❌ save succeeded for an unknown contact")
	}
}

func TestSaveFileTransferUsesMessageSender(t *testing.T) {
	from := testPeer(t)
	sender := types.GhostID("sender-1")
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{sender: true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")
	in.Message.SenderId = string(sender)

	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}
	if ft.Peer != sender {
		t.Fatalf("❌ peer = %q, want %q", ft.Peer, sender)
	}
}

func TestSaveFileTransferRejectsPathName(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "../file.bin", 1, sum[:], "")

	if _, err := repo.SaveFileTransfer(in); err == nil {
		t.Fatal("❌ save succeeded for a path name")
	}
}

func TestSaveFileTransferRejectsControlName(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file\nname.bin", 1, sum[:], "")

	if _, err := repo.SaveFileTransfer(in); err == nil {
		t.Fatal("❌ save succeeded for a name with a control character")
	}
}

func TestSaveFileTransferWithoutSHA(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	in := testIncoming(t, from, "file.bin", 1, nil, "")
	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ save without sha failed: %v", err)
	}
	if len(ft.SHA) != 0 {
		t.Fatalf("❌ sha = %x, want empty", ft.SHA)
	}

	found, err := repo.Find(ft.ID)
	if err != nil {
		t.Fatalf("❌ find without sha failed: %v", err)
	}
	if len(found.SHA) != 0 {
		t.Fatalf("❌ found sha = %x, want empty", found.SHA)
	}
}

func TestSaveFileTransferIsIdempotent(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")

	if _, err := repo.SaveFileTransfer(in); err != nil {
		t.Fatalf("❌ first save failed: %v", err)
	}
	if _, err := repo.SaveFileTransfer(in); err != nil {
		t.Fatalf("❌ duplicate save failed: %v", err)
	}
}

func TestFindRejectsOutgoing(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{types.GhostID(from.String()): true})

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")
	if _, err := store.SaveMessage(
		types.GhostID(from.String()),
		[]byte(in.Message.GetId()),
		in.Payload,
		messages.WaitForAck,
		messages.Outgoing,
	); err != nil {
		t.Fatalf("❌ failed to store outgoing message: %v", err)
	}

	if _, err := repo.Find(in.Message.GetId()); err == nil {
		t.Fatal("❌ find succeeded for an outgoing message")
	}
}

func TestFindRejectsRemovedContact(t *testing.T) {
	from := testPeer(t)
	store := newFakeStore()
	contacts := fakeContacts{types.GhostID(from.String()): true}
	repo, _ := newRepo(t, store, contacts)

	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")
	ft, err := repo.SaveFileTransfer(in)
	if err != nil {
		t.Fatalf("❌ failed to save file transfer: %v", err)
	}

	contacts[types.GhostID(from.String())] = false
	if _, err := repo.Find(ft.ID); err == nil {
		t.Fatal("❌ find succeeded for a removed contact")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{})

	if err := repo.Save("transfer:key", 18<<30); err != nil {
		t.Fatalf("❌ failed to save cursor: %v", err)
	}
	off, ok, err := repo.Load("transfer:key")
	if err != nil {
		t.Fatalf("❌ failed to load cursor: %v", err)
	}
	if !ok || off != 18<<30 {
		t.Fatalf("❌ cursor = (%d, %v), want (%d, true)", off, ok, 18<<30)
	}

	if _, ok, err := repo.Load("missing"); err != nil || ok {
		t.Fatalf("❌ missing cursor = (ok %v, err %v), want (false, nil)", ok, err)
	}
	if err := repo.Save("transfer:key", -1); err == nil {
		t.Fatal("❌ negative cursor saved")
	}

	store.mu.Lock()
	store.runtime["broken"] = []byte("short")
	store.mu.Unlock()
	if _, _, err := repo.Load("broken"); err == nil {
		t.Fatal("❌ broken cursor loaded")
	}
}

func TestFailFileStubs(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	repo, _ := newRepo(t, store, fakeContacts{})
	peer := types.GhostID("peer-1")

	fileData := func(id string) []byte {
		t.Helper()

		blob, err := proto.Marshal(&protocol.GhostFileTransfer{
			Name: "song.mp3", Size: 10, Mime: "audio/mpeg",
		})
		if err != nil {
			t.Fatalf("❌ failed to marshal descriptor: %v", err)
		}
		data, err := proto.Marshal(&protocol.GhostMessage{
			Type: protocol.GhostMessage_FILE, Id: id, SenderId: string(peer), Blob: blob,
		})
		if err != nil {
			t.Fatalf("❌ failed to marshal message: %v", err)
		}
		return data
	}
	textData, err := proto.Marshal(&protocol.GhostMessage{
		Type: protocol.GhostMessage_TEXT, Id: "text-1", SenderId: string(peer), Text: "hi",
	})
	if err != nil {
		t.Fatalf("❌ failed to marshal text message: %v", err)
	}

	save := func(id string, data []byte, status messages.Status) {
		t.Helper()
		if _, err := store.SaveMessage(peer, []byte(id), data, status, messages.Outgoing); err != nil {
			t.Fatalf("❌ failed to save %s: %v", id, err)
		}
	}
	save("stub-queued", fileData("stub-queued"), messages.Queued)
	save("stub-delivered", fileData("stub-delivered"), messages.Delivered)
	save("started", fileData("started"), messages.Queued)
	save("text-1", textData, messages.Queued)
	if err := repo.Save(transfer.Key(string(peer), "started", nil), 5); err != nil {
		t.Fatalf("❌ failed to save cursor: %v", err)
	}

	failed, err := repo.FailFileStubs()
	if err != nil {
		t.Fatalf("❌ FailFileStubs: %v", err)
	}
	wantFailed := map[string]bool{"stub-queued": true, "stub-delivered": true}
	if len(failed) != len(wantFailed) {
		t.Fatalf("❌ failed IDs = %v, want %v", failed, wantFailed)
	}
	for _, id := range failed {
		if !wantFailed[id] {
			t.Fatalf("❌ failed IDs = %v, want %v", failed, wantFailed)
		}
	}
	for id, wantStatus := range map[string]messages.Status{
		"stub-queued":    messages.Failed,
		"stub-delivered": messages.Failed,
		"started":        messages.Queued,
		"text-1":         messages.Queued,
	} {
		msg, err := store.Message([]byte(id))
		if err != nil {
			t.Fatalf("❌ failed to load %s: %v", id, err)
		}
		if msg.Status != wantStatus {
			t.Fatalf("❌ %s status = %v, want %v", id, msg.Status, wantStatus)
		}
	}
}

func newRepo(t *testing.T, store Store, contacts Contacts) (*Repo, string) {
	t.Helper()

	dir := t.TempDir()
	repo, err := New(store, contacts, dir)
	if err != nil {
		t.Fatalf("❌ failed to create files repo: %v", err)
	}
	return repo, dir
}

func testPeer(t *testing.T) peer.ID {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("❌ failed to generate key: %v", err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatalf("❌ failed to derive peer id: %v", err)
	}
	return id
}

func testIncoming(t *testing.T, from peer.ID, name string, size uint64, sum []byte, caption string) *protocol.Incoming {
	t.Helper()

	desc := &protocol.GhostFileTransfer{
		Name:   name,
		Size:   size,
		Mime:   "application/octet-stream",
		Sha256: sum,
	}
	blob, err := proto.Marshal(desc)
	if err != nil {
		t.Fatalf("❌ failed to marshal descriptor: %v", err)
	}
	msg := &protocol.GhostMessage{
		Type:     protocol.GhostMessage_FILE,
		Id:       uuid.NewV7().String(),
		SenderId: from.String(),
		Text:     caption,
		Blob:     blob,
	}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("❌ failed to marshal message: %v", err)
	}
	return &protocol.Incoming{Message: msg, Payload: payload, Peer: from}
}

type fakeContacts map[types.GhostID]bool

func (c fakeContacts) Saved(id types.GhostID) bool { return c[id] }

func (c fakeContacts) PeerID(id types.GhostID) types.PeerID {
	if !c[id] {
		return ""
	}
	return types.PeerID(id)
}

func (c fakeContacts) PeerIDs(id types.GhostID) ([]types.PeerID, error) {
	if !c[id] {
		return nil, nil
	}
	return []types.PeerID{types.PeerID(id)}, nil
}

type fakeStore struct {
	mu       sync.Mutex
	messages map[string]messages.Message
	runtime  map[string][]byte
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		messages: make(map[string]messages.Message),
		runtime:  make(map[string][]byte),
	}
}

func (s *fakeStore) SaveMessage(
	peer types.GhostID,
	id, data []byte,
	status messages.Status,
	direction messages.Direction,
) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.messages[string(id)]; ok {
		return nil, messages.ErrDuplicate
	}
	s.messages[string(id)] = messages.Message{
		Peer:      peer,
		Direction: direction,
		Status:    status,
		Data:      append([]byte(nil), data...),
		Cursor:    append([]byte(nil), id...),
	}
	return []byte("cursor"), nil
}

func (s *fakeStore) Message(id []byte) (messages.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	msg, ok := s.messages[string(id)]
	if !ok {
		return messages.Message{}, messages.ErrNotFound
	}
	return msg, nil
}

func (s *fakeStore) LoadMessages(peer types.GhostID, _ []byte, limit int) ([]messages.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	page := make([]messages.Message, 0, len(s.messages))
	for _, msg := range s.messages {
		if msg.Peer == peer {
			page = append(page, msg)
		}
	}
	if limit > 0 && len(page) > limit {
		page = page[:limit]
	}
	return page, nil
}

func (s *fakeStore) FeedMessages(_ []byte, limit int) ([]messages.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	page := make([]messages.Message, 0, len(s.messages))
	for _, msg := range s.messages {
		page = append(page, msg)
	}
	if limit > 0 && len(page) > limit {
		page = page[:limit]
	}
	return page, nil
}

func (s *fakeStore) FailMessage(id []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	msg, ok := s.messages[string(id)]
	if !ok {
		return messages.ErrNotFound
	}
	switch msg.Status {
	case messages.Delivered, messages.Received, messages.Failed:
		return nil
	}
	msg.Status = messages.Failed
	s.messages[string(id)] = msg
	return nil
}

func (s *fakeStore) UpdateMessageStatus(id []byte, update func(messages.Status) messages.Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	msg, ok := s.messages[string(id)]
	if !ok {
		return messages.ErrNotFound
	}
	msg.Status = update(msg.Status)
	s.messages[string(id)] = msg
	return nil
}

func (s *fakeStore) LoadRuntime(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.runtime[key]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), value...), true, nil
}

func (s *fakeStore) SaveRuntime(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.runtime[key] = append([]byte(nil), value...)
	return nil
}

func (s *fakeStore) DeleteRuntime(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.runtime, key)
	return nil
}

var _ Store = (*fakeStore)(nil)
