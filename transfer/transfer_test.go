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

	"github.com/google/uuid"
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
		ID:   uuid.NewString(),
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
	id := uuid.NewString()

	cursor := newMemCursor()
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

	sender, err := New(h1, newFakeRepo(), cursor)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, cursor)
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
	})
	if err != nil {
		t.Fatalf("❌ send failed: %v", err)
	}
	waitDone(t, done)

	verifyFile(t, dst, sum)
	verifyCursor(t, cursor, Key(h2.ID().String(), sum), size)
	verifyCursor(t, cursor, Key(h1.ID().String(), sum), size)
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
	id := uuid.NewString()

	cursor := newMemCursor()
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

	sender, err := New(h1, newFakeRepo(), cursor)
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, cursor)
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
	senderKey := Key(h2.ID().String(), sum)
	receiverKey := Key(h1.ID().String(), sum)

	var (
		cancelSend context.CancelFunc
		cancelOnce sync.Once
	)
	ctx1, cancel1 := context.WithCancel(context.Background())
	cancelSend = cancel1
	cursor.setOnSave(func(key string, off int64) {
		if key == senderKey && off >= cut {
			cancelOnce.Do(cancelSend)
		}
	})

	err = sender.Send(ctx1, transfer)
	if err == nil {
		t.Fatal("❌ transfer completed before the test interrupted it")
	}
	t.Logf("first attempt stopped: %v", err)
	waitDone(t, done)

	if off := cursor.value(receiverKey); off <= 0 {
		t.Fatalf("❌ receiver cursor = %d, want a positive partial offset", off)
	}
	if off := cursor.value(senderKey); off <= 0 {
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
	if err := sender.Send(ctx2, transfer); err != nil {
		t.Fatalf("❌ resume failed: %v", err)
	}
	waitDone(t, done)

	verifyFile(t, dst, sum)
	verifyCursor(t, cursor, receiverKey, size)
	verifyCursor(t, cursor, senderKey, size)
}

func TestReceiveRejectsChunkHash(t *testing.T) {
	h1, h2 := newHost(t), newHost(t)
	connect(t, h1, h2)

	dst := filepath.Join(t.TempDir(), "dest")
	id := uuid.NewString()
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

	receiver, err := New(h2, repo, newMemCursor())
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
	id := uuid.NewString()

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

	sender, err := New(h1, newFakeRepo(), newMemCursor())
	if err != nil {
		t.Fatalf("❌ failed to create sender: %v", err)
	}
	receiver, err := New(h2, repo, newMemCursor())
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
	})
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
	id := uuid.NewString()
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

	svc, err := New(hRecv, repo, newMemCursor())
	if err != nil {
		t.Fatalf("❌ failed to create receiver: %v", err)
	}

	done := make(chan struct{}, 1)
	serve(t, hRecv, svc, done)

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

func serve(t *testing.T, h host.Host, svc *Service, done chan<- struct{}) {
	t.Helper()

	handler := svc.StreamHandler()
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
	mu    sync.Mutex
	files map[string]Transfer
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{files: make(map[string]Transfer)}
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
