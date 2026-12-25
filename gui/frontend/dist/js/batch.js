import { app, el, escapeHTML, formatNumber, state } from "./state.js";

export function parseBatchLines(raw) {
  return String(raw || "")
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith("#"));
}

export function setBatchMode(enabled) {
  state.batchMode = Boolean(enabled);
  el("single-url-wrap")?.classList.toggle("hidden", state.batchMode);
  el("batch-input-wrap")?.classList.toggle("hidden", !state.batchMode);

  const toggleBtn = el("batch-mode-toggle");
  if (toggleBtn) {
    toggleBtn.setAttribute("aria-pressed", String(state.batchMode));
    toggleBtn.textContent = state.batchMode ? "Single Post Mode" : "Batch Campaign Mode";
    toggleBtn.classList.toggle("active", state.batchMode);
  }

  const scrapeLabel = el("scrape-btn")?.querySelector("span");
  if (scrapeLabel && !state.scraping) {
    scrapeLabel.textContent = state.batchMode ? "Collect Campaign" : "Collect Comments";
  }
}

export function renderCampaignComparison(onPostFilterChange) {
  const strip = el("campaign-comparison-strip");
  const tbody = el("campaign-comparison-tbody");
  const select = el("post-filter-select");
  if (!strip || !tbody || !select) return;

  const posts = state.campaignPosts || [];
  if (posts.length === 0) {
    strip.classList.add("hidden");
    select.classList.add("hidden");
    select.innerHTML = "";
    state.postFilter = "";
    return;
  }

  strip.classList.remove("hidden");
  select.classList.remove("hidden");
  select.innerHTML =
    `<option value="">All Campaign Posts (${posts.length})</option>` +
    posts
      .map(
        (p) =>
          `<option value="${escapeHTML(p.shortcode || "")}"${state.postFilter === p.shortcode ? " selected" : ""}>/${escapeHTML(p.shortcode || "invalid")} (${formatNumber(p.scraped_count ?? 0)})</option>`
      )
      .join("");

  tbody.innerHTML = posts
    .map((p) => {
      const active = state.postFilter && state.postFilter === p.shortcode;
      const statusCls = p.status === "error" ? "cmp-err" : p.status === "partial" ? "cmp-warn" : "cmp-ok";
      return `
      <tr class="cmp-row${active ? " cmp-row-active" : ""}" data-shortcode="${escapeHTML(p.shortcode || "")}">
        <td class="mono">/${escapeHTML(p.shortcode || "invalid")}</td>
        <td><span class="cmp-status ${statusCls}">${escapeHTML(p.status || "ok")}</span></td>
        <td class="num">${formatNumber(p.scraped_count ?? 0)}</td>
        <td class="num">${formatNumber(p.unique_users ?? 0)}</td>
        <td class="num">${Number(p.avg_likes ?? 0).toFixed(1)}</td>
        <td class="num">${Number(p.question_pct ?? 0).toFixed(1)}%</td>
        <td class="num">${Number(p.noise_pct ?? 0).toFixed(1)}%</td>
      </tr>`;
    })
    .join("");

  tbody.querySelectorAll(".cmp-row").forEach((row) => {
    row.addEventListener("click", () => {
      const sc = row.dataset.shortcode || "";
      state.postFilter = state.postFilter === sc ? "" : sc;
      renderCampaignComparison(onPostFilterChange);
      if (onPostFilterChange) onPostFilterChange();
    });
  });
}

export function setupBatchControls(onPostFilterChange) {
  const toggleBtn = el("batch-mode-toggle");
  const singleInput = el("post-url");
  const batchTextarea = el("batch-urls");
  const batchHint = el("batch-url-hint");
  const postFilterSelect = el("post-filter-select");

  if (toggleBtn) {
    toggleBtn.addEventListener("click", () => {
      const next = !state.batchMode;
      if (next && singleInput?.value.trim() && batchTextarea && !batchTextarea.value.trim()) {
        batchTextarea.value = singleInput.value.trim();
      }
      setBatchMode(next);
      if (next) batchTextarea?.focus();
      else singleInput?.focus();
    });
  }

  // Auto-switch to Batch Mode if user pastes multiple lines into single URL input
  if (singleInput) {
    singleInput.addEventListener("paste", (e) => {
      const text = e.clipboardData?.getData("text") || "";
      const lines = parseBatchLines(text);
      if (lines.length > 1) {
        e.preventDefault();
        setBatchMode(true);
        if (batchTextarea) {
          batchTextarea.value = lines.join("\n");
          batchTextarea.dispatchEvent(new Event("input", { bubbles: true }));
        }
      }
    });
  }

  // Offline multi-line validation
  let timer;
  if (batchTextarea) {
    batchTextarea.addEventListener("input", () => {
      clearTimeout(timer);
      const raw = batchTextarea.value;
      const lines = parseBatchLines(raw);
      if (lines.length === 0) {
        if (batchHint) {
          batchHint.className = "url-hint";
          batchHint.textContent = "Paste one Instagram, Threads, X, YouTube, or TikTok URL per line";
        }
        return;
      }
      timer = setTimeout(async () => {
        const b = app();
        if (b && typeof b.ValidateBatchURLs === "function") {
          try {
            const res = await b.ValidateBatchURLs(raw);
            if (batchHint) {
              if (res.invalid_count > 0) {
                batchHint.className = "url-hint err";
                batchHint.textContent = `${res.valid_count} valid · ${res.invalid_count} invalid line(s)`;
              } else {
                batchHint.className = "url-hint ok";
                batchHint.textContent = `${res.valid_count} valid post${res.valid_count === 1 ? "" : "s"} queued`;
              }
            }
            return;
          } catch (_) {}
        }
        if (batchHint) {
          batchHint.className = "url-hint ok";
          batchHint.textContent = `${lines.length} URL line${lines.length === 1 ? "" : "s"} staged`;
        }
      }, 180);
    });
  }

  if (postFilterSelect) {
    postFilterSelect.addEventListener("change", (e) => {
      state.postFilter = e.target.value;
      renderCampaignComparison(onPostFilterChange);
      if (onPostFilterChange) onPostFilterChange();
    });
  }
}
