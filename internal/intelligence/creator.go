package intelligence

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// DebateSignal classifies whether a post sparked wholesome agreement, balanced discussion, or debate.
type DebateSignal struct {
	Shortcode            string  `json:"shortcode"`
	TotalComments        int     `json:"total_comments"`
	SubstantiveCount     int     `json:"substantive_count"`
	DebateCommentCount   int     `json:"debate_comment_count"`
	PraiseCommentCount   int     `json:"praise_comment_count"`
	UnweightedPosPct     float64 `json:"unweighted_pos_pct"`
	LikeWeightedPosPct   float64 `json:"like_weighted_pos_pct"`
	DivergencePct        float64 `json:"divergence_pct"`
	Classification       string  `json:"classification"` // "Wholesome / High Agreement", "Balanced Discussion", "Debate / Polarizing"
	Summary              string  `json:"summary"`
}

// FormatBenchmarkRow compares content formats (reel, carousel, post, short, video) by engagement quality.
type FormatBenchmarkRow struct {
	Format             string  `json:"format"`
	PostCount          int     `json:"post_count"`
	TotalComments      int     `json:"total_comments"`
	AvgCommentsPerPost float64 `json:"avg_comments_per_post"`
	SubstantiveRatePct float64 `json:"substantive_rate_pct"`
	QuestionRatePct    float64 `json:"question_rate_pct"`
	AvgCommentLikes    float64 `json:"avg_comment_likes"`
}

// CreatorIntelligenceReport provides creator-specific content resonance lenses.
type CreatorIntelligenceReport struct {
	TotalComments       int                  `json:"total_comments"`
	SubstantiveComments int                  `json:"substantive_comments"`
	ViewerRequests      []InsightItem        `json:"viewer_requests"`
	ConfusionSignals    []InsightItem        `json:"confusion_signals"`
	DebateRadar         []DebateSignal       `json:"debate_radar"`
	FormatBenchmarks    []FormatBenchmarkRow `json:"format_benchmarks"`
	CoverageNote        string               `json:"coverage_note"`
}

var (
	reqPart2Re    = regexp.MustCompile(`(?i)\b(part\s*2|part\s*two|part\s*3|lanjut|lanjutan|follow\s*up|next\s+episode|next\s+part|episode\s*2|sequel)\b`)
	reqTutorialRe = regexp.MustCompile(`(?i)\b(tutorial|how\s+to|cara\s+bikin|cara\s+edit|step\s+by\s+step|walkthrough|guide|breakdown|ajarin|bikinin\s+tutorial)\b`)
	reqGearRe     = regexp.MustCompile(`(?i)\b(camera|lens|mic|microphone|lighting|gear|setup|preset|lut|app\s+apa|edit\s+pake\s+apa|software|editing\s+app|spill\s+gear|link\s+gear)\b`)
	reqTopicRe    = regexp.MustCompile(`(?i)\b(can\s+you\s+make|please\s+make|make\s+a\s+video|do\s+a\s+video|bikinin|bikin\s+video|buat\s+video|bahas\s+dong|review\s+dong|coba\s+bahas|request)\b`)

	confPacingRe = regexp.MustCompile(`(?i)\b(too\s+fast|kecepetan|terlalu\s+cepat|slow\s+down|hard\s+to\s+follow|audio|suara|suaranya|blurry|buram|kecil\s+banget|subtitle|caption|gak\s+kedengeran)\b`)
	confLostRe   = regexp.MustCompile(`(?i)\b(confused|bingung|gak\s+paham|kurang\s+paham|ga\s+ngerti|gak\s+ngerti|don'?t\s+understand|didn'?t\s+get|what\s+do\s+you\s+mean|maksudnya|wait\s+what|huh\?)\b`)
	confHowWhyRe = regexp.MustCompile(`(?i)\b(kenapa\s+bisa|kok\s+bisa|why\s+did|how\s+does|how\s+did\s+you|gimana\s+caranya|beda\s+nya|bedanya\s+apa)\b`)

	debateRe = regexp.MustCompile(`(?i)\b(disagree|gak\s+setuju|ga\s+setuju|kurang\s+setuju|actually|wrong|salah|overrated|cap\b|clickbait|debat|hot\s+take|unpopular\s+opinion|nah\b|nope|contradict|bias)\b`)
)

// AnalyzeCreatorIntelligence builds creator-focused content lenses from workspace comments and posts.
func AnalyzeCreatorIntelligence(comments []models.Comment, posts []store.Post) CreatorIntelligenceReport {
	rep := CreatorIntelligenceReport{
		TotalComments: len(comments),
	}

	type bucket struct {
		key      string
		label    string
		summary  string
		evidence []EvidenceComment
	}
	reqBuckets := []*bucket{
		{key: "part2", label: "Part 2 & Follow-Up Demand", summary: "Viewers explicitly asking for a continuation, Part 2, or next episode."},
		{key: "tutorial", label: "Tutorial & How-To Requests", summary: "Viewers asking for step-by-step guides, editing breakdowns, or walkthroughs."},
		{key: "gear", label: "Gear, Tools & Setup Curiosity", summary: "Viewers asking about camera, mic, lighting, presets, apps, or equipment used."},
		{key: "topic", label: "New Topic & Review Suggestions", summary: "Viewers pitching specific subjects or reviews for upcoming posts."},
	}
	confBuckets := []*bucket{
		{key: "pacing_av", label: "Pacing, Audio & Visual Clarity", summary: "Comments mentioning fast pacing, audio levels, blurry visuals, or missing subtitles."},
		{key: "lost", label: "Concept Confusion & Misunderstanding", summary: "Viewers stating they got confused or didn't understand part of the explanation."},
		{key: "clarify", label: "Clarification Questions (Why / How)", summary: "Substantive 'why/how' questions indicating topics worth clarifying in pinned comments or follow-ups."},
	}

	type postDebateAgg struct {
		sc           string
		total        int
		subst        int
		debate       int
		praise       int
		posUnw       int
		negUnw       int
		posWeighted  int
		negWeighted  int
		likesSum     int
		qCount       int
	}
	byPost := map[string]*postDebateAgg{}
	getPost := func(sc string) *postDebateAgg {
		sc = strings.TrimSpace(sc)
		if sc == "" {
			sc = "general"
		}
		if a, ok := byPost[sc]; ok {
			return a
		}
		a := &postDebateAgg{sc: sc}
		byPost[sc] = a
		return a
	}

	addEv := func(b *bucket, c models.Comment) {
		b.evidence = append(b.evidence, EvidenceComment{
			CommentID:     c.ID,
			Username:      c.Username,
			Text:          strings.TrimSpace(c.Text),
			LikeCount:     c.LikeCount,
			PostShortcode: c.PostShortcode,
		})
	}

	for _, c := range comments {
		pa := getPost(c.PostShortcode)
		pa.total++
		pa.likesSum += c.LikeCount
		if isNoise, _ := analytics.ClassifyNoise(c.Text); isNoise {
			continue
		}
		rep.SubstantiveComments++
		pa.subst++

		weight := 1 + c.LikeCount
		if analytics.IsQuestion(c.Text) {
			pa.qCount++
		}
		if analytics.IsSupportivePraise(c.Text) {
			pa.praise++
			pa.posUnw++
			pa.posWeighted += weight
		}
		isDebate := debateRe.MatchString(c.Text)
		if isDebate {
			pa.debate++
		}
		if isDebate || analytics.IsRisk(c.Text) {
			pa.negUnw++
			pa.negWeighted += weight
		}

		// Viewer requests
		if reqPart2Re.MatchString(c.Text) {
			addEv(reqBuckets[0], c)
		}
		if reqTutorialRe.MatchString(c.Text) {
			addEv(reqBuckets[1], c)
		}
		if reqGearRe.MatchString(c.Text) {
			addEv(reqBuckets[2], c)
		}
		if reqTopicRe.MatchString(c.Text) {
			addEv(reqBuckets[3], c)
		}

		// Confusion signals
		if confPacingRe.MatchString(c.Text) {
			addEv(confBuckets[0], c)
		}
		if confLostRe.MatchString(c.Text) {
			addEv(confBuckets[1], c)
		}
		if confHowWhyRe.MatchString(c.Text) {
			addEv(confBuckets[2], c)
		}
	}

	toInsights := func(buckets []*bucket) []InsightItem {
		var out []InsightItem
		denom := rep.SubstantiveComments
		if denom == 0 {
			denom = 1
		}
		for _, b := range buckets {
			if len(b.evidence) == 0 {
				continue
			}
			sort.Slice(b.evidence, func(i, j int) bool {
				return b.evidence[i].LikeCount > b.evidence[j].LikeCount
			})
			ev := b.evidence
			if len(ev) > 5 {
				ev = ev[:5]
			}
			cnt := len(b.evidence)
			conf := "Low"
			confScore := 0.45
			if cnt >= 10 {
				conf = "High"
				confScore = 0.85
			} else if cnt >= 3 {
				conf = "Medium"
				confScore = 0.68
			}
			out = append(out, InsightItem{
				Key:                b.key,
				Label:              b.label,
				Summary:            b.summary,
				Count:              cnt,
				SharePct:           math.Round(float64(cnt)*1000/float64(denom)) / 10,
				SampleSize:         rep.SubstantiveComments,
				Confidence:         conf,
				ConfidenceScore:    confScore,
				SupportingComments: ev,
			})
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].Count > out[j].Count
		})
		return out
	}

	rep.ViewerRequests = toInsights(reqBuckets)
	rep.ConfusionSignals = toInsights(confBuckets)

	// Debate vs. Agreement Radar per post
	for _, pa := range byPost {
		unwTotal := pa.posUnw + pa.negUnw
		wTotal := pa.posWeighted + pa.negWeighted
		unwPos := 0.0
		wPos := 0.0
		if unwTotal > 0 {
			unwPos = math.Round(float64(pa.posUnw)*1000/float64(unwTotal)) / 10
		}
		if wTotal > 0 {
			wPos = math.Round(float64(pa.posWeighted)*1000/float64(wTotal)) / 10
		}
		div := math.Round(math.Abs(wPos-unwPos)*10) / 10

		debateShare := 0.0
		if pa.subst > 0 {
			debateShare = float64(pa.debate) * 100 / float64(pa.subst)
		}
		class := "Balanced Discussion"
		summary := fmt.Sprintf("%d substantive comments (%d praise, %d debate signals).", pa.subst, pa.praise, pa.debate)
		if debateShare >= 15 || (unwTotal >= 3 && unwPos < 45) {
			class = "Debate / Polarizing"
			summary = fmt.Sprintf("High disagreement/debate density (%.0f%% debate signals; %.1f%% like-weighted agreement).", debateShare, wPos)
		} else if pa.praise >= 2 && debateShare < 5 && (unwTotal == 0 || unwPos >= 70) {
			class = "Wholesome / High Agreement"
			summary = fmt.Sprintf("Strong audience alignment (%.1f%% like-weighted agreement, %d praise comments).", wPos, pa.praise)
		}

		rep.DebateRadar = append(rep.DebateRadar, DebateSignal{
			Shortcode:          pa.sc,
			TotalComments:      pa.total,
			SubstantiveCount:   pa.subst,
			DebateCommentCount: pa.debate,
			PraiseCommentCount: pa.praise,
			UnweightedPosPct:   unwPos,
			LikeWeightedPosPct: wPos,
			DivergencePct:      div,
			Classification:     class,
			Summary:            summary,
		})
	}
	sort.Slice(rep.DebateRadar, func(i, j int) bool {
		if rep.DebateRadar[i].SubstantiveCount != rep.DebateRadar[j].SubstantiveCount {
			return rep.DebateRadar[i].SubstantiveCount > rep.DebateRadar[j].SubstantiveCount
		}
		return rep.DebateRadar[i].TotalComments > rep.DebateRadar[j].TotalComments
	})

	// Format benchmarks
	postFormat := map[string]string{}
	for _, p := range posts {
		if p.Shortcode != "" {
			f := strings.ToLower(strings.TrimSpace(p.Format))
			if f == "" || f == "unknown" {
				f = "post"
			}
			postFormat[p.Shortcode] = f
		}
	}
	type fmtAgg struct {
		posts   int
		total   int
		subst   int
		q       int
		likes   int
	}
	byFmt := map[string]*fmtAgg{}
	for sc, pa := range byPost {
		f := postFormat[sc]
		if f == "" {
			f = "post"
		}
		fa, ok := byFmt[f]
		if !ok {
			fa = &fmtAgg{}
			byFmt[f] = fa
		}
		fa.posts++
		fa.total += pa.total
		fa.subst += pa.subst
		fa.q += pa.qCount
		fa.likes += pa.likesSum
	}
	for f, fa := range byFmt {
		row := FormatBenchmarkRow{
			Format:        f,
			PostCount:     fa.posts,
			TotalComments: fa.total,
		}
		if fa.posts > 0 {
			row.AvgCommentsPerPost = math.Round(float64(fa.total)*10/float64(fa.posts)) / 10
		}
		if fa.total > 0 {
			row.SubstantiveRatePct = math.Round(float64(fa.subst)*1000/float64(fa.total)) / 10
			row.AvgCommentLikes = math.Round(float64(fa.likes)*10/float64(fa.total)) / 10
		}
		if fa.subst > 0 {
			row.QuestionRatePct = math.Round(float64(fa.q)*1000/float64(fa.subst)) / 10
		}
		rep.FormatBenchmarks = append(rep.FormatBenchmarks, row)
	}
	sort.Slice(rep.FormatBenchmarks, func(i, j int) bool {
		return rep.FormatBenchmarks[i].AvgCommentsPerPost > rep.FormatBenchmarks[j].AvgCommentsPerPost
	})

	rep.CoverageNote = fmt.Sprintf("Creator Intelligence analyzed %d substantive comments (of %d total) across %d post(s).",
		rep.SubstantiveComments, rep.TotalComments, len(byPost))
	return rep
}
