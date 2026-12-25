package inbox

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// MorningSummary powers the Community Management Center morning priorities screen.
type MorningSummary struct {
	Greeting             string         `json:"greeting"`
	ComplaintsAwaiting   int            `json:"complaints_awaiting"`
	PotentialCustomers   int            `json:"potential_customers"`
	UnansweredQuestions  int            `json:"unanswered_questions"`
	TestimonialOpps      int            `json:"testimonial_opportunities"`
	ReputationRisks      int            `json:"reputation_risks"`
	TotalOpen            int            `json:"total_open"`
	TotalSnoozed         int            `json:"total_snoozed"`
	TotalResolved        int            `json:"total_resolved"`
	TotalConversations   int            `json:"total_conversations"`
	PendingApproval      int            `json:"pending_approval"`
	ApprovedReady        int            `json:"approved_ready"`
	OverdueConversations int            `json:"overdue_conversations"`
	AvgResponseTimeSec   int            `json:"avg_response_time_sec"`
	AvgResponseTimeLabel string         `json:"avg_response_time_label"`
	ResponseRatePct      float64        `json:"response_rate_pct"`
	SarcasmDetectedCount int            `json:"sarcasm_detected_count"`
	MarketplaceBreakdown map[string]int `json:"marketplace_breakdown,omitempty"`
}

// SyncResult reports how many inbox items were added or updated during a sync.
type SyncResult struct {
	Scope         *scope.Info    `json:"scope,omitempty"`
	BatchID       string         `json:"batch_id,omitempty"`
	SyncedCount   int            `json:"synced_count"`
	NewCount      int            `json:"new_count"`
	UpdatedCount  int            `json:"updated_count"`
	SkippedNoise  int            `json:"skipped_noise"`
	SkippedReason map[string]int `json:"skipped_reasons,omitempty"`
	BrandSkipped  int            `json:"brand_own_skipped"`
	TotalComments int            `json:"total_comments"`
	Summary       MorningSummary `json:"summary"`
}

// SyncPreview is a read-only dry run of an inbox sync: candidate counts, skipped noise
// breakdown, and scope/source-age information. It never writes to the database.
type SyncPreview struct {
	Scope                  *scope.Info    `json:"scope,omitempty"`
	TotalComments          int            `json:"total_comments"`
	CandidateConversations int            `json:"candidate_conversations"`
	NewCount               int            `json:"new_count"`
	ExistingCount          int            `json:"existing_count"`
	SkippedNoise           int            `json:"skipped_noise"`
	SkippedReasons         map[string]int `json:"skipped_reasons"`
	BrandOwnSkipped        int            `json:"brand_own_skipped"`
	BrandHandle            string         `json:"brand_handle,omitempty"`
	ScopeWarning           string         `json:"scope_warning,omitempty"`
	SourceNote             string         `json:"source_note,omitempty"`
}

// UndoResult reports what a safe undo of the last inbox import did.
type UndoResult struct {
	BatchID          string         `json:"batch_id"`
	RemovedCount     int            `json:"removed_count"`
	KeptUpdatedCount int            `json:"kept_updated_count"`
	KeptEditedCount  int            `json:"kept_edited_count"`
	RemovedItemIDs   []string       `json:"removed_item_ids,omitempty"`
	Summary          MorningSummary `json:"summary"`
}

// candidate is a comment classified into an inbox conversation, before any DB write.
type candidate struct {
	comment        models.Comment
	category       string
	severity       string
	score          int
	slaHours       int
	isSarcasm      bool
	mpChannel      string
	tags           []string
	postURL        string
	createdAt      time.Time
	alreadyReplied bool
	existing       *store.InboxItem
}

var reputationRiskRe = regexp.MustCompile(`(?i)\b(scam|penipu|boycott|boikot|viralin|lapor\s+bpom|bpom|palsu|fake|fraud|bahaya|racun\s+berbahaya|iritasi\s+parah|alergi\s+parah|melepuh|refund\s+tidak|polisi|somasi|hukum|lawsuit)\b`)

// SyncFromComments classifies deduplicated comments into the workspace Community Inbox,
// preserving existing human assignments, notes, snoozes, approvals, and resolutions.
// It records a durable import batch so the last sync can be safely undone.
func SyncFromComments(
	st *store.Store,
	workspaceID string,
	comments []models.Comment,
	brandHandle string,
	customTerms []indo.CustomTerm,
	now time.Time,
) (SyncResult, error) {
	return SyncFromCommentsScoped(st, workspaceID, comments, brandHandle, customTerms, now, nil)
}

// SyncFromCommentsScoped is SyncFromComments with scope metadata persisted on the import batch.
func SyncFromCommentsScoped(
	st *store.Store,
	workspaceID string,
	comments []models.Comment,
	brandHandle string,
	customTerms []indo.CustomTerm,
	now time.Time,
	scopeInfo *scope.Info,
) (SyncResult, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	batchID := store.NewInboxImportBatchID()
	cands, skippedReasons, brandSkipped, total := planCandidates(st, workspaceID, comments, brandHandle, customTerms, now)

	res := SyncResult{
		Scope:         scopeInfo,
		BatchID:       batchID,
		SkippedNoise:  sumReasons(skippedReasons),
		SkippedReason: skippedReasons,
		BrandSkipped:  brandSkipped,
		TotalComments: total,
	}
	createdIDs := make([]string, 0, len(cands))
	updatedIDs := make([]string, 0, len(cands))
	nowStr := now.UTC().Format(time.RFC3339)

	for _, cd := range cands {
		c := cd.comment
		slaDue := cd.createdAt.Add(time.Duration(cd.slaHours) * time.Hour).UTC().Format(time.RFC3339)

		if cd.existing != nil {
			existing := *cd.existing
			// Preserve human workflow state; only refresh telemetry & signals
			existing.LikeCount = c.LikeCount
			existing.IsVerified = c.IsVerified
			existing.PostShortcode = firstNonEmpty(c.PostShortcode, existing.PostShortcode)
			existing.PostURL = firstNonEmpty(cd.postURL, existing.PostURL)
			existing.PriorityScore = cd.score
			existing.MarketplaceChannel = firstNonEmpty(cd.mpChannel, existing.MarketplaceChannel)
			existing.IsSarcasm = cd.isSarcasm
			if len(cd.tags) > 0 {
				existing.Tags = cd.tags
			}
			if cd.alreadyReplied && existing.Status == "open" {
				existing.Status = "resolved"
				if existing.RespondedAt == "" {
					existing.RespondedAt = nowStr
				}
				if existing.ResolvedAt == "" {
					existing.ResolvedAt = nowStr
				}
			}
			if _, err := st.UpsertInboxItem(existing); err != nil {
				return res, err
			}
			updatedIDs = append(updatedIDs, existing.ID)
			res.UpdatedCount++
		} else {
			status := "open"
			respondedAt := ""
			resolvedAt := ""
			if cd.alreadyReplied {
				status = "resolved"
				respondedAt = nowStr
				resolvedAt = nowStr
			}
			item := store.InboxItem{
				WorkspaceID:        workspaceID,
				ImportBatchID:      batchID,
				CommentID:          c.ID,
				PostShortcode:      c.PostShortcode,
				PostURL:            cd.postURL,
				Username:           c.Username,
				CommentText:        c.Text,
				CommentCreatedAt:   c.CreatedAt,
				LikeCount:          c.LikeCount,
				IsVerified:         c.IsVerified,
				Category:           cd.category,
				PriorityScore:      cd.score,
				Severity:           cd.severity,
				Status:             status,
				SLADueAt:           slaDue,
				RespondedAt:        respondedAt,
				ResolvedAt:         resolvedAt,
				MarketplaceChannel: cd.mpChannel,
				IsSarcasm:          cd.isSarcasm,
				SourcePlatform:     "instagram",
				Tags:               cd.tags,
			}
			saved, err := st.UpsertInboxItem(item)
			if err != nil {
				return res, err
			}
			createdIDs = append(createdIDs, saved.ID)
			res.NewCount++
		}
		res.SyncedCount++
	}

	snapIDs := []string{}
	scopeSummary := ""
	if scopeInfo != nil {
		snapIDs = scopeInfo.SnapshotIDs
		scopeSummary = scopeInfo.Summary
	}
	if _, err := st.SaveInboxImportBatch(store.InboxImportBatch{
		ID:             batchID,
		WorkspaceID:    workspaceID,
		SnapshotIDs:    snapIDs,
		ScopeSummary:   scopeSummary,
		CreatedItemIDs: createdIDs,
		UpdatedItemIDs: updatedIDs,
		CreatedAt:      nowStr,
	}); err != nil {
		return res, err
	}

	sum, err := ComputeMorningSummary(st, workspaceID, now)
	if err != nil {
		return res, err
	}
	res.Summary = sum
	return res, nil
}

func sumReasons(m map[string]int) int {
	t := 0
	for _, n := range m {
		t += n
	}
	return t
}

// planCandidates classifies deduplicated comments without writing anything to the database.
// Shared by dry-run preview and the real sync.
func planCandidates(
	st *store.Store,
	workspaceID string,
	comments []models.Comment,
	brandHandle string,
	customTerms []indo.CustomTerm,
	now time.Time,
) (cands []candidate, skippedReasons map[string]int, brandSkipped, total int) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	total = len(comments)
	skippedReasons = map[string]int{}
	normBrand := analytics.NormalizeHandle(brandHandle)

	// Identify parent comments already answered by the brand handle
	brandRepliedParents := map[string]bool{}
	if normBrand != "" {
		for _, c := range comments {
			if c.IsReply && c.ParentID != "" && analytics.NormalizeHandle(c.Username) == normBrand {
				brandRepliedParents[c.ParentID] = true
			}
		}
	}

	for _, c := range comments {
		if c.ID == "" {
			continue
		}
		// Skip brand's own comments
		if normBrand != "" && analytics.NormalizeHandle(c.Username) == normBrand {
			brandSkipped++
			continue
		}
		if isNoise, reason := analytics.ClassifyNoise(c.Text); isNoise {
			skippedReasons[reason]++
			continue
		}

		indoRes := indo.AnalyzeComment(c.Text, customTerms)
		cat, severity, baseScore, slaHours := classifyForInbox(c, indoRes)
		if cat == "" {
			continue
		}

		// Boost priority based on engagement, verification, and sarcasm
		score := baseScore
		if c.LikeCount >= 50 {
			score += 14
		} else if c.LikeCount >= 10 {
			score += 8
		} else if c.LikeCount >= 3 {
			score += 4
		}
		if c.IsVerified {
			score += 10
		}
		if indoRes.IsSarcasm {
			score += 8
		}
		if score > 100 {
			score = 100
		}

		existing, err := st.GetInboxItemByComment(workspaceID, c.ID)
		if err != nil {
			existing = nil
		}

		postURL := strings.TrimSpace(c.PostURL)
		if postURL == "" && c.PostShortcode != "" {
			postURL = "https://www.instagram.com/p/" + c.PostShortcode + "/"
		}

		var tags []string
		for _, sl := range indoRes.MatchedSlang {
			tags = append(tags, "slang:"+sl.Term)
		}
		for _, ch := range indoRes.MarketplaceChannels {
			tags = append(tags, "channel:"+ch)
		}
		if indoRes.IsSarcasm {
			tags = append(tags, "sarcasm")
		}
		mpChannel := ""
		if len(indoRes.MarketplaceChannels) > 0 {
			mpChannel = strings.Join(indoRes.MarketplaceChannels, ", ")
		}

		cands = append(cands, candidate{
			comment:        c,
			category:       cat,
			severity:       severity,
			score:          score,
			slaHours:       slaHours,
			isSarcasm:      indoRes.IsSarcasm,
			mpChannel:      mpChannel,
			tags:           tags,
			postURL:        postURL,
			createdAt:      parseCommentTime(c, now),
			alreadyReplied: brandRepliedParents[c.ID],
			existing:       existing,
		})
	}
	return cands, skippedReasons, brandSkipped, total
}

// PreviewSync computes a read-only preview of what SyncFromComments would do. No DB writes.
func PreviewSync(
	st *store.Store,
	workspaceID string,
	comments []models.Comment,
	brandHandle string,
	customTerms []indo.CustomTerm,
	now time.Time,
	scopeInfo *scope.Info,
) (SyncPreview, error) {
	cands, skippedReasons, brandSkipped, total := planCandidates(st, workspaceID, comments, brandHandle, customTerms, now)
	p := SyncPreview{
		Scope:                  scopeInfo,
		TotalComments:          total,
		CandidateConversations: len(cands),
		SkippedNoise:           sumReasons(skippedReasons),
		SkippedReasons:         skippedReasons,
		BrandOwnSkipped:        brandSkipped,
		BrandHandle:            brandHandle,
		SourceNote:             "Historical snapshot data, not live monitoring. SLA timers count from each comment's original created_at; source age reflects when the snapshot was collected.",
	}
	for _, cd := range cands {
		if cd.existing != nil {
			p.ExistingCount++
		} else {
			p.NewCount++
		}
	}
	if scopeInfo != nil {
		if scopeInfo.Kind == scope.KindWorkspace && !scopeInfo.Explicit {
			p.ScopeWarning = fmt.Sprintf("Workspace-wide scope: %d snapshot(s) across the whole workspace will be used. Select a specific snapshot to narrow the dataset.", scopeInfo.SnapshotCount)
		} else if scopeInfo.Explicit {
			p.ScopeWarning = fmt.Sprintf("Selected dataset scope: only %d selected snapshot(s) will be used.", scopeInfo.SnapshotCount)
		}
	}
	return p, nil
}

// hasHumanEdits reports whether a conversation carries human workflow state that undo must never delete.
func hasHumanEdits(it store.InboxItem) bool {
	if strings.TrimSpace(it.Assignee) != "" || strings.TrimSpace(it.InternalNotes) != "" ||
		strings.TrimSpace(it.DraftReply) != "" || it.ReplyApproved || strings.TrimSpace(it.ApprovedBy) != "" ||
		strings.TrimSpace(it.RespondedAt) != "" || strings.TrimSpace(it.SnoozedUntil) != "" {
		return true
	}
	return it.Status != "open" && it.Status != "resolved"
}

// LastInboxImport returns the most recent undoable import batch, or nil when none exists.
func LastInboxImport(st *store.Store, workspaceID string) (*store.InboxImportBatch, error) {
	return st.GetLatestInboxImportBatch(workspaceID)
}

// UndoLastInboxImport safely undoes the last recorded import batch. It removes only
// conversations created by that batch that are still untouched; existing conversations
// updated by the batch and human-edited items are kept intact.
func UndoLastInboxImport(st *store.Store, workspaceID string, now time.Time) (UndoResult, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	batch, err := st.GetLatestInboxImportBatch(workspaceID)
	if err != nil {
		return UndoResult{}, err
	}
	if batch == nil {
		return UndoResult{}, fmt.Errorf("no inbox import batch available to undo")
	}
	if strings.TrimSpace(batch.UndoneAt) != "" {
		return UndoResult{}, fmt.Errorf("last inbox import batch was already undone")
	}
	nowStr := now.UTC().Format(time.RFC3339)
	out := UndoResult{BatchID: batch.ID}
	for _, id := range batch.CreatedItemIDs {
		it, err := st.GetInboxItem(workspaceID, id)
		if err != nil || it == nil {
			continue
		}
		// Only remove if it is still the untouched item created by this batch.
		if it.ImportBatchID != batch.ID || hasHumanEdits(*it) || it.UpdatedAt != it.CreatedAt {
			out.KeptEditedCount++
			continue
		}
		if err := st.DeleteInboxItem(workspaceID, id); err != nil {
			return out, err
		}
		out.RemovedCount++
		out.RemovedItemIDs = append(out.RemovedItemIDs, id)
	}
	out.KeptUpdatedCount = len(batch.UpdatedItemIDs)
	if err := st.MarkInboxImportBatchUndone(workspaceID, batch.ID, nowStr); err != nil {
		return out, err
	}
	sum, err := ComputeMorningSummary(st, workspaceID, now)
	if err != nil {
		return out, err
	}
	out.Summary = sum
	return out, nil
}

func classifyForInbox(c models.Comment, ind indo.CommentAnalysis) (category, severity string, baseScore, slaHours int) {
	text := c.Text
	// 1. Emerging reputation risks (highest urgency)
	if reputationRiskRe.MatchString(text) || (ind.IsSarcasm && c.LikeCount >= 5) {
		return "reputation_risk", "critical", 92, 2
	}
	// 2. Complaints / support issues / sarcastic failures
	if analytics.IsRisk(text) || ind.IsSarcasm || ind.ComplaintBoost {
		return "complaint", "high", 80, 4
	}
	// 3. Potential customers (buying intent / marketplace inquiry)
	if analytics.IsPurchaseIntent(text) || ind.BuyingIntentBoost {
		return "buying_intent", "high", 72, 8
	}
	// 4. Unanswered product questions
	if analytics.IsQuestion(text) {
		return "question", "medium", 60, 12
	}
	// 5. Testimonial opportunities (strong authentic praise)
	if analytics.IsSupportivePraise(text) {
		return "testimonial", "low", 45, 24
	}
	return "", "", 0, 0
}

func parseCommentTime(c models.Comment, fallback time.Time) time.Time {
	if c.CreatedAtTimestamp > 0 {
		return time.Unix(c.CreatedAtTimestamp, 0).UTC()
	}
	if c.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339, c.CreatedAt); err == nil {
			return t.UTC()
		}
	}
	return fallback.UTC()
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// ComputeMorningSummary aggregates live priority counters, SLA overdues, and response-time analytics.
func ComputeMorningSummary(st *store.Store, workspaceID string, now time.Time) (MorningSummary, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	items, err := st.ListInboxItems(workspaceID, "all", "all")
	if err != nil {
		return MorningSummary{}, err
	}

	hour := now.Hour()
	greeting := "Good morning, Marketing Team!"
	if hour >= 12 && hour < 17 {
		greeting = "Good afternoon, Marketing Team!"
	} else if hour >= 17 {
		greeting = "Good evening, Marketing Team!"
	}

	sum := MorningSummary{
		Greeting:             greeting,
		TotalConversations:   len(items),
		MarketplaceBreakdown: map[string]int{},
	}

	var totalRespSec int64
	var respSamples int
	var respondedCount int

	for _, it := range items {
		// Automatically wake expired snoozed items in metrics
		effectiveStatus := it.Status
		if effectiveStatus == "snoozed" && it.SnoozedUntil != "" {
			if stime, err := time.Parse(time.RFC3339, it.SnoozedUntil); err == nil && !stime.After(now) {
				effectiveStatus = "open"
			}
		}

		if it.IsSarcasm {
			sum.SarcasmDetectedCount++
		}
		if it.MarketplaceChannel != "" {
			for _, ch := range strings.Split(it.MarketplaceChannel, ",") {
				ch = strings.TrimSpace(ch)
				if ch != "" {
					sum.MarketplaceBreakdown[ch]++
				}
			}
		}

		if it.RespondedAt != "" || effectiveStatus == "resolved" {
			respondedCount++
			if it.ResponseTimeSec > 0 {
				totalRespSec += int64(it.ResponseTimeSec)
				respSamples++
			}
		}

		switch effectiveStatus {
		case "open", "in_progress":
			sum.TotalOpen++
			switch it.Category {
			case "complaint":
				sum.ComplaintsAwaiting++
			case "buying_intent":
				sum.PotentialCustomers++
			case "question":
				sum.UnansweredQuestions++
			case "testimonial":
				sum.TestimonialOpps++
			case "reputation_risk":
				sum.ReputationRisks++
			}
			if it.SLADueAt != "" {
				if due, err := time.Parse(time.RFC3339, it.SLADueAt); err == nil && due.Before(now) {
					sum.OverdueConversations++
				}
			}
			if strings.TrimSpace(it.DraftReply) != "" {
				if it.ReplyApproved {
					sum.ApprovedReady++
				} else {
					sum.PendingApproval++
				}
			}
		case "snoozed":
			sum.TotalSnoozed++
		case "resolved":
			sum.TotalResolved++
		}
	}

	if len(items) > 0 {
		sum.ResponseRatePct = math.Round((float64(respondedCount)/float64(len(items)))*1000) / 10
	}
	if respSamples > 0 {
		avg := int(totalRespSec / int64(respSamples))
		sum.AvgResponseTimeSec = avg
		sum.AvgResponseTimeLabel = FormatDurationHuman(avg)
	} else {
		sum.AvgResponseTimeLabel = "—"
	}

	return sum, nil
}

// FormatDurationHuman formats seconds into a readable duration like "2h 14m".
func FormatDurationHuman(sec int) string {
	if sec <= 0 {
		return "0m"
	}
	mins := sec / 60
	if mins < 1 {
		return fmt.Sprintf("%ds", sec)
	}
	hours := mins / 60
	remMins := mins % 60
	if hours >= 24 {
		days := hours / 24
		remHours := hours % 24
		return fmt.Sprintf("%dd %dh", days, remHours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, remMins)
	}
	return fmt.Sprintf("%dm", remMins)
}

// WorkflowUpdate applies assignment, notes, snooze, draft, approval, or resolution updates to an inbox item.
type WorkflowUpdate struct {
	ID            string `json:"id"`
	Status        string `json:"status,omitempty"`
	Assignee      string `json:"assignee,omitempty"`
	InternalNotes string `json:"internal_notes,omitempty"`
	SnoozeHours   int    `json:"snooze_hours,omitempty"`
	DraftReply    string `json:"draft_reply,omitempty"`
	ApproveReply  *bool  `json:"approve_reply,omitempty"`
	ApprovedBy    string `json:"approved_by,omitempty"`
	MarkResponded bool   `json:"mark_responded,omitempty"`
}

// ApplyWorkflowUpdate updates an inbox conversation while enforcing human approval & response-time tracking.
func ApplyWorkflowUpdate(st *store.Store, workspaceID string, upd WorkflowUpdate, now time.Time) (*store.InboxItem, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	it, err := st.GetInboxItem(workspaceID, upd.ID)
	if err != nil {
		return nil, err
	}
	nowStr := now.UTC().Format(time.RFC3339)

	if upd.Assignee != "" {
		it.Assignee = strings.TrimSpace(upd.Assignee)
	}
	if upd.InternalNotes != "" {
		it.InternalNotes = strings.TrimSpace(upd.InternalNotes)
	}
	if upd.DraftReply != "" {
		if strings.TrimSpace(upd.DraftReply) != strings.TrimSpace(it.DraftReply) {
			// Editing a draft resets human approval until explicitly approved again
			it.ReplyApproved = false
			it.ApprovedBy = ""
			it.ApprovedAt = ""
		}
		it.DraftReply = strings.TrimSpace(upd.DraftReply)
	}
	if upd.ApproveReply != nil {
		it.ReplyApproved = *upd.ApproveReply
		if it.ReplyApproved {
			it.ApprovedBy = firstNonEmpty(strings.TrimSpace(upd.ApprovedBy), "Marketing Reviewer")
			it.ApprovedAt = nowStr
		} else {
			it.ApprovedBy = ""
			it.ApprovedAt = ""
		}
	}
	if upd.SnoozeHours > 0 {
		it.Status = "snoozed"
		it.SnoozedUntil = now.Add(time.Duration(upd.SnoozeHours) * time.Hour).UTC().Format(time.RFC3339)
	}
	if upd.Status != "" {
		it.Status = upd.Status
		if upd.Status != "snoozed" {
			it.SnoozedUntil = ""
		}
		if upd.Status == "resolved" && it.ResolvedAt == "" {
			it.ResolvedAt = nowStr
		}
	}
	if upd.MarkResponded {
		it.RespondedAt = nowStr
		if it.Status == "open" || it.Status == "in_progress" {
			it.Status = "resolved"
			it.ResolvedAt = nowStr
		}
		refStart := now.Add(-15 * time.Minute)
		if it.CommentCreatedAt != "" {
			if parsed, perr := time.Parse(time.RFC3339, it.CommentCreatedAt); perr == nil && !parsed.After(now) {
				refStart = parsed
			}
		} else if it.CreatedAt != "" {
			if parsed, perr := time.Parse(time.RFC3339, it.CreatedAt); perr == nil && !parsed.After(now) {
				refStart = parsed
			}
		}
		diff := int(now.Sub(refStart).Seconds())
		if diff < 1 {
			diff = 60
		}
		it.ResponseTimeSec = diff
	}

	return st.UpsertInboxItem(*it)
}
