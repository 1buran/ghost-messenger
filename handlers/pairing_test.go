package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type fakePairingStarter struct {
	link        string
	validated   string
	validateErr error
	err         error
}

func (f *fakePairingStarter) ValidateLink(link string) error {
	f.validated = link
	return f.validateErr
}

func (f *fakePairingStarter) Pair(_ context.Context, link string) error {
	f.link = link
	return f.err
}

func TestPairDeviceStartsPairing(t *testing.T) {
	starter := &fakePairingStarter{}
	form := url.Values{"link": {"ghost://pair/device/peer?secret=abc"}}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/settings/pairing",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	PairDevice(starter)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusOK)
	}
	if starter.validated != form.Get("link") {
		t.Fatalf("❌ validated = %q, want %q", starter.validated, form.Get("link"))
	}
	if starter.link != form.Get("link") {
		t.Fatalf("❌ link = %q, want %q", starter.link, form.Get("link"))
	}
	for _, want := range []string{"Waiting for the device", `class="status pending"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), want)
		}
	}
	if got := rr.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("❌ Cache-Control = %q, want no-store", got)
	}
}

func TestPairDeviceRejectsEmptyLink(t *testing.T) {
	form := url.Values{"link": {" "}}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/settings/pairing",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	PairDevice(&fakePairingStarter{})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	for _, want := range []string{"Paste a pairing link", `class="input-error"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), want)
		}
	}
}

func TestPairDeviceRejectsInvalidLink(t *testing.T) {
	want := errors.New("invalid join token: expected a ghost://pair link")
	starter := &fakePairingStarter{validateErr: want}
	form := url.Values{"link": {"sdfsdfsdf"}}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/settings/pairing",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	PairDevice(starter)(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
	for _, text := range []string{want.Error(), `class="input-error"`} {
		if !strings.Contains(rr.Body.String(), text) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), text)
		}
	}
	if starter.link != "" {
		t.Fatalf("❌ Pair(%q) was called for an invalid link", starter.link)
	}
}

func TestPairDeviceReportsStartFailure(t *testing.T) {
	form := url.Values{"link": {"ghost://pair/device/peer?secret=abc"}}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/settings/pairing",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	PairDevice(&fakePairingStarter{err: errors.New("offline")})(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
	for _, want := range []string{"Failed to start pairing", `class="input-error"`} {
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("❌ body = %q, want it to contain %q", rr.Body.String(), want)
		}
	}
}

func TestPairDeviceRejectsGet(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/settings/pairing", nil)
	rr := httptest.NewRecorder()

	PairDevice(&fakePairingStarter{})(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("❌ status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}
