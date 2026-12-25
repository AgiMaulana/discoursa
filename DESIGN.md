---
name: "IG Comments Scraper"
description: "Studio Signal Grid — a bright, flat marketing-studio command desk built on chalk-white surfaces, 1.5px structural ink rules, an ochre command header, and crimson action signals."
colors:
  signal-crimson: "#e11d48"
  signal-crimson-deep: "#be123c"
  crimson-tint: "#fff1f2"
  command-ochre: "#f5b700"
  ochre-ink: "#3d2e00"
  ochre-tint: "#fef6d8"
  connected-emerald: "#059669"
  emerald-ink: "#065f46"
  emerald-tint: "#ecfdf5"
  amber-ink: "#92400e"
  amber-tint: "#fffbeb"
  amber-rule: "#d97706"
  chalk-white: "#ffffff"
  studio-paper: "#fafafa"
  studio-fog: "#f4f4f5"
  structural-ink: "#111111"
  graphite-muted: "#52525b"
  hairline-zinc: "#e4e4e7"
typography:
  display:
    fontFamily: "\"Archivo\", -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "26px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  title:
    fontFamily: "\"Archivo\", -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "18px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  subhead:
    fontFamily: "\"Archivo\", -apple-system, BlinkMacSystemFont, sans-serif"
    fontSize: "16px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.01em"
  body:
    fontFamily: "\"Hanken Grotesk\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
  body-compact:
    fontFamily: "\"Hanken Grotesk\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "13px"
    fontWeight: 500
    lineHeight: 1.5
  label:
    fontFamily: "\"Hanken Grotesk\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif"
    fontSize: "11px"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "0.06em"
  mono:
    fontFamily: "ui-monospace, \"SFMono-Regular\", Menlo, Monaco, Consolas, monospace"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.4
rounded:
  none: "0px"
  full: "50%"
spacing:
  xs: "6px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "20px"
  2xl: "24px"
components:
  button-primary:
    backgroundColor: "{colors.signal-crimson}"
    textColor: "{colors.chalk-white}"
    typography: "{typography.body}"
    rounded: "{rounded.none}"
    padding: "10px 20px"
  button-primary-hover:
    backgroundColor: "{colors.signal-crimson-deep}"
    textColor: "{colors.chalk-white}"
  button-ink:
    backgroundColor: "{colors.structural-ink}"
    textColor: "{colors.chalk-white}"
    typography: "{typography.body-compact}"
    rounded: "{rounded.none}"
    padding: "9px 16px"
  button-outline:
    backgroundColor: "{colors.chalk-white}"
    textColor: "{colors.structural-ink}"
    typography: "{typography.body-compact}"
    rounded: "{rounded.none}"
    padding: "9px 16px"
  button-danger:
    backgroundColor: "{colors.crimson-tint}"
    textColor: "{colors.signal-crimson-deep}"
    typography: "{typography.body-compact}"
    rounded: "{rounded.none}"
    padding: "9px 16px"
  input-field:
    backgroundColor: "{colors.studio-paper}"
    textColor: "{colors.structural-ink}"
    typography: "{typography.body-compact}"
    rounded: "{rounded.none}"
    padding: "10px 12px"
  segmented-active:
    backgroundColor: "{colors.structural-ink}"
    textColor: "{colors.chalk-white}"
    rounded: "{rounded.none}"
    padding: "6px 12px"
  filter-chip:
    backgroundColor: "{colors.chalk-white}"
    textColor: "{colors.structural-ink}"
    rounded: "{rounded.none}"
    padding: "5px 11px"
  filter-chip-active:
    backgroundColor: "{colors.structural-ink}"
    textColor: "{colors.chalk-white}"
  status-pill:
    backgroundColor: "{colors.chalk-white}"
    textColor: "{colors.structural-ink}"
    rounded: "{rounded.none}"
    padding: "6px 11px"
  kpi-cell:
    backgroundColor: "{colors.studio-paper}"
    textColor: "{colors.structural-ink}"
    typography: "{typography.display}"
    rounded: "{rounded.none}"
    padding: "13px 18px"
  stage-band:
    backgroundColor: "{colors.chalk-white}"
    textColor: "{colors.structural-ink}"
    rounded: "{rounded.none}"
    padding: "18px 20px"
---

# Design System: IG Comments Scraper

## Overview

**Creative North Star: "Studio Signal Grid"**

Studio Signal Grid turns IG Comments Scraper into a bright, decisive marketing-studio command desk. Built for non-technical social and marketing teams running a local-first Wails desktop app, the interface rejects both dark-slate developer utilities and soft, low-contrast SaaS dashboards. Every region is anchored by crisp chalk-white surfaces, sharp right-angled geometry, and decisive 1.5px structural ink borders—with zero drop shadows anywhere—so marketers immediately land in an operational KPI strip and campaign comments sheet ready for collection and triage.

Color operates strictly as an operational signal rather than ambient decoration. A full-width warm ochre header locks the application identity and local-first privacy promise to the top of the viewport, crimson fires only on the primary collection CTA, focus outlines, live progress, active sort arrows, and errors, and emerald verifies live Instagram connection and verified handles. Typography pairs self-hosted geometric display lettering (`Archivo`) for headings, primary CTAs, and tabular KPI counters with clean humanist grotesk copy (`Hanken Grotesk`) for rapid scanning across comment sheets.

**Key Characteristics:**
- High-contrast chalk-white canvas (`#ffffff`) framed by crisp 1.5px/2px structural ink rules (`#111111`), zero border radius on all containers and controls, and zero drop shadows across workspace and modals alike.
- Full-width sticky ochre command bar (`#f5b700`) anchoring the `IG` ink monogram, app title, local-first reassurance, and live session status.
- Always-visible operate workspace: 4-column structural KPI strip and framed campaign comments sheet (with sticky scope header and inline empty-table state) appear immediately on load.
- Signal-only chromatic accents: crimson for primary action, focus, active sort arrows, and errors; emerald for connected and verified states; amber for partial-scrape warnings.
- Fixed-width tabular numerals (`font-variant-numeric: tabular-nums`) on KPI strips, live progress counters, filter chip counts, likes, and UTC timestamps.
- Progressive disclosure that keeps technical controls (engine selection, developer JSON/JSONL formats, manual cookie entry) out of the everyday marketer path until requested.

## Colors

A stark ink-on-chalk neutral foundation punctuated by three high-contrast operational signals—crimson for action/alert, ochre for command framing, and emerald for verified connection.

### Primary
- **Signal Crimson** (`#e11d48`, `--crimson`): Reserved for the primary `Collect Comments` CTA, live scrape progress bar fill, keyboard `:focus-visible` outlines, input focus border shifts, active/hovered table sort arrow, text caret, required-field asterisks, and unauthenticated status dots.
- **Signal Crimson Deep** (`#be123c`, `--crimson-hover`): Hover state for the primary CTA, error banner text, invalid URL hints, and destructive button copy.
- **Crimson Tint** (`#fff1f2`, `--crimson-soft`): Surface fill for error banners and destructive action buttons (`Cancel`, `Log Out`, `Reset Login State`).

### Secondary
- **Command Ochre** (`#f5b700`, `--ochre`): Full-width sticky top command bar, authentication modal header, `IG` monogram text on ink, unified custom checkbox checkmark stroke, `Reply` and modal tab badges, and native text `::selection` highlight.
- **Ochre Ink** (`#3d2e00`, `--ochre-ink`): High-contrast subtitle copy placed directly on Command Ochre surfaces.
- **Ochre Tint** (`#fef6d8`, `--ochre-soft`): Selected export format chips (`Excel (.xlsx)`, `CSV`, `JSON`, `JSONL`) and hover state for inactive comment filter chips.

### Tertiary
- **Connected Emerald** (`#059669`, `--emerald`): Live connected status dot, verified Instagram account checkmark icon, success banner border, and active session summary box border.
- **Emerald Ink** (`#065f46`, `--emerald-ink`): Validated shortcode hint text, copied-quote confirmation text, success banner copy, and active session heading.
- **Emerald Tint** (`#ecfdf5`, `--emerald-soft`): Background fill for the active session box, copied-quote button confirmation, and success banners.
- **Amber Warning Trio** (`#92400e` `--amber-ink`, `#fffbeb` `--amber-soft`, `#d97706` border): Warning banners for partial scrapes, rate-limit notices, and unverified session imports.

### Neutral
- **Chalk White** (`#ffffff`, `--bg`): Primary light-mode application canvas, staging band, comments sheet, outline buttons, inactive filter chips, and status pills.
- **Studio Paper** (`#fafafa`, `--surface`): Subtle structural step for text/select inputs at rest, 4-column KPI strip, sticky table headers, inactive modal tabs, and safety-note callouts.
- **Studio Fog** (`#f4f4f5`, `--surface-strong`): Sticky comments sheet header, progress track background, inline `<code>` chips, outline button hover fill, and muted tab badges.
- **Structural Ink** (`#111111`, `--ink` / `--rule`): Primary copy, 1.5px and 2px structural borders, `Sign In`/`Account` ink button, active segmented controls, active filter chips, active modal tabs, and checked custom checkbox fills.
- **Graphite Muted** (`#52525b`, `--ink-muted`): Secondary descriptions, helper text, uppercase control/KPI/table labels, UTC timestamps, and idle copy buttons.
- **Hairline Zinc** (`#e4e4e7`, `--rule-soft`): Internal 1px dividers inside framed bands (controls strip separator, table row rules, unselected format chip borders, modal reset divider).

### Dark Mode (Carbon Matte Studio Signal Grid)
Activated via `html[data-theme="dark"]` when the user chooses **Dark** or **Follow System** under an OS dark appearance (`color-scheme: dark`). Preserves the flat, sharp-cornered Studio Signal Grid identity and ochre command header using neutral architectural carbon instead of blue-slate:
- **Surfaces:** Carbon Matte (`#111113`, `--bg`), Studio Charcoal (`#18181b`, `--surface`), Graphite Band (`#222226`, `--surface-strong`), warm subtle row hover (`#1b1a16`, `--row-hover`).
- **Ink & Rules:** Chalk Ink (`#f4f4f5`, `--ink`), Inverse Ink (`#111113`, `--ink-inverse`), Zinc Muted (`#a1a1aa`, `--ink-muted`), Structural Graphite Rule (`#484851`, `--rule`), Hairline Carbon (`#27272a`, `--rule-soft`).
- **Signals:** Command Ochre tunes to `#e5ab00` (`--ochre`) with `#111111` (`--on-ochre`) and `#2c2100` (`--ochre-ink`) text and `#2b230b` (`--ochre-soft`) chip tint; Signal Crimson keeps `#e11d48` primary CTA fill with `#fda4af` (`--crimson-text`) on `#2c1217` (`--crimson-soft`) error surfaces; Connected Emerald shifts to `#10b981` (`--emerald`) / `#6ee7b7` (`--emerald-ink`) on `#0c2920` (`--emerald-soft`).

### Named Rules
**The Signal-Only Chroma Rule.** Chromatic fills (Crimson, Ochre, Emerald, Amber) exist strictly to communicate command hierarchy, primary action, or live status. Never apply decorative gradients or colored card backgrounds to neutral data regions.

**The Chalk-First Surface Rule.** Light mode opens on crisp Chalk White (`#ffffff`) with Studio Paper (`#fafafa`) and Studio Fog (`#f4f4f5`) tonal steps; Dark mode mirrors the exact same three-step architectural hierarchy in neutral Carbon Matte (`#111113` → `#18181b` → `#222226`) with zero blue-slate tinting.

## Typography

**Display Font:** `Archivo` (self-hosted WOFF2, weights 600–700, fallback `-apple-system, BlinkMacSystemFont, sans-serif`)
**Body Font:** `Hanken Grotesk` (self-hosted WOFF2, weights 400–700, fallback `-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`)
**Label/Mono Font:** `Hanken Grotesk` for uppercase UI labels; `ui-monospace` (`SFMono-Regular`, Menlo, Monaco, Consolas, monospace) for inline cookie keys and shortcuts.

**Character:** Compact, utilitarian editorial grotesk pairing bundled locally for offline-first Wails delivery. `Archivo` brings sturdy geometric authority to headings, KPI numerals, and the primary CTA, while `Hanken Grotesk` keeps dense comment rows and controls effortless to scan.

### Hierarchy
- **Display** (`Archivo`, 700, `26px`, line-height `1.15`, tracking `-0.02em`): 4-column KPI strip counters (`Comments`, `Replies`, `Unique Users`, `Elapsed`) with `tabular-nums`.
- **Title** (`Archivo`, 700, `18px` topbar / `17px` modal, line-height `1.15`, tracking `-0.02em`): Application brand title (`IG Comments Scraper`) and modal dialog titles (`Instagram Session`).
- **Subhead** (`Archivo`, 700, `16px`, line-height `1.25`): Inline empty-table state heading inside the always-visible campaign comments sheet.
- **Body** (`Hanken Grotesk`, 400, `14px`, line-height `1.5`): Base document copy and primary URL input text.
- **Body Compact** (`Hanken Grotesk`, 500–600, `13px`, line-height `1.5`, max-width `65ch` on comments): Comment table rows, standard buttons, safety notes, banners, and form inputs.
- **Label** (`Hanken Grotesk`, 700, `11px`, uppercase, tracking `0.06em`–`0.08em`): Field labels, control-strip headers (`Volume`, `Export`), KPI labels, sticky table column headers, and uppercase `Reply` badges.
- **Mono** (`ui-monospace`, 400, `12px`): Inline `<code>` references such as `IG_SESSION_ID`, `IG_CSRF_TOKEN`, and DevTools shortcuts.

### Named Rules
**The Tabular Counter Rule.** Every numeric readout that updates or aligns vertically—KPI counters, live scrape progress labels, volume segments, filter chip counts, like counts, and UTC timestamps—must apply `font-variant-numeric: tabular-nums` so digits never jitter.

**The Offline-First Font Rule.** Both display and UI typefaces are self-hosted in `gui/frontend/dist/fonts/` via `@font-face` (`font-display: swap`) so the Wails binary never depends on external font CDNs.

## Layout

The application is a single-column vertical command stack centered inside a `1060px` maximum-width workspace (`padding: 20px 24px 36px`, `18px` vertical gap) running inside a `980x760` default (`780x620` minimum) Wails desktop window.

- **Full-Width Command Bar:** Sticky `top: 0` (`z-index: 20`), inner container aligned to `1060px` with `11px 24px` padding, pairing the left brand block (`36px` `IG` mark + title/subtitle) with the right session pill and `Sign In`/`Account` button.
- **Staging & Collector Band:** Framed container (`padding: 18px 20px`) with a full-width URL input + crimson CTA row (`10px` gap), a horizontal marketer controls strip (`Volume` segmented control, `Include replies` toggle, `Excel`/`CSV` quick export chips, and right-aligned `Advanced` disclosure trigger), and a 3-column collapsible Advanced drawer (`1.5fr 1.1fr 0.8fr`, `14px` gap).
- **Always-Visible Results Workspace:** Flex-expanding (`flex: 1`) region containing the 4-column equal-width structural KPI strip (`grid-template-columns: repeat(4, 1fr)`) stacked `16px` above the framed campaign comments sheet. The sheet's `.sheet-header` sticks below the top command bar (`position: sticky; top: 60px; z-index: 10`), followed by the search/sort/count toolbar and a scrollable table viewport (`min-height: 260px`, `max-height: 420px`) with sticky `<th>` column headers and an inline empty-table prompt before the first collection.
- **Responsive Breakpoints:**
  - `<= 820px`: Advanced drawer collapses to 2 columns and the 4-column KPI strip folds into a 2x2 grid with interior ink cross-rules.
  - `<= 600px`: Padding tightens to `16px`, URL input and CTA stack vertically, Advanced drawer stacks to 1 column, progress label aligns left below the bar, and the `Date (UTC)` column hides to preserve comment legibility.

## Elevation & Depth

Studio Signal Grid uses **no drop shadows anywhere**—not on workspace bands, cards, buttons, chips, or modal dialogs. Structural depth and containment are communicated exclusively through border weight (`1.5px` `--rule-w` ink frames, `2px` command bar bottom rule and modal perimeter, `1px` hairline internal dividers), subtle tonal stepping (`#ffffff` → `#fafafa` → `#f4f4f5`), and a flat dimmed backdrop (`rgba(17, 17, 17, 0.58)`) behind the Authentication Modal.

### Named Rules
**The Zero-Shadow Architecture Rule.** Every surface—including the Authentication Modal—is strictly flat (`box-shadow: none`). Separation is achieved solely with `1.5px`/`2px` Structural Ink rules, tonal paper steps, and the modal backdrop scrim.

## Shapes

Every structural surface and interactive control uses strict sharp-cornered geometry (`border-radius: 0px`), reinforcing a crisp editorial pinboard and spreadsheet precision.

- **Containers & Controls (`0px`):** Command bar, `IG` brand mark, staging band, buttons, text inputs, selects, segmented volume controls, unified custom checkboxes, format chips, filter chips, progress track, banners, KPI strip, comments sheet, and modal dialog all use square corners.
- **Border Hierarchy:** Primary structural boundaries use `1.5px solid #111111` (`--rule-w`); topbar bottom edge and modal outer frame step up to `2px solid #111111`; internal horizontal separators and table rows drop to `1px solid #e4e4e7`; the collapsible Advanced drawer separates with `1px dashed #a1a1aa` to signal progressive disclosure.
- **Circular Exception (`50%`):** Strictly limited to tiny status indicator dots (`.status-dot` at `8px`, `.adv-dot` at `6px`) so status telemetry reads distinctly from structural boxes.

## Components

Tactile, crisp, ink-bordered controls with zero radius and immediate high-contrast state transitions (`0.12s`–`0.22s`, `cubic-bezier(0.16, 1, 0.3, 1)`). All interactive elements honor `prefers-reduced-motion: reduce`.

### Buttons
- **Shape:** Sharp rectangular (`0px` radius), `1.5px solid #111111` border, `inline-flex` with `7px` icon gap.
- **Primary (`.btn-primary`):** Signal Crimson (`#e11d48`) fill, Chalk White (`#ffffff`) `Archivo` 700 (`14px`) text, `10px 20px` padding; hovers to `#be123c`.
- **Ink (`.btn-ink`):** Structural Ink (`#111111`) fill, Chalk White text, `9px 16px` padding (used for `Sign In`/`Account` in the ochre header); hovers to `#27272a`.
- **Outline (`.btn-outline`):** Chalk White fill, Structural Ink text, `9px 16px` padding (`6px 11px` at `12px` for `.btn-sm`); hovers to Studio Fog (`#f4f4f5`).
- **Danger (`.btn-danger`):** Crimson Tint (`#fff1f2`) fill, Signal Crimson (`#e11d48`) border, Crimson Deep (`#be123c`) text; hovers to `#ffe4e6`.
- **Hover / Focus / Disabled:** Global `:focus-visible` applies a `2px solid #e11d48` outline offset by `2px`. Disabled state drops to `opacity: 0.5` with `not-allowed` cursor.

### Chips & Checkboxes
- **Unified Custom Checkbox (`.check-box`):** Square ink-framed box (`1.5px solid #111111`, Chalk White at rest, `17x17px` in `.toggle-check` and `15x15px` in `.chip-check`) that flips to Structural Ink fill with a Command Ochre (`#f5b700`) SVG checkmark when checked, and receives a `2px solid #e11d48` `:focus-visible` outline.
- **Export Format Chips (`.chip-check`):** `1.5px solid #e4e4e7` border on Studio Paper (`#fafafa`), `5px 10px` padding, embedding the unified square `.check-box`. When checked, border upgrades to `#111111` and fill shifts to Ochre Tint (`#fef6d8`).
- **Filter Chips (`.filter-chip`):** `1px solid #111111` border, Chalk White fill, `5px 11px` padding, `12px` bold tabular-nums (`All`, `Top Liked`, `Verified`, `Replies`). Inactive chips hover to Ochre Tint (`#fef6d8`); active chip flips to Structural Ink fill with Chalk White text.

### Cards / Containers
- **Corner Style:** Sharp (`0px`).
- **Background:** Chalk White (`#ffffff`) for the staging band and comments sheet; Studio Paper (`#fafafa`) for the 4-column KPI strip; Studio Fog (`#f4f4f5`) for the sticky comments sheet header.
- **Shadow Strategy:** Flat (`none`) across all containers and modals.
- **Border:** `1.5px solid #111111` perimeter (`2px` on modal).
- **Internal Padding:** `18px 20px` on the staging band, `13px 18px` per KPI cell, `18px` on modal body.

### Inputs / Fields
- **Style:** Studio Paper (`#fafafa`) background, `1.5px solid #111111` border, `0px` radius, `10px 12px` padding (`padding-left: 36px` when paired with a leading 16px inline SVG icon), `13px`–`14px` `Hanken Grotesk` 500.
- **Focus:** Shifts to Chalk White (`#ffffff`) background with Signal Crimson (`#e11d48`) border and crimson caret.
- **Validation Hints:** Inline helper text aligned to the right of the uppercase field label shifts to Emerald Ink (`#065f46`) on valid shortcode detection and Crimson Deep (`#be123c`) on invalid input.

### Navigation
- **Top Command Bar (`.topbar`):** Sticky full-width Ochre (`#f5b700` light / `#e5ab00` dark) header with `2px solid` bottom rule. Hosts the `36x36` ink `IG` monogram, `18px` `Archivo` title, `12px` local-first subtitle in Ochre Ink, and a uniform `34px`-tall right action group: the Theme Option Menu trigger (`.theme-trigger`), session status pill (`.status-pill`), and Ink `Sign In`/`Account` button.
- **Theme Option Menu (`.theme-menu-wrap` / `.theme-menu`):** Flat, sharp-cornered (`0px` radius, `1.5px solid var(--rule)`, zero shadow) `role="menu"` popover offering three `role="menuitemradio"` choices — **Follow System**, **Light**, and **Dark** — with inline stroke icons, crimson active checkmark, full arrow-key/Escape keyboard navigation, `localStorage` persistence (`ig-scraper-theme`), flash-free `<head>` initialization, live `prefers-color-scheme` tracking, and Wails runtime window theme sync.
- **Modal Tabs (`.tabs` / `.tab-btn`):** Horizontal tab strip separated by a `1.5px solid var(--rule)` bottom rule. Inactive tabs sit on `--surface` with `--ink-muted` text; active tab fills `--ink` with `--ink-inverse` text and carries an Ochre (`Fastest`, `Persistent`) or `--surface-strong` (`Advanced`) badge.

### Segmented Control & Progress Strip
- **Volume Selector (`.segmented`):** Inline `1.5px solid #111111` box dividing `100`, `500`, `1,000`, and `All` with `1px solid #111111` internal rules. Active option fills Structural Ink with white tabular numerals.
- **Live Progress Bar (`.progress-wrap`):** Full-width `10px`-tall Studio Fog track framed in `1.5px solid #111111` with a Signal Crimson fill (`transition: width 0.22s`), paired with a right-aligned `195px` min-width `Archivo` 700 tabular-nums readout (`12px`).

### Campaign Comments Sheet
- **Structure:** Always-visible ink-framed (`1.5px`) container pairing a sticky Studio Fog `.sheet-header` (`top: 60px`, filter chips left, one-click `Open .xlsx`/`Open Folder` export buttons right), a `.table-toolbar` (search input, sort select, live tabular scope count), and a scrollable table (`min-height: 260px`, `max-height: 420px`) with sticky Studio Paper headers, clickable `.th-sort-btn` on the `Likes` column (with crimson active/hover `.sort-arrow`), subtle warm row hover (`#fdfcf7`), emerald verified checkmarks, ochre `Reply` badges, per-row `Copy` buttons confirming in Emerald Tint (`Copied`) for `1400ms`, and an inline `.empty-inline` empty-table state prior to collection.

## Do's and Don'ts

### Do:
- **Do** frame primary workspace bands, inputs, buttons, KPI strips, and modals with `1.5px`–`2px` Structural Ink (`#111111`) rules and `0px` border radius.
- **Do** reserve Signal Crimson (`#e11d48`) strictly for the primary CTA, focus states, live progress fill, active sort indicators, and error alerts.
- **Do** apply `font-variant-numeric: tabular-nums` to all counters, progress labels, likes, and UTC dates.
- **Do** use the unified custom square ink-and-ochre `.check-box` across both standalone toggles and export format chips.
- **Do** keep technical options (collection engine, JSON/JSONL formats, manual cookie entry) tucked inside the collapsible Advanced drawer or Advanced modal tab so the default canvas stays focused for marketers.
- **Do** use inline stroke SVGs (`1.8`–`2.4` stroke-width, `currentColor`) for all icons and bundle fonts locally for offline desktop reliability.

### Don't:
- **Don't** add border radius (`4px`, `8px`, pill radii) to buttons, cards, chips, checkboxes, or inputs; reserve `50%` exclusively for `6px`–`8px` status dots.
- **Don't** apply drop shadows to any surface, button, card, KPI cell, or modal dialog.
- **Don't** introduce dark-slate themes, glassmorphism, or decorative gradients that dilute the high-contrast chalk-and-ink legibility.
- **Don't** load fonts or icons from external CDNs in the Wails desktop bundle.
