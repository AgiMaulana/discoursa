package store

import (
	"github.com/AgiMaulana/discoursa/internal/models"
)

const (
	DefaultWorkspaceID   = "default"
	DefaultWorkspaceName = "Default Workspace"

	ProfileModeBrand   = "brand"
	ProfileModeCreator = "creator"
)

// NormalizeProfileMode normalizes a workspace profile mode to "brand" or "creator".
func NormalizeProfileMode(mode string) string {
	switch mode {
	case ProfileModeCreator, "content_creator":
		return ProfileModeCreator
	default:
		return ProfileModeBrand
	}
}

// Workspace represents a durable client, brand, or creator container isolating all records.
type Workspace struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	BrandHandle     string `json:"brand_handle,omitempty"`
	ProfileMode     string `json:"profile_mode,omitempty"` // "brand" (default) or "creator"
	DefaultLanguage string `json:"default_language,omitempty"`
	Timezone        string `json:"timezone,omitempty"`
	Archived        bool   `json:"archived"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

// Campaign groups related posts, snapshots, datasets, and business metrics within a workspace.
type Campaign struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspace_id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	CampaignType string `json:"campaign_type,omitempty"` // "campaign", "kol", "competitor", "listening", "general"
	StartDate    string `json:"start_date,omitempty"`
	EndDate      string `json:"end_date,omitempty"`
	OwnerNotes   string `json:"owner_notes,omitempty"`
	Archived     bool   `json:"archived"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// Creator represents an own-brand, KOL/creator, or competitor account within a workspace.
type Creator struct {
	ID              string   `json:"id"`
	WorkspaceID     string   `json:"workspace_id"`
	InstagramUserID string   `json:"instagram_user_id,omitempty"`
	Handle          string   `json:"handle"`
	DisplayLabel    string   `json:"display_label"`
	Role            string   `json:"role"` // "own_brand", "creator", "competitor"
	FollowerCount   *int     `json:"follower_count,omitempty"`
	FollowingCount  *int     `json:"following_count,omitempty"`
	MediaCount      *int     `json:"media_count,omitempty"`
	MetricsAsOf     string   `json:"metrics_as_of,omitempty"`
	Provenance      string   `json:"provenance,omitempty"` // "observed", "manual", "imported"
	Notes           string   `json:"notes,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

// Post stores normalized post/Reel identity and optional public metadata within a workspace.
type Post struct {
	ID               string            `json:"id"`
	WorkspaceID      string            `json:"workspace_id"`
	Shortcode        string            `json:"shortcode"`
	MediaID          string            `json:"media_id,omitempty"`
	OriginalURL      string            `json:"original_url,omitempty"`
	CanonicalURL     string            `json:"canonical_url"`
	Format           string            `json:"format,omitempty"` // "post", "reel", "tv", "carousel", "unknown"
	AuthorUserID     string            `json:"author_user_id,omitempty"`
	AuthorHandle     string            `json:"author_handle,omitempty"`
	AuthorFullName   string            `json:"author_full_name,omitempty"`
	Caption          string            `json:"caption,omitempty"`
	Hashtags         []string          `json:"hashtags,omitempty"`
	PublishedAt      string            `json:"published_at,omitempty"`
	PublicLikeCount  *int              `json:"public_like_count,omitempty"`
	PublicViewCount  *int              `json:"public_view_count,omitempty"`
	PublicPlayCount  *int              `json:"public_play_count,omitempty"`
	ReportedComments *int              `json:"reported_comments,omitempty"`
	MetadataAsOf     string            `json:"metadata_as_of,omitempty"`
	FieldProvenance  map[string]string `json:"field_provenance,omitempty"`
	CreatedAt        string            `json:"created_at"`
	UpdatedAt        string            `json:"updated_at"`
}

// CampaignPost associates a post with a campaign, creator/group, and tags.
type CampaignPost struct {
	ID              string   `json:"id"`
	WorkspaceID     string   `json:"workspace_id"`
	CampaignID      string   `json:"campaign_id"`
	PostID          string   `json:"post_id"`
	Shortcode       string   `json:"shortcode"`
	CreatorID       string   `json:"creator_id,omitempty"`
	CreatorLabel    string   `json:"creator_label,omitempty"`
	Role            string   `json:"role,omitempty"` // "own_brand", "creator", "competitor"
	GroupName       string   `json:"group_name,omitempty"`
	CreativeAngle   string   `json:"creative_angle,omitempty"`
	ProductTag      string   `json:"product_tag,omitempty"`
	TopicTag        string   `json:"topic_tag,omitempty"`
	CollaborationID string   `json:"collaboration_id,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

// Snapshot records a single collection or import run of a post or multi-post batch.
type Snapshot struct {
	ID                string            `json:"id"`
	WorkspaceID       string            `json:"workspace_id"`
	CampaignID        string            `json:"campaign_id,omitempty"`
	PostID            string            `json:"post_id,omitempty"`
	Shortcode         string            `json:"shortcode"`
	Kind              string            `json:"kind"` // "post", "campaign", "import"
	Label             string            `json:"label"`
	SourceType        string            `json:"source_type"` // "api", "browser", "batch", "import", "legacy_migration", "monitor"
	SourceFingerprint string            `json:"source_fingerprint,omitempty"`
	SourceFile        string            `json:"source_file,omitempty"`
	CollectedAt       string            `json:"collected_at"`
	RequestLimit      int               `json:"request_limit"`
	IncludeReplies    bool              `json:"include_replies"`
	CollectedCount    int               `json:"collected_count"`
	ReplyCount        int               `json:"reply_count"`
	UniqueUsers       int               `json:"unique_users"`
	ReportedTotal     *int              `json:"reported_total,omitempty"`
	Status            string            `json:"status"` // "ok", "partial", "error"
	StopReason        string            `json:"stop_reason,omitempty"`
	Warnings          []string          `json:"warnings,omitempty"`
	PublicCounters    map[string]any    `json:"public_counters,omitempty"`
	ExportFiles       []string          `json:"export_files,omitempty"`
	ElapsedSeconds    float64           `json:"elapsed_seconds"`
	Pinned            bool              `json:"pinned"`
	LegacyHistoryID   string            `json:"legacy_history_id,omitempty"`
	FieldProvenance   map[string]string `json:"field_provenance,omitempty"`
}

// CommentRecord is a persisted comment scoped to a snapshot and workspace.
type CommentRecord struct {
	models.Comment
	WorkspaceID        string `json:"workspace_id"`
	SnapshotID         string `json:"snapshot_id"`
	PostID             string `json:"post_id,omitempty"`
	IdentityKey        string `json:"identity_key,omitempty"`
	IdentityConfidence string `json:"identity_confidence,omitempty"` // "id", "handle", "unresolved"
	SyntheticID        bool   `json:"synthetic_id,omitempty"`
}

// Dataset represents a saved, immutable selection of snapshot IDs for reproducible analysis and reporting.
type Dataset struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	CampaignID  string         `json:"campaign_id,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	SnapshotIDs []string       `json:"snapshot_ids"`
	Filters     map[string]any `json:"filters,omitempty"`
	Provenance  string         `json:"provenance,omitempty"`
	CreatedAt   string         `json:"created_at"`
}

// BusinessMetric stores manually entered or imported campaign/creator spend, fees, reach, sales, or conversions.
type BusinessMetric struct {
	ID                string  `json:"id"`
	WorkspaceID       string  `json:"workspace_id"`
	CampaignID        string  `json:"campaign_id,omitempty"`
	CreatorID         string  `json:"creator_id,omitempty"`
	CreatorLabel      string  `json:"creator_label,omitempty"`
	PostShortcode     string  `json:"post_shortcode,omitempty"`
	CollaborationID   string  `json:"collaboration_id,omitempty"`
	MetricName        string  `json:"metric_name"` // "collaboration_fee", "ad_spend", "campaign_spend", "reach", "impressions", "clicks", "conversions", "sales", "attributed_revenue"
	Value             float64 `json:"value"`
	Currency          string  `json:"currency,omitempty"` // ISO code e.g. "IDR", "USD"
	Unit              string  `json:"unit,omitempty"`
	PeriodStart       string  `json:"period_start,omitempty"`
	PeriodEnd         string  `json:"period_end,omitempty"`
	AttributionScope  string  `json:"attribution_scope,omitempty"` // "campaign", "creator", "post", "collaboration"
	SourceType        string  `json:"source_type"`                 // "manual", "import"
	SourceFile        string  `json:"source_file,omitempty"`
	SourceFingerprint string  `json:"source_fingerprint,omitempty"`
	CoverageNote      string  `json:"coverage_note,omitempty"`
	AuditNote         string  `json:"audit_note,omitempty"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

// WorkspaceAIPolicy defines per-workspace AI provider and privacy enforcement rules.
type WorkspaceAIPolicy struct {
	WorkspaceID         string   `json:"workspace_id"`
	InheritGlobal       bool     `json:"inherit_global"`
	Provider            string   `json:"provider,omitempty"`
	Model               string   `json:"model,omitempty"`
	BaseURL             string   `json:"base_url,omitempty"`
	ACPAgentID          string   `json:"acp_agent_id,omitempty"`
	ACPCommand          string   `json:"acp_command,omitempty"`
	LocalOnly           bool     `json:"local_only"`
	AnonymizeBeforeSend bool     `json:"anonymize_before_send"`
	MaxSubstantive      int      `json:"max_substantive"`
	AllowBackgroundAI   bool     `json:"allow_background_ai"`
	AllowedProviders    []string `json:"allowed_providers,omitempty"`
	ExternalConfirmedAt string   `json:"external_confirmed_at,omitempty"`
	UpdatedAt           string   `json:"updated_at"`
}

// StoredAnnotation persists AI or human-reviewed comment annotations scoped to a dataset.
type StoredAnnotation struct {
	WorkspaceID      string   `json:"workspace_id"`
	DatasetID        string   `json:"dataset_id"`
	CommentID        string   `json:"comment_id"`
	Polarity         string   `json:"polarity"`
	Emotion          string   `json:"emotion"`
	SecondaryEmotion string   `json:"secondary_emotion,omitempty"`
	Aspects          []string `json:"aspects,omitempty"`
	Driver           string   `json:"driver,omitempty"`
	IsQuestion       bool     `json:"is_question"`
	IsRiskFlag       bool     `json:"is_risk_flag"`
	Confidence       float64  `json:"confidence"`
	DetectedLanguage string   `json:"detected_language,omitempty"`
	TranslatedText   string   `json:"translated_text,omitempty"`
	TranslationLang  string   `json:"translation_lang,omitempty"`
	SlangNotes       string   `json:"slang_notes,omitempty"`
	IsSarcasm        bool     `json:"is_sarcasm"`
	HumanReviewed    bool     `json:"human_reviewed"`
	Provider         string   `json:"provider,omitempty"`
	Model            string   `json:"model,omitempty"`
	PromptVersion    string   `json:"prompt_version,omitempty"`
	UpdatedAt        string   `json:"updated_at"`
}

// BrandVoiceProfile defines workspace-scoped editorial voice rules for content generation.
type BrandVoiceProfile struct {
	ID                string   `json:"id"`
	WorkspaceID       string   `json:"workspace_id"`
	Name              string   `json:"name"`
	TargetAudience    string   `json:"target_audience,omitempty"`
	Tone              string   `json:"tone,omitempty"`
	Guidelines        string   `json:"guidelines,omitempty"`
	ProhibitedPhrases []string `json:"prohibited_phrases,omitempty"`
	Language          string   `json:"language,omitempty"`
	Version           int      `json:"version"`
	UpdatedAt         string   `json:"updated_at"`
}

// ContentArtifact stores generated or edited hooks, Reel scripts, carousels, captions, CTAs, or opportunities.
type ContentArtifact struct {
	ID               string         `json:"id"`
	WorkspaceID      string         `json:"workspace_id"`
	DatasetID        string         `json:"dataset_id,omitempty"`
	CampaignID       string         `json:"campaign_id,omitempty"`
	ArtifactType     string         `json:"artifact_type"` // "opportunity", "hook", "reel_script", "carousel", "caption", "cta", "faq_draft"
	Title            string         `json:"title"`
	Body             string         `json:"body"`
	StructuredData   map[string]any `json:"structured_data,omitempty"`
	SourceCommentIDs []string       `json:"source_comment_ids,omitempty"`
	CoverageNote     string         `json:"coverage_note,omitempty"`
	VoiceProfileID   string         `json:"voice_profile_id,omitempty"`
	Version          int            `json:"version"`
	Status           string         `json:"status"` // "draft", "reviewed", "approved", "archived"
	Provider         string         `json:"provider,omitempty"`
	Model            string         `json:"model,omitempty"`
	CreatedAt        string         `json:"created_at"`
	UpdatedAt        string         `json:"updated_at"`
}

// LibraryItem stores reusable FAQ entries and testimonials with approval & reuse consent tracking.
type LibraryItem struct {
	ID              string   `json:"id"`
	WorkspaceID     string   `json:"workspace_id"`
	Kind            string   `json:"kind"` // "faq", "testimonial"
	Title           string   `json:"title"`
	QuestionOrQuote string   `json:"question_or_quote"`
	SuggestedCopy   string   `json:"suggested_copy,omitempty"`
	SourceCommentID string   `json:"source_comment_id,omitempty"`
	SourceUsername  string   `json:"source_username,omitempty"`
	SourceShortcode string   `json:"source_shortcode,omitempty"`
	CampaignTag     string   `json:"campaign_tag,omitempty"`
	ProductTag      string   `json:"product_tag,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	ApprovalStatus  string   `json:"approval_status"`  // "pending", "approved", "rejected"
	ReusePermission string   `json:"reuse_permission"` // "unknown", "requested", "granted_public", "granted_anonymous", "denied"
	ConsentDate     string   `json:"consent_date,omitempty"`
	ConsentNote     string   `json:"consent_note,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

// LeadRecord tracks a community lead from comment discovery through follow-up.
type LeadRecord struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	CampaignID    string   `json:"campaign_id,omitempty"`
	CommentID     string   `json:"comment_id"`
	PostShortcode string   `json:"post_shortcode,omitempty"`
	PostURL       string   `json:"post_url,omitempty"`
	Username      string   `json:"username,omitempty"`
	CommentText   string   `json:"comment_text,omitempty"`
	Status        string   `json:"status"` // "new", "review", "follow_up", "closed"
	OwnerNote     string   `json:"owner_note,omitempty"`
	DueDate       string   `json:"due_date,omitempty"`
	Unanswered    bool     `json:"unanswered"`
	History       []string `json:"history,omitempty"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

// ProductFeedback tracks recurring product bugs, feature requests, or praise across datasets.
type ProductFeedback struct {
	ID               string   `json:"id"`
	WorkspaceID      string   `json:"workspace_id"`
	Topic            string   `json:"topic"`
	Product          string   `json:"product,omitempty"`
	FeedbackType     string   `json:"feedback_type"` // "request", "complaint", "praise", "question", "bug"
	Frequency        int      `json:"frequency"`
	DatasetIDs       []string `json:"dataset_ids,omitempty"`
	SourceCommentIDs []string `json:"source_comment_ids,omitempty"`
	SampleQuotes     []string `json:"sample_quotes,omitempty"`
	CoverageNote     string   `json:"coverage_note,omitempty"`
	Status           string   `json:"status"` // "open", "reviewing", "planned", "resolved"
	AssignmentNote   string   `json:"assignment_note,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

// TriageRecord is a workspace-scoped triage tag/note (preserving legacy scope compatibility).
type TriageRecord struct {
	WorkspaceID string `json:"workspace_id"`
	Scope       string `json:"scope"`
	CommentID   string `json:"comment_id"`
	Tag         string `json:"tag"`
	Note        string `json:"note,omitempty"`
	UpdatedAt   string `json:"updated_at"`
}

// BrandProfile defines client visual branding for PDF/PPTX/XLSX reports.
type BrandProfile struct {
	ID                 string `json:"id"`
	WorkspaceID        string `json:"workspace_id"`
	Name               string `json:"name"`
	LogoPath           string `json:"logo_path,omitempty"`
	LogoMime           string `json:"logo_mime,omitempty"`
	PrimaryColor       string `json:"primary_color"`
	SecondaryColor     string `json:"secondary_color"`
	AccentColor        string `json:"accent_color"`
	ReportTitle        string `json:"report_title,omitempty"`
	ReportFooter       string `json:"report_footer,omitempty"`
	FontFamily         string `json:"font_family,omitempty"`
	AnonymizeByDefault bool   `json:"anonymize_by_default"`
	Revision           int    `json:"revision"`
	UpdatedAt          string `json:"updated_at"`
}

// ReportTemplate saves reusable report section and filter definitions.
type ReportTemplate struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	Name        string         `json:"name"`
	ReportType  string         `json:"report_type"` // "campaign_recap", "creator_performance", "competitor_analysis", "audience_insights", "content_opportunities", "monitoring_recap"
	Sections    []string       `json:"sections"`
	Filters     map[string]any `json:"filters,omitempty"`
	ShowQuotes  bool           `json:"show_quotes"`
	Anonymize   bool           `json:"anonymize"`
	Revision    int            `json:"revision"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

// SavedReport stores a frozen report instance and its export manifest.
type SavedReport struct {
	ID               string         `json:"id"`
	WorkspaceID      string         `json:"workspace_id"`
	CampaignID       string         `json:"campaign_id,omitempty"`
	TemplateID       string         `json:"template_id,omitempty"`
	TemplateRevision int            `json:"template_revision,omitempty"`
	BrandProfileID   string         `json:"brand_profile_id,omitempty"`
	ReportType       string         `json:"report_type"`
	Title            string         `json:"title"`
	DatasetIDs       []string       `json:"dataset_ids"`
	MetricVersion    string         `json:"metric_version"`
	PayloadJSON      string         `json:"payload_json"`
	ExportManifest   map[string]any `json:"export_manifest,omitempty"`
	CreatedAt        string         `json:"created_at"`
	UpdatedAt        string         `json:"updated_at"`
}

// WatchRule configures scheduled social listening for a post or campaign group.
type WatchRule struct {
	ID                  string   `json:"id"`
	WorkspaceID         string   `json:"workspace_id"`
	CampaignID          string   `json:"campaign_id,omitempty"`
	Name                string   `json:"name"`
	TargetType          string   `json:"target_type"` // "post", "campaign"
	TargetShortcodes    []string `json:"target_shortcodes"`
	IntervalMinutes     int      `json:"interval_minutes"`
	RequestLimit        int      `json:"request_limit"`
	IncludeReplies      bool     `json:"include_replies"`
	KeywordPack         []string `json:"keyword_pack,omitempty"`
	RiskPack            []string `json:"risk_pack,omitempty"`
	MinNewCount         int      `json:"min_new_count"`
	SpikePctThreshold   float64  `json:"spike_pct_threshold"`
	CooldownMinutes     int      `json:"cooldown_minutes"`
	BoundAccount        string   `json:"bound_account,omitempty"`
	SessionPath         string   `json:"session_path,omitempty"`
	Enabled             bool     `json:"enabled"`
	Paused              bool     `json:"paused"`
	UseAI               bool     `json:"use_ai"`
	BaselineSnapshotID  string   `json:"baseline_snapshot_id,omitempty"`
	LastRunAt           string   `json:"last_run_at,omitempty"`
	LastSuccessAt       string   `json:"last_success_at,omitempty"`
	NextDueAt           string   `json:"next_due_at,omitempty"`
	ConsecutiveFailures int      `json:"consecutive_failures"`
	LastStatus          string   `json:"last_status,omitempty"`
	LastError           string   `json:"last_error,omitempty"`
	LeasedUntil         string   `json:"leased_until,omitempty"`
	LeasedBy            string   `json:"leased_by,omitempty"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
}

// WatchRun records an execution attempt of a scheduled or manual watch refresh.
type WatchRun struct {
	ID              string `json:"id"`
	WorkspaceID     string `json:"workspace_id"`
	WatchID         string `json:"watch_id"`
	Trigger         string `json:"trigger"` // "scheduled", "manual"
	StartedAt       string `json:"started_at"`
	FinishedAt      string `json:"finished_at,omitempty"`
	Status          string `json:"status"` // "running", "ok", "partial", "error", "auth_expired", "rate_limited"
	SnapshotID      string `json:"snapshot_id,omitempty"`
	BaselineID      string `json:"baseline_id,omitempty"`
	NewCommentCount int    `json:"new_comment_count"`
	KeywordMatches  int    `json:"keyword_matches"`
	RiskMatches     int    `json:"risk_matches"`
	CoverageNote    string `json:"coverage_note,omitempty"`
	ErrorMessage    string `json:"error_message,omitempty"`
}

// AlertRecord stores a deduplicated social listening alert with source evidence.
type AlertRecord struct {
	ID                 string   `json:"id"`
	WorkspaceID        string   `json:"workspace_id"`
	WatchID            string   `json:"watch_id"`
	RunID              string   `json:"run_id,omitempty"`
	EventKey           string   `json:"event_key"`
	RuleType           string   `json:"rule_type"` // "new_comments", "keyword_match", "risk_spike", "sentiment_shift"
	RuleVersion        string   `json:"rule_version"`
	Severity           string   `json:"severity"` // "info", "warning", "high"
	Title              string   `json:"title"`
	Summary            string   `json:"summary"`
	BaselineCount      int      `json:"baseline_count"`
	ObservedCount      int      `json:"observed_count"`
	CoverageNote       string   `json:"coverage_note,omitempty"`
	EvidenceCommentIDs []string `json:"evidence_comment_ids,omitempty"`
	Read               bool     `json:"read"`
	Acknowledged       bool     `json:"acknowledged"`
	CreatedAt          string   `json:"created_at"`
}

// MigrationReport summarizes legacy file migration into SQLite.
type MigrationReport struct {
	ImportedSnapshots int      `json:"imported_snapshots"`
	SkippedSnapshots  int      `json:"skipped_snapshots"`
	ImportedTriage    int      `json:"imported_triage"`
	SkippedFiles      []string `json:"skipped_files,omitempty"`
	AlreadyMigrated   int      `json:"already_migrated"`
}
