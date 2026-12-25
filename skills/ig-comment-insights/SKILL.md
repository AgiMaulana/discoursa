---
name: ig-comment-insights
description: Analyze Instagram comments exported by IG Comments Scraper (.xlsx, .csv, .json, .jsonl) using two-tier sentiment analysis (macro polarity + granular emotions like loved, hated, confused, frustrated, excited) and aspect-based sentiment analysis (ABSA). Produces exact unweighted and like-weighted metrics, verbatim quote citations, unanswered question lists, enriched CSV/JSONL exports, and a marketing-ready insights report. Use whenever the user asks to analyze Instagram comments, run sentiment or aspect analysis on a scraped post/Reel, find what audiences love/hate/are confused about, or turn a comment export into a marketing report.
---

# Instagram Comment Insights Skill

Turn raw Instagram comment exports from **IG Comments Scraper** (`.xlsx`, `.csv`, `.json`, `.jsonl`) into structured, evidence-backed marketing intelligence:

1. **Two-tier sentiment analysis**: Macro polarity (`positive`, `negative`, `neutral`, `mixed`) + granular emotion/intent (`loved`, `excited`, `grateful`, `amused`, `frustrated`, `disappointed`, `hated`, `skeptical`, `confused`, `curious_purchase_intent`, `suggestion_request`, `informational`).
2. **Aspect-Based Sentiment Analysis (ABSA)**: Discovers 5–10 post-specific aspects and maps *what specifically makes users love, hate, feel frustrated, feel confused, or want to buy*.
3. **Deterministic math**: Uses bundled Python scripts (standard library only — zero pip installs) for noise triage, thread linking, exact volume + like-weighted (`1 + like_count`) aggregation, and enriched spreadsheet export.

Read [references/taxonomy.md](references/taxonomy.md) before classifying comments so emotion labels, Instagram slang/emoji rules, and JSONL schema are strictly consistent.

---

## Workflow

### Step 1: Prepare & Triage the Export

Run `scripts/prepare_comments.py` against the user's exported file. It parses `.xlsx`, `.csv`, `.json`, or `.jsonl`, flags low-signal noise (`emoji_only`, `tag_only`, `duplicate_spam`), links replies to their parent comment via `parent_id`, detects unanswered question candidates, and splits substantive comments into manageable JSONL batches.

```bash
python3 skills/ig-comment-insights/scripts/prepare_comments.py \
  --input <path/to/export.xlsx|csv|json|jsonl> \
  --out-dir <working_dir> \
  [--brand-handle @yourbrand] \
  [--batch-size 80] \
  [--max-substantive 0] \
  [--anonymize]
```

**Options:**
- `--brand-handle`: Marks comments/replies from the brand account and identifies top-liked questions that have no brand reply yet.
- `--batch-size`: Comments per batch file (default `80`).
- `--max-substantive`: If the scrape is huge (e.g., 3,000+ comments) and the user wants a fast turnaround, set `--max-substantive 500` to run stratified sampling (keeps all verified comments, top-liked comments, and a representative random sample of the rest, recording exact sample metadata). Leave `0` to analyze every substantive comment.
- `--anonymize`: Replaces `@username` and `full_name` with stable pseudonyms (`user_001`, etc.) for external client decks.

Inspect `<working_dir>/prep_summary.json` before moving to Step 2.

---

### Step 2: Pass 1 — Aspect Discovery

Before tagging individual comments, read the first 1–2 batch files (and the top-liked comments in `prep_summary.json`) to define **5 to 10 mutually exclusive, plain-English aspects** tailored to the post/campaign.

Good aspect examples:
- Product launch: `Pricing & Value`, `Product Quality`, `Design & Visuals`, `Availability & Stock`, `Shipping & Delivery`, `Customer Service`, `Brand Trust`
- Reel / Creator campaign: `Creative & Storytelling`, `Talent / Host`, `Audio & Editing`, `Product Relevance`, `Call-to-Action Clarity`, `Relatability`

Keep aspect names short, consistent, and Title Case. Reuse the exact same aspect names across all batches in Step 3.

---

### Step 3: Pass 2 — Classify Comments into `annotations.jsonl`

Process every `<working_dir>/batches/batch_XXX.jsonl` file and write one JSON object per substantive comment to `<working_dir>/annotations.jsonl`.

Each line in `annotations.jsonl` **must** follow this exact schema:

```json
{
  "id": "180123456789",
  "polarity": "mixed",
  "emotion": "frustrated",
  "secondary_emotion": "loved",
  "aspects": ["Pricing & Value", "Design & Visuals"],
  "driver": "Loves the new colorway but feels the launch price is too steep",
  "is_question": false,
  "is_risk_flag": false,
  "confidence": 0.9
}
```

**Classification rules (details in [references/taxonomy.md](references/taxonomy.md)):**
- **Use parent context**: If `parent_text` is present on a reply, interpret the reply in light of its parent (e.g., `"Same!! 😭"` replying to `"Mine arrived broken"` is `negative` / `frustrated`, not `positive`).
- **Handle Instagram slang & emojis accurately**: `😭`, `💀`, `🔥` on Reels are frequently positive (`amused` / `loved` / `excited`). Sarcasm and code-switching (e.g., English + Indonesian/local slang) must be scored by *intended meaning*, not literal keywords.
- **Use `mixed` when appropriate**: Do not force `"Love the packaging, hate the price"` into pure positive or pure negative—mark `polarity: "mixed"`, list both aspects, and capture the nuance in `driver`.
- **Keep `driver` concise & specific**: 5–14 words explaining *why* the user feels that way (this powers the "what makes users love / hate / feel confused" breakdown).
- **Flag `is_risk_flag: true`** only for PR/safety/legal/boycott/scam-accusation signals that need immediate escalation.

---

### Step 4: Aggregate Deterministically & Export

Run `scripts/aggregate_analysis.py` to validate every annotation, compute exact **unweighted (volume)** and **like-weighted (`1 + like_count`)** metrics, export enriched spreadsheets, and generate a verified Markdown draft:

```bash
python3 skills/ig-comment-insights/scripts/aggregate_analysis.py \
  --prep-dir <working_dir> \
  --annotations <working_dir>/annotations.jsonl \
  --out-dir <output_dir>
```

This produces:
- `<output_dir>/summary_stats.json` — Exact validated metrics (polarity, emotions, aspect × polarity, aspect × emotion, verified voices, unanswered questions, risk flags).
- `<output_dir>/report_draft.md` — Verified Markdown scaffold with exact counts, percentages, like-weighted shares, and verbatim quote citations.
- `<output_dir>/enriched_comments.csv` — UTF-8 BOM CSV (Excel/Sheets-ready) preserving all original scraper columns plus `is_noise`, `noise_reason`, `polarity`, `emotion`, `secondary_emotion`, `aspects`, `driver`, `is_question`, `is_risk_flag`, `confidence`.
- `<output_dir>/enriched_comments.jsonl` — Machine-readable enriched dataset.

If `aggregate_analysis.py` reports any invalid labels or missing comment IDs, fix them in `annotations.jsonl` and re-run before writing the final report.

---

### Step 5: Deliver the Marketing Insights Report

Using `<output_dir>/report_draft.md` and `<output_dir>/summary_stats.json` as your single source of truth (never alter or eyeball numbers), produce the final `<output_dir>/insights_report.md` (and summarize the top findings for the user):

1. **Executive Summary** — 3–5 crisp bullets covering overall sentiment health, the #1 praise driver, the #1 friction/confusion driver, and any gap between raw comment volume and like-weighted agreement.
2. **Macro Polarity & Granular Emotion Breakdown** — Present both **Volume (%)** and **Like-Weighted (%)** tables from `report_draft.md`.
3. **Aspect-Based Driver Analysis (What Makes Users Love, Hate, or Feel Confused)** — For each top aspect, synthesize the `driver` themes grouped by emotion (`loved`/`excited`, `frustrated`/`hated`/`disappointed`, `confused`, `curious_purchase_intent`) with verbatim quote citations (`@username`, `like_count`, `[Verified]` badge if applicable).
4. **Top Unanswered Questions & Purchase Intent** — Group recurring questions into a ready-to-use FAQ / pinned-comment draft for the social media team.
5. **Verified & High-Impact Voices** — Highlight notable verified accounts and top-liked comments.
6. **PR / Risk Flags** — Call out any `is_risk_flag` items (or explicitly state `"None detected"`).
7. **Recommended Actions by Team**:
   - **Community / Social Team**: replies to prioritize, pinned comment copy, DM/FAQ templates.
   - **Content / Creative Team**: hooks/angles that resonated, clarity gaps in captions/videos.
   - **Product / Ops Team**: pricing, stock, sizing, or UX feedback backed by comment volume & likes.
