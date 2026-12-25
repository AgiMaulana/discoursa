#!/usr/bin/env python3
"""Validate AI annotations and compute deterministic sentiment + ABSA metrics.

Zero external dependencies (Python 3.9+ standard library only).
Produces:
  - summary_stats.json
  - enriched_comments.csv (UTF-8 BOM, Excel-friendly)
  - enriched_comments.jsonl
  - report_draft.md (exact numbers + verbatim quote citations)
"""

from __future__ import annotations

import argparse
import csv
import json
import sys
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any


VALID_POLARITIES = ("positive", "negative", "neutral", "mixed")

VALID_EMOTIONS = (
    # Positive family
    "loved",
    "excited",
    "grateful",
    "amused",
    # Negative family
    "frustrated",
    "disappointed",
    "hated",
    "skeptical",
    # Neutral / actionable family
    "confused",
    "curious_purchase_intent",
    "suggestion_request",
    "informational",
)

ENRICHED_CSV_COLUMNS = [
    "id",
    "parent_id",
    "is_reply",
    "username",
    "full_name",
    "user_id",
    "is_verified",
    "text",
    "created_at",
    "like_count",
    "reply_count",
    "post_shortcode",
    "post_url",
    "is_noise",
    "noise_reason",
    "has_brand_reply",
    "polarity",
    "emotion",
    "secondary_emotion",
    "aspects",
    "driver",
    "is_question",
    "is_risk_flag",
    "confidence",
]


def pct(part: float, total: float) -> float:
    if total <= 0:
        return 0.0
    return round((part / total) * 100.0, 1)


def load_jsonl(path: Path) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    with path.open("r", encoding="utf-8-sig") as f:
        for lineno, line in enumerate(f, start=1):
            line = line.strip()
            if not line:
                continue
            try:
                rows.append(json.loads(line))
            except json.JSONDecodeError as exc:
                raise ValueError(f"{path}:{lineno}: invalid JSON: {exc}") from exc
    return rows


def format_quote(c: dict[str, Any]) -> str:
    badge = " [Verified]" if c.get("is_verified") else ""
    likes = c.get("like_count", 0)
    text = str(c.get("text", "")).replace("\n", " ").strip()
    if len(text) > 220:
        text = text[:219] + "…"
    return f'`@{c.get("username", "unknown")}`{badge} ({likes} likes, id:`{c["id"]}`): "{text}"'


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Aggregate AI comment annotations into verified metrics and enriched exports."
    )
    parser.add_argument("--prep-dir", required=True, help="Directory produced by prepare_comments.py")
    parser.add_argument("--annotations", required=True, help="Path to annotations.jsonl written by the AI agent")
    parser.add_argument("--out-dir", required=True, help="Output directory for stats, CSV/JSONL, and report_draft.md")
    parser.add_argument(
        "--strict",
        action="store_true",
        help="Exit non-zero if any annotation has invalid schema or missing target IDs",
    )
    args = parser.parse_args()

    prep_dir = Path(args.prep_dir).expanduser().resolve()
    ann_path = Path(args.annotations).expanduser().resolve()
    out_dir = Path(args.out_dir).expanduser().resolve()
    out_dir.mkdir(parents=True, exist_ok=True)

    norm_comments = load_jsonl(prep_dir / "normalized_comments.jsonl")
    prep_summary = json.loads((prep_dir / "prep_summary.json").read_text(encoding="utf-8"))
    raw_annotations = load_jsonl(ann_path)

    validation_errors: list[str] = []
    annotations_by_id: dict[str, dict[str, Any]] = {}

    for idx, ann in enumerate(raw_annotations, start=1):
        cid = str(ann.get("id") or "").strip()
        if not cid:
            validation_errors.append(f"Line {idx}: missing 'id'")
            continue
        if cid in annotations_by_id:
            validation_errors.append(f"Line {idx}: duplicate id '{cid}'")

        polarity = str(ann.get("polarity") or "").strip().lower()
        emotion = str(ann.get("emotion") or "").strip().lower()
        sec_raw = ann.get("secondary_emotion")
        secondary = str(sec_raw).strip().lower() if sec_raw not in (None, "", "null", "none") else None

        if polarity not in VALID_POLARITIES:
            validation_errors.append(f"id={cid}: invalid polarity {polarity!r}")
        if emotion not in VALID_EMOTIONS:
            validation_errors.append(f"id={cid}: invalid emotion {emotion!r}")
        if secondary is not None and secondary not in VALID_EMOTIONS:
            validation_errors.append(f"id={cid}: invalid secondary_emotion {secondary!r}")

        aspects_raw = ann.get("aspects")
        if isinstance(aspects_raw, str):
            aspects = [a.strip() for a in aspects_raw.split(",") if a.strip()]
        elif isinstance(aspects_raw, list):
            aspects = [str(a).strip() for a in aspects_raw if str(a).strip()]
        else:
            aspects = []

        annotations_by_id[cid] = {
            "id": cid,
            "polarity": polarity,
            "emotion": emotion,
            "secondary_emotion": secondary,
            "aspects": aspects,
            "driver": str(ann.get("driver") or "").strip(),
            "is_question": bool(ann.get("is_question", False)),
            "is_risk_flag": bool(ann.get("is_risk_flag", False)),
            "confidence": float(ann.get("confidence", 0.0) or 0.0),
        }

    # Merge annotations onto normalized comments
    target_ids = {c["id"] for c in norm_comments if c.get("in_analysis_set")}
    missing_ids = sorted(target_ids - set(annotations_by_id.keys()))
    if missing_ids:
        validation_errors.append(
            f"{len(missing_ids)} target comment(s) missing from annotations.jsonl (first 5: {missing_ids[:5]})"
        )

    if validation_errors and args.strict:
        for err in validation_errors:
            print(f"ERROR: {err}", file=sys.stderr)
        return 1

    enriched: list[dict[str, Any]] = []
    analyzed: list[dict[str, Any]] = []

    for c in norm_comments:
        ann = annotations_by_id.get(c["id"])
        merged = dict(c)
        if ann and not c.get("is_noise"):
            merged.update(
                {
                    "polarity": ann["polarity"],
                    "emotion": ann["emotion"],
                    "secondary_emotion": ann["secondary_emotion"] or "",
                    "aspects": ann["aspects"],
                    "driver": ann["driver"],
                    "is_question": ann["is_question"],
                    "is_risk_flag": ann["is_risk_flag"],
                    "confidence": ann["confidence"],
                }
            )
            analyzed.append(merged)
        else:
            merged.update(
                {
                    "polarity": "",
                    "emotion": "",
                    "secondary_emotion": "",
                    "aspects": [],
                    "driver": "",
                    "is_question": False,
                    "is_risk_flag": False,
                    "confidence": "",
                }
            )
        enriched.append(merged)

    # Exact unweighted & like-weighted (1 + like_count) aggregations
    total_analyzed = len(analyzed)
    total_weight = sum(1 + c["like_count"] for c in analyzed)

    pol_vol: Counter[str] = Counter()
    pol_wt: Counter[str] = Counter()
    emo_vol: Counter[str] = Counter()
    emo_wt: Counter[str] = Counter()

    aspect_vol: Counter[str] = Counter()
    aspect_wt: Counter[str] = Counter()
    aspect_pol_vol: dict[str, Counter[str]] = defaultdict(Counter)
    aspect_pol_wt: dict[str, Counter[str]] = defaultdict(Counter)
    aspect_emo_vol: dict[str, Counter[str]] = defaultdict(Counter)
    aspect_emo_wt: dict[str, Counter[str]] = defaultdict(Counter)
    aspect_emo_examples: dict[str, dict[str, list[dict[str, Any]]]] = defaultdict(lambda: defaultdict(list))

    questions: list[dict[str, Any]] = []
    verified_voices: list[dict[str, Any]] = []
    risk_flags: list[dict[str, Any]] = []

    for c in analyzed:
        w = 1 + c["like_count"]
        pol = c["polarity"]
        emo = c["emotion"]

        if pol in VALID_POLARITIES:
            pol_vol[pol] += 1
            pol_wt[pol] += w
        if emo in VALID_EMOTIONS:
            emo_vol[emo] += 1
            emo_wt[emo] += w

        for asp in c["aspects"]:
            aspect_vol[asp] += 1
            aspect_wt[asp] += w
            if pol in VALID_POLARITIES:
                aspect_pol_vol[asp][pol] += 1
                aspect_pol_wt[asp][pol] += w
            if emo in VALID_EMOTIONS:
                aspect_emo_vol[asp][emo] += 1
                aspect_emo_wt[asp][emo] += w
                aspect_emo_examples[asp][emo].append(c)

        if c["is_question"] or emo in {"confused", "curious_purchase_intent"}:
            questions.append(c)
        if c["is_verified"]:
            verified_voices.append(c)
        if c["is_risk_flag"]:
            risk_flags.append(c)

    polarity_summary = [
        {
            "polarity": p,
            "count": pol_vol[p],
            "volume_pct": pct(pol_vol[p], total_analyzed),
            "weighted_score": pol_wt[p],
            "weighted_pct": pct(pol_wt[p], total_weight),
        }
        for p in VALID_POLARITIES
    ]

    emotion_summary = [
        {
            "emotion": e,
            "count": emo_vol[e],
            "volume_pct": pct(emo_vol[e], total_analyzed),
            "weighted_score": emo_wt[e],
            "weighted_pct": pct(emo_wt[e], total_weight),
        }
        for e in VALID_EMOTIONS
        if emo_vol[e] > 0
    ]
    emotion_summary.sort(key=lambda x: (-x["count"], -x["weighted_score"]))

    aspect_summary: list[dict[str, Any]] = []
    for asp, cnt in aspect_vol.most_common():
        wt = aspect_wt[asp]
        emo_breakdown = []
        for emo, ecnt in aspect_emo_vol[asp].most_common():
            examples = sorted(
                aspect_emo_examples[asp][emo],
                key=lambda x: (-int(bool(x["is_verified"])), -x["like_count"]),
            )[:3]
            emo_breakdown.append(
                {
                    "emotion": emo,
                    "count": ecnt,
                    "pct_of_aspect": pct(ecnt, cnt),
                    "weighted_score": aspect_emo_wt[asp][emo],
                    "top_drivers": [ex["driver"] for ex in examples if ex["driver"]],
                    "sample_quotes": [
                        {
                            "id": ex["id"],
                            "username": ex["username"],
                            "is_verified": ex["is_verified"],
                            "like_count": ex["like_count"],
                            "text": ex["text"],
                            "driver": ex["driver"],
                        }
                        for ex in examples
                    ],
                }
            )
        aspect_summary.append(
            {
                "aspect": asp,
                "count": cnt,
                "volume_pct": pct(cnt, total_analyzed),
                "weighted_score": wt,
                "weighted_pct": pct(wt, total_weight),
                "polarity_counts": {p: aspect_pol_vol[asp][p] for p in VALID_POLARITIES if aspect_pol_vol[asp][p] > 0},
                "polarity_weighted": {p: aspect_pol_wt[asp][p] for p in VALID_POLARITIES if aspect_pol_wt[asp][p] > 0},
                "emotions": emo_breakdown,
            }
        )

    questions_sorted = sorted(questions, key=lambda x: (bool(x.get("has_brand_reply")), -x["like_count"]))
    verified_sorted = sorted(verified_voices, key=lambda x: -x["like_count"])
    risks_sorted = sorted(risk_flags, key=lambda x: -x["like_count"])

    summary_stats = {
        "source_metadata": prep_summary.get("source_metadata", {}),
        "dataset": {
            "total_comments": prep_summary.get("total_comments", len(norm_comments)),
            "substantive_count": prep_summary.get("substantive_count", 0),
            "noise_count": prep_summary.get("noise_count", 0),
            "noise_breakdown": prep_summary.get("noise_breakdown", {}),
            "sampled": prep_summary.get("sampled", False),
            "analysis_target_count": len(target_ids),
            "analyzed_count": total_analyzed,
            "total_like_weight": total_weight,
            "coverage_pct": pct(total_analyzed, len(target_ids)),
        },
        "validation_warnings": validation_errors,
        "polarity_breakdown": polarity_summary,
        "emotion_breakdown": emotion_summary,
        "aspect_breakdown": aspect_summary,
        "unanswered_questions_top20": [
            {
                "id": q["id"],
                "username": q["username"],
                "is_verified": q["is_verified"],
                "like_count": q["like_count"],
                "has_brand_reply": q.get("has_brand_reply", False),
                "emotion": q["emotion"],
                "aspects": q["aspects"],
                "text": q["text"],
            }
            for q in questions_sorted[:20]
        ],
        "verified_voices_top20": [
            {
                "id": v["id"],
                "username": v["username"],
                "like_count": v["like_count"],
                "polarity": v["polarity"],
                "emotion": v["emotion"],
                "aspects": v["aspects"],
                "text": v["text"],
            }
            for v in verified_sorted[:20]
        ],
        "risk_flags": [
            {
                "id": r["id"],
                "username": r["username"],
                "is_verified": r["is_verified"],
                "like_count": r["like_count"],
                "emotion": r["emotion"],
                "aspects": r["aspects"],
                "driver": r["driver"],
                "text": r["text"],
            }
            for r in risks_sorted
        ],
    }

    # 1. Write summary_stats.json
    (out_dir / "summary_stats.json").write_text(
        json.dumps(summary_stats, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )

    # 2. Write enriched_comments.jsonl
    with (out_dir / "enriched_comments.jsonl").open("w", encoding="utf-8") as f:
        for row in enriched:
            f.write(json.dumps(row, ensure_ascii=False) + "\n")

    # 3. Write enriched_comments.csv (UTF-8 BOM for Excel)
    with (out_dir / "enriched_comments.csv").open("w", encoding="utf-8-sig", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=ENRICHED_CSV_COLUMNS, extrasaction="ignore")
        writer.writeheader()
        for row in enriched:
            out_row = dict(row)
            out_row["aspects"] = "; ".join(row.get("aspects") or [])
            writer.writerow(out_row)

    # 4. Write report_draft.md
    lines: list[str] = []
    lines.append("# Instagram Comment Insights — Verified Metrics Draft\n")
    ds = summary_stats["dataset"]
    lines.append("## Dataset Overview\n")
    lines.append(f"- **Total scraped comments**: {ds['total_comments']}")
    lines.append(f"- **Substantive comments**: {ds['substantive_count']} | **Low-signal noise**: {ds['noise_count']} ({ds['noise_breakdown']})")
    lines.append(f"- **Analyzed comments**: {ds['analyzed_count']} / {ds['analysis_target_count']} ({ds['coverage_pct']}% coverage){' *(stratified sample)*' if ds['sampled'] else ''}")
    lines.append(f"- **Total agreement weight (`1 + like_count`)**: {ds['total_like_weight']}\n")

    if validation_errors:
        lines.append("> **Validation Warnings**:")
        for err in validation_errors[:10]:
            lines.append(f"> - {err}")
        lines.append("")

    lines.append("## 1. Macro Polarity Breakdown\n")
    lines.append("| Polarity | Comments | Volume % | Like-Weighted Score | Weighted % |")
    lines.append("| --- | ---: | ---: | ---: | ---: |")
    for row in polarity_summary:
        lines.append(
            f"| `{row['polarity']}` | {row['count']} | {row['volume_pct']}% | {row['weighted_score']} | {row['weighted_pct']}% |"
        )
    lines.append("")

    lines.append("## 2. Granular Emotion Breakdown\n")
    lines.append("| Emotion | Comments | Volume % | Like-Weighted Score | Weighted % |")
    lines.append("| --- | ---: | ---: | ---: | ---: |")
    for row in emotion_summary:
        lines.append(
            f"| `{row['emotion']}` | {row['count']} | {row['volume_pct']}% | {row['weighted_score']} | {row['weighted_pct']}% |"
        )
    lines.append("")

    lines.append("## 3. Aspect-Based Sentiment & Emotion Drivers\n")
    for asp in aspect_summary:
        pol_str = ", ".join(f"{k}: {v}" for k, v in asp["polarity_counts"].items())
        asp_noun = "comment" if asp["count"] == 1 else "comments"
        lines.append(
            f"### {asp['aspect']} — {asp['count']} {asp_noun} ({asp['volume_pct']}% vol, {asp['weighted_pct']}% weighted)\n"
        )
        lines.append(f"- **Polarity mix**: {pol_str or 'None'}")
        for em in asp["emotions"][:5]:
            em_noun = "comment" if em["count"] == 1 else "comments"
            lines.append(f"- **`{em['emotion']}`** ({em['count']} {em_noun}, {em['pct_of_aspect']}% of aspect, weight {em['weighted_score']}):")
            for q in em["sample_quotes"][:2]:
                driver_note = f" — *{q['driver']}*" if q.get("driver") else ""
                lines.append(f"  - {format_quote(q)}{driver_note}")
        lines.append("")

    lines.append("## 4. Top Questions & Confusion Points\n")
    if questions_sorted:
        for q in questions_sorted[:15]:
            replied = " *(Brand replied)*" if q.get("has_brand_reply") else ""
            lines.append(f"- [`{q['emotion']}`] {format_quote(q)}{replied}")
    else:
        lines.append("- None detected.")
    lines.append("")

    lines.append("## 5. Verified Voices Spotlight\n")
    if verified_sorted:
        for v in verified_sorted[:10]:
            lines.append(f"- [`{v['polarity']}` / `{v['emotion']}`] {format_quote(v)}")
    else:
        lines.append("- No verified substantive comments in this scrape.")
    lines.append("")

    lines.append("## 6. PR / Risk Flags\n")
    if risks_sorted:
        for r in risks_sorted:
            driver_note = f" — *{r['driver']}*" if r.get("driver") else ""
            lines.append(f"- [`{r['emotion']}`] {format_quote(r)}{driver_note}")
    else:
        lines.append("- None detected.")
    lines.append("")

    (out_dir / "report_draft.md").write_text("\n".join(lines), encoding="utf-8")

    print(
        f"Aggregated {total_analyzed} analyzed comments ({len(aspect_summary)} aspects, "
        f"{len(validation_errors)} validation warning(s)) -> {out_dir}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
