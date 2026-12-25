package inbox

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/indo"
	"github.com/AgiMaulana/discoursa/internal/insights"
	"github.com/AgiMaulana/discoursa/internal/store"
)

// ReplySuggestionRequest configures contextual reply generation for an inbox item.
type ReplySuggestionRequest struct {
	Item          store.InboxItem
	Voice         *store.BrandVoiceProfile
	ApprovedFAQs  []store.LibraryItem
	Templates     []store.ReplyTemplate
	ThreadContext []string
	CustomTerms   []indo.CustomTerm
	ExtraGuidance string
	UseAI         bool
	Anonymize     bool
}

// ReplySuggestion returns one or more editable reply candidates requiring human approval.
type ReplySuggestion struct {
	PrimaryReply     string   `json:"primary_reply"`
	Alternatives     []string `json:"alternatives,omitempty"`
	MatchedFAQTitle  string   `json:"matched_faq_title,omitempty"`
	MatchedTemplate  string   `json:"matched_template,omitempty"`
	Language         string   `json:"language"`
	ToneNote         string   `json:"tone_note"`
	RequiresApproval bool     `json:"requires_approval"`
	UsedAI           bool     `json:"used_ai"`
}

// GenerateReply builds contextual, brand-voice-aligned reply suggestions grounded in approved FAQs
// and saved templates, with a deterministic local fallback when AI is disabled or unavailable.
func GenerateReply(ctx context.Context, client insights.ProviderClient, req ReplySuggestionRequest) (ReplySuggestion, error) {
	ind := indo.AnalyzeComment(req.Item.CommentText, req.CustomTerms)
	lang := "en"
	if ind.DetectedLanguage == "id" || ind.DetectedLanguage == "mixed" || ind.DetectedLanguage == "regional" {
		lang = "id"
	} else if req.Voice != nil && strings.HasPrefix(strings.ToLower(req.Voice.Language), "id") {
		lang = "id"
	}

	matchedFAQ := findBestFAQ(req.Item.CommentText, req.ApprovedFAQs)
	matchedTpl := findBestTemplate(req.Item.Category, lang, req.Templates)

	// Deterministic local fallback if AI is off or unavailable
	if !req.UseAI || client == nil {
		return buildDeterministicReply(req, ind, lang, matchedFAQ, matchedTpl), nil
	}

	commentText := req.Item.CommentText
	if req.Anonymize {
		commentText = strings.ReplaceAll(commentText, "@"+req.Item.Username, "@user")
	}

	voiceBlock := "Tone: warm, concise, helpful, never defensive."
	if req.Voice != nil {
		var parts []string
		if req.Voice.Tone != "" {
			parts = append(parts, "Tone: "+req.Voice.Tone)
		}
		if req.Voice.Guidelines != "" {
			parts = append(parts, "Guidelines: "+req.Voice.Guidelines)
		}
		if len(req.Voice.ProhibitedPhrases) > 0 {
			parts = append(parts, "NEVER use: "+strings.Join(req.Voice.ProhibitedPhrases, ", "))
		}
		if len(parts) > 0 {
			voiceBlock = strings.Join(parts, "\n")
		}
	}

	faqContext := "None"
	if matchedFAQ != nil {
		faqContext = fmt.Sprintf("Approved FAQ [%s]: %s", matchedFAQ.Title, matchedFAQ.SuggestedCopy)
	}
	tplContext := "None"
	if matchedTpl != nil {
		tplContext = fmt.Sprintf("Saved Template [%s]: %s", matchedTpl.Title, matchedTpl.Body)
	}
	threadBlock := "None"
	if len(req.ThreadContext) > 0 {
		threadBlock = strings.Join(req.ThreadContext, "\n")
	}

	sys := `You are a social media community manager drafting Instagram comment replies for human approval. Match the commenter's language (Bahasa Indonesia or English), stay grounded in approved FAQs, acknowledge sarcasm or complaints empathetically without being defensive, and NEVER invent prices, policies, or medical claims. Return ONLY valid JSON.`
	user := fmt.Sprintf(`Draft a reply for this comment:
Category: %s (Sarcasm detected: %v, Marketplace: %s)
Comment: %q
Language to reply in: %s
%s
%s
%s
Prior conversation context:
%s
Extra guidance: %s

Return JSON:
{
  "primary_reply": "Concise, ready-to-approve reply",
  "alternatives": ["Shorter warm variant", "Detailed helpful variant"],
  "tone_note": "1-line rationale"
}`, req.Item.Category, req.Item.IsSarcasm, req.Item.MarketplaceChannel, commentText, lang, voiceBlock, faqContext, tplContext, threadBlock, req.ExtraGuidance)

	raw, err := client.CompleteJSON(ctx, sys, user)
	if err != nil {
		// Graceful fallback to deterministic suggestion
		fallback := buildDeterministicReply(req, ind, lang, matchedFAQ, matchedTpl)
		fallback.ToneNote = fmt.Sprintf("Local fallback used (AI error: %v)", err)
		return fallback, nil
	}

	var parsed struct {
		PrimaryReply string   `json:"primary_reply"`
		Alternatives []string `json:"alternatives"`
		ToneNote     string   `json:"tone_note"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &parsed); err != nil || strings.TrimSpace(parsed.PrimaryReply) == "" {
		return buildDeterministicReply(req, ind, lang, matchedFAQ, matchedTpl), nil
	}

	sug := ReplySuggestion{
		PrimaryReply:     strings.TrimSpace(parsed.PrimaryReply),
		Alternatives:     parsed.Alternatives,
		Language:         lang,
		ToneNote:         strings.TrimSpace(parsed.ToneNote),
		RequiresApproval: true,
		UsedAI:           true,
	}
	if matchedFAQ != nil {
		sug.MatchedFAQTitle = matchedFAQ.Title
	}
	if matchedTpl != nil {
		sug.MatchedTemplate = matchedTpl.Title
	}
	return sug, nil
}

func buildDeterministicReply(
	req ReplySuggestionRequest,
	ind indo.CommentAnalysis,
	lang string,
	faq *store.LibraryItem,
	tpl *store.ReplyTemplate,
) ReplySuggestion {
	handle := strings.TrimPrefix(strings.TrimSpace(req.Item.Username), "@")
	salutationID := "Halo kak!"
	salutationEN := "Hi there!"
	if handle != "" {
		salutationID = fmt.Sprintf("Halo kak @%s!", handle)
		salutationEN = fmt.Sprintf("Hi @%s!", handle)
	}

	var primary string
	var alts []string

	if faq != nil && strings.TrimSpace(faq.SuggestedCopy) != "" {
		if lang == "id" {
			primary = fmt.Sprintf("%s %s", salutationID, strings.TrimSpace(faq.SuggestedCopy))
		} else {
			primary = fmt.Sprintf("%s %s", salutationEN, strings.TrimSpace(faq.SuggestedCopy))
		}
	} else if tpl != nil && strings.TrimSpace(tpl.Body) != "" {
		primary = strings.ReplaceAll(tpl.Body, "{username}", "@"+handle)
	} else if lang == "id" {
		switch req.Item.Category {
		case "reputation_risk", "complaint":
			primary = fmt.Sprintf("%s Mohon maaf banget atas ketidaknyamanannya 🙏 Boleh DM nomor pesanan atau detail kendalanya supaya tim kami bisa bantu selesaikan segera ya kak.", salutationID)
			alts = []string{
				fmt.Sprintf("%s Maaf banget kak pengalaman ini terjadi. Kami sudah catat dan siap bantu cek langsung via DM ya kak 🙏", salutationID),
			}
		case "buying_intent":
			ch := req.Item.MarketplaceChannel
			if ch == "" {
				ch = "official store kami (link di bio)"
			}
			primary = fmt.Sprintf("%s Terima kasih sudah tertarik! Produknya tersedia di %s ya kak. Kalau mau rekomendasi varian/size yang cocok, balas di sini atau DM kami ya ✨", salutationID, ch)
			alts = []string{
				fmt.Sprintf("%s Ready kak! Langsung cek %s ya, atau DM kami kalau butuh bantuan pilih varian.", salutationID, ch),
			}
		case "testimonial":
			primary = fmt.Sprintf("%s Terima kasih banyak feedback positifnya kak! Senang banget dengar produknya cocok 💛 Boleh kami izin share testimoninya di Story/feed kami?", salutationID)
			alts = []string{
				fmt.Sprintf("%s Makasih banyak kak! Bikin semangat tim kami banget 💛", salutationID),
			}
		default:
			primary = fmt.Sprintf("%s Terima kasih sudah bertanya! Boleh info detail produk atau varian yang ditanyakan biar kami bantu jelaskan lengkap ya kak 😊", salutationID)
		}
	} else {
		switch req.Item.Category {
		case "reputation_risk", "complaint":
			primary = fmt.Sprintf("%s We're really sorry about this experience. Could you DM us your order number so our support team can resolve this for you right away?", salutationEN)
			alts = []string{
				fmt.Sprintf("%s So sorry this happened — please send us a quick DM with your order details and we'll make it right.", salutationEN),
			}
		case "buying_intent":
			primary = fmt.Sprintf("%s Thanks for your interest! You can find this via the link in our bio — let us know if you'd like help picking the right size or option.", salutationEN)
			alts = []string{
				fmt.Sprintf("%s It's in stock! Check the link in our bio or DM us if you'd like the direct product link.", salutationEN),
			}
		case "testimonial":
			primary = fmt.Sprintf("%s Thank you so much for sharing this! We're thrilled you love it. Would you mind if we reshare your kind words with credit?", salutationEN)
		default:
			primary = fmt.Sprintf("%s Great question! Let us know which product or detail you're looking into and we'll share the exact info right away.", salutationEN)
		}
	}

	if req.Voice != nil && len(req.Voice.ProhibitedPhrases) > 0 {
		for _, bad := range req.Voice.ProhibitedPhrases {
			bad = strings.TrimSpace(bad)
			if bad != "" {
				primary = strings.ReplaceAll(primary, bad, "")
			}
		}
	}

	tone := fmt.Sprintf("Deterministic %s reply aligned with category '%s'", strings.ToUpper(lang), req.Item.Category)
	if ind.IsSarcasm {
		tone += " (sarcasm detected — empathetic de-escalation applied)"
	}

	sug := ReplySuggestion{
		PrimaryReply:     strings.TrimSpace(primary),
		Alternatives:     alts,
		Language:         lang,
		ToneNote:         tone,
		RequiresApproval: true,
		UsedAI:           false,
	}
	if faq != nil {
		sug.MatchedFAQTitle = faq.Title
	}
	if tpl != nil {
		sug.MatchedTemplate = tpl.Title
	}
	return sug
}

func findBestFAQ(commentText string, faqs []store.LibraryItem) *store.LibraryItem {
	words := tokenize(commentText)
	if len(words) == 0 {
		return nil
	}
	var best *store.LibraryItem
	bestScore := 0
	for i := range faqs {
		f := &faqs[i]
		if !strings.EqualFold(f.Kind, "faq") {
			continue
		}
		if f.ApprovalStatus != "" && !strings.EqualFold(f.ApprovalStatus, "approved") {
			continue
		}
		hay := strings.ToLower(f.Title + " " + f.QuestionOrQuote + " " + strings.Join(f.Tags, " "))
		score := 0
		for w := range words {
			if strings.Contains(hay, w) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			best = f
		}
	}
	if bestScore == 0 {
		return nil
	}
	return best
}

func findBestTemplate(category, lang string, tpls []store.ReplyTemplate) *store.ReplyTemplate {
	var best *store.ReplyTemplate
	for i := range tpls {
		t := &tpls[i]
		if strings.EqualFold(t.Category, category) && strings.EqualFold(t.Language, lang) {
			return t
		}
		if strings.EqualFold(t.Category, category) && best == nil {
			best = t
		}
	}
	return best
}

func tokenize(s string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range strings.Fields(strings.ToLower(s)) {
		clean := strings.Trim(raw, ".,?!\"'()[]@#")
		if len(clean) >= 3 {
			out[clean] = true
		}
	}
	return out
}

// DefaultReplyTemplates returns starter Indonesian & English templates for Community Inbox onboarding.
func DefaultReplyTemplates(workspaceID string) []store.ReplyTemplate {
	return []store.ReplyTemplate{
		{
			WorkspaceID: workspaceID,
			Title:       "Marketplace Checkout Link (ID)",
			Category:    "buying_intent",
			Language:    "id",
			Shortcut:    "/beli",
			Body:        "Halo kak {username}! Produk ready di Shopee, Tokopedia, dan TikTok Shop official kami ya (link di bio). Chat kami kalau butuh rekomendasi varian ✨",
			Tags:        []string{"shopee", "tiktok", "intent"},
		},
		{
			WorkspaceID: workspaceID,
			Title:       "Complaint De-escalation & DM (ID)",
			Category:    "complaint",
			Language:    "id",
			Shortcut:    "/maaf",
			Body:        "Halo kak {username}, mohon maaf banget atas ketidaknyamanannya 🙏 Boleh DM nomor pesanan & foto kendalanya biar tim kami bantu bereskan hari ini ya kak.",
			Tags:        []string{"support", "complaint"},
		},
		{
			WorkspaceID: workspaceID,
			Title:       "UGC Permission Request (ID)",
			Category:    "testimonial",
			Language:    "id",
			Shortcut:    "/ugc",
			Body:        "Terima kasih banyak kak {username} 💛 Senang banget produknya cocok! Boleh kami izin repost testimoni kakak di IG Story/feed dengan tag akun kakak?",
			Tags:        []string{"ugc", "testimonial"},
		},
		{
			WorkspaceID: workspaceID,
			Title:       "Shipping & Ongkir FAQ (ID)",
			Category:    "question",
			Language:    "id",
			Shortcut:    "/ongkir",
			Body:        "Halo kak {username}! Pengiriman dari Jakarta setiap hari kerja, tersedia voucher gratis ongkir di official store kami ya kak 📦",
			Tags:        []string{"shipping", "ongkir"},
		},
	}
}
