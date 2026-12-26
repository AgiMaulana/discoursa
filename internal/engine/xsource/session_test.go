package xsource

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/session"
)

func TestSaveLoadMetadataAndClearSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x_session.json")

	if _, err := SaveSession(path, map[string]string{"auth_token": "only_token"}); err == nil {
		t.Fatalf("expected error when ct0 is missing")
	}

	saved, err := SaveSession(path, map[string]string{
		"auth_token": "tok_123",
		"ct0":        "csrf_456",
	})
	if err != nil {
		t.Fatalf("SaveSession error: %v", err)
	}
	if !IsAuthenticated(saved) {
		t.Fatalf("expected saved X session to be authenticated")
	}

	if err := SaveSessionMetadata(path, "@rsngprad", "42"); err != nil {
		t.Fatalf("SaveSessionMetadata error: %v", err)
	}

	loaded := LoadSession(path)
	if !IsAuthenticated(loaded) {
		t.Fatalf("expected loaded X session to be authenticated")
	}
	if loaded.Username != "rsngprad" {
		t.Errorf("expected username rsngprad, got %q", loaded.Username)
	}
	if loaded.Cookies["auth_token"] != "tok_123" || loaded.Cookies["ct0"] != "csrf_456" {
		t.Errorf("unexpected cookies after metadata save: %+v", loaded.Cookies)
	}

	if err := ClearSession(path); err != nil {
		t.Fatalf("ClearSession error: %v", err)
	}
	after := LoadSession(path)
	if IsAuthenticated(after) {
		t.Errorf("expected unauthenticated session after ClearSession")
	}
}

func TestVerifySessionViaSettingsAndFallback(t *testing.T) {
	origSettings := verifySettingsURL
	origCreds := verifyCredentialsURL
	t.Cleanup(func() {
		verifySettingsURL = origSettings
		verifyCredentialsURL = origCreds
	})

	sess := session.Info{
		Cookies: map[string]string{
			"auth_token": "tok_ok",
			"ct0":        "ct0_ok",
		},
	}

	t.Run("settings.json returns screen_name", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Csrf-Token") != "ct0_ok" {
				t.Errorf("expected X-Csrf-Token ct0_ok, got %q", r.Header.Get("X-Csrf-Token"))
			}
			fmt.Fprint(w, `{"screen_name":"agimaulana"}`)
		}))
		defer srv.Close()

		verifySettingsURL = srv.URL
		verifyCredentialsURL = srv.URL + "/unused"

		res := VerifySession(context.Background(), sess, srv.Client())
		if !res.Valid || res.Username != "agimaulana" {
			t.Fatalf("expected valid @agimaulana, got %+v", res)
		}
	})

	t.Run("401 rejected", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		verifySettingsURL = srv.URL
		verifyCredentialsURL = srv.URL

		res := VerifySession(context.Background(), sess, srv.Client())
		if res.Valid {
			t.Fatalf("expected invalid result on 401, got %+v", res)
		}
	})

	t.Run("fallback to verify_credentials.json", func(t *testing.T) {
		settingsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "server error", http.StatusInternalServerError)
		}))
		defer settingsSrv.Close()

		credsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"screen_name":"fallback_user","id_str":"998877"}`)
		}))
		defer credsSrv.Close()

		verifySettingsURL = settingsSrv.URL
		verifyCredentialsURL = credsSrv.URL

		res := VerifySession(context.Background(), sess, credsSrv.Client())
		if !res.Valid || res.Username != "fallback_user" || res.UserID != "998877" {
			t.Fatalf("expected fallback user, got %+v", res)
		}
	})
}

func TestXBrowserProfileHelpersAndLoginWallDetection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x-browser-profile")
	if HasBrowserProfileAt(dir) {
		t.Fatalf("expected no profile before creation")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Preferences"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	if !HasBrowserProfileAt(dir) {
		t.Fatalf("expected profile to exist")
	}
	if err := ResetBrowserProfileAt(dir); err != nil {
		t.Fatalf("ResetBrowserProfileAt: %v", err)
	}
	if HasBrowserProfileAt(dir) {
		t.Fatalf("expected profile removed after reset")
	}

	if !isXLoginWallURL("https://x.com/i/flow/login?redirect_after_login=%2Frsngprad") {
		t.Errorf("expected login flow URL to be detected as login wall")
	}
	if !isXLoginWallURL("https://x.com/login") {
		t.Errorf("expected /login URL to be detected as login wall")
	}
	if isXLoginWallURL("https://x.com/rsngprad/status/2136033866892841407") {
		t.Errorf("expected status URL not to be detected as login wall")
	}
}
