package content

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// ContentGap represents a recurring audience topic not yet adequately covered by posts, drafts, or FAQs.
type ContentGap struct {
	Topic               string   `json:"topic"`
	Taxonomy            string   `json:"taxonomy"`
	AudienceMentions    int      `json:"audience_mentions"`
	ExistingCoverageCnt int      `json:"existing_coverage_count"`
	GapScore            int      `json:"gap_score"`  // 0-100
	GapStatus           string   `json:"gap_status"` // "unaddressed", "under_covered", "covered"
	RecommendedFormat   string   `json:"recommended_format"`
	SampleQuotes        []string `json:"sample_quotes,omitempty"`
	SourceCommentIDs    []string `json:"source_comment_ids,omitempty"`
	Rationale           string   `json:"rationale"`
}

// RepurposeBundle holds all 4 repurposed formats created from a single audience insight.
type RepurposeBundle struct {
	TopicTitle string                  `json:"topic_title"`
	Artifacts  []store.ContentArtifact `json:"artifacts"`
}

// CreativeLabRow evaluates a hook style, CTA type, storytelling style, or creative angle against audience reactions.
type CreativeLabRow struct {
	Dimension          string  `json:"dimension"` // "hook_style", "cta_type", "storytelling_style", "creative_angle"
	Label              string  `json:"label"`
	PostCount          int     `json:"post_count"`
	TotalComments      int     `json:"total_comments"`
	SubstantiveRatePct float64 `json:"substantive_rate_pct"`
	BuyingIntentPct    float64 `json:"buying_intent_pct"`
	PraiseRatePct      float64 `json:"praise_rate_pct"`
	QuestionRatePct    float64 `json:"question_rate_pct"`
	AvgCommentLikes    float64 `json:"avg_comment_likes"`
	PerformanceScore   float64 `json:"performance_score"`
	Confidence         string  `json:"confidence"`
	Recommendation     string  `json:"recommendation"`
}

// FatigueSignal flags repeated creative themes showing declining audience response over time.
type FatigueSignal struct {
	Theme             string   `json:"theme"`
	PostCount         int      `json:"post_count"`
	EarlyAvgComments  float64  `json:"early_avg_comments"`
	RecentAvgComments float64  `json:"recent_avg_comments"`
	EarlyIntentPct    float64  `json:"early_intent_pct"`
	RecentIntentPct   float64  `json:"recent_intent_pct"`
	VolumeDeltaPct    float64  `json:"volume_delta_pct"`
	Status            string   `json:"status"` // "fatigued", "watch", "healthy"
	Shortcodes        []string `json:"shortcodes"`
	Recommendation    string   `json:"recommendation"`
}

// CreativeLabReport unites Creative Performance Lab comparisons and Creative Fatigue Detection.
type CreativeLabReport struct {
	ScoringMode            string           `json:"scoring_mode,omitempty"` // "brand" or "creator"
	HookComparison         []CreativeLabRow `json:"hook_comparison"`
	CTAComparison          []CreativeLabRow `json:"cta_comparison"`
	StorytellingComparison []CreativeLabRow `json:"storytelling_comparison"`
	AngleComparison        []CreativeLabRow `json:"angle_comparison"`
	FatigueSignals         []FatigueSignal  `json:"fatigue_signals"`
	AnalyzedPosts          int              `json:"analyzed_posts"`
	AnalyzedComments       int              `json:"analyzed_comments"`
	CoverageNote           string           `json:"coverage_note"`
}

var (
	hookQuestionRe = regexp.MustCompile(`(?i)(\?|^(kenapa|pernah\s+gak|tau\s+gak|siapa\s+yang|why|have\s+you|did\s+you|how\s+to|cara)\b)`)
	hookNumberRe   = regexp.MustCompile(`(?i)(^\s*\d+\s+|top\s+\d+|\b\d+\s+(tips|alasan|cara|reasons|steps|hal)\b)`)
	hookPromoRe    = regexp.MustCompile(`(?i)\b(diskon|promo|sale|gratis\s+ongkir|flash\s+sale|giveaway|voucher|bundling|off|free)\b`)
	hookStoryRe    = regexp.MustCompile(`(?i)\b(pov|storytime|cerita|jujur|honest\s+review|hari\s+ke|day\s+\d+|pengalaman|sebelum\s+dan\s+sesudah|before\s+after)\b`)
	hookBoldRe     = regexp.MustCompile(`(?i)\b(stop|jangan|rahasia|secret|terbukti|akhirnya|finally|wajib\s+tau|game\s+changer|no\s+more|bebas)\b`)

	ctaCommentRe = regexp.MustCompile(`(?i)\b(komen|comment|tulis\s+di\s+bawah|drop\s+a|spill\s+di\s+komen|menurut\s+kalian)\b`)
	ctaLinkRe    = regexp.MustCompile(`(?i)\b(link\s+di\s+bio|link\s+in\s+bio|keranjang\s+kuning|checkout|shopee|tokopedia|klik\s+link|order\s+now|beli\s+sekarang)\b`)
	ctaSaveRe    = regexp.MustCompile(`(?i)\b(save|simpan|share|bagikan|tag\s+teman|tag\s+a\s+friend|bookmark)\b`)
	ctaDMRe      = regexp.MustCompile(`(?i)\b(dm\s+kami|dm\s+us|chat\s+admin|whatsapp|kirim\s+dm)\b`)

	storyProblemRe  = regexp.MustCompile(`(?i)\b(masalah|problem|solusi|solution|capek|tired\s+of|susah|struggle|atasi|mengatasi)\b`)
	storyTutorialRe = regexp.MustCompile(`(?i)\b(cara|step|langkah|tutorial|how\s+to|tips|rutinitas|routine|hack)\b`)
	storyProofRe    = regexp.MustCompile(`(?i)\b(testimoni|review|hasil|before|after|real\s+result|kata\s+mereka|customer)\b`)
)

// AnalyzeContentGaps compares audience-requested topics against existing captions, saved drafts, and FAQs.
func AnalyzeContentGaps(
	comments []models.Comment,
	posts []store.Post,
	drafts []store.ContentArtifact,
	library []store.LibraryItem,
) []ContentGap {
	opps := ExtractOpportunities(comments, nil, true)
	var corpus []string
	for _, p := range posts {
		if strings.TrimSpace(p.Caption) != "" {
			corpus = append(corpus, strings.ToLower(p.Caption))
		}
	}
	for _, d := range drafts {
		corpus = append(corpus, strings.ToLower(d.Title+" "+d.Body))
	}
	for _, l := range library {
		corpus = append(corpus, strings.ToLower(l.Title+" "+l.QuestionOrQuote+" "+l.SuggestedCopy))
	}

	var gaps []ContentGap
	for _, o := range opps {
		tokens := extractGapKeywords(o.Title)
		coverage := 0
		for _, doc := range corpus {
			hits := 0
			for _, tk := range tokens {
				if strings.Contains(doc, tk) {
					hits++
				}
			}
			if len(tokens) > 0 && hits >= maxInt(1, len(tokens)/2) {
				coverage++
			}
		}

		status := "covered"
		score := 25
		if coverage == 0 {
			status = "unaddressed"
			score = minInt(100, 65+o.Count*4)
		} else if coverage == 1 && o.Count >= 3 {
			status = "under_covered"
			score = minInt(90, 45+o.Count*3)
		}

		recFormat := o.SuggestedFormat
		if recFormat == "" {
			recFormat = "reel_script"
		}
		rationale := fmt.Sprintf("%d audience comments raise %q, while only %d existing post/draft/FAQ item(s) address it.", o.Count, o.Title, coverage)
		gaps = append(gaps, ContentGap{
			Topic:               o.Title,
			Taxonomy:            o.Taxonomy,
			AudienceMentions:    o.Count,
			ExistingCoverageCnt: coverage,
			GapScore:            score,
			GapStatus:           status,
			RecommendedFormat:   recFormat,
			SampleQuotes:        o.SampleQuotes,
			SourceCommentIDs:    o.SourceCommentIDs,
			Rationale:           rationale,
		})
	}

	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].GapScore != gaps[j].GapScore {
			return gaps[i].GapScore > gaps[j].GapScore
		}
		return gaps[i].AudienceMentions > gaps[j].AudienceMentions
	})
	return gaps
}

func extractGapKeywords(title string) []string {
	stop := map[string]bool{"audience": true, "questions": true, "buying": true, "intent": true, "about": true, "recurring": true, "topic": true, "with": true}
	var out []string
	for _, raw := range strings.Fields(strings.ToLower(title)) {
		clean := strings.Trim(raw, ".,?!:\"'()[]")
		if len(clean) >= 4 && !stop[clean] {
			out = append(out, clean)
		}
	}
	return out
}

// RepurposeInsight turns one audience insight into 4 coordinated content artifacts:
// Reel script, Carousel outline, Story sequence, and Feed caption.
func RepurposeInsight(ctx context.Context, client insights.ProviderClient, base DraftRequest) (RepurposeBundle, error) {
	formats := []struct {
		artType string
		suffix  string
		guide   string
	}{
		{"reel_script", "Reel Script", "Include 3-second visual hook, on-screen text overlays, spoken dialogue, and clear CTA."},
		{"carousel", "Carousel Outline", "Structure as 6 swipeable slides: Hook Cover -> Problem -> 3 Proof/Answer Slides -> CTA Slide."},
		{"story_sequence", "Story Sequence", "Structure as 4 interactive IG Stories with Poll, Question Sticker, Proof Screenshot, and Link Sticker CTA."},
		{"caption", "Feed Caption", "Write a scannable caption with hook line, audience proof points, and comment-driving CTA."},
	}

	bundle := RepurposeBundle{
		TopicTitle: base.TopicTitle,
	}
	for _, f := range formats {
		req := base
		req.ExistingID = ""
		req.ArtifactType = f.artType
		req.TopicTitle = strings.TrimSpace(base.TopicTitle) + " — " + f.suffix
		if req.ExtraInstruction != "" {
			req.ExtraInstruction += "\n" + f.guide
		} else {
			req.ExtraInstruction = f.guide
		}
		art, err := GenerateDraft(ctx, client, req)
		if err != nil {
			return bundle, err
		}
		bundle.Artifacts = append(bundle.Artifacts, art)
	}
	return bundle, nil
}

type creativePostProfile struct {
	shortcode   string
	publishedAt string
	hookStyle   string
	ctaType     string
	storyStyle  string
	angle       string
	comments    []models.Comment
	substantive int
	intent      int
	praise      int
	questions   int
	totalLikes  int
}

// EvaluateCreativePerformance analyzes hooks, CTAs, storytelling styles, creative angles, and creative fatigue (brand mode default).
func EvaluateCreativePerformance(
	posts []store.Post,
	campaignPosts []store.CampaignPost,
	comments []models.Comment,
) CreativeLabReport {
	return EvaluateCreativePerformanceWithMode(posts, campaignPosts, comments, store.ProfileModeBrand)
}

// EvaluateCreativePerformanceWithMode analyzes hooks, CTAs, storytelling styles, creative angles, and fatigue
// using either "brand" (buying-intent weighted) or "creator" (discussion/praise/question resonance weighted) scoring.
func EvaluateCreativePerformanceWithMode(
	posts []store.Post,
	campaignPosts []store.CampaignPost,
	comments []models.Comment,
	profileMode string,
) CreativeLabReport {
	mode := store.NormalizeProfileMode(profileMode)
	rep := CreativeLabReport{
		ScoringMode:      mode,
		AnalyzedComments: len(comments),
	}

	postBySC := map[string]store.Post{}
	for _, p := range posts {
		if p.Shortcode != "" {
			postBySC[p.Shortcode] = p
		}
	}
	cpBySC := map[string]store.CampaignPost{}
	for _, cp := range campaignPosts {
		if cp.Shortcode != "" {
			cpBySC[cp.Shortcode] = cp
		}
	}

	commentsBySC := map[string][]models.Comment{}
	for _, c := range comments {
		sc := c.PostShortcode
		if sc == "" {
			sc = "unassigned"
		}
		commentsBySC[sc] = append(commentsBySC[sc], c)
	}

	var profiles []creativePostProfile
	for sc, list := range commentsBySC {
		p := postBySC[sc]
		cp := cpBySC[sc]
		caption := strings.TrimSpace(p.Caption)

		prof := creativePostProfile{
			shortcode:   sc,
			publishedAt: p.PublishedAt,
			hookStyle:   classifyHookStyle(caption),
			ctaType:     classifyCTAType(caption),
			storyStyle:  classifyStoryStyle(caption),
			angle:       firstNonEmpty(cp.CreativeAngle, firstNonEmpty(cp.TopicTag, p.Format)),
			comments:    list,
		}
		if prof.angle == "" {
			prof.angle = "General"
		}
		if prof.publishedAt == "" && len(list) > 0 {
			prof.publishedAt = list[0].CreatedAt
		}

		for _, c := range list {
			prof.totalLikes += c.LikeCount
			if isNoise, _ := analytics.ClassifyNoise(c.Text); !isNoise {
				prof.substantive++
				if analytics.IsPurchaseIntent(c.Text) {
					prof.intent++
				}
				if analytics.IsSupportivePraise(c.Text) {
					prof.praise++
				}
				if analytics.IsQuestion(c.Text) {
					prof.questions++
				}
			}
		}
		profiles = append(profiles, prof)
	}

	rep.AnalyzedPosts = len(profiles)

	aggregate := func(dim string, keyFn func(creativePostProfile) string) []CreativeLabRow {
		type agg struct {
			posts, total, subst, intent, praise, q, likes int
		}
		m := map[string]*agg{}
		for _, pr := range profiles {
			k := keyFn(pr)
			a, ok := m[k]
			if !ok {
				a = &agg{}
				m[k] = a
			}
			a.posts++
			a.total += len(pr.comments)
			a.subst += pr.substantive
			a.intent += pr.intent
			a.praise += pr.praise
			a.q += pr.questions
			a.likes += pr.totalLikes
		}
		var rows []CreativeLabRow
		for label, a := range m {
			substPct := pct1(a.subst, a.total)
			intentPct := pct1(a.intent, maxInt(a.subst, 1))
			praisePct := pct1(a.praise, maxInt(a.subst, 1))
			qPct := pct1(a.q, maxInt(a.subst, 1))
			avgLikes := 0.0
			if a.total > 0 {
				avgLikes = math.Round((float64(a.likes)/float64(a.total))*10) / 10
			}
			var score float64
			if mode == store.ProfileModeCreator {
				// Creator resonance formula: substantive discussion, audience praise, curiosity/questions, and like-weighted resonance
				score = math.Round((substPct*0.35+praisePct*0.30+qPct*0.20+math.Min(avgLikes*2.5, 25)*0.15)*10) / 10
			} else {
				score = math.Round((intentPct*0.45+substPct*0.25+praisePct*0.2+math.Min(avgLikes*2, 20)*0.1)*10) / 10
			}
			conf := "Low"
			if a.posts >= 3 && a.total >= 30 {
				conf = "High"
			} else if a.posts >= 2 || a.total >= 10 {
				conf = "Medium"
			}
			rec := "Solid baseline performer — keep testing variations."
			if score >= 45 {
				rec = "Top performer — scale this format in next week's editorial calendar."
			} else if score < 20 {
				rec = "Underperforming — tighten the first 3 seconds or swap CTA."
			}
			rows = append(rows, CreativeLabRow{
				Dimension:          dim,
				Label:              label,
				PostCount:          a.posts,
				TotalComments:      a.total,
				SubstantiveRatePct: substPct,
				BuyingIntentPct:    intentPct,
				PraiseRatePct:      praisePct,
				QuestionRatePct:    qPct,
				AvgCommentLikes:    avgLikes,
				PerformanceScore:   score,
				Confidence:         conf,
				Recommendation:     rec,
			})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].PerformanceScore != rows[j].PerformanceScore {
				return rows[i].PerformanceScore > rows[j].PerformanceScore
			}
			return rows[i].TotalComments > rows[j].TotalComments
		})
		return rows
	}

	rep.HookComparison = aggregate("hook_style", func(p creativePostProfile) string { return p.hookStyle })
	rep.CTAComparison = aggregate("cta_type", func(p creativePostProfile) string { return p.ctaType })
	rep.StorytellingComparison = aggregate("storytelling_style", func(p creativePostProfile) string { return p.storyStyle })
	rep.AngleComparison = aggregate("creative_angle", func(p creativePostProfile) string { return p.angle })

	// Creative Fatigue Detection: group chronologically by creative angle
	byAngle := map[string][]creativePostProfile{}
	for _, pr := range profiles {
		byAngle[pr.angle] = append(byAngle[pr.angle], pr)
	}
	for angle, list := range byAngle {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].publishedAt != list[j].publishedAt {
				return list[i].publishedAt < list[j].publishedAt
			}
			return list[i].shortcode < list[j].shortcode
		})
		mid := len(list) / 2
		early := list[:mid]
		recent := list[mid:]

		earlyAvg, earlyIntent := avgProfileStats(early)
		recentAvg, recentIntent := avgProfileStats(recent)
		volDelta := 0.0
		if earlyAvg > 0 {
			volDelta = math.Round(((recentAvg-earlyAvg)/earlyAvg)*1000) / 10
		}

		status := "healthy"
		rec := "Engagement remains healthy — continue iterating on winning hooks."
		intentFatigued := mode != store.ProfileModeCreator && earlyIntent > 0 && recentIntent < earlyIntent*0.7
		if volDelta <= -25 || intentFatigued {
			status = "fatigued"
			if mode == store.ProfileModeCreator {
				rec = fmt.Sprintf("Audience comment volume declined (%.1f%%). Refresh the series format, hook style, or topic angle.", volDelta)
			} else {
				rec = fmt.Sprintf("Audience response declined (%.1f%% comment volume change). Rotate to a fresh hook style or UGC testimonial angle.", volDelta)
			}
		} else if volDelta <= -10 {
			status = "watch"
			rec = "Early signs of creative fatigue — test a new visual opener or CTA."
		}

		var scs []string
		for _, p := range list {
			scs = append(scs, p.shortcode)
		}
		rep.FatigueSignals = append(rep.FatigueSignals, FatigueSignal{
			Theme:             angle,
			PostCount:         len(list),
			EarlyAvgComments:  earlyAvg,
			RecentAvgComments: recentAvg,
			EarlyIntentPct:    earlyIntent,
			RecentIntentPct:   recentIntent,
			VolumeDeltaPct:    volDelta,
			Status:            status,
			Shortcodes:        scs,
			Recommendation:    rec,
		})
	}
	sort.Slice(rep.FatigueSignals, func(i, j int) bool {
		return rep.FatigueSignals[i].VolumeDeltaPct < rep.FatigueSignals[j].VolumeDeltaPct
	})

	rep.CoverageNote = fmt.Sprintf("Evaluated %d post(s) and %d comment(s) across hook style, CTA, storytelling style, and creative angle.", rep.AnalyzedPosts, rep.AnalyzedComments)
	return rep
}

func avgProfileStats(list []creativePostProfile) (avgComments, intentPct float64) {
	if len(list) == 0 {
		return 0, 0
	}
	totalC, totalSubst, totalIntent := 0, 0, 0
	for _, p := range list {
		totalC += len(p.comments)
		totalSubst += p.substantive
		totalIntent += p.intent
	}
	avgComments = math.Round((float64(totalC)/float64(len(list)))*10) / 10
	intentPct = pct1(totalIntent, maxInt(totalSubst, 1))
	return avgComments, intentPct
}

func classifyHookStyle(caption string) string {
	if caption == "" {
		return "Untagged / No Caption"
	}
	firstLine := strings.Split(caption, "\n")[0]
	switch {
	case hookQuestionRe.MatchString(firstLine):
		return "Question Hook"
	case hookNumberRe.MatchString(firstLine):
		return "Number / Listicle Hook"
	case hookPromoRe.MatchString(firstLine):
		return "Promo / Offer Hook"
	case hookStoryRe.MatchString(firstLine):
		return "Story / POV Hook"
	case hookBoldRe.MatchString(firstLine):
		return "Bold Claim / Stop Hook"
	default:
		return "Direct Statement Hook"
	}
}

func classifyCTAType(caption string) string {
	if caption == "" {
		return "No Caption CTA"
	}
	switch {
	case ctaLinkRe.MatchString(caption):
		return "Link / Marketplace CTA"
	case ctaCommentRe.MatchString(caption):
		return "Comment Prompt CTA"
	case ctaDMRe.MatchString(caption):
		return "DM / WhatsApp CTA"
	case ctaSaveRe.MatchString(caption):
		return "Save / Share / Tag CTA"
	default:
		return "Soft / Implicit CTA"
	}
}

func classifyStoryStyle(caption string) string {
	if caption == "" {
		return "Visual / Uncaptioned"
	}
	switch {
	case storyProblemRe.MatchString(caption):
		return "Problem → Solution"
	case storyTutorialRe.MatchString(caption):
		return "Tutorial / How-To"
	case storyProofRe.MatchString(caption):
		return "Social Proof / Testimonial"
	case hookStoryRe.MatchString(caption):
		return "POV / Behind-the-Scenes"
	default:
		return "Product Showcase"
	}
}

// SuggestEditorialCalendar turns top content gaps & opportunities into a structured 7-day editorial schedule.
func SuggestEditorialCalendar(workspaceID string, gaps []ContentGap, startDate time.Time) []store.EditorialCalendarItem {
	if startDate.IsZero() {
		startDate = time.Now().UTC().AddDate(0, 0, 1)
	}
	pillars := map[string]string{
		"question": "FAQ & Education",
		"intent":   "Conversion & Offer",
		"risk":     "Trust & Transparency",
		"praise":   "Social Proof & UGC",
	}
	var items []store.EditorialCalendarItem
	for i, g := range gaps {
		if i >= 7 {
			break
		}
		day := startDate.AddDate(0, 0, i*2)
		fmtType := "reel"
		if strings.Contains(g.RecommendedFormat, "carousel") {
			fmtType = "carousel"
		} else if strings.Contains(g.RecommendedFormat, "story") {
			fmtType = "story"
		}
		pillar := pillars[g.Taxonomy]
		if pillar == "" {
			pillar = "Audience Insights"
		}
		items = append(items, store.EditorialCalendarItem{
			WorkspaceID:      workspaceID,
			Title:            g.Topic,
			Format:           fmtType,
			Pillar:           pillar,
			ScheduledDate:    day.Format("2006-01-02"),
			DeadlineAt:       day.AddDate(0, 0, -1).Format("2006-01-02"),
			ApprovalStage:    "idea",
			Notes:            g.Rationale,
			SourceCommentIDs: g.SourceCommentIDs,
			Position:         i,
		})
	}
	return items
}

// DiscoverUGCCandidates extracts authentic, high-praise audience comments ready for UGC permission outreach.
func DiscoverUGCCandidates(workspaceID string, comments []models.Comment, limit int) []store.UGCAsset {
	if limit <= 0 {
		limit = 20
	}
	var candidates []models.Comment
	for _, c := range comments {
		if len(strings.TrimSpace(c.Text)) < 18 {
			continue
		}
		if analytics.IsSupportivePraise(c.Text) && !analytics.IsRisk(c.Text) {
			candidates = append(candidates, c)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].LikeCount != candidates[j].LikeCount {
			return candidates[i].LikeCount > candidates[j].LikeCount
		}
		return len(candidates[i].Text) > len(candidates[j].Text)
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	var out []store.UGCAsset
	for _, c := range candidates {
		postURL := c.PostURL
		if postURL == "" && c.PostShortcode != "" {
			postURL = "https://www.instagram.com/p/" + c.PostShortcode + "/"
		}
		out = append(out, store.UGCAsset{
			WorkspaceID:      workspaceID,
			CommentID:        c.ID,
			PostShortcode:    c.PostShortcode,
			PostURL:          postURL,
			CreatorHandle:    "@" + analytics.NormalizeHandle(c.Username),
			QuoteText:        strings.TrimSpace(c.Text),
			AssetType:        "testimonial",
			PermissionStatus: "identified",
			UsageRights:      "unspecified",
			PublishingStatus: "backlog",
			Notes:            fmt.Sprintf("Auto-discovered (%d likes) — request permission before reposting.", c.LikeCount),
		})
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func pct1(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round((float64(part)/float64(total))*1000) / 10
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
