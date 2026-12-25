package insights

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/AgiMaulana/discoursa/internal/exporter"
	"github.com/AgiMaulana/discoursa/internal/models"
)

const CurrentPromptVersion = "v2-multilingual"

// RunOptions configures an end-to-end 3-pass AI Comment Insights run.
type RunOptions struct {
	Comments            []models.Comment
	SourceMetadata      map[string]any
	BrandHandle         string
	AnonymizeBeforeSend bool
	MaxSubstantive      int
	BatchSize           int
	Concurrency         int
	OnProgress          func(ProgressEvent)
}

// Run executes Pass 1 (Aspect Discovery), Pass 2 (Concurrent Classification),
// deterministic Aggregation, and Pass 3 (Executive Synthesis & Pinned FAQ).
func Run(ctx context.Context, client ProviderClient, opts RunOptions) (*ReportBundle, error) {
	if client == nil {
		return nil, errors.New("AI provider client is nil")
	}
	if closer, ok := client.(io.Closer); ok {
		defer closer.Close()
	}
	if len(opts.Comments) == 0 {
		return nil, errors.New("no comments provided for analysis")
	}
	startTime := time.Now()

	batchSize := opts.BatchSize
	if batchSize <= 0 {
		batchSize = 40
	}
	conc := opts.Concurrency
	if conc <= 0 {
		if client.Name() == ProviderACP {
			conc = 1
		} else {
			conc = 2
		}
	}

	emit := func(stage string, done, total int, msg string) {
		if opts.OnProgress != nil {
			opts.OnProgress(ProgressEvent{
				Stage:            stage,
				CompletedBatches: done,
				TotalBatches:     total,
				Message:          msg,
			})
		}
	}

	emit("prepare", 0, 1, "Triaging noise and preparing comment batches…")
	ds := PrepareComments(opts.Comments, opts.BrandHandle, opts.MaxSubstantive, opts.AnonymizeBeforeSend)
	if len(ds.Target) == 0 {
		return nil, errors.New("no substantive comments found after filtering emoji/tag/spam noise")
	}

	// Pass 1: Aspect Discovery
	emit("aspects", 0, 1, "Pass 1: Discovering post-specific themes & aspects…")
	aspects, err := discoverAspects(ctx, client, ds.Target)
	if err != nil {
		return nil, fmt.Errorf("aspect discovery failed: %w", err)
	}

	// Pass 2: Concurrent Batch Classification
	batches := chunkPrepared(ds.Target, batchSize)
	totalBatches := len(batches)
	emit("classify", 0, totalBatches, fmt.Sprintf("Pass 2: Classifying %d comments across %d batch(es)…", len(ds.Target), totalBatches))

	var (
		mu          sync.Mutex
		annotations = make(map[string]Annotation, len(ds.Target))
		completed   int
	)

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(conc)

	for idx, batch := range batches {
		batchIdx := idx
		batchCopy := batch
		g.Go(func() error {
			parsed, cerr := classifyBatchWithRetry(gctx, client, aspects, batchCopy)
			if cerr != nil {
				return fmt.Errorf("batch %d/%d failed: %w", batchIdx+1, totalBatches, cerr)
			}
			mu.Lock()
			for _, ann := range parsed {
				ann.Normalize()
				if ann.ID != "" {
					annotations[ann.ID] = ann
				}
			}
			completed++
			done := completed
			mu.Unlock()
			emit("classify", done, totalBatches, fmt.Sprintf("Pass 2: Classified batch %d/%d…", done, totalBatches))
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// Deterministic Aggregation
	emit("aggregate", totalBatches, totalBatches, "Computing exact unweighted and like-weighted metrics…")
	summary := Aggregate(ds, annotations, opts.SourceMetadata)

	// Pass 3: Executive Synthesis & Pinned FAQ (strictly redact stats payload when anonymize is enabled)
	emit("synthesize", totalBatches, totalBatches, "Pass 3: Drafting executive summary, pinned FAQ, and team actions…")
	synthStats := summary
	if opts.AnonymizeBeforeSend {
		synthStats = RedactSummaryStats(summary, ds.HandleMap)
	}
	synthesis, synErr := synthesizeReport(ctx, client, synthStats)
	if synErr != nil {
		// Graceful fallback: never discard validated metrics if synthesis fails
		synthesis = ExecutiveSynthesis{
			ExecutiveSummary: []string{
				fmt.Sprintf("Analyzed %d substantive comments (%d total like-weight).", summary.Dataset.AnalyzedCount, summary.Dataset.TotalLikeWeight),
			},
		}
	}
	synthesis.DraftCopy = true
	synthesis.DraftDisclaimer = DraftCopyDisclaimer
	synthesis.EvidenceToVerify = pickEvidenceToVerify(summary, 6)

	bundle := &ReportBundle{
		Summary:        summary,
		Annotations:    annotations,
		Synthesis:      synthesis,
		Provider:       client.Name(),
		Model:          client.Model(),
		PromptVersion:  CurrentPromptVersion,
		ElapsedSeconds: float64(int(time.Since(startTime).Seconds()*10)) / 10,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	bundle.MarkdownReport = RenderMarkdownReport(bundle)
	emit("done", totalBatches, totalBatches, "AI Insights complete!")
	return bundle, nil
}

func chunkPrepared(items []PreparedComment, size int) [][]PreparedComment {
	var out [][]PreparedComment
	for i := 0; i < len(items); i += size {
		end := i + size
		if end > len(items) {
			end = len(items)
		}
		out = append(out, items[i:end])
	}
	return out
}

func discoverAspects(ctx context.Context, client ProviderClient, target []PreparedComment) ([]string, error) {
	sample := target
	if len(sample) > 60 {
		sample = sample[:60]
	}
	var lines []string
	for _, pc := range sample {
		txt := strings.ReplaceAll(pc.PromptText, "\n", " ")
		if len(txt) > 180 {
			txt = txt[:180] + "…"
		}
		lines = append(lines, fmt.Sprintf("- (%d likes) %s", pc.Comment.LikeCount, txt))
	}

	sys := `You are a senior social media insights analyst. Return ONLY valid JSON.`
	user := fmt.Sprintf(`Read these sample Instagram comments and define 5 to 8 mutually exclusive, concise Title Case aspects tailored to this post/campaign (e.g. "Pricing & Value", "Product Quality", "Creative & Storytelling", "Customer Service").

Comments:
%s

Respond with JSON: {"aspects": ["Aspect 1", "Aspect 2", ...]}`, strings.Join(lines, "\n"))

	raw, err := client.CompleteJSON(ctx, sys, user)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Aspects []string `json:"aspects"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil || len(resp.Aspects) == 0 {
		return []string{"Product & Value", "Creative & Storytelling", "Customer Experience", "Brand Sentiment", "Questions & Requests"}, nil
	}
	return resp.Aspects, nil
}

func classifyBatchWithRetry(ctx context.Context, client ProviderClient, aspects []string, batch []PreparedComment) ([]Annotation, error) {
	type promptItem struct {
		ID         string `json:"id"`
		Username   string `json:"u"`
		Likes      int    `json:"likes"`
		Text       string `json:"text"`
		ParentText string `json:"parent_text,omitempty"`
	}
	items := make([]promptItem, 0, len(batch))
	for _, pc := range batch {
		items = append(items, promptItem{
			ID:         pc.Comment.ID,
			Username:   pc.PromptUsername,
			Likes:      pc.Comment.LikeCount,
			Text:       pc.PromptText,
			ParentText: pc.PromptParent,
		})
	}
	itemsJSON, _ := json.Marshal(items)

	sys := `You classify Instagram comments using two-tier sentiment, aspect-based sentiment analysis, and multilingual/Indonesian slang detection.
Return ONLY valid JSON matching: {"annotations":[{"id":"...","polarity":"positive|negative|neutral|mixed","emotion":"loved|excited|grateful|amused|frustrated|disappointed|hated|skeptical|confused|curious_purchase_intent|suggestion_request|informational","secondary_emotion":"","aspects":["..."],"driver":"5-14 word reason","is_question":false,"is_risk_flag":false,"confidence":0.9,"detected_language":"en|id|mixed|other","slang_notes":"optional brief slang/idiom meaning","is_sarcasm":false}]}
Rules:
- Score intended meaning (Indonesian slang like gacor/anjay/spill/auto beli/zonk/parah, code-switching ID/EN, sarcasm, emojis like 😭/💀/🔥 on Reels are often amused/loved).
- Interpret replies using parent_text when present.
- Flag is_risk_flag:true ONLY for PR, safety, scam, boycott, or legal escalation signals.
- Reuse aspect names from the provided aspect list.`

	user := fmt.Sprintf("Allowed aspects: %s\n\nClassify every comment in this JSON array:\n%s",
		strings.Join(aspects, ", "), string(itemsJSON))

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		raw, err := client.CompleteJSON(ctx, sys, user)
		if err != nil {
			lastErr = err
			continue
		}
		var wrapper struct {
			Annotations []Annotation `json:"annotations"`
		}
		if err := json.Unmarshal([]byte(raw), &wrapper); err == nil && len(wrapper.Annotations) > 0 {
			return wrapper.Annotations, nil
		}
		var direct []Annotation
		if err := json.Unmarshal([]byte(raw), &direct); err == nil && len(direct) > 0 {
			return direct, nil
		}
		lastErr = errors.New("malformed annotation JSON from model")
	}
	return nil, lastErr
}

func synthesizeReport(ctx context.Context, client ProviderClient, stats SummaryStats) (ExecutiveSynthesis, error) {
	statsJSON, _ := json.Marshal(stats)
	if len(statsJSON) > 14000 {
		// Trim representative quotes if very large
		compact := stats
		compact.VerifiedVoices = nil
		if len(compact.UnansweredQuestions) > 8 {
			compact.UnansweredQuestions = compact.UnansweredQuestions[:8]
		}
		statsJSON, _ = json.Marshal(compact)
	}

	sys := `You are a Head of Social Media Insights. Use ONLY the exact numbers provided in the JSON metrics—never invent statistics. Return ONLY valid JSON.`
	user := fmt.Sprintf(`Given these validated Instagram comment analytics:
%s

Rules for every generated string:
- Treat all copy as an unpublished DRAFT for human review; never imply it was posted, pinned, sent, or approved.
- Never invent company commitments (refunds, replacements, restocks, ETA, policy, escalation) or claim a team "is reviewing" / "will follow up" unless the exact promise appears in the analytics text.
- Do not present sentiment of the analyzed sample as the whole audience; comment likes are agreement signals, not independent people.

Return JSON with this exact structure:
{
  "executive_summary": ["3-5 concise bullets covering sentiment health, #1 praise driver, #1 friction driver, and any gap between volume %% and like-weighted %%"],
  "pinned_faq": "A warm DRAFT Instagram pinned comment addressing the top recurring questions, using only verified facts present in the data",
  "reply_templates": [{"question": "Recurring question", "suggested_copy": "Draft reply copy grounded in the data"}],
  "team_actions": {
    "community": ["1-3 concrete actions"],
    "content": ["1-3 concrete actions"],
    "product": ["1-3 concrete actions"]
  }
}`, string(statsJSON))

	raw, err := client.CompleteJSON(ctx, sys, user)
	if err != nil {
		return ExecutiveSynthesis{}, err
	}
	var syn ExecutiveSynthesis
	if err := json.Unmarshal([]byte(raw), &syn); err != nil {
		return ExecutiveSynthesis{}, err
	}
	return syn, nil
}

// pickEvidenceToVerify selects the concrete comments a reviewer should check draft copy against.
func pickEvidenceToVerify(s SummaryStats, limit int) []QuoteRef {
	out := make([]QuoteRef, 0, limit)
	seen := map[string]bool{}
	add := func(q QuoteRef) {
		if q.ID == "" || seen[q.ID] || len(out) >= limit {
			return
		}
		seen[q.ID] = true
		out = append(out, q)
	}
	for _, q := range s.UnansweredQuestions {
		add(q)
	}
	for _, q := range s.VerifiedVoices {
		add(q)
	}
	for _, q := range s.RiskFlags {
		add(q)
	}
	for _, a := range s.AspectBreakdown {
		for _, q := range a.RepresentativeRef {
			add(q)
		}
	}
	return out
}

// RedactSummaryStats returns a deep copy of SummaryStats with all usernames, handles, and
// quote mentions redacted using handleMap so Pass 3 executive synthesis never leaks PII.
func RedactSummaryStats(stats SummaryStats, handleMap map[string]string) SummaryStats {
	if handleMap == nil {
		handleMap = map[string]string{}
	}
	aliasUser := func(u string) string {
		key := normalizeHandle(u)
		if key == "" {
			return "user_unknown"
		}
		if alias, ok := handleMap[key]; ok {
			return alias
		}
		return "user_redacted"
	}
	redactQuotes := func(in []QuoteRef) []QuoteRef {
		if len(in) == 0 {
			return nil
		}
		out := make([]QuoteRef, len(in))
		for i, q := range in {
			q.Username = aliasUser(q.Username)
			q.Text = exporter.RedactTextForLLM(q.Text, handleMap)
			q.Driver = exporter.RedactTextForLLM(q.Driver, handleMap)
			out[i] = q
		}
		return out
	}

	out := stats
	if stats.SourceMetadata != nil {
		cleanMeta := make(map[string]any, len(stats.SourceMetadata))
		for k, v := range stats.SourceMetadata {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "key") || strings.Contains(lk, "token") || strings.Contains(lk, "secret") || strings.Contains(lk, "session") {
				continue
			}
			cleanMeta[k] = v
		}
		out.SourceMetadata = cleanMeta
	}
	if len(stats.AspectBreakdown) > 0 {
		out.AspectBreakdown = make([]AspectStat, len(stats.AspectBreakdown))
		for i, a := range stats.AspectBreakdown {
			a.RepresentativeRef = redactQuotes(a.RepresentativeRef)
			out.AspectBreakdown[i] = a
		}
	}
	out.UnansweredQuestions = redactQuotes(stats.UnansweredQuestions)
	out.VerifiedVoices = redactQuotes(stats.VerifiedVoices)
	out.RiskFlags = redactQuotes(stats.RiskFlags)
	return out
}
