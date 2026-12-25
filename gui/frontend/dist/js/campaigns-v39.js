import { app, el, escapeHTML, formatNumber, hideBanner, showBanner } from "./state.js";

function fmtCur(v, cur) {
  if (v === null || v === undefined || Number.isNaN(Number(v))) return "N/A";
  return `${cur ? cur + " " : ""}${Number(v).toLocaleString(undefined, { maximumFractionDigits: 0 })}`;
}

const AUTH_NOTE =
  "Authenticity scores are heuristic indicators, not proof. Fraud flags require human review before any creator action.";

function authNoteHTML() {
  return `<p class="muted-text small" data-note="authenticity" style="margin:6px 0 0">${escapeHTML(AUTH_NOTE)}</p>`;
}

export function setupCampaignsV39() {
  const fb = () => el("cmp-feedback");

  async function refreshKOLIntelligence() {
    const b = app();
    if (!b || typeof b.EvaluateKOLIntelligence !== "function") return;
    const box = el("cmp-kol-intel-table");
    if (!box) return;
    try {
      const msgs = String(el("cmp-target-msgs")?.value || "")
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
      const rows = (await b.EvaluateKOLIntelligence({
        campaign_id: el("cmp-campaign-select")?.value || "",
        target_messages: msgs,
      })) || [];
      if (!rows.length) {
        box.innerHTML = `<p class="muted-text small">Collect or import creator posts, then click <strong>Run KOL Authenticity &amp; Renewal Audit</strong>.</p>${authNoteHTML()}`;
        return;
      }
      const cell = `padding:4px 8px;white-space:nowrap`;
      box.innerHTML = `<div class="cmp-table-wrap"><table class="cmp-table cmp-table-compact">
        <thead>
          <tr>
            <th style="${cell}">Creator / KOL</th>
            <th class="num" style="${cell}">Authenticity</th>
            <th class="num" style="${cell}">Incremental Reach</th>
            <th class="num" style="${cell}">Cost / Meaningful</th>
            <th class="num" style="${cell}">Cost / Intent</th>
            <th class="num" style="${cell}">Msg Alignment</th>
            <th class="num" style="${cell}">Disclosure</th>
            <th style="${cell}">Renewal</th>
          </tr>
        </thead>
        <tbody>${rows
          .map((r) => {
            const authCls = r.authenticity_score >= 80 ? "badge-emerald" : r.authenticity_score >= 60 ? "badge-ochre" : "badge-crimson";
            const renCls = r.renewal_recommendation === "Renew" ? "badge-emerald" : r.renewal_recommendation === "Test Again" ? "badge-ochre" : "badge-crimson";
            const flagsHTML = (r.fraud_flags || [])
              .map((f) => {
                const label = `${f.title}: ${f.detail}`;
                return `<span class="badge-chip badge-ochre" title="${escapeHTML(label)}">⚠ ${escapeHTML(f.title)}</span>`;
              })
              .join(" ");
            return `<tr>
              <td style="${cell}">
                <strong>${escapeHTML(r.creator_name)}</strong>
                <span class="muted-text small"> · ${formatNumber(r.total_comments)} comments · ${Number(r.buying_intent_rate_pct || 0).toFixed(1)}% intent</span>
                ${flagsHTML ? `<span>${flagsHTML}</span>` : ""}
              </td>
              <td class="num" style="${cell}"><span class="badge-chip ${authCls}">${r.authenticity_score}/100 · ${escapeHTML(r.authenticity_status)}</span></td>
              <td class="num" style="${cell}">${formatNumber(r.incremental_unique_commenters)} (${Number(r.incremental_reach_pct || 0).toFixed(0)}%)</td>
              <td class="num" style="${cell}">${fmtCur(r.cost_per_meaningful_comment, r.currency)}</td>
              <td class="num" style="${cell}"><strong>${fmtCur(r.cost_per_buying_intent_comment, r.currency)}</strong></td>
              <td class="num" style="${cell}">${Number(r.message_alignment_pct || 0).toFixed(1)}%</td>
              <td class="num" style="${cell}">${r.disclosure_compliance_pct != null ? `${r.disclosure_compliance_pct}%` : "N/A"}</td>
              <td style="${cell}">
                <span class="badge-chip ${renCls}">${escapeHTML(r.renewal_recommendation)}</span>
                <span class="muted-text small" style="display:inline-block;max-width:220px;overflow:hidden;text-overflow:ellipsis;vertical-align:bottom" title="${escapeHTML(r.renewal_rationale)}">${escapeHTML(r.renewal_rationale)}</span>
              </td>
            </tr>`;
          })
          .join("")}</tbody>
      </table></div>${authNoteHTML()}`;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function refreshShortlist() {
    const b = app();
    if (!b || typeof b.ListKOLShortlist !== "function") return;
    const box = el("cmp-shortlist-list");
    if (!box) return;
    const list = (await b.ListKOLShortlist("")) || [];
    if (!list.length) {
      box.innerHTML = `<p class="muted-text small">No creators on the shortlist yet. Add shortlisted KOLs to track sponsored disclosure checklists &amp; run budget simulations.</p>`;
      return;
    }
    box.innerHTML = list
      .map(
        (k, idx) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <div>
              <span class="badge-chip">${escapeHTML(k.tier.toUpperCase())}</span>
              <strong>${escapeHTML(k.display_label)}</strong>
              <span class="muted-text small">@${escapeHTML(k.creator_handle)} · Est. ${fmtCur(k.estimated_fee, k.currency)}</span>
            </div>
            <button type="button" class="btn btn-danger btn-xs kol-sh-del" data-id="${escapeHTML(k.id)}">&times;</button>
          </div>
          <div style="display:flex;gap:10px;flex-wrap:wrap;font-size:12px">
            <label><input type="checkbox" class="kol-chk" data-idx="${idx}" data-field="disclosure_ad_tag" ${k.disclosure_ad_tag ? "checked" : ""} /> #ad / #sponsored tag</label>
            <label><input type="checkbox" class="kol-chk" data-idx="${idx}" data-field="disclosure_paid_partner" ${k.disclosure_paid_partner ? "checked" : ""} /> Paid Partnership label</label>
            <label><input type="checkbox" class="kol-chk" data-idx="${idx}" data-field="disclosure_claims_checked" ${k.disclosure_claims_checked ? "checked" : ""} /> BPOM / Claims checked</label>
            <label><input type="checkbox" class="kol-chk" data-idx="${idx}" data-field="disclosure_brief_approved" ${k.disclosure_brief_approved ? "checked" : ""} /> Brief approved</label>
          </div>
        </div>`
      )
      .join("");

    box.querySelectorAll(".kol-chk").forEach((chk) => {
      chk.addEventListener("change", async () => {
        const item = list[Number(chk.dataset.idx)];
        if (!item) return;
        item[chk.dataset.field] = chk.checked;
        await b.SaveKOLShortlistItem(item);
        await refreshKOLIntelligence();
      });
    });
    box.querySelectorAll(".kol-sh-del").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await b.DeleteKOLShortlistItem(btn.dataset.id);
        await refreshShortlist();
      });
    });
  }

  async function refreshExperiments() {
    const b = app();
    if (!b || typeof b.ListCampaignExperiments !== "function") return;
    const box = el("cmp-experiments-list");
    if (!box) return;
    const list = (await b.ListCampaignExperiments("all")) || [];
    if (!list.length) {
      box.innerHTML = `<p class="muted-text small">No campaign experiments logged yet. Record an A/B hypothesis below to compare post shortcodes.</p>`;
      return;
    }
    box.innerHTML = list
      .map(
        (e) => `<div class="ws-list-row" style="flex-direction:column;align-items:stretch;gap:6px">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <div>
              <span class="badge-chip">${escapeHTML(e.status.toUpperCase())}</span>
              <strong>${escapeHTML(e.title)}</strong>
              <span class="muted-text small">&middot; Metric: ${escapeHTML(e.primary_metric)}</span>
            </div>
            <div style="display:flex;gap:6px">
              <button type="button" class="btn btn-ink btn-xs exp-eval-btn" data-id="${escapeHTML(e.id)}">Evaluate A/B</button>
              <button type="button" class="btn btn-danger btn-xs exp-del-btn" data-id="${escapeHTML(e.id)}">&times;</button>
            </div>
          </div>
          <div class="small"><strong>Hypothesis:</strong> ${escapeHTML(e.hypothesis || "—")}</div>
          <div class="muted-text small">${escapeHTML(e.variant_a_label)}: [${escapeHTML((e.variant_a_shortcodes || []).join(", "))}] vs ${escapeHTML(e.variant_b_label)}: [${escapeHTML((e.variant_b_shortcodes || []).join(", "))}]</div>
          ${e.outcome_summary ? `<div class="small"><strong>Outcome:</strong> ${escapeHTML(e.outcome_summary)}</div>` : ""}
          ${e.lessons_learned ? `<div class="muted-text small"><strong>Lessons:</strong> ${escapeHTML(e.lessons_learned)}</div>` : ""}
          <div id="exp-eval-out-${escapeHTML(e.id)}" class="small"></div>
        </div>`
      )
      .join("");

    box.querySelectorAll(".exp-eval-btn").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const ev = await b.EvaluateCampaignExperiment(btn.dataset.id);
        const out = el(`exp-eval-out-${btn.dataset.id}`);
        if (out && ev) {
          out.innerHTML = `<div class="imp-preview-box" style="margin-top:6px">
            <strong>Winner: ${escapeHTML(ev.suggested_winner)}</strong> (${escapeHTML(ev.confidence)} confidence · ${ev.lift_pct >= 0 ? "+" : ""}${ev.lift_pct}% lift)
            <div class="muted-text small">${escapeHTML(ev.summary)}</div>
          </div>`;
        }
      });
    });

    box.querySelectorAll(".exp-del-btn").forEach((btn) => {
      btn.addEventListener("click", async () => {
        await b.DeleteCampaignExperiment(btn.dataset.id);
        await refreshExperiments();
      });
    });
  }

  el("cmp-kol-audit-btn")?.addEventListener("click", refreshKOLIntelligence);

  el("cmp-add-shortlist-btn")?.addEventListener("click", async () => {
    const b = app();
    const handle = el("cmp-sh-handle")?.value?.trim();
    if (!b || !handle) {
      showBanner(fb(), "warn", "Enter a creator @handle to shortlist.");
      return;
    }
    await b.SaveKOLShortlistItem({
      creator_handle: handle,
      display_label: handle.startsWith("@") ? handle : "@" + handle,
      tier: el("cmp-sh-tier")?.value || "micro",
      estimated_fee: Number(el("cmp-sh-fee")?.value || 0),
      currency: el("cmp-sh-cur")?.value?.trim() || "IDR",
    });
    el("cmp-sh-handle").value = "";
    showBanner(fb(), "ok", `Added ${handle} to KOL Shortlist & Disclosure Checklist.`);
    await refreshShortlist();
  });

  el("cmp-sim-run-btn")?.addEventListener("click", async () => {
    const b = app();
    const budget = Number(el("cmp-sim-budget")?.value || 0);
    const cur = el("cmp-sim-cur")?.value?.trim() || "IDR";
    if (!b || budget <= 0) {
      showBanner(fb(), "warn", "Enter a positive total campaign budget to simulate allocation.");
      return;
    }
    const sim = await b.SimulateKOLBudgetAllocation({
      total_budget: budget,
      currency: cur,
      campaign_id: el("cmp-campaign-select")?.value || "",
    });
    const out = el("cmp-sim-result");
    if (!out) return;
    if (!(sim.allocations || []).length) {
      out.innerHTML = `<p class="muted-text small">${escapeHTML(sim.assumptions_note || "No eligible creators found.")}</p>${authNoteHTML()}`;
      return;
    }
    out.innerHTML = `
      <div class="suite-sla-strip" style="margin-bottom:8px">
        <span><strong>Total Budget:</strong> ${fmtCur(sim.total_budget, sim.currency)}</span>
        <span><strong>Projected Meaningful:</strong> ${formatNumber(sim.total_projected_meaningful)}</span>
        <span><strong>Projected Buying Intent:</strong> ${formatNumber(sim.total_projected_intent)}</span>
        <span><strong>Blended Cost / Intent:</strong> ${fmtCur(sim.blended_cost_per_intent, sim.currency)}</span>
      </div>
      <div class="cmp-table-wrap"><table class="cmp-table">
        <thead><tr><th>Creator</th><th class="num">Share %</th><th class="num">Recommended Budget</th><th class="num">Proj. Meaningful</th><th class="num">Proj. Intent</th><th>Rationale</th></tr></thead>
        <tbody>${sim.allocations
          .map(
            (a) => `<tr>
              <td><strong>${escapeHTML(a.creator_name)}</strong></td>
              <td class="num">${a.weight_pct}%</td>
              <td class="num"><strong>${fmtCur(a.recommended_budget, a.currency)}</strong></td>
              <td class="num">${formatNumber(a.projected_meaningful_comments)}</td>
              <td class="num">${formatNumber(a.projected_buying_intent_comments)}</td>
              <td class="small">${escapeHTML(a.rationale)}</td>
            </tr>`
          )
          .join("")}</tbody>
      </table></div>
      <div class="muted-text small" style="margin-top:6px">${escapeHTML(sim.assumptions_note || "")}</div>
      ${authNoteHTML()}`;
  });

  el("cmp-add-exp-btn")?.addEventListener("click", async () => {
    const b = app();
    const title = el("cmp-exp-title")?.value?.trim();
    if (!b || !title) {
      showBanner(fb(), "warn", "Enter an experiment title.");
      return;
    }
    const parseSC = (id) =>
      String(el(id)?.value || "")
        .split(/[,\s]+/)
        .map((s) => s.trim())
        .filter(Boolean);
    await b.SaveCampaignExperiment({
      title,
      hypothesis: el("cmp-exp-hyp")?.value?.trim() || "",
      variant_a_label: el("cmp-exp-va-label")?.value?.trim() || "Variant A",
      variant_b_label: el("cmp-exp-vb-label")?.value?.trim() || "Variant B",
      variant_a_shortcodes: parseSC("cmp-exp-va-sc"),
      variant_b_shortcodes: parseSC("cmp-exp-vb-sc"),
      primary_metric: el("cmp-exp-metric")?.value || "intent_rate",
      lessons_learned: el("cmp-exp-lessons")?.value?.trim() || "",
      status: "running",
    });
    el("cmp-exp-title").value = "";
    el("cmp-exp-hyp").value = "";
    showBanner(fb(), "ok", `Saved experiment "${title}".`);
    await refreshExperiments();
  });

  async function refreshAllV39() {
    await Promise.all([refreshShortlist(), refreshExperiments(), refreshKOLIntelligence()]);
  }

  return { refreshAllV39 };
}
