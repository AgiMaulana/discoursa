package main

import (
	"time"

	"github.com/AgiMaulana/discoursa/internal/content"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.8 Bindings: Content Gap, Repurposing, Creative Lab, Editorial Calendar & UGC Management ---

// AnalyzeContentGaps compares recurring audience topics against existing captions, drafts, and FAQs.
func (a *App) AnalyzeContentGaps(snapshotIDs []string) ([]content.ContentGap, error) {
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
	posts, _ := st.ListPosts(wsID)
	drafts, _ := st.ListContentArtifacts(wsID, "")
	lib, _ := st.ListLibraryItems(wsID, "")
	return content.AnalyzeContentGaps(comments, posts, drafts, lib), nil
}

// RepurposeContentInsight turns one audience topic into 4 linked drafts (Reel, Carousel, Story, Caption).
func (a *App) RepurposeContentInsight(in GenerateDraftInput) (content.RepurposeBundle, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return content.RepurposeBundle{}, err
	}
	wsID := a.currentWorkspaceID()
	ids, err := a.resolveAllSnapshotIDs(st, wsID, in.SnapshotIDs)
	if err != nil {
		return content.RepurposeBundle{}, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return content.RepurposeBundle{}, err
	}
	if len(in.SourceCommentIDs) > 0 {
		idSet := map[string]bool{}
		for _, id := range in.SourceCommentIDs {
			idSet[id] = true
		}
		var filtered []models.Comment
		for _, c := range comments {
			if idSet[c.ID] {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) > 0 {
			comments = filtered
		}
	}
	var voice *store.BrandVoiceProfile
	if voices, verr := st.ListBrandVoices(wsID); verr == nil && len(voices) > 0 {
		for i := range voices {
			if in.VoiceProfileID == "" || voices[i].ID == in.VoiceProfileID {
				voice = &voices[i]
				break
			}
		}
	}
	var client insights.ProviderClient
	anonymize := true
	if in.UseAI {
		if c, eff, cerr := a.buildWorkspaceAIClient(false); cerr == nil {
			client = c
			anonymize = eff.AnonymizeBeforeSend
		}
	}

	bundle, err := content.RepurposeInsight(a.effectiveContext(), client, content.DraftRequest{
		WorkspaceID:      wsID,
		DatasetID:        in.DatasetID,
		CampaignID:       in.CampaignID,
		TopicTitle:       in.TopicTitle,
		ExtraInstruction: in.ExtraInstruction,
		SourceComments:   comments,
		CoverageNote:     in.CoverageNote,
		Voice:            voice,
		Anonymize:        anonymize,
	})
	if err != nil {
		return content.RepurposeBundle{}, err
	}
	saved := make([]store.ContentArtifact, 0, len(bundle.Artifacts))
	for _, art := range bundle.Artifacts {
		if s, serr := st.SaveContentArtifact(art); serr == nil && s != nil {
			saved = append(saved, *s)
		}
	}
	bundle.Artifacts = saved
	return bundle, nil
}

// RunCreativePerformanceLab compares hooks, CTAs, storytelling styles, creative angles, and fatigue.
func (a *App) RunCreativePerformanceLab(snapshotIDs []string, campaignID string) (content.CreativeLabReport, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return content.CreativeLabReport{}, err
	}
	wsID := a.currentWorkspaceID()
	ids, err := a.resolveAllSnapshotIDs(st, wsID, snapshotIDs)
	if err != nil {
		return content.CreativeLabReport{}, err
	}
	comments, _, err := st.LoadDeduplicatedComments(wsID, ids)
	if err != nil {
		return content.CreativeLabReport{}, err
	}
	posts, _ := st.ListPosts(wsID)
	cposts, _ := st.ListCampaignPosts(wsID, campaignID)
	mode := store.ProfileModeBrand
	if ws, werr := st.GetWorkspace(wsID); werr == nil && ws != nil {
		mode = ws.ProfileMode
	}
	return content.EvaluateCreativePerformanceWithMode(posts, cposts, comments, mode), nil
}

// --- Editorial Calendar ---

func (a *App) ListEditorialCalendar(stage string) ([]store.EditorialCalendarItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListEditorialCalendarItems(a.currentWorkspaceID(), stage)
}

func (a *App) SaveEditorialCalendarItem(item store.EditorialCalendarItem) (*store.EditorialCalendarItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	item.WorkspaceID = a.currentWorkspaceID()
	return st.SaveEditorialCalendarItem(item)
}

func (a *App) DeleteEditorialCalendarItem(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteEditorialCalendarItem(a.currentWorkspaceID(), id)
}

// AutoPopulateEditorialCalendar turns top content gaps into scheduled editorial items.
func (a *App) AutoPopulateEditorialCalendar(snapshotIDs []string) ([]store.EditorialCalendarItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	gaps, err := a.AnalyzeContentGaps(snapshotIDs)
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	suggested := content.SuggestEditorialCalendar(wsID, gaps, time.Now().UTC().AddDate(0, 0, 1))
	var saved []store.EditorialCalendarItem
	for _, it := range suggested {
		if s, serr := st.SaveEditorialCalendarItem(it); serr == nil && s != nil {
			saved = append(saved, *s)
		}
	}
	return saved, nil
}

// --- UGC Management ---

func (a *App) ListUGCAssets(permStatus string) ([]store.UGCAsset, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListUGCAssets(a.currentWorkspaceID(), permStatus)
}

func (a *App) SaveUGCAsset(u store.UGCAsset) (*store.UGCAsset, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	u.WorkspaceID = a.currentWorkspaceID()
	return st.SaveUGCAsset(u)
}

func (a *App) DeleteUGCAsset(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteUGCAsset(a.currentWorkspaceID(), id)
}

// DiscoverUGCFromSnapshots scans snapshots for strong testimonial comments and saves new UGC pipeline items.
func (a *App) DiscoverUGCFromSnapshots(snapshotIDs []string) ([]store.UGCAsset, error) {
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
	existing, _ := st.ListUGCAssets(wsID, "all")
	seenComment := map[string]bool{}
	for _, u := range existing {
		if u.CommentID != "" {
			seenComment[u.CommentID] = true
		}
	}
	cands := content.DiscoverUGCCandidates(wsID, comments, 20)
	var added []store.UGCAsset
	for _, c := range cands {
		if c.CommentID != "" && seenComment[c.CommentID] {
			continue
		}
		if s, serr := st.SaveUGCAsset(c); serr == nil && s != nil {
			added = append(added, *s)
		}
	}
	return added, nil
}
