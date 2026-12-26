package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
)

func ttAsString(v any) string {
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

func ttSafeInt(v any) int {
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

func ttSafeInt64(v any) int64 {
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

func ttSafeBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case int:
		return t != 0
	case int64:
		return t != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1"
	}
	return false
}

func ttIntPtr(v any) *int {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case int:
		n := t
		return &n
	case int64:
		n := int(t)
		return &n
	case float64:
		n := int(t)
		return &n
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err == nil {
			return &n
		}
	}
	return nil
}

// parseTikTokCommentNode parses a single TikTok comment object and any inline preview replies.
func parseTikTokCommentNode(raw map[string]any, videoID, postURL, parentID string) (*models.Comment, []models.Comment) {
	if raw == nil {
		return nil, nil
	}

	cidVal := raw["cid"]
	if cidVal == nil {
		cidVal = raw["id"]
	}
	textVal, hasText := raw["text"]
	if cidVal == nil || !hasText || textVal == nil {
		return nil, nil
	}

	commentID := strings.TrimSpace(ttAsString(cidVal))
	if commentID == "" {
		return nil, nil
	}

	var username, fullName, userID string
	var isVerified bool
	if userMap, ok := raw["user"].(map[string]any); ok {
		username = strings.TrimSpace(ttAsString(userMap["unique_id"]))
		fullName = strings.TrimSpace(ttAsString(userMap["nickname"]))
		userID = strings.TrimSpace(ttAsString(userMap["uid"]))
		if userID == "" {
			userID = strings.TrimSpace(ttAsString(userMap["sec_uid"]))
		}
		if strings.TrimSpace(ttAsString(userMap["custom_verify"])) != "" ||
			strings.TrimSpace(ttAsString(userMap["enterprise_verify_reason"])) != "" ||
			ttSafeBool(userMap["verified"]) {
			isVerified = true
		}
	}

	createdTS := ttSafeInt64(raw["create_time"])
	likeCount := ttSafeInt(raw["digg_count"])
	replyCount := ttSafeInt(raw["reply_comment_total"])

	resolvedParent := parentID
	if rtrid := strings.TrimSpace(ttAsString(raw["reply_to_reply_id"])); rtrid != "" && rtrid != "0" {
		resolvedParent = rtrid
	}
	if resolvedParent == "" {
		rid := strings.TrimSpace(ttAsString(raw["reply_id"]))
		if rid != "" && rid != "0" {
			resolvedParent = rid
		}
	}

	text := strings.TrimSpace(ttAsString(textVal))

	var nested []models.Comment
	if replies, ok := raw["reply_comment"].([]any); ok {
		for _, item := range replies {
			if childMap, ok := item.(map[string]any); ok {
				if child, _ := parseTikTokCommentNode(childMap, videoID, postURL, commentID); child != nil {
					nested = append(nested, *child)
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
		PostShortcode:      videoID,
		PostURL:            postURL,
	}

	return comment, nested
}

// parseTikTokCommentsPayload parses `/api/comment/list/` or `/api/comment/list/reply/` JSON.
func parseTikTokCommentsPayload(payload map[string]any, videoID, postURL, parentID string, includePreviewReplies bool) parser.ParsedPage {
	var page parser.ParsedPage
	if payload == nil {
		return page
	}

	if rawList, ok := payload["comments"].([]any); ok {
		for _, item := range rawList {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			comment, previews := parseTikTokCommentNode(m, videoID, postURL, parentID)
			if comment != nil {
				page.Comments = append(page.Comments, *comment)
				if includePreviewReplies && len(previews) > 0 {
					page.Comments = append(page.Comments, previews...)
				}
			}
		}
	}

	page.HasNextPage = ttSafeBool(payload["has_more"])
	if cursorVal := payload["cursor"]; cursorVal != nil {
		next := strings.TrimSpace(ttAsString(cursorVal))
		if next != "" {
			page.NextCursor = next
		}
	}

	if v, ok := payload["total"]; ok && v != nil {
		n := ttSafeInt(v)
		page.TotalCount = &n
	}

	return page
}

// extractTikTokPostMetadata extracts best-effort public video/creator metadata from
// TikTok's `__UNIVERSAL_DATA_FOR_REHYDRATION__` or item detail JSON payload.
func extractTikTokPostMetadata(payload map[string]any, videoID, originalURL, source string) *models.PostMetadata {
	if payload == nil {
		return nil
	}

	itemStruct := findTikTokItemStruct(payload)
	if itemStruct == nil {
		return nil
	}

	meta := &models.PostMetadata{
		Shortcode:   videoID,
		MediaID:     videoID,
		OriginalURL: originalURL,
		Format:      "video",
		CollectedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      source,
		FieldProvenance: map[string]string{
			"platform": "observed",
		},
	}

	if id := strings.TrimSpace(ttAsString(itemStruct["id"])); id != "" {
		meta.MediaID = id
		if meta.Shortcode == "" {
			meta.Shortcode = id
		}
	}

	if desc := strings.TrimSpace(ttAsString(itemStruct["desc"])); desc != "" {
		meta.Caption = desc
		meta.FieldProvenance["caption"] = "observed"
	}

	if ts := ttSafeInt64(itemStruct["createTime"]); ts > 0 {
		meta.PublishedAtTimestamp = ts
		meta.PublishedAt = models.FormatTimestamp(ts)
		meta.FieldProvenance["published_at"] = "observed"
	}

	if author, ok := itemStruct["author"].(map[string]any); ok {
		meta.AuthorUserID = strings.TrimSpace(ttAsString(author["id"]))
		meta.AuthorHandle = strings.TrimSpace(ttAsString(author["uniqueId"]))
		meta.AuthorFullName = strings.TrimSpace(ttAsString(author["nickname"]))
		meta.AuthorVerified = ttSafeBool(author["verified"])
		if meta.AuthorHandle != "" {
			meta.FieldProvenance["author_handle"] = "observed"
		}
	}

	if stats, ok := itemStruct["stats"].(map[string]any); ok {
		if v := ttIntPtr(stats["diggCount"]); v != nil {
			meta.LikeCount = v
			meta.FieldProvenance["like_count"] = "observed"
		}
		if v := ttIntPtr(stats["commentCount"]); v != nil {
			meta.CommentCount = v
			meta.FieldProvenance["comment_count"] = "observed"
		}
		if v := ttIntPtr(stats["playCount"]); v != nil {
			meta.PlayCount = v
			meta.ViewCount = v
			meta.FieldProvenance["play_count"] = "observed"
		}
	}

	if authorStats, ok := itemStruct["authorStats"].(map[string]any); ok {
		meta.CreatorFollowerCount = ttIntPtr(authorStats["followerCount"])
		meta.CreatorFollowingCount = ttIntPtr(authorStats["followingCount"])
		meta.CreatorMediaCount = ttIntPtr(authorStats["videoCount"])
	}

	if challenges, ok := itemStruct["challenges"].([]any); ok {
		for _, ch := range challenges {
			if m, ok := ch.(map[string]any); ok {
				if title := strings.TrimSpace(ttAsString(m["title"])); title != "" {
					meta.Hashtags = append(meta.Hashtags, "#"+strings.TrimPrefix(title, "#"))
				}
			}
		}
	}

	return meta
}

func findTikTokItemStruct(root map[string]any) map[string]any {
	if item, ok := root["itemStruct"].(map[string]any); ok {
		return item
	}
	if itemInfo, ok := root["itemInfo"].(map[string]any); ok {
		if item, ok := itemInfo["itemStruct"].(map[string]any); ok {
			return item
		}
	}
	if defaultScope, ok := root["__DEFAULT_SCOPE__"].(map[string]any); ok {
		if videoDetail, ok := defaultScope["webapp.video-detail"].(map[string]any); ok {
			if itemInfo, ok := videoDetail["itemInfo"].(map[string]any); ok {
				if item, ok := itemInfo["itemStruct"].(map[string]any); ok {
					return item
				}
			}
		}
	}
	return nil
}
