#!/usr/bin/env python3
"""Sample Graphik items from XML export and classify them with the Gemini Decisions API."""

from __future__ import annotations

import argparse
import base64
import concurrent.futures
import html
import json
import mimetypes
import os
import random
import re
import shutil
import sys
import threading
import time
import xml.etree.ElementTree as ET
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from google import genai

from build_viewer import build_viewer

SCRIPT_DIR = Path(__file__).resolve().parent
DEFAULT_IMPORT_DIR = SCRIPT_DIR / "import"
DEFAULT_RESULTS_DIR = SCRIPT_DIR / "results"
DEFAULT_ENV_FILE = SCRIPT_DIR / ".env"

MODEL_NAME = "gemini-decision-1"

TECHNIQUES: list[tuple[str, str, str]] = [
    (
        "ist_kupferstich",
        "Kupferstich",
        "Tiefdruck von einer Kupferplatte (inkl. Kupferstich, Radierung, Punktierstich, Aquatinta auf Kupfer): "
        "charakteristische gestochene oder geätzte Linienführung, Kreuzschraffuren, ggf. Plattenrand; "
        "typisch für Musenalmanache ca. 1770–1835; häufig Hinweise wie 'sculp.', 'sc.', 'fec.', 'gest.', 'Mit Kupfern'.",
    ),
    (
        "ist_stahlstich",
        "Stahlstich",
        "Tiefdruck von einer Stahlplatte: extrem feine, dichte, sehr gleichmäßige Linien- und Parallelschraffuren, "
        "hohe Detail- und Tonschärfe, silbrig-feine Grauwertabstufung; typisch ab ca. 1825–1860; "
        "häufig Hinweise wie 'Stahlstich', 'Stahlst.', 'steel engraving'.",
    ),
    (
        "ist_lithographie",
        "Lithographie",
        "Flachdruck vom Stein (Steindruck): körnige Kreide-, Stift- oder Federstruktur ohne eingetiefte "
        "Stich-Schraffuren, weiche Tonübergänge, flächige Grautöne; typisch ab ca. 1815–1860; "
        "häufig Hinweise wie 'lith.', 'Lith.', 'Steindruck', 'gedr. v.' (Steindruckerei).",
    ),
    (
        "ist_zeichnung",
        "Zeichnung",
        "Originalzeichnung (Bleistift, Feder, Tusche, Kohle, Rötel, Sepia) – handgezeichnetes Einzelstück "
        "ohne typische Druckgraphik-Merkmale (kein Kupferstich, Stahlstich oder Steindruck).",
    ),
    (
        "ist_malerei",
        "Malerei",
        "Malerei (Öl, Aquarell, Gouache, Tempera, Miniaturmalerei) – malerischer Farbauftrag mit Pinsel, "
        "flächige Farbschichten, kein grafischer Linien- oder Steindruck (nicht bloß leicht handkolorierter Stich).",
    ),
]


def build_questions() -> dict[str, Any]:
    choice_criteria = {label: desc for _, label, desc in TECHNIQUES}
    choice_criteria["Sonstiges"] = (
        "Andere Technik (z. B. Holzschnitt, Holzstich/Xylographie, Fotografie, reiner Buchdruck/Zierleiste, "
        "reine Textseite ohne Bild) oder nicht eindeutig einer der fünf Techniken zuordenbar."
    )

    questions: dict[str, Any] = {
        "technik_choice": {
            "type": "choice",
            "instructions": (
                "Bestimme die primäre künstlerische bzw. druckgrafische Technik der abgebildeten Graphik "
                "aus einem historischen deutschsprachigen Musenalmanach (ca. 1770–1860). "
                "Berücksichtige sowohl die visuellen Merkmale im Scan (Linienführung, Schraffur, Körnung, "
                "Plattenrand, Farbauftrag) als auch die bibliographischen Metadaten (Erscheinungsjahr, "
                "Verantwortlichkeitsangabe wie 'sculp.'/'lith.'/'Stahlst.', Almanach-Titel, Anmerkungen, Beteiligte)."
            ),
            "criteria": choice_criteria,
        }
    }

    for q_id, label, desc in TECHNIQUES:
        questions[q_id] = {
            "type": "noul",
            "instructions": (
                f"Handelt es sich bei der abgebildeten Graphik (unter Berücksichtigung von Scan und "
                f"bibliographischen Metadaten) um die Technik '{label}'? "
                f"Definition: {desc}"
            ),
            "criteria": {
                "true_description": f"Die Graphik ist eindeutig oder überwiegend ein(e) {label}.",
                "false_description": f"Die Graphik ist kein(e) {label}, sondern eine andere Technik oder nicht erkennbar.",
            },
        }

    return questions


def load_api_key(env_path: Path) -> str:
    if env_path.is_file():
        raw_lines = [
            line.strip()
            for line in env_path.read_text(encoding="utf-8").splitlines()
            if line.strip() and not line.strip().startswith("#")
        ]
        for line in raw_lines:
            if "=" in line:
                key, val = line.split("=", 1)
                key = key.strip()
                val = val.strip().strip('"').strip("'")
                if key in ("GEMINI_API_KEY", "GOOGLE_API_KEY") and val:
                    os.environ.setdefault(key, val)
        if not (os.environ.get("GEMINI_API_KEY") or os.environ.get("GOOGLE_API_KEY")):
            if len(raw_lines) == 1 and "=" not in raw_lines[0]:
                os.environ["GEMINI_API_KEY"] = raw_lines[0].strip('"').strip("'")
    api_key = os.environ.get("GEMINI_API_KEY") or os.environ.get("GOOGLE_API_KEY")
    if not api_key:
        raise SystemExit(
            f"Missing GEMINI_API_KEY. Set it in {env_path} or the environment."
        )
    return api_key


def detect_import_dirs(import_root: Path) -> tuple[Path, Path]:
    data_dirs = sorted(import_root.glob("*MUSENALM-DATA*"))
    files_dirs = sorted(import_root.glob("*MUSENALM-FILES*"))
    if not data_dirs:
        raise SystemExit(f"No *MUSENALM-DATA* directory found under {import_root}")
    if not files_dirs:
        raise SystemExit(f"No *MUSENALM-FILES* directory found under {import_root}")
    return data_dirs[-1], files_dirs[-1]


def safe_json_list(raw: str | None) -> list[str]:
    if not raw:
        return []
    try:
        parsed = json.loads(raw)
        if isinstance(parsed, list):
            return [str(x) for x in parsed]
    except Exception:
        pass
    return []


def load_graphik_candidates(data_dir: Path, files_dir: Path) -> list[dict[str, Any]]:
    contents_xml = data_dir / "contents.xml"
    contents_files_root = files_dir / "contents"
    candidates: list[dict[str, Any]] = []

    fields_to_keep = (
        "id",
        "musenalm_id",
        "entries",
        "year",
        "numbering",
        "preferred_title",
        "title_statement",
        "subtitle_statement",
        "responsibility_statement",
        "annotation",
        "extent",
        "dimensions",
        "publication_statement",
        "place_statement",
        "musenalm_type",
        "content_type",
        "scans",
    )

    for _, elem in ET.iterparse(contents_xml, events=("end",)):
        if elem.tag != "row":
            continue
        mtypes = safe_json_list(elem.findtext("musenalm_type"))
        if "Graphik" in mtypes:
            scans = safe_json_list(elem.findtext("scans"))
            row_id = elem.findtext("id") or ""
            existing_scans: list[Path] = []
            for s in scans:
                p = contents_files_root / row_id / s
                if p.is_file():
                    existing_scans.append(p)
            if existing_scans:
                row = {f: (elem.findtext(f) or "") for f in fields_to_keep}
                row["musenalm_type_list"] = mtypes
                row["scan_paths"] = existing_scans
                candidates.append(row)
        elem.clear()

    return candidates


def enrich_metadata(
    sampled: list[dict[str, Any]], data_dir: Path
) -> tuple[dict[str, dict[str, Any]], dict[str, list[dict[str, Any]]]]:
    entry_ids = {r["entries"] for r in sampled if r.get("entries")}
    content_ids = {r["id"] for r in sampled}

    entries_by_id: dict[str, dict[str, Any]] = {}
    entries_xml = data_dir / "entries.xml"
    if entries_xml.is_file() and entry_ids:
        entry_fields = (
            "id",
            "musenalm_id",
            "preferred_title",
            "title_statement",
            "responsibility_statement",
            "year",
            "place_statement",
            "extent",
            "annotation",
        )
        for _, elem in ET.iterparse(entries_xml, events=("end",)):
            if elem.tag != "row":
                continue
            eid = elem.findtext("id") or ""
            if eid in entry_ids:
                entries_by_id[eid] = {f: (elem.findtext(f) or "") for f in entry_fields}
            elem.clear()

    rels_by_content: dict[str, list[dict[str, Any]]] = {}
    agent_ids: set[str] = set()
    rel_xml = data_dir / "R_contents_agents.xml"
    if rel_xml.is_file() and content_ids:
        for _, elem in ET.iterparse(rel_xml, events=("end",)):
            if elem.tag != "row":
                continue
            cid = elem.findtext("contents") or ""
            if cid in content_ids:
                aid = elem.findtext("agents") or ""
                if aid:
                    agent_ids.add(aid)
                rels_by_content.setdefault(cid, []).append(
                    {
                        "agent_id": aid,
                        "role": elem.findtext("type") or "",
                        "conjecture": elem.findtext("conjecture") == "true",
                        "uncertain": elem.findtext("uncertain") == "true",
                    }
                )
            elem.clear()

    agents_by_id: dict[str, dict[str, Any]] = {}
    agents_xml = data_dir / "agents.xml"
    if agents_xml.is_file() and agent_ids:
        for _, elem in ET.iterparse(agents_xml, events=("end",)):
            if elem.tag != "row":
                continue
            aid = elem.findtext("id") or ""
            if aid in agent_ids:
                agents_by_id[aid] = {
                    "id": aid,
                    "name": elem.findtext("name") or "",
                    "biographical_data": elem.findtext("biographical_data") or "",
                    "profession": elem.findtext("profession") or "",
                }
            elem.clear()

    agents_by_content: dict[str, list[dict[str, Any]]] = {}
    for cid, rels in rels_by_content.items():
        enriched: list[dict[str, Any]] = []
        for rel in rels:
            ag = agents_by_id.get(rel["agent_id"], {})
            enriched.append(
                {
                    "agent_id": rel["agent_id"],
                    "name": ag.get("name", ""),
                    "role": rel["role"],
                    "profession": ag.get("profession", ""),
                    "biographical_data": ag.get("biographical_data", ""),
                    "conjecture": rel["conjecture"],
                    "uncertain": rel["uncertain"],
                }
            )
        agents_by_content[cid] = enriched

    return entries_by_id, agents_by_content


def clean_text(val: str | None) -> str:
    if not val:
        return ""
    text = html.unescape(val)
    text = re.sub(r"<[^>]+>", " ", text)
    return re.sub(r"\s+", " ", text).strip()


def format_metadata_text(
    content: dict[str, Any], entry: dict[str, Any], agents: list[dict[str, Any]]
) -> str:
    lines: list[str] = ["Metadaten zum Graphik-Eintrag aus dem Musenalmanach-Katalog:"]
    pairs = [
        ("Musenalm-ID", content.get("musenalm_id")),
        ("Erscheinungsjahr", content.get("year") or entry.get("year")),
        ("Bevorzugter Titel", content.get("preferred_title")),
        ("Titelangabe", content.get("title_statement")),
        ("Untertitel", content.get("subtitle_statement")),
        ("Verantwortlichkeitsangabe", content.get("responsibility_statement")),
        ("Anmerkung", content.get("annotation")),
        ("Umfang", content.get("extent")),
        ("Maße", content.get("dimensions")),
        ("Ortsangabe", content.get("place_statement")),
        ("Verlags-/Erscheinungsangabe", content.get("publication_statement")),
        ("Almanach (Band)", entry.get("preferred_title")),
        ("Almanach-Titelblatt", entry.get("title_statement")),
        ("Almanach-Ort", entry.get("place_statement")),
        ("Almanach-Umfang", entry.get("extent")),
        ("Almanach-Anmerkung", entry.get("annotation")),
    ]
    seen_title = clean_text(content.get("preferred_title"))
    for label, raw_val in pairs:
        val = clean_text(raw_val)
        if not val:
            continue
        if label == "Titelangabe" and val == seen_title:
            continue
        lines.append(f"- {label}: {val}")

    if agents:
        agent_parts = []
        for a in agents:
            desc = a["name"] or a["agent_id"]
            details = [x for x in (a.get("role"), a.get("profession"), a.get("biographical_data")) if x]
            if details:
                desc += f" ({', '.join(details)})"
            agent_parts.append(desc)
        lines.append(f"- Beteiligte Personen/Institutionen: {'; '.join(agent_parts)}")

    return "\n".join(lines)


_THREAD_LOCAL = threading.local()


def get_client(api_key: str) -> genai.Client:
    client = getattr(_THREAD_LOCAL, "client", None)
    if client is None:
        client = genai.Client(api_key=api_key, http_options={"api_version": "v1beta"})
        _THREAD_LOCAL.client = client
    return client


def classify_one(
    idx: int,
    row: dict[str, Any],
    entry: dict[str, Any],
    agents: list[dict[str, Any]],
    images_dir: Path,
    questions: dict[str, Any],
    api_key: str,
    resolution: str,
) -> dict[str, Any]:
    content_id = row["id"]
    musenalm_id = row["musenalm_id"]
    scan_paths: list[Path] = row["scan_paths"]

    copied_images: list[dict[str, Any]] = []
    input_blocks: list[dict[str, Any]] = []

    metadata_text = format_metadata_text(row, entry, agents)
    input_blocks.append({"type": "text", "text": metadata_text})

    for scan_path in scan_paths:
        dest_name = f"{idx:04d}_id{musenalm_id}_{content_id}_{scan_path.name}"
        dest_path = images_dir / dest_name
        shutil.copy2(scan_path, dest_path)

        mime_type, _ = mimetypes.guess_type(scan_path.name)
        mime_type = mime_type or "image/jpeg"
        b64_data = base64.b64encode(scan_path.read_bytes()).decode("ascii")

        img_block: dict[str, Any] = {
            "type": "image",
            "data": b64_data,
            "mime_type": mime_type,
        }
        if resolution and resolution != "default":
            img_block["resolution"] = resolution
        input_blocks.append(img_block)

        copied_images.append(
            {
                "original_filename": scan_path.name,
                "copied_filename": dest_name,
                "relative_path": f"images/{dest_name}",
                "mime_type": mime_type,
                "size_bytes": scan_path.stat().st_size,
            }
        )

    client = get_client(api_key)
    t0 = time.perf_counter()
    decision_dump: dict[str, Any] | None = None
    error_msg: str | None = None

    try:
        response = client.decisions.create(
            model=MODEL_NAME,
            input=input_blocks,
            questions=questions,
        )
        decision_dump = response.model_dump(mode="json")
    except Exception as exc:
        error_msg = f"{type(exc).__name__}: {exc}"

    latency_ms = round((time.perf_counter() - t0) * 1000)

    clean_content = {
        k: v for k, v in row.items() if k not in ("scan_paths", "musenalm_type_list") and v
    }
    clean_entry = {k: v for k, v in entry.items() if v}

    return {
        "sample_index": idx,
        "content_id": content_id,
        "musenalm_id": musenalm_id,
        "images": copied_images,
        "metadata": {
            "content": clean_content,
            "entry": clean_entry,
            "agents": agents,
            "metadata_text": metadata_text,
        },
        "latency_ms": latency_ms,
        "decision_response": decision_dump,
        "error": error_msg,
    }


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Sample random Graphik scans and classify via Gemini Decisions API."
    )
    parser.add_argument("--sample-size", type=int, default=50, help="Number of random Graphik items")
    parser.add_argument(
        "--seed",
        type=int,
        default=None,
        help="Random seed for reproducible sampling (omit for fresh random seed)",
    )
    parser.add_argument(
        "--append",
        action="store_true",
        help="Append new unique random samples to existing results/results.json instead of overwriting",
    )
    parser.add_argument("--workers", type=int, default=8, help="Parallel API requests")
    parser.add_argument(
        "--resolution",
        default="high",
        choices=("default", "low", "medium", "high", "ultra_high"),
        help="Image resolution hint sent to Gemini Decisions",
    )
    parser.add_argument("--import-dir", type=Path, default=DEFAULT_IMPORT_DIR)
    parser.add_argument("--results-dir", type=Path, default=DEFAULT_RESULTS_DIR)
    parser.add_argument("--env-file", type=Path, default=DEFAULT_ENV_FILE)
    args = parser.parse_args()

    api_key = load_api_key(args.env_file)
    data_dir, files_dir = detect_import_dirs(args.import_dir)

    results_dir: Path = args.results_dir
    images_dir = results_dir / "images"
    results_json_path = results_dir / "results.json"

    existing_items: list[dict[str, Any]] = []
    existing_batches: list[dict[str, Any]] = []
    seen_ids: set[str] = set()
    start_index = 1

    if args.append and results_json_path.is_file():
        existing_data = json.loads(results_json_path.read_text(encoding="utf-8"))
        existing_items = existing_data.get("items", [])
        seen_ids = {item["content_id"] for item in existing_items if item.get("content_id")}
        if existing_items:
            start_index = max(int(item.get("sample_index", 0)) for item in existing_items) + 1
        prev_meta = existing_data.get("run_metadata", {})
        if isinstance(prev_meta.get("batches"), list):
            existing_batches = list(prev_meta["batches"])
        elif existing_items:
            existing_batches = [
                {
                    "generated_at": prev_meta.get("generated_at"),
                    "count": len(existing_items),
                    "seed": prev_meta.get("seed"),
                    "elapsed_seconds": prev_meta.get("elapsed_seconds"),
                }
            ]
        print(f"Append mode: keeping {len(existing_items)} existing items (next index #{start_index}).")

    print(f"Data dir : {data_dir}")
    print(f"Files dir: {files_dir}")
    print("Scanning contents.xml for Graphik items with existing scans...")

    all_candidates = load_graphik_candidates(data_dir, files_dir)
    candidates = [c for c in all_candidates if c["id"] not in seen_ids]
    print(
        f"Found {len(all_candidates)} Graphik items with scans "
        f"({len(candidates)} remaining after excluding {len(seen_ids)} existing)."
    )

    if len(candidates) < args.sample_size:
        raise SystemExit(
            f"Requested {args.sample_size} items, but only {len(candidates)} available."
        )

    seed = args.seed if args.seed is not None else random.SystemRandom().randint(1, 2**31 - 1)
    rng = random.Random(seed)
    sampled = rng.sample(candidates, args.sample_size)

    print(f"Selected {len(sampled)} new items (seed={seed}). Loading linked entry & agent metadata...")
    entries_by_id, agents_by_content = enrich_metadata(sampled, data_dir)

    if not args.append and images_dir.exists():
        shutil.rmtree(images_dir)
    images_dir.mkdir(parents=True, exist_ok=True)

    questions = build_questions()
    print(f"Calling Gemini Decisions API ({MODEL_NAME}) with {args.workers} workers...")

    new_results: list[dict[str, Any] | None] = [None] * len(sampled)
    t_start = time.perf_counter()

    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
        future_map = {}
        for offset, row in enumerate(sampled):
            sample_idx = start_index + offset
            entry = entries_by_id.get(row.get("entries", ""), {})
            agents = agents_by_content.get(row["id"], [])
            fut = pool.submit(
                classify_one,
                sample_idx,
                row,
                entry,
                agents,
                images_dir,
                questions,
                api_key,
                args.resolution,
            )
            future_map[fut] = offset

        completed = 0
        for fut in concurrent.futures.as_completed(future_map):
            pos = future_map[fut]
            item_result = fut.result()
            new_results[pos] = item_result
            completed += 1
            if item_result["error"]:
                status = f"ERROR: {item_result['error'][:80]}"
            else:
                ch = item_result["decision_response"]["answers"]["technik_choice"]
                status = f"{ch['choice']} ({ch['confidence'] * 100:.1f}%)"
            print(
                f"[{completed:04d}/{len(sampled)}] #{item_result['sample_index']:04d} "
                f"musenalm_id={item_result['musenalm_id']} -> {status} ({item_result['latency_ms']} ms)",
                flush=True,
            )

    total_s = round(time.perf_counter() - t_start, 2)
    final_new_items = [r for r in new_results if r is not None]
    final_items = existing_items + final_new_items

    now_iso = datetime.now(timezone.utc).isoformat()
    batches = existing_batches + [
        {
            "generated_at": now_iso,
            "count": len(final_new_items),
            "seed": seed,
            "elapsed_seconds": total_s,
        }
    ]

    output_payload = {
        "run_metadata": {
            "generated_at": now_iso,
            "model": MODEL_NAME,
            "api_version": "v1beta",
            "sample_size": len(final_items),
            "total_graphik_candidates": len(all_candidates),
            "seed": seed,
            "batches": batches,
            "resolution": args.resolution,
            "elapsed_seconds": total_s,
            "import_data_dir": data_dir.name,
            "import_files_dir": files_dir.name,
            "questions": questions,
        },
        "items": final_items,
    }

    results_json_path.write_text(
        json.dumps(output_payload, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )

    build_viewer(results_dir)

    new_errors = sum(1 for item in final_new_items if item["error"])
    total_counts: dict[str, int] = {}
    for item in final_items:
        if item["error"]:
            total_counts["ERROR"] = total_counts.get("ERROR", 0) + 1
        else:
            ch = item["decision_response"]["answers"]["technik_choice"]["choice"]
            total_counts[ch] = total_counts.get(ch, 0) + 1

    print(f"\nDone in {total_s}s. New batch errors: {new_errors}/{len(final_new_items)} (total items: {len(final_items)})")
    print("Combined choice distribution:", json.dumps(total_counts, ensure_ascii=False))
    print(f"Results JSON : {results_json_path}")
    print(f"Review page  : {results_dir / 'index.html'}")
    if new_errors:
        sys.exit(1)


if __name__ == "__main__":
    main()
