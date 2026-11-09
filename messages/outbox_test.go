package messages

import (
	"errors"
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

type fakeSender struct {
	textTo         types.GhostID
	text           string
	textErr        error
	imageTo        types.GhostID
	imageData      []byte
	imageTtl       string
	reactionTo     types.GhostID
	reactionID     string
	reactionCode   string
	reactionToggle bool
	forwardIDs     []string
	forwardTo      []types.GhostID
}

func (f *fakeSender) SendText(text string, to types.GhostID) (string, error) {
	f.text, f.textTo = text, to
	return "msg-1", f.textErr
}

func (f *fakeSender) SendImage(data []byte, title string, to types.GhostID) {
	f.imageData, f.imageTtl, f.imageTo = data, title, to
}

func (f *fakeSender) SetReaction(msgID, code string, to types.GhostID) (string, error) {
	f.reactionID, f.reactionCode, f.reactionTo = msgID, code, to
	f.reactionToggle = false
	return "reaction-1", nil
}

func (f *fakeSender) ToggleReaction(msgID, code string, to types.GhostID) (string, error) {
	f.reactionID, f.reactionCode, f.reactionTo = msgID, code, to
	f.reactionToggle = true
	return "reaction-1", nil
}

func (f *fakeSender) Forward(ids []string, to []types.GhostID) {
	f.forwardIDs, f.forwardTo = ids, to
}

func TestOutboxSendsTextInEffect(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingText{To: "peer-1", Text: "hello"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if sender.text != "hello" || sender.textTo != "peer-1" {
		t.Fatalf("❌ SendText(%q, %q), want (hello, peer-1)", sender.text, sender.textTo)
	}
}

func TestOutboxSendsImageInEffect(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	data := []byte{1, 2, 3}
	eff := outbox.Update(OutgoingImage{To: "peer-1", Data: data, Title: "pic"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if sender.imageTo != "peer-1" || sender.imageTtl != "pic" || len(sender.imageData) != 3 {
		t.Fatalf("❌ SendImage(%q, %q, %v), want (peer-1, pic, 3 bytes)",
			sender.imageTo, sender.imageTtl, sender.imageData)
	}
}

func TestOutboxSendsReactionInEffect(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	msgID := "123e4567-e89b-12d3-a456-426614174001"
	eff := outbox.Update(OutgoingReaction{To: "peer-1", MsgID: msgID, Code: "heart"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if sender.reactionTo != "peer-1" || sender.reactionID != msgID || sender.reactionCode != "heart" {
		t.Fatalf("❌ SetReaction(%q, %q, %q), want (%q, heart, peer-1)",
			sender.reactionID, sender.reactionCode, sender.reactionTo, msgID)
	}
}

func TestOutboxTogglesReactionInEffect(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	msgID := "123e4567-e89b-12d3-a456-426614174001"
	eff := outbox.Update(OutgoingReaction{To: "peer-1", MsgID: msgID, Code: "heart", Toggle: true})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if !sender.reactionToggle || sender.reactionID != msgID || sender.reactionCode != "heart" || sender.reactionTo != "peer-1" {
		t.Fatalf("❌ ToggleReaction(%q, %q, %q), want (%q, heart, peer-1, true)",
			sender.reactionID, sender.reactionCode, sender.reactionTo, msgID)
	}
}

func TestOutboxForwardsInEffect(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingForward{
		IDs: []string{"id-1", "id-2"},
		To:  []types.GhostID{"peer-1", "peer-2"},
	})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	eff()

	if len(sender.forwardIDs) != 2 || sender.forwardIDs[0] != "id-1" {
		t.Fatalf("❌ Forward ids = %v, want [id-1 id-2]", sender.forwardIDs)
	}
	if len(sender.forwardTo) != 2 || sender.forwardTo[1] != "peer-2" {
		t.Fatalf("❌ Forward targets = %v, want [peer-1 peer-2]", sender.forwardTo)
	}
}

func TestOutboxRejectsNilSender(t *testing.T) {
	t.Parallel()
	if _, err := NewOutbox(nil); err == nil {
		t.Fatal("❌ expected an error for nil sender")
	}
}

func TestOutboxIgnoresUnknownMessages(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	if eff := outbox.Update("not an outgoing message"); eff != nil {
		t.Fatal("❌ expected no effect for unknown message types")
	}
}

func TestOutboxSwallowsSendError(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{textErr: errors.New("boom")}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingText{To: "peer-1", Text: "hello"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if result := eff(); result != nil {
		t.Fatalf("❌ effect result = %v, want nil (fire-and-forget)", result)
	}

	if sender.text != "hello" || sender.textTo != "peer-1" {
		t.Fatalf("❌ SendText(%q, %q), want (hello, peer-1)", sender.text, sender.textTo)
	}
}
