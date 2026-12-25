package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/importer"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func (a *App) toolkitStore() (*store.Store, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dbStore != nil {
		return a.dbStore, nil
	}
	st, err := store.Open(a.dbPath)
	if err != nil {
		return nil, err
	}
	a.dbStore = st
	return st, nil
}

func (a *App) currentWorkspaceID() string {
	a.mu.Lock()
	ws := strings.TrimSpace(a.activeWorkspaceID)
	a.mu.Unlock()
	if ws == "" {
		return store.DefaultWorkspaceID
	}
	return ws
}

func (a *App) persistScrapeToToolkitStore(result *models.ScrapeResult, files []string, legacyHistoryID string) {
	if result == nil {
		return
	}
	st, err := a.toolkitStore()
	if err != nil || st == nil {
		return
	}
	wsID := a.currentWorkspaceID()
	meta := result.Metadata()

	post := store.Post{
		WorkspaceID:      wsID,
		Shortcode:        meta.Shortcode,
		MediaID:          meta.MediaID,
		OriginalURL:      meta.OriginalURL,
		CanonicalURL:     meta.PostURL,
		ReportedComments: meta.TotalReportedCount,
	}
	if pm := result.PostMetadata; pm != nil {
		post.Format = pm.Format
		post.AuthorUserID = pm.AuthorUserID
		post.AuthorHandle = pm.AuthorHandle
		post.AuthorFullName = pm.AuthorFullName
		post.Caption = pm.Caption
		post.Hashtags = pm.Hashtags
		post.PublishedAt = pm.PublishedAt
		post.PublicLikeCount = pm.LikeCount
		post.PublicViewCount = pm.ViewCount
		post.PublicPlayCount = pm.PlayCount
		if pm.CommentCount != nil && post.ReportedComments == nil {
			post.ReportedComments = pm.CommentCount
		}
		post.MetadataAsOf = pm.CollectedAt
		post.FieldProvenance = pm.FieldProvenance
	}
	if meta.Platform != "" {
		if post.FieldProvenance == nil {
			post.FieldProvenance = map[string]string{}
		}
		post.FieldProvenance["platform"] = meta.Platform
	}
	savedPost, _ := st.UpsertPost(post)
	postID := ""
	if savedPost != nil {
		postID = savedPost.ID
	}

	status := "ok"
	if len(meta.Warnings) > 0 {
		status = "partial"
	}
	platform := strings.TrimSpace(meta.Platform)
	if platform == "" {
		platform = string(models.PlatformInstagram)
	}
	snapProvenance := map[string]string{"platform": platform}
	if post.FieldProvenance == nil {
		post.FieldProvenance = map[string]string{}
	}
	if post.FieldProvenance["platform"] == "" {
		post.FieldProvenance["platform"] = platform
	}
	_, _ = st.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:     wsID,
		CampaignID:      a.activeCampaignID,
		PostID:          postID,
		Shortcode:       meta.Shortcode,
		Kind:            "post",
		Label:           meta.Shortcode,
		SourceType:      meta.EngineUsed,
		RequestLimit:    meta.RequestLimit,
		IncludeReplies:  meta.IncludeReplies,
		ReportedTotal:   meta.TotalReportedCount,
		Status:          status,
		StopReason:      meta.StopReason,
		Warnings:        meta.Warnings,
		ExportFiles:     files,
		ElapsedSeconds:  meta.ElapsedSeconds,
		LegacyHistoryID: legacyHistoryID,
		FieldProvenance: snapProvenance,
	}, result.Comments)
}

func (a *App) persistCampaignToToolkitStore(camp *exporter.CampaignResult, files []string, legacyHistoryID string) {
	if camp == nil {
		return
	}
	st, err := a.toolkitStore()
	if err != nil || st == nil {
		return
	}
	wsID := a.currentWorkspaceID()
	savedCamp, _ := st.SaveCampaign(store.Campaign{
		WorkspaceID:  wsID,
		Name:         camp.CampaignName,
		CampaignType: "campaign",
	})
	campID := a.activeCampaignID
	if savedCamp != nil {
		campID = savedCamp.ID
	}

	for _, ps := range camp.Posts {
		if strings.TrimSpace(ps.Shortcode) == "" {
			continue
		}
		p, _ := st.UpsertPost(store.Post{
			WorkspaceID:  wsID,
			Shortcode:    ps.Shortcode,
			CanonicalURL: ps.PostURL,
		})
		if p != nil && campID != "" {
			_, _ = st.SaveCampaignPost(store.CampaignPost{
				WorkspaceID: wsID,
				CampaignID:  campID,
				PostID:      p.ID,
				Shortcode:   ps.Shortcode,
			})
		}
	}

	sc := camp.CampaignName
	if len(camp.Posts) > 0 && camp.Posts[0].Shortcode != "" {
		sc = camp.Posts[0].Shortcode
	}
	_, _ = st.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:     wsID,
		CampaignID:      campID,
		Shortcode:       sc,
		Kind:            "campaign",
		Label:           camp.CampaignName,
		SourceType:      "batch",
		Status:          "ok",
		Warnings:        camp.Warnings,
		ExportFiles:     files,
		ElapsedSeconds:  camp.ElapsedSeconds,
		LegacyHistoryID: legacyHistoryID,
	}, camp.CombinedComments)
}

// --- v3.1 Bindings: Snapshots, Datasets, Imports, Audience Intelligence ---

// ListWorkspaceSnapshots lists all persisted snapshots in the active workspace.
func (a *App) ListWorkspaceSnapshots(campaignID string) ([]store.Snapshot, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListSnapshots(a.currentWorkspaceID(), campaignID)
}

// LoadWorkspaceSnapshotComments returns comments stored in a SQLite snapshot.
func (a *App) LoadWorkspaceSnapshotComments(snapshotID string) ([]models.Comment, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.LoadSnapshotComments(a.currentWorkspaceID(), snapshotID)
}

// ListDatasets returns saved datasets in the active workspace.
func (a *App) ListDatasets() ([]store.Dataset, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListDatasets(a.currentWorkspaceID())
}

// SaveDataset creates or updates a saved dataset selection.
func (a *App) SaveDataset(ds store.Dataset) (*store.Dataset, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	ds.WorkspaceID = a.currentWorkspaceID()
	return st.SaveDataset(ds)
}

// DeleteDataset removes a saved dataset from the active workspace.
func (a *App) DeleteDataset(datasetID string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteDataset(a.currentWorkspaceID(), datasetID)
}

// SelectImportFile opens a native OS file picker for comments or business metrics import.
func (a *App) SelectImportFile(kind string) (string, error) {
	if a.ctx == nil {
		return "", errors.New("desktop window context unavailable")
	}
	title := "Select Comments File (.xlsx, .csv, .json, .jsonl)"
	filters := []runtime.FileFilter{
		{DisplayName: "Supported Comment Exports (*.xlsx;*.csv;*.json;*.jsonl)", Pattern: "*.xlsx;*.csv;*.json;*.jsonl"},
	}
	if kind == "metrics" {
		title = "Select Business Metrics Spreadsheet (.xlsx, .csv)"
		filters = []runtime.FileFilter{
			{DisplayName: "Spreadsheets (*.xlsx;*.csv)", Pattern: "*.xlsx;*.csv"},
		}
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: filters,
	})
}

// PreviewCommentImport parses and validates a comment file without persisting it.
func (a *App) PreviewCommentImport(path string, opts importer.CommentImportOptions) (importer.CommentImportPreview, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return importer.CommentImportPreview{}, err
	}
	opts.WorkspaceID = a.currentWorkspaceID()
	return importer.PreviewCommentImport(st, path, opts)
}

// CommitCommentImport validates and persists an imported comment file as a snapshot + dataset.
func (a *App) CommitCommentImport(path string, opts importer.CommentImportOptions) (importer.CommentImportCommitResult, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return importer.CommentImportCommitResult{}, err
	}
	opts.WorkspaceID = a.currentWorkspaceID()
	return importer.CommitCommentImport(st, path, opts)
}

// PreviewBusinessMetricsImport validates a business metrics CSV/XLSX before saving.
func (a *App) PreviewBusinessMetricsImport(path string, opts importer.BusinessMetricImportOptions) (importer.BusinessMetricImportPreview, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return importer.BusinessMetricImportPreview{}, err
	}
	opts.WorkspaceID = a.currentWorkspaceID()
	return importer.PreviewBusinessMetricsImport(st, path, opts)
}

// CommitBusinessMetricsImport persists validated business metrics rows to SQLite.
func (a *App) CommitBusinessMetricsImport(path string, opts importer.BusinessMetricImportOptions) (importer.BusinessMetricCommitResult, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return importer.BusinessMetricCommitResult{}, err
	}
	opts.WorkspaceID = a.currentWorkspaceID()
	return importer.CommitBusinessMetricsImport(st, path, opts)
}

// AudienceAnalysisRequest specifies snapshot/dataset selections for Audience Intelligence.
type AudienceAnalysisRequest struct {
	CurrentSnapshotIDs   []string `json:"current_snapshot_ids"`
	BaselineSnapshotIDs  []string `json:"baseline_snapshot_ids,omitempty"`
	ExcludeSnapshotIDs   []string `json:"exclude_snapshot_ids,omitempty"`
	DeduplicateSnapshots bool     `json:"deduplicate_snapshots,omitempty"`
	CompareGroups        []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Role        string   `json:"role,omitempty"`
		SnapshotIDs []string `json:"snapshot_ids"`
	} `json:"compare_groups,omitempty"`
	BrandHandle    string `json:"brand_handle,omitempty"`
	MinAdvPosts    int    `json:"min_advocate_posts,omitempty"`
	MinAdvComments int    `json:"min_advocate_comments,omitempty"`
}

// AudienceThresholds exposes the effective thresholds and metric definitions used for an audience run.
type AudienceThresholds struct {
	MinAdvocatePosts    int               `json:"min_advocate_posts"`
	MinAdvocateComments int               `json:"min_advocate_comments"`
	SampleComments      int               `json:"sample_comments"`
	SamplePosts         int               `json:"sample_posts"`
	SampleSufficient    bool              `json:"sample_sufficient"`
	AdvocateStatus      string            `json:"advocate_status"` // "insufficient_evidence" | "zero_at_current_rules" | "candidates_found"
	AdvocateStatusNote  string            `json:"advocate_status_note"`
	Definitions         map[string]string `json:"definitions"`
}

// AudienceAnalysisResponse bundles summary, pairwise overlap, advocates, and baseline creator comparison.
type AudienceAnalysisResponse struct {
	Scope             *scope.Info                           `json:"scope,omitempty"`
	Classifications   []scope.ClassificationCategorySummary `json:"classifications,omitempty"`
	AIComparison      []scope.AIComparisonRow               `json:"ai_comparison,omitempty"`
	OverlapWarnings   []scope.OverlapWarning                `json:"overlap_warnings,omitempty"`
	BaselineWarning   string                                `json:"baseline_warning,omitempty"`
	ExcludedSnapshots []string                              `json:"excluded_snapshots,omitempty"`
	Thresholds        AudienceThresholds                    `json:"thresholds"`
	Summary           analytics.AudienceSummary             `json:"summary"`
	Overlap           analytics.AudienceOverlapReport       `json:"overlap"`
	Advocates         []analytics.AdvocateCandidate         `json:"advocates"`
	Creators          []analytics.CreatorBaselineRow        `json:"creators"`
}

// AnalyzeAudience runs central deterministic audience intelligence over selected workspace snapshots.
func (a *App) AnalyzeAudience(req AudienceAnalysisRequest) (AudienceAnalysisResponse, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return AudienceAnalysisResponse{}, err
	}
	wsID := a.currentWorkspaceID()

	requestedIDs := scope.UniqueIDs(req.CurrentSnapshotIDs)
	curComments, curSnaps, scopeInfo, err := a.resolveScopedComments(st, wsID, requestedIDs, "")
	if err != nil {
		return AudienceAnalysisResponse{}, err
	}
	// Flag overlapping/duplicate snapshots before analysis; optionally drop duplicate captures or user-excluded IDs.
	rawBySnap := map[string][]models.Comment{}
	for _, s := range curSnaps {
		cs, _ := st.LoadSnapshotComments(wsID, s.ID)
		rawBySnap[s.ID] = cs
	}
	overlapWarnings := scope.DetectOverlaps(curSnaps, rawBySnap)
	excludedIDs := scope.ExplicitIDs(req.ExcludeSnapshotIDs)
	if req.DeduplicateSnapshots {
		_, dupExcluded := scope.DeduplicateSelection(curSnaps, rawBySnap)
		excludedIDs = append(excludedIDs, dupExcluded...)
	}
	var excludedSnapshots []string
	if len(excludedIDs) > 0 {
		excludeSet := map[string]bool{}
		for _, id := range excludedIDs {
			excludeSet[id] = true
		}
		var kept []string
		for _, id := range scopeInfo.SnapshotIDs {
			if excludeSet[id] {
				excludedSnapshots = append(excludedSnapshots, id)
				continue
			}
			kept = append(kept, id)
		}
		if len(kept) == 0 {
			curComments, curSnaps = nil, nil
			scopeInfo = scope.None()
			scopeInfo.SnapshotIDs = excludedSnapshots
			scopeInfo.Summary = "No snapshots included — all selected snapshots were excluded"
		} else {
			curComments, curSnaps, scopeInfo, err = a.resolveScopedComments(st, wsID, kept, "")
			if err != nil {
				return AudienceAnalysisResponse{}, err
			}
			if scopeInfo.Explicit == false {
				scopeInfo.Kind = scope.KindSnapshots
				scopeInfo.Explicit = true
			}
		}
		rawBySnap = map[string][]models.Comment{}
		for _, s := range curSnaps {
			cs, _ := st.LoadSnapshotComments(wsID, s.ID)
			rawBySnap[s.ID] = cs
		}
	}
	var baseComments []models.Comment
	var baseSnaps []store.Snapshot
	baselineWarning := ""
	if len(req.BaselineSnapshotIDs) > 0 {
		baseComments, baseSnaps, err = st.LoadDeduplicatedComments(wsID, req.BaselineSnapshotIDs)
		if err != nil {
			return AudienceAnalysisResponse{}, err
		}
		baseRaw := map[string][]models.Comment{}
		for _, s := range baseSnaps {
			cs, _ := st.LoadSnapshotComments(wsID, s.ID)
			baseRaw[s.ID] = cs
		}
		baselineWarning = scope.BaselineWarning(curSnaps, baseSnaps, curComments, rawBySnap, baseRaw)
		if baselineWarning != "" {
			baseComments = nil
		}
	}

	var groups []analytics.CommentGroup
	if len(req.CompareGroups) > 0 {
		for _, cg := range req.CompareGroups {
			gc, _, gerr := st.LoadDeduplicatedComments(wsID, cg.SnapshotIDs)
			if gerr != nil {
				continue
			}
			groups = append(groups, analytics.CommentGroup{
				ID:       cg.ID,
				Name:     cg.Name,
				Role:     cg.Role,
				Comments: gc,
			})
		}
	} else if len(curSnaps) >= 2 {
		// Auto-group by snapshot label when user selects 2+ snapshots directly
		for _, snap := range curSnaps {
			scComments, _ := st.LoadSnapshotComments(wsID, snap.ID)
			groups = append(groups, analytics.CommentGroup{
				ID:       snap.ID,
				Name:     snap.Label,
				Role:     "dataset",
				Comments: scComments,
			})
		}
	} else {
		// Auto-group by post_shortcode when a multi-post campaign snapshot is selected
		byPost := make(map[string][]models.Comment)
		var postOrder []string
		for _, c := range curComments {
			sc := c.PostShortcode
			if sc == "" {
				sc = "Post"
			}
			if _, ok := byPost[sc]; !ok {
				postOrder = append(postOrder, sc)
			}
			byPost[sc] = append(byPost[sc], c)
		}
		for _, sc := range postOrder {
			groups = append(groups, analytics.CommentGroup{
				ID:       sc,
				Name:     sc,
				Role:     "post",
				Comments: byPost[sc],
			})
		}
	}

	allAdj, _ := st.ListClassificationAdjustments(wsID, "")
	snapSet := map[string]bool{}
	for _, s := range curSnaps {
		snapSet[s.ID] = true
	}
	var relevantAdj []store.ClassificationAdjustment
	for _, adj := range allAdj {
		if snapSet[adj.SnapshotID] {
			relevantAdj = append(relevantAdj, adj)
		}
	}
	labelOverrides := scope.BuildLabelOverrides(relevantAdj)
	summary := analytics.ComputeAudienceSummaryWithOverrides(curComments, baseComments, req.BrandHandle, labelOverrides)
	overlap := analytics.ComputeAudienceOverlap(groups)
	advocates := analytics.DiscoverAdvocatesWithOverrides(curComments, req.MinAdvPosts, req.MinAdvComments, req.BrandHandle, labelOverrides)
	creators := analytics.ComputeBaselineCreatorComparison(groups, req.BrandHandle)
	thresholds := buildAudienceThresholds(curComments, req.MinAdvPosts, req.MinAdvComments, len(advocates))
	// Surface human review counts so the UI shows the effect of adjustments on aggregates.
	if len(relevantAdj) > 0 {
		summary.CoverageNotes = append(summary.CoverageNotes,
			scope.AdjustmentNote(relevantAdj))
	}
	annotations := a.collectAnnotations(st, wsID, scopeInfo.SnapshotIDs)
	var aiComparison []scope.AIComparisonRow
	if len(annotations) > 0 {
		aiComparison = scope.BuildAIComparison(curComments, annotations)
	}

	return AudienceAnalysisResponse{
		Scope:             &scopeInfo,
		Classifications:   scope.BuildCategorySummaries(curComments, relevantAdj, 5),
		AIComparison:      aiComparison,
		OverlapWarnings:   overlapWarnings,
		BaselineWarning:   baselineWarning,
		ExcludedSnapshots: excludedSnapshots,
		Thresholds:        thresholds,
		Summary:           summary,
		Overlap:           overlap,
		Advocates:         advocates,
		Creators:          creators,
	}, nil
}

// buildAudienceThresholds records the effective thresholds, definitions, and zero-vs-insufficient status.
func buildAudienceThresholds(comments []models.Comment, minPosts int, minComments int, advocateCount int) AudienceThresholds {
	effPosts, effComments := analytics.EffectiveAdvocateThresholds(minPosts, minComments)
	posts := map[string]bool{}
	for _, c := range comments {
		posts[c.PostShortcode] = true
	}
	samplePosts := len(posts)
	// Sample cannot meet the comment threshold (or post threshold) when total rows/posts are below them.
	sufficient := len(comments) >= effComments && samplePosts >= effPosts
	status := "candidates_found"
	note := fmt.Sprintf("%d advocate candidate(s) matched >= %d comments across >= %d distinct posts. Heuristic supportive-label estimate — review evidence before treating as fact.", advocateCount, effComments, effPosts)
	if advocateCount == 0 {
		if !sufficient {
			status = "insufficient_evidence"
			note = fmt.Sprintf("Insufficient evidence: %d comment(s) across %d distinct post(s) cannot satisfy the active threshold (>= %d comments across >= %d distinct posts). This is not proof that no advocates exist.", len(comments), samplePosts, effComments, effPosts)
		} else {
			status = "zero_at_current_rules"
			note = fmt.Sprintf("Zero at current thresholds (>= %d comments across >= %d distinct posts) is not proof that no advocates exist — supportive praise is heuristic and may be missed. Lower thresholds or add data to test sensitivity.", effComments, effPosts)
		}
	}
	return AudienceThresholds{
		MinAdvocatePosts:    effPosts,
		MinAdvocateComments: effComments,
		SampleComments:      len(comments),
		SamplePosts:         samplePosts,
		SampleSufficient:    sufficient,
		AdvocateStatus:      status,
		AdvocateStatusNote:  note,
		Definitions: map[string]string{
			"substantive":      "Non-noise comment. Emoji-only, tag/mention-only, empty, and spam-rule matches are excluded by deterministic rules; excluded comments do not count toward substantive rate.",
			"unique_commenter": "Identity-resolved commenter: stable user ID first, handle fallback only when unambiguous; unresolved rows are excluded from unique commenter counts.",
			"advocate":         "Repeat supportive commenter: identity-resolved commenter (excluding the brand's own handle) with >= min_advocate_comments comments and >= min_advocate_posts distinct posts, at least one matching supportive-praise heuristic. Heuristic label for human review, not a fact.",
			"zero_threshold":   "Zero at the active threshold is not proof that no advocates exist; it reports only that no candidate matched these rules at this sample size.",
		},
	}
}

// ExportAudienceAnalysis exports the computed Audience Intelligence summary, overlap, advocates, and creator table.
func (a *App) ExportAudienceAnalysis(req AudienceAnalysisRequest, outputDir, format string) (string, error) {
	res, err := a.AnalyzeAudience(req)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	if strings.TrimSpace(format) == "" {
		format = "xlsx"
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_audience_%s.%s", time.Now().Format("20060102_150405"), strings.ToLower(format)))
	return analytics.ExportAudienceReport(res.Summary, res.Overlap, res.Advocates, res.Creators, target, format)
}
