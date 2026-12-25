package importer

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/shortcode"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// CommentColumnMap maps logical comment fields to spreadsheet column headers.
type CommentColumnMap struct {
	ID            string `json:"id,omitempty"`
	ParentID      string `json:"parent_id,omitempty"`
	IsReply       string `json:"is_reply,omitempty"`
	Username      string `json:"username,omitempty"`
	FullName      string `json:"full_name,omitempty"`
	UserID        string `json:"user_id,omitempty"`
	IsVerified    string `json:"is_verified,omitempty"`
	Text          string `json:"text,omitempty"`
	CreatedAt     string `json:"created_at,omitempty"`
	LikeCount     string `json:"like_count,omitempty"`
	ReplyCount    string `json:"reply_count,omitempty"`
	PostShortcode string `json:"post_shortcode,omitempty"`
	PostURL       string `json:"post_url,omitempty"`
}

// CommentImportOptions controls preview and commit behavior for imported comment files.
type CommentImportOptions struct {
	WorkspaceID      string           `json:"workspace_id"`
	CampaignID       string           `json:"campaign_id,omitempty"`
	Label            string           `json:"label,omitempty"`
	SourcePlatform   string           `json:"source_platform,omitempty"` // "auto", "instagram", "tiktok", "youtube", "shopee", "tokopedia", "whatsapp", "generic"
	DefaultShortcode string           `json:"default_shortcode,omitempty"`
	CreatorLabel     string           `json:"creator_label,omitempty"`
	ProductTag       string           `json:"product_tag,omitempty"`
	Timezone         string           `json:"timezone,omitempty"` // Used for naive date strings, defaults to UTC
	ColumnMap        CommentColumnMap `json:"column_map,omitempty"`
	AllowDuplicate   bool             `json:"allow_duplicate,omitempty"`
}

// RowIssue describes a skipped, duplicate, or invalid row encountered during import.
type RowIssue struct {
	Row    int    `json:"row"`
	Status string `json:"status"` // "invalid", "skipped", "duplicate", "warning"
	Reason string `json:"reason"`
}

// CommentImportPreview summarizes validation results before committing to SQLite.
type CommentImportPreview struct {
	SourceFile        string           `json:"source_file"`
	SourceFormat      string           `json:"source_format"`
	DetectedPlatform  string           `json:"detected_platform,omitempty"`
	SourceFingerprint string           `json:"source_fingerprint"`
	AlreadyImported   bool             `json:"already_imported"`
	ExistingSnapID    string           `json:"existing_snapshot_id,omitempty"`
	Headers           []string         `json:"headers,omitempty"`
	SuggestedMap      CommentColumnMap `json:"suggested_map"`
	TotalRows         int              `json:"total_rows"`
	AcceptedRows      int              `json:"accepted_rows"`
	SkippedRows       int              `json:"skipped_rows"`
	DuplicateRows     int              `json:"duplicate_rows"`
	InvalidRows       int              `json:"invalid_rows"`
	MissingIDCount    int              `json:"missing_id_count"`
	MissingUserIDCnt  int              `json:"missing_user_id_count"`
	UnknownDateCount  int              `json:"unknown_date_count"`
	Warnings          []string         `json:"warnings,omitempty"`
	Issues            []RowIssue       `json:"issues,omitempty"`
	SampleComments    []models.Comment `json:"sample_comments,omitempty"`
	acceptedComments  []models.Comment
}

// CommentImportCommitResult returns the persisted snapshot and preview summary.
type CommentImportCommitResult struct {
	Preview      CommentImportPreview `json:"preview"`
	Snapshot     *store.Snapshot      `json:"snapshot,omitempty"`
	Dataset      *store.Dataset       `json:"dataset,omitempty"`
	Deduplicated bool                 `json:"deduplicated"`
}

func fileSHA256(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func loadLocation(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if tz == "" || strings.EqualFold(tz, "UTC") {
		return time.UTC
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	return time.UTC
}

var dateLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"02/01/2006 15:04:05",
	"02/01/2006 15:04",
	"02/01/2006",
	"01/02/2006 15:04:05",
	"01/02/2006",
	"2 Jan 2006 15:04",
	"Jan 2, 2006",
}

// NormalizeDate parses common timestamp strings or Unix epoch numbers into RFC3339 UTC + unix seconds.
func NormalizeDate(raw string, loc *time.Location) (string, int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, false
	}
	if loc == nil {
		loc = time.UTC
	}
	// Check numeric unix seconds or milliseconds
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 946684800 {
		if n > 1e12 {
			n = n / 1000
		}
		return time.Unix(n, 0).UTC().Format(time.RFC3339), n, true
	}
	for _, layout := range dateLayouts {
		var t time.Time
		var err error
		if strings.Contains(layout, "Z07") {
			t, err = time.Parse(layout, s)
		} else {
			t, err = time.ParseInLocation(layout, s, loc)
		}
		if err == nil {
			utc := t.UTC()
			return utc.Format(time.RFC3339), utc.Unix(), true
		}
	}
	return "", 0, false
}

func detectPlatformFromHeaders(headers []string, requested string) string {
	req := strings.ToLower(strings.TrimSpace(requested))
	if req != "" && req != "auto" {
		return req
	}
	joined := " " + strings.ToLower(strings.Join(headers, " ")) + " "
	switch {
	case strings.Contains(joined, "digg_count") || strings.Contains(joined, "aweme_id") || strings.Contains(joined, "unique_id") || strings.Contains(joined, "tiktok"):
		return "tiktok"
	case strings.Contains(joined, "author_display_name") || strings.Contains(joined, "text_display") || strings.Contains(joined, "youtube") || strings.Contains(joined, "channel_id"):
		return "youtube"
	case strings.Contains(joined, "shopee") || strings.Contains(joined, "order_sn") || strings.Contains(joined, "buyer_username"):
		return "shopee"
	case strings.Contains(joined, "tokopedia") || strings.Contains(joined, "tokped") || strings.Contains(joined, "ulasan"):
		return "tokopedia"
	case strings.Contains(joined, "whatsapp") || strings.Contains(joined, "sender") && strings.Contains(joined, "pesan"):
		return "whatsapp"
	case strings.Contains(joined, "tweet_id") || strings.Contains(joined, "in_reply_to_status_id") || strings.Contains(joined, "twitter") || strings.Contains(joined, "retweet_count"):
		return "x"
	case strings.Contains(joined, "shortcode") || strings.Contains(joined, "post_shortcode") || strings.Contains(joined, "instagram"):
		return "instagram"
	default:
		return "instagram"
	}
}

func autoDetectCommentMap(headers []string) CommentColumnMap {
	norm := make(map[string]string, len(headers))
	for _, h := range headers {
		clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "\ufeff")
		norm[clean] = h
	}
	pick := func(candidates ...string) string {
		for _, c := range candidates {
			if orig, ok := norm[c]; ok {
				return orig
			}
		}
		return ""
	}
	return CommentColumnMap{
		ID:            pick("id", "comment_id", "comment id", "pk", "cid", "review_id", "order_sn"),
		ParentID:      pick("parent_id", "parent id", "parent_comment_id", "reply_id"),
		IsReply:       pick("is_reply", "reply", "is reply"),
		Username:      pick("username", "handle", "user", "author", "commenter", "account", "unique_id", "author_display_name", "buyer_username", "reviewer", "sender"),
		FullName:      pick("full_name", "full name", "name", "display_name", "nickname", "buyer_name"),
		UserID:        pick("user_id", "user id", "owner_id", "author_id", "author_channel_id", "uid"),
		IsVerified:    pick("is_verified", "verified", "is verified"),
		Text:          pick("text", "comment", "comment_text", "comment text", "body", "message", "content", "text_display", "text_original", "review", "review_text", "ulasan", "komentar", "pesan"),
		CreatedAt:     pick("created_at", "created at", "timestamp", "date", "posted_at", "time", "create_time", "published_at", "review_date", "tanggal"),
		LikeCount:     pick("like_count", "likes", "like count", "comment_likes", "digg_count", "helpful_count"),
		ReplyCount:    pick("reply_count", "replies", "reply count", "reply_comment_total"),
		PostShortcode: pick("post_shortcode", "shortcode", "post_id", "post code", "video_id", "aweme_id", "item_id", "product_id", "product_name"),
		PostURL:       pick("post_url", "url", "post url", "permalink", "link", "video_url", "product_url"),
	}
}

func mergeCommentMap(suggested, override CommentColumnMap) CommentColumnMap {
	m := suggested
	if override.ID != "" {
		m.ID = override.ID
	}
	if override.ParentID != "" {
		m.ParentID = override.ParentID
	}
	if override.IsReply != "" {
		m.IsReply = override.IsReply
	}
	if override.Username != "" {
		m.Username = override.Username
	}
	if override.FullName != "" {
		m.FullName = override.FullName
	}
	if override.UserID != "" {
		m.UserID = override.UserID
	}
	if override.IsVerified != "" {
		m.IsVerified = override.IsVerified
	}
	if override.Text != "" {
		m.Text = override.Text
	}
	if override.CreatedAt != "" {
		m.CreatedAt = override.CreatedAt
	}
	if override.LikeCount != "" {
		m.LikeCount = override.LikeCount
	}
	if override.ReplyCount != "" {
		m.ReplyCount = override.ReplyCount
	}
	if override.PostShortcode != "" {
		m.PostShortcode = override.PostShortcode
	}
	if override.PostURL != "" {
		m.PostURL = override.PostURL
	}
	return m
}

func readTabularFile(path string) ([]string, [][]string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, err
		}
		defer f.Close()
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		rows, err := r.ReadAll()
		if err != nil {
			return nil, nil, err
		}
		if len(rows) == 0 {
			return nil, nil, errors.New("CSV file is empty")
		}
		headers := make([]string, len(rows[0]))
		for i, h := range rows[0] {
			headers[i] = strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")
		}
		return headers, rows[1:], nil

	case ".xlsx":
		wb, err := excelize.OpenFile(path)
		if err != nil {
			return nil, nil, err
		}
		defer wb.Close()
		sheet := "Comments"
		if idx, _ := wb.GetSheetIndex(sheet); idx < 0 {
			if idx2, _ := wb.GetSheetIndex("All Comments"); idx2 >= 0 {
				sheet = "All Comments"
			} else {
				sheet = wb.GetSheetName(0)
			}
		}
		rows, err := wb.GetRows(sheet)
		if err != nil {
			return nil, nil, err
		}
		if len(rows) == 0 {
			return nil, nil, errors.New("XLSX sheet is empty")
		}
		headers := make([]string, len(rows[0]))
		for i, h := range rows[0] {
			headers[i] = strings.TrimSpace(h)
		}
		return headers, rows[1:], nil
	default:
		return nil, nil, fmt.Errorf("not a tabular file: %s", ext)
	}
}

func parseFlexibleInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, true
	}
	s = strings.ReplaceAll(s, ",", "")
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f), true
	}
	return 0, false
}

// PreviewCommentImport parses, maps, and validates a comment file without persisting anything.
func PreviewCommentImport(st *store.Store, path string, opts CommentImportOptions) (CommentImportPreview, error) {
	ext := strings.ToLower(filepath.Ext(path))
	fp, err := fileSHA256(path)
	if err != nil {
		return CommentImportPreview{}, fmt.Errorf("read import file: %w", err)
	}

	preview := CommentImportPreview{
		SourceFile:        filepath.Base(path),
		SourceFormat:      strings.TrimPrefix(ext, "."),
		SourceFingerprint: fp,
	}

	if st != nil {
		if existing, _ := st.FindSnapshotByFingerprint(opts.WorkspaceID, fp); existing != nil {
			preview.AlreadyImported = true
			preview.ExistingSnapID = existing.ID
			preview.Warnings = append(preview.Warnings, fmt.Sprintf("File fingerprint matches existing snapshot %q (%s); re-importing will reuse it unless duplicates are allowed.", existing.Label, existing.ID))
		}
	}

	loc := loadLocation(opts.Timezone)
	defaultSC := strings.TrimSpace(opts.DefaultShortcode)
	if defaultSC != "" {
		if target, nerr := shortcode.Normalize(defaultSC); nerr == nil {
			defaultSC = target.Shortcode
		}
	}

	var rawComments []models.Comment
	switch ext {
	case ".json", ".jsonl":
		loaded, _, lerr := insights.LoadCommentsFromFile(path)
		if lerr != nil {
			return preview, lerr
		}
		rawComments = loaded
		preview.TotalRows = len(loaded)

	case ".csv", ".xlsx":
		headers, rows, terr := readTabularFile(path)
		if terr != nil {
			return preview, terr
		}
		preview.Headers = headers
		preview.DetectedPlatform = detectPlatformFromHeaders(headers, opts.SourcePlatform)
		suggested := autoDetectCommentMap(headers)
		effMap := mergeCommentMap(suggested, opts.ColumnMap)
		preview.SuggestedMap = effMap

		if effMap.Text == "" {
			return preview, errors.New("could not find a comment text column; map a column to 'text' before importing")
		}

		colIdx := make(map[string]int, len(headers))
		for i, h := range headers {
			colIdx[h] = i
		}
		getCol := func(row []string, header string) string {
			if header == "" {
				return ""
			}
			idx, ok := colIdx[header]
			if !ok || idx >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[idx])
		}

		preview.TotalRows = len(rows)
		for i, row := range rows {
			rowNum := i + 2
			text := getCol(row, effMap.Text)
			if text == "" {
				preview.InvalidRows++
				preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: "empty comment text"})
				continue
			}

			likes, okLikes := parseFlexibleInt(getCol(row, effMap.LikeCount))
			if !okLikes || likes < 0 {
				preview.InvalidRows++
				preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: fmt.Sprintf("invalid like_count %q", getCol(row, effMap.LikeCount))})
				continue
			}
			replies, okRep := parseFlexibleInt(getCol(row, effMap.ReplyCount))
			if !okRep || replies < 0 {
				replies = 0
			}

			isReplyRaw := strings.ToLower(getCol(row, effMap.IsReply))
			isReply := isReplyRaw == "true" || isReplyRaw == "1" || isReplyRaw == "yes"
			isVerRaw := strings.ToLower(getCol(row, effMap.IsVerified))
			isVer := isVerRaw == "true" || isVerRaw == "1" || isVerRaw == "yes"

			rawComments = append(rawComments, models.Comment{
				ID:            getCol(row, effMap.ID),
				ParentID:      getCol(row, effMap.ParentID),
				IsReply:       isReply || getCol(row, effMap.ParentID) != "",
				Username:      strings.TrimPrefix(getCol(row, effMap.Username), "@"),
				FullName:      getCol(row, effMap.FullName),
				UserID:        getCol(row, effMap.UserID),
				IsVerified:    isVer,
				Text:          text,
				CreatedAt:     getCol(row, effMap.CreatedAt),
				LikeCount:     likes,
				ReplyCount:    replies,
				PostShortcode: getCol(row, effMap.PostShortcode),
				PostURL:       getCol(row, effMap.PostURL),
			})
		}

	default:
		return preview, fmt.Errorf("unsupported file format %q (expected .xlsx, .csv, .json, or .jsonl)", ext)
	}

	// Normalize, deduplicate by explicit ID (never merging distinct rows by text alone), and assign synthetic IDs when absent.
	seenIDs := make(map[string]bool, len(rawComments))
	accepted := make([]models.Comment, 0, len(rawComments))
	fpShort := fp
	if len(fpShort) > 10 {
		fpShort = fpShort[:10]
	}

	for idx, c := range rawComments {
		rowNum := idx + 2
		c.Text = strings.TrimSpace(c.Text)
		if c.Text == "" {
			preview.InvalidRows++
			preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "invalid", Reason: "empty comment text"})
			continue
		}

		c.ID = strings.TrimSpace(c.ID)
		if c.ID == "" {
			// Generate deterministic import-local identity; never collapse distinct rows by text alone.
			c.ID = fmt.Sprintf("imp_%s_%d", fpShort, idx+1)
			preview.MissingIDCount++
		} else {
			if seenIDs[c.ID] {
				preview.DuplicateRows++
				preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "duplicate", Reason: fmt.Sprintf("duplicate comment ID %q", c.ID)})
				continue
			}
			seenIDs[c.ID] = true
		}

		if strings.TrimSpace(c.UserID) == "" {
			preview.MissingUserIDCnt++
		}

		if c.CreatedAtTimestamp <= 0 && strings.TrimSpace(c.CreatedAt) != "" {
			norm, ts, ok := NormalizeDate(c.CreatedAt, loc)
			if ok {
				c.CreatedAt = norm
				c.CreatedAtTimestamp = ts
			} else {
				preview.UnknownDateCount++
				preview.Issues = append(preview.Issues, RowIssue{Row: rowNum, Status: "warning", Reason: fmt.Sprintf("unrecognized date %q kept as unknown", c.CreatedAt)})
				c.CreatedAt = ""
			}
		} else if c.CreatedAtTimestamp > 0 && c.CreatedAt == "" {
			c.CreatedAt = models.FormatTimestamp(c.CreatedAtTimestamp)
		}

		// Resolve post shortcode from PostURL or default
		if strings.TrimSpace(c.PostShortcode) == "" && strings.TrimSpace(c.PostURL) != "" {
			if target, nerr := shortcode.Normalize(c.PostURL); nerr == nil {
				c.PostShortcode = target.Shortcode
				c.PostURL = target.CanonicalURL
			}
		}
		if strings.TrimSpace(c.PostShortcode) == "" && defaultSC != "" {
			c.PostShortcode = defaultSC
		}
		if strings.TrimSpace(c.PostURL) == "" && c.PostShortcode != "" {
			c.PostURL = fmt.Sprintf("https://www.instagram.com/p/%s/", c.PostShortcode)
		}

		accepted = append(accepted, c)
	}

	preview.AcceptedRows = len(accepted)
	preview.SkippedRows = preview.InvalidRows + preview.DuplicateRows
	if preview.MissingIDCount > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("%d row(s) lacked comment IDs and received import-local synthetic IDs (cross-snapshot diffing limited).", preview.MissingIDCount))
	}
	if preview.MissingUserIDCnt > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("%d row(s) lacked user IDs; audience matching will use normalized handles when available.", preview.MissingUserIDCnt))
	}
	if preview.UnknownDateCount > 0 {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf("%d row(s) had unrecognized dates and were stored with blank timestamps.", preview.UnknownDateCount))
	}

	sampleLimit := 10
	if len(accepted) < sampleLimit {
		sampleLimit = len(accepted)
	}
	preview.SampleComments = accepted[:sampleLimit]
	preview.acceptedComments = accepted
	return preview, nil
}

// CommitCommentImport validates and persists an imported comment file as a snapshot (and optional post/campaign mapping).
func CommitCommentImport(st *store.Store, path string, opts CommentImportOptions) (CommentImportCommitResult, error) {
	if st == nil {
		return CommentImportCommitResult{}, errors.New("store is required")
	}
	preview, err := PreviewCommentImport(st, path, opts)
	if err != nil {
		return CommentImportCommitResult{Preview: preview}, err
	}
	if preview.AlreadyImported && !opts.AllowDuplicate && preview.ExistingSnapID != "" {
		existing, gerr := st.GetSnapshot(opts.WorkspaceID, preview.ExistingSnapID)
		if gerr == nil {
			return CommentImportCommitResult{
				Preview:      preview,
				Snapshot:     existing,
				Deduplicated: true,
			}, nil
		}
	}
	if preview.AcceptedRows == 0 {
		return CommentImportCommitResult{Preview: preview}, errors.New("no valid comments found to import")
	}

	// Determine primary shortcode & ensure post rows exist
	postCounts := map[string]int{}
	for _, c := range preview.acceptedComments {
		sc := c.PostShortcode
		if sc == "" {
			sc = "IMPORTED"
		}
		postCounts[sc]++
	}
	primarySC := strings.TrimSpace(opts.DefaultShortcode)
	if primarySC == "" {
		bestCount := -1
		for sc, cnt := range postCounts {
			if cnt > bestCount {
				bestCount = cnt
				primarySC = sc
			}
		}
	}
	if primarySC == "" {
		primarySC = "IMPORTED"
	}

	kind := "post"
	if len(postCounts) > 1 {
		kind = "campaign"
	}

	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}

	platform := detectPlatformFromHeaders(preview.Headers, opts.SourcePlatform)
	preview.DetectedPlatform = platform

	// Upsert posts and optional campaign associations
	var primaryPostID string
	for sc := range postCounts {
		canonURL := fmt.Sprintf("https://www.instagram.com/p/%s/", sc)
		switch platform {
		case "tiktok":
			canonURL = fmt.Sprintf("https://www.tiktok.com/@creator/video/%s", sc)
		case "youtube":
			canonURL = fmt.Sprintf("https://www.youtube.com/watch?v=%s", sc)
		case "shopee", "tokopedia", "whatsapp", "generic":
			canonURL = fmt.Sprintf("https://%s.local/item/%s", platform, sc)
		}
		p, perr := st.UpsertPost(store.Post{
			WorkspaceID:  opts.WorkspaceID,
			Shortcode:    sc,
			CanonicalURL: canonURL,
			AuthorHandle: strings.TrimPrefix(strings.TrimSpace(opts.CreatorLabel), "@"),
			FieldProvenance: map[string]string{
				"source":   "import",
				"platform": platform,
			},
		})
		if perr == nil && p != nil {
			if sc == primarySC {
				primaryPostID = p.ID
			}
			if strings.TrimSpace(opts.CampaignID) != "" {
				_, _ = st.SaveCampaignPost(store.CampaignPost{
					WorkspaceID:  opts.WorkspaceID,
					CampaignID:   opts.CampaignID,
					PostID:       p.ID,
					Shortcode:    sc,
					CreatorLabel: opts.CreatorLabel,
					ProductTag:   opts.ProductTag,
				})
			}
		}
	}

	snap, err := st.SaveSnapshotWithComments(store.Snapshot{
		WorkspaceID:       opts.WorkspaceID,
		CampaignID:        opts.CampaignID,
		PostID:            primaryPostID,
		Shortcode:         primarySC,
		Kind:              kind,
		Label:             label,
		SourceType:        "import",
		SourceFingerprint: preview.SourceFingerprint,
		SourceFile:        filepath.Base(path),
		Status:            "ok",
		StopReason:        "imported",
		Warnings:          preview.Warnings,
		FieldProvenance: map[string]string{
			"comments": "import",
			"platform": platform,
		},
	}, preview.acceptedComments)
	if err != nil {
		return CommentImportCommitResult{Preview: preview}, err
	}

	ds, _ := st.SaveDataset(store.Dataset{
		WorkspaceID: opts.WorkspaceID,
		CampaignID:  opts.CampaignID,
		Name:        label,
		Description: fmt.Sprintf("Imported from %s (%d accepted rows)", filepath.Base(path), preview.AcceptedRows),
		SnapshotIDs: []string{snap.ID},
		Provenance:  "import",
	})

	return CommentImportCommitResult{
		Preview:  preview,
		Snapshot: snap,
		Dataset:  ds,
	}, nil
}
