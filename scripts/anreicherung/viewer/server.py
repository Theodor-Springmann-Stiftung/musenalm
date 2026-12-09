#!/usr/bin/env python3
"""Simple local HTTP server for viewing & reviewing Musenalm enrichment results.

No database or indexer — loads results_full/results.jsonl + import/ XMLs once into
memory on startup (~5s), serves a compact list to the browser for instant JS
search/filter/sort, serves full XML + Gemini details on demand, serves images from
import/*MUSENALM-FILES*/, and writes `user_decision` directly back into
results_full/results.jsonl.
"""

from __future__ import annotations

import argparse
import gzip
import json
import mimetypes
import os
import re
import tempfile
import threading
import time
import xml.etree.ElementTree as ET
from datetime import datetime, timezone
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any
from urllib.parse import unquote, urlparse

VIEWER_DIR = Path(__file__).resolve().parent
STATIC_DIR = VIEWER_DIR / "static"
ANREICHERUNG_DIR = VIEWER_DIR.parent
DEFAULT_IMPORT_DIR = ANREICHERUNG_DIR / "import"
DEFAULT_RESULTS_DIR = ANREICHERUNG_DIR / "results_full"
DEFAULT_ABBREVS_FILE = ANREICHERUNG_DIR / "abbrevs.md"

MEDIA_NOUL_MAP = {
    "Stich": "media_ist_stich",
    "Lithographie": "media_ist_lithographie",
    "Zeichnung": "media_ist_zeichnung",
    "Malerei": "media_ist_malerei",
}
ROLE_NOUL_MAP = {
    "Stecher:in": "ist_stecher",
    "Zeichner:in": "ist_zeichner",
    "Maler:in": "ist_maler",
    "Lithograph:in": "ist_lithograph",
    "Druck": "ist_druck",
}


def safe_json_list(raw: str | None) -> list[str]:
    if not raw:
        return []
    try:
        val = json.loads(raw)
        if isinstance(val, list):
            return [str(x) for x in val]
    except Exception:
        pass
    return []


def parse_int(val: Any) -> int | None:
    if val is None:
        return None
    m = re.search(r"\d+", str(val))
    return int(m.group(0)) if m else None


def detect_import_dirs(import_root: Path) -> tuple[Path, Path]:
    data_dirs = sorted(import_root.glob("*MUSENALM-DATA*"), key=lambda p: p.stat().st_mtime)
    files_dirs = sorted(import_root.glob("*MUSENALM-FILES*"), key=lambda p: p.stat().st_mtime)
    if not data_dirs:
        raise SystemExit(f"No *MUSENALM-DATA* directory found under {import_root}")
    if not files_dirs:
        raise SystemExit(f"No *MUSENALM-FILES* directory found under {import_root}")
    return data_dirs[-1], files_dirs[-1]


def parse_abbrevs(abbrevs_path: Path) -> list[dict[str, Any]]:
    if not abbrevs_path.is_file():
        return []
    groups: list[dict[str, Any]] = []
    cur_header = ""
    cur_terms: list[str] = []
    for raw in abbrevs_path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line:
            continue
        if line.endswith(":"):
            if cur_header:
                groups.append({"category": cur_header[:-1], "terms": cur_terms})
            cur_header = line
            cur_terms = []
        else:
            cur_terms.append(line)
    if cur_header:
        groups.append({"category": cur_header[:-1], "terms": cur_terms})
    return groups


def compute_media_mismatch(answers: dict[str, Any]) -> bool:
    mc = answers.get("media_choice") or {}
    choice = mc.get("choice")
    if not choice:
        return False
    best_label, best_prob = None, -1.0
    for label, key in MEDIA_NOUL_MAP.items():
        ans = answers.get(key)
        if isinstance(ans, dict) and isinstance(ans.get("noul"), (int, float)):
            p = float(ans["noul"])
            if p > best_prob:
                best_prob, best_label = p, label
    if best_label is None:
        return False
    if choice == "Sonstiges":
        return best_prob >= 0.5
    corr_prob = (answers.get(MEDIA_NOUL_MAP.get(choice, "")) or {}).get("noul")
    return best_label != choice or (isinstance(corr_prob, (int, float)) and float(corr_prob) < 0.5)


def compute_agent_mismatch(ev: dict[str, Any]) -> bool:
    ch = ev.get("choice_answer") or {}
    choice = ch.get("choice")
    nouls = ev.get("noul_answers") or {}
    if not choice or not nouls:
        return False
    best_label, best_prob = None, -1.0
    for label, suffix in ROLE_NOUL_MAP.items():
        ans = nouls.get(suffix)
        if isinstance(ans, dict) and isinstance(ans.get("noul"), (int, float)):
            p = float(ans["noul"])
            if p > best_prob:
                best_prob, best_label = p, label
    if best_label is None:
        return False
    if choice == "Künstler:in":
        return best_prob >= 0.5
    corr_prob = (nouls.get(ROLE_NOUL_MAP.get(choice, "")) or {}).get("noul")
    if isinstance(corr_prob, (int, float)) and float(corr_prob) < 0.5:
        return True
    return (not ev.get("is_double_role")) and (best_label != choice)


class Store:
    """In-memory store of enrichment results + full original XML records."""

    def __init__(self, jsonl_path: Path, data_dir: Path, files_dir: Path, abbrevs: list[dict[str, Any]]) -> None:
        self.jsonl_path = jsonl_path
        self.data_dir = data_dir
        self.files_dir = files_dir.resolve()
        self.abbrevs = abbrevs
        self.lock = threading.Lock()

        self.records: dict[str, dict[str, Any]] = {}
        self.raw_contents: dict[str, dict[str, str]] = {}
        self.raw_entries: dict[str, dict[str, Any]] = {}
        self.raw_relations: dict[str, list[dict[str, Any]]] = {}
        self.all_agents_catalog: list[dict[str, str]] = []
        self.list_items: list[dict[str, Any]] = []
        self.list_by_id: dict[str, dict[str, Any]] = {}

        self._load_all()

    def _load_all(self) -> None:
        t0 = time.perf_counter()
        print(f"Loading {self.jsonl_path.name} + XMLs from {self.data_dir.name}...", flush=True)

        # 1. Enrichment JSONL
        with self.jsonl_path.open("r", encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                rec = json.loads(line)
                cid = rec.get("content_id")
                if cid:
                    self.records[cid] = rec
        cids = set(self.records.keys())

        # 2. Full contents.xml rows
        needed_entries: set[str] = set()
        for _, elem in ET.iterparse(self.data_dir / "contents.xml", events=("end",)):
            if elem.tag != "row":
                continue
            cid = elem.findtext("id") or ""
            if cid in cids:
                row = {c.tag: (c.text or "") for c in elem}
                self.raw_contents[cid] = row
                if row.get("entries"):
                    needed_entries.add(row["entries"])
            elem.clear()

        # 3. Series + places lookup
        series_map: dict[str, str] = {}
        if (self.data_dir / "series.xml").is_file():
            for _, elem in ET.iterparse(self.data_dir / "series.xml", events=("end",)):
                if elem.tag == "row":
                    sid = elem.findtext("id") or ""
                    if sid:
                        series_map[sid] = elem.findtext("title") or elem.findtext("preferred_title") or ""
                    elem.clear()

        places_map: dict[str, str] = {}
        if (self.data_dir / "places.xml").is_file():
            for _, elem in ET.iterparse(self.data_dir / "places.xml", events=("end",)):
                if elem.tag == "row":
                    pid = elem.findtext("id") or ""
                    if pid:
                        places_map[pid] = elem.findtext("name") or ""
                    elem.clear()

        # 4. Full entries.xml rows
        for _, elem in ET.iterparse(self.data_dir / "entries.xml", events=("end",)):
            if elem.tag != "row":
                continue
            eid = elem.findtext("id") or ""
            if eid in needed_entries:
                row: dict[str, Any] = {c.tag: (c.text or "") for c in elem}
                if row.get("series") in series_map:
                    row["_series_title"] = series_map[row["series"]]
                pids = safe_json_list(row.get("places"))
                if pids:
                    row["_place_names"] = [places_map.get(p, p) for p in pids]
                self.raw_entries[eid] = row
            elem.clear()

        # 5. Full R_contents_agents.xml + agents.xml
        rels_by_cid: dict[str, list[dict[str, str]]] = {}
        needed_agents: set[str] = set()
        for _, elem in ET.iterparse(self.data_dir / "R_contents_agents.xml", events=("end",)):
            if elem.tag != "row":
                continue
            cid = elem.findtext("contents") or ""
            if cid in cids:
                rel = {c.tag: (c.text or "") for c in elem}
                if rel.get("agents"):
                    needed_agents.add(rel["agents"])
                rels_by_cid.setdefault(cid, []).append(rel)
            elem.clear()

        agents_by_id: dict[str, dict[str, str]] = {}
        catalog: list[dict[str, str]] = []
        for _, elem in ET.iterparse(self.data_dir / "agents.xml", events=("end",)):
            if elem.tag != "row":
                continue
            aid = elem.findtext("id") or ""
            if aid:
                name = elem.findtext("name") or ""
                bio = elem.findtext("biographical_data") or ""
                prof = elem.findtext("profession") or ""
                pseud = elem.findtext("pseudonyms") or ""
                mid = elem.findtext("musenalm_id") or ""
                catalog.append(
                    {
                        "id": aid,
                        "mid": mid,
                        "name": name,
                        "bio": bio,
                        "prof": prof,
                        "pseud": pseud,
                    }
                )
                if aid in needed_agents:
                    agents_by_id[aid] = {c.tag: (c.text or "") for c in elem}
            elem.clear()
        catalog.sort(key=lambda a: (a["name"].lower(), a["mid"]))
        self.all_agents_catalog = catalog

        for cid, rels in rels_by_cid.items():
            self.raw_relations[cid] = [
                {"relation": r, "agent": agents_by_id.get(r.get("agents", ""), {})}
                for r in rels
            ]

        # 6. Build compact list items for the frontend
        for cid, rec in self.records.items():
            item = self._make_list_item(cid, rec)
            self.list_items.append(item)
            self.list_by_id[cid] = item

        print(
            f"Loaded {len(self.list_items)} items, {len(self.raw_entries)} entries, "
            f"{len(agents_by_id)} agents in {time.perf_counter() - t0:.1f}s.",
            flush=True,
        )

    def _make_list_item(self, cid: str, rec: dict[str, Any]) -> dict[str, Any]:
        raw_c = self.raw_contents.get(cid) or {}
        meta_c = (rec.get("metadata") or {}).get("content") or {}
        eid = raw_c.get("entries") or meta_c.get("entries") or ""
        raw_e = self.raw_entries.get(eid) or {}
        meta_e = (rec.get("metadata") or {}).get("entry") or {}
        rels = self.raw_relations.get(cid) or []

        answers = (rec.get("decision_response") or {}).get("answers") or {}
        media_choice = rec.get("media_choice") or (answers.get("media_choice") or {}).get("choice") or ""
        media_conf = rec.get("media_confidence")
        if media_conf is None:
            media_conf = (answers.get("media_choice") or {}).get("confidence")
        media_conf_f = round(float(media_conf), 5) if isinstance(media_conf, (int, float)) else None
        media_mismatch = compute_media_mismatch(answers)

        evals = rec.get("agent_evaluations") or []
        agent_confs: list[float] = []
        doppel_probs: list[float] = []
        has_double = False
        agent_mismatch = False
        roles_set: set[str] = set()
        roles_summary = []

        for ev in evals:
            ch = ev.get("choice_answer") or {}
            probs = ch.get("probabilities") or {}
            s_roles = ev.get("suggested_roles") or []
            if ev.get("is_double_role") and probs and s_roles:
                c_val = sum(float(probs.get(r, 0.0)) for r in s_roles)
            else:
                c_val = ch.get("confidence")
            if isinstance(c_val, (int, float)):
                agent_confs.append(float(c_val))
            dp = (ev.get("doppelrolle_answer") or {}).get("noul")
            if isinstance(dp, (int, float)):
                doppel_probs.append(float(dp))
            if ev.get("is_double_role"):
                has_double = True
            if compute_agent_mismatch(ev):
                agent_mismatch = True
            roles_set.update(s_roles)
            roles_summary.append(
                {
                    "n": ev.get("name", ""),
                    "r": s_roles,
                    "d": bool(ev.get("is_double_role")),
                    "c": round(float(c_val), 4) if isinstance(c_val, (int, float)) else None,
                }
            )

        min_agent_conf = round(min(agent_confs), 5) if agent_confs else None
        ov_cands = [x for x in (media_conf_f, min_agent_conf) if x is not None]
        min_overall_conf = round(min(ov_cands), 5) if ov_cands else None
        doppel_unc = round(min(abs(p - 0.5) for p in doppel_probs), 5) if doppel_probs else None

        scans = rec.get("scans") or []
        first_scan_rel = scans[0].get("relative_to_files_dir", "") if scans else ""
        has_scan = bool(scans)

        musenalm_id = raw_c.get("musenalm_id") or rec.get("musenalm_id") or ""
        year_str = raw_c.get("year") or raw_e.get("year") or meta_c.get("year") or ""
        mtype_list = safe_json_list(raw_c.get("musenalm_type") or meta_c.get("musenalm_type"))
        mtype_label = ", ".join(mtype_list)
        pref_title = raw_c.get("preferred_title") or meta_c.get("preferred_title") or ""
        title_stmt = raw_c.get("title_statement") or meta_c.get("title_statement") or ""
        resp_stmt = raw_c.get("responsibility_statement") or meta_c.get("responsibility_statement") or ""
        annotation = raw_c.get("annotation") or meta_c.get("annotation") or ""
        entry_title = raw_e.get("preferred_title") or meta_e.get("preferred_title") or ""

        agent_search = " ".join(
            filter(
                None,
                [
                    f"{p['agent'].get('name', '')} {p['agent'].get('pseudonyms', '')} {p['relation'].get('type', '')}"
                    for p in rels
                ],
            )
        )

        ud = rec.get("user_decision") if isinstance(rec.get("user_decision"), dict) else None

        # Compact search string for instant JS matching
        search_blob = " ".join(
            filter(
                None,
                [
                    cid,
                    musenalm_id,
                    pref_title,
                    title_stmt if title_stmt != pref_title else "",
                    raw_c.get("subtitle_statement", ""),
                    raw_c.get("incipit_statement", ""),
                    resp_stmt,
                    annotation,
                    year_str,
                    entry_title,
                    agent_search,
                    ud.get("note", "") if ud else "",
                ],
            )
        ).lower()

        return {
            "id": cid,
            "mid": musenalm_id,
            "mid_n": parse_int(musenalm_id),
            "yr": year_str,
            "yr_n": parse_int(year_str),
            "t": pref_title or title_stmt,
            "resp": resp_stmt,
            "et": entry_title,
            "mt": mtype_label,
            "hs": has_scan,
            "sc": len(scans),
            "img": f"/images/{first_scan_rel}" if first_scan_rel else "",
            "blk": bool(rec.get("image_blocked_fallback")),
            "mc": media_choice,
            "mconf": media_conf_f,
            "mm": media_mismatch,
            "kc": len(evals),
            "ac": len(rels),
            "aconf": min_agent_conf,
            "oconf": min_overall_conf,
            "dbl": has_double,
            "dunc": doppel_unc,
            "am": agent_mismatch,
            "mis": media_mismatch or agent_mismatch,
            "roles": sorted(roles_set),
            "rs": roles_summary,
            "ud": ud.get("status", "") if ud else "",
            "ud_at": ud.get("decided_at", "") if ud else "",
            "q": search_blob,
        }

    def get_index_payload(self) -> dict[str, Any]:
        return {
            "paths": {
                "results_jsonl": str(self.jsonl_path),
                "data_dir": self.data_dir.name,
                "files_dir": self.files_dir.name,
            },
            "abbrevs": self.abbrevs,
            "agents": self.all_agents_catalog,
            "items": self.list_items,
        }

    def get_batch_cards(self, cids: list[str]) -> list[dict[str, Any]]:
        out = []
        for cid in cids:
            rec = self.records.get(cid)
            summary = self.list_by_id.get(cid)
            if rec is None or summary is None:
                continue
            raw_c = self.raw_contents.get(cid) or {}
            scans_out = []
            seen: set[str] = set()
            for sc in rec.get("scans") or []:
                rel = sc.get("relative_to_files_dir") or ""
                if rel and rel not in seen:
                    seen.add(rel)
                    scans_out.append({**sc, "url": f"/images/{rel}"})
            evals = []
            for ev in rec.get("agent_evaluations") or []:
                evals.append({**ev, "has_mismatch": compute_agent_mismatch(ev)})
            other_rels = []
            for rr in self.raw_relations.get(cid) or []:
                rel = rr.get("relation") or {}
                if rel.get("type") != "Künstler:in":
                    ag = rr.get("agent") or {}
                    other_rels.append(
                        {
                            "relation_id": rel.get("id", ""),
                            "agent_id": rel.get("agents", ""),
                            "name": ag.get("name", ""),
                            "biographical_data": ag.get("biographical_data", ""),
                            "role": rel.get("type", ""),
                        }
                    )
            answers = (rec.get("decision_response") or {}).get("answers") or {}
            out.append(
                {
                    "content_id": cid,
                    "musenalm_id": summary["mid"],
                    "year_str": summary["yr"],
                    "preferred_title": raw_c.get("preferred_title") or summary["t"],
                    "title_statement": raw_c.get("title_statement") or "",
                    "responsibility_statement": summary["resp"],
                    "musenalm_type_label": summary["mt"],
                    "entry_title": summary["et"],
                    "image_blocked_fallback": bool(rec.get("image_blocked_fallback")),
                    "scans": scans_out,
                    "media_choice": summary["mc"],
                    "media_confidence": summary["mconf"],
                    "media_mismatch": summary["mm"],
                    "min_agent_confidence": summary["aconf"],
                    "min_overall_confidence": summary["oconf"],
                    "has_double_role": summary["dbl"],
                    "agent_mismatch": summary["am"],
                    "any_mismatch": summary["mis"],
                    "latency_ms": rec.get("latency_ms"),
                    "error": rec.get("error"),
                    "answers": answers,
                    "agent_evaluations": evals,
                    "other_relations": other_rels,
                    "user_decision": rec.get("user_decision"),
                }
            )
        return out

    def get_detail(self, cid: str) -> dict[str, Any] | None:
        rec = self.records.get(cid)
        if rec is None:
            return None
        raw_c = self.raw_contents.get(cid) or {}
        eid = raw_c.get("entries") or (rec.get("metadata") or {}).get("content", {}).get("entries") or ""
        raw_e = self.raw_entries.get(eid) or {}
        raw_rels = self.raw_relations.get(cid) or []
        summary = self.list_by_id[cid]

        scans_out = []
        seen: set[str] = set()
        for sc in rec.get("scans") or []:
            rel = sc.get("relative_to_files_dir") or ""
            if rel and rel not in seen:
                seen.add(rel)
                scans_out.append({**sc, "url": f"/images/{rel}"})
        for sname in safe_json_list(raw_c.get("scans")):
            rel = f"contents/{cid}/{sname}"
            if rel not in seen and (self.files_dir / rel).is_file():
                seen.add(rel)
                p = self.files_dir / rel
                mime, _ = mimetypes.guess_type(sname)
                scans_out.append(
                    {
                        "filename": sname,
                        "relative_to_files_dir": rel,
                        "mime_type": mime or "image/jpeg",
                        "size_bytes": p.stat().st_size,
                        "url": f"/images/{rel}",
                    }
                )

        evals = []
        for ev in rec.get("agent_evaluations") or []:
            evals.append({**ev, "has_mismatch": compute_agent_mismatch(ev)})

        return {
            "content_id": cid,
            "musenalm_id": summary["mid"],
            "year_str": summary["yr"],
            "preferred_title": raw_c.get("preferred_title") or summary["t"],
            "title_statement": raw_c.get("title_statement") or "",
            "responsibility_statement": summary["resp"],
            "annotation": raw_c.get("annotation") or "",
            "musenalm_type_label": summary["mt"],
            "entry_title": summary["et"],
            "has_scan": bool(scans_out),
            "image_blocked_fallback": bool(rec.get("image_blocked_fallback")),
            "scans": scans_out,
            "media_choice": summary["mc"],
            "media_confidence": summary["mconf"],
            "media_mismatch": summary["mm"],
            "min_agent_confidence": summary["aconf"],
            "min_overall_confidence": summary["oconf"],
            "has_double_role": summary["dbl"],
            "any_mismatch": summary["mis"],
            "latency_ms": rec.get("latency_ms"),
            "attempts": rec.get("attempts"),
            "error": rec.get("error"),
            "agent_evaluations": evals,
            "decision_response": rec.get("decision_response"),
            "raw_content": raw_c,
            "raw_entry": raw_e,
            "raw_relations": raw_rels,
            "user_decision": rec.get("user_decision"),
        }

    def _write_jsonl_line(self, cid: str, user_decision: dict[str, Any] | None) -> bool:
        needle_a = f'"content_id": "{cid}"'.encode("utf-8")
        needle_b = f'"content_id":"{cid}"'.encode("utf-8")
        found = False

        fd, tmp_name = tempfile.mkstemp(
            prefix=".results_update_",
            suffix=".jsonl.tmp",
            dir=str(self.jsonl_path.parent),
        )
        tmp_path = Path(tmp_name)
        try:
            with self.jsonl_path.open("rb") as src, os.fdopen(fd, "wb") as dst:
                for raw_line in src:
                    if not found and (needle_a in raw_line or needle_b in raw_line):
                        obj = json.loads(raw_line.decode("utf-8"))
                        if obj.get("content_id") == cid:
                            if user_decision is None:
                                obj.pop("user_decision", None)
                            else:
                                obj["user_decision"] = user_decision
                            dst.write((json.dumps(obj, ensure_ascii=False) + "\n").encode("utf-8"))
                            found = True
                            continue
                    dst.write(raw_line)
                dst.flush()
                os.fsync(dst.fileno())
            if found:
                os.replace(tmp_path, self.jsonl_path)
            else:
                tmp_path.unlink(missing_ok=True)
        except Exception:
            tmp_path.unlink(missing_ok=True)
            raise
        return found

    def save_decision(self, cid: str, payload: dict[str, Any]) -> dict[str, Any]:
        t0 = time.perf_counter()
        with self.lock:
            rec = self.records.get(cid)
            if rec is None:
                raise KeyError(f"Unknown content_id: {cid}")

            status = str(payload.get("status") or "confirmed").strip()
            if status not in ("confirmed", "corrected", "flagged"):
                raise ValueError("status must be 'confirmed', 'corrected', or 'flagged'")

            media_choice = str(payload.get("media_choice") or rec.get("media_choice") or "").strip()
            note = str(payload.get("note") or "").strip()

            agent_roles_clean = []
            for ar in payload.get("agent_roles") or []:
                if not isinstance(ar, dict):
                    continue
                roles = list(dict.fromkeys(str(r).strip() for r in (ar.get("roles") or []) if str(r).strip()))
                entry: dict[str, Any] = {
                    "relation_id": str(ar.get("relation_id") or ""),
                    "agent_id": str(ar.get("agent_id") or ""),
                    "name": str(ar.get("name") or ""),
                    "roles": roles,
                    "is_double_role": len(roles) > 1,
                }
                if ar.get("added"):
                    entry["added"] = True
                if ar.get("removed"):
                    entry["removed"] = True
                if ar.get("agent_musenalm_id"):
                    entry["agent_musenalm_id"] = str(ar.get("agent_musenalm_id"))
                agent_roles_clean.append(entry)

            user_decision = {
                "status": status,
                "media_choice": media_choice,
                "agent_roles": agent_roles_clean,
                "note": note,
                "decided_at": datetime.now(timezone.utc).isoformat(),
            }

            if not self._write_jsonl_line(cid, user_decision):
                raise KeyError(f"content_id not found in {self.jsonl_path.name}")

            rec["user_decision"] = user_decision
            item = self.list_by_id[cid]
            item["ud"] = status
            item["ud_at"] = user_decision["decided_at"]
            if note and note.lower() not in item["q"]:
                item["q"] += " " + note.lower()

        return {
            "ok": True,
            "content_id": cid,
            "user_decision": user_decision,
            "elapsed_ms": round((time.perf_counter() - t0) * 1000),
        }

    def delete_decision(self, cid: str) -> dict[str, Any]:
        t0 = time.perf_counter()
        with self.lock:
            rec = self.records.get(cid)
            if rec is None:
                raise KeyError(f"Unknown content_id: {cid}")
            if not self._write_jsonl_line(cid, None):
                raise KeyError(f"content_id not found in {self.jsonl_path.name}")
            rec.pop("user_decision", None)
            item = self.list_by_id[cid]
            item["ud"] = ""
            item["ud_at"] = ""
        return {
            "ok": True,
            "content_id": cid,
            "deleted": True,
            "elapsed_ms": round((time.perf_counter() - t0) * 1000),
        }

    def export_decisions(self) -> dict[str, Any]:
        with self.lock:
            return {
                cid: rec["user_decision"]
                for cid, rec in self.records.items()
                if isinstance(rec.get("user_decision"), dict)
            }


def make_handler(store: Store):
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, format: str, *args: Any) -> None:
            if args and str(args[1]).startswith(("4", "5")):
                super().log_message(format, *args)

        def send_json(self, data: Any, status: int = 200) -> None:
            body = json.dumps(data, ensure_ascii=False).encode("utf-8")
            use_gzip = len(body) > 100_000 and "gzip" in (self.headers.get("Accept-Encoding") or "")
            if use_gzip:
                body = gzip.compress(body, compresslevel=4)
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            if use_gzip:
                self.send_header("Content-Encoding", "gzip")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(body)

        def send_file(self, path: Path, cache_control: str = "no-cache") -> None:
            if not path.is_file():
                self.send_error(HTTPStatus.NOT_FOUND, "Not found")
                return
            mime, _ = mimetypes.guess_type(path.name)
            mime = mime or "application/octet-stream"
            if mime.startswith(("text/", "application/javascript", "application/json")):
                mime += "; charset=utf-8"
            data = path.read_bytes()
            self.send_response(HTTPStatus.OK)
            self.send_header("Content-Type", mime)
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", cache_control)
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self) -> None:
            path = urlparse(self.path).path

            if path in ("/", "/index.html"):
                self.send_file(STATIC_DIR / "index.html")
                return

            if path.startswith("/static/"):
                rel = unquote(path[len("/static/"):]).lstrip("/")
                target = (STATIC_DIR / rel).resolve()
                if not str(target).startswith(str(STATIC_DIR.resolve())):
                    self.send_error(HTTPStatus.FORBIDDEN)
                    return
                self.send_file(target)
                return

            if path.startswith("/images/"):
                rel = unquote(path[len("/images/"):]).lstrip("/")
                target = (store.files_dir / rel).resolve()
                if not str(target).startswith(str(store.files_dir)):
                    self.send_error(HTTPStatus.FORBIDDEN)
                    return
                self.send_file(target, cache_control="public, max-age=86400")
                return

            if path == "/api/index":
                self.send_json(store.get_index_payload())
                return

            if path.startswith("/api/item/"):
                cid = unquote(path[len("/api/item/"):]).strip("/")
                detail = store.get_detail(cid)
                if detail is None:
                    self.send_json({"error": "Not found"}, status=404)
                else:
                    self.send_json(detail)
                return

            if path == "/api/export/decisions":
                body = json.dumps(store.export_decisions(), ensure_ascii=False, indent=2).encode("utf-8")
                self.send_response(HTTPStatus.OK)
                self.send_header("Content-Type", "application/json; charset=utf-8")
                self.send_header("Content-Disposition", 'attachment; filename="user_decisions.json"')
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return

            self.send_error(HTTPStatus.NOT_FOUND)

        def do_POST(self) -> None:
            path = urlparse(self.path).path
            if path == "/api/items/batch":
                length = int(self.headers.get("Content-Length", "0") or 0)
                try:
                    payload = json.loads(self.rfile.read(length).decode("utf-8"))
                    ids = payload.get("ids") if isinstance(payload, dict) else []
                    if not isinstance(ids, list):
                        self.send_json({"error": "ids must be a list"}, status=400)
                        return
                    self.send_json({"items": store.get_batch_cards([str(x) for x in ids[:200]])})
                except Exception as exc:
                    self.send_json({"error": f"{type(exc).__name__}: {exc}"}, status=400)
                return

            m = re.fullmatch(r"/api/item/([^/]+)/decision", path)
            if not m:
                self.send_json({"error": "Not found"}, status=404)
                return
            cid = unquote(m.group(1))
            length = int(self.headers.get("Content-Length", "0") or 0)
            try:
                payload = json.loads(self.rfile.read(length).decode("utf-8"))
                self.send_json(store.save_decision(cid, payload))
            except KeyError as exc:
                self.send_json({"error": str(exc)}, status=404)
            except ValueError as exc:
                self.send_json({"error": str(exc)}, status=400)
            except Exception as exc:
                self.send_json({"error": f"{type(exc).__name__}: {exc}"}, status=500)

        def do_DELETE(self) -> None:
            m = re.fullmatch(r"/api/item/([^/]+)/decision", urlparse(self.path).path)
            if not m:
                self.send_json({"error": "Not found"}, status=404)
                return
            cid = unquote(m.group(1))
            try:
                self.send_json(store.delete_decision(cid))
            except KeyError as exc:
                self.send_json({"error": str(exc)}, status=404)
            except Exception as exc:
                self.send_json({"error": f"{type(exc).__name__}: {exc}"}, status=500)

    return Handler


def main() -> None:
    parser = argparse.ArgumentParser(description="Local Musenalm enrichment viewer server.")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument("--import-dir", type=Path, default=DEFAULT_IMPORT_DIR)
    parser.add_argument("--results-dir", type=Path, default=DEFAULT_RESULTS_DIR)
    args = parser.parse_args()

    jsonl_path = args.results_dir / "results.jsonl"
    if not jsonl_path.is_file():
        raise SystemExit(f"Missing {jsonl_path}")

    data_dir, files_dir = detect_import_dirs(args.import_dir)
    store = Store(jsonl_path, data_dir, files_dir, parse_abbrevs(DEFAULT_ABBREVS_FILE))

    server = ThreadingHTTPServer((args.host, args.port), make_handler(store))
    print(f"\nMusenalm Viewer running at http://{args.host}:{args.port}/\n", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nStopped.", flush=True)
        server.server_close()


if __name__ == "__main__":
    main()
