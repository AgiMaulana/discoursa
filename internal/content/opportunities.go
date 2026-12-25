package content

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// ContentOpportunity groups recurring audience feedback into an actionable editorial angle.
type ContentOpportunity struct {
	Key              string   `json:"key"`
	Taxonomy         string   `json:"taxonomy"` // "recurring_question", "buying_intent", "complaint_friction", "feature_request", "audience_praise"
	Title            string   `json:"title"`
	SuggestedFormat  string   `json:"suggested_format"` // "reel_script", "carousel", "faq_draft", "hook", "caption"
	Count            int      `json:"count"`
	PrevalencePct    float64  `json:"prevalence_pct"`
	LikeWeighted     int      `json:"like_weighted_score"`
	PriorityScore    float64  `json:"priority_score"`
	SourceCommentIDs []string `json:"source_comment_ids"`
	SampleQuotes     []string `json:"sample_quotes"`
	CoverageNote     string   `json:"coverage_note"`
}

// ExtractOpportunities derives ranked, evidence-linked content opportunities from a dataset's
// comments (and optional AI annotations). Works deterministically with or without AI.
func ExtractOpportunities(
	comments []models.Comment,
	annotations map[string]store.StoredAnnotation,
	likeWeighted bool,
) []ContentOpportunity {
	type bucket struct {
		taxonomy string
		title    string
		format   string
		ids      []string
		quotes   []string
		likes    int
	}
	buckets := map[string]*bucket{}
	addTo := func(key, tax, title, format string, c models.Comment) {
		b, ok := buckets[key]
		if !ok {
			b = &bucket{taxonomy: tax, title: title, format: format}
			buckets[key] = b
		}
		b.ids = append(b.ids, c.ID)
		b.likes += 1 + c.LikeCount
		if len(b.quotes) < 4 {
			b.quotes = append(b.quotes, strings.TrimSpace(c.Text))
		}
	}

	substantive := 0
	aiCovered := 0
	for _, c := range comments {
		if isNoise, _ := analytics.ClassifyNoise(c.Text); isNoise {
			continue
		}
		substantive++
		if ann, ok := annotations[c.ID]; ok {
			aiCovered++
			primaryAspect := "General"
			if len(ann.Aspects) > 0 && strings.TrimSpace(ann.Aspects[0]) != "" {
				primaryAspect = strings.TrimSpace(ann.Aspects[0])
			}
			switch {
			case ann.Emotion == "suggestion_request":
				addTo("req:"+strings.ToLower(primaryAspect), "feature_request", "Feature / Content Request: "+primaryAspect, "carousel", c)
			case ann.Emotion == "curious_purchase_intent":
				addTo("intent:"+strings.ToLower(primaryAspect), "buying_intent", "Buying Intent & Conversion: "+primaryAspect, "reel_script", c)
			case ann.IsQuestion:
				addTo("q:"+strings.ToLower(primaryAspect), "recurring_question", "Recurring Audience Question: "+primaryAspect, "faq_draft", c)
			case ann.Polarity == "negative" || ann.IsRiskFlag:
				addTo("pain:"+strings.ToLower(primaryAspect), "complaint_friction", "Address Audience Friction: "+primaryAspect, "carousel", c)
			case ann.Polarity == "positive":
				addTo("praise:"+strings.ToLower(primaryAspect), "audience_praise", "Amplify Proof & Praise: "+primaryAspect, "hook", c)
			}
			continue
		}

		// Deterministic fallback taxonomy when AI annotations are absent
		switch {
		case analytics.IsPurchaseIntent(c.Text):
			addTo("intent:purchase", "buying_intent", "Buying Intent: Pricing, Links & Availability", "reel_script", c)
		case analytics.IsRisk(c.Text):
			addTo("pain:support", "complaint_friction", "Customer Friction & Support Clarification", "carousel", c)
		case analytics.IsQuestion(c.Text):
			addTo("q:general", "recurring_question", "Top Recurring Audience Questions", "faq_draft", c)
		case analytics.IsSupportivePraise(c.Text):
			addTo("praise:social_proof", "audience_praise", "Social Proof & Community Testimonials", "hook", c)
		}
	}

	coverageNote := fmt.Sprintf("Derived from %d substantive comments (%d total observed)", substantive, len(comments))
	if aiCovered > 0 {
		coverageNote += fmt.Sprintf(" · AI-annotated coverage: %d/%d", aiCovered, substantive)
	} else {
		coverageNote += " · Deterministic heuristic taxonomy (no AI required)"
	}

	out := make([]ContentOpportunity, 0, len(buckets))
	for k, b := range buckets {
		prev := 0.0
		if substantive > 0 {
			prev = float64(int((float64(len(b.ids))/float64(substantive))*1000+0.5)) / 10
		}
		score := float64(len(b.ids))
		if likeWeighted {
			score = float64(b.likes)
		}
		out = append(out, ContentOpportunity{
			Key:              k,
			Taxonomy:         b.taxonomy,
			Title:            b.title,
			SuggestedFormat:  b.format,
			Count:            len(b.ids),
			PrevalencePct:    prev,
			LikeWeighted:     b.likes,
			PriorityScore:    score,
			SourceCommentIDs: b.ids,
			SampleQuotes:     b.quotes,
			CoverageNote:     coverageNote,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].PriorityScore != out[j].PriorityScore {
			return out[i].PriorityScore > out[j].PriorityScore
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// DetectUnansweredLeads finds substantive buying-intent or question comments that have not received a reply from brandHandle.
func DetectUnansweredLeads(comments []models.Comment, brandHandle string) []models.Comment {
	brand := analytics.NormalizeHandle(brandHandle)
	repliedParents := map[string]bool{}
	if brand != "" {
		for _, c := range comments {
			if c.IsReply && c.ParentID != "" && analytics.NormalizeHandle(c.Username) == brand {
				repliedParents[c.ParentID] = true
			}
		}
	}
	var out []models.Comment
	for _, c := range comments {
		if c.IsReply {
			continue
		}
		if brand != "" && analytics.NormalizeHandle(c.Username) == brand {
			continue
		}
		if repliedParents[c.ID] {
			continue
		}
		if analytics.IsPurchaseIntent(c.Text) || analytics.IsQuestion(c.Text) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].LikeCount > out[j].LikeCount
	})
	return out
}
