# Sentiment, Emotion & Aspect Taxonomy Reference

Use these exact string values when writing `annotations.jsonl`. `aggregate_analysis.py` validates every row against these enums.

---

## 1. Tier 1 — Macro Polarity (`polarity`, required)

| Value | Meaning | Example |
| --- | --- | --- |
| `positive` | Clearly favorable, supportive, entertained, or appreciative | `"Best drop this year, already ordered two!"` |
| `negative` | Clearly unfavorable, critical, angry, disappointed, or distrustful | `"Ordered 3 weeks ago and still no tracking number"` |
| `neutral` | Informational, purely factual, or a neutral question/request with no clear positive/negative tone | `"What shade is the model wearing?"` |
| `mixed` | Contains meaningful positive AND negative sentiment in the same comment | `"Love the fabric quality but $120 is way too steep"` |

---

## 2. Tier 2 — Granular Emotion / Intent (`emotion` required, `secondary_emotion` optional)

Choose the **single strongest** `emotion`, and optionally a `secondary_emotion` (or `null`) when a second distinct feeling or intent is present (especially useful for `mixed` polarity).

### Positive Family
- `loved`: Deep affection, strong praise, admiration, loyalty (`"Obsessed with this"`, `"My favorite brand"`, `"Keren banget parah"`)
- `excited`: Anticipation, hype, eagerness for a launch/event (`"Can't wait for Friday!!"`, `"Take my money"`)
- `grateful`: Thanks, appreciation for helpfulness/service/content (`"Thank you for sharing this tutorial!"`)
- `amused`: Laughing, entertained, playful humor (`"The ending took me out 💀😭"`, `"Ngakak banget"`)

### Negative Family
- `frustrated`: Annoyed by friction, bugs, stockouts, shipping, unclear steps (`"Site crashed right at checkout again"`)
- `disappointed`: Let down by expectations, quality drop, price hike, or missing features (`"Expected way more for this price"`)
- `hated`: Strong hostility, disgust, boycott intent, or intense backlash (`"Absolute garbage, unfollowing"`)
- `skeptical`: Doubt, distrust, calling out hype/ads/greenwashing/authenticity (`"Looks heavily filtered tbh"`, `"Is this actually legit?"`)

### Neutral / Actionable Family
- `confused`: Unclear about how something works, what the offer is, where to buy, or contradicting info (`"Wait is this only in-store or online too? Confused"`)
- `curious_purchase_intent`: Actively asking about price, link, sizing, availability, or how to buy (`"How much is this? Link pls"`, `"Spill harga & beli di mana min"`)
- `suggestion_request`: Constructive ideas, feature/product/content requests (`"Please make this in olive green next!"`)
- `informational`: Plain observation, factual answer to another user, or neutral commentary (`"They restock every Tuesday at 10am"`)

---

## 3. Instagram-Native Nuance Rules

1. **Emoji inversion on Reels/IG**:
   - `😭` / `💀` / `⚰️` alongside jokes or praise = `positive` + `amused` (or `loved`), **not** negative.
   - `🤡` directed at the brand/price = `negative` + `skeptical` or `hated`.
   - `🔥` / `🙌` / `❤️` with text = amplifies positive polarity.
2. **Thread inheritance (`parent_text`)**:
   - Short replies (`"Same"`, `"This!!"`, `"+1"`, `"Facts"`, `"Agree"`) inherit the sentiment and aspect of `parent_text`.
   - Counter-replies (`"Actually it's free"`, `"Nah it worked fine for me"`) invert or neutralize the parent's sentiment.
3. **Code-switching & local slang**:
   - Interpret Indonesian, Spanish, Tagalog, Singlish, Gen-Z slang, etc. by real intent (e.g., `"racun banget"` = *tempting to buy* → `positive` + `curious_purchase_intent` or `excited`; `"mahal amat"` = *too expensive* → `negative` + `frustrated`/`disappointed`; `"spill link"` = *share the link* → `neutral` + `curious_purchase_intent`).
4. **Brand replies**:
   - If `--brand-handle` was provided, `prepare_comments.py` tags `is_brand_reply: true`. Brand replies are excluded from audience sentiment totals automatically.

---

## 4. Annotation JSONL Schema

One JSON object per line in `annotations.jsonl`:

```json
{
  "id": "string (must match comment id)",
  "polarity": "positive | negative | neutral | mixed",
  "emotion": "one of the 12 granular emotions above",
  "secondary_emotion": "one of the 12 granular emotions or null",
  "aspects": ["1 to 3 normalized aspect names from Pass 1"],
  "driver": "5-14 word specific reason explaining why the user feels this way",
  "is_question": true,
  "is_risk_flag": false,
  "confidence": 0.85
}
```
