import { app, el, escapeHTML, formatNumber, hideBanner, showBanner, state } from "./state.js";
import { getDataScope, renderScopeBanner, renderSnapshotOptions } from "./scope.js";

export function setupReportsWorkspace() {
  const fb = () => el("rep-feedback");
  let currentPreview = null;
  let snapshots = [];
  let snapshotsLoaded = false;
  let previewDirty = false;

  function selectedIds() {
    const v = el("rep-snap-select")?.value || "";
    return v ? [v] : [];
  }

  async function loadSnapshots() {
    const b = app();
    if (!b || typeof b.ListWorkspaceSnapshots !== "function") {
      renderSnapshotOptions(el("rep-snap-select"), [], "", "All Workspace Snapshots (workspace-wide)");
      return;
    }
    try {
      snapshots = (await b.ListWorkspaceSnapshots("")) || [];
    } catch (_) {
      snapshots = [];
    }
    const sel = el("rep-snap-select");
    const prev = snapshotsLoaded ? sel?.value || "" : "";
    const fallback = snapshots.length ? snapshots[0].id : "";
    const chosen = prev && snapshots.some((s) => s.id === prev) ? prev : fallback;
    renderSnapshotOptions(sel, snapshots, chosen, "All Workspace Snapshots (workspace-wide)");
    snapshotsLoaded = true;
  }

  async function updateScopeBanner(scope) {
    renderScopeBanner(el("rep-scope-banner"), scope || (await getDataScope(app(), selectedIds(), "")));
  }

  function markPreviewDirty() {
    if (!currentPreview) return;
    previewDirty = true;
    const btn = el("rep-export-btn");
    if (btn) btn.disabled = true;
    const stale = el("rep-preview-stale");
    if (stale) {
      stale.textContent = "Inputs changed — rebuild preview before exporting.";
      stale.classList.remove("hidden");
    }
  }

  function previewInputs() {
    return {
      title: el("rep-title-input")?.value?.trim() || "",
      subtitle: el("rep-subtitle-input")?.value?.trim() || "",
      scope: selectedIds().join(","),
      anonymize: Boolean(el("rep-anon-toggle")?.checked),
    };
  }

  async function refreshAll() {
    const b = app();
    if (!b) return;
    try {
      const [profiles, templates, saved] = await Promise.all([
        b.ListBrandProfiles(),
        b.ListReportTemplates(),
        b.ListSavedReports(),
      ]);
      await loadSnapshots();
      await updateScopeBanner();

      const bp = (profiles || [])[0] || {};
      if (el("rep-bp-id")) el("rep-bp-id").value = bp.id || "";
      if (el("rep-bp-name")) el("rep-bp-name").value = bp.name || "Client Brand Profile";
      if (el("rep-bp-logo")) el("rep-bp-logo").value = bp.logo_path || "";
      if (el("rep-bp-primary")) el("rep-bp-primary").value = bp.primary_color || "#111111";
      if (el("rep-bp-secondary")) el("rep-bp-secondary").value = bp.secondary_color || "#F5B700";
      if (el("rep-bp-footer")) el("rep-bp-footer").value = bp.report_footer || "";

      const tplSel = el("rep-template-select");
      if (tplSel) {
        tplSel.innerHTML =
          `<option value="">No template (Custom)</option>` +
          (templates || [])
            .map((t) => `<option value="${escapeHTML(t.id)}">${escapeHTML(t.name)} (v${t.revision})</option>`)
            .join("");
      }

      const histBox = el("rep-saved-list");
      if (histBox) {
        histBox.innerHTML = !(saved || []).length
          ? `<p class="muted-text small">No saved reports yet. Build a preview and export PDF, editable PPTX, or Excel.</p>`
          : saved
              .map(
                (r) => `
              <div class="ws-list-row">
                <div>
                  <span class="badge-chip">${escapeHTML(r.report_type)}</span>
                  <strong>${escapeHTML(r.title)}</strong>
                  <span class="muted-text small">&middot; Frozen ${escapeHTML(String(r.created_at || "").slice(0, 10))}</span>
                </div>
                <button type="button" class="btn btn-outline btn-xs rep-reexport-btn" data-id="${escapeHTML(r.id)}">Re-Export Frozen</button>
              </div>`
              )
              .join("");

        histBox.querySelectorAll(".rep-reexport-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            hideBanner(fb());
            try {
              const man = await b.ReexportSavedReport(btn.dataset.id, selectedFormats(), el("output-dir")?.value || "");
              const files = Object.values(man.files || {}).join(", ");
              showBanner(fb(), "ok", `Re-exported frozen report: ${files}`);
            } catch (err) {
              showBanner(fb(), "error", String(err));
            }
          });
        });
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function selectedFormats() {
    const fmts = Array.from(document.querySelectorAll('#page-reports input[name="rep-format"]:checked')).map((i) => i.value);
    return fmts.length ? fmts : ["pdf", "pptx", "xlsx"];
  }

  async function buildPreview() {
    const b = app();
    if (!b || typeof b.BuildReportPreview !== "function") return;
    hideBanner(fb());
    try {
      const execLines = String(el("rep-exec-summary")?.value || "")
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean);
      const inputs = previewInputs();
      const rep = await b.BuildReportPreview({
        report_type: el("rep-type-select")?.value || "campaign_recap",
        title: inputs.title,
        subtitle: inputs.subtitle,
        brand_profile_id: el("rep-bp-id")?.value || "",
        executive_summary: execLines,
        notes: el("rep-notes-input")?.value?.trim() || "",
        anonymize: Boolean(el("rep-anon-toggle")?.checked),
        brand_handle: state.brandHandle || "",
        snapshot_ids: selectedIds(),
      });
      currentPreview = rep;
      previewDirty = false;
      el("rep-preview-stale")?.classList.add("hidden");
      if (el("rep-exec-summary") && !execLines.length && rep.executive_summary?.length) {
        el("rep-exec-summary").value = rep.executive_summary.join("\n");
      }
      renderPreview(rep);
      if (el("rep-export-btn")) el("rep-export-btn").disabled = false;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function renderPreview(rep) {
    const box = el("rep-preview-body");
    if (!box) return;
    updateScopeBanner(rep.scope);
    const scope = rep.scope || {};
    const scopeSummary = scope.summary || "—";
    const collectedRange =
      scope.collected_from || scope.collected_to
        ? `${scope.collected_from || "—"} → ${scope.collected_to || "—"} (frozen snapshots, not live feeds)`
        : "Collected dates unavailable (frozen snapshots, not live feeds)";
    const kpi = (label) => (rep.kpis || []).find((k) => String(k.label || "").toLowerCase() === label.toLowerCase());
    const observed = kpi("Observed Comments");
    const sampleLine = observed
      ? `Observed: ${observed.value} · Substantive: ${observed.subtext || "—"}`
      : "Sample size unavailable";
    const rawMethod = rep.coverage_methodology;
    const methodLines = (Array.isArray(rawMethod) ? rawMethod : String(rawMethod || "").split("\n"))
      .map((s) => String(s || "").trim())
      .filter(Boolean);
    box.innerHTML = `
      <div style="border-left:4px solid ${escapeHTML(rep.brand?.secondary_color || "#F5B700")};padding-left:12px;margin-bottom:12px">
        <strong style="font-size:16px">${escapeHTML(rep.title)}</strong>
        ${rep.subtitle ? `<div class="small">${escapeHTML(rep.subtitle)}</div>` : ""}
        <div class="muted-text small">${escapeHTML(rep.workspace_name)} &middot; ${escapeHTML(rep.report_type)} &middot; Anonymized: ${rep.anonymized ? "ON" : "OFF"}</div>
        <div class="small"><strong>Scope:</strong> ${escapeHTML(scopeSummary)}</div>
        <div class="small"><strong>Collected:</strong> ${escapeHTML(collectedRange)}</div>
        <div class="small"><strong>Sample size:</strong> ${escapeHTML(sampleLine)}</div>
      </div>
      <div class="small" style="margin-bottom:10px">
        <strong>Coverage &amp; Methodology:</strong>
        ${methodLines.length ? `<ul>${methodLines.map((l) => `<li>${escapeHTML(l)}</li>`).join("")}</ul>` : `<p class="muted-text small">No methodology notes available.</p>`}
      </div>
      <div class="kpi-strip" style="margin-bottom:12px">
        ${(rep.kpis || [])
          .map(
            (k) => `<div class="kpi-cell"><span class="kpi-label">${escapeHTML(k.label)}</span><strong class="kpi-value">${escapeHTML(k.value)}</strong><span class="kpi-sub">${escapeHTML(k.subtext || "")}</span></div>`
          )
          .join("")}
      </div>
      <div class="small" style="margin-bottom:10px">
        <strong>Executive Summary:</strong>
        <ul>${(rep.executive_summary || []).map((b) => `<li>${escapeHTML(b)}</li>`).join("")}</ul>
      </div>
      <div class="muted-text small">
        Tables included: ${(rep.tables || []).length} &middot; Evidence quotes: ${(rep.quotes || []).length} &middot; Chart bars: ${(rep.chart_series || []).length}
      </div>`;
  }

  el("rep-choose-logo-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SelectBrandLogo !== "function") return;
    try {
      const p = await b.SelectBrandLogo();
      if (p && el("rep-bp-logo")) el("rep-bp-logo").value = p;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("rep-save-bp-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    try {
      const saved = await b.SaveBrandProfile({
        id: el("rep-bp-id")?.value || "",
        name: el("rep-bp-name")?.value?.trim() || "Client Brand Profile",
        logo_path: el("rep-bp-logo")?.value?.trim() || "",
        primary_color: el("rep-bp-primary")?.value?.trim() || "#111111",
        secondary_color: el("rep-bp-secondary")?.value?.trim() || "#F5B700",
        report_footer: el("rep-bp-footer")?.value?.trim() || "",
        anonymize_by_default: Boolean(el("rep-anon-toggle")?.checked),
      });
      if (el("rep-bp-id")) el("rep-bp-id").value = saved.id;
      showBanner(fb(), "ok", `Brand profile "${saved.name}" saved (rev ${saved.revision}).`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("rep-save-tpl-btn")?.addEventListener("click", async () => {
    const b = app();
    const name = el("rep-title-input")?.value?.trim() || "Reusable Client Template";
    if (!b) return;
    try {
      const saved = await b.SaveReportTemplate({
        name,
        report_type: el("rep-type-select")?.value || "campaign_recap",
        sections: ["summary", "kpis", "chart", "creators", "quotes", "methodology"],
        show_quotes: true,
        anonymize: Boolean(el("rep-anon-toggle")?.checked),
      });
      showBanner(fb(), "ok", `Saved template "${saved.name}" (rev ${saved.revision}).`);
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  function ensureEditablePreviewNote() {
    const body = el("rep-preview-body");
    if (!body || el("rep-preview-stale")) return;
    const stale = document.createElement("div");
    stale.id = "rep-preview-stale";
    stale.className = "banner banner-warn hidden";
    stale.style.marginBottom = "10px";
    body.parentNode?.insertBefore(stale, body);
  }
  ensureEditablePreviewNote();

  el("rep-preview-btn")?.addEventListener("click", buildPreview);
  el("rep-snap-select")?.addEventListener("change", async () => {
    await updateScopeBanner();
    markPreviewDirty();
  });
  ["rep-title-input", "rep-subtitle-input", "rep-anon-toggle", "rep-type-select"].forEach((id) => {
    el(id)?.addEventListener("input", markPreviewDirty);
    el(id)?.addEventListener("change", markPreviewDirty);
  });

  el("rep-export-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || !currentPreview) return;
    if (previewDirty) {
      showBanner(fb(), "warn", "Preview is stale — click Build Preview before exporting.");
      return;
    }
    hideBanner(fb());
    const inputs = previewInputs();
    currentPreview.title = inputs.title || currentPreview.title;
    currentPreview.subtitle = inputs.subtitle;
    const execLines = String(el("rep-exec-summary")?.value || "")
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    if (execLines.length) currentPreview.executive_summary = execLines;
    currentPreview.notes = el("rep-notes-input")?.value?.trim() || "";
    try {
      const res = await b.SaveAndExportReport({
        report: currentPreview,
        template_id: el("rep-template-select")?.value || "",
        formats: selectedFormats(),
        output_dir: el("output-dir")?.value || "",
      });
      const files = Object.entries(res.manifest?.files || {})
        .map(([k, v]) => `${k.toUpperCase()}: ${v}`)
        .join(" · ");
      const warns = (res.manifest?.warnings || []).join(" ");
      showBanner(fb(), "ok", `Exported ${files}${warns ? " (" + warns + ")" : ""}`);
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("set-ws-backup-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.ExportWorkspaceBackup !== "function") return;
    try {
      const p = await b.ExportWorkspaceBackup(el("output-dir")?.value || "");
      showBanner(el("set-feedback"), "ok", `Workspace backup saved to ${p}`);
    } catch (err) {
      showBanner(el("set-feedback"), "error", String(err));
    }
  });

  return { refreshAll, buildPreview };
}
