package xsource

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/browserutils/kooky"
	_ "github.com/browserutils/kooky/browser/brave"
	_ "github.com/browserutils/kooky/browser/chrome"
	_ "github.com/browserutils/kooky/browser/chromium"
	_ "github.com/browserutils/kooky/browser/edge"
	_ "github.com/browserutils/kooky/browser/firefox"
	_ "github.com/browserutils/kooky/browser/opera"
	_ "github.com/browserutils/kooky/browser/safari"

	"github.com/AgiMaulana/discoursa/internal/session"
)

type browserCookieCandidate struct {
	browser   string
	profile   string
	isDefault bool
	cookies   map[string]string
}

func (c browserCookieCandidate) label() string {
	if c.profile != "" {
		return fmt.Sprintf("%s (%s)", c.browser, c.profile)
	}
	return c.browser
}

// ImportFromBrowsers scans locally installed browsers (Chrome, Brave, Edge,
// Chromium, Firefox, Safari, Opera) for an active X (x.com / twitter.com)
// session containing auth_token and ct0 cookies, persists it to targetPath,
// and returns the saved session and source browser label.
//
// If preferredBrowser is non-empty (e.g. "chrome", "firefox", "brave", "edge",
// "safari", "opera"), only matching browsers are scanned.
func ImportFromBrowsers(ctx context.Context, targetPath string, preferredBrowser string, client *http.Client) (session.Info, string, error) {
	preferred := strings.ToLower(strings.TrimSpace(preferredBrowser))
	if preferred == "auto" {
		preferred = ""
	}

	var (
		candidates      []browserCookieCandidate
		scannedStores   int
		storeIssues     []string
		discoveryErrors []string
		seenBrowsers    = make(map[string]bool)
		now             = time.Now()
	)

	for store, findErr := range kooky.TraverseCookieStores(ctx) {
		if ctx.Err() != nil {
			if store != nil {
				_ = store.Close()
			}
			return session.Info{}, "", ctx.Err()
		}
		if findErr != nil {
			msg := findErr.Error()
			low := strings.ToLower(msg)
			if !strings.Contains(low, "no such file") &&
				!strings.Contains(low, "cannot find the file") &&
				!strings.Contains(low, "cannot find the path") {
				if preferred == "" || strings.Contains(low, preferred) {
					discoveryErrors = append(discoveryErrors, msg)
				}
			}
			continue
		}
		if store == nil {
			continue
		}

		bName := strings.ToLower(strings.TrimSpace(store.Browser()))
		if preferred != "" && !strings.Contains(bName, preferred) {
			_ = store.Close()
			continue
		}

		scannedStores++
		seenBrowsers[store.Browser()] = true
		label := store.Browser()
		if prof := strings.TrimSpace(store.Profile()); prof != "" {
			label = fmt.Sprintf("%s (%s)", store.Browser(), prof)
		}

		// Read twitter.com first, then x.com so x.com cookies take precedence on overlap.
		cookies := make(map[string]string)
		var firstErr error
		for _, dom := range []string{"twitter.com", "x.com"} {
			for ck, err := range store.TraverseCookies(kooky.DomainHasSuffix(dom)) {
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				if ck == nil {
					continue
				}
				if !ck.Expires.IsZero() && ck.Expires.Before(now) {
					continue
				}
				name := strings.TrimSpace(ck.Name)
				val := strings.TrimSpace(ck.Value)
				if name != "" && val != "" {
					cookies[name] = val
				}
			}
		}

		isDef := store.IsDefaultProfile()
		prof := strings.TrimSpace(store.Profile())
		_ = store.Close()

		if cookies["auth_token"] != "" && cookies["ct0"] != "" {
			candidates = append(candidates, browserCookieCandidate{
				browser:   store.Browser(),
				profile:   prof,
				isDefault: isDef,
				cookies:   cookies,
			})
		} else if firstErr != nil {
			errMsg := firstErr.Error()
			low := strings.ToLower(errMsg)
			if !strings.Contains(low, "no such file") &&
				!strings.Contains(low, "cannot find the file") &&
				!strings.Contains(low, "cannot find the path") {
				storeIssues = append(storeIssues, fmt.Sprintf("%s: %s", label, errMsg))
			}
		}
	}

	if len(candidates) == 0 {
		allIssues := append(discoveryErrors, storeIssues...)
		return session.Info{}, "", noBrowserSessionError(preferred, scannedStores, seenBrowsers, allIssues)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].isDefault != candidates[j].isDefault {
			return candidates[i].isDefault
		}
		return strings.ToLower(candidates[i].browser) < strings.ToLower(candidates[j].browser)
	})

	chosen := candidates[0]
	if len(candidates) > 1 {
		for _, cand := range candidates {
			ver := VerifySession(ctx, session.Info{Cookies: cand.cookies}, client)
			if ver.Valid {
				chosen = cand
				break
			}
		}
	}

	saved, err := SaveSession(targetPath, chosen.cookies)
	if err != nil {
		return session.Info{}, "", err
	}
	return saved, chosen.label(), nil
}

func noBrowserSessionError(preferred string, scanned int, seenBrowsers map[string]bool, issues []string) error {
	target := "any installed browser"
	if preferred != "" {
		target = preferred
	}

	var (
		detail            string
		hasPermissionDeny bool
	)
	for _, iss := range issues {
		low := strings.ToLower(iss)
		if strings.Contains(low, "operation not permitted") || strings.Contains(low, "permission denied") {
			hasPermissionDeny = true
			break
		}
	}

	if len(issues) > 0 {
		if len(issues) > 3 {
			issues = issues[:3]
		}
		detail = " Details: " + strings.Join(issues, "; ")
	} else if scanned == 0 {
		detail = " (0 matching browser cookie stores found)"
	} else if len(seenBrowsers) > 0 {
		names := make([]string, 0, len(seenBrowsers))
		for b := range seenBrowsers {
			names = append(names, b)
		}
		sort.Strings(names)
		detail = fmt.Sprintf(" (checked %d store(s) across: %s — no x.com/twitter.com auth_token + ct0 found)", scanned, strings.Join(names, ", "))
	}

	switch runtime.GOOS {
	case "windows":
		return fmt.Errorf(
			"no active X session found in %s.%s Note: Chrome/Edge 127+ on Windows blocks external cookie decryption — use Browser Login or Firefox.",
			target, detail,
		)
	case "darwin":
		if hasPermissionDeny {
			subject := "your browser"
			if preferred != "" {
				subject = preferred
			}
			return fmt.Errorf(
				"macOS blocked access to %s's data folder (operation not permitted), so Keychain was never reached.%s. Grant Full Disk Access in System Settings → Privacy & Security → Full Disk Access, or use Browser Login (persistent) instead.",
				subject, detail,
			)
		}
		return fmt.Errorf(
			"no active X session found in %s.%s Sign in to x.com in your browser or use Browser Login (persistent) instead.",
			target, detail,
		)
	default:
		return fmt.Errorf(
			"no active X session found in %s.%s Sign in to x.com in your browser or use Browser Login (persistent) instead.",
			target, detail,
		)
	}
}
