import { app, el, escapeHTML, hideBanner, showBanner } from "./state.js";

export function applyWorkspaceModeUI(ws) {
  const mode = ws && ws.profile_mode === "creator" ? "creator" : "brand";
  document.body.dataset.profileMode = mode;

  const modeSel = el("sidebar-mode-select");
  if (modeSel) modeSel.value = mode;

  const wsLabel = el("sidebar-ws-label");
  if (wsLabel) wsLabel.textContent = mode === "creator" ? "Creator Workspace" : "Client Workspace";

  const navLabels = {
    dashboard: mode === "creator" ? "Creator Home" : "Dashboard",
    inbox: mode === "creator" ? "Comments Inbox" : "Inbox",
    intelligence: mode === "creator" ? "Creator Intel" : "Intelligence",
    audience: mode === "creator" ? "Audience & Fans" : "Audience",
    content: mode === "creator" ? "Content Studio" : "Content",
    reports: mode === "creator" ? "Media Kit & Reports" : "Reports",
  };
  document.querySelectorAll("#sidebar-nav .nav-item").forEach((btn) => {
    const key = btn.dataset.workspace;
    if (key === "campaigns") {
      btn.classList.toggle("hidden", mode === "creator");
    }
    const span = btn.querySelector("span");
    if (span && navLabels[key]) {
      span.textContent = navLabels[key];
    }
  });
}

export function setupSettingsWorkspace(onWorkspaceChanged) {
  const fb = () => el("set-feedback");

  async function refreshWorkspaces() {
    const b = app();
    if (!b || typeof b.ListWorkspaces !== "function") return;
    try {
      const [list, active] = await Promise.all([b.ListWorkspaces(false), b.GetActiveWorkspace()]);
      applyWorkspaceModeUI(active);
      const sel = el("sidebar-ws-select");
      if (sel) {
        sel.innerHTML = (list || [])
          .map(
            (w) =>
              `<option value="${escapeHTML(w.id)}"${active && w.id === active.id ? " selected" : ""}>${escapeHTML(w.name)}${w.profile_mode === "creator" ? " (Creator)" : ""}</option>`
          )
          .join("");
      }
      const badge = el("set-pol-ws-badge");
      if (badge && active) {
        badge.textContent = `${active.name} · ${active.profile_mode === "creator" ? "Creator Mode" : "Brand Mode"}`;
      }
      const wsList = el("set-ws-list");
      if (wsList) {
        wsList.innerHTML = (list || [])
          .map((w) => {
            const isAct = active && w.id === active.id;
            const isCreator = w.profile_mode === "creator";
            return `<div class="ws-list-row">
              <div>
                <strong>${escapeHTML(w.name)}</strong>
                <span class="badge-chip">${isCreator ? "Creator" : "Brand"}</span>
                ${w.brand_handle ? `<span class="muted-text small">@${escapeHTML(w.brand_handle)}</span>` : ""}
                ${isAct ? `<span class="badge-chip">Active</span>` : ""}
              </div>
              <div style="display:flex;gap:6px">
                ${isAct ? `<button type="button" class="btn btn-outline btn-xs ws-mode-toggle-btn" data-mode="${isCreator ? "brand" : "creator"}">Switch to ${isCreator ? "Brand" : "Creator"} Mode</button>` : ""}
                ${!isAct ? `<button type="button" class="btn btn-outline btn-xs ws-switch-btn" data-id="${escapeHTML(w.id)}">Switch</button>` : ""}
                ${w.id !== "default" ? `<button type="button" class="btn btn-danger btn-xs ws-del-btn" data-id="${escapeHTML(w.id)}">Delete</button>` : ""}
              </div>
            </div>`;
          })
          .join("");

        wsList.querySelectorAll(".ws-mode-toggle-btn").forEach((btn) => {
          btn.addEventListener("click", () => setMode(btn.dataset.mode));
        });
        wsList.querySelectorAll(".ws-switch-btn").forEach((btn) => {
          btn.addEventListener("click", () => switchTo(btn.dataset.id));
        });
        wsList.querySelectorAll(".ws-del-btn").forEach((btn) => {
          btn.addEventListener("click", async () => {
            try {
              await b.DeleteWorkspace(btn.dataset.id);
              await refreshAll();
              showBanner(fb(), "ok", "Workspace deleted.");
            } catch (err) {
              showBanner(fb(), "error", String(err));
            }
          });
        });
      }
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function refreshPolicy() {
    const b = app();
    if (!b || typeof b.GetWorkspaceAIPolicy !== "function") return;
    try {
      const view = await b.GetWorkspaceAIPolicy();
      const pol = view.policy || {};
      const eff = view.effective || {};
      if (el("set-pol-inherit")) el("set-pol-inherit").checked = Boolean(pol.inherit_global);
      if (el("set-pol-local-only")) el("set-pol-local-only").checked = Boolean(pol.local_only);
      if (el("set-pol-anon")) el("set-pol-anon").checked = pol.anonymize_before_send !== false;
      if (el("set-pol-bg-ai")) el("set-pol-bg-ai").checked = Boolean(pol.allow_background_ai);
      if (el("set-pol-provider") && pol.provider) el("set-pol-provider").value = pol.provider;
      if (el("set-pol-model")) el("set-pol-model").value = pol.model || "";
      if (el("set-pol-override-wrap")) {
        el("set-pol-override-wrap").classList.toggle("hidden", Boolean(pol.inherit_global));
      }
      if (el("set-pol-effective")) {
        el("set-pol-effective").textContent = `Effective: ${eff.provider || "ollama"} / ${eff.model || "default"} · Anonymize: ${eff.anonymize_before_send ? "ON" : "OFF"} · Local-only: ${eff.local_only ? "ON" : "OFF"} · Background AI: ${eff.allow_background_ai ? "Allowed" : "Blocked"}`;
      }
    } catch (_) {}
  }

  async function refreshTerminology() {
    const b = app();
    const box = el("set-term-list");
    if (!b || !box || typeof b.ListBrandTerminology !== "function") return;
    try {
      const terms = (await b.ListBrandTerminology()) || [];
      box.innerHTML = !terms.length
        ? `<p class="muted-text small">No custom brand terms yet. Add product nicknames, abbreviations, or competitor aliases below.</p>`
        : terms
            .map(
              (t) => `<div class="ws-list-row">
                <div>
                  <span class="badge-chip">${escapeHTML(t.kind)}</span>
                  <strong>${escapeHTML(t.term)}</strong> &rarr; ${escapeHTML(t.canonical_meaning || "—")}
                </div>
                <button type="button" class="btn btn-danger btn-xs set-del-term" data-id="${escapeHTML(t.id)}">&times;</button>
              </div>`
            )
            .join("");
      box.querySelectorAll(".set-del-term").forEach((btn) => {
        btn.addEventListener("click", async () => {
          await b.DeleteBrandTerminology(btn.dataset.id);
          await refreshTerminology();
        });
      });
    } catch (_) {}
  }

  el("set-term-add-btn")?.addEventListener("click", async () => {
    const b = app();
    const term = el("set-term-key")?.value?.trim();
    if (!b || !term) {
      showBanner(fb(), "warn", "Enter a term, nickname, or competitor alias.");
      return;
    }
    await b.SaveBrandTerminology({
      term,
      canonical_meaning: el("set-term-meaning")?.value?.trim() || term,
      kind: el("set-term-kind")?.value || "product_nickname",
      sentiment_hint: el("set-term-sent")?.value || "neutral",
    });
    el("set-term-key").value = "";
    el("set-term-meaning").value = "";
    showBanner(fb(), "ok", `Saved custom terminology "${term}".`);
    await refreshTerminology();
  });

  async function refreshAll() {
    await Promise.all([refreshWorkspaces(), refreshPolicy(), refreshTerminology()]);
  }

  async function switchTo(id) {
    const b = app();
    if (!b || !id) return;
    try {
      const ws = await b.SwitchWorkspace(id);
      await refreshAll();
      if (typeof onWorkspaceChanged === "function") onWorkspaceChanged(ws);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  async function setMode(mode) {
    const b = app();
    if (!b || typeof b.SetActiveWorkspaceMode !== "function") return;
    try {
      const ws = await b.SetActiveWorkspaceMode(mode);
      applyWorkspaceModeUI(ws);
      await refreshAll();
      if (typeof onWorkspaceChanged === "function") onWorkspaceChanged(ws);
      showBanner(fb(), "ok", `Workspace switched to ${ws.profile_mode === "creator" ? "Content Creator" : "Brand / Agency"} mode.`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  }

  el("sidebar-ws-select")?.addEventListener("change", (e) => {
    switchTo(e.target.value);
  });

  el("sidebar-mode-select")?.addEventListener("change", (e) => {
    setMode(e.target.value);
  });

  el("set-pol-inherit")?.addEventListener("change", (e) => {
    el("set-pol-override-wrap")?.classList.toggle("hidden", e.target.checked);
  });

  el("set-ws-create-btn")?.addEventListener("click", async () => {
    const b = app();
    const name = el("set-ws-name")?.value?.trim();
    if (!b || !name) {
      showBanner(fb(), "warn", "Enter a workspace name.");
      return;
    }
    hideBanner(fb());
    try {
      const created = await b.SaveWorkspace({
        name,
        brand_handle: el("set-ws-brand")?.value?.trim() || "",
        profile_mode: el("set-ws-mode")?.value || "brand",
      });
      el("set-ws-name").value = "";
      el("set-ws-brand").value = "";
      await switchTo(created.id);
      showBanner(fb(), "ok", `Created and switched to workspace "${created.name}" (${created.profile_mode === "creator" ? "Creator" : "Brand"} mode).`);
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  let clearConfirmArmed = false;
  let clearConfirmTimer = null;
  function resetClearConfirm() {
    clearConfirmArmed = false;
    if (clearConfirmTimer) {
      clearTimeout(clearConfirmTimer);
      clearConfirmTimer = null;
    }
    const btn = el("set-ws-clear-btn");
    if (btn) btn.textContent = "Clear Fetched Data & Analytics";
  }

  el("set-ws-clear-btn")?.addEventListener("click", async () => {
    const b = app();
    const btn = el("set-ws-clear-btn");
    if (!b || typeof b.ClearActiveWorkspaceData !== "function") return;
    if (!clearConfirmArmed) {
      clearConfirmArmed = true;
      if (btn) btn.textContent = "Click Again to Confirm Clear";
      showBanner(
        fb(),
        "warn",
        "Click the button again within 8 seconds to permanently clear all fetched snapshots, comments, inbox items, campaigns, and analytics in the active workspace. Your workspace, login sessions, AI policy, and templates will be kept."
      );
      clearConfirmTimer = setTimeout(resetClearConfirm, 8000);
      return;
    }
    resetClearConfirm();
    hideBanner(fb());
    try {
      await b.ClearActiveWorkspaceData();
      const active = await b.GetActiveWorkspace();
      await refreshAll();
      if (typeof onWorkspaceChanged === "function") onWorkspaceChanged(active);
      showBanner(fb(), "ok", "Active workspace data and analytics cleared.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  el("set-pol-save-btn")?.addEventListener("click", async () => {
    const b = app();
    if (!b) return;
    hideBanner(fb());
    try {
      await b.SaveWorkspaceAIPolicy({
        inherit_global: Boolean(el("set-pol-inherit")?.checked),
        local_only: Boolean(el("set-pol-local-only")?.checked),
        anonymize_before_send: Boolean(el("set-pol-anon")?.checked),
        allow_background_ai: Boolean(el("set-pol-bg-ai")?.checked),
        provider: el("set-pol-provider")?.value || "",
        model: el("set-pol-model")?.value?.trim() || "",
        max_substantive: 300,
      });
      await refreshPolicy();
      showBanner(fb(), "ok", "Workspace AI & privacy policy saved.");
    } catch (err) {
      showBanner(fb(), "error", String(err));
    }
  });

  return { refreshAll, refreshWorkspaces, refreshPolicy };
}
