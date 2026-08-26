package sse

import (
	"testing"

	"github.com/1buran/ghost-messenger/ghost/node"
)

func TestNoticeModelRendersTechAndError(t *testing.T) {
	t.Parallel()
	model := NewNoticeModel()

	tech := model.Update(node.NoticeTech{Text: "boot"})
	if tech == nil {
		t.Fatal("❌ expected an effect for NoticeTech")
	}
	msg, ok := tech().(SSEMessage)
	if !ok || msg.Type != TechMsg {
		t.Fatalf("❌ effect result = %#v, want Tech SSEMessage", msg)
	}

	errEff := model.Update(node.NoticeError{Text: "boom"})
	if errEff == nil {
		t.Fatal("❌ expected an effect for NoticeError")
	}
	msg, ok = errEff().(SSEMessage)
	if !ok || msg.Type != ErroMsg {
		t.Fatalf("❌ effect result = %#v, want Error SSEMessage", msg)
	}

	if eff := model.Update("other"); eff != nil {
		t.Fatal("❌ expected no effect for unknown messages")
	}
}
