import { app, el, escapeHTML, formatNumber, hideBanner, showBanner, state } from "./state.js";
import { setupCampaignsV39 } from "./campaigns-v39.js";
import { getDataScope, renderScopeBanner } from "./scope.js";

function fmtMoney(val, cur) {
  if (val === null || val === undefined || Number.isNaN(Number(val))) return "N/A";
  const prefix = cur ? `${cur} ` : "";
  return `${prefix}${Number(val).toLocaleString(undefined, { maximumFractionDigits: 2 })}`;
}

export function setupCampaignsWorkspace() {
  const fb = () => el("cmp-feedback");
  let lastReq = null;
  const v39 = setupCampaignsV39();

  async function updateScopeBanner() {
    const campaignId = el("cmp-campaign-select")?.value || "";
    const scope = await getDataScope(app(), [], campaignId);
    renderScopeBanner(el("cmp-scope-banner"), scope);
  }

  async function refreshAll() {
    const b = app();
    if (!b) return;
    try {
      const [camps, creators, metrics] = await Promise.all([
        b.ListCampaigns(false),
        b.ListCreators(),
        b.ListBusinessMetrics(""),
      ]);
      v39.refreshAllV39().catch(() => {});

      const campSel = el("cmp-campaign-select");
      if (campSel) {
        const prev = campSel.value;
        const postCodes = {};
        if (typeof b.ListCampaignPosts === "function") {
          await Promise.all(
            (camps || []).map(async (c) => {
              try {
                const posts = (await b.ListCampaignPosts(c.id)) || [];
                postCodes[c.id] = posts.map((p) => p.shortcode).filter(Boolean);
              } catch (_) {
                postCodes[c.id] = [];
              }
            })
          );
        }
        campSel.innerHTML =
          `<option value="">All Workspace Snapshots (workspace-wide)</option>` +
          (camps || [])
            .map((c) => {
              const date = String(c.created_at || "").slice(0, 10);
              const codes = postCodes[c.id] || [];
              const shown = codes.slice(0, 3).join(", ");
              const more = codes.length > 3 ? ` +${codes.length - 3}` : "";
              const label = `${c.name}${date ? ` · ${date}` : ""}${shown ? ` · ${shown}${more}` : ""}`;
              return `<option value="${escapeHTML(c.id)}"${c.id === prev ? " selected" : ""} title="${escapeHTML(label)}">${escapeHTML(label)}</option>`;
            })
            .join("");
      }

      const crBox = el("cmp-creators-registry");
      if (crBox) {
        crBox.innerHTML = !(creators || []).length
          ? `<span class="muted-text small">No creators or competitors registered yet.</span>`
          : creators
              .map(
                (cr) =>
                  `<div class="ws-list-row"><div><span class="badge-chip">${escapeHTML(cr.role)}</span> <strong>${escapeHTML(cr.display_label)}</strong> <span class="muted-text small">@${escapeHTML(cr.handle || "")}</span></div><button type="button" class="btn btn-danger btn-xs cmp-del-cr" data-id="${escapeHTML(cr.id)}">&times;</button></div>`
              )
              .join("");
        crBox.querySelectorAll(".cmp-del-cr").forEach((btn) => {
          btn.addEventListener("click", async () => {
            await b.DeleteCreator(btn.dataset.id);
            await refreshAll();
          });
        });
      }

      const bmBox = el("cmp-metrics-list");
      if (bmBox) {
        bmBox.innerHTML = !(metrics || []).length
          ? `<span class="muted-text small">No manual or imported business metrics yet. Add a creator fee, ad spend, reach, or revenue row below or via Import File.</span>`
          : metrics
              .slice(0, 20)
              .map(
                (m) =>
                  `<div class="ws-list-row"><div><span class="badge-chip">${escapeHTML(m.metric_name)}</span> <strong>${fmtMoney(m.value, m.currency)}</strong> <span class="muted-text small">${escapeHTML(m.creator_label || m.post_shortcode || m.attribution_scope)}</span></div><button type="button" class="btn btn-danger btn-xs cmp-del-bm" data-id="${escapeHTML(m.id)}">&times;</button></div>`
              )
              .join("");
        bmBox.querySelectorAll(".cmp-del-bm").forEach((btn) => {
          btn.addEventListener("click", async () => {
            await b.DeleteBusinessMetric(btn.dataset.id);
            await refreshAll();
          });
        });
      }
      await updateScopeBanner();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function evaluate() {
    const b = app();
    if (!b || typeof b.EvaluateCampaignStrategy !== "function") return;
    hideBanner(fb());
    const req = {
      campaign_id: el("cmp-campaign-select")?.value || "",
      brand_handle: state.brandHandle || "",
    };
    try {
      const rep = await b.EvaluateCampaignStrategy(req);
      lastReq = req;
      renderScopeBanner(el("cmp-scope-banner"), rep?.scope);
      renderReport(rep);
      if (el("cmp-export-btn")) el("cmp-export-btn").disabled = false;
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function renderReport(rep) {
    const warnEl = el("cmp-coverage-warnings");
    if (warnEl) {
      const warns = rep.coverage_warnings || [];
      if (warns.length) {
        warnEl.textContent = warns.join(" · ");
        warnEl.classList.remove("hidden");
      } else {
        warnEl.classList.add("hidden");
      }
    }

    const gBody = el("cmp-groups-table");
    if (gBody) {
      const groups = rep.groups || [];
      if (!groups.length) {
        gBody.innerHTML = `<p class="muted-text small">No snapshots available for comparison. Collect or import posts first.</p>`;
      } else {
        gBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr>
                  <th>Creator / Group</th>
                  <th>Role</th>
                  <th class="num">Comments</th>
                  <th class="num">Substantive %</th>
                  <th class="num">Intent %</th>
                  <th class="num">Spend</th>
                  <th class="num">Cost / Intent</th>
                  <th class="num">Cost / Substantive</th>
                  <th class="num">ROAS</th>
                </tr>
              </thead>
              <tbody>
                ${groups
                  .map((g) => {
                    const c = g.cost || {};
                    const cur = c.currency || "";
                    return `<tr>
                      <td><strong>${escapeHTML(g.group_name)}</strong></td>
                      <td><span class="badge-chip">${escapeHTML(g.role || "creator")}</span></td>
                      <td class="num">${formatNumber(g.observed_comments)}</td>
                      <td class="num">${Number(g.substantive_rate_pct || 0).toFixed(1)}%</td>
                      <td class="num">${Number(g.heuristic_intent_rate_pct || 0).toFixed(1)}% (${formatNumber(g.heuristic_intent_comments)})</td>
                      <td class="num">${fmtMoney(c.allocated_spend, cur)}</td>
                      <td class="num"><strong>${fmtMoney(c.cost_per_intent_comment, cur)}</strong></td>
                      <td class="num">${fmtMoney(c.cost_per_substantive_comment, cur)}</td>
                      <td class="num">${c.roas != null && Number.isFinite(Number(c.roas)) ? Number(c.roas).toFixed(2) + "x" : "N/A"}</td>
                    </tr>`;
                  })
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }

    const cpBody = el("cmp-content-perf-body");
    if (cpBody) {
      const rows = rep.content_performance || [];
      if (!rows.length) {
        cpBody.innerHTML = `<p class="muted-text small">No content format or tag performance rows yet.</p>`;
      } else {
        cpBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr><th>Dimension</th><th>Value</th><th class="num">Posts</th><th class="num">Comments</th><th class="num">Substantive %</th><th class="num">Intent %</th><th class="num">Avg Likes</th></tr>
              </thead>
              <tbody>
                ${rows
                  .map(
                    (r) => `<tr>
                    <td><span class="badge-chip">${escapeHTML(r.dimension)}</span></td>
                    <td><strong>${escapeHTML(r.value)}</strong></td>
                    <td class="num">${formatNumber(r.post_count)}</td>
                    <td class="num">${formatNumber(r.observed_comments)}</td>
                    <td class="num">${Number(r.substantive_rate_pct || 0).toFixed(1)}%</td>
                    <td class="num">${Number(r.intent_rate_pct || 0).toFixed(1)}%</td>
                    <td class="num">${Number(r.avg_comment_likes || 0).toFixed(1)}</td>
                  </tr>`
                  )
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }

    const tpBody = el("cmp-topics-body");
    if (tpBody) {
      const topics = rep.competitor_topics || [];
      const groups = rep.groups || [];
      if (!topics.length || !groups.length) {
        tpBody.innerHTML = `<p class="muted-text small">Run evaluation with 2+ creator/competitor groups to compare shared topics.</p>`;
      } else {
        tpBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr><th>Shared Topic</th>${groups.map((g) => `<th class="num">${escapeHTML(g.group_name)}</th>`).join("")}</tr>
              </thead>
              <tbody>
                ${topics
                  .map(
                    (t) =>
                      `<tr><td><strong>${escapeHTML(t.topic)}</strong></td>${groups
                        .map((g) => `<td class="num">${Number(t.group_share_pct?.[g.group_name] || 0).toFixed(1)}% (${formatNumber(t.group_counts?.[g.group_name] || 0)})</td>`)
                        .join("")}</tr>`
                  )
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }
  }

  el("cmp-eval-btn")?.addEventListener("click", evaluate);
  el("cmp-campaign-select")?.addEventListener("change", updateScopeBanner);
  el("cmp-export-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || !lastReq) return;
    try {
      const p = await b.ExportCampaignStrategy(lastReq, el("output-dir")?.value || "");
      showBanner(fb(), "ok", `Campaign comparison workbook exported to ${p}`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cmp-add-cr-btn")?.addEventListener("click", async () => {
    const b = app();
    const label = el("cmp-cr-label")?.value?.trim();
    if (!b || !label) return;
    try {
      await b.SaveCreator({
        display_label: label,
        handle: el("cmp-cr-handle")?.value?.trim() || "",
        role: el("cmp-cr-role")?.value || "creator",
      });
      el("cmp-cr-label").value = "";
      el("cmp-cr-handle").value = "";
      await refreshAll();
      showBanner(fb(), "ok", `Added "${label}" to creator/competitor registry.`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("cmp-add-bm-btn")?.addEventListener("click", async () => {
    const b = app();
    const val = Number(el("cmp-bm-value")?.value);
    if (!b || !Number.isFinite(val) || val < 0) {
      showBanner(fb(), "warn", "Enter a nonnegative numeric metric value.");
      return;
    }
    try {
      await b.SaveBusinessMetric({
        campaign_id: el("cmp-campaign-select")?.value || "",
        creator_label: el("cmp-bm-creator")?.value?.trim() || "",
        collaboration_id: el("cmp-bm-collab")?.value?.trim() || "",
        metric_name: el("cmp-bm-name")?.value || "collaboration_fee",
        value: val,
        currency: el("cmp-bm-currency")?.value?.trim() || "IDR",
        source_type: "manual",
      });
      el("cmp-bm-value").value = "";
      await refreshAll();
      showBanner(fb(), "ok", "Business metric saved.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  return { refreshAll, evaluate };
}
