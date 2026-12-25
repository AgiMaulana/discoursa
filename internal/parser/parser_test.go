package parser

import (
	"encoding/json"
	"testing"
)

func TestParseRESTv1Payload(t *testing.T) {
	raw := `{
		"comment_count": 42,
		"next_min_id": "cursor_2",
		"comments": [
			{
				"pk": "1001",
				"text": "  Great post!  ",
				"created_at_utc": 1700000000,
				"comment_like_count": 15,
				"child_comment_count": 2,
				"user": {
					"pk": "555",
					"username": "alice",
					"full_name": "Alice Doe",
					"is_verified": true
				},
				"preview_child_comments": [
					{
						"pk": "1002",
						"text": "Thanks!",
						"created_at_utc": 1700000060,
						"comment_like_count": 3,
						"user": {"pk": "556", "username": "bob"}
					}
				]
			}
		]
	}`

	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}

	page := ParseRESTv1Payload(payload, "ABC", "https://www.instagram.com/p/ABC/", "", true)
	if len(page.Comments) != 2 {
		t.Fatalf("got %d comments, want 2", len(page.Comments))
	}
	if !page.HasNextPage || page.NextCursor != "cursor_2" {
		t.Errorf("pagination mismatch: hasNext=%v cursor=%q", page.HasNextPage, page.NextCursor)
	}
	if page.TotalCount == nil || *page.TotalCount != 42 {
		t.Errorf("total count mismatch: %v", page.TotalCount)
	}

	parent := page.Comments[0]
	if parent.ID != "1001" || parent.Username != "alice" || parent.Text != "Great post!" || parent.LikeCount != 15 || !parent.IsVerified {
		t.Errorf("unexpected parent: %+v", parent)
	}
	reply := page.Comments[1]
	if !reply.IsReply || reply.ParentID != "1001" || reply.Username != "bob" {
		t.Errorf("unexpected reply: %+v", reply)
	}
}

func TestExtractCommentsFromGraphQL(t *testing.T) {
	raw := `{
		"data": {
			"xdt_api__v1__media__media_id__comments__connection": {
				"count": 10,
				"page_info": {"has_next_page": true, "end_cursor": "gql_cursor"},
				"edges": [
					{
						"node": {
							"pk": "2001",
							"text": "Hello from GraphQL",
							"created_at": 1700000100,
							"like_count": 7,
							"user": {"username": "charlie", "is_verified": false}
						}
					}
				]
			}
		}
	}`

	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}

	page := ExtractCommentsFromPayload(payload, "XYZ", "https://www.instagram.com/p/XYZ/", false)
	if len(page.Comments) != 1 {
		t.Fatalf("got %d comments, want 1", len(page.Comments))
	}
	if !page.HasNextPage || page.NextCursor != "gql_cursor" {
		t.Errorf("unexpected pagination: %+v", page)
	}
	if page.Comments[0].Username != "charlie" || page.Comments[0].LikeCount != 7 {
		t.Errorf("unexpected comment: %+v", page.Comments[0])
	}
}

func TestCommentDeduplicatorMergesMetadata(t *testing.T) {
	d := NewDeduplicator()
	c1, _ := ParseCommentNode(map[string]any{
		"pk":   "1",
		"text": "hi",
		"user": map[string]any{"username": "u1"},
	}, "S", "U", "")
	c2, _ := ParseCommentNode(map[string]any{
		"pk":                 "1",
		"text":               "hi",
		"comment_like_count": 9,
		"user":               map[string]any{"username": "u1", "full_name": "User One", "is_verified": true},
	}, "S", "U", "")

	if !d.Add(*c1) {
		t.Fatal("first add should return true")
	}
	if d.Add(*c2) {
		t.Fatal("duplicate add should return false")
	}
	got := d.ToSlice(0)
	if len(got) != 1 || got[0].LikeCount != 9 || got[0].FullName != "User One" || !got[0].IsVerified {
		t.Errorf("metadata did not merge: %+v", got)
	}
}
