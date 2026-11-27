package ghost

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

func TestTruncateDeviceName(t *testing.T) {
	t.Parallel()

	if got := truncateDeviceName("  Pixel 7  "); got != "Pixel 7" {
		t.Fatalf("❌ truncateDeviceName() = %q, want Pixel 7", got)
	}

	long := strings.Repeat("я", identity.MaxDeviceName)
	got := truncateDeviceName(long)
	if len(got) > identity.MaxDeviceName {
		t.Fatalf("❌ truncateDeviceName() length = %d, want <= %d", len(got), identity.MaxDeviceName)
	}
	if !utf8.ValidString(got) {
		t.Fatal("❌ truncateDeviceName() returned invalid UTF-8")
	}
}

func TestFallbackDeviceName(t *testing.T) {
	t.Parallel()

	name := fallbackDeviceName("peer-1")
	parts := strings.Split(name, " ")
	if len(parts) != 2 {
		t.Fatalf("❌ fallbackDeviceName() = %q, want two parts", name)
	}
	if len(parts[1]) != 6 {
		t.Fatalf("❌ fallback suffix = %q, want 6 characters", parts[1])
	}
	wantSuffix := string(types.ShortID("peer-1"))[:6]
	if parts[1] != wantSuffix {
		t.Fatalf("❌ fallback suffix = %q, want %q", parts[1], wantSuffix)
	}
}
