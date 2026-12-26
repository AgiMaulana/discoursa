package browser

import (
	"strings"

	"github.com/chromedp/chromedp"
)

// Options configures a chromedp ExecAllocator for Discoursa browser sessions.
type Options struct {
	ExecPath    string
	UserDataDir string
	UserAgent   string
	Proxy       string
	Headed       bool
	WindowWidth  int
	WindowHeight int
}

// ExecAllocatorOptions builds the shared chromedp allocator options used across
// all browser login and scraping flows.
//
// In addition to chromedp's defaults, it disables browser component and
// auto-update mechanisms so spawned browser child processes do not attempt to
// modify their .app bundles on macOS (which triggers TCC App Management blocks
// attributed to Discoursa).
func ExecAllocatorOptions(cfg Options) []chromedp.ExecAllocatorOption {
	width := cfg.WindowWidth
	if width <= 0 {
		width = 1280
	}
	height := cfg.WindowHeight
	if height <= 0 {
		height = 900
	}

	opts := make([]chromedp.ExecAllocatorOption, 0, len(chromedp.DefaultExecAllocatorOptions)+14)
	opts = append(opts, chromedp.DefaultExecAllocatorOptions[:]...)

	if p := strings.TrimSpace(cfg.ExecPath); p != "" {
		opts = append(opts, chromedp.ExecPath(p))
	}
	if dir := strings.TrimSpace(cfg.UserDataDir); dir != "" {
		opts = append(opts, chromedp.UserDataDir(dir))
	}

	opts = append(opts,
		chromedp.Flag("headless", !cfg.Headed),
		chromedp.Flag("disable-gpu", !cfg.Headed),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-background-mode", true),
		chromedp.Flag("no-service-autorun", true),
		chromedp.Flag("simulate-outdated-no-au", "Tue, 31 Dec 2099 23:59:59 GMT"),
		chromedp.WindowSize(width, height),
	)

	if ua := strings.TrimSpace(cfg.UserAgent); ua != "" {
		opts = append(opts, chromedp.UserAgent(ua))
	}
	if proxy := strings.TrimSpace(cfg.Proxy); proxy != "" {
		opts = append(opts, chromedp.ProxyServer(proxy))
	}

	return opts
}
