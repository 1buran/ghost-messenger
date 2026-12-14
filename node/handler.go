package node

import (
	"context"
	"errors"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/node/device"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// MeetPending reports whether an outgoing MEET request to the node waits for an
// answer. A node we invited may send its answer, device list and messages
// before the contact is saved in the roster.
type MeetPending interface {
	Pending(node types.PeerID) bool
}

// GhostMessageStreamHandler reads a message from the stream, validates the
// transport signature and the legacy v1 envelope or the stored device entry,
// and forwards the incoming message with its payload to the dispatcher. A
// cert-less message from an unknown device is buffered and answered with a
// certificate request on the separate device control stream.
func GhostMessageStreamHandler(
	ctx context.Context,
	roster *contacts.Service,
	dispatcher *core.Dispatcher,
	devices *device.Session,
	meet MeetPending,
) func(s network.Stream) {
	return func(s network.Stream) {
		defer func() { _ = s.Close() }()

		in, err := protocol.ReadEnvelope(protocol.IdleReader(s), s.Conn().RemotePeer())
		if err != nil {
			logger.Fail("failed to read message from stream", "error", err)
			return
		}

		if !domain.IsUUID(in.Message.GetId()) || in.Message.GetSenderId() == "" {
			logger.Fail("malformed packet", "peer", s.Conn().RemotePeer())
			return
		}

		// todo: check a persistent blacklist before this filter: a blocked peer
		// must reach no dispatcher consumer at all, including MEET, SPEC and ACK.
		// The blocklist needs storage and a contact action.
		//
		// Drop conversation data from peers outside contacts before it reaches
		// the dispatcher: otherwise the save and ACK models would store it and
		// try to answer a peer that is no longer a contact. A node with a
		// pending outgoing MEET may send the answer, its device list and
		// messages before the contact is saved.
		from := in.Message.SenderID()
		peerID := types.PeerID(in.Peer.String())
		known := roster.Saved(from)
		if !known && !protocol.AllowedFromUnknown(in.Message.GetType()) &&
			(meet == nil || !meet.Pending(peerID)) {
			logger.Warn("dropped message from an unknown peer", "peer", from, "type", in.Message.GetType().String())
			return
		}

		entry, ok, err := devices.Entry(peerID, from)
		if err != nil {
			logDeviceVerifyError(err,
				"peer", peerID, "type", in.Message.GetType(), "id", in.Message.GetId(),
				"payload", len(in.Payload), "sign", len(in.Sign))
			return
		}
		if !ok {
			// A certificate request is network I/O: do not start it for an
			// envelope the transport key does not authenticate.
			if err := protocol.VerifyTransport(in); err != nil {
				logDeviceVerifyError(err,
					"peer", peerID, "type", in.Message.GetType(), "id", in.Message.GetId(),
					"payload", len(in.Payload), "sign", len(in.Sign))
				return
			}

			// Legacy v1 clients derive the sender ID from the same PeerID, so
			// a valid v1 envelope still works without a device store entry.
			if roster.PeerAddressMatch(in.Peer, string(from)) {
				dispatcher.Dispatch(in)
				return
			}

			if !devices.Buffer(in) {
				return
			}

			logger.Debug("requesting device cert", "peer", in.Peer)
			entry, err = devices.RequestCert(ctx, peerID, from)
			if err != nil {
				logDeviceVerifyError(err,
					"peer", peerID, "type", in.Message.GetType(), "id", in.Message.GetId(),
					"payload", len(in.Payload), "sign", len(in.Sign))
				return
			}

			// Buffer already owns the current message: Drain verifies and
			// dispatches it together with the other pending messages.
		} else {
			if err := identity.VerifyEntry(in, entry); err != nil {
				logDeviceVerifyError(err,
					"peer", peerID, "type", in.Message.GetType(), "id", in.Message.GetId(),
					"payload", len(in.Payload), "sign", len(in.Sign))
				return
			}
			dispatcher.Dispatch(in)
		}

		devices.Drain(peerID, entry)
	}
}

func logDeviceVerifyError(err error, args ...any) {
	if errors.Is(err, protocol.ErrVerificationFailed) ||
		errors.Is(err, identity.ErrSenderMismatch) ||
		errors.Is(err, identity.ErrTransportMismatch) ||
		errors.Is(err, identity.ErrAccountMismatch) ||
		errors.Is(err, identity.ErrNoDeviceEntry) ||
		errors.Is(err, identity.ErrCertBody) ||
		errors.Is(err, identity.ErrCertSignature) ||
		errors.Is(err, identity.ErrCertAccount) ||
		errors.Is(err, identity.ErrDeviceNameTooLong) {
		logger.Fail("message is invalid or fake", append(args, "error", err)...)
		return
	}
	logger.Fail("failed to authenticate device", append(args, "error", err)...)
}
