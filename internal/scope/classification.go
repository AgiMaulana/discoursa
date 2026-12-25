// Package scope: human classification review (corrections, exclusions, evidence, confidence).
package scope

import (
	"fmt"
	"sort"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// Classification adjustment actions.
const (
	ActionConfirm = "confirm"
	ActionCorrect = "correct"
	ActionExclude = "exclude"
)

// ClassificationRule describes one deterministic heuristic category for transparency.
type ClassificationRule struct {
	Category   string `json:"category"`
	Label      string `json:"label"`
	Basis      string `json:"basis"`
	Heuristic  bool   `json:"heuristic"`
	Definition string `json:"definition"`
	Version    string `json:"version"`
}

// ClassificationAdjustment is a persisted human decision overriding or excluding a heuristic label.
type ClassificationAdjustment = store.ClassificationAdjustment

// ClassificationEvidence links one classified comment to the rule that matched it and its text.
type ClassificationEvidence struct {
	CommentID     string `json:"comment_id"`
	Username      string `json:"username"`
	Text          string `json:"text"`
	CreatedAt     string `json:"created_at,omitempty"`
	LikeCount     int    `json:"like_count"`
	PostShortcode string `json:"post_shortcode,omitempty"`
	Category      string `json:"category"`
	Matched       bool   `json:"matched"`
	Heuristic     bool   `json:"heuristic"`
	Confidence    string `json:"confidence"` // "heuristic" | "human_confirmed" | "human_corrected"
	RuleVersion   string `json:"rule_version"`
}

// ClassificationCategorySummary reports a category's evidence, confidence, and distinguishability between
// zero at current rules vs insufficient sample.
type ClassificationCategorySummary struct {
	Category       string                   `json:"category"`
	Label          string                   `json:"label"`
	Definition     string                   `json:"definition"`
	Basis          string                   `json:"basis"`
	Heuristic      bool                     `json:"heuristic"`
	MatchedCount   int                      `json:"matched_count"`
	OriginalCount  int                      `json:"original_count"`
	ConfirmedCount int                      `json:"confirmed_count"`
	CorrectedIn    int                      `json:"corrected_in"`
	CorrectedOut   int                      `json:"corrected_out"`
	ExcludedCount  int                      `json:"excluded_count"`
	EvidenceSample []ClassificationEvidence `json:"evidence_sample,omitempty"`
	Status         string                   `json:"status"` // "heuristic_estimate", "insufficient_evidence", "zero_at_current_rules", "human_reviewed"
	StatusNote     string                   `json:"status_note"`
}

// CategoryLabels maps internal category keys to display labels.
var CategoryLabels = map[string]string{
	"buying_intent": "Buying Intent",
	"question":      "Question",
	"risk":          "Risk / Support",
	"noise":         "Noise",
	"supportive":    "Supportive Praise",
}

// ValidCategory reports whether category is a reviewable heuristic category.
func ValidCategory(category string) bool {
	_, ok := CategoryLabels[category]
	return ok
}

// HeuristicRules returns the deterministic rule definitions and versions for review transparency.
func HeuristicRules() []ClassificationRule {
	return []ClassificationRule{
		{
			Category:   "buying_intent",
			Label:      "Buying Intent",
			Basis:      "keyword/regex match (price, beli, harga, link, restock, …)",
			Heuristic:  true,
			Definition: "Non-noise comment containing purchase/pricing/stock/order keywords. Heuristic keyword estimate — not verified intent; excludes brand's own comments. Review for false positives such as status/story mentions or jokes.",
			Version:    "v2-indo",
		},
		{
			Category:   "question",
			Label:      "Question",
			Basis:      "question mark or question keyword match",
			Heuristic:  true,
			Definition: "Non-noise comment containing '?' or question keywords (how much, berapa, kapan, …). Heuristic keyword estimate.",
			Version:    "v2-indo",
		},
		{
			Category:   "risk",
			Label:      "Risk / Support",
			Basis:      "risk keyword match or Indonesian sarcasm/complaint detector",
			Heuristic:  true,
			Definition: "Non-noise comment matching complaint/scam/refund/quality risk terms or flagged sarcastic complaint. Heuristic estimate — may miss subtle criticism; zero at current rules does not prove no risk exists.",
			Version:    "v2-indo",
		},
		{
			Category:   "noise",
			Label:      "Noise",
			Basis:      "spam regex, empty, emoji-only, mention-only",
			Heuristic:  true,
			Definition: "Non-substantive comment excluded from substantive counts. Spam patterns are heuristic and may over-flag legitimate mentions.",
			Version:    "v2-indo",
		},
		{
			Category:   "supportive",
			Label:      "Supportive Praise",
			Basis:      "praise keyword match excluding risk/sarcasm",
			Heuristic:  true,
			Definition: "Non-noise, non-risk comment containing praise keywords. Used for advocate discovery; heuristic estimate.",
			Version:    "v2-indo",
		},
	}
}

// ClassifyComment applies the deterministic heuristic rule for category and returns whether it matched.
func ClassifyComment(category, text string) bool {
	switch category {
	case "buying_intent":
		return analytics.IsPurchaseIntent(text)
	case "question":
		return analytics.IsQuestion(text)
	case "risk":
		return analytics.IsRisk(text)
	case "noise":
		noise, _ := analytics.ClassifyNoise(text)
		return noise
	case "supportive":
		return analytics.IsSupportivePraise(text)
	}
	return false
}

// AdjustmentNote summarizes how many human review decisions were applied to an analysis.
func AdjustmentNote(adjustments []ClassificationAdjustment) string {
	var confirm, correct, exclude int
	for _, a := range adjustments {
		switch a.Action {
		case ActionConfirm:
			confirm++
		case ActionCorrect:
			correct++
		case ActionExclude:
			exclude++
		}
	}
	return fmt.Sprintf("Human classification review applied: %d confirmed, %d corrected, %d excluded heuristic labels.", confirm, correct, exclude)
}

// BuildLabelOverrides converts persisted human adjustments into analytics label overrides keyed
// "commentID|category". Confirm actions are omitted (rule output already applies).
func BuildLabelOverrides(adjustments []ClassificationAdjustment) map[string]analytics.LabelOverride {
	out := map[string]analytics.LabelOverride{}
	for _, a := range adjustments {
		key := a.CommentID + "|" + a.Category
		switch a.Action {
		case ActionExclude:
			out[key] = analytics.LabelOverride{Excluded: true}
		case ActionCorrect:
			v := a.Corrected
			out[key] = analytics.LabelOverride{Corrected: &v}
		}
	}
	return out
}

// AIComparisonRow compares heuristic rule labels against persisted AI annotations for the same comments.
type AIComparisonRow struct {
	Category    string `json:"category"`
	Label       string `json:"label"`
	RuleMatched int    `json:"rule_matched"`
	AIMatched   int    `json:"ai_matched"`
	Both        int    `json:"both"`
	RuleOnly    int    `json:"rule_only"`
	AIOnly      int    `json:"ai_only"`
	Annotated   int    `json:"annotated"`
}

// BuildAIComparison compares rule-based heuristic matches against AI annotations (IsQuestion,
// IsRiskFlag, curious_purchase_intent emotion, positive polarity) for the same comment set.
func BuildAIComparison(comments []models.Comment, annotations map[string]store.StoredAnnotation) []AIComparisonRow {
	rows := []AIComparisonRow{
		{Category: "buying_intent", Label: "Buying Intent"},
		{Category: "question", Label: "Question"},
		{Category: "risk", Label: "Risk / Support"},
		{Category: "supportive", Label: "Supportive Praise"},
	}
	aiMatch := func(category string, a store.StoredAnnotation) bool {
		switch category {
		case "buying_intent":
			return a.Emotion == "curious_purchase_intent"
		case "question":
			return a.IsQuestion
		case "risk":
			return a.IsRiskFlag
		case "supportive":
			return a.Polarity == "positive"
		}
		return false
	}
	for _, c := range comments {
		ann, ok := annotations[c.ID]
		if !ok {
			continue
		}
		for i := range rows {
			rows[i].Annotated++
			r := ClassifyComment(rows[i].Category, c.Text)
			a := aiMatch(rows[i].Category, ann)
			if r {
				rows[i].RuleMatched++
			}
			if a {
				rows[i].AIMatched++
			}
			switch {
			case r && a:
				rows[i].Both++
			case r:
				rows[i].RuleOnly++
			case a:
				rows[i].AIOnly++
			}
		}
	}
	return rows
}

// ApplyAdjustments mutates the effective matched flag for a comment/category based on the human action.
func ApplyAdjustments(original bool, adj *ClassificationAdjustment) (effective bool, excluded bool) {
	if adj == nil {
		return original, false
	}
	switch adj.Action {
	case ActionExclude:
		return false, true
	case ActionConfirm:
		return original, false
	case ActionCorrect:
		return adj.Corrected, false
	}
	return original, false
}

// BuildCategorySummaries aggregates classified evidence and human adjustments into reviewable summaries
// that distinguish insufficient evidence and zero-at-current-rules from confirmed absence.
func BuildCategorySummaries(comments []models.Comment, adjustments []ClassificationAdjustment, sampleLimit int) []ClassificationCategorySummary {
	if sampleLimit <= 0 {
		sampleLimit = 5
	}
	adjByKey := map[string]ClassificationAdjustment{}
	for _, a := range adjustments {
		adjByKey[a.CommentID+"|"+a.Category] = a
	}
	rules := HeuristicRules()
	out := make([]ClassificationCategorySummary, 0, len(rules))
	for _, rule := range rules {
		sum := ClassificationCategorySummary{
			Category:   rule.Category,
			Label:      rule.Label,
			Definition: rule.Definition,
			Basis:      rule.Basis,
			Heuristic:  rule.Heuristic,
		}
		if sum.Label == "" {
			sum.Label = CategoryLabels[rule.Category]
		}
		var evidence []ClassificationEvidence
		for _, c := range comments {
			orig := ClassifyComment(rule.Category, c.Text)
			adj, hasAdj := adjByKey[c.ID+"|"+rule.Category]
			var adjPtr *ClassificationAdjustment
			if hasAdj {
				adjPtr = &adj
			}
			eff, excluded := ApplyAdjustments(orig, adjPtr)
			if orig {
				sum.OriginalCount++
			}
			if excluded {
				sum.ExcludedCount++
			}
			if hasAdj {
				if adj.Action == ActionConfirm {
					sum.ConfirmedCount++
				} else if adj.Action == ActionCorrect && orig && !adj.Corrected {
					sum.CorrectedOut++
				} else if adj.Action == ActionCorrect && !orig && adj.Corrected {
					sum.CorrectedIn++
				}
			}
			if eff {
				sum.MatchedCount++
			}
			// Evidence: every original match (even excluded/corrected-out) plus human-corrected-in entries.
			if eff || orig || (hasAdj && adj.Action != ActionExclude) {
				conf := "heuristic"
				if hasAdj {
					switch adj.Action {
					case ActionConfirm:
						conf = "human_confirmed"
					case ActionCorrect:
						conf = "human_corrected"
					default:
						conf = "human_excluded"
					}
				}
				evidence = append(evidence, ClassificationEvidence{
					CommentID:     c.ID,
					Username:      c.Username,
					Text:          c.Text,
					CreatedAt:     c.CreatedAt,
					LikeCount:     c.LikeCount,
					PostShortcode: c.PostShortcode,
					Category:      rule.Category,
					Matched:       eff,
					Heuristic:     conf == "heuristic",
					Confidence:    conf,
					RuleVersion:   rule.Version,
				})
			}
		}
		sort.SliceStable(evidence, func(i, j int) bool {
			if evidence[i].Matched != evidence[j].Matched {
				return evidence[i].Matched
			}
			return evidence[i].LikeCount > evidence[j].LikeCount
		})
		if len(evidence) > sampleLimit {
			evidence = evidence[:sampleLimit]
		}
		sum.EvidenceSample = evidence

		if sum.ConfirmedCount > 0 || sum.CorrectedIn > 0 || sum.CorrectedOut > 0 || sum.ExcludedCount > 0 {
			sum.Status = "human_reviewed"
			if sum.MatchedCount > 0 {
				sum.StatusNote = "Heuristic label with human-reviewed corrections/confirmations; counts reflect adjustments."
			} else {
				sum.StatusNote = "Zero after human review (excluded/corrected-out heuristic matches); not a rule-level zero."
			}
		} else if sum.MatchedCount > 0 {
			sum.Status = "heuristic_estimate"
			sum.StatusNote = "Heuristic keyword estimate — inspect linked comments before treating as fact."
		} else if len(comments) < 20 {
			sum.Status = "insufficient_evidence"
			sum.StatusNote = "Not enough sampled comments to conclude this category is absent; zero at current rules."
		} else {
			sum.Status = "zero_at_current_rules"
			sum.StatusNote = "Zero matched under current heuristic rules — may be false negatives; not proof of absence."
		}
		out = append(out, sum)
	}
	return out
}
