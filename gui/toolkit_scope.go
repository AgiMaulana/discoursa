package main

import (
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- S1: Explicit Data Scope ---

// DataScopeRequest selects snapshots or a campaign to describe data scope for.
type DataScopeRequest struct {
	SnapshotIDs []string `json:"snapshot_ids"`
	CampaignID  string   `json:"campaign_id,omitempty"`
}

// resolveScopedComments resolves requested snapshot IDs (falling back to workspace-wide or
// campaign-wide snapshots only when none were requested) and returns comments plus scope metadata.
func (a *App) resolveScopedComments(st *store.Store, wsID string, requested []string, campaignID string) ([]models.Comment, []store.Snapshot, scope.Info, error) {
	ids, explicit, kind, err := scope.ResolveSnapshotIDs(st, wsID, requested, campaignID)
	if err != nil {
		return nil, nil, scope.Info{}, err
	}
	if len(ids) == 0 {
		info := scope.None()
		if kind == scope.KindCampaign {
			info.Summary = "Campaign scope · 0 snapshots · no data yet"
		} else if kind == scope.KindWorkspace {
			info = scope.Info{Kind: kind, Explicit: false, Posts: []string{}, Summary: "Workspace-wide · 0 snapshots · no data yet"}
		}
		return nil, nil, info, nil
	}
	comments, snaps, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return nil, nil, scope.Info{}, err
	}
	return comments, snaps, scope.Build(kind, explicit, snaps, comments), nil
}

// GetDataScope returns explicit scope metadata for the requested snapshots/campaign so views can
// display what their numbers cover before or after running an analysis.
func (a *App) GetDataScope(req DataScopeRequest) (scope.Info, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return scope.Info{}, err
	}
	_, _, info, err := a.resolveScopedComments(st, a.currentWorkspaceID(), req.SnapshotIDs, strings.TrimSpace(req.CampaignID))
	return info, err
}
