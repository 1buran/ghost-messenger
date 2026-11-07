package handlers

import (
	"net/http"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/types"
)

// ContactTagger lists and edits the tags of a saved contact.
type ContactTagger interface {
	Saved(id types.GhostID) bool
	Alias(id types.GhostID) string
	Tags(id types.GhostID) ([]string, error)
	AddTag(id types.GhostID, tag string) error
	DeleteTag(id types.GhostID, tag string) error
}

// TagsPanelRenderer renders the editable tag panel of a contact.
type TagsPanelRenderer func(id types.GhostID, alias string, tags []string) []byte

// ContactTags serves GET /contacts/tags/{id} and renders the editable tag
// panel. AddContactTag and RemoveContactTag handle the mutations of the same
// path.
func ContactTags(tagger ContactTagger, render TagsPanelRenderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		id, ok := contactTagsID(w, r, tagger)
		if !ok {
			return
		}
		writeTagsPanel(w, http.StatusOK, tagger, render, id)
	}
}

// AddContactTag serves PUT /contacts/tags/{id}: it adds the "tag" form field
// and redraws the panel with 201. The contact rows also show the tags, so the
// response sets HX-Trigger: contactsChanged to refresh #peer-list.
func AddContactTag(tagger ContactTagger, render TagsPanelRenderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		id, ok := contactTagsID(w, r, tagger)
		if !ok {
			return
		}
		tag, ok := tagFromForm(w, r)
		if !ok {
			return
		}
		if err := tagger.AddTag(id, tag); err != nil {
			http.Error(w, "failed to add the tag", http.StatusInternalServerError)
			return
		}

		w.Header().Set("HX-Trigger", "contactsChanged")
		writeTagsPanel(w, http.StatusCreated, tagger, render, id)
	}
}

// RemoveContactTag serves DELETE /contacts/tags/{id}: it removes the "tag"
// query parameter and redraws the panel with 200. The tag is passed in the
// query because a DELETE body is legal but some clients and proxies drop it.
// The contact rows also show the tags, so the response sets HX-Trigger:
// contactsChanged to refresh #peer-list.
func RemoveContactTag(tagger ContactTagger, render TagsPanelRenderer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Cache-Control", "no-store")

		id, ok := contactTagsID(w, r, tagger)
		if !ok {
			return
		}
		tag, ok := tagFromQuery(w, r)
		if !ok {
			return
		}
		if err := tagger.DeleteTag(id, tag); err != nil {
			http.Error(w, "failed to delete the tag", http.StatusInternalServerError)
			return
		}

		w.Header().Set("HX-Trigger", "contactsChanged")
		writeTagsPanel(w, http.StatusOK, tagger, render, id)
	}
}

// contactTagsID reads the contact ID from the path and checks that the contact
// is stored. On failure it has already written the response.
func contactTagsID(w http.ResponseWriter, r *http.Request, tagger ContactTagger) (types.GhostID, bool) {
	id := types.GhostID(r.PathValue("id"))
	if id == "" {
		http.Error(w, "contact id is required", http.StatusBadRequest)
		return "", false
	}
	if !tagger.Saved(id) {
		http.Error(w, "contact not found", http.StatusNotFound)
		return "", false
	}
	return id, true
}

// writeTagsPanel reads the tags and writes the rendered panel. GET and every
// successful mutation share it, so the client always gets the current state.
func writeTagsPanel(
	w http.ResponseWriter, status int,
	tagger ContactTagger, render TagsPanelRenderer, id types.GhostID,
) {
	tags, err := tagger.Tags(id)
	if err != nil {
		http.Error(w, "failed to load the tags", http.StatusInternalServerError)
		return
	}

	panel := render(id, tagger.Alias(id), tags)
	if len(panel) == 0 {
		http.Error(w, "failed to render the tags", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(panel)
}

// tagFromForm reads and normalizes the tag of a PUT request.
func tagFromForm(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "failed to read the tag", http.StatusBadRequest)
		return "", false
	}

	tag, err := domain.NormalizeTag(r.FormValue("tag"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return "", false
	}
	return tag, true
}

// tagFromQuery reads and normalizes the tag of a DELETE request.
func tagFromQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	tag, err := domain.NormalizeTag(r.URL.Query().Get("tag"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return "", false
	}
	return tag, true
}
