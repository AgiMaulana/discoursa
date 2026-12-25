package insights

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

var (
	mentionRe = regexp.MustCompile(`@([A-Za-z0-9._]+)`)
	spamRes   = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(dm|send)\s+(it\s+)?(on|to)\s+@`),
		regexp.MustCompile(`(?i)\bpromote\s+(it|this|your)\s+(on|with)\b`),
		regexp.MustCompile(`(?i)\bcheck\s+(my|our)\s+(bio|profile|page)\b`),
		regexp.MustCompile(`(?i)\bfree\s+(followers|likes|crypto|gift\s*card)\b`),
	}
)

// PreparedComment pairs a comment with its parent context, noise status, and brand flag.
type PreparedComment struct {
	Comment        models.Comment
	ParentText     string
	IsNoise        bool
	NoiseReason    string
	IsBrand        bool
	HasBrandReply  bool
	PromptUsername string
	PromptText     string
	PromptParent   string
}

// PreparedDataset holds the triaged and optionally sampled comment corpus ready for AI passes.
type PreparedDataset struct {
	All           []PreparedComment
	Substantive   []PreparedComment
	Target        []PreparedComment
	NoiseCount    int
	NoiseByReason map[string]int
	Sampled       bool
	HandleMap     map[string]string
}

func hasAlphaNum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func normalizeHandle(h string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "@")))
}

// ClassifyNoise returns (true, reason) for empty, emoji-only, tag-only, or spam comments.
func ClassifyNoise(text string) (bool, string) {
	t := strings.TrimSpace(text)
	if t == "" {
		return true, "empty"
	}
	for _, re := range spamRes {
		if re.MatchString(t) {
			return true, "duplicate_spam"
		}
	}
	if !hasAlphaNum(t) {
		return true, "emoji_only"
	}
	withoutMentions := strings.TrimSpace(mentionRe.ReplaceAllString(t, " "))
	if !hasAlphaNum(withoutMentions) {
		return true, "tag_only"
	}
	return false, ""
}

// PrepareComments triages noise, links reply parent text, tracks brand replies,
// applies optional anonymization for cloud prompts, and performs stratified sampling.
func PrepareComments(comments []models.Comment, brandHandle string, maxSubstantive int, anonymizePrompt bool) PreparedDataset {
	brand := normalizeHandle(brandHandle)

	promptComments := comments
	var handleMap map[string]string
	if anonymizePrompt {
		promptComments, handleMap = exporter.AnonymizeCommentsForLLM(comments)
	}

	// Build parent text & brand-replied lookup
	textByID := make(map[string]string, len(comments))
	promptTextByID := make(map[string]string, len(comments))
	brandReplied := make(map[string]bool)

	for i, c := range comments {
		if c.ID != "" {
			textByID[c.ID] = c.Text
			promptTextByID[c.ID] = promptComments[i].Text
		}
		if brand != "" && c.IsReply && c.ParentID != "" && normalizeHandle(c.Username) == brand {
			brandReplied[c.ParentID] = true
		}
	}

	ds := PreparedDataset{
		All:           make([]PreparedComment, 0, len(comments)),
		NoiseByReason: map[string]int{},
		HandleMap:     handleMap,
	}

	for i, c := range comments {
		isNoise, reason := ClassifyNoise(c.Text)
		if isNoise {
			ds.NoiseCount++
			ds.NoiseByReason[reason]++
		}
		pc := PreparedComment{
			Comment:        c,
			ParentText:     textByID[c.ParentID],
			IsNoise:        isNoise,
			NoiseReason:    reason,
			IsBrand:        brand != "" && normalizeHandle(c.Username) == brand,
			HasBrandReply:  brandReplied[c.ID],
			PromptUsername: promptComments[i].Username,
			PromptText:     promptComments[i].Text,
			PromptParent:   promptTextByID[c.ParentID],
		}
		ds.All = append(ds.All, pc)
		if !isNoise {
			ds.Substantive = append(ds.Substantive, pc)
		}
	}

	// Stratified sampling when maxSubstantive > 0 and corpus exceeds cap
	if maxSubstantive > 0 && len(ds.Substantive) > maxSubstantive {
		ds.Sampled = true
		ds.Target = stratifiedSample(ds.Substantive, maxSubstantive)
	} else {
		ds.Target = ds.Substantive
	}
	return ds
}

func stratifiedSample(items []PreparedComment, capN int) []PreparedComment {
	var priority, rest []PreparedComment
	// Always keep verified comments and top-liked comments (top 30% of cap)
	sorted := make([]PreparedComment, len(items))
	copy(sorted, items)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Comment.LikeCount > sorted[j].Comment.LikeCount
	})

	topLikedBudget := capN / 3
	if topLikedBudget < 10 {
		topLikedBudget = 10
	}
	picked := make(map[string]bool)

	for _, pc := range sorted {
		if len(priority) >= capN {
			break
		}
		if pc.Comment.IsVerified || (len(priority) < topLikedBudget && pc.Comment.LikeCount > 0) {
			priority = append(priority, pc)
			picked[pc.Comment.ID] = true
		}
	}
	for _, pc := range items {
		if !picked[pc.Comment.ID] {
			rest = append(rest, pc)
		}
	}

	remaining := capN - len(priority)
	if remaining > 0 && len(rest) > 0 {
		rng := rand.New(rand.NewSource(42))
		rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		if remaining < len(rest) {
			rest = rest[:remaining]
		}
		priority = append(priority, rest...)
	}
	return priority
}

// LoadCommentsFromFile loads comments from .xlsx, .csv, .json, or .jsonl exports (used by CLI analyze).
func LoadCommentsFromFile(path string) ([]models.Comment, map[string]any, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jsonl":
		return loadJSONL(path)
	case ".json":
		return loadJSON(path)
	case ".csv":
		return loadCSV(path)
	case ".xlsx":
		return loadXLSX(path)
	default:
		return nil, nil, fmt.Errorf("unsupported file format %q (expected .xlsx, .csv, .json, or .jsonl)", ext)
	}
}

func loadJSONL(path string) ([]models.Comment, map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	var comments []models.Comment
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c models.Comment
		if err := json.Unmarshal([]byte(line), &c); err == nil {
			comments = append(comments, c)
		}
	}
	return comments, map[string]any{"source_file": filepath.Base(path)}, sc.Err()
}

func loadJSON(path string) ([]models.Comment, map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var obj struct {
		Metadata map[string]any   `json:"metadata"`
		Comments []models.Comment `json:"comments"`
		Combined []models.Comment `json:"combined_comments"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && (len(obj.Comments) > 0 || len(obj.Combined) > 0) {
		list := obj.Comments
		if len(list) == 0 {
			list = obj.Combined
		}
		return list, obj.Metadata, nil
	}
	var arr []models.Comment
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, nil, err
	}
	return arr, map[string]any{"source_file": filepath.Base(path)}, nil
}

func mapRowToComment(headerIdx map[string]int, row []string) models.Comment {
	get := func(col string) string {
		idx, ok := headerIdx[col]
		if !ok || idx >= len(row) {
			return ""
		}
		return row[idx]
	}
	likes, _ := strconv.Atoi(strings.TrimSpace(get("like_count")))
	replies, _ := strconv.Atoi(strings.TrimSpace(get("reply_count")))
	isReply := strings.EqualFold(strings.TrimSpace(get("is_reply")), "true")
	isVer := strings.EqualFold(strings.TrimSpace(get("is_verified")), "true")
	return models.Comment{
		ID:            get("id"),
		ParentID:      get("parent_id"),
		IsReply:       isReply,
		Username:      get("username"),
		FullName:      get("full_name"),
		UserID:        get("user_id"),
		IsVerified:    isVer,
		Text:          get("text"),
		CreatedAt:     get("created_at"),
		LikeCount:     likes,
		ReplyCount:    replies,
		PostShortcode: get("post_shortcode"),
		PostURL:       get("post_url"),
	}
}

func loadCSV(path string) ([]models.Comment, map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, nil
	}
	headerIdx := map[string]int{}
	for i, h := range rows[0] {
		clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "\ufeff")
		headerIdx[clean] = i
	}
	comments := make([]models.Comment, 0, len(rows)-1)
	for _, row := range rows[1:] {
		comments = append(comments, mapRowToComment(headerIdx, row))
	}
	return comments, map[string]any{"source_file": filepath.Base(path)}, nil
}

func loadXLSX(path string) ([]models.Comment, map[string]any, error) {
	wb, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, err
	}
	defer wb.Close()

	sheet := "Comments"
	if idx, _ := wb.GetSheetIndex(sheet); idx < 0 {
		if idx2, _ := wb.GetSheetIndex("All Comments"); idx2 >= 0 {
			sheet = "All Comments"
		} else {
			sheet = wb.GetSheetName(0)
		}
	}
	rows, err := wb.GetRows(sheet)
	if err != nil || len(rows) < 2 {
		return nil, nil, err
	}
	headerIdx := map[string]int{}
	for i, h := range rows[0] {
		headerIdx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	comments := make([]models.Comment, 0, len(rows)-1)
	for _, row := range rows[1:] {
		comments = append(comments, mapRowToComment(headerIdx, row))
	}

	meta := map[string]any{"source_file": filepath.Base(path)}
	if sRows, err := wb.GetRows("Summary"); err == nil && len(sRows) > 1 {
		for _, r := range sRows[1:] {
			if len(r) >= 2 && r[0] != "" {
				meta[r[0]] = r[1]
			}
		}
	}
	return comments, meta, nil
}
