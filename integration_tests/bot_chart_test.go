//go:build integration

package integration

import (
	"html"
	"os"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// TestBotChartSDK renders the built bot web SDK in a browser: a valid
// data-chart draws an SVG chart, an invalid payload keeps the fallback text,
// peer labels stay text (never HTML) and a touch tap shows the tooltip. Run
// `npm run build` first: the test executes the built static/dist/sdk.js.
func TestBotChartSDK(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping bot chart render test in short mode")
	}

	bundle, err := os.ReadFile("../static/dist/sdk.js")
	if err != nil {
		t.Fatalf("failed to read the built bot sdk (run npm run build): %v", err)
	}

	pw, err := playwright.Run()
	if err != nil {
		t.Fatalf("failed to start playwright: %v", err)
	}
	t.Cleanup(func() { _ = pw.Stop() })

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{Headless: new(true)})
	if err != nil {
		t.Fatalf("failed to launch chromium: %v", err)
	}
	t.Cleanup(func() { _ = browser.Close() })

	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport:          &playwright.Size{Width: 380, Height: 420},
		DeviceScaleFactor: new(2.0),
		HasTouch:          new(true),
		IsMobile:          new(true),
	})
	if err != nil {
		t.Fatalf("failed to create browser context: %v", err)
	}
	t.Cleanup(func() { _ = ctx.Close() })

	page, err := ctx.NewPage()
	if err != nil {
		t.Fatalf("failed to create page: %v", err)
	}
	page.On("pageerror", func(err error) { t.Errorf("❌ page error: %v", err) })

	valid := `{"type":"line","labels":["Mon","Tue","Wed","Thu","Fri","Sat","Sun"],` +
		`"series":[{"label":"High °C","values":[6,7,9,8,10,9,7]},{"label":"Low °C","values":[2,1,3,4,5,4,2]}],"unit":"°"}`
	invalid := `{"type":"line","labels":["Mon"],"series":[{"label":"x","values":[1,2]}]}`
	markup := `<script>` + string(bundle) + `</script>`

	doc := `<!doctype html><html><head><meta charset="utf-8"><style>
body { margin: 0; background: #0d0221; color: #e2e8f0; font-family: monospace; }
.bubble { width: 340px; margin: 20px; padding: 8px; box-sizing: border-box; border: 1px solid #5a189a; background: #12062a; }
.bot-chart { position: relative; }
.bot-chart svg { display: block; width: 100%; height: auto; }
.bot-chart-legend { display: flex; gap: 10px; font-size: 10px; }
.bot-chart-legend span { display: inline-flex; align-items: center; gap: 4px; }
.bot-chart-legend i { width: 7px; height: 7px; border-radius: 50%; display: inline-block; }
.bot-chart-tip { position: absolute; display: none; background: #1a0a2e; border: 1px solid #5a189a; padding: 4px 6px; font-size: 10px; }
.bot-chart-tip i { display: inline-block; width: 7px; height: 7px; border-radius: 50%; margin-right: 4px; }
</style></head><body>
<div class="bubble"><div class="bot-chart" data-chart="` + html.EscapeString(valid) + `"><span class="bot-slate-200">fallback</span></div></div>
<div class="bubble"><div class="bot-chart" data-chart="` + html.EscapeString(invalid) + `"><span class="bot-slate-200">fallback text</span></div></div>
` + markup + `</body></html>`

	if err := page.SetContent(doc); err != nil {
		t.Fatalf("failed to set page content: %v", err)
	}

	if _, err := page.WaitForFunction(`() => document.querySelectorAll(".bot-chart svg").length === 1`, nil); err != nil {
		t.Fatalf("failed to wait for the chart to render: %v", err)
	}

	result, err := page.Evaluate(`() => {
		const charts = document.querySelectorAll(".bot-chart");
		const svg = charts[0].querySelector("svg");
		return {
			rendered: charts[0].dataset.botChartReady === "1",
			invalidFallback:
				(charts[1].dataset.botChartReady || "") === "" &&
				charts[1].querySelectorAll("svg").length === 0 &&
				charts[1].textContent === "fallback text",
			labels: [...svg.querySelectorAll("text")].map((node) => node.textContent),
			legend: charts[0].querySelector(".bot-chart-legend").textContent,
		};
	}`)
	if err != nil {
		t.Fatalf("failed to inspect the rendered chart: %v", err)
	}
	state, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("unexpected chart state type %T", result)
	}
	if state["rendered"] != true {
		t.Fatalf("❌ valid chart is not marked ready: %v", state["rendered"])
	}
	if state["invalidFallback"] != true {
		t.Fatalf("❌ invalid chart changed the fallback: %v", state)
	}
	labels, _ := state["labels"].([]any)
	joined := ""
	for _, label := range labels {
		text, _ := label.(string)
		joined += text + "\n"
	}
	legend, _ := state["legend"].(string)
	joined += legend
	for _, want := range []string{"Mon", "Thu", "Sun", "High °C", "Low °C"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("❌ chart labels %q do not contain %q", joined, want)
		}
	}

	// Peer labels are drawn as SVG text nodes, never parsed as HTML.
	if _, err := page.Evaluate(`() => {
		const chart = document.createElement("div");
		chart.className = "bot-chart";
		chart.dataset.chart = JSON.stringify({ type: "line", labels: ["<img src=x>", "Tue"], series: [{ label: "<b>x</b>", values: [1, 2] }] });
		document.body.appendChild(chart);
		window.GhostBotSDK.render(document);
	}`); err != nil {
		t.Fatalf("failed to render the peer label chart: %v", err)
	}
	injected, err := page.Evaluate(`() => ({
		noHTMLNodes: document.querySelectorAll(".bot-chart img, .bot-chart b").length === 0,
	})`)
	if err != nil {
		t.Fatalf("failed to inspect injected labels: %v", err)
	}
	injectedState, ok := injected.(map[string]any)
	if !ok {
		t.Fatalf("unexpected injected state type %T", injected)
	}
	if injectedState["noHTMLNodes"] != true {
		t.Fatalf("❌ peer labels became HTML nodes: %v", injectedState)
	}

	// A touch tap over the plot shows the tooltip with the nearest day.
	box, err := page.Locator(".bot-chart svg").First().BoundingBox()
	if err != nil {
		t.Fatalf("failed to measure the chart: %v", err)
	}
	if err := page.Touchscreen().Tap(int(box.X+box.Width*0.55), int(box.Y+box.Height*0.45)); err != nil {
		t.Fatalf("failed to tap the chart: %v", err)
	}
	if _, err := page.WaitForFunction(`() => document.querySelector(".bot-chart-tip")?.style.display === "block"`, nil); err != nil {
		t.Fatalf("failed to wait for the chart tooltip: %v", err)
	}
	tip, err := page.Evaluate(`() => document.querySelector(".bot-chart-tip").textContent`)
	if err != nil {
		t.Fatalf("failed to read the chart tooltip: %v", err)
	}
	tipText, _ := tip.(string)
	for _, want := range []string{"Thu", "High °C: 8°", "Low °C: 4°"} {
		if !strings.Contains(tipText, want) {
			t.Fatalf("❌ chart tooltip %q does not contain %q", tipText, want)
		}
	}
}
