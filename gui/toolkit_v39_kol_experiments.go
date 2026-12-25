package main

import (
	"github.com/AgiMaulana/discoursa/internal/campaigns"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.9 Bindings: Advanced KOL Intelligence, Fraud Indicators, Budget Simulator & Experiment Tracker ---

type KOLIntelligenceRequest struct {
	CampaignID     string   `json:"campaign_id,omitempty"`
	SnapshotIDs    []string `json:"snapshot_ids,omitempty"`
	TargetMessages []string `json:"target_messages,omitempty"`
}

// EvaluateKOLIntelligence computes authenticity/fraud indicators, incremental reach, message alignment,
// cost efficiency, disclosure compliance, and renewal recommendations across KOLs.
func (a *App) EvaluateKOLIntelligence(req KOLIntelligenceRequest) ([]campaigns.KOLIntelligenceRow, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	groups, err := a.buildCampaignGroupInputs(CampaignEvalRequest{
		CampaignID:  req.CampaignID,
		SnapshotIDs: req.SnapshotIDs,
	})
	if err != nil {
		return nil, err
	}
	shortlist, _ := st.ListKOLShortlist(a.currentWorkspaceID(), req.CampaignID)
	return campaigns.EvaluateKOLIntelligence(groups, req.TargetMessages, shortlist), nil
}

type BudgetSimulationRequest struct {
	TotalBudget float64  `json:"total_budget"`
	Currency    string   `json:"currency"`
	CampaignID  string   `json:"campaign_id,omitempty"`
	SnapshotIDs []string `json:"snapshot_ids,omitempty"`
}

// SimulateKOLBudgetAllocation recommends optimal KOL budget splits based on authenticity, intent, and incremental reach.
func (a *App) SimulateKOLBudgetAllocation(req BudgetSimulationRequest) (campaigns.BudgetSimulationResult, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return campaigns.BudgetSimulationResult{}, err
	}
	kols, _ := a.EvaluateKOLIntelligence(KOLIntelligenceRequest{
		CampaignID:  req.CampaignID,
		SnapshotIDs: req.SnapshotIDs,
	})
	shortlist, _ := st.ListKOLShortlist(a.currentWorkspaceID(), req.CampaignID)
	return campaigns.SimulateBudgetAllocation(req.TotalBudget, req.Currency, kols, shortlist), nil
}

// --- KOL Shortlist & Disclosure Checklist ---

func (a *App) ListKOLShortlist(campaignID string) ([]store.KOLShortlistItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListKOLShortlist(a.currentWorkspaceID(), campaignID)
}

func (a *App) SaveKOLShortlistItem(item store.KOLShortlistItem) (*store.KOLShortlistItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	item.WorkspaceID = a.currentWorkspaceID()
	return st.SaveKOLShortlistItem(item)
}

func (a *App) DeleteKOLShortlistItem(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteKOLShortlistItem(a.currentWorkspaceID(), id)
}

// --- Campaign Experiment Tracker (A/B Hypotheses, Outcomes, Lessons) ---

func (a *App) ListCampaignExperiments(status string) ([]store.CampaignExperiment, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListExperiments(a.currentWorkspaceID(), status)
}

func (a *App) SaveCampaignExperiment(exp store.CampaignExperiment) (*store.CampaignExperiment, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	exp.WorkspaceID = a.currentWorkspaceID()
	return st.SaveExperiment(exp)
}

func (a *App) DeleteCampaignExperiment(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteExperiment(a.currentWorkspaceID(), id)
}

// EvaluateCampaignExperiment computes live A/B performance lift and winner recommendation for a saved experiment.
func (a *App) EvaluateCampaignExperiment(experimentID string) (campaigns.ExperimentEvaluation, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return campaigns.ExperimentEvaluation{}, err
	}
	wsID := a.currentWorkspaceID()
	exps, err := st.ListExperiments(wsID, "all")
	if err != nil {
		return campaigns.ExperimentEvaluation{}, err
	}
	var target *store.CampaignExperiment
	for i := range exps {
		if exps[i].ID == experimentID {
			target = &exps[i]
			break
		}
	}
	if target == nil {
		return campaigns.ExperimentEvaluation{}, nil
	}
	ids, err := a.resolveAllSnapshotIDs(st, wsID, nil)
	if err != nil {
		return campaigns.ExperimentEvaluation{}, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return campaigns.ExperimentEvaluation{}, err
	}
	return campaigns.EvaluateExperiment(*target, comments), nil
}
