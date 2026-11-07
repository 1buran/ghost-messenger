package peers

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/storage/dbutil"
	"github.com/1buran/ghost-messenger/types"
)

const (
	keyPrefix   = "peer:"
	aliasSuffix = ":alias"
	botSuffix   = ":bot"
	nodeSuffix  = ":node"
	tagSuffix   = ":tag:"

	internal = "ghost-" // note: used as placeholder, user cannot set similar
)

// Repo stores contacts under the "peer:<ghostID>:..." keys. Nearby peers found on
// the network are not persisted here: a peer enters this repository only when
// the user imports it or accepts its MEET, so every stored peer is a contact.
type Repo struct {
	db *badger.DB
	// todo: add kv cache for EncryptedPeerID -> PeerID, PeerID -> Alias etc
}

func New(db *badger.DB) *Repo { return &Repo{db: db} }

func (r Repo) Key(id types.GhostID, attr string) string { return keyPrefix + string(id) + attr }
func (r Repo) KeyBot(id types.GhostID) string           { return r.Key(id, botSuffix) }
func (r Repo) KeyNode(id types.GhostID) string          { return r.Key(id, nodeSuffix) }
func (r Repo) KeyAlias(id types.GhostID) string         { return r.Key(id, aliasSuffix) }

// KeyTag returns the storage key of one contact tag.
func (r Repo) KeyTag(id types.GhostID, tag string) string { return r.Key(id, tagSuffix+tag) }

func (r Repo) SetBotFlag(id types.GhostID) error {
	// todo: update cache
	return dbutil.Save(r.db, r.KeyBot(id), []byte("1"))
}

func (r Repo) Alias(id types.GhostID) string {
	// todo: use cache
	alias, err := dbutil.Load(r.db, r.KeyAlias(id))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return internal + string(id)
	}
	// todo: a read error other than ErrKeyNotFound silently returns an empty
	// alias; log/notify and decide whether to fall back to the internal name.
	return string(alias)
}

func (r Repo) AliasPeer(id types.PeerID) string {
	if id == "" {
		return ""
	}

	return r.Alias(EncryptPeerID(id)) // todo: cache encryption
}

func (r Repo) SetAlias(id types.GhostID, alias string) error {
	// todo: update cache
	return dbutil.Save(r.db, r.KeyAlias(id), []byte(alias))
}

// LoadTags returns the tags of the contact in key order.
func (r Repo) LoadTags(id types.GhostID) ([]string, error) {
	prefix := []byte(r.Key(id, tagSuffix))
	tags := make([]string, 0)

	err := dbutil.Scan(r.db, prefix, func(key []byte) bool {
		tags = append(tags, string(key[len(prefix):]))
		return true
	})
	if err != nil {
		return nil, err
	}
	return tags, nil
}

// SaveTag stores a tag of the contact. Saving an existing tag keeps it once.
func (r Repo) SaveTag(id types.GhostID, tag string) error {
	return dbutil.Save(r.db, r.KeyTag(id, tag), []byte("1"))
}

// DeleteTag removes a tag of the contact. A missing tag is not an error.
func (r Repo) DeleteTag(id types.GhostID, tag string) error {
	return dbutil.Delete(r.db, r.KeyTag(id, tag))
}

func (r Repo) Delete(id types.GhostID) error {
	// todo: update cache
	if id == "" { // note: don't remove all peers from db! Check input params!
		return nil
	}
	return dbutil.DeleteAll(r.db, []byte(keyPrefix+id))
}

func (r Repo) BotFlag(id types.GhostID) bool {
	// todo: use cache
	// todo: any error other than ErrKeyNotFound is treated as "is a bot";
	// only return true when the key was actually read successfully.
	if _, err := dbutil.Load(
		r.db, r.KeyBot(id),
	); errors.Is(err, badger.ErrKeyNotFound) {
		return false
	}
	return true
}

type LoadFunc func(id types.GhostID, alias string, bot bool) bool

func (r Repo) Load(fn LoadFunc) error {
	// todo: update cache
	return r.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()

		prefix, aliasSuf := []byte(keyPrefix), []byte(aliasSuffix)
		preln, aliasln := len(prefix), len(aliasSuf)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			item := it.Item()
			key := item.Key()

			if !bytes.HasSuffix(key, aliasSuf) {
				continue
			}

			idPart := key[preln : len(key)-aliasln]
			// Other peer attributes can also end in ":alias" (a tag
			// named "alias"), but their extracted ID contains a colon.
			if bytes.IndexByte(idPart, ':') >= 0 {
				continue
			}
			id := types.GhostID(idPart)

			val, err := item.ValueCopy(nil)
			if err != nil {
				// todo: log/notify through an injected notifier instead of fmt.Printf (project convention)
				fmt.Printf("GHOST: skip corrupted peer key %s: %s\n", key, err)
				continue
			}
			alias := string(val)

			var bot bool
			if _, err = txn.Get([]byte(r.KeyBot(id))); err == nil { // todo: avoid txn.Get in loop!
				bot = true
			}

			if !fn(id, alias, bot) {
				break
			}
		}
		return nil
	})
}

func (r Repo) Save(node types.PeerID, bot bool) (err error) {
	// todo: update cache
	id := EncryptPeerID(node)
	alias := internal + id
	return r.db.Update(func(txn *badger.Txn) error {
		// save profile with openning single transaction,
		// it saves all needed info: save alias, bot flag etc or rollaback
		if err := txn.Set([]byte(r.KeyAlias(id)), []byte(alias)); err != nil {
			return err
		}
		if err := txn.Set([]byte(r.KeyNode(id)), []byte(node)); err != nil {
			return err
		}
		if bot {
			if err := txn.Set([]byte(r.KeyBot(id)), []byte("1")); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repo) Exists(id types.GhostID) bool {
	// todo: cache it
	if _, err := dbutil.Load(r.db, r.KeyNode(id)); err != nil {
		return false
	}
	return true
}

func (r Repo) Node(id types.GhostID) (types.PeerID, error) {
	// todo: cache it
	nodeID, err := dbutil.Load(r.db, r.KeyNode(id))
	if err != nil {
		return "", err
	}
	return types.PeerID(nodeID), nil
}
