package messages

import (
	"testing"

	"github.com/1buran/ghost-messenger/ghost/types"
)

type fakeSender struct {
	textTo    types.GhostID
	text      string
	imageTo   types.GhostID
	imageData []byte
	imageTtl  string
}

func (f *fakeSender) SendText(text string, to types.GhostID) (string, error) {
	f.text, f.textTo = text, to
	return "msg-1", nil
}

func (f *fakeSender) SendImage(data []byte, title string, to types.GhostID) {
	f.imageData, f.imageTtl, f.imageTo = data, title, to
}

func TestOutboxSendsTextInEffect(t *testing.T) {
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal(err)
	}

	eff := outbox.Update(OutgoingText{To: "peer-1", Text: "hello"})
	if eff == nil {
		t.Fatal("expected an effect")
	}
	eff()

	if sender.text != "hello" || sender.textTo != "peer-1" {
		t.Fatalf("SendText(%q, %q), want (hello, peer-1)", sender.text, sender.textTo)
	}
}

func TestOutboxSendsImageInEffect(t *testing.T) {
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal(err)
	}

	data := []byte{1, 2, 3}
	eff := outbox.Update(OutgoingImage{To: "peer-1", Data: data, Title: "pic"})
	if eff == nil {
		t.Fatal("expected an effect")
	}
	eff()

	if sender.imageTo != "peer-1" || sender.imageTtl != "pic" || len(sender.imageData) != 3 {
		t.Fatalf("SendImage(%q, %q, %v), want (peer-1, pic, 3 bytes)",
			sender.imageTo, sender.imageTtl, sender.imageData)
	}
}

func TestOutboxRejectsNilSender(t *testing.T) {
	if _, err := NewOutbox(nil); err == nil {
		t.Fatal("expected an error for nil sender")
	}
}
