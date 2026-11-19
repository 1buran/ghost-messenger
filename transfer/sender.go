package transfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
)

const (
	// windowTimeout bounds waiting for an ACK while the send window is full.
	windowTimeout = 2 * time.Minute
	// completeTimeout bounds waiting for COMPLETE after all chunks are sent.
	completeTimeout = 2 * time.Minute
)

type sender struct {
	host   StreamHost
	cursor Cursor
	t      Transfer
	key    string
	tag    string
	cancel context.CancelFunc
	stop   func() bool
	stream network.Stream
	file   *os.File
	off    int64
	// slots limits the chunks in flight: the sender takes one slot before
	// writing a chunk, and every ACK returns one slot. Its capacity is
	// Transfer.Window.
	slots chan struct{}
	// done carries the terminal result; it is errDone on success.
	done      chan error
	protected bool
	complete  bool
}

func newSender(
	ctx context.Context,
	host StreamHost,
	cursor Cursor,
	t Transfer,
) (*sender, context.Context, error) {
	key := Key(t.peerKey(), t.SHA)
	off := loadCursor(cursor, key)
	if off < 0 || off > t.Size {
		off = 0
	}

	tag := "file:" + t.ID
	host.ConnManager().Protect(t.Peer, tag)

	snd := &sender{
		host:      host,
		cursor:    cursor,
		t:         t,
		key:       key,
		tag:       tag,
		off:       off,
		slots:     make(chan struct{}, t.Window),
		done:      make(chan error, 1),
		protected: true,
	}
	for range cap(snd.slots) {
		snd.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(ctx)
	snd.cancel = cancel

	stream, err := host.NewStream(ctx, t.Peer, protocol.FileStreamID)
	if err != nil {
		snd.close()
		return nil, nil, fmt.Errorf("failed to open file stream: %w", err)
	}
	snd.stream = stream
	snd.stop = context.AfterFunc(ctx, func() { _ = stream.Close() })

	f, err := os.Open(t.Path)
	if err != nil {
		snd.close()
		return nil, nil, fmt.Errorf("failed to open source file: %w", err)
	}
	snd.file = f

	info, err := f.Stat()
	if err != nil {
		snd.close()
		return nil, nil, fmt.Errorf("failed to stat source file: %w", err)
	}
	if info.Size() != t.Size {
		snd.close()
		return nil, nil, fmt.Errorf("source file size %d does not match transfer size %d", info.Size(), t.Size)
	}

	return snd, ctx, nil
}

func (snd *sender) close() {
	if snd.stop != nil {
		snd.stop()
	}
	if snd.cancel != nil {
		snd.cancel()
	}
	if snd.stream != nil {
		_ = snd.stream.Close()
	}
	if snd.file != nil {
		_ = snd.file.Close()
	}
	if snd.protected {
		snd.host.ConnManager().Unprotect(snd.t.Peer, snd.tag)
	}
}

func (snd *sender) transmit(ctx context.Context) error {
	if err := snd.firstChunk(); err != nil {
		return err
	}
	if err := snd.firstControl(); err != nil {
		return err
	}
	if snd.complete {
		return nil
	}

	go snd.readControls(ctx)

	if err := snd.writeChunks(ctx); err != nil {
		return doneResult(err)
	}
	return snd.waitComplete(ctx)
}

func (snd *sender) firstChunk() error {
	chunk, _, err := readChunk(snd.file, snd.t, snd.off)
	if err != nil {
		return err
	}
	if err := writeFrame(snd.stream, chunk); err != nil {
		return fmt.Errorf("failed to write first chunk: %w", err)
	}
	return nil
}

func (snd *sender) firstControl() error {
	ctrl := new(protocol.GhostFileTransferControl)
	if err := readFrame(snd.stream, ctrl); err != nil {
		return fmt.Errorf("failed to read first control: %w", err)
	}
	if ctrl.GetFileId() != snd.t.ID {
		return fmt.Errorf("control file id %q does not match %q", ctrl.GetFileId(), snd.t.ID)
	}

	if ctrl.GetType() == protocol.GhostFileTransferControl_ACK {
		return snd.startWindow(ctrl)
	}

	err := snd.handleControl(ctrl)
	if errors.Is(err, errDone) {
		snd.complete = true
		return nil
	}
	return err
}

// startWindow sets the send offset from the first ACK. The probe chunk is
// already acknowledged, so the window starts full.
func (snd *sender) startWindow(ctrl *protocol.GhostFileTransferControl) error {
	off, err := snd.t.offset(ctrl.GetOffset())
	if err != nil {
		return err
	}
	snd.off = off
	saveCursor(snd.cursor, snd.key, off)
	return nil
}

// readControls reads control frames until COMPLETE or an error. Context
// cancellation closes the stream in newSender, which unblocks readFrame.
func (snd *sender) readControls(ctx context.Context) {
	defer snd.cancel()

	for {
		if ctx.Err() != nil {
			return
		}

		ctrl := new(protocol.GhostFileTransferControl)
		if err := readFrame(snd.stream, ctrl); err != nil {
			snd.done <- fmt.Errorf("failed to read transfer control: %w", err)
			return
		}
		if ctrl.GetFileId() != snd.t.ID {
			snd.done <- fmt.Errorf("control file id %q does not match %q", ctrl.GetFileId(), snd.t.ID)
			return
		}

		err := snd.handleControl(ctrl)
		if err == nil {
			continue
		}
		snd.done <- err
		return
	}
}

// acquire takes one free slot, waiting for an ACK when the window is full.
func (snd *sender) acquire(ctx context.Context) error {
	select {
	case <-snd.slots:
		return nil
	case err := <-snd.done:
		return err
	case <-ctx.Done():
		return snd.resultOrError(ctx.Err())
	case <-time.After(windowTimeout):
		return errors.New("file transfer stalled waiting for ack")
	}
}

func (snd *sender) writeChunks(ctx context.Context) error {
	sent := snd.off
	for sent < snd.t.Size {
		select {
		case err := <-snd.done:
			return err
		case <-ctx.Done():
			return snd.resultOrError(ctx.Err())
		default:
		}

		if err := snd.acquire(ctx); err != nil {
			return err
		}

		chunk, n, err := readChunk(snd.file, snd.t, sent)
		if err != nil {
			return err
		}
		if err := writeFrame(snd.stream, chunk); err != nil {
			select {
			case doneErr := <-snd.done:
				if !errors.Is(doneErr, errDone) {
					return doneErr
				}
			default:
			}
			return fmt.Errorf("failed to write chunk at %d: %w", sent, err)
		}
		sent += n
	}
	return nil
}

func (snd *sender) waitComplete(ctx context.Context) error {
	select {
	case err := <-snd.done:
		return doneResult(err)
	case <-ctx.Done():
		return doneResult(snd.resultOrError(ctx.Err()))
	case <-time.After(completeTimeout):
		return errors.New("file transfer timed out waiting for completion")
	}
}

// doneResult maps the successful terminal state to nil.
func doneResult(err error) error {
	if errors.Is(err, errDone) {
		return nil
	}
	return err
}

func (snd *sender) resultOrError(err error) error {
	select {
	case doneErr := <-snd.done:
		return doneErr
	default:
		return err
	}
}

func (snd *sender) handleControl(ctrl *protocol.GhostFileTransferControl) error {
	switch ctrl.GetType() {
	case protocol.GhostFileTransferControl_ACK:
		return snd.handleAck(ctrl)
	case protocol.GhostFileTransferControl_RESUME:
		return snd.handleResume(ctrl)
	case protocol.GhostFileTransferControl_ERROR:
		return snd.handleError(ctrl)
	case protocol.GhostFileTransferControl_COMPLETE:
		return snd.handleComplete(ctrl)
	default:
		return fmt.Errorf("unexpected control %s", ctrl.GetType())
	}
}

// handleAck returns one window slot.
func (snd *sender) handleAck(ctrl *protocol.GhostFileTransferControl) error {
	off, err := snd.t.offset(ctrl.GetOffset())
	if err != nil {
		return err
	}
	saveCursor(snd.cursor, snd.key, off)

	select {
	case snd.slots <- struct{}{}:
	default:
	}
	return nil
}

func (snd *sender) handleResume(ctrl *protocol.GhostFileTransferControl) error {
	off, err := snd.t.offset(ctrl.GetOffset())
	if err != nil {
		return err
	}
	saveCursor(snd.cursor, snd.key, off)
	return &ResumeError{Offset: off}
}

func (snd *sender) handleError(ctrl *protocol.GhostFileTransferControl) error {
	off, err := snd.t.offset(ctrl.GetOffset())
	if err != nil {
		return err
	}
	saveCursor(snd.cursor, snd.key, off)
	return &RemoteError{Offset: off}
}

func (snd *sender) handleComplete(*protocol.GhostFileTransferControl) error {
	saveCursor(snd.cursor, snd.key, snd.t.Size)
	return errDone
}

func readChunk(f *os.File, t Transfer, off int64) (*protocol.GhostFileChunk, int64, error) {
	n := int64(t.ChunkSize)
	if rest := t.Size - off; rest < n {
		n = rest
	}
	if n < 0 {
		return nil, 0, fmt.Errorf("chunk offset %d is past the file size %d", off, t.Size)
	}

	data := make([]byte, n)
	if n > 0 {
		if _, err := f.ReadAt(data, off); err != nil {
			return nil, 0, fmt.Errorf("failed to read source chunk at %d: %w", off, err)
		}
	}

	sum := sha256.Sum256(data)
	return &protocol.GhostFileChunk{
		FileId: t.ID,
		Sha256: sum[:],
		Offset: uint64(off), //nolint:gosec // off is non-negative
		Data:   data,
	}, n, nil
}
