package scope

import (
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

func TestCategorySummariesDistinguishZeroFromInsufficient(t *testing.T) {
	comments := []models.Comment{
		{ID: "c1", Username: "u1", Text: "Where to buy this?"},
		{ID: "c2", Username: "u2", Text: "Love this serum so much!"},
	}
	cats := BuildCategorySummaries(comments, nil, 5)
	intent := findSummary(cats, "buying_intent")
	if intent == nil || intent.MatchedCount != 1 || intent.Status != "heuristic_estimate" || len(intent.EvidenceSample) != 1 {
		t.Fatalf("expected heuristic intent match with evidence: %+v", intent)
	}
	risk := findSummary(cats, "risk")
	if risk == nil || risk.MatchedCount != 0 || risk.Status != "insufficient_evidence" {
		t.Fatalf("zero with tiny sample must be insufficient_evidence: %+v", risk)
	}

	// With >=20 comments, zero matched must say zero_at_current_rules, not insufficient.
	many := make([]models.Comment, 20)
	for i := range many {
		many[i] = models.Comment{ID: string(rune('a' + i)), Username: "u", Text: "Love this serum, amazing results!"}
	}
	cats2 := BuildCategorySummaries(many, nil, 5)
	risk2 := findSummary(cats2, "risk")
	if risk2 == nil || risk2.MatchedCount != 0 || risk2.Status != "zero_at_current_rules" {
		t.Fatalf("expected zero_at_current_rules for larger sample: %+v", risk2)
	}
}

func TestCategorySummariesApplyHumanAdjustments(t *testing.T) {
	comments := []models.Comment{
		{ID: "c1", Username: "u1", Text: "Where to buy this?"},
		{ID: "c2", Username: "u2", Text: "Love this serum!"},
		{ID: "c3", Username: "u3", Text: "Amazing product!"},
	}
	adj := []store.ClassificationAdjustment{
		{CommentID: "c1", Category: "buying_intent", Action: ActionExclude, Original: true},
		{CommentID: "c2", Category: "buying_intent", Action: ActionCorrect, Original: false, Corrected: true},
		{CommentID: "c3", Category: "supportive", Action: ActionConfirm, Original: true},
	}
	cats := BuildCategorySummaries(comments, adj, 5)
	intent := findSummary(cats, "buying_intent")
	if intent == nil || intent.MatchedCount != 1 || intent.ExcludedCount != 1 || intent.CorrectedIn != 1 || intent.Status != "human_reviewed" {
		t.Fatalf("adjustments not reflected: %+v", intent)
	}
	// Evidence includes the excluded false positive (Matched=false, human_excluded) plus corrected-in.
	if len(intent.EvidenceSample) != 2 {
		t.Fatalf("expected excluded + corrected-in evidence, got %+v", intent.EvidenceSample)
	}
	supp := findSummary(cats, "supportive")
	if supp == nil || supp.ConfirmedCount != 1 || supp.MatchedCount != 2 || supp.Status != "human_reviewed" {
		t.Fatalf("confirmation not reflected: %+v", supp)
	}
}

func TestBuildAIComparison(t *testing.T) {
	comments := []models.Comment{
		{ID: "c1", Text: "Where to buy this?"},
		{ID: "c2", Text: "Love this serum!"},
		{ID: "c3", Text: "This product is worst, refund please"},
	}
	anns := map[string]store.StoredAnnotation{
		"c1": {CommentID: "c1", IsQuestion: true, Emotion: "curious_purchase_intent", Polarity: "neutral"},
		"c2": {CommentID: "c2", Polarity: "positive", IsQuestion: false},
		"c3": {CommentID: "c3", Polarity: "negative", IsRiskFlag: false, Emotion: "disappointed"},
	}
	rows := BuildAIComparison(comments, anns)
	q := findAI(rows, "question")
	if q == nil || q.RuleMatched != 1 || q.AIMatched != 1 || q.Both != 1 || q.Annotated != 3 {
		t.Fatalf("question comparison wrong: %+v", q)
	}
	r := findAI(rows, "risk")
	if r == nil || r.RuleMatched != 1 || r.AIMatched != 0 || r.RuleOnly != 1 {
		t.Fatalf("risk comparison wrong (rule-only should surface): %+v", r)
	}
}

func findSummary(cats []ClassificationCategorySummary, key string) *ClassificationCategorySummary {
	for i := range cats {
		if cats[i].Category == key {
			return &cats[i]
		}
	}
	return nil
}

func findAI(rows []AIComparisonRow, key string) *AIComparisonRow {
	for i := range rows {
		if rows[i].Category == key {
			return &rows[i]
		}
	}
	return nil
}
