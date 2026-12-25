package main

import (
	"time"

	"github.com/AgiMaulana/discoursa/internal/dashboard"
)

// --- v4.0 Bindings: Unified Marketing Intelligence Command Dashboard ---

func (a *App) GetCommandDashboard() (dashboard.CommandDashboard, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return dashboard.CommandDashboard{}, err
	}
	return dashboard.BuildCommandDashboard(st, a.currentWorkspaceID(), time.Now().UTC())
}
