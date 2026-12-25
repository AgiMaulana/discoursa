package insights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

// TranslationResult holds the non-destructive translation and slang/sarcasm notes for a comment.
type TranslationResult struct {
	CommentID        string  `json:"comment_id"`
	OriginalText     string  `json:"original_text"`
	DetectedLanguage string  `json:"detected_language"`
	TranslatedText   string  `json:"translated_text"`
	TargetLanguage   string  `json:"target_language"`
	SlangNotes       string  `json:"slang_notes,omitempty"`
	IsSarcasm        bool    `json:"is_sarcasm"`
	Confidence       float64 `json:"confidence"`
}

// TranslateComments translates comments into targetLang (e.g. "en" or "id") while preserving
// original comment text untouched locally and strictly redacting PII before sending to the model.
func TranslateComments(
	ctx context.Context,
	client ProviderClient,
	comments []models.Comment,
	targetLang string,
	anonymize bool,
) ([]TranslationResult, error) {
	if client == nil {
		return nil, errors.New("AI provider client is nil")
	}
	if len(comments) == 0 {
		return nil, errors.New("no comments provided for translation")
	}
	targetLang = strings.TrimSpace(targetLang)
	if targetLang == "" {
		targetLang = "en"
	}

	promptComments := comments
	if anonymize {
		promptComments, _ = exporter.AnonymizeCommentsForLLM(comments)
	}

	type reqItem struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	items := make([]reqItem, 0, len(promptComments))
	origByID := make(map[string]string, len(comments))
	for i, pc := range promptComments {
		origByID[comments[i].ID] = comments[i].Text
		items = append(items, reqItem{ID: comments[i].ID, Text: pc.Text})
	}
	payload, _ := json.Marshal(items)

	sys := `You are a bilingual social media linguist specializing in Bahasa Indonesia, Indonesian internet slang (gaul/Jaksel), English, and multilingual comments. Return ONLY valid JSON.`
	user := fmt.Sprintf(`Translate each comment into %q while preserving nuance, Indonesian slang (e.g. gacor, spill, zonk, parah, anjay, auto beli, min/kak), and sarcasm.
Respond with JSON: {"translations":[{"comment_id":"...","detected_language":"id|en|mixed|other","translated_text":"...","slang_notes":"optional brief slang explanation","is_sarcasm":false,"confidence":0.9}]}

Comments:
%s`, targetLang, string(payload))

	raw, err := client.CompleteJSON(ctx, sys, user)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Translations []TranslationResult `json:"translations"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, fmt.Errorf("malformed translation JSON: %w", err)
	}
	for i := range resp.Translations {
		resp.Translations[i].OriginalText = origByID[resp.Translations[i].CommentID]
		resp.Translations[i].TargetLanguage = targetLang
		if resp.Translations[i].Confidence <= 0 || resp.Translations[i].Confidence > 1 {
			resp.Translations[i].Confidence = 0.85
		}
	}
	return resp.Translations, nil
}
