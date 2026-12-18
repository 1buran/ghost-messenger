package domain

import (
	"regexp"
	"testing"
)

func TestIsReactionCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		code string
		want bool
	}{
		{code: "heart", want: true},
		{code: "thumbsup", want: true},
		{code: "heart_on_fire", want: true},
		{code: "❤️", want: false},
		{code: "hello", want: false},
		{code: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			t.Parallel()
			if got := IsReactionCode(tt.code); got != tt.want {
				t.Fatalf("❌ IsReactionCode(%q) = %v, want %v", tt.code, got, tt.want)
			}
		})
	}
}

func TestReactionByCode(t *testing.T) {
	t.Parallel()

	reaction, ok := ReactionByCode("heart")
	if !ok {
		t.Fatal("❌ heart is not in the palette")
	}
	if reaction.Emoji != "❤️" || reaction.Hint != "red heart" {
		t.Fatalf("❌ heart = %+v, want ❤️ red heart", reaction)
	}
}

func TestReactionEmojiFallback(t *testing.T) {
	t.Parallel()

	if got := ReactionEmoji("heart"); got != "❤️" {
		t.Fatalf("❌ ReactionEmoji(heart) = %q, want ❤️", got)
	}
	if got := ReactionEmoji("retired"); got != ":retired:" {
		t.Fatalf("❌ ReactionEmoji(retired) = %q, want :retired:", got)
	}
}

func TestReactionPalette(t *testing.T) {
	t.Parallel()

	codePattern := regexp.MustCompile(`^[a-z0-9_]+$`)
	seenCodes := make(map[string]bool)
	seenEmoji := make(map[string]bool)
	count := 0

	for _, group := range ReactionGroups {
		if group.Name == "" {
			t.Fatalf("❌ group without a name: %+v", group)
		}
		if len(group.Items) == 0 {
			t.Fatalf("❌ group %q has no items", group.Name)
		}

		for _, reaction := range group.Items {
			count++
			if !codePattern.MatchString(reaction.Code) {
				t.Fatalf("❌ invalid reaction code %q", reaction.Code)
			}
			if reaction.Emoji == "" || reaction.Hint == "" {
				t.Fatalf("❌ incomplete reaction: %+v", reaction)
			}
			if seenCodes[reaction.Code] {
				t.Fatalf("❌ duplicate reaction code %q", reaction.Code)
			}
			if seenEmoji[reaction.Emoji] {
				t.Fatalf("❌ duplicate reaction glyph %q", reaction.Emoji)
			}
			seenCodes[reaction.Code] = true
			seenEmoji[reaction.Emoji] = true
		}
	}

	if count == 0 {
		t.Fatal("❌ reaction palette is empty")
	}
	if len(reactionByCode) != count+len(quickOnly) {
		t.Fatalf("❌ lookup map has %d entries, want %d (duplicate code?)", len(reactionByCode), count+len(quickOnly))
	}
}

func TestDefaultQuickReactionCodes(t *testing.T) {
	t.Parallel()

	codes := DefaultQuickReactionCodes()
	if len(codes) != QuickReactionSlots {
		t.Fatalf("❌ DefaultQuickReactionCodes has %d items, want %d", len(codes), QuickReactionSlots)
	}

	codes[0] = "poop"
	if quickCodes[0] != "thumbsup" {
		t.Fatal("❌ DefaultQuickReactionCodes returned the backing slice, want a copy")
	}
}

func TestQuickPaletteContainsDefaults(t *testing.T) {
	t.Parallel()

	palette := make(map[string]bool)
	for _, group := range QuickPaletteGroups() {
		for _, reaction := range group.Items {
			palette[reaction.Code] = true
		}
	}
	for _, code := range DefaultQuickReactionCodes() {
		if !palette[code] {
			t.Fatalf("❌ default quick reaction %q is missing from the picker palette", code)
		}
	}
}

func TestQuickReactionsByCode(t *testing.T) {
	t.Parallel()

	reactions, err := QuickReactionsByCode(DefaultQuickReactionCodes())
	if err != nil {
		t.Fatal("❌", err)
	}
	if len(reactions) != QuickReactionSlots || reactions[0].Code != "thumbsup" {
		t.Fatalf("❌ QuickReactionsByCode = %+v, want the default quick row", reactions)
	}

	tests := map[string][]string{
		"too few":   DefaultQuickReactionCodes()[:QuickReactionSlots-1],
		"unknown":   append(DefaultQuickReactionCodes()[:QuickReactionSlots-1], "retired"),
		"duplicate": append(DefaultQuickReactionCodes()[:QuickReactionSlots-1], "thumbsup"),
	}
	for name, codes := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := QuickReactionsByCode(codes); err == nil {
				t.Fatalf("❌ QuickReactionsByCode(%v) succeeded, want error", codes)
			}
		})
	}
}

func TestQuickReactions(t *testing.T) {
	t.Parallel()

	want := []string{
		"thumbsup",
		"thumbsdown",
		"handshake",
		"writing_hand",
		"heart",
		"heart_on_fire",
		"hundred",
		"rocket",
	}
	if len(QuickReactions) != len(want) {
		t.Fatalf("❌ QuickReactions has %d items, want %d", len(QuickReactions), len(want))
	}
	for i, code := range want {
		if QuickReactions[i].Code != code {
			t.Fatalf("❌ QuickReactions[%d].Code = %q, want %q", i, QuickReactions[i].Code, code)
		}
		if !IsReactionCode(code) {
			t.Fatalf("❌ quick reaction %q is missing from the lookup map", code)
		}
	}
}

func TestQuickPaletteGroups(t *testing.T) {
	t.Parallel()

	groups := QuickPaletteGroups()
	if len(groups) != len(ReactionGroups)+1 {
		t.Fatalf("❌ QuickPaletteGroups has %d groups, want %d", len(groups), len(ReactionGroups)+1)
	}
	if groups[0].Name != "Common" || len(groups[0].Items) != len(quickOnly) {
		t.Fatalf("❌ first group = %+v, want the quick-only entries", groups[0])
	}

	for _, group := range groups {
		for _, reaction := range group.Items {
			if !IsReactionCode(reaction.Code) {
				t.Fatalf("❌ quick palette reaction %q is missing from the lookup map", reaction.Code)
			}
		}
	}
}
