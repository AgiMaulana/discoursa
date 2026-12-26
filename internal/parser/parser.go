package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// ParsedPage is a normalized page of comments extracted from any Instagram JSON payload.
type ParsedPage struct {
	Comments    []models.Comment
	HasNextPage bool
	NextCursor  string
	CursorParam string // "min_id" or "max_id" when known
	TotalCount  *int
}

// CommentDeduplicator preserves insertion order while deduplicating comments by ID.
type CommentDeduplicator struct {
	order []string
	items map[string]models.Comment
}

// NewDeduplicator creates an empty CommentDeduplicator.
func NewDeduplicator() *CommentDeduplicator {
	return &CommentDeduplicator{
		items: make(map[string]models.Comment),
	}
}

// Add inserts a comment or merges richer metadata if already seen.
// Returns true if the comment is newly seen.
func (d *CommentDeduplicator) Add(c models.Comment) bool {
	existing, exists := d.items[c.ID]
	if !exists {
		d.order = append(d.order, c.ID)
		d.items[c.ID] = c
		return true
	}

	if existing.FullName == "" && c.FullName != "" {
		existing.FullName = c.FullName
	}
	if existing.UserID == "" && c.UserID != "" {
		existing.UserID = c.UserID
	}
	if c.LikeCount > existing.LikeCount {
		existing.LikeCount = c.LikeCount
	}
	if c.ReplyCount > existing.ReplyCount {
		existing.ReplyCount = c.ReplyCount
	}
	if !existing.IsVerified && c.IsVerified {
		existing.IsVerified = true
	}
	if existing.ParentID == "" && c.ParentID != "" {
		existing.ParentID = c.ParentID
		existing.IsReply = true
	} else if !existing.IsReply && c.IsReply {
		existing.IsReply = true
	}
	d.items[c.ID] = existing
	return false
}

// AddMany adds multiple comments and returns the number of newly added items.
func (d *CommentDeduplicator) AddMany(comments []models.Comment) int {
	added := 0
	for _, c := range comments {
		if d.Add(c) {
			added++
		}
	}
	return added
}

// Len returns the number of unique comments stored.
func (d *CommentDeduplicator) Len() int {
	return len(d.order)
}

// ToSlice returns stored comments in insertion order, optionally capped by limit (>0).
func (d *CommentDeduplicator) ToSlice(limit int) []models.Comment {
	n := len(d.order)
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]models.Comment, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, d.items[d.order[i]])
	}
	return out
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	default:
		return fmt.Sprint(v)
	}
}

func safeInt(v any) int {
	if v == nil {
		return 0
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err == nil {
			return n
		}
	}
	return 0
}

func safeInt64(v any) int64 {
	if v == nil {
		return 0
	}
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err == nil {
			return n
		}
	}
	return 0
}

func safeBool(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// ParseCommentNode parses a single comment object (REST v1, xdt GraphQL, or legacy GraphQL).
func ParseCommentNode(raw map[string]any, postShortcode, postURL, parentID string) (*models.Comment, []models.Comment) {
	if raw == nil {
		return nil, nil
	}

	commentIDVal := raw["pk"]
	if commentIDVal == nil {
		commentIDVal = raw["id"]
	}
	textVal, hasText := raw["text"]
	if commentIDVal == nil || !hasText || textVal == nil {
		return nil, nil
	}

	commentID := asString(commentIDVal)
	if commentID == "" {
		return nil, nil
	}

	userMap, _ := raw["user"].(map[string]any)
	if userMap == nil {
		userMap, _ = raw["owner"].(map[string]any)
	}

	var username, fullName, userID string
	var isVerified bool
	if userMap != nil {
		username = strings.TrimSpace(asString(userMap["username"]))
		fullName = strings.TrimSpace(asString(userMap["full_name"]))
		if uid := userMap["pk"]; uid != nil {
			userID = asString(uid)
		} else if uid := userMap["pk_id"]; uid != nil {
			userID = asString(uid)
		} else if uid := userMap["id"]; uid != nil {
			userID = asString(uid)
		}
		isVerified = safeBool(userMap["is_verified"])
	}

	var createdTS int64
	if v := raw["created_at_utc"]; v != nil {
		createdTS = safeInt64(v)
	} else if v := raw["created_at"]; v != nil {
		createdTS = safeInt64(v)
	} else if v := raw["created_time"]; v != nil {
		createdTS = safeInt64(v)
	}

	var likeCount int
	if v, ok := raw["comment_like_count"]; ok {
		likeCount = safeInt(v)
	} else if v, ok := raw["like_count"]; ok {
		likeCount = safeInt(v)
	} else if edgeLiked, ok := raw["edge_liked_by"].(map[string]any); ok {
		likeCount = safeInt(edgeLiked["count"])
	}

	var replyCount int
	if v, ok := raw["child_comment_count"]; ok {
		replyCount = safeInt(v)
	} else if threaded, ok := raw["edge_threaded_comments"].(map[string]any); ok {
		replyCount = safeInt(threaded["count"])
	}

	resolvedParent := parentID
	if resolvedParent == "" && raw["parent_comment_id"] != nil {
		if pid := strings.TrimSpace(asString(raw["parent_comment_id"])); pid != "" && pid != "0" {
			resolvedParent = pid
		}
	}
	if resolvedParent == "" && raw["replied_to_comment_id"] != nil {
		if pid := strings.TrimSpace(asString(raw["replied_to_comment_id"])); pid != "" && pid != "0" {
			resolvedParent = pid
		}
	}

	text := ""
	if s, ok := textVal.(string); ok {
		text = strings.TrimSpace(s)
	}

	var nested []models.Comment
	if previews, ok := raw["preview_child_comments"].([]any); ok {
		for _, item := range previews {
			if childMap, ok := item.(map[string]any); ok {
				if child, _ := ParseCommentNode(childMap, postShortcode, postURL, commentID); child != nil {
					nested = append(nested, *child)
				}
			}
		}
	}

	if threaded, ok := raw["edge_threaded_comments"].(map[string]any); ok {
		if edges, ok := threaded["edges"].([]any); ok {
			for _, edgeItem := range edges {
				if edgeMap, ok := edgeItem.(map[string]any); ok {
					if node, ok := edgeMap["node"].(map[string]any); ok {
						if child, _ := ParseCommentNode(node, postShortcode, postURL, commentID); child != nil {
							nested = append(nested, *child)
						}
					}
				}
			}
		}
	}

	if len(nested) > replyCount {
		replyCount = len(nested)
	}

	comment := &models.Comment{
		ID:                 commentID,
		ParentID:           resolvedParent,
		IsReply:            resolvedParent != "",
		Username:           username,
		FullName:           fullName,
		UserID:             userID,
		IsVerified:         isVerified,
		Text:               text,
		CreatedAt:          models.FormatTimestamp(createdTS),
		CreatedAtTimestamp: createdTS,
		LikeCount:          likeCount,
		ReplyCount:         replyCount,
		PostShortcode:      postShortcode,
		PostURL:            postURL,
	}

	return comment, nested
}

// ParseRESTv1Payload parses `/api/v1/media/{id}/comments/` or `/child_comments/` JSON.
func ParseRESTv1Payload(payload map[string]any, postShortcode, postURL, parentID string, includePreviewReplies bool) ParsedPage {
	var page ParsedPage
	if payload == nil {
		return page
	}

	rawList, ok := payload["comments"].([]any)
	if !ok {
		rawList, _ = payload["child_comments"].([]any)
	}

	for _, item := range rawList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		comment, previews := ParseCommentNode(m, postShortcode, postURL, parentID)
		if comment != nil {
			page.Comments = append(page.Comments, *comment)
			if includePreviewReplies && len(previews) > 0 {
				page.Comments = append(page.Comments, previews...)
			}
		}
	}

	nextCursor := asString(payload["next_min_id"])
	if nextCursor != "" {
		page.NextCursor = nextCursor
		page.CursorParam = "min_id"
		page.HasNextPage = true
	} else if maxCur := asString(payload["next_max_id"]); maxCur != "" {
		page.NextCursor = maxCur
		page.CursorParam = "max_id"
		page.HasNextPage = true
	} else {
		page.HasNextPage = safeBool(payload["has_more_comments"]) ||
			safeBool(payload["has_more_headload_comments"]) ||
			safeBool(payload["has_more_tail_child_comments"])
	}

	if v, ok := payload["comment_count"]; ok && v != nil {
		n := safeInt(v)
		page.TotalCount = &n
	} else if v, ok := payload["child_comment_count"]; ok && v != nil {
		n := safeInt(v)
		page.TotalCount = &n
	}

	return page
}

func extractConnection(conn map[string]any, postShortcode, postURL, parentID string, includePreviewReplies bool) ParsedPage {
	var page ParsedPage
	if edges, ok := conn["edges"].([]any); ok {
		for _, edgeItem := range edges {
			edgeMap, ok := edgeItem.(map[string]any)
			if !ok {
				continue
			}
			node, ok := edgeMap["node"].(map[string]any)
			if !ok {
				continue
			}
			comment, previews := ParseCommentNode(node, postShortcode, postURL, parentID)
			if comment != nil {
				page.Comments = append(page.Comments, *comment)
				if includePreviewReplies && len(previews) > 0 {
					page.Comments = append(page.Comments, previews...)
				}
			}
		}
	}

	if pageInfo, ok := conn["page_info"].(map[string]any); ok {
		page.HasNextPage = safeBool(pageInfo["has_next_page"])
		if endCursor := asString(pageInfo["end_cursor"]); endCursor != "" {
			page.NextCursor = endCursor
		}
	}

	if v, ok := conn["count"]; ok && v != nil {
		n := safeInt(v)
		page.TotalCount = &n
	}

	return page
}

// ExtractCommentsFromPayload recursively discovers and parses comments from REST v1 or GraphQL JSON.
func ExtractCommentsFromPayload(payload any, postShortcode, postURL string, includePreviewReplies bool) ParsedPage {
	return ExtractCommentsFromPayloadWithParent(payload, postShortcode, postURL, "", includePreviewReplies)
}

// ExtractCommentsFromPayloadWithParent recursively discovers and parses comments from REST v1 or GraphQL JSON,
// applying parentID to child-comment payloads whose items omit parent_comment_id.
func ExtractCommentsFromPayloadWithParent(payload any, postShortcode, postURL, parentID string, includePreviewReplies bool) ParsedPage {
	root, ok := payload.(map[string]any)
	if !ok || root == nil {
		return ParsedPage{}
	}

	if _, hasComments := root["comments"]; hasComments {
		restPage := ParseRESTv1Payload(root, postShortcode, postURL, parentID, includePreviewReplies)
		if len(restPage.Comments) > 0 || restPage.TotalCount != nil {
			return restPage
		}
	}
	if _, hasChild := root["child_comments"]; hasChild {
		resolvedParent := parentID
		if resolvedParent == "" {
			if pc, ok := root["parent_comment"].(map[string]any); ok {
				resolvedParent = asString(pc["pk"])
				if resolvedParent == "" {
					resolvedParent = asString(pc["id"])
				}
			}
		}
		if resolvedParent == "" {
			resolvedParent = asString(root["parent_comment_id"])
		}
		restPage := ParseRESTv1Payload(root, postShortcode, postURL, resolvedParent, includePreviewReplies)
		if len(restPage.Comments) > 0 || restPage.TotalCount != nil {
			return restPage
		}
	}

	var combined ParsedPage
	dedup := NewDeduplicator()

	var walk func(obj any, activeParent string)
	walk = func(obj any, activeParent string) {
		switch node := obj.(type) {
		case []any:
			for _, elem := range node {
				walk(elem, activeParent)
			}
		case map[string]any:
			nodeParent := activeParent
			if pid := asString(node["parent_comment_id"]); pid != "" && pid != "0" {
				nodeParent = pid
			}
			enclosingID := asString(node["pk"])
			if enclosingID == "" {
				enclosingID = asString(node["id"])
			}

			for key, val := range node {
				subMap, isMap := val.(map[string]any)
				if !isMap {
					if _, isSlice := val.([]any); isSlice {
						walk(val, nodeParent)
					}
					continue
				}
				keyLower := strings.ToLower(key)
				isChildConn := strings.Contains(keyLower, "child_comments") ||
					keyLower == "edge_threaded_comments"
				isConn := isChildConn ||
					strings.Contains(keyLower, "comments__connection") ||
					keyLower == "edge_media_to_parent_comment" ||
					keyLower == "edge_media_to_comment"

				if isConn {
					if _, hasEdges := subMap["edges"].([]any); hasEdges {
						if isChildConn && !includePreviewReplies {
							continue
						}
						connParent := nodeParent
						if isChildConn && connParent == "" {
							connParent = enclosingID
						}
						subPage := extractConnection(subMap, postShortcode, postURL, connParent, includePreviewReplies)
						dedup.AddMany(subPage.Comments)
						if subPage.HasNextPage {
							combined.HasNextPage = true
						}
						if subPage.NextCursor != "" && combined.NextCursor == "" {
							combined.NextCursor = subPage.NextCursor
						}
						if subPage.TotalCount != nil && combined.TotalCount == nil {
							combined.TotalCount = subPage.TotalCount
						}
						continue
					}
				}
				walk(subMap, nodeParent)
			}
		}
	}

	walk(root, parentID)
	combined.Comments = dedup.ToSlice(0)
	return combined
}
