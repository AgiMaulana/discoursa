#!/usr/bin/env python3
"""Unit tests for prepare_comments.py and aggregate_analysis.py."""

from __future__ import annotations

import csv
import json
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path


SCRIPTS_DIR = Path(__file__).resolve().parent
PREPARE_SCRIPT = SCRIPTS_DIR / "prepare_comments.py"
AGGREGATE_SCRIPT = SCRIPTS_DIR / "aggregate_analysis.py"


SAMPLE_COMMENTS = [
    {
        "id": "101",
        "parent_id": "",
        "is_reply": False,
        "username": "alice_creator",
        "full_name": "Alice Creator",
        "user_id": "u1",
        "is_verified": True,
        "text": "Love the new packaging design, but $85 feels a bit steep tbh",
        "created_at": "2026-12-20T10:00:00Z",
        "created_at_timestamp": 1797760800,
        "like_count": 99,
        "reply_count": 2,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "102",
        "parent_id": "101",
        "is_reply": True,
        "username": "bob_fan",
        "full_name": "Bob",
        "user_id": "u2",
        "is_verified": False,
        "text": "Same!! Way too pricey",
        "created_at": "2026-12-20T10:05:00Z",
        "created_at_timestamp": 1797761100,
        "like_count": 9,
        "reply_count": 0,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "103",
        "parent_id": "",
        "is_reply": False,
        "username": "carol_shopper",
        "full_name": "Carol",
        "user_id": "u3",
        "is_verified": False,
        "text": "Wait is this available online or in-store only? Confused 😅",
        "created_at": "2026-12-20T10:10:00Z",
        "created_at_timestamp": 1797761400,
        "like_count": 19,
        "reply_count": 1,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "104",
        "parent_id": "103",
        "is_reply": True,
        "username": "mybrand",
        "full_name": "My Brand Official",
        "user_id": "ubrand",
        "is_verified": True,
        "text": "Hi Carol! Available both online and in flagship stores.",
        "created_at": "2026-12-20T10:12:00Z",
        "created_at_timestamp": 1797761520,
        "like_count": 5,
        "reply_count": 0,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "105",
        "parent_id": "",
        "is_reply": False,
        "username": "emoji_user",
        "full_name": "Emoji",
        "user_id": "u5",
        "is_verified": False,
        "text": "🔥🔥🔥❤️❤️",
        "created_at": "2026-12-20T10:15:00Z",
        "created_at_timestamp": 1797761700,
        "like_count": 0,
        "reply_count": 0,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "106",
        "parent_id": "",
        "is_reply": False,
        "username": "tagger_user",
        "full_name": "Tagger",
        "user_id": "u6",
        "is_verified": False,
        "text": "@friend_one @friend_two 😍",
        "created_at": "2026-12-20T10:16:00Z",
        "created_at_timestamp": 1797761760,
        "like_count": 0,
        "reply_count": 0,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
    {
        "id": "107",
        "parent_id": "",
        "is_reply": False,
        "username": "spam_bot",
        "full_name": "Promo Bot",
        "user_id": "u7",
        "is_verified": False,
        "text": "DM it on @promo_hub_99 for shoutout!",
        "created_at": "2026-12-20T10:17:00Z",
        "created_at_timestamp": 1797761820,
        "like_count": 0,
        "reply_count": 0,
        "post_shortcode": "ABC123",
        "post_url": "https://www.instagram.com/p/ABC123/",
    },
]


def write_minimal_xlsx(path: Path, comments: list[dict]) -> None:
    """Create a minimal valid .xlsx matching IG Comments Scraper's Comments + Summary sheets."""
    headers = [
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
    ]

    def xml_escape(s: str) -> str:
        return (
            s.replace("&", "&amp;")
            .replace("<", "&lt;")
            .replace(">", "&gt;")
            .replace('"', "&quot;")
        )

    def col_name(idx: int) -> str:
        return chr(ord("A") + idx)

    row_xmls = []
    # Header row
    cells = [
        f'<c r="{col_name(i)}1" t="inlineStr"><is><t>{xml_escape(h)}</t></is></c>'
        for i, h in enumerate(headers)
    ]
    row_xmls.append(f'<row r="1">{"".join(cells)}</row>')

    for r_idx, c in enumerate(comments, start=2):
        cells = []
        for col_i, h in enumerate(headers):
            ref = f"{col_name(col_i)}{r_idx}"
            val = c[h]
            if isinstance(val, bool):
                cells.append(f'<c r="{ref}" t="b"><v>{1 if val else 0}</v></c>')
            elif isinstance(val, int):
                cells.append(f'<c r="{ref}"><v>{val}</v></c>')
            else:
                cells.append(f'<c r="{ref}" t="inlineStr"><is><t>{xml_escape(str(val))}</t></is></c>')
        row_xmls.append(f'<row r="{r_idx}">{"".join(cells)}</row>')

    sheet1 = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        f'<sheetData>{"".join(row_xmls)}</sheetData>'
        "</worksheet>"
    )
    sheet2 = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">'
        "<sheetData>"
        '<row r="1"><c r="A1" t="inlineStr"><is><t>Metric</t></is></c><c r="B1" t="inlineStr"><is><t>Value</t></is></c></row>'
        '<row r="2"><c r="A2" t="inlineStr"><is><t>shortcode</t></is></c><c r="B2" t="inlineStr"><is><t>ABC123</t></is></c></row>'
        "</sheetData>"
        "</worksheet>"
    )
    workbook = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" '
        'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">'
        "<sheets>"
        '<sheet name="Comments" sheetId="1" r:id="rId1"/>'
        '<sheet name="Summary" sheetId="2" r:id="rId2"/>'
        "</sheets>"
        "</workbook>"
    )
    rels = (
        '<?xml version="1.0" encoding="UTF-8"?>'
        '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>'
        '<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>'
        "</Relationships>"
    )

    with zipfile.ZipFile(path, "w") as zf:
        zf.writestr("xl/workbook.xml", workbook)
        zf.writestr("xl/_rels/workbook.xml.rels", rels)
        zf.writestr("xl/worksheets/sheet1.xml", sheet1)
        zf.writestr("xl/worksheets/sheet2.xml", sheet2)


class TestCommentInsightsScripts(unittest.TestCase):
    def _run_pipeline(self, input_path: Path, tmp_dir: Path, extra_args: list[str] | None = None) -> tuple[Path, Path]:
        prep_dir = tmp_dir / "prep"
        out_dir = tmp_dir / "out"
        cmd = [
            sys.executable,
            str(PREPARE_SCRIPT),
            "--input",
            str(input_path),
            "--out-dir",
            str(prep_dir),
            "--brand-handle",
            "@mybrand",
        ]
        if extra_args:
            cmd.extend(extra_args)
        res = subprocess.run(cmd, capture_output=True, text=True, check=True)
        self.assertIn("Prepared 7 comments", res.stdout)

        # Write mock AI annotations for the 3 substantive comments (101, 102, 103)
        annotations = [
            {
                "id": "101",
                "polarity": "mixed",
                "emotion": "disappointed",
                "secondary_emotion": "loved",
                "aspects": ["Design & Packaging", "Pricing & Value"],
                "driver": "Loves packaging design but thinks $85 price is too steep",
                "is_question": False,
                "is_risk_flag": False,
                "confidence": 0.92,
            },
            {
                "id": "102",
                "polarity": "negative",
                "emotion": "frustrated",
                "secondary_emotion": None,
                "aspects": ["Pricing & Value"],
                "driver": "Agrees with parent comment that price is too high",
                "is_question": False,
                "is_risk_flag": False,
                "confidence": 0.9,
            },
            {
                "id": "103",
                "polarity": "neutral",
                "emotion": "confused",
                "secondary_emotion": "curious_purchase_intent",
                "aspects": ["Availability & Stock"],
                "driver": "Unclear whether launch is online or in-store only",
                "is_question": True,
                "is_risk_flag": False,
                "confidence": 0.95,
            },
        ]
        ann_path = prep_dir / "annotations.jsonl"
        ann_path.write_text("\n".join(json.dumps(a) for a in annotations) + "\n", encoding="utf-8")

        subprocess.run(
            [
                sys.executable,
                str(AGGREGATE_SCRIPT),
                "--prep-dir",
                str(prep_dir),
                "--annotations",
                str(ann_path),
                "--out-dir",
                str(out_dir),
                "--strict",
            ],
            capture_output=True,
            text=True,
            check=True,
        )
        return prep_dir, out_dir

    def test_all_four_export_formats_and_metrics(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)

            # 1. JSON
            json_in = root / "sample.json"
            json_in.write_text(
                json.dumps({"metadata": {"shortcode": "ABC123"}, "comments": SAMPLE_COMMENTS}),
                encoding="utf-8",
            )
            # 2. JSONL
            jsonl_in = root / "sample.jsonl"
            jsonl_in.write_text("\n".join(json.dumps(c) for c in SAMPLE_COMMENTS) + "\n", encoding="utf-8")
            # 3. CSV (UTF-8 BOM)
            csv_in = root / "sample.csv"
            with csv_in.open("w", encoding="utf-8-sig", newline="") as f:
                w = csv.DictWriter(f, fieldnames=list(SAMPLE_COMMENTS[0].keys()))
                w.writeheader()
                w.writerows(SAMPLE_COMMENTS)
            # 4. XLSX
            xlsx_in = root / "sample.xlsx"
            write_minimal_xlsx(xlsx_in, SAMPLE_COMMENTS)

            for fmt_name, path in [("json", json_in), ("jsonl", jsonl_in), ("csv", csv_in), ("xlsx", xlsx_in)]:
                with self.subTest(format=fmt_name):
                    prep_dir, out_dir = self._run_pipeline(path, root / f"run_{fmt_name}")

                    prep = json.loads((prep_dir / "prep_summary.json").read_text(encoding="utf-8"))
                    self.assertEqual(prep["substantive_count"], 3)
                    self.assertEqual(prep["noise_count"], 4)
                    self.assertEqual(prep["noise_breakdown"]["brand_account"], 1)
                    self.assertEqual(prep["noise_breakdown"]["emoji_only"], 1)
                    self.assertEqual(prep["noise_breakdown"]["tag_only"], 1)
                    self.assertEqual(prep["noise_breakdown"]["spam_promo"], 1)

                    # Verify reply 102 got parent_text from 101
                    batch_lines = [
                        json.loads(line)
                        for line in (prep_dir / "batches" / "batch_001.jsonl").read_text(encoding="utf-8").splitlines()
                    ]
                    reply_item = next(x for x in batch_lines if x["id"] == "102")
                    self.assertIn("packaging design", reply_item["parent_text"])

                    # Verify exact weighted math:
                    # 101: weight = 100 (mixed), 102: weight = 10 (negative), 103: weight = 20 (neutral) -> total = 130
                    stats = json.loads((out_dir / "summary_stats.json").read_text(encoding="utf-8"))
                    self.assertEqual(stats["dataset"]["analyzed_count"], 3)
                    self.assertEqual(stats["dataset"]["total_like_weight"], 130)
                    pol_map = {p["polarity"]: p for p in stats["polarity_breakdown"]}
                    self.assertEqual(pol_map["mixed"]["weighted_score"], 100)
                    self.assertEqual(pol_map["negative"]["weighted_score"], 10)
                    self.assertEqual(pol_map["neutral"]["weighted_score"], 20)

                    # Verify question 103 marked as has_brand_reply=True
                    q103 = stats["unanswered_questions_top20"][0]
                    self.assertEqual(q103["id"], "103")
                    self.assertTrue(q103["has_brand_reply"])

                    # Verify enriched CSV has all 7 rows and UTF-8 BOM
                    raw_bytes = (out_dir / "enriched_comments.csv").read_bytes()
                    self.assertTrue(raw_bytes.startswith(b"\xef\xbb\xbf"))
                    with (out_dir / "enriched_comments.csv").open("r", encoding="utf-8-sig") as f:
                        rows = list(csv.DictReader(f))
                    self.assertEqual(len(rows), 7)

                    # Verify report draft exists and includes verbatim quote
                    draft = (out_dir / "report_draft.md").read_text(encoding="utf-8")
                    self.assertIn("Pricing & Value", draft)
                    self.assertIn("@alice_creator", draft)

    def test_anonymize_flag(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            jsonl_in = root / "sample.jsonl"
            jsonl_in.write_text("\n".join(json.dumps(c) for c in SAMPLE_COMMENTS) + "\n", encoding="utf-8")
            _, out_dir = self._run_pipeline(jsonl_in, root / "anon", extra_args=["--anonymize"])
            draft = (out_dir / "report_draft.md").read_text(encoding="utf-8")
            self.assertNotIn("alice_creator", draft)
            self.assertIn("user_0001", draft)


if __name__ == "__main__":
    unittest.main()
