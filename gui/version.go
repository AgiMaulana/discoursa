package main

import (
	"runtime/debug"
	"strings"
)

const (
	AppName       = "Discoursa"
	AppAuthor     = "Agi Maulana"
	AppLicense    = "MIT License"
	DefaultSemver = "1.0.0"
	RepoURL       = "https://github.com/AgiMaulana/discoursa/"
	AppreciateURL = "https://agimaulana.cv/appreciate/"
)

// Build metadata injected via -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = DefaultSemver
	commit  = "none"
	date    = "unknown"
)

// AppInfo describes the installed build and project links shown in the About dialog.
type AppInfo struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Commit        string `json:"commit,omitempty"`
	BuildDate     string `json:"build_date,omitempty"`
	License       string `json:"license"`
	Author        string `json:"author"`
	IsFree        bool   `json:"is_free"`
	RepoURL       string `json:"repo_url"`
	AppreciateURL string `json:"appreciate_url"`
}

func normalizeVersionLabel(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || v == "(devel)" {
		v = DefaultSemver
	}
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if v == "" {
		v = DefaultSemver
	}
	return "v" + v
}

func resolveBuildMetadata() (ver, rev, built string) {
	rawVer := strings.TrimSpace(version)
	rawRev := strings.TrimSpace(commit)
	rawDate := strings.TrimSpace(date)

	if bi, ok := debug.ReadBuildInfo(); ok && bi != nil {
		if (rawVer == "" || rawVer == DefaultSemver) && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			rawVer = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if (rawRev == "" || rawRev == "none") && s.Value != "" {
					rawRev = s.Value
				}
			case "vcs.time":
				if (rawDate == "" || rawDate == "unknown") && s.Value != "" {
					rawDate = s.Value
				}
			}
		}
	}

	ver = normalizeVersionLabel(rawVer)
	if rawRev != "" && rawRev != "none" {
		if len(rawRev) > 7 {
			rawRev = rawRev[:7]
		}
		rev = rawRev
	}
	if rawDate != "" && rawDate != "unknown" {
		built = rawDate
	}
	return ver, rev, built
}
