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

func TestExtractCommentsFromPayloadChildConnectionsAndParent(t *testing.T) {
	t.Run("child_comments REST with parent_comment", func(t *testing.T) {
		payload := map[string]any{
			"parent_comment": map[string]any{"pk": "p100"},
			"next_max_id":    "tail_cursor_1",
			"child_comments": []any{
				map[string]any{
					"pk":   "r1",
					"text": "Child reply without parent_comment_id",
					"user": map[string]any{"username": "reply_user"},
				},
			},
		}
		page := ExtractCommentsFromPayloadWithParent(payload, "SC", "https://www.instagram.com/p/SC/", "", true)
		if len(page.Comments) != 1 || !page.Comments[0].IsReply || page.Comments[0].ParentID != "p100" {
			t.Fatalf("expected child reply with ParentID=p100, got %+v", page.Comments)
		}
		if page.CursorParam != "max_id" || page.NextCursor != "tail_cursor_1" {
			t.Fatalf("expected CursorParam=max_id NextCursor=tail_cursor_1, got param=%q cur=%q", page.CursorParam, page.NextCursor)
		}
	})

	t.Run("GraphQL edge_threaded_comments respects includePreviewReplies and parent", func(t *testing.T) {
		payload := map[string]any{
			"data": map[string]any{
				"comment": map[string]any{
					"id": "p200",
					"edge_threaded_comments": map[string]any{
						"edges": []any{
							map[string]any{
								"node": map[string]any{
									"id":    "r2",
									"text":  "Threaded GraphQL reply",
									"owner": map[string]any{"username": "gql_user"},
								},
							},
						},
					},
				},
			},
		}
		page := ExtractCommentsFromPayloadWithParent(payload, "SC", "https://www.instagram.com/p/SC/", "", true)
		if len(page.Comments) != 1 || !page.Comments[0].IsReply || page.Comments[0].ParentID != "p200" {
			t.Fatalf("expected GraphQL reply with ParentID=p200, got %+v", page.Comments)
		}
		pageOff := ExtractCommentsFromPayloadWithParent(payload, "SC", "https://www.instagram.com/p/SC/", "", false)
		if len(pageOff.Comments) != 0 {
			t.Fatalf("expected 0 replies when includePreviewReplies=false, got %+v", pageOff.Comments)
		}
	})

	t.Run("deduplicator upgrades IsReply and ParentID", func(t *testing.T) {
		d := NewDeduplicator()
		c1, _ := ParseCommentNode(map[string]any{"pk": "5", "text": "hello", "user": map[string]any{"username": "u"}}, "S", "U", "")
		c2, _ := ParseCommentNode(map[string]any{"pk": "5", "text": "hello", "replied_to_comment_id": "parent9", "user": map[string]any{"username": "u"}}, "S", "U", "")
		d.Add(*c1)
		d.Add(*c2)
		got := d.ToSlice(0)
		if len(got) != 1 || !got[0].IsReply || got[0].ParentID != "parent9" {
			t.Fatalf("expected upgraded IsReply=true ParentID=parent9, got %+v", got)
		}
	})
}
