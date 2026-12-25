package parser

import (
	"testing"
)

func TestExtractPostMetadataRESTv1AndHiddenLikes(t *testing.T) {
	payload := map[string]any{
		"items": []any{
			map[string]any{
				"pk":                            "34567890123",
				"code":                          "CBHH2KjI6BW",
				"product_type":                  "clips",
				"media_type":                    2,
				"taken_at":                      1700000000,
				"like_and_view_counts_disabled": false,
				"like_count":                    0, // Explicit zero must be preserved, not nil
				"comment_count":                 42,
				"play_count":                    15200,
				"caption":                       map[string]any{"text": "Summer drop is here! #SummerDrop #Skincare #summerdrop"},
				"user": map[string]any{
					"pk":             "999111",
					"username":       "creator_jane",
					"full_name":      "Jane Creator",
					"is_verified":    true,
					"follower_count": 84000,
				},
			},
		},
	}

	pm := ExtractPostMetadataFromPayload(payload, "CBHH2KjI6BW", "34567890123", "api")
	if pm == nil {
		t.Fatalf("expected non-nil PostMetadata")
	}
	if pm.AuthorHandle != "creator_jane" || pm.AuthorUserID != "999111" || !pm.AuthorVerified {
		t.Fatalf("author mismatch: %+v", pm)
	}
	if pm.Format != "reel" {
		t.Errorf("expected format reel, got %q", pm.Format)
	}
	if pm.LikeCount == nil || *pm.LikeCount != 0 {
		t.Errorf("expected explicit 0 LikeCount preserved, got %v", pm.LikeCount)
	}
	if pm.PlayCount == nil || *pm.PlayCount != 15200 {
		t.Errorf("expected PlayCount 15200, got %v", pm.PlayCount)
	}
	if pm.CreatorFollowerCount == nil || *pm.CreatorFollowerCount != 84000 {
		t.Errorf("expected follower count 84000, got %v", pm.CreatorFollowerCount)
	}
	if len(pm.Hashtags) != 2 || pm.Hashtags[0] != "#summerdrop" || pm.Hashtags[1] != "#skincare" {
		t.Errorf("unexpected hashtags: %+v", pm.Hashtags)
	}
	if pm.FieldProvenance["like_count"] != "observed" {
		t.Errorf("expected observed provenance for like_count, got %q", pm.FieldProvenance["like_count"])
	}

	// Wrong target shortcode must NOT match unrelated media
	wrong := ExtractPostMetadataFromPayload(payload, "OTHER_CODE", "999999", "api")
	if wrong != nil {
		t.Fatalf("expected nil when media shortcode does not match target, got %+v", wrong)
	}

	// Hidden likes must produce nil LikeCount with provenance="hidden"
	hiddenPayload := map[string]any{
		"items": []any{
			map[string]any{
				"code":                          "HID123",
				"media_type":                    1,
				"like_and_view_counts_disabled": true,
				"like_count":                    3,
				"comment_count":                 12,
			},
		},
	}
	hid := ExtractPostMetadataFromPayload(hiddenPayload, "HID123", "", "api")
	if hid == nil || hid.LikeCount != nil || hid.FieldProvenance["like_count"] != "hidden" {
		t.Fatalf("expected hidden like count to be nil with hidden provenance, got %+v", hid)
	}
}

func TestExtractPostMetadataGraphQL(t *testing.T) {
	payload := map[string]any{
		"data": map[string]any{
			"xdt_shortcode_media": map[string]any{
				"shortcode":          "GQL_POST_1",
				"__typename":         "GraphSidecar",
				"taken_at_timestamp": 1700001000,
				"owner": map[string]any{
					"id":               "555",
					"username":         "brand_official",
					"edge_followed_by": map[string]any{"count": 120000},
				},
				"edge_media_to_caption": map[string]any{
					"edges": []any{
						map[string]any{"node": map[string]any{"text": "Carousel launch #LaunchDay"}},
					},
				},
				"edge_media_preview_like":      map[string]any{"count": 950},
				"edge_media_to_parent_comment": map[string]any{"count": 77},
			},
		},
	}

	pm := ExtractPostMetadataFromPayload(payload, "GQL_POST_1", "", "browser")
	if pm == nil {
		t.Fatalf("expected GraphQL metadata")
	}
	if pm.Format != "carousel" || pm.AuthorHandle != "brand_official" {
		t.Fatalf("unexpected GraphQL fields: %+v", pm)
	}
	if pm.LikeCount == nil || *pm.LikeCount != 950 || pm.CommentCount == nil || *pm.CommentCount != 77 {
		t.Fatalf("unexpected GraphQL counters: %+v", pm)
	}
	if pm.CreatorFollowerCount == nil || *pm.CreatorFollowerCount != 120000 {
		t.Fatalf("unexpected GraphQL follower count: %+v", pm)
	}
}
