package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadAndClear(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.json")

	saved, err := Save(path, map[string]string{
		"sessionid":  "abc123",
		"csrftoken":  "csrf456",
		"ds_user_id": "999",
	})
	if err != nil {
		t.Fatalf("Save error: %v", err)
	}
	if !saved.IsAuthenticated() || saved.CSRFToken() != "csrf456" || saved.UserID() != "999" {
		t.Errorf("unexpected saved session: %+v", saved)
	}

	loaded := Load(path)
	if !loaded.IsAuthenticated() || loaded.Cookies["sessionid"] != "abc123" {
		t.Errorf("Load failed: %+v", loaded)
	}

	if err := Clear(path); err != nil {
		t.Fatalf("Clear error: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected session file to be removed")
	}
}

func TestLoadPlaywrightStorageState(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "pw_state.json")
	content := `{
		"cookies": [
			{"name": "sessionid", "value": "pw_sess", "domain": ".instagram.com"},
			{"name": "csrftoken", "value": "pw_csrf", "domain": ".instagram.com"},
			{"name": "other", "value": "ignored", "domain": ".example.com"}
		]
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	info := Load(path)
	if !info.IsAuthenticated() || info.Cookies["sessionid"] != "pw_sess" || info.CSRFToken() != "pw_csrf" {
		t.Errorf("unexpected Playwright state load: %+v", info)
	}
	if _, exists := info.Cookies["other"]; exists {
		t.Errorf("non-instagram cookie should not be loaded")
	}
}

func TestLoadEnvPrecedence(t *testing.T) {
	t.Setenv("IG_SESSION_ID", "env_sess")
	t.Setenv("IG_CSRF_TOKEN", "env_csrf")

	info := Load("")
	if info.Source != "env:IG_SESSION_ID" || info.Cookies["sessionid"] != "env_sess" || info.CSRFToken() != "env_csrf" {
		t.Errorf("unexpected env load: %+v", info)
	}
}

func TestSaveMetadataRoundTripAndIsolation(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.json")

	if _, err := Save(path, map[string]string{
		"sessionid": "abc123",
		"csrftoken": "csrf456",
	}); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	if err := SaveMetadata(path, "alice_ig", "4242"); err != nil {
		t.Fatalf("SaveMetadata error: %v", err)
	}

	loaded := Load(path)
	if loaded.Username != "alice_ig" {
		t.Errorf("expected Username alice_ig, got %q", loaded.Username)
	}
	if loaded.UserID() != "4242" {
		t.Errorf("expected UserID 4242, got %q", loaded.UserID())
	}
	if _, leaked := loaded.Cookies["_meta"]; leaked {
		t.Errorf("_meta must not be loaded into Cookies map: %+v", loaded.Cookies)
	}
	if strings.Contains(loaded.CookieHeader(), "_meta") || strings.Contains(loaded.CookieHeader(), "alice_ig") {
		t.Errorf("CookieHeader must not leak metadata: %q", loaded.CookieHeader())
	}

	// Saving a brand-new session should clear any previous account's username.
	if _, err := Save(path, map[string]string{
		"sessionid": "new_sess_999",
	}); err != nil {
		t.Fatalf("re-Save error: %v", err)
	}
	reloaded := Load(path)
	if reloaded.Username != "" {
		t.Errorf("expected empty Username after replacing session, got %q", reloaded.Username)
	}
}

func TestParsePolarisViewer(t *testing.T) {
	loggedInHTML := `<html><script>["PolarisViewer",[],{"ca_ab1709_autoplay_rollout_enabled":true,"data":{"biography":"hi {nested}","id":"3231473227","username":"alice_ig"},"id":"3231473227"},7365]</script></html>`
	u, uid, found := parsePolarisViewer(loggedInHTML)
	if !found || u != "alice_ig" || uid != "3231473227" {
		t.Fatalf("expected (alice_ig, 3231473227, true), got (%q, %q, %v)", u, uid, found)
	}

	loggedOutHTML := `<html><script>["PolarisViewer",[],{"ca_ab1709_autoplay_rollout_enabled":false,"data":null,"id":null},7365]</script></html>`
	u, uid, found = parsePolarisViewer(loggedOutHTML)
	if !found || u != "" || uid != "" {
		t.Fatalf("expected (\"\", \"\", true) for logged-out PolarisViewer, got (%q, %q, %v)", u, uid, found)
	}

	missingHTML := `<html><body>nothing here</body></html>`
	_, _, found = parsePolarisViewer(missingHTML)
	if found {
		t.Fatalf("expected found=false when PolarisViewer is absent")
	}
}
