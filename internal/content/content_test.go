package content

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

type mockContentClient struct {
	lastPrompt string
}

func (m *mockContentClient) Name() string                                       { return "mock" }
func (m *mockContentClient) Model() string                                      { return "test-model" }
func (m *mockContentClient) TestConnection(ctx context.Context) (string, error) { return "ok", nil }
func (m *mockContentClient) CompleteJSON(ctx context.Context, sys, user string) (string, error) {
	m.lastPrompt = user
	return `{"title":"Serum FAQ Reel","hooks":["Stop guessing your shade"],"body":"Guaranteed miracle? No, real hydration backed by audience questions.","scenes_or_slides":[{"index":1,"visual":"Comment overlay","copy":"How much is it?"}],"cta":"Comment LINK"}`, nil
}

func TestOpportunitiesDraftsProhibitedPhrasesAndExports(t *testing.T) {
	comments := []models.Comment{
		{ID: "c1", Username: "real_buyer", Text: "Harga berapa kak? @friend_x", LikeCount: 15},
		{ID: "c2", Username: "fan_1", Text: "Love this serum so much, recommended!", LikeCount: 20},
		{ID: "c3", Username: "brand_acc", ParentID: "c2", IsReply: true, Text: "Thanks!"},
		{ID: "c4", Username: "angry_1", Text: "Broken pump, very disappointed", LikeCount: 3},
	}

	opps := ExtractOpportunities(comments, nil, true)
	if len(opps) < 3 {
		t.Fatalf("expected >= 3 opportunities, got %d: %+v", len(opps), opps)
	}
	// Each opportunity must trace to exact source comment IDs and coverage note
	for _, o := range opps {
		if len(o.SourceCommentIDs) == 0 || o.CoverageNote == "" {
			t.Errorf("opportunity missing evidence traceability: %+v", o)
		}
	}

	// Unanswered lead detection ignores comments already replied to by brand_acc
	leads := DetectUnansweredLeads(comments, "@brand_acc")
	if len(leads) != 1 || leads[0].ID != "c1" {
		t.Fatalf("expected 1 unanswered lead (c1), got %+v", leads)
	}

	// Draft generation with anonymization and prohibited phrase enforcement
	mc := &mockContentClient{}
	voice := &store.BrandVoiceProfile{
		ID:                "bv_1",
		Name:              "Clean Skincare",
		Tone:              "Honest, warm",
		ProhibitedPhrases: []string{"Guaranteed miracle?"},
	}
	draft, err := GenerateDraft(context.Background(), mc, DraftRequest{
		WorkspaceID:    store.DefaultWorkspaceID,
		ArtifactType:   "reel_script",
		TopicTitle:     "Pricing & Shade Guide",
		SourceComments: comments[:1],
		CoverageNote:   "1/4 substantive",
		Voice:          voice,
		Anonymize:      true,
	})
	if err != nil {
		t.Fatalf("GenerateDraft failed: %v", err)
	}
	if strings.Contains(mc.lastPrompt, "real_buyer") || strings.Contains(mc.lastPrompt, "friend_x") {
		t.Errorf("prompt leaked unredacted handle: %s", mc.lastPrompt)
	}
	if strings.Contains(strings.ToLower(draft.Body), "guaranteed miracle") {
		t.Errorf("prohibited phrase was not stripped from draft body: %q", draft.Body)
	}

	// Testimonial export strictly obeys reuse_permission & anonymization
	tmp := t.TempDir()
	libItems := []store.LibraryItem{
		{ID: "l1", Kind: "testimonial", Title: "Public review", QuestionOrQuote: "Love it", SourceUsername: "public_sara", ApprovalStatus: "approved", ReusePermission: "granted_public"},
		{ID: "l2", Kind: "testimonial", Title: "Anon review", QuestionOrQuote: "Great!", SourceUsername: "private_dina", ApprovalStatus: "approved", ReusePermission: "granted_anonymous"},
		{ID: "l3", Kind: "testimonial", Title: "Denied review", QuestionOrQuote: "Nope", SourceUsername: "denied_user", ApprovalStatus: "approved", ReusePermission: "denied"},
	}
	csvPath := filepath.Join(tmp, "library.csv")
	_, count, err := ExportLibraryCSV(libItems, csvPath, false, true)
	if err != nil || count != 2 {
		t.Fatalf("ExportLibraryCSV expected 2 rows (denied excluded), got count=%d err=%v", count, err)
	}
	raw, _ := os.ReadFile(csvPath)
	text := string(raw)
	if !strings.Contains(text, "public_sara") {
		t.Errorf("expected granted_public username when anonymize=false")
	}
	if strings.Contains(text, "private_dina") || strings.Contains(text, "denied_user") {
		t.Errorf("private_dina or denied_user leaked into testimonial export: %s", text)
	}
}
