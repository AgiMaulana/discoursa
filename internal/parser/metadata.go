package parser

import (
	"regexp"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

var hashtagExtractRe = regexp.MustCompile(`#([\p{L}\p{N}_]+)`)

func extractHashtags(caption string) []string {
	if strings.TrimSpace(caption) == "" {
		return nil
	}
	matches := hashtagExtractRe.FindAllStringSubmatch(caption, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		tag := "#" + strings.ToLower(m[1])
		if !seen[tag] {
			seen[tag] = true
			out = append(out, tag)
		}
	}
	return out
}

func safeIntPtr(m map[string]any, keys ...string) *int {
	for _, k := range keys {
		v, exists := m[k]
		if !exists || v == nil {
			continue
		}
		// Explicitly handle numeric types and numeric strings so 0 is preserved distinct from missing.
		switch t := v.(type) {
		case float64:
			n := int(t)
			return &n
		case int:
			n := t
			return &n
		case int64:
			n := int(t)
			return &n
		case string:
			if strings.TrimSpace(t) == "" {
				continue
			}
			n := safeInt(t)
			return &n
		}
	}
	return nil
}

func mediaMatchesTarget(node map[string]any, targetShortcode, targetMediaID string) bool {
	if node == nil {
		return false
	}
	code := strings.TrimSpace(asString(node["code"]))
	if code == "" {
		code = strings.TrimSpace(asString(node["shortcode"]))
	}
	if targetShortcode != "" && code != "" {
		return code == targetShortcode
	}
	pk := strings.SplitN(strings.TrimSpace(asString(node["pk"])), "_", 2)[0]
	if pk == "" {
		pk = strings.SplitN(strings.TrimSpace(asString(node["id"])), "_", 2)[0]
	}
	if targetMediaID != "" && pk != "" {
		return pk == targetMediaID
	}
	return false
}

// ExtractPostMetadataFromPayload inspects a REST v1 (/api/v1/media/{id}/info/) or GraphQL JSON payload
// and extracts public post/Reel + creator metadata ONLY for a media object whose shortcode or media ID
// matches the requested target. Returns nil when no matching media object is present.
func ExtractPostMetadataFromPayload(payload any, targetShortcode, targetMediaID, source string) *models.PostMetadata {
	var matched map[string]any

	var walk func(obj any)
	walk = func(obj any) {
		if matched != nil {
			return
		}
		switch node := obj.(type) {
		case []any:
			for _, elem := range node {
				walk(elem)
				if matched != nil {
					return
				}
			}
		case map[string]any:
			// Check if this map looks like a media object matching targetShortcode / targetMediaID.
			if mediaMatchesTarget(node, targetShortcode, targetMediaID) {
				_, hasCaption := node["caption"]
				_, hasEdgeCaption := node["edge_media_to_caption"]
				_, hasUser := node["user"]
				_, hasOwner := node["owner"]
				_, hasMediaType := node["media_type"]
				_, hasTypeName := node["__typename"]
				if hasCaption || hasEdgeCaption || hasUser || hasOwner || hasMediaType || hasTypeName {
					matched = node
					return
				}
			}
			for _, v := range node {
				switch v.(type) {
				case map[string]any, []any:
					walk(v)
					if matched != nil {
						return
					}
				}
			}
		}
	}
	walk(payload)

	if matched == nil {
		return nil
	}

	pm := &models.PostMetadata{
		Shortcode:       targetShortcode,
		MediaID:         targetMediaID,
		CollectedAt:     time.Now().UTC().Format(time.RFC3339),
		Source:          source,
		FieldProvenance: map[string]string{},
	}

	if code := strings.TrimSpace(asString(matched["code"])); code != "" {
		pm.Shortcode = code
	} else if code := strings.TrimSpace(asString(matched["shortcode"])); code != "" {
		pm.Shortcode = code
	}
	if pk := strings.SplitN(strings.TrimSpace(asString(matched["pk"])), "_", 2)[0]; pk != "" {
		pm.MediaID = pk
	}

	// Author / Creator
	owner, _ := matched["user"].(map[string]any)
	if owner == nil {
		owner, _ = matched["owner"].(map[string]any)
	}
	if owner != nil {
		pm.AuthorHandle = strings.TrimSpace(asString(owner["username"]))
		pm.AuthorFullName = strings.TrimSpace(asString(owner["full_name"]))
		if uid := owner["pk"]; uid != nil {
			pm.AuthorUserID = asString(uid)
		} else if uid := owner["id"]; uid != nil {
			pm.AuthorUserID = asString(uid)
		}
		pm.AuthorVerified = safeBool(owner["is_verified"])
		if pm.AuthorHandle != "" || pm.AuthorUserID != "" {
			pm.FieldProvenance["author"] = "observed"
		}
		if fc := safeIntPtr(owner, "follower_count"); fc != nil {
			pm.CreatorFollowerCount = fc
			pm.FieldProvenance["creator_follower_count"] = "observed"
		} else if edge, ok := owner["edge_followed_by"].(map[string]any); ok {
			if fc := safeIntPtr(edge, "count"); fc != nil {
				pm.CreatorFollowerCount = fc
				pm.FieldProvenance["creator_follower_count"] = "observed"
			}
		}
		if fgc := safeIntPtr(owner, "following_count"); fgc != nil {
			pm.CreatorFollowingCount = fgc
			pm.FieldProvenance["creator_following_count"] = "observed"
		} else if edge, ok := owner["edge_follow"].(map[string]any); ok {
			if fgc := safeIntPtr(edge, "count"); fgc != nil {
				pm.CreatorFollowingCount = fgc
				pm.FieldProvenance["creator_following_count"] = "observed"
			}
		}
		if mc := safeIntPtr(owner, "media_count"); mc != nil {
			pm.CreatorMediaCount = mc
			pm.FieldProvenance["creator_media_count"] = "observed"
		} else if edge, ok := owner["edge_owner_to_timeline_media"].(map[string]any); ok {
			if mc := safeIntPtr(edge, "count"); mc != nil {
				pm.CreatorMediaCount = mc
				pm.FieldProvenance["creator_media_count"] = "observed"
			}
		}
	}

	// Caption
	if capMap, ok := matched["caption"].(map[string]any); ok {
		pm.Caption = strings.TrimSpace(asString(capMap["text"]))
	} else if capStr, ok := matched["caption"].(string); ok {
		pm.Caption = strings.TrimSpace(capStr)
	} else if edgeCap, ok := matched["edge_media_to_caption"].(map[string]any); ok {
		if edges, ok := edgeCap["edges"].([]any); ok && len(edges) > 0 {
			if e0, ok := edges[0].(map[string]any); ok {
				if n0, ok := e0["node"].(map[string]any); ok {
					pm.Caption = strings.TrimSpace(asString(n0["text"]))
				}
			}
		}
	}
	if pm.Caption != "" {
		pm.FieldProvenance["caption"] = "observed"
		pm.Hashtags = extractHashtags(pm.Caption)
	}

	// Format / product_type / media_type / __typename
	prodType := strings.ToLower(strings.TrimSpace(asString(matched["product_type"])))
	typeName := strings.ToLower(strings.TrimSpace(asString(matched["__typename"])))
	mediaType := safeInt(matched["media_type"])
	switch {
	case prodType == "clips" || prodType == "reels":
		pm.Format = "reel"
	case prodType == "igtv":
		pm.Format = "tv"
	case mediaType == 8 || strings.Contains(typeName, "sidecar"):
		pm.Format = "carousel"
	case mediaType == 2 || strings.Contains(typeName, "video"):
		if safeBool(matched["is_video"]) && strings.Contains(prodType, "clip") {
			pm.Format = "reel"
		} else {
			pm.Format = "video"
		}
	case mediaType == 1 || strings.Contains(typeName, "image"):
		pm.Format = "post"
	}
	if pm.Format != "" {
		pm.FieldProvenance["format"] = "observed"
	}

	// Published timestamp
	var takenAt int64
	if v := matched["taken_at"]; v != nil {
		takenAt = safeInt64(v)
	} else if v := matched["taken_at_timestamp"]; v != nil {
		takenAt = safeInt64(v)
	}
	if takenAt > 0 {
		pm.PublishedAtTimestamp = takenAt
		pm.PublishedAt = models.FormatTimestamp(takenAt)
		pm.FieldProvenance["published_at"] = "observed"
	}

	// Public counters (distinguish hidden/disabled like count when like_and_view_counts_disabled is true)
	countsDisabled := safeBool(matched["like_and_view_counts_disabled"])
	if !countsDisabled {
		if lc := safeIntPtr(matched, "like_count"); lc != nil && *lc >= 0 {
			pm.LikeCount = lc
			pm.FieldProvenance["like_count"] = "observed"
		} else if edge, ok := matched["edge_media_preview_like"].(map[string]any); ok {
			if lc := safeIntPtr(edge, "count"); lc != nil && *lc >= 0 {
				pm.LikeCount = lc
				pm.FieldProvenance["like_count"] = "observed"
			}
		}
	} else {
		pm.FieldProvenance["like_count"] = "hidden"
	}

	if cc := safeIntPtr(matched, "comment_count"); cc != nil && *cc >= 0 {
		pm.CommentCount = cc
		pm.FieldProvenance["comment_count"] = "observed"
	} else if edge, ok := matched["edge_media_to_parent_comment"].(map[string]any); ok {
		if cc := safeIntPtr(edge, "count"); cc != nil && *cc >= 0 {
			pm.CommentCount = cc
			pm.FieldProvenance["comment_count"] = "observed"
		}
	} else if edge, ok := matched["edge_media_to_comment"].(map[string]any); ok {
		if cc := safeIntPtr(edge, "count"); cc != nil && *cc >= 0 {
			pm.CommentCount = cc
			pm.FieldProvenance["comment_count"] = "observed"
		}
	}

	if vc := safeIntPtr(matched, "view_count", "video_view_count"); vc != nil && *vc >= 0 {
		pm.ViewCount = vc
		pm.FieldProvenance["view_count"] = "observed"
	}
	if pc := safeIntPtr(matched, "play_count", "video_play_count"); pc != nil && *pc >= 0 {
		pm.PlayCount = pc
		pm.FieldProvenance["play_count"] = "observed"
	}

	return pm
}

// MergePostMetadata fills missing fields on dst from src without overwriting existing observed values.
func MergePostMetadata(dst, src *models.PostMetadata) *models.PostMetadata {
	if dst == nil {
		return src
	}
	if src == nil {
		return dst
	}
	if dst.FieldProvenance == nil {
		dst.FieldProvenance = map[string]string{}
	}
	if dst.AuthorHandle == "" && src.AuthorHandle != "" {
		dst.AuthorHandle = src.AuthorHandle
		dst.AuthorUserID = src.AuthorUserID
		dst.AuthorFullName = src.AuthorFullName
		dst.AuthorVerified = src.AuthorVerified
		dst.FieldProvenance["author"] = src.FieldProvenance["author"]
	}
	if dst.Caption == "" && src.Caption != "" {
		dst.Caption = src.Caption
		dst.Hashtags = src.Hashtags
		dst.FieldProvenance["caption"] = src.FieldProvenance["caption"]
	}
	if (dst.Format == "" || dst.Format == "unknown") && src.Format != "" {
		dst.Format = src.Format
		dst.FieldProvenance["format"] = src.FieldProvenance["format"]
	}
	if dst.PublishedAt == "" && src.PublishedAt != "" {
		dst.PublishedAt = src.PublishedAt
		dst.PublishedAtTimestamp = src.PublishedAtTimestamp
		dst.FieldProvenance["published_at"] = src.FieldProvenance["published_at"]
	}
	if dst.LikeCount == nil && src.LikeCount != nil {
		dst.LikeCount = src.LikeCount
		dst.FieldProvenance["like_count"] = src.FieldProvenance["like_count"]
	}
	if dst.CommentCount == nil && src.CommentCount != nil {
		dst.CommentCount = src.CommentCount
		dst.FieldProvenance["comment_count"] = src.FieldProvenance["comment_count"]
	}
	if dst.ViewCount == nil && src.ViewCount != nil {
		dst.ViewCount = src.ViewCount
		dst.FieldProvenance["view_count"] = src.FieldProvenance["view_count"]
	}
	if dst.PlayCount == nil && src.PlayCount != nil {
		dst.PlayCount = src.PlayCount
		dst.FieldProvenance["play_count"] = src.FieldProvenance["play_count"]
	}
	if dst.CreatorFollowerCount == nil && src.CreatorFollowerCount != nil {
		dst.CreatorFollowerCount = src.CreatorFollowerCount
		dst.FieldProvenance["creator_follower_count"] = src.FieldProvenance["creator_follower_count"]
	}
	if dst.CreatorFollowingCount == nil && src.CreatorFollowingCount != nil {
		dst.CreatorFollowingCount = src.CreatorFollowingCount
		dst.FieldProvenance["creator_following_count"] = src.FieldProvenance["creator_following_count"]
	}
	if dst.CreatorMediaCount == nil && src.CreatorMediaCount != nil {
		dst.CreatorMediaCount = src.CreatorMediaCount
		dst.FieldProvenance["creator_media_count"] = src.FieldProvenance["creator_media_count"]
	}
	return dst
}
