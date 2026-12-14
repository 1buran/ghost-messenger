package messages

import (
	"errors"
	"strconv"
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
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
	deleteID       string
	deleteTo       types.GhostID
	deleteOpID     string
	editID         string
	editTo         types.GhostID
	editPayload    *protocol.GhostMessage
	editOpID       string
	forwardIDs     []string
	forwardTo      []types.GhostID
	quickMsgID     string
	quickText      string
	quickTo        types.GhostID
	quickSaved     []SavedMessage

	fileID      string
	fileDesc    *protocol.GhostFileTransfer
	fileCaption string
	fileTo      types.GhostID

	botFrame *protocol.GhostBot
	botTo    types.GhostID
	botErr   error
}

func (f *fakeSender) SaveText(text string, to types.GhostID) (string, error) {
	f.text, f.textTo = text, to
	return "msg-1", f.textErr
}

func (f *fakeSender) SaveImage(data []byte, title string, to types.GhostID) (string, error) {
	f.imageData, f.imageTtl, f.imageTo = data, title, to
	return "msg-2", nil
}

func (f *fakeSender) SaveFile(
	id string,
	desc *protocol.GhostFileTransfer,
	caption string,
	to types.GhostID,
) (string, error) {
	f.fileID, f.fileDesc, f.fileCaption, f.fileTo = id, desc, caption, to
	return id, nil
}

func (f *fakeSender) DeleteMessage(msgID string, to types.GhostID) (string, error) {
	f.deleteID, f.deleteTo = msgID, to
	return f.deleteOpID, nil
}

func (f *fakeSender) EditMessage(msgID string, payload *protocol.GhostMessage, to types.GhostID) (string, error) {
	f.editID, f.editPayload, f.editTo = msgID, payload, to
	return f.editOpID, nil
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

func (f *fakeSender) SaveForward(ids []string, to []types.GhostID) []SavedMessage {
	f.forwardIDs, f.forwardTo = ids, to
	saved := make([]SavedMessage, 0, len(to))
	for i, target := range to {
		saved = append(saved, SavedMessage{Peer: target, ID: "fwd-" + strconv.Itoa(i+1)})
	}
	return saved
}

func (f *fakeSender) SaveQuickForward(msgID, text string, to types.GhostID) []SavedMessage {
	f.quickMsgID, f.quickText, f.quickTo = msgID, text, to
	return f.quickSaved
}

func (f *fakeSender) SendBotFrame(frame *protocol.GhostBot, to types.GhostID) error {
	f.botFrame, f.botTo = frame, to
	return f.botErr
}

func TestOutboxSavesTextAndSignals(t *testing.T) {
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
	result := eff()

	if sender.text != "hello" || sender.textTo != "peer-1" {
		t.Fatalf("❌ SaveText(%q, %q), want (hello, peer-1)", sender.text, sender.textTo)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "msg-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: msg-1}", result)
	}
}

func TestOutboxSavesImageAndSignals(t *testing.T) {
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
	result := eff()

	if sender.imageTo != "peer-1" || sender.imageTtl != "pic" || len(sender.imageData) != 3 {
		t.Fatalf("❌ SaveImage(%q, %q, %v), want (peer-1, pic, 3 bytes)",
			sender.imageTo, sender.imageTtl, sender.imageData)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "msg-2" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: msg-2}", result)
	}
}

func TestOutboxSavesFileAndSignals(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	desc := &protocol.GhostFileTransfer{Name: "film.mkv", Size: 10, Mime: "video/x-matroska"}
	eff := outbox.Update(OutgoingFile{To: "peer-1", ID: "file-1", Descriptor: desc, Caption: "the film"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	result := eff()

	if sender.fileID != "file-1" || sender.fileDesc != desc ||
		sender.fileCaption != "the film" || sender.fileTo != "peer-1" {
		t.Fatalf("❌ SaveFile = (%q, %+v, %q, %q), want (file-1, descriptor, the film, peer-1)",
			sender.fileID, sender.fileDesc, sender.fileCaption, sender.fileTo)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "file-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: file-1}", result)
	}
}

func TestOutboxQueuesReactionAndSignals(t *testing.T) {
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
	result := eff()

	if sender.reactionTo != "peer-1" || sender.reactionID != msgID || sender.reactionCode != "heart" {
		t.Fatalf("❌ SetReaction(%q, %q, %q), want (%q, heart, peer-1)",
			sender.reactionID, sender.reactionCode, sender.reactionTo, msgID)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "reaction-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: reaction-1}", result)
	}
}

func TestOutboxQueuesToggledReaction(t *testing.T) {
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
	result := eff()

	if !sender.reactionToggle || sender.reactionID != msgID || sender.reactionCode != "heart" || sender.reactionTo != "peer-1" {
		t.Fatalf("❌ ToggleReaction(%q, %q, %q), want (%q, heart, peer-1, true)",
			sender.reactionID, sender.reactionCode, sender.reactionTo, msgID)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "reaction-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: reaction-1}", result)
	}
}

func TestOutboxSavesForwardAndSignals(t *testing.T) {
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
	result := eff()

	if len(sender.forwardIDs) != 2 || sender.forwardIDs[0] != "id-1" {
		t.Fatalf("❌ Forward ids = %v, want [id-1 id-2]", sender.forwardIDs)
	}
	if len(sender.forwardTo) != 2 || sender.forwardTo[1] != "peer-2" {
		t.Fatalf("❌ Forward targets = %v, want [peer-1 peer-2]", sender.forwardTo)
	}
	signal, ok := result.(MessagesQueued)
	if !ok || len(signal.Messages) != 2 ||
		signal.Messages[0].ID != "fwd-1" || signal.Messages[1].ID != "fwd-2" {
		t.Fatalf("❌ signal = %#v, want MessagesQueued{[fwd-1 fwd-2]}", result)
	}
}

func TestOutboxSavesQuickForwardAndSignals(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{quickSaved: []SavedMessage{
		{Peer: "peer-1", ID: "fwd-1"},
		{Peer: "peer-1", ID: "msg-1"},
	}}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingQuickForward{MsgID: "source-1", To: "peer-1", Text: "comment"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	result := eff()

	if sender.quickMsgID != "source-1" || sender.quickText != "comment" || sender.quickTo != "peer-1" {
		t.Fatalf("❌ SaveQuickForward = (%q, %q, %q), want (source-1, comment, peer-1)",
			sender.quickMsgID, sender.quickText, sender.quickTo)
	}
	signal, ok := result.(MessagesQueued)
	if !ok || len(signal.Messages) != 2 ||
		signal.Messages[0].ID != "fwd-1" || signal.Messages[1].ID != "msg-1" {
		t.Fatalf("❌ signal = %#v, want MessagesQueued{[fwd-1 msg-1]}", result)
	}
}

func TestOutboxQueuesDeletionAndSignals(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{deleteOpID: "delete-1"}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingDelete{To: "peer-1", MsgID: "msg-1"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	result := eff()

	if sender.deleteID != "msg-1" || sender.deleteTo != "peer-1" {
		t.Fatalf("❌ DeleteMessage(%q, %q), want (msg-1, peer-1)", sender.deleteID, sender.deleteTo)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "delete-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: delete-1}", result)
	}
}

func TestOutboxStaysSilentForLocalDeletion(t *testing.T) {
	t.Parallel()

	outbox, err := NewOutbox(&fakeSender{})
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := outbox.Update(OutgoingDelete{To: "peer-1", MsgID: "msg-1"})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if result := eff(); result != nil {
		t.Fatalf("❌ effect result = %#v, want nil for a local-only deletion", result)
	}
}

func TestOutboxQueuesEditAndSignals(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{editOpID: "edit-1"}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	payload := &protocol.GhostMessage{Type: protocol.GhostMessage_TEXT, Text: "fixed"}
	eff := outbox.Update(OutgoingEdit{To: "peer-1", MsgID: "msg-1", Payload: payload})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	result := eff()

	if sender.editID != "msg-1" || sender.editTo != "peer-1" || sender.editPayload != payload {
		t.Fatalf("❌ EditMessage(%q, %+v, %q), want (msg-1, %+v, peer-1)",
			sender.editID, sender.editPayload, sender.editTo, payload)
	}
	signal, ok := result.(MessageQueued)
	if !ok || signal.ID != "edit-1" {
		t.Fatalf("❌ signal = %#v, want MessageQueued{ID: edit-1}", result)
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
	outbox, err := NewOutbox(&fakeSender{})
	if err != nil {
		t.Fatal("❌", err)
	}

	if eff := outbox.Update("not an outgoing message"); eff != nil {
		t.Fatal("❌ expected no effect for unknown message types")
	}
}

func TestOutboxDoesNotSignalOnSaveError(t *testing.T) {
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
		t.Fatalf("❌ effect result = %#v, want nil", result)
	}

	if sender.text != "hello" || sender.textTo != "peer-1" {
		t.Fatalf("❌ SaveText(%q, %q), want (hello, peer-1)", sender.text, sender.textTo)
	}
}

func TestOutboxSendsBotFrame(t *testing.T) {
	t.Parallel()
	sender := &fakeSender{}
	outbox, err := NewOutbox(sender)
	if err != nil {
		t.Fatal("❌", err)
	}

	frame := &protocol.GhostBot{Type: protocol.GhostBot_START}
	eff := outbox.Update(OutgoingBotFrame{To: "peer-1", Frame: frame})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if result := eff(); result != nil {
		t.Fatalf("❌ effect result = %#v, want nil: a bot frame is fire-and-forget", result)
	}
	if sender.botTo != "peer-1" || sender.botFrame != frame {
		t.Fatalf("❌ SendBotFrame(%+v, %q), want the START frame for peer-1",
			sender.botFrame, sender.botTo)
	}
}
