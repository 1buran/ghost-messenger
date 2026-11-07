package ui

import (
	"bytes"
	"testing"
)

func TestTagsPanel(t *testing.T) {
	t.Parallel()

	panel := TagsPanel("ghost-1", "Alice", []string{"Gym", "a&b"})

	for _, want := range [][]byte{
		[]byte("Alice"),
		[]byte(`hx-put="/contacts/tags/ghost-1"`),
		[]byte(`hx-target="#contact-tags-panel"`),
		[]byte(`hx-sync="#tags-dialog:replace"`),
		[]byte(`>Gym<`),
		[]byte(`hx-delete="/contacts/tags/ghost-1?tag=Gym"`),
		[]byte(`tag=a%26b`),
	} {
		if !bytes.Contains(panel, want) {
			t.Fatalf("❌ TagsPanel() does not contain %q:\n%s", want, panel)
		}
	}
}

func TestTagsPanelEmpty(t *testing.T) {
	t.Parallel()

	panel := TagsPanel("ghost-1", "Alice", nil)
	if !bytes.Contains(panel, []byte("No tags yet.")) {
		t.Fatalf("❌ TagsPanel() does not contain the empty state:\n%s", panel)
	}
}
