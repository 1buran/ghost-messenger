package files

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
)

// stubPageSize bounds one page of the startup stub scan.
const stubPageSize = 200

// FailFileStubs marks outgoing FILE messages whose body was never uploaded as
// failed. The browser owns the source File, so a transfer with no acknowledged
// cursor cannot continue after a WebView restart.
func (r *Repo) FailFileStubs() ([]string, error) {
	var (
		failed []string
		before []byte
	)
	for {
		page, err := r.store.FeedMessages(before, stubPageSize)
		if err != nil {
			return failed, fmt.Errorf("failed to load messages: %w", err)
		}
		for _, item := range page {
			if item.Direction != messages.Outgoing || !fileStubStatus(item.Status) {
				continue
			}
			msg := new(protocol.GhostMessage)
			if err := proto.Unmarshal(item.Data, msg); err != nil ||
				msg.GetType() != protocol.GhostMessage_FILE {
				continue
			}
			desc := new(protocol.GhostFileTransfer)
			if err := proto.Unmarshal(msg.GetBlob(), desc); err != nil {
				continue
			}
			off, ok, err := r.Load(transfer.Key(string(item.Peer), msg.GetId(), desc.GetSha256()))
			if err != nil {
				return failed, fmt.Errorf("failed to load transfer cursor: %w", err)
			}
			if ok && off > 0 {
				continue
			}
			if err := r.failStub(msg.GetId(), item.Status); err != nil {
				return failed, err
			}
			failed = append(failed, msg.GetId())
		}
		if len(page) < stubPageSize || len(page[0].Cursor) == 0 {
			return failed, nil
		}
		before = page[0].Cursor
	}
}

// fileStubStatus reports whether an outgoing FILE message with this status may
// still be waiting for its body.
func fileStubStatus(status messages.Status) bool {
	switch status {
	case messages.Queued, messages.WaitForAck, messages.Sending, messages.Delivered:
		return true
	default:
		return false
	}
}

func (r *Repo) failStub(id string, status messages.Status) error {
	if status == messages.Delivered {
		return r.store.UpdateMessageStatus([]byte(id), func(current messages.Status) messages.Status {
			if current == messages.Delivered || current == messages.RedactedDelivered {
				return messages.Failed
			}
			return current
		})
	}
	if err := r.store.FailMessage([]byte(id)); err != nil {
		return fmt.Errorf("failed to fail file stub: %w", err)
	}
	return nil
}
