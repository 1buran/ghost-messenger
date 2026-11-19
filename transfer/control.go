package transfer

import (
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/protocol"
)

// streamController implements controller on one stream.
type streamController struct {
	stream network.Stream
}

func (c streamController) sendControl(
	id string,
	typ protocol.GhostFileTransferControl_Type,
	off int64,
) error {
	err := writeFrame(c.stream, &protocol.GhostFileTransferControl{
		FileId: id,
		Offset: uint64(off), //nolint:gosec // off is non-negative
		Type:   typ,
	})
	if err != nil {
		logger.Warn("failed to send file control", "file", id, "type", typ.String(), "error", err)
		return err
	}
	return nil
}

func (c streamController) sendAck(id string, off int64) error {
	return c.sendControl(id, protocol.GhostFileTransferControl_ACK, off)
}

func (c streamController) sendResume(id string, off int64) error {
	return c.sendControl(id, protocol.GhostFileTransferControl_RESUME, off)
}

func (c streamController) sendComplete(id string, off int64) error {
	return c.sendControl(id, protocol.GhostFileTransferControl_COMPLETE, off)
}

func (c streamController) sendError(id string, off int64, cause string) {
	logger.Fail("file transfer failed", "file", id, "offset", off, "error", cause)
	_ = c.sendControl(id, protocol.GhostFileTransferControl_ERROR, off)
}

var _ controller = (*streamController)(nil)
