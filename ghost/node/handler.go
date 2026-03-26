package node

import (
	"fmt"
	"html"
	"strings"

	"github.com/1buran/ghost-messenger/ghost/contacts"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/sse"
	"github.com/libp2p/go-libp2p/core/network"
)

func GhostMessageStreamHandler(roster *contacts.Service) func(s network.Stream) {
	return func(s network.Stream) {
		defer s.Close()

		msg, err := protocol.Read(s)
		if err != nil {
			sse.NotifyAboutError("read message from stream failed: " + err.Error())
			return
		}

		// Get name of sender:
		sender, ok := roster.Alias(msg.SenderId)
		if !ok { // indicator of first message from stranger
			short := contacts.PeerIDSuffix(msg.SenderId)
			roster.SetShort(msg.SenderId, short)

			sender = contacts.DefaultAlias(short)
			// save the default alias for a while...until the user change it
			roster.SetAlias(msg.SenderId, sender)
		}

		// Process messages depending on their type:
		switch msg.Type {
		case protocol.GhostMessage_MEET:
			// no validation needed cos this is internal channel,
			// the MEET message has sent ONLY after passed validation
			roster.SetAlias(msg.SenderId, msg.Content)
			sse.NotifyAboutMeet(fmt.Sprintf("%s changed name to %s", sender, msg.Content))
		case protocol.GhostMessage_CHAT:
			safeText := strings.ReplaceAll(html.EscapeString(msg.Content), "\n", "<br>")
			sse.NotifyAboutRecv(sender, safeText)
		}
	}
}
