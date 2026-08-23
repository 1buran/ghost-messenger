package messages

import (
	"fmt"
	"strings"
	"testing"

	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/types"
)

type fakeRoster struct {
	aliases map[types.GhostID]string
	rooms   []string
	specs   map[types.GhostID][]byte
}

func (f *fakeRoster) Alias(id types.GhostID) string {
	if alias, ok := f.aliases[id]; ok {
		return alias
	}
	return "ghost-" + string(id)
}
func (f *fakeRoster) SetAlias(id types.GhostID, alias string) { f.aliases[id] = alias }
func (f *fakeRoster) JoinRoom(room string)                    { f.rooms = append(f.rooms, room) }
func (f *fakeRoster) ExitRoom(room string)                    {}
func (f *fakeRoster) DeleteBotSpec(id types.GhostID)          {}
func (f *fakeRoster) UpdateBotSpec(id types.GhostID, bs64 []byte) {
	f.specs[id] = bs64
}

type fakeAcker struct {
	called bool
}

func (f *fakeAcker) SendAck(msgID string, to types.GhostID) error {
	f.called = true
	return nil
}

type fakeNotifier struct {
	recvFrom string
	recvText string
	meetText string
}

func (f *fakeNotifier) NotifyError(text string) {}
func (f *fakeNotifier) NotifyRecv(from string, text any, peer types.GhostID) {
	f.recvFrom, f.recvText = from, fmt.Sprint(text)
}
func (f *fakeNotifier) NotifyRecvHTML(from, text string, peer types.GhostID)     {}
func (f *fakeNotifier) NotifyImage(from, bs64, title string, peer types.GhostID) {}
func (f *fakeNotifier) NotifyMeet(text string)                                   { f.meetText = text }
func (f *fakeNotifier) NotifySubscribe(text string)                              {}
func (f *fakeNotifier) NotifyUnsubscribe(text string)                            {}
func (f *fakeNotifier) NotifyAck(messageID string)                               {}
func (f *fakeNotifier) NotifySpec(bs64 []byte)                                   {}
func (f *fakeNotifier) NotifyInfo(text string)                                   {}

const testUUID = "123e4567-e89b-12d3-a456-426614174000"

func TestRouterDispatchesTextToTextHandler(t *testing.T) {
	roster := &fakeRoster{aliases: map[types.GhostID]string{"peer-1": "Alice"}, specs: make(map[types.GhostID][]byte)}
	acker := &fakeAcker{}
	notifier := &fakeNotifier{}

	router, err := NewRouter(roster, acker, notifier)
	if err != nil {
		t.Fatal(err)
	}

	eff := router.Update(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_TEXT,
		Id:       testUUID,
		Text:     "<b>hi</b>\nline2",
		SenderId: "peer-1",
	})
	if eff == nil {
		t.Fatal("expected an effect")
	}
	eff()

	if notifier.recvFrom != "Alice" {
		t.Fatalf("recvFrom = %q, want Alice", notifier.recvFrom)
	}
	if !strings.Contains(notifier.recvText, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("recvText does not contain escaped text: %s", notifier.recvText)
	}
	if !acker.called {
		t.Fatal("ack was not sent")
	}
}

func TestRouterDispatchesMeetToMeetHandler(t *testing.T) {
	roster := &fakeRoster{aliases: map[types.GhostID]string{"peer-1": "old"}, specs: make(map[types.GhostID][]byte)}
	notifier := &fakeNotifier{}

	router, err := NewRouter(roster, &fakeAcker{}, notifier)
	if err != nil {
		t.Fatal(err)
	}

	eff := router.Update(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_MEET,
		Text:     "Alice",
		SenderId: "peer-1",
	})
	if eff == nil {
		t.Fatal("expected an effect")
	}
	eff()

	if roster.aliases["peer-1"] != "Alice" {
		t.Fatalf("alias = %q, want Alice", roster.aliases["peer-1"])
	}
	if !strings.Contains(notifier.meetText, "Alice") {
		t.Fatalf("meet notification = %q, want it to mention Alice", notifier.meetText)
	}
}
