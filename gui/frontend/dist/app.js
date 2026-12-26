import {
  BRAND_HANDLE_STORAGE_KEY,
  DEFAULT_APP_INFO,
  ICONS,
  THEME_META,
  THEME_STORAGE_KEY,
  app,
  commentKey,
  el,
  escapeHTML,
  flashButtonLabel,
  formatNumber,
  hideBanner,
  normalizeHandle,
  showBanner,
  state,
} from "./js/state.js";
import {
  HASHTAG_RE,
  MENTION_RE,
  STOPWORDS,
  getBrandRepliedParentIds,
  getKeywordPacks,
  isBrandComment,
  isIntentComment,
  isNoiseComment,
  isQuestionComment,
  isRiskComment,
  isUnansweredComment,
  isWatchlistComment,
  resetKeywordPacks,
  saveKeywordPacks,
} from "./js/classifiers.js";
import { commentInTimeWindow, renderVelocityChart } from "./js/charts.js";
import { setupGiveawayModal } from "./js/giveaway.js";
import { setupQuoteCardModal } from "./js/quote-card.js";
import { parseBatchLines, renderCampaignComparison, setBatchMode, setupBatchControls } from "./js/batch.js";
import {
  TRIAGE_OPTIONS,
  currentTriageScope,
  getTriageExportMap,
  loadTriageForScope,
  renderDiffBanner,
  saveRowTriage,
  setupHistoryDrawer,
} from "./js/history.js";
import { applyAIReportBundle, setupAIInsightsModal } from "./js/insights.js";
import { setupAudienceWorkspace, setupWorkspaceNavigation, updateActiveDatasetLabel } from "./js/audience.js";
import { setupImportModal } from "./js/importer.js";
import { setupSettingsWorkspace } from "./js/settings.js";
import { setupContentWorkspace } from "./js/content.js";
import { setupCampaignsWorkspace } from "./js/campaigns.js";
import { setupReportsWorkspace } from "./js/reports.js";
import { setupListeningWorkspace } from "./js/listening.js";
import { setupDashboardWorkspace } from "./js/dashboard.js";
import { setupInboxWorkspace } from "./js/inbox.js";
import { setupIntelligenceWorkspace } from "./js/intelligence.js";

let quoteCardAPI = null;
let historyAPI = null;

const SOURCE_META = {
  auto: {
    name: "Auto",
    label: "Post or Video URL",
    hint: "Instagram, Threads, X, YouTube, or TikTok URL",
    placeholder: "Paste an Instagram, Threads, X, YouTube, or TikTok URL",
  },
  instagram: {
    name: "Instagram",
    label: "Instagram Post or Reel URL",
    hint: "Paste any /p/, /reel/, /tv/ link or shortcode",
    placeholder: "https://www.instagram.com/reel/CBHH2KjI6BW/",
  },
  youtube: {
    name: "YouTube",
    label: "YouTube Video or Shorts URL",
    hint: "Paste a youtube.com/watch, /shorts/, or youtu.be link",
    placeholder: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
  },
  x: {
    name: "X",
    label: "X (Twitter) Post URL",
    hint: "Paste an x.com or twitter.com status URL, or tweet ID",
    placeholder: "https://x.com/user/status/1845678901234567890",
  },
  tiktok: {
    name: "TikTok",
    label: "TikTok Video or Photo URL",
    hint: "Paste a tiktok.com/@user/video/... or photo link",
    placeholder: "https://www.tiktok.com/@user/video/7123456789012345678",
  },
  threads: {
    name: "Threads",
    label: "Threads Post URL",
    hint: "Paste a threads.net or threads.com /@user/post/ link or code",
    placeholder: "https://www.threads.net/@user/post/C8AbCdEf123",
  },
};

function sourceMeta(platform) {
  return SOURCE_META[platform] || SOURCE_META.auto;
}

function applySourceUI(platform) {
  const meta = sourceMeta(platform);
  const label = el("post-url-label");
  const input = el("post-url");
  const hint = el("url-hint");
  if (label) label.textContent = meta.label;
  if (input) input.placeholder = meta.placeholder;
  if (hint && !(input && input.value.trim())) {
    hint.className = "url-hint";
    hint.textContent = meta.hint;
  }
}

function detectPlatformFromURL(raw) {
  const val = String(raw || "").trim();
  if (!val) return "";
  let candidate = val;
  if (!candidate.includes("://")) {
    const lower = candidate.toLowerCase();
    const knownPrefixes = [
      "instagram.com/", "www.instagram.com/", "m.instagram.com/", "instagr.am/",
      "threads.net/", "www.threads.net/", "threads.com/", "www.threads.com/",
      "x.com/", "www.x.com/", "mobile.x.com/", "twitter.com/", "www.twitter.com/", "mobile.twitter.com/",
      "youtube.com/", "www.youtube.com/", "m.youtube.com/", "youtu.be/", "www.youtu.be/", "music.youtube.com/",
      "tiktok.com/", "www.tiktok.com/", "m.tiktok.com/", "vm.tiktok.com/", "vt.tiktok.com/",
    ];
    if (!knownPrefixes.some((p) => lower.startsWith(p))) {
      return "";
    }
    candidate = "https://" + candidate;
  }
  try {
    const host = new URL(candidate).hostname.toLowerCase();
    if (host === "instagram.com" || host === "www.instagram.com" || host === "m.instagram.com" || host === "instagr.am") {
      return "instagram";
    }
    if (host === "threads.net" || host === "www.threads.net" || host === "threads.com" || host === "www.threads.com") {
      return "threads";
    }
    if (host === "x.com" || host === "www.x.com" || host === "mobile.x.com" || host === "twitter.com" || host === "www.twitter.com" || host === "mobile.twitter.com") {
      return "x";
    }
    if (host === "youtube.com" || host === "www.youtube.com" || host === "m.youtube.com" || host === "youtu.be" || host === "www.youtu.be" || host === "music.youtube.com") {
      return "youtube";
    }
    if (host === "tiktok.com" || host === "www.tiktok.com" || host === "m.tiktok.com" || host === "vm.tiktok.com" || host === "vt.tiktok.com") {
      return "tiktok";
    }
  } catch (_) {}
  return "";
}

function setActiveSource(platform) {
  const next = SOURCE_META[platform] ? platform : "auto";
  state.platform = next;
  const sourceGroup = el("source-group");
  if (sourceGroup) {
    sourceGroup.querySelectorAll(".seg-btn").forEach((b) => {
      b.classList.toggle("active", (b.dataset.platform || "auto") === next);
    });
  }
  applySourceUI(next);
}
let aiInsightsAPI = null;
let audienceAPI = null;
let importAPI = null;
let settingsAPI = null;
let contentAPI = null;
let campaignsAPI = null;
let reportsAPI = null;
let listeningAPI = null;
let dashboardAPI = null;
let inboxAPI = null;
let intelligenceAPI = null;
let navAPI = null;

function setStatusPill(variant, text) {
  const pill = el("auth-pill");
  if (!pill) return;
  pill.className = `status-pill status-${variant}`;
  const textNode = pill.querySelector(".status-text");
  if (textNode) {
    textNode.textContent = text;
  } else {
    pill.textContent = text;
  }
}

const AUTH_PLATFORM_COPY = {
  instagram: {
    label: "Instagram",
    importNote:
      "Imports your existing Instagram session from a browser where you are already signed in (Chrome, Brave, Edge, Firefox, Safari, or Opera) &mdash; <strong>no re-login required</strong>.",
    browserNote:
      "Opens <strong>instagram.com</strong> in a dedicated <strong>persistent profile</strong> of your installed browser. Sign in once &mdash; future runs reuse your login automatically. Your password is <strong>never entered into or stored</strong> by this app.",
    browserLoginBtn: "Open Instagram Login",
    browserWaitingBtn: "Waiting for Instagram login...",
    manualPrimaryLabel: 'Session ID (<code>IG_SESSION_ID</code>) <span class="req">*</span>',
    manualPrimaryPlaceholder: "Paste your Instagram sessionid cookie",
    manualSecondaryLabel: "CSRF Token (<code>IG_CSRF_TOKEN</code>, optional)",
    manualSecondaryPlaceholder: "Leave blank to auto-fetch from instagram.com",
    manualHelpSummary: "How to find your Session ID",
    manualHelpSteps:
      "<li>Log in to <strong>instagram.com</strong> in your browser.</li>" +
      "<li>Open Developer Tools (<code>F12</code> or <code>Cmd+Option+I</code>).</li>" +
      "<li>Go to <strong>Application &rarr; Cookies &rarr; https://www.instagram.com</strong>.</li>" +
      "<li>Copy the value of <code>sessionid</code> and paste it above.</li>",
    resetHint: "Session refused by Instagram or switching accounts?",
  },
  x: {
    label: "X (Twitter)",
    importNote:
      "Imports your existing X (Twitter) session (<code>auth_token</code> + <code>ct0</code>) from a browser where you are already signed in (Chrome, Brave, Edge, Firefox, Safari, or Opera) &mdash; <strong>no re-login required</strong>.",
    browserNote:
      "Opens <strong>x.com</strong> in a dedicated <strong>persistent profile</strong> of your installed browser. Sign in once &mdash; future runs reuse your login automatically. Your password is <strong>never entered into or stored</strong> by this app.",
    browserLoginBtn: "Open X Login",
    browserWaitingBtn: "Waiting for X login...",
    manualPrimaryLabel: 'Auth Token (<code>X_AUTH_TOKEN</code>) <span class="req">*</span>',
    manualPrimaryPlaceholder: "Paste your X auth_token cookie",
    manualSecondaryLabel: 'CSRF Token (<code>X_CT0</code>) <span class="req">*</span>',
    manualSecondaryPlaceholder: "Paste your X ct0 cookie",
    manualHelpSummary: "How to find your X cookies",
    manualHelpSteps:
      "<li>Log in to <strong>x.com</strong> in your browser.</li>" +
      "<li>Open Developer Tools (<code>F12</code> or <code>Cmd+Option+I</code>).</li>" +
      "<li>Go to <strong>Application &rarr; Cookies &rarr; https://x.com</strong>.</li>" +
      "<li>Copy both <code>auth_token</code> and <code>ct0</code> and paste them above.</li>",
    resetHint: "Session refused by X or switching accounts?",
  },
};

function applyAuthPlatformCopy(platform) {
  const p = platform === "x" ? "x" : "instagram";
  const copy = AUTH_PLATFORM_COPY[p];
  document.querySelectorAll("#auth-modal .platform-switch-btn").forEach((btn) => {
    const isActive = btn.dataset.authPlatform === p;
    btn.classList.toggle("active", isActive);
    btn.setAttribute("aria-selected", String(isActive));
  });
  const importNote = el("import-safety-note");
  if (importNote) importNote.innerHTML = copy.importNote;
  const browserNote = el("browser-safety-note");
  if (browserNote) browserNote.innerHTML = copy.browserNote;
  const loginBtn = el("browser-login-btn");
  if (loginBtn && !loginBtn.disabled) loginBtn.textContent = copy.browserLoginBtn;
  const primaryLabel = el("manual-primary-label");
  if (primaryLabel) primaryLabel.innerHTML = copy.manualPrimaryLabel;
  const primaryInput = el("manual-session-id");
  if (primaryInput) primaryInput.placeholder = copy.manualPrimaryPlaceholder;
  const secondaryLabel = el("manual-secondary-label");
  if (secondaryLabel) secondaryLabel.innerHTML = copy.manualSecondaryLabel;
  const secondaryInput = el("manual-csrf");
  if (secondaryInput) secondaryInput.placeholder = copy.manualSecondaryPlaceholder;
  const helpSummary = el("manual-help-summary");
  if (helpSummary) helpSummary.textContent = copy.manualHelpSummary;
  const helpSteps = el("manual-help-steps");
  if (helpSteps) helpSteps.innerHTML = copy.manualHelpSteps;
  const resetHint = el("reset-state-hint");
  if (resetHint) resetHint.textContent = copy.resetHint;
}

function renderHeaderAuthPill() {
  const openBtn = el("open-auth-btn");
  const ig = state.sessions.instagram;
  const x = state.sessions.x;
  const igAuth = Boolean(ig && ig.authenticated);
  const xAuth = Boolean(x && x.authenticated);

  const updatePlatformIndicators = (platform, st, isAuth, resolving) => {
    const modalDot = el(`auth-platform-dot-${platform}`);
    if (modalDot) modalDot.classList.toggle("connected", isAuth);
    const menuDot = el(`auth-menu-dot-${platform}`);
    if (menuDot) menuDot.classList.toggle("connected", isAuth);
    const menuStatus = el(`auth-menu-status-${platform}`);
    if (menuStatus) {
      if (isAuth) {
        menuStatus.textContent = st.username
          ? `@${st.username}`
          : resolving
            ? "Checking account…"
            : "Session saved";
      } else {
        menuStatus.textContent = "Not connected";
      }
    }
    const menuAction = el(`auth-menu-action-${platform}`);
    if (menuAction) menuAction.textContent = isAuth ? "Manage" : "Connect";
  };

  updatePlatformIndicators("instagram", ig, igAuth, state.resolvingAccounts.instagram);
  updatePlatformIndicators("x", x, xAuth, state.resolvingAccounts.x);

  if (igAuth && xAuth) {
    setStatusPill("ok", "2 Connected");
    openBtn.textContent = "Account";
  } else if (igAuth) {
    const pillLabel = ig.username
      ? `Connected (@${ig.username})`
      : state.resolvingAccounts.instagram
        ? "Checking account…"
        : "Connected (IG)";
    setStatusPill("ok", pillLabel);
    openBtn.textContent = "Account";
  } else if (xAuth) {
    const pillLabel = x.username
      ? `Connected (X @${x.username})`
      : state.resolvingAccounts.x
        ? "Checking X account…"
        : "Connected (X)";
    setStatusPill("ok", pillLabel);
    openBtn.textContent = "Account";
  } else {
    setStatusPill("warn", "Not Signed In");
    openBtn.textContent = "Sign In";
  }
}

function renderSessionStatus(st, { platform = state.authPlatform, fromBackground = false } = {}) {
  const p = platform === "x" ? "x" : "instagram";
  state.sessions[p] = st;

  if (!fromBackground && (st.username || !st.authenticated)) {
    state.sessionSeqs[p] = (state.sessionSeqs[p] || 0) + 1;
    state.resolvingAccounts[p] = false;
  }

  renderHeaderAuthPill();

  if (p !== state.authPlatform) {
    return;
  }

  const box = el("current-session-box");
  const summary = el("session-summary");
  const pathEl = el("session-path");
  const browserEl = el("browser-detected");
  const profileEl = el("browser-profile-status");
  const resetProfileBtn = el("reset-profile-btn");
  const resetStateBar = el("reset-state-bar");

  if (st.browser_path) {
    browserEl.textContent = `Detected browser: ${st.browser_path}`;
    el("browser-login-btn").disabled = false;
  } else {
    browserEl.textContent = "No Chromium browser detected. Use Import Browser or Manual Cookie instead.";
    el("browser-login-btn").disabled = true;
  }

  if (profileEl) {
    if (st.has_browser_profile) {
      profileEl.textContent = "Persistent browser profile saved — future logins reuse your existing session.";
      resetProfileBtn.classList.remove("hidden");
    } else {
      profileEl.textContent = "No persistent browser profile yet — will be created on your first browser login.";
      resetProfileBtn.classList.add("hidden");
    }
  }

  if (resetStateBar) {
    resetStateBar.classList.toggle("hidden", !st.authenticated && !st.has_browser_profile);
  }

  if (st.authenticated) {
    const summaryLabel = st.username
      ? `Signed in as @${st.username}`
      : state.resolvingAccounts[p]
        ? "Checking account…"
        : st.user_id
          ? `Session Saved (ID: ${st.user_id})`
          : "Session Saved";
    box.classList.remove("hidden");
    summary.textContent = summaryLabel;
    pathEl.textContent = st.source || st.path || "";
  } else {
    box.classList.add("hidden");
  }
}

async function refreshPlatformSession(platform, verify = false) {
  const p = platform === "x" ? "x" : "instagram";
  const backend = app();
  if (!backend) {
    setStatusPill("warn", "Not Signed In");
    return;
  }
  const fetchStatus = p === "x" ? backend.GetXSessionStatus : backend.GetSessionStatus;
  if (typeof fetchStatus !== "function") {
    return;
  }
  try {
    const st = await fetchStatus(verify);
    if (!verify && st.authenticated && !st.username && !state.resolvingAccounts[p]) {
      state.resolvingAccounts[p] = true;
      const seq = state.sessionSeqs[p] || 0;
      renderSessionStatus(st, { platform: p, fromBackground: true });
      fetchStatus(true)
        .then((verifiedSt) => {
          if (seq !== (state.sessionSeqs[p] || 0)) return;
          state.resolvingAccounts[p] = false;
          renderSessionStatus(verifiedSt, { platform: p, fromBackground: true });
        })
        .catch(() => {
          if (seq !== (state.sessionSeqs[p] || 0)) return;
          state.resolvingAccounts[p] = false;
          renderSessionStatus(st, { platform: p, fromBackground: true });
        });
      return;
    }
    renderSessionStatus(st, { platform: p });
  } catch (_) {
    if (p === state.authPlatform) {
      setStatusPill("warn", "Session Error");
    }
  }
}

async function refreshSession(verify = false, platform = null) {
  if (platform) {
    return refreshPlatformSession(platform, verify);
  }
  await Promise.all([
    refreshPlatformSession("instagram", verify),
    refreshPlatformSession("x", verify),
  ]);
}

function updateAdvancedIndicator() {
  const dot = el("advanced-indicator");
  if (!dot) return;
  const engineChanged = el("engine-select").value !== "auto";
  const devChecked = Array.from(document.querySelectorAll('#advanced-drawer input[name="format"]:checked')).length > 0;
  dot.classList.toggle("hidden", !engineChanged && !devChecked);
}

export function updateFilterChipCounts() {
  const repliedParents = getBrandRepliedParentIds();
  const base = state.hideNoise ? state.comments.filter((c) => !isNoiseComment(c)) : state.comments;
  const noiseCount = state.comments.filter((c) => isNoiseComment(c)).length;

  const noiseLabel = el("hide-noise-label");
  if (noiseLabel) {
    noiseLabel.textContent = noiseCount > 0 ? `Hide noise (${formatNumber(noiseCount)})` : "Hide noise";
  }

  const all = base.length;
  const top = base.filter((c) => Number(c.like_count ?? 0) > 0).length;
  const questions = base.filter((c) => isQuestionComment(c)).length;
  const intent = base.filter((c) => isIntentComment(c)).length;
  const risk = base.filter((c) => isRiskComment(c)).length;
  const watchlist = base.filter((c) => isWatchlistComment(c)).length;
  const verified = base.filter((c) => Boolean(c.is_verified)).length;
  const replies = base.filter((c) => Boolean(c.is_reply)).length;
  const unanswered = base.filter((c) => isUnansweredComment(c, repliedParents)).length;
  const newSince = base.filter((c) => state.newCommentIds.has(commentKey(c))).length;
  const newPosted = base.filter((c) => state.newlyPostedIds.has(commentKey(c))).length;
  const newCaptured = base.filter((c) => state.newlyCapturedIds.has(commentKey(c))).length;
  const starred = state.comments.filter((c) => state.starredIds.has(commentKey(c))).length;

  const hasWatchlist = getKeywordPacks().watchlist.length > 0;
  const watchlistChip = el("watchlist-chip");
  if (watchlistChip) {
    watchlistChip.classList.toggle("hidden", !hasWatchlist);
    if (!hasWatchlist && state.filter === "watchlist") {
      state.filter = "all";
    }
  }

  const unansweredChip = el("unanswered-chip");
  if (unansweredChip) {
    unansweredChip.classList.toggle("hidden", !state.brandHandle);
    if (!state.brandHandle && state.filter === "unanswered") {
      state.filter = "all";
    }
  }

  const labels = {
    all: `All (${formatNumber(all)})`,
    top: `Top Liked (${formatNumber(top)})`,
    questions: `Questions (${formatNumber(questions)})`,
    intent: `Buying Intent (${formatNumber(intent)})`,
    risk: `Risk / Support (${formatNumber(risk)})`,
    watchlist: `Watchlist (${formatNumber(watchlist)})`,
    verified: `Verified (${formatNumber(verified)})`,
    replies: `Replies (${formatNumber(replies)})`,
    unanswered: `Unanswered (${formatNumber(unanswered)})`,
    new: newPosted + newCaptured > 0
      ? `New or Newly Captured (${formatNumber(newSince)})`
      : `New Since Last Run (${formatNumber(newSince)})`,
    starred: `Starred (${formatNumber(starred)})`,
  };

  document.querySelectorAll("#filter-group .filter-chip").forEach((btn) => {
    const key = btn.dataset.filter;
    if (labels[key]) btn.textContent = labels[key];
    btn.classList.toggle("active", key === state.filter);
  });
}

function renderInsightsPanel() {
  const kwBox = el("insight-keywords");
  const tagBox = el("insight-tags");
  const userBox = el("insight-commenters");
  if (!kwBox || !tagBox || !userBox) return;

  renderVelocityChart(state.comments, () => {
    syncTimeWindowPill();
    renderCommentsTable();
  });

  const kwCounts = new Map();
  const tagCounts = new Map();
  const userCounts = new Map();

  state.comments.forEach((c) => {
    const text = String(c.text || "");
    const uname = normalizeHandle(c.username);
    if (uname && !isBrandComment(c)) {
      userCounts.set(uname, (userCounts.get(uname) || 0) + 1);
    }

    const hashtags = text.match(HASHTAG_RE) || [];
    hashtags.forEach((t) => {
      const k = t.toLowerCase();
      tagCounts.set(k, (tagCounts.get(k) || 0) + 1);
    });
    const mentions = text.match(MENTION_RE) || [];
    mentions.forEach((m) => {
      const k = m.toLowerCase();
      tagCounts.set(k, (tagCounts.get(k) || 0) + 1);
    });

    if (!isNoiseComment(c) && !isBrandComment(c)) {
      const cleaned = text.replace(MENTION_RE, " ").replace(HASHTAG_RE, " ").toLowerCase();
      const words = cleaned.match(/[\p{L}\p{N}]{3,}/gu) || [];
      words.forEach((w) => {
        if (!STOPWORDS.has(w)) {
          kwCounts.set(w, (kwCounts.get(w) || 0) + 1);
        }
      });
    }
  });

  const renderPills = (container, entries, emptyMsg, prefix = "") => {
    if (entries.length === 0) {
      container.innerHTML = `<span class="muted-text small">${emptyMsg}</span>`;
      return;
    }
    container.innerHTML = entries
      .map(
        ([label, count]) =>
          `<button type="button" class="insight-pill" data-query="${escapeHTML(prefix + label)}"><span>${escapeHTML(prefix + label)}</span><span class="pill-count">${formatNumber(count)}</span></button>`
      )
      .join("");
    container.querySelectorAll(".insight-pill").forEach((btn) => {
      btn.addEventListener("click", () => {
        const q = btn.dataset.query || "";
        state.search = q;
        el("search-input").value = q;
        renderCommentsTable();
      });
    });
  };

  const topKw = Array.from(kwCounts.entries()).sort((a, b) => b[1] - a[1]).slice(0, 8);
  const topTags = Array.from(tagCounts.entries()).sort((a, b) => b[1] - a[1]).slice(0, 8);
  const topUsers = Array.from(userCounts.entries()).sort((a, b) => b[1] - a[1]).slice(0, 6);

  renderPills(kwBox, topKw, "No keywords yet");
  renderPills(tagBox, topTags, "No hashtags or @mentions");
  renderPills(userBox, topUsers, "No commenters yet", "@");
}

function syncTimeWindowPill() {
  const pill = el("time-window-pill");
  if (!pill) return;
  if (!state.timeWindow) {
    pill.classList.add("hidden");
    pill.textContent = "";
    return;
  }
  pill.textContent = `Window: ${state.timeWindow.label} ×`;
  pill.classList.remove("hidden");
}

function syncAIFilterPill() {
  const pill = el("ai-filter-pill");
  if (!pill) return;
  if (state.aiEmotionFilter) {
    pill.textContent = `Emotion: ${state.aiEmotionFilter.replace(/_/g, " ")} ×`;
    pill.classList.remove("hidden");
  } else if (state.aiAspectFilter) {
    pill.textContent = `Aspect: ${state.aiAspectFilter} ×`;
    pill.classList.remove("hidden");
  } else {
    pill.classList.add("hidden");
    pill.textContent = "";
  }
}

export function getFilteredAndSortedComments() {
  const q = state.search.trim().toLowerCase();
  const repliedParents = getBrandRepliedParentIds();

  let list = state.comments.filter((c) => {
    if (state.postFilter && c.post_shortcode !== state.postFilter) return false;
    if (state.aiEmotionFilter) {
      const ann = state.aiReport?.annotations?.[commentKey(c)];
      if (!ann || ann.emotion !== state.aiEmotionFilter) return false;
    }
    if (state.aiAspectFilter) {
      const ann = state.aiReport?.annotations?.[commentKey(c)];
      if (!ann || !Array.isArray(ann.aspects) || !ann.aspects.includes(state.aiAspectFilter)) return false;
    }
    if (state.triageFilter) {
      const tag = state.triageMap[commentKey(c)]?.tag || "";
      if (state.triageFilter === "any" ? !tag : tag !== state.triageFilter) return false;
    }
    if (state.hideNoise && state.filter !== "starred" && isNoiseComment(c)) return false;
    if (!commentInTimeWindow(c, state.timeWindow)) return false;
    if (state.filter === "top" && Number(c.like_count ?? 0) <= 0) return false;
    if (state.filter === "questions" && !isQuestionComment(c)) return false;
    if (state.filter === "intent" && !isIntentComment(c)) return false;
    if (state.filter === "risk" && !isRiskComment(c)) return false;
    if (state.filter === "watchlist" && !isWatchlistComment(c)) return false;
    if (state.filter === "verified" && !c.is_verified) return false;
    if (state.filter === "replies" && !c.is_reply) return false;
    if (state.filter === "unanswered" && !isUnansweredComment(c, repliedParents)) return false;
    if (state.filter === "new" && !state.newCommentIds.has(commentKey(c))) return false;
    if (state.filter === "starred" && !state.starredIds.has(commentKey(c))) return false;
    if (q) {
      const userMatch = (c.username || "").toLowerCase().includes(q.replace(/^@/, ""));
      const textMatch = (c.text || "").toLowerCase().includes(q);
      if (!userMatch && !textMatch) return false;
    }
    return true;
  });

  if (
    state.sort === "likes-desc" ||
    ((state.filter === "top" || state.filter === "unanswered" || state.filter === "intent" || state.filter === "risk") &&
      state.sort === "default")
  ) {
    list = [...list].sort((a, b) => Number(b.like_count ?? 0) - Number(a.like_count ?? 0));
  } else if (state.sort === "date-desc") {
    list = [...list].sort((a, b) => String(b.created_at || "").localeCompare(String(a.created_at || "")));
  } else if (state.sort === "date-asc") {
    list = [...list].sort((a, b) => String(a.created_at || "").localeCompare(String(b.created_at || "")));
  }

  return list;
}

export function renderCommentsTable() {
  const filtered = getFilteredAndSortedComments();
  const total = state.comments.length;

  el("table-count").textContent =
    filtered.length === total
      ? `Showing ${formatNumber(total)} comments`
      : `Showing ${formatNumber(filtered.length)} of ${formatNumber(total)}`;
  const hint = el("action-scope-hint");
  if (hint) {
    const activeFilters = [];
    if (state.filter && state.filter !== "all") activeFilters.push(`chip=${state.filter}`);
    if (state.hideNoise) activeFilters.push("noise hidden");
    if (state.search.trim()) activeFilters.push(`search="${state.search.trim()}"`);
    if (state.timeWindow) activeFilters.push(`time window=${state.timeWindow.label}`);
    if (state.postFilter) activeFilters.push(`post=${state.postFilter}`);
    const filterPart = activeFilters.length ? activeFilters.join(", ") : "none";
    hint.innerHTML =
      `Collected: <strong>${formatNumber(total)}</strong> &middot; ` +
      `Filtered view: <strong>${formatNumber(filtered.length)}</strong> (filters: ${escapeHTML(filterPart)})<br>` +
      `Exports: Current View uses the ${formatNumber(filtered.length)} filtered comments; Starred/Triage use the whole collected dataset. ` +
      `Giveaway: uses all ${formatNumber(total)} collected comments, not view filters. ` +
      `AI Insights: uses all ${formatNumber(total)} collected comments (minus noise/hidden and a stratified sample budget), not view filters.`;
  }

  const tbody = el("comments-tbody");
  if (total === 0) {
    el("table-count").textContent = "0 comments collected";
    tbody.innerHTML = `
      <tr class="empty-table-row">
        <td colspan="5">
          <div class="empty-inline">
            <strong>No campaign comments collected yet</strong>
            <p>Paste any Instagram, Threads, X, YouTube, or TikTok URL above and click <strong>Collect Comments</strong> to populate this sheet and export Excel or CSV reports.</p>
          </div>
        </td>
      </tr>`;
    return;
  }
  if (filtered.length === 0) {
    tbody.innerHTML = `
      <tr class="empty-table-row">
        <td colspan="5">
          No comments match the current filter.
          <button type="button" class="btn btn-outline btn-sm" id="clear-filters-btn" style="margin-left:10px">Clear filters</button>
        </td>
      </tr>`;
    const clearBtn = el("clear-filters-btn");
    if (clearBtn) {
      clearBtn.addEventListener("click", () => {
        state.filter = "all";
        state.search = "";
        state.hideNoise = false;
        state.timeWindow = null;
        el("search-input").value = "";
        const noiseToggle = el("hide-noise-toggle");
        if (noiseToggle) noiseToggle.checked = false;
        syncTimeWindowPill();
        updateFilterChipCounts();
        renderInsightsPanel();
        renderCommentsTable();
      });
    }
    return;
  }

  const preview = filtered.slice(0, 500);
  tbody.innerHTML = preview
    .map((c, idx) => {
      const handle = escapeHTML(c.username || "unknown");
      const text = escapeHTML(c.text || "");
      const dateStr = escapeHTML((c.created_at || "").replace("T", " ").replace("Z", ""));
      const key = commentKey(c);
      const isStarred = state.starredIds.has(key);
      const isBrand = isBrandComment(c);
      const isRisk = isRiskComment(c);
      const isIntent = !isRisk && isIntentComment(c);
      const isNew = state.newCommentIds.has(key);
      const isNewlyPosted = state.newlyPostedIds.has(key);
      const isNewlyCaptured = state.newlyCapturedIds.has(key);
      const aiAnn = state.aiReport?.annotations?.[key];
      const triageTag = state.triageMap[key]?.tag || "";
      const triageOptionsHTML = TRIAGE_OPTIONS.map(
        (opt) => `<option value="${opt.value}"${opt.value === triageTag ? " selected" : ""}>${opt.label}</option>`
      ).join("");
      return `
      <tr>
        <td class="col-user">
          <div class="user-cell">
            <span class="user-handle">@${handle}</span>
            ${c.is_verified ? ICONS.verified : ""}
            ${isBrand ? '<span class="brand-badge">Brand</span>' : ""}
            ${c.is_reply ? '<span class="reply-badge">Reply</span>' : ""}
            ${isNew ? `<span class="signal-badge signal-new" title="${isNewlyPosted ? "Comment was created after the previous collection time" : isNewlyCaptured ? "Older comment missing from the previous snapshot (newly captured, not necessarily newly posted)" : "New since the previous snapshot"}">${isNewlyPosted ? "Newly posted" : isNewlyCaptured ? "Newly captured" : "New"}</span>` : ""}
            ${aiAnn ? `<span class="ai-pol-badge ai-pol-${escapeHTML(aiAnn.polarity)}" title="${escapeHTML(aiAnn.driver || "")}">${escapeHTML(aiAnn.emotion.replace(/_/g, " "))}</span>` : ""}
            ${!aiAnn && isRisk ? '<span class="signal-badge signal-risk">Risk</span>' : ""}
            ${!aiAnn && isIntent ? '<span class="signal-badge signal-intent">Intent</span>' : ""}
            ${state.campaignPosts.length > 0 && c.post_shortcode ? `<span class="post-mini-badge">/${escapeHTML(c.post_shortcode)}</span>` : ""}
          </div>
        </td>
        <td class="comment-text">${text}</td>
        <td class="col-likes num">${formatNumber(c.like_count ?? 0)}</td>
        <td class="col-date">${dateStr}</td>
        <td class="col-action">
          <div class="row-actions">
            <select class="triage-select${triageTag ? ` triage-tag-${triageTag}` : ""}" data-key="${escapeHTML(key)}" aria-label="Triage tag">
              ${triageOptionsHTML}
            </select>
            <button type="button" class="star-btn${isStarred ? " starred" : ""}" data-key="${escapeHTML(key)}" title="${isStarred ? "Remove from highlights" : "Star quote for deck"}" aria-pressed="${isStarred}">
              ${ICONS.star}
            </button>
            <button type="button" class="icon-action-btn quote-card-btn" data-idx="${idx}" title="Create slide-ready quote card">
              ${ICONS.quoteCard}
            </button>
            ${c.post_url ? `<button type="button" class="icon-action-btn open-post-btn" data-url="${escapeHTML(c.post_url)}" title="Open post in browser">${ICONS.external}</button>` : ""}
            <button type="button" class="copy-btn" data-idx="${idx}" title="Copy handle and comment">
              ${ICONS.copy}
              <span>Copy</span>
            </button>
          </div>
        </td>
      </tr>`;
    })
    .join("");

  tbody.querySelectorAll(".triage-select").forEach((sel) => {
    sel.addEventListener("change", async () => {
      const key = sel.dataset.key;
      const tag = sel.value;
      const prevNote = state.triageMap[key]?.note || "";
      await saveRowTriage(key, tag, prevNote);
      sel.className = `triage-select${tag ? ` triage-tag-${tag}` : ""}`;
      if (state.triageFilter) renderCommentsTable();
    });
  });

  tbody.querySelectorAll(".open-post-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (btn.dataset.url) openExternalLink(btn.dataset.url);
    });
  });

  tbody.querySelectorAll(".star-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const key = btn.dataset.key;
      if (!key) return;
      if (state.starredIds.has(key)) {
        state.starredIds.delete(key);
      } else {
        state.starredIds.add(key);
      }
      updateFilterChipCounts();
      renderCommentsTable();
    });
  });

  tbody.querySelectorAll(".quote-card-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const item = preview[Number(btn.dataset.idx)];
      if (item && quoteCardAPI) {
        quoteCardAPI.openQuoteCardModal(item);
      }
    });
  });

  tbody.querySelectorAll(".copy-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const item = preview[Number(btn.dataset.idx)];
      if (!item) return;
      const quote = `@${item.username || "unknown"}: ${item.text || ""}`;
      try {
        await navigator.clipboard.writeText(quote);
        btn.classList.add("copied");
        btn.innerHTML = `${ICONS.check}<span>Copied</span>`;
        setTimeout(() => {
          btn.classList.remove("copied");
          btn.innerHTML = `${ICONS.copy}<span>Copy</span>`;
        }, 1400);
      } catch (_) {}
    });
  });
}

function setScrapingUI(active, platform = "") {
  state.scraping = active;
  const scrapeBtn = el("scrape-btn");
  scrapeBtn.disabled = active;
  const labelSpan = scrapeBtn.querySelector("span");
  if (labelSpan) labelSpan.textContent = active ? "Collecting..." : state.batchMode ? "Collect Campaign" : "Collect Comments";

  const batchBtn = el("batch-scrape-btn");
  if (batchBtn) {
    batchBtn.disabled = active;
    batchBtn.textContent = active ? "Collecting..." : "Collect Campaign";
  }

  el("cancel-btn").classList.toggle("hidden", !active);
  el("batch-cancel-btn")?.classList.toggle("hidden", !active);
  el("progress-wrap").classList.toggle("hidden", !active);
  if (active) {
    el("progress-bar").style.width = "10%";
    const targetPlatform =
      platform ||
      (state.batchMode ? "auto" : detectPlatformFromURL(el("post-url")?.value || "") || state.platform);
    const platName = targetPlatform && targetPlatform !== "auto" ? sourceMeta(targetPlatform).name : "";
    el("progress-label").textContent = platName ? `Connecting to ${platName}...` : "Connecting...";
  }
}

function setMarketerToolsEnabled(enabled) {
  ["insights-toggle-btn", "giveaway-open-btn", "copy-ai-prompt-btn", "export-menu-btn"].forEach((id) => {
    const node = el(id);
    if (node) node.disabled = !enabled;
  });
}

function buildAIPrompt() {
  const preferredFile =
    state.lastFiles.find((f) => f.endsWith(".jsonl")) ||
    state.lastFiles.find((f) => f.endsWith(".json")) ||
    state.lastFiles.find((f) => f.endsWith(".csv")) ||
    state.lastFiles[0] ||
    "<path-to-exported-file>";
  const brandFlag = state.brandHandle ? ` with --brand-handle @${state.brandHandle}` : "";
  const postUrl = state.lastMetadata?.post_url || "";
  return [
    `Use the ig-comment-insights skill to analyze the Instagram comments exported at:`,
    `${preferredFile}${postUrl ? `\nPost: ${postUrl}` : ""}`,
    ``,
    `Please run prepare_comments.py${brandFlag}, classify all substantive comments with macro polarity + granular emotions (loved, excited, grateful, amused, frustrated, disappointed, hated, skeptical, confused, curious_purchase_intent, suggestion_request, informational), and produce:`,
    `1. Exact unweighted and like-weighted sentiment & emotion breakdown`,
    `2. Aspect-based analysis showing what specifically makes users love, hate, feel frustrated, or feel confused (with verbatim quote citations)`,
    `3. Top unanswered questions / purchase intent + recommended actions for Community, Content, and Product teams`,
  ].join("\n");
}

export function renderCollectionProvenance(meta = {}) {
  const box = el("collection-provenance");
  if (!box) return;
  const rawSource = String(meta.source_type || meta.engine_used || "").toLowerCase();
  const sourceLabel =
    rawSource === "saved_snapshot"
      ? "Saved snapshot (historical reload - not live data)"
      : rawSource === "import"
        ? "Imported export (previously collected - not live data)"
        : rawSource.includes("batch")
          ? "Live batch scrape"
          : rawSource === "live_scrape" || rawSource === "api" || rawSource === "browser"
            ? "Live scrape"
            : "Live session";
  const collected = String(meta.collected_at || "").replace("T", " ").replace("Z", " UTC");
  const isHistorical = rawSource === "saved_snapshot" || rawSource === "import";
  box.innerHTML = `<span class="badge-chip ${isHistorical ? "badge-ochre" : "badge-emerald"}">${escapeHTML(isHistorical ? "HISTORICAL" : "LIVE")}</span> Source: <strong>${escapeHTML(sourceLabel)}</strong>${collected ? ` &middot; Collected: ${escapeHTML(collected)}` : ""}${isHistorical ? " &middot; counts describe this saved copy, not current post activity" : ""}`;
}

export async function showResults(res) {
  state.comments = res.comments || [];
  state.campaignPosts = res.posts || [];
  state.postFilter = "";
  state.triageFilter = "";
  state.filter = "all";
  state.sort = "default";
  state.search = "";
  state.timeWindow = null;
  state.starredIds = new Set();
  state.lastFiles = res.files || [];
  state.lastMetadata = res.metadata || null;
  state.diffResult = res.diff || null;
  state.lastGiveawayDraw = null;

  await loadTriageForScope(currentTriageScope());

  const datasetShortcode = res.metadata?.shortcode || "";
  if (datasetShortcode) {
    const snapLabel = res.metadata?.snapshot_label || "";
    const base = snapLabel && snapLabel !== datasetShortcode ? `${snapLabel} (${datasetShortcode})` : datasetShortcode;
    updateActiveDatasetLabel(`${base} — ${formatNumber(state.comments.length)} comments`);
  } else {
    updateActiveDatasetLabel(`Live session — ${formatNumber(state.comments.length)} comments`);
  }

  renderCollectionProvenance(res.metadata || {});
  el("stat-count").textContent = formatNumber(res.metadata?.scraped_count ?? state.comments.length);
  el("stat-replies").textContent = formatNumber(res.metadata?.reply_count ?? 0);
  el("stat-users").textContent = formatNumber(res.metadata?.unique_users ?? 0);
  el("stat-elapsed").textContent = `${res.metadata?.elapsed_seconds ?? 0}s`;

  setMarketerToolsEnabled(state.comments.length > 0);
  syncTimeWindowPill();
  renderDiffBanner();
  renderCampaignComparison(() => {
    updateFilterChipCounts();
    renderCommentsTable();
  });

  if (el("triage-filter-select")) el("triage-filter-select").value = "";

  const warnBox = el("warnings-box");
  if (res.metadata?.warnings && res.metadata.warnings.length > 0) {
    showBanner(warnBox, "warn", res.metadata.warnings.join(" | "));
  } else {
    hideBanner(warnBox);
  }

  const fileActions = el("file-actions");
  fileActions.innerHTML = "";
  const backend = app();
  (res.files || []).forEach((filePath) => {
    const name = filePath.split(/[\\/]/).pop();
    const btn = document.createElement("button");
    btn.className = "btn btn-outline btn-sm";
    btn.type = "button";
    btn.innerHTML = `${ICONS.file}<span>Open ${escapeHTML(name)}</span>`;
    btn.addEventListener("click", () => backend && backend.OpenPath(filePath));
    fileActions.appendChild(btn);
  });

  const folderBtn = document.createElement("button");
  folderBtn.className = "btn btn-outline btn-sm";
  folderBtn.type = "button";
  folderBtn.innerHTML = `${ICONS.folder}<span>Open Folder</span>`;
  folderBtn.addEventListener("click", () => backend && backend.OpenPath(el("output-dir").value.trim()));
  fileActions.appendChild(folderBtn);

  el("search-input").value = "";
  el("sort-select").value = "default";

  updateFilterChipCounts();
  renderInsightsPanel();
  renderCommentsTable();
}

function setupExportMenu() {
  const wrap = el("export-menu-wrap");
  const trigger = el("export-menu-btn");
  const menu = el("export-menu");
  const anonToggle = el("export-anonymize-toggle");
  if (!wrap || !trigger || !menu) return;

  const closeMenu = () => {
    menu.classList.add("hidden");
    trigger.setAttribute("aria-expanded", "false");
  };

  trigger.addEventListener("click", (e) => {
    e.stopPropagation();
    const willOpen = menu.classList.contains("hidden");
    menu.classList.toggle("hidden", !willOpen);
    trigger.setAttribute("aria-expanded", String(willOpen));
  });

  document.addEventListener("click", (e) => {
    if (!menu.classList.contains("hidden") && !wrap.contains(e.target)) {
      closeMenu();
    }
  });

  if (anonToggle) {
    anonToggle.addEventListener("change", () => {
      state.anonymizeExport = Boolean(anonToggle.checked);
    });
  }

  const runCuratedExport = async (mode, format) => {
    const b = app();
    let comments;
    if (mode === "starred") {
      comments = state.comments.filter((c) => state.starredIds.has(commentKey(c)));
    } else if (mode === "triage") {
      comments = state.comments.filter((c) => Boolean(state.triageMap[commentKey(c)]?.tag));
    } else {
      comments = getFilteredAndSortedComments();
    }

    if (comments.length === 0) {
      const msg =
        mode === "starred"
          ? "Star at least one comment before exporting Starred Shortlist."
          : mode === "triage"
            ? "Assign at least one triage tag (Lead, Support, FAQ, Testimonial, Replied) before exporting Triage Handoff."
            : "No comments match the current view.";
      showBanner(el("error-banner"), "error", msg);
      closeMenu();
      return;
    }

    hideBanner(el("error-banner"));
    const filterLabel =
      mode === "starred"
        ? "Starred Shortlist"
        : mode === "triage"
          ? "Community Triage Handoff"
          : `${state.filter}${state.hideNoise ? " (noise hidden)" : ""}${state.timeWindow ? ` [${state.timeWindow.label}]` : ""}`;

    if (!b || typeof b.ExportCurated !== "function") {
      showBanner(el("error-banner"), "error", "Desktop backend required to write exported files.");
      closeMenu();
      return;
    }

    try {
      const files = await b.ExportCurated({
        comments,
        metadata: state.lastMetadata || { shortcode: "export" },
        formats: [format],
        output_dir: el("output-dir").value.trim(),
        suffix: mode === "starred" ? "starred" : mode === "triage" ? "triage_handoff" : state.filter || "filtered",
        filter_label: filterLabel,
        anonymize: Boolean(anonToggle?.checked),
        triage_tags: getTriageExportMap(),
      });
      closeMenu();
      flashButtonLabel(trigger, `Exported (${comments.length})`);
      if (files && files[0] && typeof b.OpenPath === "function") {
        b.OpenPath(files[0]);
      }
    } catch (err) {
      closeMenu();
      showBanner(el("error-banner"), "error", String(err));
    }
  };

  el("export-view-xlsx-btn")?.addEventListener("click", () => runCuratedExport("view", "xlsx"));
  el("export-view-csv-btn")?.addEventListener("click", () => runCuratedExport("view", "csv"));
  el("export-starred-xlsx-btn")?.addEventListener("click", () => runCuratedExport("starred", "xlsx"));
  el("export-starred-csv-btn")?.addEventListener("click", () => runCuratedExport("starred", "csv"));
  el("export-triage-xlsx-btn")?.addEventListener("click", () => runCuratedExport("triage", "xlsx"));
  el("export-triage-csv-btn")?.addEventListener("click", () => runCuratedExport("triage", "csv"));
}

function setupKeywordPacksEditor() {
  const intentInput = el("pack-intent-input");
  const riskInput = el("pack-risk-input");
  const watchInput = el("pack-watchlist-input");
  const resetBtn = el("pack-reset-btn");

  const hydrateInputs = () => {
    const p = getKeywordPacks();
    if (intentInput) intentInput.value = p.intent.join(", ");
    if (riskInput) riskInput.value = p.risk.join(", ");
    if (watchInput) watchInput.value = p.watchlist.join(", ");
  };

  hydrateInputs();

  const onPackEdit = () => {
    saveKeywordPacks({
      intent: intentInput?.value || "",
      risk: riskInput?.value || "",
      watchlist: watchInput?.value || "",
    });
    updateFilterChipCounts();
    renderCommentsTable();
  };

  [intentInput, riskInput, watchInput].forEach((inp) => {
    if (inp) inp.addEventListener("input", onPackEdit);
  });

  if (resetBtn) {
    resetBtn.addEventListener("click", () => {
      resetKeywordPacks();
      hydrateInputs();
      updateFilterChipCounts();
      renderCommentsTable();
      flashButtonLabel(resetBtn, "Reset!");
    });
  }
}

function resolveTheme(pref) {
  if (pref === "light" || pref === "dark") return pref;
  const prefersDark = Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
  return prefersDark ? "dark" : "light";
}

function syncWailsTheme(pref, resolved) {
  const rt = window.runtime;
  if (!rt) return;
  try {
    if (pref === "system" && typeof rt.WindowSetSystemDefaultTheme === "function") {
      rt.WindowSetSystemDefaultTheme();
    } else if (pref === "light" && typeof rt.WindowSetLightTheme === "function") {
      rt.WindowSetLightTheme();
    } else if (pref === "dark" && typeof rt.WindowSetDarkTheme === "function") {
      rt.WindowSetDarkTheme();
    }
    if (typeof rt.WindowSetBackgroundColour === "function") {
      if (resolved === "dark") {
        rt.WindowSetBackgroundColour(17, 17, 19, 255);
      } else {
        rt.WindowSetBackgroundColour(255, 255, 255, 255);
      }
    }
  } catch (_) {}
}

function applyTheme(pref, persist = false) {
  const normalized = pref === "light" || pref === "dark" || pref === "system" ? pref : "system";
  state.themePref = normalized;
  const resolved = resolveTheme(normalized);
  const root = document.documentElement;
  root.dataset.themePref = normalized;
  root.dataset.theme = resolved;

  if (persist) {
    try {
      localStorage.setItem(THEME_STORAGE_KEY, normalized);
    } catch (_) {}
  }

  const meta = THEME_META[normalized];
  const trigger = el("theme-trigger");
  const iconEl = el("theme-trigger-icon");
  const labelEl = el("theme-trigger-label");
  if (iconEl) iconEl.innerHTML = meta.icon;
  if (labelEl) labelEl.textContent = meta.shortLabel;
  if (trigger) {
    const suffix = normalized === "system" ? ` (${resolved === "dark" ? "Dark" : "Light"})` : "";
    trigger.setAttribute("aria-label", `Theme: ${meta.fullLabel}${suffix}`);
  }

  document.querySelectorAll("#theme-menu .theme-option").forEach((opt) => {
    const isSelected = opt.dataset.themeValue === normalized;
    opt.setAttribute("aria-checked", String(isSelected));
  });

  syncWailsTheme(normalized, resolved);
}

function setupThemeMenu() {
  const wrap = el("theme-menu-wrap");
  const trigger = el("theme-trigger");
  const menu = el("theme-menu");
  if (!wrap || !trigger || !menu) return;

  const options = Array.from(menu.querySelectorAll(".theme-option"));
  let saved = "system";
  try {
    const raw = localStorage.getItem(THEME_STORAGE_KEY);
    if (raw === "light" || raw === "dark" || raw === "system") saved = raw;
  } catch (_) {}
  applyTheme(saved, false);

  const isOpen = () => !menu.classList.contains("hidden");

  const closeMenu = (restoreFocus = false) => {
    if (!isOpen()) return;
    menu.classList.add("hidden");
    trigger.setAttribute("aria-expanded", "false");
    if (restoreFocus) trigger.focus();
  };

  const openMenu = (focusItem = false) => {
    menu.classList.remove("hidden");
    trigger.setAttribute("aria-expanded", "true");
    if (focusItem) {
      const current = options.find((o) => o.dataset.themeValue === state.themePref) || options[0];
      if (current) current.focus();
    }
  };

  trigger.addEventListener("click", (e) => {
    e.stopPropagation();
    if (isOpen()) {
      closeMenu(false);
    } else {
      openMenu(false);
    }
  });

  trigger.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      openMenu(true);
    }
  });

  options.forEach((opt, idx) => {
    opt.addEventListener("click", () => {
      applyTheme(opt.dataset.themeValue, true);
      closeMenu(true);
    });
    opt.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        options[(idx + 1) % options.length].focus();
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        options[(idx - 1 + options.length) % options.length].focus();
      } else if (e.key === "Home") {
        e.preventDefault();
        options[0].focus();
      } else if (e.key === "End") {
        e.preventDefault();
        options[options.length - 1].focus();
      } else if (e.key === "Escape") {
        e.preventDefault();
        closeMenu(true);
      } else if (e.key === "Tab") {
        closeMenu(false);
      }
    });
  });

  document.addEventListener("click", (e) => {
    if (isOpen() && !wrap.contains(e.target)) {
      closeMenu(false);
    }
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && isOpen()) {
      closeMenu(true);
    }
  });

  if (window.matchMedia) {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onSystemChange = () => {
      if (state.themePref === "system") {
        applyTheme("system", false);
      }
    };
    if (typeof mq.addEventListener === "function") {
      mq.addEventListener("change", onSystemChange);
    } else if (typeof mq.addListener === "function") {
      mq.addListener(onSystemChange);
    }
  }
}

export async function openExternalLink(rawURL) {
  const target = String(rawURL || "").trim();
  if (!target) return;

  const backend = app();
  if (backend && typeof backend.OpenExternalURL === "function") {
    try {
      await backend.OpenExternalURL(target);
      return;
    } catch (_) {}
  }

  if (window.runtime && typeof window.runtime.BrowserOpenURL === "function") {
    try {
      window.runtime.BrowserOpenURL(target);
      return;
    } catch (_) {}
  }

  window.open(target, "_blank", "noopener,noreferrer");
}

function formatURLWithBreaks(rawURL) {
  return escapeHTML(rawURL).replace(/\//g, "/<wbr>");
}

function renderAppInfo(info) {
  const merged = { ...DEFAULT_APP_INFO, ...(info || {}) };
  const verEl = el("about-version-text");
  const commitEl = el("about-commit-badge");
  const licenseEl = el("about-license-text");

  if (verEl) verEl.textContent = merged.version || DEFAULT_APP_INFO.version;
  if (commitEl) {
    const rev = String(merged.commit || "").trim();
    if (rev) {
      commitEl.textContent = rev;
      commitEl.title = merged.build_date ? `Commit ${rev} (${merged.build_date})` : `Commit ${rev}`;
      commitEl.classList.remove("hidden");
    } else {
      commitEl.textContent = "";
      commitEl.removeAttribute("title");
      commitEl.classList.add("hidden");
    }
  }
  if (licenseEl) {
    licenseEl.textContent = `Free · ${merged.license || DEFAULT_APP_INFO.license}`;
  }

  const repoURL = merged.repo_url || DEFAULT_APP_INFO.repo_url;
  const appreciateURL = merged.appreciate_url || DEFAULT_APP_INFO.appreciate_url;

  const repoLink = el("about-repo-link");
  const repoBtn = el("about-repo-btn");
  if (repoLink) {
    repoLink.href = repoURL;
    repoLink.dataset.externalUrl = repoURL;
    repoLink.innerHTML = formatURLWithBreaks(repoURL);
  }
  if (repoBtn) repoBtn.dataset.externalUrl = repoURL;

  const appreciateLink = el("about-appreciate-link");
  const appreciateBtn = el("about-appreciate-btn");
  if (appreciateLink) {
    appreciateLink.href = appreciateURL;
    appreciateLink.dataset.externalUrl = appreciateURL;
    appreciateLink.innerHTML = formatURLWithBreaks(appreciateURL);
  }
  if (appreciateBtn) appreciateBtn.dataset.externalUrl = appreciateURL;
}

async function refreshAppInfo() {
  const backend = app();
  if (!backend || typeof backend.GetAppInfo !== "function") {
    renderAppInfo(DEFAULT_APP_INFO);
    return;
  }
  try {
    const info = await backend.GetAppInfo();
    renderAppInfo(info);
  } catch (_) {
    renderAppInfo(DEFAULT_APP_INFO);
  }
}

async function init() {
  setupThemeMenu();
  setupExportMenu();
  setupKeywordPacksEditor();
  const { closeGiveawayModal } = setupGiveawayModal();
  quoteCardAPI = setupQuoteCardModal();
  setupBatchControls(() => {
    updateFilterChipCounts();
    renderCommentsTable();
  });
  historyAPI = setupHistoryDrawer((snap) => {
    showResults({
      metadata: {
        ...(snap.metadata || {}),
        snapshot_label: snap.label || snap.shortcode || "",
        collected_at: snap.entry?.scraped_at || snap.metadata?.collected_at || "",
        source_type: "saved_snapshot",
      },
      posts: snap.posts || [],
      comments: snap.comments || [],
      files: snap.files || [],
      diff: null,
    });
  });
  aiInsightsAPI = setupAIInsightsModal(
    () => {
      syncAIFilterPill();
      renderCommentsTable();
    },
    () => {
      syncAIFilterPill();
      updateFilterChipCounts();
      renderCommentsTable();
    }
  );
  audienceAPI = setupAudienceWorkspace();
  contentAPI = setupContentWorkspace();
  campaignsAPI = setupCampaignsWorkspace();
  reportsAPI = setupReportsWorkspace();
  listeningAPI = setupListeningWorkspace();
  inboxAPI = setupInboxWorkspace();
  intelligenceAPI = setupIntelligenceWorkspace();
  settingsAPI = setupSettingsWorkspace(() => {
    dashboardAPI?.refreshAll();
    inboxAPI?.refreshAll();
    intelligenceAPI?.refreshAll();
    audienceAPI?.refreshSnapshots();
    contentAPI?.refreshAll();
    campaignsAPI?.refreshAll();
    reportsAPI?.refreshAll();
    listeningAPI?.refreshAll();
  });
  importAPI = setupImportModal((snap, comments) => {
    showResults({
      metadata: {
        shortcode: snap.label || snap.shortcode || "Imported",
        snapshot_label: snap.label || snap.shortcode || "",
        engine_used: "import",
        source_type: "import",
        collected_at: snap.collected_at || snap.entry?.scraped_at || "",
        scraped_count: comments.length,
        reply_count: snap.reply_count || 0,
        unique_users: snap.unique_users || 0,
        elapsed_seconds: 0,
        warnings: snap.warnings || [],
      },
      comments,
      files: [],
      diff: null,
    });
    updateActiveDatasetLabel(`${snap.label || snap.shortcode || "Imported"} — ${formatNumber(comments.length)} comments`);
    audienceAPI?.refreshSnapshots();
  });
  navAPI = setupWorkspaceNavigation((ws) => {
    if (ws === "dashboard") {
      dashboardAPI?.refreshAll();
    } else if (ws === "inbox") {
      inboxAPI?.refreshAll();
    } else if (ws === "intelligence") {
      intelligenceAPI?.refreshAll();
    } else if (ws === "audience") {
      audienceAPI?.refreshSnapshots();
    } else if (ws === "content") {
      contentAPI?.refreshAll();
    } else if (ws === "campaigns") {
      campaignsAPI?.refreshAll();
    } else if (ws === "reports") {
      reportsAPI?.refreshAll();
    } else if (ws === "listening") {
      listeningAPI?.refreshAll();
    } else if (ws === "settings") {
      settingsAPI?.refreshAll();
    }
  });
  dashboardAPI = setupDashboardWorkspace(navAPI);
  settingsAPI?.refreshWorkspaces();

  // Expose testing/debug hook for browser sanity verification
  window.__IG_SCRAPER_DEBUG__ = { state, showResults, setBatchMode, applyAIReportBundle, renderACPAgentsList: aiInsightsAPI.renderACPAgentsList, navAPI };

  const backend = app();

  if (backend) {
    try {
      el("output-dir").value = await backend.DefaultOutputDir();
    } catch (_) {}
  } else {
    el("output-dir").value = "~/Downloads/ig-scraper";
  }

  await Promise.all([refreshSession(false), refreshAppInfo()]);

  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("scrape:progress", (ev) => {
      if (!state.scraping) return;
      const scraped = ev.scraped_count || 0;
      const target = state.limit > 0 ? state.limit : ev.total_reported || 0;
      if (target > 0) {
        const pct = Math.min(98, Math.max(8, Math.round((scraped / target) * 100)));
        el("progress-bar").style.width = `${pct}%`;
        el("progress-label").textContent = `${formatNumber(scraped)} / ~${formatNumber(target)} (${ev.stage || "api"})`;
      } else {
        el("progress-bar").style.width = "50%";
        el("progress-label").textContent = `${formatNumber(scraped)} collected (${ev.stage || "api"})`;
      }
    });

    window.runtime.EventsOn("scrape:batch-progress", (ev) => {
      if (!state.scraping) return;
      const total = Math.max(1, ev.total_posts || 1);
      const idx = Math.max(1, ev.post_index || 1);
      const pct = Math.min(98, Math.max(8, Math.round(((idx - 0.5) / total) * 100)));
      el("progress-bar").style.width = `${pct}%`;
      el("progress-label").textContent = ev.message || `Post ${idx}/${total} (${ev.shortcode || ""}) — ${ev.status}`;
    });
  }

  // Collapsible Advanced settings drawer
  el("advanced-toggle-btn").addEventListener("click", () => {
    const drawer = el("advanced-drawer");
    const willOpen = drawer.classList.contains("hidden");
    drawer.classList.toggle("hidden", !willOpen);
    el("advanced-toggle-btn").setAttribute("aria-expanded", String(willOpen));
  });

  el("engine-select").addEventListener("change", updateAdvancedIndicator);
  document.querySelectorAll('#advanced-drawer input[name="format"]').forEach((input) => {
    input.addEventListener("change", updateAdvancedIndicator);
  });

  // URL offline validation
  let validateTimer;
  const runURLValidation = async (val) => {
    const hint = el("url-hint");
    if (!val) {
      hint.className = "url-hint";
      hint.textContent = sourceMeta(state.platform).hint;
      return;
    }
    const b = app();
    if (!b) return;
    const platArg = state.platform === "auto" ? "" : state.platform;
    const res =
      typeof b.ValidatePostURLForPlatform === "function"
        ? await b.ValidatePostURLForPlatform(val, platArg)
        : await b.ValidatePostURL(val);
    if (res.valid) {
      const platLabel = sourceMeta(res.platform).name;
      hint.className = "url-hint ok";
      hint.textContent = `Valid ${platLabel} target · ID ${res.shortcode}`;
    } else {
      hint.className = "url-hint err";
      hint.textContent = res.error || "Invalid URL or post ID";
    }
  };

  el("post-url").addEventListener("input", (e) => {
    clearTimeout(validateTimer);
    const val = e.target.value.trim();
    const detected = detectPlatformFromURL(val);
    if (detected && state.platform !== "auto" && state.platform !== detected) {
      setActiveSource(detected);
    }
    if (!val) {
      const hint = el("url-hint");
      hint.className = "url-hint";
      hint.textContent = sourceMeta(state.platform).hint;
      return;
    }
    validateTimer = setTimeout(() => {
      runURLValidation(val);
    }, 180);
  });

  const sourceGroup = el("source-group");
  if (sourceGroup) {
    sourceGroup.addEventListener("click", (e) => {
      const btn = e.target.closest(".seg-btn");
      if (!btn) return;
      setActiveSource(btn.dataset.platform || "auto");
      const currentVal = el("post-url")?.value?.trim() || "";
      if (currentVal) {
        clearTimeout(validateTimer);
        runURLValidation(currentVal);
      }
    });
  }

  el("post-url").addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !state.scraping) {
      el("scrape-btn").click();
    }
  });

  el("limit-group").addEventListener("click", (e) => {
    const btn = e.target.closest(".seg-btn");
    if (!btn) return;
    el("limit-group").querySelectorAll(".seg-btn").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    state.limit = Number(btn.dataset.limit);
  });

  el("choose-folder-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    try {
      const dir = await b.SelectOutputFolder();
      if (dir) el("output-dir").value = dir;
    } catch (_) {}
  });

  el("scrape-btn").addEventListener("click", async () => {
    hideBanner(el("error-banner"));
    const postURL = el("post-url").value.trim();
    if (!postURL) {
      showBanner(el("error-banner"), "error", "Paste a supported post or video URL before collecting comments.");
      el("post-url").focus();
      return;
    }

    const formats = Array.from(document.querySelectorAll('input[name="format"]:checked')).map((i) => i.value);
    if (formats.length === 0) {
      showBanner(el("error-banner"), "error", "Select at least one export format (Excel, CSV, JSON, or JSONL).");
      return;
    }

    const b = app();
    if (!b) {
      showBanner(el("error-banner"), "error", "Desktop backend unavailable in standalone browser preview.");
      return;
    }

    const detected = detectPlatformFromURL(postURL);
    if (detected && state.platform !== "auto" && state.platform !== detected) {
      setActiveSource(detected);
    }

    setScrapingUI(true);
    try {
      const res = await b.StartScrape({
        post_url: postURL,
        platform: state.platform === "auto" ? "" : state.platform,
        limit: state.limit,
        include_replies: el("include-replies").checked,
        engine: el("engine-select").value,
        headed: false,
        formats,
        output_dir: el("output-dir").value.trim(),
      });

      el("progress-bar").style.width = "100%";
      showResults(res);
    } catch (err) {
      const msg = String(err);
      if (/(?:x\.com|twitter\.com)/i.test(postURL) && /(?:login|auth_token|ct0|401|403|auth)/i.test(msg)) {
        state.authPlatform = "x";
      }
      showBanner(el("error-banner"), "error", msg);
    } finally {
      setScrapingUI(false);
    }
  });

  el("cancel-btn").addEventListener("click", () => {
    const b = app();
    if (b) b.CancelScrape();
  });

  el("batch-cancel-btn")?.addEventListener("click", () => {
    const b = app();
    if (b) b.CancelScrape();
  });

  el("batch-scrape-btn")?.addEventListener("click", async () => {
    hideBanner(el("error-banner"));
    const urls = parseBatchLines(el("batch-urls")?.value || "");
    if (urls.length === 0) {
      showBanner(el("error-banner"), "error", "Paste at least one supported post or video URL in the campaign queue.");
      el("batch-urls")?.focus();
      return;
    }

    const formats = Array.from(document.querySelectorAll('input[name="format"]:checked')).map((i) => i.value);
    if (formats.length === 0) {
      showBanner(el("error-banner"), "error", "Select at least one export format.");
      return;
    }

    const b = app();
    if (!b || typeof b.StartBatchScrape !== "function") {
      showBanner(el("error-banner"), "error", "Desktop backend unavailable in standalone browser preview.");
      return;
    }

    setScrapingUI(true);
    try {
      const res = await b.StartBatchScrape({
        campaign_name: el("campaign-name-input")?.value?.trim() || "",
        post_urls: urls,
        limit: state.limit,
        include_replies: el("include-replies").checked,
        engine: el("engine-select").value,
        headed: false,
        formats,
        output_dir: el("output-dir").value.trim(),
        delay_between: 3,
      });
      el("progress-bar").style.width = "100%";
      await showResults(res);
    } catch (err) {
      showBanner(el("error-banner"), "error", String(err));
    } finally {
      setScrapingUI(false);
    }
  });

  el("triage-filter-select")?.addEventListener("change", (e) => {
    state.triageFilter = e.target.value;
    renderCommentsTable();
  });

  el("filter-group").addEventListener("click", (e) => {
    const chip = e.target.closest(".filter-chip");
    if (!chip) return;
    state.filter = chip.dataset.filter;
    document.querySelectorAll("#filter-group .filter-chip").forEach((b) => {
      b.classList.toggle("active", b === chip);
    });
    renderCommentsTable();
  });

  el("time-window-pill")?.addEventListener("click", () => {
    state.timeWindow = null;
    syncTimeWindowPill();
    renderInsightsPanel();
    renderCommentsTable();
  });

  el("ai-filter-pill")?.addEventListener("click", () => {
    state.aiEmotionFilter = "";
    state.aiAspectFilter = "";
    syncAIFilterPill();
    renderCommentsTable();
  });

  el("search-input").addEventListener("input", (e) => {
    state.search = e.target.value;
    renderCommentsTable();
  });

  const noiseToggle = el("hide-noise-toggle");
  if (noiseToggle) {
    noiseToggle.addEventListener("change", (e) => {
      state.hideNoise = Boolean(e.target.checked);
      updateFilterChipCounts();
      renderCommentsTable();
    });
  }

  // Brand @handle (persisted in localStorage)
  const brandInput = el("brand-handle-input");
  const brandClear = el("brand-handle-clear");
  const syncBrandHandle = (raw, persist = true) => {
    state.brandHandle = normalizeHandle(raw);
    if (brandClear) brandClear.classList.toggle("hidden", !state.brandHandle);
    if (persist) {
      try {
        if (state.brandHandle) {
          localStorage.setItem(BRAND_HANDLE_STORAGE_KEY, state.brandHandle);
        } else {
          localStorage.removeItem(BRAND_HANDLE_STORAGE_KEY);
        }
      } catch (_) {}
    }
    updateFilterChipCounts();
    renderInsightsPanel();
    renderCommentsTable();
  };
  try {
    const savedBrand = localStorage.getItem(BRAND_HANDLE_STORAGE_KEY) || "";
    if (savedBrand && brandInput) {
      brandInput.value = `@${savedBrand}`;
      state.brandHandle = normalizeHandle(savedBrand);
      if (brandClear) brandClear.classList.remove("hidden");
    }
  } catch (_) {}
  if (brandInput) {
    brandInput.addEventListener("input", (e) => syncBrandHandle(e.target.value, true));
  }
  if (brandClear) {
    brandClear.addEventListener("click", () => {
      if (brandInput) brandInput.value = "";
      syncBrandHandle("", true);
    });
  }

  const insightsToggleBtn = el("insights-toggle-btn");
  if (insightsToggleBtn) {
    insightsToggleBtn.addEventListener("click", () => {
      const drawer = el("insights-drawer");
      if (!drawer) return;
      const willOpen = drawer.classList.contains("hidden");
      drawer.classList.toggle("hidden", !willOpen);
      insightsToggleBtn.setAttribute("aria-expanded", String(willOpen));
      if (willOpen) renderInsightsPanel();
    });
  }

  const copyHighlightsBtn = el("copy-highlights-btn");
  if (copyHighlightsBtn) {
    copyHighlightsBtn.addEventListener("click", async () => {
      let chosen = state.comments.filter((c) => state.starredIds.has(commentKey(c)));
      let heading = "Starred Comment Highlights";
      if (chosen.length === 0) {
        chosen = [...state.comments]
          .filter((c) => !isNoiseComment(c) && !isBrandComment(c))
          .sort((a, b) => Number(b.like_count ?? 0) - Number(a.like_count ?? 0))
          .slice(0, 5);
        heading = "Top 5 Liked Comment Highlights";
      }
      if (chosen.length === 0) return;
      const md = [
        `### ${heading}`,
        ...chosen.map(
          (c) =>
            `- **@${c.username || "unknown"}**${c.is_verified ? " [Verified]" : ""} (${formatNumber(c.like_count ?? 0)} likes): "${String(c.text || "").replace(/\s+/g, " ").trim()}"`
        ),
      ].join("\n");
      try {
        await navigator.clipboard.writeText(md);
        flashButtonLabel(copyHighlightsBtn, `Copied ${chosen.length} quotes`);
      } catch (_) {}
    });
  }

  el("open-top-quote-card-btn")?.addEventListener("click", () => {
    const starred = state.comments.find((c) => state.starredIds.has(commentKey(c)));
    const top =
      starred ||
      [...state.comments]
        .filter((c) => !isNoiseComment(c) && !isBrandComment(c))
        .sort((a, b) => Number(b.like_count ?? 0) - Number(a.like_count ?? 0))[0] ||
      state.comments[0];
    if (top && quoteCardAPI) {
      quoteCardAPI.openQuoteCardModal(top);
    }
  });

  const copyAIPromptBtn = el("copy-ai-prompt-btn");
  if (copyAIPromptBtn) {
    copyAIPromptBtn.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(buildAIPrompt());
        flashButtonLabel(copyAIPromptBtn, "Prompt Copied");
      } catch (_) {}
    });
  }

  // Sort select & clickable Likes column header
  const syncSortIndicators = () => {
    const likesBtn = el("sort-likes-btn");
    if (likesBtn) {
      likesBtn.classList.toggle("active", state.sort === "likes-desc");
    }
  };

  el("sort-select").addEventListener("change", (e) => {
    state.sort = e.target.value;
    syncSortIndicators();
    renderCommentsTable();
  });

  const sortLikesBtn = el("sort-likes-btn");
  if (sortLikesBtn) {
    sortLikesBtn.addEventListener("click", () => {
      state.sort = state.sort === "likes-desc" ? "default" : "likes-desc";
      el("sort-select").value = state.sort;
      syncSortIndicators();
      renderCommentsTable();
    });
  }

  const hidePermissionActions = () => {
    const node = el("permission-actions");
    if (node) node.classList.add("hidden");
  };

  const closeAuthModal = () => {
    el("auth-modal").classList.add("hidden");
  };

  // About App Modal
  let lastAboutTrigger = null;
  const aboutModal = el("about-modal");
  const openAboutBtn = el("open-about-btn");
  const closeAboutBtn = el("close-about-btn");

  const closeAboutModal = (restoreFocus = false) => {
    if (!aboutModal || aboutModal.classList.contains("hidden")) return;
    aboutModal.classList.add("hidden");
    if (openAboutBtn) openAboutBtn.setAttribute("aria-expanded", "false");
    if (restoreFocus && lastAboutTrigger && typeof lastAboutTrigger.focus === "function") {
      lastAboutTrigger.focus();
    }
    lastAboutTrigger = null;
  };

  const openAboutModal = () => {
    if (!aboutModal) return;
    closeAuthModal();
    closeGiveawayModal();
    if (quoteCardAPI) quoteCardAPI.closeQuoteCardModal();
    const themeMenu = el("theme-menu");
    const themeTrigger = el("theme-trigger");
    if (themeMenu && !themeMenu.classList.contains("hidden")) {
      themeMenu.classList.add("hidden");
      if (themeTrigger) themeTrigger.setAttribute("aria-expanded", "false");
    }

    lastAboutTrigger = document.activeElement;
    aboutModal.classList.remove("hidden");
    if (openAboutBtn) openAboutBtn.setAttribute("aria-expanded", "true");
    refreshAppInfo();
    const dialogBox = aboutModal.querySelector(".about-modal");
    if (dialogBox) {
      dialogBox.focus();
    } else if (closeAboutBtn) {
      closeAboutBtn.focus();
    }
  };

  if (openAboutBtn) openAboutBtn.addEventListener("click", openAboutModal);
  if (closeAboutBtn) closeAboutBtn.addEventListener("click", () => closeAboutModal(true));
  if (aboutModal) {
    aboutModal.addEventListener("click", (e) => {
      if (e.target === aboutModal) closeAboutModal(true);
    });
    aboutModal.querySelectorAll("[data-external-url]").forEach((node) => {
      node.addEventListener("click", (e) => {
        e.preventDefault();
        openExternalLink(node.dataset.externalUrl);
      });
    });
  }

  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("app:open-about", openAboutModal);
  }
  if (window.location.hash === "#about") openAboutModal();

  const selectAuthPlatform = (platform) => {
    const p = platform === "x" ? "x" : "instagram";
    state.authPlatform = p;
    applyAuthPlatformCopy(p);
    el("manual-session-id").value = "";
    el("manual-csrf").value = "";
    hideBanner(el("auth-feedback"));
    hidePermissionActions();
    if (state.sessions[p]) {
      renderSessionStatus(state.sessions[p], { platform: p, fromBackground: true });
    } else {
      el("current-session-box").classList.add("hidden");
    }
    refreshSession(false, p);
  };

  document.querySelectorAll("#auth-modal .platform-switch-btn").forEach((btn) => {
    btn.addEventListener("click", () => selectAuthPlatform(btn.dataset.authPlatform));
  });

  const closeAuthMenu = () => {
    const menu = el("auth-menu");
    const trigger = el("auth-pill");
    if (menu) menu.classList.add("hidden");
    if (trigger) trigger.setAttribute("aria-expanded", "false");
  };

  const openAuthModalForPlatform = (platform = null) => {
    closeAuthMenu();
    closeAboutModal(false);
    hideBanner(el("auth-feedback"));
    hidePermissionActions();
    if (platform === "instagram" || platform === "x") {
      state.authPlatform = platform;
    } else {
      const currentURL = el("url-input")?.value || "";
      if (/(?:x\.com|twitter\.com)/i.test(currentURL)) {
        state.authPlatform = "x";
      }
    }
    applyAuthPlatformCopy(state.authPlatform);
    el("auth-modal").classList.remove("hidden");
    refreshSession(false);
  };

  const authPill = el("auth-pill");
  const authMenu = el("auth-menu");
  const authMenuWrap = el("auth-menu-wrap");
  if (authPill && authMenu) {
    authPill.addEventListener("click", (e) => {
      e.stopPropagation();
      const willOpen = authMenu.classList.contains("hidden");
      if (willOpen) {
        const themeMenu = el("theme-menu");
        const themeTrigger = el("theme-trigger");
        if (themeMenu) themeMenu.classList.add("hidden");
        if (themeTrigger) themeTrigger.setAttribute("aria-expanded", "false");
        authMenu.classList.remove("hidden");
        authPill.setAttribute("aria-expanded", "true");
      } else {
        closeAuthMenu();
      }
    });

    authMenu.querySelectorAll(".auth-menu-item").forEach((item) => {
      item.addEventListener("click", () => {
        openAuthModalForPlatform(item.dataset.authMenuPlatform);
      });
    });

    document.addEventListener("click", (e) => {
      if (authMenuWrap && !authMenuWrap.contains(e.target)) {
        closeAuthMenu();
      }
    });
  }

  el("open-auth-btn").addEventListener("click", () => openAuthModalForPlatform());

  el("close-auth-btn").addEventListener("click", closeAuthModal);
  el("auth-modal").addEventListener("click", (e) => {
    if (e.target === el("auth-modal")) closeAuthModal();
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      closeAuthMenu();
      if (aboutModal && !aboutModal.classList.contains("hidden")) closeAboutModal(true);
      if (!el("auth-modal").classList.contains("hidden")) closeAuthModal();
      closeGiveawayModal();
      if (quoteCardAPI) quoteCardAPI.closeQuoteCardModal();
      if (historyAPI) historyAPI.closeHistoryDrawer();
      if (aiInsightsAPI) aiInsightsAPI.closeAIModal();
      if (importAPI) importAPI.closeImportModal();
    }
  });

  const switchAuthTab = (tab) => {
    document.querySelectorAll("#auth-modal .tab-btn").forEach((b) => {
      const isActive = b.dataset.tab === tab;
      b.classList.toggle("active", isActive);
      b.setAttribute("aria-selected", String(isActive));
    });
    el("tab-import").classList.toggle("hidden", tab !== "import");
    el("tab-browser").classList.toggle("hidden", tab !== "browser");
    el("tab-manual").classList.toggle("hidden", tab !== "manual");
    hideBanner(el("auth-feedback"));
    hidePermissionActions();
  };

  document.querySelectorAll("#auth-modal .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => switchAuthTab(btn.dataset.tab));
  });

  el("import-browser-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    const copy = AUTH_PLATFORM_COPY[platform];
    hideBanner(el("auth-feedback"));
    hidePermissionActions();
    const selectedBrowser = el("import-browser-select").value;
    el("import-browser-btn").disabled = true;
    el("import-browser-btn").textContent = "Scanning browsers...";
    try {
      const st =
        platform === "x"
          ? await b.ImportXBrowserSession(selectedBrowser)
          : await b.ImportBrowserSession(selectedBrowser);
      renderSessionStatus(st, { platform });
      if (st.verified) {
        showBanner(
          el("auth-feedback"),
          "ok",
          st.username
            ? `Signed in to ${copy.label} as @${st.username}. (${st.message || "Imported from browser"})`
            : st.message || `${copy.label} session imported from browser.`
        );
      } else {
        showBanner(
          el("auth-feedback"),
          "warn",
          st.message || `Session imported, but could not verify live against ${copy.label}.`
        );
      }
    } catch (err) {
      const msg = String(err);
      showBanner(el("auth-feedback"), "error", msg);
      if (msg.toLowerCase().includes("full disk access") || msg.toLowerCase().includes("operation not permitted")) {
        el("permission-actions").classList.remove("hidden");
      }
    } finally {
      el("import-browser-btn").disabled = false;
      el("import-browser-btn").textContent = "Import from Browser";
    }
  });

  el("open-fda-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    try {
      await b.OpenFullDiskAccessSettings();
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    }
  });

  el("switch-browser-login-btn").addEventListener("click", () => switchAuthTab("browser"));

  el("browser-login-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    const copy = AUTH_PLATFORM_COPY[platform];
    hideBanner(el("auth-feedback"));
    el("browser-login-btn").disabled = true;
    el("browser-login-btn").textContent = copy.browserWaitingBtn;
    el("cancel-login-btn").classList.remove("hidden");
    try {
      const st = platform === "x" ? await b.LoginXWithBrowser() : await b.LoginWithBrowser();
      renderSessionStatus(st, { platform });
      showBanner(
        el("auth-feedback"),
        "ok",
        st.username ? `Signed in to ${copy.label} as @${st.username}.` : `${copy.label} session saved locally.`
      );
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    } finally {
      el("browser-login-btn").disabled = false;
      el("browser-login-btn").textContent = AUTH_PLATFORM_COPY[state.authPlatform].browserLoginBtn;
      el("cancel-login-btn").classList.add("hidden");
    }
  });

  el("reset-profile-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    hideBanner(el("auth-feedback"));
    try {
      const st = platform === "x" ? await b.ResetXBrowserProfile() : await b.ResetBrowserProfile();
      renderSessionStatus(st, { platform });
      showBanner(el("auth-feedback"), "ok", "Persistent browser profile cleared. Next browser login will start fresh.");
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    }
  });

  el("cancel-login-btn").addEventListener("click", () => {
    const b = app();
    if (b) b.CancelLogin();
  });

  el("verify-session-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    const copy = AUTH_PLATFORM_COPY[platform];
    hideBanner(el("auth-feedback"));
    el("verify-session-btn").disabled = true;
    el("verify-session-btn").textContent = "Checking...";
    try {
      const st = platform === "x" ? await b.GetXSessionStatus(true) : await b.GetSessionStatus(true);
      renderSessionStatus(st, { platform });
      if (st.verified) {
        showBanner(
          el("auth-feedback"),
          "ok",
          st.username ? `${copy.label} session is active (@${st.username}).` : `${copy.label} session is active.`
        );
      } else {
        showBanner(
          el("auth-feedback"),
          "warn",
          `${st.message || `Session was refused by ${copy.label}.`} Use Reset Login State to sign in fresh.`
        );
      }
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    } finally {
      el("verify-session-btn").disabled = false;
      el("verify-session-btn").textContent = "Verify";
    }
  });

  el("toggle-session-vis").addEventListener("click", () => {
    const inp = el("manual-session-id");
    const isPwd = inp.type === "password";
    inp.type = isPwd ? "text" : "password";
    el("toggle-session-vis").textContent = isPwd ? "Hide" : "Show";
  });

  el("save-manual-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    hideBanner(el("auth-feedback"));
    const primary = el("manual-session-id").value.trim();
    const secondary = el("manual-csrf").value.trim();
    if (platform === "x") {
      if (!primary || !secondary) {
        showBanner(el("auth-feedback"), "error", "Both auth_token and ct0 cookies are required for X.");
        return;
      }
    } else if (!primary) {
      showBanner(el("auth-feedback"), "error", "Session ID is required.");
      return;
    }
    el("save-manual-btn").disabled = true;
    el("save-manual-btn").textContent = "Verifying...";
    try {
      const st =
        platform === "x"
          ? await b.SaveManualXSession(primary, secondary)
          : await b.SaveManualSession(primary, secondary);
      renderSessionStatus(st, { platform });
      if (st.verified) {
        showBanner(
          el("auth-feedback"),
          "ok",
          st.username ? `Verified & saved (@${st.username}).` : "Session verified and saved."
        );
      } else {
        showBanner(
          el("auth-feedback"),
          "warn",
          `Session saved, but live check reported: ${st.message || "could not verify"}`
        );
      }
      el("manual-session-id").value = "";
      el("manual-csrf").value = "";
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    } finally {
      el("save-manual-btn").disabled = false;
      el("save-manual-btn").textContent = "Verify & Save";
    }
  });

  el("logout-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    try {
      if (platform === "x") {
        await b.LogoutX();
      } else {
        await b.Logout();
      }
      await refreshSession(false, platform);
      showBanner(el("auth-feedback"), "ok", `Logged out of ${AUTH_PLATFORM_COPY[platform].label}. Local session cleared.`);
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    }
  });

  el("reset-login-btn").addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const platform = state.authPlatform;
    try {
      const st = platform === "x" ? await b.ResetXLoginState() : await b.ResetLoginState();
      renderSessionStatus(st, { platform });
      showBanner(
        el("auth-feedback"),
        "ok",
        `Login state reset for ${AUTH_PLATFORM_COPY[platform].label}. Saved session and persistent browser profile were both cleared.`
      );
    } catch (err) {
      showBanner(el("auth-feedback"), "error", String(err));
    }
  });
}

document.addEventListener("DOMContentLoaded", init);
