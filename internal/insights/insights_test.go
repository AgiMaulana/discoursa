package insights

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
)

func TestPrepareAndAggregateExactMath(t *testing.T) {
	comments := []models.Comment{
		{ID: "1", Username: "fan1", Text: "Love this design so much!", LikeCount: 99, IsVerified: true},
		{ID: "2", Username: "buyer1", Text: "How much is this? Where to buy?", LikeCount: 9},
		{ID: "3", Username: "angry1", Text: "Arrived broken, total scam", LikeCount: 49},
		{ID: "4", Username: "spam1", Text: "🔥🔥🔥", LikeCount: 0},
		{ID: "5", Username: "tagger", Text: "@alice @bob", LikeCount: 0},
	}

	ds := PrepareComments(comments, "@mybrand", 0, true)
	if ds.NoiseCount != 2 || len(ds.Substantive) != 3 {
		t.Fatalf("unexpected noise triage: noise=%d sub=%d", ds.NoiseCount, len(ds.Substantive))
	}
	// Verify anonymization for cloud prompts
	if ds.Target[0].PromptUsername != "user_001" {
		t.Errorf("expected anonymized prompt username user_001, got %q", ds.Target[0].PromptUsername)
	}

	anns := map[string]Annotation{
		"1": {ID: "1", Polarity: "positive", Emotion: "loved", Aspects: []string{"Design"}, Driver: "Loves the sleek design"},
		"2": {ID: "2", Polarity: "neutral", Emotion: "curious_purchase_intent", Aspects: []string{"Pricing"}, Driver: "Asking price and link", IsQuestion: true},
		"3": {ID: "3", Polarity: "negative", Emotion: "frustrated", Aspects: []string{"Quality"}, Driver: "Product arrived broken", IsRiskFlag: true},
	}

	stats := Aggregate(ds, anns, map[string]any{"shortcode": "DEMO1"})
	// Total like weight: (1+99) + (1+9) + (1+49) = 100 + 10 + 50 = 160
	if stats.Dataset.TotalLikeWeight != 160 {
		t.Fatalf("expected total like weight 160, got %d", stats.Dataset.TotalLikeWeight)
	}
	if stats.Dataset.AnalyzedCount != 3 || stats.Dataset.CoveragePct != 100 {
		t.Fatalf("unexpected dataset stats: %+v", stats.Dataset)
	}
	if len(stats.UnansweredQuestions) != 1 || stats.UnansweredQuestions[0].ID != "2" {
		t.Fatalf("unexpected unanswered questions: %+v", stats.UnansweredQuestions)
	}
	if len(stats.RiskFlags) != 1 || stats.RiskFlags[0].ID != "3" {
		t.Fatalf("unexpected risk flags: %+v", stats.RiskFlags)
	}
	if len(stats.VerifiedVoices) != 1 || stats.VerifiedVoices[0].ID != "1" {
		t.Fatalf("unexpected verified voices: %+v", stats.VerifiedVoices)
	}

	// Test export & re-import round-trip
	dir := t.TempDir()
	bundle := &ReportBundle{Summary: stats, Annotations: anns, Provider: "test", Model: "mock"}
	written, err := ExportBundle(bundle, comments, dir)
	if err != nil || len(written) != 3 {
		t.Fatalf("ExportBundle failed: files=%v err=%v", written, err)
	}

	imported, err := ImportReportFromSummaryFile(filepath.Join(dir, "summary_stats.json"))
	if err != nil {
		t.Fatalf("ImportReportFromSummaryFile failed: %v", err)
	}
	if imported.Summary.Dataset.TotalLikeWeight != 160 {
		t.Errorf("imported like weight mismatch: %d", imported.Summary.Dataset.TotalLikeWeight)
	}
}

func TestSampledDenominatorsDistinguishAllFromAnalyzed(t *testing.T) {
	comments := []models.Comment{
		{ID: "1", Username: "a", Text: "Love this serum!", LikeCount: 10, IsVerified: true},
		{ID: "2", Username: "b", Text: "Where to buy?", LikeCount: 5},
		{ID: "3", Username: "c", Text: "Arrived broken, scammm!", LikeCount: 4},
		{ID: "4", Username: "d", Text: "Amazing results memang!", LikeCount: 3},
		{ID: "5", Username: "e", Text: "🔥🔥", LikeCount: 99},
	}

	ds := PrepareComments(comments, "", 2, true)
	if !ds.Sampled || len(ds.Target) != 2 || len(ds.Substantive) != 4 || ds.NoiseCount != 1 {
		t.Fatalf("expected stratified sample of 2 from 4 substantive/1 noise, got sampled=%v target=%d sub=%d noise=%d", ds.Sampled, len(ds.Target), len(ds.Substantive), ds.NoiseCount)
	}

	anns := map[string]Annotation{}
	for _, pc := range ds.Target {
		anns[pc.Comment.ID] = Annotation{ID: pc.Comment.ID, Polarity: "positive", Emotion: "loved"}
	}
	stats := Aggregate(ds, anns, nil)
	d := stats.Dataset
	if !d.Sampled || d.TotalComments != 5 || d.SubstantiveCount != 4 || d.NoiseCount != 1 || d.AnalysisTargetCount != 2 || d.AnalyzedCount != 2 {
		t.Fatalf("unexpected sampled denominators: %+v", d)
	}
	if d.CoveragePct != 100 {
		t.Errorf("expected coverage 100%% of sample target, got %v", d.CoveragePct)
	}
	wantWeight := 0
	for _, pc := range ds.Target {
		wantWeight += 1 + pc.Comment.LikeCount
	}
	if d.TotalLikeWeight != wantWeight {
		t.Errorf("like-weight should sum over analyzed sample: got %d want %d", d.TotalLikeWeight, wantWeight)
	}
}

func TestConfigStoreNeverExposesAPIKey(t *testing.T) {
	dir := t.TempDir()
	cs := NewFileOnlyConfigStore(dir)

	pub, err := cs.SaveConfig(SaveConfigRequest{
		Provider:            ProviderGemini,
		Model:               "gemini-2.5-flash",
		APIKey:              "super-secret-key-123",
		AnonymizeBeforeSend: true,
		MaxSubstantive:      250,
	})
	if err != nil {
		t.Fatalf("SaveConfig error: %v", err)
	}
	if !pub.HasKey || pub.Provider != ProviderGemini {
		t.Fatalf("unexpected public config: %+v", pub)
	}
	rawPub, _ := json.Marshal(pub)
	if strings.Contains(string(rawPub), "super-secret-key-123") {
		t.Fatalf("API key leaked into PublicConfig JSON!")
	}
	if got := cs.ResolveAPIKey(ProviderGemini, ""); got != "super-secret-key-123" {
		t.Fatalf("ResolveAPIKey failed, got %q", got)
	}

	// Verify ai_secrets.json has 0600 permissions
	st, err := os.Stat(filepath.Join(dir, "ai_secrets.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600 on ai_secrets.json, got %v err=%v", st.Mode().Perm(), err)
	}

	// Clear key
	pub2, err := cs.SaveConfig(SaveConfigRequest{Provider: ProviderGemini, ClearAPIKey: true})
	if err != nil || pub2.HasKey {
		t.Fatalf("expected HasKey=false after clear, got %+v err=%v", pub2, err)
	}
}

func TestAllFourProvidersAndFullRunnerMock(t *testing.T) {
	mockResponseForPrompt := func(prompt string) string {
		switch {
		case strings.Contains(prompt, "define 5 to 8"):
			return `{"aspects": ["Product Quality", "Pricing & Value"]}`
		case strings.Contains(prompt, "executive_summary"):
			return `{"executive_summary":["Overall sentiment is strong"],"pinned_faq":"Thanks for asking! Check our bio link.","reply_templates":[{"question":"Price?","suggested_copy":"$29 in bio!"}],"team_actions":{"community":["Pin FAQ"],"content":["Show price in caption"],"product":["Keep quality high"]}}`
		default:
			return `{"annotations":[{"id":"1","polarity":"positive","emotion":"loved","aspects":["Product Quality"],"driver":"Loves build quality","is_question":false,"is_risk_flag":false,"confidence":0.95}]}`
		}
	}

	// 1. Ollama mock
	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = w.Write([]byte(`{"models":[{"name":"qwen2.5:7b"}]}`))
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body)
		resp := map[string]any{"message": map[string]string{"content": mockResponseForPrompt(string(b))}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer ollamaSrv.Close()

	// 2. Gemini mock
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "gem-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body)
		resp := map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": mockResponseForPrompt(string(b))}}}},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer geminiSrv.Close()

	// 3. OpenAI mock
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer oa-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body)
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": mockResponseForPrompt(string(b))}},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer openaiSrv.Close()

	// 4. Anthropic mock
	anthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "ant-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		b, _ := json.Marshal(body)
		resp := map[string]any{
			"content": []map[string]string{{"type": "text", "text": mockResponseForPrompt(string(b))}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer anthSrv.Close()

	cases := []ProviderOptions{
		{Provider: ProviderOllama, BaseURL: ollamaSrv.URL, Model: "qwen2.5:7b"},
		{Provider: ProviderGemini, BaseURL: geminiSrv.URL, APIKey: "gem-key", Model: "gemini-2.5-flash"},
		{Provider: ProviderOpenAI, BaseURL: openaiSrv.URL, APIKey: "oa-key", Model: "gpt-4o-mini"},
		{Provider: ProviderAnthropic, BaseURL: anthSrv.URL, APIKey: "ant-key", Model: "claude-3-5-haiku-latest"},
	}

	sampleComments := []models.Comment{
		{ID: "1", Username: "real_alice", Text: "Best quality ever!", LikeCount: 20},
	}

	for _, tc := range cases {
		client, err := NewProviderClient(tc)
		if err != nil {
			t.Fatalf("NewProviderClient(%s) error: %v", tc.Provider, err)
		}
		msg, err := client.TestConnection(context.Background())
		if err != nil || msg == "" {
			t.Fatalf("TestConnection(%s) failed: msg=%q err=%v", tc.Provider, msg, err)
		}

		bundle, err := Run(context.Background(), client, RunOptions{
			Comments:            sampleComments,
			AnonymizeBeforeSend: true,
		})
		if err != nil {
			t.Fatalf("Run(%s) failed: %v", tc.Provider, err)
		}
		if bundle.Summary.Dataset.AnalyzedCount != 1 || bundle.Annotations["1"].Emotion != "loved" {
			t.Errorf("unexpected runner output for %s: %+v", tc.Provider, bundle)
		}
		if bundle.Synthesis.PinnedFAQ == "" {
			t.Errorf("expected pinned FAQ for %s", tc.Provider)
		}
	}
}
