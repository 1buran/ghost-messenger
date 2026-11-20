package transfer

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"

	"github.com/1buran/ghost-messenger/protocol"
)

// syncEvery is how many chunks to receive before calling part.Sync. It only
// batches fsync; an ACK is sent for every chunk.
const syncEvery = 8

// controller sends control frames back to the sender.
type controller interface {
	sendError(id string, off int64, cause string)
	sendAck(id string, off int64) error
	sendResume(id string, off int64) error
	sendComplete(id string, off int64) error
}

// receiver is the state of one incoming transfer: the partial file, the hash
// and the acknowledged offset. The stream itself belongs to Service.receive.
type receiver struct {
	ctrl     controller
	repo     Repo
	progress Progress
	t        Transfer
	key      string
	part     *os.File
	hash     hash.Hash
	off      int64
	chunks   int
}

func newReceiver(t Transfer, repo Repo, ctrl controller, progress Progress) (*receiver, error) {
	if t.Path == "" {
		ctrl.sendError(t.ID, 0, "file path is empty")
		return nil, errors.New("file path is empty")
	}
	key := Key(t.peerKey(), t.ID, t.SHA)
	off := loadCursor(repo, key)
	if off < 0 || off > t.Size {
		off = 0
	}

	rcv := &receiver{ctrl: ctrl, repo: repo, progress: progress, t: t, key: key, off: off}

	part, err := os.OpenFile(t.Path+".part", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, rcv.fail(fmt.Errorf("failed to open partial file: %w", err))
	}
	rcv.part = part

	info, err := part.Stat()
	if err != nil {
		rcv.close()
		return nil, rcv.fail(fmt.Errorf("failed to stat partial file: %w", err))
	}
	if off > info.Size() {
		off = info.Size()
	}
	if off > t.Size {
		off = t.Size
	}
	rcv.off = off

	if err := part.Truncate(off); err != nil {
		rcv.close()
		return nil, rcv.fail(fmt.Errorf("failed to truncate partial file: %w", err))
	}

	rcv.hash = sha256.New()
	if off > 0 {
		if _, err := io.CopyN(rcv.hash, part, off); err != nil {
			rcv.close()
			return nil, rcv.fail(fmt.Errorf("failed to hash the partial file: %w", err))
		}
	}
	rcv.report()

	return rcv, nil
}

func (rcv *receiver) handleChunk(chunk *protocol.GhostFileChunk) error {
	if chunk.GetFileId() != rcv.t.ID {
		return rcv.fail(errors.New("chunk file id mismatch"))
	}

	start, err := rcv.t.offset(chunk.GetOffset())
	if err != nil {
		return rcv.fail(fmt.Errorf("chunk offset is invalid: %w", err))
	}
	end := start + int64(len(chunk.GetData()))
	if end > rcv.t.Size {
		return rcv.fail(
			fmt.Errorf("chunk end %d is past the file size %d", end, rcv.t.Size))
	}

	switch {
	case start > rcv.off:
		_ = rcv.ctrl.sendResume(rcv.t.ID, rcv.off)
		return errDone
	case start < rcv.off:
		if rcv.off == rcv.t.Size {
			if _, err := os.Stat(rcv.t.Path); err != nil {
				_ = rcv.part.Truncate(0)
				rcv.reset()
				return rcv.fail(fmt.Errorf("completed file is missing: %w", err))
			}
			_ = rcv.ctrl.sendComplete(rcv.t.ID, rcv.off)
			return errDone
		}
		if err := rcv.ctrl.sendAck(rcv.t.ID, rcv.off); err != nil {
			return err
		}
		return nil
	default:
		if len(chunk.GetData()) == 0 {
			if rcv.off != rcv.t.Size {
				return rcv.fail(errors.New("empty chunk before the end of the file"))
			}
			return rcv.complete()
		}

		sum := sha256.Sum256(chunk.GetData())
		if !bytes.Equal(sum[:], chunk.GetSha256()) {
			return rcv.fail(
				fmt.Errorf("chunk hash mismatch at offset %d", start))
		}
		if _, err := rcv.part.WriteAt(chunk.GetData(), start); err != nil {
			return rcv.fail(fmt.Errorf("failed to write the file: %w", err))
		}
		_, _ = rcv.hash.Write(chunk.GetData())
		rcv.off = end
		rcv.chunks++

		if rcv.chunks%syncEvery == 0 {
			if err := rcv.part.Sync(); err != nil {
				return rcv.fail(fmt.Errorf("failed to sync the file: %w", err))
			}
		}
		if rcv.off == rcv.t.Size {
			return rcv.complete()
		}
		rcv.report()
		saveCursor(rcv.repo, rcv.key, rcv.off)
		if err := rcv.ctrl.sendAck(rcv.t.ID, rcv.off); err != nil {
			return err
		}
		return nil
	}
}

func (rcv *receiver) fail(err error) error {
	rcv.ctrl.sendError(rcv.t.ID, rcv.off, err.Error())
	return err
}

// reset forgets the received data so the next attempt starts from the beginning.
func (rcv *receiver) reset() {
	rcv.off = 0
	rcv.chunks = 0
	rcv.hash.Reset()
	saveCursor(rcv.repo, rcv.key, 0)
	rcv.report()
}

func (rcv *receiver) complete() error {
	if len(rcv.t.SHA) > 0 && !bytes.Equal(rcv.hash.Sum(nil), rcv.t.SHA) {
		_ = rcv.part.Close()
		_ = os.Remove(rcv.t.Path + ".part")
		rcv.reset()
		return rcv.fail(errors.New("file hash mismatch"))
	}
	if err := rcv.part.Sync(); err != nil {
		return rcv.fail(fmt.Errorf("failed to sync the file: %w", err))
	}
	if err := rcv.part.Close(); err != nil {
		return rcv.fail(fmt.Errorf("failed to close the file: %w", err))
	}
	if err := os.Rename(rcv.t.Path+".part", rcv.t.Path); err != nil {
		return rcv.fail(fmt.Errorf("failed to move the file: %w", err))
	}

	saveCursor(rcv.repo, rcv.key, rcv.t.Size)
	rcv.report()
	if err := rcv.ctrl.sendComplete(rcv.t.ID, rcv.t.Size); err != nil {
		return err
	}
	return errDone
}

// report publishes the received offset to the optional progress port.
func (rcv *receiver) report() {
	if rcv.progress != nil {
		rcv.progress.Progress(rcv.t.ID, rcv.off, rcv.t.Size)
	}
}

func (rcv *receiver) close() {
	if rcv.part != nil {
		_ = rcv.part.Close()
	}
}
