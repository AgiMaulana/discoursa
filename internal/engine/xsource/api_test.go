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

func TestAPIEngineFollowsShowMoreReplyCursors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		vars := r.URL.Query().Get("variables")
		switch {
		case strings.Contains(vars, "SHOW_MORE_NESTED"):
			fmt.Fprint(w, `{
				"data": {
					"threaded_conversation_with_injections_v2": {
						"instructions": [{
							"type": "TimelineAddToModule",
							"moduleItems": [{
								"entryId": "conversationthread-200-tweet-202",
								"item": {
									"itemContent": {
										"tweet_results": {
											"result": {
												"rest_id": "202",
												"core": {"user_results": {"result": {"rest_id": "u5", "legacy": {"screen_name": "dave", "name": "Dave"}}}},
												"legacy": {"full_text": "Hidden nested reply", "created_at": "Fri Dec 25 10:15:00 +0000 2026", "favorite_count": 3, "reply_count": 0, "in_reply_to_status_id_str": "200"}
											}
										}
									}
								}
							}]
						}]
					}
				}
			}`)
		case strings.Contains(vars, "BOTTOM_NEXT"):
			fmt.Fprint(w, `{
				"data": {
					"threaded_conversation_with_injections_v2": {
						"instructions": [{
							"type": "TimelineAddEntries",
							"entries": [{
								"entryId": "tweet-300",
								"content": {
									"itemContent": {
										"tweet_results": {
											"result": {
												"rest_id": "300",
												"core": {"user_results": {"result": {"rest_id": "u4", "legacy": {"screen_name": "carol", "name": "Carol"}}}},
												"legacy": {"full_text": "Page 2 top reply", "created_at": "Fri Dec 25 10:20:00 +0000 2026", "favorite_count": 1, "reply_count": 0, "in_reply_to_status_id_str": "100"}
											}
										}
									}
								}
							}]
						}]
					}
				}
			}`)
		default:
			// Page 1 has BOTH a module ShowMore cursor AND a Bottom cursor
			fmt.Fprint(w, `{
				"data": {
					"threaded_conversation_with_injections_v2": {
						"instructions": [{
							"type": "TimelineAddEntries",
							"entries": [
								{
									"entryId": "conversationthread-200",
									"content": {
										"items": [
											{
												"entryId": "conversationthread-200-tweet-200",
												"item": {
													"itemContent": {
														"tweet_results": {
															"result": {
																"rest_id": "200",
																"core": {"user_results": {"result": {"rest_id": "u2", "legacy": {"screen_name": "alice", "name": "Alice"}}}},
																"legacy": {"full_text": "Top reply", "created_at": "Fri Dec 25 10:05:00 +0000 2026", "favorite_count": 5, "reply_count": 1, "in_reply_to_status_id_str": "100"}
															}
														}
													}
												}
											},
											{
												"entryId": "conversationthread-200-cursor-showmore-1",
												"item": {
													"itemContent": {
														"itemType": "TimelineTimelineCursor",
														"cursorType": "ShowMore",
														"value": "SHOW_MORE_NESTED"
													}
												}
											}
										]
									}
								},
								{
									"entryId": "cursor-bottom-1",
									"content": {
										"entryType": "TimelineTimelineCursor",
										"cursorType": "Bottom",
										"value": "BOTTOM_NEXT"
									}
								}
							]
						}]
					}
				}
			}`)
		}
	}))
	defer srv.Close()

	eng := &APIEngine{
		Session: session.Info{Cookies: map[string]string{"auth_token": "tok", "ct0": "csrf"}},
		BaseURL: srv.URL,
		QueryID: "qid",
		Client:  srv.Client(),
	}
	res, err := eng.Scrape(context.Background(), Target{
		OriginalURL:  "https://x.com/brand/status/100",
		CanonicalURL: "https://x.com/brand/status/100",
		TweetID:      "100",
	}, models.ScrapeConfig{
		Limit:          10,
		IncludeReplies: true,
		MaxRetries:     0,
	}, nil)
	if err != nil {
		t.Fatalf("Scrape failed: %v", err)
	}
	if res.Count() != 3 || res.ReplyCount() != 1 {
		t.Fatalf("got count=%d replies=%d, want 3 and 1: %+v", res.Count(), res.ReplyCount(), res.Comments)
	}
}
