package parser

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
)

const defaultYouTubeClientVersion = "2.20250101.00.00"

var (
	ytVideoIDRe       = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	ytPathSegmentRe   = regexp.MustCompile(`^/(shorts|embed|live|v)/([A-Za-z0-9_-]{11})(?:/|$)`)
	ytAPIKeyRe        = regexp.MustCompile(`"INNERTUBE_API_KEY"\s*:\s*"([^"]+)"`)
	ytClientVersionRe = regexp.MustCompile(`"INNERTUBE_CLIENT_VERSION"\s*:\s*"([^"]+)"`)
	ytInitialDataRe   = regexp.MustCompile(`(?:var\s+ytInitialData|window\["ytInitialData"\])\s*=\s*(\{)`)
	ytRelativeTimeRe  = regexp.MustCompile(`(?i)(\d+)\s+(second|minute|hour|day|week|month|year)s?\s+ago`)
	ytCompactCountRe  = regexp.MustCompile(`(?i)^([0-9]+(?:[.,][0-9]+)?)\s*([kmb])?$`)
	ytValidHosts      = map[string]struct{}{
		"youtube.com":     {},
		"www.youtube.com": {},
		"m.youtube.com":   {},
		"youtu.be":        {},
		"www.youtu.be":    {},
		"music.youtube.com": {},
	}
)

// YouTubeBootstrap holds API config and initial JSON extracted from a watch page.
type YouTubeBootstrap struct {
	APIKey        string
	ClientVersion string
	InitialData   map[string]any
}

// YouTubeParsedPage is a normalized page of YouTube comments from an InnerTube /next response.
type YouTubeParsedPage struct {
	Comments         []models.Comment
	NextCursor       string
	ReplyTokens      map[string]string // parent comment ID -> continuation token
	TotalCount       *int
	CommentsDisabled bool
}

// IsYouTubeURL reports whether raw looks like a YouTube URL (without accepting bare IDs).
func IsYouTubeURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	candidate := trimmed
	if !strings.Contains(candidate, "://") {
		if !strings.HasPrefix(strings.ToLower(candidate), "youtube.com") &&
			!strings.HasPrefix(strings.ToLower(candidate), "www.youtube.com") &&
			!strings.HasPrefix(strings.ToLower(candidate), "m.youtube.com") &&
			!strings.HasPrefix(strings.ToLower(candidate), "youtu.be") &&
			!strings.HasPrefix(strings.ToLower(candidate), "www.youtu.be") &&
			!strings.HasPrefix(strings.ToLower(candidate), "music.youtube.com") {
			return false
		}
		candidate = "https://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil {
		return false
	}
	_, ok := ytValidHosts[strings.ToLower(parsed.Hostname())]
	return ok
}

// ExtractYouTubeID extracts an 11-character video ID and format ("video" or "shorts")
// from a YouTube URL. When allowBareID is true, a bare 11-char video ID is also accepted.
func ExtractYouTubeID(raw string, allowBareID bool) (videoID string, format string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", fmt.Errorf("YouTube video URL or ID cannot be empty")
	}

	if allowBareID && ytVideoIDRe.MatchString(trimmed) {
		return trimmed, "video", nil
	}

	if !IsYouTubeURL(trimmed) {
		return "", "", fmt.Errorf("invalid YouTube URL: %q", raw)
	}

	normalized := trimmed
	if !strings.Contains(normalized, "://") {
		normalized = "https://" + normalized
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return "", "", fmt.Errorf("invalid YouTube URL %q: %w", raw, err)
	}
	host := strings.ToLower(parsed.Hostname())

	if host == "youtu.be" || host == "www.youtu.be" {
		id := strings.Trim(parsed.Path, "/")
		if parts := strings.SplitN(id, "/", 2); len(parts) > 0 {
			id = parts[0]
		}
		if ytVideoIDRe.MatchString(id) {
			return id, "video", nil
		}
		return "", "", fmt.Errorf("could not extract YouTube video ID from %q", raw)
	}

	if v := strings.TrimSpace(parsed.Query().Get("v")); ytVideoIDRe.MatchString(v) {
		return v, "video", nil
	}

	if match := ytPathSegmentRe.FindStringSubmatch(parsed.Path); len(match) >= 3 {
		f := "video"
		if strings.EqualFold(match[1], "shorts") {
			f = "shorts"
		}
		return match[2], f, nil
	}

	return "", "", fmt.Errorf("could not extract YouTube video ID from URL path %q", parsed.Path)
}

// ExtractYouTubePageBootstrap parses INNERTUBE_API_KEY, INNERTUBE_CLIENT_VERSION,
// and ytInitialData from YouTube watch page HTML.
func ExtractYouTubePageBootstrap(html string) (*YouTubeBootstrap, error) {
	apiMatch := ytAPIKeyRe.FindStringSubmatch(html)
	if len(apiMatch) < 2 || strings.TrimSpace(apiMatch[1]) == "" {
		return nil, fmt.Errorf("could not find INNERTUBE_API_KEY in YouTube watch page")
	}

	clientVersion := defaultYouTubeClientVersion
	if cvMatch := ytClientVersionRe.FindStringSubmatch(html); len(cvMatch) >= 2 && strings.TrimSpace(cvMatch[1]) != "" {
		clientVersion = strings.TrimSpace(cvMatch[1])
	}

	var initialData map[string]any
	if loc := ytInitialDataRe.FindStringSubmatchIndex(html); len(loc) >= 4 {
		start := loc[2]
		if objStr, ok := extractBalancedJSONObject(html[start:]); ok {
			_ = json.Unmarshal([]byte(objStr), &initialData)
		}
	}

	return &YouTubeBootstrap{
		APIKey:        strings.TrimSpace(apiMatch[1]),
		ClientVersion: clientVersion,
		InitialData:   initialData,
	}, nil
}

// extractBalancedJSONObject scans from a leading '{' and returns the balanced JSON object string.
func extractBalancedJSONObject(s string) (string, bool) {
	if len(s) == 0 || s[0] != '{' {
		return "", false
	}
	depth := 0
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[:i+1], true
			}
		}
	}
	return "", false
}

// ExtractYouTubeCommentsContinuation walks ytInitialData to find the initial
// comments section continuation token.
func ExtractYouTubeCommentsContinuation(initialData map[string]any) string {
	if initialData == nil {
		return ""
	}
	// Prefer an itemSectionRenderer whose sectionIdentifier is "comment-item-section"
	var commentToken string
	var walk func(obj any)
	walk = func(obj any) {
		if commentToken != "" {
			return
		}
		switch n := obj.(type) {
		case map[string]any:
			if sec, ok := n["itemSectionRenderer"].(map[string]any); ok {
				secID := asString(sec["sectionIdentifier"])
				targetID := asString(sec["targetId"])
				if strings.Contains(secID, "comment") || strings.Contains(targetID, "comments-section") {
					if tok := findContinuationToken(sec["contents"]); tok != "" {
						commentToken = tok
						return
					}
				}
			}
			for _, v := range n {
				walk(v)
				if commentToken != "" {
					return
				}
			}
		case []any:
			for _, elem := range n {
				walk(elem)
				if commentToken != "" {
					return
				}
			}
		}
	}
	walk(initialData)
	if commentToken != "" {
		return commentToken
	}

	// Fallback: inspect engagementPanels for comments panel
	if panels, ok := initialData["engagementPanels"].([]any); ok {
		for _, p := range panels {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			panel, _ := pm["engagementPanelSectionListRenderer"].(map[string]any)
			if panel == nil {
				continue
			}
			if strings.Contains(asString(panel["panelIdentifier"]), "comment") {
				if tok := findContinuationToken(panel["content"]); tok != "" {
					return tok
				}
			}
		}
	}
	return ""
}

func findContinuationToken(obj any) string {
	switch n := obj.(type) {
	case map[string]any:
		if cir, ok := n["continuationItemRenderer"].(map[string]any); ok {
			if tok := extractTokenFromContinuationItem(cir); tok != "" {
				return tok
			}
		}
		for _, v := range n {
			if tok := findContinuationToken(v); tok != "" {
				return tok
			}
		}
	case []any:
		for _, elem := range n {
			if tok := findContinuationToken(elem); tok != "" {
				return tok
			}
		}
	}
	return ""
}

func extractTokenFromContinuationItem(cir map[string]any) string {
	if cir == nil {
		return ""
	}
	if ep, ok := cir["continuationEndpoint"].(map[string]any); ok {
		if cc, ok := ep["continuationCommand"].(map[string]any); ok {
			if tok := strings.TrimSpace(asString(cc["token"])); tok != "" {
				return tok
			}
		}
	}
	if btn, ok := cir["button"].(map[string]any); ok {
		if br, ok := btn["buttonRenderer"].(map[string]any); ok {
			if cmd, ok := br["command"].(map[string]any); ok {
				if cc, ok := cmd["continuationCommand"].(map[string]any); ok {
					if tok := strings.TrimSpace(asString(cc["token"])); tok != "" {
						return tok
					}
				}
			}
		}
	}
	return ""
}

// ExtractYouTubeVideoMetadata extracts best-effort public video/channel metadata from ytInitialData.
func ExtractYouTubeVideoMetadata(initialData map[string]any, videoID, originalURL, format string) *models.PostMetadata {
	if format == "" {
		format = "video"
	}
	pm := &models.PostMetadata{
		Shortcode:   videoID,
		MediaID:     videoID,
		OriginalURL: originalURL,
		Format:      format,
		CollectedAt: time.Now().UTC().Format(time.RFC3339),
		Source:      "api",
		FieldProvenance: map[string]string{
			"platform": "youtube",
			"format":   "observed",
		},
	}
	if initialData == nil {
		return pm
	}

	var primary, secondary map[string]any
	var walk func(obj any)
	walk = func(obj any) {
		switch n := obj.(type) {
		case map[string]any:
			if primary == nil {
				if p, ok := n["videoPrimaryInfoRenderer"].(map[string]any); ok {
					primary = p
				}
			}
			if secondary == nil {
				if s, ok := n["videoSecondaryInfoRenderer"].(map[string]any); ok {
					secondary = s
				}
			}
			for _, v := range n {
				walk(v)
			}
		case []any:
			for _, elem := range n {
				walk(elem)
			}
		}
	}
	walk(initialData)

	if primary != nil {
		if title := extractYouTubeText(primary["title"]); title != "" {
			pm.Caption = title
			pm.Hashtags = extractHashtags(title)
			pm.FieldProvenance["caption"] = "observed"
		}
		if vc := parseYouTubeViewCount(primary["viewCount"]); vc != nil {
			pm.ViewCount = vc
			pm.FieldProvenance["view_count"] = "observed"
		}
		if dateText := extractYouTubeText(primary["dateText"]); dateText != "" {
			if ts, iso := parseYouTubeDate(dateText); ts > 0 {
				pm.PublishedAtTimestamp = ts
				pm.PublishedAt = iso
				pm.FieldProvenance["published_at"] = "observed"
			}
		}
	}

	if secondary != nil {
		if owner, ok := secondary["owner"].(map[string]any); ok {
			if vor, ok := owner["videoOwnerRenderer"].(map[string]any); ok {
				if name := extractYouTubeText(vor["title"]); name != "" {
					pm.AuthorFullName = name
					pm.AuthorHandle = name
					pm.FieldProvenance["author"] = "observed"
				}
				if nav, ok := vor["navigationEndpoint"].(map[string]any); ok {
					if be, ok := nav["browseEndpoint"].(map[string]any); ok {
						if cid := strings.TrimSpace(asString(be["browseId"])); cid != "" {
							pm.AuthorUserID = cid
						}
						if canon := strings.TrimSpace(asString(be["canonicalBaseUrl"])); strings.HasPrefix(canon, "/@") {
							pm.AuthorHandle = strings.TrimPrefix(canon, "/")
						}
					}
				}
				if subText := extractYouTubeText(vor["subscriberCountText"]); subText != "" {
					if n, ok := parseCompactCount(subText); ok {
						pm.CreatorFollowerCount = &n
						pm.FieldProvenance["creator_follower_count"] = "observed"
					}
				}
			}
		}
	}

	return pm
}

func parseYouTubeViewCount(v any) *int {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	vcr, _ := m["videoViewCountRenderer"].(map[string]any)
	if vcr == nil {
		return nil
	}
	txt := extractYouTubeText(vcr["viewCount"])
	if txt == "" {
		txt = extractYouTubeText(vcr["shortViewCount"])
	}
	if n, ok := parseCompactCount(txt); ok {
		return &n
	}
	return nil
}

func parseYouTubeDate(raw string) (int64, string) {
	cleaned := strings.TrimSpace(raw)
	for _, prefix := range []string{"Premiered ", "Streamed live on ", "Published on "} {
		cleaned = strings.TrimPrefix(cleaned, prefix)
	}
	for _, layout := range []string{"Jan 2, 2006", "2 Jan 2006", "January 2, 2006", time.RFC3339} {
		if t, err := time.Parse(layout, cleaned); err == nil {
			u := t.UTC()
			return u.Unix(), u.Format(time.RFC3339)
		}
	}
	return 0, ""
}

// ParseYouTubeCommentsPage parses a YouTube InnerTube /next JSON payload supporting both
// modern frameworkUpdates entityBatchUpdate mutations and legacy commentThreadRenderer.
func ParseYouTubeCommentsPage(
	payload map[string]any,
	videoID string,
	canonicalURL string,
	parentID string,
	now time.Time,
) YouTubeParsedPage {
	out := YouTubeParsedPage{
		ReplyTokens: make(map[string]string),
	}
	if payload == nil {
		return out
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// Collect entity mutations (modern InnerTube format)
	entityComments := make(map[string]map[string]any)
	entityToolbars := make(map[string]map[string]any)
	if fu, ok := payload["frameworkUpdates"].(map[string]any); ok {
		if ebu, ok := fu["entityBatchUpdate"].(map[string]any); ok {
			if muts, ok := ebu["mutations"].([]any); ok {
				for _, m := range muts {
					mm, ok := m.(map[string]any)
					if !ok {
						continue
					}
					p, ok := mm["payload"].(map[string]any)
					if !ok {
						continue
					}
					if cep, ok := p["commentEntityPayload"].(map[string]any); ok {
						props, _ := cep["properties"].(map[string]any)
						cid := strings.TrimSpace(asString(props["commentId"]))
						if cid == "" {
							cid = strings.TrimSpace(asString(mm["entityKey"]))
						}
						if cid != "" {
							entityComments[cid] = cep
						}
					}
					if tb, ok := p["engagementToolbarStateEntityPayload"].(map[string]any); ok {
						if ek := strings.TrimSpace(asString(mm["entityKey"])); ek != "" {
							entityToolbars[ek] = tb
						}
					}
				}
			}
		}
	}

	// Find continuation action items (onResponseReceivedEndpoints)
	var actionItems []any
	if eps, ok := payload["onResponseReceivedEndpoints"].([]any); ok {
		for _, ep := range eps {
			epm, ok := ep.(map[string]any)
			if !ok {
				continue
			}
			for _, key := range []string{"reloadContinuationItemsCommand", "appendContinuationItemsAction"} {
				if cmd, ok := epm[key].(map[string]any); ok {
					if items, ok := cmd["continuationItems"].([]any); ok {
						actionItems = append(actionItems, items...)
					}
				}
			}
		}
	}

	seen := make(map[string]bool)
	appendComment := func(c models.Comment) {
		if c.ID == "" || seen[c.ID] {
			return
		}
		seen[c.ID] = true
		out.Comments = append(out.Comments, c)
	}

	for _, item := range actionItems {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}

		// Comments header (total reported count)
		if hdr, ok := im["commentsHeaderRenderer"].(map[string]any); ok {
			if ct := extractYouTubeText(hdr["countText"]); ct != "" {
				if n, ok := parseCompactCount(ct); ok {
					out.TotalCount = &n
				}
			}
			continue
		}

		// Disabled comments message
		if msg, ok := im["messageRenderer"].(map[string]any); ok {
			txt := strings.ToLower(extractYouTubeText(msg["text"]))
			if strings.Contains(txt, "comments are turned off") || strings.Contains(txt, "comments are disabled") {
				out.CommentsDisabled = true
			}
			continue
		}

		// Next page continuation token
		if cir, ok := im["continuationItemRenderer"].(map[string]any); ok {
			if tok := extractTokenFromContinuationItem(cir); tok != "" && out.NextCursor == "" {
				out.NextCursor = tok
			}
			continue
		}

		// Thread renderer (top-level comment + optional reply continuation)
		if ctr, ok := im["commentThreadRenderer"].(map[string]any); ok {
			var cid string
			if cvm, ok := ctr["commentViewModel"].(map[string]any); ok {
				if inner, ok := cvm["commentViewModel"].(map[string]any); ok {
					cvm = inner
				}
				cid = strings.TrimSpace(asString(cvm["commentId"]))
				if cep, found := entityComments[cid]; found {
					appendComment(commentFromEntityPayload(cep, videoID, canonicalURL, parentID, now))
				}
			} else if cr, ok := ctr["comment"].(map[string]any); ok {
				if renderer, ok := cr["commentRenderer"].(map[string]any); ok {
					c := commentFromLegacyRenderer(renderer, videoID, canonicalURL, parentID, now)
					cid = c.ID
					appendComment(c)
				}
			}

			if cid != "" {
				if replies, ok := ctr["replies"].(map[string]any); ok {
					if crr, ok := replies["commentRepliesRenderer"].(map[string]any); ok {
						if tok := findContinuationToken(crr); tok != "" {
							out.ReplyTokens[cid] = tok
						}
					} else if tok := findContinuationToken(replies); tok != "" {
						out.ReplyTokens[cid] = tok
					}
				}
			}
			continue
		}

		// Reply items returned directly from reply continuations
		if cvm, ok := im["commentViewModel"].(map[string]any); ok {
			if inner, ok := cvm["commentViewModel"].(map[string]any); ok {
				cvm = inner
			}
			cid := strings.TrimSpace(asString(cvm["commentId"]))
			if cep, found := entityComments[cid]; found {
				appendComment(commentFromEntityPayload(cep, videoID, canonicalURL, parentID, now))
			}
			if cid != "" {
				if replies, ok := im["replies"].(map[string]any); ok {
					if tok := findContinuationToken(replies); tok != "" {
						out.ReplyTokens[cid] = tok
					}
				}
			}
			continue
		}
		if renderer, ok := im["commentRenderer"].(map[string]any); ok {
			c := commentFromLegacyRenderer(renderer, videoID, canonicalURL, parentID, now)
			appendComment(c)
			if c.ID != "" {
				if replies, ok := im["replies"].(map[string]any); ok {
					if tok := findContinuationToken(replies); tok != "" {
						out.ReplyTokens[c.ID] = tok
					}
				}
			}
		}
	}

	// Fallback if entity payloads existed without matching continuationItems order
	if len(out.Comments) == 0 && len(entityComments) > 0 {
		for _, cep := range entityComments {
			appendComment(commentFromEntityPayload(cep, videoID, canonicalURL, parentID, now))
		}
	}

	return out
}

func commentFromEntityPayload(
	cep map[string]any,
	videoID string,
	canonicalURL string,
	parentID string,
	now time.Time,
) models.Comment {
	props, _ := cep["properties"].(map[string]any)
	author, _ := cep["author"].(map[string]any)
	toolbar, _ := cep["toolbar"].(map[string]any)

	id := strings.TrimSpace(asString(props["commentId"]))
	text := extractYouTubeText(props["content"])
	pubTime := strings.TrimSpace(asString(props["publishedTime"]))
	ts := parseRelativeTime(pubTime, now)

	username := strings.TrimSpace(asString(author["displayName"]))
	userID := strings.TrimSpace(asString(author["channelId"]))
	isVerified := safeBool(author["isVerified"])

	likeCount := 0
	if lt := strings.TrimSpace(asString(toolbar["likeCountNotliked"])); lt != "" {
		if n, ok := parseCompactCount(lt); ok {
			likeCount = n
		}
	} else if lt := strings.TrimSpace(asString(toolbar["likeCountLiked"])); lt != "" {
		if n, ok := parseCompactCount(lt); ok {
			likeCount = n
		}
	}
	replyCount := 0
	if rt := strings.TrimSpace(asString(toolbar["replyCount"])); rt != "" {
		if n, ok := parseCompactCount(rt); ok {
			replyCount = n
		}
	}

	return models.Comment{
		ID:                 id,
		ParentID:           parentID,
		IsReply:            parentID != "",
		Username:           username,
		FullName:           username,
		UserID:             userID,
		IsVerified:         isVerified,
		Text:               text,
		CreatedAt:          models.FormatTimestamp(ts),
		CreatedAtTimestamp: ts,
		LikeCount:          likeCount,
		ReplyCount:         replyCount,
		PostShortcode:      videoID,
		PostURL:            canonicalURL,
	}
}

func commentFromLegacyRenderer(
	cr map[string]any,
	videoID string,
	canonicalURL string,
	parentID string,
	now time.Time,
) models.Comment {
	id := strings.TrimSpace(asString(cr["commentId"]))
	text := extractYouTubeText(cr["contentText"])
	username := extractYouTubeText(cr["authorText"])
	var userID string
	if ae, ok := cr["authorEndpoint"].(map[string]any); ok {
		if be, ok := ae["browseEndpoint"].(map[string]any); ok {
			userID = strings.TrimSpace(asString(be["browseId"]))
		}
	}
	pubTime := extractYouTubeText(cr["publishedTimeText"])
	ts := parseRelativeTime(pubTime, now)

	likeCount := 0
	if vc := extractYouTubeText(cr["voteCount"]); vc != "" {
		if n, ok := parseCompactCount(vc); ok {
			likeCount = n
		}
	}
	replyCount := safeInt(cr["replyCount"])

	return models.Comment{
		ID:                 id,
		ParentID:           parentID,
		IsReply:            parentID != "",
		Username:           username,
		FullName:           username,
		UserID:             userID,
		IsVerified:         safeBool(cr["authorIsChannelOwner"]),
		Text:               text,
		CreatedAt:          models.FormatTimestamp(ts),
		CreatedAtTimestamp: ts,
		LikeCount:          likeCount,
		ReplyCount:         replyCount,
		PostShortcode:      videoID,
		PostURL:            canonicalURL,
	}
}

func extractYouTubeText(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		if s, ok := t["simpleText"].(string); ok {
			return strings.TrimSpace(s)
		}
		if c, ok := t["content"].(string); ok {
			return strings.TrimSpace(c)
		}
		if runs, ok := t["runs"].([]any); ok {
			var b strings.Builder
			for _, r := range runs {
				if rm, ok := r.(map[string]any); ok {
					b.WriteString(asString(rm["text"]))
				}
			}
			return strings.TrimSpace(b.String())
		}
	}
	return ""
}

func parseCompactCount(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	// Keep the first token that looks like a number (e.g. "1,234 views", "1.2K likes", "3.4M subscribers").
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return 0, false
	}
	tok := parts[0]
	// Plain comma-separated integer (e.g. "1,234")
	if plain := strings.ReplaceAll(tok, ",", ""); plain != "" {
		if n, err := strconv.Atoi(plain); err == nil {
			return n, true
		}
	}
	// Compact form (e.g. "1.2K", "3.4M", "1B")
	if m := ytCompactCountRe.FindStringSubmatch(tok); len(m) >= 2 {
		numStr := strings.ReplaceAll(m[1], ",", "")
		val, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, false
		}
		switch strings.ToLower(m[2]) {
		case "k":
			val *= 1_000
		case "m":
			val *= 1_000_000
		case "b":
			val *= 1_000_000_000
		}
		return int(val), true
	}
	return 0, false
}

func parseRelativeTime(raw string, now time.Time) int64 {
	m := ytRelativeTimeRe.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) < 3 {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 0 {
		return 0
	}
	unit := strings.ToLower(m[2])
	var t time.Time
	switch unit {
	case "second":
		t = now.Add(-time.Duration(n) * time.Second)
	case "minute":
		t = now.Add(-time.Duration(n) * time.Minute)
	case "hour":
		t = now.Add(-time.Duration(n) * time.Hour)
	case "day":
		t = now.AddDate(0, 0, -n)
	case "week":
		t = now.AddDate(0, 0, -7*n)
	case "month":
		t = now.AddDate(0, -n, 0)
	case "year":
		t = now.AddDate(-n, 0, 0)
	default:
		return 0
	}
	return t.UTC().Unix()
}
