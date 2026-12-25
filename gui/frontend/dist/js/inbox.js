import { app, el, escapeHTML, flashButtonLabel, formatNumber, hideBanner, showBanner, state } from "./state.js";
import { getDataScope, renderScopeBanner, renderSnapshotOptions } from "./scope.js";

const CATEGORY_LABELS = {
  reputation_risk: "Reputation Risk",
  complaint: "Complaint",
  buying_intent: "Potential Customer",
  question: "Product Question",
  testimonial: "Testimonial Opp",
  general: "General",
};

export function setupInboxWorkspace() {
  const fb = () => el("inb-feedback");
  let items = [];
  let templates = [];
  let selectedId = "";
  let snapshots = [];
  let snapshotsLoaded = false;
  let lastImport = null;
  let previewPanel = null;
  let undoBtn = null;

  function ensurePreviewElements() {
    const syncBtn = el("inb-sync-btn");
    if (syncBtn && !syncBtn.dataset.previewBound) {
      syncBtn.dataset.previewBound = "1";
      if (!undoBtn) {
        undoBtn = document.createElement("button");
        undoBtn.id = "inb-undo-btn";
        undoBtn.type = "button";
        undoBtn.className = "btn btn-outline btn-sm";
        undoBtn.textContent = "Undo Last Import";
        undoBtn.style.display = "none";
        syncBtn.insertAdjacentElement("afterend", undoBtn);
        undoBtn.addEventListener("click", onUndoClick);
      }
      const anchor = el("inb-scope-banner") || syncBtn.parentElement;
      previewPanel = document.createElement("div");
      previewPanel.id = "inb-sync-preview";
      previewPanel.className = "ws-card hidden";
      previewPanel.style.marginTop = "10px";
      anchor.insertAdjacentElement("afterend", previewPanel);
    }
  }

  function skippedBreakdown(reasons) {
    const ordered = ["empty", "emoji_only", "tag_only", "spam"];
    const extra = Object.keys(reasons || {}).filter((k) => !ordered.includes(k));
    return [...ordered, ...extra]
      .map((k) => ({ k, n: Number(reasons?.[k] || 0) }))
      .filter((x) => x.n > 0)
      .map((x) => `${escapeHTML(x.k)}: ${formatNumber(x.n)}`)
      .join(", ");
  }

  function renderPreview(prev) {
    if (!previewPanel) return;
    previewPanel.classList.remove("hidden");
    const reasons = skippedBreakdown(prev?.skipped_reasons);
    const scope = prev?.scope || {};
    const age = [scope.collected_from, scope.collected_to].filter(Boolean).join(" → ") || "—";
    const dates = [scope.date_from, scope.date_to].filter(Boolean).join(" → ") || "—";
    previewPanel.innerHTML = `
      <div class="ws-card-head"><h3>Sync Preview — no changes written yet</h3></div>
      <div class="ws-card-body">
        <div class="suite-sla-strip" style="flex-wrap:wrap;gap:8px">
          <span><strong>Total comments:</strong> ${formatNumber(prev?.total_comments)}</span>
          <span><strong>Candidates:</strong> ${formatNumber(prev?.candidate_conversations)}</span>
          <span><strong>New:</strong> ${formatNumber(prev?.new_count)}</span>
          <span><strong>Existing (updated):</strong> ${formatNumber(prev?.existing_count)}</span>
          <span><strong>Skipped noise:</strong> ${formatNumber(prev?.skipped_noise)}${reasons ? ` (${reasons})` : ""}</span>
          <span><strong>Brand-own skipped:</strong> ${formatNumber(prev?.brand_own_skipped)}</span>
        </div>
        ${prev?.scope_warning ? `<div class="muted-text small" style="margin-top:6px"><strong>Scope warning:</strong> ${escapeHTML(prev.scope_warning)}</div>` : ""}
        <div class="muted-text small" style="margin-top:4px">
          <strong>Snapshot collected:</strong> ${escapeHTML(age)} &middot; <strong>Comment date range:</strong> ${escapeHTML(dates)}
        </div>
        <div class="muted-text small" style="margin-top:4px">
          ${escapeHTML(prev?.source_note || "Historical snapshot data, not live monitoring.")}
        </div>
        <div style="display:flex;gap:8px;margin-top:10px">
          <button type="button" class="btn btn-primary btn-sm" id="inb-confirm-sync-btn">Confirm Sync</button>
          <button type="button" class="btn btn-outline btn-sm" id="inb-cancel-sync-btn">Cancel</button>
        </div>
      </div>`;
    el("inb-confirm-sync-btn")?.addEventListener("click", onConfirmSync);
    el("inb-cancel-sync-btn")?.addEventListener("click", hidePreview);
  }

  function hidePreview() {
    if (previewPanel) previewPanel.classList.add("hidden");
  }

  async function onUndoClick() {
    const b = app();
    if (!b || typeof b.UndoLastInboxImport !== "function") return;
    const info = lastImport
      ? `Undo last import batch (${formatNumber((lastImport.created_item_ids || []).length)} created, ${formatNumber((lastImport.updated_item_ids || []).length)} updated)?\n\nOnly untouched conversations created by that batch are removed. Existing conversations, updated items, and human-edited items are kept.`
      : "Undo the last inbox import? Only untouched conversations created by that batch are removed.";
    if (!window.confirm(info)) return;
    hideBanner(fb());
    try {
      const res = await b.UndoLastInboxImport();
      showBanner(
        fb(),
        "ok",
        `Undid last import: removed ${formatNumber(res.removed_count)} created conversation(s); kept ${formatNumber(res.kept_updated_count)} updated and ${formatNumber(res.kept_edited_count)} human-edited item(s).`
      );
      hidePreview();
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function onConfirmSync() {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    try {
      const res = await b.SyncCommunityInbox(selectedIds(), state.brandHandle || "");
      const scopeBit = res?.scope?.summary ? ` Scope: ${res.scope.summary}` : "";
      const skipped = skippedBreakdown(res?.skipped_reasons);
      showBanner(
        fb(),
        "ok",
        `Synced ${formatNumber(res.synced_count)} conversations (${formatNumber(res.new_count)} new, ${formatNumber(res.updated_count)} updated, ${formatNumber(res.skipped_noise)} noise skipped${skipped ? `: ${skipped}` : ""}).${scopeBit}`
      );
      renderScopeBanner(el("inb-scope-banner"), res?.scope);
      hidePreview();
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function selectedIds() {
    const v = el("inb-snap-select")?.value || "";
    return v ? [v] : [];
  }

  async function loadSnapshots() {
    const b = app();
    if (!b || typeof b.ListWorkspaceSnapshots !== "function") {
      renderSnapshotOptions(el("inb-snap-select"), [], "", "All Workspace Snapshots (workspace-wide)");
      return;
    }
    try {
      snapshots = (await b.ListWorkspaceSnapshots("")) || [];
    } catch (_) {
      snapshots = [];
    }
    const sel = el("inb-snap-select");
    const prev = snapshotsLoaded ? sel?.value || "" : "";
    const fallback = snapshots.length ? snapshots[0].id : "";
    const chosen = prev && snapshots.some((s) => s.id === prev) ? prev : fallback;
    renderSnapshotOptions(sel, snapshots, chosen, "All Workspace Snapshots (workspace-wide)");
    snapshotsLoaded = true;
  }

  async function renderQueueScope() {
    const scope = await getDataScope(app(), [], "");
    if (!scope) return;
    renderScopeBanner(el("inb-scope-banner"), {
      ...scope,
      summary: `Inbox queue scope (existing synced items, not filtered by snapshot): ${scope.summary || ""}`,
    });
  }

  async function renderSelectedScope(prefix) {
    const scope = await getDataScope(app(), selectedIds(), "");
    if (!scope) return;
    renderScopeBanner(el("inb-scope-banner"), {
      ...scope,
      summary: `${prefix}${scope.summary || ""}`,
    });
  }

  async function refreshAll() {
    const b = app();
    if (!b || typeof b.GetCommunityMorningSummary !== "function") return;
    try {
      await loadSnapshots();
      const statusFilter = el("inb-status-filter")?.value || "open";
      const catFilter = el("inb-cat-filter")?.value || "all";
      const [summary, list, tpls] = await Promise.all([
        b.GetCommunityMorningSummary(),
        b.ListCommunityInbox(statusFilter, catFilter),
        b.ListReplyTemplates("all"),
      ]);
      items = list || [];
      templates = tpls || [];
      ensurePreviewElements();
      if (typeof b.GetLastInboxImport === "function") {
        try {
          lastImport = await b.GetLastInboxImport();
        } catch (_) {
          lastImport = null;
        }
      }
      if (undoBtn) {
        const canUndo = Boolean(lastImport && !lastImport.undone_at);
        undoBtn.style.display = canUndo ? "" : "none";
        if (canUndo) {
          undoBtn.title = `Last import: ${lastImport.created_at || ""} · ${(lastImport.created_item_ids || []).length} created`;
        }
      }
      renderMorningBoard(summary);
      renderQueue();
      renderTemplates();
      if (selectedId) {
        const match = items.find((x) => x.id === selectedId);
        if (match) renderDetail(match);
        else if (items.length) renderDetail(items[0]);
      } else if (items.length) {
        renderDetail(items[0]);
      } else {
        renderEmptyDetail();
      }
      await renderQueueScope();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function renderMorningBoard(sum) {
    const box = el("inb-morning-board");
    if (!box || !sum) return;
    box.innerHTML = `
      <div class="suite-prio-grid">
        <div class="suite-kpi kpi-crimson"><div class="suite-kpi-num">${formatNumber(sum.complaints_awaiting)}</div><div class="suite-kpi-label">Complaints awaiting</div></div>
        <div class="suite-kpi kpi-amber"><div class="suite-kpi-num">${formatNumber(sum.potential_customers)}</div><div class="suite-kpi-label">Potential customers</div></div>
        <div class="suite-kpi kpi-ochre"><div class="suite-kpi-num">${formatNumber(sum.unanswered_questions)}</div><div class="suite-kpi-label">Unanswered questions</div></div>
        <div class="suite-kpi kpi-emerald"><div class="suite-kpi-num">${formatNumber(sum.testimonial_opportunities)}</div><div class="suite-kpi-label">Testimonial opps</div></div>
        <div class="suite-kpi kpi-ink"><div class="suite-kpi-num">${formatNumber(sum.reputation_risks)}</div><div class="suite-kpi-label">Reputation risks</div></div>
      </div>
      <div class="suite-sla-strip">
        <span><strong>Avg response time:</strong> ${escapeHTML(sum.avg_response_time_label || "—")}</span>
        <span><strong>Response rate:</strong> ${Number(sum.response_rate_pct || 0).toFixed(1)}%</span>
        <span><strong>Overdue SLA:</strong> ${formatNumber(sum.overdue_conversations)}</span>
        <span><strong>Resolved:</strong> ${formatNumber(sum.total_resolved)}</span>
        <span><strong>Snoozed:</strong> ${formatNumber(sum.total_snoozed)}</span>
      </div>
      <div class="muted-text small" style="margin-top:6px">
        Historical snapshot queue: conversations are synced from collected/imported snapshots, not live monitoring. SLA timers count from each comment's original <code>created_at</code>, so overdue counts reflect snapshot data, not current live response obligations.
      </div>`;
  }

  function isOverdue(it) {
    if (!it.sla_due_at || it.status === "resolved" || it.status === "dismissed") return false;
    const t = Date.parse(it.sla_due_at);
    return Number.isFinite(t) && t < Date.now();
  }

  function renderQueue() {
    const listBox = el("inb-queue-list");
    if (!listBox) return;
    if (!items.length) {
      listBox.innerHTML = `<p class="muted-text small">No conversations match this filter. Click <strong>Sync from Snapshots</strong> to classify collected/imported comments.</p>`;
      return;
    }
    listBox.innerHTML = items
      .map((it) => {
        const active = it.id === selectedId ? "active" : "";
        const overdue = isOverdue(it);
        const catLabel = CATEGORY_LABELS[it.category] || it.category;
        return `<button type="button" class="inb-queue-row ${active}" data-id="${escapeHTML(it.id)}">
          <div class="inb-queue-head">
            <span class="badge-chip ${it.category === "reputation_risk" || it.category === "complaint" ? "badge-crimson" : it.category === "buying_intent" ? "badge-ochre" : ""}">${escapeHTML(catLabel)}</span>
            <span class="muted-text small">P${it.priority_score}</span>
            ${overdue ? `<span class="badge-chip badge-crimson">OVERDUE</span>` : ""}
            ${it.is_sarcasm ? `<span class="badge-chip">SARCASM</span>` : ""}
            ${it.reply_approved ? `<span class="badge-chip badge-emerald">APPROVED</span>` : ""}
          </div>
          <div class="inb-queue-user"><strong>@${escapeHTML(it.username || "unknown")}</strong> ${it.marketplace_channel ? `<span class="muted-text small">&middot; ${escapeHTML(it.marketplace_channel)}</span>` : ""}</div>
          <div class="inb-queue-text">${escapeHTML(it.comment_text)}</div>
          <div class="inb-queue-meta muted-text small">
            ${formatNumber(it.like_count)} likes &middot; ${escapeHTML(it.status)}${it.assignee ? ` &middot; Assigned: ${escapeHTML(it.assignee)}` : ""}
            ${it.comment_created_at ? ` &middot; posted ${escapeHTML(String(it.comment_created_at).replace("T", " ").slice(0, 16))}` : ""}
          </div>
        </button>`;
      })
      .join("");

    listBox.querySelectorAll(".inb-queue-row").forEach((btn) => {
      btn.addEventListener("click", () => {
        const found = items.find((x) => x.id === btn.dataset.id);
        if (found) {
          selectedId = found.id;
          renderQueue();
          renderDetail(found);
        }
      });
    });
  }

  function renderEmptyDetail() {
    selectedId = "";
    const box = el("inb-detail-pane");
    if (box) {
      box.innerHTML = `<p class="muted-text small">Select a conversation on the left to inspect context, generate an AI reply suggestion, approve it, and track response time.</p>`;
    }
  }

  function renderDetail(it) {
    selectedId = it.id;
    const box = el("inb-detail-pane");
    if (!box) return;
    const overdue = isOverdue(it);
    const tplOptions = templates
      .map((t) => `<option value="${escapeHTML(t.id)}">${escapeHTML(t.title)} (${escapeHTML(t.shortcut || t.category)})</option>`)
      .join("");

    box.innerHTML = `
      <div class="inb-detail-header">
        <div>
          <span class="badge-chip">${escapeHTML(CATEGORY_LABELS[it.category] || it.category)}</span>
          <span class="badge-chip">Priority ${it.priority_score}/100</span>
          ${overdue ? `<span class="badge-chip badge-crimson">SLA Overdue</span>` : ""}
          ${it.is_sarcasm ? `<span class="badge-chip badge-crimson">Sarcasm Detected</span>` : ""}
          ${it.marketplace_channel ? `<span class="badge-chip badge-ochre">${escapeHTML(it.marketplace_channel)}</span>` : ""}
        </div>
        ${
          it.post_url
            ? `<button type="button" class="btn btn-outline btn-xs" id="inb-open-ig-btn">Open Original Post &nearr;</button>`
            : ""
        }
      </div>

      <div class="inb-comment-card">
        <div class="small"><strong>@${escapeHTML(it.username || "unknown")}</strong> ${it.is_verified ? "✓ Verified" : ""} &middot; ${formatNumber(it.like_count)} likes &middot; Post: <code>${escapeHTML(it.post_shortcode || "—")}</code></div>
        <p class="inb-comment-quote">“${escapeHTML(it.comment_text)}”</p>
        <div class="muted-text small">
          Comment posted: ${escapeHTML((it.comment_created_at || "—").replace("T", " ").slice(0, 16))}
          &middot; Source: historical snapshot sync (not live monitoring)
          &middot; SLA Due: ${escapeHTML((it.sla_due_at || "—").replace("T", " ").slice(0, 16))}
          ${it.snoozed_until ? ` · Snoozed until: ${escapeHTML(it.snoozed_until.replace("T", " ").slice(0, 16))}` : ""}
          ${it.responded_at ? ` · Responded (${Math.round((it.response_time_sec || 0) / 60)}m)` : ""}
        </div>
      </div>

      <div class="giveaway-grid" style="margin-top:10px">
        <div class="modal-field">
          <label for="inb-assignee-inp">Assignee</label>
          <input id="inb-assignee-inp" type="text" value="${escapeHTML(it.assignee || "")}" placeholder="e.g. Rina / CS Team" />
        </div>
        <div class="modal-field">
          <label for="inb-status-sel">Status</label>
          <select id="inb-status-sel">
            ${["open", "in_progress", "snoozed", "resolved", "dismissed"]
              .map((st) => `<option value="${st}"${it.status === st ? " selected" : ""}>${st}</option>`)
              .join("")}
          </select>
        </div>
      </div>

      <div class="modal-field" style="margin-top:8px">
        <label for="inb-notes-inp">Internal Notes (Not visible to customer)</label>
        <textarea id="inb-notes-inp" rows="2" placeholder="Add handoff context, order check notes, or escalation details…">${escapeHTML(it.internal_notes || "")}</textarea>
      </div>

      <div class="inb-reply-box">
        <div class="inb-reply-head">
          <strong>Reply Assistant (Human Approval Required)</strong>
          <div style="display:flex;gap:6px;flex-wrap:wrap">
            <button type="button" class="btn btn-outline btn-xs" id="inb-gen-local-btn">Smart Draft (Local)</button>
            <button type="button" class="btn btn-ink btn-xs" id="inb-gen-ai-btn">AI Reply Suggestion</button>
          </div>
        </div>
        <div class="folder-row" style="margin:8px 0">
          <select id="inb-tpl-insert-sel"><option value="">Insert saved response template…</option>${tplOptions}</select>
          <button type="button" class="btn btn-outline btn-xs" id="inb-tpl-apply-btn">Insert</button>
        </div>
        <div id="inb-reply-meta" class="muted-text small" style="margin-bottom:6px"></div>
        <textarea id="inb-draft-reply" rows="3" placeholder="Generate or write a reply here. Must be approved before copying to publish…">${escapeHTML(it.draft_reply || "")}</textarea>
        <div class="inb-approval-bar">
          <span class="small">${it.reply_approved ? `✅ Approved by ${escapeHTML(it.approved_by || "Reviewer")}` : "⏳ Draft awaiting human approval before publishing"}</span>
          <div style="display:flex;gap:6px;flex-wrap:wrap">
            <button type="button" class="btn btn-outline btn-xs" id="inb-snooze-4h-btn">Snooze 4h</button>
            <button type="button" class="btn btn-outline btn-xs" id="inb-save-wf-btn">Save Notes/Draft</button>
            <button type="button" class="btn btn-ink btn-xs" id="inb-approve-btn">${it.reply_approved ? "Approved ✓" : "Approve Reply"}</button>
            <button type="button" class="btn btn-primary btn-xs" id="inb-copy-respond-btn" ${it.reply_approved ? "" : "disabled"}>Copy &amp; Mark Responded</button>
          </div>
        </div>
      </div>`;

    const b = app();

    el("inb-open-ig-btn")?.addEventListener("click", () => {
      if (b && it.post_url) b.OpenExternalURL(it.post_url);
    });

    el("inb-tpl-apply-btn")?.addEventListener("click", async () => {
      const tid = el("inb-tpl-insert-sel")?.value;
      const tpl = templates.find((t) => t.id === tid);
      if (!tpl) return;
      const filled = tpl.body.replaceAll("{username}", "@" + (it.username || ""));
      el("inb-draft-reply").value = filled;
      if (b) await b.UseReplyTemplate(tpl.id);
    });

    const generateReply = async (useAI) => {
      if (!b) return;
      hideBanner(fb());
      try {
        const sug = await b.GenerateInboxReplySuggestion({
          inbox_item_id: it.id,
          use_ai: useAI,
        });
        el("inb-draft-reply").value = sug.primary_reply || "";
        const meta = el("inb-reply-meta");
        if (meta) {
          const bits = [sug.tone_note || ""];
          if (sug.matched_faq_title) bits.push(`Grounded in FAQ: ${sug.matched_faq_title}`);
          if (sug.matched_template) bits.push(`Template: ${sug.matched_template}`);
          meta.textContent = bits.filter(Boolean).join(" · ");
        }
      } catch (err) {
        showBanner(fb(), "error", String(err));
      }
    };
    el("inb-gen-local-btn")?.addEventListener("click", () => generateReply(false));
    el("inb-gen-ai-btn")?.addEventListener("click", () => generateReply(true));

    el("inb-snooze-4h-btn")?.addEventListener("click", async () => {
      if (!b) return;
      await b.UpdateInboxItemWorkflow({ id: it.id, snooze_hours: 4 });
      showBanner(fb(), "ok", "Conversation snoozed for 4 hours.");
      await refreshAll();
    });

    el("inb-save-wf-btn")?.addEventListener("click", async () => {
      if (!b) return;
      await b.UpdateInboxItemWorkflow({
        id: it.id,
        status: el("inb-status-sel").value,
        assignee: el("inb-assignee-inp").value.trim(),
        internal_notes: el("inb-notes-inp").value.trim(),
        draft_reply: el("inb-draft-reply").value.trim(),
      });
      showBanner(fb(), "ok", "Conversation workflow saved.");
      await refreshAll();
    });

    el("inb-approve-btn")?.addEventListener("click", async () => {
      if (!b) return;
      const draft = el("inb-draft-reply").value.trim();
      if (!draft) {
        showBanner(fb(), "warn", "Write or generate a reply draft before approving.");
        return;
      }
      await b.UpdateInboxItemWorkflow({
        id: it.id,
        assignee: el("inb-assignee-inp").value.trim(),
        internal_notes: el("inb-notes-inp").value.trim(),
        draft_reply: draft,
        approve_reply: true,
        approved_by: el("inb-assignee-inp").value.trim() || "Marketing Team",
      });
      showBanner(fb(), "ok", "Reply approved by human reviewer. You can now copy and post on Instagram.");
      await refreshAll();
    });

    el("inb-copy-respond-btn")?.addEventListener("click", async (e) => {
      if (!b) return;
      const draft = el("inb-draft-reply").value.trim();
      try {
        await navigator.clipboard.writeText(draft);
        flashButtonLabel(e.currentTarget, "Copied & Resolved");
      } catch (_) {}
      await b.UpdateInboxItemWorkflow({
        id: it.id,
        draft_reply: draft,
        mark_responded: true,
      });
      showBanner(fb(), "ok", "Reply copied and conversation marked responded with response time logged.");
      await refreshAll();
    });
  }

  function renderTemplates() {
    const box = el("inb-templates-list");
    if (!box) return;
    box.innerHTML = !templates.length
      ? `<p class="muted-text small">No saved reply templates yet.</p>`
      : templates
          .map(
            (t) => `<div class="ws-list-row">
              <div>
                <span class="badge-chip">${escapeHTML(t.category)}</span>
                <span class="badge-chip">${escapeHTML(t.language.toUpperCase())}</span>
                <strong>${escapeHTML(t.title)}</strong>
                ${t.shortcut ? `<code>${escapeHTML(t.shortcut)}</code>` : ""}
                <span class="muted-text small">&middot; Used ${formatNumber(t.usage_count)}x</span>
                <div class="small" style="margin-top:3px">${escapeHTML(t.body)}</div>
              </div>
              <button type="button" class="btn btn-danger btn-xs inb-del-tpl" data-id="${escapeHTML(t.id)}">&times;</button>
            </div>`
          )
          .join("");
    box.querySelectorAll(".inb-del-tpl").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await app()?.DeleteReplyTemplate(btn.dataset.id);
        await refreshAll();
      });
    });
  }

  el("inb-sync-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    ensurePreviewElements();
    try {
      const prev = await b.PreviewCommunityInbox(selectedIds(), state.brandHandle || "");
      renderPreview(prev);
      if (previewPanel) previewPanel.scrollIntoView({ behavior: "smooth", block: "nearest" });
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("inb-snap-select")?.addEventListener("change", () => renderSelectedScope("Next sync target: "));
  el("inb-status-filter")?.addEventListener("change", refreshAll);
  el("inb-cat-filter")?.addEventListener("change", refreshAll);

  el("inb-add-tpl-btn")?.addEventListener("click", async () => {
    const b = app();
    const title = el("inb-tpl-title")?.value?.trim();
    const body = el("inb-tpl-body")?.value?.trim();
    if (!b || !title || !body) {
      showBanner(fb(), "warn", "Enter template title and reply body.");
      return;
    }
    await b.SaveReplyTemplate({
      title,
      category: el("inb-tpl-cat")?.value || "general",
      language: el("inb-tpl-lang")?.value || "id",
      shortcut: el("inb-tpl-shortcut")?.value?.trim() || "",
      body,
    });
    el("inb-tpl-title").value = "";
    el("inb-tpl-body").value = "";
    el("inb-tpl-shortcut").value = "";
    showBanner(fb(), "ok", `Saved reply template "${title}".`);
    await refreshAll();
  });

  return { refreshAll };
}
