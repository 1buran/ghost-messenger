package node

import (
	"errors"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/protocol"
)

// GhostMessageStreamHandler reads a message from the stream, validates the
// transport envelope, and forwards the incoming message with its payload to the
// dispatcher. Errors are logged through the logging package; message-type
// specific handling lives in the messages router.
func GhostMessageStreamHandler(
	roster *contacts.Service,
	dispatcher *core.Dispatcher,
) func(s network.Stream) {
	return func(s network.Stream) {
		defer func() { _ = s.Close() }()

		in, err := protocol.ReadIncoming(
			protocol.IdleReader(s), s.Conn().RemotePeer(), roster.PeerAddressMatch)
		if err != nil {
			if errors.Is(err, protocol.ErrVerificationFailed) ||
				errors.Is(err, protocol.ErrSenderIDMismatch) {
				logger.Fail("message is invalid or fake", "error", err)
				return
			}
			logger.Fail("failed to read message from stream", "error", err)
			return
		}

		if !domain.IsUUID(in.Message.GetId()) {
			logger.Fail("malformed packet", "peer", s.Conn().RemotePeer())
			return
		}

		// todo: check a persistent blacklist before this filter: a blocked peer
		// must reach no dispatcher consumer at all, including MEET, SPEC and ACK.
		// The blocklist needs storage and a contact action.
		//
		// Drop conversation data from peers outside contacts before it reaches
		// the dispatcher: otherwise the save and ACK models would store it and
		// try to answer a peer that is no longer a contact.
		from := in.Message.SenderID()
		if !roster.Saved(from) && !protocol.AllowedFromUnknown(in.Message.GetType()) {
			logger.Warn("dropped message from an unknown peer", "peer", from, "type", in.Message.GetType().String())
			return
		}

		dispatcher.Dispatch(in)
	}
}
