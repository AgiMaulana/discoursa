import { app, el, escapeHTML, formatNumber, state } from "./state.js";

export const TRIAGE_OPTIONS = [
  { value: "", label: "Tag…" },
  { value: "lead", label: "Lead" },
  { value: "support", label: "Support" },
  { value: "testimonial", label: "Testimonial" },
  { value: "faq", label: "FAQ" },
  { value: "replied", label: "Replied" },
];

export function currentTriageScope() {
  return state.lastMetadata?.shortcode || "default";
}

export async function loadTriageForScope(scope) {
  const b = app();
  if (!b || typeof b.GetTriageState !== "function") {
    state.triageMap = {};
    return;
  }
  try {
    state.triageMap = (await b.GetTriageState(scope || "default")) || {};
  } catch (_) {
    state.triageMap = {};
  }
}

export async function saveRowTriage(commentID, tag, note = "") {
  const cid = String(commentID || "");
  if (!cid) return;

  // Optimistic local update
  if (!tag && !note) {
    delete state.triageMap[cid];
  } else {
    state.triageMap[cid] = { tag, note };
  }

  const b = app();
  if (b && typeof b.SaveTriageItem === "function") {
    try {
      const updated = await b.SaveTriageItem(currentTriageScope(), cid, tag, note);
      if (updated) state.triageMap = updated;
    } catch (_) {}
  }
}

export function getTriageExportMap() {
  const out = {};
  for (const [cid, item] of Object.entries(state.triageMap || {})) {
    if (item && (item.tag || item.note)) {
      out[cid] = { tag: item.tag || "", note: item.note || "" };
    }
  }
  return out;
}

export function renderDiffBanner() {
  const banner = el("diff-banner");
  const chip = el("new-since-chip");
  const diff = state.diffResult;

  if (!diff || !diff.previous_entry_id) {
    if (banner) banner.classList.add("hidden");
    if (chip) chip.classList.add("hidden");
    state.newCommentIds = new Set();
    state.newlyPostedIds = new Set();
    state.newlyCapturedIds = new Set();
    return;
  }

  state.newCommentIds = new Set(diff.new_comment_ids || []);
  state.newlyPostedIds = new Set(diff.newly_posted_ids || []);
  state.newlyCapturedIds = new Set(diff.old_comments_captured_plus1 || []);
  const newCount = Number(diff.new_count || 0);
  const postedCount = Number(diff.newly_posted_count || 0);
  const capturedCount = Number(diff.newly_captured_count ?? newCount - postedCount);
  const likeGain = Number(diff.total_like_gain || 0);
  const prevDate = String(diff.previous_scraped_at || "").replace("T", " ").replace("Z", " UTC");

  if (chip) {
    chip.classList.toggle("hidden", newCount === 0);
    chip.textContent = capturedCount > 0 && postedCount === 0
      ? `Newly Captured (${formatNumber(newCount)})`
      : `New Since Last Run (${formatNumber(newCount)})`;
  }

  if (banner) {
    const parts = [];
    if (postedCount > 0) parts.push(`+${formatNumber(postedCount)} newly posted comment${postedCount === 1 ? "" : "s"} (created after ${escapeHTML(prevDate)})`);
    if (capturedCount > 0) parts.push(`+${formatNumber(capturedCount)} newly captured older comment${capturedCount === 1 ? "" : "s"} (posted before the previous scrape &mdash; already existed, missing from that snapshot)`);
    if (parts.length === 0) parts.push(`No new comments captured since the last scrape`);
    banner.innerHTML = `
      <strong>Snapshot Diff:</strong>
      ${parts.map((p) => `<span>${p}</span>`).join("")}
      ${likeGain > 0 ? `<span>&middot; +${formatNumber(likeGain)} likes on existing comments</span>` : ""}
      <span class="muted-text small">(compared to collection at ${escapeHTML(prevDate)})</span>
    `;
    banner.classList.remove("hidden");
  }
}

function renderHistoryList(onLoadSnapshot) {
  const listEl = el("history-list");
  const query = String(el("history-search")?.value || "").trim().toLowerCase();
  if (!listEl) return;

  const entries = (state.historyEntries || []).filter((e) => {
    if (!query) return true;
    const hay = `${e.label || ""} ${(e.shortcodes || []).join(" ")} ${e.kind || ""}`.toLowerCase();
    return hay.includes(query);
  });

  if (entries.length === 0) {
    listEl.innerHTML = `<div class="history-empty">No saved scrapes yet. Every completed post or campaign scrape is saved locally here for instant reload.</div>`;
    return;
  }

  listEl.innerHTML = entries
    .map((e) => {
      const when = escapeHTML(String(e.scraped_at || "").replace("T", " ").replace("Z", " UTC"));
      const isCamp = e.kind === "campaign";
      return `
      <div class="history-item" data-id="${escapeHTML(e.id)}">
        <div class="history-item-main">
          <div class="history-item-head">
            <span class="history-kind${isCamp ? " history-kind-campaign" : ""}">${isCamp ? "Campaign" : "Post"}</span>
            <strong class="history-label">${escapeHTML(e.label || e.id)}</strong>
          </div>
          <div class="history-meta">
            <span>${formatNumber(e.comment_count ?? 0)} comments</span>
            <span>&middot; ${formatNumber(e.unique_users ?? 0)} users</span>
            <span>&middot; ${when}</span>
          </div>
        </div>
        <div class="history-item-actions">
          <button type="button" class="btn btn-outline btn-xs history-load-btn" data-id="${escapeHTML(e.id)}">Open</button>
          <button type="button" class="btn btn-danger btn-xs history-del-btn" data-id="${escapeHTML(e.id)}" title="Delete snapshot">&times;</button>
        </div>
      </div>`;
    })
    .join("");

  listEl.querySelectorAll(".history-load-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const id = btn.dataset.id;
      if (!id) return;
      const b = app();
      if (!b || typeof b.LoadHistorySnapshot !== "function") return;
      try {
        const snap = await b.LoadHistorySnapshot(id);
        if (snap && onLoadSnapshot) {
          onLoadSnapshot(snap);
        }
        el("history-drawer")?.classList.add("hidden");
      } catch (_) {}
    });
  });

  listEl.querySelectorAll(".history-del-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const id = btn.dataset.id;
      if (!id) return;
      const b = app();
      if (b && typeof b.DeleteHistoryEntry === "function") {
        try {
          await b.DeleteHistoryEntry(id);
        } catch (_) {}
      }
      state.historyEntries = (state.historyEntries || []).filter((e) => e.id !== id);
      renderHistoryList(onLoadSnapshot);
    });
  });
}

export async function refreshHistoryList(onLoadSnapshot) {
  const b = app();
  if (b && typeof b.ListHistory === "function") {
    try {
      state.historyEntries = (await b.ListHistory()) || [];
    } catch (_) {
      state.historyEntries = [];
    }
  }
  renderHistoryList(onLoadSnapshot);
}

export function setupHistoryDrawer(onLoadSnapshot) {
  const drawer = el("history-drawer");
  const openBtn = el("open-history-btn");
  const closeBtn = el("close-history-btn");
  const searchInput = el("history-search");

  const closeHistoryDrawer = () => {
    if (drawer) drawer.classList.add("hidden");
  };

  const openHistoryDrawer = async () => {
    if (!drawer) return;
    drawer.classList.remove("hidden");
    await refreshHistoryList(onLoadSnapshot);
    searchInput?.focus();
  };

  if (openBtn) openBtn.addEventListener("click", openHistoryDrawer);
  if (closeBtn) closeBtn.addEventListener("click", closeHistoryDrawer);
  if (drawer) {
    drawer.addEventListener("click", (e) => {
      if (e.target === drawer) closeHistoryDrawer();
    });
  }
  if (searchInput) {
    searchInput.addEventListener("input", () => renderHistoryList(onLoadSnapshot));
  }

  return { openHistoryDrawer, closeHistoryDrawer };
}
