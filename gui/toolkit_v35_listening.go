package main

import (
	"errors"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/engine"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/monitor"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.5 Bindings: Social Listening, Watch Rules, Run Now, Alerts, OS Scheduler ---

func (a *App) ListWatchRules() ([]store.WatchRule, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListWatchRules(a.currentWorkspaceID())
}

func (a *App) SaveWatchRule(w store.WatchRule) (*store.WatchRule, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	// Normalize URLs or bare shortcodes cleanly
	cleaned := make([]string, 0, len(w.TargetShortcodes))
	for _, raw := range w.TargetShortcodes {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if t, nerr := engine.ParseTarget(raw, models.PlatformAuto); nerr == nil {
			if t.Platform == models.PlatformInstagram {
				cleaned = append(cleaned, t.ID)
			} else {
				cleaned = append(cleaned, t.CanonicalURL)
			}
		} else {
			cleaned = append(cleaned, raw)
		}
	}
	if len(cleaned) == 0 {
		return nil, errors.New("provide at least one valid post/video URL or shortcode")
	}
	w.TargetShortcodes = cleaned
	w.WorkspaceID = a.currentWorkspaceID()
	if w.SessionPath == "" {
		w.SessionPath = a.sessionPath
	}
	return st.SaveWatchRule(w)
}

func (a *App) DeleteWatchRule(watchID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteWatchRule(a.currentWorkspaceID(), watchID)
}

func (a *App) ToggleWatchPause(watchID string, paused bool) (*store.WatchRule, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	w, err := st.GetWatchRule(a.currentWorkspaceID(), watchID)
	if err != nil {
		return nil, err
	}
	w.Paused = paused
	if !paused {
		w.Enabled = true
	}
	return st.SaveWatchRule(*w)
}

func (a *App) RunWatchNow(watchID string) (monitor.RunSummary, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return monitor.RunSummary{}, err
	}
	w, err := st.GetWatchRule(a.currentWorkspaceID(), watchID)
	if err != nil {
		return monitor.RunSummary{}, err
	}
	runner := &monitor.Runner{
		Store:       st,
		AIConfig:    a.aiStore(),
		DefaultSess: a.sessionPath,
	}
	return runner.ExecuteWatch(a.effectiveContext(), *w, "manual")
}

func (a *App) ListWatchRuns(watchID string) ([]store.WatchRun, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListWatchRuns(a.currentWorkspaceID(), watchID, 50)
}

func (a *App) ListAlerts(unreadOnly bool) ([]store.AlertRecord, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListAlerts(a.currentWorkspaceID(), unreadOnly)
}

func (a *App) UpdateAlertState(alertID string, read, ack bool) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.UpdateAlertState(a.currentWorkspaceID(), alertID, read, ack)
}

func (a *App) GetBackgroundSchedulerStatus() monitor.SchedulerStatus {
	return monitor.GetSchedulerStatus()
}

func (a *App) EnableBackgroundScheduler(intervalMinutes int) (monitor.SchedulerStatus, error) {
	return monitor.RegisterOSScheduler("", intervalMinutes)
}

func (a *App) DisableBackgroundScheduler() (monitor.SchedulerStatus, error) {
	return monitor.UnregisterOSScheduler()
}
