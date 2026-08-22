package node

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"html/template"
	"strings"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/microcosm-cc/bluemonday"

	"github.com/1buran/ghost-messenger/ghost/cache"
	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/domain"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
)

var Policy = bluemonday.StrictPolicy()

func GhostMessageStreamHandler(
	roster *contacts.Service,
	im chat.Service,
	kv *cache.Cache[string, string], // todo: kv is unused here; either use it for dedup/seen message IDs or drop the parameter
) func(s network.Stream) {
	return func(s network.Stream) {
		defer func() { _ = s.Close() }()

		msg, err := protocol.Read(s, s.Conn().RemotePeer(), roster.PeerAddressMatch)
		if err != nil {
			if errors.Is(err, protocol.ErrVerificationFailed) ||
				errors.Is(err, protocol.ErrSenderIDMismatch) {
				sse.NotifyAboutError("❌ message is invalid or fake: " + err.Error())
				return
			}
			sse.NotifyAboutError("read message from stream failed: " + err.Error())
			return
		}

		if !domain.IsUUID(msg.GetId()) {
			sse.NotifyAboutError(fmt.Sprintf(
				"🚫 Malformed packet from %s", s.Conn().RemotePeer()))
			return
		}

		// Get sender alias:
		fromID := msg.SenderID()
		from := roster.Alias(fromID)

		// Process messages depending on their type:
		switch msg.GetType() {
		case protocol.GhostMessage_MEET:
			if err := domain.ValidateAlias(msg.GetText()); err == nil {
				name := strings.TrimSpace(Policy.Sanitize(msg.GetText()))
				roster.SetAlias(fromID, name)
				sse.NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", from, name))
			}
		case protocol.GhostMessage_TEXT:
			// note: incoming text is not safe, you always must do EscapeString
			safeText := strings.ReplaceAll(html.EscapeString(msg.GetText()), "\n", "<br>")
			sse.NotifyAboutRecv(from, template.HTML(safeText), fromID) //nolint:gosec // safeText is escaped with html.EscapeString
			_ = im.SendAck(msg.GetId(), fromID)
		case protocol.GhostMessage_HTML:
			sse.NotifyAboutRecvHTML(from, msg.GetText(), fromID) // sanitize inside notify
			_ = im.SendAck(msg.GetId(), fromID)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.GetBlob())
			// msg.Text contains image caption/title
			sse.NotifyAboutImage(from, bs64, msg.GetText(), fromID)
			_ = im.SendAck(msg.GetId(), fromID)
		case protocol.GhostMessage_SUBSCRIBE:
			if domain.IsRoomName(msg.GetText()) {
				roster.JoinRoom(msg.GetText())
				_ = im.SendAck(msg.GetId(), fromID)
				sse.NotifyAboutSubscribe("you are subscribed to " + msg.GetText())
			}
		case protocol.GhostMessage_UNSUBSCRIBE:
			if domain.IsRoomName(msg.GetText()) {
				roster.ExitRoom(msg.GetText())
				roster.DeleteBotSpec(fromID)
				_ = im.SendAck(msg.GetId(), fromID)
				sse.NotifyAboutUnsubscribe("you are unsubscribed from " + msg.GetText())
			}
		case protocol.GhostMessage_ACK:
			if domain.IsUUID(msg.GetText()) {
				sse.NotifyAboutAck(msg.GetText())
			}
		case protocol.GhostMessage_SPEC:
			if domain.IsBase64(msg.GetText()) {
				decodedText, err := base64.StdEncoding.DecodeString(msg.GetText())
				if err != nil {
					return
				}

				spec := Policy.SanitizeBytes(decodedText)
				if domain.IsSpec(spec) {
					// encode back to base64, clean sanitized text:
					encoded := make([]byte, base64.StdEncoding.EncodedLen(len(spec)))
					base64.StdEncoding.Encode(encoded, spec)
					roster.UpdateBotSpec(fromID, encoded)

					sse.NotifyAboutSpec(encoded)
					sse.NotifyAboutInfo("received bot specification")
				}
			}
		}
	}
}
