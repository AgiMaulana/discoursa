package content

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// DraftRequest configures generation or single-idea regeneration of a content artifact.
type DraftRequest struct {
	WorkspaceID      string                   `json:"workspace_id"`
	DatasetID        string                   `json:"dataset_id,omitempty"`
	CampaignID       string                   `json:"campaign_id,omitempty"`
	ExistingID       string                   `json:"existing_id,omitempty"` // Set when regenerating a single idea
	ArtifactType     string                   `json:"artifact_type"`         // "hook", "reel_script", "carousel", "caption", "cta", "faq_draft"
	TopicTitle       string                   `json:"topic_title"`
	ExtraInstruction string                   `json:"extra_instruction,omitempty"`
	SourceComments   []models.Comment         `json:"source_comments"`
	CoverageNote     string                   `json:"coverage_note,omitempty"`
	Voice            *store.BrandVoiceProfile `json:"voice,omitempty"`
	Anonymize        bool                     `json:"anonymize"`
}

// GenerateDraft creates an evidence-linked content draft using the workspace AI client (if provided)
// or a deterministic local template fallback when AI is unavailable.
func GenerateDraft(ctx context.Context, client insights.ProviderClient, req DraftRequest) (store.ContentArtifact, error) {
	artType := strings.ToLower(strings.TrimSpace(req.ArtifactType))
	if artType == "" {
		artType = "reel_script"
	}
	title := strings.TrimSpace(req.TopicTitle)
	if title == "" {
		title = "Audience Content Draft (" + artType + ")"
	}

	sourceIDs := make([]string, 0, len(req.SourceComments))
	for _, c := range req.SourceComments {
		if c.ID != "" {
			sourceIDs = append(sourceIDs, c.ID)
		}
	}

	voiceID := ""
	if req.Voice != nil {
		voiceID = req.Voice.ID
	}

	// Deterministic local fallback when no AI provider is configured
	if client == nil {
		return buildDeterministicDraft(req, artType, title, sourceIDs, voiceID), nil
	}

	// Strictly redact source comments before sending to LLM
	promptComments := req.SourceComments
	if req.Anonymize {
		promptComments, _ = exporter.AnonymizeCommentsForLLM(req.SourceComments)
	}
	if len(promptComments) > 25 {
		promptComments = promptComments[:25]
	}

	var evidenceLines []string
	for _, c := range promptComments {
		evidenceLines = append(evidenceLines, fmt.Sprintf("- [%s] (%d likes) %s", c.ID, c.LikeCount, strings.TrimSpace(c.Text)))
	}

	voiceInstructions := "Tone: approachable, clear, grounded in audience evidence."
	if req.Voice != nil {
		var parts []string
		if req.Voice.TargetAudience != "" {
			parts = append(parts, "Audience: "+req.Voice.TargetAudience)
		}
		if req.Voice.Tone != "" {
			parts = append(parts, "Tone: "+req.Voice.Tone)
		}
		if req.Voice.Language != "" {
			parts = append(parts, "Language: "+req.Voice.Language)
		}
		if req.Voice.Guidelines != "" {
			parts = append(parts, "Guidelines: "+req.Voice.Guidelines)
		}
		if len(req.Voice.ProhibitedPhrases) > 0 {
			parts = append(parts, "NEVER use these prohibited phrases: "+strings.Join(req.Voice.ProhibitedPhrases, ", "))
		}
		if len(parts) > 0 {
			voiceInstructions = strings.Join(parts, "\n")
		}
	}

	sys := `You are a social media creative strategist. Generate grounded, editable Instagram content drafts strictly supported by the provided audience comments. Never invent statistics or product claims. Return ONLY valid JSON.`
	user := fmt.Sprintf(`Create an editable %q draft for topic: %q.
%s
%s

Audience evidence comments:
%s

Return JSON with this exact schema:
{
  "title": "Concise draft title",
  "hooks": ["3 scroll-stopping hooks"],
  "body": "Full ready-to-edit script, carousel outline, caption, or FAQ answer",
  "scenes_or_slides": [{"index": 1, "visual": "Visual cue or slide headline", "copy": "Spoken line or slide copy"}],
  "cta": "Clear call to action"
}`, artType, title, voiceInstructions, req.ExtraInstruction, strings.Join(evidenceLines, "\n"))

	raw, err := client.CompleteJSON(ctx, sys, user)
	if err != nil {
		return store.ContentArtifact{}, fmt.Errorf("generate %s draft: %w", artType, err)
	}

	var parsed struct {
		Title          string           `json:"title"`
		Hooks          []string         `json:"hooks"`
		Body           string           `json:"body"`
		ScenesOrSlides []map[string]any `json:"scenes_or_slides"`
		CTA            string           `json:"cta"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return store.ContentArtifact{}, fmt.Errorf("malformed draft JSON: %w", err)
	}

	outTitle := strings.TrimSpace(parsed.Title)
	if outTitle == "" {
		outTitle = title
	}
	body := strings.TrimSpace(parsed.Body)
	if body == "" && len(parsed.Hooks) > 0 {
		body = strings.Join(parsed.Hooks, "\n")
	}

	// Enforce prohibited phrase scrubbing if configured on brand voice
	if req.Voice != nil && len(req.Voice.ProhibitedPhrases) > 0 {
		body = stripProhibitedPhrases(body, req.Voice.ProhibitedPhrases)
		outTitle = stripProhibitedPhrases(outTitle, req.Voice.ProhibitedPhrases)
	}

	return store.ContentArtifact{
		ID:           req.ExistingID,
		WorkspaceID:  req.WorkspaceID,
		DatasetID:    req.DatasetID,
		CampaignID:   req.CampaignID,
		ArtifactType: artType,
		Title:        outTitle,
		Body:         body,
		StructuredData: map[string]any{
			"hooks":            parsed.Hooks,
			"scenes_or_slides": parsed.ScenesOrSlides,
			"cta":              parsed.CTA,
		},
		SourceCommentIDs: sourceIDs,
		CoverageNote:     req.CoverageNote,
		VoiceProfileID:   voiceID,
		Status:           "draft",
		Provider:         client.Name(),
		Model:            client.Model(),
	}, nil
}

func stripProhibitedPhrases(text string, phrases []string) string {
	out := text
	for _, p := range phrases {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		lowerOut := strings.ToLower(out)
		lowerP := strings.ToLower(p)
		for {
			idx := strings.Index(lowerOut, lowerP)
			if idx < 0 {
				break
			}
			out = out[:idx] + out[idx+len(p):]
			lowerOut = strings.ToLower(out)
		}
	}
	return strings.TrimSpace(out)
}

func buildDeterministicDraft(req DraftRequest, artType, title string, sourceIDs []string, voiceID string) store.ContentArtifact {
	var samples []string
	for i, c := range req.SourceComments {
		if i >= 3 {
			break
		}
		samples = append(samples, fmt.Sprintf("\"%s\"", strings.TrimSpace(c.Text)))
	}
	evidenceSummary := strings.Join(samples, " | ")
	if evidenceSummary == "" {
		evidenceSummary = "Audience feedback from selected dataset"
	}

	var body string
	var structured map[string]any
	switch artType {
	case "reel_script":
		body = fmt.Sprintf("HOOK: Answering your #1 question about %s\n\nSCENE 1 (0-3s): Show audience comment on screen.\nSCENE 2 (3-15s): Walk through the clear answer grounded in feedback: %s\nSCENE 3 (15-25s): Demonstrate result / proof.\nCTA: Comment below if you want the direct link or next deep dive.", title, evidenceSummary)
		structured = map[string]any{
			"hooks": []string{"You asked about " + title + " — here's the honest breakdown."},
			"scenes_or_slides": []map[string]any{
				{"index": 1, "visual": "On-screen comment overlay", "copy": "Answering your top question"},
				{"index": 2, "visual": "Product demo", "copy": evidenceSummary},
				{"index": 3, "visual": "Direct CTA card", "copy": "Drop a question below"},
			},
			"cta": "Comment below for the link or next topic.",
		}
	case "carousel":
		body = fmt.Sprintf("SLIDE 1: %s\nSLIDE 2: What our community asked (%s)\nSLIDE 3: Key answer & proof\nSLIDE 4: Save & share CTA", title, evidenceSummary)
		structured = map[string]any{
			"scenes_or_slides": []map[string]any{
				{"index": 1, "visual": "Cover headline", "copy": title},
				{"index": 2, "visual": "Audience voice", "copy": evidenceSummary},
				{"index": 3, "visual": "Clear takeaway", "copy": "Actionable answer"},
			},
		}
	default:
		body = fmt.Sprintf("Draft (%s) for %s\n\nGrounded in %d audience comment(s): %s", artType, title, len(sourceIDs), evidenceSummary)
		structured = map[string]any{"cta": "Reply with your questions!"}
	}

	if req.Voice != nil && len(req.Voice.ProhibitedPhrases) > 0 {
		body = stripProhibitedPhrases(body, req.Voice.ProhibitedPhrases)
	}

	return store.ContentArtifact{
		ID:               req.ExistingID,
		WorkspaceID:      req.WorkspaceID,
		DatasetID:        req.DatasetID,
		CampaignID:       req.CampaignID,
		ArtifactType:     artType,
		Title:            title,
		Body:             body,
		StructuredData:   structured,
		SourceCommentIDs: sourceIDs,
		CoverageNote:     req.CoverageNote,
		VoiceProfileID:   voiceID,
		Status:           "draft",
		Provider:         "local_template",
		Model:            "deterministic",
	}
}
