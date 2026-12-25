package main

import (
	"errors"

	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- S3: Reviewable Heuristic Classifications ---

// collectAnnotations loads persisted AI annotations for the selected snapshots (datasets per
// snapshot plus the snapshot ID itself, which import/policy runs use as fallback dataset key).
func (a *App) collectAnnotations(st *store.Store, wsID string, snapshotIDs []string) map[string]store.StoredAnnotation {
	snapSet := map[string]bool{}
	for _, sid := range snapshotIDs {
		snapSet[sid] = true
	}
	datasetIDs := append([]string{}, snapshotIDs...)
	if datasets, err := st.ListDatasets(wsID); err == nil {
		for _, ds := range datasets {
			for _, sid := range ds.SnapshotIDs {
				if snapSet[sid] {
					datasetIDs = append(datasetIDs, ds.ID)
					break
				}
			}
		}
	}
	annotations := map[string]store.StoredAnnotation{}
	seen := map[string]bool{}
	for _, dsID := range datasetIDs {
		if seen[dsID] {
			continue
		}
		seen[dsID] = true
		if anns, err := st.ListAnnotations(wsID, dsID); err == nil {
			for k, v := range anns {
				annotations[k] = v
			}
		}
	}
	return annotations
}

// ClassificationReviewRequest selects the comments to review (snapshots or a saved dataset).
type ClassificationReviewRequest struct {
	SnapshotIDs []string `json:"snapshot_ids,omitempty"`
	DatasetID   string   `json:"dataset_id,omitempty"`
}

// ClassificationReview bundles rule definitions, evidence-linked category summaries, human
// adjustments, and an AI-vs-rule comparison for the selected comments.
type ClassificationReview struct {
	Scope        *scope.Info                           `json:"scope,omitempty"`
	Rules        []scope.ClassificationRule            `json:"rules"`
	Categories   []scope.ClassificationCategorySummary `json:"categories"`
	AIComparison []scope.AIComparisonRow               `json:"ai_comparison,omitempty"`
	Adjustments  []store.ClassificationAdjustment      `json:"adjustments,omitempty"`
	CommentCount int                                   `json:"comment_count"`
}

// GetClassificationReview returns evidence-linked heuristic classification review data for the selected scope.
func (a *App) GetClassificationReview(req ClassificationReviewRequest) (ClassificationReview, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return ClassificationReview{}, err
	}
	wsID := a.currentWorkspaceID()
	snapshotIDs := scope.ExplicitIDs(req.SnapshotIDs)
	if len(snapshotIDs) == 0 && req.DatasetID != "" {
		if ds, derr := st.GetDataset(wsID, req.DatasetID); derr == nil && ds != nil {
			snapshotIDs = ds.SnapshotIDs
		}
	}
	comments, _, info, err := a.resolveScopedComments(st, wsID, snapshotIDs, "")
	if err != nil {
		return ClassificationReview{}, err
	}
	allAdj, err := st.ListClassificationAdjustments(wsID, "")
	if err != nil {
		return ClassificationReview{}, err
	}
	selectedSnaps := map[string]bool{}
	for _, id := range info.SnapshotIDs {
		selectedSnaps[id] = true
	}
	var relevant []store.ClassificationAdjustment
	for _, adj := range allAdj {
		if len(selectedSnaps) == 0 || selectedSnaps[adj.SnapshotID] {
			relevant = append(relevant, adj)
		}
	}
	review := ClassificationReview{
		Scope:        &info,
		Rules:        scope.HeuristicRules(),
		Categories:   scope.BuildCategorySummaries(comments, relevant, 8),
		Adjustments:  relevant,
		CommentCount: len(comments),
	}
	annotations := a.collectAnnotations(st, wsID, info.SnapshotIDs)
	if len(annotations) > 0 {
		review.AIComparison = scope.BuildAIComparison(comments, annotations)
	}
	return review, nil
}

// SaveClassificationAdjustment persists a human confirm/correct/exclude decision on a heuristic label.
func (a *App) SaveClassificationAdjustment(adj store.ClassificationAdjustment) (*store.ClassificationAdjustment, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	if !scope.ValidCategory(adj.Category) {
		return nil, errors.New("unknown classification category: " + adj.Category)
	}
	adj.WorkspaceID = a.currentWorkspaceID()
	return st.SaveClassificationAdjustment(adj)
}

// DeleteClassificationAdjustment clears a human decision so the heuristic rule output resumes.
func (a *App) DeleteClassificationAdjustment(snapshotID, commentID, category string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteClassificationAdjustment(a.currentWorkspaceID(), snapshotID, commentID, category)
}
