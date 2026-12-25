import { app, el, flashButtonLabel, formatNumber, state } from "./state.js";

function wrapCanvasText(ctx, text, maxWidth, maxLines = 7) {
  const words = String(text || "").replace(/\s+/g, " ").trim().split(" ");
  const lines = [];
  let line = "";
  for (const word of words) {
    const test = line ? `${line} ${word}` : word;
    if (ctx.measureText(test).width > maxWidth && line) {
      lines.push(line);
      line = word;
      if (lines.length >= maxLines - 1) break;
    } else {
      line = test;
    }
  }
  if (line) {
    if (lines.length === maxLines - 1 && words.join(" ").length > (lines.join(" ") + " " + line).length) {
      line = line.replace(/[.,!?;:]*$/, "") + "…";
    }
    lines.push(line);
  }
  return lines;
}

export function drawQuoteCard(canvas, comment, opts) {
  if (!canvas || !comment) return;
  const isSquare = opts.aspect === "square";
  const W = isSquare ? 1080 : 1200;
  const H = isSquare ? 1080 : 675;
  canvas.width = W;
  canvas.height = H;

  const ctx = canvas.getContext("2d");
  const isDark = opts.theme === "dark";

  const bg = isDark ? "#111113" : "#ffffff";
  const surface = isDark ? "#18181b" : "#fafafa";
  const ink = isDark ? "#f4f4f5" : "#111111";
  const muted = isDark ? "#a1a1aa" : "#52525b";
  const rule = isDark ? "#484851" : "#111111";
  const ochre = isDark ? "#e5ab00" : "#f5b700";
  const crimson = "#e11d48";
  const emerald = isDark ? "#10b981" : "#059669";

  // Background
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, W, H);

  // Outer Studio Signal Grid frame
  const pad = isSquare ? 64 : 56;
  ctx.fillStyle = surface;
  ctx.fillRect(pad, pad, W - pad * 2, H - pad * 2);
  ctx.strokeStyle = rule;
  ctx.lineWidth = 4;
  ctx.strokeRect(pad, pad, W - pad * 2, H - pad * 2);

  // Top ochre command strip inside card
  const barH = 74;
  ctx.fillStyle = ochre;
  ctx.fillRect(pad, pad, W - pad * 2, barH);
  ctx.strokeStyle = rule;
  ctx.lineWidth = 3;
  ctx.beginPath();
  ctx.moveTo(pad, pad + barH);
  ctx.lineTo(W - pad, pad + barH);
  ctx.stroke();

  // Header label
  ctx.fillStyle = "#111111";
  ctx.font = '700 22px "Archivo", -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.fillText("AUDIENCE VOICE · INSTAGRAM", pad + 32, pad + 45);

  if (state.lastMetadata?.shortcode) {
    ctx.textAlign = "right";
    ctx.font = '600 19px ui-monospace, "SFMono-Regular", Menlo, monospace';
    ctx.fillText(`/${state.lastMetadata.shortcode}`, W - pad - 32, pad + 44);
    ctx.textAlign = "left";
  }

  // Crimson quote accent mark
  const contentX = pad + 48;
  const contentW = W - (pad + 48) * 2;
  ctx.fillStyle = crimson;
  ctx.font = '700 84px "Archivo", Georgia, serif';
  ctx.fillText("“", contentX - 6, pad + barH + 92);

  // Comment quote text
  const textLen = String(comment.text || "").length;
  const fontSize = textLen > 240 ? 28 : textLen > 140 ? 34 : 42;
  const lineHeight = Math.round(fontSize * 1.38);
  ctx.fillStyle = ink;
  ctx.font = `500 ${fontSize}px "Hanken Grotesk", -apple-system, BlinkMacSystemFont, sans-serif`;
  const lines = wrapCanvasText(ctx, comment.text || "", contentW, isSquare ? 11 : 6);

  const startY = pad + barH + 148;
  lines.forEach((ln, idx) => {
    ctx.fillText(ln, contentX, startY + idx * lineHeight);
  });

  // Bottom attribution ledger bar
  const footerH = 88;
  const footerY = H - pad - footerH;
  ctx.strokeStyle = rule;
  ctx.lineWidth = 2;
  ctx.beginPath();
  ctx.moveTo(pad, footerY);
  ctx.lineTo(W - pad, footerY);
  ctx.stroke();

  const handleLabel = opts.anonymize ? "@audience_member" : `@${comment.username || "unknown"}`;
  ctx.fillStyle = ink;
  ctx.font = '700 26px "Archivo", -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.fillText(handleLabel, contentX, footerY + 53);

  if (!opts.anonymize && comment.is_verified) {
    const hw = ctx.measureText(handleLabel).width;
    ctx.fillStyle = emerald;
    ctx.font = '700 18px "Hanken Grotesk", sans-serif';
    ctx.fillText("VERIFIED", contentX + hw + 16, footerY + 51);
  }

  if (opts.showMeta) {
    const metaParts = [`${formatNumber(comment.like_count ?? 0)} likes`];
    if (comment.created_at) {
      metaParts.push(String(comment.created_at).slice(0, 10));
    }
    ctx.textAlign = "right";
    ctx.fillStyle = muted;
    ctx.font = '600 22px "Hanken Grotesk", -apple-system, sans-serif';
    ctx.fillText(metaParts.join("  ·  "), W - pad - 48, footerY + 52);
    ctx.textAlign = "left";
  }
}

export function setupQuoteCardModal() {
  const modal = el("quote-card-modal");
  const canvas = el("quote-card-canvas");

  const getOpts = () => ({
    theme: el("qc-theme")?.value || "light",
    aspect: el("qc-aspect")?.value || "slide",
    anonymize: Boolean(el("qc-anonymize")?.checked),
    showMeta: Boolean(el("qc-show-meta")?.checked),
  });

  const redraw = () => {
    if (state.activeQuoteComment && canvas) {
      drawQuoteCard(canvas, state.activeQuoteComment, getOpts());
    }
  };

  const openQuoteCardModal = (comment) => {
    if (!modal || !comment) return;
    state.activeQuoteComment = comment;
    modal.classList.remove("hidden");
    redraw();
  };

  const closeQuoteCardModal = () => {
    if (modal) modal.classList.add("hidden");
  };

  const closeBtn = el("close-quote-card-btn");
  if (closeBtn) closeBtn.addEventListener("click", closeQuoteCardModal);
  if (modal) {
    modal.addEventListener("click", (e) => {
      if (e.target === modal) closeQuoteCardModal();
    });
  }

  ["qc-theme", "qc-aspect", "qc-anonymize", "qc-show-meta"].forEach((id) => {
    const node = el(id);
    if (node) node.addEventListener("change", redraw);
  });

  const copyBtn = el("qc-copy-btn");
  if (copyBtn) {
    copyBtn.addEventListener("click", async () => {
      if (!canvas) return;
      try {
        const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/png"));
        if (blob && navigator.clipboard && window.ClipboardItem) {
          await navigator.clipboard.write([new window.ClipboardItem({ "image/png": blob })]);
          flashButtonLabel(copyBtn, "Copied PNG!");
          return;
        }
      } catch (_) {}
      flashButtonLabel(copyBtn, "Use Save PNG");
    });
  }

  const saveBtn = el("qc-save-btn");
  if (saveBtn) {
    saveBtn.addEventListener("click", async () => {
      if (!canvas || !state.activeQuoteComment) return;
      const dataURL = canvas.toDataURL("image/png");
      const code = state.lastMetadata?.shortcode || "quote";
      const userPart = getOpts().anonymize ? "anon" : (state.activeQuoteComment.username || "user").replace(/[^a-zA-Z0-9_-]/g, "");
      const filename = `ig_${code}_quote_${userPart}_${Date.now()}.png`;
      const b = app();
      if (b && typeof b.SaveBase64File === "function") {
        try {
          const savedPath = await b.SaveBase64File(el("output-dir")?.value?.trim() || "", filename, dataURL);
          flashButtonLabel(saveBtn, "Saved PNG!");
          if (savedPath && typeof b.OpenPath === "function") {
            b.OpenPath(savedPath);
          }
          return;
        } catch (_) {}
      }
      const a = document.createElement("a");
      a.href = dataURL;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      flashButtonLabel(saveBtn, "Downloaded!");
    });
  }

  return { openQuoteCardModal, closeQuoteCardModal };
}
