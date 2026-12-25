import { KEYWORD_PACKS_STORAGE_KEY, normalizeHandle, state } from "./state.js";

export const MENTION_RE = /@([A-Za-z0-9._]+)/g;
export const HASHTAG_RE = /#([\p{L}\p{N}_]+)/gu;

export const QUESTION_RE =
  /(\?|\b(how much|price|cost|where to buy|link|available|restock|in stock|shipping|deliver|size|sizing|berapa|harga|beli di mana|beli dimana|spill|kapan|ready|stock|stok|ongkir|cara beli|cara pesan)\b)/i;

export const SPAM_PATTERNS = [
  /\b(dm|send)\s+(it\s+)?(on|to)\s+@/i,
  /\bpromote\s+(it|this|your)\s+(on|with)\b/i,
  /\bcheck\s+(my|our)\s+(bio|profile|page)\b/i,
  /\bfree\s+(followers|likes|crypto|gift\s*card)\b/i,
];

export const STOPWORDS = new Set([
  "the", "and", "for", "that", "this", "with", "you", "your", "are", "was", "have", "has", "not",
  "but", "from", "just", "like", "what", "when", "where", "how", "can", "will", "all", "out",
  "too", "very", "more", "about", "they", "them", "their", "its", "it's", "i'm", "dont", "don't",
  "yang", "dan", "ini", "itu", "ada", "untuk", "dari", "bisa", "aja", "nya", "banget", "kak", "min",
]);

export const DEFAULT_KEYWORD_PACKS = {
  intent: [
    "price", "how much", "where to buy", "link", "restock", "in stock", "shipping",
    "size", "sizing", "order", "checkout", "buy", "dm", "available",
    "harga", "berapa", "beli", "spill", "ongkir", "ready", "stok", "pesan", "po",
  ],
  risk: [
    "scam", "fake", "refund", "broken", "damaged", "cancel", "never arrived",
    "worst", "disappointed", "terrible", "fraud", "complaint", "missing",
    "penipu", "rusak", "kecewa", "barang belum", "balikin", "komplain", "parah", "palsu",
  ],
  watchlist: [],
};

let packs = loadKeywordPacks();

function parseTermList(raw) {
  if (Array.isArray(raw)) {
    return raw.map((t) => String(t || "").trim().toLowerCase()).filter(Boolean);
  }
  return String(raw || "")
    .split(/[,\n]+/)
    .map((t) => t.trim().toLowerCase())
    .filter(Boolean);
}

export function loadKeywordPacks() {
  try {
    const raw = localStorage.getItem(KEYWORD_PACKS_STORAGE_KEY);
    if (!raw) return structuredClone(DEFAULT_KEYWORD_PACKS);
    const parsed = JSON.parse(raw);
    return {
      intent: Array.isArray(parsed.intent) ? parseTermList(parsed.intent) : [...DEFAULT_KEYWORD_PACKS.intent],
      risk: Array.isArray(parsed.risk) ? parseTermList(parsed.risk) : [...DEFAULT_KEYWORD_PACKS.risk],
      watchlist: Array.isArray(parsed.watchlist) ? parseTermList(parsed.watchlist) : [],
    };
  } catch (_) {
    return structuredClone(DEFAULT_KEYWORD_PACKS);
  }
}

export function getKeywordPacks() {
  return packs;
}

export function saveKeywordPacks(nextPacks) {
  packs = {
    intent: parseTermList(nextPacks.intent ?? packs.intent),
    risk: parseTermList(nextPacks.risk ?? packs.risk),
    watchlist: parseTermList(nextPacks.watchlist ?? packs.watchlist),
  };
  try {
    localStorage.setItem(KEYWORD_PACKS_STORAGE_KEY, JSON.stringify(packs));
  } catch (_) {}
  return packs;
}

export function resetKeywordPacks() {
  packs = structuredClone(DEFAULT_KEYWORD_PACKS);
  try {
    localStorage.removeItem(KEYWORD_PACKS_STORAGE_KEY);
  } catch (_) {}
  return packs;
}

function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function matchesAnyTerm(text, terms) {
  if (!text || !terms || terms.length === 0) return false;
  const lower = text.toLowerCase();
  for (const term of terms) {
    if (!term) continue;
    if (term.length <= 2) {
      const re = new RegExp(`(^|[^\\p{L}\\p{N}])${escapeRegExp(term)}([^\\p{L}\\p{N}]|$)`, "u");
      if (re.test(lower)) return true;
    } else if (lower.includes(term)) {
      return true;
    }
  }
  return false;
}

export function hasAlphaNum(text) {
  return /[\p{L}\p{N}]/u.test(text);
}

export function isNoiseComment(c) {
  const text = String(c.text || "").trim();
  if (!text) return true;
  if (SPAM_PATTERNS.some((re) => re.test(text))) return true;
  if (!hasAlphaNum(text)) return true;
  const withoutMentions = text.replace(MENTION_RE, " ").trim();
  if (!hasAlphaNum(withoutMentions)) return true;
  return false;
}

export function isQuestionComment(c) {
  const text = String(c.text || "").trim();
  if (!text || isNoiseComment(c)) return false;
  return QUESTION_RE.test(text);
}

export function isIntentComment(c) {
  const text = String(c.text || "").trim();
  if (!text || isNoiseComment(c) || isBrandComment(c)) return false;
  return matchesAnyTerm(text, packs.intent);
}

export function isRiskComment(c) {
  const text = String(c.text || "").trim();
  if (!text || isNoiseComment(c) || isBrandComment(c)) return false;
  return matchesAnyTerm(text, packs.risk);
}

export function isWatchlistComment(c) {
  if (!packs.watchlist || packs.watchlist.length === 0) return false;
  const text = String(c.text || "").trim();
  if (!text) return false;
  return matchesAnyTerm(text, packs.watchlist);
}

export function isBrandComment(c) {
  if (!state.brandHandle) return false;
  return normalizeHandle(c.username) === state.brandHandle;
}

export function getBrandRepliedParentIds(comments = state.comments) {
  const set = new Set();
  if (!state.brandHandle) return set;
  comments.forEach((c) => {
    if (c.is_reply && c.parent_id && isBrandComment(c)) {
      set.add(String(c.parent_id));
    }
  });
  return set;
}

export function isUnansweredComment(c, repliedParents) {
  if (!state.brandHandle) return false;
  if (c.is_reply || isBrandComment(c) || isNoiseComment(c)) return false;
  return !repliedParents.has(String(c.id || ""));
}
