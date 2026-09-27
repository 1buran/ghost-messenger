package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/1buran/ghost-messenger/ghost/logging"
)

// uploadTimeout is generous: the APK is tens of megabytes.
const uploadTimeout = 15 * time.Minute

// maxUploadSize is the request body limit of the Cloudflare plan the Worker
// runs on. A bigger file is refused with 413 before the Worker sees it, so the
// command explains the size budget instead of reporting the status code alone.
const maxUploadSize = 100 << 20

// publisher uploads the built repository through the Worker in front of R2.
// The Worker accepts writes only with the admin token, so the read-only
// credentials the phone carries cannot change the repository. The size check
// afterwards reads the way the phone does, with the Basic credentials.
type publisher struct {
	client     *http.Client
	baseURL    string
	adminToken string
	basicUser  string
	basicPass  string
	log        *logging.Logger
}

// newPublisher returns a publisher for the given repository.
func newPublisher(cfg *publishConfig, log *logging.Logger) *publisher {
	return &publisher{
		client:     &http.Client{Timeout: uploadTimeout},
		baseURL:    cfg.repoURL,
		adminToken: cfg.adminToken,
		basicUser:  cfg.basicUser,
		basicPass:  cfg.basicPass,
		log:        log,
	}
}

// put uploads one repository file.
func (p *publisher) put(ctx context.Context, file upload, dir string) error {
	if file.size > maxUploadSize {
		return fmt.Errorf("failed to upload %s: %d bytes is over the %d byte request limit of the Worker, so drop unused ABIs from android/app/build.gradle or upload the file to R2 directly",
			file.name, file.size, int64(maxUploadSize))
	}
	path := filepath.Join(dir, filepath.FromSlash(file.name))
	source, err := os.Open(path) //nolint:gosec // the path is inside the repository the command just built
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", path, err)
	}
	defer func() { _ = source.Close() }()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, p.baseURL+"/"+file.name, source)
	if err != nil {
		return fmt.Errorf("failed to build the request for %s: %w", file.name, err)
	}
	req.Header.Set("Authorization", "Bearer "+p.adminToken)
	req.ContentLength = file.size

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to upload %s: %w", file.name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusForbidden {
		// The Worker answers 403 when ADMIN_TOKEN does not match, which is what
		// a value wrapped in quotes, escaped by a shell or left with a stray
		// character looks like from here.
		return fmt.Errorf("failed to upload %s: the Worker refused the admin token: check ADMIN_TOKEN in the publish file (the value is read literally, so it must not be wrapped in quotes or escaped)", file.name)
	}
	if resp.StatusCode != http.StatusCreated {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("failed to upload %s: %s: %s", file.name, resp.Status, strings.TrimSpace(string(detail)))
	}
	p.log.Success("uploaded", "file", file.name, "size", file.size)
	return nil
}

// verify checks the stored size, so a truncated upload is noticed before an
// index goes out that points at it. It reads with the Basic credentials, the
// way the phone will.
func (p *publisher) verify(ctx context.Context, file upload) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, p.baseURL+"/"+file.name, http.NoBody)
	if err != nil {
		return fmt.Errorf("failed to build the request for %s: %w", file.name, err)
	}
	req.SetBasicAuth(p.basicUser, p.basicPass)

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to verify %s: %w", file.name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to verify %s: %s", file.name, resp.Status)
	}
	if resp.ContentLength != file.size {
		return fmt.Errorf("failed to verify %s: stored %d bytes, uploaded %d", file.name, resp.ContentLength, file.size)
	}
	return nil
}
