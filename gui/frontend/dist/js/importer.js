import { app, el, escapeHTML, formatNumber, hideBanner, showBanner } from "./state.js";

export function setupImportModal(onCommentsImported) {
  const modal = el("import-modal");
  const openBtn = el("open-import-modal-btn");
  const closeBtn = el("close-import-modal-btn");
  const fb = () => el("imp-modal-feedback");

  if (!modal) return { openImportModal: () => {} };

  const openImportModal = () => {
    hideBanner(fb());
    modal.classList.remove("hidden");
  };
  const closeImportModal = () => {
    modal.classList.add("hidden");
  };

  openBtn?.addEventListener("click", openImportModal);
  closeBtn?.addEventListener("click", closeImportModal);
  modal.addEventListener("click", (e) => {
    if (e.target === modal) closeImportModal();
  });

  // Tab switch
  modal.querySelectorAll(".imp-tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const tab = btn.dataset.impTab;
      modal.querySelectorAll(".imp-tab-btn").forEach((b) => {
        const active = b.dataset.impTab === tab;
        b.classList.toggle("active", active);
        b.setAttribute("aria-selected", String(active));
      });
      el("imp-tab-comments")?.classList.toggle("hidden", tab !== "comments");
      el("imp-tab-metrics")?.classList.toggle("hidden", tab !== "metrics");
      hideBanner(fb());
    });
  });

  // Browse files
  el("imp-choose-comments-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SelectImportFile !== "function") return;
    try {
      const path = await b.SelectImportFile("comments");
      if (path) {
        el("imp-comments-path").value = path;
        el("imp-commit-comments-btn").disabled = true;
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("imp-choose-metrics-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SelectImportFile !== "function") return;
    try {
      const path = await b.SelectImportFile("metrics");
      if (path) {
        el("imp-metrics-path").value = path;
        el("imp-commit-metrics-btn").disabled = true;
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  function commentOpts() {
    return {
      label: el("imp-label-input")?.value?.trim() || "",
      source_platform: el("imp-platform-select")?.value || "auto",
      creator_label: el("imp-creator-input")?.value?.trim() || "",
      default_shortcode: el("imp-shortcode-input")?.value?.trim() || "",
      product_tag: el("imp-product-input")?.value?.trim() || "",
      timezone: "UTC",
    };
  }

  el("imp-preview-comments-btn")?.addEventListener("click", async () => {
    const b = app();
    const path = el("imp-comments-path")?.value?.trim();
    if (!b || !path) {
      showBanner(fb(), "warn", "Choose or enter a comment file path first.");
      return;
    }
    hideBanner(fb());
    try {
      const prev = await b.PreviewCommentImport(path, commentOpts());
      const box = el("imp-comments-preview");
      if (box) {
        const warns = (prev.warnings || []).map((w) => `<li>${escapeHTML(w)}</li>`).join("");
        const platBadge = prev.detected_platform ? `<span class="badge-chip">${escapeHTML(String(prev.detected_platform).toUpperCase())}</span> ` : "";
        box.innerHTML = `
          <div class="imp-summary-line">
            ${platBadge}<strong>${escapeHTML(prev.source_file)}</strong> (${escapeHTML(prev.source_format)}) &middot;
            Accepted: <strong>${formatNumber(prev.accepted_rows)}</strong> / ${formatNumber(prev.total_rows)} &middot;
            Duplicates: ${formatNumber(prev.duplicate_rows)} &middot; Invalid: ${formatNumber(prev.invalid_rows)}
          </div>
          ${warns ? `<ul class="imp-warn-list">${warns}</ul>` : ""}`;
        box.classList.remove("hidden");
      }
      el("imp-commit-comments-btn").disabled = prev.accepted_rows === 0;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("imp-commit-comments-btn")?.addEventListener("click", async () => {
    const b = app();
    const path = el("imp-comments-path")?.value?.trim();
    if (!b || !path) return;
    hideBanner(fb());
    try {
      const res = await b.CommitCommentImport(path, commentOpts());
      const msg = res.deduplicated
        ? `File already imported — reopened existing snapshot "${res.snapshot?.label}".`
        : `Imported ${formatNumber(res.preview?.accepted_rows)} comments into snapshot "${res.snapshot?.label}".`;
      showBanner(fb(), "ok", msg);
      if (res.snapshot && typeof b.LoadWorkspaceSnapshotComments === "function") {
        const comments = (await b.LoadWorkspaceSnapshotComments(res.snapshot.id)) || [];
        if (typeof onCommentsImported === "function") {
          onCommentsImported(res.snapshot, comments);
        }
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  function metricOpts() {
    return {
      default_currency: el("imp-currency-input")?.value?.trim() || "",
      replace_existing: Boolean(el("imp-replace-toggle")?.checked),
    };
  }

  el("imp-preview-metrics-btn")?.addEventListener("click", async () => {
    const b = app();
    const path = el("imp-metrics-path")?.value?.trim();
    if (!b || !path) {
      showBanner(fb(), "warn", "Choose or enter a business metrics CSV/XLSX path first.");
      return;
    }
    hideBanner(fb());
    try {
      const prev = await b.PreviewBusinessMetricsImport(path, metricOpts());
      const box = el("imp-metrics-preview");
      if (box) {
        const warns = (prev.warnings || []).map((w) => `<li>${escapeHTML(w)}</li>`).join("");
        box.innerHTML = `
          <div class="imp-summary-line">
            <strong>${escapeHTML(prev.source_file)}</strong> &middot;
            Accepted: <strong>${formatNumber(prev.accepted_rows)}</strong> / ${formatNumber(prev.total_rows)} &middot;
            Invalid: ${formatNumber(prev.invalid_rows)} &middot;
            Currencies: ${escapeHTML((prev.currencies_found || []).join(", ") || "Unspecified")}
          </div>
          ${warns ? `<ul class="imp-warn-list">${warns}</ul>` : ""}`;
        box.classList.remove("hidden");
      }
      el("imp-commit-metrics-btn").disabled = prev.accepted_rows === 0;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("imp-commit-metrics-btn")?.addEventListener("click", async () => {
    const b = app();
    const path = el("imp-metrics-path")?.value?.trim();
    if (!b || !path) return;
    hideBanner(fb());
    try {
      const res = await b.CommitBusinessMetricsImport(path, metricOpts());
      showBanner(fb(), "ok", `Saved ${formatNumber(res.imported_count)} business metric row(s) locally.`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  return { openImportModal, closeImportModal };
}
