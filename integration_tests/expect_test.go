//go:build integration

package integration

import (
	"errors"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const documentMarker = `window.__ghostScenarioDoc = 1`

func markDocument(page playwright.Page) error {
	return poll(actionTimeout, func() (bool, error) {
		if _, err := page.Evaluate(documentMarker); err != nil {
			return false, err
		}
		return true, nil
	})
}

// expectReloaded waits for a full document reload. A marker is set on the old
// document; if only the URL fragment changes, the marker survives and the step
// fails.
func expectReloaded(page playwright.Page) error {
	err := poll(actionTimeout, func() (bool, error) {
		value, err := page.Evaluate(`window.__ghostScenarioDoc`)
		if err != nil {
			return false, err
		}
		return value == nil, nil
	})
	if err != nil {
		return errors.New("document did not reload")
	}
	return markDocument(page)
}

func expectURL(page playwright.Page, suffix string) error {
	return poll(actionTimeout, func() (bool, error) {
		return strings.HasSuffix(page.URL(), suffix), nil
	})
}

func poll(timeout time.Duration, fn func() (bool, error)) error {
	deadline := time.Now().Add(timeout)
	var lastErr error

	for {
		ok, err := fn()
		if ok {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return lastErr
			}
			return errors.New("timed out")
		}
		time.Sleep(pollInterval)
	}
}
