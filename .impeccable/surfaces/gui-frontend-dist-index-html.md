---
version: 1
slug: "gui-frontend-dist-index-html"
primary_target: "gui/frontend/dist/index.html"
related_targets: ["gui/frontend/dist/styles.css","gui/frontend/dist/app.js","gui/main.go"]
---

# Surface Brief: IG Comments Scraper Desktop GUI

- **Scope**: Desktop Wails GUI (`gui/frontend/dist/index.html`, `gui/frontend/dist/styles.css`, `gui/frontend/dist/app.js`, `gui/main.go`)
- **Visitor Mode**: Operate
- **Audience**: Marketing and social media team members (non-engineers) on macOS/Windows desktop
- **Primary Jobs**: Campaign reporting (exporting comments to Excel/CSV) and reading audience feedback, questions, and sentiment
- **Constraints**: Preserve all existing Wails/Go bindings and auth/scrape/export capabilities; tuck technical controls (Engine selector, JSON/JSONL, manual session cookies) into a collapsible Advanced area; keep the app name "IG Comments Scraper" and local-first trust messaging.

## Direction contract

THESIS: Studio Signal Grid turns IG Comments Scraper into a bright, decisive marketing-studio command desk, refusing the dark-slate developer utility and generic flat gray SaaS dashboard.

OWN-WORLD: Crisp chalk-white workspace (`#FFFFFF`) with subtle off-white structural surfaces (`#FAFAFA`, `#F4F4F5`), 1.5px structural ink rules (`#111111`), a full-width warm ochre top command band (`#F5B700`), crimson primary collect CTA (`#E11D48`), and emerald connected status (`#059669`). Paired self-hosted geometric display grotesque (`Archivo` for headings, primary CTA, and tabular KPIs) with crisp humanist UI grotesque (`Hanken Grotesk` + system fallback; adapted from `Space Grotesk` + `Inter` to clear the overused-font gate while preserving the exact Swiss-editorial character) and fixed-width tabular numerals.

STORY: A marketer opens the app, immediately confirms their local Instagram session is connected without password risk, pastes a post or Reel link, collects comments with steady live progress, filters/sorts top audience feedback, copies standout quotes, and opens the exported Excel/CSV report in one click.

FIRST VIEWPORT: Full-width ochre top bar (58px) with `IG` ink mark, app title, local-first subtitle, live connection status badge, and Account button. Below it: a framed URL staging band with inline shortcode validation, crimson Collect Comments CTA, segmented volume selector (`100` / `500` / `1,000` / `All`), Replies toggle, Excel/CSV quick summary, and collapsible Advanced drawer. Below that: a 4-column structural KPI strip (Comments, Replies, Unique Users, Elapsed) and a framed campaign comments sheet with sticky filtered-scope header, quick filter chips (All, Top Liked, Verified, Replies), sort selector, search input, one-click export buttons, and sortable comment rows with one-click copy.

FORM: Studio Signal Grid (grounded candidate #7, Bauhaus agency pinboard lineage, raised with fixed-width tabular progress counters, sticky filtered-scope header, and weight/rule typographic hierarchy), seed:d80c8c64d44c9f3b.

SIGNATURE INTERACTION: Instant filter/sort/copy audience triage with live tabular KPI & progress counters, plus smooth collapsible Advanced drawer that keeps technical controls one click away without cluttering the marketing workspace.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.
