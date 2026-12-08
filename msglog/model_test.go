package msglog

import (
	"bytes"
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/protocol"
)

type fakeStore struct {
	event *protocol.GhostMessagesLog
	err   error
}

func (f *fakeStore) Append(event *protocol.GhostMessagesLog) error {
	f.event = event
	return f.err
}

func TestModelAppendsIncomingEvent(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	model, err := NewModel(store, "me")
	if err != nil {
		t.Fatal("❌", err)
	}
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")
	msg.OriginGen = 1
	msg.OriginSeq = 1
	in := &protocol.Incoming{Message: msg, Peer: peer.ID("peer-node"), Payload: []byte("payload"), Sign: []byte("signature")}

	eff := model.Update(in)
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if next := eff(); next != nil {
		t.Fatalf("❌ effect returned %v, want nil", next)
	}
	if store.event == nil {
		t.Fatal("❌ msglog entry was not appended")
	}
	if store.event.GetChatId() != "me:peer-1" ||
		store.event.GetDeviceId() != in.Peer.String() ||
		!bytes.Equal(store.event.GetPayload(), []byte("payload")) ||
		!bytes.Equal(store.event.GetSign(), []byte("signature")) {
		t.Fatalf("❌ event = %+v, want me:peer-1, %s, payload and signature", store.event, in.Peer)
	}
}

func TestModelIgnoresControlMessages(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	model, err := NewModel(store, "me")
	if err != nil {
		t.Fatal("❌", err)
	}
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_MEET_ACK, "ack")
	in := &protocol.Incoming{Message: msg, Peer: peer.ID("peer-node")}

	if eff := model.Update(in); eff != nil {
		t.Fatal("❌ expected no effect for an ACK")
	}
	if store.event != nil {
		t.Fatal("❌ ACK reached the msglog")
	}
}

func TestNewModelRejectsNil(t *testing.T) {
	t.Parallel()

	if _, err := NewModel(nil, "me"); err == nil {
		t.Fatal("❌ NewModel(nil) succeeded, want error")
	}
}
