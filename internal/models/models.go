package models

import (
	"time"
)

// Platform identifies the social media source being scraped.
type Platform string

const (
	PlatformAuto      Platform = ""
	PlatformInstagram Platform = "instagram"
	PlatformYouTube   Platform = "youtube"
	PlatformX         Platform = "x"
	PlatformTikTok    Platform = "tiktok"
	PlatformThreads   Platform = "threads"
)

// EngineType selects which scraping engine to run.
type EngineType string

const (
	EngineAuto    EngineType = "auto"
	EngineAPI     EngineType = "api"
	EngineBrowser EngineType = "browser"
)

// ExportFormat represents a supported output format.
type ExportFormat string

const (
	FormatXLSX  ExportFormat = "xlsx"
	FormatCSV   ExportFormat = "csv"
	FormatJSON  ExportFormat = "json"
	FormatJSONL ExportFormat = "jsonl"
)

// Comment is a structured Instagram comment or reply.
type Comment struct {
	ID                 string `json:"id"`
	ParentID           string `json:"parent_id"`
	IsReply            bool   `json:"is_reply"`
	Username           string `json:"username"`
	FullName           string `json:"full_name"`
	UserID             string `json:"user_id"`
	IsVerified         bool   `json:"is_verified"`
	Text               string `json:"text"`
	CreatedAt          string `json:"created_at"`
	CreatedAtTimestamp int64  `json:"created_at_timestamp"`
	LikeCount          int    `json:"like_count"`
	ReplyCount         int    `json:"reply_count"`
	PostShortcode      string `json:"post_shortcode"`
	PostURL            string `json:"post_url"`
}

// FormatTimestamp converts a Unix timestamp in seconds to ISO-8601 UTC.
func FormatTimestamp(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

// ScrapeConfig controls how comments are scraped.
type ScrapeConfig struct {
	PostURL        string
	Platform       Platform // optional override; empty means auto-detect from URL
	Limit          int      // <= 0 means unlimited
	IncludeReplies bool
	Engine         EngineType
	SessionPath    string
	Headed         bool
	DelayMin       time.Duration
	DelayMax       time.Duration
	MaxRetries     int
	Concurrency    int
	Timeout        time.Duration
	Proxy          string
}

// DefaultScrapeConfig returns sensible defaults matching CLI flags.
func DefaultScrapeConfig(postURL string) ScrapeConfig {
	return ScrapeConfig{
		PostURL:     postURL,
		Limit:       100,
		Engine:      EngineAuto,
		DelayMin:    600 * time.Millisecond,
		DelayMax:    1400 * time.Millisecond,
		MaxRetries:  4,
		Concurrency: 3,
		Timeout:     30 * time.Second,
	}
}

// ProgressEvent reports real-time scraping progress for CLI and GUI consumers.
type ProgressEvent struct {
	ScrapedCount  int    `json:"scraped_count"`
	TotalReported int    `json:"total_reported,omitempty"`
	Stage         string `json:"stage,omitempty"`
	Message       string `json:"message,omitempty"`
}

// ProgressFunc is called as comments are collected.
type ProgressFunc func(event ProgressEvent)

// PostMetadata captures best-effort public Instagram post/Reel and creator metadata.
// Nullable numeric pointers distinguish an explicit 0 from unavailable/hidden values (nil).
type PostMetadata struct {
	Shortcode             string            `json:"shortcode,omitempty"`
	MediaID               string            `json:"media_id,omitempty"`
	OriginalURL           string            `json:"original_url,omitempty"`
	Format                string            `json:"format,omitempty"` // "post", "reel", "carousel", "tv", "unknown"
	AuthorUserID          string            `json:"author_user_id,omitempty"`
	AuthorHandle          string            `json:"author_handle,omitempty"`
	AuthorFullName        string            `json:"author_full_name,omitempty"`
	AuthorVerified        bool              `json:"author_verified,omitempty"`
	Caption               string            `json:"caption,omitempty"`
	Hashtags              []string          `json:"hashtags,omitempty"`
	PublishedAt           string            `json:"published_at,omitempty"`
	PublishedAtTimestamp  int64             `json:"published_at_timestamp,omitempty"`
	LikeCount             *int              `json:"like_count,omitempty"`
	CommentCount          *int              `json:"comment_count,omitempty"`
	ViewCount             *int              `json:"view_count,omitempty"`
	PlayCount             *int              `json:"play_count,omitempty"`
	CreatorFollowerCount  *int              `json:"creator_follower_count,omitempty"`
	CreatorFollowingCount *int              `json:"creator_following_count,omitempty"`
	CreatorMediaCount     *int              `json:"creator_media_count,omitempty"`
	CollectedAt           string            `json:"collected_at,omitempty"`
	Source                string            `json:"source,omitempty"` // "api", "browser", "manual", "import"
	FieldProvenance       map[string]string `json:"field_provenance,omitempty"`
}

// Metadata holds summary telemetry for a completed scrape run.
type Metadata struct {
	Platform           string        `json:"platform,omitempty"`
	PostURL            string        `json:"post_url"`
	OriginalURL        string        `json:"original_url,omitempty"`
	Shortcode          string        `json:"shortcode"`
	MediaID            string        `json:"media_id"`
	EngineUsed         string        `json:"engine_used"`
	RequestLimit       int           `json:"request_limit,omitempty"`
	IncludeReplies     bool          `json:"include_replies,omitempty"`
	StopReason         string        `json:"stop_reason,omitempty"`
	ScrapedCount       int           `json:"scraped_count"`
	ReplyCount         int           `json:"reply_count"`
	UniqueUsers        int           `json:"unique_users"`
	TotalReportedCount *int          `json:"total_reported_count"`
	ElapsedSeconds     float64       `json:"elapsed_seconds"`
	Warnings           []string      `json:"warnings"`
	PostMetadata       *PostMetadata `json:"post_metadata,omitempty"`
	CollectedAt        string        `json:"collected_at,omitempty"`
	SourceType         string        `json:"source_type,omitempty"`
}

// ScrapeResult contains scraped comments and run telemetry.
type ScrapeResult struct {
	Platform           string        `json:"platform,omitempty"`
	PostURL            string        `json:"post_url"`
	OriginalURL        string        `json:"original_url,omitempty"`
	Shortcode          string        `json:"shortcode"`
	MediaID            string        `json:"media_id"`
	EngineUsed         string        `json:"engine_used"`
	RequestLimit       int           `json:"request_limit,omitempty"`
	IncludeReplies     bool          `json:"include_replies,omitempty"`
	StopReason         string        `json:"stop_reason,omitempty"`
	Comments           []Comment     `json:"comments"`
	TotalReportedCount *int          `json:"total_reported_count,omitempty"`
	ElapsedSeconds     float64       `json:"elapsed_seconds"`
	Warnings           []string      `json:"warnings,omitempty"`
	PostMetadata       *PostMetadata `json:"post_metadata,omitempty"`
}

// Count returns total collected comments.
func (r *ScrapeResult) Count() int {
	return len(r.Comments)
}

// ReplyCount returns how many collected comments are threaded replies.
func (r *ScrapeResult) ReplyCount() int {
	n := 0
	for _, c := range r.Comments {
		if c.IsReply {
			n++
		}
	}
	return n
}

// UniqueUsers returns the number of distinct non-empty usernames.
func (r *ScrapeResult) UniqueUsers() int {
	seen := make(map[string]struct{}, len(r.Comments))
	for _, c := range r.Comments {
		if c.Username != "" {
			seen[c.Username] = struct{}{}
		}
	}
	return len(seen)
}

// TopComment returns the comment with the highest like count, or nil if empty.
func (r *ScrapeResult) TopComment() *Comment {
	if len(r.Comments) == 0 {
		return nil
	}
	best := &r.Comments[0]
	for i := 1; i < len(r.Comments); i++ {
		if r.Comments[i].LikeCount > best.LikeCount {
			best = &r.Comments[i]
		}
	}
	return best
}

// Metadata builds the structured summary for JSON/Excel export.
func (r *ScrapeResult) Metadata() Metadata {
	warnings := r.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	elapsed := float64(int(r.ElapsedSeconds*100+0.5)) / 100
	return Metadata{
		Platform:           r.Platform,
		PostURL:            r.PostURL,
		OriginalURL:        r.OriginalURL,
		Shortcode:          r.Shortcode,
		MediaID:            r.MediaID,
		EngineUsed:         r.EngineUsed,
		RequestLimit:       r.RequestLimit,
		IncludeReplies:     r.IncludeReplies,
		StopReason:         r.StopReason,
		ScrapedCount:       r.Count(),
		ReplyCount:         r.ReplyCount(),
		UniqueUsers:        r.UniqueUsers(),
		TotalReportedCount: r.TotalReportedCount,
		ElapsedSeconds:     elapsed,
		Warnings:           warnings,
		PostMetadata:       r.PostMetadata,
	}
}
