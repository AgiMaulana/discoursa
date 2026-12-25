import { app, el, escapeHTML, formatNumber, hideBanner, showBanner } from "./state.js";

export function setupListeningWorkspace() {
  const fb = () => el("lis-feedback");

  async function refreshAll() {
    const b = app();
    if (!b) return;
    try {
      const [sched, watches, alerts, runs] = await Promise.all([
        b.GetBackgroundSchedulerStatus(),
        b.ListWatchRules(),
        b.ListAlerts(false),
        b.ListWatchRuns(""),
      ]);

      const schedBox = el("lis-sched-status");
      if (schedBox && sched) {
        schedBox.innerHTML = `
          <div>
            <span class="badge-chip">${sched.registered ? "ENABLED" : "DISABLED"}</span>
            <strong>${escapeHTML(sched.platform)} Background Runner</strong>
            <span class="muted-text small">&middot; Helper: ${escapeHTML(sched.helper_path || "discoursa")}</span>
          </div>
          <div class="muted-text small" style="margin-top:4px">${escapeHTML(sched.note || "")}</div>`;
      }

      const wBox = el("lis-watches-list");
      if (wBox) {
        wBox.innerHTML = !(watches || []).length
          ? `<p class="muted-text small">No watch rules configured yet. Add a post or campaign watch below.</p>`
          : watches
              .map((w) => {
                const stateLabel = !w.enabled ? "Disabled" : w.paused ? "Paused" : "Active";
                return `<div class="ws-list-row">
                  <div>
                    <span class="badge-chip">${escapeHTML(stateLabel)}</span>
                    <strong>${escapeHTML(w.name)}</strong>
                    <span class="muted-text small">&middot; ${(w.target_shortcodes || []).join(", ")} &middot; Every ${w.interval_minutes}m</span>
                    <div class="muted-text small">Last: ${escapeHTML(w.last_status || "never")} ${w.next_due_at ? "· Next due: " + escapeHTML(w.next_due_at.replace("T", " ").slice(0, 16)) : ""} ${w.last_error ? "· Error: " + escapeHTML(w.last_error) : ""}</div>
                  </div>
                  <div style="display:flex;gap:6px;flex-wrap:wrap">
                    <button type="button" class="btn btn-primary btn-xs lis-run-btn" data-id="${escapeHTML(w.id)}">Refresh Now</button>
                    <button type="button" class="btn btn-outline btn-xs lis-pause-btn" data-id="${escapeHTML(w.id)}" data-paused="${w.paused ? "0" : "1"}">${w.paused ? "Resume" : "Pause"}</button>
                    <button type="button" class="btn btn-danger btn-xs lis-del-btn" data-id="${escapeHTML(w.id)}">&times;</button>
                  </div>
                </div>`;
              })
              .join("");

        wBox.querySelectorAll(".lis-run-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            btn.disabled = true;
            hideBanner(fb());
            try {
              const sum = await b.RunWatchNow(btn.dataset.id);
              showBanner(
                fb(),
                "ok",
                `Watch refresh finished (${sum.run?.status || "ok"}): +${formatNumber(sum.run?.new_comment_count || 0)} new comments, ${(sum.alerts_raised || []).length} alert(s).`
              );
              await refreshAll();
            } catch (err) {
              showBanner(fb(), "error", String(err));
              await refreshAll();
            } finally {
              btn.disabled = false;
            }
          });
        });

        wBox.querySelectorAll(".lis-pause-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            await b.ToggleWatchPause(btn.dataset.id, btn.dataset.paused === "1");
            await refreshAll();
          });
        });

        wBox.querySelectorAll(".lis-del-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            await b.DeleteWatchRule(btn.dataset.id);
            await refreshAll();
          });
        });
      }

      const aBox = el("lis-alerts-list");
      if (aBox) {
        aBox.innerHTML = !(alerts || []).length
          ? `<p class="muted-text small">No alerts raised yet.</p>`
          : alerts
              .map(
                (a) => `<div class="ws-list-row">
                  <div>
                    <span class="badge-chip">${escapeHTML(a.severity.toUpperCase())}</span>
                    <strong>${escapeHTML(a.title)}</strong>
                    ${a.acknowledged ? `<span class="muted-text small">(Acknowledged)</span>` : ""}
                    <div class="small">${escapeHTML(a.summary)}</div>
                    <div class="muted-text small">Evidence: ${(a.evidence_comment_ids || []).length} comment(s) &middot; ${escapeHTML(a.coverage_note || "")}</div>
                  </div>
                  ${!a.acknowledged ? `<button type="button" class="btn btn-outline btn-xs lis-ack-btn" data-id="${escapeHTML(a.id)}">Acknowledge</button>` : ""}
                </div>`
              )
              .join("");

        aBox.querySelectorAll(".lis-ack-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            await b.UpdateAlertState(btn.dataset.id, true, true);
            await refreshAll();
          });
        });
      }

      const rBox = el("lis-runs-list");
      if (rBox) {
        rBox.innerHTML = !(runs || []).length
          ? `<p class="muted-text small">No monitoring runs recorded yet.</p>`
          : `<div class="cmp-table-wrap"><table class="cmp-table">
              <thead><tr><th>Started</th><th>Trigger</th><th>Status</th><th class="num">New Comments</th><th class="num">Keyword Hits</th><th class="num">Risk Hits</th><th>Note / Error</th></tr></thead>
              <tbody>${runs
                .slice(0, 20)
                .map(
                  (r) => `<tr>
                  <td class="small">${escapeHTML(String(r.started_at || "").replace("T", " ").slice(0, 16))}</td>
                  <td>${escapeHTML(r.trigger)}</td>
                  <td><span class="badge-chip">${escapeHTML(r.status)}</span></td>
                  <td class="num">${formatNumber(r.new_comment_count)}</td>
                  <td class="num">${formatNumber(r.keyword_matches)}</td>
                  <td class="num">${formatNumber(r.risk_matches)}</td>
                  <td class="small">${escapeHTML(r.error_message || r.coverage_note || "—")}</td>
                </tr>`
                )
                .join("")}</tbody>
            </table></div>`;
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  el("lis-add-watch-btn")?.addEventListener("click", async () => {
    const b = app();
    const name = el("lis-w-name")?.value?.trim();
    const targets = String(el("lis-w-targets")?.value || "")
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (!b || !name || !targets.length) {
      showBanner(fb(), "warn", "Enter a watch name and at least one post URL or shortcode.");
      return;
    }
    hideBanner(fb());
    const keywords = String(el("lis-w-keywords")?.value || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const risks = String(el("lis-w-risks")?.value || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    try {
      await b.SaveWatchRule({
        name,
        target_shortcodes: targets,
        interval_minutes: Number(el("lis-w-interval")?.value || 60),
        request_limit: Number(el("lis-w-limit")?.value || 100),
        include_replies: Boolean(el("lis-w-replies")?.checked),
        keyword_pack: keywords,
        risk_pack: risks,
        min_new_count: Number(el("lis-w-min-new")?.value || 1),
        cooldown_minutes: 60,
        enabled: true,
        paused: false,
      });
      el("lis-w-name").value = "";
      el("lis-w-targets").value = "";
      await refreshAll();
      showBanner(fb(), "ok", `Watch rule "${name}" saved and enabled.`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("lis-sched-enable-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    try {
      await b.EnableBackgroundScheduler(15);
      await refreshAll();
      showBanner(fb(), "ok", "OS background scheduler enabled (checks due watch rules every 15 minutes while computer is awake and online).");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("lis-sched-disable-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    try {
      await b.DisableBackgroundScheduler();
      await refreshAll();
      showBanner(fb(), "ok", "OS background scheduler disabled and unregistered.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  return { refreshAll };
}
