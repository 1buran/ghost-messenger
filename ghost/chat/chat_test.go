package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/ghost/logging"
	"github.com/1buran/ghost-messenger/ghost/protocol"
	"github.com/1buran/ghost-messenger/ghost/types"
)

type fakeChannel struct {
	msg *protocol.GhostMessage
	to  types.PeerID
	err error
}

func (f *fakeChannel) Send(_ context.Context, msg *protocol.GhostMessage, to types.PeerID) error {
	f.msg, f.to = msg, to
	return f.err
}

type fakeRepo struct {
	peer  types.PeerID
	alias string
}

func (f *fakeRepo) PeerID(types.GhostID) types.PeerID { return f.peer }
func (f *fakeRepo) Alias(types.GhostID) string        { return f.alias }

type fakeNotifier struct {
	sendID    string
	sendText  any
	sendTo    types.GhostID
	sendAlias string

	imageID    string
	imageBs64  string
	imageTitle string
	imageTo    types.GhostID
	imageAlias string

	alertText string
}

func (f *fakeNotifier) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	f.sendID, f.sendText, f.sendTo, f.sendAlias = msgID, text, to, alias
}

func (f *fakeNotifier) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	f.imageID, f.imageBs64, f.imageTitle, f.imageTo, f.imageAlias = msgID, bs64, title, to, alias
}

func (f *fakeNotifier) NotifyAlert(text string) { f.alertText = text }

func newTestService() (Service, *fakeChannel, *fakeRepo, *fakeNotifier) {
	channel := &fakeChannel{}
	repo := &fakeRepo{peer: "peer-1", alias: "Alice"}
	notify := &fakeNotifier{}
	svc := NewService("me", "Me", channel, repo, time.Second, notify)
	return svc, channel, repo, notify
}

func TestServiceSendText(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify := newTestService()

	id, err := svc.SendText("<b>hi</b>\nline2", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if id == "" {
		t.Fatal("❌ SendText returned an empty message ID")
	}
	if channel.to != "peer-1" {
		t.Fatalf("❌ channel.to = %q, want peer-1", channel.to)
	}
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_TEXT {
		t.Fatalf("❌ channel.msg = %v, want a TEXT message", channel.msg)
	}
	if got := channel.msg.GetText(); got != "<b>hi</b>\nline2" {
		t.Fatalf("❌ channel message text = %q, want the original text", got)
	}
	if got := fmt.Sprint(notify.sendText); !strings.Contains(got, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("❌ NotifySend text = %s, want escaped text", got)
	}
	if notify.sendTo != "ghost-1" || notify.sendAlias != "Alice" {
		t.Fatalf("❌ NotifySend(%q, %q), want (ghost-1, Alice)", notify.sendTo, notify.sendAlias)
	}
}

func TestServiceSendRawHTML(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify := newTestService()

	_, err := svc.SendRawHTML("<b>hi</b>\n<b>there</b>", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_HTML {
		t.Fatalf("❌ channel.msg = %v, want an HTML message", channel.msg)
	}
	if got := channel.msg.GetText(); strings.Contains(got, "\n") {
		t.Fatalf("❌ channel message text contains a newline: %q", got)
	}
	if got := fmt.Sprint(notify.sendText); got != "<b>hi</b><b>there</b>" {
		t.Fatalf("❌ NotifySend text = %s, want newlines removed", got)
	}
}

func TestServiceSendImage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify := newTestService()

	svc.SendImage([]byte{1, 2, 3}, "pic", "ghost-1")

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_IMAGE {
		t.Fatalf("❌ channel.msg = %v, want an IMAGE message", channel.msg)
	}
	if len(channel.msg.GetBlob()) != 3 {
		t.Fatalf("❌ blob length = %d, want 3", len(channel.msg.GetBlob()))
	}
	if notify.imageBs64 != "AQID" || notify.imageTitle != "pic" || notify.imageTo != "ghost-1" {
		t.Fatalf("❌ NotifySendImage(%q, %q, %q), want (AQID, pic, ghost-1)",
			notify.imageBs64, notify.imageTitle, notify.imageTo)
	}
}

func TestServiceControlMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		call     func(Service, *fakeChannel) (string, error)
		wantType protocol.GhostMessage_Type
		wantText string
	}{
		{
			name: "meet",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendMeet("Alice", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_MEET,
			wantText: "Alice",
		},
		{
			name: "bot manifest",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendBotManifest("bWFuaWZlc3Q=", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_SPEC,
			wantText: "bWFuaWZlc3Q=",
		},
		{
			name: "subscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendSubscribe("ghost-room-test", "ghost-1")
			},
			wantType: protocol.GhostMessage_SUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "unsubscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendUnsubscribe("ghost-room-test", "ghost-1"), nil
			},
			wantType: protocol.GhostMessage_UNSUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "ack",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendAck("msg-1", "ghost-1")
			},
			wantType: protocol.GhostMessage_ACK,
			wantText: "msg-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, _ := newTestService()

			_, err := tt.call(svc, channel)
			if err != nil {
				t.Fatal("❌", err)
			}
			if channel.msg == nil || channel.msg.GetType() != tt.wantType {
				t.Fatalf("❌ channel.msg type = %v, want %v", channel.msg.GetType(), tt.wantType)
			}
			if got := channel.msg.GetText(); got != tt.wantText {
				t.Fatalf("❌ channel message text = %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestServiceSendFailureAlerts(t *testing.T) {
	t.Parallel()

	var (
		mu     sync.Mutex
		frames []string
	)
	logging.SetSink(func(_ slog.Level, text string) {
		mu.Lock()
		defer mu.Unlock()
		frames = append(frames, text)
	})
	t.Cleanup(func() { logging.SetSink(nil) })

	tests := []struct {
		name      string
		err       error
		wantAlert string
	}{
		{name: "wrapped error", err: fmt.Errorf("❌ send failed: %w", errors.New("boom")), wantAlert: "boom"},
		{name: "plain error", err: errors.New("boom"), wantAlert: "boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, notify := newTestService()
			channel.err = tt.err

			_, err := svc.SendText("hello", "ghost-1")
			if err == nil {
				t.Fatal("❌ SendText succeeded, want error")
			}
			if notify.alertText != tt.wantAlert {
				t.Fatalf("❌ NotifyAlert(%q), want %q", notify.alertText, tt.wantAlert)
			}

			mu.Lock()
			defer mu.Unlock()
			var logged bool
			for _, frame := range frames {
				if strings.Contains(frame, "✕ failed to send message") &&
					strings.Contains(frame, tt.err.Error()) {
					logged = true
				}
			}
			if !logged {
				t.Fatalf("❌ no failure log frame, frames = %q", frames)
			}
		})
	}
}
