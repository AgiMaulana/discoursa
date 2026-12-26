package browser

import (
	"context"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestExecAllocatorOptions_SuppressesAutoUpdatersAndAppliesConfig(t *testing.T) {
	var capturedArgs []string
	var capturedPath string

	opts := ExecAllocatorOptions(Options{
		ExecPath:     "/usr/bin/true",
		UserDataDir:  "/tmp/discoursa-test-profile",
		UserAgent:    "DiscoursaTest/1.0",
		Proxy:        "http://127.0.0.1:8888",
		Headed:       false,
		WindowWidth:  1440,
		WindowHeight: 960,
	})
	opts = append(opts, chromedp.ModifyCmdFunc(func(cmd *exec.Cmd) {
		capturedPath = cmd.Path
		capturedArgs = append([]string(nil), cmd.Args...)
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	// Starting the context invokes ModifyCmdFunc right before exec; /usr/bin/true exits immediately.
	_ = chromedp.Do(browserCtx, chromedp.Navigate("about:blank"))

	if capturedPath == "" {
		t.Fatal("expected ModifyCmdFunc to be invoked with command path")
	}

	requiredFlags := []string{
		"--disable-component-update",
		"--disable-background-mode",
		"--no-service-autorun",
		"--simulate-outdated-no-au=Tue, 31 Dec 2099 23:59:59 GMT",
		"--disable-blink-features=AutomationControlled",
		"--no-first-run",
		"--no-default-browser-check",
		"--headless",
		"--disable-gpu",
		"--mute-audio",
		"--user-data-dir=/tmp/discoursa-test-profile",
		"--user-agent=DiscoursaTest/1.0",
		"--proxy-server=http://127.0.0.1:8888",
		"--window-size=1440,960",
	}
	for _, want := range requiredFlags {
		if !slices.Contains(capturedArgs, want) {
			t.Errorf("missing expected flag %q in args: %v", want, capturedArgs)
		}
	}
}

func TestExecAllocatorOptions_HeadedMode(t *testing.T) {
	var capturedArgs []string

	opts := ExecAllocatorOptions(Options{
		ExecPath: "/usr/bin/true",
		Headed:   true,
	})
	opts = append(opts, chromedp.ModifyCmdFunc(func(cmd *exec.Cmd) {
		capturedArgs = append([]string(nil), cmd.Args...)
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	_ = chromedp.Do(browserCtx, chromedp.Navigate("about:blank"))

	for _, forbidden := range []string{"--headless", "--disable-gpu"} {
		if slices.Contains(capturedArgs, forbidden) {
			t.Errorf("did not expect flag %q in headed mode args: %v", forbidden, capturedArgs)
		}
	}
	if !slices.Contains(capturedArgs, "--window-size=1280,900") {
		t.Errorf("expected default window size --window-size=1280,900 in args: %v", capturedArgs)
	}
}
