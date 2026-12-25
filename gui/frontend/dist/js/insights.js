import {
  app,
  commentKey,
  el,
  escapeHTML,
  flashButtonLabel,
  formatNumber,
  hideBanner,
  showBanner,
  state,
} from "./state.js";

const PROVIDER_DEFAULTS = {
  acp: { model: "Installed Agent (ACP)", baseUrl: "", needsKey: false },
  ollama: { model: "qwen2.5:7b", baseUrl: "http://localhost:11434", needsKey: false },
  gemini: { model: "gemini-2.5-flash", baseUrl: "https://generativelanguage.googleapis.com", needsKey: true },
  openai: { model: "gpt-4o-mini", baseUrl: "https://api.openai.com/v1", needsKey: true },
  anthropic: { model: "claude-3-5-haiku-latest", baseUrl: "https://api.anthropic.com", needsKey: true },
};

function niceEmotion(emo) {
  return String(emo || "").replace(/_/g, " ");
}

async function loadPrivacyContext() {
  const b = app();
  const ctx = { workspaceName: "", effective: null };
  if (!b) return ctx;
  try {
    if (typeof b.GetActiveWorkspace === "function") {
      const ws = await b.GetActiveWorkspace();
      if (ws) ctx.workspaceName = ws.name || ws.id || "";
    }
  } catch (_) {}
  try {
    if (typeof b.GetWorkspaceAIPolicy === "function") {
      const view = await b.GetWorkspaceAIPolicy();
      if (view && view.effective) ctx.effective = view.effective;
    }
  } catch (_) {}
  return ctx;
}

function privacyFacts(ctx) {
  const eff = ctx?.effective || null;
  if (!eff) {
    return {
      available: false,
      workspace: ctx?.workspaceName || "unknown",
      provider: "unknown",
      model: "default",
      baseUrl: "",
      anonymize: false,
      localOnly: false,
      external: true,
    };
  }
  return {
    available: true,
    workspace: ctx?.workspaceName || eff.workspace_id || "unknown",
    provider: eff.provider || "unknown",
    model: eff.model || "default",
    baseUrl: eff.base_url || "",
    anonymize: eff.anonymize_before_send === true,
    localOnly: eff.local_only === true,
    external: eff.is_external_provider === true,
  };
}

function whatIsSentText(anonymize, provider) {
  const anonClause = anonymize
    ? "Author handles are replaced with deterministic pseudonyms (user_001, user_002, …); full names, user IDs, @mentions, emails, and phone numbers are removed before sending."
    : "Anonymization is OFF: real @handles and comment text are sent as-is.";
  return (
    `Sent to ${provider}: analyzed comment text, like counts, comment IDs, parent comment text for replies, ` +
    `and post URL/shortcode + collected-count metadata. Aggregated stats and sample quotes are also sent for the summary pass. ` +
    `Not sent: API keys, full names, user IDs, or comments outside the analyzed sample. ${anonClause} ` +
    `Only @mentions, emails, and phone numbers inside comment text are redacted; other free-text identifying details can still appear.`
  );
}

function ensureRunPrivacyContainer() {
  let box = el("ai-run-privacy-summary");
  if (box) return box;
  const runTab = el("ai-tab-run");
  if (!runTab) return null;
  box = document.createElement("div");
  box.id = "ai-run-privacy-summary";
  const actions = runTab.querySelector(".modal-actions");
  if (actions) runTab.insertBefore(box, actions);
  else runTab.appendChild(box);
  return box;
}

function renderAIReadinessPanel(ctx) {
  const box = ensureRunPrivacyContainer();
  if (!box) return;
  const facts = privacyFacts(ctx);
  if (!facts.available) {
    box.innerHTML =
      '<div class="banner banner-warn" style="margin-top:10px">Workspace AI policy unavailable (desktop app required). Cannot confirm workspace, provider, anonymization, or local-only state before running.</div>';
    return;
  }
  const warn = !facts.localOnly || facts.external;
  const where = facts.baseUrl ? ` <span class="muted-text small">(${escapeHTML(facts.baseUrl)})</span>` : "";
  box.innerHTML = `
    <div class="ai-card" style="margin-top:10px;margin-bottom:0">
      <h3 class="ai-card-title">Active Workspace &amp; Privacy Before Run</h3>
      <ul class="ai-bullets">
        <li><strong>Workspace:</strong> ${escapeHTML(facts.workspace)}</li>
        <li><strong>Provider / model:</strong> ${escapeHTML(facts.provider)} / ${escapeHTML(facts.model)}${where}</li>
        <li><strong>Anonymize before send:</strong> ${facts.anonymize ? "ON" : "OFF"}</li>
        <li><strong>Local-only guardrail:</strong> ${facts.localOnly ? "ON" : "OFF"}</li>
        <li><strong>Provider is external:</strong> ${facts.external ? "YES — may send data off-device" : "NO — local endpoint"}</li>
        <li><strong>Processing:</strong> ${facts.external ? "External provider call; data leaves this device unless blocked by policy guardrails" : "Local device (localhost provider)"}</li>
      </ul>
      <p class="muted-text small" style="margin:8px 0 0">${escapeHTML(whatIsSentText(facts.anonymize, facts.provider))}</p>
      ${
        warn
          ? `<div class="banner banner-warn" style="margin-top:8px">${facts.localOnly ? "" : "Local-only is OFF. "}${facts.external ? "This provider is external, so analyzed comments may be transmitted off-device. " : ""}Do not assume all data stays local.</div>`
          : '<div class="url-hint ok" style="margin-top:8px">Local-only ON with a localhost provider: comments stay on this device.</div>'
      }
    </div>`;
}

async function renderReportPrivacyMeta(bundle) {
  const node = el("ai-report-privacy-meta");
  if (!node) return;
  const ctx = await loadPrivacyContext();
  const facts = privacyFacts(ctx);
  if (!facts.available) {
    node.textContent = "Workspace privacy state unavailable";
    return;
  }
  node.textContent =
    `Workspace: ${facts.workspace} · Provider used: ${bundle.provider || facts.provider} / ${bundle.model || facts.model} · ` +
    `Current policy — anonymize before send: ${facts.anonymize ? "ON" : "OFF"} · local-only: ${facts.localOnly ? "ON" : "OFF"} · ` +
    `external provider: ${facts.external ? "YES" : "NO"}`;
}

export function setActiveSheetTab(tab) {
  state.activeSheetTab = tab === "ai-report" ? "ai-report" : "comments";
  el("comments-view-wrap")?.classList.toggle("hidden", state.activeSheetTab !== "comments");
  el("ai-report-view")?.classList.toggle("hidden", state.activeSheetTab !== "ai-report");

  document.querySelectorAll("#sheet-view-tabs .view-tab-btn").forEach((btn) => {
    const isAct = btn.dataset.viewTab === state.activeSheetTab;
    btn.classList.toggle("active", isAct);
    btn.setAttribute("aria-selected", String(isAct));
  });
}

export function applyAIReportBundle(bundle, onJumpToFilteredComments) {
  state.aiReport = bundle || null;
  state.aiEmotionFilter = "";
  state.aiAspectFilter = "";

  const tabBar = el("sheet-view-tabs");
  if (tabBar) {
    tabBar.classList.toggle("hidden", !bundle);
  }
  if (!bundle) {
    setActiveSheetTab("comments");
    return;
  }

  renderAIReportView(bundle, onJumpToFilteredComments);
  setActiveSheetTab("ai-report");
}

function renderStackedBar(rows, keyField) {
  const order = ["positive", "mixed", "neutral", "negative"];
  const byPol = {};
  (rows || []).forEach((r) => {
    byPol[r.polarity] = r;
  });

  const segments = order
    .map((pol) => {
      const val = Number(byPol[pol]?.[keyField] || 0);
      if (val <= 0) return "";
      return `<div class="sent-seg sent-${pol}" style="width:${val}%" title="${pol}: ${val.toFixed(1)}%">${val >= 9 ? `${val.toFixed(0)}%` : ""}</div>`;
    })
    .join("");

  return `<div class="sent-bar-track">${segments || '<div class="sent-seg sent-neutral" style="width:100%">0%</div>'}</div>`;
}

export function renderAIReportView(bundle, onJumpToFilteredComments) {
  const container = el("ai-report-content");
  if (!container || !bundle) return;

  const s = bundle.summary || {};
  const ds = s.dataset || {};
  const syn = bundle.synthesis || {};
  const pols = s.polarity_breakdown || [];
  const emos = s.emotion_breakdown || [];
  const aspects = s.aspect_breakdown || [];
  const risks = s.risk_flags || [];

  const polLegend = pols
    .map(
      (p) =>
        `<button type="button" class="sent-legend-item sent-legend-btn" data-polarity="${escapeHTML(p.polarity)}" title="Show ${escapeHTML(p.polarity)} evidence comments" style="background:none;border:0;padding:0;cursor:pointer;font:inherit;color:inherit"><span class="sent-swatch sent-${escapeHTML(p.polarity)}"></span><strong>${escapeHTML(p.polarity)}</strong>: ${formatNumber(p.count)} (${Number(p.volume_pct || 0).toFixed(1)}% vol · ${Number(p.weighted_pct || 0).toFixed(1)}% weighted)</button>`
    )
    .join("");

  const dataset = {
    total: Number(ds.total_comments ?? 0),
    noise: Number(ds.noise_count ?? 0),
    substantive: Number(ds.substantive_count ?? 0),
    target: Number(ds.analysis_target_count ?? 0),
    analyzed: Number(ds.analyzed_count ?? 0),
    likeWeight: Number(ds.total_like_weight ?? 0),
    sampled: Boolean(ds.sampled),
    coverage: Number(ds.coverage_pct ?? 0),
  };
  const sampleMode = dataset.sampled
    ? `Stratified sample of ${formatNumber(dataset.target)} from ${formatNumber(dataset.substantive)} substantive comments (verified + top-liked kept first, rest seeded-random)`
    : `All ${formatNumber(dataset.substantive)} substantive comments (no sampling)`;
  const denominatorHTML = `
    <div class="ai-card">
      <div class="ai-card-head">
        <h3 class="ai-card-title">AI Sample Scope &amp; Denominators</h3>
        <span class="muted-text small">${formatNumber(dataset.coverage)}% of analysis target classified</span>
      </div>
      <ul class="ai-bullets">
        <li><strong>${formatNumber(dataset.total)}</strong> total collected comments</li>
        <li><strong>${formatNumber(dataset.noise)}</strong> noise filtered (emoji/tag-only/spam)</li>
        <li><strong>${formatNumber(dataset.substantive)}</strong> substantive comments</li>
        <li><strong>${formatNumber(dataset.analyzed)}</strong> substantive analyzed</li>
        <li><strong>${formatNumber(dataset.likeWeight)}</strong> total like-weight (sum of 1 + like_count across analyzed comments)</li>
        <li><strong>Selection:</strong> ${escapeHTML(sampleMode)}</li>
      </ul>
      <p class="muted-text small" style="margin:8px 0 0">
        Like-weight = Σ(1 + like_count); it measures agreement signal, not independent people (one like can come from any account and likes are not audited voters).
        Sentiment, emotion, and aspect percentages describe the analyzed sample only, not the entire audience.
        Click a polarity, emotion, or aspect below to drill into its comments.
      </p>
    </div>`;

  const riskHTML =
    risks.length > 0
      ? `
    <div class="ai-risk-box">
      <div class="ai-risk-head">
        <strong>PR / Risk Escalations Detected (${formatNumber(risks.length)})</strong>
        <button type="button" class="btn btn-danger btn-xs" id="ai-jump-risks-btn">Filter Comments Sheet</button>
      </div>
      <ul class="ai-risk-list">
        ${risks
          .slice(0, 5)
          .map(
            (r) =>
              `<li><strong>@${escapeHTML(r.username || "unknown")}</strong> (${formatNumber(r.like_count ?? 0)} likes): "${escapeHTML(r.text || "")}" ${r.driver ? `<span class="muted-text">— ${escapeHTML(r.driver)}</span>` : ""}</li>`
          )
          .join("")}
      </ul>
    </div>`
      : "";

  const execHTML =
    syn.executive_summary && syn.executive_summary.length > 0
      ? `
    <div class="ai-card">
      <h3 class="ai-card-title">Executive Summary</h3>
      <ul class="ai-bullets">
        ${syn.executive_summary.map((b) => `<li>${escapeHTML(b)}</li>`).join("")}
      </ul>
    </div>`
      : "";

  const maxEmoPct = Math.max(1, ...emos.map((e) => Number(e.volume_pct || 0)));
  const emoHTML =
    emos.length > 0
      ? `
    <div class="ai-card">
      <div class="ai-card-head">
        <h3 class="ai-card-title">Granular Emotions &amp; Intent (Click to filter comments)</h3>
        <span class="muted-text small">${formatNumber(ds.analyzed_count ?? 0)} substantive analyzed &middot; ${formatNumber(ds.total_like_weight ?? 0)} like-weight</span>
      </div>
      <div class="emo-bars">
        ${emos
          .map((e) => {
            const w = Math.max(4, Math.round((Number(e.volume_pct || 0) / maxEmoPct) * 100));
            return `
          <button type="button" class="emo-row" data-emotion="${escapeHTML(e.emotion)}">
            <span class="emo-name">${escapeHTML(niceEmotion(e.emotion))}</span>
            <span class="emo-track"><span class="emo-fill" style="width:${w}%"></span></span>
            <span class="emo-nums">${formatNumber(e.count)} (${Number(e.volume_pct || 0).toFixed(1)}% vol · ${Number(e.weighted_pct || 0).toFixed(1)}% wt)</span>
          </button>`;
          })
          .join("")}
      </div>
    </div>`
      : "";

  const aspectsHTML =
    aspects.length > 0
      ? `
    <div class="ai-card">
      <h3 class="ai-card-title">Aspect-Based Drivers (What Makes Audiences Love, Hate, or Feel Confused)</h3>
      <div class="aspect-grid">
        ${aspects
          .map((a) => {
            const pc = a.polarity_counts || {};
            const drivers = (a.top_drivers || []).slice(0, 3);
            const quotes = (a.representative_quotes || []).slice(0, 2);
            return `
          <div class="aspect-card">
            <div class="aspect-head">
              <button type="button" class="aspect-name-btn" data-aspect="${escapeHTML(a.aspect)}">${escapeHTML(a.aspect)}</button>
              <span class="aspect-vol">${formatNumber(a.count)} (${Number(a.weighted_pct || 0).toFixed(1)}% wt)</span>
            </div>
            <div class="aspect-pol-strip">
              ${pc.positive ? `<span class="asp-pill asp-pos">+${pc.positive} pos</span>` : ""}
              ${pc.negative ? `<span class="asp-pill asp-neg">-${pc.negative} neg</span>` : ""}
              ${pc.mixed ? `<span class="asp-pill asp-mix">${pc.mixed} mix</span>` : ""}
              ${pc.neutral ? `<span class="asp-pill asp-neu">${pc.neutral} neu</span>` : ""}
            </div>
            ${drivers.length > 0 ? `<div class="aspect-drivers">${drivers.map((d) => `<div>&bull; ${escapeHTML(d)}</div>`).join("")}</div>` : ""}
            ${quotes
              .map(
                (q) =>
                  `<blockquote class="aspect-quote"><strong>@${escapeHTML(q.username || "unknown")}</strong> (${formatNumber(q.like_count ?? 0)} likes): &ldquo;${escapeHTML(q.text || "")}&rdquo;</blockquote>`
              )
              .join("")}
          </div>`;
          })
          .join("")}
      </div>
    </div>`
      : "";

  const evidence = syn.evidence_to_verify || [];
  const evidenceHTML = evidence.length > 0
    ? `<div class="ai-card">
        <div class="ai-card-head">
          <h3 class="ai-card-title">Evidence to Verify Draft Claims Against</h3>
          <span class="muted-text small">${formatNumber(evidence.length)} linked comment${evidence.length === 1 ? "" : "s"}</span>
        </div>
        <ul class="ai-bullets">
          ${evidence.map((q) => `<li><strong>@${escapeHTML(q.username || "unknown")}</strong> (${formatNumber(q.like_count ?? 0)} likes): "${escapeHTML(q.text || "")}"</li>`).join("")}
        </ul>
        <div class="muted-text small" style="margin-top:6px">Draft copy is not published or sent. A person must confirm each claim (refunds, stock, ETA, escalation) against real data before acting.</div>
      </div>`
    : "";
  const faqHTML =
    syn.pinned_faq || (syn.reply_templates && syn.reply_templates.length > 0) || syn.team_actions
      ? `
    <div class="ai-card">
      <div class="ai-card-head">
        <h3 class="ai-card-title">Draft Copy &amp; Team Playbook (Unpublished &mdash; Human Review Required)</h3>
        ${syn.pinned_faq ? '<button type="button" class="btn btn-outline btn-xs" id="copy-pinned-faq-btn">Copy Draft Pinned Comment</button>' : ""}
      </div>
      ${syn.pinned_faq ? `<div class="faq-box"><div class="faq-label">DRAFT Pinned Comment — not posted; verify claims before using</div><p>${escapeHTML(syn.pinned_faq)}</p></div>` : ""}
      ${
        syn.reply_templates && syn.reply_templates.length > 0
          ? `<div class="reply-templates-wrap">${syn.reply_templates
              .map(
                (rt) =>
                  `<div class="reply-tpl-item"><strong>Q: ${escapeHTML(rt.question)}</strong><p>${escapeHTML(rt.suggested_copy)}</p></div>`
              )
              .join("")}</div>`
          : ""
      }
      ${
        syn.team_actions &&
        ((syn.team_actions.community || []).length > 0 ||
          (syn.team_actions.content || []).length > 0 ||
          (syn.team_actions.product || []).length > 0)
          ? `<div class="team-actions-grid">
              <div class="team-col"><h4>Community</h4><ul>${(syn.team_actions.community || []).map((x) => `<li>${escapeHTML(x)}</li>`).join("")}</ul></div>
              <div class="team-col"><h4>Content</h4><ul>${(syn.team_actions.content || []).map((x) => `<li>${escapeHTML(x)}</li>`).join("")}</ul></div>
              <div class="team-col"><h4>Product / Ops</h4><ul>${(syn.team_actions.product || []).map((x) => `<li>${escapeHTML(x)}</li>`).join("")}</ul></div>
            </div>`
          : ""
      }
    </div>`
      : "";

  container.innerHTML = `
    <div class="ai-report-topbar">
      <div class="ai-report-meta">
        <strong>AI Insights Report</strong>
        <span class="ai-engine-badge">${escapeHTML(bundle.provider || "ai")} &middot; ${escapeHTML(bundle.model || "")}</span>
        ${ds.sampled ? '<span class="signal-badge signal-intent">Stratified Sample</span>' : ""}
        <span class="muted-text small">Sentiment describes analyzed commenters/comments, not the whole audience; likes signal agreement, not independent people.</span>
      </div>
      <div class="ai-report-actions">
        <button type="button" class="btn btn-outline btn-sm" id="ai-export-bundle-btn">Export Report Bundle (.xlsx + .md + .json)</button>
        <button type="button" class="btn btn-outline btn-sm" id="ai-rerun-btn">Configure / Re-run</button>
      </div>
    </div>
    <div class="muted-text small" id="ai-report-privacy-meta" style="margin:-6px 0 12px" role="status">Loading workspace privacy state…</div>
    ${denominatorHTML}
    ${riskHTML}
    ${execHTML}
    <div class="ai-card">
      <h3 class="ai-card-title">Macro Sentiment: Raw Volume vs. Like-Weighted Agreement</h3>
      <div class="sent-dual-wrap">
        <div class="sent-bar-row"><span class="sent-row-label">Volume %</span>${renderStackedBar(pols, "volume_pct")}</div>
        <div class="sent-bar-row"><span class="sent-row-label">Like-Weighted %</span>${renderStackedBar(pols, "weighted_pct")}</div>
      </div>
      <div class="sent-legend">${polLegend}</div>
      <div id="ai-polarity-evidence" class="muted-text small" style="margin-top:10px"></div>
    </div>
    ${emoHTML}
    ${aspectsHTML}
    ${evidenceHTML}
    ${faqHTML}
  `;

  container.querySelector("#ai-jump-risks-btn")?.addEventListener("click", () => {
    state.filter = "risk";
    setActiveSheetTab("comments");
    if (onJumpToFilteredComments) onJumpToFilteredComments();
  });

  container.querySelectorAll(".emo-row").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.aiEmotionFilter = btn.dataset.emotion || "";
      state.aiAspectFilter = "";
      setActiveSheetTab("comments");
      if (onJumpToFilteredComments) onJumpToFilteredComments();
    });
  });

  container.querySelectorAll(".aspect-name-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.aiAspectFilter = btn.dataset.aspect || "";
      state.aiEmotionFilter = "";
      setActiveSheetTab("comments");
      if (onJumpToFilteredComments) onJumpToFilteredComments();
    });
  });

  container.querySelectorAll(".sent-legend-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const polarity = btn.dataset.polarity || "";
      const box = container.querySelector("#ai-polarity-evidence");
      if (!box) return;
      const anns = bundle.annotations || {};
      const matched = (state.comments || []).filter((c) => {
        const ann = anns[commentKey(c)];
        return ann && ann.polarity === polarity;
      });
      if (!matched.length) {
        box.innerHTML = `No analyzed comments with polarity &ldquo;${escapeHTML(polarity)}&rdquo; in the loaded sheet.`;
        return;
      }
      const shown = matched.slice(0, 50);
      box.innerHTML =
        `<strong>Evidence drill-down: ${escapeHTML(polarity)} (${formatNumber(matched.length)} annotated comments${matched.length > shown.length ? `, showing first ${shown.length}` : ""})</strong>` +
        `<ul class="ai-bullets" style="margin-top:6px">${shown
          .map(
            (c) =>
              `<li><strong>@${escapeHTML(c.username || "unknown")}</strong> (${formatNumber(c.like_count ?? 0)} likes): "${escapeHTML(c.text || "")}"</li>`
          )
          .join("")}</ul>`;
    });
  });

  renderReportPrivacyMeta(bundle);

  container.querySelector("#copy-pinned-faq-btn")?.addEventListener("click", async (e) => {
    try {
      const draft = syn.pinned_faq || "";
      const banner = "DRAFT — not published. Verify claims against the source comments before posting.\n\n";
      await navigator.clipboard.writeText(banner + draft);
      flashButtonLabel(e.currentTarget, "Copied as Draft!");
    } catch (_) {}
  });

  container.querySelector("#ai-export-bundle-btn")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const b = app();
    if (!b || typeof b.ExportInsightsReport !== "function") return;
    try {
      const ctx = await loadPrivacyContext();
      const facts = privacyFacts(ctx);
      const confirmLines = facts.available
        ? `Export ${formatNumber(dataset.analyzed)} analyzed comments from ${formatNumber(dataset.total)} collected (${formatNumber(dataset.noise)} noise filtered, like-weight ${formatNumber(dataset.likeWeight)}).\n` +
          `Workspace: ${facts.workspace}\nProvider used: ${bundle.provider || facts.provider} / ${bundle.model || facts.model}\n` +
          `Current policy — anonymization before send: ${facts.anonymize ? "ON" : "OFF"}; local-only: ${facts.localOnly ? "ON" : "OFF"}; external provider: ${facts.external ? "YES" : "NO"}.\n` +
          `Export includes comment text and metadata (enriched_comments.xlsx) plus summary_stats.json and insights_report.md; API keys are never exported.`
        : `Workspace privacy policy unavailable. Export will include analyzed comment text and metadata for workspace "${facts.workspace}".`;
      if (typeof window.confirm === "function" && !window.confirm(confirmLines + "\n\nProceed with export?")) return;
    } catch (_) {}
    try {
      const files = await b.ExportInsightsReport(bundle, state.comments, el("output-dir")?.value?.trim() || "");
      flashButtonLabel(btn, `Saved ${files.length} files!`);
      if (files && files[0] && typeof b.OpenPath === "function") {
        b.OpenPath(files[0]);
      }
    } catch (err) {
      showBanner(el("error-banner"), "error", String(err));
    }
  });

  container.querySelector("#ai-rerun-btn")?.addEventListener("click", () => {
    el("ai-insights-modal")?.classList.remove("hidden");
  });
}

export function setupAIInsightsModal(onReportReady, onJumpToFilteredComments) {
  const modal = el("ai-insights-modal");
  const openBtn = el("ai-insights-open-btn");
  const closeBtn = el("close-ai-modal-btn");
  const providerSel = el("ai-provider-select");
  const modelInput = el("ai-model-input");
  const baseUrlInput = el("ai-baseurl-input");
  const acpAgentInput = el("ai-acp-agent-input");
  const acpCmdInput = el("ai-acp-cmd-input");
  const apiKeyInput = el("ai-apikey-input");
  const keyStatus = el("ai-key-status");
  const clearKeyBtn = el("ai-clear-key-btn");
  const anonCheck = el("ai-anon-toggle");
  const maxSubSel = el("ai-max-sub-select");
  const feedback = el("ai-modal-feedback");
  const runSummary = el("ai-run-provider-summary");
  const acpListEl = el("ai-acp-agents-list");
  const autoAttachBtn = el("ai-auto-attach-btn");
  const rescanBtn = el("ai-rescan-acp-btn");
  const progressWrap = el("ai-progress-wrap");
  const progressBar = el("ai-progress-bar");
  const progressLabel = el("ai-progress-label");

  const closeAIModal = () => {
    if (modal) modal.classList.add("hidden");
  };
  let privacyCtx = null;
  const refreshRunPrivacy = async () => {
    privacyCtx = await loadPrivacyContext();
    renderAIReadinessPanel(privacyCtx);
  };
  const renderRunScopeSummary = () => {
    const box = el("ai-run-scope-summary");
    if (!box) return;
    const total = state.comments.length;
    const budget = Number(maxSubSel?.value ?? 300);
    const budgetLabel = budget > 0 ? `up to ${formatNumber(budget)} substantive after stratified sampling` : "all substantive comments";
    box.innerHTML =
      `AI Insights scope: <strong>all ${formatNumber(total)} collected comments in the current dataset</strong> ` +
      `(sheet filters/search/hide-noise do not narrow this run), then noise removed and ${escapeHTML(budgetLabel)}. ` +
      `Sentiment describes the analyzed sample, not the entire audience.`;
  };
  maxSubSel?.addEventListener("change", renderRunScopeSummary);
  anonCheck?.addEventListener("change", () => {
    if (privacyCtx?.effective) renderAIReadinessPanel({ ...privacyCtx, effective: { ...privacyCtx.effective, anonymize_before_send: Boolean(anonCheck.checked) } });
  });

  const switchTab = (tab) => {
    document.querySelectorAll("#ai-insights-modal .ai-tab-btn").forEach((b) => {
      const isAct = b.dataset.aiTab === tab;
      b.classList.toggle("active", isAct);
      b.setAttribute("aria-selected", String(isAct));
    });
    el("ai-tab-run")?.classList.toggle("hidden", tab !== "run");
    el("ai-tab-settings")?.classList.toggle("hidden", tab !== "settings");
    hideBanner(feedback);
    if (tab === "run") refreshRunPrivacy();
  };

  document.querySelectorAll("#ai-insights-modal .ai-tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.dataset.aiTab));
  });

  document.querySelectorAll("#sheet-view-tabs .view-tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => setActiveSheetTab(btn.dataset.viewTab));
  });

  const syncKeyFieldVisibility = (provider, hasKey) => {
    const isACP = provider === "acp";
    const needsKey = PROVIDER_DEFAULTS[provider]?.needsKey !== false;
    el("ai-key-field-wrap")?.classList.toggle("hidden", !needsKey);
    el("ai-baseurl-wrap")?.classList.toggle("hidden", isACP);
    el("ai-acp-settings-wrap")?.classList.toggle("hidden", !isACP);
    if (keyStatus) {
      keyStatus.textContent = hasKey ? "API key saved securely in local Keychain" : "No API key saved yet";
      keyStatus.className = `url-hint ${hasKey ? "ok" : ""}`;
    }
    if (clearKeyBtn) clearKeyBtn.classList.toggle("hidden", !hasKey || !needsKey);
  };

  const renderRunSummary = (cfg) => {
    if (!runSummary || !cfg) return;
    if (cfg.provider === "acp") {
      runSummary.textContent = `Active: ${cfg.model || cfg.acp_agent_id || "Installed Agent"} via ACP (no API key needed)`;
      runSummary.className = "url-hint ok";
    } else {
      runSummary.textContent = `Active: ${cfg.provider} (${cfg.model}) · Switch anytime with 1 click below`;
      runSummary.className = "muted-text small";
    }
  };

  let detectedAgents = [];

  const attachAgent = async (agentID, triggerBtn = null) => {
    const b = app();
    if (!b || typeof b.AttachACPAgent !== "function") {
      showBanner(feedback, "warn", "Desktop app required to attach installed local agents via ACP.");
      return;
    }
    hideBanner(feedback);
    if (triggerBtn) triggerBtn.disabled = true;
    if (autoAttachBtn) autoAttachBtn.disabled = true;
    const prevLabel = triggerBtn ? triggerBtn.textContent : "";
    if (triggerBtn) triggerBtn.textContent = "Connecting…";
    try {
      const res = await b.AttachACPAgent(agentID);
      state.aiConfig = res.config;
      if (providerSel) providerSel.value = res.config.provider;
      if (modelInput) modelInput.value = res.config.model;
      if (acpAgentInput) acpAgentInput.value = res.config.acp_agent_id || "";
      syncKeyFieldVisibility(res.config.provider, true);
      renderRunSummary(res.config);
      renderACPAgentsList(detectedAgents);
      await refreshRunPrivacy();
      showBanner(feedback, "ok", res.message || `Attached to ${res.agent?.name || agentID} via ACP.`);
    } catch (err) {
      showBanner(feedback, "error", String(err));
    } finally {
      if (triggerBtn) {
        triggerBtn.disabled = false;
        if (prevLabel) triggerBtn.textContent = prevLabel;
      }
      if (autoAttachBtn) autoAttachBtn.disabled = false;
    }
  };

  const renderACPAgentsList = (agents) => {
    if (!acpListEl) return;
    detectedAgents = agents || [];
    const installed = detectedAgents.filter((a) => a.installed);
    if (installed.length === 0) {
      acpListEl.innerHTML =
        '<div class="acp-empty">No installed ACP agent detected yet (Antigravity, OpenCode, Gemini CLI, Kiro, Claude Code ACP). You can still use <strong>Provider Settings</strong> for local Ollama or an API key.</div>';
      return;
    }
    const activeID = state.aiConfig?.provider === "acp" ? state.aiConfig?.acp_agent_id : "";
    acpListEl.innerHTML = installed
      .map((a) => {
        const isActive = activeID && activeID === a.id;
        return `
        <div class="acp-agent-row${isActive ? " acp-agent-active" : ""}">
          <div class="acp-agent-info">
            <strong>${escapeHTML(a.name)}</strong>
            <span class="muted-text small">${escapeHTML(a.description || a.binary)}</span>
          </div>
          <button type="button" class="btn ${isActive ? "btn-outline" : "btn-primary"} btn-xs acp-pick-btn" data-agent-id="${escapeHTML(a.id)}">
            ${isActive ? "Connected ✓" : "Attach"}
          </button>
        </div>`;
      })
      .join("");

    acpListEl.querySelectorAll(".acp-pick-btn").forEach((btn) => {
      btn.addEventListener("click", () => attachAgent(btn.dataset.agentId || "auto", btn));
    });
  };

  const scanACPAgents = async () => {
    const b = app();
    if (b && typeof b.DiscoverACPAgents === "function") {
      try {
        const list = await b.DiscoverACPAgents();
        renderACPAgentsList(list || []);
        return;
      } catch (_) {}
    }
    renderACPAgentsList(detectedAgents);
  };

  autoAttachBtn?.addEventListener("click", () => attachAgent("auto", autoAttachBtn));
  rescanBtn?.addEventListener("click", async () => {
    await scanACPAgents();
    flashButtonLabel(rescanBtn, "Scanned!");
  });

  const hydrateConfig = async () => {
    const b = app();
    let cfg = {
      provider: "ollama",
      model: "qwen2.5:7b",
      base_url: "http://localhost:11434",
      acp_agent_id: "",
      acp_command: "",
      has_key: true,
      anonymize_before_send: true,
      max_substantive: 300,
    };
    if (b && typeof b.GetAIConfig === "function") {
      try {
        cfg = await b.GetAIConfig();
      } catch (_) {}
    }
    state.aiConfig = cfg;
    if (providerSel) providerSel.value = cfg.provider || "ollama";
    if (modelInput) modelInput.value = cfg.model || "";
    if (baseUrlInput) baseUrlInput.value = cfg.base_url || "";
    if (acpAgentInput) acpAgentInput.value = cfg.acp_agent_id || "";
    if (acpCmdInput) acpCmdInput.value = cfg.acp_command || "";
    if (apiKeyInput) apiKeyInput.value = "";
    if (anonCheck) anonCheck.checked = cfg.anonymize_before_send !== false;
    if (maxSubSel) maxSubSel.value = String(cfg.max_substantive ?? 300);
    syncKeyFieldVisibility(cfg.provider || "ollama", Boolean(cfg.has_key));
    renderRunSummary(cfg);
    renderRunScopeSummary();
    await refreshRunPrivacy();
    await scanACPAgents();
  };

  if (providerSel) {
    providerSel.addEventListener("change", () => {
      const p = providerSel.value;
      const defs = PROVIDER_DEFAULTS[p];
      if (defs) {
        if (modelInput) modelInput.value = defs.model;
        if (baseUrlInput) baseUrlInput.value = defs.baseUrl;
        syncKeyFieldVisibility(p, state.aiConfig?.provider === p && Boolean(state.aiConfig?.has_key));
      }
    });
  }

  if (openBtn) {
    openBtn.addEventListener("click", async () => {
      if (!modal) return;
      await hydrateConfig();
      renderRunScopeSummary();
      await refreshRunPrivacy();
      hideBanner(feedback);
      modal.classList.remove("hidden");
    });
  }

  if (closeBtn) closeBtn.addEventListener("click", closeAIModal);
  if (modal) {
    modal.addEventListener("click", (e) => {
      if (e.target === modal) closeAIModal();
    });
  }

  // Save provider config
  el("ai-save-cfg-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SaveAIConfig !== "function") {
      showBanner(feedback, "warn", "Desktop backend required to persist settings.");
      return;
    }
    hideBanner(feedback);
    try {
      const saved = await b.SaveAIConfig({
        provider: providerSel.value,
        model: modelInput.value.trim(),
        base_url: baseUrlInput.value.trim(),
        acp_agent_id: acpAgentInput?.value?.trim() || "",
        acp_command: acpCmdInput?.value?.trim() || "",
        api_key: apiKeyInput.value.trim(),
        clear_api_key: false,
        anonymize_before_send: Boolean(anonCheck?.checked),
        max_substantive: Number(maxSubSel?.value || 300),
      });
      state.aiConfig = saved;
      apiKeyInput.value = "";
      syncKeyFieldVisibility(saved.provider, saved.has_key);
      renderRunSummary(saved);
      renderACPAgentsList(detectedAgents);
      await refreshRunPrivacy();
      showBanner(feedback, "ok", `Saved ${saved.provider} (${saved.model}).`);
    } catch (err) {
      showBanner(feedback, "error", String(err));
    }
  });

  clearKeyBtn?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SaveAIConfig !== "function") return;
    try {
      const saved = await b.SaveAIConfig({
        provider: providerSel.value,
        model: modelInput.value.trim(),
        base_url: baseUrlInput.value.trim(),
        clear_api_key: true,
        anonymize_before_send: Boolean(anonCheck?.checked),
        max_substantive: Number(maxSubSel?.value || 300),
      });
      state.aiConfig = saved;
      syncKeyFieldVisibility(saved.provider, saved.has_key);
      await refreshRunPrivacy();
      showBanner(feedback, "ok", "Stored API key cleared.");
    } catch (err) {
      showBanner(feedback, "error", String(err));
    }
  });

  // Test connection
  el("ai-test-conn-btn")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const b = app();
    if (!b || typeof b.TestAIConnection !== "function") return;
    hideBanner(feedback);
    btn.disabled = true;
    btn.textContent = "Testing…";
    try {
      const msg = await b.TestAIConnection({
        provider: providerSel.value,
        model: modelInput.value.trim(),
        base_url: baseUrlInput.value.trim(),
        acp_agent_id: acpAgentInput?.value?.trim() || "",
        acp_command: acpCmdInput?.value?.trim() || "",
        api_key: apiKeyInput.value.trim(),
      });
      showBanner(feedback, "ok", msg);
    } catch (err) {
      showBanner(feedback, "error", String(err));
    } finally {
      btn.disabled = false;
      btn.textContent = "Test Connection";
    }
  });

  // Import existing summary_stats.json (zero API key workflow)
  el("ai-import-json-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b || typeof b.SelectAndImportInsights !== "function") {
      showBanner(feedback, "warn", "Desktop file picker requires the Wails desktop app.");
      return;
    }
    hideBanner(feedback);
    try {
      const bundle = await b.SelectAndImportInsights();
      if (!bundle) return;
      applyAIReportBundle(bundle, onJumpToFilteredComments);
      if (onReportReady) onReportReady(bundle);
      closeAIModal();
    } catch (err) {
      showBanner(feedback, "error", String(err));
    }
  });

  // Run AI Insights
  const runBtn = el("ai-run-btn");
  const cancelBtn = el("ai-cancel-run-btn");
  if (runBtn) {
    runBtn.addEventListener("click", async () => {
      const b = app();
      if (!b || typeof b.RunAIInsights !== "function") {
        showBanner(feedback, "warn", "Desktop backend required to run AI Insights.");
        return;
      }
      if (state.comments.length === 0) {
        showBanner(feedback, "error", "Collect comments first before running AI Insights.");
        return;
      }
      hideBanner(feedback);
      state.runningAI = true;
      runBtn.disabled = true;
      cancelBtn?.classList.remove("hidden");
      progressWrap?.classList.remove("hidden");
      if (progressBar) progressBar.style.width = "10%";
      if (progressLabel) progressLabel.textContent = "Starting AI Insights…";

      try {
        const bundle = await b.RunAIInsights({
          comments: state.comments,
          metadata: state.lastMetadata || {},
          brand_handle: state.brandHandle || "",
          anonymize_before_send: Boolean(anonCheck?.checked),
          max_substantive: Number(maxSubSel?.value || 300),
        });
        applyAIReportBundle(bundle, onJumpToFilteredComments);
        if (onReportReady) onReportReady(bundle);
        closeAIModal();
      } catch (err) {
        showBanner(feedback, "error", String(err));
      } finally {
        state.runningAI = false;
        runBtn.disabled = false;
        cancelBtn?.classList.add("hidden");
        progressWrap?.classList.add("hidden");
      }
    });
  }

  cancelBtn?.addEventListener("click", () => {
    const b = app();
    if (b && typeof b.CancelAIInsights === "function") b.CancelAIInsights();
  });

  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("insights:progress", (ev) => {
      if (!state.runningAI) return;
      if (progressLabel) progressLabel.textContent = ev.message || ev.stage || "Analyzing…";
      if (progressBar) {
        let pct = 15;
        if (ev.stage === "aspects") pct = 25;
        else if (ev.stage === "classify" && ev.total_batches > 0) {
          pct = 30 + Math.round((ev.completed_batches / ev.total_batches) * 55);
        } else if (ev.stage === "aggregate") pct = 88;
        else if (ev.stage === "synthesize") pct = 94;
        else if (ev.stage === "done") pct = 100;
        progressBar.style.width = `${pct}%`;
      }
    });
  }

  return { closeAIModal, applyAIReportBundle, renderACPAgentsList };
}
