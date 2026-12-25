package intelligence

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/analytics"
	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/scope"
)

// EvidenceComment links any marketing insight back to a real audience comment.
type EvidenceComment struct {
	CommentID     string `json:"comment_id"`
	Username      string `json:"username"`
	Text          string `json:"text"`
	LikeCount     int    `json:"like_count"`
	PostShortcode string `json:"post_shortcode,omitempty"`
}

// InsightItem is the standardized evidence-backed card used across all 7 Marketing Intelligence tools.
type InsightItem struct {
	Key                string            `json:"key"`
	Label              string            `json:"label"`
	Summary            string            `json:"summary"`
	Count              int               `json:"count"`
	SharePct           float64           `json:"share_pct"`
	SampleSize         int               `json:"sample_size"`
	Confidence         string            `json:"confidence"` // "High", "Medium", "Low"
	ConfidenceScore    float64           `json:"confidence_score"`
	SupportingComments []EvidenceComment `json:"supporting_comments,omitempty"`
}

// JourneyStage summarizes a customer journey funnel stage.
type JourneyStage struct {
	Stage              string            `json:"stage"` // "Awareness", "Consideration", "Purchase", "Post-Purchase"
	Count              int               `json:"count"`
	SharePct           float64           `json:"share_pct"`
	Description        string            `json:"description"`
	Confidence         string            `json:"confidence"`
	SupportingComments []EvidenceComment `json:"supporting_comments,omitempty"`
}

// MessageRecallResult measures how often commenters echo target campaign messages.
type MessageRecallResult struct {
	TargetMessages     []string          `json:"target_messages"`
	MatchedComments    int               `json:"matched_comments"`
	SubstantiveTotal   int               `json:"substantive_total"`
	RecallPct          float64           `json:"recall_pct"`
	Confidence         string            `json:"confidence"`
	PerMessage         []InsightItem     `json:"per_message,omitempty"`
	SupportingComments []EvidenceComment `json:"supporting_comments,omitempty"`
}

// PricingPerceptionReport summarizes price sentiment and shift over time.
type PricingPerceptionReport struct {
	PriceMentionCount    int           `json:"price_mention_count"`
	SampleSize           int           `json:"sample_size"`
	ObjectionSharePct    float64       `json:"objection_share_pct"`
	WorthItSharePct      float64       `json:"worth_it_share_pct"`
	RecentObjectionPct   float64       `json:"recent_objection_pct"`
	BaselineObjectionPct float64       `json:"baseline_objection_pct"`
	TrendDirection       string        `json:"trend_direction"` // "worsening", "improving", "stable", "insufficient_data"
	Confidence           string        `json:"confidence"`
	Headline             string        `json:"headline"`
	Segments             []InsightItem `json:"segments"`
}

// MarketingIntelligenceReport unites all 7 marketing intelligence modules with Indonesian insights.
type MarketingIntelligenceReport struct {
	Scope               *scope.Info             `json:"scope,omitempty"`
	TotalComments       int                     `json:"total_comments"`
	SubstantiveComments int                     `json:"substantive_comments"`
	PurchaseBarriers    []InsightItem           `json:"purchase_barriers"`
	UnmetDemand         []InsightItem           `json:"unmet_demand"`
	CompetitorSwitching []InsightItem           `json:"competitor_switching"`
	PricingPerception   PricingPerceptionReport `json:"pricing_perception"`
	BrandAssociations   []InsightItem           `json:"brand_associations"`
	CustomerJourney     []JourneyStage          `json:"customer_journey"`
	MessageRecall       MessageRecallResult     `json:"message_recall"`
	IndonesianSignals   IndonesianSummary       `json:"indonesian_signals"`
	CoverageNote        string                  `json:"coverage_note"`
}

// IndonesianSummary highlights Bahasa Indonesia slang, sarcasm, language mix, and marketplace intent.
type IndonesianSummary struct {
	LanguageBreakdown map[string]int    `json:"language_breakdown"`
	TopSlang          []InsightItem     `json:"top_slang"`
	MarketplaceIntent []InsightItem     `json:"marketplace_intent"`
	SarcasmCount      int               `json:"sarcasm_count"`
	SarcasmExamples   []EvidenceComment `json:"sarcasm_examples,omitempty"`
}

// AudiencePersona represents a data-grounded audience cluster.
type AudiencePersona struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Tagline            string            `json:"tagline"`
	UniqueUsers        int               `json:"unique_users"`
	CommentCount       int               `json:"comment_count"`
	SharePct           float64           `json:"share_pct"`
	Motivations        []string          `json:"motivations"`
	Objections         []string          `json:"objections"`
	PreferredChannels  []string          `json:"preferred_channels,omitempty"`
	RecommendedAngle   string            `json:"recommended_angle"`
	Confidence         string            `json:"confidence"`
	SupportingComments []EvidenceComment `json:"supporting_comments,omitempty"`
}

type patternDef struct {
	key     string
	label   string
	re      *regexp.Regexp
	summary func(count int, share float64) string
}

var (
	barrierDefs = []patternDef{
		{key: "shipping_cost", label: "Shipping Cost / Ongkir", re: regexp.MustCompile(`(?i)\b(ongkir|shipping|delivery\s+fee|biaya\s+kirim|gratis\s+ongkir|mahal\s+ongkir|ongkos\s+kirim)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) of interested comments mention shipping/ongkir costs.", s, c)
		}},
		{key: "price_objection", label: "Price / Budget Barrier", re: regexp.MustCompile(`(?i)\b(mahal|kemahalan|overprice|pricy|pricey|expensive|too\s+much|kantong\s+pelajar|budget|ga\s+worth|gak\s+worth|diskon|promo|voucher)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) cite price sensitivity or wait for promos.", s, c)
		}},
		{key: "stock_availability", label: "Out of Stock / Restock Delay", re: regexp.MustCompile(`(?i)\b(habis|sold\s*out|kosong|restock|kapan\s+ready|po\s+lama|pre\s*order)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) hit out-of-stock or restock friction.", s, c)
		}},
		{key: "sizing_shade", label: "Size / Shade / Fit Uncertainty", re: regexp.MustCompile(`(?i)\b(size|ukuran|shade|warna|cocok\s+gak|kulit\s+sensitif|kulit\s+berminyak|kulit\s+kering|undertone|bb\s*\d+|tb\s*\d+)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) hesitate over choosing the right size, shade, or skin match.", s, c)
		}},
		{key: "trust_safety", label: "Trust / Authenticity / BPOM / Halal", re: regexp.MustCompile(`(?i)\b(bpom|halal|ori|original|asli|palsu|fake|aman\s+gak|bumil|busui|efek\s+samping|overclaim)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) ask for safety, BPOM/halal, or authenticity proof.", s, c)
		}},
		{key: "payment_checkout", label: "Payment / COD / Checkout Friction", re: regexp.MustCompile(`(?i)\b(cod|bayar\s+di\s+tempat|link\s+eror|link\s+error|ga\s+bisa\s+co|gak\s+bisa\s+checkout|cara\s+pesan|cara\s+beli)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) ask about COD or hit checkout steps.", s, c)
		}},
	}

	demandDefs = []patternDef{
		{key: "smaller_size", label: "Smaller / Travel / Mini Size", re: regexp.MustCompile(`(?i)\b(travel\s*size|ukuran\s+kecil|mini\s+size|sachet|trial\s+size|size\s+kecil|versi\s+kecil|smaller\s+size)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) requested a smaller, mini, or travel-size option.", c)
		}},
		{key: "larger_refill", label: "Larger / Jumbo / Refill Pack", re: regexp.MustCompile(`(?i)\b(refill|isi\s+ulang|ukuran\s+besar|jumbo|size\s+besar|bigger\s+size|family\s+pack|botol\s+besar)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) requested a refill or larger value size.", c)
		}},
		{key: "new_variant", label: "New Shade / Flavor / Variant", re: regexp.MustCompile(`(?i)\b(varian\s+baru|rasa\s+baru|warna\s+baru|shade\s+baru|bikin\s+varian|tambah\s+warna|fragrance\s*free|non\s+alkohol|tanpa\s+parfum|more\s+colors|new\s+flavor)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) requested new variants, shades, or formulations.", c)
		}},
		{key: "restock_demand", label: "Immediate Restock Request", re: regexp.MustCompile(`(?i)\b(kapan\s+restock|restock\s+dong|restock\s+lagi|please\s+restock|sold\s*out\s+terus|habis\s+terus)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) explicitly asked for a restock.", c)
		}},
		{key: "bundle_deals", label: "Bundle / Starter Kit / Gifting", re: regexp.MustCompile(`(?i)\b(bundling|bundle|paket\s+hemat|starter\s+kit|hampers|gift\s+set|beli\s+2|buy\s+1\s+get\s+1)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) asked for bundles, starter kits, or gift sets.", c)
		}},
		{key: "channel_expansion", label: "Marketplace / Offline Store Request", re: regexp.MustCompile(`(?i)\b(masuk\s+indomaret|masuk\s+alfamart|masuk\s+sociolla|ada\s+di\s+shopee|ada\s+di\s+tokped|ada\s+di\s+tiktok|buka\s+cabang|kapan\s+ada\s+di)\b`), summary: func(c int, _ float64) string {
			return fmt.Sprintf("%d commenter(s) requested wider marketplace or retail store availability.", c)
		}},
	}

	switchCueRe      = regexp.MustCompile(`(?i)\b(pindah\s+ke|beralih|mending|daripada|lebih\s+bagus\s+dari|switched|switch\s+to|better\s+than|instead\s+of|move\s+to|ganti\s+ke|tetangga|brand\s+sebelah|merk\s+sebelah|toko\s+sebelah)\b`)
	switchReasonDefs = []patternDef{
		{key: "delivery_delay", label: "Switching due to Delivery / Shipping Delays", re: regexp.MustCompile(`(?i)\b(lama|telat|delay|belum\s+nyampe|pengiriman|kurir|shipping|delivery|slow)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%d switching mention(s) (%.1f%%) cite delivery delays.", c, s)
		}},
		{key: "price_value", label: "Switching due to Price / Value", re: regexp.MustCompile(`(?i)\b(mahal|murah|harga|price|worth|diskon|promo|ongkir|budget)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%d switching mention(s) (%.1f%%) cite price or value differences.", c, s)
		}},
		{key: "quality_efficacy", label: "Switching due to Quality / Formula / Efficacy", re: regexp.MustCompile(`(?i)\b(cocok|bagus|iritasi|breakout|rusak|bocor|kualitas|quality|formula|hasil|nampol|awet)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%d switching mention(s) (%.1f%%) compare quality or results.", c, s)
		}},
		{key: "service_support", label: "Switching due to Customer Service", re: regexp.MustCompile(`(?i)\b(admin|cs|slowres|ghosting|ramah|balas|respon|refund|garansi|service)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%d switching mention(s) (%.1f%%) mention service responsiveness.", c, s)
		}},
	}

	pricingDefs = []patternDef{
		{key: "expensive", label: "Price Objection (Too Expensive / Overpriced)", re: regexp.MustCompile(`(?i)\b(mahal|kemahalan|overprice|expensive|pricey|pricy|ga\s+worth|gak\s+worth|boncos|kemahal)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) of price comments perceive pricing as high.", s, c)
		}},
		{key: "worth_it", label: "Strong Value (Worth It)", re: regexp.MustCompile(`(?i)\b(worth\s*it|sepadan|cuan|sesuai\s+harga|value\s+for\s+money|bagus\s+dengan\s+harga)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) consider the price worth the quality.", s, c)
		}},
		{key: "affordable", label: "Affordable / Student-Friendly", re: regexp.MustCompile(`(?i)\b(murah|terjangkau|affordable|ramah\s+di\s+kantong|kantong\s+pelajar|under\s+\d+|murce)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) associate the brand with affordability.", s, c)
		}},
		{key: "promo_sensitive", label: "Promo / Discount Driven", re: regexp.MustCompile(`(?i)\b(diskon|promo|voucher|flash\s+sale|cashback|gratis\s+ongkir|bundling|sale|payday|gajian)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("%.1f%% (%d) are actively looking for discounts or vouchers.", s, c)
		}},
	}

	assocDefs = []patternDef{
		{key: "affordability", label: "Affordability & Value", re: regexp.MustCompile(`(?i)\b(murah|terjangkau|affordable|worth\s*it|ramah\s+di\s+kantong|murce|cuan|hemat)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with affordability in %.1f%% (%d) of substantive comments.", s, c)
		}},
		{key: "convenience", label: "Convenience & Ease of Use", re: regexp.MustCompile(`(?i)\b(praktis|gampang|mudah|convenient|easy|sat\s+set|simpel|simple|travel\s+friendly|cepat\s+meresap)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with convenience in %.1f%% (%d) of substantive comments.", s, c)
		}},
		{key: "efficacy_quality", label: "Quality & Visible Results", re: regexp.MustCompile(`(?i)\b(glowing|nampol|awet|tahan\s+lama|berkualitas|quality|effective|bagus\s+banget|hasilnya|lembut|enak\s+banget|juara)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with quality & efficacy in %.1f%% (%d) of substantive comments.", s, c)
		}},
		{key: "packaging_design", label: "Packaging & Aesthetics", re: regexp.MustCompile(`(?i)\b(packaging|kemasan|botol|desain|design|estetik|aesthetic|lucu|cantik|rapi|bubble\s+wrap)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with packaging & design in %.1f%% (%d) of substantive comments.", s, c)
		}},
		{key: "fast_delivery", label: "Fast Delivery & Fulfillment", re: regexp.MustCompile(`(?i)\b(cepat\s+sampai|pengiriman\s+cepat|fast\s+shipping|sat\s+set|sehari\s+nyampe|aman\s+sampai)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with fast delivery in %.1f%% (%d) of substantive comments.", s, c)
		}},
		{key: "trust_safety", label: "Trust, Safety & Gentle Formula", re: regexp.MustCompile(`(?i)\b(aman|bpom|halal|original|ori|terpercaya|trusted|lembut|non\s+iritasi|sensitif)\b`), summary: func(c int, s float64) string {
			return fmt.Sprintf("Associated with trust & safety in %.1f%% (%d) of substantive comments.", s, c)
		}},
	}

	postPurchaseRe = regexp.MustCompile(`(?i)\b(udah\s+beli|sudah\s+beli|baru\s+dipakai|udah\s+pake|sudah\s+pakai|botol\s+ke|repurchase|repeat\s+order|paket\s+udah\s+nyampe|barang\s+udah\s+sampai|used\s+it|bought\s+this|arrived|delivered|refund|rusak|bocor|pecah|kecewa|hasilnya|dipakai\s+\d+)\b`)
	purchaseRe     = regexp.MustCompile(`(?i)\b(checkout|auto\s+co|langsung\s+co|mau\s+beli|pengen\s+beli|order|pesan|beli\s+di\s+mana|linknya|keranjang\s+kuning|keranjang\s+oren|shopee|tokped|tokopedia|tiktok\s*shop|wa\s+admin|cod|gercep)\b`)
	considerRe     = regexp.MustCompile(`(?i)\b(berapa|harga|price|how\s+much|cocok\s+untuk|aman\s+gak|bedanya|compare|review|jujur|beneran|tahan\s+berapa|size|ukuran|shade|ongkir|kapan\s+restock|ready|stok|bpom|halal|\?)\b`)
)

func confidenceFromSample(hits, sampleSize int) (string, float64) {
	if sampleSize <= 0 || hits <= 0 {
		return "Low", 0.25
	}
	if sampleSize >= 50 && hits >= 10 {
		return "High", 0.90
	}
	if sampleSize >= 15 && hits >= 3 {
		return "Medium", 0.72
	}
	if hits >= 2 {
		return "Medium", 0.60
	}
	return "Low", 0.42
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func toEvidence(c models.Comment) EvidenceComment {
	return EvidenceComment{
		CommentID:     c.ID,
		Username:      c.Username,
		Text:          strings.TrimSpace(c.Text),
		LikeCount:     c.LikeCount,
		PostShortcode: c.PostShortcode,
	}
}

func topEvidence(list []models.Comment, limit int) []EvidenceComment {
	cp := make([]models.Comment, len(list))
	copy(cp, list)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].LikeCount != cp[j].LikeCount {
			return cp[i].LikeCount > cp[j].LikeCount
		}
		return cp[i].ID < cp[j].ID
	})
	if len(cp) > limit {
		cp = cp[:limit]
	}
	out := make([]EvidenceComment, 0, len(cp))
	for _, c := range cp {
		out = append(out, toEvidence(c))
	}
	return out
}

// AnalyzeMarketingIntelligence runs all 7 marketing decision tools with supporting comments,
// sample sizes, and confidence indicators.
func AnalyzeMarketingIntelligence(
	comments []models.Comment,
	customTerms []indo.CustomTerm,
	targetMessages []string,
) MarketingIntelligenceReport {
	rep := MarketingIntelligenceReport{
		TotalComments: len(comments),
		IndonesianSignals: IndonesianSummary{
			LanguageBreakdown: map[string]int{},
		},
	}

	var substantive []models.Comment
	var interested []models.Comment
	var switchingPool []models.Comment
	var pricePool []models.Comment
	var sarcasmList []models.Comment

	slangBuckets := map[string][]models.Comment{}
	slangMeaning := map[string]string{}
	mpBuckets := map[string][]models.Comment{}

	journeyBuckets := map[string][]models.Comment{
		"Awareness":     {},
		"Consideration": {},
		"Purchase":      {},
		"Post-Purchase": {},
	}

	for _, c := range comments {
		if isNoise, _ := analytics.ClassifyNoise(c.Text); isNoise {
			continue
		}
		substantive = append(substantive, c)
		ind := indo.AnalyzeComment(c.Text, customTerms)

		rep.IndonesianSignals.LanguageBreakdown[ind.DetectedLanguage]++
		for _, sl := range ind.MatchedSlang {
			slangBuckets[sl.Term] = append(slangBuckets[sl.Term], c)
			slangMeaning[sl.Term] = sl.Meaning
		}
		for _, ch := range ind.MarketplaceChannels {
			mpBuckets[ch] = append(mpBuckets[ch], c)
		}
		if ind.IsSarcasm {
			sarcasmList = append(sarcasmList, c)
		}

		if analytics.IsPurchaseIntent(c.Text) || analytics.IsQuestion(c.Text) || ind.BuyingIntentBoost {
			interested = append(interested, c)
		}
		if switchCueRe.MatchString(c.Text) || len(ind.CompetitorMentions) > 0 {
			switchingPool = append(switchingPool, c)
		}
		for _, pd := range pricingDefs {
			if pd.re.MatchString(c.Text) {
				pricePool = append(pricePool, c)
				break
			}
		}

		// Customer journey stage classification (mutually exclusive priority order)
		switch {
		case postPurchaseRe.MatchString(c.Text) || ind.IsSarcasm:
			journeyBuckets["Post-Purchase"] = append(journeyBuckets["Post-Purchase"], c)
		case purchaseRe.MatchString(c.Text) || len(ind.MarketplaceChannels) > 0:
			journeyBuckets["Purchase"] = append(journeyBuckets["Purchase"], c)
		case considerRe.MatchString(c.Text) || analytics.IsQuestion(c.Text):
			journeyBuckets["Consideration"] = append(journeyBuckets["Consideration"], c)
		default:
			journeyBuckets["Awareness"] = append(journeyBuckets["Awareness"], c)
		}
	}

	rep.SubstantiveComments = len(substantive)
	if len(interested) == 0 {
		interested = substantive
	}

	// 1. Purchase Barrier Analyzer
	rep.PurchaseBarriers = evalPatterns(barrierDefs, interested)

	// 2. Unmet Demand Finder
	rep.UnmetDemand = evalPatterns(demandDefs, substantive)

	// 3. Competitor Switching Signals
	if len(switchingPool) > 0 {
		rep.CompetitorSwitching = evalPatterns(switchReasonDefs, switchingPool)
		if len(rep.CompetitorSwitching) == 0 {
			conf, cscore := confidenceFromSample(len(switchingPool), len(substantive))
			rep.CompetitorSwitching = append(rep.CompetitorSwitching, InsightItem{
				Key:                "general_switching",
				Label:              "General Competitor Comparison / Switching",
				Summary:            fmt.Sprintf("%d comment(s) compare or discuss switching between brands.", len(switchingPool)),
				Count:              len(switchingPool),
				SharePct:           round1(float64(len(switchingPool)) / float64(maxInt(len(substantive), 1)) * 100),
				SampleSize:         len(substantive),
				Confidence:         conf,
				ConfidenceScore:    cscore,
				SupportingComments: topEvidence(switchingPool, 4),
			})
		}
	}

	// 4. Pricing Perception
	rep.PricingPerception = analyzePricingPerception(pricePool, substantive)

	// 5. Brand Association Map
	rep.BrandAssociations = evalPatterns(assocDefs, substantive)

	// 6. Customer Journey Analysis
	stageDesc := map[string]string{
		"Awareness":     "Discovery, general reactions, tags, and first impressions.",
		"Consideration": "Evaluating price, sizing, ingredients, safety, or comparing options.",
		"Purchase":      "Ready to buy, asking for checkout links, Shopee/Tokped/TikTok Shop, or COD.",
		"Post-Purchase": "Usage feedback, repeat-order praise, delivery experience, or product issues.",
	}
	for _, stName := range []string{"Awareness", "Consideration", "Purchase", "Post-Purchase"} {
		list := journeyBuckets[stName]
		conf, _ := confidenceFromSample(len(list), len(substantive))
		share := 0.0
		if len(substantive) > 0 {
			share = round1(float64(len(list)) / float64(len(substantive)) * 100)
		}
		rep.CustomerJourney = append(rep.CustomerJourney, JourneyStage{
			Stage:              stName,
			Count:              len(list),
			SharePct:           share,
			Description:        stageDesc[stName],
			Confidence:         conf,
			SupportingComments: topEvidence(list, 3),
		})
	}

	// 7. Campaign Message Recall
	rep.MessageRecall = analyzeMessageRecall(substantive, targetMessages)

	// Indonesian Signals Summary
	rep.IndonesianSignals.SarcasmCount = len(sarcasmList)
	rep.IndonesianSignals.SarcasmExamples = topEvidence(sarcasmList, 5)
	for term, list := range slangBuckets {
		conf, cscore := confidenceFromSample(len(list), len(substantive))
		rep.IndonesianSignals.TopSlang = append(rep.IndonesianSignals.TopSlang, InsightItem{
			Key:                term,
			Label:              term,
			Summary:            slangMeaning[term],
			Count:              len(list),
			SharePct:           round1(float64(len(list)) / float64(maxInt(len(substantive), 1)) * 100),
			SampleSize:         len(substantive),
			Confidence:         conf,
			ConfidenceScore:    cscore,
			SupportingComments: topEvidence(list, 3),
		})
	}
	sort.Slice(rep.IndonesianSignals.TopSlang, func(i, j int) bool {
		if rep.IndonesianSignals.TopSlang[i].Count != rep.IndonesianSignals.TopSlang[j].Count {
			return rep.IndonesianSignals.TopSlang[i].Count > rep.IndonesianSignals.TopSlang[j].Count
		}
		return rep.IndonesianSignals.TopSlang[i].Key < rep.IndonesianSignals.TopSlang[j].Key
	})

	for ch, list := range mpBuckets {
		conf, cscore := confidenceFromSample(len(list), len(substantive))
		rep.IndonesianSignals.MarketplaceIntent = append(rep.IndonesianSignals.MarketplaceIntent, InsightItem{
			Key:                ch,
			Label:              ch,
			Summary:            fmt.Sprintf("%d comment(s) specifically ask about buying on %s.", len(list), ch),
			Count:              len(list),
			SharePct:           round1(float64(len(list)) / float64(maxInt(len(substantive), 1)) * 100),
			SampleSize:         len(substantive),
			Confidence:         conf,
			ConfidenceScore:    cscore,
			SupportingComments: topEvidence(list, 3),
		})
	}
	sort.Slice(rep.IndonesianSignals.MarketplaceIntent, func(i, j int) bool {
		return rep.IndonesianSignals.MarketplaceIntent[i].Count > rep.IndonesianSignals.MarketplaceIntent[j].Count
	})

	rep.CoverageNote = fmt.Sprintf("Analyzed %d substantive comments out of %d total collected comments using local Indonesian & multilingual intelligence.", len(substantive), len(comments))
	return rep
}

func evalPatterns(defs []patternDef, pool []models.Comment) []InsightItem {
	sample := len(pool)
	var out []InsightItem
	for _, d := range defs {
		var matched []models.Comment
		for _, c := range pool {
			if d.re.MatchString(c.Text) {
				matched = append(matched, c)
			}
		}
		if len(matched) == 0 {
			continue
		}
		share := round1(float64(len(matched)) / float64(maxInt(sample, 1)) * 100)
		conf, cscore := confidenceFromSample(len(matched), sample)
		out = append(out, InsightItem{
			Key:                d.key,
			Label:              d.label,
			Summary:            d.summary(len(matched), share),
			Count:              len(matched),
			SharePct:           share,
			SampleSize:         sample,
			Confidence:         conf,
			ConfidenceScore:    cscore,
			SupportingComments: topEvidence(matched, 4),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func analyzePricingPerception(pricePool, substantive []models.Comment) PricingPerceptionReport {
	rep := PricingPerceptionReport{
		PriceMentionCount: len(pricePool),
		SampleSize:        len(substantive),
		TrendDirection:    "insufficient_data",
		Confidence:        "Low",
		Headline:          "No explicit pricing or promo discussions detected in this dataset.",
	}
	if len(pricePool) == 0 {
		return rep
	}
	rep.Segments = evalPatterns(pricingDefs, pricePool)
	for _, seg := range rep.Segments {
		if seg.Key == "expensive" {
			rep.ObjectionSharePct = seg.SharePct
		}
		if seg.Key == "worth_it" || seg.Key == "affordable" {
			rep.WorthItSharePct = round1(rep.WorthItSharePct + seg.SharePct)
		}
	}
	conf, _ := confidenceFromSample(len(pricePool), len(substantive))
	rep.Confidence = conf

	// Compare older half vs newer half chronologically when timestamps exist
	sorted := make([]models.Comment, len(pricePool))
	copy(sorted, pricePool)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CreatedAtTimestamp < sorted[j].CreatedAtTimestamp
	})
	if len(sorted) >= 4 {
		mid := len(sorted) / 2
		base := sorted[:mid]
		rec := sorted[mid:]
		baseObj := countRegexMatches(base, pricingDefs[0].re)
		recObj := countRegexMatches(rec, pricingDefs[0].re)
		rep.BaselineObjectionPct = round1(float64(baseObj) / float64(len(base)) * 100)
		rep.RecentObjectionPct = round1(float64(recObj) / float64(len(rec)) * 100)
		diff := rep.RecentObjectionPct - rep.BaselineObjectionPct
		switch {
		case diff >= 10:
			rep.TrendDirection = "worsening"
			rep.Headline = fmt.Sprintf("Price objections increased from %.1f%% to %.1f%% in recent comments.", rep.BaselineObjectionPct, rep.RecentObjectionPct)
		case diff <= -10:
			rep.TrendDirection = "improving"
			rep.Headline = fmt.Sprintf("Price objections decreased from %.1f%% to %.1f%% in recent comments.", rep.BaselineObjectionPct, rep.RecentObjectionPct)
		default:
			rep.TrendDirection = "stable"
			rep.Headline = fmt.Sprintf("Pricing perception is stable (%.1f%% price objections vs %.1f%% positive value mentions).", rep.ObjectionSharePct, rep.WorthItSharePct)
		}
	} else {
		rep.Headline = fmt.Sprintf("%d pricing mentions detected: %.1f%% objection vs %.1f%% value/affordable.", len(pricePool), rep.ObjectionSharePct, rep.WorthItSharePct)
	}
	return rep
}

func countRegexMatches(list []models.Comment, re *regexp.Regexp) int {
	n := 0
	for _, c := range list {
		if re.MatchString(c.Text) {
			n++
		}
	}
	return n
}

func analyzeMessageRecall(substantive []models.Comment, targetMessages []string) MessageRecallResult {
	var cleaned []string
	for _, m := range targetMessages {
		m = strings.TrimSpace(m)
		if m != "" {
			cleaned = append(cleaned, m)
		}
	}
	res := MessageRecallResult{
		TargetMessages:   cleaned,
		SubstantiveTotal: len(substantive),
		Confidence:       "Low",
	}
	if len(cleaned) == 0 || len(substantive) == 0 {
		return res
	}
	overallSeen := map[string]models.Comment{}
	for _, msg := range cleaned {
		lowerMsg := strings.ToLower(msg)
		tokens := strings.Fields(lowerMsg)
		var matched []models.Comment
		for _, c := range substantive {
			lt := strings.ToLower(c.Text)
			hit := strings.Contains(lt, lowerMsg)
			if !hit && len(tokens) >= 2 {
				tokenHits := 0
				for _, tk := range tokens {
					if len(tk) >= 3 && strings.Contains(lt, tk) {
						tokenHits++
					}
				}
				if tokenHits >= 2 || (len(tokens) == 2 && tokenHits == 2) {
					hit = true
				}
			}
			if hit {
				matched = append(matched, c)
				overallSeen[c.ID] = c
			}
		}
		conf, cscore := confidenceFromSample(len(matched), len(substantive))
		share := round1(float64(len(matched)) / float64(len(substantive)) * 100)
		res.PerMessage = append(res.PerMessage, InsightItem{
			Key:                lowerMsg,
			Label:              msg,
			Summary:            fmt.Sprintf("%.1f%% (%d/%d) of substantive comments echoed %q.", share, len(matched), len(substantive), msg),
			Count:              len(matched),
			SharePct:           share,
			SampleSize:         len(substantive),
			Confidence:         conf,
			ConfidenceScore:    cscore,
			SupportingComments: topEvidence(matched, 3),
		})
	}
	var allMatched []models.Comment
	for _, c := range overallSeen {
		allMatched = append(allMatched, c)
	}
	res.MatchedComments = len(allMatched)
	res.RecallPct = round1(float64(len(allMatched)) / float64(len(substantive)) * 100)
	res.Confidence, _ = confidenceFromSample(len(allMatched), len(substantive))
	res.SupportingComments = topEvidence(allMatched, 5)
	return res
}

// BuildAudiencePersonas clusters audiences by expressed interests, motivations, objections, and buying intent.
func BuildAudiencePersonas(comments []models.Comment, customTerms []indo.CustomTerm) []AudiencePersona {
	type bucket struct {
		id, name, tagline, angle string
		motivations, objections  []string
		comments                 []models.Comment
		users                    map[string]bool
		channels                 map[string]int
	}

	buckets := []*bucket{
		{
			id:          "ready_buyer",
			name:        "Ready-to-Buy Marketplace Shopper",
			tagline:     "High-intent buyers asking for checkout links, keranjang kuning, Shopee/Tokped, or restocks.",
			motivations: []string{"Fast checkout access", "Direct marketplace links & vouchers", "Clear stock availability"},
			objections:  []string{"Out-of-stock variants", "Missing product links in caption/bio"},
			angle:       "Pin marketplace checkout links, run live flash sales, and reply within 1–2 hours with direct product picks.",
			users:       map[string]bool{}, channels: map[string]int{},
		},
		{
			id:          "value_seeker",
			name:        "Value-Conscious Deal & Shipping Seeker",
			tagline:     "Price-sensitive prospects weighing ongkir, promos, bundles, and worth-it proof.",
			motivations: []string{"Free shipping / gratis ongkir", "Starter bundles & payday/double-date promos", "Clear value-for-money proof"},
			objections:  []string{"High shipping costs", "Perceived high retail price without trial size"},
			angle:       "Highlight cost-per-use breakdowns, mini/trial sizes, and upcoming Payday / Double-Date bundle vouchers.",
			users:       map[string]bool{}, channels: map[string]int{},
		},
		{
			id:          "researcher",
			name:        "Product & Fit Researcher",
			tagline:     "Detail-oriented audience asking about sizing, skin type fit, BPOM/halal safety, and usage.",
			motivations: []string{"Confidence before buying", "Authentic shade/size demos", "Transparent ingredient & safety credentials"},
			objections:  []string{"Fear of mismatch or irritation", "Unanswered specification questions"},
			angle:       "Create side-by-side comparison Reels, FAQ carousels, and real skin/body-type demonstrations.",
			users:       map[string]bool{}, channels: map[string]int{},
		},
		{
			id:          "advocate",
			name:        "Loyal Brand Advocate & UGC Candidate",
			tagline:     "Enthusiastic customers praising results, tagging friends, and sharing repeat-buy stories.",
			motivations: []string{"Sharing discoveries ('racun')", "Community recognition & reposts"},
			objections:  []string{"Stockouts on favorite shades/SKUs"},
			angle:       "Request UGC repost permission, feature testimonials in ads, and invite to loyalty/referral perks.",
			users:       map[string]bool{}, channels: map[string]int{},
		},
		{
			id:          "support_seeker",
			name:        "At-Risk / Frustrated Support Seeker",
			tagline:     "Customers experiencing delivery delays, damaged items, or sarcastic dissatisfaction.",
			motivations: []string{"Fast, empathetic human resolution", "Replacement/refund clarity"},
			objections:  []string{"Slow CS response (slowres)", "Damaged packaging or unmet expectations"},
			angle:       "De-escalate publicly within 2 hours, move order resolution to DM, and feed root causes to Ops/Product.",
			users:       map[string]bool{}, channels: map[string]int{},
		},
	}

	bByID := map[string]*bucket{}
	for _, b := range buckets {
		bByID[b.id] = b
	}

	substantiveCount := 0
	for _, c := range comments {
		if isNoise, _ := analytics.ClassifyNoise(c.Text); isNoise {
			continue
		}
		substantiveCount++
		ind := indo.AnalyzeComment(c.Text, customTerms)
		userKey := analytics.NormalizeHandle(c.Username)
		if userKey == "" {
			userKey = c.ID
		}

		var target *bucket
		switch {
		case analytics.IsRisk(c.Text) || ind.IsSarcasm || ind.ComplaintBoost:
			target = bByID["support_seeker"]
		case barrierDefs[0].re.MatchString(c.Text) || barrierDefs[1].re.MatchString(c.Text) || pricingDefs[3].re.MatchString(c.Text):
			target = bByID["value_seeker"]
		case purchaseRe.MatchString(c.Text) || len(ind.MarketplaceChannels) > 0 || analytics.IsPurchaseIntent(c.Text):
			target = bByID["ready_buyer"]
		case analytics.IsSupportivePraise(c.Text):
			target = bByID["advocate"]
		case analytics.IsQuestion(c.Text) || considerRe.MatchString(c.Text):
			target = bByID["researcher"]
		default:
			target = bByID["researcher"]
		}

		target.comments = append(target.comments, c)
		target.users[userKey] = true
		for _, ch := range ind.MarketplaceChannels {
			target.channels[ch]++
		}
	}

	var out []AudiencePersona
	for _, b := range buckets {
		if len(b.comments) == 0 {
			continue
		}
		var channels []string
		for ch := range b.channels {
			channels = append(channels, ch)
		}
		sort.Strings(channels)
		conf, _ := confidenceFromSample(len(b.comments), substantiveCount)
		out = append(out, AudiencePersona{
			ID:                 b.id,
			Name:               b.name,
			Tagline:            b.tagline,
			UniqueUsers:        len(b.users),
			CommentCount:       len(b.comments),
			SharePct:           round1(float64(len(b.comments)) / float64(maxInt(substantiveCount, 1)) * 100),
			Motivations:        b.motivations,
			Objections:         b.objections,
			PreferredChannels:  channels,
			RecommendedAngle:   b.angle,
			Confidence:         conf,
			SupportingComments: topEvidence(b.comments, 3),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CommentCount > out[j].CommentCount
	})
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
