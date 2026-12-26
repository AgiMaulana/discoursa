# Discoursa

A fast, lightweight, local-first **social media marketing intelligence suite** — multi-source comment & review collector, community inbox, campaign triage workbench, and AI sentiment analyzer — distributed as both a **native Desktop GUI** (for marketing & social media teams) and a **single-binary CLI** (for engineers & automation), written in Go.

**[Explore the GitHub Page &amp; 6-Screen Interactive Showcase &rarr;](https://agimaulana.cv/discoursa/)**

![Discoursa — Multi-post campaign workspace, 1,000 comments KPI strip, Campaign Comparison table, and quick triage filters](docs/assets/screenshots/01-campaign-workspace.jpg)

## Highlights

- **Local-First & Safe**: Everything runs directly on your machine using your own IP. Your Instagram password is never entered into or stored by this app.
- **Multi-Post Campaign Workbench**: Queue multiple `/p/`, `/reel/`, or `/tv/` links in one campaign, compare average likes, questions %, and noise % per post, filter by **Top Liked**, **Questions**, **Buying Intent**, **Risk / Support**, **Verified**, or **Replies**, and track local run history with snapshot diffs.
- **Engagement Velocity & Audience Insights**: Inspect interactive Engagement Velocity timelines, top keywords, hashtags & `@mentions`, top commenters, brand `@handle` reply gaps, auditable Giveaway Picker draws, and Quote Cards.
- **1-Click Local AI Insights (ACP / Ollama / BYOK)**: Connect an already-installed AI coding agent via **Agent Client Protocol (ACP)** (`Antigravity`, `OpenCode`, `Kiro`, `Command Code` — no API key needed), local **Ollama**, or OpenAI / Anthropic / Gemini keys. Includes optional `@handle` anonymization, raw vs. like-weighted sentiment, 12 granular emotions/intents, Aspect-Based Drivers (ABSA), and PR / Risk Escalations.
- **Easy Authentication**:
  - **Sign in with Browser** (`discoursa login` / GUI button): Opens `instagram.com` in your already-installed Chrome, Edge, Brave, or Arc browser via CDP, captures your session cookies once login completes (including 2FA / passkeys), and saves them locally with `0600` permissions.
  - **Manual Session Input**: Supports `IG_SESSION_ID` + optional `IG_CSRF_TOKEN` via environment variables, `discoursa login --manual`, or the GUI's Manual Session form (auto-fetches `csrftoken` if omitted).
- **Dual-Engine Architecture**:
  - **Fast Async API Engine (`--engine api`)**: Cursor pagination, jitter, exponential backoff on HTTP 429/5xx, and concurrent reply thread fetching (`--include-replies`).
  - **System Browser CDP Engine (`--engine browser`)**: Intercepts live GraphQL (`xdt_*` / `edge_*`) and REST JSON responses using your installed Chromium browser—zero bundled Chromium or Node.js driver.
  - **Auto Mode (`--engine auto`, default)**: Uses the fast API engine first and falls back to browser interception if needed.
- **Multi-Format Export**: Styled **Excel (`.xlsx`)** (with `Comments` + `Summary` sheets), **CSV** (UTF-8 BOM), **JSON**, and **JSONL**, plus full AI Report Bundles (`.xlsx` + `.md` + `summary_stats.json`).

## Screenshots

| Campaign Insights &amp; Engagement Velocity | 1-Click Local AI via ACP (No API Key) |
| --- | --- |
| ![Campaign Insights — Engagement Velocity bar chart, top keywords, mentions, and top commenters](docs/assets/screenshots/03-campaign-insights-velocity.jpg) | ![AI Comment Insights — 1-click ACP agent attach for Antigravity, OpenCode, Kiro, with handle anonymization](docs/assets/screenshots/04-ai-acp-connect.jpg) |

### AI Insights Report — Macro Sentiment, Granular Emotions &amp; Aspect-Based Drivers

![AI Insights Report — Raw volume vs. like-weighted agreement, 11 granular emotions and intents, and Aspect-Based Drivers](docs/assets/screenshots/05-ai-sentiment-absa.png)

> See all **6 workbench views** (including **Buying Intent Triage** and **Executive Summary &amp; PR Risk Escalations**) in the interactive showcase on the [GitHub Page](https://agimaulana.cv/discoursa/).

---

## Installation

### Homebrew (macOS & Linux — Recommended)

```bash
brew tap AgiMaulana/discoursa
brew trust --tap agimaulana/discoursa

# CLI (macOS & Linux)
brew install AgiMaulana/discoursa/discoursa

# Desktop GUI (macOS)
brew install --cask AgiMaulana/discoursa/discoursa

# Upgrade an existing install
brew update
brew upgrade AgiMaulana/discoursa/discoursa
brew upgrade --cask AgiMaulana/discoursa/discoursa
```

> **Note:** `brew trust` is needed once because this is a third-party tap. The macOS desktop app is ad-hoc signed without Apple notarization, so the cask clears `com.apple.quarantine` automatically during install. See [AgiMaulana/homebrew-discoursa](https://github.com/AgiMaulana/homebrew-discoursa) for details.

### Manual Download (GitHub Releases)

Download the latest **CLI binary** or **Desktop GUI** (`.zip` / `.tar.gz`) from [GitHub Releases](https://github.com/AgiMaulana/discoursa/releases).

On macOS, if you download the Desktop GUI manually, clear Gatekeeper quarantine once after moving the app to `/Applications`:

```bash
xattr -dr com.apple.quarantine "/Applications/Discoursa.app"
```

### Build from Source

Requires **Go 1.24+** (and **Wails v2** for the desktop GUI):

```bash
# Build CLI binary (~12 MB)
go build -ldflags="-s -w" -o discoursa ./cmd/discoursa

# Build Desktop GUI (macOS .app / Windows .exe / Linux binary; add -tags webkit2_41 on Linux)
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd gui && wails build -s
```

---

## Quick Start (CLI)

### 1. Authenticate

```bash
# Option A: Sign in via your installed Chrome / Edge / Brave / Arc
discoursa login

# Option B: Enter IG_SESSION_ID manually (headless / SSH)
discoursa login --manual

# Option C: Environment variables (CI / cloud)
export IG_SESSION_ID="your_instagram_sessionid_cookie"
export IG_CSRF_TOKEN="your_csrftoken_cookie" # optional

# Check session status (and verify live against Instagram)
discoursa status --verify
```

### 2. Scrape Comments

```bash
# Fast API scrape to Excel
discoursa scrape https://www.instagram.com/p/CBHH2KjI6BW/ \
  --engine api \
  --limit 500 \
  --output output/comments.xlsx

# Scrape a Reel with nested replies and export Excel + CSV + JSON
discoursa scrape https://www.instagram.com/reel/CBHH2KjI6BW/ \
  --limit 1000 \
  --include-replies \
  --formats xlsx,csv,json \
  --output output/post_comments

# Unlimited comments with NDJSON progress for scripting
discoursa scrape CBHH2KjI6BW --limit 0 --json
```

---

## CLI Reference (`discoursa scrape`)

| Flag | Default | Description |
| --- | --- | --- |
| `-l, --limit` | `100` | Maximum comments to collect (`0` = unlimited) |
| `-o, --output` | `output/comments.xlsx` | Output file path (extension infers format) |
| `-f, --formats` | *(inferred)* | Comma-separated export formats: `xlsx,csv,json,jsonl` |
| `--include-replies` | `false` | Fetch threaded child replies concurrently |
| `--engine` | `auto` | `auto` (API → Browser fallback), `api`, or `browser` |
| `--session` | *(OS config dir)* | Path to saved session JSON file |
| `--headed` | `false` | Show browser window in `browser` mode |
| `--delay-min` / `--delay-max` | `0.6` / `1.4` | Jitter delay range (seconds) between pages |
| `--concurrency` | `3` | Concurrent reply thread fetches in API mode |
| `--proxy` | *(none)* | Optional HTTP/SOCKS5 proxy URL |
| `--json` | `false` | Emit NDJSON progress and final result to stdout |

---

## AI Comment Insights Skill (Sentiment & Aspect Analysis)

This repository includes a portable Agent Skill at [`skills/ig-comment-insights/`](skills/ig-comment-insights/SKILL.md) for AI coding/research agents (Antigravity, Claude Code, Cursor, Codex, etc.) to analyze any `.xlsx`, `.csv`, `.json`, or `.jsonl` comment export:

- **Two-Tier Sentiment Analysis**: Macro polarity (`positive`, `negative`, `neutral`, `mixed`) + 12 granular emotions/intents (`loved`, `excited`, `grateful`, `amused`, `frustrated`, `disappointed`, `hated`, `skeptical`, `confused`, `curious_purchase_intent`, `suggestion_request`, `informational`).
- **Aspect-Based Sentiment Analysis (ABSA)**: Automatically discovers post-specific aspects and maps *what specifically makes users love, hate, feel frustrated, or feel confused*, grounded in verbatim quotes.
- **Deterministic Local Scripts** (Python 3.9+ stdlib only — zero pip dependencies):
  - `prepare_comments.py` — Parses `.xlsx`/`.csv`/`.json`/`.jsonl`, filters emoji/tag/spam noise, links replies to parent comments, tracks brand reply gaps (`--brand-handle`), supports stratified sampling and `--anonymize`.
  - `aggregate_analysis.py` — Validates tags, computes exact unweighted + like-weighted (`1 + like_count`) metrics, and exports an Excel-ready `enriched_comments.csv`, `enriched_comments.jsonl`, `summary_stats.json`, and `report_draft.md`.

```bash
# Run skill script tests
python3 -m unittest -v skills/ig-comment-insights/scripts/test_scripts.py
```

---

## Local-First Social Media Marketing Intelligence Suite (v3.1 – v4.0)

The desktop app includes dedicated sidebar workspaces backed by a local transactional SQLite store (`toolkit.db`, schema v2) with idempotent migration from legacy history/triage files:

| Workspace | Capabilities |
| - | - |
| **Dashboard (v4.0)** | Unified morning command center combining Community Inbox priorities, Daily Marketing Brief (copyable Markdown), Trend Radar movers, Purchase Barriers, Customer Journey snapshot, cross-platform coverage, and the Indonesian Campaign Calendar. |
| **Inbox (v3.6)** | Community Management Center with morning priorities (complaints, potential customers, unanswered questions, testimonials, reputation risks), SLA deadlines & overdue tracking, assignments, internal notes, snoozing, **AI Reply Assistant** grounded in Brand Voice & approved FAQs, saved response templates, **human approval gate before publishing**, open original Instagram link, and response-time analytics. |
| **Intelligence (v3.7)** | **7 evidence-backed Marketing Intelligence tools** (Purchase Barrier Analyzer, Unmet Demand Finder, Competitor Switching Signals, Pricing Perception, Brand Association Map, Customer Journey Analysis, Campaign Message Recall), **Trend Radar**, **Audience Persona Builder**, and **Indonesian Market Intelligence** (Bahasa Indonesia & regional slang dictionary, mixed-language sentiment, context-aware sarcasm detection, Shopee/Tokopedia/TikTok Shop/WhatsApp marketplace intent, and Ramadan/Lebaran/Harbolnas/Double-Date/Payday calendar). |
| **Collect** | Single-post and batch scraping with best-effort public metadata, **cross-platform validated imports** (Instagram, TikTok, YouTube, Shopee/Tokopedia reviews, WhatsApp/Generic `.xlsx`/`.csv`/`.json`/`.jsonl`) & business metrics imports, filters, triage, quote cards, giveaway picker. |
| **Audience** | ID-first commenter resolution with safe handle fallback, pairwise audience overlap (Jaccard & drill-down), returning commenter tracking, advocate discovery, baseline creator comparison, and XLSX/CSV exports. |
| **Content (v3.8)** | Content Strategy Studio with evidence-linked opportunities, **Content Gap Analysis**, **1→4 Content Repurposing** (Reel + Carousel + Story + Caption), **Editorial Calendar** (drag-and-drop approval stages & auto-populate from gaps), **Creative Performance Lab** (hooks, CTAs, storytelling styles, creative angles & **Creative Fatigue Detection**), **UGC Management** (auto-discovery, permission status, usage rights, publishing status), Brand Voice, FAQ/testimonial library, leads pipeline, and product feedback tracker. |
| **Campaigns (v3.9)** | Creator & competitor registries, KOL cost efficiency (Cost/Meaningful, Cost/Buying-Intent, ROAS), **KOL Fraud / Authenticity Indicators** for human review, incremental reach estimates, creator–brand message alignment, **KOL Shortlist & Sponsored Disclosure Checklist**, **Budget Allocation Simulator**, post-campaign **Renewal Recommendations**, and **Campaign Experiment Tracker** (A/B hypotheses, live lift/confidence evaluation, and lessons learned). |
| **Reports** | Client workspaces, brand profiles (logo & palette), reusable templates, frozen report snapshots, and local branded **PDF**, editable **PowerPoint (.pptx)**, **Excel (.xlsx)**, and **CSV** exports. |
| **Listening** | Watch rules, process-safe per-account locking, alert deduplication with cooldown and evidence links, optional OS background runner (`discoursa monitor install|status|run-due|uninstall`). Requires the computer to be awake, signed in, and online. |
| **Settings** | Isolated client workspaces, JSON workspace backup export, per-client AI & privacy policies (local-only Ollama mode, prompt redaction), and **Custom Brand Terminology** (product nicknames, abbreviations, competitor aliases, custom slang). |

```bash
# Scheduled local social listening CLI commands
discoursa monitor status
discoursa monitor run-due --json
discoursa monitor install --interval 15
discoursa monitor uninstall
```

---

## Development & Tests

```bash
go test -v -race ./...
go vet ./...
```

## License

This project is licensed under the [MIT License](LICENSE.md).
