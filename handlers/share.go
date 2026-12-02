package handlers

import (
	"net/http"

	"github.com/skip2/go-qrcode"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/types"
)

// ContactSource resolves a saved contact to the data an invite needs.
type ContactSource interface {
	AccountPub(id types.GhostID) ([]byte, bool, error)
	Alias(id types.GhostID) string
	PeerID(id types.GhostID) types.PeerID
}

// Share writes the invite link as plain text. With ?id=<ghostID> it shares a
// saved contact; without it, the node shares its own identity.
func Share(
	ownPeer types.PeerID,
	ownGhost types.GhostID,
	ownAccountPub []byte,
	contacts ContactSource,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link, ok := shareLink(w, r, ownPeer, ownGhost, ownAccountPub, contacts)
		if !ok {
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(link))
	}
}

// ShareQR writes the PNG QR code of the same invite. The code is built by the
// node itself, so sharing works without network access.
func ShareQR(
	ownPeer types.PeerID,
	ownGhost types.GhostID,
	ownAccountPub []byte,
	contacts ContactSource,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link, ok := shareLink(w, r, ownPeer, ownGhost, ownAccountPub, contacts)
		if !ok {
			return
		}

		png, err := qrcode.Encode(link, qrcode.Medium, 512)
		if err != nil {
			http.Error(w, "failed to build the qr code", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(png)
	}
}

// shareLink resolves the invite target and returns its link. On failure it has
// already written the response.
func shareLink(
	w http.ResponseWriter, r *http.Request,
	ownPeer types.PeerID,
	ownGhost types.GhostID,
	ownAccountPub []byte,
	contacts ContactSource,
) (string, bool) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return "", false
	}

	ghost, peer, accountPub := ownGhost, ownPeer, ownAccountPub
	own := true
	if id := types.GhostID(r.URL.Query().Get("id")); id != "" {
		own = false
		ghost, peer = id, contacts.PeerID(id)
		if peer == "" {
			http.Error(w, "contact not found", http.StatusNotFound)
			return "", false
		}
	}
	if peer == "" {
		http.Error(w, "node is not ready", http.StatusServiceUnavailable)
		return "", false
	}

	// A contact whose node derives the contact ID is a legacy contact or a
	// master device; version 1 keeps working for it. A secondary device needs
	// the account ID and account key from the stored contact.
	if !own && types.ShortID(peer) == ghost {
		return identity.Invite(peer, contacts.Alias(ghost)), true
	}
	if !own {
		pub, ok, err := contacts.AccountPub(ghost)
		if err != nil {
			http.Error(w, "failed to load the contact account key", http.StatusInternalServerError)
			return "", false
		}
		if !ok {
			http.Error(w, "contact account key is missing", http.StatusInternalServerError)
			return "", false
		}
		accountPub = pub
	}
	if len(accountPub) == 0 {
		http.Error(w, "account key is not available", http.StatusServiceUnavailable)
		return "", false
	}

	link := identity.AccountInvite(ghost, accountPub, peer, contacts.Alias(ghost))
	if link == "" {
		http.Error(w, "failed to build the invite link", http.StatusInternalServerError)
		return "", false
	}
	return link, true
}
