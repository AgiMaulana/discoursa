package monitor

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/engine"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/store"
)

const AlertRuleVersion = "v1"

// ScrapeFunc abstracts comment scraping for unit tests and shared GUI/CLI execution.
type ScrapeFunc func(ctx context.Context, cfg models.ScrapeConfig, sess *session.Info) (*models.ScrapeResult, error)

// Runner executes due or manual social listening refreshes safely across processes.
type Runner struct {
	Store       *store.Store
	AIConfig    *insights.ConfigStore
	LockDir     string
	WorkerID    string
	Scraper     ScrapeFunc
	NowFunc     func() time.Time
	DefaultSess string
}

// RunSummary reports the result of executing a single watch refresh.
type RunSummary struct {
	WatchID      string              `json:"watch_id"`
	Run          *store.WatchRun     `json:"run"`
	Snapshot     *store.Snapshot     `json:"snapshot,omitempty"`
	AlertsRaised []store.AlertRecord `json:"alerts_raised,omitempty"`
	AIExecuted   bool                `json:"ai_executed"`
	AISkippedMsg string              `json:"ai_skipped_msg,omitempty"`
}

func (r *Runner) now() time.Time {
	if r.NowFunc != nil {
		return r.NowFunc().UTC()
	}
	return time.Now().UTC()
}

func (r *Runner) workerID() string {
	if strings.TrimSpace(r.WorkerID) != "" {
		return r.WorkerID
	}
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}

func (r *Runner) scrape(ctx context.Context, cfg models.ScrapeConfig, sess *session.Info) (*models.ScrapeResult, error) {
	if r.Scraper != nil {
		return r.Scraper(ctx, cfg, sess)
	}
	return engine.Scrape(ctx, cfg, sess, nil)
}

// RunDue claims all currently due enabled/unpaused watches and runs each once (no catch-up burst).
func (r *Runner) RunDue(ctx context.Context, maxJobs int) ([]RunSummary, error) {
	if r.Store == nil {
		return nil, errors.New("store is required")
	}
	now := r.now()
	nowStr := now.Format(time.RFC3339)
	leaseUntil := now.Add(15 * time.Minute).Format(time.RFC3339)

	claimed, err := r.Store.ClaimDueWatches(nowStr, r.workerID(), leaseUntil, maxJobs)
	if err != nil {
		return nil, err
	}
	results := make([]RunSummary, 0, len(claimed))
	for _, w := range claimed {
		sum, _ := r.ExecuteWatch(ctx, w, "scheduled")
		results = append(results, sum)
	}
	return results, nil
}

// ExecuteWatch runs a single watch refresh (either scheduled or manual), respecting session locks,
// auth/rate-limit backoff, baseline preservation on partial failures, and workspace AI policy.
func (r *Runner) ExecuteWatch(ctx context.Context, w store.WatchRule, trigger string) (RunSummary, error) {
	now := r.now()
	nowStr := now.Format(time.RFC3339)
	if trigger == "" {
		trigger = "manual"
	}

	run := store.WatchRun{
		WorkspaceID: w.WorkspaceID,
		WatchID:     w.ID,
		Trigger:     trigger,
		StartedAt:   nowStr,
		Status:      "running",
		BaselineID:  w.BaselineSnapshotID,
	}
	savedRun, err := r.Store.SaveWatchRun(run)
	if err != nil {
		return RunSummary{WatchID: w.ID}, err
	}
	run = *savedRun

	// Acquire process-safe lock per bound account
	acctKey := w.BoundAccount
	if acctKey == "" {
		acctKey = w.SessionPath
	}
	lock, lerr := AcquireAccountLock(r.LockDir, acctKey, r.workerID(), 15*time.Minute, now)
	if lerr != nil {
		run.Status = "error"
		run.FinishedAt = r.now().Format(time.RFC3339)
		run.ErrorMessage = "Account session busy; deferred to next check"
		_, _ = r.Store.SaveWatchRun(run)
		w.LeasedBy = ""
		w.LeasedUntil = ""
		w.NextDueAt = now.Add(5 * time.Minute).Format(time.RFC3339)
		_, _ = r.Store.SaveWatchRule(w)
		return RunSummary{WatchID: w.ID, Run: &run}, lerr
	}
	defer lock.Release()

	// Load & verify bound session path (without exposing cookies in any error/log)
	sessPath := w.SessionPath
	if sessPath == "" {
		sessPath = r.DefaultSess
	}
	sess := session.Load(sessPath)
	if r.Scraper == nil && !sess.IsAuthenticated() {
		return r.handleWatchError(w, run, now, &engine.AuthenticationError{Msg: "No authenticated Instagram session found for background monitoring"})
	}
	if w.BoundAccount != "" && sess.Username != "" && !strings.EqualFold(strings.TrimPrefix(w.BoundAccount, "@"), strings.TrimPrefix(sess.Username, "@")) {
		return r.handleWatchError(w, run, now, &engine.AuthenticationError{Msg: "Saved Instagram session account does not match watch rule's bound account"})
	}

	// Collect comments across target shortcodes using API engine only (no unintended browser fallback on auth/throttle).
	var allComments []models.Comment
	var warnings []string
	var anyPartial bool
	for _, sc := range w.TargetShortcodes {
		cfg := models.DefaultScrapeConfig(sc)
		cfg.Limit = w.RequestLimit
		cfg.IncludeReplies = w.IncludeReplies
		cfg.Engine = models.EngineAPI
		cfg.SessionPath = sessPath

		res, serr := r.scrape(ctx, cfg, &sess)
		if serr != nil {
			var authErr *engine.AuthenticationError
			var rateErr *engine.RateLimitError
			if errors.As(serr, &authErr) || errors.As(serr, &rateErr) {
				return r.handleWatchError(w, run, now, serr)
			}
			anyPartial = true
			warnings = append(warnings, fmt.Sprintf("%s: %v", sc, sanitizeErrorMessage(serr.Error())))
			continue
		}
		if len(res.Warnings) > 0 || res.StopReason == "partial" {
			anyPartial = true
			warnings = append(warnings, res.Warnings...)
		}
		allComments = append(allComments, res.Comments...)
	}

	if len(allComments) == 0 && anyPartial {
		return r.handleWatchError(w, run, now, errors.New(strings.Join(warnings, "; ")))
	}

	// Save observed snapshot (pinned so history pruning never deletes monitoring baselines)
	snapStatus := "ok"
	if anyPartial {
		snapStatus = "partial"
	}
	primarySC := w.TargetShortcodes[0]
	coverageNote := fmt.Sprintf("Collected %d comments (limit=%d, replies=%v)", len(allComments), w.RequestLimit, w.IncludeReplies)
	if w.RequestLimit > 0 && len(allComments) >= w.RequestLimit {
		coverageNote += " · Capped snapshot (deleted status cannot be inferred from capped window)"
	}
	if anyPartial {
		coverageNote += " · Partial collection (previous successful baseline preserved)"
	}

	snap, serr := r.Store.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:    w.WorkspaceID,
		CampaignID:     w.CampaignID,
		Shortcode:      primarySC,
		Kind:           w.TargetType,
		Label:          fmt.Sprintf("[Watch] %s", w.Name),
		SourceType:     "monitor",
		CollectedAt:    r.now().Format(time.RFC3339),
		RequestLimit:   w.RequestLimit,
		IncludeReplies: w.IncludeReplies,
		Status:         snapStatus,
		Warnings:       warnings,
		Pinned:         true,
	}, allComments)
	if serr != nil {
		return r.handleWatchError(w, run, now, serr)
	}

	// Load baseline comments (last successful comparable snapshot)
	var baselineComments []models.Comment
	if w.BaselineSnapshotID != "" {
		baselineComments, _ = r.Store.LoadSnapshotComments(w.WorkspaceID, w.BaselineSnapshotID)
	}

	// Evaluate newly observed comments, keywords, risk matches, and alerts
	eval := EvaluateWatchDiff(w, baselineComments, allComments, coverageNote)
	run.SnapshotID = snap.ID
	run.NewCommentCount = len(eval.NewComments)
	run.KeywordMatches = len(eval.KeywordMatchIDs)
	run.RiskMatches = len(eval.RiskMatchIDs)
	run.CoverageNote = coverageNote
	run.Status = snapStatus
	run.FinishedAt = r.now().Format(time.RFC3339)
	_, _ = r.Store.SaveWatchRun(run)

	// Emit deduplicated alerts respecting cooldown window
	var raised []store.AlertRecord
	bucket := now.Truncate(time.Duration(max(5, w.CooldownMinutes)) * time.Minute).Format("20060102T1504")
	for _, cand := range eval.CandidateAlerts {
		cand.WorkspaceID = w.WorkspaceID
		cand.WatchID = w.ID
		cand.RunID = run.ID
		cand.RuleVersion = AlertRuleVersion
		cand.EventKey = fmt.Sprintf("%s:%s:%s", w.ID, bucket, cand.RuleType)
		cand.CoverageNote = coverageNote
		cand.CreatedAt = r.now().Format(time.RFC3339)
		if created, ok, _ := r.Store.CreateAlertIfNew(cand); ok && created != nil {
			raised = append(raised, *created)
		}
	}

	// Enforce workspace policy for optional background AI sentiment check
	sum := RunSummary{
		WatchID:      w.ID,
		Run:          &run,
		Snapshot:     snap,
		AlertsRaised: raised,
	}
	if w.UseAI && len(eval.NewComments) > 0 {
		pol, _ := r.Store.GetAIPolicy(w.WorkspaceID)
		var globalCfg insights.PublicConfig
		if r.AIConfig != nil {
			globalCfg = r.AIConfig.GetPublicConfig()
		}
		eff := insights.ResolveEffectivePolicy(globalCfg, pol)
		if verr := insights.ValidatePolicyForExecution(eff, pol, true); verr != nil {
			sum.AISkippedMsg = verr.Error()
		} else {
			sum.AISkippedMsg = "Background AI policy validated (ready for optional sentiment run)"
		}
	}

	// Advance baseline ONLY on complete successful run; partial runs preserve last successful baseline!
	w.LastRunAt = run.FinishedAt
	w.LastStatus = snapStatus
	w.LastError = strings.Join(warnings, "; ")
	w.LeasedBy = ""
	w.LeasedUntil = ""
	if !anyPartial {
		w.BaselineSnapshotID = snap.ID
		w.LastSuccessAt = run.FinishedAt
		w.ConsecutiveFailures = 0
	}
	// Schedule strictly from now + interval (prevents catch-up burst after wake/offline)
	w.NextDueAt = now.Add(time.Duration(max(15, w.IntervalMinutes)) * time.Minute).Format(time.RFC3339)
	_, _ = r.Store.SaveWatchRule(w)

	return sum, nil
}

func (r *Runner) handleWatchError(w store.WatchRule, run store.WatchRun, now time.Time, err error) (RunSummary, error) {
	cleanMsg := sanitizeErrorMessage(err.Error())
	var authErr *engine.AuthenticationError
	var rateErr *engine.RateLimitError

	w.ConsecutiveFailures++
	w.LastRunAt = r.now().Format(time.RFC3339)
	w.LastError = cleanMsg
	w.LeasedBy = ""
	w.LeasedUntil = ""

	switch {
	case errors.As(err, &authErr):
		run.Status = "auth_expired"
		w.LastStatus = "auth_expired"
		w.Paused = true // Pause automatically on expired login / security challenge
	case errors.As(err, &rateErr):
		run.Status = "rate_limited"
		w.LastStatus = "rate_limited"
		// Bounded exponential cooldown (cap at 24h)
		mult := math.Pow(2, float64(min(w.ConsecutiveFailures, 5)))
		backoff := time.Duration(float64(max(15, w.IntervalMinutes))*mult) * time.Minute
		if backoff > 24*time.Hour {
			backoff = 24 * time.Hour
		}
		w.NextDueAt = now.Add(backoff).Format(time.RFC3339)
	default:
		run.Status = "error"
		w.LastStatus = "error"
		mult := math.Pow(2, float64(min(w.ConsecutiveFailures, 4)))
		backoff := time.Duration(float64(max(15, w.IntervalMinutes))*mult) * time.Minute
		if backoff > 12*time.Hour {
			backoff = 12 * time.Hour
		}
		w.NextDueAt = now.Add(backoff).Format(time.RFC3339)
	}

	// Preserve w.BaselineSnapshotID unchanged on any error!
	run.FinishedAt = r.now().Format(time.RFC3339)
	run.ErrorMessage = cleanMsg
	_, _ = r.Store.SaveWatchRun(run)
	_, _ = r.Store.SaveWatchRule(w)

	return RunSummary{WatchID: w.ID, Run: &run}, err
}

func sanitizeErrorMessage(msg string) string {
	// Never allow cookie values or session tokens to surface in stored errors
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "sessionid=") || strings.Contains(lower, "csrftoken=") {
		return "Instagram authentication error (session credentials redacted)"
	}
	if len(msg) > 300 {
		return msg[:300] + "…"
	}
	return msg
}

// WatchDiffResult summarizes newly observed comments, keyword/risk matches, and candidate alerts.
type WatchDiffResult struct {
	NewComments     []models.Comment
	KeywordMatchIDs []string
	RiskMatchIDs    []string
	CandidateAlerts []store.AlertRecord
}

// EvaluateWatchDiff compares current snapshot comments against the baseline snapshot.
func EvaluateWatchDiff(w store.WatchRule, baseline, current []models.Comment, coverageNote string) WatchDiffResult {
	baseIDs := make(map[string]bool, len(baseline))
	for _, c := range baseline {
		if c.ID != "" {
			baseIDs[c.ID] = true
		}
	}

	var res WatchDiffResult
	kwLower := make([]string, 0, len(w.KeywordPack))
	for _, k := range w.KeywordPack {
		if t := strings.ToLower(strings.TrimSpace(k)); t != "" {
			kwLower = append(kwLower, t)
		}
	}
	riskLower := make([]string, 0, len(w.RiskPack))
	for _, k := range w.RiskPack {
		if t := strings.ToLower(strings.TrimSpace(k)); t != "" {
			riskLower = append(riskLower, t)
		}
	}

	var newIDs []string
	for _, c := range current {
		if c.ID != "" && baseIDs[c.ID] {
			continue
		}
		res.NewComments = append(res.NewComments, c)
		if c.ID != "" {
			newIDs = append(newIDs, c.ID)
		}
		lt := strings.ToLower(c.Text)
		for _, kw := range kwLower {
			if strings.Contains(lt, kw) {
				res.KeywordMatchIDs = append(res.KeywordMatchIDs, c.ID)
				break
			}
		}
		isRisk := analytics.IsRisk(c.Text)
		if !isRisk {
			for _, rk := range riskLower {
				if strings.Contains(lt, rk) {
					isRisk = true
					break
				}
			}
		}
		if isRisk {
			res.RiskMatchIDs = append(res.RiskMatchIDs, c.ID)
		}
	}

	// Only raise alerts when we have a baseline (or risk/keyword matches meet threshold)
	minNew := max(1, w.MinNewCount)
	if len(res.RiskMatchIDs) >= minNew {
		res.CandidateAlerts = append(res.CandidateAlerts, store.AlertRecord{
			RuleType:           "risk_spike",
			Severity:           "high",
			Title:              fmt.Sprintf("Risk / Support signals detected on %s", w.Name),
			Summary:            fmt.Sprintf("Observed %d new risk/complaint comment(s) (threshold: %d). Review linked evidence before acting.", len(res.RiskMatchIDs), minNew),
			BaselineCount:      len(baseline),
			ObservedCount:      len(res.RiskMatchIDs),
			EvidenceCommentIDs: capSlice(res.RiskMatchIDs, 20),
		})
	}
	if len(res.KeywordMatchIDs) >= minNew {
		res.CandidateAlerts = append(res.CandidateAlerts, store.AlertRecord{
			RuleType:           "keyword_match",
			Severity:           "warning",
			Title:              fmt.Sprintf("Watched keyword matches on %s", w.Name),
			Summary:            fmt.Sprintf("Observed %d new comment(s) matching watched keywords (%s).", len(res.KeywordMatchIDs), strings.Join(w.KeywordPack, ", ")),
			BaselineCount:      len(baseline),
			ObservedCount:      len(res.KeywordMatchIDs),
			EvidenceCommentIDs: capSlice(res.KeywordMatchIDs, 20),
		})
	}
	if len(baseline) > 0 && len(res.NewComments) >= minNew {
		pctGrowth := (float64(len(res.NewComments)) / float64(len(baseline))) * 100
		if w.SpikePctThreshold <= 0 || pctGrowth >= w.SpikePctThreshold {
			res.CandidateAlerts = append(res.CandidateAlerts, store.AlertRecord{
				RuleType:           "new_comments",
				Severity:           "info",
				Title:              fmt.Sprintf("+%d newly observed comments on %s", len(res.NewComments), w.Name),
				Summary:            fmt.Sprintf("Baseline had %d comments; +%d newly observed (+%.1f%%). %s", len(baseline), len(res.NewComments), pctGrowth, coverageNote),
				BaselineCount:      len(baseline),
				ObservedCount:      len(res.NewComments),
				EvidenceCommentIDs: capSlice(newIDs, 20),
			})
		}
	}

	return res
}

func capSlice(in []string, maxN int) []string {
	if len(in) <= maxN {
		return in
	}
	return in[:maxN]
}
