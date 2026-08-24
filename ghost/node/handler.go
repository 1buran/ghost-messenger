package node

import (
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/core"
	"github.com/1buran/ghost-messenger/ghost/domain"
	"github.com/1buran/ghost-messenger/ghost/protocol"
)

// GhostMessageStreamHandler reads a message from the stream, validates the
// transport envelope, and forwards the protocol message to the dispatcher.
// Errors are sent as NoticeError messages; message-type specific handling
// lives in the messages router.
func GhostMessageStreamHandler(
	roster *contacts.Service,
	dispatch *core.Dispatcher,
) func(s network.Stream) {
	return func(s network.Stream) {
		defer func() { _ = s.Close() }()

		msg, err := protocol.Read(s, s.Conn().RemotePeer(), roster.PeerAddressMatch)
		if err != nil {
			if errors.Is(err, protocol.ErrVerificationFailed) ||
				errors.Is(err, protocol.ErrSenderIDMismatch) {
				dispatch.Send(NoticeError{Text: "❌ message is invalid or fake: " + err.Error()})
				return
			}
			dispatch.Send(NoticeError{Text: "read message from stream failed: " + err.Error()})
			return
		}

		if !domain.IsUUID(msg.GetId()) {
			dispatch.Send(NoticeError{Text: fmt.Sprintf(
				"🚫 Malformed packet from %s", s.Conn().RemotePeer())})
			return
		}

		dispatch.Send(msg)
	}
}
