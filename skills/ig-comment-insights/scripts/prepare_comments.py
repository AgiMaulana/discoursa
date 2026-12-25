#!/usr/bin/env python3
"""Prepare and triage IG Comments Scraper exports for AI sentiment & ABSA analysis.

Zero external dependencies (Python 3.9+ standard library only).
Supports .xlsx, .csv, .json, and .jsonl files produced by IG Comments Scraper.
"""

from __future__ import annotations

import argparse
import csv
import json
import os
import random
import re
import sys
import unicodedata
import zipfile
from collections import Counter
from pathlib import Path
from typing import Any
import xml.etree.ElementTree as ET


XLSX_NS = {"main": "http://schemas.openxmlformats.org/spreadsheetml/2006/main"}

MENTION_RE = re.compile(r"@([A-Za-z0-9._]+)")
HASHTAG_RE = re.compile(r"#([\w]+)", re.UNICODE)
CELL_COL_RE = re.compile(r"^([A-Za-z]+)")

SPAM_PATTERNS = [
    re.compile(r"\b(dm|send)\s+(it\s+)?(on|to)\s+@", re.IGNORECASE),
    re.compile(r"\bpromote\s+(it|this|your)\s+(on|with)\b", re.IGNORECASE),
    re.compile(r"\bcheck\s+(my|our)\s+(bio|profile|page)\b", re.IGNORECASE),
    re.compile(r"\bfree\s+(followers|likes|crypto|gift\s*card)\b", re.IGNORECASE),
]

QUESTION_KEYWORDS = re.compile(
    r"(\?|\b(how much|price|cost|where to buy|link|available|restock|in stock|"
    r"shipping|deliver|size|sizing|berapa|harga|beli di mana|beli dimana|"
    r"spill|kapan|ready|stock|stok|ongkir|cara beli|cara pesan)\b)",
    re.IGNORECASE,
)


def parse_bool(val: Any) -> bool:
    if isinstance(val, bool):
        return val
    if isinstance(val, (int, float)):
        return val != 0
    s = str(val or "").strip().lower()
    return s in {"true", "1", "yes", "y"}


def parse_int(val: Any) -> int:
    if isinstance(val, bool):
        return int(val)
    if isinstance(val, int):
        return val
    if isinstance(val, float):
        return int(val)
    s = str(val or "").strip().replace(",", "")
    if not s:
        return 0
    try:
        return int(float(s))
    except ValueError:
        return 0


def col_letters_to_index(letters: str) -> int:
    idx = 0
    for ch in letters.upper():
        idx = idx * 26 + (ord(ch) - ord("A") + 1)
    return idx - 1


def read_xlsx_comments(path: Path) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    """Read the Comments sheet (and optional Summary sheet) from an .xlsx file."""
    with zipfile.ZipFile(path, "r") as zf:
        shared_strings: list[str] = []
        if "xl/sharedStrings.xml" in zf.namelist():
            root = ET.fromstring(zf.read("xl/sharedStrings.xml"))
            for si in root.findall("main:si", XLSX_NS):
                parts = [t.text or "" for t in si.findall(".//main:t", XLSX_NS)]
                shared_strings.append("".join(parts))

        # Locate worksheet paths from workbook.xml + rels
        sheet_map: dict[str, str] = {}
        if "xl/workbook.xml" in zf.namelist() and "xl/_rels/workbook.xml.rels" in zf.namelist():
            wb_root = ET.fromstring(zf.read("xl/workbook.xml"))
            rels_root = ET.fromstring(zf.read("xl/_rels/workbook.xml.rels"))
            rel_targets: dict[str, str] = {}
            for rel in rels_root:
                rid = rel.attrib.get("Id", "")
                target = rel.attrib.get("Target", "")
                if rid and target:
                    target = target.lstrip("/")
                    if not target.startswith("xl/"):
                        target = "xl/" + target
                    rel_targets[rid] = target
            for sh in wb_root.findall(".//main:sheet", XLSX_NS):
                name = sh.attrib.get("name", "")
                rid = sh.attrib.get(
                    "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}id",
                    "",
                )
                if name and rid in rel_targets:
                    sheet_map[name.lower()] = rel_targets[rid]

        def parse_sheet(xml_path: str) -> list[list[str]]:
            root = ET.fromstring(zf.read(xml_path))
            rows: list[list[str]] = []
            for row_el in root.findall(".//main:sheetData/main:row", XLSX_NS):
                row_vals: dict[int, str] = {}
                max_col = -1
                for cell in row_el.findall("main:c", XLSX_NS):
                    ref = cell.attrib.get("r", "")
                    m = CELL_COL_RE.match(ref)
                    col_idx = col_letters_to_index(m.group(1)) if m else (max_col + 1)
                    max_col = max(max_col, col_idx)
                    ctype = cell.attrib.get("t", "")
                    val = ""
                    if ctype == "s":
                        v_el = cell.find("main:v", XLSX_NS)
                        if v_el is not None and v_el.text is not None:
                            s_idx = int(v_el.text)
                            if 0 <= s_idx < len(shared_strings):
                                val = shared_strings[s_idx]
                    elif ctype == "inlineStr":
                        parts = [t.text or "" for t in cell.findall(".//main:t", XLSX_NS)]
                        val = "".join(parts)
                    elif ctype == "b":
                        v_el = cell.find("main:v", XLSX_NS)
                        val = "true" if (v_el is not None and v_el.text == "1") else "false"
                    else:
                        v_el = cell.find("main:v", XLSX_NS)
                        if v_el is not None and v_el.text is not None:
                            val = v_el.text
                    row_vals[col_idx] = val
                if max_col >= 0:
                    rows.append([row_vals.get(i, "") for i in range(max_col + 1)])
            return rows

        comments_sheet = sheet_map.get("comments")
        if not comments_sheet:
            # Fallback to first available worksheet
            candidates = sorted(
                n for n in zf.namelist() if n.startswith("xl/worksheets/sheet") and n.endswith(".xml")
            )
            if not candidates:
                raise ValueError(f"No worksheets found in {path}")
            comments_sheet = candidates[0]

        raw_rows = parse_sheet(comments_sheet)
        records: list[dict[str, Any]] = []
        if raw_rows:
            headers = [h.strip() for h in raw_rows[0]]
            for r in raw_rows[1:]:
                if not any(cell.strip() for cell in r):
                    continue
                rec = {headers[i]: (r[i] if i < len(r) else "") for i in range(len(headers)) if headers[i]}
                records.append(rec)

        meta: dict[str, Any] = {}
        summary_sheet = sheet_map.get("summary")
        if summary_sheet and summary_sheet in zf.namelist():
            sum_rows = parse_sheet(summary_sheet)
            for r in sum_rows[1:]:
                if len(r) >= 2 and r[0].strip():
                    meta[r[0].strip()] = r[1].strip()

        return records, meta


def load_export(path: Path) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    ext = path.suffix.lower()
    if ext == ".xlsx":
        return read_xlsx_comments(path)
    if ext == ".csv":
        with path.open("r", encoding="utf-8-sig", newline="") as f:
            reader = csv.DictReader(f)
            return list(reader), {}
    if ext == ".json":
        with path.open("r", encoding="utf-8-sig") as f:
            data = json.load(f)
        if isinstance(data, dict):
            return list(data.get("comments", [])), dict(data.get("metadata", {}))
        if isinstance(data, list):
            return data, {}
        raise ValueError("Unsupported JSON root structure; expected object or array.")
    if ext == ".jsonl":
        records: list[dict[str, Any]] = []
        with path.open("r", encoding="utf-8-sig") as f:
            for line in f:
                line = line.strip()
                if line:
                    records.append(json.loads(line))
        return records, {}
    raise ValueError(f"Unsupported file extension {ext!r} (supported: .xlsx, .csv, .json, .jsonl)")


def normalize_comment(raw: dict[str, Any], idx: int) -> dict[str, Any]:
    cid = str(raw.get("id") or "").strip() or f"row_{idx + 1}"
    return {
        "id": cid,
        "parent_id": str(raw.get("parent_id") or "").strip(),
        "is_reply": parse_bool(raw.get("is_reply")),
        "username": str(raw.get("username") or "").strip(),
        "full_name": str(raw.get("full_name") or "").strip(),
        "user_id": str(raw.get("user_id") or "").strip(),
        "is_verified": parse_bool(raw.get("is_verified")),
        "text": str(raw.get("text") or "").strip(),
        "created_at": str(raw.get("created_at") or "").strip(),
        "created_at_timestamp": parse_int(raw.get("created_at_timestamp")),
        "like_count": parse_int(raw.get("like_count")),
        "reply_count": parse_int(raw.get("reply_count")),
        "post_shortcode": str(raw.get("post_shortcode") or "").strip(),
        "post_url": str(raw.get("post_url") or "").strip(),
    }


def has_meaningful_letters_or_digits(text: str) -> bool:
    for ch in text:
        cat = unicodedata.category(ch)
        if cat.startswith(("L", "N")):
            return True
    return False


def classify_noise(
    comment: dict[str, Any],
    brand_handle: str,
    user_text_counts: Counter[tuple[str, str]],
) -> tuple[bool, str]:
    text = comment["text"]
    uname = comment["username"].lower().lstrip("@")

    if brand_handle and uname == brand_handle:
        return True, "brand_account"
    if not text:
        return True, "empty"

    for pat in SPAM_PATTERNS:
        if pat.search(text):
            return True, "spam_promo"

    # Check emoji/symbol-only
    if not has_meaningful_letters_or_digits(text):
        return True, "emoji_only"

    # Check @mention-only (e.g., "@friend1 @friend2 🔥")
    without_mentions = MENTION_RE.sub(" ", text).strip()
    if not has_meaningful_letters_or_digits(without_mentions):
        return True, "tag_only"

    # Duplicate copy-paste spam by the same user (>= 3 identical comments)
    norm_key = (uname, re.sub(r"\s+", " ", text.lower()).strip())
    if uname and user_text_counts[norm_key] >= 3:
        return True, "duplicate_spam"

    return False, ""


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Prepare IG Comments Scraper export for AI sentiment & ABSA analysis."
    )
    parser.add_argument("--input", required=True, help="Path to .xlsx, .csv, .json, or .jsonl export")
    parser.add_argument("--out-dir", required=True, help="Directory for prepared files and batches")
    parser.add_argument("--brand-handle", default="", help="Optional brand @username to separate brand replies")
    parser.add_argument("--batch-size", type=int, default=80, help="Substantive comments per batch (default: 80)")
    parser.add_argument(
        "--max-substantive",
        type=int,
        default=0,
        help="Optional cap for stratified sampling on huge scrapes (0 = analyze all)",
    )
    parser.add_argument("--seed", type=int, default=42, help="Random seed for stratified sampling")
    parser.add_argument("--anonymize", action="store_true", help="Replace usernames/full_names with pseudonyms")
    args = parser.parse_args()

    input_path = Path(args.input).expanduser().resolve()
    out_dir = Path(args.out_dir).expanduser().resolve()
    batches_dir = out_dir / "batches"
    batches_dir.mkdir(parents=True, exist_ok=True)

    raw_records, source_meta = load_export(input_path)
    comments = [normalize_comment(r, i) for i, r in enumerate(raw_records)]

    brand_handle = args.brand_handle.strip().lower().lstrip("@")

    # Optional anonymization (before writing any output)
    anon_map: dict[str, str] = {}
    if args.anonymize:
        counter = 1
        for c in comments:
            orig = c["username"]
            if orig.lower().lstrip("@") == brand_handle and brand_handle:
                c["username"] = "brand_account"
                c["full_name"] = "Brand Account"
                continue
            if orig not in anon_map:
                anon_map[orig] = f"user_{counter:04d}"
                counter += 1
            c["username"] = anon_map[orig]
            c["full_name"] = ""
            c["user_id"] = ""

    # Count duplicates per (user, normalized_text)
    user_text_counts: Counter[tuple[str, str]] = Counter()
    for c in comments:
        uname = c["username"].lower().lstrip("@")
        norm = re.sub(r"\s+", " ", c["text"].lower()).strip()
        if uname and norm:
            user_text_counts[(uname, norm)] += 1

    # Index by id and detect brand replies on parent comments
    by_id: dict[str, dict[str, Any]] = {c["id"]: c for c in comments}
    parents_with_brand_reply: set[str] = set()
    if brand_handle:
        effective_brand = "brand_account" if args.anonymize else brand_handle
        for c in comments:
            if c["is_reply"] and c["parent_id"] and c["username"].lower().lstrip("@") == effective_brand:
                parents_with_brand_reply.add(c["parent_id"])

    noise_counts: Counter[str] = Counter()
    hashtag_counts: Counter[str] = Counter()
    mention_counts: Counter[str] = Counter()
    substantive: list[dict[str, Any]] = []
    question_candidates: list[dict[str, Any]] = []

    effective_brand_handle = "brand_account" if (args.anonymize and brand_handle) else brand_handle

    for c in comments:
        is_noise, noise_reason = classify_noise(c, effective_brand_handle, user_text_counts)
        c["is_noise"] = is_noise
        c["noise_reason"] = noise_reason
        c["is_brand_reply"] = noise_reason == "brand_account"
        c["has_brand_reply"] = c["id"] in parents_with_brand_reply

        parent = by_id.get(c["parent_id"]) if (c["is_reply"] and c["parent_id"]) else None
        c["parent_username"] = parent["username"] if parent else ""
        c["parent_text"] = (parent["text"][:280] + "…") if (parent and len(parent["text"]) > 280) else (parent["text"] if parent else "")

        if is_noise:
            noise_counts[noise_reason] += 1
        else:
            substantive.append(c)
            if QUESTION_KEYWORDS.search(c["text"]):
                question_candidates.append(c)

        for tag in HASHTAG_RE.findall(c["text"]):
            hashtag_counts[f"#{tag.lower()}"] += 1
        for m in MENTION_RE.findall(c["text"]):
            mention_counts[f"@{m.lower()}"] += 1

    # Optional stratified sampling for very large scrapes
    sampled = False
    target_comments = substantive
    if args.max_substantive > 0 and len(substantive) > args.max_substantive:
        sampled = True
        budget = args.max_substantive
        selected_ids: set[str] = set()
        selected: list[dict[str, Any]] = []

        # 1. All verified substantive comments (up to 30% of budget)
        verified_cap = max(1, int(budget * 0.3))
        for c in sorted(
            [x for x in substantive if x["is_verified"]],
            key=lambda x: x["like_count"],
            reverse=True,
        )[:verified_cap]:
            selected.append(c)
            selected_ids.add(c["id"])

        # 2. Top-liked substantive comments (up to 40% of remaining budget)
        top_cap = max(1, int((budget - len(selected)) * 0.4))
        for c in sorted(substantive, key=lambda x: x["like_count"], reverse=True):
            if len(selected) >= len(selected_ids) + 0 and top_cap <= 0:
                break
            if c["id"] not in selected_ids:
                selected.append(c)
                selected_ids.add(c["id"])
                top_cap -= 1
                if top_cap <= 0:
                    break

        # 3. Seeded random sample for the rest
        remaining_pool = [c for c in substantive if c["id"] not in selected_ids]
        rng = random.Random(args.seed)
        need = max(0, budget - len(selected))
        if need > 0 and remaining_pool:
            selected.extend(rng.sample(remaining_pool, min(need, len(remaining_pool))))
        target_comments = selected

    # Mark which comments are included in the analysis target set
    target_ids = {c["id"] for c in target_comments}
    for c in comments:
        c["in_analysis_set"] = c["id"] in target_ids

    # Write normalized_comments.jsonl
    norm_path = out_dir / "normalized_comments.jsonl"
    with norm_path.open("w", encoding="utf-8") as f:
        for c in comments:
            f.write(json.dumps(c, ensure_ascii=False) + "\n")

    # Sort target comments by like_count desc so Pass 1 aspect discovery sees highest-signal comments first
    ordered_targets = sorted(target_comments, key=lambda x: (-x["like_count"], x["created_at_timestamp"]))

    # Clear old batch files if re-running
    for old in batches_dir.glob("batch_*.jsonl"):
        old.unlink()

    batch_size = max(1, args.batch_size)
    batch_files: list[str] = []
    for i in range(0, len(ordered_targets), batch_size):
        chunk = ordered_targets[i : i + batch_size]
        bpath = batches_dir / f"batch_{(i // batch_size) + 1:03d}.jsonl"
        with bpath.open("w", encoding="utf-8") as f:
            for c in chunk:
                item = {
                    "id": c["id"],
                    "username": c["username"],
                    "is_verified": c["is_verified"],
                    "is_reply": c["is_reply"],
                    "like_count": c["like_count"],
                    "reply_count": c["reply_count"],
                    "text": c["text"],
                }
                if c["parent_text"]:
                    item["parent_username"] = c["parent_username"]
                    item["parent_text"] = c["parent_text"]
                f.write(json.dumps(item, ensure_ascii=False) + "\n")
        batch_files.append(str(bpath))

    top_liked = [
        {
            "id": c["id"],
            "username": c["username"],
            "is_verified": c["is_verified"],
            "like_count": c["like_count"],
            "text": c["text"],
        }
        for c in sorted(substantive, key=lambda x: x["like_count"], reverse=True)[:15]
    ]

    summary = {
        "input_file": str(input_path),
        "source_metadata": source_meta,
        "brand_handle": brand_handle,
        "anonymized": args.anonymize,
        "total_comments": len(comments),
        "substantive_count": len(substantive),
        "noise_count": sum(noise_counts.values()),
        "noise_breakdown": dict(noise_counts),
        "sampled": sampled,
        "analysis_target_count": len(ordered_targets),
        "verified_substantive_count": sum(1 for c in substantive if c["is_verified"]),
        "reply_substantive_count": sum(1 for c in substantive if c["is_reply"]),
        "question_candidate_count": len(question_candidates),
        "top_hashtags": hashtag_counts.most_common(10),
        "top_mentions": mention_counts.most_common(10),
        "top_liked_preview": top_liked,
        "batch_count": len(batch_files),
        "batch_files": batch_files,
    }

    summary_path = out_dir / "prep_summary.json"
    summary_path.write_text(json.dumps(summary, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    print(
        f"Prepared {len(comments)} comments -> {len(substantive)} substantive, "
        f"{sum(noise_counts.values())} noise, {len(batch_files)} batch(es) in {out_dir}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
