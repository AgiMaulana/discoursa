import { app, el, escapeHTML, formatNumber, hideBanner, showBanner } from "./state.js";
import { getDataScope, renderScopeBanner, renderSnapshotOptions } from "./scope.js";

function renderInsightCards(items, emptyText) {
  if (!items || !items.length) return `<p class="muted-text small">${escapeHTML(emptyText)}</p>`;
  return items
    .map(
      (it) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
          <div>
            <strong>${escapeHTML(it.label)}</strong>
            <span class="badge-chip">${formatNumber(it.count)} (${Number(it.share_pct || 0).toFixed(1)}%)</span>
            <span class="badge-chip">n=${formatNumber(it.sample_size)}</span>
            <span class="badge-chip ${it.confidence === "High" ? "badge-emerald" : it.confidence === "Medium" ? "badge-ochre" : ""}">${escapeHTML(it.confidence)} Confidence</span>
          </div>
        </div>
        <div class="small">${escapeHTML(it.summary)}</div>
        ${
          (it.supporting_comments || []).length
            ? `<div class="muted-text small">Evidence: ${it.supporting_comments
                .slice(0, 3)
                .map((c) => `“${escapeHTML(c.text)}” (@${escapeHTML(c.username || "user")})`)
                .join(" · ")}</div>`
            : ""
        }
      </div>`
    )
    .join("");
}

export function setupIntelligenceWorkspace() {
  const fb = () => el("int-feedback");
  let snapshots = [];
  let snapshotsLoaded = false;

  function selectedIds() {
    const v = el("int-snap-select")?.value || "";
    return v ? [v] : [];
  }

  async function loadSnapshots() {
    const b = app();
    if (!b || typeof b.ListWorkspaceSnapshots !== "function") {
      renderSnapshotOptions(el("int-snap-select"), [], "", "All Workspace Snapshots (workspace-wide)");
      return;
    }
    try {
      snapshots = (await b.ListWorkspaceSnapshots("")) || [];
    } catch (_) {
      snapshots = [];
    }
    const sel = el("int-snap-select");
    const prev = snapshotsLoaded ? sel?.value || "" : "";
    const fallback = snapshots.length ? snapshots[0].id : "";
    const chosen = prev && snapshots.some((s) => s.id === prev) ? prev : fallback;
    renderSnapshotOptions(sel, snapshots, chosen, "All Workspace Snapshots (workspace-wide)");
    snapshotsLoaded = true;
  }

  async function updateScopeBanner(scope) {
    let s = scope;
    if (!s) s = await getDataScope(app(), selectedIds(), "");
    renderScopeBanner(el("int-scope-banner"), s);
  }

  function switchSubTab(tab) {
    document.querySelectorAll("#page-intelligence .int-subtab").forEach((btn) => {
      const act = btn.dataset.intTab === tab;
      btn.classList.toggle("active", act);
      btn.setAttribute("aria-selected", String(act));
    });
    ["marketing", "creator", "trends", "personas", "indonesian"].forEach((name) => {
      el(`int-panel-${name}`)?.classList.toggle("hidden", name !== tab);
    });
  }

  document.querySelectorAll("#page-intelligence .int-subtab").forEach((btn) => {
    btn.addEventListener("click", () => switchSubTab(btn.dataset.intTab));
  });

  async function refreshAll() {
    const b = app();
    if (!b || typeof b.RunMarketingIntelligence !== "function") return;
    hideBanner(fb());
    try {
      await loadSnapshots();
      const ids = selectedIds();
      const rawMsgs = String(el("int-recall-messages")?.value || "")
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);

      const [mi, creatorIntel, trends, personas, slangDict, idCal] = await Promise.all([
        b.RunMarketingIntelligence({ snapshot_ids: ids, target_messages: rawMsgs }),
        typeof b.RunCreatorIntelligence === "function" ? b.RunCreatorIntelligence(ids) : Promise.resolve(null),
        b.RunTrendRadar(ids),
        b.BuildAudiencePersonas(ids),
        b.ListIndonesianSlangDictionary(),
        b.ListIndonesianCampaignCalendar(),
      ]);

      renderMarketing(mi);
      renderCreatorLens(creatorIntel);
      await updateScopeBanner(mi.scope);
      renderTrends(trends);
      renderPersonas(personas);
      renderIndonesian(mi.indonesian_signals, slangDict, idCal);
      if (document.body.dataset.profileMode === "creator") {
        switchSubTab("creator");
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function renderCreatorLens(ci) {
    if (!ci) return;
    if (el("int-creator-requests")) {
      el("int-creator-requests").innerHTML = renderInsightCards(
        ci.viewer_requests,
        "No explicit Part 2, tutorial, gear, or topic requests detected yet."
      );
    }
    if (el("int-creator-confusion")) {
      el("int-creator-confusion").innerHTML = renderInsightCards(
        ci.confusion_signals,
        "No pacing, audio, or concept confusion signals detected."
      );
    }
    const debBox = el("int-creator-debate");
    if (debBox) {
      const items = ci.debate_radar || [];
      debBox.innerHTML = !items.length
        ? `<p class="muted-text small">No posts analyzed yet.</p>`
        : items
            .map(
              (d) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:4px">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px">
                  <strong>${escapeHTML(d.shortcode)}</strong>
                  <span class="badge-chip ${d.classification === "Debate / Polarizing" ? "badge-crimson" : d.classification === "Wholesome / High Agreement" ? "badge-emerald" : ""}">${escapeHTML(d.classification)}</span>
                </div>
                <div class="muted-text small">${escapeHTML(d.summary)} (Unweighted: ${Number(d.unweighted_pos_pct || 0).toFixed(1)}% vs Like-weighted: ${Number(d.like_weighted_pos_pct || 0).toFixed(1)}%)</div>
              </div>`
            )
            .join("");
    }
    const fmtBox = el("int-creator-formats");
    if (fmtBox) {
      const rows = ci.format_benchmarks || [];
      fmtBox.innerHTML = !rows.length
        ? `<p class="muted-text small">No format benchmarks available yet.</p>`
        : rows
            .map(
              (r) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip">${escapeHTML(String(r.format || "post").toUpperCase())}</span>
                  <strong>${formatNumber(r.post_count)} ${r.post_count === 1 ? "post" : "posts"}</strong>
                  <div class="muted-text small">Avg ${Number(r.avg_comments_per_post || 0).toFixed(1)} comments/post &middot; ${Number(r.substantive_rate_pct || 0).toFixed(1)}% substantive &middot; ${Number(r.question_rate_pct || 0).toFixed(1)}% questions &middot; ${Number(r.avg_comment_likes || 0).toFixed(1)} avg likes</div>
                </div>
              </div>`
            )
            .join("");
    }
  }

  function renderMarketing(mi) {
    if (!mi) return;
    const cov = el("int-coverage-note");
    if (cov) cov.textContent = mi.coverage_note || "";

    if (el("int-barriers-box")) el("int-barriers-box").innerHTML = renderInsightCards(mi.purchase_barriers, "No purchase barriers detected in current snapshots.");
    if (el("int-demand-box")) el("int-demand-box").innerHTML = renderInsightCards(mi.unmet_demand, "No explicit unmet product demands detected yet.");
    if (el("int-switching-box")) el("int-switching-box").innerHTML = renderInsightCards(mi.competitor_switching, "No competitor switching signals detected. Add competitor aliases in Settings to improve recall.");
    if (el("int-assoc-box")) el("int-assoc-box").innerHTML = renderInsightCards(mi.brand_associations, "No strong brand associations detected yet.");

    const priceBox = el("int-pricing-box");
    if (priceBox) {
      const pp = mi.pricing_perception || {};
      priceBox.innerHTML = `
        <div class="suite-sla-strip" style="margin-bottom:8px">
          <span><strong>Headline:</strong> ${escapeHTML(pp.headline || "—")}</span>
          <span><strong>Trend:</strong> ${escapeHTML(pp.trend_direction || "—")}</span>
          <span><strong>Confidence:</strong> ${escapeHTML(pp.confidence || "Low")}</span>
        </div>
        ${renderInsightCards(pp.segments, "No pricing mentions detected.")}`;
    }

    const journeyBox = el("int-journey-box");
    if (journeyBox) {
      const stages = mi.customer_journey || [];
      journeyBox.innerHTML = stages
        .map(
          (st) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:4px">
            <div style="display:flex;justify-content:space-between;align-items:center">
              <strong>${escapeHTML(st.stage)}</strong>
              <div>
                <span class="badge-chip">${formatNumber(st.count)} comments (${Number(st.share_pct || 0).toFixed(1)}%)</span>
                <span class="badge-chip">${escapeHTML(st.confidence)}</span>
              </div>
            </div>
            <div class="muted-text small">${escapeHTML(st.description)}</div>
            ${
              (st.supporting_comments || []).length
                ? `<div class="small">${st.supporting_comments
                    .slice(0, 2)
                    .map((c) => `“${escapeHTML(c.text)}”`)
                    .join(" · ")}</div>`
                : ""
            }
          </div>`
        )
        .join("");
    }

    const recallBox = el("int-recall-box");
    if (recallBox) {
      const mr = mi.message_recall || {};
      if (!(mr.target_messages || []).length) {
        recallBox.innerHTML = `<p class="muted-text small">Enter comma-separated campaign messages above (e.g. <code>bebas kilap, travel size, gratis ongkir</code>) and click <strong>Analyze</strong> to measure Campaign Message Recall.</p>`;
      } else {
        recallBox.innerHTML = `
          <div class="suite-sla-strip" style="margin-bottom:8px">
            <span><strong>Overall Recall:</strong> ${Number(mr.recall_pct || 0).toFixed(1)}% (${formatNumber(mr.matched_comments)}/${formatNumber(mr.substantive_total)})</span>
            <span><strong>Confidence:</strong> ${escapeHTML(mr.confidence || "Low")}</span>
          </div>
          ${renderInsightCards(mr.per_message, "No message matches found.")}`;
      }
    }
  }

  function renderTrends(tr) {
    if (!tr) return;
    const renderTrendList = (list, empty) =>
      !(list || []).length
        ? `<p class="muted-text small">${escapeHTML(empty)}</p>`
        : list
            .map(
              (item) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:4px">
                <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
                  <div>
                    <span class="badge-chip ${item.momentum_label === "surging" ? "badge-crimson" : item.momentum_label === "rising" ? "badge-ochre" : ""}">${escapeHTML(String(item.momentum_label || "").toUpperCase())} ${item.momentum_pct >= 0 ? "+" : ""}${Math.round(item.momentum_pct || 0)}%</span>
                    <strong>${escapeHTML(item.term)}</strong>
                    <span class="muted-text small">&middot; Recent: ${formatNumber(item.recent_count)} vs Baseline: ${formatNumber(item.baseline_count)} (${escapeHTML(item.confidence)})</span>
                  </div>
                </div>
                <div class="small">${escapeHTML(item.explanation)}</div>
                ${
                  (item.supporting_comments || []).length
                    ? `<div class="muted-text small">${item.supporting_comments
                        .slice(0, 2)
                        .map((c) => `“${escapeHTML(c.text)}”`)
                        .join(" · ")}</div>`
                    : ""
                }
              </div>`
            )
            .join("");

    if (el("int-trends-note")) el("int-trends-note").textContent = tr.coverage_note || "";
    if (el("int-trends-topics")) el("int-trends-topics").innerHTML = renderTrendList(tr.emerging_trends, "No emerging topic spikes detected yet.");
    if (el("int-trends-slang")) el("int-trends-slang").innerHTML = renderTrendList(tr.rising_slang, "No Indonesian slang spikes detected yet.");
    if (el("int-trends-requests")) el("int-trends-requests").innerHTML = renderTrendList(tr.recurring_requests, "No recurring product requests detected yet.");
  }

  function renderPersonas(personas) {
    const box = el("int-personas-list");
    if (!box) return;
    if (!(personas || []).length) {
      box.innerHTML = `<p class="muted-text small">Collect or import comments to build Audience Personas.</p>`;
      return;
    }
    box.innerHTML = personas
      .map(
        (p) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <div>
              <strong>${escapeHTML(p.name)}</strong>
              <span class="badge-chip">${formatNumber(p.unique_users)} users &middot; ${Number(p.share_pct || 0).toFixed(1)}% share</span>
              <span class="badge-chip">${escapeHTML(p.confidence)} Confidence</span>
            </div>
            ${(p.preferred_channels || []).length ? `<span class="badge-chip badge-ochre">Channels: ${escapeHTML(p.preferred_channels.join(", "))}</span>` : ""}
          </div>
          <div class="muted-text small">${escapeHTML(p.tagline)}</div>
          <div class="small"><strong>Motivations:</strong> ${escapeHTML((p.motivations || []).join(" · "))}</div>
          <div class="small"><strong>Objections:</strong> ${escapeHTML((p.objections || []).join(" · "))}</div>
          <div class="small"><strong>Recommended Angle:</strong> ${escapeHTML(p.recommended_angle)}</div>
          ${
            (p.supporting_comments || []).length
              ? `<div class="muted-text small">Voices: ${p.supporting_comments
                  .slice(0, 2)
                  .map((c) => `“${escapeHTML(c.text)}” (@${escapeHTML(c.username || "user")})`)
                  .join(" · ")}</div>`
              : ""
          }
        </div>`
      )
      .join("");
  }

  function renderIndonesian(ind, slangDict, idCal) {
    const mpBox = el("int-id-marketplace");
    if (mpBox && ind) {
      const langs = Object.entries(ind.language_breakdown || {})
        .map(([k, v]) => `<span class="badge-chip">${escapeHTML(k.toUpperCase())}: ${formatNumber(v)}</span>`)
        .join(" ");
      mpBox.innerHTML = `
        <div class="suite-mini-pills" style="margin-bottom:8px">${langs || "<span class='muted-text small'>No language breakdown yet</span>"}</div>
        <div class="small" style="font-weight:700;margin-bottom:6px">Marketplace Intent Detection (Shopee / Tokopedia / TikTok Shop / WhatsApp)</div>
        ${renderInsightCards(ind.marketplace_intent, "No marketplace channel inquiries detected yet.")}
        <div class="small" style="font-weight:700;margin:12px 0 6px">Detected Slang in Current Workspace</div>
        ${renderInsightCards(ind.top_slang, "No Indonesian slang detected in current comments.")}
        <div class="small" style="font-weight:700;margin:12px 0 6px">Context-Aware Sarcasm Detection (${formatNumber(ind.sarcasm_count || 0)} flagged)</div>
        ${
          (ind.sarcasm_examples || []).length
            ? ind.sarcasm_examples
                .map((c) => `<div class="ws-list-row"><div><span class="badge-chip badge-crimson">SARCASM</span> <strong>@${escapeHTML(c.username)}</strong>: “${escapeHTML(c.text)}”</div></div>`)
                .join("")
            : `<p class="muted-text small">No sarcastic complaints detected in current dataset.</p>`
        }`;
    }

    const dictBox = el("int-id-slang-dict");
    if (dictBox && slangDict) {
      dictBox.innerHTML = `<div class="cmp-table-wrap"><table class="cmp-table">
        <thead><tr><th>Term</th><th>Category</th><th>Sentiment</th><th>Meaning</th></tr></thead>
        <tbody>${slangDict
          .map(
            (s) => `<tr><td><strong>${escapeHTML(s.term)}</strong></td><td><span class="badge-chip">${escapeHTML(s.category)}</span></td><td>${escapeHTML(s.sentiment)}</td><td class="small">${escapeHTML(s.meaning)}</td></tr>`
          )
          .join("")}</tbody>
      </table></div>`;
    }

    const calBox = el("int-id-calendar");
    if (calBox && idCal) {
      calBox.innerHTML = idCal
        .slice(0, 10)
        .map(
          (ev) => `<div class="ws-list-row">
            <div>
              <span class="badge-chip ${ev.status === "active" || ev.status === "upcoming_soon" ? "badge-ochre" : ""}">${escapeHTML(ev.start_date)}</span>
              <strong>${escapeHTML(ev.name)}</strong>
              <div class="muted-text small">${escapeHTML((ev.playbook_tips || []).join(" "))}</div>
            </div>
          </div>`
        )
        .join("");
    }
  }

  el("int-run-btn")?.addEventListener("click", refreshAll);
  el("int-snap-select")?.addEventListener("change", () => updateScopeBanner());

  return { refreshAll };
}
