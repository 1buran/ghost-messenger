//go:build integration

package integration

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

var (
	headed = flag.Bool("headed", false, "run the scenarios in a visible browser")
	slowMo = flag.Int("slow", 0, "slow down each browser action by milliseconds")
)

type headedLayout struct {
	width  int
	height int
	left   int
	top    int
	gap    int
}

// headedLayoutFor returns the outer window geometry in CSS pixels for headed
// mode. Each window is about a third of the display width and slightly below
// the available work area, leaving room for the frame, browser chrome and
// desktop panel; the two account windows are placed side by side. Headless
// runs keep Playwright's default viewport and return false.
func headedLayoutFor(ctx context.Context) (headedLayout, bool) {
	if !*headed {
		return headedLayout{}, false
	}

	workX, workY, width, height := screenWorkArea(ctx)
	scale := displayScale(ctx)
	if width <= 0 || height <= 0 {
		workX, workY, width, height = 0, 0, 1920, 1080
		scale = 1
	}

	// The X11 work area is in physical pixels, while window bounds are in CSS pixels.
	const (
		margin   = 10
		gap      = 8
		minWidth = 544 // Chromium enforces a 500 CSS px minimum content width.
	)
	logicalW := int(float64(width) / scale)
	logicalH := int(float64(height) / scale)
	windowW := max(logicalW/3, minWidth)
	if windowW*2+gap+2*margin > logicalW {
		windowW = max((logicalW-gap-2*margin)/2, minWidth)
	}
	windowH := max(logicalH-70, 400)
	return headedLayout{
		width:  windowW,
		height: windowH,
		left:   int(float64(workX)/scale) + margin,
		top:    int(float64(workY)/scale) + margin,
		gap:    gap,
	}, true
}

// positionWindow moves a Chromium window through the browser CDP session.
func positionWindow(page playwright.Page, left, top, width, height int) error {
	session, err := page.Context().NewCDPSession(page)
	if err != nil {
		return fmt.Errorf("failed to create CDP session: %w", err)
	}
	defer func() { _ = session.Detach() }()

	info, err := session.Send("Browser.getWindowForTarget", nil)
	if err != nil {
		return fmt.Errorf("failed to get window bounds: %w", err)
	}
	data, ok := info.(map[string]any)
	if !ok {
		return fmt.Errorf("unexpected window info type %T", info)
	}
	id, ok := data["windowId"]
	if !ok {
		return errors.New("window id is missing")
	}
	if _, err := session.Send("Browser.setWindowBounds", map[string]any{
		"windowId": id,
		"bounds": map[string]any{
			"left":        left,
			"top":         top,
			"width":       width,
			"height":      height,
			"windowState": "normal",
		},
	}); err != nil {
		return fmt.Errorf("failed to set window bounds: %w", err)
	}
	return nil
}

func displayScale(ctx context.Context) float64 {
	if value := os.Getenv("GDK_SCALE"); value != "" {
		if scale, err := strconv.ParseFloat(value, 64); err == nil && scale > 0 {
			return scale
		}
	}
	if runtime.GOOS != "linux" {
		return 1
	}
	if out, err := exec.CommandContext(ctx, "xfconf-query", "-c", "xsettings", "-p", "/Gdk/WindowScalingFactor").Output(); err == nil {
		if scale, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && scale > 0 {
			return scale
		}
	}
	if out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "scaling-factor").Output(); err == nil {
		fields := strings.Fields(string(out))
		if len(fields) > 0 {
			if scale, err := strconv.ParseFloat(fields[len(fields)-1], 64); err == nil && scale > 0 {
				return scale
			}
		}
	}
	return 1
}

func screenWorkArea(ctx context.Context) (int, int, int, int) {
	if runtime.GOOS != "linux" {
		return 0, 0, 0, 0
	}
	out, err := exec.CommandContext(ctx, "xprop", "-root", "_NET_WORKAREA").Output()
	if err != nil {
		return 0, 0, 0, 0
	}
	_, values, ok := strings.Cut(string(out), "=")
	if !ok {
		return 0, 0, 0, 0
	}
	parts := strings.Split(values, ",")
	if len(parts) < 4 {
		return 0, 0, 0, 0
	}
	x, errX := strconv.Atoi(strings.TrimSpace(parts[0]))
	y, errY := strconv.Atoi(strings.TrimSpace(parts[1]))
	width, errW := strconv.Atoi(strings.TrimSpace(parts[2]))
	height, errH := strconv.Atoi(strings.TrimSpace(parts[3]))
	if errX != nil || errY != nil || errW != nil || errH != nil {
		return 0, 0, 0, 0
	}
	return x, y, width, height
}

var (
	defaultAccounts = []string{"alice", "bobby"}
	accountAliases  = map[string]string{
		"alice": "Alice",
		"bobby": "Bobby",
		"denny": "Denny",
		"frank": "Frank",
	}
)

type flowOptions struct {
	demoDir    string
	viewport   *playwright.Size
	stylesheet string
	accounts   []string
}

func TestScenarios(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration scenarios in short mode")
	}

	files, err := filepath.Glob(filepath.Join("scenarios", "*.flow"))
	if err != nil {
		t.Fatalf("failed to list scenarios: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no scenarios found in scenarios/*.flow")
	}
	runFlowFiles(t, files, flowOptions{})
}

func runFlowFiles(t *testing.T, files []string, run flowOptions) {
	t.Helper()

	pw, err := playwright.Run()
	if err != nil {
		t.Fatalf("failed to start playwright: %v", err)
	}
	t.Cleanup(func() { _ = pw.Stop() })

	layout, headedMode := headedLayoutFor(t.Context())
	launch := playwright.BrowserTypeLaunchOptions{
		Headless: new(!*headed),
	}
	if headedMode {
		launch.Args = []string{fmt.Sprintf("--window-size=%d,%d", layout.width, layout.height)}
	}
	if *slowMo > 0 {
		launch.SlowMo = new(float64(*slowMo))
	}
	browser, err := pw.Chromium.Launch(launch)
	if err != nil {
		t.Fatalf("failed to launch chromium: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file) //nolint:gosec // paths come from the local scenarios glob
			if err != nil {
				t.Fatalf("failed to read scenario: %v", err)
			}
			steps, err := parseScenario(data)
			if err != nil {
				t.Fatalf("failed to parse scenario: %v", err)
			}

			accounts := run.accounts
			if len(accounts) == 0 {
				accounts = defaultAccounts
			}
			world := newWorld()
			urls := make(map[string]string, len(accounts))
			for _, name := range accounts {
				alias, ok := accountAliases[name]
				if !ok {
					t.Fatalf("unknown account %q", name)
				}
				acc := world.addAccount(t, alias)
				urls[name] = acc.start(t)
			}
			env := &scenarioEnv{
				urls:      urls,
				vars:      make(map[string]string),
				typeDelay: float64(*slowMo),
				demoDir:   run.demoDir,
			}
			for i, name := range accounts {
				options := playwright.BrowserNewPageOptions{}
				switch {
				case headedMode:
					// Let the page lay out into the real client area: a fixed
					// emulated viewport can be taller than the window once browser
					// chrome and window decorations are accounted for, which hides
					// the bottom composer.
					options.NoViewport = new(true)
				case run.viewport != nil:
					options.Viewport = run.viewport
				}
				page, err := browser.NewPage(options)
				if err != nil {
					t.Fatalf("failed to open page for %s: %v", name, err)
				}
				if run.stylesheet != "" {
					if err := page.AddInitScript(playwright.Script{Content: new(styleScript(run.stylesheet))}); err != nil {
						t.Fatalf("failed to add stylesheet for %s: %v", name, err)
					}
				}
				if headedMode {
					left := layout.left + i*(layout.width+layout.gap)
					if err := positionWindow(page, left, layout.top, layout.width, layout.height); err != nil {
						t.Fatalf("failed to position %s window: %v", name, err)
					}
				}
				p := page
				t.Cleanup(func() { _ = p.Close() })
				if env.pages == nil {
					env.pages = make(map[string]playwright.Page)
				}
				env.pages[name] = page
			}

			t.Cleanup(func() {
				if env.recording != nil {
					_ = env.stopRecording()
				}
			})
			if err := runScenario(env, steps); err != nil {
				t.Fatalf("scenario failed: %v", err)
			}
			if env.recording != nil {
				t.Fatalf("scenario ended with active recording %q", env.recording.name)
			}
		})
	}
}
