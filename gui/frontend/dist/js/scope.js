import { escapeHTML, formatNumber } from "./state.js";

export function shortDate(iso) {
  const s = String(iso || "").trim();
  return s.length >= 10 ? s.slice(0, 10) : s;
}

export function renderScopeBanner(node, scope) {
  if (!node) return;
  if (!scope) {
    node.classList.add("hidden");
    node.innerHTML = "";
    return;
  }
  const wide = scope.explicit === false;
  const posts = Array.isArray(scope.posts) ? scope.posts : [];
  const shown = posts.slice(0, 4).join(", ");
  const more = posts.length > 4 ? ` +${posts.length - 4} more` : "";
  const badge = wide ? "WORKSPACE-WIDE" : "SELECTED SCOPE";
  const detail =
    `Snapshots: ${formatNumber(scope.snapshot_count ?? 0)}` +
    ` · Posts: ${shown || "—"}${more}` +
    ` · Comments: ${formatNumber(scope.comment_count ?? 0)}` +
    ` · Comment dates: ${scope.date_from || "—"} → ${scope.date_to || "—"}` +
    ` · Collected: ${scope.collected_from || "—"} → ${scope.collected_to || "—"}`;
  node.innerHTML =
    `<div class="scope-banner-badge">${badge}</div>` +
    `<div class="scope-banner-summary">${escapeHTML(scope.summary || "")}</div>` +
    `<div class="scope-banner-detail">${escapeHTML(detail)}</div>`;
  node.classList.remove("hidden");
  node.classList.toggle("scope-wide", wide);
}

export function renderSnapshotOptions(selectEl, snapshots, value, emptyLabel) {
  if (!selectEl) return;
  const list = snapshots || [];
  const label0 = emptyLabel || "All Workspace Snapshots (workspace-wide)";
  const opts = [`<option value="">${escapeHTML(label0)}</option>`];
  list.forEach((s) => {
    const name = s.label || s.shortcode || s.id;
    const when = shortDate(s.collected_at);
    const text = `${name} · ${formatNumber(s.collected_count ?? 0)} comments${when ? ` · ${when}` : ""}`;
    opts.push(`<option value="${escapeHTML(s.id)}">${escapeHTML(text)}</option>`);
  });
  selectEl.innerHTML = opts.join("");
  selectEl.value = value && list.some((s) => s.id === value) ? value : "";
}

export async function getDataScope(b, snapshotIds, campaignId) {
  if (!b || typeof b.GetDataScope !== "function") return null;
  try {
    return (await b.GetDataScope({ snapshot_ids: snapshotIds || [], campaign_id: campaignId || "" })) || null;
  } catch (_) {
    return null;
  }
}
