package messages

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
)

const (
	// maxForwardContent bounds the inner message carried by a forward. The
	// client uploads images up to 5 MiB, so 8 MiB leaves room for the envelope
	// and still keeps a malicious peer from nesting an unbounded body.
	maxForwardContent = 8 << 20
	// forwardNoteLimit is how many runes of the attribution line are kept.
	forwardNoteLimit = 200
)

// ForwardInner decodes and validates the content of a forwarded message. Only
// the renderable types are accepted; a nested FORWARD is rejected, so a
// malicious peer cannot build a recursive envelope.
func ForwardInner(blob []byte) (*protocol.GhostMessage, error) {
	switch {
	case len(blob) == 0:
		return nil, errors.New("forward content is empty")
	case len(blob) > maxForwardContent:
		return nil, fmt.Errorf("forward content is too large: %d bytes", len(blob))
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(blob, inner); err != nil {
		return nil, fmt.Errorf("failed to unmarshal forward content: %w", err)
	}
	if err := validInner(inner); err != nil {
		return nil, err
	}
	return inner, nil
}

// ForwardContent returns the content-only message to put into a forward and
// the attribution line to preserve. A forward is flattened: its inner content
// is reused, and its note is kept, so re-forwarding never nests FORWARD inside
// FORWARD. For a regular message the returned note is empty and the caller
// builds one from the message author.
func ForwardContent(src *protocol.GhostMessage) (*protocol.GhostMessage, string, error) {
	switch src.GetType() {
	case protocol.GhostMessage_FORWARD:
		inner, err := ForwardInner(src.GetBlob())
		if err != nil {
			return nil, "", err
		}
		return contentOnly(inner), NormalizeForwardNote(src.GetText()), nil
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML, protocol.GhostMessage_IMAGE:
		inner := contentOnly(src)
		if err := validInner(inner); err != nil {
			return nil, "", err
		}
		return inner, "", nil
	default:
		return nil, "", fmt.Errorf("message type %s cannot be forwarded", src.GetType())
	}
}

// validInner reports whether inner can be rendered without a nested envelope.
func validInner(inner *protocol.GhostMessage) error {
	switch inner.GetType() {
	case protocol.GhostMessage_TEXT, protocol.GhostMessage_HTML:
		if strings.TrimSpace(inner.GetText()) == "" {
			return errors.New("forward content text is empty")
		}
	case protocol.GhostMessage_IMAGE:
		if len(inner.GetBlob()) == 0 {
			return errors.New("forward content image is empty")
		}
	default:
		return fmt.Errorf("unsupported forward content type %s", inner.GetType())
	}
	return nil
}

// ForwardPayload marshals the content-only inner message.
func ForwardPayload(inner *protocol.GhostMessage) ([]byte, error) {
	if inner == nil {
		return nil, errors.New("forward content is nil")
	}
	payload, err := proto.Marshal(inner)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal forward content: %w", err)
	}
	return payload, nil
}

// ForwardNote builds the attribution line shown above a forwarded message. It
// is display-only: the sender is a local alias, not a proof of authorship.
func ForwardNote(alias string, timestamp int64) string {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		alias = "unknown"
	}

	note := "Forwarded from " + alias
	if timestamp > 0 {
		note += " · " + time.Unix(timestamp, 0).Format("15:04")
	}
	return NormalizeForwardNote(note)
}

// NormalizeForwardNote makes an attribution line a single bounded string.
func NormalizeForwardNote(note string) string {
	note = strings.Join(strings.Fields(note), " ")
	runes := []rune(note)
	if len(runes) > forwardNoteLimit {
		return strings.TrimSpace(string(runes[:forwardNoteLimit])) + "…"
	}
	return note
}

// contentOnly strips every field except the rendered content: the original ID,
// sender and timestamp must not travel inside a forward.
func contentOnly(src *protocol.GhostMessage) *protocol.GhostMessage {
	return &protocol.GhostMessage{
		Type: src.GetType(),
		Text: src.GetText(),
		Blob: src.GetBlob(),
	}
}
