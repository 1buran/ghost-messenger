package state

import (
	"sync"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeStore struct {
	mu           sync.Mutex
	certs        map[types.PeerID]*protocol.GhostDeviceCert
	waiting      map[types.GhostID]map[types.PeerID]*protocol.GhostDeviceCert
	runtime      map[string][]byte
	nodesVersion uint64
	nodes        []*protocol.GhostNode
}

func newFakeStore(certs ...*protocol.GhostDeviceCert) *fakeStore {
	store := &fakeStore{
		certs:   make(map[types.PeerID]*protocol.GhostDeviceCert),
		waiting: make(map[types.GhostID]map[types.PeerID]*protocol.GhostDeviceCert),
		runtime: make(map[string][]byte),
	}
	for _, cert := range certs {
		entry, err := identity.VerifyCert(cert)
		if err != nil {
			panic(err)
		}
		store.certs[entry.DeviceID] = cert
	}
	return store
}

func (s *fakeStore) LoadDevice(id types.PeerID) (*protocol.GhostDeviceCert, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cert, ok := s.certs[id]
	return cert, ok, nil
}

func (s *fakeStore) SaveDevice(id types.PeerID, cert *protocol.GhostDeviceCert) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.certs[id] = cert
	return nil
}

func (s *fakeStore) DeleteDevice(id types.PeerID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.certs, id)
	return nil
}

func (s *fakeStore) DeviceBlocked(types.PeerID) (bool, error) { return false, nil }

func (s *fakeStore) LoadDevices(fn func(id types.PeerID, cert *protocol.GhostDeviceCert) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, cert := range s.certs {
		if !fn(id, cert) {
			break
		}
	}
	return nil
}

func (s *fakeStore) SaveWaitingCert(
	account types.GhostID,
	id types.PeerID,
	cert *protocol.GhostDeviceCert,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waiting[account] == nil {
		s.waiting[account] = make(map[types.PeerID]*protocol.GhostDeviceCert)
	}
	s.waiting[account][id] = cert
	return nil
}

func (s *fakeStore) DeleteWaitingCert(account types.GhostID, id types.PeerID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.waiting[account], id)
	return nil
}

func (s *fakeStore) ListWaitingCerts(
	fn func(account types.GhostID, id types.PeerID, cert *protocol.GhostDeviceCert) bool,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for account, certs := range s.waiting {
		for id, cert := range certs {
			if !fn(account, id, cert) {
				return nil
			}
		}
	}
	return nil
}

func (s *fakeStore) LoadRuntime(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.runtime[key]
	return append([]byte(nil), value...), ok, nil
}

func (s *fakeStore) SaveRuntime(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runtime[key] = append([]byte(nil), value...)
	return nil
}

func (s *fakeStore) UpdateRuntime(
	key string,
	fn func(old []byte, found bool) (next []byte, write bool, err error),
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, found := s.runtime[key]
	next, write, err := fn(append([]byte(nil), value...), found)
	if err != nil || !write {
		return err
	}
	s.runtime[key] = append([]byte(nil), next...)
	return nil
}

func (s *fakeStore) LoadNodes() (uint64, []*protocol.GhostNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodesVersion, append([]*protocol.GhostNode(nil), s.nodes...), nil
}

func (s *fakeStore) SaveNodes(version uint64, nodes []*protocol.GhostNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodesVersion = version
	s.nodes = append([]*protocol.GhostNode(nil), nodes...)
	return nil
}

func (s *fakeStore) UpdateNodes(
	fn func(version uint64, nodes []*protocol.GhostNode) (
		nextVersion uint64,
		nextNodes []*protocol.GhostNode,
		write bool,
		err error,
	),
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	nextVersion, nextNodes, write, err := fn(
		s.nodesVersion,
		append([]*protocol.GhostNode(nil), s.nodes...),
	)
	if err != nil || !write {
		return err
	}
	s.nodesVersion = nextVersion
	s.nodes = append([]*protocol.GhostNode(nil), nextNodes...)
	return nil
}
