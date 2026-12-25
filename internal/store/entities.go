package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// --- Workspace AI Policy ---

func (s *Store) GetAIPolicy(workspaceID string) (*WorkspaceAIPolicy, error) {
	ws := effectiveWorkspaceID(workspaceID)
	var p WorkspaceAIPolicy
	var inherit, localOnly, anon, bg int
	var allowedJSON string
	err := s.db.QueryRow(`
		SELECT workspace_id, inherit_global, provider, model, base_url, acp_agent_id, acp_command,
			local_only, anonymize_before_send, max_substantive, allow_background_ai, allowed_providers_json,
			external_confirmed_at, updated_at
		FROM workspace_ai_policies WHERE workspace_id = ?`, ws).Scan(
		&p.WorkspaceID, &inherit, &p.Provider, &p.Model, &p.BaseURL, &p.ACPAgentID, &p.ACPCommand,
		&localOnly, &anon, &p.MaxSubstantive, &bg, &allowedJSON, &p.ExternalConfirmedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return &WorkspaceAIPolicy{
			WorkspaceID:         ws,
			InheritGlobal:       true,
			AnonymizeBeforeSend: true,
			MaxSubstantive:      300,
			AllowBackgroundAI:   false,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	p.InheritGlobal = inherit != 0
	p.LocalOnly = localOnly != 0
	p.AnonymizeBeforeSend = anon != 0
	p.AllowBackgroundAI = bg != 0
	unmarshalJSON(allowedJSON, &p.AllowedProviders)
	return &p, nil
}

func (s *Store) SaveAIPolicy(p WorkspaceAIPolicy) (*WorkspaceAIPolicy, error) {
	p.WorkspaceID = effectiveWorkspaceID(p.WorkspaceID)
	p.UpdatedAt = nowUTC()
	if p.MaxSubstantive < 0 {
		p.MaxSubstantive = 0
	}
	_, err := s.db.Exec(`
		INSERT INTO workspace_ai_policies (
			workspace_id, inherit_global, provider, model, base_url, acp_agent_id, acp_command,
			local_only, anonymize_before_send, max_substantive, allow_background_ai, allowed_providers_json,
			external_confirmed_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id) DO UPDATE SET
			inherit_global = excluded.inherit_global,
			provider = excluded.provider,
			model = excluded.model,
			base_url = excluded.base_url,
			acp_agent_id = excluded.acp_agent_id,
			acp_command = excluded.acp_command,
			local_only = excluded.local_only,
			anonymize_before_send = excluded.anonymize_before_send,
			max_substantive = excluded.max_substantive,
			allow_background_ai = excluded.allow_background_ai,
			allowed_providers_json = excluded.allowed_providers_json,
			external_confirmed_at = excluded.external_confirmed_at,
			updated_at = excluded.updated_at`,
		p.WorkspaceID, boolToInt(p.InheritGlobal), strings.ToLower(strings.TrimSpace(p.Provider)),
		strings.TrimSpace(p.Model), strings.TrimSpace(p.BaseURL), strings.TrimSpace(p.ACPAgentID),
		strings.TrimSpace(p.ACPCommand), boolToInt(p.LocalOnly), boolToInt(p.AnonymizeBeforeSend),
		p.MaxSubstantive, boolToInt(p.AllowBackgroundAI), marshalJSON(p.AllowedProviders, "[]"),
		p.ExternalConfirmedAt, p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s.GetAIPolicy(p.WorkspaceID)
}

// --- Classification Adjustments (S3 review) ---

// ListClassificationAdjustments returns persisted human review decisions for a workspace (optionally filtered by snapshot).
func (s *Store) ListClassificationAdjustments(workspaceID, snapshotID string) ([]ClassificationAdjustment, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT workspace_id, snapshot_id, comment_id, category, action, original, corrected, note, updated_at
		FROM classification_adjustments WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(snapshotID) != "" {
		q += ` AND snapshot_id = ?`
		args = append(args, snapshotID)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClassificationAdjustment
	for rows.Next() {
		var a ClassificationAdjustment
		var orig, corr int
		if err := rows.Scan(&a.WorkspaceID, &a.SnapshotID, &a.CommentID, &a.Category, &a.Action, &orig, &corr, &a.Note, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.Original = orig != 0
		a.Corrected = corr != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// SaveClassificationAdjustment upserts a human confirmation, correction, or exclusion.
func (s *Store) SaveClassificationAdjustment(a ClassificationAdjustment) (*ClassificationAdjustment, error) {
	a.WorkspaceID = effectiveWorkspaceID(a.WorkspaceID)
	if strings.TrimSpace(a.SnapshotID) == "" || strings.TrimSpace(a.CommentID) == "" || strings.TrimSpace(a.Category) == "" {
		return nil, errors.New("snapshot_id, comment_id, and category are required")
	}
	if a.Action != "confirm" && a.Action != "correct" && a.Action != "exclude" {
		return nil, errors.New("action must be confirm, correct, or exclude")
	}
	if a.UpdatedAt == "" {
		a.UpdatedAt = nowUTC()
	}
	_, err := s.db.Exec(`
		INSERT INTO classification_adjustments (
			workspace_id, snapshot_id, comment_id, category, action, original, corrected, note, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, snapshot_id, comment_id, category) DO UPDATE SET
			action = excluded.action,
			original = excluded.original,
			corrected = excluded.corrected,
			note = excluded.note,
			updated_at = excluded.updated_at`,
		a.WorkspaceID, a.SnapshotID, a.CommentID, a.Category, a.Action,
		boolToInt(a.Original), boolToInt(a.Corrected), a.Note, a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// DeleteClassificationAdjustment clears a prior human review decision so rule behavior resumes.
func (s *Store) DeleteClassificationAdjustment(workspaceID, snapshotID, commentID, category string) error {
	ws := effectiveWorkspaceID(workspaceID)
	_, err := s.db.Exec(`DELETE FROM classification_adjustments
		WHERE workspace_id = ? AND snapshot_id = ? AND comment_id = ? AND category = ?`, ws, snapshotID, commentID, category)
	return err
}

// --- Stored Annotations ---

func (s *Store) SaveAnnotations(workspaceID, datasetID string, items []StoredAnnotation) error {
	ws := effectiveWorkspaceID(workspaceID)
	if strings.TrimSpace(datasetID) == "" {
		return errors.New("dataset_id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		INSERT INTO annotations (
			workspace_id, dataset_id, comment_id, polarity, emotion, secondary_emotion, aspects_json,
			driver, is_question, is_risk_flag, confidence, detected_language, translated_text,
			translation_lang, slang_notes, is_sarcasm, human_reviewed, provider, model, prompt_version, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, dataset_id, comment_id) DO UPDATE SET
			polarity = excluded.polarity,
			emotion = excluded.emotion,
			secondary_emotion = excluded.secondary_emotion,
			aspects_json = excluded.aspects_json,
			driver = excluded.driver,
			is_question = excluded.is_question,
			is_risk_flag = excluded.is_risk_flag,
			confidence = excluded.confidence,
			detected_language = CASE WHEN excluded.detected_language != '' THEN excluded.detected_language ELSE annotations.detected_language END,
			translated_text = CASE WHEN excluded.translated_text != '' THEN excluded.translated_text ELSE annotations.translated_text END,
			translation_lang = CASE WHEN excluded.translation_lang != '' THEN excluded.translation_lang ELSE annotations.translation_lang END,
			slang_notes = CASE WHEN excluded.slang_notes != '' THEN excluded.slang_notes ELSE annotations.slang_notes END,
			is_sarcasm = excluded.is_sarcasm,
			human_reviewed = excluded.human_reviewed,
			provider = excluded.provider,
			model = excluded.model,
			prompt_version = excluded.prompt_version,
			updated_at = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := nowUTC()
	for _, a := range items {
		if a.UpdatedAt == "" {
			a.UpdatedAt = now
		}
		if _, err := stmt.Exec(
			ws, datasetID, a.CommentID, a.Polarity, a.Emotion, a.SecondaryEmotion,
			marshalJSON(a.Aspects, "[]"), a.Driver, boolToInt(a.IsQuestion), boolToInt(a.IsRiskFlag),
			a.Confidence, a.DetectedLanguage, a.TranslatedText, a.TranslationLang, a.SlangNotes,
			boolToInt(a.IsSarcasm), boolToInt(a.HumanReviewed), a.Provider, a.Model, a.PromptVersion, a.UpdatedAt,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListAnnotations(workspaceID, datasetID string) (map[string]StoredAnnotation, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT workspace_id, dataset_id, comment_id, polarity, emotion, secondary_emotion, aspects_json,
			driver, is_question, is_risk_flag, confidence, detected_language, translated_text,
			translation_lang, slang_notes, is_sarcasm, human_reviewed, provider, model, prompt_version, updated_at
		FROM annotations WHERE workspace_id = ? AND dataset_id = ?`, ws, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]StoredAnnotation)
	for rows.Next() {
		var a StoredAnnotation
		var aspectsJSON string
		var isQ, isR, isSarc, isRev int
		if err := rows.Scan(
			&a.WorkspaceID, &a.DatasetID, &a.CommentID, &a.Polarity, &a.Emotion, &a.SecondaryEmotion, &aspectsJSON,
			&a.Driver, &isQ, &isR, &a.Confidence, &a.DetectedLanguage, &a.TranslatedText,
			&a.TranslationLang, &a.SlangNotes, &isSarc, &isRev, &a.Provider, &a.Model, &a.PromptVersion, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		a.IsQuestion = isQ != 0
		a.IsRiskFlag = isR != 0
		a.IsSarcasm = isSarc != 0
		a.HumanReviewed = isRev != 0
		unmarshalJSON(aspectsJSON, &a.Aspects)
		out[a.CommentID] = a
	}
	return out, rows.Err()
}

// --- Brand Voice Profiles ---

func (s *Store) SaveBrandVoice(v BrandVoiceProfile) (*BrandVoiceProfile, error) {
	v.WorkspaceID = effectiveWorkspaceID(v.WorkspaceID)
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" {
		v.Name = "Default Brand Voice"
	}
	if strings.TrimSpace(v.ID) == "" {
		v.ID = newID("bv")
		v.Version = 1
	} else {
		var curVer int
		if err := s.db.QueryRow(`SELECT version FROM brand_voice_profiles WHERE workspace_id = ? AND id = ?`, v.WorkspaceID, v.ID).Scan(&curVer); err == nil {
			v.Version = curVer + 1
		} else if v.Version <= 0 {
			v.Version = 1
		}
	}
	if v.Language == "" {
		v.Language = "en"
	}
	v.UpdatedAt = nowUTC()

	_, err := s.db.Exec(`
		INSERT INTO brand_voice_profiles (id, workspace_id, name, target_audience, tone, guidelines, prohibited_phrases_json, language, version, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			target_audience = excluded.target_audience,
			tone = excluded.tone,
			guidelines = excluded.guidelines,
			prohibited_phrases_json = excluded.prohibited_phrases_json,
			language = excluded.language,
			version = excluded.version,
			updated_at = excluded.updated_at
		WHERE brand_voice_profiles.workspace_id = excluded.workspace_id`,
		v.ID, v.WorkspaceID, v.Name, v.TargetAudience, v.Tone, v.Guidelines,
		marshalJSON(v.ProhibitedPhrases, "[]"), v.Language, v.Version, v.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Store) ListBrandVoices(workspaceID string) ([]BrandVoiceProfile, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, name, target_audience, tone, guidelines, prohibited_phrases_json, language, version, updated_at
		FROM brand_voice_profiles WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BrandVoiceProfile
	for rows.Next() {
		var v BrandVoiceProfile
		var prohibJSON string
		if err := rows.Scan(&v.ID, &v.WorkspaceID, &v.Name, &v.TargetAudience, &v.Tone, &v.Guidelines, &prohibJSON, &v.Language, &v.Version, &v.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(prohibJSON, &v.ProhibitedPhrases)
		out = append(out, v)
	}
	return out, rows.Err()
}

// --- Content Artifacts ---

func (s *Store) SaveContentArtifact(a ContentArtifact) (*ContentArtifact, error) {
	a.WorkspaceID = effectiveWorkspaceID(a.WorkspaceID)
	a.Title = strings.TrimSpace(a.Title)
	if a.Title == "" {
		return nil, errors.New("artifact title is required")
	}
	now := nowUTC()
	if strings.TrimSpace(a.ID) == "" {
		a.ID = newID("art")
		a.Version = 1
		a.CreatedAt = now
	} else {
		var curVer int
		if err := s.db.QueryRow(`SELECT version FROM content_artifacts WHERE workspace_id = ? AND id = ?`, a.WorkspaceID, a.ID).Scan(&curVer); err == nil {
			a.Version = curVer + 1
		} else if a.Version <= 0 {
			a.Version = 1
		}
		if a.CreatedAt == "" {
			a.CreatedAt = now
		}
	}
	if a.Status == "" {
		a.Status = "draft"
	}
	a.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO content_artifacts (
			id, workspace_id, dataset_id, campaign_id, artifact_type, title, body, structured_json,
			source_comment_ids_json, coverage_note, voice_profile_id, version, status, provider, model, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			body = excluded.body,
			structured_json = excluded.structured_json,
			source_comment_ids_json = excluded.source_comment_ids_json,
			coverage_note = excluded.coverage_note,
			voice_profile_id = excluded.voice_profile_id,
			version = excluded.version,
			status = excluded.status,
			provider = excluded.provider,
			model = excluded.model,
			updated_at = excluded.updated_at
		WHERE content_artifacts.workspace_id = excluded.workspace_id`,
		a.ID, a.WorkspaceID, a.DatasetID, a.CampaignID, a.ArtifactType, a.Title, a.Body,
		marshalJSON(a.StructuredData, "{}"), marshalJSON(a.SourceCommentIDs, "[]"),
		a.CoverageNote, a.VoiceProfileID, a.Version, a.Status, a.Provider, a.Model, a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) ListContentArtifacts(workspaceID, artifactType string) ([]ContentArtifact, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, dataset_id, campaign_id, artifact_type, title, body, structured_json,
			source_comment_ids_json, coverage_note, voice_profile_id, version, status, provider, model, created_at, updated_at
		FROM content_artifacts WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(artifactType) != "" {
		q += ` AND artifact_type = ?`
		args = append(args, artifactType)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ContentArtifact
	for rows.Next() {
		var a ContentArtifact
		var structJSON, srcJSON string
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.DatasetID, &a.CampaignID, &a.ArtifactType, &a.Title, &a.Body,
			&structJSON, &srcJSON, &a.CoverageNote, &a.VoiceProfileID, &a.Version, &a.Status, &a.Provider, &a.Model, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(structJSON, &a.StructuredData)
		unmarshalJSON(srcJSON, &a.SourceCommentIDs)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) DeleteContentArtifact(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM content_artifacts WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- FAQ & Testimonial Library ---

func (s *Store) SaveLibraryItem(item LibraryItem) (*LibraryItem, error) {
	item.WorkspaceID = effectiveWorkspaceID(item.WorkspaceID)
	item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
	if item.Kind != "faq" && item.Kind != "testimonial" {
		return nil, errors.New("library item kind must be faq or testimonial")
	}
	if strings.TrimSpace(item.QuestionOrQuote) == "" {
		return nil, errors.New("question or quote text is required")
	}
	if strings.TrimSpace(item.Title) == "" {
		item.Title = item.QuestionOrQuote
		if len(item.Title) > 64 {
			item.Title = item.Title[:64] + "…"
		}
	}
	if item.ApprovalStatus == "" {
		item.ApprovalStatus = "pending"
	}
	if item.ReusePermission == "" {
		item.ReusePermission = "unknown"
	}
	now := nowUTC()
	if strings.TrimSpace(item.ID) == "" {
		item.ID = newID("lib")
		item.CreatedAt = now
	}
	if item.CreatedAt == "" {
		item.CreatedAt = now
	}
	item.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO library_items (
			id, workspace_id, kind, title, question_or_quote, suggested_copy,
			source_comment_id, source_username, source_shortcode, campaign_tag, product_tag,
			tags_json, approval_status, reuse_permission, consent_date, consent_note, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			question_or_quote = excluded.question_or_quote,
			suggested_copy = excluded.suggested_copy,
			campaign_tag = excluded.campaign_tag,
			product_tag = excluded.product_tag,
			tags_json = excluded.tags_json,
			approval_status = excluded.approval_status,
			reuse_permission = excluded.reuse_permission,
			consent_date = excluded.consent_date,
			consent_note = excluded.consent_note,
			updated_at = excluded.updated_at
		WHERE library_items.workspace_id = excluded.workspace_id`,
		item.ID, item.WorkspaceID, item.Kind, item.Title, item.QuestionOrQuote, item.SuggestedCopy,
		item.SourceCommentID, item.SourceUsername, item.SourceShortcode, item.CampaignTag, item.ProductTag,
		marshalJSON(item.Tags, "[]"), item.ApprovalStatus, item.ReusePermission, item.ConsentDate, item.ConsentNote,
		item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) ListLibraryItems(workspaceID, kind string) ([]LibraryItem, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, kind, title, question_or_quote, suggested_copy,
			source_comment_id, source_username, source_shortcode, campaign_tag, product_tag,
			tags_json, approval_status, reuse_permission, consent_date, consent_note, created_at, updated_at
		FROM library_items WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(kind) != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LibraryItem
	for rows.Next() {
		var it LibraryItem
		var tagsJSON string
		if err := rows.Scan(&it.ID, &it.WorkspaceID, &it.Kind, &it.Title, &it.QuestionOrQuote, &it.SuggestedCopy,
			&it.SourceCommentID, &it.SourceUsername, &it.SourceShortcode, &it.CampaignTag, &it.ProductTag,
			&tagsJSON, &it.ApprovalStatus, &it.ReusePermission, &it.ConsentDate, &it.ConsentNote, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(tagsJSON, &it.Tags)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) DeleteLibraryItem(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM library_items WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- Leads Pipeline ---

func (s *Store) SaveLead(l LeadRecord) (*LeadRecord, error) {
	l.WorkspaceID = effectiveWorkspaceID(l.WorkspaceID)
	if strings.TrimSpace(l.CommentID) == "" {
		return nil, errors.New("comment_id is required")
	}
	l.Status = strings.ToLower(strings.TrimSpace(l.Status))
	switch l.Status {
	case "new", "review", "follow_up", "closed":
	default:
		l.Status = "new"
	}
	now := nowUTC()
	if strings.TrimSpace(l.ID) == "" {
		l.ID = newID("lead")
	}
	if l.CreatedAt == "" {
		l.CreatedAt = now
	}
	l.UpdatedAt = now

	// Append status transition audit entry if status changed.
	var existingStatus, existingHist string
	if err := s.db.QueryRow(`SELECT status, history_json FROM leads WHERE workspace_id = ? AND comment_id = ?`, l.WorkspaceID, l.CommentID).Scan(&existingStatus, &existingHist); err == nil {
		var hist []string
		unmarshalJSON(existingHist, &hist)
		if existingStatus != l.Status {
			hist = append(hist, fmt.Sprintf("%s: %s -> %s", now, existingStatus, l.Status))
		}
		l.History = hist
	} else if len(l.History) == 0 {
		l.History = []string{fmt.Sprintf("%s: created (%s)", now, l.Status)}
	}

	_, err := s.db.Exec(`
		INSERT INTO leads (
			id, workspace_id, campaign_id, comment_id, post_shortcode, post_url, username, comment_text,
			status, owner_note, due_date, unanswered, history_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, comment_id) DO UPDATE SET
			campaign_id = CASE WHEN excluded.campaign_id != '' THEN excluded.campaign_id ELSE leads.campaign_id END,
			status = excluded.status,
			owner_note = excluded.owner_note,
			due_date = excluded.due_date,
			unanswered = excluded.unanswered,
			history_json = excluded.history_json,
			updated_at = excluded.updated_at`,
		l.ID, l.WorkspaceID, l.CampaignID, l.CommentID, l.PostShortcode, l.PostURL, l.Username, l.CommentText,
		l.Status, l.OwnerNote, l.DueDate, boolToInt(l.Unanswered), marshalJSON(l.History, "[]"), l.CreatedAt, l.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) ListLeads(workspaceID, status string) ([]LeadRecord, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, comment_id, post_shortcode, post_url, username, comment_text,
			status, owner_note, due_date, unanswered, history_json, created_at, updated_at
		FROM leads WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(status) != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeadRecord
	for rows.Next() {
		var l LeadRecord
		var unans int
		var histJSON string
		if err := rows.Scan(&l.ID, &l.WorkspaceID, &l.CampaignID, &l.CommentID, &l.PostShortcode, &l.PostURL,
			&l.Username, &l.CommentText, &l.Status, &l.OwnerNote, &l.DueDate, &unans, &histJSON, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		l.Unanswered = unans != 0
		unmarshalJSON(histJSON, &l.History)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) DeleteLead(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM leads WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- Product Feedback ---

func (s *Store) SaveProductFeedback(fb ProductFeedback) (*ProductFeedback, error) {
	fb.WorkspaceID = effectiveWorkspaceID(fb.WorkspaceID)
	fb.Topic = strings.TrimSpace(fb.Topic)
	if fb.Topic == "" {
		return nil, errors.New("feedback topic is required")
	}
	if fb.FeedbackType == "" {
		fb.FeedbackType = "request"
	}
	if fb.Status == "" {
		fb.Status = "open"
	}
	if fb.Frequency <= 0 {
		fb.Frequency = 1
	}
	now := nowUTC()
	if strings.TrimSpace(fb.ID) == "" {
		fb.ID = newID("fb")
		fb.CreatedAt = now
	}
	if fb.CreatedAt == "" {
		fb.CreatedAt = now
	}
	fb.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO product_feedback (
			id, workspace_id, topic, product, feedback_type, frequency, dataset_ids_json,
			source_comment_ids_json, sample_quotes_json, coverage_note, status, assignment_note, tags_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			topic = excluded.topic,
			product = excluded.product,
			feedback_type = excluded.feedback_type,
			frequency = excluded.frequency,
			dataset_ids_json = excluded.dataset_ids_json,
			source_comment_ids_json = excluded.source_comment_ids_json,
			sample_quotes_json = excluded.sample_quotes_json,
			coverage_note = excluded.coverage_note,
			status = excluded.status,
			assignment_note = excluded.assignment_note,
			tags_json = excluded.tags_json,
			updated_at = excluded.updated_at
		WHERE product_feedback.workspace_id = excluded.workspace_id`,
		fb.ID, fb.WorkspaceID, fb.Topic, fb.Product, fb.FeedbackType, fb.Frequency,
		marshalJSON(fb.DatasetIDs, "[]"), marshalJSON(fb.SourceCommentIDs, "[]"),
		marshalJSON(fb.SampleQuotes, "[]"), fb.CoverageNote, fb.Status, fb.AssignmentNote,
		marshalJSON(fb.Tags, "[]"), fb.CreatedAt, fb.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &fb, nil
}

func (s *Store) ListProductFeedback(workspaceID string) ([]ProductFeedback, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, topic, product, feedback_type, frequency, dataset_ids_json,
			source_comment_ids_json, sample_quotes_json, coverage_note, status, assignment_note, tags_json, created_at, updated_at
		FROM product_feedback WHERE workspace_id = ? ORDER BY frequency DESC, updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProductFeedback
	for rows.Next() {
		var fb ProductFeedback
		var dsJSON, cidJSON, qJSON, tagsJSON string
		if err := rows.Scan(&fb.ID, &fb.WorkspaceID, &fb.Topic, &fb.Product, &fb.FeedbackType, &fb.Frequency,
			&dsJSON, &cidJSON, &qJSON, &fb.CoverageNote, &fb.Status, &fb.AssignmentNote, &tagsJSON, &fb.CreatedAt, &fb.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(dsJSON, &fb.DatasetIDs)
		unmarshalJSON(cidJSON, &fb.SourceCommentIDs)
		unmarshalJSON(qJSON, &fb.SampleQuotes)
		unmarshalJSON(tagsJSON, &fb.Tags)
		out = append(out, fb)
	}
	return out, rows.Err()
}

func (s *Store) DeleteProductFeedback(workspaceID, id string) error {
	_, err := s.db.Exec(`DELETE FROM product_feedback WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), id)
	return err
}

// --- Brand Profiles, Report Templates, Saved Reports ---

func (s *Store) SaveBrandProfile(bp BrandProfile) (*BrandProfile, error) {
	bp.WorkspaceID = effectiveWorkspaceID(bp.WorkspaceID)
	if strings.TrimSpace(bp.Name) == "" {
		bp.Name = "Default Brand Profile"
	}
	if strings.TrimSpace(bp.PrimaryColor) == "" {
		bp.PrimaryColor = "#111111"
	}
	if strings.TrimSpace(bp.SecondaryColor) == "" {
		bp.SecondaryColor = "#F5B700"
	}
	if strings.TrimSpace(bp.AccentColor) == "" {
		bp.AccentColor = "#E11D48"
	}
	if strings.TrimSpace(bp.FontFamily) == "" {
		bp.FontFamily = "Helvetica"
	}
	if strings.TrimSpace(bp.ID) == "" {
		bp.ID = newID("bp")
		bp.Revision = 1
	} else {
		var cur int
		if err := s.db.QueryRow(`SELECT revision FROM brand_profiles WHERE workspace_id = ? AND id = ?`, bp.WorkspaceID, bp.ID).Scan(&cur); err == nil {
			bp.Revision = cur + 1
		} else if bp.Revision <= 0 {
			bp.Revision = 1
		}
	}
	bp.UpdatedAt = nowUTC()

	_, err := s.db.Exec(`
		INSERT INTO brand_profiles (id, workspace_id, name, logo_path, logo_mime, primary_color, secondary_color, accent_color,
			report_title, report_footer, font_family, anonymize_by_default, revision, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			logo_path = excluded.logo_path,
			logo_mime = excluded.logo_mime,
			primary_color = excluded.primary_color,
			secondary_color = excluded.secondary_color,
			accent_color = excluded.accent_color,
			report_title = excluded.report_title,
			report_footer = excluded.report_footer,
			font_family = excluded.font_family,
			anonymize_by_default = excluded.anonymize_by_default,
			revision = excluded.revision,
			updated_at = excluded.updated_at
		WHERE brand_profiles.workspace_id = excluded.workspace_id`,
		bp.ID, bp.WorkspaceID, bp.Name, bp.LogoPath, bp.LogoMime, bp.PrimaryColor, bp.SecondaryColor, bp.AccentColor,
		bp.ReportTitle, bp.ReportFooter, bp.FontFamily, boolToInt(bp.AnonymizeByDefault), bp.Revision, bp.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &bp, nil
}

func (s *Store) ListBrandProfiles(workspaceID string) ([]BrandProfile, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, name, logo_path, logo_mime, primary_color, secondary_color, accent_color,
			report_title, report_footer, font_family, anonymize_by_default, revision, updated_at
		FROM brand_profiles WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BrandProfile
	for rows.Next() {
		var bp BrandProfile
		var anon int
		if err := rows.Scan(&bp.ID, &bp.WorkspaceID, &bp.Name, &bp.LogoPath, &bp.LogoMime, &bp.PrimaryColor,
			&bp.SecondaryColor, &bp.AccentColor, &bp.ReportTitle, &bp.ReportFooter, &bp.FontFamily, &anon, &bp.Revision, &bp.UpdatedAt); err != nil {
			return nil, err
		}
		bp.AnonymizeByDefault = anon != 0
		out = append(out, bp)
	}
	return out, rows.Err()
}

func (s *Store) SaveReportTemplate(rt ReportTemplate) (*ReportTemplate, error) {
	rt.WorkspaceID = effectiveWorkspaceID(rt.WorkspaceID)
	rt.Name = strings.TrimSpace(rt.Name)
	if rt.Name == "" {
		return nil, errors.New("template name is required")
	}
	if rt.ReportType == "" {
		rt.ReportType = "campaign_recap"
	}
	now := nowUTC()
	if strings.TrimSpace(rt.ID) == "" {
		rt.ID = newID("tpl")
		rt.Revision = 1
		rt.CreatedAt = now
	} else {
		var cur int
		if err := s.db.QueryRow(`SELECT revision FROM report_templates WHERE workspace_id = ? AND id = ?`, rt.WorkspaceID, rt.ID).Scan(&cur); err == nil {
			rt.Revision = cur + 1
		} else if rt.Revision <= 0 {
			rt.Revision = 1
		}
		if rt.CreatedAt == "" {
			rt.CreatedAt = now
		}
	}
	rt.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO report_templates (id, workspace_id, name, report_type, sections_json, filters_json, show_quotes, anonymize, revision, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			report_type = excluded.report_type,
			sections_json = excluded.sections_json,
			filters_json = excluded.filters_json,
			show_quotes = excluded.show_quotes,
			anonymize = excluded.anonymize,
			revision = excluded.revision,
			updated_at = excluded.updated_at
		WHERE report_templates.workspace_id = excluded.workspace_id`,
		rt.ID, rt.WorkspaceID, rt.Name, rt.ReportType, marshalJSON(rt.Sections, "[]"),
		marshalJSON(rt.Filters, "{}"), boolToInt(rt.ShowQuotes), boolToInt(rt.Anonymize),
		rt.Revision, rt.CreatedAt, rt.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &rt, nil
}

func (s *Store) ListReportTemplates(workspaceID string) ([]ReportTemplate, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, name, report_type, sections_json, filters_json, show_quotes, anonymize, revision, created_at, updated_at
		FROM report_templates WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReportTemplate
	for rows.Next() {
		var rt ReportTemplate
		var secJSON, filJSON string
		var showQ, anon int
		if err := rows.Scan(&rt.ID, &rt.WorkspaceID, &rt.Name, &rt.ReportType, &secJSON, &filJSON, &showQ, &anon, &rt.Revision, &rt.CreatedAt, &rt.UpdatedAt); err != nil {
			return nil, err
		}
		rt.ShowQuotes = showQ != 0
		rt.Anonymize = anon != 0
		unmarshalJSON(secJSON, &rt.Sections)
		unmarshalJSON(filJSON, &rt.Filters)
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Store) SaveReport(r SavedReport) (*SavedReport, error) {
	r.WorkspaceID = effectiveWorkspaceID(r.WorkspaceID)
	r.Title = strings.TrimSpace(r.Title)
	if r.Title == "" {
		return nil, errors.New("report title is required")
	}
	if r.MetricVersion == "" {
		r.MetricVersion = "v1"
	}
	now := nowUTC()
	if strings.TrimSpace(r.ID) == "" {
		r.ID = newID("rep")
		r.CreatedAt = now
	}
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	r.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO saved_reports (
			id, workspace_id, campaign_id, template_id, template_revision, brand_profile_id,
			report_type, title, dataset_ids_json, metric_version, payload_json, export_manifest_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			brand_profile_id = excluded.brand_profile_id,
			payload_json = excluded.payload_json,
			export_manifest_json = excluded.export_manifest_json,
			updated_at = excluded.updated_at
		WHERE saved_reports.workspace_id = excluded.workspace_id`,
		r.ID, r.WorkspaceID, r.CampaignID, r.TemplateID, r.TemplateRevision, r.BrandProfileID,
		r.ReportType, r.Title, marshalJSON(r.DatasetIDs, "[]"), r.MetricVersion,
		r.PayloadJSON, marshalJSON(r.ExportManifest, "{}"), r.CreatedAt, r.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) ListSavedReports(workspaceID string) ([]SavedReport, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, campaign_id, template_id, template_revision, brand_profile_id,
			report_type, title, dataset_ids_json, metric_version, payload_json, export_manifest_json, created_at, updated_at
		FROM saved_reports WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedReport
	for rows.Next() {
		var r SavedReport
		var dsJSON, manJSON string
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.CampaignID, &r.TemplateID, &r.TemplateRevision, &r.BrandProfileID,
			&r.ReportType, &r.Title, &dsJSON, &r.MetricVersion, &r.PayloadJSON, &manJSON, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(dsJSON, &r.DatasetIDs)
		unmarshalJSON(manJSON, &r.ExportManifest)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetSavedReport(workspaceID, reportID string) (*SavedReport, error) {
	ws := effectiveWorkspaceID(workspaceID)
	var r SavedReport
	var dsJSON, manJSON string
	err := s.db.QueryRow(`
		SELECT id, workspace_id, campaign_id, template_id, template_revision, brand_profile_id,
			report_type, title, dataset_ids_json, metric_version, payload_json, export_manifest_json, created_at, updated_at
		FROM saved_reports WHERE workspace_id = ? AND id = ?`, ws, reportID).Scan(
		&r.ID, &r.WorkspaceID, &r.CampaignID, &r.TemplateID, &r.TemplateRevision, &r.BrandProfileID,
		&r.ReportType, &r.Title, &dsJSON, &r.MetricVersion, &r.PayloadJSON, &manJSON, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("saved report %q not found", reportID)
	}
	if err != nil {
		return nil, err
	}
	unmarshalJSON(dsJSON, &r.DatasetIDs)
	unmarshalJSON(manJSON, &r.ExportManifest)
	return &r, nil
}

// --- Watches, Watch Runs, Alerts ---

func (s *Store) SaveWatchRule(w WatchRule) (*WatchRule, error) {
	w.WorkspaceID = effectiveWorkspaceID(w.WorkspaceID)
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" {
		return nil, errors.New("watch rule name is required")
	}
	if len(w.TargetShortcodes) == 0 {
		return nil, errors.New("at least one target shortcode is required")
	}
	if w.IntervalMinutes < 15 {
		w.IntervalMinutes = 60
	}
	if w.RequestLimit < 0 {
		w.RequestLimit = 100
	}
	if w.MinNewCount < 1 {
		w.MinNewCount = 1
	}
	if w.CooldownMinutes < 5 {
		w.CooldownMinutes = 60
	}
	if w.TargetType == "" {
		if len(w.TargetShortcodes) > 1 {
			w.TargetType = "campaign"
		} else {
			w.TargetType = "post"
		}
	}
	now := nowUTC()
	if strings.TrimSpace(w.ID) == "" {
		w.ID = newID("watch")
		w.CreatedAt = now
	}
	if w.CreatedAt == "" {
		w.CreatedAt = now
	}
	if w.Enabled && !w.Paused && w.NextDueAt == "" {
		w.NextDueAt = now
	}
	w.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO watch_rules (
			id, workspace_id, campaign_id, name, target_type, target_shortcodes_json,
			interval_minutes, request_limit, include_replies, keyword_pack_json, risk_pack_json,
			min_new_count, spike_pct_threshold, cooldown_minutes, bound_account, session_path,
			enabled, paused, use_ai, baseline_snapshot_id, last_run_at, last_success_at, next_due_at,
			consecutive_failures, last_status, last_error, leased_until, leased_by, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			name = excluded.name,
			target_type = excluded.target_type,
			target_shortcodes_json = excluded.target_shortcodes_json,
			interval_minutes = excluded.interval_minutes,
			request_limit = excluded.request_limit,
			include_replies = excluded.include_replies,
			keyword_pack_json = excluded.keyword_pack_json,
			risk_pack_json = excluded.risk_pack_json,
			min_new_count = excluded.min_new_count,
			spike_pct_threshold = excluded.spike_pct_threshold,
			cooldown_minutes = excluded.cooldown_minutes,
			bound_account = excluded.bound_account,
			session_path = excluded.session_path,
			enabled = excluded.enabled,
			paused = excluded.paused,
			use_ai = excluded.use_ai,
			baseline_snapshot_id = excluded.baseline_snapshot_id,
			last_run_at = excluded.last_run_at,
			last_success_at = excluded.last_success_at,
			next_due_at = excluded.next_due_at,
			consecutive_failures = excluded.consecutive_failures,
			last_status = excluded.last_status,
			last_error = excluded.last_error,
			leased_until = excluded.leased_until,
			leased_by = excluded.leased_by,
			updated_at = excluded.updated_at
		WHERE watch_rules.workspace_id = excluded.workspace_id`,
		w.ID, w.WorkspaceID, w.CampaignID, w.Name, w.TargetType, marshalJSON(w.TargetShortcodes, "[]"),
		w.IntervalMinutes, w.RequestLimit, boolToInt(w.IncludeReplies), marshalJSON(w.KeywordPack, "[]"),
		marshalJSON(w.RiskPack, "[]"), w.MinNewCount, w.SpikePctThreshold, w.CooldownMinutes,
		w.BoundAccount, w.SessionPath, boolToInt(w.Enabled), boolToInt(w.Paused), boolToInt(w.UseAI),
		w.BaselineSnapshotID, w.LastRunAt, w.LastSuccessAt, w.NextDueAt, w.ConsecutiveFailures,
		w.LastStatus, w.LastError, w.LeasedUntil, w.LeasedBy, w.CreatedAt, w.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func scanWatchRule(scanner interface{ Scan(dest ...any) error }) (WatchRule, error) {
	var w WatchRule
	var scJSON, kwJSON, riskJSON string
	var incRep, enabled, paused, useAI int
	err := scanner.Scan(
		&w.ID, &w.WorkspaceID, &w.CampaignID, &w.Name, &w.TargetType, &scJSON,
		&w.IntervalMinutes, &w.RequestLimit, &incRep, &kwJSON, &riskJSON,
		&w.MinNewCount, &w.SpikePctThreshold, &w.CooldownMinutes, &w.BoundAccount, &w.SessionPath,
		&enabled, &paused, &useAI, &w.BaselineSnapshotID, &w.LastRunAt, &w.LastSuccessAt, &w.NextDueAt,
		&w.ConsecutiveFailures, &w.LastStatus, &w.LastError, &w.LeasedUntil, &w.LeasedBy, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return w, err
	}
	w.IncludeReplies = incRep != 0
	w.Enabled = enabled != 0
	w.Paused = paused != 0
	w.UseAI = useAI != 0
	unmarshalJSON(scJSON, &w.TargetShortcodes)
	unmarshalJSON(kwJSON, &w.KeywordPack)
	unmarshalJSON(riskJSON, &w.RiskPack)
	return w, nil
}

const watchRuleCols = `id, workspace_id, campaign_id, name, target_type, target_shortcodes_json,
	interval_minutes, request_limit, include_replies, keyword_pack_json, risk_pack_json,
	min_new_count, spike_pct_threshold, cooldown_minutes, bound_account, session_path,
	enabled, paused, use_ai, baseline_snapshot_id, last_run_at, last_success_at, next_due_at,
	consecutive_failures, last_status, last_error, leased_until, leased_by, created_at, updated_at`

func (s *Store) ListWatchRules(workspaceID string) ([]WatchRule, error) {
	q := `SELECT ` + watchRuleCols + ` FROM watch_rules`
	var args []any
	if strings.TrimSpace(workspaceID) != "" {
		q += ` WHERE workspace_id = ?`
		args = append(args, workspaceID)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchRule
	for rows.Next() {
		w, err := scanWatchRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) GetWatchRule(workspaceID, watchID string) (*WatchRule, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+watchRuleCols+` FROM watch_rules WHERE workspace_id = ? AND id = ?`, ws, watchID)
	w, err := scanWatchRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("watch rule %q not found", watchID)
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (s *Store) DeleteWatchRule(workspaceID, watchID string) error {
	_, err := s.db.Exec(`DELETE FROM watch_rules WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), watchID)
	return err
}

// ClaimDueWatches transactionally leases enabled, unpaused watch rules whose next_due_at <= nowRFC3339
// and whose existing lease (if any) has expired.
func (s *Store) ClaimDueWatches(nowRFC3339, workerID, leaseUntilRFC3339 string, limit int) ([]WatchRule, error) {
	if limit <= 0 {
		limit = 10
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`
		SELECT `+watchRuleCols+` FROM watch_rules
		WHERE enabled = 1 AND paused = 0
		  AND (next_due_at = '' OR next_due_at <= ?)
		  AND (leased_until = '' OR leased_until <= ?)
		ORDER BY next_due_at ASC LIMIT ?`, nowRFC3339, nowRFC3339, limit)
	if err != nil {
		return nil, err
	}
	var claimed []WatchRule
	for rows.Next() {
		w, err := scanWatchRule(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		claimed = append(claimed, w)
	}
	rows.Close()

	for i := range claimed {
		claimed[i].LeasedBy = workerID
		claimed[i].LeasedUntil = leaseUntilRFC3339
		claimed[i].UpdatedAt = nowRFC3339
		if _, err := tx.Exec(`UPDATE watch_rules SET leased_by = ?, leased_until = ?, updated_at = ? WHERE id = ?`,
			workerID, leaseUntilRFC3339, nowRFC3339, claimed[i].ID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *Store) SaveWatchRun(run WatchRun) (*WatchRun, error) {
	run.WorkspaceID = effectiveWorkspaceID(run.WorkspaceID)
	if strings.TrimSpace(run.ID) == "" {
		run.ID = newID("wrun")
	}
	if run.StartedAt == "" {
		run.StartedAt = nowUTC()
	}
	_, err := s.db.Exec(`
		INSERT INTO watch_runs (
			id, workspace_id, watch_id, trigger_source, started_at, finished_at, status,
			snapshot_id, baseline_id, new_comment_count, keyword_matches, risk_matches, coverage_note, error_message
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			finished_at = excluded.finished_at,
			status = excluded.status,
			snapshot_id = excluded.snapshot_id,
			baseline_id = excluded.baseline_id,
			new_comment_count = excluded.new_comment_count,
			keyword_matches = excluded.keyword_matches,
			risk_matches = excluded.risk_matches,
			coverage_note = excluded.coverage_note,
			error_message = excluded.error_message`,
		run.ID, run.WorkspaceID, run.WatchID, run.Trigger, run.StartedAt, run.FinishedAt, run.Status,
		run.SnapshotID, run.BaselineID, run.NewCommentCount, run.KeywordMatches, run.RiskMatches, run.CoverageNote, run.ErrorMessage,
	)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *Store) ListWatchRuns(workspaceID, watchID string, limit int) ([]WatchRun, error) {
	ws := effectiveWorkspaceID(workspaceID)
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT id, workspace_id, watch_id, trigger_source, started_at, finished_at, status,
			snapshot_id, baseline_id, new_comment_count, keyword_matches, risk_matches, coverage_note, error_message
		FROM watch_runs WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(watchID) != "" {
		q += ` AND watch_id = ?`
		args = append(args, watchID)
	}
	q += ` ORDER BY started_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchRun
	for rows.Next() {
		var r WatchRun
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.WatchID, &r.Trigger, &r.StartedAt, &r.FinishedAt, &r.Status,
			&r.SnapshotID, &r.BaselineID, &r.NewCommentCount, &r.KeywordMatches, &r.RiskMatches, &r.CoverageNote, &r.ErrorMessage); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateAlertIfNew inserts an alert deduplicated by (workspace_id, event_key).
// Returns (alert, true, nil) if newly created, or (nil, false, nil) if suppressed as duplicate.
func (s *Store) CreateAlertIfNew(a AlertRecord) (*AlertRecord, bool, error) {
	a.WorkspaceID = effectiveWorkspaceID(a.WorkspaceID)
	if strings.TrimSpace(a.ID) == "" {
		a.ID = newID("alrt")
	}
	if a.RuleVersion == "" {
		a.RuleVersion = "v1"
	}
	if a.Severity == "" {
		a.Severity = "warning"
	}
	if a.CreatedAt == "" {
		a.CreatedAt = nowUTC()
	}
	res, err := s.db.Exec(`
		INSERT OR IGNORE INTO alerts (
			id, workspace_id, watch_id, run_id, event_key, rule_type, rule_version, severity,
			title, summary, baseline_count, observed_count, coverage_note, evidence_comment_ids_json, is_read, is_ack, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.WorkspaceID, a.WatchID, a.RunID, a.EventKey, a.RuleType, a.RuleVersion, a.Severity,
		a.Title, a.Summary, a.BaselineCount, a.ObservedCount, a.CoverageNote,
		marshalJSON(a.EvidenceCommentIDs, "[]"), boolToInt(a.Read), boolToInt(a.Acknowledged), a.CreatedAt,
	)
	if err != nil {
		return nil, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, false, nil
	}
	return &a, true, nil
}

func (s *Store) ListAlerts(workspaceID string, unreadOnly bool) ([]AlertRecord, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, watch_id, run_id, event_key, rule_type, rule_version, severity,
			title, summary, baseline_count, observed_count, coverage_note, evidence_comment_ids_json, is_read, is_ack, created_at
		FROM alerts WHERE workspace_id = ?`
	if unreadOnly {
		q += ` AND is_read = 0`
	}
	q += ` ORDER BY created_at DESC LIMIT 200`
	rows, err := s.db.Query(q, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertRecord
	for rows.Next() {
		var a AlertRecord
		var evJSON string
		var isR, isA int
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.WatchID, &a.RunID, &a.EventKey, &a.RuleType, &a.RuleVersion, &a.Severity,
			&a.Title, &a.Summary, &a.BaselineCount, &a.ObservedCount, &a.CoverageNote, &evJSON, &isR, &isA, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Read = isR != 0
		a.Acknowledged = isA != 0
		unmarshalJSON(evJSON, &a.EvidenceCommentIDs)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAlertState(workspaceID, alertID string, read, ack bool) error {
	_, err := s.db.Exec(`UPDATE alerts SET is_read = ?, is_ack = ? WHERE workspace_id = ? AND id = ?`,
		boolToInt(read), boolToInt(ack), effectiveWorkspaceID(workspaceID), alertID)
	return err
}

// --- Saved Comparison Configs ---

type ComparisonConfig struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	Name        string         `json:"name"`
	Config      map[string]any `json:"config"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

func (s *Store) SaveComparisonConfig(cc ComparisonConfig) (*ComparisonConfig, error) {
	cc.WorkspaceID = effectiveWorkspaceID(cc.WorkspaceID)
	cc.Name = strings.TrimSpace(cc.Name)
	if cc.Name == "" {
		return nil, errors.New("comparison config name is required")
	}
	now := nowUTC()
	if cc.ID == "" {
		cc.ID = newID("cmp")
		cc.CreatedAt = now
	}
	if cc.CreatedAt == "" {
		cc.CreatedAt = now
	}
	cc.UpdatedAt = now
	_, err := s.db.Exec(`
		INSERT INTO comparison_configs (id, workspace_id, name, config_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, config_json = excluded.config_json, updated_at = excluded.updated_at
		WHERE comparison_configs.workspace_id = excluded.workspace_id`,
		cc.ID, cc.WorkspaceID, cc.Name, marshalJSON(cc.Config, "{}"), cc.CreatedAt, cc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &cc, nil
}

func (s *Store) ListComparisonConfigs(workspaceID string) ([]ComparisonConfig, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`SELECT id, workspace_id, name, config_json, created_at, updated_at FROM comparison_configs WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ComparisonConfig
	for rows.Next() {
		var cc ComparisonConfig
		var cfgJSON string
		if err := rows.Scan(&cc.ID, &cc.WorkspaceID, &cc.Name, &cfgJSON, &cc.CreatedAt, &cc.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(cfgJSON, &cc.Config)
		out = append(out, cc)
	}
	return out, rows.Err()
}

// ExportWorkspaceBackup serializes all non-secret workspace data into a portable JSON backup bundle.
func (s *Store) ExportWorkspaceBackup(workspaceID string) ([]byte, error) {
	ws, err := s.GetWorkspace(workspaceID)
	if err != nil {
		return nil, err
	}
	campaigns, _ := s.ListCampaigns(ws.ID, true)
	creators, _ := s.ListCreators(ws.ID)
	posts, _ := s.ListPosts(ws.ID)
	snapshots, _ := s.ListSnapshots(ws.ID, "")
	datasets, _ := s.ListDatasets(ws.ID)
	metrics, _ := s.ListBusinessMetrics(ws.ID, "")
	policy, _ := s.GetAIPolicy(ws.ID)
	voices, _ := s.ListBrandVoices(ws.ID)
	artifacts, _ := s.ListContentArtifacts(ws.ID, "")
	library, _ := s.ListLibraryItems(ws.ID, "")
	leads, _ := s.ListLeads(ws.ID, "")
	feedback, _ := s.ListProductFeedback(ws.ID)
	profiles, _ := s.ListBrandProfiles(ws.ID)
	templates, _ := s.ListReportTemplates(ws.ID)
	reports, _ := s.ListSavedReports(ws.ID)
	watches, _ := s.ListWatchRules(ws.ID)

	bundle := map[string]any{
		"schema_version":    currentSchemaVersion,
		"exported_at":       nowUTC(),
		"workspace":         ws,
		"campaigns":         campaigns,
		"creators":          creators,
		"posts":             posts,
		"snapshots":         snapshots,
		"datasets":          datasets,
		"business_metrics":  metrics,
		"ai_policy":         policy,
		"brand_voices":      voices,
		"content_artifacts": artifacts,
		"library_items":     library,
		"leads":             leads,
		"product_feedback":  feedback,
		"brand_profiles":    profiles,
		"report_templates":  templates,
		"saved_reports":     reports,
		"watch_rules":       watches,
	}
	return json.MarshalIndent(bundle, "", "  ")
}
