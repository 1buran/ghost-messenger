package ui

import "github.com/1buran/ghost-messenger/types"

// TagsPanel renders the editable tag panel of a contact.
func TagsPanel(id types.GhostID, alias string, tags []string) []byte {
	return renderTemplate("contact-tags-panel", struct {
		ID    types.GhostID
		Alias string
		Tags  []string
	}{ID: id, Alias: alias, Tags: tags})
}
