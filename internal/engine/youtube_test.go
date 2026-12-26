package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestResolveSourceRouting(t *testing.T) {
	ytSrc, err := ResolveSource("https://www.youtube.com/watch?v=dQw4w9WgXcQ", models.PlatformAuto)
	if err != nil || ytSrc.Platform() != models.PlatformYouTube {
		t.Fatalf("expected youtube source, got %v err=%v", ytSrc, err)
	}

	ytShort, err := ResolveSource("https://youtu.be/dQw4w9WgXcQ", models.PlatformAuto)
	if err != nil || ytShort.Platform() != models.PlatformYouTube {
		t.Fatalf("expected youtube source for youtu.be, got %v err=%v", ytShort, err)
	}

	igSrc, err := ResolveSource("https://www.instagram.com/p/C1234567890/", models.PlatformAuto)
	if err != nil || igSrc.Platform() != models.PlatformInstagram {
		t.Fatalf("expected instagram source, got %v err=%v", igSrc, err)
	}

	overrideSrc, err := ResolveSource("dQw4w9WgXcQ", models.PlatformYouTube)
	if err != nil || overrideSrc.Platform() != models.PlatformYouTube {
		t.Fatalf("expected youtube source with override, got %v err=%v", overrideSrc, err)
	}

	if _, err := ResolveSource("https://example.com/post/1", models.PlatformAuto); err == nil {
		t.Fatalf("expected error for unsupported host")
	}

	if _, err := ResolveSource("https://example.com/post/1", "myspace"); err == nil {
		t.Fatalf("expected error for unsupported platform")
	}
}

func TestYouTubeEnginePaginationAndReplies(t *testing.T) {
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/watch":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script>
var ytcfg = {"INNERTUBE_API_KEY":"TEST_KEY","INNERTUBE_CLIENT_VERSION":"2.20250501.00.00"};
var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[
  {"videoPrimaryInfoRenderer":{"title":{"simpleText":"Demo Video"},"viewCount":{"videoViewCountRenderer":{"viewCount":{"simpleText":"500 views"}}}}},
  {"itemSectionRenderer":{"sectionIdentifier":"comment-item-section","contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"PAGE1"}}}}]}}
]}}}}};
</script>`))
		case "/youtubei/v1/next":
			w.Header().Set("Content-Type", "application/json")
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			tok, _ := req["continuation"].(string)

			switch tok {
			case "PAGE1":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{
									"payload": map[string]any{
										"commentEntityPayload": map[string]any{
											"properties": map[string]any{"commentId": "c1", "content": map[string]any{"content": "First"}, "publishedTime": "1 day ago"},
											"author":     map[string]any{"displayName": "@u1", "channelId": "UC1"},
											"toolbar":    map[string]any{"likeCountNotliked": "10", "replyCount": "1"},
										},
									},
								},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"reloadContinuationItemsCommand": map[string]any{
								"continuationItems": []any{
									map[string]any{"commentsHeaderRenderer": map[string]any{"countText": map[string]any{"simpleText": "3 Comments"}}},
									map[string]any{
										"commentThreadRenderer": map[string]any{
											"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "c1"}},
											"replies": map[string]any{
												"commentRepliesRenderer": map[string]any{
													"contents": []any{
														map[string]any{"continuationItemRenderer": map[string]any{"continuationEndpoint": map[string]any{"continuationCommand": map[string]any{"token": "REPLY1"}}}},
													},
												},
											},
										},
									},
									map[string]any{"continuationItemRenderer": map[string]any{"continuationEndpoint": map[string]any{"continuationCommand": map[string]any{"token": "PAGE2"}}}},
								},
							},
						},
					},
				})
			case "PAGE2":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{
									"payload": map[string]any{
										"commentEntityPayload": map[string]any{
											"properties": map[string]any{"commentId": "c2", "content": map[string]any{"content": "Second"}, "publishedTime": "2 hours ago"},
											"author":     map[string]any{"displayName": "@u2", "channelId": "UC2"},
											"toolbar":    map[string]any{"likeCountNotliked": "2"},
										},
									},
								},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"appendContinuationItemsAction": map[string]any{
								"continuationItems": []any{
									map[string]any{
										"commentThreadRenderer": map[string]any{
											"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "c2"}},
										},
									},
								},
							},
						},
					},
				})
			case "REPLY1":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{
									"payload": map[string]any{
										"commentEntityPayload": map[string]any{
											"properties": map[string]any{"commentId": "r1", "content": map[string]any{"content": "Reply to first"}, "publishedTime": "30 minutes ago"},
											"author":     map[string]any{"displayName": "@u3", "channelId": "UC3"},
											"toolbar":    map[string]any{"likeCountNotliked": "5"},
										},
									},
								},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"appendContinuationItemsAction": map[string]any{
								"continuationItems": []any{
									map[string]any{"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "r1"}}},
								},
							},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := &YouTubeEngine{
		WatchBaseURL: srv.URL,
		APIBaseURL:   srv.URL + "/youtubei/v1",
		Client:       srv.Client(),
		NowFunc:      func() time.Time { return now },
	}
	target := Target{
		Platform:     models.PlatformYouTube,
		ID:           "dQw4w9WgXcQ",
		MediaID:      "dQw4w9WgXcQ",
		OriginalURL:  "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		CanonicalURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		Format:       "video",
	}
	cfg := models.ScrapeConfig{
		Limit:          10,
		IncludeReplies: true,
		Concurrency:    2,
		MaxRetries:     1,
	}

	res, err := eng.Scrape(context.Background(), target, cfg, nil)
	if err != nil {
		t.Fatalf("Scrape error: %v", err)
	}
	if res.Platform != "youtube" || res.EngineUsed != "youtube_innertube" {
		t.Errorf("got platform=%q engine=%q", res.Platform, res.EngineUsed)
	}
	if res.Count() != 3 || res.ReplyCount() != 1 {
		t.Errorf("got count=%d replies=%d, want 3 and 1", res.Count(), res.ReplyCount())
	}
	if res.TotalReportedCount == nil || *res.TotalReportedCount != 3 {
		t.Errorf("TotalReportedCount = %v, want 3", res.TotalReportedCount)
	}
	if res.Metadata().Platform != "youtube" {
		t.Errorf("Metadata().Platform = %q, want youtube", res.Metadata().Platform)
	}
}

func TestYouTubeEngineCommentsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<script>
var ytcfg = {"INNERTUBE_API_KEY":"TEST_KEY"};
var ytInitialData = {"contents":{}};
</script>`))
	}))
	defer srv.Close()

	eng := &YouTubeEngine{
		WatchBaseURL: srv.URL,
		APIBaseURL:   srv.URL + "/youtubei/v1",
		Client:       srv.Client(),
	}
	target := Target{
		Platform:     models.PlatformYouTube,
		ID:           "dQw4w9WgXcQ",
		CanonicalURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	}

	res, err := eng.Scrape(context.Background(), target, models.ScrapeConfig{MaxRetries: 0}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Count() != 0 || res.StopReason != "comments_unavailable" || len(res.Warnings) == 0 {
		t.Errorf("unexpected result: count=%d stop=%q warnings=%v", res.Count(), res.StopReason, res.Warnings)
	}
}

func TestYouTubeEngineRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	eng := &YouTubeEngine{
		WatchBaseURL: srv.URL,
		APIBaseURL:   srv.URL + "/youtubei/v1",
		Client:       srv.Client(),
	}
	target := Target{
		Platform:     models.PlatformYouTube,
		ID:           "dQw4w9WgXcQ",
		CanonicalURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	}

	_, err := eng.Scrape(context.Background(), target, models.ScrapeConfig{MaxRetries: 0}, nil)
	var rateErr *RateLimitError
	if !errors.As(err, &rateErr) {
		t.Fatalf("expected RateLimitError, got %v", err)
	}
}

func TestYouTubeEngineInterleavesRepliesAndViewRepliesToken(t *testing.T) {
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/watch":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script>
var ytcfg = {"INNERTUBE_API_KEY":"TEST_KEY","INNERTUBE_CLIENT_VERSION":"2.20250501.00.00"};
var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[
  {"itemSectionRenderer":{"sectionIdentifier":"comment-item-section","contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"PAGE1"}}}}]}}
]}}}}};
</script>`))
		case "/youtubei/v1/next":
			w.Header().Set("Content-Type", "application/json")
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req["continuation"] {
			case "PAGE1":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{"payload": map[string]any{"commentEntityPayload": map[string]any{"properties": map[string]any{"commentId": "c1", "content": map[string]any{"content": "Top 1"}}, "author": map[string]any{"displayName": "@u1"}}}},
								map[string]any{"payload": map[string]any{"commentEntityPayload": map[string]any{"properties": map[string]any{"commentId": "c2", "content": map[string]any{"content": "Top 2"}}, "author": map[string]any{"displayName": "@u2"}}}},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"reloadContinuationItemsCommand": map[string]any{
								"continuationItems": []any{
									map[string]any{
										"commentThreadRenderer": map[string]any{
											"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "c1"}},
											"replies": map[string]any{
												"commentRepliesRenderer": map[string]any{
													// Token nested under viewReplies rather than contents
													"viewReplies": map[string]any{
														"continuationItemRenderer": map[string]any{
															"continuationEndpoint": map[string]any{
																"continuationCommand": map[string]any{"token": "REPLY1"},
															},
														},
													},
												},
											},
										},
									},
									map[string]any{
										"commentThreadRenderer": map[string]any{
											"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "c2"}},
										},
									},
									map[string]any{"continuationItemRenderer": map[string]any{"continuationEndpoint": map[string]any{"continuationCommand": map[string]any{"token": "PAGE2"}}}},
								},
							},
						},
					},
				})
			case "REPLY1":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{"payload": map[string]any{"commentEntityPayload": map[string]any{"properties": map[string]any{"commentId": "r1", "content": map[string]any{"content": "Nested reply"}}, "author": map[string]any{"displayName": "@u3"}}}},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"appendContinuationItemsAction": map[string]any{
								"continuationItems": []any{
									map[string]any{"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "r1"}}},
								},
							},
						},
					},
				})
			case "PAGE2":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"frameworkUpdates": map[string]any{
						"entityBatchUpdate": map[string]any{
							"mutations": []any{
								map[string]any{"payload": map[string]any{"commentEntityPayload": map[string]any{"properties": map[string]any{"commentId": "c3", "content": map[string]any{"content": "Top 3"}}, "author": map[string]any{"displayName": "@u4"}}}},
							},
						},
					},
					"onResponseReceivedEndpoints": []any{
						map[string]any{
							"appendContinuationItemsAction": map[string]any{
								"continuationItems": []any{
									map[string]any{"commentThreadRenderer": map[string]any{"commentViewModel": map[string]any{"commentViewModel": map[string]any{"commentId": "c3"}}}},
								},
							},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := &YouTubeEngine{
		WatchBaseURL: srv.URL,
		APIBaseURL:   srv.URL + "/youtubei/v1",
		Client:       srv.Client(),
		NowFunc:      func() time.Time { return now },
	}
	res, err := eng.Scrape(context.Background(), Target{
		Platform:     models.PlatformYouTube,
		ID:           "dQw4w9WgXcQ",
		CanonicalURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	}, models.ScrapeConfig{
		Limit:          3,
		IncludeReplies: true,
		Concurrency:    1,
		MaxRetries:     0,
	}, nil)
	if err != nil {
		t.Fatalf("Scrape failed: %v", err)
	}
	if res.Count() != 3 || res.ReplyCount() != 1 {
		t.Fatalf("got count=%d replies=%d, want 3 and 1", res.Count(), res.ReplyCount())
	}
}
