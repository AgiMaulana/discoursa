package xsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

func TestAPIEnginePaginationAndLimit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if got := r.Header.Get("X-Csrf-Token"); got != "csrf-123" {
			t.Errorf("missing X-Csrf-Token header: got %q", got)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Errorf("missing Bearer auth header: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			fmt.Fprint(w, sampleTweetDetailJSON)
			return
		}
		fmt.Fprint(w, `{
			"data": {
				"threaded_conversation_with_injections_v2": {
					"instructions": [
						{
							"type": "TimelineAddEntries",
							"entries": [
								{
									"entryId": "tweet-300",
									"content": {
										"itemContent": {
											"tweet_results": {
												"result": {
													"rest_id": "300",
													"core": {"user_results": {"result": {"rest_id": "u4", "legacy": {"screen_name": "carol", "name": "Carol"}}}},
													"legacy": {"full_text": "Page 2 reply", "created_at": "Fri Dec 25 10:10:00 +0000 2026", "favorite_count": 7, "reply_count": 0, "in_reply_to_status_id_str": "100"}
												}
											}
										}
									}
								}
							]
						}
					]
				}
			}
		}`)
	}))
	defer srv.Close()

	eng := &APIEngine{
		Session: session.Info{Cookies: map[string]string{"auth_token": "tok", "ct0": "csrf-123"}},
		BaseURL: srv.URL,
		QueryID: "testqid",
		Client:  srv.Client(),
	}
	cfg := models.ScrapeConfig{
		PostURL:        "https://x.com/brand/status/100",
		Limit:          10,
		IncludeReplies: true,
		MaxRetries:     1,
	}
	target := Target{
		OriginalURL:  cfg.PostURL,
		CanonicalURL: cfg.PostURL,
		TweetID:      "100",
		AuthorHandle: "brand",
		Format:       "tweet",
	}

	res, err := eng.Scrape(context.Background(), target, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 API calls, got %d", calls)
	}
	if res.Platform != "x" || res.EngineUsed != "api" {
		t.Errorf("unexpected metadata: platform=%q engine=%q", res.Platform, res.EngineUsed)
	}
	if len(res.Comments) != 3 {
		t.Fatalf("expected 3 comments across 2 pages, got %d", len(res.Comments))
	}
}

func TestAPIEngineAuthAndRateLimitErrors(t *testing.T) {
	t.Run("401 returns AuthError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		eng := &APIEngine{
			Session: session.Info{Cookies: map[string]string{"auth_token": "bad", "ct0": "bad"}},
			BaseURL: srv.URL,
			QueryID: "qid",
			Client:  srv.Client(),
		}
		_, err := eng.Scrape(context.Background(), Target{TweetID: "100", CanonicalURL: "https://x.com/i/status/100"}, models.ScrapeConfig{Limit: 5}, nil)
		var authErr *AuthError
		if !errors.As(err, &authErr) {
			t.Fatalf("expected AuthError, got %T (%v)", err, err)
		}
	})

	t.Run("429 returns RateLimitError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "0")
			http.Error(w, "too many requests", http.StatusTooManyRequests)
		}))
		defer srv.Close()

		eng := &APIEngine{
			Session: session.Info{Cookies: map[string]string{"auth_token": "ok", "ct0": "ok"}},
			BaseURL: srv.URL,
			QueryID: "qid",
			Client:  srv.Client(),
		}
		_, err := eng.Scrape(context.Background(), Target{TweetID: "100", CanonicalURL: "https://x.com/i/status/100"}, models.ScrapeConfig{Limit: 5, MaxRetries: 0}, nil)
		var rateErr *RateLimitError
		if !errors.As(err, &rateErr) {
			t.Fatalf("expected RateLimitError, got %T (%v)", err, err)
		}
	})
}
