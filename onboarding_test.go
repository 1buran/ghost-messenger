package ghost

import (
	"errors"
	"testing"
)

type fakeOnboardingStore struct {
	runtime map[string][]byte
}

func newFakeOnboardingStore() *fakeOnboardingStore {
	return &fakeOnboardingStore{runtime: make(map[string][]byte)}
}

func (f *fakeOnboardingStore) LoadRuntime(key string) ([]byte, bool, error) {
	value, ok := f.runtime[key]
	return value, ok, nil
}

func (f *fakeOnboardingStore) SaveRuntime(key string, value []byte) error {
	f.runtime[key] = value
	return nil
}

func (f *fakeOnboardingStore) DeleteRuntime(key string) error {
	delete(f.runtime, key)
	return nil
}

type fakeOnboardingJoiner struct {
	link string
	err  error
	name string
}

func (f *fakeOnboardingJoiner) StartJoin(name string) (string, error) {
	f.name = name
	return f.link, f.err
}

func TestOnboardingRequired(t *testing.T) {
	tests := []struct {
		name      string
		newDevice bool
		pending   bool
		done      bool
		master    bool
		want      bool
	}{
		{"new device", true, false, false, true, true},
		{"first launch restart", false, true, false, true, true},
		{"created account", false, false, true, true, false},
		{"legacy install", false, false, false, true, false},
		{"joined device", false, true, false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := onboardingRequired(tt.newDevice, tt.pending, tt.done, tt.master)
			if got != tt.want {
				t.Fatalf("❌ onboardingRequired() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOnboardingCreateAccountCompletes(t *testing.T) {
	store := newFakeOnboardingStore()
	store.runtime[onboardingPendingKey] = []byte{1}
	state := newOnboardingState(true, store, &fakeOnboardingJoiner{}, "Phone")

	if err := state.CreateAccount(); err != nil {
		t.Fatal("❌", err)
	}
	if state.Active() {
		t.Fatal("❌ onboarding is still active")
	}
	if state.Link() != "" {
		t.Fatalf("❌ link = %q, want empty", state.Link())
	}
	if _, ok := store.runtime[onboardingPendingKey]; ok {
		t.Fatal("❌ pending marker was not cleared")
	}
	if _, ok := store.runtime[onboardingDoneKey]; !ok {
		t.Fatal("❌ completion marker was not saved")
	}
}

func TestOnboardingStartJoinStoresLink(t *testing.T) {
	joiner := &fakeOnboardingJoiner{link: "ghost://pair/device/peer?secret=abc"}
	state := newOnboardingState(true, newFakeOnboardingStore(), joiner, "Phone")

	link, err := state.StartJoin()
	if err != nil {
		t.Fatal("❌", err)
	}
	if link != joiner.link || state.Link() != link {
		t.Fatalf("❌ link = %q, want %q", link, joiner.link)
	}
	if joiner.name != "Phone" {
		t.Fatalf("❌ joiner name = %q, want Phone", joiner.name)
	}
}

func TestOnboardingInactiveRejectsActions(t *testing.T) {
	state := newOnboardingState(false, newFakeOnboardingStore(), &fakeOnboardingJoiner{}, "Phone")

	if _, err := state.StartJoin(); err == nil {
		t.Fatal("❌ inactive onboarding started a join")
	}
	if err := state.CreateAccount(); err == nil {
		t.Fatal("❌ inactive onboarding created an account")
	}
}

func TestOnboardingStartJoinError(t *testing.T) {
	want := errors.New("offline")
	state := newOnboardingState(true, newFakeOnboardingStore(), &fakeOnboardingJoiner{err: want}, "Phone")

	if _, err := state.StartJoin(); !errors.Is(err, want) {
		t.Fatalf("❌ error = %v, want %v", err, want)
	}
	if state.Link() != "" {
		t.Fatalf("❌ link = %q, want empty", state.Link())
	}
}
