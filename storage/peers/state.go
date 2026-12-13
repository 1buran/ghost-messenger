package peers

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/types"
)

const (
	stateSuffix   = ":state"
	specKeyPrefix = "spec:"
)

// stateMeta is stored under peer:<id>:state. The contact data itself stays in
// the existing peer:<id>:alias/node/account_pub/tag:* keys.
type stateMeta struct {
	UpdatedAt int64              `json:"updated_at"`
	Operation contacts.Operation `json:"operation"`
	Bot       bool               `json:"bot"`
	Spec      []byte             `json:"spec,omitempty"`
}

func contactStateKey(id types.GhostID) string {
	return keyPrefix + string(id) + stateSuffix
}

// LoadContactState returns the replicated state of one contact. The record is
// assembled from the existing peer projection; a deleted contact has no
// projection, so only peer:<id>:state remains.
func (r Repo) LoadContactState(id types.GhostID) (contacts.State, bool, error) {
	if id == "" {
		return contacts.State{}, false, nil
	}
	var state contacts.State
	var ok bool
	err := r.db.View(func(txn *badger.Txn) error {
		var err error
		state, ok, err = loadContactStateTxn(txn, id)
		return err
	})
	if err != nil {
		return contacts.State{}, false, fmt.Errorf("failed to load contact state: %w", err)
	}
	return state, ok, nil
}

// LoadContactStates returns every replicated contact state, including deleted
// contacts, sorted by contact ID.
func (r Repo) LoadContactStates() ([]contacts.State, error) {
	states := make([]contacts.State, 0)
	err := r.db.View(func(txn *badger.Txn) error {
		ids := make([]types.GhostID, 0)
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		prefix := []byte(keyPrefix)
		suffix := []byte(stateSuffix)
		for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
			key := it.Item().Key()
			if !bytes.HasSuffix(key, suffix) {
				continue
			}
			idPart := key[len(prefix) : len(key)-len(suffix)]
			// A tag named "state" is stored under :tag:state; its extracted
			// id contains a colon and must not be treated as a contact state.
			if bytes.IndexByte(idPart, ':') >= 0 {
				continue
			}
			ids = append(ids, types.GhostID(idPart))
		}
		it.Close()

		for _, id := range ids {
			state, ok, err := loadContactStateTxn(txn, id)
			if err != nil {
				return err
			}
			if ok {
				states = append(states, state)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list contact states: %w", err)
	}
	slices.SortFunc(states, func(a, b contacts.State) int {
		return cmp.Compare(a.Record.ID, b.Record.ID)
	})
	return states, nil
}

// MergeContactState applies a replicated state only when it is newer than the
// stored one. Contact data and its metadata are written in one transaction.
func (r Repo) MergeContactState(in contacts.State) (contacts.State, bool, error) {
	if in.Record.ID == "" {
		return contacts.State{}, false, errors.New("contact state id is empty")
	}
	if in.Operation != contacts.OperationUpdate && in.Operation != contacts.OperationDelete {
		return contacts.State{}, false, errors.New("contact operation is invalid")
	}
	if in.Operation == contacts.OperationUpdate && in.Record.Node == "" {
		return contacts.State{}, false, fmt.Errorf("contact %s has no node", in.Record.ID)
	}

	var out contacts.State
	changed := false
	err := r.db.Update(func(txn *badger.Txn) error {
		current, ok, err := loadContactStateTxn(txn, in.Record.ID)
		if err != nil {
			return err
		}
		if ok && len(in.Record.Spec) == 0 {
			in.Record.Spec = append([]byte(nil), current.Record.Spec...)
		}
		if ok && !in.After(current) {
			out = current
			return nil
		}

		if in.Operation == contacts.OperationDelete {
			if err := deleteContactDataTxn(txn, in.Record.ID); err != nil {
				return err
			}
		} else if err := replaceContactDataTxn(txn, in.Record); err != nil {
			return err
		}
		if err := saveStateMetaTxn(txn, in); err != nil {
			return err
		}
		out, changed = in, true
		return nil
	})
	if err != nil {
		return contacts.State{}, false, fmt.Errorf("failed to merge contact state: %w", err)
	}
	if changed {
		if out.Operation == contacts.OperationDelete || len(out.Record.AccountPub) == 0 {
			r.accountPubs.Delete(out.Record.ID)
		} else {
			r.accountPubs.Set(out.Record.ID, bytes.Clone(out.Record.AccountPub))
		}
	}
	return out, changed, nil
}

func loadContactStateTxn(txn *badger.Txn, id types.GhostID) (contacts.State, bool, error) {
	item, err := txn.Get([]byte(contactStateKey(id)))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return contacts.State{}, false, nil
	}
	if err != nil {
		return contacts.State{}, false, err
	}
	data, err := item.ValueCopy(nil)
	if err != nil {
		return contacts.State{}, false, err
	}
	var meta stateMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return contacts.State{}, false, fmt.Errorf("failed to unmarshal contact state: %w", err)
	}
	if meta.Operation != contacts.OperationUpdate && meta.Operation != contacts.OperationDelete {
		return contacts.State{}, false, errors.New("stored contact operation is invalid")
	}

	state := contacts.State{
		Record:    contacts.Record{ID: id, Bot: meta.Bot, Spec: append([]byte(nil), meta.Spec...)},
		Operation: meta.Operation,
		UpdatedAt: meta.UpdatedAt,
	}
	if meta.Operation == contacts.OperationDelete {
		return state, true, nil
	}
	record, err := loadContactRecordTxn(txn, id)
	if err != nil {
		return contacts.State{}, false, err
	}
	record.Spec = append([]byte(nil), meta.Spec...)
	state.Record = record
	return state, true, nil
}

func loadContactRecordTxn(txn *badger.Txn, id types.GhostID) (contacts.Record, error) {
	record := contacts.Record{ID: id}

	_, err := txn.Get([]byte(keyPrefix + string(id) + botSuffix))
	switch {
	case errors.Is(err, badger.ErrKeyNotFound):
	case err != nil:
		return contacts.Record{}, err
	default:
		record.Bot = true
	}

	alias, err := txn.Get([]byte(keyPrefix + string(id) + aliasSuffix))
	switch {
	case errors.Is(err, badger.ErrKeyNotFound):
		record.Alias = internal + string(id)
	case err != nil:
		return contacts.Record{}, err
	default:
		value, err := alias.ValueCopy(nil)
		if err != nil {
			return contacts.Record{}, err
		}
		record.Alias = string(value)
	}

	node, err := txn.Get([]byte(keyPrefix + string(id) + nodeSuffix))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return contacts.Record{}, fmt.Errorf("contact %s has no node", id)
	}
	if err != nil {
		return contacts.Record{}, err
	}
	value, err := node.ValueCopy(nil)
	if err != nil {
		return contacts.Record{}, err
	}
	record.Node = types.PeerID(value)

	pub, err := txn.Get([]byte(keyPrefix + string(id) + accountPubSuffix))
	switch {
	case errors.Is(err, badger.ErrKeyNotFound):
	case err != nil:
		return contacts.Record{}, err
	default:
		value, err := pub.ValueCopy(nil)
		if err != nil {
			return contacts.Record{}, err
		}
		record.AccountPub = value
	}

	tags, err := loadTagsTxn(txn, id)
	if err != nil {
		return contacts.Record{}, err
	}
	record.Tags = tags
	return record, nil
}

func loadTagsTxn(txn *badger.Txn, id types.GhostID) ([]string, error) {
	prefix := []byte(keyPrefix + string(id) + tagSuffix)
	tags := make([]string, 0)
	it := txn.NewIterator(badger.DefaultIteratorOptions)
	defer it.Close()
	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		key := it.Item().Key()
		tags = append(tags, string(key[len(prefix):]))
	}
	return tags, nil
}

func replaceContactDataTxn(txn *badger.Txn, record contacts.Record) error {
	if err := deleteContactDataTxn(txn, record.ID); err != nil {
		return err
	}
	id := record.ID
	alias := record.Alias
	if alias == "" {
		alias = internal + string(id)
	}
	if err := txn.Set([]byte(keyPrefix+string(id)+nodeSuffix), []byte(record.Node)); err != nil {
		return err
	}
	if err := txn.Set([]byte(keyPrefix+string(id)+aliasSuffix), []byte(alias)); err != nil {
		return err
	}
	if record.Bot {
		if err := txn.Set([]byte(keyPrefix+string(id)+botSuffix), []byte("1")); err != nil {
			return err
		}
	}
	if len(record.AccountPub) > 0 {
		if err := txn.Set([]byte(keyPrefix+string(id)+accountPubSuffix), record.AccountPub); err != nil {
			return err
		}
	}
	if len(record.Spec) > 0 {
		if err := txn.Set([]byte(specKeyPrefix+string(id)), record.Spec); err != nil {
			return err
		}
	}
	for _, tag := range record.Tags {
		if tag == "" {
			continue
		}
		if err := txn.Set([]byte(keyPrefix+string(id)+tagSuffix+tag), []byte("1")); err != nil {
			return err
		}
	}
	return nil
}

func deleteContactDataTxn(txn *badger.Txn, id types.GhostID) error {
	for _, suffix := range []string{aliasSuffix, botSuffix, nodeSuffix, accountPubSuffix} {
		if err := txn.Delete([]byte(keyPrefix + string(id) + suffix)); err != nil {
			return err
		}
	}
	return deleteByPrefixTxn(txn, []byte(keyPrefix+string(id)+tagSuffix))
}

func saveStateMetaTxn(txn *badger.Txn, state contacts.State) error {
	data, err := json.Marshal(stateMeta{
		UpdatedAt: state.UpdatedAt,
		Operation: state.Operation,
		Bot:       state.Record.Bot,
		Spec:      state.Record.Spec,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal contact state: %w", err)
	}
	if err := txn.Set([]byte(contactStateKey(state.Record.ID)), data); err != nil {
		return fmt.Errorf("failed to save contact state: %w", err)
	}
	return nil
}

func deleteByPrefixTxn(txn *badger.Txn, prefix []byte) error {
	opts := badger.DefaultIteratorOptions
	opts.PrefetchValues = false
	it := txn.NewIterator(opts)
	defer it.Close()

	keys := make([][]byte, 0)
	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		keys = append(keys, it.Item().KeyCopy(nil))
	}
	for _, key := range keys {
		if err := txn.Delete(key); err != nil {
			return err
		}
	}
	return nil
}
