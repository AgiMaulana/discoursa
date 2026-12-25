# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Marketing and social media team members (non-engineers) working on desktop macOS and Windows machines. Their primary jobs are:

1. **Campaign reporting & stakeholder exports**: Collecting Instagram post and Reel comments into clean Excel (`.xlsx`) and CSV spreadsheets for campaign wrap-ups, reporting decks, and team review.
2. **Audience feedback & sentiment review**: Scanning, filtering, and reading what followers are asking, praising, or flagging across posts and Reels—including top-liked comments, verified accounts, and threaded replies.

## Product Purpose

Discoursa is a fast, local-first desktop application (paired with a CLI for engineers) that lets marketing and social media teams collect and import audience comments and reviews across platforms (Instagram, TikTok, YouTube, Shopee/Tokopedia, WhatsApp/CSV/XLSX/JSON), inspect them immediately inside the app, and export ready-to-share reports and spreadsheets. Success means a marketer can go from pasting a link or importing comments to reviewing top audience feedback, triaging community priorities, and opening a clean report in seconds, without touching developer tools or risking account credentials.

## Positioning

Local-first and private by architecture: everything runs directly on the user's own machine using their own browser session and IP. Instagram passwords are never entered into or stored by the app, and the dual-engine backend (fast API with automatic browser interception fallback) handles both quick scrapes and nested reply threads reliably without bundled Chromium overhead or third-party cloud SaaS subscriptions.

## Operating Context

- Desktop Wails v2 application (`980x760` default window, `780x620` minimum) running plain HTML/CSS/JS embedded via Go (`gui/frontend/dist/`).
- Typical session: sign in once via 1-click browser cookie import (or persistent browser login), paste one or more Instagram `/p/`, `/reel/`, or `/tv/` links (or shortcodes), choose comment volume and reply inclusion, run the scrape with live progress, scan/filter/sort the collected comments, copy notable quotes, and open the exported `.xlsx` / `.csv` files or export folder directly.
- Technical options (scraping engine: Auto / Fast API / Browser Interception, developer export formats like JSON/JSONL, and manual session cookie entry) remain available but tucked into a collapsible Advanced area so the primary workspace stays approachable for non-technical marketers.

## Capabilities and Constraints

- **Product name**: `Discoursa` (CLI binary: `discoursa`).
- **Backend bindings (fixed)**: Existing Wails/Go methods (`GetSessionStatus`, `ImportBrowserSession`, `LoginWithBrowser`, `SaveManualSession`, `Logout`, `ResetBrowserProfile`, `ResetLoginState`, `OpenFullDiskAccessSettings`, `DefaultOutputDir`, `SelectOutputFolder`, `ValidatePostURL`, `StartScrape`, `CancelScrape`, `OpenPath`, and `scrape:progress` runtime events) stay unchanged.
- **Frontend stack**: Plain HTML, CSS, and vanilla JavaScript in `gui/frontend/dist/` (`index.html`, `styles.css`, `app.js`), with matching window `BackgroundColour` in `gui/main.go`. No frontend build pipeline required.
- **Client-side UX enhancements in scope**: Sorting comments (e.g., by Likes, Date, Default), quick filter chips (All, Top Liked, Replies, Verified), one-click copy comment/quote, and clear progressive disclosure for Advanced settings.
- **Authentication states to preserve**: Unauthenticated, Signed In (`@username` or Session Saved), Live Verification, 1-click Browser Import (with macOS Full Disk Access guidance), Persistent Browser Login (with profile reset & cancel), Manual Session ID/CSRF fallback, Log Out, and Reset Login State.
- **Export formats**: `.xlsx` (Excel with Comments + Summary sheets), `.csv` (UTF-8 BOM), `.json`, `.jsonl`.

## Brand Commitments

- Use the name **Discoursa** across desktop app, CLI, docs, and generated reports.
- Communicate clearly that the app is **local-first** and **never asks for or stores Instagram passwords**.

## Evidence on Hand

- Working Go/Wails backend (`gui/app.go`, `gui/main.go`) and existing frontend (`gui/frontend/dist/index.html`, `styles.css`, `app.js`).
- No external brand assets, customer testimonials, or marketing claims exist; do not invent commercial claims or metrics.

## Product Principles

1. **Marketer-first clarity, engineer power on tap**: Make the everyday link → collect → review → export loop effortless; tuck engine, JSON/JSONL, and manual cookie controls neatly into Advanced.
2. **Trust through transparency**: Make local-first privacy, connection status, and live scrape progress unmistakable at a glance.
3. **Actionable comment review**: Collecting comments is only half the job—help social teams immediately surface high-signal feedback (top likes, verified voices, replies, search, and quick copy).
4. **Honest, recoverable states**: Rate limits, macOS permission prompts, expired sessions, and partial scrapes must explain what happened in plain language and offer the exact next click.
