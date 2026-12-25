import { app, el, escapeHTML, formatNumber, hideBanner, showBanner, state } from "./state.js";
import { setupContentStudioV38 } from "./content-studio.js";
import { getDataScope, renderScopeBanner } from "./scope.js";

export function setupContentWorkspace() {
  const fb = () => el("cnt-feedback");
  let snapshots = [];
  let opportunities = [];
  let drafts = [];
  let libraryItems = [];
  let leads = [];
  let feedbackItems = [];

  function switchSubTab(tab) {
    document.querySelectorAll("#page-content .cnt-subtab").forEach((btn) => {
      const act = btn.dataset.cntTab === tab;
      btn.classList.toggle("active", act);
      btn.setAttribute("aria-selected", String(act));
    });
    ["opportunities", "gaps", "calendar", "creativelab", "ugc", "drafts", "voice", "library", "leads", "feedback"].forEach((name) => {
      el(`cnt-panel-${name}`)?.classList.toggle("hidden", name !== tab);
    });
  }

  document.querySelectorAll("#page-content .cnt-subtab").forEach((btn) => {
    btn.addEventListener("click", () => switchSubTab(btn.dataset.cntTab));
  });

  function selectedSnapshotIDs() {
    const sel = el("cnt-snap-select");
    if (!sel || !sel.value) return snapshots.slice(0, 1).map((s) => s.id);
    if (sel.value === "__all__") return snapshots.map((s) => s.id);
    return [sel.value];
  }

  const studioV38 = setupContentStudioV38({
    getSelectedSnapshotIDs: selectedSnapshotIDs,
    onDraftsChanged: () => refreshDrafts(),
  });

  async function refreshAll() {
    const b = app();
    if (!b) return;
    try {
      snapshots = (await b.ListWorkspaceSnapshots("")) || [];
      const sel = el("cnt-snap-select");
      if (sel) {
        const prev = sel.value;
        const chosen =
          prev && (prev === "__all__" || snapshots.some((s) => s.id === prev))
            ? prev
            : snapshots.length
              ? snapshots[0].id
              : "__all__";
        sel.innerHTML =
          `<option value="__all__">All Workspace Snapshots (workspace-wide, ${snapshots.length})</option>` +
          snapshots
            .map(
              (s) =>
                `<option value="${escapeHTML(s.id)}"${s.id === chosen ? " selected" : ""}>${escapeHTML(s.label || s.shortcode)} (${formatNumber(s.collected_count)})</option>`
            )
            .join("");
      }
      await Promise.all([refreshDrafts(), refreshVoice(), refreshLibrary(), refreshLeads(), refreshFeedback(), studioV38.refreshAllStudio()]);
      await refreshOpportunities();
      await updateScopeBanner();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function updateScopeBanner() {
    const ids = selectedSnapshotIDs();
    const scope = await getDataScope(app(), ids, "");
    renderScopeBanner(el("cnt-scope-banner"), scope);
  }

  async function refreshOpportunities() {
    const b = app();
    if (!b || typeof b.ListContentOpportunities !== "function") return;
    const ids = selectedSnapshotIDs();
    const box = el("cnt-opps-list");
    if (!ids.length) {
      if (box) box.innerHTML = `<p class="muted-text small">Collect or import comments first to discover content opportunities.</p>`;
      return;
    }
    try {
      const likeWeighted = Boolean(el("cnt-like-weight")?.checked);
      opportunities = (await b.ListContentOpportunities(ids, "", likeWeighted)) || [];
      if (!box) return;
      if (!opportunities.length) {
        box.innerHTML = `<p class="muted-text small">No recurring questions, buying intent, or feedback signals detected yet.</p>`;
        return;
      }
      box.innerHTML = opportunities
        .map(
          (o, idx) => `
        <div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <div>
              <span class="badge-chip">${escapeHTML(o.taxonomy)}</span>
              <strong>${escapeHTML(o.title)}</strong>
              <span class="muted-text small">&middot; ${formatNumber(o.count)} comments (${Number(o.prevalence_pct || 0).toFixed(1)}%) &middot; Like-weight: ${formatNumber(o.like_weighted_score)}</span>
            </div>
            <div style="display:flex;gap:6px">
              <button type="button" class="btn btn-outline btn-xs cnt-draft-btn" data-idx="${idx}" data-ai="0">Template Draft</button>
              <button type="button" class="btn btn-primary btn-xs cnt-draft-btn" data-idx="${idx}" data-ai="1">AI Draft (${escapeHTML(o.suggested_format)})</button>
            </div>
          </div>
          <div class="muted-text small">${escapeHTML(o.coverage_note)}</div>
          <div class="small">${(o.sample_quotes || []).map((q) => `“${escapeHTML(q)}”`).join(" &middot; ")}</div>
        </div>`
        )
        .join("");

      box.querySelectorAll(".cnt-draft-btn").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const opp = opportunities[Number(btn.dataset.idx)];
          if (!opp) return;
          hideBanner(fb());
          btn.disabled = true;
          try {
            const art = await b.GenerateContentDraft({
              snapshot_ids: selectedSnapshotIDs(),
              artifact_type: opp.suggested_format || "reel_script",
              topic_title: opp.title,
              source_comment_ids: opp.source_comment_ids || [],
              coverage_note: opp.coverage_note || "",
              use_ai: btn.dataset.ai === "1",
            });
            showBanner(fb(), "ok", `Draft "${art.title}" (v${art.version}) saved to Drafts.`);
            await refreshDrafts();
            switchSubTab("drafts");
          } catch (err) {
            showBanner(fb(), "error", String(err));
          } finally {
            btn.disabled = false;
          }
        });
      });
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function refreshDrafts() {
    const b = app();
    if (!b || typeof b.ListContentArtifacts !== "function") return;
    drafts = (await b.ListContentArtifacts("")) || [];
    const box = el("cnt-drafts-list");
    if (!box) return;
    if (!drafts.length) {
      box.innerHTML = `<p class="muted-text small">No saved drafts yet. Generate one from Content Opportunities.</p>`;
      return;
    }
    box.innerHTML = drafts
      .map(
        (d, idx) => `
      <div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
          <div>
            <span class="badge-chip">${escapeHTML(d.artifact_type)}</span>
            <strong>${escapeHTML(d.title)}</strong>
            <span class="muted-text small">v${d.version} &middot; ${escapeHTML(d.status)} &middot; ${(d.source_comment_ids || []).length} source comments</span>
          </div>
          <div style="display:flex;gap:6px">
            <button type="button" class="btn btn-outline btn-xs cnt-save-draft-btn" data-idx="${idx}">Save Edit</button>
            <button type="button" class="btn btn-danger btn-xs cnt-del-draft-btn" data-id="${escapeHTML(d.id)}">Delete</button>
          </div>
        </div>
        <textarea class="cnt-draft-textarea" data-idx="${idx}" rows="4">${escapeHTML(d.body)}</textarea>
      </div>`
      )
      .join("");

    box.querySelectorAll(".cnt-save-draft-btn").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const d = drafts[Number(btn.dataset.idx)];
        const ta = box.querySelector(`.cnt-draft-textarea[data-idx="${btn.dataset.idx}"]`);
        if (!d || !ta) return;
        try {
          await b.SaveContentArtifact({ ...d, body: ta.value });
          showBanner(fb(), "ok", `Saved updated version of "${d.title}".`);
          await refreshDrafts();
        } catch (err) {
          showBanner(fb(), "error", String(err));
        }
      });
    });
    box.querySelectorAll(".cnt-del-draft-btn").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await b.DeleteContentArtifact(btn.dataset.id);
        await refreshDrafts();
      });
    });
  }

  async function refreshVoice() {
    const b = app();
    if (!b || typeof b.ListBrandVoices !== "function") return;
    const list = (await b.ListBrandVoices()) || [];
    const cur = list[0] || {};
    if (el("cnt-voice-id")) el("cnt-voice-id").value = cur.id || "";
    if (el("cnt-voice-name")) el("cnt-voice-name").value = cur.name || "Default Brand Voice";
    if (el("cnt-voice-audience")) el("cnt-voice-audience").value = cur.target_audience || "";
    if (el("cnt-voice-tone")) el("cnt-voice-tone").value = cur.tone || "";
    if (el("cnt-voice-lang")) el("cnt-voice-lang").value = cur.language || "en";
    if (el("cnt-voice-guidelines")) el("cnt-voice-guidelines").value = cur.guidelines || "";
    if (el("cnt-voice-prohibited")) el("cnt-voice-prohibited").value = (cur.prohibited_phrases || []).join(", ");
  }

  async function refreshLibrary() {
    const b = app();
    if (!b || typeof b.ListLibraryItems !== "function") return;
    libraryItems = (await b.ListLibraryItems("")) || [];
    const box = el("cnt-library-list");
    if (!box) return;
    if (!libraryItems.length) {
      box.innerHTML = `<p class="muted-text small">No FAQ or testimonial entries saved yet.</p>`;
      return;
    }
    box.innerHTML = libraryItems
      .map(
        (it) => `
      <div class="ws-list-row">
        <div>
          <span class="badge-chip">${escapeHTML(it.kind.toUpperCase())}</span>
          <strong>${escapeHTML(it.title)}</strong>
          <span class="muted-text small">&middot; Approval: ${escapeHTML(it.approval_status)} &middot; Reuse: ${escapeHTML(it.reuse_permission)}</span>
          <div class="small">${escapeHTML(it.question_or_quote)}</div>
          ${it.suggested_copy ? `<div class="muted-text small">Reply: ${escapeHTML(it.suggested_copy)}</div>` : ""}
        </div>
        <button type="button" class="btn btn-danger btn-xs cnt-del-lib-btn" data-id="${escapeHTML(it.id)}">&times;</button>
      </div>`
      )
      .join("");
    box.querySelectorAll(".cnt-del-lib-btn").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await b.DeleteLibraryItem(btn.dataset.id);
        await refreshLibrary();
      });
    });
  }

  async function refreshLeads() {
    const b = app();
    if (!b || typeof b.ListLeads !== "function") return;
    leads = (await b.ListLeads("")) || [];
    const box = el("cnt-leads-list");
    if (!box) return;
    if (!leads.length) {
      box.innerHTML = `<p class="muted-text small">No leads tracked yet. Click "Scan Unanswered Leads" to pull buying-intent questions from your dataset.</p>`;
      return;
    }
    box.innerHTML = leads
      .map(
        (l, idx) => `
      <div class="ws-list-row">
        <div>
          <strong>@${escapeHTML(l.username || "unknown")}</strong>
          <span class="muted-text small">(${escapeHTML(l.post_shortcode || "")})</span>
          <div class="small">${escapeHTML(l.comment_text)}</div>
          ${l.owner_note ? `<div class="muted-text small">Note: ${escapeHTML(l.owner_note)}</div>` : ""}
        </div>
        <div style="display:flex;gap:6px;align-items:center">
          <select class="cnt-lead-status" data-idx="${idx}">
            ${["new", "review", "follow_up", "closed"]
              .map((st) => `<option value="${st}"${l.status === st ? " selected" : ""}>${st}</option>`)
              .join("")}
          </select>
        </div>
      </div>`
      )
      .join("");
    box.querySelectorAll(".cnt-lead-status").forEach((sel) => {
      sel.addEventListener("change", async () => {
        const lead = leads[Number(sel.dataset.idx)];
        if (!lead) return;
        await b.SaveLead({ ...lead, status: sel.value });
        showBanner(fb(), "ok", `Lead @${lead.username} moved to "${sel.value}".`);
        await refreshLeads();
      });
    });
  }

  async function refreshFeedback() {
    const b = app();
    if (!b || typeof b.ListProductFeedback !== "function") return;
    feedbackItems = (await b.ListProductFeedback()) || [];
    const box = el("cnt-feedback-list");
    if (!box) return;
    if (!feedbackItems.length) {
      box.innerHTML = `<p class="muted-text small">No product feedback items tracked yet.</p>`;
      return;
    }
    box.innerHTML = feedbackItems
      .map(
        (f) => `
      <div class="ws-list-row">
        <div>
          <span class="badge-chip">${escapeHTML(f.feedback_type)}</span>
          <strong>${escapeHTML(f.topic)}</strong>
          ${f.product ? `<span class="muted-text small">&middot; ${escapeHTML(f.product)}</span>` : ""}
          <span class="muted-text small">&middot; Freq: ${formatNumber(f.frequency)} &middot; Status: ${escapeHTML(f.status)}</span>
        </div>
      </div>`
      )
      .join("");
  }

  el("cnt-refresh-opps-btn")?.addEventListener("click", refreshOpportunities);
  el("cnt-snap-select")?.addEventListener("change", () => {
    refreshOpportunities();
    updateScopeBanner();
  });

  el("cnt-save-voice-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const prohib = String(el("cnt-voice-prohibited")?.value || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    try {
      const saved = await b.SaveBrandVoice({
        id: el("cnt-voice-id")?.value || "",
        name: el("cnt-voice-name")?.value?.trim() || "Default Brand Voice",
        target_audience: el("cnt-voice-audience")?.value?.trim() || "",
        tone: el("cnt-voice-tone")?.value?.trim() || "",
        language: el("cnt-voice-lang")?.value?.trim() || "en",
        guidelines: el("cnt-voice-guidelines")?.value?.trim() || "",
        prohibited_phrases: prohib,
      });
      if (el("cnt-voice-id")) el("cnt-voice-id").value = saved.id;
      showBanner(fb(), "ok", `Brand voice saved (v${saved.version}).`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cnt-add-lib-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const quote = el("cnt-lib-quote")?.value?.trim();
    if (!quote) {
      showBanner(fb(), "warn", "Enter a question or testimonial quote.");
      return;
    }
    try {
      await b.SaveLibraryItem({
        kind: el("cnt-lib-kind")?.value || "faq",
        title: el("cnt-lib-title")?.value?.trim() || "",
        question_or_quote: quote,
        suggested_copy: el("cnt-lib-reply")?.value?.trim() || "",
        approval_status: el("cnt-lib-approval")?.value || "approved",
        reuse_permission: el("cnt-lib-permission")?.value || "granted_anonymous",
      });
      el("cnt-lib-title").value = "";
      el("cnt-lib-quote").value = "";
      el("cnt-lib-reply").value = "";
      await refreshLibrary();
      showBanner(fb(), "ok", "Saved to FAQ / Testimonial library.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cnt-export-lib-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    try {
      const p = await b.ExportLibrary("", el("output-dir")?.value || "", true, true);
      showBanner(fb(), "ok", `Exported approved library items (anonymized) to ${p}`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cnt-sync-leads-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    try {
      await b.SyncLeadsFromSnapshots(selectedSnapshotIDs(), state.brandHandle || "");
      await refreshLeads();
      showBanner(fb(), "ok", "Synced unanswered buying-intent comments to Leads pipeline.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cnt-export-leads-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    try {
      const p = await b.ExportLeads("", el("output-dir")?.value || "", false);
      showBanner(fb(), "ok", `Exported leads handoff CSV to ${p}`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cnt-add-fb-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const topic = el("cnt-fb-topic")?.value?.trim();
    if (!topic) return;
    try {
      await b.SaveProductFeedback({
        topic,
        product: el("cnt-fb-product")?.value?.trim() || "",
        feedback_type: el("cnt-fb-type")?.value || "request",
        frequency: Number(el("cnt-fb-freq")?.value || 1),
        status: "open",
      });
      el("cnt-fb-topic").value = "";
      await refreshFeedback();
      showBanner(fb(), "ok", "Product feedback logged.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  return { refreshAll };
}
