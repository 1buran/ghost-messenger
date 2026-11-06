package messages

import (
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
)

func newTestStatusModel(t *testing.T) (*StatusModel, *fakeStore) {
	t.Helper()

	rec := &fakeStore{}
	model, err := NewStatusModel(rec)
	if err != nil {
		t.Fatal("❌", err)
	}
	return model, rec
}

func TestStatusModelMarksDelivered(t *testing.T) {
	t.Parallel()

	model, rec := newTestStatusModel(t)
	eff := model.Update(&protocol.Incoming{Message: &protocol.GhostMessage{
		Type:     protocol.GhostMessage_ACK,
		Id:       testUUID,
		Text:     testUUID,
		SenderId: "peer-1",
	}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if got := rec.statuses[testUUID]; got != Delivered {
		t.Fatalf("❌ acknowledged message status = %v, want Delivered", got)
	}
}

func TestStatusModelKeepsReceivedStatus(t *testing.T) {
	t.Parallel()

	model, rec := newTestStatusModel(t)
	rec.statuses = map[string]Status{testUUID: Received}

	eff := model.Update(&protocol.Incoming{Message: &protocol.GhostMessage{
		Type:     protocol.GhostMessage_ACK,
		Id:       testUUID,
		Text:     testUUID,
		SenderId: "peer-1",
	}})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if got := rec.statuses[testUUID]; got != Received {
		t.Fatalf("❌ acknowledged message status = %v, want Received", got)
	}
}

func TestStatusModelIgnoresInvalidID(t *testing.T) {
	t.Parallel()

	model, rec := newTestStatusModel(t)
	if eff := model.Update(&protocol.Incoming{Message: &protocol.GhostMessage{
		Type:     protocol.GhostMessage_ACK,
		Text:     "not-a-uuid",
		SenderId: "peer-1",
	}}); eff != nil {
		t.Fatal("❌ expected no effect for an invalid ACK")
	}
	if len(rec.statuses) != 0 {
		t.Fatal("❌ unexpected status update")
	}
}

func TestStatusModelIgnoresOtherMessages(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE,
		protocol.GhostMessage_MEET_UPDATE,
		protocol.GhostMessage_SPEC,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			model, rec := newTestStatusModel(t)
			if eff := model.Update(&protocol.Incoming{Message: &protocol.GhostMessage{
				Type:     typ,
				Id:       testUUID,
				SenderId: "peer-1",
			}}); eff != nil {
				t.Fatal("❌ expected no effect")
			}
			if len(rec.statuses) != 0 {
				t.Fatal("❌ unexpected status update")
			}
		})
	}
}

func TestNewStatusModelRejectsNil(t *testing.T) {
	t.Parallel()

	if _, err := NewStatusModel(nil); err == nil {
		t.Fatal("❌ NewStatusModel(nil) succeeded, want error")
	}
}
