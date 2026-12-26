export const hasWails = () => Boolean(window.go && window.go.main && window.go.main.App);
export const app = () => (hasWails() ? window.go.main.App : null);

export const THEME_STORAGE_KEY = "ig-scraper-theme";
export const BRAND_HANDLE_STORAGE_KEY = "ig-scraper-brand-handle";
export const KEYWORD_PACKS_STORAGE_KEY = "ig-scraper-keyword-packs";
export const GIVEAWAY_BLOCKLIST_STORAGE_KEY = "ig-scraper-gw-blocklist";

export const DEFAULT_APP_INFO = {
  name: "Discoursa",
  version: "v1.0.0",
  commit: "",
  build_date: "",
  license: "MIT License",
  repo_url: "https://github.com/AgiMaulana/discoursa/",
  appreciate_url: "https://agimaulana.cv/appreciate/",
};

export const THEME_META = {
  system: {
    shortLabel: "System",
    fullLabel: "Follow System",
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="14" rx="1"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg>',
  },
  light: {
    shortLabel: "Light",
    fullLabel: "Light",
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><line x1="12" y1="2" x2="12" y2="4"/><line x1="12" y1="20" x2="12" y2="22"/><line x1="4.93" y1="4.93" x2="6.34" y2="6.34"/><line x1="17.66" y1="17.66" x2="19.07" y2="19.07"/><line x1="2" y1="12" x2="4" y2="12"/><line x1="20" y1="12" x2="22" y2="12"/><line x1="6.34" y1="17.66" x2="4.93" y2="19.07"/><line x1="19.07" y1="4.93" x2="17.66" y2="6.34"/></svg>',
  },
  dark: {
    shortLabel: "Dark",
    fullLabel: "Dark",
    icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>',
  },
};

export const ICONS = {
  verified:
    '<svg class="verified-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-label="Verified account"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>',
  copy:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="1"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>',
  check:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>',
  file:
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>',
  folder:
    '<svg class="btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>',
  star:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>',
  quoteCard:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16"/><line x1="7" y1="9" x2="17" y2="9"/><line x1="7" y1="13" x2="14" y2="13"/></svg>',
  external:
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/></svg>',
};

export const state = {
  platform: "auto",
  limit: 100,
  batchMode: false,
  comments: [],
  campaignPosts: [],
  postFilter: "",
  filter: "all",
  triageFilter: "",
  sort: "default",
  search: "",
  hideNoise: false,
  brandHandle: "",
  starredIds: new Set(),
  timeWindow: null, // { startTs, endTs, label }
  diffResult: null,
  newCommentIds: new Set(),
  newlyPostedIds: new Set(),
  newlyCapturedIds: new Set(),
  triageMap: {}, // commentId -> { tag, note }
  historyEntries: [],
  aiReport: null, // ReportBundle from RunAIInsights or ImportInsights
  aiEmotionFilter: "",
  aiAspectFilter: "",
  aiConfig: null,
  activeSheetTab: "comments", // "comments" | "ai-report"
  runningAI: false,
  anonymizeExport: false,
  lastFiles: [],
  lastMetadata: null,
  lastGiveawayDraw: null,
  scraping: false,
  loggingIn: false,
  resolvingAccount: false,
  sessionSeq: 0,
  authPlatform: "instagram", // "instagram" | "x"
  sessions: { instagram: null, x: null },
  resolvingAccounts: { instagram: false, x: false },
  sessionSeqs: { instagram: 0, x: 0 },
  themePref: "system",
  activeQuoteComment: null,
};

export const el = (id) => document.getElementById(id);

export function normalizeHandle(raw) {
  return String(raw || "").trim().toLowerCase().replace(/^@+/, "");
}

export function commentKey(c) {
  return c.id ? String(c.id) : `${c.username || ""}|${c.created_at || ""}|${c.text || ""}`;
}

export function escapeHTML(str) {
  return String(str ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

export function formatNumber(val) {
  const num = Number(val ?? 0);
  return Number.isFinite(num) ? num.toLocaleString() : "0";
}

export function flashButtonLabel(btn, tempText, durationMs = 1500) {
  if (!btn) return;
  const target = btn.querySelector("span") || btn;
  const original = target.textContent;
  target.textContent = tempText;
  setTimeout(() => {
    target.textContent = original;
  }, durationMs);
}

export function showBanner(node, type, message) {
  if (!node) return;
  node.className = `banner banner-${type}`;
  node.textContent = message;
  node.classList.remove("hidden");
}

export function hideBanner(node) {
  if (!node) return;
  node.classList.add("hidden");
  node.textContent = "";
}

export function downloadTextFallback(filename, text, mime = "text/plain;charset=utf-8") {
  const blob = new Blob([text], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function encodeUTF8Base64(text) {
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  bytes.forEach((b) => {
    binary += String.fromCharCode(b);
  });
  return btoa(binary);
}
