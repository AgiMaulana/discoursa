package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/session"
)

func TestNormalizeThreadsTarget(t *testing.T) {
	cases := []struct {
		raw       string
		wantCode  string
		wantUser  string
		wantCanon string
		wantErr   bool
	}{
		{
			raw:       "https://www.threads.net/@meta/post/C8AbCdEf123",
			wantCode:  "C8AbCdEf123",
			wantUser:  "meta",
			wantCanon: "https://www.threads.net/@meta/post/C8AbCdEf123",
		},
		{
			raw:       "https://threads.com/@zuck/post/C9XyZ12345/",
			wantCode:  "C9XyZ12345",
			wantUser:  "zuck",
			wantCanon: "https://www.threads.net/@zuck/post/C9XyZ12345",
		},
		{
			raw:       "threads.net/t/D1AbCdEf123",
			wantCode:  "D1AbCdEf123",
			wantCanon: "https://www.threads.net/t/D1AbCdEf123",
		},
		{
			raw:     "https://www.instagram.com/p/C8AbCdEf123/",
			wantErr: true,
		},
		{
			raw:     "https://www.threads.net/@meta",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		got, err := NormalizeThreadsTarget(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeThreadsTarget(%q) expected error, got %+v", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeThreadsTarget(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if got.Platform != models.PlatformThreads || got.ID != tc.wantCode || extractThreadsHandle(got.CanonicalURL) != tc.wantUser || got.CanonicalURL != tc.wantCanon {
			t.Errorf("NormalizeThreadsTarget(%q) = %+v, want code=%q user=%q canon=%q", tc.raw, got, tc.wantCode, tc.wantUser, tc.wantCanon)
		}
		if got.MediaID == "" {
			t.Errorf("NormalizeThreadsTarget(%q) expected derived MediaID", tc.raw)
		}
	}
}

func TestThreadsAPIEnginePaginationAndReplies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-IG-App-ID") != ThreadsWebAppID {
			t.Errorf("expected X-IG-App-ID=%s, got %q", ThreadsWebAppID, r.Header.Get("X-IG-App-ID"))
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("paging_token") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"containing_thread": map[string]any{
					"thread_items": []any{
						map[string]any{
							"post": map[string]any{
								"pk":         "999",
								"caption":    map[string]any{"text": "Hello Threads"},
								"like_count": 42,
								"taken_at":   1700000000,
								"user":       map[string]any{"pk": "1", "username": "zuck", "is_verified": true},
								"text_post_app_info": map[string]any{
									"direct_reply_count": 3,
								},
							},
						},
					},
				},
				"reply_threads": []any{
					map[string]any{
						"thread_items": []any{
							map[string]any{
								"post": map[string]any{
									"pk":         "r1",
									"caption":    map[string]any{"text": "First reply"},
									"like_count": 5,
									"taken_at":   1700000100,
									"user":       map[string]any{"pk": "2", "username": "alice"},
									"text_post_app_info": map[string]any{
										"direct_reply_count": 1,
									},
								},
							},
							map[string]any{
								"post": map[string]any{
									"pk":         "r1_child",
									"caption":    map[string]any{"text": "Nested reply"},
									"like_count": 2,
									"taken_at":   1700000150,
									"user":       map[string]any{"pk": "3", "username": "bob"},
								},
							},
						},
					},
				},
				"paging_tokens": map[string]any{
					"downwards": "page2",
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"reply_threads": []any{
				map[string]any{
					"thread_items": []any{
						map[string]any{
							"post": map[string]any{
								"pk":         "r2",
								"caption":    map[string]any{"text": "Second reply"},
								"like_count": 1,
								"taken_at":   1700000200,
								"user":       map[string]any{"pk": "4", "username": "carol"},
							},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	eng := &ThreadsAPIEngine{
		Session: session.Info{},
		BaseURL: srv.URL,
		Client:  srv.Client(),
	}
	target, err := NormalizeThreadsTarget("https://www.threads.net/@zuck/post/C8AbCdEf123")
	if err != nil {
		t.Fatalf("NormalizeThreadsTarget: %v", err)
	}

	res, err := eng.Scrape(context.Background(), target, models.ScrapeConfig{
		Limit:          10,
		IncludeReplies: true,
		MaxRetries:     1,
	}, nil)
	if err != nil {
		t.Fatalf("ThreadsAPIEngine.Scrape error: %v", err)
	}
	if res.Platform != string(models.PlatformThreads) {
		t.Errorf("expected platform=threads, got %q", res.Platform)
	}
	if res.Count() != 3 || res.ReplyCount() != 1 {
		t.Errorf("got count=%d replies=%d, want 3 and 1", res.Count(), res.ReplyCount())
	}
	if res.PostMetadata == nil || res.PostMetadata.AuthorHandle != "zuck" || res.PostMetadata.LikeCount == nil || *res.PostMetadata.LikeCount != 42 {
		t.Errorf("unexpected PostMetadata: %+v", res.PostMetadata)
	}
	if res.Metadata().Platform != string(models.PlatformThreads) {
		t.Errorf("expected Metadata().Platform=threads, got %q", res.Metadata().Platform)
	}
}
