package domain

import (
	"testing"

	"github.com/1buran/ghost-messenger/types"
)

func TestDirectChatID(t *testing.T) {
	t.Parallel()

	a := types.GhostID("account-a")
	b := types.GhostID("account-b")
	want := types.GhostID("account-a:account-b")
	if got := DirectChatID(a, b); got != want {
		t.Fatalf("❌ DirectChatID(a, b) = %q, want %q", got, want)
	}
	if got := DirectChatID(b, a); got != want {
		t.Fatalf("❌ DirectChatID(b, a) = %q, want %q", got, want)
	}
	if got := DirectChatID("", b); got != "" {
		t.Fatalf("❌ DirectChatID(empty, b) = %q, want empty", got)
	}
}

func TestDirectChatAccounts(t *testing.T) {
	t.Parallel()

	a, b, ok := DirectChatAccounts("account-a:account-b")
	if !ok || a != "account-a" || b != "account-b" {
		t.Fatalf("❌ DirectChatAccounts = (%q, %q, %v), want account-a, account-b, true", a, b, ok)
	}
	for _, chat := range []types.GhostID{
		"",
		"account-b:account-a",
		"account-a",
		"account-a:account-a",
		":account-b",
		"account-a:account-b:extra",
	} {
		if _, _, ok := DirectChatAccounts(chat); ok {
			t.Fatalf("❌ DirectChatAccounts(%q) succeeded, want failure", chat)
		}
	}
}
