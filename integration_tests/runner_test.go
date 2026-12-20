//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	actionTimeout = 5 * time.Second
	pollInterval  = 50 * time.Millisecond
)

type step struct {
	line int
	cmd  string
	arg  string
	text string
}

type scenarioEnv struct {
	pages     map[string]playwright.Page
	urls      map[string]string
	vars      map[string]string
	typeDelay float64
	demoDir   string
	recording *activeRecording
}

func parseScenario(data []byte) ([]step, error) {
	var steps []step

	scanner := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}

		cmd, arg, _ := strings.Cut(text, " ")
		current := step{
			line: line,
			cmd:  cmd,
			arg:  strings.TrimSpace(arg),
		}
		if cmd == "fill-block" {
			if current.arg == "" {
				return nil, fmt.Errorf("line %d: fill-block expects a selector", line)
			}
			var body []string
			closed := false
			for scanner.Scan() {
				line++
				if scanner.Text() == "end" {
					closed = true
					break
				}
				body = append(body, scanner.Text())
			}
			if err := scanner.Err(); err != nil {
				return nil, fmt.Errorf("failed to read scenario: %w", err)
			}
			if !closed {
				return nil, fmt.Errorf("line %d: fill-block without end", current.line)
			}
			current.text = strings.Join(body, "\n")
		}
		steps = append(steps, current)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read scenario: %w", err)
	}
	return steps, nil
}

func runScenario(env *scenarioEnv, steps []step) error {
	const defaultAccount = "alice"

	current := defaultAccount
	timeout := new(float64(actionTimeout.Milliseconds()))

	for _, s := range steps {
		if s.cmd == "account" {
			name := strings.TrimSpace(s.arg)
			page, ok := env.pages[name]
			if !ok {
				return fmt.Errorf("line %d: unknown account %q", s.line, name)
			}
			if err := page.BringToFront(); err != nil {
				return fmt.Errorf("line %d: failed to focus account %q: %w", s.line, name, err)
			}
			current = name
			continue
		}

		page, ok := env.pages[current]
		if !ok {
			return fmt.Errorf("line %d: unknown account %q", s.line, current)
		}
		baseURL := env.urls[current]

		var err error
		switch s.cmd {
		case "open":
			err = openPage(page, baseURL+s.arg)
		case "click":
			err = page.Locator(s.arg).Click(playwright.LocatorClickOptions{Timeout: timeout})
		case "open-settings":
			visible, visErr := page.Locator("#nav-settings").IsVisible()
			switch {
			case visErr != nil:
				err = visErr
			case visible:
				err = page.Locator("#nav-settings").Click(playwright.LocatorClickOptions{Timeout: timeout})
			default:
				err = page.Locator(`nav button[aria-label="More sections"]`).Click(playwright.LocatorClickOptions{Timeout: timeout})
				if err == nil {
					err = page.Locator(`nav [role="menu"] button:has-text("Settings")`).Click(playwright.LocatorClickOptions{Timeout: timeout})
				}
			}
		case "fill":
			selector, text, ok := strings.Cut(s.arg, " ")
			if !ok || selector == "" {
				return fmt.Errorf("line %d: fill expects a selector and text", s.line)
			}
			err = page.Locator(selector).Fill(expandVars(strings.TrimSpace(text), env.vars), playwright.LocatorFillOptions{
				Timeout: timeout,
			})
		case "fill-block":
			err = page.Locator(s.arg).Fill(s.text, playwright.LocatorFillOptions{
				Timeout: timeout,
			})
		case "type":
			selector, text, ok := strings.Cut(s.arg, " ")
			if !ok || selector == "" {
				return fmt.Errorf("line %d: type expects a selector and text", s.line)
			}
			text = expandVars(strings.TrimSpace(text), env.vars)
			typeTimeout := float64(actionTimeout.Milliseconds()) + float64(len(text)+1)*env.typeDelay
			err = page.Locator(selector).PressSequentially(
				text,
				playwright.LocatorPressSequentiallyOptions{
					Delay:   new(env.typeDelay),
					Timeout: new(typeTimeout),
				},
			)
		case "value":
			fields := strings.Fields(s.arg)
			if len(fields) != 2 {
				return fmt.Errorf("line %d: value expects a selector and a variable name", s.line)
			}
			var got string
			got, err = page.Locator(fields[0]).InputValue(playwright.LocatorInputValueOptions{
				Timeout: timeout,
			})
			if err == nil && got == "" {
				err = fmt.Errorf("input %q is empty", fields[0])
			}
			if err == nil {
				env.vars[fields[1]] = got
			}
		case "expect-prefix":
			fields := strings.Fields(s.arg)
			if len(fields) != 2 {
				return fmt.Errorf("line %d: expect-prefix expects a variable and a prefix", s.line)
			}
			name := strings.TrimPrefix(fields[0], "$")
			got, ok := env.vars[name]
			if !ok {
				return fmt.Errorf("line %d: variable %q is not set", s.line, name)
			}
			if !strings.HasPrefix(got, fields[1]) {
				err = fmt.Errorf("value %q does not start with %q", got, fields[1])
			}
		case "expect-reloaded":
			err = expectReloaded(page)
		case "expect-url":
			err = expectURL(page, s.arg)
		case "expect-visible":
			err = page.Locator(s.arg).WaitFor(playwright.LocatorWaitForOptions{
				State:   playwright.WaitForSelectorStateVisible,
				Timeout: timeout,
			})
		case "expect-absent":
			err = page.Locator(s.arg).WaitFor(playwright.LocatorWaitForOptions{
				State:   playwright.WaitForSelectorStateDetached,
				Timeout: timeout,
			})
		case "screenshot":
			err = env.takeScreenshot(page, s.arg)
		case "record-start":
			err = env.startRecording(current, s.arg)
		case "record-stop":
			err = env.stopRecording()
		case "wait":
			err = env.waitStep(s.arg)
		default:
			return fmt.Errorf("line %d: unknown command %q", s.line, s.cmd)
		}
		if err != nil {
			return fmt.Errorf("line %d: %s %s: %w", s.line, s.cmd, s.arg, err)
		}
	}
	return nil
}

func expandVars(text string, vars map[string]string) string {
	return os.Expand(text, func(name string) string {
		if value, ok := vars[name]; ok {
			return value
		}
		return "$" + name
	})
}

func openPage(page playwright.Page, url string) error {
	if _, err := page.Goto(url); err != nil {
		return err
	}
	return markDocument(page)
}
