import {
  GIVEAWAY_BLOCKLIST_STORAGE_KEY,
  ICONS,
  app,
  downloadTextFallback,
  el,
  encodeUTF8Base64,
  escapeHTML,
  flashButtonLabel,
  formatNumber,
  normalizeHandle,
  state,
} from "./state.js";
import { MENTION_RE, isBrandComment } from "./classifiers.js";

function parseBlocklist(raw) {
  return new Set(
    String(raw || "")
      .split(/[,\s]+/)
      .map((h) => normalizeHandle(h))
      .filter(Boolean)
  );
}

function getCutoffTimestampSec() {
  const val = String(el("gw-cutoff")?.value || "").trim();
  if (!val) return 0;
  const ms = Date.parse(val);
  return Number.isFinite(ms) ? Math.floor(ms / 1000) : 0;
}

function parseCommentTs(c) {
  const ts = Number(c.created_at_timestamp || 0);
  if (ts > 0) return ts;
  if (c.created_at) {
    const ms = Date.parse(c.created_at);
    if (Number.isFinite(ms)) return Math.floor(ms / 1000);
  }
  return 0;
}

export function getEligibleGiveawayEntries() {
  const uniqueOnly = Boolean(el("gw-unique")?.checked);
  const excludeReplies = Boolean(el("gw-exclude-replies")?.checked);
  const excludeBrand = Boolean(el("gw-exclude-brand")?.checked);
  const uniqueText = Boolean(el("gw-unique-text")?.checked);
  const minMentions = Number(el("gw-min-mentions")?.value || 0);
  const keyword = String(el("gw-keyword")?.value || "").trim().toLowerCase();
  const blocklist = parseBlocklist(el("gw-blocklist")?.value || "");
  const cutoffSec = getCutoffTimestampSec();

  const seenUsers = new Set();
  const seenTexts = new Set();
  const eligible = [];

  for (const c of state.comments) {
    if (excludeReplies && c.is_reply) continue;
    if (excludeBrand && isBrandComment(c)) continue;

    const uname = normalizeHandle(c.username);
    if (uname && blocklist.has(uname)) continue;

    if (cutoffSec > 0) {
      const ts = parseCommentTs(c);
      if (ts > 0 && ts > cutoffSec) continue;
    }

    const text = String(c.text || "").trim();
    if (!text) continue;
    if (keyword && !text.toLowerCase().includes(keyword)) continue;

    if (minMentions > 0) {
      const mentions = new Set((text.match(MENTION_RE) || []).map((m) => m.toLowerCase()));
      if (mentions.size < minMentions) continue;
    }

    if (uniqueText) {
      const normText = text.toLowerCase().replace(/\s+/g, " ");
      if (seenTexts.has(normText)) continue;
      seenTexts.add(normText);
    }

    if (uniqueOnly && uname) {
      if (seenUsers.has(uname)) continue;
      seenUsers.add(uname);
    }
    eligible.push(c);
  }
  return eligible;
}

function cryptoShuffle(items) {
  const arr = [...items];
  for (let i = arr.length - 1; i > 0; i--) {
    const buf = new Uint32Array(1);
    window.crypto.getRandomValues(buf);
    const j = buf[0] % (i + 1);
    [arr[i], arr[j]] = [arr[j], arr[i]];
  }
  return arr;
}

function randomHexSeed(bytes = 12) {
  const arr = new Uint8Array(bytes);
  window.crypto.getRandomValues(arr);
  return Array.from(arr, (b) => b.toString(16).padStart(2, "0")).join("");
}

async function computePoolHash(eligible, rules, seed) {
  const ids = eligible.map((c) => String(c.id || c.username || "")).sort().join(",");
  const payload = `${seed}|${JSON.stringify(rules)}|${ids}`;
  if (window.crypto?.subtle?.digest) {
    const digest = await window.crypto.subtle.digest("SHA-256", new TextEncoder().encode(payload));
    return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join("");
  }
  // Lightweight fallback if WebCrypto subtle is unavailable
  let h = 2166136261;
  for (let i = 0; i < payload.length; i++) {
    h ^= payload.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return (h >>> 0).toString(16).padStart(8, "0");
}

function currentRulesSnapshot() {
  return {
    one_entry_per_user: Boolean(el("gw-unique")?.checked),
    exclude_replies: Boolean(el("gw-exclude-replies")?.checked),
    exclude_brand: Boolean(el("gw-exclude-brand")?.checked),
    exclude_duplicate_texts: Boolean(el("gw-unique-text")?.checked),
    min_mentions: Number(el("gw-min-mentions")?.value || 0),
    keyword: String(el("gw-keyword")?.value || "").trim(),
    cutoff_local: String(el("gw-cutoff")?.value || "").trim(),
    blocklist: Array.from(parseBlocklist(el("gw-blocklist")?.value || "")),
  };
}

export function formatGiveawayReceipt(draw) {
  const r = draw.rules;
  const postUrl = state.lastMetadata?.post_url || state.lastMetadata?.shortcode || "(unsaved session)";
  const lines = [
    "============================================================",
    "DISCOURSA — VERIFIABLE GIVEAWAY DRAW RECEIPT",
    "============================================================",
    `Post:            ${postUrl}`,
    `Drawn At (UTC):  ${draw.drawnAt}`,
    `Eligible Pool:   ${draw.eligibleCount} of ${state.comments.length} collected comments`,
    `Draw Seed:       ${draw.seed}`,
    `Pool SHA-256:    ${draw.poolHash}`,
    "",
    "Rules Applied:",
    `  - One entry per @username: ${r.one_entry_per_user ? "Yes" : "No"}`,
    `  - Exclude replies:         ${r.exclude_replies ? "Yes" : "No"}`,
    `  - Exclude brand @handle:   ${r.exclude_brand ? "Yes" : "No"}`,
    `  - Exclude duplicate text:  ${r.exclude_duplicate_texts ? "Yes" : "No"}`,
    `  - Min @mentions:           ${r.min_mentions}`,
    `  - Required keyword/#tag:   ${r.keyword || "None"}`,
    `  - Entry deadline cutoff:   ${r.cutoff_local || "None"}`,
    `  - Excluded handles:        ${r.blocklist.length > 0 ? r.blocklist.map((h) => "@" + h).join(", ") : "None"}`,
    "",
    `Selected Winners (${draw.winners.length}):`,
    ...draw.winners.map(
      (c, i) =>
        `  ${i + 1}. @${c.username || "unknown"} (ID: ${c.id || "n/a"}, ${c.created_at || "n/a"}) — "${String(c.text || "").replace(/\s+/g, " ").trim()}"`
    ),
  ];

  if (draw.backups.length > 0) {
    lines.push("", `Backup / Reserve Winners (${draw.backups.length}):`);
    draw.backups.forEach((c, i) => {
      lines.push(
        `  ${i + 1}. @${c.username || "unknown"} (ID: ${c.id || "n/a"}, ${c.created_at || "n/a"}) — "${String(c.text || "").replace(/\s+/g, " ").trim()}"`
      );
    });
  }
  lines.push("============================================================");
  return lines.join("\n");
}

export function updateGiveawayEligibleCount() {
  const eligible = getEligibleGiveawayEntries();
  const total = state.comments.length;
  const label = el("gw-eligible-count");
  if (label) {
    label.textContent = `${formatNumber(eligible.length)} eligible of ${formatNumber(total)} collected comments`;
  }
  const preview = el("gw-scope-preview");
  if (preview) {
    const r = currentRulesSnapshot();
    const activeRules = [];
    if (r.one_entry_per_user) activeRules.push("one entry per @username");
    if (r.exclude_replies) activeRules.push("exclude replies");
    if (r.exclude_brand) activeRules.push("exclude brand handle");
    if (r.exclude_duplicate_texts) activeRules.push("exclude duplicate text");
    if (r.min_mentions > 0) activeRules.push(`min ${r.min_mentions} @mention(s)`);
    if (r.keyword) activeRules.push(`must contain "${r.keyword}"`);
    if (r.cutoff_local) activeRules.push(`posted before ${r.cutoff_local.replace("T", " ")}`);
    if (r.blocklist.length > 0) activeRules.push(`exclude ${r.blocklist.length} handle(s)`);
    const excluded = Math.max(0, total - eligible.length);
    preview.innerHTML =
      `Giveaway eligibility scope: <strong>all ${formatNumber(total)} collected comments in the current dataset</strong> ` +
      `(sheet filters/search/hide-noise/time window are NOT applied) &middot; ` +
      `${formatNumber(eligible.length)} eligible, ${formatNumber(excluded)} excluded by the rules below.<br>` +
      `Rules: ${activeRules.length ? activeRules.join(", ") : "none (every collected comment is eligible)"}. ` +
      `Preview counts update before drawing; winners are drawn only from eligible entries.`;
  }
  const drawBtn = el("gw-draw-btn");
  if (drawBtn) drawBtn.disabled = eligible.length === 0;
  return eligible;
}

export function setupGiveawayModal() {
  const modal = el("giveaway-modal");
  const closeModal = () => {
    if (modal) modal.classList.add("hidden");
  };

  // Restore saved blocklist
  const blockInput = el("gw-blocklist");
  if (blockInput) {
    try {
      const saved = localStorage.getItem(GIVEAWAY_BLOCKLIST_STORAGE_KEY);
      if (saved) blockInput.value = saved;
    } catch (_) {}
    blockInput.addEventListener("input", () => {
      try {
        localStorage.setItem(GIVEAWAY_BLOCKLIST_STORAGE_KEY, blockInput.value.trim());
      } catch (_) {}
    });
  }

  const openBtn = el("giveaway-open-btn");
  if (openBtn) {
    openBtn.addEventListener("click", () => {
      if (!modal) return;
      modal.classList.remove("hidden");
      updateGiveawayEligibleCount();
    });
  }

  const closeBtn = el("close-giveaway-btn");
  if (closeBtn) closeBtn.addEventListener("click", closeModal);
  if (modal) {
    modal.addEventListener("click", (e) => {
      if (e.target === modal) closeModal();
    });
  }

  [
    "gw-winners",
    "gw-backups",
    "gw-min-mentions",
    "gw-keyword",
    "gw-cutoff",
    "gw-blocklist",
    "gw-unique",
    "gw-exclude-replies",
    "gw-exclude-brand",
    "gw-unique-text",
  ].forEach((id) => {
    const node = el(id);
    if (!node) return;
    node.addEventListener("input", updateGiveawayEligibleCount);
    node.addEventListener("change", updateGiveawayEligibleCount);
  });

  const drawBtn = el("gw-draw-btn");
  if (drawBtn) {
    drawBtn.addEventListener("click", async () => {
      const eligible = updateGiveawayEligibleCount();
      if (eligible.length === 0) return;

      const numWinners = Math.max(1, Math.min(50, Number(el("gw-winners").value || 1)));
      const numBackups = Math.max(0, Math.min(20, Number(el("gw-backups").value || 0)));
      const rules = currentRulesSnapshot();
      const seed = randomHexSeed();
      const poolHash = await computePoolHash(eligible, rules, seed);
      const shuffled = cryptoShuffle(eligible);
      const winners = shuffled.slice(0, numWinners);
      const backups = shuffled.slice(numWinners, numWinners + numBackups);

      state.lastGiveawayDraw = {
        winners,
        backups,
        eligibleCount: eligible.length,
        drawnAt: new Date().toISOString(),
        seed,
        poolHash,
        rules,
      };

      const box = el("gw-results");
      const renderRows = (list, isBackup) =>
        list
          .map(
            (c, i) => `
          <div class="gw-winner-row">
            <div class="gw-winner-head">
              <div>
                <span class="gw-rank${isBackup ? " gw-rank-backup" : ""}">${isBackup ? `Backup #${i + 1}` : `Winner #${i + 1}`}</span>
                <span class="user-handle">@${escapeHTML(c.username || "unknown")}</span>
                ${c.is_verified ? ICONS.verified : ""}
              </div>
              <span class="muted-text small">${formatNumber(c.like_count ?? 0)} likes</span>
            </div>
            <div class="gw-winner-text">${escapeHTML(c.text || "")}</div>
          </div>`
          )
          .join("");

      box.innerHTML =
        `<div class="gw-receipt-meta"><span>Seed: <code>${escapeHTML(seed.slice(0, 12))}</code></span><span>Pool SHA-256: <code>${escapeHTML(poolHash.slice(0, 16))}…</code></span></div>` +
        `<div class="gw-group-title">Selected Winners (${winners.length} of ${formatNumber(eligible.length)} eligible)</div>` +
        renderRows(winners, false) +
        (backups.length > 0
          ? `<div class="gw-group-title">Backup Winners (${backups.length})</div>` + renderRows(backups, true)
          : "");
      box.classList.remove("hidden");

      const copyBtn = el("gw-copy-btn");
      if (copyBtn) copyBtn.classList.remove("hidden");
      const saveBtn = el("gw-save-receipt-btn");
      if (saveBtn) saveBtn.classList.remove("hidden");
    });
  }

  const copyBtn = el("gw-copy-btn");
  if (copyBtn) {
    copyBtn.addEventListener("click", async () => {
      if (!state.lastGiveawayDraw) return;
      try {
        await navigator.clipboard.writeText(formatGiveawayReceipt(state.lastGiveawayDraw));
        flashButtonLabel(copyBtn, "Copied Receipt!");
      } catch (_) {}
    });
  }

  const saveBtn = el("gw-save-receipt-btn");
  if (saveBtn) {
    saveBtn.addEventListener("click", async () => {
      if (!state.lastGiveawayDraw) return;
      const receipt = formatGiveawayReceipt(state.lastGiveawayDraw);
      const code = state.lastMetadata?.shortcode || "giveaway";
      const ts = new Date().toISOString().replace(/[-:T]/g, "").slice(0, 15);
      const filename = `ig_${code}_giveaway_receipt_${ts}.txt`;
      const b = app();
      if (b && typeof b.SaveBase64File === "function") {
        try {
          const savedPath = await b.SaveBase64File(
            el("output-dir")?.value?.trim() || "",
            filename,
            encodeUTF8Base64(receipt)
          );
          flashButtonLabel(saveBtn, "Saved!");
          if (savedPath && typeof b.OpenPath === "function") {
            b.OpenPath(savedPath);
          }
          return;
        } catch (_) {}
      }
      downloadTextFallback(filename, receipt);
      flashButtonLabel(saveBtn, "Downloaded!");
    });
  }

  return { closeGiveawayModal: closeModal };
}
