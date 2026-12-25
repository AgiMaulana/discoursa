package parser

import (
	"testing"
	"time"
)

func TestExtractYouTubeID(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		allowBare  bool
		wantID     string
		wantFormat string
		wantErr    bool
	}{
		{"watch url", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", false, "dQw4w9WgXcQ", "video", false},
		{"watch with extra params", "https://www.youtube.com/watch?t=42&v=dQw4w9WgXcQ&list=PL123", false, "dQw4w9WgXcQ", "video", false},
		{"youtu.be short link", "https://youtu.be/dQw4w9WgXcQ?si=abc", false, "dQw4w9WgXcQ", "video", false},
		{"shorts url", "https://www.youtube.com/shorts/abc123XYZ_-", false, "abc123XYZ_-", "shorts", false},
		{"embed url", "https://www.youtube.com/embed/dQw4w9WgXcQ", false, "dQw4w9WgXcQ", "video", false},
		{"live url", "https://www.youtube.com/live/dQw4w9WgXcQ", false, "dQw4w9WgXcQ", "video", false},
		{"mobile url", "https://m.youtube.com/watch?v=dQw4w9WgXcQ", false, "dQw4w9WgXcQ", "video", false},
		{"no scheme", "youtube.com/watch?v=dQw4w9WgXcQ", false, "dQw4w9WgXcQ", "video", false},
		{"bare id allowed", "dQw4w9WgXcQ", true, "dQw4w9WgXcQ", "video", false},
		{"bare id disallowed", "dQw4w9WgXcQ", false, "", "", true},
		{"instagram url", "https://www.instagram.com/p/C1234567890/", false, "", "", true},
		{"empty", "", false, "", "", true},
		{"invalid path", "https://www.youtube.com/@somechannel", false, "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, format, err := ExtractYouTubeID(tc.input, tc.allowBare)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got id=%q format=%q", tc.input, id, format)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if id != tc.wantID || format != tc.wantFormat {
				t.Errorf("got (%q, %q), want (%q, %q)", id, format, tc.wantID, tc.wantFormat)
			}
		})
	}
}

func TestExtractYouTubePageBootstrap(t *testing.T) {
	html := `<html><head><script>
var ytcfg = {"INNERTUBE_API_KEY":"AIzaTestKey123","INNERTUBE_CLIENT_VERSION":"2.20250501.01.00"};
var ytInitialData = {"contents":{"twoColumnWatchNextResults":{"results":{"results":{"contents":[
  {"videoPrimaryInfoRenderer":{"title":{"runs":[{"text":"Test Video #golang"}]},"viewCount":{"videoViewCountRenderer":{"viewCount":{"simpleText":"1,234 views"}}},"dateText":{"simpleText":"Jan 15, 2025"}}},
  {"videoSecondaryInfoRenderer":{"owner":{"videoOwnerRenderer":{"title":{"runs":[{"text":"Test Channel"}]},"subscriberCountText":{"simpleText":"12.5K subscribers"},"navigationEndpoint":{"browseEndpoint":{"browseId":"UC123","canonicalBaseUrl":"/@testchannel"}}}}}},
  {"itemSectionRenderer":{"sectionIdentifier":"comment-item-section","contents":[{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"INIT_TOKEN_1"}}}}]}}
]}}}}};
</script></head></html>`

	boot, err := ExtractYouTubePageBootstrap(html)
	if err != nil {
		t.Fatalf("ExtractYouTubePageBootstrap error: %v", err)
	}
	if boot.APIKey != "AIzaTestKey123" {
		t.Errorf("APIKey = %q, want AIzaTestKey123", boot.APIKey)
	}
	if boot.ClientVersion != "2.20250501.01.00" {
		t.Errorf("ClientVersion = %q, want 2.20250501.01.00", boot.ClientVersion)
	}
	if tok := ExtractYouTubeCommentsContinuation(boot.InitialData); tok != "INIT_TOKEN_1" {
		t.Errorf("continuation = %q, want INIT_TOKEN_1", tok)
	}

	meta := ExtractYouTubeVideoMetadata(boot.InitialData, "dQw4w9WgXcQ", "https://youtu.be/dQw4w9WgXcQ", "video")
	if meta.Caption != "Test Video #golang" {
		t.Errorf("Caption = %q", meta.Caption)
	}
	if meta.ViewCount == nil || *meta.ViewCount != 1234 {
		t.Errorf("ViewCount = %v, want 1234", meta.ViewCount)
	}
	if meta.AuthorHandle != "@testchannel" || meta.AuthorUserID != "UC123" {
		t.Errorf("author = (%q, %q)", meta.AuthorHandle, meta.AuthorUserID)
	}
	if meta.CreatorFollowerCount == nil || *meta.CreatorFollowerCount != 12500 {
		t.Errorf("CreatorFollowerCount = %v, want 12500", meta.CreatorFollowerCount)
	}
	if meta.FieldProvenance["platform"] != "youtube" {
		t.Errorf("platform provenance = %q, want youtube", meta.FieldProvenance["platform"])
	}
}

func TestParseYouTubeCommentsPageModernAndLegacy(t *testing.T) {
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

	modern := map[string]any{
		"frameworkUpdates": map[string]any{
			"entityBatchUpdate": map[string]any{
				"mutations": []any{
					map[string]any{
						"entityKey": "k1",
						"payload": map[string]any{
							"commentEntityPayload": map[string]any{
								"properties": map[string]any{
									"commentId":     "c1",
									"content":       map[string]any{"content": "Awesome video!"},
									"publishedTime": "2 days ago",
								},
								"author": map[string]any{
									"displayName": "@alice",
									"channelId":   "UC_ALICE",
									"isVerified":  true,
								},
								"toolbar": map[string]any{
									"likeCountNotliked": "1.2K",
									"replyCount":        "3",
								},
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
						map[string]any{
							"commentsHeaderRenderer": map[string]any{
								"countText": map[string]any{"runs": []any{map[string]any{"text": "42"}, map[string]any{"text": " Comments"}}},
							},
						},
						map[string]any{
							"commentThreadRenderer": map[string]any{
								"commentViewModel": map[string]any{
									"commentViewModel": map[string]any{"commentId": "c1"},
								},
								"replies": map[string]any{
									"commentRepliesRenderer": map[string]any{
										"contents": []any{
											map[string]any{
												"continuationItemRenderer": map[string]any{
													"continuationEndpoint": map[string]any{
														"continuationCommand": map[string]any{"token": "REPLY_TOK_1"},
													},
												},
											},
										},
									},
								},
							},
						},
						map[string]any{
							"continuationItemRenderer": map[string]any{
								"continuationEndpoint": map[string]any{
									"continuationCommand": map[string]any{"token": "PAGE_2_TOK"},
								},
							},
						},
					},
				},
			},
		},
	}

	page := ParseYouTubeCommentsPage(modern, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "", now)
	if len(page.Comments) != 1 {
		t.Fatalf("got %d comments, want 1", len(page.Comments))
	}
	c := page.Comments[0]
	if c.ID != "c1" || c.Username != "@alice" || c.UserID != "UC_ALICE" || !c.IsVerified {
		t.Errorf("unexpected comment: %+v", c)
	}
	if c.LikeCount != 1200 || c.ReplyCount != 3 {
		t.Errorf("counts = (%d, %d), want (1200, 3)", c.LikeCount, c.ReplyCount)
	}
	wantTS := now.AddDate(0, 0, -2).Unix()
	if c.CreatedAtTimestamp != wantTS {
		t.Errorf("timestamp = %d, want %d", c.CreatedAtTimestamp, wantTS)
	}
	if page.TotalCount == nil || *page.TotalCount != 42 {
		t.Errorf("TotalCount = %v, want 42", page.TotalCount)
	}
	if page.NextCursor != "PAGE_2_TOK" {
		t.Errorf("NextCursor = %q, want PAGE_2_TOK", page.NextCursor)
	}
	if page.ReplyTokens["c1"] != "REPLY_TOK_1" {
		t.Errorf("ReplyTokens[c1] = %q, want REPLY_TOK_1", page.ReplyTokens["c1"])
	}

	// Legacy format test
	legacy := map[string]any{
		"onResponseReceivedEndpoints": []any{
			map[string]any{
				"appendContinuationItemsAction": map[string]any{
					"continuationItems": []any{
						map[string]any{
							"commentThreadRenderer": map[string]any{
								"comment": map[string]any{
									"commentRenderer": map[string]any{
										"commentId":         "legacy1",
										"contentText":       map[string]any{"runs": []any{map[string]any{"text": "Legacy comment"}}},
										"authorText":        map[string]any{"simpleText": "Bob"},
										"authorEndpoint":    map[string]any{"browseEndpoint": map[string]any{"browseId": "UC_BOB"}},
										"publishedTimeText": map[string]any{"runs": []any{map[string]any{"text": "5 hours ago"}}},
										"voteCount":         map[string]any{"simpleText": "18"},
										"replyCount":        0,
									},
								},
							},
						},
					},
				},
			},
		},
	}

	lp := ParseYouTubeCommentsPage(legacy, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "c1", now)
	if len(lp.Comments) != 1 {
		t.Fatalf("got %d legacy comments, want 1", len(lp.Comments))
	}
	lc := lp.Comments[0]
	if lc.ID != "legacy1" || !lc.IsReply || lc.ParentID != "c1" || lc.Username != "Bob" || lc.LikeCount != 18 {
		t.Errorf("unexpected legacy comment: %+v", lc)
	}
}

func TestParseCompactCountAndRelativeTime(t *testing.T) {
	if n, ok := parseCompactCount("3.4M views"); !ok || n != 3400000 {
		t.Errorf("got (%d, %v), want (3400000, true)", n, ok)
	}
	if n, ok := parseCompactCount("1,205"); !ok || n != 1205 {
		t.Errorf("got (%d, %v), want (1205, true)", n, ok)
	}
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	if got := parseRelativeTime("3 weeks ago", now); got != now.AddDate(0, 0, -21).Unix() {
		t.Errorf("got %d, want %d", got, now.AddDate(0, 0, -21).Unix())
	}
}
