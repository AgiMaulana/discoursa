package insights

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

type spyMockClient struct {
	name    string
	model   string
	mu      sync.Mutex
	prompts []string
}

func (m *spyMockClient) Name() string  { return m.name }
func (m *spyMockClient) Model() string { return m.model }
func (m *spyMockClient) TestConnection(ctx context.Context) (string, error) {
	return "ok", nil
}
func (m *spyMockClient) CompleteJSON(ctx context.Context, sys, user string) (string, error) {
	m.mu.Lock()
	m.prompts = append(m.prompts, sys+"\n"+user)
	m.mu.Unlock()

	switch {
	case strings.Contains(user, "define 5 to 8"):
		return `{"aspects":["Pricing & Value","Product Quality"]}`, nil
	case strings.Contains(user, "Classify every comment"):
		return `{"annotations":[
			{"id":"c1","polarity":"positive","emotion":"excited","aspects":["Product Quality"],"driver":"Loves serum results","is_question":false,"is_risk_flag":false,"confidence":0.94,"detected_language":"mixed","slang_notes":"gacor = awesome/effective","is_sarcasm":false},
			{"id":"c2","polarity":"negative","emotion":"skeptical","aspects":["Pricing & Value"],"driver":"Sarcastic about price","is_question":true,"is_risk_flag":false,"confidence":0.82,"detected_language":"id","slang_notes":"mahal banget = very expensive","is_sarcasm":true}
		]}`, nil
	case strings.Contains(user, "Translate each comment"):
		return `{"translations":[
			{"comment_id":"c1","detected_language":"mixed","translated_text":"OMG this serum is awesome, instant buy!","slang_notes":"gacor = awesome, auto beli = instant buy","is_sarcasm":false,"confidence":0.95}
		]}`, nil
	default:
		return `{"executive_summary":["Positive sentiment leads"],"pinned_faq":"Check link in bio","reply_templates":[],"team_actions":{"community":["Reply"],"content":["Make Reel"],"product":[]}}`, nil
	}
}

func TestWorkspaceAIPolicyEnforcement(t *testing.T) {
	global := PublicConfig{
		Provider:            ProviderOpenAI,
		Model:               "gpt-4o-mini",
		BaseURL:             "https://api.openai.com/v1",
		AnonymizeBeforeSend: true,
		MaxSubstantive:      300,
	}

	// Local-only workspace must reject cloud OpenAI inherited from global
	localPol := &store.WorkspaceAIPolicy{
		WorkspaceID:         "client_bank",
		InheritGlobal:       true,
		LocalOnly:           true,
		AnonymizeBeforeSend: true,
	}
	eff1 := ResolveEffectivePolicy(global, localPol)
	if err := ValidatePolicyForExecution(eff1, localPol, false); err == nil {
		t.Fatalf("expected local-only workspace to reject OpenAI")
	}

	// Local-only workspace must also reject ACP (since installed ACP agents may call remote models)
	acpPol := &store.WorkspaceAIPolicy{
		WorkspaceID:   "client_bank",
		InheritGlobal: false,
		Provider:      ProviderACP,
		ACPAgentID:    "agy",
		LocalOnly:     true,
	}
	effACP := ResolveEffectivePolicy(global, acpPol)
	if err := ValidatePolicyForExecution(effACP, acpPol, false); err == nil {
		t.Fatalf("expected local-only workspace to reject ACP")
	}

	// Local-only workspace allows localhost Ollama, rejects remote Ollama host
	ollamaLocal := &store.WorkspaceAIPolicy{
		WorkspaceID:   "client_bank",
		InheritGlobal: false,
		Provider:      ProviderOllama,
		BaseURL:       "http://127.0.0.1:11434",
		LocalOnly:     true,
	}
	if err := ValidatePolicyForExecution(ResolveEffectivePolicy(global, ollamaLocal), ollamaLocal, false); err != nil {
		t.Fatalf("expected local-only workspace to allow localhost Ollama, got %v", err)
	}
	ollamaRemote := &store.WorkspaceAIPolicy{
		WorkspaceID:   "client_bank",
		InheritGlobal: false,
		Provider:      ProviderOllama,
		BaseURL:       "https://remote-ollama.example.com",
		LocalOnly:     true,
	}
	if err := ValidatePolicyForExecution(ResolveEffectivePolicy(global, ollamaRemote), ollamaRemote, false); err == nil {
		t.Fatalf("expected local-only workspace to reject remote Ollama host")
	}

	// Background AI blocked unless explicitly enabled
	if err := ValidatePolicyForExecution(ResolveEffectivePolicy(global, ollamaLocal), ollamaLocal, true); err == nil {
		t.Fatalf("expected background AI to be blocked when AllowBackgroundAI is false")
	}
	ollamaLocal.AllowBackgroundAI = true
	if err := ValidatePolicyForExecution(ResolveEffectivePolicy(global, ollamaLocal), ollamaLocal, true); err != nil {
		t.Fatalf("expected background AI allowed when explicitly enabled, got %v", err)
	}
}

func TestStrictPromptRedactionAcrossAllThreePassesAndTranslation(t *testing.T) {
	spy := &spyMockClient{name: "mock", model: "deterministic-v1"}
	comments := []models.Comment{
		{
			ID:        "c1",
			Username:  "secret_alice",
			FullName:  "Alice Secret",
			UserID:    "987654321",
			Text:      "OMG serum ini gacor banget @external_budi contact alice@secret.com +62 812-3456-7890 auto beli!",
			LikeCount: 25,
		},
		{
			ID:        "c2",
			Username:  "sarcastic_charlie",
			FullName:  "Charlie Real",
			UserID:    "111222333",
			Text:      "Wah murah banget ya harganya (sarkas) @secret_alice?",
			LikeCount: 12,
		},
	}

	bundle, err := Run(context.Background(), spy, RunOptions{
		Comments:            comments,
		SourceMetadata:      map[string]any{"shortcode": "POST1", "api_key": "SHOULD_NOT_LEAK"},
		AnonymizeBeforeSend: true,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(spy.prompts) != 3 {
		t.Fatalf("expected 3 prompts (aspects, classify, synthesize), got %d", len(spy.prompts))
	}

	forbidden := []string{
		"secret_alice",
		"Alice Secret",
		"987654321",
		"external_budi",
		"alice@secret.com",
		"812-3456-7890",
		"sarcastic_charlie",
		"SHOULD_NOT_LEAK",
	}
	for passIdx, prompt := range spy.prompts {
		for _, secret := range forbidden {
			if strings.Contains(prompt, secret) {
				t.Errorf("Pass %d leaked PII/secret %q into prompt!", passIdx+1, secret)
			}
		}
	}

	// Local originals in bundle must remain intact
	if bundle.PromptVersion != CurrentPromptVersion {
		t.Errorf("expected PromptVersion %q, got %q", CurrentPromptVersion, bundle.PromptVersion)
	}
	if bundle.Annotations["c1"].DetectedLanguage != "mixed" || !bundle.Annotations["c2"].IsSarcasm {
		t.Errorf("expected multilingual & sarcasm fields preserved: %+v", bundle.Annotations)
	}

	// Translation preserves original comment text untouched
	trs, err := TranslateComments(context.Background(), spy, comments[:1], "en", true)
	if err != nil || len(trs) != 1 {
		t.Fatalf("TranslateComments failed: %+v err=%v", trs, err)
	}
	if trs[0].OriginalText != comments[0].Text {
		t.Errorf("OriginalText was modified: got %q", trs[0].OriginalText)
	}
	if trs[0].TranslatedText == "" {
		t.Errorf("expected non-empty translation")
	}
}
