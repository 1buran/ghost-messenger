//go:build integration

package integration

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	demoWidth  = 430
	demoHeight = 860
	// demoZoom doubles the recorded pixels while keeping the 430x860 layout:
	// Chromium's screencast captures at viewport CSS size, not DPR, so the
	// viewport is enlarged and CSS zoom restores the narrow layout.
	demoZoom = 2
)

// demoStylesheet renders the 430x860 layout at zoom and undoes the sm: and
// viewport-unit classes that the wider emulated viewport would otherwise
// activate. The x-pw-glass rule keeps the Playwright action cursor aligned.
func demoStylesheet(zoom int) string {
	scale := float64(zoom)
	return fmt.Sprintf(`
html { zoom: %g; }
x-pw-glass { zoom: %g !important; width: %g%% !important; height: %g%% !important; }
[class~="w-[92vw]"] { width: %gvw; }
[class~="max-h-[85vh]"] { max-height: %gvh; }
[class~="sm:block"] { display: none; }
[class~="sm:hidden"] { display: block; }
[class~="sm:gap-4"] { gap: 0.75rem; }
[class~="sm:items-center"] { align-items: flex-end; }
[class~="sm:rounded-xl"] { border-bottom-left-radius: 0; border-bottom-right-radius: 0; }
[class~="sm:grid-cols-[12rem_minmax(0,1fr)]"] { grid-template-columns: repeat(1, minmax(0, 1fr)); }
[class~="sm:col-start-1"], [class~="sm:col-start-2"] { grid-column-start: auto; }
[class~="sm:row-start-1"], [class~="sm:row-start-2"], [class~="sm:row-start-3"] { grid-row-start: auto; }
[class~="sm:col-span-2"] { grid-column: auto; }
`, scale, 1/scale, scale*100, scale*100, 92/scale, 85/scale)
}

var demoDir = flag.String("demo", "", "record demo flows from DIR into screenshots and clips")

type activeRecording struct {
	name string
	cast playwright.Screencast
}

func TestDemo(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping demo recording in short mode")
	}
	if *demoDir == "" {
		t.Skip("set -demo DIR to record demo flows")
	}

	dir, err := filepath.Abs(*demoDir)
	if err != nil {
		t.Fatalf("failed to resolve demo directory: %v", err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("failed to create demo directory: %v", err)
	}
	outputDir := filepath.Join(dir, "output")
	if err := os.MkdirAll(outputDir, 0o750); err != nil {
		t.Fatalf("failed to create demo output directory: %v", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.flow"))
	if err != nil {
		t.Fatalf("failed to list demo flows: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("no demo flows found in %s", dir)
	}

	runFlowFiles(t, files, flowOptions{
		demoDir: outputDir,
		viewport: &playwright.Size{
			Width:  demoWidth * demoZoom,
			Height: demoHeight * demoZoom,
		},
		stylesheet: demoStylesheet(demoZoom),
		accounts:   []string{"alice", "bobby", "denny", "frank"},
	})
}

func (e *scenarioEnv) takeScreenshot(page playwright.Page, name string) error {
	path, err := demoPath(e.demoDir, name, ".png")
	if err != nil {
		return err
	}
	if e.recording != nil {
		_ = e.recording.cast.HideActions()
		defer func() { _ = e.recording.cast.ShowActions(screencastActions()) }()
	}
	_, err = page.Screenshot(playwright.PageScreenshotOptions{
		Path:       new(path),
		Animations: playwright.ScreenshotAnimationsDisabled,
		Caret:      playwright.ScreenshotCaretHide,
		Scale:      playwright.ScreenshotScaleCss,
	})
	return err
}

func screencastActions() playwright.ScreencastShowActionsOptions {
	return playwright.ScreencastShowActionsOptions{
		Cursor: playwright.ScreencastCursorPointer,
		Style: &playwright.ScreencastActionStyle{
			Title: new("display: none"),
			Highlight: new(
				"outline: 2px solid #22d3ee; background: rgba(34,211,238,0.15); border-radius: 4px;",
			),
		},
	}
}

func (e *scenarioEnv) startRecording(account, name string) error {
	if e.recording != nil {
		return fmt.Errorf("recording %q is already active", e.recording.name)
	}
	path, err := demoPath(e.demoDir, name, ".webm")
	if err != nil {
		return err
	}
	page, ok := e.pages[account]
	if !ok {
		return fmt.Errorf("unknown account %q", account)
	}

	cast, err := page.Screencast()
	if err != nil {
		return fmt.Errorf("failed to create screencast: %w", err)
	}
	if err := cast.Start(playwright.ScreencastStartOptions{
		Path: new(path),
		Fps:  new(25),
		Size: &playwright.Size{
			Width:  demoWidth * demoZoom,
			Height: demoHeight * demoZoom,
		},
	}); err != nil {
		return fmt.Errorf("failed to start recording: %w", err)
	}
	_ = cast.ShowActions(screencastActions())
	e.recording = &activeRecording{name: name, cast: cast}
	return nil
}

func (e *scenarioEnv) stopRecording() error {
	if e.recording == nil {
		return errors.New("no active recording")
	}
	recording := e.recording
	e.recording = nil
	if err := recording.cast.Stop(); err != nil {
		return fmt.Errorf("failed to stop recording %q: %w", recording.name, err)
	}
	return nil
}

func (e *scenarioEnv) waitStep(arg string) error {
	ms, err := strconv.Atoi(strings.TrimSpace(arg))
	if err != nil || ms < 0 {
		return fmt.Errorf("wait expects milliseconds, got %q", arg)
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return nil
}

func styleScript(stylesheet string) string {
	return fmt.Sprintf(`(() => {
  const add = () => {
    const style = document.createElement("style");
    style.textContent = %s;
    document.documentElement.appendChild(style);
  };
  if (document.documentElement) {
    add();
    return;
  }
  new MutationObserver((_, observer) => {
    if (!document.documentElement) return;
    observer.disconnect();
    add();
  }).observe(document, { childList: true });
})()`, strconv.Quote(stylesheet))
}

func demoPath(dir, name, ext string) (string, error) {
	if dir == "" {
		return "", errors.New("demo mode is disabled: pass -demo DIR")
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", fmt.Errorf("invalid demo file name %q", name)
	}
	return filepath.Join(dir, name+ext), nil
}
