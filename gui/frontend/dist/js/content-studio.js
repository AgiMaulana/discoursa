import { app, el, escapeHTML, formatNumber, hideBanner, showBanner } from "./state.js";

const CALENDAR_STAGES = [
  { key: "idea", label: "Idea" },
  { key: "drafting", label: "Drafting" },
  { key: "in_review", label: "In Review" },
  { key: "approved", label: "Approved" },
  { key: "scheduled", label: "Scheduled" },
  { key: "published", label: "Published" },
];

export function setupContentStudioV38({ getSelectedSnapshotIDs, onDraftsChanged }) {
  const fb = () => el("cnt-feedback");
  let calItems = [];
  let draggedCalId = "";

  async function refreshGaps() {
    const b = app();
    if (!b || typeof b.AnalyzeContentGaps !== "function") return;
    const box = el("cnt-gaps-list");
    if (!box) return;
    try {
      const gaps = (await b.AnalyzeContentGaps(getSelectedSnapshotIDs())) || [];
      if (!gaps.length) {
        box.innerHTML = `<p class="muted-text small">No content gaps detected yet. Collect or import comments first.</p>`;
        return;
      }
      box.innerHTML = gaps
        .map(
          (g, idx) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
              <div>
                <span class="badge-chip ${g.gap_status === "unaddressed" ? "badge-crimson" : "badge-ochre"}">${escapeHTML(g.gap_status.toUpperCase())} · Gap ${g.gap_score}</span>
                <strong>${escapeHTML(g.topic)}</strong>
                <span class="muted-text small">&middot; ${formatNumber(g.audience_mentions)} mentions · ${formatNumber(g.existing_coverage_count)} existing posts/FAQs</span>
              </div>
              <div style="display:flex;gap:6px;flex-wrap:wrap">
                <button type="button" class="btn btn-outline btn-xs cnt-hook-btn" data-idx="${idx}">Hook Ideas</button>
                <button type="button" class="btn btn-primary btn-xs cnt-repurpose-btn" data-idx="${idx}">Repurpose 1→4 Formats</button>
              </div>
            </div>
            <div class="muted-text small">${escapeHTML(g.rationale)}</div>
            <div class="small">${(g.sample_quotes || []).map((q) => `“${escapeHTML(q)}”`).join(" · ")}</div>
          </div>`
        )
        .join("");

      box.querySelectorAll(".cnt-hook-btn").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const g = gaps[Number(btn.dataset.idx)];
          if (!g) return;
          btn.disabled = true;
          try {
            await b.GenerateContentDraft({
              snapshot_ids: getSelectedSnapshotIDs(),
              artifact_type: "hook",
              topic_title: "Hooks: " + g.topic,
              source_comment_ids: g.source_comment_ids || [],
              use_ai: false,
            });
            showBanner(fb(), "ok", `Hook ideas generated for "${g.topic}" and added to Saved Drafts.`);
            await onDraftsChanged?.();
          } catch (err) {
            showBanner(fb(), "error", String(err));
          } finally {
            btn.disabled = false;
          }
        });
      });

      box.querySelectorAll(".cnt-repurpose-btn").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const g = gaps[Number(btn.dataset.idx)];
          if (!g) return;
          btn.disabled = true;
          try {
            const bundle = await b.RepurposeContentInsight({
              snapshot_ids: getSelectedSnapshotIDs(),
              topic_title: g.topic,
              source_comment_ids: g.source_comment_ids || [],
              use_ai: false,
            });
            showBanner(fb(), "ok", `Repurposed "${g.topic}" into ${(bundle.artifacts || []).length} formats (Reel, Carousel, Story, Caption) in Saved Drafts.`);
            await onDraftsChanged?.();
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

  async function refreshCalendar() {
    const b = app();
    if (!b || typeof b.ListEditorialCalendar !== "function") return;
    const board = el("cnt-cal-board");
    if (!board) return;
    try {
      calItems = (await b.ListEditorialCalendar("all")) || [];
      board.innerHTML = CALENDAR_STAGES.map((st) => {
        const colItems = calItems.filter((x) => x.approval_stage === st.key);
        return `<div class="cal-col" data-stage="${st.key}">
          <div class="cal-col-head">
            <span>${escapeHTML(st.label)}</span>
            <span class="badge-chip">${colItems.length}</span>
          </div>
          <div class="cal-col-body" data-stage="${st.key}">
            ${
              colItems.length
                ? colItems
                    .map(
                      (it) => `<div class="cal-card" draggable="true" data-id="${escapeHTML(it.id)}">
                        <div class="cal-card-top">
                          <span class="badge-chip">${escapeHTML(String(it.format || "reel").toUpperCase())}</span>
                          ${it.scheduled_date ? `<span class="muted-text small">${escapeHTML(it.scheduled_date)}</span>` : ""}
                        </div>
                        <div class="cal-card-title">${escapeHTML(it.title)}</div>
                        ${it.pillar ? `<div class="muted-text small">Pillar: ${escapeHTML(it.pillar)}</div>` : ""}
                        ${it.assignee ? `<div class="muted-text small">Owner: ${escapeHTML(it.assignee)}</div>` : ""}
                        <div class="cal-card-actions">
                          <select class="cal-stage-sel" data-id="${escapeHTML(it.id)}" aria-label="Approval stage">
                            ${CALENDAR_STAGES.map((s) => `<option value="${s.key}"${s.key === it.approval_stage ? " selected" : ""}>${s.label}</option>`).join("")}
                          </select>
                          <button type="button" class="btn btn-danger btn-xs cal-del-btn" data-id="${escapeHTML(it.id)}">&times;</button>
                        </div>
                      </div>`
                    )
                    .join("")
                : `<div class="muted-text small" style="padding:8px">Drop items here</div>`
            }
          </div>
        </div>`;
      }).join("");

      // Drag-and-drop wiring across stages
      board.querySelectorAll(".cal-card").forEach((card) => {
        card.addEventListener("dragstart", () => {
          draggedCalId = card.dataset.id;
          card.classList.add("dragging");
        });
        card.addEventListener("dragend", () => {
          card.classList.remove("dragging");
          draggedCalId = "";
        });
      });

      board.querySelectorAll(".cal-col-body").forEach((col) => {
        col.addEventListener("dragover", (e) => {
          e.preventDefault();
          col.classList.add("drag-over");
        });
        col.addEventListener("dragleave", () => col.classList.remove("drag-over"));
        col.addEventListener("drop", async (e) => {
          e.preventDefault();
          col.classList.remove("drag-over");
          const item = calItems.find((x) => x.id === draggedCalId);
          const nextStage = col.dataset.stage;
          if (!item || !nextStage || item.approval_stage === nextStage) return;
          item.approval_stage = nextStage;
          await b.SaveEditorialCalendarItem(item);
          await refreshCalendar();
        });
      });

      board.querySelectorAll(".cal-stage-sel").forEach((sel) => {
        sel.addEventListener("change", async () => {
          const item = calItems.find((x) => x.id === sel.dataset.id);
          if (!item) return;
          item.approval_stage = sel.value;
          await b.SaveEditorialCalendarItem(item);
          await refreshCalendar();
        });
      });

      board.querySelectorAll(".cal-del-btn").forEach((btn) => {
        btn.addEventListener("click", async () => {
          await b.DeleteEditorialCalendarItem(btn.dataset.id);
          await refreshCalendar();
        });
      });
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function refreshCreativeLab() {
    const b = app();
    if (!b || typeof b.RunCreativePerformanceLab !== "function") return;
    const box = el("cnt-creativelab-body");
    if (!box) return;
    try {
      const lab = await b.RunCreativePerformanceLab(getSelectedSnapshotIDs(), "");
      const renderTable = (title, rows) => `
        <div style="margin-bottom:14px">
          <div class="small" style="font-weight:700;margin-bottom:6px">${escapeHTML(title)}</div>
          ${
            !(rows || []).length
              ? `<p class="muted-text small">No post data in this dimension yet.</p>`
              : `<div class="cmp-table-wrap"><table class="cmp-table">
                  <thead><tr><th>Style / Dimension</th><th class="num">Posts</th><th class="num">Comments</th><th class="num">Substantive %</th><th class="num">Buying Intent %</th><th class="num">Praise %</th><th class="num">Score</th><th>Confidence</th></tr></thead>
                  <tbody>${rows
                    .map(
                      (r) => `<tr>
                        <td><strong>${escapeHTML(r.label)}</strong><div class="muted-text small">${escapeHTML(r.recommendation)}</div></td>
                        <td class="num">${formatNumber(r.post_count)}</td>
                        <td class="num">${formatNumber(r.total_comments)}</td>
                        <td class="num">${Number(r.substantive_rate_pct || 0).toFixed(1)}%</td>
                        <td class="num"><strong>${Number(r.buying_intent_pct || 0).toFixed(1)}%</strong></td>
                        <td class="num">${Number(r.praise_rate_pct || 0).toFixed(1)}%</td>
                        <td class="num"><span class="badge-chip">${Number(r.performance_score || 0).toFixed(1)}</span></td>
                        <td>${escapeHTML(r.confidence)}</td>
                      </tr>`
                    )
                    .join("")}</tbody>
                </table></div>`
          }
        </div>`;

      const fatigueHTML = !(lab.fatigue_signals || []).length
        ? `<p class="muted-text small">Need at least 2 posts sharing a creative theme/angle to measure creative fatigue over time.</p>`
        : lab.fatigue_signals
            .map(
              (f) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip ${f.status === "fatigued" ? "badge-crimson" : f.status === "watch" ? "badge-ochre" : "badge-emerald"}">${escapeHTML(f.status.toUpperCase())}</span>
                  <strong>${escapeHTML(f.theme)}</strong>
                  <span class="muted-text small">&middot; ${f.post_count} posts · Early avg ${f.early_avg_comments} → Recent avg ${f.recent_avg_comments} (${f.volume_delta_pct >= 0 ? "+" : ""}${f.volume_delta_pct}%)</span>
                  <div class="small" style="margin-top:3px">${escapeHTML(f.recommendation)}</div>
                </div>
              </div>`
            )
            .join("");

      box.innerHTML = `
        <div class="muted-text small" style="margin-bottom:10px">${escapeHTML(lab.coverage_note || "")}</div>
        ${renderTable("Hook Style Comparison", lab.hook_comparison)}
        ${renderTable("CTA Type Comparison", lab.cta_comparison)}
        ${renderTable("Storytelling Style Comparison", lab.storytelling_comparison)}
        ${renderTable("Creative Angle Comparison", lab.angle_comparison)}
        <div class="small" style="font-weight:700;margin:12px 0 6px">Creative Fatigue Detection</div>
        ${fatigueHTML}`;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function refreshUGC() {
    const b = app();
    if (!b || typeof b.ListUGCAssets !== "function") return;
    const box = el("cnt-ugc-list");
    if (!box) return;
    try {
      const list = (await b.ListUGCAssets("all")) || [];
      if (!list.length) {
        box.innerHTML = `<p class="muted-text small">No UGC assets tracked yet. Click <strong>Auto-Discover Testimonials</strong> to find high-praise audience comments.</p>`;
        return;
      }
      box.innerHTML = list
        .map(
          (u, idx) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
              <div>
                <strong>${escapeHTML(u.creator_handle || "@user")}</strong>
                <span class="badge-chip">${escapeHTML(u.asset_type)}</span>
                <span class="badge-chip ${u.permission_status === "granted" ? "badge-emerald" : u.permission_status === "declined" ? "badge-crimson" : "badge-ochre"}">Permission: ${escapeHTML(u.permission_status)}</span>
                <span class="badge-chip">Rights: ${escapeHTML(u.usage_rights)}</span>
                <span class="badge-chip">Publish: ${escapeHTML(u.publishing_status)}</span>
              </div>
              <button type="button" class="btn btn-danger btn-xs ugc-del-btn" data-id="${escapeHTML(u.id)}">&times;</button>
            </div>
            <div class="small">“${escapeHTML(u.quote_text)}”</div>
            <div style="display:flex;gap:6px;flex-wrap:wrap;align-items:center">
              <select class="ugc-perm-sel" data-idx="${idx}">
                ${["identified", "requested", "granted", "declined"].map((s) => `<option value="${s}"${u.permission_status === s ? " selected" : ""}>Permission: ${s}</option>`).join("")}
              </select>
              <select class="ugc-rights-sel" data-idx="${idx}">
                ${["unspecified", "organic_only", "paid_ads", "website", "all_channels"].map((s) => `<option value="${s}"${u.usage_rights === s ? " selected" : ""}>Rights: ${s}</option>`).join("")}
              </select>
              <select class="ugc-pub-sel" data-idx="${idx}">
                ${["backlog", "ready", "scheduled", "published", "archived"].map((s) => `<option value="${s}"${u.publishing_status === s ? " selected" : ""}>Status: ${s}</option>`).join("")}
              </select>
            </div>
          </div>`
        )
        .join("");

      const bindSelect = (cls, field) => {
        box.querySelectorAll("." + cls).forEach((sel) => {
          sel.addEventListener("change", async () => {
            const item = list[Number(sel.dataset.idx)];
            if (!item) return;
            item[field] = sel.value;
            await b.SaveUGCAsset(item);
            await refreshUGC();
          });
        });
      };
      bindSelect("ugc-perm-sel", "permission_status");
      bindSelect("ugc-rights-sel", "usage_rights");
      bindSelect("ugc-pub-sel", "publishing_status");

      box.querySelectorAll(".ugc-del-btn").forEach((btn) => {
        btn.addEventListener("click", async () => {
          await b.DeleteUGCAsset(btn.dataset.id);
          await refreshUGC();
        });
      });
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  // Event bindings
  el("cnt-cal-add-btn")?.addEventListener("click", async () => {
    const b = app();
    const title = el("cnt-cal-title")?.value?.trim();
    if (!b || !title) {
      showBanner(fb(), "warn", "Enter a content title for the editorial calendar.");
      return;
    }
    await b.SaveEditorialCalendarItem({
      title,
      format: el("cnt-cal-format")?.value || "reel",
      pillar: el("cnt-cal-pillar")?.value?.trim() || "Audience Insights",
      scheduled_date: el("cnt-cal-date")?.value || "",
      assignee: el("cnt-cal-assignee")?.value?.trim() || "",
      approval_stage: "idea",
    });
    el("cnt-cal-title").value = "";
    showBanner(fb(), "ok", `Added "${title}" to Editorial Calendar.`);
    await refreshCalendar();
  });

  el("cnt-cal-autofill-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const added = await b.AutoPopulateEditorialCalendar(getSelectedSnapshotIDs());
    showBanner(fb(), "ok", `Auto-scheduled ${(added || []).length} editorial slots from audience gaps.`);
    await refreshCalendar();
  });

  el("cnt-ugc-discover-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    const added = await b.DiscoverUGCFromSnapshots(getSelectedSnapshotIDs());
    showBanner(fb(), "ok", `Discovered ${(added || []).length} new UGC testimonial candidate(s).`);
    await refreshUGC();
  });

  async function refreshAllStudio() {
    await Promise.all([refreshGaps(), refreshCalendar(), refreshCreativeLab(), refreshUGC()]);
  }

  return { refreshAllStudio, refreshGaps, refreshCalendar, refreshCreativeLab, refreshUGC };
}
