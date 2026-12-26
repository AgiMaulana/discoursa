package xsource

import (
	"strconv"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// ParsedPage holds comments, pagination cursor, and optional root tweet metadata from a TweetDetail response.
type ParsedPage struct {
	Comments     []models.Comment
	PostMetadata *models.PostMetadata
	TotalCount   *int
	NextCursor   string
	ReplyCursors []string // module-level ShowMore / ShowMoreThreads cursors for nested replies
	HasNextPage  bool
}

// ParseTweetDetailPayload extracts the root tweet metadata, replies, and bottom pagination cursor
// from an X GraphQL TweetDetail JSON payload.
func ParseTweetDetailPayload(payload any, rootTweetID, canonicalURL, source string) ParsedPage {
	out := ParsedPage{}
	rootMap, ok := payload.(map[string]any)
	if !ok {
		return out
	}

	data := getMap(rootMap, "data")
	conv := getMap(data, "threaded_conversation_with_injections_v2")
	instructions := getSlice(conv, "instructions")
	if len(instructions) == 0 {
		return out
	}

	seenCursors := make(map[string]struct{})
	for _, rawInst := range instructions {
		inst, ok := rawInst.(map[string]any)
		if !ok {
			continue
		}
		instType := asString(inst["type"])
		switch instType {
		case "TimelineAddEntries":
			for _, rawEntry := range getSlice(inst, "entries") {
				entry, ok := rawEntry.(map[string]any)
				if !ok {
					continue
				}
				entryID := asString(entry["entryId"])
				content := getMap(entry, "content")
				if content == nil {
					continue
				}

				if isCursorEntry(entryID, content) {
					cursorVal, cursorType := extractCursor(content)
					if cursorVal != "" && isForwardCursor(cursorType, entryID) {
						if _, dup := seenCursors[cursorVal]; !dup {
							seenCursors[cursorVal] = struct{}{}
							out.NextCursor = cursorVal
							out.HasNextPage = true
						}
					}
					continue
				}

				// Direct tweet entry (often root tweet or single reply)
				if itemContent := getMap(content, "itemContent"); itemContent != nil {
					if res := unwrapTweetResult(getMap(getMap(itemContent, "tweet_results"), "result")); res != nil {
						handleTweet(res, rootTweetID, canonicalURL, source, &out)
					}
					continue
				}

				// Conversation thread module containing nested replies
				for _, rawItem := range getSlice(content, "items") {
					item, ok := rawItem.(map[string]any)
					if !ok {
						continue
					}
					itemContent := getMap(getMap(item, "item"), "itemContent")
					if itemContent == nil {
						continue
					}
					if res := unwrapTweetResult(getMap(getMap(itemContent, "tweet_results"), "result")); res != nil {
						handleTweet(res, rootTweetID, canonicalURL, source, &out)
					}
					if cursorVal, cursorType := extractCursor(itemContent); cursorVal != "" && isForwardCursor(cursorType, asString(item["entryId"])) {
						if _, dup := seenCursors[cursorVal]; !dup {
							seenCursors[cursorVal] = struct{}{}
							out.ReplyCursors = append(out.ReplyCursors, cursorVal)
						}
					}
				}
			}

		case "TimelineAddToModule":
			for _, rawItem := range getSlice(inst, "moduleItems") {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				itemContent := getMap(getMap(item, "item"), "itemContent")
				if itemContent == nil {
					continue
				}
				if res := unwrapTweetResult(getMap(getMap(itemContent, "tweet_results"), "result")); res != nil {
					handleTweet(res, rootTweetID, canonicalURL, source, &out)
				}
			}
		}
	}

	return out
}

func handleTweet(res map[string]any, rootTweetID, canonicalURL, source string, out *ParsedPage) {
	restID := asString(res["rest_id"])
	if restID == "" {
		return
	}
	legacy := getMap(res, "legacy")
	if legacy == nil {
		return
	}

	authorID, handle, fullName, verified := extractAuthor(res)
	text := extractTweetText(res, legacy)
	ts := parseTwitterTimestamp(asString(legacy["created_at"]))
	likes := asInt(legacy["favorite_count"])
	replies := asInt(legacy["reply_count"])

	if restID == rootTweetID {
		pm := &models.PostMetadata{
			Shortcode:            restID,
			MediaID:              restID,
			OriginalURL:          canonicalURL,
			Format:               "tweet",
			AuthorUserID:         authorID,
			AuthorHandle:         handle,
			AuthorFullName:       fullName,
			AuthorVerified:       verified,
			Caption:              text,
			Hashtags:             extractHashtags(legacy),
			PublishedAt:          models.FormatTimestamp(ts),
			PublishedAtTimestamp: ts,
			LikeCount:            intPtr(likes),
			CommentCount:         intPtr(replies),
			CollectedAt:          time.Now().UTC().Format(time.RFC3339),
			Source:               source,
			FieldProvenance: map[string]string{
				"format":        "observed",
				"like_count":    "observed",
				"comment_count": "observed",
			},
		}
		if viewsStr := asString(getMap(res, "views")["count"]); viewsStr != "" {
			if v, err := strconv.Atoi(viewsStr); err == nil {
				pm.ViewCount = intPtr(v)
				pm.FieldProvenance["view_count"] = "observed"
			}
		}
		out.PostMetadata = pm
		if out.TotalCount == nil {
			tc := replies
			out.TotalCount = &tc
		}
		return
	}

	inReplyTo := asString(legacy["in_reply_to_status_id_str"])
	isReply := inReplyTo != "" && inReplyTo != rootTweetID
	parentID := ""
	if isReply {
		parentID = inReplyTo
	}

	out.Comments = append(out.Comments, models.Comment{
		ID:                 restID,
		ParentID:           parentID,
		IsReply:            isReply,
		Username:           handle,
		FullName:           fullName,
		UserID:             authorID,
		IsVerified:         verified,
		Text:               text,
		CreatedAt:          models.FormatTimestamp(ts),
		CreatedAtTimestamp: ts,
		LikeCount:          likes,
		ReplyCount:         replies,
		PostShortcode:      rootTweetID,
		PostURL:            canonicalURL,
	})
}

func unwrapTweetResult(res map[string]any) map[string]any {
	if res == nil {
		return nil
	}
	tn := asString(res["__typename"])
	if tn == "TweetWithVisibilityResults" {
		if inner := getMap(res, "tweet"); inner != nil {
			return inner
		}
	}
	if tn == "TweetTombstone" || tn == "TweetUnavailable" {
		return nil
	}
	return res
}

func extractAuthor(res map[string]any) (userID, handle, fullName string, verified bool) {
	userRes := getMap(getMap(getMap(res, "core"), "user_results"), "result")
	if userRes == nil {
		return "", "", "", false
	}
	userID = asString(userRes["rest_id"])
	if legacy := getMap(userRes, "legacy"); legacy != nil {
		handle = asString(legacy["screen_name"])
		fullName = asString(legacy["name"])
		if v, ok := legacy["verified"].(bool); ok && v {
			verified = true
		}
	}
	if core := getMap(userRes, "core"); core != nil {
		if handle == "" {
			handle = asString(core["screen_name"])
		}
		if fullName == "" {
			fullName = asString(core["name"])
		}
	}
	if bv, ok := userRes["is_blue_verified"].(bool); ok && bv {
		verified = true
	}
	return userID, handle, fullName, verified
}

func extractTweetText(res, legacy map[string]any) string {
	if note := getMap(getMap(getMap(res, "note_tweet"), "note_tweet_results"), "result"); note != nil {
		if txt := asString(note["text"]); txt != "" {
			return txt
		}
	}
	return asString(legacy["full_text"])
}

func extractHashtags(legacy map[string]any) []string {
	tags := getSlice(getMap(legacy, "entities"), "hashtags")
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		if m, ok := raw.(map[string]any); ok {
			if t := strings.TrimSpace(asString(m["text"])); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func isCursorEntry(entryID string, content map[string]any) bool {
	if strings.HasPrefix(entryID, "cursor-") {
		return true
	}
	return asString(content["entryType"]) == "TimelineTimelineCursor" ||
		asString(content["itemType"]) == "TimelineTimelineCursor"
}

func extractCursor(content map[string]any) (value, cursorType string) {
	value = asString(content["value"])
	cursorType = asString(content["cursorType"])
	if value == "" {
		if ic := getMap(content, "itemContent"); ic != nil {
			value = asString(ic["value"])
			if cursorType == "" {
				cursorType = asString(ic["cursorType"])
			}
		}
	}
	return value, cursorType
}

func isForwardCursor(cursorType, entryID string) bool {
	ct := strings.ToLower(cursorType)
	id := strings.ToLower(entryID)
	if ct == "bottom" || ct == "showmorethreads" || ct == "showmore" || ct == "showmorethreadsprompt" {
		return true
	}
	return strings.HasPrefix(id, "cursor-bottom") || strings.HasPrefix(id, "cursor-showmore")
}

func parseTwitterTimestamp(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if t, err := time.Parse(time.RubyDate, raw); err == nil {
		return t.Unix()
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Unix()
	}
	return 0
}

func getMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	v, _ := m[key].(map[string]any)
	return v
}

func getSlice(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	v, _ := m[key].([]any)
	return v
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return ""
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		return 0
	}
}

func intPtr(v int) *int {
	return &v
}
