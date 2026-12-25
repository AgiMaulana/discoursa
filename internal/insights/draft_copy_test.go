package insights

import (
	"strings"
	"testing"
)

func TestDraftCopyMarkedAndEvidenceLinked(t *testing.T) {
	bundle := &ReportBundle{
		Summary: SummaryStats{
			Dataset:             DatasetStats{TotalComments: 3, AnalyzedCount: 3},
			UnansweredQuestions: []QuoteRef{{ID: "c1", Username: "u1", Text: "Is it halal?", LikeCount: 4}},
			RiskFlags:           []QuoteRef{{ID: "c2", Username: "u2", Text: "Expired batch!", LikeCount: 9}},
		},
		Synthesis: ExecutiveSynthesis{
			ExecutiveSummary: []string{"Audience sentiment leans positive."},
			PinnedFAQ:        "Our team is reviewing this issue and an update will follow.",
			ReplyTemplates:   []FAQItem{{Question: "Price?", SuggestedCopy: "Check our bio."}},
			DraftCopy:        true,
			DraftDisclaimer:  DraftCopyDisclaimer,
			EvidenceToVerify: []QuoteRef{{ID: "c1", Username: "u1", Text: "Is it halal?", LikeCount: 4}},
		},
	}
	md := RenderMarkdownReport(bundle)
	for _, want := range []string{
		"Draft Pinned Comment / FAQ (NOT PUBLISHED",
		DraftCopyDisclaimer,
		"Evidence to Verify Draft Claims Against",
		"Limitations: sentiment describes the analyzed sample",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	if !strings.Contains(md, "Is it halal?") {
		t.Error("markdown should link evidence comment for draft verification")
	}

	// pickEvidenceToVerify links concrete comments from the deterministic summary.
	ev := pickEvidenceToVerify(bundle.Summary, 6)
	if len(ev) != 2 || ev[0].ID != "c1" || ev[1].ID != "c2" {
		t.Errorf("unexpected evidence list: %+v", ev)
	}
}
