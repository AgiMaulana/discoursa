package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// --- v3.6 Community Inbox ---

func (s *Store) UpsertInboxItem(item InboxItem) (*InboxItem, error) {
	item.WorkspaceID = effectiveWorkspaceID(item.WorkspaceID)
	item.CommentID = strings.TrimSpace(item.CommentID)
	if item.CommentID == "" {
		return nil, errors.New("inbox item comment_id is required")
	}
	if item.Category == "" {
		item.Category = "question"
	}
	if item.Severity == "" {
		item.Severity = "medium"
	}
	if item.Status == "" {
		item.Status = "open"
	}
	if item.SourcePlatform == "" {
		item.SourcePlatform = "instagram"
	}
	now := nowUTC()
	if item.ID == "" {
		item.ID = newID("inb")
	}
	if item.CreatedAt == "" {
		item.CreatedAt = now
	}
	item.UpdatedAt = now

	var existingID string
	err := s.db.QueryRow(`SELECT id FROM inbox_items WHERE workspace_id = ? AND comment_id = ?`, item.WorkspaceID, item.CommentID).Scan(&existingID)
	if err == nil && existingID != "" {
		item.ID = existingID
	}

	_, err = s.db.Exec(`
		INSERT INTO inbox_items (
			id, workspace_id, campaign_id, snapshot_id, import_batch_id, comment_id, post_shortcode, post_url, username,
			comment_text, comment_created_at, like_count, is_verified, category, priority_score, severity,
			status, assignee, internal_notes, sla_due_at, snoozed_until, draft_reply, reply_approved,
			approved_by, approved_at, responded_at, response_time_sec, resolved_at, marketplace_channel,
			is_sarcasm, source_platform, tags_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, comment_id) DO UPDATE SET
			campaign_id = CASE WHEN excluded.campaign_id != '' THEN excluded.campaign_id ELSE inbox_items.campaign_id END,
			snapshot_id = CASE WHEN excluded.snapshot_id != '' THEN excluded.snapshot_id ELSE inbox_items.snapshot_id END,
			post_shortcode = CASE WHEN excluded.post_shortcode != '' THEN excluded.post_shortcode ELSE inbox_items.post_shortcode END,
			post_url = CASE WHEN excluded.post_url != '' THEN excluded.post_url ELSE inbox_items.post_url END,
			like_count = excluded.like_count,
			is_verified = excluded.is_verified,
			category = excluded.category,
			priority_score = excluded.priority_score,
			severity = excluded.severity,
			status = excluded.status,
			assignee = excluded.assignee,
			internal_notes = excluded.internal_notes,
			sla_due_at = excluded.sla_due_at,
			snoozed_until = excluded.snoozed_until,
			draft_reply = excluded.draft_reply,
			reply_approved = excluded.reply_approved,
			approved_by = excluded.approved_by,
			approved_at = excluded.approved_at,
			responded_at = excluded.responded_at,
			response_time_sec = excluded.response_time_sec,
			resolved_at = excluded.resolved_at,
			marketplace_channel = excluded.marketplace_channel,
			is_sarcasm = excluded.is_sarcasm,
			source_platform = excluded.source_platform,
			tags_json = excluded.tags_json,
			updated_at = excluded.updated_at`,
		item.ID, item.WorkspaceID, item.CampaignID, item.SnapshotID, item.ImportBatchID, item.CommentID, item.PostShortcode, item.PostURL,
		item.Username, item.CommentText, item.CommentCreatedAt, item.LikeCount, boolToInt(item.IsVerified),
		item.Category, item.PriorityScore, item.Severity, item.Status, item.Assignee, item.InternalNotes,
		item.SLADueAt, item.SnoozedUntil, item.DraftReply, boolToInt(item.ReplyApproved), item.ApprovedBy,
		item.ApprovedAt, item.RespondedAt, item.ResponseTimeSec, item.ResolvedAt, item.MarketplaceChannel,
		boolToInt(item.IsSarcasm), item.SourcePlatform, marshalJSON(item.Tags, "[]"), item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("upsert inbox item: %w", err)
	}
	return &item, nil
}

func scanInboxItem(sc interface{ Scan(dest ...any) error }) (InboxItem, error) {
	var it InboxItem
	var verified, approved, sarcasm int
	var tagsJSON string
	err := sc.Scan(
		&it.ID, &it.WorkspaceID, &it.CampaignID, &it.SnapshotID, &it.ImportBatchID, &it.CommentID, &it.PostShortcode, &it.PostURL,
		&it.Username, &it.CommentText, &it.CommentCreatedAt, &it.LikeCount, &verified, &it.Category, &it.PriorityScore,
		&it.Severity, &it.Status, &it.Assignee, &it.InternalNotes, &it.SLADueAt, &it.SnoozedUntil, &it.DraftReply,
		&approved, &it.ApprovedBy, &it.ApprovedAt, &it.RespondedAt, &it.ResponseTimeSec, &it.ResolvedAt,
		&it.MarketplaceChannel, &sarcasm, &it.SourcePlatform, &tagsJSON, &it.CreatedAt, &it.UpdatedAt,
	)
	if err != nil {
		return it, err
	}
	it.IsVerified = verified != 0
	it.ReplyApproved = approved != 0
	it.IsSarcasm = sarcasm != 0
	unmarshalJSON(tagsJSON, &it.Tags)
	return it, nil
}

const inboxSelectCols = `
	id, workspace_id, campaign_id, snapshot_id, import_batch_id, comment_id, post_shortcode, post_url, username,
	comment_text, comment_created_at, like_count, is_verified, category, priority_score, severity,
	status, assignee, internal_notes, sla_due_at, snoozed_until, draft_reply, reply_approved,
	approved_by, approved_at, responded_at, response_time_sec, resolved_at, marketplace_channel,
	is_sarcasm, source_platform, tags_json, created_at, updated_at`

func (s *Store) GetInboxItem(workspaceID, id string) (*InboxItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+inboxSelectCols+` FROM inbox_items WHERE workspace_id = ? AND id = ?`, ws, id)
	it, err := scanInboxItem(row)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *Store) GetInboxItemByComment(workspaceID, commentID string) (*InboxItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+inboxSelectCols+` FROM inbox_items WHERE workspace_id = ? AND comment_id = ?`, ws, commentID)
	it, err := scanInboxItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *Store) ListInboxItems(workspaceID, status, category string) ([]InboxItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT ` + inboxSelectCols + ` FROM inbox_items WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(status) != "" && status != "all" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	if strings.TrimSpace(category) != "" && category != "all" {
		q += ` AND category = ?`
		args = append(args, category)
	}
	q += ` ORDER BY priority_score DESC, updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InboxItem
	for rows.Next() {
		it, err := scanInboxItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) DeleteInboxItem(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM inbox_items WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// SaveInboxImportBatch persists durable metadata for an inbox sync batch.
func (s *Store) SaveInboxImportBatch(b InboxImportBatch) (*InboxImportBatch, error) {
	b.WorkspaceID = effectiveWorkspaceID(b.WorkspaceID)
	if strings.TrimSpace(b.ID) == "" {
		b.ID = newID("inbbatch")
	}
	if strings.TrimSpace(b.CreatedAt) == "" {
		b.CreatedAt = nowUTC()
	}
	_, err := s.db.Exec(`
		INSERT INTO inbox_import_batches (
			id, workspace_id, snapshot_ids_json, scope_summary,
			created_item_ids_json, updated_item_ids_json, created_at, undone_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			snapshot_ids_json = excluded.snapshot_ids_json,
			scope_summary = excluded.scope_summary,
			created_item_ids_json = excluded.created_item_ids_json,
			updated_item_ids_json = excluded.updated_item_ids_json,
			created_at = excluded.created_at,
			undone_at = excluded.undone_at`,
		b.ID, b.WorkspaceID, marshalJSON(b.SnapshotIDs, "[]"), strings.TrimSpace(b.ScopeSummary),
		marshalJSON(b.CreatedItemIDs, "[]"), marshalJSON(b.UpdatedItemIDs, "[]"), b.CreatedAt, b.UndoneAt,
	)
	if err != nil {
		return nil, fmt.Errorf("save inbox import batch: %w", err)
	}
	return &b, nil
}

func scanInboxImportBatch(sc interface{ Scan(dest ...any) error }) (InboxImportBatch, error) {
	var b InboxImportBatch
	var snapJSON, createdJSON, updatedJSON string
	if err := sc.Scan(&b.ID, &b.WorkspaceID, &snapJSON, &b.ScopeSummary, &createdJSON, &updatedJSON, &b.CreatedAt, &b.UndoneAt); err != nil {
		return b, err
	}
	unmarshalJSON(snapJSON, &b.SnapshotIDs)
	unmarshalJSON(createdJSON, &b.CreatedItemIDs)
	unmarshalJSON(updatedJSON, &b.UpdatedItemIDs)
	return b, nil
}

const inboxImportBatchCols = `id, workspace_id, snapshot_ids_json, scope_summary, created_item_ids_json, updated_item_ids_json, created_at, undone_at`

// GetInboxImportBatch returns a single import batch by id.
func (s *Store) GetInboxImportBatch(workspaceID, id string) (*InboxImportBatch, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+inboxImportBatchCols+` FROM inbox_import_batches WHERE workspace_id = ? AND id = ?`, ws, id)
	b, err := scanInboxImportBatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// GetLatestInboxImportBatch returns the most recent import batch (even if undone), or nil when none exists.
func (s *Store) GetLatestInboxImportBatch(workspaceID string) (*InboxImportBatch, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+inboxImportBatchCols+` FROM inbox_import_batches
		WHERE workspace_id = ?
		ORDER BY created_at DESC, rowid DESC LIMIT 1`, ws)
	b, err := scanInboxImportBatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// MarkInboxImportBatchUndone marks a batch as undone so it is no longer offered for undo.
func (s *Store) MarkInboxImportBatchUndone(workspaceID, id, undoneAt string) error {
	if strings.TrimSpace(undoneAt) == "" {
		undoneAt = nowUTC()
	}
	_, err := s.db.Exec(`UPDATE inbox_import_batches SET undone_at = ? WHERE workspace_id = ? AND id = ?`,
		undoneAt, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.6 Saved Reply Templates ---

func (s *Store) SaveReplyTemplate(t ReplyTemplate) (*ReplyTemplate, error) {
	t.WorkspaceID = effectiveWorkspaceID(t.WorkspaceID)
	t.Title = strings.TrimSpace(t.Title)
	t.Body = strings.TrimSpace(t.Body)
	if t.Title == "" || t.Body == "" {
		return nil, errors.New("template title and body are required")
	}
	if t.Category == "" {
		t.Category = "general"
	}
	if t.Language == "" {
		t.Language = "id"
	}
	now := nowUTC()
	if t.ID == "" {
		t.ID = newID("tpl")
		t.CreatedAt = now
	}
	if t.CreatedAt == "" {
		t.CreatedAt = now
	}
	t.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO reply_templates (id, workspace_id, title, category, language, body, shortcut, tags_json, usage_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			category = excluded.category,
			language = excluded.language,
			body = excluded.body,
			shortcut = excluded.shortcut,
			tags_json = excluded.tags_json,
			usage_count = excluded.usage_count,
			updated_at = excluded.updated_at`,
		t.ID, t.WorkspaceID, t.Title, t.Category, t.Language, t.Body, t.Shortcut, marshalJSON(t.Tags, "[]"), t.UsageCount, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ListReplyTemplates(workspaceID, category string) ([]ReplyTemplate, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, title, category, language, body, shortcut, tags_json, usage_count, created_at, updated_at
		FROM reply_templates WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(category) != "" && category != "all" {
		q += ` AND category = ?`
		args = append(args, category)
	}
	q += ` ORDER BY usage_count DESC, updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReplyTemplate
	for rows.Next() {
		var t ReplyTemplate
		var tagsJSON string
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.Title, &t.Category, &t.Language, &t.Body, &t.Shortcut, &tagsJSON, &t.UsageCount, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(tagsJSON, &t.Tags)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) IncrementReplyTemplateUsage(workspaceID, id string) error {
	_, err := s.db.Exec(`UPDATE reply_templates SET usage_count = usage_count + 1, updated_at = ? WHERE workspace_id = ? AND id = ?`,
		nowUTC(), effectiveWorkspaceID(workspaceID), id)
	return err
}

func (s *Store) DeleteReplyTemplate(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM reply_templates WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.8 Editorial Content Calendar ---

func (s *Store) SaveEditorialCalendarItem(it EditorialCalendarItem) (*EditorialCalendarItem, error) {
	it.WorkspaceID = effectiveWorkspaceID(it.WorkspaceID)
	it.Title = strings.TrimSpace(it.Title)
	if it.Title == "" {
		return nil, errors.New("calendar item title is required")
	}
	if it.Format == "" {
		it.Format = "reel"
	}
	if it.ApprovalStage == "" {
		it.ApprovalStage = "idea"
	}
	now := nowUTC()
	if it.ID == "" {
		it.ID = newID("cal")
		it.CreatedAt = now
	}
	if it.CreatedAt == "" {
		it.CreatedAt = now
	}
	it.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO editorial_calendar (
			id, workspace_id, campaign_id, artifact_id, title, format, pillar, scheduled_date, deadline_at,
			approval_stage, assignee, notes, source_comment_ids_json, position, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			artifact_id = excluded.artifact_id,
			title = excluded.title,
			format = excluded.format,
			pillar = excluded.pillar,
			scheduled_date = excluded.scheduled_date,
			deadline_at = excluded.deadline_at,
			approval_stage = excluded.approval_stage,
			assignee = excluded.assignee,
			notes = excluded.notes,
			source_comment_ids_json = excluded.source_comment_ids_json,
			position = excluded.position,
			updated_at = excluded.updated_at`,
		it.ID, it.WorkspaceID, it.CampaignID, it.ArtifactID, it.Title, it.Format, it.Pillar,
		it.ScheduledDate, it.DeadlineAt, it.ApprovalStage, it.Assignee, it.Notes,
		marshalJSON(it.SourceCommentIDs, "[]"), it.Position, it.CreatedAt, it.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *Store) ListEditorialCalendarItems(workspaceID, stage string) ([]EditorialCalendarItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, artifact_id, title, format, pillar, scheduled_date, deadline_at,
		approval_stage, assignee, notes, source_comment_ids_json, position, created_at, updated_at
		FROM editorial_calendar WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(stage) != "" && stage != "all" {
		q += ` AND approval_stage = ?`
		args = append(args, stage)
	}
	q += ` ORDER BY CASE WHEN scheduled_date = '' THEN 1 ELSE 0 END, scheduled_date ASC, position ASC, updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EditorialCalendarItem
	for rows.Next() {
		var it EditorialCalendarItem
		var srcJSON string
		if err := rows.Scan(&it.ID, &it.WorkspaceID, &it.CampaignID, &it.ArtifactID, &it.Title, &it.Format,
			&it.Pillar, &it.ScheduledDate, &it.DeadlineAt, &it.ApprovalStage, &it.Assignee, &it.Notes,
			&srcJSON, &it.Position, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(srcJSON, &it.SourceCommentIDs)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) DeleteEditorialCalendarItem(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM editorial_calendar WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.9 Campaign Experiment Tracker ---

func (s *Store) SaveExperiment(exp CampaignExperiment) (*CampaignExperiment, error) {
	exp.WorkspaceID = effectiveWorkspaceID(exp.WorkspaceID)
	exp.Title = strings.TrimSpace(exp.Title)
	if exp.Title == "" {
		return nil, errors.New("experiment title is required")
	}
	if exp.VariantALabel == "" {
		exp.VariantALabel = "Variant A"
	}
	if exp.VariantBLabel == "" {
		exp.VariantBLabel = "Variant B"
	}
	if exp.PrimaryMetric == "" {
		exp.PrimaryMetric = "intent_rate"
	}
	if exp.Status == "" {
		exp.Status = "planned"
	}
	now := nowUTC()
	if exp.ID == "" {
		exp.ID = newID("exp")
		exp.CreatedAt = now
	}
	if exp.CreatedAt == "" {
		exp.CreatedAt = now
	}
	exp.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO experiments (
			id, workspace_id, campaign_id, title, hypothesis, variant_a_label, variant_b_label,
			variant_a_shortcodes_json, variant_b_shortcodes_json, primary_metric, status, winner,
			outcome_summary, lessons_learned, started_at, ended_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			title = excluded.title,
			hypothesis = excluded.hypothesis,
			variant_a_label = excluded.variant_a_label,
			variant_b_label = excluded.variant_b_label,
			variant_a_shortcodes_json = excluded.variant_a_shortcodes_json,
			variant_b_shortcodes_json = excluded.variant_b_shortcodes_json,
			primary_metric = excluded.primary_metric,
			status = excluded.status,
			winner = excluded.winner,
			outcome_summary = excluded.outcome_summary,
			lessons_learned = excluded.lessons_learned,
			started_at = excluded.started_at,
			ended_at = excluded.ended_at,
			updated_at = excluded.updated_at`,
		exp.ID, exp.WorkspaceID, exp.CampaignID, exp.Title, exp.Hypothesis, exp.VariantALabel, exp.VariantBLabel,
		marshalJSON(exp.VariantAShortcodes, "[]"), marshalJSON(exp.VariantBShortcodes, "[]"),
		exp.PrimaryMetric, exp.Status, exp.Winner, exp.OutcomeSummary, exp.LessonsLearned,
		exp.StartedAt, exp.EndedAt, exp.CreatedAt, exp.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &exp, nil
}

func (s *Store) ListExperiments(workspaceID, status string) ([]CampaignExperiment, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, title, hypothesis, variant_a_label, variant_b_label,
		variant_a_shortcodes_json, variant_b_shortcodes_json, primary_metric, status, winner,
		outcome_summary, lessons_learned, started_at, ended_at, created_at, updated_at
		FROM experiments WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(status) != "" && status != "all" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CampaignExperiment
	for rows.Next() {
		var exp CampaignExperiment
		var aJSON, bJSON string
		if err := rows.Scan(&exp.ID, &exp.WorkspaceID, &exp.CampaignID, &exp.Title, &exp.Hypothesis,
			&exp.VariantALabel, &exp.VariantBLabel, &aJSON, &bJSON, &exp.PrimaryMetric, &exp.Status,
			&exp.Winner, &exp.OutcomeSummary, &exp.LessonsLearned, &exp.StartedAt, &exp.EndedAt,
			&exp.CreatedAt, &exp.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(aJSON, &exp.VariantAShortcodes)
		unmarshalJSON(bJSON, &exp.VariantBShortcodes)
		out = append(out, exp)
	}
	return out, rows.Err()
}

func (s *Store) DeleteExperiment(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM experiments WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.8 UGC Management ---

func (s *Store) SaveUGCAsset(u UGCAsset) (*UGCAsset, error) {
	u.WorkspaceID = effectiveWorkspaceID(u.WorkspaceID)
	u.CreatorHandle = strings.TrimSpace(u.CreatorHandle)
	u.QuoteText = strings.TrimSpace(u.QuoteText)
	if u.QuoteText == "" {
		return nil, errors.New("UGC quote_text is required")
	}
	if u.AssetType == "" {
		u.AssetType = "testimonial"
	}
	if u.PermissionStatus == "" {
		u.PermissionStatus = "identified"
	}
	if u.UsageRights == "" {
		u.UsageRights = "unspecified"
	}
	if u.PublishingStatus == "" {
		u.PublishingStatus = "backlog"
	}
	now := nowUTC()
	if u.ID == "" {
		u.ID = newID("ugc")
		u.CreatedAt = now
	}
	if u.CreatedAt == "" {
		u.CreatedAt = now
	}
	u.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO ugc_assets (
			id, workspace_id, campaign_id, comment_id, post_shortcode, post_url, creator_handle, quote_text,
			asset_type, permission_status, usage_rights, publishing_status, consent_evidence, expires_at,
			notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			creator_handle = excluded.creator_handle,
			quote_text = excluded.quote_text,
			asset_type = excluded.asset_type,
			permission_status = excluded.permission_status,
			usage_rights = excluded.usage_rights,
			publishing_status = excluded.publishing_status,
			consent_evidence = excluded.consent_evidence,
			expires_at = excluded.expires_at,
			notes = excluded.notes,
			updated_at = excluded.updated_at`,
		u.ID, u.WorkspaceID, u.CampaignID, u.CommentID, u.PostShortcode, u.PostURL, u.CreatorHandle, u.QuoteText,
		u.AssetType, u.PermissionStatus, u.UsageRights, u.PublishingStatus, u.ConsentEvidence, u.ExpiresAt,
		u.Notes, u.CreatedAt, u.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) ListUGCAssets(workspaceID, permStatus string) ([]UGCAsset, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, comment_id, post_shortcode, post_url, creator_handle, quote_text,
		asset_type, permission_status, usage_rights, publishing_status, consent_evidence, expires_at,
		notes, created_at, updated_at FROM ugc_assets WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(permStatus) != "" && permStatus != "all" {
		q += ` AND permission_status = ?`
		args = append(args, permStatus)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UGCAsset
	for rows.Next() {
		var u UGCAsset
		if err := rows.Scan(&u.ID, &u.WorkspaceID, &u.CampaignID, &u.CommentID, &u.PostShortcode, &u.PostURL,
			&u.CreatorHandle, &u.QuoteText, &u.AssetType, &u.PermissionStatus, &u.UsageRights,
			&u.PublishingStatus, &u.ConsentEvidence, &u.ExpiresAt, &u.Notes, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) DeleteUGCAsset(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM ugc_assets WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.9 KOL Shortlist & Disclosure Checklist ---

func (s *Store) SaveKOLShortlistItem(k KOLShortlistItem) (*KOLShortlistItem, error) {
	k.WorkspaceID = effectiveWorkspaceID(k.WorkspaceID)
	k.DisplayLabel = strings.TrimSpace(k.DisplayLabel)
	k.CreatorHandle = strings.TrimPrefix(strings.TrimSpace(k.CreatorHandle), "@")
	if k.DisplayLabel == "" {
		k.DisplayLabel = "@" + k.CreatorHandle
	}
	if k.DisplayLabel == "@" || k.DisplayLabel == "" {
		return nil, errors.New("creator handle or display_label is required")
	}
	if k.Tier == "" {
		k.Tier = "micro"
	}
	if k.Currency == "" {
		k.Currency = "IDR"
	}
	if k.RenewalDecision == "" {
		k.RenewalDecision = "undecided"
	}
	now := nowUTC()
	if k.ID == "" {
		k.ID = newID("kol")
		k.CreatedAt = now
	}
	if k.CreatedAt == "" {
		k.CreatedAt = now
	}
	k.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO kol_shortlist (
			id, workspace_id, campaign_id, creator_id, creator_handle, display_label, tier,
			estimated_fee, currency, target_message, disclosure_ad_tag, disclosure_paid_partner,
			disclosure_claims_checked, disclosure_brief_approved, renewal_decision, notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			creator_id = excluded.creator_id,
			creator_handle = excluded.creator_handle,
			display_label = excluded.display_label,
			tier = excluded.tier,
			estimated_fee = excluded.estimated_fee,
			currency = excluded.currency,
			target_message = excluded.target_message,
			disclosure_ad_tag = excluded.disclosure_ad_tag,
			disclosure_paid_partner = excluded.disclosure_paid_partner,
			disclosure_claims_checked = excluded.disclosure_claims_checked,
			disclosure_brief_approved = excluded.disclosure_brief_approved,
			renewal_decision = excluded.renewal_decision,
			notes = excluded.notes,
			updated_at = excluded.updated_at`,
		k.ID, k.WorkspaceID, k.CampaignID, k.CreatorID, k.CreatorHandle, k.DisplayLabel, k.Tier,
		k.EstimatedFee, k.Currency, k.TargetMessage, boolToInt(k.DisclosureAdTag), boolToInt(k.DisclosurePaidPartner),
		boolToInt(k.DisclosureClaimsChecked), boolToInt(k.DisclosureBriefApproved), k.RenewalDecision,
		k.Notes, k.CreatedAt, k.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &k, nil
}

func (s *Store) ListKOLShortlist(workspaceID, campaignID string) ([]KOLShortlistItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, creator_id, creator_handle, display_label, tier,
		estimated_fee, currency, target_message, disclosure_ad_tag, disclosure_paid_partner,
		disclosure_claims_checked, disclosure_brief_approved, renewal_decision, notes, created_at, updated_at
		FROM kol_shortlist WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(campaignID) != "" {
		q += ` AND campaign_id = ?`
		args = append(args, campaignID)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []KOLShortlistItem
	for rows.Next() {
		var k KOLShortlistItem
		var d1, d2, d3, d4 int
		if err := rows.Scan(&k.ID, &k.WorkspaceID, &k.CampaignID, &k.CreatorID, &k.CreatorHandle, &k.DisplayLabel,
			&k.Tier, &k.EstimatedFee, &k.Currency, &k.TargetMessage, &d1, &d2, &d3, &d4,
			&k.RenewalDecision, &k.Notes, &k.CreatedAt, &k.UpdatedAt); err != nil {
			return nil, err
		}
		k.DisclosureAdTag = d1 != 0
		k.DisclosurePaidPartner = d2 != 0
		k.DisclosureClaimsChecked = d3 != 0
		k.DisclosureBriefApproved = d4 != 0
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) DeleteKOLShortlistItem(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM kol_shortlist WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- Brand Terminology (Indonesian & Custom Dictionary) ---

func (s *Store) SaveBrandTerminology(bt BrandTerminology) (*BrandTerminology, error) {
	bt.WorkspaceID = effectiveWorkspaceID(bt.WorkspaceID)
	bt.Term = strings.TrimSpace(bt.Term)
	if bt.Term == "" {
		return nil, errors.New("terminology term is required")
	}
	if bt.Kind == "" {
		bt.Kind = "product_nickname"
	}
	if bt.SentimentHint == "" {
		bt.SentimentHint = "neutral"
	}
	now := nowUTC()
	if bt.ID == "" {
		bt.ID = newID("trm")
		bt.CreatedAt = now
	}
	if bt.CreatedAt == "" {
		bt.CreatedAt = now
	}
	bt.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO brand_terminology (id, workspace_id, term, canonical_meaning, kind, sentiment_hint, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, term) DO UPDATE SET
			canonical_meaning = excluded.canonical_meaning,
			kind = excluded.kind,
			sentiment_hint = excluded.sentiment_hint,
			updated_at = excluded.updated_at`,
		bt.ID, bt.WorkspaceID, bt.Term, bt.CanonicalMeaning, bt.Kind, bt.SentimentHint, bt.CreatedAt, bt.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &bt, nil
}

func (s *Store) ListBrandTerminology(workspaceID string) ([]BrandTerminology, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`SELECT id, workspace_id, term, canonical_meaning, kind, sentiment_hint, created_at, updated_at
		FROM brand_terminology WHERE workspace_id = ? ORDER BY kind ASC, term ASC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BrandTerminology
	for rows.Next() {
		var bt BrandTerminology
		if err := rows.Scan(&bt.ID, &bt.WorkspaceID, &bt.Term, &bt.CanonicalMeaning, &bt.Kind, &bt.SentimentHint, &bt.CreatedAt, &bt.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, bt)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBrandTerminology(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM brand_terminology WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- v3.7 Daily Marketing Briefs ---

func (s *Store) SaveDailyBrief(b DailyBriefRecord) (*DailyBriefRecord, error) {
	b.WorkspaceID = effectiveWorkspaceID(b.WorkspaceID)
	now := nowUTC()
	if b.ID == "" {
		b.ID = newID("brf")
	}
	if b.BriefDate == "" {
		b.BriefDate = now[:10]
	}
	if b.CreatedAt == "" {
		b.CreatedAt = now
	}
	_, err := s.db.Exec(`
		INSERT INTO daily_briefs (id, workspace_id, brief_date, title, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			payload_json = excluded.payload_json`,
		b.ID, b.WorkspaceID, b.BriefDate, b.Title, b.PayloadJSON, b.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) ListDailyBriefs(workspaceID string, limit int) ([]DailyBriefRecord, error) {
	ws := effectiveWorkspaceID(workspaceID)
	if limit <= 0 {
		limit = 14
	}
	rows, err := s.db.Query(`SELECT id, workspace_id, brief_date, title, payload_json, created_at
		FROM daily_briefs WHERE workspace_id = ? ORDER BY brief_date DESC, created_at DESC LIMIT ?`, ws, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DailyBriefRecord
	for rows.Next() {
		var b DailyBriefRecord
		if err := rows.Scan(&b.ID, &b.WorkspaceID, &b.BriefDate, &b.Title, &b.PayloadJSON, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
