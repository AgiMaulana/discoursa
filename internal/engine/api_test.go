package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
	"github.com/AgiMaulana/discoursa/internal/shortcode"
)

func TestAPIEnginePaginationAndReplies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/12345/comments/":
			if r.URL.Query().Get("min_id") == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"comment_count": 3,
					"next_min_id":   "page2",
					"comments": []any{
						map[string]any{
							"pk":                  "c1",
							"text":                "First",
							"child_comment_count": 1,
							"user":                map[string]any{"username": "u1"},
						},
					},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"comment_count": 3,
					"comments": []any{
						map[string]any{
							"pk":   "c2",
							"text": "Second",
							"user": map[string]any{"username": "u2"},
						},
					},
				})
			}
		case "/12345/comments/c1/child_comments/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"child_comments": []any{
					map[string]any{
						"pk":   "r1",
						"text": "Reply to first",
						"user": map[string]any{"username": "u3"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := &APIEngine{
		Session: session.Info{Cookies: map[string]string{"sessionid": "tok"}},
		BaseURL: srv.URL,
		Client:  srv.Client(),
	}

	cfg := models.ScrapeConfig{
		Limit:          10,
		IncludeReplies: true,
		Concurrency:    2,
		MaxRetries:     1,
	}
	target := shortcode.Target{
		CanonicalURL: "https://www.instagram.com/p/TEST/",
		Shortcode:    "TEST",
		MediaID:      "12345",
	}

	res, err := eng.Scrape(context.Background(), target, cfg, nil)
	if err != nil {
		t.Fatalf("Scrape error: %v", err)
	}
	if res.Count() != 3 || res.ReplyCount() != 1 {
		t.Errorf("got count=%d replies=%d, want 3 and 1", res.Count(), res.ReplyCount())
	}
}

func TestAPIEngineAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	eng := &APIEngine{
		Session: session.Info{Cookies: map[string]string{"sessionid": "expired"}},
		BaseURL: srv.URL,
		Client:  srv.Client(),
	}

	_, err := eng.Scrape(context.Background(), shortcode.Target{MediaID: "1"}, models.ScrapeConfig{Limit: 10}, nil)
	var authErr *AuthenticationError
	if !errors.As(err, &authErr) {
		t.Fatalf("expected AuthenticationError, got %T: %v", err, err)
	}
}

func TestAPIEnginePostMetadataEnrichmentAndNonFatalFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/12345/info/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []any{
					map[string]any{
						"pk":           "12345",
						"code":         "REEL1",
						"product_type": "clips",
						"like_count":   450,
						"play_count":   12000,
						"caption":      map[string]any{"text": "Drop #GlowUp"},
						"user":         map[string]any{"pk": "77", "username": "creator_glow", "follower_count": 50000},
					},
				},
			})
		case "/12345/comments/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"comment_count": 1,
				"comments":      []any{map[string]any{"pk": "c1", "text": "Nice!", "user": map[string]any{"username": "fan1"}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := &APIEngine{
		Session: session.Info{Cookies: map[string]string{"sessionid": "tok"}},
		BaseURL: srv.URL,
		Client:  srv.Client(),
	}
	res, err := eng.Scrape(context.Background(), shortcode.Target{
		OriginalURL:  "https://www.instagram.com/reel/REEL1/",
		CanonicalURL: "https://www.instagram.com/p/REEL1/",
		Shortcode:    "REEL1",
		MediaID:      "12345",
		Format:       "reel",
	}, models.ScrapeConfig{Limit: 10}, nil)
	if err != nil {
		t.Fatalf("Scrape failed: %v", err)
	}
	if res.PostMetadata == nil || res.PostMetadata.AuthorHandle != "creator_glow" || res.PostMetadata.LikeCount == nil || *res.PostMetadata.LikeCount != 450 {
		t.Fatalf("expected enriched PostMetadata, got %+v", res.PostMetadata)
	}
	if res.StopReason != "completed" {
		t.Errorf("expected StopReason=completed, got %q", res.StopReason)
	}
}
