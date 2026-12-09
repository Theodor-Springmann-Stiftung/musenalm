#!/usr/bin/env python3
"""Run Gemini Decisions API enrichment across ALL graphic contents and Künstler:in relations.

Resumable JSONL streaming output: writes each completed item to results_full/results.jsonl
immediately so interrupted runs can resume seamlessly without re-querying completed items.
"""

from __future__ import annotations

import argparse
import base64
import concurrent.futures
import json
import mimetypes
import sys
import threading
import time
import xml.etree.ElementTree as ET
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from classify_roles_and_media import (
    DEFAULT_ABBREVS_FILE,
    DEFAULT_ENV_FILE,
    DEFAULT_IMPORT_DIR,
    MODEL_NAME,
    SCRIPT_DIR,
    build_questions_for_item,
    clean_text,
    derive_agent_evaluations,
    detect_import_dirs,
    format_abbrevs_summary,
    format_metadata_text,
    get_client,
    load_api_key,
    safe_json_list,
)

DEFAULT_FULL_RESULTS_DIR = SCRIPT_DIR / "results_full"


def is_graphic_type(cat: str) -> bool:
    return cat == "Graphik" or cat.startswith("graph.")


def load_all_graphic_corpus(
    data_dir: Path, files_dir: Path
) -> tuple[
    list[dict[str, Any]],
    dict[str, dict[str, Any]],
    dict[str, list[dict[str, Any]]],
]:
    """Load all graphic contents (and any contents with Künstler:in relations), plus all linked entries & agents."""
    # 1. R_contents_agents.xml
    all_rels_by_content: dict[str, list[dict[str, Any]]] = {}
    kuenstler_cids: set[str] = set()
    for _, elem in ET.iterparse(data_dir / "R_contents_agents.xml", events=("end",)):
        if elem.tag != "row":
            continue
        cid = elem.findtext("contents") or ""
        rtype = elem.findtext("type") or ""
        all_rels_by_content.setdefault(cid, []).append(
            {
                "relation_id": elem.findtext("id") or "",
                "agent_id": elem.findtext("agents") or "",
                "role": rtype,
                "conjecture": elem.findtext("conjecture") == "true",
                "uncertain": elem.findtext("uncertain") == "true",
            }
        )
        if rtype == "Künstler:in":
            kuenstler_cids.add(cid)
        elem.clear()

    # 2. contents.xml
    contents_files_root = files_dir / "contents"
    fields_to_keep = (
        "id",
        "musenalm_id",
        "entries",
        "year",
        "numbering",
        "preferred_title",
        "title_statement",
        "subtitle_statement",
        "incipit_statement",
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

    items: list[dict[str, Any]] = []
    needed_entry_ids: set[str] = set()
    needed_agent_ids: set[str] = set()

    for _, elem in ET.iterparse(data_dir / "contents.xml", events=("end",)):
        if elem.tag != "row":
            continue
        cid = elem.findtext("id") or ""
        mtypes = safe_json_list(elem.findtext("musenalm_type"))
        if any(is_graphic_type(t) for t in mtypes) or cid in kuenstler_cids:
            row = {f: (elem.findtext(f) or "") for f in fields_to_keep}
            scans = safe_json_list(row["scans"])
            row["scan_paths"] = [
                contents_files_root / cid / s
                for s in scans
                if (contents_files_root / cid / s).is_file()
            ]
            items.append(row)
            if row["entries"]:
                needed_entry_ids.add(row["entries"])
            for rel in all_rels_by_content.get(cid, []):
                if rel["agent_id"]:
                    needed_agent_ids.add(rel["agent_id"])
        elem.clear()

    # 3. entries.xml
    entries_by_id: dict[str, dict[str, Any]] = {}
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
    for _, elem in ET.iterparse(data_dir / "entries.xml", events=("end",)):
        if elem.tag != "row":
            continue
        eid = elem.findtext("id") or ""
        if eid in needed_entry_ids:
            entries_by_id[eid] = {f: (elem.findtext(f) or "") for f in entry_fields}
        elem.clear()

    # 4. agents.xml
    agents_by_id: dict[str, dict[str, Any]] = {}
    for _, elem in ET.iterparse(data_dir / "agents.xml", events=("end",)):
        if elem.tag != "row":
            continue
        aid = elem.findtext("id") or ""
        if aid in needed_agent_ids:
            agents_by_id[aid] = {
                "id": aid,
                "name": elem.findtext("name") or "",
                "biographical_data": elem.findtext("biographical_data") or "",
                "profession": elem.findtext("profession") or "",
            }
        elem.clear()

    enriched_agents_by_content: dict[str, list[dict[str, Any]]] = {}
    for row in items:
        cid = row["id"]
        enriched = []
        for rel in all_rels_by_content.get(cid, []):
            ag = agents_by_id.get(rel["agent_id"], {})
            enriched.append(
                {
                    "relation_id": rel["relation_id"],
                    "agent_id": rel["agent_id"],
                    "name": ag.get("name", ""),
                    "biographical_data": ag.get("biographical_data", ""),
                    "profession": ag.get("profession", ""),
                    "role": rel["role"],
                    "conjecture": rel["conjecture"],
                    "uncertain": rel["uncertain"],
                }
            )
        enriched_agents_by_content[cid] = enriched

    return items, entries_by_id, enriched_agents_by_content


def load_completed_ids(jsonl_path: Path) -> set[str]:
    completed: set[str] = set()
    if not jsonl_path.is_file():
        return completed
    with jsonl_path.open("r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            try:
                rec = json.loads(line)
            except Exception:
                continue
            if rec.get("content_id") and not rec.get("error") and rec.get("decision_response"):
                completed.add(rec["content_id"])
    return completed


def process_one(
    row: dict[str, Any],
    entry: dict[str, Any],
    all_agents: list[dict[str, Any]],
    files_dir: Path,
    abbrevs_summary: str,
    api_key: str,
    resolution: str,
    max_retries: int,
) -> dict[str, Any]:
    content_id = row["id"]
    musenalm_id = row["musenalm_id"]
    scan_paths: list[Path] = row["scan_paths"]
    kuenstler_agents = [a for a in all_agents if a.get("role") == "Künstler:in"]

    metadata_text = format_metadata_text(row, entry, all_agents)
    if not scan_paths:
        metadata_text += "\n- Hinweis: Kein Scan vorhanden – Bewertung ausschließlich anhand der Metadaten."

    input_blocks: list[dict[str, Any]] = [{"type": "text", "text": metadata_text}]
    scan_records: list[dict[str, Any]] = []

    for scan_path in scan_paths:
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

        scan_records.append(
            {
                "filename": scan_path.name,
                "relative_to_files_dir": str(scan_path.relative_to(files_dir)),
                "mime_type": mime_type,
                "size_bytes": scan_path.stat().st_size,
            }
        )

    questions = build_questions_for_item(kuenstler_agents, abbrevs_summary)
    client = get_client(api_key)

    t0 = time.perf_counter()
    decision_dump: dict[str, Any] | None = None
    error_msg: str | None = None
    image_blocked_fallback = False
    attempts = 0

    for attempt in range(max_retries + 1):
        attempts = attempt + 1
        try:
            response = client.decisions.create(
                model=MODEL_NAME,
                input=input_blocks,
                questions=questions,
            )
            decision_dump = response.model_dump(mode="json")
            error_msg = None
            break
        except Exception as exc:
            error_msg = f"{type(exc).__name__}: {exc}"
            if scan_records and "Input blocked" in error_msg and not image_blocked_fallback:
                image_blocked_fallback = True
                fallback_text = (
                    metadata_text
                    + "\n- Hinweis: Scan wurde durch Bildfilter blockiert – Bewertung ausschließlich anhand der Metadaten."
                )
                try:
                    response = client.decisions.create(
                        model=MODEL_NAME,
                        input=[{"type": "text", "text": fallback_text}],
                        questions=questions,
                    )
                    decision_dump = response.model_dump(mode="json")
                    error_msg = None
                    break
                except Exception as fb_exc:
                    error_msg = f"{type(fb_exc).__name__}: {fb_exc}"
                    break
            if attempt < max_retries:
                time.sleep(min(20.0, 2.0 * (2**attempt)))

    latency_ms = round((time.perf_counter() - t0) * 1000)

    agent_evaluations = (
        derive_agent_evaluations(kuenstler_agents, decision_dump.get("answers", {}))
        if decision_dump and kuenstler_agents
        else []
    )

    clean_content = {
        k: clean_text(v) if k in ("annotation", "title_statement", "preferred_title") else v
        for k, v in row.items()
        if k != "scan_paths" and v
    }
    clean_entry = {
        k: clean_text(v) if k in ("annotation", "title_statement", "preferred_title") else v
        for k, v in entry.items()
        if v
    }

    return {
        "content_id": content_id,
        "musenalm_id": musenalm_id,
        "has_scan": bool(scan_records),
        "image_blocked_fallback": image_blocked_fallback,
        "scans": scan_records,
        "metadata": {
            "content": clean_content,
            "entry": clean_entry,
            "agents": all_agents,
        },
        "media_choice": (
            decision_dump.get("answers", {}).get("media_choice", {}).get("choice")
            if decision_dump
            else None
        ),
        "media_confidence": (
            decision_dump.get("answers", {}).get("media_choice", {}).get("confidence")
            if decision_dump
            else None
        ),
        "agent_evaluations": agent_evaluations,
        "attempts": attempts,
        "latency_ms": latency_ms,
        "decision_response": decision_dump,
        "error": error_msg,
    }


def compact_and_summarize(
    jsonl_path: Path,
    summary_path: Path,
    meta: dict[str, Any],
) -> dict[str, Any]:
    """Deduplicate results.jsonl (keeping latest record per content_id, preferring success) and write summary.json."""
    by_id: dict[str, dict[str, Any]] = {}
    with jsonl_path.open("r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            rec = json.loads(line)
            cid = rec["content_id"]
            prev = by_id.get(cid)
            if prev is None or (prev.get("error") and not rec.get("error")) or not rec.get("error"):
                by_id[cid] = rec

    tmp_path = jsonl_path.with_suffix(".jsonl.tmp")
    with tmp_path.open("w", encoding="utf-8") as out:
        for rec in by_id.values():
            out.write(json.dumps(rec, ensure_ascii=False) + "\n")
    tmp_path.replace(jsonl_path)

    media_counts: dict[str, int] = {}
    role_counts: dict[str, int] = {}
    double_roles = 0
    total_rels = 0
    errors = 0
    with_scan = 0
    image_blocked_fallbacks = 0
    total_in_tokens = 0
    total_out_tokens = 0
    latencies: list[int] = []

    for rec in by_id.values():
        if rec.get("has_scan"):
            with_scan += 1
        if rec.get("image_blocked_fallback"):
            image_blocked_fallbacks += 1
        if rec.get("latency_ms") is not None:
            latencies.append(rec["latency_ms"])
        if rec.get("error") or not rec.get("decision_response"):
            errors += 1
            media_counts["ERROR"] = media_counts.get("ERROR", 0) + 1
            continue
        mc = rec.get("media_choice") or "UNKNOWN"
        media_counts[mc] = media_counts.get(mc, 0) + 1
        usage = rec["decision_response"].get("usage") or {}
        total_in_tokens += usage.get("total_input_tokens", 0)
        total_out_tokens += usage.get("total_output_tokens", 0)
        for ev in rec.get("agent_evaluations", []):
            total_rels += 1
            if ev.get("is_double_role"):
                double_roles += 1
            for r in ev.get("suggested_roles", []):
                role_counts[r] = role_counts.get(r, 0) + 1

    summary = {
        **meta,
        "completed_at": datetime.now(timezone.utc).isoformat(),
        "total_contents": len(by_id),
        "with_scan": with_scan,
        "without_scan": len(by_id) - with_scan,
        "image_blocked_fallbacks": image_blocked_fallbacks,
        "errors": errors,
        "total_kuenstler_relations": total_rels,
        "double_roles": double_roles,
        "media_distribution": media_counts,
        "role_assignments": role_counts,
        "total_input_tokens": total_in_tokens,
        "total_output_tokens": total_out_tokens,
        "avg_latency_ms": round(sum(latencies) / max(1, len(latencies))),
    }
    summary_path.write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8")
    return summary


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Run Gemini Decisions API enrichment on ALL graphic contents and Künstler:in relations."
    )
    parser.add_argument("--workers", type=int, default=16, help="Parallel API requests")
    parser.add_argument(
        "--resolution",
        default="high",
        choices=("default", "low", "medium", "high", "ultra_high"),
    )
    parser.add_argument("--max-retries", type=int, default=3)
    parser.add_argument("--import-dir", type=Path, default=DEFAULT_IMPORT_DIR)
    parser.add_argument("--results-dir", type=Path, default=DEFAULT_FULL_RESULTS_DIR)
    parser.add_argument("--env-file", type=Path, default=DEFAULT_ENV_FILE)
    parser.add_argument("--abbrevs-file", type=Path, default=DEFAULT_ABBREVS_FILE)
    parser.add_argument("--no-resume", action="store_true", help="Overwrite existing results.jsonl")
    parser.add_argument("--limit", type=int, default=0, help="Optional cap for testing (0 = all)")
    args = parser.parse_args()

    api_key = load_api_key(args.env_file)
    data_dir, files_dir = detect_import_dirs(args.import_dir)
    abbrevs_summary = format_abbrevs_summary(args.abbrevs_file)

    results_dir: Path = args.results_dir
    results_dir.mkdir(parents=True, exist_ok=True)
    jsonl_path = results_dir / "results.jsonl"
    summary_path = results_dir / "summary.json"

    if args.no_resume and jsonl_path.exists():
        jsonl_path.unlink()

    completed_ids = load_completed_ids(jsonl_path)

    print(f"Data dir : {data_dir}", flush=True)
    print(f"Files dir: {files_dir}", flush=True)
    print(f"Output   : {jsonl_path}", flush=True)
    print("Loading XML corpus...", flush=True)

    t_load = time.perf_counter()
    all_items, entries_by_id, agents_by_content = load_all_graphic_corpus(data_dir, files_dir)
    print(
        f"Loaded {len(all_items)} graphic/Künstler:in contents in {time.perf_counter() - t_load:.1f}s "
        f"({len(completed_ids)} already completed).",
        flush=True,
    )

    todo = [row for row in all_items if row["id"] not in completed_ids]
    if args.limit > 0:
        todo = todo[: args.limit]

    print(
        f"Queueing {len(todo)} items with {args.workers} workers (model={MODEL_NAME}, resolution={args.resolution})...",
        flush=True,
    )

    write_lock = threading.Lock()
    t_start = time.perf_counter()
    done_count = 0
    err_count = 0
    media_running: dict[str, int] = {}

    if todo:
        with jsonl_path.open("a", encoding="utf-8") as out_fh:
            with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
                in_flight: set[concurrent.futures.Future] = set()
                it_todo = iter(todo)
                max_in_flight = args.workers * 4

                def submit_next() -> bool:
                    try:
                        row = next(it_todo)
                    except StopIteration:
                        return False
                    entry = entries_by_id.get(row.get("entries", ""), {})
                    all_agents = agents_by_content.get(row["id"], [])
                    fut = pool.submit(
                        process_one,
                        row,
                        entry,
                        all_agents,
                        files_dir,
                        abbrevs_summary,
                        api_key,
                        args.resolution,
                        args.max_retries,
                    )
                    in_flight.add(fut)
                    return True

                for _ in range(max_in_flight):
                    if not submit_next():
                        break

                while in_flight:
                    finished, in_flight = concurrent.futures.wait(
                        in_flight, return_when=concurrent.futures.FIRST_COMPLETED
                    )
                    for fut in finished:
                        rec = fut.result()
                        with write_lock:
                            out_fh.write(json.dumps(rec, ensure_ascii=False) + "\n")
                            out_fh.flush()
                        done_count += 1
                        if rec.get("error"):
                            err_count += 1
                            media_running["ERROR"] = media_running.get("ERROR", 0) + 1
                        else:
                            mc = rec.get("media_choice") or "UNKNOWN"
                            media_running[mc] = media_running.get(mc, 0) + 1

                        if done_count % 250 == 0 or done_count == len(todo):
                            elapsed = time.perf_counter() - t_start
                            rate = done_count / max(0.001, elapsed)
                            remaining_s = (len(todo) - done_count) / max(0.001, rate)
                            print(
                                f"[{done_count:5d}/{len(todo)}] "
                                f"rate={rate:5.1f}/s | elapsed={elapsed/60:5.1f}m | "
                                f"ETA={remaining_s/60:5.1f}m | errs={err_count} | "
                                f"media={json.dumps(media_running, ensure_ascii=False)}",
                                flush=True,
                            )
                        submit_next()

    elapsed_total = round(time.perf_counter() - t_start, 2)
    print(f"Finished API batch in {elapsed_total}s. Compacting JSONL and building summary...", flush=True)

    summary = compact_and_summarize(
        jsonl_path,
        summary_path,
        meta={
            "model": MODEL_NAME,
            "api_version": "v1beta",
            "resolution": args.resolution,
            "import_data_dir": data_dir.name,
            "import_files_dir": files_dir.name,
            "abbrevs_summary": abbrevs_summary,
            "last_run_elapsed_seconds": elapsed_total,
        },
    )

    print("\n=== FULL ENRICHMENT SUMMARY ===")
    print(json.dumps(summary, ensure_ascii=False, indent=2), flush=True)
    if summary["errors"] > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
