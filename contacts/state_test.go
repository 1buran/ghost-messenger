package contacts

import "github.com/1buran/ghost-messenger/types"

// LoadContactState synthesizes the replicated state from the fake projection.
// The real repository persists it separately.
func (f *fakeRepo) LoadContactState(id types.GhostID) (State, bool, error) {
	if !f.saved[id] {
		return State{}, false, nil
	}
	return State{
		Record: Record{
			ID:         id,
			Alias:      f.aliasByID[id],
			Node:       f.nodeByID[id],
			AccountPub: f.accountPubs[id],
			Bot:        f.bot[id],
			Tags:       f.tags[id],
			Spec:       f.spec[id],
		},
		Operation: OperationUpdate,
		UpdatedAt: 1,
	}, true, nil
}

func (f *fakeRepo) LoadContactStates() ([]State, error) {
	states := make([]State, 0, len(f.saved))
	for id := range f.saved {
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

func (f *fakeRepo) MergeContactState(in State) (State, bool, error) {
	if f.accountPubs == nil {
		f.accountPubs = make(map[types.GhostID][]byte)
	}
	if f.bot == nil {
		f.bot = make(map[types.GhostID]bool)
	}
	if f.tags == nil {
		f.tags = make(map[types.GhostID][]string)
	}
	if f.nodeByID == nil {
		f.nodeByID = make(map[types.GhostID]types.PeerID)
	}
	if f.aliasByID == nil {
		f.aliasByID = make(map[types.GhostID]string)
	}
	if f.saved == nil {
		f.saved = make(map[types.GhostID]bool)
	}
	if in.Operation == OperationDelete {
		f.deletedPeer = in.Record.ID
		delete(f.saved, in.Record.ID)
		delete(f.nodeByID, in.Record.ID)
		delete(f.bot, in.Record.ID)
		delete(f.tags, in.Record.ID)
		delete(f.accountPubs, in.Record.ID)
		return in, true, nil
	}
	f.saved[in.Record.ID] = true
	f.nodeByID[in.Record.ID] = in.Record.Node
	f.aliasByID[in.Record.ID] = in.Record.Alias
	f.savedAlias, f.aliasVal = in.Record.ID, in.Record.Alias
	f.bot[in.Record.ID] = in.Record.Bot
	f.savedPeer, f.savedBot = in.Record.Node, in.Record.Bot
	if in.Record.Bot {
		f.botMarked = in.Record.ID
	}
	f.tags[in.Record.ID] = in.Record.Tags
	if len(in.Record.Spec) > 0 {
		if f.spec == nil {
			f.spec = make(map[types.GhostID][]byte)
		}
		f.spec[in.Record.ID] = in.Record.Spec
	}
	if len(in.Record.Tags) > 0 {
		f.savedTag, f.savedTagVal = in.Record.ID, in.Record.Tags[len(in.Record.Tags)-1]
	}
	if len(in.Record.AccountPub) > 0 {
		f.accountPubs[in.Record.ID] = in.Record.AccountPub
	}
	return in, true, nil
}
