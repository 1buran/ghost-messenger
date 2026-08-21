package bot

import (
	"bytes"
	"encoding/base64"

	"github.com/1buran/ghost-messenger/ghost/types"
)

// Expose chat API sender and custom bot senders:
func (b *Bot) SendMessage(msg string, to types.GhostID) (string, error) {
	return b.im.SendText(msg, to)
}

func (b *Bot) SendAck(msgID string, to types.GhostID) error {
	return b.im.SendAck(msgID, to)
}

func (b *Bot) SendHTML(html string, to types.GhostID) (string, error) {
	return b.im.SendRawHTML(html, to)
}

func (b *Bot) SendManifest(to types.GhostID) {
	var manifest bytes.Buffer
	manifest.Grow(512)

	_ = Templates.ExecuteTemplate(&manifest, "commands.txt", b.handlersTemplateContext())

	encoded := base64.StdEncoding.EncodeToString(manifest.Bytes())
	b.im.SendBotManifest(encoded, to)
	Log("Spec", "Sent (Base64) to %s", to)
}
