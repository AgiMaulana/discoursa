package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// Store is the local-first SQLite transactional store shared by the desktop app, CLI, and background worker.
type Store struct {
	db     *sql.DB
	dbPath string
}

// DefaultDBPath returns <OS UserConfigDir>/ig-scraper/toolkit.db.
func DefaultDBPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return filepath.Join(".ig-scraper", "toolkit.db")
	}
	return filepath.Join(dir, "ig-scraper", "toolkit.db")
}

// Open opens (or initializes) the SQLite store at dbPath (defaults to DefaultDBPath).
func Open(dbPath string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		dbPath = DefaultDBPath()
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite WAL works best with a single writer connection pool in-process to avoid SQLITE_BUSY under concurrent goroutines.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	now := nowUTC()
	if err := applyMigrations(db, now); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{db: db, dbPath: dbPath}
	if err := s.ensureDefaultWorkspace(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Path returns the filesystem path of the SQLite database.
func (s *Store) Path() string { return s.dbPath }

// DB exposes the underlying *sql.DB for advanced transactional helpers inside the package.
func (s *Store) DB() *sql.DB { return s.db }

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func newID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16]
}

func effectiveWorkspaceID(wsID string) string {
	wsID = strings.TrimSpace(wsID)
	if wsID == "" {
		return DefaultWorkspaceID
	}
	return wsID
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func marshalJSON(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func unmarshalJSON(raw string, dest any) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	_ = json.Unmarshal([]byte(raw), dest)
}

func nullIntPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func nullableIntArg(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// ResolveCommentIdentity computes an ID-first identity key with safe normalized handle fallback.
func ResolveCommentIdentity(userID, username string) (key string, confidence string) {
	uid := strings.TrimSpace(userID)
	if uid != "" {
		return "id:" + uid, "id"
	}
	h := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(username, "@")))
	if h != "" && h != "unknown" && h != "user_unknown" {
		return "handle:" + h, "handle"
	}
	return "", "unresolved"
}

func (s *Store) ensureDefaultWorkspace() error {
	now := nowUTC()
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO workspaces (id, name, brand_handle, profile_mode, default_language, timezone, archived, created_at, updated_at)
		VALUES (?, ?, '', 'brand', 'en', 'UTC', 0, ?, ?)`,
		DefaultWorkspaceID, DefaultWorkspaceName, now, now,
	)
	return err
}

// --- Workspaces ---

func (s *Store) ListWorkspaces(includeArchived bool) ([]Workspace, error) {
	q := `SELECT id, name, brand_handle, profile_mode, default_language, timezone, archived, created_at, updated_at FROM workspaces`
	if !includeArchived {
		q += ` WHERE archived = 0`
	}
	q += ` ORDER BY CASE WHEN id = 'default' THEN 0 ELSE 1 END, created_at ASC`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workspace
	for rows.Next() {
		var w Workspace
		var arch int
		if err := rows.Scan(&w.ID, &w.Name, &w.BrandHandle, &w.ProfileMode, &w.DefaultLanguage, &w.Timezone, &arch, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		w.ProfileMode = NormalizeProfileMode(w.ProfileMode)
		w.Archived = arch != 0
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) GetWorkspace(id string) (*Workspace, error) {
	id = effectiveWorkspaceID(id)
	var w Workspace
	var arch int
	err := s.db.QueryRow(
		`SELECT id, name, brand_handle, profile_mode, default_language, timezone, archived, created_at, updated_at FROM workspaces WHERE id = ?`,
		id,
	).Scan(&w.ID, &w.Name, &w.BrandHandle, &w.ProfileMode, &w.DefaultLanguage, &w.Timezone, &arch, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("workspace %q not found", id)
	}
	if err != nil {
		return nil, err
	}
	w.ProfileMode = NormalizeProfileMode(w.ProfileMode)
	w.Archived = arch != 0
	return &w, nil
}

func (s *Store) SaveWorkspace(w Workspace) (*Workspace, error) {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" {
		return nil, errors.New("workspace name is required")
	}
	now := nowUTC()
	if strings.TrimSpace(w.ID) == "" {
		w.ID = newID("ws")
	}
	w.ProfileMode = NormalizeProfileMode(strings.ToLower(strings.TrimSpace(w.ProfileMode)))
	if strings.TrimSpace(w.DefaultLanguage) == "" {
		w.DefaultLanguage = "en"
	}
	if strings.TrimSpace(w.Timezone) == "" {
		w.Timezone = "UTC"
	}
	if w.CreatedAt == "" {
		w.CreatedAt = now
	}
	w.UpdatedAt = now
	w.BrandHandle = strings.TrimPrefix(strings.TrimSpace(w.BrandHandle), "@")

	_, err := s.db.Exec(`
		INSERT INTO workspaces (id, name, brand_handle, profile_mode, default_language, timezone, archived, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			brand_handle = excluded.brand_handle,
			profile_mode = excluded.profile_mode,
			default_language = excluded.default_language,
			timezone = excluded.timezone,
			archived = excluded.archived,
			updated_at = excluded.updated_at`,
		w.ID, w.Name, w.BrandHandle, w.ProfileMode, w.DefaultLanguage, w.Timezone, boolToInt(w.Archived), w.CreatedAt, w.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s.GetWorkspace(w.ID)
}

// UpdateWorkspaceProfileMode updates the workspace's profile mode ("brand" or "creator").
func (s *Store) UpdateWorkspaceProfileMode(id, mode string) (*Workspace, error) {
	ws, err := s.GetWorkspace(id)
	if err != nil {
		return nil, err
	}
	ws.ProfileMode = NormalizeProfileMode(strings.ToLower(strings.TrimSpace(mode)))
	return s.SaveWorkspace(*ws)
}

func (s *Store) DeleteWorkspace(id string) error {
	id = strings.TrimSpace(id)
	if id == "" || id == DefaultWorkspaceID {
		return errors.New("cannot delete the default workspace")
	}
	_, err := s.db.Exec(`DELETE FROM workspaces WHERE id = ?`, id)
	return err
}

// ClearWorkspaceData deletes all fetched snapshots, comments, inbox items, campaigns,
// reports, and derived analytics for workspaceID while preserving the workspace itself
// and its AI/privacy policy, brand profile, terminology, templates, and watch rules.
func (s *Store) ClearWorkspaceData(workspaceID string) error {
	ws := effectiveWorkspaceID(workspaceID)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	tables := []string{
		"inbox_items",
		"inbox_import_batches",
		"classification_adjustments",
		"daily_briefs",
		"kol_shortlist",
		"ugc_assets",
		"experiments",
		"editorial_calendar",
		"comparison_configs",
		"alerts",
		"watch_runs",
		"saved_reports",
		"triage",
		"product_feedback",
		"leads",
		"library_items",
		"content_artifacts",
		"annotations",
		"business_metrics",
		"datasets",
		"comments",
		"snapshots",
		"campaign_posts",
		"creators",
		"posts",
		"campaigns",
	}
	for _, tbl := range tables {
		if _, err := tx.Exec(`DELETE FROM `+tbl+` WHERE workspace_id = ?`, ws); err != nil {
			return fmt.Errorf("clear %s: %w", tbl, err)
		}
	}
	return tx.Commit()
}

// --- Campaigns ---

func (s *Store) ListCampaigns(workspaceID string, includeArchived bool) ([]Campaign, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, name, description, campaign_type, start_date, end_date, owner_notes, archived, created_at, updated_at
		FROM campaigns WHERE workspace_id = ?`
	if !includeArchived {
		q += ` AND archived = 0`
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.db.Query(q, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Campaign
	for rows.Next() {
		var c Campaign
		var arch int
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.Description, &c.CampaignType, &c.StartDate, &c.EndDate, &c.OwnerNotes, &arch, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Archived = arch != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveCampaign(c Campaign) (*Campaign, error) {
	c.WorkspaceID = effectiveWorkspaceID(c.WorkspaceID)
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return nil, errors.New("campaign name is required")
	}
	now := nowUTC()
	if strings.TrimSpace(c.ID) == "" {
		c.ID = newID("camp")
	}
	if strings.TrimSpace(c.CampaignType) == "" {
		c.CampaignType = "campaign"
	}
	if c.CreatedAt == "" {
		c.CreatedAt = now
	}
	c.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO campaigns (id, workspace_id, name, description, campaign_type, start_date, end_date, owner_notes, archived, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			campaign_type = excluded.campaign_type,
			start_date = excluded.start_date,
			end_date = excluded.end_date,
			owner_notes = excluded.owner_notes,
			archived = excluded.archived,
			updated_at = excluded.updated_at
		WHERE campaigns.workspace_id = excluded.workspace_id`,
		c.ID, c.WorkspaceID, c.Name, c.Description, c.CampaignType, c.StartDate, c.EndDate, c.OwnerNotes, boolToInt(c.Archived), c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) DeleteCampaign(workspaceID, campaignID string) error {
	_, err := s.db.Exec(`DELETE FROM campaigns WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), campaignID)
	return err
}

// --- Creators / Competitors ---

func (s *Store) ListCreators(workspaceID string) ([]Creator, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, instagram_user_id, handle, display_label, role,
			follower_count, following_count, media_count, metrics_as_of, provenance, notes, tags_json, created_at, updated_at
		FROM creators WHERE workspace_id = ? ORDER BY role ASC, display_label ASC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Creator
	for rows.Next() {
		var c Creator
		var fc, fgc, mc sql.NullInt64
		var tagsJSON string
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.InstagramUserID, &c.Handle, &c.DisplayLabel, &c.Role,
			&fc, &fgc, &mc, &c.MetricsAsOf, &c.Provenance, &c.Notes, &tagsJSON, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.FollowerCount = nullIntPtr(fc)
		c.FollowingCount = nullIntPtr(fgc)
		c.MediaCount = nullIntPtr(mc)
		unmarshalJSON(tagsJSON, &c.Tags)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveCreator(c Creator) (*Creator, error) {
	c.WorkspaceID = effectiveWorkspaceID(c.WorkspaceID)
	c.Handle = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c.Handle), "@"))
	c.DisplayLabel = strings.TrimSpace(c.DisplayLabel)
	if c.DisplayLabel == "" && c.Handle != "" {
		c.DisplayLabel = "@" + c.Handle
	}
	if c.DisplayLabel == "" {
		return nil, errors.New("creator display label or handle is required")
	}
	if strings.TrimSpace(c.Role) == "" {
		c.Role = "creator"
	}
	if strings.TrimSpace(c.Provenance) == "" {
		c.Provenance = "manual"
	}
	now := nowUTC()
	if strings.TrimSpace(c.ID) == "" {
		c.ID = newID("cr")
	}
	if c.CreatedAt == "" {
		c.CreatedAt = now
	}
	c.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO creators (id, workspace_id, instagram_user_id, handle, display_label, role,
			follower_count, following_count, media_count, metrics_as_of, provenance, notes, tags_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			instagram_user_id = excluded.instagram_user_id,
			handle = excluded.handle,
			display_label = excluded.display_label,
			role = excluded.role,
			follower_count = excluded.follower_count,
			following_count = excluded.following_count,
			media_count = excluded.media_count,
			metrics_as_of = excluded.metrics_as_of,
			provenance = excluded.provenance,
			notes = excluded.notes,
			tags_json = excluded.tags_json,
			updated_at = excluded.updated_at
		WHERE creators.workspace_id = excluded.workspace_id`,
		c.ID, c.WorkspaceID, c.InstagramUserID, c.Handle, c.DisplayLabel, c.Role,
		nullableIntArg(c.FollowerCount), nullableIntArg(c.FollowingCount), nullableIntArg(c.MediaCount),
		c.MetricsAsOf, c.Provenance, c.Notes, marshalJSON(c.Tags, "[]"), c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) DeleteCreator(workspaceID, creatorID string) error {
	_, err := s.db.Exec(`DELETE FROM creators WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), creatorID)
	return err
}

// --- Posts & Campaign Posts ---

func (s *Store) UpsertPost(p Post) (*Post, error) {
	p.WorkspaceID = effectiveWorkspaceID(p.WorkspaceID)
	p.Shortcode = strings.TrimSpace(p.Shortcode)
	if p.Shortcode == "" {
		return nil, errors.New("post shortcode is required")
	}
	if strings.TrimSpace(p.CanonicalURL) == "" {
		p.CanonicalURL = fmt.Sprintf("https://www.instagram.com/p/%s/", p.Shortcode)
	}
	if strings.TrimSpace(p.Format) == "" {
		p.Format = "unknown"
	}
	now := nowUTC()
	if strings.TrimSpace(p.ID) == "" {
		// Preserve existing ID if post already exists in workspace.
		var existingID string
		if err := s.db.QueryRow(`SELECT id FROM posts WHERE workspace_id = ? AND shortcode = ?`, p.WorkspaceID, p.Shortcode).Scan(&existingID); err == nil && existingID != "" {
			p.ID = existingID
		} else {
			p.ID = newID("post")
		}
	}
	if p.CreatedAt == "" {
		p.CreatedAt = now
	}
	p.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO posts (
			id, workspace_id, shortcode, media_id, original_url, canonical_url, format,
			author_user_id, author_handle, author_full_name, caption, hashtags_json, published_at,
			public_like_count, public_view_count, public_play_count, reported_comments, metadata_as_of,
			field_provenance_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, shortcode) DO UPDATE SET
			media_id = CASE WHEN excluded.media_id != '' THEN excluded.media_id ELSE posts.media_id END,
			original_url = CASE WHEN excluded.original_url != '' THEN excluded.original_url ELSE posts.original_url END,
			canonical_url = CASE WHEN excluded.canonical_url != '' THEN excluded.canonical_url ELSE posts.canonical_url END,
			format = CASE WHEN excluded.format != '' AND excluded.format != 'unknown' THEN excluded.format ELSE posts.format END,
			author_user_id = CASE WHEN excluded.author_user_id != '' THEN excluded.author_user_id ELSE posts.author_user_id END,
			author_handle = CASE WHEN excluded.author_handle != '' THEN excluded.author_handle ELSE posts.author_handle END,
			author_full_name = CASE WHEN excluded.author_full_name != '' THEN excluded.author_full_name ELSE posts.author_full_name END,
			caption = CASE WHEN excluded.caption != '' THEN excluded.caption ELSE posts.caption END,
			hashtags_json = CASE WHEN excluded.hashtags_json != '[]' THEN excluded.hashtags_json ELSE posts.hashtags_json END,
			published_at = CASE WHEN excluded.published_at != '' THEN excluded.published_at ELSE posts.published_at END,
			public_like_count = COALESCE(excluded.public_like_count, posts.public_like_count),
			public_view_count = COALESCE(excluded.public_view_count, posts.public_view_count),
			public_play_count = COALESCE(excluded.public_play_count, posts.public_play_count),
			reported_comments = COALESCE(excluded.reported_comments, posts.reported_comments),
			metadata_as_of = CASE WHEN excluded.metadata_as_of != '' THEN excluded.metadata_as_of ELSE posts.metadata_as_of END,
			field_provenance_json = CASE WHEN excluded.field_provenance_json != '{}' THEN excluded.field_provenance_json ELSE posts.field_provenance_json END,
			updated_at = excluded.updated_at`,
		p.ID, p.WorkspaceID, p.Shortcode, p.MediaID, p.OriginalURL, p.CanonicalURL, p.Format,
		p.AuthorUserID, strings.ToLower(strings.TrimPrefix(strings.TrimSpace(p.AuthorHandle), "@")), p.AuthorFullName,
		p.Caption, marshalJSON(p.Hashtags, "[]"), p.PublishedAt,
		nullableIntArg(p.PublicLikeCount), nullableIntArg(p.PublicViewCount), nullableIntArg(p.PublicPlayCount),
		nullableIntArg(p.ReportedComments), p.MetadataAsOf, marshalJSON(p.FieldProvenance, "{}"), p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s.GetPostByShortcode(p.WorkspaceID, p.Shortcode)
}

func (s *Store) GetPostByShortcode(workspaceID, sc string) (*Post, error) {
	ws := effectiveWorkspaceID(workspaceID)
	var p Post
	var tagsJSON, provJSON string
	var likes, views, plays, rep sql.NullInt64
	err := s.db.QueryRow(`
		SELECT id, workspace_id, shortcode, media_id, original_url, canonical_url, format,
			author_user_id, author_handle, author_full_name, caption, hashtags_json, published_at,
			public_like_count, public_view_count, public_play_count, reported_comments, metadata_as_of,
			field_provenance_json, created_at, updated_at
		FROM posts WHERE workspace_id = ? AND shortcode = ?`, ws, sc).Scan(
		&p.ID, &p.WorkspaceID, &p.Shortcode, &p.MediaID, &p.OriginalURL, &p.CanonicalURL, &p.Format,
		&p.AuthorUserID, &p.AuthorHandle, &p.AuthorFullName, &p.Caption, &tagsJSON, &p.PublishedAt,
		&likes, &views, &plays, &rep, &p.MetadataAsOf, &provJSON, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.PublicLikeCount = nullIntPtr(likes)
	p.PublicViewCount = nullIntPtr(views)
	p.PublicPlayCount = nullIntPtr(plays)
	p.ReportedComments = nullIntPtr(rep)
	unmarshalJSON(tagsJSON, &p.Hashtags)
	unmarshalJSON(provJSON, &p.FieldProvenance)
	return &p, nil
}

func (s *Store) ListPosts(workspaceID string) ([]Post, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, shortcode, media_id, original_url, canonical_url, format,
			author_user_id, author_handle, author_full_name, caption, hashtags_json, published_at,
			public_like_count, public_view_count, public_play_count, reported_comments, metadata_as_of,
			field_provenance_json, created_at, updated_at
		FROM posts WHERE workspace_id = ? ORDER BY updated_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Post
	for rows.Next() {
		var p Post
		var tagsJSON, provJSON string
		var likes, views, plays, rep sql.NullInt64
		if err := rows.Scan(
			&p.ID, &p.WorkspaceID, &p.Shortcode, &p.MediaID, &p.OriginalURL, &p.CanonicalURL, &p.Format,
			&p.AuthorUserID, &p.AuthorHandle, &p.AuthorFullName, &p.Caption, &tagsJSON, &p.PublishedAt,
			&likes, &views, &plays, &rep, &p.MetadataAsOf, &provJSON, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		p.PublicLikeCount = nullIntPtr(likes)
		p.PublicViewCount = nullIntPtr(views)
		p.PublicPlayCount = nullIntPtr(plays)
		p.ReportedComments = nullIntPtr(rep)
		unmarshalJSON(tagsJSON, &p.Hashtags)
		unmarshalJSON(provJSON, &p.FieldProvenance)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SaveCampaignPost(cp CampaignPost) (*CampaignPost, error) {
	cp.WorkspaceID = effectiveWorkspaceID(cp.WorkspaceID)
	if strings.TrimSpace(cp.CampaignID) == "" || strings.TrimSpace(cp.Shortcode) == "" {
		return nil, errors.New("campaign_id and shortcode are required")
	}
	now := nowUTC()
	if strings.TrimSpace(cp.ID) == "" {
		cp.ID = newID("cp")
	}
	if strings.TrimSpace(cp.Role) == "" {
		cp.Role = "creator"
	}
	if cp.CreatedAt == "" {
		cp.CreatedAt = now
	}
	cp.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO campaign_posts (
			id, workspace_id, campaign_id, post_id, shortcode, creator_id, creator_label,
			role, group_name, creative_angle, product_tag, topic_tag, collaboration_id, tags_json, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_id, campaign_id, shortcode) DO UPDATE SET
			post_id = excluded.post_id,
			creator_id = excluded.creator_id,
			creator_label = excluded.creator_label,
			role = excluded.role,
			group_name = excluded.group_name,
			creative_angle = excluded.creative_angle,
			product_tag = excluded.product_tag,
			topic_tag = excluded.topic_tag,
			collaboration_id = excluded.collaboration_id,
			tags_json = excluded.tags_json,
			updated_at = excluded.updated_at`,
		cp.ID, cp.WorkspaceID, cp.CampaignID, cp.PostID, cp.Shortcode, cp.CreatorID, cp.CreatorLabel,
		cp.Role, cp.GroupName, cp.CreativeAngle, cp.ProductTag, cp.TopicTag, cp.CollaborationID,
		marshalJSON(cp.Tags, "[]"), cp.CreatedAt, cp.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &cp, nil
}

func (s *Store) ListCampaignPosts(workspaceID, campaignID string) ([]CampaignPost, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, post_id, shortcode, creator_id, creator_label,
			role, group_name, creative_angle, product_tag, topic_tag, collaboration_id, tags_json, created_at, updated_at
		FROM campaign_posts WHERE workspace_id = ?`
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
	var out []CampaignPost
	for rows.Next() {
		var cp CampaignPost
		var tagsJSON string
		if err := rows.Scan(&cp.ID, &cp.WorkspaceID, &cp.CampaignID, &cp.PostID, &cp.Shortcode, &cp.CreatorID, &cp.CreatorLabel,
			&cp.Role, &cp.GroupName, &cp.CreativeAngle, &cp.ProductTag, &cp.TopicTag, &cp.CollaborationID, &tagsJSON, &cp.CreatedAt, &cp.UpdatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(tagsJSON, &cp.Tags)
		out = append(out, cp)
	}
	return out, rows.Err()
}

// --- Snapshots & Comments ---

// SaveSnapshotWithComments persists a snapshot and all of its comments inside one SQLite transaction.
func (s *Store) SaveSnapshotWithComments(snap Snapshot, comments []models.Comment) (*Snapshot, error) {
	snap.WorkspaceID = effectiveWorkspaceID(snap.WorkspaceID)
	if strings.TrimSpace(snap.ID) == "" {
		snap.ID = newID("snap")
	}
	if strings.TrimSpace(snap.CollectedAt) == "" {
		snap.CollectedAt = nowUTC()
	}
	if strings.TrimSpace(snap.Kind) == "" {
		snap.Kind = "post"
	}
	if strings.TrimSpace(snap.Status) == "" {
		snap.Status = "ok"
	}
	if strings.TrimSpace(snap.Label) == "" {
		snap.Label = snap.Shortcode
	}

	// Deduplicate comments within snapshot by ID (preserving order) and compute accurate summary counts.
	seen := make(map[string]bool, len(comments))
	uniqueComments := make([]models.Comment, 0, len(comments))
	replies := 0
	users := make(map[string]struct{})
	for i, c := range comments {
		cid := strings.TrimSpace(c.ID)
		if cid == "" {
			cid = fmt.Sprintf("syn_%s_%d", snap.ID, i+1)
			c.ID = cid
		}
		if seen[cid] {
			continue
		}
		seen[cid] = true
		if c.IsReply {
			replies++
		}
		if k, _ := ResolveCommentIdentity(c.UserID, c.Username); k != "" {
			users[k] = struct{}{}
		}
		uniqueComments = append(uniqueComments, c)
	}
	snap.CollectedCount = len(uniqueComments)
	snap.ReplyCount = replies
	snap.UniqueUsers = len(users)

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec(`
		INSERT INTO snapshots (
			id, workspace_id, campaign_id, post_id, shortcode, kind, label, source_type,
			source_fingerprint, source_file, collected_at, request_limit, include_replies,
			collected_count, reply_count, unique_users, reported_total, status, stop_reason,
			warnings_json, public_counters_json, export_files_json, elapsed_seconds, pinned,
			legacy_history_id, field_provenance_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			label = excluded.label,
			campaign_id = excluded.campaign_id,
			collected_count = excluded.collected_count,
			reply_count = excluded.reply_count,
			unique_users = excluded.unique_users,
			reported_total = excluded.reported_total,
			status = excluded.status,
			stop_reason = excluded.stop_reason,
			warnings_json = excluded.warnings_json,
			public_counters_json = excluded.public_counters_json,
			export_files_json = excluded.export_files_json,
			pinned = excluded.pinned`,
		snap.ID, snap.WorkspaceID, snap.CampaignID, snap.PostID, snap.Shortcode, snap.Kind, snap.Label, snap.SourceType,
		snap.SourceFingerprint, snap.SourceFile, snap.CollectedAt, snap.RequestLimit, boolToInt(snap.IncludeReplies),
		snap.CollectedCount, snap.ReplyCount, snap.UniqueUsers, nullableIntArg(snap.ReportedTotal), snap.Status, snap.StopReason,
		marshalJSON(snap.Warnings, "[]"), marshalJSON(snap.PublicCounters, "{}"), marshalJSON(snap.ExportFiles, "[]"),
		snap.ElapsedSeconds, boolToInt(snap.Pinned), snap.LegacyHistoryID, marshalJSON(snap.FieldProvenance, "{}"),
	)
	if err != nil {
		return nil, fmt.Errorf("insert snapshot: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM comments WHERE snapshot_id = ?`, snap.ID); err != nil {
		return nil, fmt.Errorf("clear existing snapshot comments: %w", err)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO comments (
			workspace_id, snapshot_id, post_id, comment_id, parent_id, is_reply,
			username, full_name, user_id, is_verified, text, created_at, created_at_timestamp,
			like_count, reply_count, post_shortcode, post_url, identity_key, identity_confidence, synthetic_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, fmt.Errorf("prepare insert comments: %w", err)
	}
	defer stmt.Close()

	for _, c := range uniqueComments {
		identKey, identConf := ResolveCommentIdentity(c.UserID, c.Username)
		synthetic := strings.HasPrefix(c.ID, "syn_") || strings.HasPrefix(c.ID, "imp_")
		sc := c.PostShortcode
		if sc == "" {
			sc = snap.Shortcode
		}
		if _, err := stmt.Exec(
			snap.WorkspaceID, snap.ID, snap.PostID, c.ID, c.ParentID, boolToInt(c.IsReply),
			c.Username, c.FullName, c.UserID, boolToInt(c.IsVerified), c.Text, c.CreatedAt, c.CreatedAtTimestamp,
			c.LikeCount, c.ReplyCount, sc, c.PostURL, identKey, identConf, boolToInt(synthetic),
		); err != nil {
			return nil, fmt.Errorf("insert comment %s: %w", c.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &snap, nil
}

func scanSnapshot(scanner interface{ Scan(dest ...any) error }) (Snapshot, error) {
	var snap Snapshot
	var incRep, pinned int
	var repTotal sql.NullInt64
	var warnJSON, pubJSON, filesJSON, provJSON string
	err := scanner.Scan(
		&snap.ID, &snap.WorkspaceID, &snap.CampaignID, &snap.PostID, &snap.Shortcode, &snap.Kind, &snap.Label, &snap.SourceType,
		&snap.SourceFingerprint, &snap.SourceFile, &snap.CollectedAt, &snap.RequestLimit, &incRep,
		&snap.CollectedCount, &snap.ReplyCount, &snap.UniqueUsers, &repTotal, &snap.Status, &snap.StopReason,
		&warnJSON, &pubJSON, &filesJSON, &snap.ElapsedSeconds, &pinned, &snap.LegacyHistoryID, &provJSON,
	)
	if err != nil {
		return snap, err
	}
	snap.IncludeReplies = incRep != 0
	snap.Pinned = pinned != 0
	snap.ReportedTotal = nullIntPtr(repTotal)
	unmarshalJSON(warnJSON, &snap.Warnings)
	unmarshalJSON(pubJSON, &snap.PublicCounters)
	unmarshalJSON(filesJSON, &snap.ExportFiles)
	unmarshalJSON(provJSON, &snap.FieldProvenance)
	return snap, nil
}

const snapshotCols = `id, workspace_id, campaign_id, post_id, shortcode, kind, label, source_type,
	source_fingerprint, source_file, collected_at, request_limit, include_replies,
	collected_count, reply_count, unique_users, reported_total, status, stop_reason,
	warnings_json, public_counters_json, export_files_json, elapsed_seconds, pinned,
	legacy_history_id, field_provenance_json`

func (s *Store) ListSnapshots(workspaceID string, campaignID string) ([]Snapshot, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT ` + snapshotCols + ` FROM snapshots WHERE workspace_id = ?`
	args := []any{ws}
	if strings.TrimSpace(campaignID) != "" {
		q += ` AND campaign_id = ?`
		args = append(args, campaignID)
	}
	q += ` ORDER BY collected_at DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Snapshot
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (s *Store) GetSnapshot(workspaceID, snapshotID string) (*Snapshot, error) {
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+snapshotCols+` FROM snapshots WHERE workspace_id = ? AND id = ?`, ws, snapshotID)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("snapshot %q not found", snapshotID)
	}
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) FindSnapshotByFingerprint(workspaceID, fingerprint string) (*Snapshot, error) {
	if strings.TrimSpace(fingerprint) == "" {
		return nil, nil
	}
	ws := effectiveWorkspaceID(workspaceID)
	row := s.db.QueryRow(`SELECT `+snapshotCols+` FROM snapshots WHERE workspace_id = ? AND source_fingerprint = ? ORDER BY collected_at DESC LIMIT 1`, ws, fingerprint)
	snap, err := scanSnapshot(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) DeleteSnapshot(workspaceID, snapshotID string) error {
	_, err := s.db.Exec(`DELETE FROM snapshots WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), snapshotID)
	return err
}

func (s *Store) DeleteSnapshotByLegacyHistoryID(workspaceID, legacyHistoryID string) error {
	id := strings.TrimSpace(legacyHistoryID)
	if id == "" {
		return nil
	}
	_, err := s.db.Exec(
		`DELETE FROM snapshots WHERE workspace_id = ? AND legacy_history_id = ?`,
		effectiveWorkspaceID(workspaceID),
		id,
	)
	return err
}

func (s *Store) LoadSnapshotComments(workspaceID, snapshotID string) ([]models.Comment, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT comment_id, parent_id, is_reply, username, full_name, user_id, is_verified,
			text, created_at, created_at_timestamp, like_count, reply_count, post_shortcode, post_url
		FROM comments WHERE workspace_id = ? AND snapshot_id = ? ORDER BY id ASC`, ws, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Comment
	for rows.Next() {
		var c models.Comment
		var isRep, isVer int
		if err := rows.Scan(
			&c.ID, &c.ParentID, &isRep, &c.Username, &c.FullName, &c.UserID, &isVer,
			&c.Text, &c.CreatedAt, &c.CreatedAtTimestamp, &c.LikeCount, &c.ReplyCount, &c.PostShortcode, &c.PostURL,
		); err != nil {
			return nil, err
		}
		c.IsReply = isRep != 0
		c.IsVerified = isVer != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// LoadDeduplicatedComments loads comments across snapshotIDs, selecting only the latest snapshot per post_shortcode
// unless allowMultipleSnapshotsPerPost is explicitly true, preventing repeated snapshots from double-counting.
func (s *Store) LoadDeduplicatedComments(workspaceID string, snapshotIDs []string) ([]models.Comment, []Snapshot, error) {
	ws := effectiveWorkspaceID(workspaceID)
	if len(snapshotIDs) == 0 {
		return nil, nil, nil
	}

	// Fetch snapshots in workspace scope
	snaps := make([]Snapshot, 0, len(snapshotIDs))
	for _, sid := range snapshotIDs {
		snap, err := s.GetSnapshot(ws, sid)
		if err != nil {
			continue
		}
		snaps = append(snaps, *snap)
	}
	if len(snaps) == 0 {
		return nil, nil, nil
	}

	// Track latest snapshot timestamp per (post_shortcode, comment_id) so repeated collections of the same post do not double count.
	type commentEntry struct {
		comment     models.Comment
		collectedAt string
	}
	order := make([]string, 0)
	byKey := make(map[string]commentEntry)

	for _, snap := range snaps {
		comments, err := s.LoadSnapshotComments(ws, snap.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range comments {
			sc := c.PostShortcode
			if sc == "" {
				sc = snap.Shortcode
			}
			key := sc + "|" + c.ID
			existing, exists := byKey[key]
			if !exists {
				order = append(order, key)
				byKey[key] = commentEntry{comment: c, collectedAt: snap.CollectedAt}
			} else if snap.CollectedAt >= existing.collectedAt {
				byKey[key] = commentEntry{comment: c, collectedAt: snap.CollectedAt}
			}
		}
	}

	out := make([]models.Comment, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k].comment)
	}
	return out, snaps, nil
}

// --- Datasets ---

func (s *Store) SaveDataset(ds Dataset) (*Dataset, error) {
	ds.WorkspaceID = effectiveWorkspaceID(ds.WorkspaceID)
	ds.Name = strings.TrimSpace(ds.Name)
	if ds.Name == "" {
		return nil, errors.New("dataset name is required")
	}
	if strings.TrimSpace(ds.ID) == "" {
		ds.ID = newID("ds")
	}
	if ds.CreatedAt == "" {
		ds.CreatedAt = nowUTC()
	}

	_, err := s.db.Exec(`
		INSERT INTO datasets (id, workspace_id, campaign_id, name, description, snapshot_ids_json, filters_json, provenance, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			name = excluded.name,
			description = excluded.description,
			snapshot_ids_json = excluded.snapshot_ids_json,
			filters_json = excluded.filters_json,
			provenance = excluded.provenance
		WHERE datasets.workspace_id = excluded.workspace_id`,
		ds.ID, ds.WorkspaceID, ds.CampaignID, ds.Name, ds.Description,
		marshalJSON(ds.SnapshotIDs, "[]"), marshalJSON(ds.Filters, "{}"), ds.Provenance, ds.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &ds, nil
}

func (s *Store) ListDatasets(workspaceID string) ([]Dataset, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`
		SELECT id, workspace_id, campaign_id, name, description, snapshot_ids_json, filters_json, provenance, created_at
		FROM datasets WHERE workspace_id = ? ORDER BY created_at DESC`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Dataset
	for rows.Next() {
		var ds Dataset
		var sidsJSON, filtersJSON string
		if err := rows.Scan(&ds.ID, &ds.WorkspaceID, &ds.CampaignID, &ds.Name, &ds.Description, &sidsJSON, &filtersJSON, &ds.Provenance, &ds.CreatedAt); err != nil {
			return nil, err
		}
		unmarshalJSON(sidsJSON, &ds.SnapshotIDs)
		unmarshalJSON(filtersJSON, &ds.Filters)
		out = append(out, ds)
	}
	return out, rows.Err()
}

func (s *Store) GetDataset(workspaceID, datasetID string) (*Dataset, error) {
	ws := effectiveWorkspaceID(workspaceID)
	var ds Dataset
	var sidsJSON, filtersJSON string
	err := s.db.QueryRow(`
		SELECT id, workspace_id, campaign_id, name, description, snapshot_ids_json, filters_json, provenance, created_at
		FROM datasets WHERE workspace_id = ? AND id = ?`, ws, datasetID).Scan(
		&ds.ID, &ds.WorkspaceID, &ds.CampaignID, &ds.Name, &ds.Description, &sidsJSON, &filtersJSON, &ds.Provenance, &ds.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("dataset %q not found", datasetID)
	}
	if err != nil {
		return nil, err
	}
	unmarshalJSON(sidsJSON, &ds.SnapshotIDs)
	unmarshalJSON(filtersJSON, &ds.Filters)
	return &ds, nil
}

func (s *Store) DeleteDataset(workspaceID, datasetID string) error {
	_, err := s.db.Exec(`DELETE FROM datasets WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), datasetID)
	return err
}

// --- Business Metrics ---

func (s *Store) SaveBusinessMetric(m BusinessMetric) (*BusinessMetric, error) {
	m.WorkspaceID = effectiveWorkspaceID(m.WorkspaceID)
	m.MetricName = strings.ToLower(strings.TrimSpace(m.MetricName))
	if m.MetricName == "" {
		return nil, errors.New("metric_name is required")
	}
	if strings.TrimSpace(m.ID) == "" {
		m.ID = newID("bm")
	}
	if strings.TrimSpace(m.AttributionScope) == "" {
		m.AttributionScope = "campaign"
	}
	if strings.TrimSpace(m.SourceType) == "" {
		m.SourceType = "manual"
	}
	m.Currency = strings.ToUpper(strings.TrimSpace(m.Currency))
	now := nowUTC()
	if m.CreatedAt == "" {
		m.CreatedAt = now
	}
	m.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO business_metrics (
			id, workspace_id, campaign_id, creator_id, creator_label, post_shortcode, collaboration_id,
			metric_name, value, currency, unit, period_start, period_end, attribution_scope,
			source_type, source_file, source_fingerprint, coverage_note, audit_note, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			campaign_id = excluded.campaign_id,
			creator_id = excluded.creator_id,
			creator_label = excluded.creator_label,
			post_shortcode = excluded.post_shortcode,
			collaboration_id = excluded.collaboration_id,
			metric_name = excluded.metric_name,
			value = excluded.value,
			currency = excluded.currency,
			unit = excluded.unit,
			period_start = excluded.period_start,
			period_end = excluded.period_end,
			attribution_scope = excluded.attribution_scope,
			coverage_note = excluded.coverage_note,
			audit_note = excluded.audit_note,
			updated_at = excluded.updated_at
		WHERE business_metrics.workspace_id = excluded.workspace_id`,
		m.ID, m.WorkspaceID, m.CampaignID, m.CreatorID, m.CreatorLabel, m.PostShortcode, m.CollaborationID,
		m.MetricName, m.Value, m.Currency, m.Unit, m.PeriodStart, m.PeriodEnd, m.AttributionScope,
		m.SourceType, m.SourceFile, m.SourceFingerprint, m.CoverageNote, m.AuditNote, m.CreatedAt, m.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) ReplaceBusinessMetricsByFingerprint(workspaceID, fingerprint string, metrics []BusinessMetric) (int, error) {
	ws := effectiveWorkspaceID(workspaceID)
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if strings.TrimSpace(fingerprint) != "" {
		if _, err := tx.Exec(`DELETE FROM business_metrics WHERE workspace_id = ? AND source_fingerprint = ?`, ws, fingerprint); err != nil {
			return 0, err
		}
	}
	now := nowUTC()
	for i := range metrics {
		m := metrics[i]
		m.WorkspaceID = ws
		if m.ID == "" {
			m.ID = newID("bm")
		}
		if m.CreatedAt == "" {
			m.CreatedAt = now
		}
		m.UpdatedAt = now
		m.MetricName = strings.ToLower(strings.TrimSpace(m.MetricName))
		m.Currency = strings.ToUpper(strings.TrimSpace(m.Currency))
		if m.AttributionScope == "" {
			m.AttributionScope = "campaign"
		}
		if m.SourceType == "" {
			m.SourceType = "import"
		}
		if _, err := tx.Exec(`
			INSERT INTO business_metrics (
				id, workspace_id, campaign_id, creator_id, creator_label, post_shortcode, collaboration_id,
				metric_name, value, currency, unit, period_start, period_end, attribution_scope,
				source_type, source_file, source_fingerprint, coverage_note, audit_note, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.WorkspaceID, m.CampaignID, m.CreatorID, m.CreatorLabel, m.PostShortcode, m.CollaborationID,
			m.MetricName, m.Value, m.Currency, m.Unit, m.PeriodStart, m.PeriodEnd, m.AttributionScope,
			m.SourceType, m.SourceFile, m.SourceFingerprint, m.CoverageNote, m.AuditNote, m.CreatedAt, m.UpdatedAt,
		); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(metrics), nil
}

func (s *Store) ListBusinessMetrics(workspaceID, campaignID string) ([]BusinessMetric, error) {
	ws := effectiveWorkspaceID(workspaceID)
	q := `SELECT id, workspace_id, campaign_id, creator_id, creator_label, post_shortcode, collaboration_id,
			metric_name, value, currency, unit, period_start, period_end, attribution_scope,
			source_type, source_file, source_fingerprint, coverage_note, audit_note, created_at, updated_at
		FROM business_metrics WHERE workspace_id = ?`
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
	var out []BusinessMetric
	for rows.Next() {
		var m BusinessMetric
		if err := rows.Scan(
			&m.ID, &m.WorkspaceID, &m.CampaignID, &m.CreatorID, &m.CreatorLabel, &m.PostShortcode, &m.CollaborationID,
			&m.MetricName, &m.Value, &m.Currency, &m.Unit, &m.PeriodStart, &m.PeriodEnd, &m.AttributionScope,
			&m.SourceType, &m.SourceFile, &m.SourceFingerprint, &m.CoverageNote, &m.AuditNote, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteBusinessMetric(workspaceID, metricID string) error {
	_, err := s.db.Exec(`DELETE FROM business_metrics WHERE workspace_id = ? AND id = ?`, effectiveWorkspaceID(workspaceID), metricID)
	return err
}

// --- Triage ---

func (s *Store) GetTriage(workspaceID, scope string) (map[string]TriageRecord, error) {
	ws := effectiveWorkspaceID(workspaceID)
	rows, err := s.db.Query(`SELECT workspace_id, scope, comment_id, tag, note, updated_at FROM triage WHERE workspace_id = ? AND scope = ?`, ws, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]TriageRecord)
	for rows.Next() {
		var r TriageRecord
		if err := rows.Scan(&r.WorkspaceID, &r.Scope, &r.CommentID, &r.Tag, &r.Note, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out[r.CommentID] = r
	}
	return out, rows.Err()
}

func (s *Store) SaveTriage(workspaceID, scope, commentID, tag, note string) (map[string]TriageRecord, error) {
	ws := effectiveWorkspaceID(workspaceID)
	tag = strings.ToLower(strings.TrimSpace(tag))
	note = strings.TrimSpace(note)
	if tag == "" && note == "" {
		_, err := s.db.Exec(`DELETE FROM triage WHERE workspace_id = ? AND scope = ? AND comment_id = ?`, ws, scope, commentID)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.db.Exec(`
			INSERT INTO triage (workspace_id, scope, comment_id, tag, note, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(workspace_id, scope, comment_id) DO UPDATE SET
				tag = excluded.tag,
				note = excluded.note,
				updated_at = excluded.updated_at`,
			ws, scope, commentID, tag, note, nowUTC(),
		)
		if err != nil {
			return nil, err
		}
	}
	return s.GetTriage(ws, scope)
}
