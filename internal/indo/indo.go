package indo

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// SlangEntry defines an Indonesian/mixed-language social media term.
type SlangEntry struct {
	Term        string `json:"term"`
	Meaning     string `json:"meaning"`
	Category    string `json:"category"`     // "buying_intent", "praise", "complaint", "question", "urgency", "slang"
	Sentiment   string `json:"sentiment"`    // "positive", "negative", "neutral"
	LanguageTag string `json:"language_tag"` // "id", "id-en", "jv", "su", "betawi"
}

// CustomTerm represents a workspace-specific product nickname, abbreviation, competitor alias, or slang term.
type CustomTerm struct {
	ID               string `json:"id,omitempty"`
	Term             string `json:"term"`
	CanonicalMeaning string `json:"canonical_meaning"`
	Kind             string `json:"kind"` // "product_nickname", "abbreviation", "competitor_alias", "slang"
	SentimentHint    string `json:"sentiment_hint,omitempty"`
}

// CommentAnalysis captures Indonesian & mixed-language intelligence signals for one comment.
type CommentAnalysis struct {
	DetectedLanguage    string       `json:"detected_language"` // "id", "en", "mixed", "regional"
	MatchedSlang        []SlangEntry `json:"matched_slang,omitempty"`
	MatchedCustomTerms  []CustomTerm `json:"matched_custom_terms,omitempty"`
	MarketplaceChannels []string     `json:"marketplace_channels,omitempty"`
	IsSarcasm           bool         `json:"is_sarcasm"`
	SarcasmReason       string       `json:"sarcasm_reason,omitempty"`
	Sentiment           string       `json:"sentiment"`       // "positive", "negative", "neutral", "mixed"
	SentimentScore      float64      `json:"sentiment_score"` // -1.0 to 1.0
	BuyingIntentBoost   bool         `json:"buying_intent_boost"`
	ComplaintBoost      bool         `json:"complaint_boost"`
	CompetitorMentions  []string     `json:"competitor_mentions,omitempty"`
}

// LocalCampaignEvent represents a recurring Indonesian marketing calendar moment.
type LocalCampaignEvent struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Category        string   `json:"category"` // "religious", "double_date", "payday", "national", "seasonal"
	StartDate       string   `json:"start_date"`
	EndDate         string   `json:"end_date"`
	DaysUntil       int      `json:"days_until"`
	Status          string   `json:"status"` // "active", "upcoming_soon", "upcoming", "past"
	PlaybookTips    []string `json:"playbook_tips"`
	RecommendedLead int      `json:"recommended_lead_days"`
}

// BuiltinSlangDictionary contains curated Bahasa Indonesia, Indo-English, and regional social media slang.
var BuiltinSlangDictionary = []SlangEntry{
	{Term: "spill", Meaning: "Ask to reveal product name, link, shade, or price", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "keranjang kuning", Meaning: "TikTok Shop product basket / checkout link", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id"},
	{Term: "keranjang oren", Meaning: "Shopee checkout cart / link", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id"},
	{Term: "toko oren", Meaning: "Shopee marketplace store", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "toko ijo", Meaning: "Tokopedia marketplace store", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "racun", Meaning: "Irresistible product recommendation that tempts buying", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id"},
	{Term: "keracunan", Meaning: "Tempted / influenced into buying a product", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id"},
	{Term: "gercep", Meaning: "Gerak cepat — fast response / rushing to buy before sold out", Category: "urgency", Sentiment: "positive", LanguageTag: "id"},
	{Term: "worth it", Meaning: "Good value for money", Category: "praise", Sentiment: "positive", LanguageTag: "id-en"},
	{Term: "kapan restock", Meaning: "Asking when an out-of-stock item returns", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "auto co", Meaning: "Immediate checkout without hesitation", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id-en"},
	{Term: "langsung co", Meaning: "Checking out immediately", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id-en"},
	{Term: "bikin khilaf", Meaning: "So tempting it makes someone impulse-buy", Category: "buying_intent", Sentiment: "positive", LanguageTag: "id"},
	{Term: "sat set", Meaning: "Fast, decisive, hassle-free service or delivery", Category: "praise", Sentiment: "positive", LanguageTag: "jv"},
	{Term: "nampol", Meaning: "Very effective / strong results", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "mantul", Meaning: "Mantap betul — really great", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "gokil", Meaning: "Awesome / impressive", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "juara", Meaning: "Best-in-class / top favorite", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "apik", Meaning: "Very good / neat (Javanese)", Category: "praise", Sentiment: "positive", LanguageTag: "jv"},
	{Term: "enak pol", Meaning: "Extremely delicious / pleasant (Javanese)", Category: "praise", Sentiment: "positive", LanguageTag: "jv"},
	{Term: "alus", Meaning: "Smooth / high quality (Sundanese/Javanese)", Category: "praise", Sentiment: "positive", LanguageTag: "su"},
	{Term: "geulis", Meaning: "Pretty / aesthetic (Sundanese)", Category: "praise", Sentiment: "positive", LanguageTag: "su"},
	{Term: "endul", Meaning: "Delicious / satisfying", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "cuan", Meaning: "Profitable / good deal", Category: "praise", Sentiment: "positive", LanguageTag: "id"},
	{Term: "jujurly", Meaning: "Honestly (Indo-English code-switch)", Category: "slang", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "fomo", Meaning: "Fear of missing out on a trending product", Category: "urgency", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "kepo", Meaning: "Curious / wanting details", Category: "question", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "ongkir", Meaning: "Shipping cost (ongkos kirim)", Category: "question", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "gratis ongkir", Meaning: "Free shipping inquiry or expectation", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id"},
	{Term: "flash sale", Meaning: "Limited-time promotional sale", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "bundling", Meaning: "Product bundle offer", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "cod", Meaning: "Cash on Delivery payment inquiry", Category: "buying_intent", Sentiment: "neutral", LanguageTag: "id-en"},
	{Term: "zonk", Meaning: "Disappointing / failed expectations", Category: "complaint", Sentiment: "negative", LanguageTag: "id"},
	{Term: "boncos", Meaning: "Waste of money / bad financial value", Category: "complaint", Sentiment: "negative", LanguageTag: "id"},
	{Term: "abal", Meaning: "Low quality / fake / unreliable", Category: "complaint", Sentiment: "negative", LanguageTag: "id"},
	{Term: "b aja", Meaning: "Biasa aja — mediocre / underwhelming", Category: "complaint", Sentiment: "negative", LanguageTag: "id"},
	{Term: "ga worth", Meaning: "Not worth the price", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "gak worth", Meaning: "Not worth the price", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "overprice", Meaning: "Perceived as too expensive", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "overclaim", Meaning: "Product results do not match marketing claims", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "ghosting", Meaning: "Admin/customer service stopped replying", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "slowres", Meaning: "Slow response from admin / CS", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
	{Term: "mending", Meaning: "Comparison/switching signal ('better to buy X instead')", Category: "complaint", Sentiment: "negative", LanguageTag: "id"},
	{Term: "auto skip", Meaning: "Refusal to buy due to an objection", Category: "complaint", Sentiment: "negative", LanguageTag: "id-en"},
}

var (
	marketplacePatterns = map[string]*regexp.Regexp{
		"Shopee":      regexp.MustCompile(`(?i)\b(shopee|sopi|shopy|toko\s+oren|keranjang\s+oren|oren)\b`),
		"Tokopedia":   regexp.MustCompile(`(?i)\b(tokopedia|tokped|toped|toko\s+ijo)\b`),
		"TikTok Shop": regexp.MustCompile(`(?i)\b(tiktok\s*shop|tt\s*shop|keranjang\s+kuning|etalase)\b`),
		"WhatsApp":    regexp.MustCompile(`(?i)\b(whatsapp|wa\s+admin|admin\s+wa|chat\s+wa|no\s+wa|nomor\s+wa|wa\b)`),
		"Lazada":      regexp.MustCompile(`(?i)\b(lazada|lazmall)\b`),
		"Blibli":      regexp.MustCompile(`(?i)\b(blibli)\b`),
		"Offline":     regexp.MustCompile(`(?i)\b(sociolla|guardian|watsons|indomaret|alfamart|offline\s+store|toko\s+offline)\b`),
	}

	idMarkersRe  = regexp.MustCompile(`(?i)\b(kak|min|banget|bgt|udah|sudah|belum|belom|beli|harga|berapa|ongkir|barang|kirim|nyampe|sampai|bagus|jelek|rusak|kecewa|mantap|keren|suka|gak|ga|nggak|tidak|yang|yg|ini|itu|buat|untuk|kapan|ready|stok|dong|sih|nih|deh|yah|ya)\b`)
	enMarkersRe  = regexp.MustCompile(`(?i)\b(the|this|that|price|shipping|delivery|broken|amazing|love|great|best|worst|never|arrived|quality|worth|order|where|when|how\s+much|please|thank|thanks)\b`)
	regMarkersRe = regexp.MustCompile(`(?i)\b(apik|mantep|enak\s+pol|rek|cak|mas|mbak|alus|geulis|pisan|atuh|euy|banget\s+dah|gue|lo|elu|ane|gan)\b`)

	// Sarcasm detection patterns: positive opener paired with negative reality/irony markers
	sarcasmPraiseRe     = regexp.MustCompile(`(?i)\b(bagus(\s+banget|\s+bgt)?|keren(\s+banget|\s+bgt)?|mantap(\s+banget|\s+bgt)?|mantul|hebat|luar\s+biasa|salut|terbaik|juara|amazing|great|awesome|love\s+how|so\s+good|wow\s+fast)\b`)
	sarcasmNegRealityRe = regexp.MustCompile(`(?i)\b(rusak|pecah|bocor|patah|mati|hilang|kecewa|zonk|boncos|bohong|tipu|penipu|palsu|sehari\s+udah|sehari\s+sudah|baru\s+dipakai|baru\s+pake|baru\s+beli|belum\s+nyampe|belum\s+sampai|sebulan|seminggu\s+belum|lama\s+banget|lama\s+bgt|gak\s+dibales|ga\s+dibales|no\s+respon|slowres|ghosting|broken|damaged|never\s+arrived|stopped\s+working|fell\s+apart|refund|scam|fake|expired|basi|bau\s+aneh|iritasi|breakout|bruntusan)\b`)
	sarcasmEmojiRe      = regexp.MustCompile(`[😂🤣🙃🤡💀🙄😒]`)
	sarcasmIronyCueRe   = regexp.MustCompile(`(?i)\b(wkwk|hehe|haha|lol|lmao|padahal|eh\s+malah|eh\s+taunya|ternyata|cuma\s+tahan|baru\s+sehari|ya\s+ampun)\b`)

	posLexiconRe = regexp.MustCompile(`(?i)\b(bagus|keren|mantap|mantul|suka|favorit|rekomen|recommended|worth\s+it|juara|terbaik|enak|cantik|glowing|cocok|nampol|sat\s+set|apik|alus|geulis|cuan|love|amazing|awesome|great|best|excellent|helpful|fast\s+shipping|ramah|cepat\s+sampai)\b`)
	negLexiconRe = regexp.MustCompile(`(?i)\b(rusak|kecewa|jelek|zonk|boncos|abal|mahal\s+banget|overprice|overclaim|penipu|palsu|bocor|pecah|lama\s+banget|slowres|ghosting|iritasi|breakout|bruntusan|expired|basi|komplain|refund|scam|fake|broken|damaged|worst|terrible|disappointed|never\s+arrived|missing|cancel|boycott|boikot|ga\s+worth|gak\s+worth|auto\s+skip|pelayanan\s+parah|rusak\s+parah|lama\s+parah)\b`)
	negationRe   = regexp.MustCompile(`(?i)\b(ga|gak|nggak|tidak|bukan|kurang|not|never|no)\s+(bagus|keren|mantap|worth|cocok|enak|ramah|cepat|rekomen|recommended)\b`)
)

// AnalyzeComment runs Indonesian slang, mixed-language sentiment, sarcasm, marketplace,
// and custom brand terminology analysis on a comment.
func AnalyzeComment(text string, customTerms []CustomTerm) CommentAnalysis {
	out := CommentAnalysis{
		DetectedLanguage: "en",
		Sentiment:        "neutral",
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return out
	}
	lower := strings.ToLower(trimmed)

	// 1. Language detection (ID / EN / mixed / regional)
	hasID := idMarkersRe.MatchString(lower)
	hasEN := enMarkersRe.MatchString(lower)
	hasReg := regMarkersRe.MatchString(lower)
	switch {
	case hasReg && (hasID || hasEN):
		out.DetectedLanguage = "regional"
	case hasID && hasEN:
		out.DetectedLanguage = "mixed"
	case hasID:
		out.DetectedLanguage = "id"
	case hasReg:
		out.DetectedLanguage = "regional"
	default:
		out.DetectedLanguage = "en"
	}

	// 2. Builtin slang dictionary matching
	posScore := 0.0
	negScore := 0.0
	for _, entry := range BuiltinSlangDictionary {
		if containsTerm(lower, entry.Term) {
			out.MatchedSlang = append(out.MatchedSlang, entry)
			switch entry.Category {
			case "buying_intent", "urgency":
				out.BuyingIntentBoost = true
			case "complaint":
				out.ComplaintBoost = true
			}
			switch entry.Sentiment {
			case "positive":
				posScore += 0.35
			case "negative":
				negScore += 0.45
			}
		}
	}

	// 3. Custom brand terminology matching
	for _, ct := range customTerms {
		term := strings.ToLower(strings.TrimSpace(ct.Term))
		if term == "" {
			continue
		}
		if containsTerm(lower, term) {
			out.MatchedCustomTerms = append(out.MatchedCustomTerms, ct)
			if strings.EqualFold(ct.Kind, "competitor_alias") {
				label := ct.CanonicalMeaning
				if label == "" {
					label = ct.Term
				}
				out.CompetitorMentions = append(out.CompetitorMentions, label)
			}
			switch strings.ToLower(ct.SentimentHint) {
			case "positive":
				posScore += 0.3
			case "negative":
				negScore += 0.35
			}
		}
	}

	// 4. Marketplace intent detection
	for channel, re := range marketplacePatterns {
		if re.MatchString(trimmed) {
			out.MarketplaceChannels = append(out.MarketplaceChannels, channel)
			out.BuyingIntentBoost = true
		}
	}
	sort.Strings(out.MarketplaceChannels)

	// 5. Sarcasm detection (positive praise juxtaposed with failure/irony/laughter)
	hasPraise := sarcasmPraiseRe.MatchString(trimmed)
	hasNegReality := sarcasmNegRealityRe.MatchString(trimmed)
	hasSarcasmEmoji := sarcasmEmojiRe.MatchString(trimmed)
	hasIronyCue := sarcasmIronyCueRe.MatchString(trimmed)
	if hasPraise && hasNegReality {
		out.IsSarcasm = true
		out.SarcasmReason = "Positive praise paired with product/delivery failure"
		out.ComplaintBoost = true
	} else if hasPraise && hasSarcasmEmoji && hasIronyCue {
		out.IsSarcasm = true
		out.SarcasmReason = "Positive praise paired with ironic cue and sarcastic emoji"
		out.ComplaintBoost = true
	}

	// 6. Mixed-language sentiment scoring
	if negationRe.MatchString(trimmed) {
		negScore += 0.65
		out.ComplaintBoost = true
	} else {
		posMatches := len(posLexiconRe.FindAllString(trimmed, -1))
		posScore += float64(posMatches) * 0.35
	}
	negMatches := len(negLexiconRe.FindAllString(trimmed, -1))
	negScore += float64(negMatches) * 0.45

	if out.IsSarcasm {
		// Flip sarcasm into negative sentiment
		posScore = 0
		negScore = maxFloat(negScore, 0.85)
	}

	score := posScore - negScore
	if score > 1 {
		score = 1
	} else if score < -1 {
		score = -1
	}
	out.SentimentScore = float64(int(score*100)) / 100

	switch {
	case out.IsSarcasm || score <= -0.2:
		out.Sentiment = "negative"
	case score >= 0.2:
		out.Sentiment = "positive"
	case posScore > 0 && negScore > 0:
		out.Sentiment = "mixed"
	default:
		out.Sentiment = "neutral"
	}

	return out
}

func containsTerm(lowerText, term string) bool {
	if term == "" {
		return false
	}
	idx := strings.Index(lowerText, term)
	for idx >= 0 {
		beforeOK := idx == 0 || !isWordChar(lowerText[idx-1])
		end := idx + len(term)
		afterOK := end == len(lowerText) || !isWordChar(lowerText[end])
		if beforeOK && afterOK {
			return true
		}
		next := strings.Index(lowerText[idx+1:], term)
		if next < 0 {
			break
		}
		idx = idx + 1 + next
	}
	return false
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// ListSlangDictionary returns a copy of the built-in Indonesian slang dictionary.
func ListSlangDictionary() []SlangEntry {
	cp := make([]SlangEntry, len(BuiltinSlangDictionary))
	copy(cp, BuiltinSlangDictionary)
	return cp
}

// LocalCampaignCalendar returns upcoming and active Indonesian retail & cultural campaign moments around refDate.
func LocalCampaignCalendar(refDate time.Time) []LocalCampaignEvent {
	if refDate.IsZero() {
		refDate = time.Now().UTC()
	}
	year := refDate.Year()
	today := time.Date(refDate.Year(), refDate.Month(), refDate.Day(), 0, 0, 0, 0, time.UTC)

	type rawEvent struct {
		id, name, cat string
		start, end    time.Time
		lead          int
		tips          []string
	}

	var raw []rawEvent

	// Helper to add a recurring date for current and next year
	addFixed := func(y int) {
		// Payday / Gajian windows (25th to 30th of current and next month)
		for mOffset := 0; mOffset <= 2; mOffset++ {
			mTime := time.Date(refDate.Year(), refDate.Month()+time.Month(mOffset), 1, 0, 0, 0, 0, time.UTC)
			lastDay := mTime.AddDate(0, 1, -1).Day()
			endDay := 30
			if lastDay < endDay {
				endDay = lastDay
			}
			s := time.Date(mTime.Year(), mTime.Month(), 25, 0, 0, 0, 0, time.UTC)
			e := time.Date(mTime.Year(), mTime.Month(), endDay, 0, 0, 0, 0, time.UTC)
			raw = append(raw, rawEvent{
				id:    "payday-" + s.Format("2006-01"),
				name:  "Payday / Gajian Sale (" + s.Format("Jan 2006") + ")",
				cat:   "payday",
				start: s, end: e, lead: 5,
				tips: []string{
					"Push bundle offers & free ongkir hooks 3 days before the 25th.",
					"Pin Shopee / Tokopedia / TikTok Shop keranjang kuning replies.",
				},
			})
		}

		// Double-Date Campaigns (1.1 through 11.11) + Harbolnas 12.12
		doubleDates := []struct {
			m    time.Month
			d    int
			name string
		}{
			{time.January, 1, "1.1 New Year Double-Date"},
			{time.February, 2, "2.2 Double-Date Sale"},
			{time.March, 3, "3.3 Mega Sale"},
			{time.April, 4, "4.4 Double-Date Sale"},
			{time.May, 5, "5.5 Double-Date Sale"},
			{time.June, 6, "6.6 Mid-Year Sale"},
			{time.July, 7, "7.7 Double-Date Sale"},
			{time.August, 8, "8.8 Double-Date Sale"},
			{time.September, 9, "9.9 Super Shopping Day"},
			{time.October, 10, "10.10 Brands Festival"},
			{time.November, 11, "11.11 Big Sale"},
			{time.December, 12, "Harbolnas 12.12"},
		}
		for _, dd := range doubleDates {
			s := time.Date(y, dd.m, dd.d, 0, 0, 0, 0, time.UTC)
			raw = append(raw, rawEvent{
				id:    "dd-" + s.Format("2006-01-02"),
				name:  dd.name,
				cat:   "double_date",
				start: s, end: s, lead: 10,
				tips: []string{
					"Tease voucher codes & flash sale hours via Reels + Stories.",
					"Prepare fast-reply templates for ongkir, COD, and restock questions.",
				},
			})
		}

		// Hari Kemerdekaan 17 Agustus
		aug17 := time.Date(y, time.August, 17, 0, 0, 0, 0, time.UTC)
		raw = append(raw, rawEvent{
			id:    "kemerdekaan-" + aug17.Format("2006"),
			name:  "Hari Kemerdekaan (17 Agustus)",
			cat:   "national",
			start: aug17, end: aug17, lead: 10,
			tips: []string{
				"Highlight lokal pride / community storytelling & 17% or 45k promo bundles.",
			},
		})
	}

	// Approximate Ramadan & Lebaran windows (2025-2028 lookup)
	ramadanWindows := map[int][4]string{
		2025: {"2025-03-01", "2025-03-30", "2025-03-31", "2025-04-02"},
		2026: {"2026-02-18", "2026-03-19", "2026-03-20", "2026-03-22"},
		2027: {"2027-02-08", "2027-03-09", "2027-03-10", "2027-03-12"},
		2028: {"2028-01-28", "2028-02-26", "2028-02-27", "2028-02-29"},
	}
	for _, y := range []int{year, year + 1} {
		addFixed(y)
		if win, ok := ramadanWindows[y]; ok {
			rs, _ := time.Parse("2006-01-02", win[0])
			re, _ := time.Parse("2006-01-02", win[1])
			ls, _ := time.Parse("2006-01-02", win[2])
			le, _ := time.Parse("2006-01-02", win[3])
			raw = append(raw,
				rawEvent{
					id: "ramadan-" + rs.Format("2006"), name: "Ramadan Campaign Season", cat: "religious",
					start: rs, end: re, lead: 21,
					tips: []string{
						"Launch Sahur & Ngabuburit content pillars early; align KOL briefs 3 weeks ahead.",
						"Anticipate hampers, gifting, and shipping cut-off questions in Community Inbox.",
					},
				},
				rawEvent{
					id: "lebaran-" + ls.Format("2006"), name: "Idul Fitri / Lebaran & THR Peak", cat: "religious",
					start: ls, end: le, lead: 14,
					tips: []string{
						"Communicate last-order shipping dates clearly to prevent delivery complaints.",
						"Capture THR spending wave 10–14 days pre-Lebaran with gifting bundles.",
					},
				},
			)
		}
	}

	seen := map[string]bool{}
	var events []LocalCampaignEvent
	for _, r := range raw {
		if seen[r.id] {
			continue
		}
		seen[r.id] = true
		daysUntil := int(r.start.Sub(today).Hours() / 24)
		daysPastEnd := int(today.Sub(r.end).Hours() / 24)
		if daysPastEnd > 3 || daysUntil > 120 {
			continue
		}
		status := "upcoming"
		if !today.Before(r.start) && !today.After(r.end) {
			status = "active"
		} else if daysUntil > 0 && daysUntil <= r.lead {
			status = "upcoming_soon"
		} else if daysPastEnd > 0 {
			status = "past"
		}
		events = append(events, LocalCampaignEvent{
			ID:              r.id,
			Name:            r.name,
			Category:        r.cat,
			StartDate:       r.start.Format("2006-01-02"),
			EndDate:         r.end.Format("2006-01-02"),
			DaysUntil:       daysUntil,
			Status:          status,
			PlaybookTips:    r.tips,
			RecommendedLead: r.lead,
		})
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].StartDate != events[j].StartDate {
			return events[i].StartDate < events[j].StartDate
		}
		return events[i].ID < events[j].ID
	})
	return events
}
