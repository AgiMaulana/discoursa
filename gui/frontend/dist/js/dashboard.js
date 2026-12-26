import { app, el, escapeHTML, flashButtonLabel, formatNumber, hideBanner, showBanner } from "./state.js";

export function setupDashboardWorkspace(navAPI) {
  const fb = () => el("dash-feedback");
  let lastBriefMarkdown = "";

  async function refreshAll() {
    const b = app();
    if (!b || typeof b.GetCommandDashboard !== "function") return;
    hideBanner(fb());
    try {
      const d = await b.GetCommandDashboard();
      renderDashboard(d);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  function renderDashboard(d) {
    if (!d) return;
    const isCreator = d.profile_mode === "creator" && d.creator_summary;
    const cs = d.creator_summary || {};
    const sum = d.inbox_summary || {};
    const brief = d.daily_brief || {};
    const pipe = d.pipeline || {};
    lastBriefMarkdown = brief.markdown || "";

    const greetEl = el("dash-greeting");
    if (greetEl) greetEl.textContent = isCreator ? (cs.greeting || "Good morning, Creator!") : (sum.greeting || "Good morning, Marketing Team!");
    const headlineEl = el("dash-headline");
    if (headlineEl) {
      headlineEl.textContent = isCreator
        ? (cs.headline || `${formatNumber(d.total_comments)} comments analyzed across ${formatNumber(d.total_snapshots)} post(s).`)
        : (brief.headline || `${formatNumber(d.total_comments)} comments analyzed across ${formatNumber(d.total_snapshots)} snapshot(s).`);
    }

    // Morning Priority KPI strip
    const prioEl = el("dash-priorities");
    if (prioEl) {
      if (isCreator) {
        prioEl.innerHTML = `
          <div class="suite-prio-grid">
            <div class="suite-kpi kpi-emerald">
              <div class="suite-kpi-num">${Number(cs.substantive_rate_pct || 0).toFixed(1)}%</div>
              <div class="suite-kpi-label">Substantive discussion rate</div>
            </div>
            <div class="suite-kpi kpi-ochre">
              <div class="suite-kpi-num">${formatNumber(cs.unanswered_questions || 0)}</div>
              <div class="suite-kpi-label">Unanswered viewer questions</div>
            </div>
            <div class="suite-kpi kpi-amber">
              <div class="suite-kpi-num">${formatNumber(cs.viewer_request_count || 0)}</div>
              <div class="suite-kpi-label">Viewer requests (Part 2 / ideas)</div>
            </div>
            <div class="suite-kpi kpi-ink">
              <div class="suite-kpi-num">${formatNumber(cs.returning_superfans || 0)}</div>
              <div class="suite-kpi-label">Returning superfans (2+ posts)</div>
            </div>
            <div class="suite-kpi kpi-crimson">
              <div class="suite-kpi-num">${formatNumber(cs.fatigue_alert_count || 0)}</div>
              <div class="suite-kpi-label">Creative fatigue alerts</div>
            </div>
          </div>
          <div class="suite-sla-strip">
            <span><strong>Conversation Depth:</strong> ${Number(cs.engagement?.conversation_depth_score || 0).toFixed(1)}/100</span>
            <span><strong>Posts analyzed:</strong> ${formatNumber(cs.total_posts_analyzed || 0)}</span>
            <span><strong>Audience praise:</strong> ${formatNumber(cs.praise_count || 0)}</span>
            <span><strong>Peak activity:</strong> ${escapeHTML(cs.engagement?.peak_activity_hours?.[0]?.label || "—")}</span>
            ${cs.engagement?.insights?.total_views > 0 ? `<span><strong>Views:</strong> ${formatNumber(Math.round(cs.engagement.insights.total_views))} (${Number(cs.engagement.insights.comments_per_1k_views || 0).toFixed(1)} cmt/1K)</span>` : ""}
            ${cs.engagement?.insights?.total_saves > 0 ? `<span><strong>Saves:</strong> ${formatNumber(Math.round(cs.engagement.insights.total_saves))} (${Number(cs.engagement.insights.save_rate_pct || 0).toFixed(2)}%)</span>` : ""}
          </div>
          ${cs.engagement?.reply_impact?.insight ? `<div class="muted-text small" style="margin-top:6px"><strong>Creator Reply Impact:</strong> ${escapeHTML(cs.engagement.reply_impact.insight)}</div>` : ""}`;
      } else {
        prioEl.innerHTML = `
          <div class="suite-prio-grid">
            <div class="suite-kpi kpi-crimson">
              <div class="suite-kpi-num">${formatNumber(sum.complaints_awaiting || 0)}</div>
              <div class="suite-kpi-label">Complaints awaiting response</div>
            </div>
            <div class="suite-kpi kpi-amber">
              <div class="suite-kpi-num">${formatNumber(sum.potential_customers || 0)}</div>
              <div class="suite-kpi-label">Potential customers</div>
            </div>
            <div class="suite-kpi kpi-ochre">
              <div class="suite-kpi-num">${formatNumber(sum.unanswered_questions || 0)}</div>
              <div class="suite-kpi-label">Unanswered product questions</div>
            </div>
            <div class="suite-kpi kpi-emerald">
              <div class="suite-kpi-num">${formatNumber(sum.testimonial_opportunities || 0)}</div>
              <div class="suite-kpi-label">Testimonial opportunities</div>
            </div>
            <div class="suite-kpi kpi-ink">
              <div class="suite-kpi-num">${formatNumber(sum.reputation_risks || 0)}</div>
              <div class="suite-kpi-label">Emerging reputation risks</div>
            </div>
          </div>
          <div class="suite-sla-strip">
            <span><strong>Avg response time:</strong> ${escapeHTML(sum.avg_response_time_label || "—")}</span>
            <span><strong>Response rate:</strong> ${Number(sum.response_rate_pct || 0).toFixed(1)}%</span>
            <span><strong>Overdue SLA:</strong> ${formatNumber(sum.overdue_conversations || 0)}</span>
            <span><strong>Pending approval:</strong> ${formatNumber(sum.pending_approval || 0)}</span>
            <span><strong>Sarcasm flagged:</strong> ${formatNumber(sum.sarcasm_detected_count || 0)}</span>
          </div>`;
      }
    }

    // Cross-platform coverage & Pipeline counters
    const platEl = el("dash-platforms");
    if (platEl) {
      const plats = d.platforms || [];
      platEl.innerHTML = `
        <div class="suite-mini-pills">
          ${
            plats.length
              ? plats
                  .map(
                    (p) =>
                      `<span class="badge-chip">${escapeHTML(String(p.platform || "instagram").toUpperCase())}: ${formatNumber(p.comment_count)} comments (${p.snapshot_count} ${p.snapshot_count === 1 ? "snap" : "snaps"})</span>`
                  )
                  .join("")
              : `<span class="muted-text small">No datasets yet — Collect Instagram, YouTube, TikTok, or X posts, or Import CSV/XLSX.</span>`
          }
        </div>
        <div class="suite-sla-strip" style="margin-top:8px">
          <span><strong>Editorial Calendar:</strong> ${formatNumber(pipe.calendar_total || 0)} items</span>
          <span><strong>UGC Pipeline:</strong> ${formatNumber(pipe.ugc_total || 0)} (${formatNumber(pipe.ugc_granted || 0)} granted)</span>
          <span><strong>Active Experiments:</strong> ${formatNumber(pipe.active_experiments || 0)}</span>
          ${isCreator ? `<span><strong>Fatigue Alerts:</strong> ${formatNumber(cs.fatigue_alert_count || 0)}</span>` : `<span><strong>KOL Shortlist:</strong> ${formatNumber(pipe.shortlisted_kols || 0)}</span>`}
          <span><strong>Listening Alerts:</strong> ${formatNumber(pipe.unread_alerts || 0)} unread</span>
        </div>`;
    }

    // Recommended Daily Brief Actions
    const actEl = el("dash-actions-list");
    if (actEl) {
      const actions = brief.recommended_actions || [];
      actEl.innerHTML = !actions.length
        ? `<p class="muted-text small">No priority actions yet.</p>`
        : actions
            .map(
              (a) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip ${a.priority === "P0" ? "badge-crimson" : ""}">${escapeHTML(a.priority)} &middot; ${escapeHTML(a.area)}</span>
                  <strong>${escapeHTML(a.title)}</strong>
                  <div class="muted-text small" style="margin-top:3px">${escapeHTML(a.detail)}</div>
                </div>
              </div>`
            )
            .join("");
    }

    // Top Rising Trends
    const trEl = el("dash-trends-list");
    if (trEl) {
      const trends = d.top_trends || [];
      trEl.innerHTML = !trends.length
        ? `<p class="muted-text small">Collect or import comments to activate Trend Radar.</p>`
        : trends
            .map(
              (tr) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip">${escapeHTML(String(tr.momentum_label || "").toUpperCase())} ${tr.momentum_pct >= 0 ? "+" : ""}${Math.round(tr.momentum_pct || 0)}%</span>
                  <strong>${escapeHTML(tr.term)}</strong>
                  <span class="muted-text small">&middot; ${formatNumber(tr.total_count)} mentions (${escapeHTML(tr.confidence)} confidence)</span>
                  <div class="muted-text small">${escapeHTML(tr.explanation || "")}</div>
                </div>
              </div>`
            )
            .join("");
    }

    // Top Purchase Barriers & Customer Journey (or Creator Top Posts & Viewer Requests)
    const snapTitleEl = el("dash-intelligence-snap-title");
    if (snapTitleEl) {
      snapTitleEl.textContent = isCreator
        ? "Top-Performing Posts & Viewer Content Requests"
        : "Purchase Barriers & Customer Journey Snapshot";
    }
    const miEl = el("dash-intelligence-snap");
    if (miEl) {
      if (isCreator) {
        const posts = cs.top_posts || [];
        const reqs = cs.top_requests || [];
        miEl.innerHTML = `
          <div class="aud-controls-grid">
            <div>
              <div class="small" style="font-weight:700;margin-bottom:6px">Top-Performing Posts (by Substantive Discussion)</div>
              ${
                posts.length
                  ? posts
                      .map(
                        (p) => `<div class="ws-list-row">
                          <div>
                            <span class="badge-chip">${escapeHTML(String(p.platform || "instagram").toUpperCase())}</span>
                            <strong>${escapeHTML(p.label || p.shortcode)}</strong>
                            <div class="muted-text small">${formatNumber(p.substantive_count)}/${formatNumber(p.total_comments)} substantive (${Number(p.substantive_rate_pct || 0).toFixed(1)}%) &middot; ${formatNumber(p.question_count)} questions &middot; ${Number(p.avg_likes || 0).toFixed(1)} avg likes</div>
                          </div>
                        </div>`
                      )
                      .join("")
                  : `<p class="muted-text small">Collect or import posts to see your top-performing content here.</p>`
              }
            </div>
            <div>
              <div class="small" style="font-weight:700;margin-bottom:6px">Viewer Requests &amp; Follow-Up Signals</div>
              ${
                reqs.length
                  ? reqs
                      .map(
                        (q) => `<div class="ws-list-row"><div class="small">&ldquo;${escapeHTML(q)}&rdquo;</div></div>`
                      )
                      .join("")
                  : `<p class="muted-text small">No "Part 2", tutorial, or topic requests detected yet.</p>`
              }
            </div>
          </div>`;
      } else {
        const barriers = d.top_barriers || [];
        const journey = d.customer_journey || [];
        miEl.innerHTML = `
          <div class="aud-controls-grid">
            <div>
              <div class="small" style="font-weight:700;margin-bottom:6px">Top Purchase Barriers</div>
              ${
                barriers.length
                  ? barriers
                      .map(
                        (b) => `<div class="ws-list-row">
                          <div>
                            <strong>${escapeHTML(b.label)}</strong> <span class="badge-chip">${Number(b.share_pct || 0).toFixed(1)}% · n=${b.sample_size}</span>
                            <div class="muted-text small">${escapeHTML(b.summary)}</div>
                          </div>
                        </div>`
                      )
                      .join("")
                  : `<p class="muted-text small">No purchase barriers detected yet.</p>`
              }
            </div>
            <div>
              <div class="small" style="font-weight:700;margin-bottom:6px">Customer Journey Distribution</div>
              ${journey
                .map(
                  (j) => `<div class="ws-list-row">
                    <div>
                      <strong>${escapeHTML(j.stage)}</strong>
                      <div class="muted-text small">${escapeHTML(j.description)}</div>
                    </div>
                    <span class="badge-chip">${formatNumber(j.count)} (${Number(j.share_pct || 0).toFixed(1)}%)</span>
                  </div>`
                )
                .join("")}
            </div>
          </div>`;
      }
    }

    // Upcoming Indonesian Campaign Calendar
    const calEl = el("dash-id-calendar");
    if (calEl) {
      const evs = d.upcoming_id_events || [];
      calEl.innerHTML = !evs.length
        ? `<p class="muted-text small">No upcoming calendar events in window.</p>`
        : evs
            .map(
              (ev) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip ${ev.status === "active" || ev.status === "upcoming_soon" ? "badge-ochre" : ""}">${escapeHTML(ev.start_date)} ${ev.days_until <= 0 ? "· ACTIVE" : `· in ${ev.days_until}d`}</span>
                  <strong>${escapeHTML(ev.name)}</strong>
                  <div class="muted-text small" style="margin-top:3px">${escapeHTML((ev.playbook_tips || []).join(" "))}</div>
                </div>
              </div>`
            )
            .join("");
    }
  }

  el("dash-refresh-btn")?.addEventListener("click", refreshAll);

  el("dash-sync-inbox-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SyncCommunityInbox !== "function") return;
    hideBanner(fb());
    try {
      const res = await b.SyncCommunityInbox([], "");
      const scopeBit = res?.scope?.summary ? ` Scope: ${res.scope.summary}.` : "";
      showBanner(fb(), "ok", `Synced ${formatNumber(res.synced_count)} conversations (${formatNumber(res.new_count)} new) into Community Inbox.${scopeBit}`);
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("dash-gen-brief-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.GenerateDailyMarketingBrief !== "function") return;
    hideBanner(fb());
    try {
      const brief = await b.GenerateDailyMarketingBrief([]);
      lastBriefMarkdown = brief.markdown || "";
      const scopeBit = brief?.scope?.summary ? ` · ${brief.scope.summary}` : "";
      showBanner(fb(), "ok", `Daily Marketing Brief saved for ${brief.brief_date}${scopeBit}. Click "Copy Brief (MD)" to share.`);
      await refreshAll();
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("dash-copy-brief-btn")?.addEventListener("click", async (e) => {
    if (!lastBriefMarkdown) return;
    try {
      await navigator.clipboard.writeText(lastBriefMarkdown);
      flashButtonLabel(e.currentTarget, "Copied Brief");
    } catch (_) {}
  });

  el("dash-open-inbox-btn")?.addEventListener("click", () => navAPI?.activate("inbox"));
  el("dash-open-intel-btn")?.addEventListener("click", () => navAPI?.activate("intelligence"));

  return { refreshAll };
}
