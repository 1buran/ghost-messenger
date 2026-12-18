package settings

import (
	"errors"
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/domain"
)

type fakeStore struct {
	codes          []string
	ok             bool
	loadErr        error
	saveErr        error
	saves          int
	network        domain.Network
	networkOK      bool
	networkLoadErr error
	networkSaveErr error
	networkSaves   int
}

func (f *fakeStore) LoadQuickReactionCodes() ([]string, bool, error) {
	if f.loadErr != nil {
		return nil, false, f.loadErr
	}
	return slices.Clone(f.codes), f.ok, nil
}

func (f *fakeStore) SaveQuickReactionCodes(codes []string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saves++
	f.codes = slices.Clone(codes)
	f.ok = true
	return nil
}

func (f *fakeStore) LoadNetwork() (domain.Network, bool, error) {
	if f.networkLoadErr != nil {
		return domain.Network{}, false, f.networkLoadErr
	}
	return f.network, f.networkOK, nil
}

func (f *fakeStore) SaveNetwork(network domain.Network) error {
	if f.networkSaveErr != nil {
		return f.networkSaveErr
	}
	f.networkSaves++
	f.network = network
	f.networkOK = true
	return nil
}

func TestNewServiceSeedsDefaults(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	if store.saves != 1 {
		t.Fatalf("❌ stored defaults %d times, want 1", store.saves)
	}
	if !slices.Equal(store.codes, domain.DefaultQuickReactionCodes()) {
		t.Fatalf("❌ stored codes = %v, want the defaults", store.codes)
	}
	if !slices.Equal(service.QuickReactions(), domain.QuickReactions) {
		t.Fatalf("❌ QuickReactions = %+v, want the defaults", service.QuickReactions())
	}

	quick := service.QuickReactions()
	quick[0].Code = "mutated"
	if service.QuickReactions()[0].Code != "thumbsup" {
		t.Fatal("❌ QuickReactions returned the backing slice, want a copy")
	}
}

func TestNewServiceLoadsStored(t *testing.T) {
	t.Parallel()

	codes := []string{"joy", "heart", "poop", "hundred", "thumbsup", "thumbsdown", "handshake", "writing_hand"}
	want, err := domain.QuickReactionsByCode(codes)
	if err != nil {
		t.Fatal("❌", err)
	}

	store := &fakeStore{codes: codes, ok: true}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	if store.saves != 0 {
		t.Fatalf("❌ stored defaults %d times, want 0", store.saves)
	}
	if !slices.Equal(service.QuickReactions(), want) {
		t.Fatalf("❌ QuickReactions = %+v, want %+v", service.QuickReactions(), want)
	}
}

func TestNewServiceRepairsInvalidStored(t *testing.T) {
	t.Parallel()

	store := &fakeStore{codes: []string{"thumbsup"}, ok: true}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	if store.saves != 1 {
		t.Fatalf("❌ repaired defaults %d times, want 1", store.saves)
	}
	if !slices.Equal(store.codes, domain.DefaultQuickReactionCodes()) {
		t.Fatalf("❌ stored codes = %v, want the defaults", store.codes)
	}
	if !slices.Equal(service.QuickReactions(), domain.QuickReactions) {
		t.Fatalf("❌ QuickReactions = %+v, want the defaults", service.QuickReactions())
	}
}

func TestNewServiceErrors(t *testing.T) {
	t.Parallel()

	if _, err := NewService(nil); err == nil {
		t.Fatal("❌ NewService(nil) succeeded, want error")
	}
	if _, err := NewService(&fakeStore{loadErr: errors.New("boom")}); err == nil {
		t.Fatal("❌ NewService with a load error succeeded, want error")
	}
	if _, err := NewService(&fakeStore{saveErr: errors.New("boom")}); err == nil {
		t.Fatal("❌ NewService with a save error succeeded, want error")
	}
}

func TestServiceSetQuickReaction(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	if err := service.SetQuickReaction(0, "joy"); err != nil {
		t.Fatal("❌", err)
	}
	quick := service.QuickReactions()
	if quick[0].Code != "joy" || store.codes[0] != "joy" {
		t.Fatalf("❌ slot 0 = (%q, %q), want joy", quick[0].Code, store.codes[0])
	}

	// heart already sits in slot 4: the two slots swap instead of duplicating.
	if err := service.SetQuickReaction(0, "heart"); err != nil {
		t.Fatal("❌", err)
	}
	quick = service.QuickReactions()
	if quick[0].Code != "heart" || quick[4].Code != "joy" {
		t.Fatalf("❌ slots = (%q, %q), want (heart, joy)", quick[0].Code, quick[4].Code)
	}

	saves := store.saves
	if err := service.SetQuickReaction(0, "heart"); err != nil {
		t.Fatal("❌", err)
	}
	if store.saves != saves {
		t.Fatal("❌ an unchanged reaction was saved again")
	}
}

func TestServiceSetQuickReactionRejectsInvalid(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	for _, slot := range []int{-1, domain.QuickReactionSlots} {
		if err := service.SetQuickReaction(slot, "joy"); err == nil {
			t.Fatalf("❌ SetQuickReaction(%d, joy) succeeded, want error", slot)
		}
	}
	if err := service.SetQuickReaction(0, "retired"); err == nil {
		t.Fatal("❌ SetQuickReaction with an unknown code succeeded, want error")
	}

	store.saveErr = errors.New("boom")
	if err := service.SetQuickReaction(0, "joy"); err == nil {
		t.Fatal("❌ SetQuickReaction with a save error succeeded, want error")
	}
	if service.QuickReactions()[0].Code != "thumbsup" {
		t.Fatal("❌ the in-memory row changed after a failed save")
	}
}

func TestServiceNetworkDefaults(t *testing.T) {
	t.Parallel()

	service, err := NewService(&fakeStore{})
	if err != nil {
		t.Fatal("❌", err)
	}
	want := domain.Network{
		IPv6Enabled: false,
		NATPortMap:  true,
		PortStart:   4000,
		PortCount:   100,
	}
	if got := service.Network(); !got.Equal(want) {
		t.Fatalf("❌ default network = %+v, want %+v", got, want)
	}
}

func TestServiceSetNetwork(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	relayID := "12D3KooWPnrhmvSRJDP5U8geDBiSRYFzXH7PNrhLsTSXR8tcbhP8"
	want := domain.Network{
		IPv6Enabled: true,
		NATPortMap:  false,
		PortStart:   4100,
		PortCount:   200,
		Relays: map[string][]string{
			relayID: {"/ip4/203.0.113.10/tcp/4001", "/ip4/203.0.113.10/udp/4001/quic-v1"},
		},
	}
	if err := service.SetNetwork(want); err != nil {
		t.Fatal("❌", err)
	}
	if got := service.Network(); !got.Equal(want) {
		t.Fatalf("❌ network = %+v, want %+v", got, want)
	}
	if !store.network.Equal(want) || store.networkSaves != 1 {
		t.Fatalf("❌ stored network = (%+v, saves %d), want (%+v, 1)", store.network, store.networkSaves, want)
	}

	if err := service.SetNetwork(want); err != nil {
		t.Fatal("❌", err)
	}
	if store.networkSaves != 1 {
		t.Fatal("❌ unchanged network settings were saved again")
	}

	for _, tc := range [][2]int{
		{80, 100},
		{1023, 100},
		{70000, 100},
		{4000, 0},
		{4000, 1001},
		{65000, 1000},
	} {
		bad := want
		bad.PortStart, bad.PortCount = tc[0], tc[1]
		if err := service.SetNetwork(bad); err == nil {
			t.Fatalf("❌ SetNetwork with invalid range %d+%d succeeded, want error", tc[0], tc[1])
		}
	}

	store.networkSaveErr = errors.New("boom")
	next := want
	next.IPv6Enabled = false
	if err := service.SetNetwork(next); err == nil {
		t.Fatal("❌ SetNetwork with a save error succeeded, want error")
	}
	if !service.Network().Equal(want) {
		t.Fatal("❌ the in-memory network settings changed after a failed save")
	}
}

func TestNewServiceLoadsNetworkSettings(t *testing.T) {
	t.Parallel()

	want := domain.Network{
		IPv6Enabled: true,
		NATPortMap:  false,
		PortStart:   5000,
		PortCount:   100,
		Relays: map[string][]string{
			"12D3KooWPnrhmvSRJDP5U8geDBiSRYFzXH7PNrhLsTSXR8tcbhP8": {"/ip4/203.0.113.10/tcp/4001"},
		},
	}
	service, err := NewService(&fakeStore{
		network:   want,
		networkOK: true,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	if got := service.Network(); !got.Equal(want) {
		t.Fatalf("❌ loaded network = %+v, want %+v", got, want)
	}
}

func TestNewServiceInvalidNetworkSettings(t *testing.T) {
	t.Parallel()

	service, err := NewService(&fakeStore{
		network: domain.Network{
			IPv6Enabled: true,
			NATPortMap:  false,
			PortStart:   80,
			PortCount:   0,
			Relays:      map[string][]string{"relay": {"/ip4/203.0.113.10/tcp/4001"}},
		},
		networkOK: true,
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	want := domain.Network{
		IPv6Enabled: true,
		NATPortMap:  false,
		PortStart:   4000,
		PortCount:   100,
		Relays:      map[string][]string{"relay": {"/ip4/203.0.113.10/tcp/4001"}},
	}
	if got := service.Network(); !got.Equal(want) {
		t.Fatalf("❌ repaired network = %+v, want %+v", got, want)
	}

	if _, err := NewService(&fakeStore{networkLoadErr: errors.New("boom")}); err == nil {
		t.Fatal("❌ NewService with a network load error succeeded, want error")
	}
}
