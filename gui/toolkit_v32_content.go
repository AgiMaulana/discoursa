package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/content"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.2 Bindings: Content Opportunities, Brand Voice, Drafts, Library, Leads, Product Feedback ---

// ListContentOpportunities extracts ranked, evidence-linked editorial opportunities from snapshots.
func (a *App) ListContentOpportunities(snapshotIDs []string, datasetID string, likeWeighted bool) ([]content.ContentOpportunity, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, err := st.LoadDeduplicatedComments(wsID, snapshotIDs)
	if err != nil {
		return nil, err
	}
	var anns map[string]store.StoredAnnotation
	if strings.TrimSpace(datasetID) != "" {
		anns, _ = st.ListAnnotations(wsID, datasetID)
	}
	return content.ExtractOpportunities(comments, anns, likeWeighted), nil
}

// GenerateContentDraft generates (or regenerates) an editable hook, Reel script, carousel, caption, CTA, or FAQ draft.
type GenerateDraftInput struct {
	SnapshotIDs      []string `json:"snapshot_ids"`
	DatasetID        string   `json:"dataset_id,omitempty"`
	CampaignID       string   `json:"campaign_id,omitempty"`
	ExistingID       string   `json:"existing_id,omitempty"`
	ArtifactType     string   `json:"artifact_type"`
	TopicTitle       string   `json:"topic_title"`
	ExtraInstruction string   `json:"extra_instruction,omitempty"`
	SourceCommentIDs []string `json:"source_comment_ids,omitempty"`
	CoverageNote     string   `json:"coverage_note,omitempty"`
	VoiceProfileID   string   `json:"voice_profile_id,omitempty"`
	UseAI            bool     `json:"use_ai"`
}

func (a *App) GenerateContentDraft(in GenerateDraftInput) (*store.ContentArtifact, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()

	comments, _, err := st.LoadDeduplicatedComments(wsID, in.SnapshotIDs)
	if err != nil {
		return nil, err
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
		c, eff, cerr := a.buildWorkspaceAIClient(false)
		if cerr != nil {
			return nil, cerr
		}
		client = c
		anonymize = eff.AnonymizeBeforeSend
	}

	art, err := content.GenerateDraft(a.effectiveContext(), client, content.DraftRequest{
		WorkspaceID:      wsID,
		DatasetID:        in.DatasetID,
		CampaignID:       in.CampaignID,
		ExistingID:       in.ExistingID,
		ArtifactType:     in.ArtifactType,
		TopicTitle:       in.TopicTitle,
		ExtraInstruction: in.ExtraInstruction,
		SourceComments:   comments,
		CoverageNote:     in.CoverageNote,
		Voice:            voice,
		Anonymize:        anonymize,
	})
	if err != nil {
		return nil, err
	}
	return st.SaveContentArtifact(art)
}

func (a *App) ListContentArtifacts(artifactType string) ([]store.ContentArtifact, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListContentArtifacts(a.currentWorkspaceID(), artifactType)
}

func (a *App) SaveContentArtifact(art store.ContentArtifact) (*store.ContentArtifact, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	art.WorkspaceID = a.currentWorkspaceID()
	return st.SaveContentArtifact(art)
}

func (a *App) DeleteContentArtifact(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteContentArtifact(a.currentWorkspaceID(), id)
}

func (a *App) ListBrandVoices() ([]store.BrandVoiceProfile, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListBrandVoices(a.currentWorkspaceID())
}

func (a *App) SaveBrandVoice(v store.BrandVoiceProfile) (*store.BrandVoiceProfile, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	v.WorkspaceID = a.currentWorkspaceID()
	return st.SaveBrandVoice(v)
}

// --- FAQ & Testimonial Library ---

func (a *App) ListLibraryItems(kind string) ([]store.LibraryItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListLibraryItems(a.currentWorkspaceID(), kind)
}

func (a *App) SaveLibraryItem(item store.LibraryItem) (*store.LibraryItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	item.WorkspaceID = a.currentWorkspaceID()
	return st.SaveLibraryItem(item)
}

func (a *App) DeleteLibraryItem(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteLibraryItem(a.currentWorkspaceID(), id)
}

func (a *App) ExportLibrary(kind string, outputDir string, anonymize bool, approvedOnly bool) (string, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return "", err
	}
	items, err := st.ListLibraryItems(a.currentWorkspaceID(), kind)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	label := kind
	if label == "" {
		label = "library"
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_%s_%s.csv", label, time.Now().Format("20060102_150405")))
	outPath, _, err := content.ExportLibraryCSV(items, target, anonymize, approvedOnly)
	return outPath, err
}

// --- Leads & Product Feedback ---

func (a *App) SyncLeadsFromSnapshots(snapshotIDs []string, brandHandle string) ([]store.LeadRecord, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, err := st.LoadDeduplicatedComments(wsID, snapshotIDs)
	if err != nil {
		return nil, err
	}
	candidates := content.DetectUnansweredLeads(comments, brandHandle)
	existing, _ := st.ListLeads(wsID, "")
	seen := map[string]bool{}
	for _, e := range existing {
		seen[e.CommentID] = true
	}
	for _, c := range candidates {
		if seen[c.ID] {
			continue
		}
		_, _ = st.SaveLead(store.LeadRecord{
			WorkspaceID:   wsID,
			CommentID:     c.ID,
			PostShortcode: c.PostShortcode,
			PostURL:       c.PostURL,
			Username:      c.Username,
			CommentText:   c.Text,
			Status:        "new",
			Unanswered:    true,
		})
	}
	return st.ListLeads(wsID, "")
}

func (a *App) ListLeads(status string) ([]store.LeadRecord, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListLeads(a.currentWorkspaceID(), status)
}

func (a *App) SaveLead(l store.LeadRecord) (*store.LeadRecord, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	l.WorkspaceID = a.currentWorkspaceID()
	return st.SaveLead(l)
}

func (a *App) ExportLeads(status, outputDir string, anonymize bool) (string, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return "", err
	}
	leads, err := st.ListLeads(a.currentWorkspaceID(), status)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_leads_%s.csv", time.Now().Format("20060102_150405")))
	return content.ExportLeadsCSV(leads, target, anonymize)
}

func (a *App) ListProductFeedback() ([]store.ProductFeedback, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListProductFeedback(a.currentWorkspaceID())
}

func (a *App) SaveProductFeedback(fb store.ProductFeedback) (*store.ProductFeedback, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	fb.WorkspaceID = a.currentWorkspaceID()
	return st.SaveProductFeedback(fb)
}

func (a *App) ExportProductFeedback(outputDir string) (string, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return "", err
	}
	items, err := st.ListProductFeedback(a.currentWorkspaceID())
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = a.DefaultOutputDir()
	}
	target := filepath.Join(dir, fmt.Sprintf("ig_product_feedback_%s.csv", time.Now().Format("20060102_150405")))
	return content.ExportFeedbackCSV(items, target)
}
