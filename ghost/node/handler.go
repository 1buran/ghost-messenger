package node

import (
	"encoding/base64"
	"fmt"
	"html"
	"html/template"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/cache"
	"github.com/1buran/ghost-messenger/ghost/chat"
	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/microcosm-cc/bluemonday"
)

var Policy = bluemonday.StrictPolicy()

func GhostMessageStreamHandler(
	roster *contacts.Service,
	im chat.Service,
	kv *cache.Cache[string, string],
) func(s network.Stream) {
	return func(s network.Stream) {
		defer s.Close()

		msg, err := protocol.Read(s)
		if err != nil {
			sse.NotifyAboutError("read message from stream failed: " + err.Error())
			return
		}

		if !IsUUID(msg.Id) || !IsPeerID(msg.SenderId) {
			sse.NotifyAboutError(fmt.Sprintf(
				"🚫 Malformed packet from %s", s.Conn().RemotePeer()))
			return
		}

		// Get name of sender:
		short, ok := kv.Get(msg.SenderId)
		if !ok {
			short = contacts.PeerIDSuffix(msg.SenderId)
			kv.Set(msg.SenderId, short)
		}
		sender, ok := roster.Alias(msg.SenderId)
		if !ok { // indicator of first message from stranger
			roster.SetShort(msg.SenderId, short)
			sender = contacts.DefaultAlias(short)
			// save the default alias for a while...until the user change it
			roster.SetAlias(msg.SenderId, sender)
		}

		// Process messages depending on their type:

		switch msg.Type {
		case protocol.GhostMessage_MEET:
			if err := contacts.ValidateAlias(msg.Text); err == nil {
				name := strings.TrimSpace(Policy.Sanitize(msg.Text))
				roster.SetAlias(msg.SenderId, name)
				sse.NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", sender, name))
			}
		case protocol.GhostMessage_TEXT:
			// note: incoming text is not safe, you always must do EscapeString
			safeText := strings.ReplaceAll(html.EscapeString(msg.Text), "\n", "<br>")
			sse.NotifyAboutRecv(sender, template.HTML(safeText), short)
			im.SendAck(msg.SenderId, msg.Id)
		case protocol.GhostMessage_HTML:
			sse.NotifyAboutRecvHTML(sender, msg.Text, short) // sanitize inside notify
			im.SendAck(msg.SenderId, msg.Id)
		case protocol.GhostMessage_IMAGE:
			bs64 := base64.StdEncoding.EncodeToString(msg.Blob)
			// msg.Text contains image caption/title
			sse.NotifyAboutImage(sender, bs64, msg.Text, short)
			im.SendAck(msg.SenderId, msg.Id)
		case protocol.GhostMessage_SUBSCRIBE:
			if IsRoomName(msg.Text) {
				roster.JoinRoom(msg.Text)
				im.SendAck(msg.SenderId, msg.Id)
				sse.NotifyAboutSubscribe(fmt.Sprintf("you are subscribed to %s", msg.Text))
			}
		case protocol.GhostMessage_UNSUBSCRIBE:
			if IsRoomName(msg.Text) {
				roster.ExitRoom(msg.Text)
				roster.DeleteBotSpec(msg.SenderId)
				im.SendAck(msg.SenderId, msg.Id)
				sse.NotifyAboutUnsubscribe(fmt.Sprintf("you are unsubscribed from %s", msg.Text))
			}
		case protocol.GhostMessage_ACK:
			if IsUUID(msg.Text) {
				sse.NotifyAboutAck(msg.Text)
			}
		case protocol.GhostMessage_SPEC:
			if IsBase64(msg.Text) {
				decodedText, err := base64.StdEncoding.DecodeString(msg.Text)
				if err != nil {
					return
				}

				spec := Policy.SanitizeBytes(decodedText)
				if IsSpec(spec) {
					// encode back to base64, clean sanitized text:
					encoded := make([]byte, base64.StdEncoding.EncodedLen(len(spec)))
					base64.StdEncoding.Encode(encoded, spec)
					roster.UpdateBotSpec(msg.SenderId, encoded)

					sse.NotifyAboutSpec(encoded)
					sse.NotifyAboutInfo("received bot specification")
				}
			}
		}
	}
}
