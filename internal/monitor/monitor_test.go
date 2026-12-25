package monitor

import (
	"context"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/engine"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func openMonitorTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "monitor.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestAccountLockOverlapPreventionAndStaleReclaim(t *testing.T) {
	lockDir := t.TempDir()
	t0 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

	l1, err := AcquireAccountLock(lockDir, "@brand_main", "worker-1", 10*time.Minute, t0)
	if err != nil {
		t.Fatalf("AcquireAccountLock 1 failed: %v", err)
	}
	// Concurrent acquire on same account must fail with ErrSessionBusy
	if _, err := AcquireAccountLock(lockDir, "brand_main", "worker-2", 10*time.Minute, t0.Add(2*time.Minute)); err != ErrSessionBusy {
		t.Fatalf("expected ErrSessionBusy for concurrent lock, got %v", err)
	}
	// Different account can run concurrently
	lOther, err := AcquireAccountLock(lockDir, "other_account", "worker-2", 10*time.Minute, t0.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("expected independent account lock to succeed: %v", err)
	}
	lOther.Release()

	// Simulated crash mid-run: after lease expires, worker-3 reclaims lock cleanly
	l3, err := AcquireAccountLock(lockDir, "@brand_main", "worker-3", 10*time.Minute, t0.Add(11*time.Minute))
	if err != nil {
		t.Fatalf("expected stale lock reclamation after TTL, got %v", err)
	}
	// l1 calling Release must NOT delete l3's lock
	l1.Release()
	if _, err := AcquireAccountLock(lockDir, "@brand_main", "worker-4", 10*time.Minute, t0.Add(12*time.Minute)); err != ErrSessionBusy {
		t.Fatalf("expected l3 lock to remain intact after l1.Release(), got %v", err)
	}
	l3.Release()
}

func TestRunDueAlertDedupCooldownBaselinePreservationAndPolicy(t *testing.T) {
	st := openMonitorTestStore(t)
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	// Seed baseline snapshot
	baseSnap, err := st.SaveSnapshotWithComments(store.Snapshot{
		Shortcode:   "LAUNCH1",
		Label:       "Baseline",
		CollectedAt: "2026-10-05T10:00:00Z",
	}, []models.Comment{
		{ID: "c1", Username: "fan1", Text: "Love it!", PostShortcode: "LAUNCH1"},
	})
	if err != nil {
		t.Fatalf("save baseline: %v", err)
	}

	// Create overdue watch rule (overdue by 6 hours -> must run ONCE, no catch-up burst)
	w, err := st.SaveWatchRule(store.WatchRule{
		Name:               "Launch Watch",
		TargetShortcodes:   []string{"LAUNCH1"},
		IntervalMinutes:    60,
		RequestLimit:       100,
		KeywordPack:        []string{"shipping", "delay"},
		MinNewCount:        1,
		SpikePctThreshold:  50,
		CooldownMinutes:    60,
		Enabled:            true,
		UseAI:              true, // Workspace has AllowBackgroundAI=false, so AI must be blocked!
		BaselineSnapshotID: baseSnap.ID,
		NextDueAt:          "2026-10-05T06:00:00Z",
	})
	if err != nil {
		t.Fatalf("SaveWatchRule: %v", err)
	}

	callCount := 0
	runner := &Runner{
		Store:    st,
		AIConfig: insights.NewFileOnlyConfigStore(t.TempDir()),
		LockDir:  t.TempDir(),
		NowFunc:  func() time.Time { return now },
		Scraper: func(ctx context.Context, cfg models.ScrapeConfig, sess *session.Info) (*models.ScrapeResult, error) {
			callCount++
			return &models.ScrapeResult{
				Shortcode:  "LAUNCH1",
				StopReason: "completed",
				Comments: []models.Comment{
					{ID: "c1", Username: "fan1", Text: "Love it!", PostShortcode: "LAUNCH1"},
					{ID: "c2", Username: "angry1", Text: "Broken bottle, shipping delay scam!", PostShortcode: "LAUNCH1"},
					{ID: "c3", Username: "buyer2", Text: "Where is my shipping update?", PostShortcode: "LAUNCH1"},
				},
			}, nil
		},
	}

	sums, err := runner.RunDue(context.Background(), 10)
	if err != nil || len(sums) != 1 || callCount != 1 {
		t.Fatalf("RunDue expected 1 execution (no catch-up burst), got sums=%d calls=%d err=%v", len(sums), callCount, err)
	}
	if len(sums[0].AlertsRaised) < 2 {
		t.Fatalf("expected risk + keyword + new_comments alerts, got %+v", sums[0].AlertsRaised)
	}
	if !strings.Contains(sums[0].AISkippedMsg, "background AI") {
		t.Errorf("expected background AI blocked by workspace policy, got %q", sums[0].AISkippedMsg)
	}

	// Next due must be now + 60m (no catch-up burst), and baseline must advance to new snapshot
	updated, _ := st.GetWatchRule(store.DefaultWorkspaceID, w.ID)
	if updated.NextDueAt != now.Add(60*time.Minute).Format(time.RFC3339) {
		t.Errorf("expected NextDueAt=%s, got %s", now.Add(60*time.Minute).Format(time.RFC3339), updated.NextDueAt)
	}
	if updated.BaselineSnapshotID == baseSnap.ID {
		t.Errorf("expected successful run to advance BaselineSnapshotID")
	}
	prevBaseline := updated.BaselineSnapshotID

	// Duplicate manual run inside cooldown window must suppress duplicate alerts
	sumDup, _ := runner.ExecuteWatch(context.Background(), *updated, "manual")
	if len(sumDup.AlertsRaised) != 0 {
		t.Errorf("expected duplicate alerts suppressed within cooldown window, got %d", len(sumDup.AlertsRaised))
	}

	// Auth expiry must pause watch and preserve successful baseline without leaking sessionid
	runner.Scraper = func(ctx context.Context, cfg models.ScrapeConfig, sess *session.Info) (*models.ScrapeResult, error) {
		return nil, &engine.AuthenticationError{Msg: "expired sessionid=SECRET123"}
	}
	_, _ = runner.ExecuteWatch(context.Background(), *updated, "scheduled")
	afterAuth, _ := st.GetWatchRule(store.DefaultWorkspaceID, w.ID)
	if !afterAuth.Paused || afterAuth.LastStatus != "auth_expired" {
		t.Errorf("expected watch paused on auth_expired, got %+v", afterAuth)
	}
	if strings.Contains(afterAuth.LastError, "SECRET123") {
		t.Errorf("credentials leaked into LastError: %q", afterAuth.LastError)
	}
	if afterAuth.BaselineSnapshotID != prevBaseline {
		t.Errorf("failed run must NOT overwrite previous successful baseline")
	}

	// Verify macOS LaunchAgent plist XML is well-formed
	plist := BuildMacLaunchAgentPlist("/usr/local/bin/ig-scraper", 900, "/tmp")
	if err := xml.Unmarshal([]byte(plist), new(any)); err != nil {
		t.Fatalf("generated LaunchAgent plist is not valid XML: %v", err)
	}
}
