package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	ghost "github.com/1buran/ghost-messenger/protocol"
)

func TestSend(t *testing.T) {
	testSend(t, 8<<20)
}

func TestSendEmpty(t *testing.T) {
	testSend(t, 0)
}

func TestTransferConfigure(t *testing.T) {
	tr := Transfer{
		ID:   uuid.NewV7().String(),
		Peer: "peer",
		Path: "file",
		Size: 1,
		SHA:  make([]byte, sha256.Size),
	}

	tr.configure()

	if tr.ChunkSize != defaultChunkSize {
		t.Fatalf("❌ chunk size = %d, want %d", tr.ChunkSize, defaultChunkSize)
	}
	if tr.Window != defaultWindow {
		t.Fatalf("❌ window = %d, want %d", tr.Window, defaultWindow)
	}
}

func TestSenderReportsAcknowledgedProgress(t *testing.T) {
	progress := &fakeProgress{}
	snd := &sender{
		repo:     newFakeRepo(),
		key:      "transfer:peer:file",
		t:        Transfer{ID: "file-1", Size: 100},
		slots:    make(chan struct{}, 1),
		progress: progress,
	}

	if err := snd.handleAck(&ghost.GhostFileTransferControl{Offset: 40}); err != nil {
		t.Fatalf("❌ ack failed: %v", err)
	}
	if err := snd.handleComplete(nil); !errors.Is(err, errDone) {
		t.Fatalf("❌ complete = %v, want errDone", err)
	}

	if len(progress.calls) != 2 || progress.calls[0] != 40 || progress.calls[1] != 100 {
		t.Fatalf("❌ progress calls = %v, want [40 100]", progress.calls)
	}
	if progress.total != 100 {
		t.Fatalf("❌ progress total = %d, want 100", progress.total)
	}
}

type fakeProgress struct {
	calls []int64
	total int64
}

func (p *fakeProgress) Progress(_ string, done, total int64) {
	p.calls = append(p.calls, done)
	p.total = total
}

func TestSendLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 1 GiB transfer in short mode")
	}
	testSend(t, 1<<30)
}

func testSend(t *testing.T, size int64) {
	t.Helper()

	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	src, sum := writeSource(t, size)
	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      h1.ID(),
		PeerKey:   h1.ID().String(),
		Path:      dst,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	sender, err := New(h1, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiverProgress := &fakeProgress{}
	receiver, err := New(h2, repo, receiverProgress)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 2)
	serve(t, h2, receiver, done)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	err = sender.Send(ctx, Transfer{
		ID:        id,
		Peer:      h2.ID(),
		PeerKey:   h2.ID().String(),
		Path:      src,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	}, openSource(t, src))
	if err != nil {
		t.Fatalf("❌ send failed: %v", err)
	}
	waitDone(t, done)

	if len(receiverProgress.calls) == 0 || receiverProgress.calls[len(receiverProgress.calls)-1] != size {
		t.Fatalf("❌ receiver progress = %v, want the final %d", receiverProgress.calls, size)
	}
	if receiverProgress.total != size {
		t.Fatalf("❌ receiver progress total = %d, want %d", receiverProgress.total, size)
	}

	verifyFile(t, dst, sum)
	verifyCursor(t, repo.cursor, Key(h2.ID().String(), id, sum), size)
	verifyCursor(t, repo.cursor, Key(h1.ID().String(), id, sum), size)
}

func TestSendWithoutSHA(t *testing.T) {
	const size = 2 << 20

	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	src, sum := writeSource(t, size)
	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      h1.ID(),
		PeerKey:   h1.ID().String(),
		Path:      dst,
		Size:      size,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	sender, err := New(h1, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 2)
	serve(t, h2, receiver, done)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	err = sender.Send(ctx, Transfer{
		ID:        id,
		Peer:      h2.ID(),
		PeerKey:   h2.ID().String(),
		Size:      size,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	}, openSource(t, src))
	if err != nil {
		t.Fatalf("❌ send failed: %v", err)
	}
	waitDone(t, done)

	verifyFile(t, dst, sum)
	verifyCursor(t, repo.cursor, Key(h2.ID().String(), id, nil), size)
	verifyCursor(t, repo.cursor, Key(h1.ID().String(), id, nil), size)
}

func TestSendResume(t *testing.T) {
	const (
		size = 64 << 20
		cut  = 8 << 20
	)

	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	src, sum := writeSource(t, size)
	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      h1.ID(),
		PeerKey:   h1.ID().String(),
		Path:      dst,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	sender, err := New(h1, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 4)
	serve(t, h2, receiver, done)

	transfer := Transfer{
		ID:        id,
		Peer:      h2.ID(),
		PeerKey:   h2.ID().String(),
		Path:      src,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	}
	senderKey := Key(h2.ID().String(), id, sum)
	receiverKey := Key(h1.ID().String(), id, sum)

	var (
		cancelSend context.CancelFunc
		cancelOnce sync.Once
	)
	ctx1, cancel1 := context.WithCancel(context.Background())
	cancelSend = cancel1
	repo.cursor.setOnSave(func(key string, off int64) {
		if key == senderKey && off >= cut {
			cancelOnce.Do(cancelSend)
		}
	})

	err = sender.Send(ctx1, transfer, openSource(t, src))
	if err == nil {
		t.Fatal("❌ transfer completed before the test interrupted it")
	}
	t.Logf("first attempt stopped: %v", err)
	waitDone(t, done)

	if off := repo.cursor.value(receiverKey); off <= 0 {
		t.Fatalf("❌ receiver cursor = %d, want a positive partial offset", off)
	}
	if off := repo.cursor.value(senderKey); off <= 0 {
		t.Fatalf("❌ sender cursor = %d, want a positive partial offset", off)
	}
	part, err := os.Stat(dst + ".part")
	if err != nil {
		t.Fatalf("❌ failed to stat partial file: %v", err)
	}
	if part.Size() == 0 {
		t.Fatal("❌ partial file is empty")
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel2()
	if err := sender.Send(ctx2, transfer, openSource(t, src)); err != nil {
		t.Fatalf("❌ resume failed: %v", err)
	}
	waitDone(t, done)

	verifyFile(t, dst, sum)
	verifyCursor(t, repo.cursor, receiverKey, size)
	verifyCursor(t, repo.cursor, senderKey, size)
}

func TestReceiveRejectsChunkHash(t *testing.T) {
	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()
	data := []byte("tampered chunk")
	want := sha256.Sum256([]byte("other chunk"))

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      h1.ID(),
		PeerKey:   h1.ID().String(),
		Path:      dst,
		Size:      int64(len(data)),
		SHA:       make([]byte, sha256.Size),
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	receiver, err := New(h2, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 1)
	serve(t, h2, receiver, done)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := h1.NewStream(ctx, h2.ID(), ghost.FileStreamID)
	if err != nil {
		t.Fatalf("❌ failed to open stream: %v", err)
	}
	defer func() { _ = stream.Close() }()

	chunk := &ghost.GhostFileChunk{
		FileId: id,
		Offset: 0,
		Data:   data,
		Sha256: want[:],
	}
	if err := writeFrame(stream, chunk); err != nil {
		t.Fatalf("❌ failed to write chunk: %v", err)
	}

	ctrl := readControl(t, stream)
	if ctrl.GetType() != ghost.GhostFileTransferControl_ERROR {
		t.Fatalf("❌ control type = %s, want ERROR", ctrl.GetType())
	}
	waitDone(t, done)
	requireNoFile(t, dst)
}

func TestReceiveRejectsFileHash(t *testing.T) {
	const size = 8 << 20

	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	src, sum := writeSource(t, size)
	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()

	// The chunk hash is valid for the corrupted bytes; only the whole-file
	// commitment in the file transfer catches the substitution.
	corruptByte(t, src, size/2)

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      h1.ID(),
		PeerKey:   h1.ID().String(),
		Path:      dst,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	sender, err := New(h1, newFakeRepo(), nil)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 1)
	serve(t, h2, receiver, done)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = sender.Send(ctx, Transfer{
		ID:        id,
		Peer:      h2.ID(),
		PeerKey:   h2.ID().String(),
		Path:      src,
		Size:      size,
		SHA:       sum,
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	}, openSource(t, src))
	if err == nil {
		t.Fatal("❌ send succeeded, want a file hash error")
	}
	if _, ok := errors.AsType[*RemoteError](err); !ok {
		t.Fatalf("❌ send error = %v, want RemoteError", err)
	}
	waitDone(t, done)

	requireNoFile(t, dst)
	requireNoFile(t, dst+".part")
}

func TestReceiveRejectsWrongPeer(t *testing.T) {
	hSender, hRecv, hAttack := newHost(t), newHost(t), newHost(t)
	connect(t, hAttack, hRecv)

	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewV7().String()
	data := []byte("valid chunk")
	sum := sha256.Sum256(data)

	repo := newFakeRepo()
	repo.add(Transfer{
		ID:        id,
		Peer:      hSender.ID(),
		PeerKey:   hSender.ID().String(),
		Path:      dst,
		Size:      int64(len(data)),
		SHA:       make([]byte, sha256.Size),
		ChunkSize: defaultChunkSize,
		Window:    defaultWindow,
	})

	srv, err := New(hRecv, repo, nil)
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 1)
	serve(t, hRecv, srv, done)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := hAttack.NewStream(ctx, hRecv.ID(), ghost.FileStreamID)
	if err != nil {
		t.Fatalf("❌ failed to open stream: %v", err)
	}
	defer func() { _ = stream.Close() }()

	chunk := &ghost.GhostFileChunk{
		FileId: id,
		Offset: 0,
		Data:   data,
		Sha256: sum[:],
	}
	if err := writeFrame(stream, chunk); err != nil {
		t.Fatalf("❌ failed to write chunk: %v", err)
	}

	ctrl := readControl(t, stream)
	if ctrl.GetType() != ghost.GhostFileTransferControl_ERROR {
		t.Fatalf("❌ control type = %s, want ERROR", ctrl.GetType())
	}
	waitDone(t, done)
	requireNoFile(t, dst)
	requireNoFile(t, dst+".part")
}

func newHost(t *testing.T) host.Host {
	t.Helper()

	h, err := libp2p.New(libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"))
	if err != nil {
		t.Fatalf("❌ failed to create host: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func connect(t *testing.T, from, to host.Host) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := from.Connect(ctx, peer.AddrInfo{ID: to.ID(), Addrs: to.Addrs()}); err != nil {
		t.Fatalf("❌ failed to connect hosts: %v", err)
	}
}

func serve(t *testing.T, h host.Host, srv *Service, done chan<- struct{}) {
	t.Helper()

	handler := srv.StreamHandler()
	h.SetStreamHandler(ghost.FileStreamID, func(stream network.Stream) {
		handler(stream)
		done <- struct{}{}
	})
}

func readControl(t *testing.T, stream network.Stream) *ghost.GhostFileTransferControl {
	t.Helper()

	ctrl := new(ghost.GhostFileTransferControl)
	errCh := make(chan error, 1)
	go func() { errCh <- readFrame(stream, ctrl) }()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("❌ failed to read control: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("❌ timed out waiting for control")
	}
	return ctrl
}

func requireNoFile(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("❌ %s must not exist, stat error: %v", path, err)
	}
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("❌ receiver did not finish the stream")
	}
}

func corruptByte(t *testing.T, path string, off int64) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // the path comes from t.TempDir()
	if err != nil {
		t.Fatalf("❌ failed to open source: %v", err)
	}
	if _, err := f.WriteAt([]byte{0xff}, off); err != nil {
		_ = f.Close()
		t.Fatalf("❌ failed to corrupt source: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("❌ failed to close source: %v", err)
	}
}

func writeSource(t *testing.T, size int64) (string, []byte) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "source")
	f, err := os.Create(path) //nolint:gosec // the path comes from t.TempDir()
	if err != nil {
		t.Fatalf("❌ failed to create source: %v", err)
	}

	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte(i)
	}

	h := sha256.New()
	var written int64
	for written < size {
		n := int64(len(buf))
		if rest := size - written; rest < n {
			n = rest
		}
		if _, err := f.Write(buf[:n]); err != nil {
			_ = f.Close()
			t.Fatalf("❌ failed to write source: %v", err)
		}
		_, _ = h.Write(buf[:n])
		written += n
	}
	if err := f.Close(); err != nil {
		t.Fatalf("❌ failed to close source: %v", err)
	}
	return path, h.Sum(nil)
}

func openSource(t *testing.T, path string) *os.File {
	t.Helper()

	f, err := os.Open(path) //nolint:gosec // the path comes from t.TempDir()
	if err != nil {
		t.Fatalf("❌ failed to open source: %v", err)
	}
	return f
}

func verifyFile(t *testing.T, path string, want []byte) {
	t.Helper()

	f, err := os.Open(path) //nolint:gosec // the path comes from t.TempDir()
	if err != nil {
		t.Fatalf("❌ failed to open received file: %v", err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatalf("❌ failed to hash received file: %v", err)
	}
	if got := h.Sum(nil); !bytes.Equal(got, want) {
		t.Fatalf("❌ received file hash = %x, want %x", got, want)
	}
}

func verifyCursor(t *testing.T, cursor *memCursor, key string, want int64) {
	t.Helper()

	if got := cursor.value(key); got != want {
		t.Fatalf("❌ cursor %q = %d, want %d", key, got, want)
	}
}

type memCursor struct {
	mu     sync.Mutex
	values map[string]int64
	onSave func(key string, off int64)
}

func newMemCursor() *memCursor {
	return &memCursor{values: make(map[string]int64)}
}

func (c *memCursor) Load(key string) (int64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	off, ok := c.values[key]
	return off, ok, nil
}

func (c *memCursor) Save(key string, off int64) error {
	c.mu.Lock()
	c.values[key] = off
	fn := c.onSave
	c.mu.Unlock()

	if fn != nil {
		fn(key, off)
	}
	return nil
}

func (c *memCursor) setOnSave(fn func(key string, off int64)) {
	c.mu.Lock()
	c.onSave = fn
	c.mu.Unlock()
}

func (c *memCursor) value(key string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.values[key]
}

type fakeRepo struct {
	mu     sync.Mutex
	files  map[string]Transfer
	cursor *memCursor
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{files: make(map[string]Transfer), cursor: newMemCursor()}
}

func (r *fakeRepo) add(t Transfer) {
	r.mu.Lock()
	r.files[t.ID] = t
	r.mu.Unlock()
}

func (r *fakeRepo) Find(fileID string) (Transfer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.files[fileID]
	if !ok {
		return Transfer{}, fmt.Errorf("file %q not found", fileID)
	}
	return t, nil
}

func (r *fakeRepo) Load(key string) (int64, bool, error) { return r.cursor.Load(key) }

func (r *fakeRepo) Save(key string, off int64) error { return r.cursor.Save(key, off) }

var _ Repo = (*fakeRepo)(nil)

func TestTransferAllowsAnyKnownDevice(t *testing.T) {
	t.Parallel()

	tr := Transfer{Peer: "master", Peers: []peer.ID{"master", "secondary"}}
	if !tr.allows("secondary") {
		t.Fatal("❌ secondary should be allowed")
	}
	if tr.allows("other") {
		t.Fatal("❌ unknown peer was allowed")
	}
}
