package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- Workspace Management & AI Policy Bindings (v3.2+) ---

// ListWorkspaces returns available workspaces (excluding archived unless requested).
func (a *App) ListWorkspaces(includeArchived bool) ([]store.Workspace, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListWorkspaces(includeArchived)
}

// GetActiveWorkspace returns the currently selected workspace.
func (a *App) GetActiveWorkspace() (*store.Workspace, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.GetWorkspace(a.currentWorkspaceID())
}

// SaveWorkspace creates or updates a workspace.
func (a *App) SaveWorkspace(w store.Workspace) (*store.Workspace, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.SaveWorkspace(w)
}

// SetActiveWorkspaceMode switches the active workspace between "brand" and "creator" mode.
func (a *App) SetActiveWorkspaceMode(profileMode string) (*store.Workspace, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.UpdateWorkspaceProfileMode(a.currentWorkspaceID(), profileMode)
}

// SwitchWorkspace changes the active workspace context for all subsequent calls.
func (a *App) SwitchWorkspace(workspaceID string) (*store.Workspace, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	ws, err := st.GetWorkspace(workspaceID)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.activeWorkspaceID = ws.ID
	a.activeCampaignID = ""
	a.mu.Unlock()
	return ws, nil
}

// DeleteWorkspace permanently deletes a non-default workspace and its scoped records.
func (a *App) DeleteWorkspace(workspaceID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	if err := st.DeleteWorkspace(workspaceID); err != nil {
		return err
	}
	a.mu.Lock()
	if a.activeWorkspaceID == workspaceID {
		a.activeWorkspaceID = store.DefaultWorkspaceID
	}
	a.mu.Unlock()
	return nil
}

// ClearActiveWorkspaceData removes all fetched snapshots, comments, inbox items,
// and derived analytics from the active workspace while preserving workspace settings.
func (a *App) ClearActiveWorkspaceData() error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	wsID := a.currentWorkspaceID()
	if err := st.ClearWorkspaceData(wsID); err != nil {
		return err
	}
	if wsID == store.DefaultWorkspaceID {
		if hs := a.store(); hs != nil {
			_ = hs.ClearAll()
		}
	}
	return nil
}

// DeleteSnapshot deletes a single snapshot (and its cascaded comments) from the active workspace.
func (a *App) DeleteSnapshot(snapshotID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteSnapshot(a.currentWorkspaceID(), snapshotID)
}

// WorkspaceAIPolicyView bundles the workspace policy and the resolved effective policy.
type WorkspaceAIPolicyView struct {
	Policy    store.WorkspaceAIPolicy  `json:"policy"`
	Effective insights.EffectivePolicy `json:"effective"`
}

// GetWorkspaceAIPolicy returns the workspace's AI policy and resolved execution policy.
func (a *App) GetWorkspaceAIPolicy() (WorkspaceAIPolicyView, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return WorkspaceAIPolicyView{}, err
	}
	pol, err := st.GetAIPolicy(a.currentWorkspaceID())
	if err != nil {
		return WorkspaceAIPolicyView{}, err
	}
	eff := insights.ResolveEffectivePolicy(a.aiStore().GetPublicConfig(), pol)
	return WorkspaceAIPolicyView{Policy: *pol, Effective: eff}, nil
}

// SaveWorkspaceAIPolicy persists a workspace's AI provider & privacy policy.
func (a *App) SaveWorkspaceAIPolicy(p store.WorkspaceAIPolicy) (WorkspaceAIPolicyView, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return WorkspaceAIPolicyView{}, err
	}
	p.WorkspaceID = a.currentWorkspaceID()
	saved, err := st.SaveAIPolicy(p)
	if err != nil {
		return WorkspaceAIPolicyView{}, err
	}
	eff := insights.ResolveEffectivePolicy(a.aiStore().GetPublicConfig(), saved)
	return WorkspaceAIPolicyView{Policy: *saved, Effective: eff}, nil
}

func (a *App) buildWorkspaceAIClient(isBackground bool) (insights.ProviderClient, insights.EffectivePolicy, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, insights.EffectivePolicy{}, err
	}
	pol, err := st.GetAIPolicy(a.currentWorkspaceID())
	if err != nil {
		return nil, insights.EffectivePolicy{}, err
	}
	eff := insights.ResolveEffectivePolicy(a.aiStore().GetPublicConfig(), pol)
	if err := insights.ValidatePolicyForExecution(eff, pol, isBackground); err != nil {
		return nil, eff, err
	}
	apiKey := a.aiStore().ResolveAPIKey(eff.Provider, "")
	client, err := insights.NewProviderClient(insights.ProviderOptions{
		Provider:   eff.Provider,
		Model:      eff.Model,
		BaseURL:    eff.BaseURL,
		APIKey:     apiKey,
		ACPAgentID: eff.ACPAgentID,
		ACPCommand: eff.ACPCommand,
	})
	if err != nil {
		return nil, eff, err
	}
	return client, eff, nil
}

// RunDatasetAIInsights executes policy-enforced AI insights on a stored dataset and persists annotations to SQLite.
func (a *App) RunDatasetAIInsights(datasetID string, snapshotIDs []string, brandHandle string) (*insights.ReportBundle, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()

	if datasetID != "" && len(snapshotIDs) == 0 {
		ds, derr := st.GetDataset(wsID, datasetID)
		if derr != nil {
			return nil, derr
		}
		snapshotIDs = ds.SnapshotIDs
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, snapshotIDs)
	if err != nil {
		return nil, err
	}
	if len(comments) == 0 {
		return nil, errors.New("selected dataset has no comments to analyze")
	}

	client, eff, err := a.buildWorkspaceAIClient(false)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithCancel(a.effectiveContext())
	a.mu.Lock()
	if a.insightsCancel != nil {
		a.insightsCancel()
	}
	a.insightsCancel = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.insightsCancel = nil
		a.mu.Unlock()
	}()

	bundle, err := insights.Run(runCtx, client, insights.RunOptions{
		Comments:            comments,
		SourceMetadata:      map[string]any{"dataset_id": datasetID, "workspace_id": wsID, "scraped_count": len(comments)},
		BrandHandle:         brandHandle,
		AnonymizeBeforeSend: eff.AnonymizeBeforeSend,
		MaxSubstantive:      eff.MaxSubstantive,
		OnProgress: func(ev insights.ProgressEvent) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "insights:progress", ev)
			}
		},
	})
	if err != nil {
		return nil, err
	}

	if datasetID == "" && len(snapshotIDs) > 0 {
		datasetID = strings.Join(snapshotIDs, ",")
	}
	if datasetID != "" {
		a.persistAnnotations(wsID, datasetID, bundle)
	}
	return bundle, nil
}

func (a *App) persistAnnotations(wsID, datasetID string, bundle *insights.ReportBundle) {
	st, err := a.toolkitStore()
	if err != nil || bundle == nil {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rows := make([]store.StoredAnnotation, 0, len(bundle.Annotations))
	for _, ann := range bundle.Annotations {
		rows = append(rows, store.StoredAnnotation{
			WorkspaceID:      wsID,
			DatasetID:        datasetID,
			CommentID:        ann.ID,
			Polarity:         ann.Polarity,
			Emotion:          ann.Emotion,
			SecondaryEmotion: ann.SecondaryEmotion,
			Aspects:          ann.Aspects,
			Driver:           ann.Driver,
			IsQuestion:       ann.IsQuestion,
			IsRiskFlag:       ann.IsRiskFlag,
			Confidence:       ann.Confidence,
			DetectedLanguage: ann.DetectedLanguage,
			TranslatedText:   ann.TranslatedText,
			TranslationLang:  ann.TranslationLang,
			SlangNotes:       ann.SlangNotes,
			IsSarcasm:        ann.IsSarcasm,
			HumanReviewed:    ann.HumanReviewed,
			Provider:         bundle.Provider,
			Model:            bundle.Model,
			PromptVersion:    bundle.PromptVersion,
			UpdatedAt:        now,
		})
	}
	_ = st.SaveAnnotations(wsID, datasetID, rows)
}

// TranslateSelectedComments translates comments under workspace AI policy while preserving originals.
func (a *App) TranslateSelectedComments(datasetID string, comments []models.Comment, targetLang string) ([]insights.TranslationResult, error) {
	client, eff, err := a.buildWorkspaceAIClient(false)
	if err != nil {
		return nil, err
	}
	res, err := insights.TranslateComments(a.effectiveContext(), client, comments, targetLang, eff.AnonymizeBeforeSend)
	if err != nil {
		return nil, err
	}
	if st, serr := a.toolkitStore(); serr == nil && datasetID != "" {
		wsID := a.currentWorkspaceID()
		existing, _ := st.ListAnnotations(wsID, datasetID)
		var updates []store.StoredAnnotation
		for _, tr := range res {
			ann := existing[tr.CommentID]
			ann.WorkspaceID = wsID
			ann.DatasetID = datasetID
			ann.CommentID = tr.CommentID
			if ann.Polarity == "" {
				ann.Polarity = "neutral"
			}
			if ann.Emotion == "" {
				ann.Emotion = "informational"
			}
			ann.DetectedLanguage = tr.DetectedLanguage
			ann.TranslatedText = tr.TranslatedText
			ann.TranslationLang = tr.TargetLanguage
			ann.SlangNotes = tr.SlangNotes
			ann.IsSarcasm = tr.IsSarcasm
			ann.Confidence = tr.Confidence
			ann.Provider = eff.Provider
			ann.Model = eff.Model
			updates = append(updates, ann)
		}
		_ = st.SaveAnnotations(wsID, datasetID, updates)
	}
	return res, nil
}

// SaveAnnotationOverride persists a human-reviewed correction for an uncertain AI label or translation.
func (a *App) SaveAnnotationOverride(ann store.StoredAnnotation) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	if strings.TrimSpace(ann.DatasetID) == "" || strings.TrimSpace(ann.CommentID) == "" {
		return fmt.Errorf("dataset_id and comment_id are required")
	}
	ann.WorkspaceID = a.currentWorkspaceID()
	ann.HumanReviewed = true
	return st.SaveAnnotations(ann.WorkspaceID, ann.DatasetID, []store.StoredAnnotation{ann})
}

// ListDatasetAnnotations retrieves persisted AI & human-reviewed annotations for a dataset.
func (a *App) ListDatasetAnnotations(datasetID string) (map[string]store.StoredAnnotation, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListAnnotations(a.currentWorkspaceID(), datasetID)
}
