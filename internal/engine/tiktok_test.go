package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestSourceDetectionAndNormalization(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		platform     models.Platform
		wantPlatform models.Platform
		wantID       string
		wantAuthor   string
		wantFormat   string
		wantShort    bool
		wantErr      bool
	}{
		{
			name:         "tiktok standard video URL",
			raw:          "https://www.tiktok.com/@tiktok/video/7123456789012345678",
			wantPlatform: models.PlatformTikTok,
			wantID:       "7123456789012345678",
			wantAuthor:   "tiktok",
			wantFormat:   "video",
		},
		{
			name:         "tiktok photo URL",
			raw:          "https://tiktok.com/@creator.id/photo/7234567890123456789?is_from_webapp=1",
			wantPlatform: models.PlatformTikTok,
			wantID:       "7234567890123456789",
			wantAuthor:   "creator.id",
			wantFormat:   "photo",
		},
		{
			name:         "tiktok mobile URL",
			raw:          "https://m.tiktok.com/v/7345678901234567890.html",
			wantPlatform: models.PlatformTikTok,
			wantID:       "7345678901234567890",
			wantFormat:   "video",
		},
		{
			name:         "tiktok short vm link",
			raw:          "https://vm.tiktok.com/ZM8abc123/",
			wantPlatform: models.PlatformTikTok,
			wantID:       "ZM8abc123",
			wantFormat:   "video",
			wantShort:    true,
		},
		{
			name:         "tiktok short vt link",
			raw:          "https://vt.tiktok.com/ZS9xyz789/",
			wantPlatform: models.PlatformTikTok,
			wantID:       "ZS9xyz789",
			wantFormat:   "video",
			wantShort:    true,
		},
		{
			name:         "tiktok bare numeric ID with explicit platform",
			raw:          "7123456789012345678",
			platform:     models.PlatformTikTok,
			wantPlatform: models.PlatformTikTok,
			wantID:       "7123456789012345678",
			wantFormat:   "video",
		},
		{
			name:         "instagram URL routes to instagram",
			raw:          "https://www.instagram.com/reel/CxYz123AbCd/",
			wantPlatform: models.PlatformInstagram,
			wantID:       "CxYz123AbCd",
			wantFormat:   "reel",
		},
		{
			name:         "bare shortcode falls back to instagram",
			raw:          "CxYz123AbCd",
			wantPlatform: models.PlatformInstagram,
			wantID:       "CxYz123AbCd",
			wantFormat:   "unknown",
		},
		{
			name:     "unsupported explicit platform",
			raw:      "https://example.com/123",
			platform: models.Platform("myspace"),
			wantErr:  true,
		},
		{
			name:    "invalid tiktok path",
			raw:     "https://www.tiktok.com/@onlyprofile",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseTarget(tc.raw, tc.platform)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got target %+v", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if got.Platform != tc.wantPlatform {
				t.Errorf("Platform = %q, want %q", got.Platform, tc.wantPlatform)
			}
			if got.ID != tc.wantID {
				t.Errorf("ID = %q, want %q", got.ID, tc.wantID)
			}
			if tc.wantAuthor != "" {
				if gotAuthor := extractTikTokAuthorHandle(got.CanonicalURL); gotAuthor != tc.wantAuthor {
					t.Errorf("author handle = %q, want %q", gotAuthor, tc.wantAuthor)
				}
			}
			if got.Format != tc.wantFormat {
				t.Errorf("Format = %q, want %q", got.Format, tc.wantFormat)
			}
			if gotShort := isTikTokShortURL(got.CanonicalURL); gotShort != tc.wantShort {
				t.Errorf("isTikTokShortURL = %v, want %v", gotShort, tc.wantShort)
			}
		})
	}
}

func TestParseTikTokCommentsPayload(t *testing.T) {
	payload := map[string]any{
		"status_code": 0,
		"total":       float64(42),
		"has_more":    float64(1),
		"cursor":      float64(20),
		"comments": []any{
			map[string]any{
				"cid":                 "7001",
				"reply_id":            "0",
				"text":                "Mantap banget!",
				"create_time":         float64(1700000000),
				"digg_count":          float64(15),
				"reply_comment_total": float64(2),
				"user": map[string]any{
					"uid":           "u1",
					"unique_id":     "budi_id",
					"nickname":      "Budi Santoso",
					"custom_verify": "Verified creator",
				},
				"reply_comment": []any{
					map[string]any{
						"cid":         "7001_r1",
						"reply_id":    "7001",
						"text":        "Setuju kak",
						"create_time": float64(1700000100),
						"digg_count":  float64(3),
						"user": map[string]any{
							"uid":       "u2",
							"unique_id": "siti_id",
							"nickname":  "Siti",
						},
					},
				},
			},
			map[string]any{
				"cid":  "7002",
				"text": "Berapa harganya?",
			},
		},
	}

	page := parseTikTokCommentsPayload(payload, "7123456789012345678", "https://www.tiktok.com/@creator/video/7123456789012345678", "", true)
	if !page.HasNextPage {
		t.Fatalf("expected HasNextPage = true")
	}
	if page.NextCursor != "20" {
		t.Fatalf("NextCursor = %q, want %q", page.NextCursor, "20")
	}
	if page.TotalCount == nil || *page.TotalCount != 42 {
		t.Fatalf("TotalCount = %v, want 42", page.TotalCount)
	}
	if len(page.Comments) != 3 {
		t.Fatalf("got %d comments, want 3 (2 top-level + 1 preview reply)", len(page.Comments))
	}

	first := page.Comments[0]
	if first.ID != "7001" || first.Username != "budi_id" || first.FullName != "Budi Santoso" || !first.IsVerified {
		t.Errorf("unexpected first comment: %+v", first)
	}
	if first.LikeCount != 15 || first.ReplyCount != 2 || first.IsReply {
		t.Errorf("unexpected first comment counts/reply flag: %+v", first)
	}

	reply := page.Comments[1]
	if !reply.IsReply || reply.ParentID != "7001" || reply.ID != "7001_r1" {
		t.Errorf("unexpected preview reply: %+v", reply)
	}
}

func TestExtractTikTokPostMetadata(t *testing.T) {
	rehydration := map[string]any{
		"__DEFAULT_SCOPE__": map[string]any{
			"webapp.video-detail": map[string]any{
				"itemInfo": map[string]any{
					"itemStruct": map[string]any{
						"id":         "7123456789012345678",
						"desc":       "Review produk baru #skincare",
						"createTime": "1700000000",
						"author": map[string]any{
							"id":       "99",
							"uniqueId": "brand_official",
							"nickname": "Brand Official",
							"verified": true,
						},
						"stats": map[string]any{
							"diggCount":    float64(1200),
							"commentCount": float64(85),
							"playCount":    float64(50000),
						},
						"challenges": []any{
							map[string]any{"title": "skincare"},
						},
					},
				},
			},
		},
	}

	meta := extractTikTokPostMetadata(rehydration, "7123456789012345678", "https://www.tiktok.com/@brand_official/video/7123456789012345678", "browser")
	if meta == nil {
		t.Fatalf("expected non-nil metadata")
	}
	if meta.AuthorHandle != "brand_official" || !meta.AuthorVerified {
		t.Errorf("unexpected author: %+v", meta)
	}
	if meta.LikeCount == nil || *meta.LikeCount != 1200 {
		t.Errorf("LikeCount = %v, want 1200", meta.LikeCount)
	}
	if meta.CommentCount == nil || *meta.CommentCount != 85 {
		t.Errorf("CommentCount = %v, want 85", meta.CommentCount)
	}
	if meta.PlayCount == nil || *meta.PlayCount != 50000 {
		t.Errorf("PlayCount = %v, want 50000", meta.PlayCount)
	}
	if len(meta.Hashtags) != 1 || meta.Hashtags[0] != "#skincare" {
		t.Errorf("Hashtags = %v, want [#skincare]", meta.Hashtags)
	}
}

func TestTikTokAPIEnginePaginationAndReplies(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/list/", func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		w.Header().Set("Content-Type", "application/json")
		if cursor == "0" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": 0,
				"total":       3,
				"has_more":    1,
				"cursor":      "1",
				"comments": []any{
					map[string]any{
						"cid":                 "c1",
						"text":                "First",
						"reply_comment_total": 1,
						"user":                map[string]any{"unique_id": "alice"},
					},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status_code": 0,
			"total":       3,
			"has_more":    0,
			"cursor":      "2",
			"comments": []any{
				map[string]any{
					"cid":  "c2",
					"text": "Second",
					"user": map[string]any{"unique_id": "bob"},
				},
			},
		})
	})
	mux.HandleFunc("/list/reply/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("comment_id") != "c1" {
			t.Errorf("unexpected comment_id: %s", r.URL.Query().Get("comment_id"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status_code": 0,
			"has_more":    0,
			"comments": []any{
				map[string]any{
					"cid":      "r1",
					"reply_id": "c1",
					"text":     "Reply to first",
					"user":     map[string]any{"unique_id": "carol"},
				},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	eng := &TikTokAPIEngine{
		BaseURL: srv.URL,
		Client:  srv.Client(),
	}
	target := Target{
		Platform:     models.PlatformTikTok,
		OriginalURL:  "https://www.tiktok.com/@creator/video/7123456789012345678",
		CanonicalURL: "https://www.tiktok.com/@creator/video/7123456789012345678",
		ID:           "7123456789012345678",
		MediaID:      "7123456789012345678",
		Format:       "video",
	}
	cfg := models.ScrapeConfig{
		Limit:          10,
		IncludeReplies: true,
		MaxRetries:     1,
		Concurrency:    2,
	}

	res, err := eng.Scrape(context.Background(), target, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Platform != "tiktok" {
		t.Errorf("Platform = %q, want tiktok", res.Platform)
	}
	if res.EngineUsed != "api" {
		t.Errorf("EngineUsed = %q, want api", res.EngineUsed)
	}
	if len(res.Comments) != 3 {
		t.Fatalf("got %d comments, want 3", len(res.Comments))
	}
	if res.ReplyCount() != 1 {
		t.Errorf("ReplyCount = %d, want 1", res.ReplyCount())
	}
}

func TestTikTokAPIEngineErrors(t *testing.T) {
	t.Run("empty body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		eng := &TikTokAPIEngine{BaseURL: srv.URL, Client: srv.Client()}
		_, err := eng.Scrape(context.Background(), Target{ID: "1", MediaID: "1"}, models.ScrapeConfig{Limit: 5, MaxRetries: 0}, nil)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "empty") {
			t.Fatalf("expected empty response error, got %v", err)
		}
	})

	t.Run("status_code non-zero", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status_code": 10000, "status_msg": "captcha required"}`))
		}))
		defer srv.Close()

		eng := &TikTokAPIEngine{BaseURL: srv.URL, Client: srv.Client()}
		_, err := eng.Scrape(context.Background(), Target{ID: "1", MediaID: "1"}, models.ScrapeConfig{Limit: 5, MaxRetries: 0}, nil)
		if err == nil || !strings.Contains(err.Error(), "captcha required") {
			t.Fatalf("expected status_msg error, got %v", err)
		}
	})

	t.Run("429 rate limit", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		eng := &TikTokAPIEngine{BaseURL: srv.URL, Client: srv.Client()}
		_, err := eng.Scrape(context.Background(), Target{ID: "1", MediaID: "1"}, models.ScrapeConfig{Limit: 5, MaxRetries: 0, Timeout: 5 * time.Second}, nil)
		var rateErr *RateLimitError
		if !errors.As(err, &rateErr) {
			t.Fatalf("expected RateLimitError, got %T: %v", err, err)
		}
		if hits.Load() != 1 {
			t.Errorf("expected 1 hit with MaxRetries=0, got %d", hits.Load())
		}
	})
}

func TestResolveTikTokShortURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://www.tiktok.com/@tiktok/video/7123456789012345678?foo=bar", http.StatusFound)
	}))
	defer srv.Close()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resolved, err := resolveTikTokShortURL(context.Background(), client, srv.URL+"/short")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resolved.Platform != models.PlatformTikTok || resolved.ID != "7123456789012345678" || extractTikTokAuthorHandle(resolved.CanonicalURL) != "tiktok" {
		t.Fatalf("unexpected resolved target: %+v", resolved)
	}
	if isTikTokShortURL(resolved.CanonicalURL) {
		t.Fatalf("expected non-short URL after redirect resolution")
	}
}

func TestTikTokAPIEngineInterleavesRepliesAndReplyToReply(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/list/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "0" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": 0,
				"total":       5,
				"has_more":    1,
				"cursor":      "2",
				"comments": []any{
					map[string]any{"cid": "c1", "text": "Top 1", "reply_comment_total": 2, "user": map[string]any{"unique_id": "a"}},
					map[string]any{"cid": "c2", "text": "Top 2", "reply_comment_total": 0, "user": map[string]any{"unique_id": "b"}},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status_code": 0,
			"total":       5,
			"has_more":    0,
			"cursor":      "3",
			"comments": []any{
				map[string]any{"cid": "c3", "text": "Top 3", "user": map[string]any{"unique_id": "c"}},
			},
		})
	})
	mux.HandleFunc("/list/reply/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status_code": 0,
			"has_more":    0,
			"comments": []any{
				map[string]any{"cid": "r1", "reply_id": "c1", "reply_to_reply_id": "0", "text": "Reply 1", "user": map[string]any{"unique_id": "d"}},
				map[string]any{"cid": "r2", "reply_id": "c1", "reply_to_reply_id": "r1", "text": "Reply to reply", "user": map[string]any{"unique_id": "e"}},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	eng := &TikTokAPIEngine{BaseURL: srv.URL, Client: srv.Client()}
	res, err := eng.Scrape(context.Background(), Target{
		Platform:     models.PlatformTikTok,
		ID:           "7123456789012345678",
		MediaID:      "7123456789012345678",
		CanonicalURL: "https://www.tiktok.com/@creator/video/7123456789012345678",
	}, models.ScrapeConfig{
		Limit:          4,
		IncludeReplies: true,
		Concurrency:    1,
		MaxRetries:     0,
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Count() != 4 || res.ReplyCount() != 2 {
		t.Fatalf("got count=%d replies=%d, want 4 and 2", res.Count(), res.ReplyCount())
	}
	for _, c := range res.Comments {
		if c.ID == "r2" && (!c.IsReply || c.ParentID != "r1") {
			t.Errorf("expected r2 to have ParentID=r1 IsReply=true, got %+v", c)
		}
	}
}
