#!/usr/bin/env python3
"""Classify Künstler:in agent roles (including explicit double roles) and media type via Gemini Decisions API."""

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

from build_roles_viewer import build_roles_viewer

SCRIPT_DIR = Path(__file__).resolve().parent
DEFAULT_IMPORT_DIR = SCRIPT_DIR / "import"
DEFAULT_RESULTS_DIR = SCRIPT_DIR / "results_roles"
DEFAULT_ENV_FILE = SCRIPT_DIR / ".env"
DEFAULT_ABBREVS_FILE = SCRIPT_DIR / "abbrevs.md"

MODEL_NAME = "gemini-decision-1"
_THREAD_LOCAL = threading.local()

MEDIA_TYPES: list[tuple[str, str, str]] = [
    (
        "media_ist_stich",
        "Stich",
        "Tiefdruck von einer Metallplatte (Kupferstich, Stahlstich, Radierung, Punktierstich, Aquatinta): "
        "gestochene oder geätzte Linienführung, Schraffuren, ggf. Plattenrand; häufig Hinweise wie "
        "'sculp.', 'sc.', 'fec.', 'gest.', 'engraved', 'gravé', 'Stahlstich', 'Mit Kupfern'.",
    ),
    (
        "media_ist_lithographie",
        "Lithographie",
        "Flachdruck vom Stein (Steindruck): körnige Kreide-, Stift- oder Federstruktur ohne eingetiefte "
        "Stich-Schraffuren, weiche Tonübergänge, flächige Grautöne; häufig Hinweise wie "
        "'lith.', 'Lith.', 'Lithogr.', 'lithographirt', 'Steindruck'.",
    ),
    (
        "media_ist_zeichnung",
        "Zeichnung",
        "Originalzeichnung (Bleistift, Feder, Tusche, Kohle, Rötel, Sepia) – handgezeichnetes Einzelstück "
        "ohne Druckgraphik-Merkmale.",
    ),
    (
        "media_ist_malerei",
        "Malerei",
        "Malerei (Öl, Aquarell, Gouache, Tempera, Miniaturmalerei) – malerischer Farbauftrag mit Pinsel, "
        "flächige Farbschichten (nicht bloß leicht handkolorierter Stich).",
    ),
]

AGENT_ROLES: list[tuple[str, str, str]] = [
    (
        "ist_stecher",
        "Stecher:in",
        "Stich-/Tiefdruckausführung (Kupferstich, Stahlstich, Radierung — ohne Unterscheidung zwischen Kupfer und Stahl). "
        "Typische Kürzel/Begriffe: sculpsit, sculps., sculp., scpt., sc., s., gestochen, gest., g., engraved, gravé, "
        "Stahl, Stahlstich; außerdem fecit, fec., fc., fct. (Stichausführung, teils zusammen mit Vorlage).",
    ),
    (
        "ist_zeichner",
        "Zeichner:in",
        "Zeichnung, Entwurf oder graphische Vorlage. Typische Kürzel/Begriffe: gezeichnet, gez., delineavit, del., "
        "delt., delin., de., d., scrip., scrips., scripsit, invenit, inv., Zeichnung v.; außerdem Vorlage bei "
        "allein stehendem fecit, fec., fc., fct. (Vorlage und Stich).",
    ),
    (
        "ist_maler",
        "Maler:in",
        "Gemälde oder gemalte Vorlage. Typische Kürzel/Begriffe: pinx., p., pt., pin., pinxit, gemalt, gem.",
    ),
    (
        "ist_lithograph",
        "Lithograph:in",
        "Steindruck / Lithographie. Typische Kürzel/Begriffe: Lithography, Lithographie, Lithogr., Lith., "
        "lithographirt, Steindruck.",
    ),
    (
        "ist_druck",
        "Druck",
        "Reine Druckerei / Steindruckerei / Druckverantwortung ohne eigene künstlerische Urheberschaft "
        "(z. B. 'gedr. v.', 'Druck von', 'imp.', 'exc.', 'Steindruckerei').",
    ),
]

ROLE_SUFFIX_TO_LABEL = {suffix: label for suffix, label, _ in AGENT_ROLES}


def get_client(api_key: str) -> genai.Client:
    client = getattr(_THREAD_LOCAL, "client", None)
    if client is None:
        client = genai.Client(api_key=api_key, http_options={"api_version": "v1beta"})
        _THREAD_LOCAL.client = client
    return client


def clean_text(val: str | None) -> str:
    if not val:
        return ""
    text = html.unescape(val)
    text = re.sub(r"<[^>]+>", " ", text)
    return re.sub(r"\s+", " ", text).strip()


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
    data_dirs = sorted(
        import_root.glob("*MUSENALM-DATA*"),
        key=lambda p: p.stat().st_mtime,
    )
    files_dirs = sorted(
        import_root.glob("*MUSENALM-FILES*"),
        key=lambda p: p.stat().st_mtime,
    )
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


def format_abbrevs_summary(abbrevs_path: Path) -> str:
    if not abbrevs_path.is_file():
        return ""
    lines = [line.strip() for line in abbrevs_path.read_text(encoding="utf-8").splitlines() if line.strip()]
    groups: list[str] = []
    cur_header = ""
    cur_terms: list[str] = []
    for line in lines:
        if line.endswith(":"):
            if cur_header:
                groups.append(f"{cur_header} {', '.join(cur_terms)}")
            cur_header = line
            cur_terms = []
        else:
            cur_terms.append(line)
    if cur_header:
        groups.append(f"{cur_header} {', '.join(cur_terms)}")
    return " | ".join(groups)


def build_questions_for_item(
    kuenstler_agents: list[dict[str, Any]], abbrevs_summary: str
) -> dict[str, Any]:
    media_criteria = {label: desc for _, label, desc in MEDIA_TYPES}
    media_criteria["Sonstiges"] = (
        "Andere Technik (z. B. Holzschnitt, Holzstich/Xylographie, Fotografie, reiner Buchdruck/Zierleiste, "
        "reine Textseite ohne Bild) oder nicht eindeutig zuordenbar."
    )

    questions: dict[str, Any] = {
        "media_choice": {
            "type": "choice",
            "instructions": (
                "Bestimme den Medientyp / die Technik der abgebildeten Graphik aus einem historischen "
                "Musenalmanach anhand von Scan und bibliographischen Metadaten. "
                "Unterscheide NICHT zwischen Kupferstich und Stahlstich — beide fallen unter 'Stich'."
            ),
            "criteria": media_criteria,
        }
    }

    for q_id, label, desc in MEDIA_TYPES:
        questions[q_id] = {
            "type": "noul",
            "instructions": (
                f"Handelt es sich bei der abgebildeten Graphik um den Medientyp '{label}'? "
                f"Definition: {desc}"
            ),
            "criteria": {
                "true_description": f"Die Graphik ist eindeutig oder überwiegend ein(e) {label}.",
                "false_description": f"Die Graphik ist kein(e) {label}.",
            },
        }

    role_criteria = {label: desc for _, label, desc in AGENT_ROLES}
    role_criteria["Künstler:in"] = (
        "Allgemeiner Fallback: Die genaue Rolle dieser Person lässt sich weder aus Verantwortlichkeitsangabe, "
        "Titel, Untertitel, Incipit, Anmerkungen noch aus dem Scan näher eingrenzen (z. B. nur ein Name ohne "
        "Kürzel/Bezeichnung oder völlig unklar)."
    )

    abbrev_hint = f" Maßgebliche Abkürzungen: {abbrevs_summary}." if abbrevs_summary else ""
    syntax_hint = (
        " Wichtige Syntaxregel für Künstlerangaben: Lateinische und abgekürzte Rollenbezeichnungen "
        "(wie pinx., p., del., inv., sc., sculp., fec., lith.) stehen fast immer NACH dem Namen, "
        "auf den sie sich beziehen (z. B. 'A pinx. B sc.' -> A = Maler:in, B = Stecher:in; "
        "'A del. B sculp.' -> A = Zeichner:in, B = Stecher:in), manchmal jedoch auch davor "
        "(insbesondere deutsche/französische Wendungen wie 'gez. von A', 'gest. von B', 'Gem. v. A', "
        "'Stahlstich v. B', 'Lithographie von B', 'nach A von B gest.', 'dessiné par A', 'gravé par B'). "
        "'direx.'/'direxit' bezeichnet Werkstattleitung (nicht Zeichner:in). "
        "Prüfe auch den übergeordneten Almanach-Eintrag (Almanach-Titelblatt, Almanach-Anmerkung, "
        "Almanach-Umfang), da dort oft globale Angaben wie 'Mit Kupfern von X' oder 'Mit Stahlstichen' stehen."
    )

    for idx, ag in enumerate(kuenstler_agents):
        ag_label = ag["name"] or ag["agent_id"]
        if ag.get("biographical_data"):
            ag_label += f" ({ag['biographical_data']})"
        prefix = f"agent_{idx}"

        questions[f"{prefix}_role_choice"] = {
            "type": "choice",
            "instructions": (
                f"Welche spezifische Rolle hatte die Person '{ag_label}' bei genau dieser Graphik? "
                f"Prüfe Verantwortlichkeitsangabe (responsibility_statement), Titel, Untertitel, "
                f"Incipit, Anmerkungen, den übergeordneten Almanach-Eintrag sowie eventuelle "
                f"Künstler-Signaturen/Inschriften direkt im Scan.{abbrev_hint}{syntax_hint} "
                f"Wähle 'Künstler:in' nur, wenn keine spezifischere Rolle belegbar ist."
            ),
            "criteria": role_criteria,
        }

        for suffix, r_label, r_desc in AGENT_ROLES:
            questions[f"{prefix}_{suffix}"] = {
                "type": "noul",
                "instructions": (
                    f"Hatte die Person '{ag_label}' bei dieser Graphik die Rolle '{r_label}'? "
                    f"(Auch mit Ja beantworten, wenn diese Person explizit mehrere Rollen hatte und '{r_label}' eine davon ist.) "
                    f"Definition: {r_desc}{abbrev_hint}{syntax_hint}"
                ),
                "criteria": {
                    "true_description": f"Es gibt Belege in Metadaten, Almanach-Eintrag oder Scan, dass '{ag_label}' die Rolle '{r_label}' hatte.",
                    "false_description": f"'{ag_label}' hatte nicht die Rolle '{r_label}' oder es gibt keinen Beleg dafür.",
                },
            }

        questions[f"{prefix}_doppelrolle"] = {
            "type": "noul",
            "instructions": (
                f"Gibt es einen EXPLIZITEN Hinweis in den Metadaten oder im Scan, dass genau die Person '{ag_label}' "
                f"bei dieser Graphik MEHRERE verschiedene Rollen gleichzeitig ausgeübt hat (z. B. 'del. et sc.', "
                f"'inv. et sc.', 'gez. u. gest.', 'pinx. et sc.', oder allein stehendes 'fecit'/'fec.'/'fc.'/'fct.' "
                f"= Vorlage und Stich, sofern kein anderer Vorlagenkünstler genannt ist)? "
                f"Wenn ein anderer Künstler für die Vorlage genannt ist (z. B. 'X del. Y fec.'), hat Y KEINE Doppelrolle, sondern nur Stecher:in."
            ),
            "criteria": {
                "true_description": f"Expliziter Beleg für eine Doppelrolle genau von '{ag_label}' (z. B. 'del. et sc.', 'gez. u. gest.', oder alleiniges 'fec.'/'fecit'/'fc.'/'fct.').",
                "false_description": f"'{ag_label}' hat nur eine einzige Rolle oder eine Doppelrolle ist nicht explizit belegt.",
            },
        }

    return questions


def derive_agent_evaluations(
    kuenstler_agents: list[dict[str, Any]], answers: dict[str, Any]
) -> list[dict[str, Any]]:
    evaluations: list[dict[str, Any]] = []
    for idx, ag in enumerate(kuenstler_agents):
        prefix = f"agent_{idx}"
        choice_ans = answers.get(f"{prefix}_role_choice")
        doppel_ans = answers.get(f"{prefix}_doppelrolle")
        noul_answers = {
            suffix: answers.get(f"{prefix}_{suffix}") for suffix, _, _ in AGENT_ROLES
        }

        is_double = bool(doppel_ans and doppel_ans.get("noul", 0.0) >= 0.5)
        suggested: list[str] = []

        if is_double:
            # Collect all specific roles with P(true) >= 0.5, sorted by probability desc
            scored = [
                (ROLE_SUFFIX_TO_LABEL[suffix], ans.get("noul", 0.0))
                for suffix, ans in noul_answers.items()
                if ans and ans.get("noul", 0.0) >= 0.5
            ]
            scored.sort(key=lambda kv: kv[1], reverse=True)
            suggested = [label for label, _ in scored]
            # Ensure choice winner is included if it's a specific role
            if choice_ans:
                winner = choice_ans.get("choice")
                if winner and winner != "Künstler:in" and winner not in suggested:
                    suggested.insert(0, winner)
            # If double role flagged but only 1 role crossed 0.5, add the second-highest noul if >= 0.35
            if len(suggested) < 2:
                all_scored = [
                    (ROLE_SUFFIX_TO_LABEL[suffix], ans.get("noul", 0.0))
                    for suffix, ans in noul_answers.items()
                    if ans
                ]
                all_scored.sort(key=lambda kv: kv[1], reverse=True)
                for label, prob in all_scored:
                    if label not in suggested and prob >= 0.35:
                        suggested.append(label)
                        if len(suggested) >= 2:
                            break
            if len(suggested) < 2:
                is_double = False

        if not suggested:
            winner = choice_ans.get("choice") if choice_ans else "Künstler:in"
            suggested = [winner or "Künstler:in"]

        evaluations.append(
            {
                "agent_index": idx,
                "relation_id": ag["relation_id"],
                "agent_id": ag["agent_id"],
                "name": ag["name"],
                "biographical_data": ag["biographical_data"],
                "profession": ag["profession"],
                "current_role": ag["role"],
                "conjecture": ag["conjecture"],
                "uncertain": ag["uncertain"],
                "suggested_roles": suggested,
                "is_double_role": is_double,
                "choice_answer": choice_ans,
                "noul_answers": noul_answers,
                "doppelrolle_answer": doppel_ans,
            }
        )
    return evaluations


def load_candidates(
    data_dir: Path, files_dir: Path
) -> tuple[list[dict[str, Any]], dict[str, list[dict[str, Any]]]]:
    # 1. Scan R_contents_agents.xml to find all contents with >=1 Künstler:in relation
    all_rels_by_content: dict[str, list[dict[str, Any]]] = {}
    kuenstler_cids: set[str] = set()

    for _, elem in ET.iterparse(data_dir / "R_contents_agents.xml", events=("end",)):
        if elem.tag != "row":
            continue
        cid = elem.findtext("contents") or ""
        rtype = elem.findtext("type") or ""
        rel = {
            "relation_id": elem.findtext("id") or "",
            "agent_id": elem.findtext("agents") or "",
            "role": rtype,
            "conjecture": elem.findtext("conjecture") == "true",
            "uncertain": elem.findtext("uncertain") == "true",
        }
        all_rels_by_content.setdefault(cid, []).append(rel)
        if rtype == "Künstler:in":
            kuenstler_cids.add(cid)
        elem.clear()

    # 2. Scan contents.xml for those contents that also have at least one scan on disk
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

    candidates: list[dict[str, Any]] = []
    for _, elem in ET.iterparse(data_dir / "contents.xml", events=("end",)):
        if elem.tag != "row":
            continue
        cid = elem.findtext("id") or ""
        if cid in kuenstler_cids:
            scans = safe_json_list(elem.findtext("scans"))
            existing_scans = [
                contents_files_root / cid / s
                for s in scans
                if (contents_files_root / cid / s).is_file()
            ]
            if existing_scans:
                row = {f: (elem.findtext(f) or "") for f in fields_to_keep}
                row["scan_paths"] = existing_scans
                candidates.append(row)
        elem.clear()

    rels_for_candidates = {c["id"]: all_rels_by_content.get(c["id"], []) for c in candidates}
    return candidates, rels_for_candidates


def enrich_entries_and_agents(
    sampled: list[dict[str, Any]],
    rels_by_content: dict[str, list[dict[str, Any]]],
    data_dir: Path,
) -> tuple[dict[str, dict[str, Any]], dict[str, list[dict[str, Any]]]]:
    entry_ids = {r["entries"] for r in sampled if r.get("entries")}
    agent_ids = {
        rel["agent_id"]
        for r in sampled
        for rel in rels_by_content.get(r["id"], [])
        if rel.get("agent_id")
    }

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

    enriched_agents_by_content: dict[str, list[dict[str, Any]]] = {}
    for r in sampled:
        cid = r["id"]
        enriched = []
        for rel in rels_by_content.get(cid, []):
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

    return entries_by_id, enriched_agents_by_content


def format_metadata_text(
    content: dict[str, Any], entry: dict[str, Any], agents: list[dict[str, Any]]
) -> str:
    lines: list[str] = ["Metadaten zum Graphik-Eintrag aus dem Musenalmanach-Katalog:"]
    pairs = [
        ("Musenalm-ID", content.get("musenalm_id")),
        ("Erscheinungsjahr", content.get("year") or entry.get("year")),
        ("Inhaltstyp", content.get("musenalm_type")),
        ("Bevorzugter Titel", content.get("preferred_title")),
        ("Titelangabe", content.get("title_statement")),
        ("Untertitel", content.get("subtitle_statement")),
        ("Incipit", content.get("incipit_statement")),
        ("Verantwortlichkeitsangabe", content.get("responsibility_statement")),
        ("Anmerkung", content.get("annotation")),
        ("Umfang", content.get("extent")),
        ("Maße", content.get("dimensions")),
        ("Ortsangabe", content.get("place_statement")),
        ("Verlags-/Erscheinungsangabe", content.get("publication_statement")),
        ("Almanach (Band)", entry.get("preferred_title")),
        ("Almanach-Titelblatt", entry.get("title_statement")),
        (
            "Almanach-Verantwortlichkeit",
            ""
            if (entry.get("responsibility_statement") or "").strip().lower() == "unbezeichnet"
            else entry.get("responsibility_statement"),
        ),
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
        lines.append("- Verknüpfte Personen/Institutionen in der Datenbank:")
        for a in agents:
            desc = a["name"] or a["agent_id"]
            details = [
                x
                for x in (
                    f"aktuell: {a['role']}" if a.get("role") else "",
                    a.get("profession"),
                    a.get("biographical_data"),
                    "Konjektur" if a.get("conjecture") else "",
                    "unsicher" if a.get("uncertain") else "",
                )
                if x
            ]
            lines.append(f"  * {desc} ({', '.join(details)})")

    return "\n".join(lines)


def classify_one(
    idx: int,
    row: dict[str, Any],
    entry: dict[str, Any],
    all_agents: list[dict[str, Any]],
    images_dir: Path,
    abbrevs_summary: str,
    api_key: str,
    resolution: str,
) -> dict[str, Any]:
    content_id = row["id"]
    musenalm_id = row["musenalm_id"]
    scan_paths: list[Path] = row["scan_paths"]
    kuenstler_agents = [a for a in all_agents if a.get("role") == "Künstler:in"]

    copied_images: list[dict[str, Any]] = []
    input_blocks: list[dict[str, Any]] = []

    metadata_text = format_metadata_text(row, entry, all_agents)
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

    questions = build_questions_for_item(kuenstler_agents, abbrevs_summary)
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

    agent_evaluations = (
        derive_agent_evaluations(kuenstler_agents, decision_dump.get("answers", {}))
        if decision_dump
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
        "sample_index": idx,
        "content_id": content_id,
        "musenalm_id": musenalm_id,
        "images": copied_images,
        "metadata": {
            "content": clean_content,
            "entry": clean_entry,
            "agents": all_agents,
            "metadata_text": metadata_text,
        },
        "agent_evaluations": agent_evaluations,
        "latency_ms": latency_ms,
        "decision_response": decision_dump,
        "error": error_msg,
    }


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Classify Künstler:in agent roles and Graphik media type via Gemini Decisions API."
    )
    parser.add_argument("--sample-size", type=int, default=200)
    parser.add_argument("--seed", type=int, default=None)
    parser.add_argument("--append", action="store_true")
    parser.add_argument("--workers", type=int, default=12)
    parser.add_argument(
        "--resolution",
        default="high",
        choices=("default", "low", "medium", "high", "ultra_high"),
    )
    parser.add_argument("--import-dir", type=Path, default=DEFAULT_IMPORT_DIR)
    parser.add_argument("--results-dir", type=Path, default=DEFAULT_RESULTS_DIR)
    parser.add_argument("--env-file", type=Path, default=DEFAULT_ENV_FILE)
    parser.add_argument("--abbrevs-file", type=Path, default=DEFAULT_ABBREVS_FILE)
    args = parser.parse_args()

    api_key = load_api_key(args.env_file)
    data_dir, files_dir = detect_import_dirs(args.import_dir)
    abbrevs_summary = format_abbrevs_summary(args.abbrevs_file)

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
    print(f"Abbrevs  : {abbrevs_summary}")
    print("Scanning R_contents_agents.xml and contents.xml for Künstler:in contents with scans...")

    all_candidates, rels_by_content = load_candidates(data_dir, files_dir)
    candidates = [c for c in all_candidates if c["id"] not in seen_ids]
    print(
        f"Found {len(all_candidates)} Künstler:in contents with scans "
        f"({len(candidates)} available after excluding {len(seen_ids)} existing)."
    )

    if len(candidates) < args.sample_size:
        raise SystemExit(
            f"Requested {args.sample_size} items, but only {len(candidates)} available."
        )

    seed = args.seed if args.seed is not None else random.SystemRandom().randint(1, 2**31 - 1)
    rng = random.Random(seed)
    sampled = rng.sample(candidates, args.sample_size)

    print(f"Selected {len(sampled)} items (seed={seed}). Loading linked entries & agents...")
    entries_by_id, enriched_agents_by_content = enrich_entries_and_agents(
        sampled, rels_by_content, data_dir
    )

    if not args.append and images_dir.exists():
        shutil.rmtree(images_dir)
    images_dir.mkdir(parents=True, exist_ok=True)

    print(f"Calling Gemini Decisions API ({MODEL_NAME}) with {args.workers} workers...")
    new_results: list[dict[str, Any] | None] = [None] * len(sampled)
    t_start = time.perf_counter()

    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as pool:
        future_map = {}
        for offset, row in enumerate(sampled):
            sample_idx = start_index + offset
            entry = entries_by_id.get(row.get("entries", ""), {})
            all_agents = enriched_agents_by_content.get(row["id"], [])
            fut = pool.submit(
                classify_one,
                sample_idx,
                row,
                entry,
                all_agents,
                images_dir,
                abbrevs_summary,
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
                mc = item_result["decision_response"]["answers"]["media_choice"]
                role_str = ", ".join(
                    f"{ev['name'].split(',')[0]}={'+'.join(ev['suggested_roles'])}"
                    for ev in item_result["agent_evaluations"]
                )
                status = f"{mc['choice']} ({mc['confidence'] * 100:.0f}%) | {role_str}"
            print(
                f"[{completed:03d}/{len(sampled)}] #{item_result['sample_index']:04d} "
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
            "total_kuenstler_contents_with_scans": len(all_candidates),
            "seed": seed,
            "batches": batches,
            "resolution": args.resolution,
            "elapsed_seconds": total_s,
            "import_data_dir": data_dir.name,
            "import_files_dir": files_dir.name,
            "abbrevs_summary": abbrevs_summary,
        },
        "items": final_items,
    }

    results_json_path.write_text(
        json.dumps(output_payload, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )

    build_roles_viewer(results_dir)

    new_errors = sum(1 for item in final_new_items if item["error"])
    media_counts: dict[str, int] = {}
    role_counts: dict[str, int] = {}
    double_count = 0
    total_rels = 0
    for item in final_items:
        if item["error"]:
            media_counts["ERROR"] = media_counts.get("ERROR", 0) + 1
            continue
        mc = item["decision_response"]["answers"]["media_choice"]["choice"]
        media_counts[mc] = media_counts.get(mc, 0) + 1
        for ev in item["agent_evaluations"]:
            total_rels += 1
            if ev["is_double_role"]:
                double_count += 1
            for r in ev["suggested_roles"]:
                role_counts[r] = role_counts.get(r, 0) + 1

    print(
        f"\nDone in {total_s}s. Errors: {new_errors}/{len(final_new_items)} "
        f"(total contents: {len(final_items)}, Künstler:in relations: {total_rels}, double roles: {double_count})"
    )
    print("Media distribution:", json.dumps(media_counts, ensure_ascii=False))
    print("Role assignments  :", json.dumps(role_counts, ensure_ascii=False))
    print(f"Results JSON : {results_json_path}")
    print(f"Review page  : {results_dir / 'index.html'}")
    if new_errors:
        sys.exit(1)


if __name__ == "__main__":
    main()
