import { el, escapeHTML, formatNumber, state } from "./state.js";

function parseTimestampSec(c) {
  const ts = Number(c.created_at_timestamp || 0);
  if (Number.isFinite(ts) && ts > 0) return ts;
  if (c.created_at) {
    const ms = Date.parse(c.created_at);
    if (Number.isFinite(ms) && ms > 0) return Math.floor(ms / 1000);
  }
  return 0;
}

function formatBucketLabel(tsSec, unit) {
  const d = new Date(tsSec * 1000);
  const mon = d.toLocaleString("en-US", { month: "short", timeZone: "UTC" });
  const day = String(d.getUTCDate()).padStart(2, "0");
  const hr = String(d.getUTCHours()).padStart(2, "0");
  if (unit === "hour") return `${mon} ${day} ${hr}:00 UTC`;
  if (unit === "week") return `Wk of ${mon} ${day}`;
  return `${mon} ${day}`;
}

function formatShortAxis(tsSec, unit) {
  const d = new Date(tsSec * 1000);
  const mon = d.toLocaleString("en-US", { month: "short", timeZone: "UTC" });
  const day = String(d.getUTCDate()).padStart(2, "0");
  const hr = String(d.getUTCHours()).padStart(2, "0");
  if (unit === "hour") return `${day} ${hr}h`;
  return `${mon} ${day}`;
}

function formatDuration(spanSec) {
  if (spanSec < 3600) return `${Math.max(1, Math.round(spanSec / 60))}m`;
  if (spanSec < 86400 * 2) return `${(spanSec / 3600).toFixed(1)}h`;
  return `${Math.max(1, Math.round(spanSec / 86400))}d`;
}

export function buildVelocityBuckets(comments) {
  const stamped = [];
  for (const c of comments) {
    const ts = parseTimestampSec(c);
    if (ts > 0) stamped.push(ts);
  }
  if (stamped.length === 0) return null;

  stamped.sort((a, b) => a - b);
  const minTs = stamped[0];
  const maxTs = stamped[stamped.length - 1];
  const spanSec = Math.max(1, maxTs - minTs);

  let unit = "day";
  let stepSec = 86400;
  if (spanSec <= 48 * 3600) {
    unit = "hour";
    stepSec = 3600;
  } else if (spanSec > 30 * 86400) {
    unit = "week";
    stepSec = 7 * 86400;
  }

  const startFloor = Math.floor(minTs / stepSec) * stepSec;
  const endFloor = Math.floor(maxTs / stepSec) * stepSec;
  let numBuckets = Math.floor((endFloor - startFloor) / stepSec) + 1;
  if (numBuckets > 48) {
    stepSec = Math.ceil((maxTs - minTs) / 36);
    numBuckets = Math.floor((maxTs - minTs) / stepSec) + 1;
  }

  const buckets = Array.from({ length: Math.max(1, numBuckets) }, (_, i) => {
    const startTs = startFloor + i * stepSec;
    return {
      startTs,
      endTs: startTs + stepSec,
      label: formatBucketLabel(startTs, unit),
      shortLabel: formatShortAxis(startTs, unit),
      count: 0,
    };
  });

  let first24h = 0;
  const cutoff24h = minTs + 86400;
  for (const ts of stamped) {
    if (ts <= cutoff24h) first24h++;
    const idx = Math.min(buckets.length - 1, Math.max(0, Math.floor((ts - startFloor) / stepSec)));
    buckets[idx].count++;
  }

  let peak = buckets[0];
  for (const b of buckets) {
    if (b.count > peak.count) peak = b;
  }

  return {
    unit,
    buckets,
    peak,
    totalStamped: stamped.length,
    first24hPct: Math.round((first24h / stamped.length) * 100),
    lifespan: formatDuration(spanSec),
  };
}

export function renderVelocityChart(comments, onSelectWindow) {
  const wrap = el("velocity-chart-wrap");
  const statsEl = el("velocity-stats");
  const clearBtn = el("velocity-clear-btn");
  if (!wrap || !statsEl) return;

  const data = buildVelocityBuckets(comments);
  if (!data) {
    statsEl.innerHTML = '<span class="muted-text small">No timestamped comments yet</span>';
    wrap.innerHTML = "";
    if (clearBtn) clearBtn.classList.add("hidden");
    return;
  }

  statsEl.innerHTML = `
    <span class="vel-stat"><strong>Peak:</strong> ${escapeHTML(data.peak.label)} (${formatNumber(data.peak.count)})</span>
    <span class="vel-stat"><strong>First 24h:</strong> ${data.first24hPct}%</span>
    <span class="vel-stat"><strong>Active Span:</strong> ${escapeHTML(data.lifespan)}</span>
  `;

  if (clearBtn) {
    clearBtn.classList.toggle("hidden", !state.timeWindow);
    clearBtn.onclick = () => {
      state.timeWindow = null;
      renderVelocityChart(comments, onSelectWindow);
      if (onSelectWindow) onSelectWindow(null);
    };
  }

  const W = 720;
  const H = 96;
  const padX = 6;
  const padTop = 8;
  const padBottom = 20;
  const chartH = H - padTop - padBottom;
  const n = data.buckets.length;
  const maxVal = Math.max(1, data.peak.count);
  const gap = n > 24 ? 2 : 4;
  const barW = Math.max(4, (W - padX * 2 - gap * (n - 1)) / n);

  const barsSVG = data.buckets
    .map((b, i) => {
      const h = b.count === 0 ? 1 : Math.max(3, Math.round((b.count / maxVal) * chartH));
      const x = padX + i * (barW + gap);
      const y = padTop + chartH - h;
      const isPeak = b === data.peak && b.count > 0;
      const isSelected = state.timeWindow && state.timeWindow.startTs === b.startTs;
      const cls = `vel-bar${isPeak ? " vel-bar-peak" : ""}${isSelected ? " vel-bar-selected" : ""}`;
      return `<rect class="${cls}" data-idx="${i}" x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${barW.toFixed(1)}" height="${h.toFixed(1)}" tabindex="0" role="button" aria-label="${escapeHTML(b.label)}: ${b.count} comments"><title>${escapeHTML(b.label)} — ${formatNumber(b.count)} comments (click to filter)</title></rect>`;
    })
    .join("");

  const labelIndices = n <= 4 ? data.buckets.map((_, i) => i) : [0, Math.floor(n / 2), n - 1];
  const labelsSVG = [...new Set(labelIndices)]
    .map((idx) => {
      const b = data.buckets[idx];
      const x = padX + idx * (barW + gap) + barW / 2;
      const anchor = idx === 0 ? "start" : idx === n - 1 ? "end" : "middle";
      const tx = idx === 0 ? padX : idx === n - 1 ? W - padX : x;
      return `<text class="vel-axis-label" x="${tx.toFixed(1)}" y="${H - 4}" text-anchor="${anchor}">${escapeHTML(b.shortLabel)}</text>`;
    })
    .join("");

  wrap.innerHTML = `
    <svg class="velocity-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" aria-label="Comments over time">
      <line class="vel-baseline" x1="${padX}" y1="${padTop + chartH}" x2="${W - padX}" y2="${padTop + chartH}" />
      ${barsSVG}
      ${labelsSVG}
    </svg>
  `;

  wrap.querySelectorAll(".vel-bar").forEach((rect) => {
    const activate = () => {
      const idx = Number(rect.dataset.idx);
      const bucket = data.buckets[idx];
      if (!bucket) return;
      if (state.timeWindow && state.timeWindow.startTs === bucket.startTs) {
        state.timeWindow = null;
      } else {
        state.timeWindow = {
          startTs: bucket.startTs,
          endTs: bucket.endTs,
          label: bucket.label,
        };
      }
      renderVelocityChart(comments, onSelectWindow);
      if (onSelectWindow) onSelectWindow(state.timeWindow);
    };
    rect.addEventListener("click", activate);
    rect.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        activate();
      }
    });
  });
}

export function commentInTimeWindow(c, win) {
  if (!win) return true;
  const ts = parseTimestampSec(c);
  if (ts <= 0) return false;
  return ts >= win.startTs && ts < win.endTs;
}
