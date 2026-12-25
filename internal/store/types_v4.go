package store

// InboxItem represents a unified community management conversation item.
type InboxItem struct {
	ID                 string   `json:"id"`
	WorkspaceID        string   `json:"workspace_id"`
	CampaignID         string   `json:"campaign_id,omitempty"`
	SnapshotID         string   `json:"snapshot_id,omitempty"`
	ImportBatchID      string   `json:"import_batch_id,omitempty"`
	CommentID          string   `json:"comment_id"`
	PostShortcode      string   `json:"post_shortcode,omitempty"`
	PostURL            string   `json:"post_url,omitempty"`
	Username           string   `json:"username"`
	CommentText        string   `json:"comment_text"`
	CommentCreatedAt   string   `json:"comment_created_at,omitempty"`
	LikeCount          int      `json:"like_count"`
	IsVerified         bool     `json:"is_verified"`
	Category           string   `json:"category"` // "complaint", "buying_intent", "question", "testimonial", "reputation_risk", "general"
	PriorityScore      int      `json:"priority_score"`
	Severity           string   `json:"severity"` // "critical", "high", "medium", "low"
	Status             string   `json:"status"`   // "open", "in_progress", "snoozed", "resolved", "dismissed"
	Assignee           string   `json:"assignee,omitempty"`
	InternalNotes      string   `json:"internal_notes,omitempty"`
	SLADueAt           string   `json:"sla_due_at,omitempty"`
	SnoozedUntil       string   `json:"snoozed_until,omitempty"`
	DraftReply         string   `json:"draft_reply,omitempty"`
	ReplyApproved      bool     `json:"reply_approved"`
	ApprovedBy         string   `json:"approved_by,omitempty"`
	ApprovedAt         string   `json:"approved_at,omitempty"`
	RespondedAt        string   `json:"responded_at,omitempty"`
	ResponseTimeSec    int      `json:"response_time_sec"`
	ResolvedAt         string   `json:"resolved_at,omitempty"`
	MarketplaceChannel string   `json:"marketplace_channel,omitempty"`
	IsSarcasm          bool     `json:"is_sarcasm"`
	SourcePlatform     string   `json:"source_platform,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

// InboxImportBatch records durable metadata for an inbox sync so the last import can be safely undone.
type InboxImportBatch struct {
	ID             string   `json:"id"`
	WorkspaceID    string   `json:"workspace_id"`
	SnapshotIDs    []string `json:"snapshot_ids,omitempty"`
	ScopeSummary   string   `json:"scope_summary,omitempty"`
	CreatedItemIDs []string `json:"created_item_ids,omitempty"`
	UpdatedItemIDs []string `json:"updated_item_ids,omitempty"`
	CreatedAt      string   `json:"created_at"`
	UndoneAt       string   `json:"undone_at,omitempty"`
}

// ReplyTemplate stores a reusable saved response template.
type ReplyTemplate struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspace_id"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	Language    string   `json:"language"`
	Body        string   `json:"body"`
	Shortcut    string   `json:"shortcut,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	UsageCount  int      `json:"usage_count"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// EditorialCalendarItem represents a scheduled piece of content in the editorial calendar.
type EditorialCalendarItem struct {
	ID               string   `json:"id"`
	WorkspaceID      string   `json:"workspace_id"`
	CampaignID       string   `json:"campaign_id,omitempty"`
	ArtifactID       string   `json:"artifact_id,omitempty"`
	Title            string   `json:"title"`
	Format           string   `json:"format"` // "reel", "carousel", "story", "feed", "tiktok", "shorts"
	Pillar           string   `json:"pillar,omitempty"`
	ScheduledDate    string   `json:"scheduled_date,omitempty"` // YYYY-MM-DD
	DeadlineAt       string   `json:"deadline_at,omitempty"`
	ApprovalStage    string   `json:"approval_stage"` // "idea", "drafting", "in_review", "approved", "scheduled", "published"
	Assignee         string   `json:"assignee,omitempty"`
	Notes            string   `json:"notes,omitempty"`
	SourceCommentIDs []string `json:"source_comment_ids,omitempty"`
	Position         int      `json:"position"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

// CampaignExperiment tracks A/B hypotheses, variants, outcomes, and lessons learned.
type CampaignExperiment struct {
	ID                 string   `json:"id"`
	WorkspaceID        string   `json:"workspace_id"`
	CampaignID         string   `json:"campaign_id,omitempty"`
	Title              string   `json:"title"`
	Hypothesis         string   `json:"hypothesis"`
	VariantALabel      string   `json:"variant_a_label"`
	VariantBLabel      string   `json:"variant_b_label"`
	VariantAShortcodes []string `json:"variant_a_shortcodes,omitempty"`
	VariantBShortcodes []string `json:"variant_b_shortcodes,omitempty"`
	PrimaryMetric      string   `json:"primary_metric"` // "intent_rate", "substantive_rate", "praise_rate", "avg_likes"
	Status             string   `json:"status"`         // "planned", "running", "completed", "archived"
	Winner             string   `json:"winner,omitempty"`
	OutcomeSummary     string   `json:"outcome_summary,omitempty"`
	LessonsLearned     string   `json:"lessons_learned,omitempty"`
	StartedAt          string   `json:"started_at,omitempty"`
	EndedAt            string   `json:"ended_at,omitempty"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

// UGCAsset tracks user-generated content opportunities, permissions, usage rights, and publishing status.
type UGCAsset struct {
	ID               string `json:"id"`
	WorkspaceID      string `json:"workspace_id"`
	CampaignID       string `json:"campaign_id,omitempty"`
	CommentID        string `json:"comment_id,omitempty"`
	PostShortcode    string `json:"post_shortcode,omitempty"`
	PostURL          string `json:"post_url,omitempty"`
	CreatorHandle    string `json:"creator_handle"`
	QuoteText        string `json:"quote_text"`
	AssetType        string `json:"asset_type"`        // "testimonial", "review", "video_mention", "photo_tag"
	PermissionStatus string `json:"permission_status"` // "identified", "requested", "granted", "declined"
	UsageRights      string `json:"usage_rights"`      // "organic_only", "paid_ads", "website", "all_channels", "unspecified"
	PublishingStatus string `json:"publishing_status"` // "backlog", "ready", "scheduled", "published", "archived"
	ConsentEvidence  string `json:"consent_evidence,omitempty"`
	ExpiresAt        string `json:"expires_at,omitempty"`
	Notes            string `json:"notes,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// KOLShortlistItem tracks shortlisted creators, disclosure compliance, target message, and renewal decisions.
type KOLShortlistItem struct {
	ID                      string  `json:"id"`
	WorkspaceID             string  `json:"workspace_id"`
	CampaignID              string  `json:"campaign_id,omitempty"`
	CreatorID               string  `json:"creator_id,omitempty"`
	CreatorHandle           string  `json:"creator_handle"`
	DisplayLabel            string  `json:"display_label"`
	Tier                    string  `json:"tier"` // "nano", "micro", "mid", "macro", "mega"
	EstimatedFee            float64 `json:"estimated_fee"`
	Currency                string  `json:"currency"`
	TargetMessage           string  `json:"target_message,omitempty"`
	DisclosureAdTag         bool    `json:"disclosure_ad_tag"`
	DisclosurePaidPartner   bool    `json:"disclosure_paid_partner"`
	DisclosureClaimsChecked bool    `json:"disclosure_claims_checked"`
	DisclosureBriefApproved bool    `json:"disclosure_brief_approved"`
	RenewalDecision         string  `json:"renewal_decision"` // "renew", "test_again", "do_not_renew", "undecided"
	Notes                   string  `json:"notes,omitempty"`
	CreatedAt               string  `json:"created_at"`
	UpdatedAt               string  `json:"updated_at"`
}

// BrandTerminology stores workspace-specific product nicknames, abbreviations, competitor aliases, and custom slang.
type BrandTerminology struct {
	ID               string `json:"id"`
	WorkspaceID      string `json:"workspace_id"`
	Term             string `json:"term"`
	CanonicalMeaning string `json:"canonical_meaning"`
	Kind             string `json:"kind"` // "product_nickname", "abbreviation", "competitor_alias", "slang"
	SentimentHint    string `json:"sentiment_hint"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// NewInboxImportBatchID returns a fresh durable id for an inbox sync batch.
func NewInboxImportBatchID() string {
	return newID("inbbatch")
}

// ClassificationAdjustment is a persisted human confirmation, correction, or exclusion of a heuristic label.
type ClassificationAdjustment struct {
	WorkspaceID string `json:"workspace_id"`
	SnapshotID  string `json:"snapshot_id"`
	CommentID   string `json:"comment_id"`
	Category    string `json:"category"` // buying_intent, question, risk, noise, supportive
	Action      string `json:"action"`   // confirm, correct, exclude
	Original    bool   `json:"original"`
	Corrected   bool   `json:"corrected"`
	Note        string `json:"note,omitempty"`
	UpdatedAt   string `json:"updated_at"`
}

// DailyBriefRecord stores a persisted Daily Marketing Brief snapshot.
type DailyBriefRecord struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	BriefDate   string `json:"brief_date"`
	Title       string `json:"title"`
	PayloadJSON string `json:"payload_json"`
	CreatedAt   string `json:"created_at"`
}
