package main

import (
	"encoding/json"
	"time"

	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/intelligence"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.7 Bindings: Marketing Intelligence, Trend Radar, Personas, Daily Brief & Indonesian Intelligence ---

type MarketingIntelligenceRequest struct {
	SnapshotIDs    []string `json:"snapshot_ids"`
	TargetMessages []string `json:"target_messages,omitempty"`
}

// RunMarketingIntelligence executes all 7 Marketing Intelligence decision tools + Indonesian signals.
func (a *App) RunMarketingIntelligence(req MarketingIntelligenceRequest) (intelligence.MarketingIntelligenceReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return intelligence.MarketingIntelligenceReport{}, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, info, err := a.resolveScopedComments(st, wsID, req.SnapshotIDs, "")
	if err != nil {
		return intelligence.MarketingIntelligenceReport{}, err
	}
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	rep := intelligence.AnalyzeMarketingIntelligence(comments, terms, req.TargetMessages)
	rep.Scope = &info
	return rep, nil
}

// RunTrendRadar analyzes emerging topics, rising Indonesian slang, and recurring audience requests.
func (a *App) RunTrendRadar(snapshotIDs []string) (intelligence.TrendRadarReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return intelligence.TrendRadarReport{}, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, info, err := a.resolveScopedComments(st, wsID, snapshotIDs, "")
	if err != nil {
		return intelligence.TrendRadarReport{}, err
	}
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	rep := intelligence.AnalyzeTrends(comments, terms)
	rep.Scope = &info
	return rep, nil
}

// BuildAudiencePersonas clusters commenters by expressed interests, motivations, objections, and buying intent.
func (a *App) BuildAudiencePersonas(snapshotIDs []string) ([]intelligence.AudiencePersona, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	ids, err := a.resolveAllSnapshotIDs(st, wsID, snapshotIDs)
	if err != nil {
		return nil, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return nil, err
	}
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	return intelligence.BuildAudiencePersonas(comments, terms), nil
}

// GenerateDailyMarketingBrief builds and persists today's morning executive summary.
func (a *App) GenerateDailyMarketingBrief(snapshotIDs []string) (intelligence.DailyMarketingBrief, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return intelligence.DailyMarketingBrief{}, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, info, err := a.resolveScopedComments(st, wsID, snapshotIDs, "")
	if err != nil {
		return intelligence.DailyMarketingBrief{}, err
	}
	now := time.Now().UTC()
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	inboxSum, _ := inbox.ComputeMorningSummary(st, wsID, now)
	mi := intelligence.AnalyzeMarketingIntelligence(comments, terms, nil)
	trends := intelligence.AnalyzeTrends(comments, terms)
	brief := intelligence.GenerateDailyBrief(inboxSum, mi, trends, now)
	brief.Scope = &info

	if payload, merr := json.Marshal(brief); merr == nil {
		_, _ = st.SaveDailyBrief(store.DailyBriefRecord{
			WorkspaceID: wsID,
			BriefDate:   brief.BriefDate,
			Title:       brief.Title,
			PayloadJSON: string(payload),
		})
	}
	return brief, nil
}

func (a *App) ListDailyMarketingBriefs() ([]store.DailyBriefRecord, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListDailyBriefs(a.currentWorkspaceID(), 14)
}

// --- Indonesian Market Intelligence Dictionary, Calendar & Custom Terminology ---

func (a *App) ListIndonesianSlangDictionary() []indo.SlangEntry {
	return indo.ListSlangDictionary()
}

func (a *App) ListIndonesianCampaignCalendar() []indo.LocalCampaignEvent {
	return indo.LocalCampaignCalendar(time.Now().UTC())
}

func (a *App) ListBrandTerminology() ([]store.BrandTerminology, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListBrandTerminology(a.currentWorkspaceID())
}

func (a *App) SaveBrandTerminology(bt store.BrandTerminology) (*store.BrandTerminology, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	bt.WorkspaceID = a.currentWorkspaceID()
	return st.SaveBrandTerminology(bt)
}

func (a *App) DeleteBrandTerminology(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteBrandTerminology(a.currentWorkspaceID(), id)
}
