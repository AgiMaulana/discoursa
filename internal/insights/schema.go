package insights

import "strings"

var ValidPolarities = map[string]bool{
	"positive": true,
	"negative": true,
	"neutral":  true,
	"mixed":    true,
}

var ValidEmotions = map[string]bool{
	"loved":                   true,
	"excited":                 true,
	"grateful":                true,
	"amused":                  true,
	"frustrated":              true,
	"disappointed":            true,
	"hated":                   true,
	"skeptical":               true,
	"confused":                true,
	"curious_purchase_intent": true,
	"suggestion_request":      true,
	"informational":           true,
}

// Annotation is the per-comment AI classification matching skills/ig-comment-insights.
type Annotation struct {
	ID               string   `json:"id"`
	Polarity         string   `json:"polarity"`
	Emotion          string   `json:"emotion"`
	SecondaryEmotion string   `json:"secondary_emotion,omitempty"`
	Aspects          []string `json:"aspects"`
	Driver           string   `json:"driver"`
	IsQuestion       bool     `json:"is_question"`
	IsRiskFlag       bool     `json:"is_risk_flag"`
	Confidence       float64  `json:"confidence"`
	DetectedLanguage string   `json:"detected_language,omitempty"`
	TranslatedText   string   `json:"translated_text,omitempty"`
	TranslationLang  string   `json:"translation_lang,omitempty"`
	SlangNotes       string   `json:"slang_notes,omitempty"`
	IsSarcasm        bool     `json:"is_sarcasm,omitempty"`
	HumanReviewed    bool     `json:"human_reviewed,omitempty"`
}

// Normalize cleans and validates polarity/emotion labels with safe fallbacks.
func (a *Annotation) Normalize() {
	a.Polarity = strings.ToLower(strings.TrimSpace(a.Polarity))
	if !ValidPolarities[a.Polarity] {
		a.Polarity = "neutral"
	}
	a.Emotion = strings.ToLower(strings.TrimSpace(a.Emotion))
	if !ValidEmotions[a.Emotion] {
		a.Emotion = "informational"
	}
	a.SecondaryEmotion = strings.ToLower(strings.TrimSpace(a.SecondaryEmotion))
	if a.SecondaryEmotion != "" && !ValidEmotions[a.SecondaryEmotion] {
		a.SecondaryEmotion = ""
	}
	cleanedAspects := make([]string, 0, len(a.Aspects))
	seen := make(map[string]bool)
	for _, asp := range a.Aspects {
		t := strings.TrimSpace(asp)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		cleanedAspects = append(cleanedAspects, t)
	}
	if len(cleanedAspects) == 0 {
		cleanedAspects = []string{"General"}
	}
	a.Aspects = cleanedAspects
	a.Driver = strings.TrimSpace(a.Driver)
	if a.Confidence <= 0 || a.Confidence > 1 {
		a.Confidence = 0.8
	}
}

type DatasetStats struct {
	TotalComments       int            `json:"total_comments"`
	SubstantiveCount    int            `json:"substantive_count"`
	NoiseCount          int            `json:"noise_count"`
	NoiseBreakdown      map[string]int `json:"noise_breakdown,omitempty"`
	Sampled             bool           `json:"sampled"`
	AnalysisTargetCount int            `json:"analysis_target_count"`
	AnalyzedCount       int            `json:"analyzed_count"`
	TotalLikeWeight     int            `json:"total_like_weight"`
	CoveragePct         float64        `json:"coverage_pct"`
}

type PolarityStat struct {
	Polarity      string  `json:"polarity"`
	Count         int     `json:"count"`
	VolumePct     float64 `json:"volume_pct"`
	WeightedScore int     `json:"weighted_score"`
	WeightedPct   float64 `json:"weighted_pct"`
}

type EmotionStat struct {
	Emotion       string  `json:"emotion"`
	Count         int     `json:"count"`
	VolumePct     float64 `json:"volume_pct"`
	WeightedScore int     `json:"weighted_score"`
	WeightedPct   float64 `json:"weighted_pct"`
}

type QuoteRef struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	IsVerified bool   `json:"is_verified"`
	LikeCount  int    `json:"like_count"`
	Text       string `json:"text"`
	Polarity   string `json:"polarity,omitempty"`
	Emotion    string `json:"emotion,omitempty"`
	Driver     string `json:"driver,omitempty"`
}

type AspectStat struct {
	Aspect            string         `json:"aspect"`
	Count             int            `json:"count"`
	VolumePct         float64        `json:"volume_pct"`
	WeightedScore     int            `json:"weighted_score"`
	WeightedPct       float64        `json:"weighted_pct"`
	PolarityCounts    map[string]int `json:"polarity_counts"`
	TopEmotions       map[string]int `json:"top_emotions,omitempty"`
	TopDrivers        []string       `json:"top_drivers,omitempty"`
	RepresentativeRef []QuoteRef     `json:"representative_quotes,omitempty"`
}

// SummaryStats mirrors the JSON schema emitted by skills/ig-comment-insights/scripts/aggregate_analysis.py.
type SummaryStats struct {
	SourceMetadata      map[string]any `json:"source_metadata,omitempty"`
	Dataset             DatasetStats   `json:"dataset"`
	ValidationWarnings  []string       `json:"validation_warnings,omitempty"`
	PolarityBreakdown   []PolarityStat `json:"polarity_breakdown"`
	EmotionBreakdown    []EmotionStat  `json:"emotion_breakdown"`
	AspectBreakdown     []AspectStat   `json:"aspect_breakdown,omitempty"`
	UnansweredQuestions []QuoteRef     `json:"unanswered_questions,omitempty"`
	VerifiedVoices      []QuoteRef     `json:"verified_voices,omitempty"`
	RiskFlags           []QuoteRef     `json:"risk_flags,omitempty"`
}

type FAQItem struct {
	Question      string `json:"question"`
	SuggestedCopy string `json:"suggested_copy"`
}

type TeamActions struct {
	Community []string `json:"community,omitempty"`
	Content   []string `json:"content,omitempty"`
	Product   []string `json:"product,omitempty"`
}

type ExecutiveSynthesis struct {
	ExecutiveSummary []string    `json:"executive_summary,omitempty"`
	PinnedFAQ        string      `json:"pinned_faq,omitempty"`
	ReplyTemplates   []FAQItem   `json:"reply_templates,omitempty"`
	TeamActions      TeamActions `json:"team_actions,omitempty"`
	// DraftCopy is always true for model-generated copy: nothing is published or verified automatically.
	DraftCopy        bool       `json:"draft_copy,omitempty"`
	DraftDisclaimer  string     `json:"draft_disclaimer,omitempty"`
	EvidenceToVerify []QuoteRef `json:"evidence_to_verify,omitempty"`
}

// DraftCopyDisclaimer is attached to generated copy so no output implies publication or verified commitments.
const DraftCopyDisclaimer = "AI-generated draft copy - not published, not sent, and not independently verified. A person must confirm each claim against the linked comment evidence before copying, pinning, or posting."

// ReportBundle is the complete payload rendered in the GUI and exported to disk.
type ReportBundle struct {
	Summary        SummaryStats          `json:"summary"`
	Annotations    map[string]Annotation `json:"annotations,omitempty"`
	Synthesis      ExecutiveSynthesis    `json:"synthesis"`
	MarkdownReport string                `json:"markdown_report,omitempty"`
	Provider       string                `json:"provider,omitempty"`
	Model          string                `json:"model,omitempty"`
	PromptVersion  string                `json:"prompt_version,omitempty"`
	ElapsedSeconds float64               `json:"elapsed_seconds,omitempty"`
	GeneratedAt    string                `json:"generated_at,omitempty"`
	SourceFile     string                `json:"source_file,omitempty"`
}

// ProgressEvent streams live progress of AI Insights runs to the GUI/CLI.
type ProgressEvent struct {
	Stage            string `json:"stage"`
	CompletedBatches int    `json:"completed_batches"`
	TotalBatches     int    `json:"total_batches"`
	Message          string `json:"message"`
}
