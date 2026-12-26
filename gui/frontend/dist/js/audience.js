import { app, el, escapeHTML, formatNumber, hideBanner, showBanner, state } from "./state.js";
import { renderScopeBanner } from "./scope.js";

export function setupWorkspaceNavigation(onSwitch) {
  const nav = el("sidebar-nav");
  if (!nav) return;

  const activate = (workspace) => {
    state.activeWorkspace = workspace;
    nav.querySelectorAll(".nav-item").forEach((btn) => {
      const isMatch = btn.dataset.workspace === workspace;
      btn.classList.toggle("active", isMatch);
      if (isMatch) {
        btn.setAttribute("aria-current", "page");
      } else {
        btn.removeAttribute("aria-current");
      }
    });
    document.querySelectorAll(".workspace-page").forEach((page) => {
      page.classList.toggle("hidden", page.id !== `page-${workspace}`);
    });
    if (typeof onSwitch === "function") {
      onSwitch(workspace);
    }
  };

  nav.querySelectorAll(".nav-item").forEach((btn) => {
    btn.addEventListener("click", () => {
      const ws = btn.dataset.workspace;
      if (ws) activate(ws);
    });
  });

  return { activate };
}

export function updateActiveDatasetLabel(label) {
  const node = el("sidebar-active-dataset");
  if (node) {
    node.textContent = label || "Live session";
  }
}

export function setupAudienceWorkspace() {
  let snapshots = [];
  let lastRequest = null;

  const feedback = () => el("aud-feedback");

  async function refreshSnapshots() {
    const b = app();
    if (!b || typeof b.ListWorkspaceSnapshots !== "function") return;
    try {
      snapshots = (await b.ListWorkspaceSnapshots("")) || [];
    } catch (err) {
      snapshots = [];
      showBanner(feedback(), "error", String(err));
    }
    renderSnapshotSelectors();
  }

  function renderSnapshotSelectors() {
    const list = el("aud-snapshots-list");
    const baseSel = el("aud-baseline-select");
    if (!list || !baseSel) return;

    if (!snapshots.length) {
      list.innerHTML = `<span class="muted-text small">No saved snapshots in this workspace yet. Collect or import comments first.</span>`;
      baseSel.innerHTML = `<option value="">None (No returning comparison)</option>`;
      return;
    }

    const prevChecked = new Set(
      Array.from(list.querySelectorAll('input[type="checkbox"]:checked')).map((i) => i.value)
    );
    if (prevChecked.size === 0) {
      snapshots.slice(0, Math.min(2, snapshots.length)).forEach((s) => prevChecked.add(s.id));
    }

    list.innerHTML = snapshots
      .map((s) => {
        const checked = prevChecked.has(s.id) ? "checked" : "";
        const meta = `${formatNumber(s.collected_count)} comments · ${s.source_type || "local"}`;
        return `
        <label class="aud-snap-item">
          <input type="checkbox" value="${escapeHTML(s.id)}" ${checked} />
          <span class="aud-snap-label"><strong>${escapeHTML(s.label || s.shortcode)}</strong> <span class="muted-text small">(${escapeHTML(meta)})</span></span>
        </label>`;
      })
      .join("");

    const prevBase = baseSel.value;
    baseSel.innerHTML =
      `<option value="">None (No returning comparison)</option>` +
      snapshots
        .map(
          (s) =>
            `<option value="${escapeHTML(s.id)}"${s.id === prevBase ? " selected" : ""}>${escapeHTML(s.label || s.shortcode)} (${formatNumber(s.collected_count)} comments)</option>`
        )
        .join("");
  }

  function buildRequest() {
    const list = el("aud-snapshots-list");
    const selected = list
      ? Array.from(list.querySelectorAll('input[type="checkbox"]:checked')).map((i) => i.value)
      : [];
    const baseId = el("aud-baseline-select")?.value || "";
    const minPosts = Number(el("aud-min-posts")?.value || 1);
    const minComments = Number(el("aud-min-comments")?.value || 2);
    return {
      current_snapshot_ids: selected,
      baseline_snapshot_ids: baseId ? [baseId] : [],
      deduplicate_snapshots: Boolean(el("aud-dedup-toggle")?.checked),
      brand_handle: state.brandHandle || "",
      min_advocate_posts: Math.max(1, minPosts),
      min_advocate_comments: Math.max(2, minComments),
    };
  }

  async function runAnalysis() {
    const b = app();
    if (!b || typeof b.AnalyzeAudience !== "function") return;
    hideBanner(feedback());
    const req = buildRequest();
    if (!req.current_snapshot_ids.length) {
      showBanner(feedback(), "warn", "Select at least one dataset or snapshot to analyze.");
      return;
    }
    try {
      const [res, sf] = await Promise.all([
        b.AnalyzeAudience(req),
        typeof b.GetSuperfanReport === "function" ? b.GetSuperfanReport(req.current_snapshot_ids) : Promise.resolve(null),
      ]);
      lastRequest = req;
      renderResults(res);
      renderSuperfans(sf);
      if (el("aud-export-xlsx-btn")) el("aud-export-xlsx-btn").disabled = false;
      if (el("aud-export-csv-btn")) el("aud-export-csv-btn").disabled = false;
    } catch (err) {
      showBanner(feedback(), "error", String(err));
    }
  }

  function renderSuperfans(sf) {
    const box = el("aud-superfans-body");
    if (!box) return;
    if (!sf) {
      box.innerHTML = `<p class="muted-text small">Run analysis to classify commenters by loyalty tier.</p>`;
      return;
    }
    const core = sf.core_superfans || [];
    const ret = sf.series_retention || [];
    box.innerHTML = `
      <div class="suite-sla-strip" style="margin-bottom:10px">
        <span><strong>Core Superfans (3+ posts):</strong> ${formatNumber(sf.core_superfan_count || 0)}</span>
        <span><strong>Returning (2 posts):</strong> ${formatNumber(sf.returning_count || 0)}</span>
        <span><strong>New (1 post):</strong> ${formatNumber(sf.new_count || 0)}</span>
        <span><strong>Repeat Loyalty Rate:</strong> ${Number(sf.loyalty_rate_pct || 0).toFixed(1)}%</span>
      </div>
      <div class="aud-controls-grid">
        <div>
          <div class="small" style="font-weight:700;margin-bottom:6px">Top Core Superfans</div>
          ${
            core.length
              ? core
                  .slice(0, 8)
                  .map(
                    (f) => `<div class="ws-list-row">
                      <div>
                        <strong>@${escapeHTML(f.username)}</strong>
                        <span class="badge-chip badge-emerald">${formatNumber(f.posts_engaged)} posts</span>
                        <div class="muted-text small">${formatNumber(f.substantive_comments)}/${formatNumber(f.total_comments)} substantive &middot; ${formatNumber(f.total_likes)} likes</div>
                      </div>
                    </div>`
                  )
                  .join("")
              : `<p class="muted-text small">No commenters across 3+ posts in the selected scope yet.</p>`
          }
        </div>
        <div>
          <div class="small" style="font-weight:700;margin-bottom:6px">Series Retention (Post-to-Post)</div>
          ${
            ret.length
              ? ret
                  .map(
                    (r) => `<div class="ws-list-row">
                      <div>
                        <strong>${escapeHTML(r.from_post)} &rarr; ${escapeHTML(r.to_post)}</strong>
                        <div class="muted-text small">${formatNumber(r.retained_count)} / ${formatNumber(r.from_commenters)} retained (${Number(r.retention_pct || 0).toFixed(1)}% &middot; Jaccard ${Number(r.jaccard_pct || 0).toFixed(1)}%)</div>
                      </div>
                    </div>`
                  )
                  .join("")
              : `<p class="muted-text small">Select multiple posts/episodes to see post-to-post audience retention.</p>`
          }
        </div>
      </div>`;
  }

  function renderResults(res) {
    renderScopeBanner(el("aud-scope-banner"), res?.scope);
    renderOverlapWarnings(res);
    renderClassifications(res);
    const sum = res?.summary || {};
    const overlap = res?.overlap || {};
    const advocates = res?.advocates || [];
    const creators = res?.creators || [];

    el("aud-kpi-comments").textContent = formatNumber(sum.observed_comments ?? 0);
    el("aud-kpi-users").textContent = formatNumber(sum.identified_unique_commenters ?? 0);
    el("aud-kpi-coverage").textContent = `Identity coverage: ${Number(sum.identity_coverage_pct ?? 0).toFixed(1)}%`;
    el("aud-kpi-substantive").textContent = `${Number(sum.substantive_rate_pct ?? 0).toFixed(1)}%`;
    el("aud-kpi-intent").textContent = `Buying intent: ${Number(sum.heuristic_intent_rate_pct ?? 0).toFixed(1)}% (${formatNumber(sum.distinct_intent_commenters ?? 0)} users)`;

    if (sum.baseline_selected && sum.returning_commenters !== null && sum.returning_commenters !== undefined) {
      el("aud-kpi-returning").textContent = formatNumber(sum.returning_commenters);
      el("aud-kpi-returning-sub").textContent = `${Number(sum.returning_rate_pct ?? 0).toFixed(1)}% of current identified`;
    } else if (res?.baseline_warning) {
      el("aud-kpi-returning").textContent = "N/A";
      el("aud-kpi-returning-sub").textContent = "Baseline invalid — choose a distinct baseline";
    } else {
      el("aud-kpi-returning").textContent = "N/A";
      el("aud-kpi-returning-sub").textContent = "Select a baseline snapshot";
    }

    const notesEl = el("aud-coverage-notes");
    const allNotes = [...(sum.coverage_notes || []), ...(overlap.coverage_notes || [])];
    if (notesEl) {
      if (allNotes.length > 0) {
        notesEl.textContent = allNotes.join(" · ");
        notesEl.classList.remove("hidden");
      } else {
        notesEl.classList.add("hidden");
      }
    }
    renderDefinitions(res);

    // Overlap matrix
    const ovBody = el("aud-overlap-body");
    if (ovBody) {
      const pairs = overlap.pairs || [];
      if (!pairs.length) {
        ovBody.innerHTML = `<p class="muted-text small">Select 2+ snapshots or a multi-post campaign to compute pairwise audience overlap.</p>`;
      } else {
        ovBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr>
                  <th>Group A</th>
                  <th>Group B</th>
                  <th class="num">Group A Users</th>
                  <th class="num">Group B Users</th>
                  <th class="num">Shared</th>
                  <th class="num">Union</th>
                  <th class="num">Jaccard %</th>
                  <th>Top Shared Commenters</th>
                </tr>
              </thead>
              <tbody>
                ${pairs
                  .map((p) => {
                    const handles = (p.shared_users || [])
                      .slice(0, 5)
                      .map((u) => (u.primary_handle ? "@" + u.primary_handle : u.identity_key))
                      .join(", ");
                    return `<tr>
                      <td><strong>${escapeHTML(p.group_a_name)}</strong></td>
                      <td><strong>${escapeHTML(p.group_b_name)}</strong></td>
                      <td class="num">${formatNumber(p.group_a_commenters)}</td>
                      <td class="num">${formatNumber(p.group_b_commenters)}</td>
                      <td class="num"><strong>${formatNumber(p.shared_count)}</strong></td>
                      <td class="num">${formatNumber(p.union_count)}</td>
                      <td class="num"><strong>${Number(p.jaccard_pct ?? 0).toFixed(1)}%</strong></td>
                      <td class="small">${escapeHTML(handles || "—")}</td>
                    </tr>`;
                  })
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }

    // Advocates
    const advBody = el("aud-advocates-body");
    const th = res?.thresholds || {};
    const minPostsEff = Number(th.min_advocate_posts ?? lastRequest?.min_advocate_posts ?? 1) || 1;
    const minCommentsEff = Number(th.min_advocate_comments ?? lastRequest?.min_advocate_comments ?? 2) || 2;
    if (advBody) {
      if (!advocates.length) {
        const insufficient = th.advocate_status === "insufficient_evidence" || th.sample_sufficient === false;
        const statusText = insufficient
          ? `Insufficient evidence: ${formatNumber(th.sample_comments ?? sum.observed_comments ?? 0)} comment(s) across ${formatNumber(th.sample_posts ?? 0)} post(s) cannot satisfy the active threshold (&ge; ${formatNumber(minCommentsEff)} comments across &ge; ${formatNumber(minPostsEff)} distinct posts). This is not proof that no advocates exist.`
          : `Zero at current thresholds (&ge; ${formatNumber(minCommentsEff)} comments across &ge; ${formatNumber(minPostsEff)} distinct posts). Zero at this threshold is not proof that no advocates exist — supportive praise is heuristic and may be missed.`;
        advBody.innerHTML = `<p class="muted-text small">${escapeHTML(th.advocate_status_note || statusText)}</p>
          <p class="muted-text small">Active thresholds: min posts ${formatNumber(minPostsEff)} · min comments ${formatNumber(minCommentsEff)}. ${escapeHTML(statusText)}</p>`;
      } else {
        advBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr>
                  <th>Commenter</th>
                  <th>Confidence</th>
                  <th class="num">Comments</th>
                  <th class="num">Supportive</th>
                  <th class="num">Posts</th>
                  <th class="num">Total Likes</th>
                  <th>Evidence Quote</th>
                </tr>
              </thead>
              <tbody>
                ${advocates
                  .slice(0, 30)
                  .map(
                    (a) => `<tr>
                    <td><strong>${escapeHTML(a.primary_handle ? "@" + a.primary_handle : a.identity_key)}</strong></td>
                    <td><span class="badge-chip">${escapeHTML(a.confidence || "handle")}</span></td>
                    <td class="num">${formatNumber(a.comment_count)}</td>
                    <td class="num">${formatNumber(a.supportive_comments)}</td>
                    <td class="num">${formatNumber(a.distinct_posts)}</td>
                    <td class="num">${formatNumber(a.total_likes)}</td>
                    <td class="small">${escapeHTML((a.evidence_quotes || [])[0] || "—")}</td>
                  </tr>`
                  )
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }

    // Baseline Creator Comparison
    const crBody = el("aud-creators-body");
    if (crBody) {
      if (!creators.length) {
        crBody.innerHTML = `<p class="muted-text small">No group rows available yet.</p>`;
      } else {
        crBody.innerHTML = `
          <div class="cmp-table-wrap">
            <table class="cmp-table">
              <thead>
                <tr>
                  <th>Group / Post</th>
                  <th class="num">Comments</th>
                  <th class="num">Unique Users</th>
                  <th class="num">Substantive %</th>
                  <th class="num">Questions %</th>
                  <th class="num">Buying Intent %</th>
                  <th class="num">Avg Likes</th>
                  <th class="num">Peer Overlap</th>
                </tr>
              </thead>
              <tbody>
                ${creators
                  .map(
                    (c) => `<tr>
                    <td><strong>${escapeHTML(c.group_name)}</strong></td>
                    <td class="num">${formatNumber(c.observed_comments)}</td>
                    <td class="num">${formatNumber(c.identified_commenters)}</td>
                    <td class="num">${Number(c.substantive_rate_pct ?? 0).toFixed(1)}%</td>
                    <td class="num">${Number(c.question_rate_pct ?? 0).toFixed(1)}%</td>
                    <td class="num">${Number(c.heuristic_intent_rate_pct ?? 0).toFixed(1)}%</td>
                    <td class="num">${Number(c.avg_likes ?? 0).toFixed(1)}</td>
                    <td class="num">${c.peer_overlap_jaccard_avg != null ? Number(c.peer_overlap_jaccard_avg).toFixed(1) + "%" : "N/A"}</td>
                  </tr>`
                  )
                  .join("")}
              </tbody>
            </table>
          </div>`;
      }
    }
  }

  function renderDefinitions(res) {
    const notesEl = el("aud-coverage-notes");
    if (!notesEl || !notesEl.parentElement) return;
    let box = el("aud-definitions");
    if (!box) {
      box = document.createElement("div");
      box.id = "aud-definitions";
      box.className = "ws-card";
      box.setAttribute("role", "note");
      notesEl.parentElement.insertBefore(box, notesEl.nextSibling);
    }
    const th = res?.thresholds || {};
    const defs = th.definitions || {};
    const sum = res?.summary || {};
    const minPosts = Number(th.min_advocate_posts ?? 1) || 1;
    const minComments = Number(th.min_advocate_comments ?? 2) || 2;
    const substantiveDef =
      defs.substantive ||
      "Non-noise comment. Emoji-only, tag/mention-only, empty, and spam-rule matches are excluded.";
    const uniqueDef =
      defs.unique_commenter ||
      "Identity-resolved commenter: stable user ID first, handle fallback only when unambiguous.";
    const advocateDef =
      defs.advocate ||
      "Repeat supportive commenter: identity-resolved commenter with at least min comments across min distinct posts and a matching supportive-praise heuristic.";
    const zeroDef =
      defs.zero_threshold ||
      "Zero at the active threshold is not proof that no advocates exist.";
    const insufficient = th.advocate_status === "insufficient_evidence" || th.sample_sufficient === false;
    const statusBadge = insufficient
      ? "Insufficient evidence"
      : th.advocate_status === "zero_at_current_rules"
        ? "Zero at current thresholds"
        : th.advocate_status === "candidates_found"
          ? "Candidates found"
          : "Heuristic estimate";
    box.innerHTML = `
      <div class="ws-card-head"><h3>Definitions &amp; Active Thresholds</h3>
        <span class="muted-text small">Heuristic estimates — not facts</span>
      </div>
      <div class="ws-card-body small">
        <div><strong>Substantive comment:</strong> ${escapeHTML(substantiveDef)} <span class="muted-text">(${formatNumber(sum.substantive_comments ?? 0)} of ${formatNumber(sum.observed_comments ?? 0)} comments = ${Number(sum.substantive_rate_pct ?? 0).toFixed(1)}%)</span></div>
        <div><strong>Unique commenter:</strong> ${escapeHTML(uniqueDef)} <span class="muted-text">(${formatNumber(sum.identified_unique_commenters ?? 0)} identified; identity coverage ${Number(sum.identity_coverage_pct ?? 0).toFixed(1)}%)</span></div>
        <div><strong>Advocate:</strong> ${escapeHTML(advocateDef)} <span class="muted-text">(active thresholds: &ge; ${formatNumber(minComments)} comments across &ge; ${formatNumber(minPosts)} distinct posts · <span class="badge-chip">${escapeHTML(statusBadge)}</span>)</span></div>
        <div><strong>Zero vs. insufficient:</strong> ${escapeHTML(zeroDef)}</div>
        <div class="muted-text">${escapeHTML(th.advocate_status_note || "Zero at the current threshold is not proof that no advocates exist; it reports only that no candidate matched these rules at this sample size.")}</div>
      </div>`;
  }

  async function exportAudience(fmt) {
    const b = app();
    if (!b || typeof b.ExportAudienceAnalysis !== "function" || !lastRequest) return;
    hideBanner(feedback());
    try {
      const outDir = el("output-dir")?.value || "";
      const saved = await b.ExportAudienceAnalysis(lastRequest, outDir, fmt);
      showBanner(feedback(), "ok", `Audience report exported to: ${saved}`);
    } catch (err) {
      showBanner(feedback(), "error", String(err));
    }
  }

  function renderOverlapWarnings(res) {
    const box = el("aud-overlap-warnings");
    if (!box) return;
    const warnings = res?.overlap_warnings || [];
    const parts = [];
    if (res?.baseline_warning) {
      parts.push(`<div class="small"><strong>Baseline unavailable:</strong> ${escapeHTML(res.baseline_warning)}</div>`);
    }
    if (warnings.length) {
      parts.push(
        `<div class="small"><strong>Overlapping snapshots detected (${warnings.length}):</strong></div>` +
          warnings
            .map(
              (w) =>
                `<div class="small" style="margin-top:4px">${escapeHTML(w.message)} ` +
                `<button type="button" class="btn btn-outline btn-xs aud-exclude-btn" data-exclude="${escapeHTML(w.snapshot_b_id)}">Exclude "${escapeHTML(w.snapshot_b_label)}"</button> ` +
                `<button type="button" class="btn btn-outline btn-xs aud-exclude-btn" data-exclude="${escapeHTML(w.snapshot_a_id)}">Exclude "${escapeHTML(w.snapshot_a_label)}"</button></div>`
            )
            .join("")
      );
    }
    if (res?.excluded_snapshots?.length) {
      parts.push(`<div class="small"><strong>Excluded from this run:</strong> ${escapeHTML(res.excluded_snapshots.join(", "))}</div>`);
    }
    if (!parts.length) {
      box.classList.add("hidden");
      box.innerHTML = "";
      return;
    }
    box.innerHTML = parts.join("");
    box.classList.remove("hidden");
  }

  const STATUS_LABELS = {
    heuristic_estimate: "Heuristic estimate",
    insufficient_evidence: "Insufficient evidence",
    zero_at_current_rules: "Zero at current rules",
    human_reviewed: "Human reviewed",
  };

  function renderClassifications(res) {
    const box = el("aud-classifications-body");
    if (!box) return;
    const cats = res?.classifications || [];
    const aiRows = res?.ai_comparison || [];
    const snapIds = res?.scope?.snapshot_ids || [];
    const primarySnap = snapIds[0] || "";
    if (!cats.length) {
      box.innerHTML = `<p class="muted-text small">No classification data available for this scope.</p>`;
      return;
    }
    const catsHTML = cats
      .map((c) => {
        const evidence = (c.evidence_sample || [])
          .map(
            (ev) => `<li class="small">
              <strong>@${escapeHTML(ev.username || "unknown")}</strong>
              <span class="muted-text">(${escapeHTML(ev.confidence || "heuristic")}${ev.matched ? "" : " · excluded/corrected-out"})</span>:
              "${escapeHTML(ev.text || "")}"
              ${
                primarySnap
                  ? `<button type="button" class="btn btn-outline btn-xs aud-cls-btn" data-snap="${escapeHTML(primarySnap)}" data-cmt="${escapeHTML(ev.comment_id)}" data-cat="${escapeHTML(c.category)}" data-action="confirm" data-orig="${ev.matched ? "1" : "0"}">Confirm</button>
                     <button type="button" class="btn btn-outline btn-xs aud-cls-btn" data-snap="${escapeHTML(primarySnap)}" data-cmt="${escapeHTML(ev.comment_id)}" data-cat="${escapeHTML(c.category)}" data-action="${ev.matched ? "exclude" : "correct"}" data-orig="${ev.matched ? "1" : "0"}">${ev.matched ? "Exclude" : "Include"}</button>`
                  : ""
              }
            </li>`
          )
          .join("");
        return `<div class="aud-class-item" style="margin-bottom:10px">
          <div><strong>${escapeHTML(c.label)}</strong>
            <span class="badge-chip">${escapeHTML(STATUS_LABELS[c.status] || c.status || "heuristic")}</span>
            <span class="muted-text small">Matched ${formatNumber(c.matched_count)} · Original ${formatNumber(c.original_count)} · Confirmed ${formatNumber(c.confirmed_count)} · Excluded ${formatNumber(c.excluded_count)}</span>
          </div>
          <div class="muted-text small">${escapeHTML(c.definition || "")}</div>
          <div class="muted-text small">Basis: ${escapeHTML(c.basis || "heuristic")} · ${escapeHTML(c.status_note || "")}</div>
          ${evidence ? `<ul class="small">${evidence}</ul>` : ""}
        </div>`;
      })
      .join("");
    const aiHTML = aiRows.length
      ? `<div style="margin-top:8px"><strong>Rule vs AI Annotations</strong>
          <div class="cmp-table-wrap"><table class="cmp-table"><thead><tr>
            <th>Category</th><th class="num">Rule</th><th class="num">AI</th><th class="num">Both</th><th class="num">Rule only</th><th class="num">AI only</th><th class="num">Annotated</th>
          </tr></thead><tbody>${aiRows
            .map(
              (r) => `<tr><td>${escapeHTML(r.label || r.category)}</td><td class="num">${formatNumber(r.rule_matched)}</td><td class="num">${formatNumber(r.ai_matched)}</td><td class="num">${formatNumber(r.both)}</td><td class="num">${formatNumber(r.rule_only)}</td><td class="num">${formatNumber(r.ai_only)}</td><td class="num">${formatNumber(r.annotated)}</td></tr>`
            )
            .join("")}</tbody></table></div></div>`
      : "";
    box.innerHTML = `<p class="muted-text small">Heuristic labels are rule/keyword estimates, not facts. Status distinguishes insufficient evidence and zero-at-current-rules from confirmed counts.</p>${catsHTML}${aiHTML}`;
  }

  el("aud-classifications-body")?.addEventListener("click", async (e) => {
    const btn = e.target.closest(".aud-cls-btn");
    if (!btn) return;
    const b = app();
    if (!b || typeof b.SaveClassificationAdjustment !== "function") return;
    const action = btn.dataset.action || "";
    const orig = btn.dataset.orig === "1";
    try {
      await b.SaveClassificationAdjustment({
        snapshot_id: btn.dataset.snap || "",
        comment_id: btn.dataset.cmt || "",
        category: btn.dataset.cat || "",
        action,
        original: orig,
        corrected: action === "correct" || (action === "confirm" && !orig),
      });
      await runAnalysis();
    } catch (err) {
      showBanner(feedback(), "error", String(err));
    }
  });

  el("aud-overlap-warnings")?.addEventListener("click", (e) => {
    const btn = e.target.closest(".aud-exclude-btn");
    if (!btn) return;
    const list = el("aud-snapshots-list");
    const target = btn.dataset.exclude || "";
    list?.querySelectorAll('input[type="checkbox"]').forEach((box) => {
      if (box.value === target) box.checked = false;
    });
    runAnalysis();
  });
  el("aud-refresh-btn")?.addEventListener("click", refreshSnapshots);
  el("aud-run-btn")?.addEventListener("click", runAnalysis);
  el("aud-export-xlsx-btn")?.addEventListener("click", () => exportAudience("xlsx"));
  el("aud-export-csv-btn")?.addEventListener("click", () => exportAudience("csv"));

  return { refreshSnapshots, runAnalysis };
}
