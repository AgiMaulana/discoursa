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

func TestParseThreadsHTMLDirectRepliesAndSkipsRelatedPosts(t *testing.T) {
	target, err := NormalizeThreadsTarget("https://www.threads.com/@agimaulana.xyz/post/DhXc7tbEfZ6")
	if err != nil {
		t.Fatalf("NormalizeThreadsTarget: %v", err)
	}

	html := `<!DOCTYPE html><html><body>
	<script type="application/json" data-sjs>{"require":[["ScheduledServerJS","handle",null,[{"__bbox":{"require":[["RelayPrefetchedStreamCache","next",[],["adp_BarcelonaPostPageTargetQueryRelayPreloader_1",{"__bbox":{"result":{"data":{"media":{"pk":"4059840837621773946","code":"DhXc7tbEfZ6","taken_at":1798190763,"like_count":5,"caption":{"text":"Root post caption"},"user":{"pk":"63121784049","username":"agimaulana.xyz","full_name":"Agi Maulana","is_verified":false},"text_post_app_info":{"direct_reply_count":3}}}}}}]]]}}]]]}</script>
	<script type="application/json" data-sjs>{"require":[["ScheduledServerJS","handle",null,[{"__bbox":{"require":[["RelayPrefetchedStreamCache","next",[],["adp_RelatedPosts",{"__bbox":{"result":{"data":{"relatedPosts":{"threads":[{"thread_items":[{"post":{"pk":"999999","code":"OtherPost1","caption":{"text":"Unrelated recommended post"},"user":{"pk":"88","username":"stranger"}}}]}]}}}}}]]]}}]]]}</script>
	<script type="application/json" data-sjs>{"require":[["ScheduledServerJS","handle",null,[{"__bbox":{"require":[["RelayPrefetchedStreamCache","next",[],["adp_BarcelonaPostPageDownwardQueryRelayPreloader_1",{"__bbox":{"result":{"data":{"media":{"text_post_app_info":{"direct_replies":{"page_info":{"end_cursor":null,"has_next_page":false},"edges":[{"node":{"posts":{"edges":[{"node":{"pk":"1001","code":"Rep1Code","taken_at":1798200000,"like_count":2,"caption":{"text":"First direct reply"},"user":{"pk":"11","username":"alice","full_name":"Alice"},"text_post_app_info":{"direct_reply_count":1}}},{"node":{"pk":"1002","code":"Rep2Code","taken_at":1798200100,"like_count":1,"caption":{"text":"Nested child reply"},"user":{"pk":"12","username":"bob","full_name":"Bob"},"text_post_app_info":{"direct_reply_count":0}}}]}}},{"node":{"posts":{"edges":[{"node":{"pk":"1003","code":"Rep3Code","taken_at":1798200200,"like_count":0,"caption":{"text":"Second direct reply"},"user":{"pk":"13","username":"carol","full_name":"Carol"},"text_post_app_info":{"direct_reply_count":0}}}]}}}]}}}}}}}]]]}}]]]}</script>
	</body></html>`

	page, pm := ParseThreadsHTML(html, target, true)
	if len(page.Comments) != 3 {
		t.Fatalf("got %d comments, want 3: %+v", len(page.Comments), page.Comments)
	}
	if page.Comments[0].Username != "alice" || page.Comments[0].IsReply {
		t.Errorf("unexpected first comment: %+v", page.Comments[0])
	}
	if page.Comments[1].Username != "bob" || !page.Comments[1].IsReply || page.Comments[1].ParentID != "1001" {
		t.Errorf("unexpected nested reply: %+v", page.Comments[1])
	}
	if page.Comments[2].Username != "carol" || page.Comments[2].IsReply {
		t.Errorf("unexpected third comment: %+v", page.Comments[2])
	}
	if pm == nil || pm.AuthorHandle != "agimaulana.xyz" || pm.Caption != "Root post caption" || pm.LikeCount == nil || *pm.LikeCount != 5 {
		t.Errorf("unexpected post metadata: %+v", pm)
	}
	if page.TotalCount == nil || *page.TotalCount != 3 {
		t.Errorf("expected TotalCount=3, got %v", page.TotalCount)
	}
	if page.HasNextPage {
		t.Errorf("expected HasNextPage=false")
	}

	// Verify includeNested=false excludes child replies
	pageNoNested, _ := ParseThreadsHTML(html, target, false)
	if len(pageNoNested.Comments) != 2 {
		t.Fatalf("got %d top-level comments, want 2", len(pageNoNested.Comments))
	}
}

func TestThreadsAPIEngineExpandsTruncatedSubthreads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/@agimaulana.xyz/post/DhXc7tbEfZ6":
			// Root post has a direct reply (1001, Rep1Code) with direct_reply_count=2,
			// but only 0 inline children in the SSR payload.
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
			<script type="application/json" data-sjs>{"require":[["ScheduledServerJS","handle",null,[{"__bbox":{"require":[["RelayPrefetchedStreamCache","next",[],["adp_Downward",{"__bbox":{"result":{"data":{"media":{"pk":"4059840837621773946","code":"DhXc7tbEfZ6","text_post_app_info":{"direct_reply_count":3,"direct_replies":{"page_info":{"end_cursor":null,"has_next_page":false},"edges":[{"node":{"posts":{"edges":[{"node":{"pk":"1001","code":"Rep1Code","taken_at":1798200000,"like_count":2,"caption":{"text":"Top reply with hidden children"},"user":{"pk":"11","username":"alice","full_name":"Alice"},"text_post_app_info":{"direct_reply_count":2}}}]}}}]}}}}}}}]]]}}]]]}</script>
			</body></html>`))
		case "/@alice/post/Rep1Code":
			// Sub-thread page for Rep1Code returns the 2 nested replies.
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><body>
			<script type="application/json" data-sjs>{"require":[["ScheduledServerJS","handle",null,[{"__bbox":{"require":[["RelayPrefetchedStreamCache","next",[],["adp_Downward",{"__bbox":{"result":{"data":{"media":{"pk":"1001","code":"Rep1Code","text_post_app_info":{"direct_reply_count":2,"direct_replies":{"page_info":{"end_cursor":null,"has_next_page":false},"edges":[{"node":{"posts":{"edges":[{"node":{"pk":"2001","code":"Sub1Code","taken_at":1798200100,"like_count":1,"caption":{"text":"Nested reply 1"},"user":{"pk":"12","username":"bob"},"text_post_app_info":{"direct_reply_count":0}}}]}}},{"node":{"posts":{"edges":[{"node":{"pk":"2002","code":"Sub2Code","taken_at":1798200200,"like_count":0,"caption":{"text":"Nested reply 2"},"user":{"pk":"13","username":"carol"},"text_post_app_info":{"direct_reply_count":0}}}]}}}]}}}}}}}]]]}}]]]}</script>
			</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := &ThreadsAPIEngine{
		PageBaseURL: srv.URL,
		Client:      srv.Client(),
	}
	target, err := NormalizeThreadsTarget("https://www.threads.com/@agimaulana.xyz/post/DhXc7tbEfZ6")
	if err != nil {
		t.Fatalf("NormalizeThreadsTarget: %v", err)
	}

	res, err := eng.Scrape(context.Background(), target, models.ScrapeConfig{
		Limit:          20,
		IncludeReplies: true,
		Concurrency:    2,
		MaxRetries:     0,
	}, nil)
	if err != nil {
		t.Fatalf("Scrape failed: %v", err)
	}
	if res.Count() != 3 || res.ReplyCount() != 2 {
		t.Fatalf("got count=%d replies=%d, want 3 and 2: %+v", res.Count(), res.ReplyCount(), res.Comments)
	}
	for _, c := range res.Comments {
		if c.ID == "2001" || c.ID == "2002" {
			if !c.IsReply || c.ParentID != "1001" {
				t.Errorf("expected nested reply %s to have IsReply=true ParentID=1001, got %+v", c.ID, c)
			}
		}
	}
}

func TestParseThreadsPayloadNonTargetMediaMarksReplies(t *testing.T) {
	target, err := NormalizeThreadsTarget("https://www.threads.com/@agimaulana.xyz/post/DhXc7tbEfZ6")
	if err != nil {
		t.Fatalf("NormalizeThreadsTarget: %v", err)
	}
	payload := map[string]any{
		"data": map[string]any{
			"media": map[string]any{
				"pk":   "1001",
				"code": "Rep1Code",
				"text_post_app_info": map[string]any{
					"direct_replies": map[string]any{
						"edges": []any{
							map[string]any{
								"node": map[string]any{
									"posts": map[string]any{
										"edges": []any{
											map[string]any{
												"node": map[string]any{
													"pk":      "2001",
													"code":    "Sub1Code",
													"caption": map[string]any{"text": "Reply to reply"},
													"user":    map[string]any{"pk": "12", "username": "bob"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	page, _ := ParseThreadsPayload(payload, target, true)
	if len(page.Comments) != 1 || !page.Comments[0].IsReply || page.Comments[0].ParentID != "1001" {
		t.Fatalf("expected 1 nested reply with ParentID=1001, got %+v", page.Comments)
	}
	pageNoNested, _ := ParseThreadsPayload(payload, target, false)
	if len(pageNoNested.Comments) != 0 {
		t.Fatalf("expected 0 comments when includeNested=false on sub-thread media, got %+v", pageNoNested.Comments)
	}
}
