package ui

import (
	"github.com/1buran/ghost-messenger/contacts"
	"github.com/1buran/ghost-messenger/types"
)

func (f *fakeStore) LoadContactState(id types.GhostID) (contacts.State, bool, error) {
	if f.nodes[id] == "" {
		return contacts.State{}, false, nil
	}
	return contacts.State{
		Record: contacts.Record{
			ID:         id,
			Alias:      f.alias[id],
			Node:       f.nodes[id],
			AccountPub: []byte("account-pub"),
			Bot:        f.bots[id],
			Tags:       f.tags[id],
		},
		Operation: contacts.OperationUpdate,
		UpdatedAt: 1,
	}, true, nil
}

func (f *fakeStore) LoadContactStates() ([]contacts.State, error) {
	states := make([]contacts.State, 0, len(f.nodes))
	for id := range f.nodes {
		state, ok, err := f.LoadContactState(id)
		if err != nil {
			return nil, err
		}
		if ok {
			states = append(states, state)
		}
	}
	return states, nil
}

func (f *fakeStore) MergeContactState(in contacts.State) (contacts.State, bool, error) {
	if in.Operation == contacts.OperationDelete {
		delete(f.nodes, in.Record.ID)
		delete(f.alias, in.Record.ID)
		delete(f.bots, in.Record.ID)
		delete(f.tags, in.Record.ID)
		return in, true, nil
	}
	f.nodes[in.Record.ID] = in.Record.Node
	f.alias[in.Record.ID] = in.Record.Alias
	f.bots[in.Record.ID] = in.Record.Bot
	f.tags[in.Record.ID] = in.Record.Tags
	return in, true, nil
}
