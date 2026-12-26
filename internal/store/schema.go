package store

import (
	"database/sql"
	"fmt"
)

const currentSchemaVersion = 5

var schemaV1 = []string{
	`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	);`,

	`CREATE TABLE IF NOT EXISTS legacy_migrations (
		legacy_key TEXT PRIMARY KEY,
		entity_type TEXT NOT NULL,
		new_id TEXT NOT NULL,
		migrated_at TEXT NOT NULL
	);`,

	`CREATE TABLE IF NOT EXISTS workspaces (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		brand_handle TEXT NOT NULL DEFAULT '',
		default_language TEXT NOT NULL DEFAULT 'en',
		timezone TEXT NOT NULL DEFAULT 'UTC',
		archived INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);`,

	`CREATE TABLE IF NOT EXISTS campaigns (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		campaign_type TEXT NOT NULL DEFAULT 'campaign',
		start_date TEXT NOT NULL DEFAULT '',
		end_date TEXT NOT NULL DEFAULT '',
		owner_notes TEXT NOT NULL DEFAULT '',
		archived INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_campaigns_workspace ON campaigns(workspace_id, archived);`,

	`CREATE TABLE IF NOT EXISTS creators (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		instagram_user_id TEXT NOT NULL DEFAULT '',
		handle TEXT NOT NULL DEFAULT '',
		display_label TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'creator',
		follower_count INTEGER,
		following_count INTEGER,
		media_count INTEGER,
		metrics_as_of TEXT NOT NULL DEFAULT '',
		provenance TEXT NOT NULL DEFAULT 'manual',
		notes TEXT NOT NULL DEFAULT '',
		tags_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_creators_workspace ON creators(workspace_id, role);`,

	`CREATE TABLE IF NOT EXISTS posts (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		shortcode TEXT NOT NULL,
		media_id TEXT NOT NULL DEFAULT '',
		original_url TEXT NOT NULL DEFAULT '',
		canonical_url TEXT NOT NULL,
		format TEXT NOT NULL DEFAULT 'unknown',
		author_user_id TEXT NOT NULL DEFAULT '',
		author_handle TEXT NOT NULL DEFAULT '',
		author_full_name TEXT NOT NULL DEFAULT '',
		caption TEXT NOT NULL DEFAULT '',
		hashtags_json TEXT NOT NULL DEFAULT '[]',
		published_at TEXT NOT NULL DEFAULT '',
		public_like_count INTEGER,
		public_view_count INTEGER,
		public_play_count INTEGER,
		reported_comments INTEGER,
		metadata_as_of TEXT NOT NULL DEFAULT '',
		field_provenance_json TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, shortcode),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_posts_workspace_sc ON posts(workspace_id, shortcode);`,

	`CREATE TABLE IF NOT EXISTS campaign_posts (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL,
		post_id TEXT NOT NULL,
		shortcode TEXT NOT NULL,
		creator_id TEXT NOT NULL DEFAULT '',
		creator_label TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT 'creator',
		group_name TEXT NOT NULL DEFAULT '',
		creative_angle TEXT NOT NULL DEFAULT '',
		product_tag TEXT NOT NULL DEFAULT '',
		topic_tag TEXT NOT NULL DEFAULT '',
		collaboration_id TEXT NOT NULL DEFAULT '',
		tags_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, campaign_id, shortcode),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (campaign_id) REFERENCES campaigns(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_campaign_posts_camp ON campaign_posts(workspace_id, campaign_id);`,

	`CREATE TABLE IF NOT EXISTS snapshots (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		post_id TEXT NOT NULL DEFAULT '',
		shortcode TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'post',
		label TEXT NOT NULL,
		source_type TEXT NOT NULL DEFAULT 'api',
		source_fingerprint TEXT NOT NULL DEFAULT '',
		source_file TEXT NOT NULL DEFAULT '',
		collected_at TEXT NOT NULL,
		request_limit INTEGER NOT NULL DEFAULT 0,
		include_replies INTEGER NOT NULL DEFAULT 0,
		collected_count INTEGER NOT NULL DEFAULT 0,
		reply_count INTEGER NOT NULL DEFAULT 0,
		unique_users INTEGER NOT NULL DEFAULT 0,
		reported_total INTEGER,
		status TEXT NOT NULL DEFAULT 'ok',
		stop_reason TEXT NOT NULL DEFAULT '',
		warnings_json TEXT NOT NULL DEFAULT '[]',
		public_counters_json TEXT NOT NULL DEFAULT '{}',
		export_files_json TEXT NOT NULL DEFAULT '[]',
		elapsed_seconds REAL NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		legacy_history_id TEXT NOT NULL DEFAULT '',
		field_provenance_json TEXT NOT NULL DEFAULT '{}',
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_snapshots_ws_time ON snapshots(workspace_id, collected_at DESC);`,
	`CREATE INDEX IF NOT EXISTS idx_snapshots_ws_sc ON snapshots(workspace_id, shortcode, collected_at DESC);`,
	`CREATE INDEX IF NOT EXISTS idx_snapshots_ws_fp ON snapshots(workspace_id, source_fingerprint);`,

	`CREATE TABLE IF NOT EXISTS comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		workspace_id TEXT NOT NULL,
		snapshot_id TEXT NOT NULL,
		post_id TEXT NOT NULL DEFAULT '',
		comment_id TEXT NOT NULL,
		parent_id TEXT NOT NULL DEFAULT '',
		is_reply INTEGER NOT NULL DEFAULT 0,
		username TEXT NOT NULL DEFAULT '',
		full_name TEXT NOT NULL DEFAULT '',
		user_id TEXT NOT NULL DEFAULT '',
		is_verified INTEGER NOT NULL DEFAULT 0,
		text TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		created_at_timestamp INTEGER NOT NULL DEFAULT 0,
		like_count INTEGER NOT NULL DEFAULT 0,
		reply_count INTEGER NOT NULL DEFAULT 0,
		post_shortcode TEXT NOT NULL DEFAULT '',
		post_url TEXT NOT NULL DEFAULT '',
		identity_key TEXT NOT NULL DEFAULT '',
		identity_confidence TEXT NOT NULL DEFAULT 'unresolved',
		synthetic_id INTEGER NOT NULL DEFAULT 0,
		UNIQUE(snapshot_id, comment_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (snapshot_id) REFERENCES snapshots(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_comments_snapshot ON comments(snapshot_id);`,
	`CREATE INDEX IF NOT EXISTS idx_comments_ws_sc ON comments(workspace_id, post_shortcode);`,
	`CREATE INDEX IF NOT EXISTS idx_comments_ws_ident ON comments(workspace_id, identity_key);`,

	`CREATE TABLE IF NOT EXISTS datasets (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		snapshot_ids_json TEXT NOT NULL DEFAULT '[]',
		filters_json TEXT NOT NULL DEFAULT '{}',
		provenance TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_datasets_ws ON datasets(workspace_id, created_at DESC);`,

	`CREATE TABLE IF NOT EXISTS business_metrics (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		creator_id TEXT NOT NULL DEFAULT '',
		creator_label TEXT NOT NULL DEFAULT '',
		post_shortcode TEXT NOT NULL DEFAULT '',
		collaboration_id TEXT NOT NULL DEFAULT '',
		metric_name TEXT NOT NULL,
		value REAL NOT NULL,
		currency TEXT NOT NULL DEFAULT '',
		unit TEXT NOT NULL DEFAULT '',
		period_start TEXT NOT NULL DEFAULT '',
		period_end TEXT NOT NULL DEFAULT '',
		attribution_scope TEXT NOT NULL DEFAULT 'campaign',
		source_type TEXT NOT NULL DEFAULT 'manual',
		source_file TEXT NOT NULL DEFAULT '',
		source_fingerprint TEXT NOT NULL DEFAULT '',
		coverage_note TEXT NOT NULL DEFAULT '',
		audit_note TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_bmetrics_ws_camp ON business_metrics(workspace_id, campaign_id);`,

	`CREATE TABLE IF NOT EXISTS workspace_ai_policies (
		workspace_id TEXT PRIMARY KEY,
		inherit_global INTEGER NOT NULL DEFAULT 1,
		provider TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		base_url TEXT NOT NULL DEFAULT '',
		acp_agent_id TEXT NOT NULL DEFAULT '',
		acp_command TEXT NOT NULL DEFAULT '',
		local_only INTEGER NOT NULL DEFAULT 0,
		anonymize_before_send INTEGER NOT NULL DEFAULT 1,
		max_substantive INTEGER NOT NULL DEFAULT 300,
		allow_background_ai INTEGER NOT NULL DEFAULT 0,
		allowed_providers_json TEXT NOT NULL DEFAULT '[]',
		external_confirmed_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS annotations (
		workspace_id TEXT NOT NULL,
		dataset_id TEXT NOT NULL,
		comment_id TEXT NOT NULL,
		polarity TEXT NOT NULL DEFAULT 'neutral',
		emotion TEXT NOT NULL DEFAULT 'informational',
		secondary_emotion TEXT NOT NULL DEFAULT '',
		aspects_json TEXT NOT NULL DEFAULT '[]',
		driver TEXT NOT NULL DEFAULT '',
		is_question INTEGER NOT NULL DEFAULT 0,
		is_risk_flag INTEGER NOT NULL DEFAULT 0,
		confidence REAL NOT NULL DEFAULT 0.8,
		detected_language TEXT NOT NULL DEFAULT '',
		translated_text TEXT NOT NULL DEFAULT '',
		translation_lang TEXT NOT NULL DEFAULT '',
		slang_notes TEXT NOT NULL DEFAULT '',
		is_sarcasm INTEGER NOT NULL DEFAULT 0,
		human_reviewed INTEGER NOT NULL DEFAULT 0,
		provider TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		prompt_version TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL,
		PRIMARY KEY (workspace_id, dataset_id, comment_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS brand_voice_profiles (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		target_audience TEXT NOT NULL DEFAULT '',
		tone TEXT NOT NULL DEFAULT '',
		guidelines TEXT NOT NULL DEFAULT '',
		prohibited_phrases_json TEXT NOT NULL DEFAULT '[]',
		language TEXT NOT NULL DEFAULT 'en',
		version INTEGER NOT NULL DEFAULT 1,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS content_artifacts (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		dataset_id TEXT NOT NULL DEFAULT '',
		campaign_id TEXT NOT NULL DEFAULT '',
		artifact_type TEXT NOT NULL,
		title TEXT NOT NULL,
		body TEXT NOT NULL DEFAULT '',
		structured_json TEXT NOT NULL DEFAULT '{}',
		source_comment_ids_json TEXT NOT NULL DEFAULT '[]',
		coverage_note TEXT NOT NULL DEFAULT '',
		voice_profile_id TEXT NOT NULL DEFAULT '',
		version INTEGER NOT NULL DEFAULT 1,
		status TEXT NOT NULL DEFAULT 'draft',
		provider TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_artifacts_ws ON content_artifacts(workspace_id, artifact_type, updated_at DESC);`,

	`CREATE TABLE IF NOT EXISTS library_items (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		question_or_quote TEXT NOT NULL,
		suggested_copy TEXT NOT NULL DEFAULT '',
		source_comment_id TEXT NOT NULL DEFAULT '',
		source_username TEXT NOT NULL DEFAULT '',
		source_shortcode TEXT NOT NULL DEFAULT '',
		campaign_tag TEXT NOT NULL DEFAULT '',
		product_tag TEXT NOT NULL DEFAULT '',
		tags_json TEXT NOT NULL DEFAULT '[]',
		approval_status TEXT NOT NULL DEFAULT 'pending',
		reuse_permission TEXT NOT NULL DEFAULT 'unknown',
		consent_date TEXT NOT NULL DEFAULT '',
		consent_note TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_library_ws_kind ON library_items(workspace_id, kind);`,

	`CREATE TABLE IF NOT EXISTS leads (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		comment_id TEXT NOT NULL,
		post_shortcode TEXT NOT NULL DEFAULT '',
		post_url TEXT NOT NULL DEFAULT '',
		username TEXT NOT NULL DEFAULT '',
		comment_text TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'new',
		owner_note TEXT NOT NULL DEFAULT '',
		due_date TEXT NOT NULL DEFAULT '',
		unanswered INTEGER NOT NULL DEFAULT 0,
		history_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, comment_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS product_feedback (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		topic TEXT NOT NULL,
		product TEXT NOT NULL DEFAULT '',
		feedback_type TEXT NOT NULL DEFAULT 'request',
		frequency INTEGER NOT NULL DEFAULT 1,
		dataset_ids_json TEXT NOT NULL DEFAULT '[]',
		source_comment_ids_json TEXT NOT NULL DEFAULT '[]',
		sample_quotes_json TEXT NOT NULL DEFAULT '[]',
		coverage_note TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'open',
		assignment_note TEXT NOT NULL DEFAULT '',
		tags_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS triage (
		workspace_id TEXT NOT NULL,
		scope TEXT NOT NULL,
		comment_id TEXT NOT NULL,
		tag TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL,
		PRIMARY KEY (workspace_id, scope, comment_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS brand_profiles (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		logo_path TEXT NOT NULL DEFAULT '',
		logo_mime TEXT NOT NULL DEFAULT '',
		primary_color TEXT NOT NULL DEFAULT '#111111',
		secondary_color TEXT NOT NULL DEFAULT '#F5B700',
		accent_color TEXT NOT NULL DEFAULT '#E11D48',
		report_title TEXT NOT NULL DEFAULT '',
		report_footer TEXT NOT NULL DEFAULT '',
		font_family TEXT NOT NULL DEFAULT 'Helvetica',
		anonymize_by_default INTEGER NOT NULL DEFAULT 1,
		revision INTEGER NOT NULL DEFAULT 1,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS report_templates (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		report_type TEXT NOT NULL,
		sections_json TEXT NOT NULL DEFAULT '[]',
		filters_json TEXT NOT NULL DEFAULT '{}',
		show_quotes INTEGER NOT NULL DEFAULT 1,
		anonymize INTEGER NOT NULL DEFAULT 1,
		revision INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS saved_reports (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		template_id TEXT NOT NULL DEFAULT '',
		template_revision INTEGER NOT NULL DEFAULT 0,
		brand_profile_id TEXT NOT NULL DEFAULT '',
		report_type TEXT NOT NULL,
		title TEXT NOT NULL,
		dataset_ids_json TEXT NOT NULL DEFAULT '[]',
		metric_version TEXT NOT NULL DEFAULT 'v1',
		payload_json TEXT NOT NULL DEFAULT '{}',
		export_manifest_json TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,

	`CREATE TABLE IF NOT EXISTS watch_rules (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		target_type TEXT NOT NULL DEFAULT 'post',
		target_shortcodes_json TEXT NOT NULL DEFAULT '[]',
		interval_minutes INTEGER NOT NULL DEFAULT 60,
		request_limit INTEGER NOT NULL DEFAULT 100,
		include_replies INTEGER NOT NULL DEFAULT 0,
		keyword_pack_json TEXT NOT NULL DEFAULT '[]',
		risk_pack_json TEXT NOT NULL DEFAULT '[]',
		min_new_count INTEGER NOT NULL DEFAULT 1,
		spike_pct_threshold REAL NOT NULL DEFAULT 50,
		cooldown_minutes INTEGER NOT NULL DEFAULT 60,
		bound_account TEXT NOT NULL DEFAULT '',
		session_path TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 0,
		paused INTEGER NOT NULL DEFAULT 0,
		use_ai INTEGER NOT NULL DEFAULT 0,
		baseline_snapshot_id TEXT NOT NULL DEFAULT '',
		last_run_at TEXT NOT NULL DEFAULT '',
		last_success_at TEXT NOT NULL DEFAULT '',
		next_due_at TEXT NOT NULL DEFAULT '',
		consecutive_failures INTEGER NOT NULL DEFAULT 0,
		last_status TEXT NOT NULL DEFAULT '',
		last_error TEXT NOT NULL DEFAULT '',
		leased_until TEXT NOT NULL DEFAULT '',
		leased_by TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_watch_rules_due ON watch_rules(enabled, paused, next_due_at);`,

	`CREATE TABLE IF NOT EXISTS watch_runs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		watch_id TEXT NOT NULL,
		trigger_source TEXT NOT NULL DEFAULT 'scheduled',
		started_at TEXT NOT NULL,
		finished_at TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'running',
		snapshot_id TEXT NOT NULL DEFAULT '',
		baseline_id TEXT NOT NULL DEFAULT '',
		new_comment_count INTEGER NOT NULL DEFAULT 0,
		keyword_matches INTEGER NOT NULL DEFAULT 0,
		risk_matches INTEGER NOT NULL DEFAULT 0,
		coverage_note TEXT NOT NULL DEFAULT '',
		error_message TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (watch_id) REFERENCES watch_rules(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_watch_runs_watch ON watch_runs(watch_id, started_at DESC);`,

	`CREATE TABLE IF NOT EXISTS alerts (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		watch_id TEXT NOT NULL,
		run_id TEXT NOT NULL DEFAULT '',
		event_key TEXT NOT NULL,
		rule_type TEXT NOT NULL,
		rule_version TEXT NOT NULL DEFAULT 'v1',
		severity TEXT NOT NULL DEFAULT 'warning',
		title TEXT NOT NULL,
		summary TEXT NOT NULL DEFAULT '',
		baseline_count INTEGER NOT NULL DEFAULT 0,
		observed_count INTEGER NOT NULL DEFAULT 0,
		coverage_note TEXT NOT NULL DEFAULT '',
		evidence_comment_ids_json TEXT NOT NULL DEFAULT '[]',
		is_read INTEGER NOT NULL DEFAULT 0,
		is_ack INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		UNIQUE(workspace_id, event_key),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (watch_id) REFERENCES watch_rules(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_alerts_ws_time ON alerts(workspace_id, created_at DESC);`,

	`CREATE TABLE IF NOT EXISTS comparison_configs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		config_json TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
}

var schemaV2 = []string{
	// v3.6 Community Management Center: Inbox conversations & reply workflow
	`CREATE TABLE IF NOT EXISTS inbox_items (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		snapshot_id TEXT NOT NULL DEFAULT '',
		comment_id TEXT NOT NULL,
		post_shortcode TEXT NOT NULL DEFAULT '',
		post_url TEXT NOT NULL DEFAULT '',
		username TEXT NOT NULL DEFAULT '',
		comment_text TEXT NOT NULL DEFAULT '',
		comment_created_at TEXT NOT NULL DEFAULT '',
		like_count INTEGER NOT NULL DEFAULT 0,
		is_verified INTEGER NOT NULL DEFAULT 0,
		category TEXT NOT NULL DEFAULT 'question',
		priority_score INTEGER NOT NULL DEFAULT 50,
		severity TEXT NOT NULL DEFAULT 'medium',
		status TEXT NOT NULL DEFAULT 'open',
		assignee TEXT NOT NULL DEFAULT '',
		internal_notes TEXT NOT NULL DEFAULT '',
		sla_due_at TEXT NOT NULL DEFAULT '',
		snoozed_until TEXT NOT NULL DEFAULT '',
		draft_reply TEXT NOT NULL DEFAULT '',
		reply_approved INTEGER NOT NULL DEFAULT 0,
		approved_by TEXT NOT NULL DEFAULT '',
		approved_at TEXT NOT NULL DEFAULT '',
		responded_at TEXT NOT NULL DEFAULT '',
		response_time_sec INTEGER NOT NULL DEFAULT 0,
		resolved_at TEXT NOT NULL DEFAULT '',
		marketplace_channel TEXT NOT NULL DEFAULT '',
		is_sarcasm INTEGER NOT NULL DEFAULT 0,
		source_platform TEXT NOT NULL DEFAULT 'instagram',
		tags_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, comment_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_inbox_ws_status ON inbox_items(workspace_id, status, priority_score DESC);`,

	// v3.6 Saved Response Templates
	`CREATE TABLE IF NOT EXISTS reply_templates (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		title TEXT NOT NULL,
		category TEXT NOT NULL DEFAULT 'general',
		language TEXT NOT NULL DEFAULT 'id',
		body TEXT NOT NULL,
		shortcut TEXT NOT NULL DEFAULT '',
		tags_json TEXT NOT NULL DEFAULT '[]',
		usage_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_reply_tpl_ws ON reply_templates(workspace_id, category);`,

	// v3.8 Editorial Content Calendar
	`CREATE TABLE IF NOT EXISTS editorial_calendar (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		artifact_id TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL,
		format TEXT NOT NULL DEFAULT 'reel',
		pillar TEXT NOT NULL DEFAULT '',
		scheduled_date TEXT NOT NULL DEFAULT '',
		deadline_at TEXT NOT NULL DEFAULT '',
		approval_stage TEXT NOT NULL DEFAULT 'idea',
		assignee TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		source_comment_ids_json TEXT NOT NULL DEFAULT '[]',
		position INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_edcal_ws_date ON editorial_calendar(workspace_id, scheduled_date, approval_stage);`,

	// v3.9 Campaign Experiment Tracker (A/B hypotheses, outcomes, lessons)
	`CREATE TABLE IF NOT EXISTS experiments (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL,
		hypothesis TEXT NOT NULL DEFAULT '',
		variant_a_label TEXT NOT NULL DEFAULT 'Variant A',
		variant_b_label TEXT NOT NULL DEFAULT 'Variant B',
		variant_a_shortcodes_json TEXT NOT NULL DEFAULT '[]',
		variant_b_shortcodes_json TEXT NOT NULL DEFAULT '[]',
		primary_metric TEXT NOT NULL DEFAULT 'intent_rate',
		status TEXT NOT NULL DEFAULT 'planned',
		winner TEXT NOT NULL DEFAULT '',
		outcome_summary TEXT NOT NULL DEFAULT '',
		lessons_learned TEXT NOT NULL DEFAULT '',
		started_at TEXT NOT NULL DEFAULT '',
		ended_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_exp_ws ON experiments(workspace_id, status, updated_at DESC);`,

	// v3.8 UGC Management (permission requests, usage rights, publishing status)
	`CREATE TABLE IF NOT EXISTS ugc_assets (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		comment_id TEXT NOT NULL DEFAULT '',
		post_shortcode TEXT NOT NULL DEFAULT '',
		post_url TEXT NOT NULL DEFAULT '',
		creator_handle TEXT NOT NULL DEFAULT '',
		quote_text TEXT NOT NULL DEFAULT '',
		asset_type TEXT NOT NULL DEFAULT 'testimonial',
		permission_status TEXT NOT NULL DEFAULT 'identified',
		usage_rights TEXT NOT NULL DEFAULT 'unspecified',
		publishing_status TEXT NOT NULL DEFAULT 'backlog',
		consent_evidence TEXT NOT NULL DEFAULT '',
		expires_at TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_ugc_ws ON ugc_assets(workspace_id, permission_status, publishing_status);`,

	// v3.9 KOL Shortlist, Disclosure Checklist, Budget & Renewal tracking
	`CREATE TABLE IF NOT EXISTS kol_shortlist (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		campaign_id TEXT NOT NULL DEFAULT '',
		creator_id TEXT NOT NULL DEFAULT '',
		creator_handle TEXT NOT NULL DEFAULT '',
		display_label TEXT NOT NULL,
		tier TEXT NOT NULL DEFAULT 'micro',
		estimated_fee REAL NOT NULL DEFAULT 0,
		currency TEXT NOT NULL DEFAULT 'IDR',
		target_message TEXT NOT NULL DEFAULT '',
		disclosure_ad_tag INTEGER NOT NULL DEFAULT 0,
		disclosure_paid_partner INTEGER NOT NULL DEFAULT 0,
		disclosure_claims_checked INTEGER NOT NULL DEFAULT 0,
		disclosure_brief_approved INTEGER NOT NULL DEFAULT 0,
		renewal_decision TEXT NOT NULL DEFAULT 'undecided',
		notes TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_kol_shortlist_ws ON kol_shortlist(workspace_id, campaign_id);`,

	// Indonesian & Custom Brand Terminology Dictionary
	`CREATE TABLE IF NOT EXISTS brand_terminology (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		term TEXT NOT NULL,
		canonical_meaning TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL DEFAULT 'product_nickname',
		sentiment_hint TEXT NOT NULL DEFAULT 'neutral',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(workspace_id, term),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_brand_term_ws ON brand_terminology(workspace_id, kind);`,

	// v3.7 Daily Marketing Briefs archive
	`CREATE TABLE IF NOT EXISTS daily_briefs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		brief_date TEXT NOT NULL,
		title TEXT NOT NULL,
		payload_json TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_daily_briefs_ws ON daily_briefs(workspace_id, brief_date DESC);`,
}

var schemaV3 = []string{
	// S3 Classification Review: human confirmations, corrections, exclusions for heuristic labels.
	`CREATE TABLE IF NOT EXISTS classification_adjustments (
		workspace_id TEXT NOT NULL,
		snapshot_id TEXT NOT NULL,
		comment_id TEXT NOT NULL,
		category TEXT NOT NULL,
		action TEXT NOT NULL,
		original INTEGER NOT NULL DEFAULT 0,
		corrected INTEGER NOT NULL DEFAULT 0,
		note TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL,
		PRIMARY KEY (workspace_id, snapshot_id, comment_id, category),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_class_adj_ws ON classification_adjustments(workspace_id, snapshot_id);`,
}

var schemaV4 = []string{
	// S8 Inbox sync preview + safe undo of last import batch.
	`ALTER TABLE inbox_items ADD COLUMN import_batch_id TEXT NOT NULL DEFAULT '';`,
	`CREATE TABLE IF NOT EXISTS inbox_import_batches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		snapshot_ids_json TEXT NOT NULL DEFAULT '[]',
		scope_summary TEXT NOT NULL DEFAULT '',
		created_item_ids_json TEXT NOT NULL DEFAULT '[]',
		updated_item_ids_json TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL,
		undone_at TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);`,
	`CREATE INDEX IF NOT EXISTS idx_inbox_batches_ws ON inbox_import_batches(workspace_id, created_at DESC);`,
}

var schemaV5 = []string{
	`ALTER TABLE workspaces ADD COLUMN profile_mode TEXT NOT NULL DEFAULT 'brand';`,
}

func applyMigrations(db *sql.DB, now string) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	var current int
	_ = db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current)
	if current >= currentSchemaVersion {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if current < 1 {
		for _, stmt := range schemaV1 {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("exec schema v1 stmt: %w", err)
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO schema_migrations(version, applied_at) VALUES(1, ?)`, now); err != nil {
			return fmt.Errorf("record schema v1: %w", err)
		}
	}

	if current < 2 {
		for _, stmt := range schemaV2 {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("exec schema v2 stmt: %w", err)
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO schema_migrations(version, applied_at) VALUES(2, ?)`, now); err != nil {
			return fmt.Errorf("record schema v2: %w", err)
		}
	}

	if current < 3 {
		for _, stmt := range schemaV3 {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("exec schema v3 stmt: %w", err)
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO schema_migrations(version, applied_at) VALUES(3, ?)`, now); err != nil {
			return fmt.Errorf("record schema v3: %w", err)
		}
	}

	if current < 4 {
		for _, stmt := range schemaV4 {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("exec schema v4 stmt: %w", err)
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO schema_migrations(version, applied_at) VALUES(4, ?)`, now); err != nil {
			return fmt.Errorf("record schema v4: %w", err)
		}
	}

	if current < 5 {
		for _, stmt := range schemaV5 {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("exec schema v5 stmt: %w", err)
			}
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO schema_migrations(version, applied_at) VALUES(5, ?)`, now); err != nil {
			return fmt.Errorf("record schema v5: %w", err)
		}
	}

	return tx.Commit()
}
