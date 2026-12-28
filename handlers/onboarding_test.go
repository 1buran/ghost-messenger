package handlers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeOnboarding struct {
	active    bool
	link      string
	created   bool
	createErr error
	joinErr   error
}

func (f *fakeOnboarding) Active() bool { return f.active }

func (f *fakeOnboarding) Link() string { return f.link }

func (f *fakeOnboarding) CreateAccount() error {
	f.created = true
	return f.createErr
}

func (f *fakeOnboarding) StartJoin() (string, error) {
	return f.link, f.joinErr
}

func TestCreateAccountCompletesOnboarding(t *testing.T) {
	onboarding := &fakeOnboarding{active: true}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/onboarding/create", nil)
	rr := httptest.NewRecorder()

	CreateAccount(onboarding)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if !onboarding.created {
		t.Fatal("❌ CreateAccount was not called")
	}
	if got := rr.Header().Get("HX-Redirect"); got != "/#roster" {
		t.Fatalf("❌ HX-Redirect = %q, want /#roster", got)
	}
	if got := rr.Header().Get("HX-Refresh"); got != "true" {
		t.Fatalf("❌ HX-Refresh = %q, want true", got)
	}
}

func TestJoinAccountRendersLink(t *testing.T) {
	onboarding := &fakeOnboarding{
		active: true,
		link:   "ghost://pair/device/peer?secret=abc",
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/onboarding/join", nil)
	rr := httptest.NewRecorder()

	JoinAccount(onboarding)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d: %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	for _, want := range []string{
		onboarding.link,
		`src="/onboarding/qr"`,
		`id="onboarding-status"`,
		`sse-swap="Paired,PairFailed,Sync-Contacts,Sync-Contacts-Done"`,
		"Waiting for the master...",
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q: %s", want, rr.Body.String())
		}
	}
}

func TestOnboardingQRReturnsImage(t *testing.T) {
	onboarding := &fakeOnboarding{link: "ghost://pair/device/peer?secret=abc"}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/onboarding/qr", nil)
	rr := httptest.NewRecorder()

	OnboardingQR(onboarding)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if got := rr.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("❌ Content-Type = %q, want image/png", got)
	}
	if !bytes.HasPrefix(rr.Body.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("❌ response is not a PNG: %q", rr.Body.Bytes())
	}
}

func TestOnboardingQRRequiresLink(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/onboarding/qr", nil)
	rr := httptest.NewRecorder()

	OnboardingQR(&fakeOnboarding{})(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestRootRendersOnboardingChoice(t *testing.T) {
	onboarding := &fakeOnboarding{active: true}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), onboarding, nil, nil, false)(rr, req)

	for _, want := range []string{
		`id="onboarding"`,
		"Create new account",
		"Join existing account",
		`hx-post="/onboarding/create"`,
		`hx-post="/onboarding/join"`,
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q", want)
		}
	}
}

func TestRootRendersOnboardingJoin(t *testing.T) {
	onboarding := &fakeOnboarding{
		active: true,
		link:   "ghost://pair/device/peer?secret=abc",
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), onboarding, nil, nil, false)(rr, req)

	for _, want := range []string{
		onboarding.link,
		`src="/onboarding/qr"`,
		`sse-swap="Paired,PairFailed,Sync-Contacts,Sync-Contacts-Done"`,
		"Waiting for the master...",
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q", want)
		}
	}
}

func TestCreateAccountRejectsGet(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/onboarding/create", nil)
	rr := httptest.NewRecorder()

	CreateAccount(&fakeOnboarding{})(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

type fakeContactsSyncer struct {
	synced    bool
	restart   bool
	requested bool
}

type fakeBootstrapGate struct {
	done bool
}

func (f *fakeBootstrapGate) BootstrapDone() bool { return f.done }

func (f *fakeContactsSyncer) Synced() bool { return f.synced }

func (f *fakeContactsSyncer) RestartRequired() bool { return f.restart }

func (f *fakeContactsSyncer) RequestContacts(context.Context) error {
	f.requested = true
	return nil
}

func TestRootRendersSyncContactsGate(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, &fakeContactsSyncer{synced: false}, nil, false)(rr, req)

	for _, want := range []string{
		`id="contacts-syncing"`,
		"Syncing contacts",
		"Step 2",
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q", want)
		}
	}

	rr = httptest.NewRecorder()
	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), nil, &fakeContactsSyncer{synced: true}, nil, false)(rr, req)
	if strings.Contains(rr.Body.String(), `id="contacts-syncing"`) {
		t.Fatal("❌ synced device still renders the sync contacts gate")
	}
}

func TestRootRendersRestartAfterContactSync(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	Root(
		"me",
		fakeAliaser{"me": "Alice"},
		fakePendingMeets{},
		newFakeQuickReactions(),
		&fakeOnboarding{active: true},
		&fakeContactsSyncer{synced: true, restart: true},
		nil,
		false,
	)(rr, req)

	for _, want := range []string{
		`id="onboarding-restart"`,
		"Pairing",
		"Quit Ghost Messenger",
	} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body does not contain %q", want)
		}
	}
	if strings.Contains(rr.Body.String(), "/onboarding/qr") {
		t.Fatal("❌ restart screen still renders the pairing QR code")
	}
}

func TestSyncContactsStatusWaitsForBootstrap(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/sync/contacts/status", nil)
	syncer := &fakeContactsSyncer{synced: true}
	gate := &fakeBootstrapGate{}
	rr := httptest.NewRecorder()

	SyncContactsStatus(syncer, gate)(rr, req)
	if rr.Header().Get("HX-Redirect") != "" {
		t.Fatal("❌ redirected before the message bootstrap finished")
	}
	if !strings.Contains(rr.Body.String(), "Syncing messages") {
		t.Fatalf("❌ body = %q, want a message-bootstrap status", rr.Body.String())
	}

	gate.done = true
	rr = httptest.NewRecorder()
	SyncContactsStatus(syncer, gate)(rr, req)
	if rr.Header().Get("HX-Redirect") != "/" {
		t.Fatalf("❌ redirect = %q, want /", rr.Header().Get("HX-Redirect"))
	}
}

func TestSyncContactsStatusGate(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/sync/contacts/status", nil)
	pending := &fakeContactsSyncer{synced: false}
	rr := httptest.NewRecorder()
	SyncContactsStatus(pending)(rr, req)
	if !pending.requested {
		t.Fatal("❌ pending status did not trigger a contact pull")
	}
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "Step 2. Syncing contacts...") {
		t.Fatalf("❌ pending status = %d %q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("HX-Redirect"); got != "" {
		t.Fatalf("❌ pending status redirect = %q, want empty", got)
	}

	synced := &fakeContactsSyncer{synced: true}
	rr = httptest.NewRecorder()
	SyncContactsStatus(synced)(rr, req)
	if synced.requested {
		t.Fatal("❌ synced status triggered an unnecessary contact pull")
	}
	if got := rr.Header().Get("HX-Redirect"); got != "/" {
		t.Fatalf("❌ synced status redirect = %q, want /", got)
	}
}
