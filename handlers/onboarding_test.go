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
	if got := rr.Header().Get("HX-Redirect"); got != "/" {
		t.Fatalf("❌ HX-Redirect = %q, want /", got)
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
		`sse-swap="Paired,PairFailed"`,
		"restart Ghost Messenger",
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

	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), onboarding)(rr, req)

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

	Root("me", fakeAliaser{"me": "Alice"}, fakePendingMeets{}, newFakeQuickReactions(), onboarding)(rr, req)

	for _, want := range []string{
		onboarding.link,
		`src="/onboarding/qr"`,
		`sse-swap="Paired,PairFailed"`,
		"restart Ghost Messenger",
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
