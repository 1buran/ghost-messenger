// Package ui renders the roster sections and maintains their live state.
package ui

import (
	"bytes"
	"errors"
	"strings"
	"sync"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/templates"
	"github.com/1buran/ghost-messenger/types"
)

// logger reports roster failures that have no caller to return them to.
var logger = logging.New("ui")

// peerSource reports the peers and the bots that are connected right now.
type peerSource interface {
	ConnectedPeers() (peers, bots []types.PeerID)
}

// meetSource reports whether a meet request to the peer waits for an answer.
type meetSource interface {
	IsRequested(id types.GhostID) bool
}

// PresenceNotifier publishes one rendered contact row.
type PresenceNotifier interface {
	NotifyPresence(html []byte)
}

// NearbyNotifier publishes the full NEARBY list.
type NearbyNotifier interface {
	NotifyNearby(html []byte)
}

// ContactView is one contact row passed to the templates.
type ContactView struct {
	ID     types.GhostID
	Alias  string
	Tags   string
	Online bool
	Bot    bool
	Spec   string
	OOB    bool
}

// NearbyView is one NEARBY row passed to the templates.
type NearbyView struct {
	ID        types.GhostID
	Peer      types.PeerID
	Alias     string
	Requested bool
}

// NearbySource supplies the last NEARBY rows and whether a scan has completed.
type NearbySource interface {
	Nearby() (rows []NearbyView, scanned bool)
}

// PresenceRefresh asks the presence monitor to scan now.
type PresenceRefresh struct{}

// NearbyUpdate carries one discovery scan result from the node loop to the
// nearby model.
type NearbyUpdate struct {
	Peers []types.PeerID
}

// NearbyInvalidate asks the nearby model to re-render the last scan result.
type NearbyInvalidate struct{}

// PresenceRefreshInterval is the core.Timer label for contact presence.
const PresenceRefreshInterval = "presence15s"

// NearbyLimit bounds the nearby peers the list shows at once. NEARBY is a
// discovery surface, not a contact store: the user asks a nearby peer to meet
// or the peer disappears from the list.
const NearbyLimit = 20

var buffers = sync.Pool{
	New: func() any {
		b := new(bytes.Buffer)
		b.Grow(1024)
		return b
	},
}

// RosterView renders the initial roster panel shell: the CONTACTS list from
// storage, the last known NEARBY snapshot, and the PENDING MEETS placeholder.
// The nearby model fills its panel over SSE after a scan; PENDING loads its own
// fragment with htmx.
type RosterView struct {
	roster *contacts.Service
	peers  peerSource
	nearby NearbySource
	ignore types.GhostID
}

// NewRosterView returns a RosterView or an error when a required dependency is
// nil.
func NewRosterView(
	r *contacts.Service,
	peers peerSource,
	nearby NearbySource,
	ignore types.GhostID,
) (*RosterView, error) {
	switch {
	case r == nil:
		return nil, errors.New("roster is nil")
	case peers == nil:
		return nil, errors.New("peer source is nil")
	}
	return &RosterView{roster: r, peers: peers, nearby: nearby, ignore: ignore}, nil
}

// Render renders the whole roster fragment: the CONTACTS, NEARBY and PENDING
// MEETS panels.
func (v *RosterView) Render() []byte {
	peers, bots := v.peers.ConnectedPeers()
	var nearby []NearbyView
	scanned := false
	if v.nearby != nil {
		nearby, scanned = v.nearby.Nearby()
	}
	return Roster(ContactViews(v.roster, peers, bots, v.ignore), nearby, scanned)
}

// Contacts renders only the CONTACTS rows for a pointwise refresh.
func (v *RosterView) Contacts() []byte {
	peers, bots := v.peers.ConnectedPeers()
	return renderContacts(ContactViews(v.roster, peers, bots, v.ignore))
}

// Roster renders the roster panel shell from the contact and nearby rows.
func Roster(contacts []ContactView, nearby []NearbyView, nearbyScanned bool) []byte {
	return renderTemplate("roster", struct {
		Contacts      []ContactView
		Nearby        []NearbyView
		NearbyScanned bool
	}{
		Contacts:      contacts,
		Nearby:        nearby,
		NearbyScanned: nearbyScanned,
	})
}

// ContactViews builds the CONTACTS rows. The stored peer repository is the
// contact store; nearby peers are never written here.
func ContactViews(roster *contacts.Service, peers, bots []types.PeerID, ignore types.GhostID) []ContactView {
	online := onlineSet(roster, peers, bots)
	rows := make([]ContactView, 0)

	for contact := range roster.All() {
		if contact.ID == ignore || roster.RmbotPending(contact.ID) {
			continue
		}

		var spec string
		if contact.Bot {
			spec = string(roster.LoadBotSpec(contact.ID))
		}
		rows = append(rows, ContactView{
			ID:     contact.ID,
			Alias:  contact.Alias,
			Tags:   contactTags(roster, contact.ID),
			Online: online[contact.ID],
			Bot:    contact.Bot,
			Spec:   spec,
		})
	}
	return rows
}

// contactTags returns the space-separated tags of a contact. A read error is
// logged and rendered as no tags: the contact row itself must still be shown.
func contactTags(roster *contacts.Service, id types.GhostID) string {
	tags, err := roster.Tags(id)
	if err != nil {
		logger.Warn("failed to load the contact tags", "id", id, "error", err)
		return ""
	}
	return strings.Join(tags, " ")
}

// NearbyViews builds the NEARBY rows. The list is the latest discovery scan,
// filtered against contacts and capped at NearbyLimit.
func NearbyViews(
	roster *contacts.Service,
	nearby []types.PeerID,
	ignore types.GhostID,
	meet meetSource,
) []NearbyView {
	rows := make([]NearbyView, 0, NearbyLimit)
	seen := make(map[types.GhostID]bool, NearbyLimit)
	for _, peerID := range nearby {
		id := roster.ID(peerID)
		if id == "" || id == ignore || seen[id] || roster.Saved(id) {
			continue
		}
		seen[id] = true

		requested := meet != nil && meet.IsRequested(id)
		rows = append(rows, NearbyView{
			ID:        id,
			Peer:      peerID,
			Alias:     roster.Alias(id),
			Requested: requested,
		})
		if len(rows) == NearbyLimit {
			break
		}
	}
	return rows
}

func renderContacts(rows []ContactView) []byte {
	return renderTemplate("contacts-list", rows)
}

func renderNearby(rows []NearbyView) []byte {
	return renderTemplate("nearby-list", rows)
}

func renderTemplate(name string, data any) []byte {
	buf := buffers.Get().(*bytes.Buffer)
	defer buffers.Put(buf)
	buf.Reset()

	if err := templates.UI.ExecuteTemplate(buf, name, data); err != nil {
		logger.Warn("failed to render a roster template", "template", name, "error", err)
		return nil
	}

	res := make([]byte, buf.Len())
	copy(res, buf.Bytes())
	return res
}

func onlineSet(roster *contacts.Service, groups ...[]types.PeerID) map[types.GhostID]bool {
	online := make(map[types.GhostID]bool)
	for _, peers := range groups {
		for _, peerID := range peers {
			if id := roster.ID(peerID); id != "" {
				online[id] = true
			}
		}
	}
	return online
}
