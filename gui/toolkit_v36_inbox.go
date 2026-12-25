package main

import (
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/inbox"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// --- v3.6 Bindings: Community Management Center & AI Reply Assistant ---

func (a *App) loadWorkspaceCustomTerms(st *store.Store, wsID string) []indo.CustomTerm {
	rows, err := st.ListBrandTerminology(wsID)
	if err != nil {
		return nil
	}
	out := make([]indo.CustomTerm, 0, len(rows))
	for _, r := range rows {
		out = append(out, indo.CustomTerm{
			ID:               r.ID,
			Term:             r.Term,
			CanonicalMeaning: r.CanonicalMeaning,
			Kind:             r.Kind,
			SentimentHint:    r.SentimentHint,
		})
	}
	return out
}

func (a *App) resolveWorkspaceBrandHandle(st *store.Store, wsID, override string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	wsList, err := st.ListWorkspaces(true)
	if err == nil {
		for _, w := range wsList {
			if w.ID == wsID && strings.TrimSpace(w.BrandHandle) != "" {
				return w.BrandHandle
			}
		}
	}
	return ""
}

func (a *App) resolveAllSnapshotIDs(st *store.Store, wsID string, snapshotIDs []string) ([]string, error) {
	if len(snapshotIDs) > 0 {
		return snapshotIDs, nil
	}
	snaps, err := st.ListSnapshots(wsID, "")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(snaps))
	for _, s := range snaps {
		ids = append(ids, s.ID)
	}
	return ids, nil
}

// SyncCommunityInbox imports & classifies comments from selected (or all) workspace snapshots into the Community Inbox.
func (a *App) SyncCommunityInbox(snapshotIDs []string, brandHandle string) (inbox.SyncResult, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return inbox.SyncResult{}, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, info, err := a.resolveScopedComments(st, wsID, snapshotIDs, "")
	if err != nil {
		return inbox.SyncResult{}, err
	}
	bh := a.resolveWorkspaceBrandHandle(st, wsID, brandHandle)
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	res, err := inbox.SyncFromCommentsScoped(st, wsID, comments, bh, terms, time.Now().UTC(), &info)
	if err != nil {
		return inbox.SyncResult{}, err
	}
	res.Scope = &info
	return res, nil
}

// PreviewCommunityInbox dry-runs an inbox sync from selected (or all) workspace snapshots:
// candidate counts, skipped noise reasons, scope warning and source age. No DB writes.
func (a *App) PreviewCommunityInbox(snapshotIDs []string, brandHandle string) (inbox.SyncPreview, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return inbox.SyncPreview{}, err
	}
	wsID := a.currentWorkspaceID()
	comments, _, info, err := a.resolveScopedComments(st, wsID, snapshotIDs, "")
	if err != nil {
		return inbox.SyncPreview{}, err
	}
	bh := a.resolveWorkspaceBrandHandle(st, wsID, brandHandle)
	terms := a.loadWorkspaceCustomTerms(st, wsID)
	prev, err := inbox.PreviewSync(st, wsID, comments, bh, terms, time.Now().UTC(), &info)
	if err != nil {
		return inbox.SyncPreview{}, err
	}
	prev.Scope = &info
	return prev, nil
}

// UndoLastInboxImport safely reverses the most recent inbox sync batch.
func (a *App) UndoLastInboxImport() (inbox.UndoResult, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return inbox.UndoResult{}, err
	}
	return inbox.UndoLastInboxImport(st, a.currentWorkspaceID(), time.Now().UTC())
}

// GetLastInboxImport returns the most recent undoable inbox sync batch, or nil when none exists.
func (a *App) GetLastInboxImport() (*store.InboxImportBatch, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return inbox.LastInboxImport(st, a.currentWorkspaceID())
}

// GetCommunityMorningSummary returns today's priority counts, SLA overdues, and response-time analytics.
func (a *App) GetCommunityMorningSummary() (inbox.MorningSummary, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return inbox.MorningSummary{}, err
	}
	return inbox.ComputeMorningSummary(st, a.currentWorkspaceID(), time.Now().UTC())
}

// ListCommunityInbox returns filtered Community Inbox items ordered by priority score.
func (a *App) ListCommunityInbox(status, category string) ([]store.InboxItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return st.ListInboxItems(a.currentWorkspaceID(), status, category)
}

// UpdateInboxItemWorkflow saves assignments, notes, snooze, draft reply, human approval, or resolution.
func (a *App) UpdateInboxItemWorkflow(upd inbox.WorkflowUpdate) (*store.InboxItem, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	return inbox.ApplyWorkflowUpdate(st, a.currentWorkspaceID(), upd, time.Now().UTC())
}

// DeleteInboxItem removes an item from the Community Inbox.
func (a *App) DeleteInboxItem(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteInboxItem(a.currentWorkspaceID(), id)
}

// GenerateInboxReplyInput requests a contextual reply suggestion for an inbox conversation.
type GenerateInboxReplyInput struct {
	InboxItemID    string `json:"inbox_item_id"`
	VoiceProfileID string `json:"voice_profile_id,omitempty"`
	ExtraGuidance  string `json:"extra_guidance,omitempty"`
	UseAI          bool   `json:"use_ai"`
}

// GenerateInboxReplySuggestion drafts a contextual reply grounded in Brand Voice, approved FAQs, and templates.
func (a *App) GenerateInboxReplySuggestion(in GenerateInboxReplyInput) (inbox.ReplySuggestion, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return inbox.ReplySuggestion{}, err
	}
	wsID := a.currentWorkspaceID()
	item, err := st.GetInboxItem(wsID, in.InboxItemID)
	if err != nil {
		return inbox.ReplySuggestion{}, err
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
	faqs, _ := st.ListLibraryItems(wsID, "faq")
	tpls, _ := st.ListReplyTemplates(wsID, "all")
	terms := a.loadWorkspaceCustomTerms(st, wsID)

	var client insights.ProviderClient
	anonymize := true
	if in.UseAI {
		if c, eff, cerr := a.buildWorkspaceAIClient(false); cerr == nil {
			client = c
			anonymize = eff.AnonymizeBeforeSend
		}
	}

	return inbox.GenerateReply(a.effectiveContext(), client, inbox.ReplySuggestionRequest{
		Item:          *item,
		Voice:         voice,
		ApprovedFAQs:  faqs,
		Templates:     tpls,
		CustomTerms:   terms,
		ExtraGuidance: in.ExtraGuidance,
		UseAI:         in.UseAI && client != nil,
		Anonymize:     anonymize,
	})
}

// ListReplyTemplates returns saved response templates (auto-seeding Indonesian starter templates if empty).
func (a *App) ListReplyTemplates(category string) ([]store.ReplyTemplate, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	wsID := a.currentWorkspaceID()
	list, err := st.ListReplyTemplates(wsID, category)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 && (category == "" || category == "all") {
		for _, def := range inbox.DefaultReplyTemplates(wsID) {
			_, _ = st.SaveReplyTemplate(def)
		}
		return st.ListReplyTemplates(wsID, category)
	}
	return list, nil
}

func (a *App) SaveReplyTemplate(t store.ReplyTemplate) (*store.ReplyTemplate, error) {
	st, err := a.toolkitStore()
	if err != nil {
		return nil, err
	}
	t.WorkspaceID = a.currentWorkspaceID()
	return st.SaveReplyTemplate(t)
}

func (a *App) UseReplyTemplate(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.IncrementReplyTemplateUsage(a.currentWorkspaceID(), id)
}

func (a *App) DeleteReplyTemplate(id string) error {
	st, err := a.toolkitStore()
	if err != nil {
		return err
	}
	return st.DeleteReplyTemplate(a.currentWorkspaceID(), id)
}
