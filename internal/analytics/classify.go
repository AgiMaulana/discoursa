package analytics

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/models"
)

const (
	MetricVersion     = "v2"
	ClassifierVersion = "v2-indo"
)

var (
	mentionRe  = regexp.MustCompile(`@([A-Za-z0-9._]+)`)
	questionRe = regexp.MustCompile(`(?i)(\?|\b(how much|price|cost|where to buy|link|available|restock|in stock|shipping|deliver|size|sizing|berapa|harga|beli di mana|beli dimana|spill|kapan|ready|stock|stok|ongkir|cara beli|cara pesan|kepo|cod)\b)`)
	intentRe   = regexp.MustCompile(`(?i)\b(price|how much|where to buy|link|restock|in stock|shipping|size|sizing|order|checkout|buy|available|harga|berapa|beli|spill|ongkir|ready|stok|pesan|po|mau beli|pengen beli|linknya|keranjang kuning|keranjang oren|toko oren|toko ijo|shopee|tokopedia|tokped|tiktok shop|racun|keracunan|auto co|langsung co|gercep|kapan restock|bundling|flash sale|cod)\b`)
	riskRe     = regexp.MustCompile(`(?i)\b(scam|fake|refund|broken|damaged|cancel|never arrived|worst|disappointed|terrible|fraud|complaint|missing|penipu|rusak|kecewa|barang belum|balikin|komplain|palsu|boycott|boikot|zonk|boncos|abal|overclaim|slowres|ghosting|bocor|pecah|iritasi|breakout|expired|basi|jelek parah|pelayanan parah|lama parah|rusak parah)\b`)
	praiseRe   = regexp.MustCompile(`(?i)\b(love|amazing|awesome|great|best|favorite|favourite|recommend|recommended|thank you|thanks|bagus|keren|mantap|mantul|gokil|nampol|sat set|apik|alus|geulis|endul|suka banget|favorit|rekomen|worth it|juara|terbaik|enak banget|cantik banget|glowing|cocok banget)\b`)
	spamRes    = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(dm|send)\s+(it\s+)?(on|to)\s+@`),
		regexp.MustCompile(`(?i)\bpromote\s+(it|this|your)\s+(on|with)\b`),
		regexp.MustCompile(`(?i)\bcheck\s+(my|our)\s+(bio|profile|page)\b`),
		regexp.MustCompile(`(?i)\bfree\s+(followers|likes|crypto|gift\s*card)\b`),
	}
	multiSpaceRe = regexp.MustCompile(`\s+`)
)

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func pct(part, total int) float64 {
	if total <= 0 {
		return 0
	}
	return round1((float64(part) / float64(total)) * 100)
}

func hasAlphaNum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// NormalizeHandle cleans an Instagram handle to lowercase without leading @.
func NormalizeHandle(h string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "@")))
}

// ClassifyNoise applies the shared v1 noise taxonomy (empty, spam, emoji_only, tag_only).
func ClassifyNoise(text string) (bool, string) {
	t := strings.TrimSpace(text)
	if t == "" {
		return true, "empty"
	}
	for _, re := range spamRes {
		if re.MatchString(t) {
			return true, "spam"
		}
	}
	if !hasAlphaNum(t) {
		return true, "emoji_only"
	}
	withoutMentions := strings.TrimSpace(mentionRe.ReplaceAllString(t, " "))
	if !hasAlphaNum(withoutMentions) {
		return true, "tag_only"
	}
	return false, ""
}

// IsQuestion reports whether a non-noise comment asks a question.
func IsQuestion(text string) bool {
	if isNoise, _ := ClassifyNoise(text); isNoise {
		return false
	}
	return questionRe.MatchString(text)
}

// IsPurchaseIntent reports whether a non-noise comment signals buying/pricing/stock intent.
func IsPurchaseIntent(text string) bool {
	if isNoise, _ := ClassifyNoise(text); isNoise {
		return false
	}
	return intentRe.MatchString(text)
}

// IsRisk reports whether a non-noise comment contains risk/support/complaint language or sarcastic failure.
func IsRisk(text string) bool {
	if isNoise, _ := ClassifyNoise(text); isNoise {
		return false
	}
	if riskRe.MatchString(text) {
		return true
	}
	res := indo.AnalyzeComment(text, nil)
	return res.IsSarcasm || res.ComplaintBoost
}

// IsSupportivePraise reports whether a non-noise comment expresses clear positive endorsement (excluding sarcasm).
func IsSupportivePraise(text string) bool {
	if isNoise, _ := ClassifyNoise(text); isNoise {
		return false
	}
	if IsRisk(text) {
		return false
	}
	return praiseRe.MatchString(text)
}

// DuplicateSignal highlights repeated normalized comment text in a dataset (informational only).
type DuplicateSignal struct {
	NormalizedText string   `json:"normalized_text"`
	SampleText     string   `json:"sample_text"`
	Count          int      `json:"count"`
	UniqueUsers    int      `json:"unique_users"`
	CommentIDs     []string `json:"comment_ids"`
}

func normalizeCommentText(text string) string {
	s := strings.ToLower(strings.TrimSpace(text))
	s = multiSpaceRe.ReplaceAllString(s, " ")
	return s
}

// DetectDuplicates finds normalized non-noise comment texts appearing >= 2 times.
func DetectDuplicates(comments []models.Comment, limit int) []DuplicateSignal {
	type bucket struct {
		sample string
		ids    []string
		users  map[string]struct{}
	}
	buckets := make(map[string]*bucket)
	for _, c := range comments {
		if isNoise, _ := ClassifyNoise(c.Text); isNoise {
			continue
		}
		norm := normalizeCommentText(c.Text)
		if len(norm) < 4 {
			continue
		}
		b, ok := buckets[norm]
		if !ok {
			b = &bucket{sample: strings.TrimSpace(c.Text), users: map[string]struct{}{}}
			buckets[norm] = b
		}
		b.ids = append(b.ids, c.ID)
		if h := NormalizeHandle(c.Username); h != "" {
			b.users[h] = struct{}{}
		}
	}
	var out []DuplicateSignal
	for norm, b := range buckets {
		if len(b.ids) < 2 {
			continue
		}
		out = append(out, DuplicateSignal{
			NormalizedText: norm,
			SampleText:     b.sample,
			Count:          len(b.ids),
			UniqueUsers:    len(b.users),
			CommentIDs:     b.ids,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].NormalizedText < out[j].NormalizedText
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
