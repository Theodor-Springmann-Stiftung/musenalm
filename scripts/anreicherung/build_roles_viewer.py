#!/usr/bin/env python3
"""Generate a standalone side-by-side HTML review viewer for agent roles + media type."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

HTML_TEMPLATE = """<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Musenalm – Künstler:in Rollen &amp; Technik (Gemini Decisions Review)</title>
  <style>
    :root {
      --bg: #f6f4ef;
      --surface: #ffffff;
      --surface-alt: #faf8f4;
      --border: #ddd6c9;
      --text: #221f1a;
      --muted: #6c6558;
      --accent: #2c5282;
      --accent-soft: #ebf3fa;
      --ok: #276749;
      --ok-bg: #e6f4ea;
      --warn: #975a16;
      --warn-bg: #fef5e7;
      --bad: #9b2c2c;
      --bad-bg: #fde8e8;
      --shadow: 0 2px 10px rgba(34, 31, 26, 0.06);
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
      background: var(--bg);
      color: var(--text);
      line-height: 1.45;
    }
    header {
      position: sticky;
      top: 0;
      z-index: 20;
      background: rgba(255, 255, 255, 0.97);
      backdrop-filter: blur(8px);
      border-bottom: 1px solid var(--border);
      padding: 12px 20px;
    }
    .header-inner {
      max-width: 1520px;
      margin: 0 auto;
      display: flex;
      flex-direction: column;
      gap: 8px;
    }
    .header-top {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      justify-content: space-between;
      gap: 8px 20px;
    }
    h1 { margin: 0; font-size: 1.2rem; letter-spacing: -0.01em; }
    .run-meta {
      font-size: 0.82rem;
      color: var(--muted);
      display: flex;
      flex-wrap: wrap;
      gap: 12px;
    }
    .controls-row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px 12px;
    }
    .chip-group {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 5px;
    }
    .group-label {
      font-size: 0.76rem;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--muted);
      font-weight: 600;
      margin-right: 2px;
    }
    .chip {
      border: 1px solid var(--border);
      background: var(--surface-alt);
      color: var(--text);
      padding: 3px 9px;
      border-radius: 999px;
      font-size: 0.8rem;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 5px;
    }
    .chip:hover { border-color: var(--accent); }
    .chip.active {
      background: var(--accent);
      border-color: var(--accent);
      color: #fff;
    }
    .chip .count {
      opacity: 0.8;
      font-variant-numeric: tabular-nums;
      font-size: 0.75rem;
    }
    .spacer { flex: 1; }
    input[type="search"], select, button.btn {
      font-size: 0.84rem;
      padding: 5px 10px;
      border: 1px solid var(--border);
      border-radius: 6px;
      background: #fff;
      color: var(--text);
    }
    input[type="search"] { min-width: 240px; }
    button.btn { cursor: pointer; }
    button.btn:hover { border-color: var(--accent); color: var(--accent); }
    button.btn:disabled { opacity: 0.45; cursor: not-allowed; }
    main {
      max-width: 1520px;
      margin: 16px auto 60px;
      padding: 0 20px;
      display: flex;
      flex-direction: column;
      gap: 16px;
    }
    .status-line {
      font-size: 0.86rem;
      color: var(--muted);
      display: flex;
      justify-content: space-between;
      align-items: center;
      flex-wrap: wrap;
      gap: 8px;
    }
    .pager {
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 8px;
      flex-wrap: wrap;
      font-size: 0.84rem;
      color: var(--muted);
    }
    .card {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 10px;
      box-shadow: var(--shadow);
      overflow: hidden;
      display: grid;
      grid-template-columns: minmax(290px, 38%) 1fr;
    }
    @media (max-width: 1000px) {
      .card { grid-template-columns: 1fr; }
    }
    .image-pane {
      background: #1c1b18;
      padding: 16px;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 10px;
      min-height: 360px;
    }
    .image-pane img {
      max-width: 100%;
      max-height: 640px;
      object-fit: contain;
      border-radius: 4px;
      cursor: zoom-in;
      box-shadow: 0 4px 20px rgba(0, 0, 0, 0.45);
      background: #fff;
    }
    .image-caption {
      color: #c8c2b6;
      font-size: 0.76rem;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      word-break: break-all;
      text-align: center;
    }
    .info-pane {
      padding: 16px 20px;
      display: flex;
      flex-direction: column;
      gap: 12px;
    }
    .card-header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      gap: 12px;
      border-bottom: 1px solid var(--border);
      padding-bottom: 10px;
    }
    .card-title { margin: 0 0 3px; font-size: 1.05rem; }
    .sub-id {
      font-size: 0.78rem;
      color: var(--muted);
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    }
    .resp-banner {
      background: #fffbeb;
      border: 1px solid #f5d68b;
      border-left: 4px solid #d69e2e;
      border-radius: 6px;
      padding: 8px 12px;
      font-size: 0.92rem;
    }
    .resp-banner .lbl {
      font-size: 0.74rem;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: #8c6210;
      font-weight: 700;
      display: block;
      margin-bottom: 2px;
    }
    .resp-banner .val {
      font-weight: 600;
      color: #2b2109;
    }
    .meta-grid {
      display: grid;
      grid-template-columns: max-content 1fr;
      gap: 3px 12px;
      font-size: 0.83rem;
      background: var(--surface-alt);
      border: 1px solid #ece6dc;
      border-radius: 8px;
      padding: 8px 12px;
    }
    .meta-key { color: var(--muted); font-weight: 500; }
    .meta-val { color: var(--text); word-break: break-word; }

    .badge {
      display: inline-block;
      padding: 3px 9px;
      border-radius: 999px;
      font-weight: 600;
      font-size: 0.82rem;
      border: 1px solid transparent;
      white-space: nowrap;
    }
    .badge.media-Stich { background: #e8f1fa; color: #1d4e89; border-color: #b7d2ef; }
    .badge.media-Lithographie { background: #e6f4ea; color: #1e6b43; border-color: #b4dfc3; }
    .badge.media-Zeichnung { background: #fef3c7; color: #92400e; border-color: #fcd34d; }
    .badge.media-Malerei { background: #fce7f3; color: #9d174d; border-color: #f9a8d4; }
    .badge.media-Sonstiges { background: #f3f4f6; color: #374151; border-color: #d1d5db; }

    .badge.role-Stecher { background: #e8f1fa; color: #1d4e89; border-color: #b7d2ef; }
    .badge.role-Zeichner { background: #fef3c7; color: #92400e; border-color: #fcd34d; }
    .badge.role-Maler { background: #fce7f3; color: #9d174d; border-color: #f9a8d4; }
    .badge.role-Lithograph { background: #e6f4ea; color: #1e6b43; border-color: #b4dfc3; }
    .badge.role-Druck { background: #ede9fe; color: #5b21b6; border-color: #c4b5fd; }
    .badge.role-Kuenstler { background: #f3f4f6; color: #4b5563; border-color: #d1d5db; }
    .badge.role-Doppel { background: #fff0e6; color: #b45309; border-color: #f6ad55; font-size: 0.74rem; }
    .badge.cat-ERROR { background: var(--bad-bg); color: var(--bad); border-color: #f8b4b4; }

    .section-box {
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 10px 12px;
      background: #fff;
    }
    .section-title {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 8px;
      margin-bottom: 8px;
    }
    .section-title h3 {
      margin: 0;
      font-size: 0.82rem;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--muted);
    }
    .two-col {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 12px;
    }
    @media (max-width: 1260px) {
      .two-col { grid-template-columns: 1fr; }
    }
    .sub-heading {
      font-size: 0.74rem;
      text-transform: uppercase;
      letter-spacing: 0.03em;
      color: var(--muted);
      margin-bottom: 6px;
      font-weight: 600;
    }
    .agents-list {
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    .agent-card {
      border: 1px solid #e2dbcf;
      border-radius: 8px;
      padding: 10px 12px;
      background: #fcfbf9;
    }
    .agent-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 8px;
      margin-bottom: 8px;
      padding-bottom: 6px;
      border-bottom: 1px solid #ece6dc;
    }
    .agent-name {
      font-weight: 700;
      font-size: 0.94rem;
    }
    .agent-sub {
      font-size: 0.78rem;
      color: var(--muted);
      margin-left: 6px;
    }
    .role-badges {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 5px;
    }
    .arrow { color: var(--muted); font-size: 0.82rem; }
    .bar-row {
      display: grid;
      grid-template-columns: 108px 1fr 50px;
      align-items: center;
      gap: 8px;
      margin-bottom: 5px;
      font-size: 0.81rem;
    }
    .bar-row:last-child { margin-bottom: 0; }
    .bar-label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .bar-label.is-winner { font-weight: 700; color: var(--text); }
    .bar-track {
      height: 8px;
      background: #eeeae1;
      border-radius: 999px;
      overflow: hidden;
    }
    .bar-fill { height: 100%; border-radius: 999px; background: #7da0c4; }
    .bar-fill.high { background: #2c5282; }
    .bar-fill.yes { background: #2f855a; }
    .bar-fill.mid { background: #d69e2e; }
    .bar-fill.low { background: #cbd5e0; }
    .bar-fill.double { background: #c05621; }
    .bar-pct {
      text-align: right;
      font-variant-numeric: tabular-nums;
      color: var(--muted);
      font-size: 0.79rem;
    }
    .bar-pct.strong { color: var(--text); font-weight: 600; }

    .review-bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px;
      padding-top: 8px;
      border-top: 1px dashed var(--border);
    }
    .review-btn {
      font-size: 0.78rem;
      padding: 4px 9px;
      border-radius: 6px;
      border: 1px solid var(--border);
      background: #fff;
      cursor: pointer;
    }
    .review-btn.active-ok { background: var(--ok-bg); color: var(--ok); border-color: #9ae6b4; font-weight: 600; }
    .review-btn.active-wrong { background: var(--bad-bg); color: var(--bad); border-color: #feb2b2; font-weight: 600; }
    .review-btn.active-unsure { background: var(--warn-bg); color: var(--warn); border-color: #fbd38d; font-weight: 600; }
    .review-note {
      flex: 1;
      min-width: 180px;
      font-size: 0.8rem;
      padding: 4px 8px;
      border: 1px solid var(--border);
      border-radius: 6px;
    }
    details {
      font-size: 0.8rem;
      border: 1px solid #ece6dc;
      border-radius: 6px;
      padding: 5px 10px;
      background: var(--surface-alt);
    }
    summary { cursor: pointer; color: var(--muted); font-weight: 500; }
    pre {
      margin: 8px 0 0;
      white-space: pre-wrap;
      word-break: break-word;
      font-size: 0.74rem;
      max-height: 300px;
      overflow: auto;
      background: #fff;
      padding: 8px;
      border-radius: 6px;
      border: 1px solid #e5dfd3;
    }
    .lightbox {
      position: fixed;
      inset: 0;
      background: rgba(15, 14, 12, 0.9);
      display: none;
      align-items: center;
      justify-content: center;
      z-index: 100;
      padding: 24px;
      cursor: zoom-out;
    }
    .lightbox.open { display: flex; }
    .lightbox img {
      max-width: 96vw;
      max-height: 94vh;
      object-fit: contain;
      background: #fff;
      border-radius: 4px;
    }
    .error-box {
      padding: 10px 12px;
      background: var(--bad-bg);
      color: var(--bad);
      border: 1px solid #feb2b2;
      border-radius: 6px;
      font-size: 0.84rem;
    }
  </style>
</head>
<body>
  <header>
    <div class="header-inner">
      <div class="header-top">
        <h1>Musenalm &mdash; K&uuml;nstler:in Rollen &amp; Technik (Gemini Decisions Review)</h1>
        <div class="run-meta" id="run-meta"></div>
      </div>
      <div class="controls-row">
        <div class="chip-group" id="media-chips"></div>
        <div class="chip-group" id="role-chips"></div>
      </div>
      <div class="controls-row">
        <input type="search" id="search-input" placeholder="Suche (Name, Verantwortlichkeit, Titel, ID, Jahr, Anmerkung...)" />
        <select id="sort-select">
          <option value="index">Reihenfolge (Sample)</option>
          <option value="agent-conf-asc">Niedrigste Rollen-Konfidenz zuerst</option>
          <option value="media-conf-asc">Niedrigste Technik-Konfidenz zuerst</option>
          <option value="agents-desc">Meiste Beteiligte zuerst</option>
          <option value="year-asc">Jahr aufsteigend</option>
          <option value="year-desc">Jahr absteigend</option>
        </select>
        <div class="spacer"></div>
        <button class="btn" id="export-review-btn">Review exportieren</button>
      </div>
    </div>
  </header>

  <main>
    <div class="status-line">
      <span id="visible-count">Lade Daten...</span>
      <span id="review-summary"></span>
    </div>
    <div class="pager" id="pager-top"></div>
    <div id="cards"></div>
    <div class="pager" id="pager-bottom"></div>
  </main>

  <div class="lightbox" id="lightbox">
    <img id="lightbox-img" alt="Zoom-Ansicht" />
  </div>

  <script src="results_data.js"></script>
  <script>
    const MEDIA_ORDER = ["Stich", "Lithographie", "Zeichnung", "Malerei", "Sonstiges"];
    const MEDIA_NOULS = [
      { key: "media_ist_stich", label: "Stich" },
      { key: "media_ist_lithographie", label: "Lithographie" },
      { key: "media_ist_zeichnung", label: "Zeichnung" },
      { key: "media_ist_malerei", label: "Malerei" },
    ];
    const ROLE_ORDER = ["Stecher:in", "Zeichner:in", "Maler:in", "Lithograph:in", "Druck", "Künstler:in"];
    const ROLE_NOULS = [
      { suffix: "ist_stecher", label: "Stecher:in" },
      { suffix: "ist_zeichner", label: "Zeichner:in" },
      { suffix: "ist_maler", label: "Maler:in" },
      { suffix: "ist_lithograph", label: "Lithograph:in" },
      { suffix: "ist_druck", label: "Druck" },
    ];
    const STORAGE_KEY = "musenalm_roles_media_review_v1";
    const PAGE_SIZE = 50;

    let rawData = null;
    let activeMedia = "ALL";
    let activeRole = "ALL";
    let currentPage = 1;
    let reviewState = {};

    try {
      reviewState = JSON.parse(localStorage.getItem(STORAGE_KEY) || "{}");
    } catch {
      reviewState = {};
    }

    function saveReview() {
      try {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(reviewState));
      } catch {}
      renderReviewSummary();
    }

    function esc(str) {
      return String(str ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;");
    }

    function pct(val) {
      if (typeof val !== "number" || Number.isNaN(val)) return "–";
      return (val * 100).toFixed(1) + "%";
    }

    function roleCssClass(role) {
      if (role === "Stecher:in") return "role-Stecher";
      if (role === "Zeichner:in") return "role-Zeichner";
      if (role === "Maler:in") return "role-Maler";
      if (role === "Lithograph:in") return "role-Lithograph";
      if (role === "Druck") return "role-Druck";
      return "role-Kuenstler";
    }

    function getMediaChoice(item) {
      return item?.decision_response?.answers?.media_choice || null;
    }

    function getMinAgentConf(item) {
      const evals = item?.agent_evaluations || [];
      if (!evals.length) return 1;
      return Math.min(...evals.map((a) => a?.choice_answer?.confidence ?? 0));
    }

    function renderHeader() {
      const meta = rawData.run_metadata || {};
      const items = rawData.items || [];
      const okCount = items.filter((i) => !i.error).length;
      const totalRels = items.reduce((acc, i) => acc + (i.agent_evaluations || []).length, 0);
      const avgMs = Math.round(
        items.reduce((acc, i) => acc + (i.latency_ms || 0), 0) / Math.max(1, items.length)
      );
      const totalInputTokens = items.reduce(
        (acc, i) => acc + (i?.decision_response?.usage?.total_input_tokens || 0),
        0
      );

      document.getElementById("run-meta").innerHTML = [
        `<span><strong>Modell:</strong> ${esc(meta.model || "")}</span>`,
        `<span><strong>Contents:</strong> ${okCount}/${items.length}</span>`,
        `<span><strong>Künstler:in-Relationen:</strong> ${totalRels}</span>`,
        `<span><strong>Ø Latenz:</strong> ${avgMs} ms</span>`,
        totalInputTokens ? `<span><strong>Input-Tokens:</strong> ${totalInputTokens.toLocaleString("de-DE")}</span>` : "",
      ].filter(Boolean).join("");

      const mediaCounts = { ALL: items.length };
      for (const m of MEDIA_ORDER) mediaCounts[m] = 0;
      for (const item of items) {
        const mc = getMediaChoice(item);
        if (mc?.choice) mediaCounts[mc.choice] = (mediaCounts[mc.choice] || 0) + 1;
      }

      const roleCounts = { ALL: items.length, DOUBLE: 0 };
      for (const r of ROLE_ORDER) roleCounts[r] = 0;
      for (const item of items) {
        const evals = item.agent_evaluations || [];
        const rolesPresent = new Set();
        let hasDouble = false;
        for (const ev of evals) {
          for (const r of ev.suggested_roles || []) rolesPresent.add(r);
          if (ev.is_double_role) hasDouble = true;
        }
        for (const r of rolesPresent) roleCounts[r] = (roleCounts[r] || 0) + 1;
        if (hasDouble) roleCounts.DOUBLE += 1;
      }

      const mediaEl = document.getElementById("media-chips");
      mediaEl.innerHTML = `<span class="group-label">Technik:</span>` +
        ["ALL", ...MEDIA_ORDER]
          .map((cat) => {
            const label = cat === "ALL" ? "Alle" : cat;
            const active = activeMedia === cat ? "active" : "";
            return `<button class="chip ${active}" data-media="${esc(cat)}">${esc(label)} <span class="count">${mediaCounts[cat] || 0}</span></button>`;
          })
          .join("");

      mediaEl.querySelectorAll(".chip").forEach((btn) => {
        btn.addEventListener("click", () => {
          activeMedia = btn.dataset.media;
          currentPage = 1;
          renderHeader();
          renderCards();
        });
      });

      const roleEl = document.getElementById("role-chips");
      roleEl.innerHTML = `<span class="group-label">Rolle (im Eintrag):</span>` +
        ["ALL", ...ROLE_ORDER, "DOUBLE"]
          .map((cat) => {
            const label = cat === "ALL" ? "Alle" : cat === "DOUBLE" ? "Doppelrolle" : cat;
            const active = activeRole === cat ? "active" : "";
            return `<button class="chip ${active}" data-role="${esc(cat)}">${esc(label)} <span class="count">${roleCounts[cat] || 0}</span></button>`;
          })
          .join("");

      roleEl.querySelectorAll(".chip").forEach((btn) => {
        btn.addEventListener("click", () => {
          activeRole = btn.dataset.role;
          currentPage = 1;
          renderHeader();
          renderCards();
        });
      });
    }

    function renderReviewSummary() {
      const vals = Object.values(reviewState);
      const ok = vals.filter((v) => v.verdict === "ok").length;
      const wrong = vals.filter((v) => v.verdict === "wrong").length;
      const unsure = vals.filter((v) => v.verdict === "unsure").length;
      const total = ok + wrong + unsure;
      document.getElementById("review-summary").textContent = total
        ? `Bewertet: ${total} (Korrekt: ${ok}, Falsch: ${wrong}, Unsicher: ${unsure})`
        : "Noch keine Bewertungen markiert";
    }

    function matchesSearch(item, q) {
      if (!q) return true;
      const needle = q.toLowerCase();
      const c = item.metadata?.content || {};
      const e = item.metadata?.entry || {};
      const hay = [
        item.content_id,
        item.musenalm_id,
        c.preferred_title,
        c.title_statement,
        c.subtitle_statement,
        c.incipit_statement,
        c.responsibility_statement,
        c.annotation,
        c.year,
        e.preferred_title,
        e.title_statement,
        getMediaChoice(item)?.choice,
        ...(item.agent_evaluations || []).flatMap((a) => [a.name, ...(a.suggested_roles || [])]),
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return hay.includes(needle);
    }

    function sortItems(items, mode) {
      const copy = [...items];
      if (mode === "index") return copy;
      if (mode === "agent-conf-asc") return copy.sort((a, b) => getMinAgentConf(a) - getMinAgentConf(b));
      if (mode === "media-conf-asc") return copy.sort((a, b) => (getMediaChoice(a)?.confidence ?? -1) - (getMediaChoice(b)?.confidence ?? -1));
      if (mode === "agents-desc") return copy.sort((a, b) => (b.agent_evaluations?.length || 0) - (a.agent_evaluations?.length || 0));
      if (mode === "year-asc") return copy.sort((a, b) => Number(a.metadata?.content?.year || 9999) - Number(b.metadata?.content?.year || 9999));
      if (mode === "year-desc") return copy.sort((a, b) => Number(b.metadata?.content?.year || 0) - Number(a.metadata?.content?.year || 0));
      return copy;
    }

    function renderPager(elId, totalPages) {
      const el = document.getElementById(elId);
      if (totalPages <= 1) {
        el.innerHTML = "";
        return;
      }
      el.innerHTML = `
        <button class="btn" data-go="1" ${currentPage <= 1 ? "disabled" : ""}>« Erste</button>
        <button class="btn" data-go="${currentPage - 1}" ${currentPage <= 1 ? "disabled" : ""}>‹ Zurück</button>
        <span>Seite <strong>${currentPage}</strong> von <strong>${totalPages}</strong> (${PAGE_SIZE} pro Seite)</span>
        <button class="btn" data-go="${currentPage + 1}" ${currentPage >= totalPages ? "disabled" : ""}>Weiter ›</button>
        <button class="btn" data-go="${totalPages}" ${currentPage >= totalPages ? "disabled" : ""}>Letzte »</button>
      `;
      el.querySelectorAll("button[data-go]").forEach((btn) => {
        btn.addEventListener("click", () => {
          currentPage = Number(btn.dataset.go);
          renderCards();
          window.scrollTo({ top: 0, behavior: "smooth" });
        });
      });
    }

    function renderCards() {
      const searchQ = document.getElementById("search-input").value.trim();
      const sortMode = document.getElementById("sort-select").value;

      let items = (rawData.items || []).filter((item) => {
        const mc = getMediaChoice(item);
        if (activeMedia !== "ALL" && mc?.choice !== activeMedia) return false;
        if (activeRole !== "ALL") {
          const evals = item.agent_evaluations || [];
          if (activeRole === "DOUBLE") {
            if (!evals.some((ev) => ev.is_double_role)) return false;
          } else {
            if (!evals.some((ev) => (ev.suggested_roles || []).includes(activeRole))) return false;
          }
        }
        return matchesSearch(item, searchQ);
      });

      items = sortItems(items, sortMode);
      const totalFiltered = items.length;
      const totalPages = Math.max(1, Math.ceil(totalFiltered / PAGE_SIZE));
      if (currentPage > totalPages) currentPage = totalPages;
      const start = (currentPage - 1) * PAGE_SIZE;
      const pageItems = items.slice(start, start + PAGE_SIZE);

      document.getElementById("visible-count").textContent =
        totalFiltered > 0
          ? `Angezeigt: ${start + 1}–${start + pageItems.length} von ${totalFiltered} gefilterten (${(rawData.items || []).length} gesamt)`
          : `Angezeigt: 0 von ${(rawData.items || []).length} Einträgen`;

      renderPager("pager-top", totalPages);
      renderPager("pager-bottom", totalPages);

      const container = document.getElementById("cards");
      container.innerHTML = pageItems.map((item) => renderCardHTML(item)).join("");

      container.querySelectorAll(".image-pane img").forEach((img) => {
        img.addEventListener("click", () => openLightbox(img.src));
      });
      container.querySelectorAll(".review-btn").forEach((btn) => {
        btn.addEventListener("click", () => {
          const id = btn.dataset.id;
          const verdict = btn.dataset.verdict;
          const current = reviewState[id] || {};
          if (current.verdict === verdict) delete current.verdict;
          else current.verdict = verdict;
          reviewState[id] = current;
          saveReview();
          renderCards();
        });
      });
      container.querySelectorAll(".review-note").forEach((input) => {
        input.addEventListener("input", () => {
          const id = input.dataset.id;
          reviewState[id] = { ...(reviewState[id] || {}), note: input.value };
          saveReview();
        });
      });
    }

    function renderCardHTML(item) {
      const c = item.metadata?.content || {};
      const e = item.metadata?.entry || {};
      const mc = getMediaChoice(item);
      const answers = item.decision_response?.answers || {};
      const rev = reviewState[item.content_id] || {};

      const imagesHtml = (item.images || [])
        .map(
          (img) => `
          <img src="${esc(img.relative_path)}" alt="${esc(c.preferred_title || item.content_id)}" loading="lazy" />
          <div class="image-caption">${esc(img.original_filename)} (${Math.round((img.size_bytes || 0) / 1024)} KB)</div>
        `
        )
        .join("");

      const respHtml = c.responsibility_statement
        ? `<div class="resp-banner"><span class="lbl">Verantwortlichkeitsangabe (responsibility_statement)</span><span class="val">${esc(c.responsibility_statement)}</span></div>`
        : "";

      const metaRows = [
        ["Jahr", c.year || e.year],
        ["Typ", c.musenalm_type],
        ["Almanach", e.preferred_title],
        ["Almanach-Titel", e.title_statement && e.title_statement !== e.preferred_title ? e.title_statement : ""],
        ["Almanach-Anmerkung", e.annotation],
        ["Untertitel", c.subtitle_statement],
        ["Incipit", c.incipit_statement],
        ["Anmerkung", c.annotation],
      ].filter(([, v]) => v);

      const metaHtml = metaRows
        .map(([k, v]) => `<div class="meta-key">${esc(k)}</div><div class="meta-val">${esc(v)}</div>`)
        .join("");

      let bodyHtml = "";
      if (item.error) {
        bodyHtml = `<div class="error-box"><strong>API-Fehler:</strong> ${esc(item.error)}</div>`;
      } else {
        const mediaChoiceRows = MEDIA_ORDER.map((opt) => {
          const p = mc?.probabilities?.[opt] ?? 0;
          const isWin = mc?.choice === opt;
          return `
            <div class="bar-row">
              <div class="bar-label ${isWin ? "is-winner" : ""}">${esc(opt)}</div>
              <div class="bar-track"><div class="bar-fill ${isWin ? "high" : ""}" style="width:${(p * 100).toFixed(1)}%"></div></div>
              <div class="bar-pct ${isWin ? "strong" : ""}">${pct(p)}</div>
            </div>
          `;
        }).join("");

        const mediaNoulRows = MEDIA_NOULS.map(({ key, label }) => {
          const p = answers[key]?.noul ?? 0;
          const cls = p >= 0.6 ? "yes" : p >= 0.3 ? "mid" : "low";
          return `
            <div class="bar-row">
              <div class="bar-label ${p >= 0.5 ? "is-winner" : ""}">${esc(label)}</div>
              <div class="bar-track"><div class="bar-fill ${cls}" style="width:${(p * 100).toFixed(1)}%"></div></div>
              <div class="bar-pct ${p >= 0.5 ? "strong" : ""}">${pct(p)}</div>
            </div>
          `;
        }).join("");

        const agentsHtml = (item.agent_evaluations || []).map((ev) => {
          const ch = ev.choice_answer || {};
          const nouls = ev.noul_answers || {};
          const dProb = ev.doppelrolle_answer?.noul ?? 0;
          const roleBadges = (ev.suggested_roles || [])
            .map((r) => `<span class="badge ${roleCssClass(r)}">${esc(r)}</span>`)
            .join(" ");

          const choiceBars = ROLE_ORDER.map((r) => {
            const p = ch?.probabilities?.[r] ?? 0;
            const isWin = ch?.choice === r;
            return `
              <div class="bar-row">
                <div class="bar-label ${isWin ? "is-winner" : ""}">${esc(r)}</div>
                <div class="bar-track"><div class="bar-fill ${isWin ? "high" : ""}" style="width:${(p * 100).toFixed(1)}%"></div></div>
                <div class="bar-pct ${isWin ? "strong" : ""}">${pct(p)}</div>
              </div>
            `;
          }).join("");

          const noulBars = ROLE_NOULS.map(({ suffix, label }) => {
            const p = nouls[suffix]?.noul ?? 0;
            const cls = p >= 0.6 ? "yes" : p >= 0.3 ? "mid" : "low";
            return `
              <div class="bar-row">
                <div class="bar-label ${p >= 0.5 ? "is-winner" : ""}">${esc(label)}</div>
                <div class="bar-track"><div class="bar-fill ${cls}" style="width:${(p * 100).toFixed(1)}%"></div></div>
                <div class="bar-pct ${p >= 0.5 ? "strong" : ""}">${pct(p)}</div>
              </div>
            `;
          }).join("") + `
            <div class="bar-row" style="margin-top:6px;padding-top:5px;border-top:1px dashed #e5dfd3;">
              <div class="bar-label ${dProb >= 0.5 ? "is-winner" : ""}">Doppelrolle</div>
              <div class="bar-track"><div class="bar-fill ${dProb >= 0.5 ? "double" : "low"}" style="width:${(dProb * 100).toFixed(1)}%"></div></div>
              <div class="bar-pct ${dProb >= 0.5 ? "strong" : ""}">${pct(dProb)}</div>
            </div>
          `;

          return `
            <div class="agent-card">
              <div class="agent-header">
                <div>
                  <span class="agent-name">${esc(ev.name || ev.agent_id)}</span>
                  <span class="agent-sub">${esc([ev.biographical_data, ev.profession].filter(Boolean).join(" · "))}</span>
                </div>
                <div class="role-badges">
                  <span class="badge role-Kuenstler">Künstler:in</span>
                  <span class="arrow">→</span>
                  ${roleBadges}
                  ${ev.is_double_role ? '<span class="badge role-Doppel">Doppelrolle</span>' : ""}
                </div>
              </div>
              <div class="two-col">
                <div>
                  <div class="sub-heading">Single Choice (Konfidenz: ${pct(ch?.confidence)})</div>
                  ${choiceBars}
                </div>
                <div>
                  <div class="sub-heading">Ja / Nein (noul P(Ja))</div>
                  ${noulBars}
                </div>
              </div>
            </div>
          `;
        }).join("");

        bodyHtml = `
          <div class="section-box">
            <div class="section-title">
              <h3>Beteiligte K&uuml;nstler:in &rarr; Rollenzuordnung (${(item.agent_evaluations || []).length})</h3>
            </div>
            <div class="agents-list">${agentsHtml}</div>
          </div>

          <div class="section-box">
            <div class="section-title">
              <h3>Medientyp / Technik</h3>
              <span class="badge media-${esc(mc?.choice || "Sonstiges")}">${esc(mc?.choice || "–")} (${pct(mc?.confidence)})</span>
            </div>
            <div class="two-col">
              <div>
                <div class="sub-heading">Single Choice</div>
                ${mediaChoiceRows}
              </div>
              <div>
                <div class="sub-heading">Ja / Nein (noul P(Ja))</div>
                ${mediaNoulRows}
              </div>
            </div>
          </div>
        `;
      }

      return `
        <article class="card">
          <div class="image-pane">${imagesHtml}</div>
          <div class="info-pane">
            <div class="card-header">
              <div>
                <h2 class="card-title">#${esc(item.sample_index)} &middot; ${esc(c.preferred_title || c.title_statement || "[Ohne Titel]")}</h2>
                <div class="sub-id">musenalm_id: ${esc(item.musenalm_id)} &middot; content_id: ${esc(item.content_id)} &middot; ${esc(item.latency_ms ?? "–")} ms</div>
              </div>
              <div>
                <span class="badge media-${esc(mc?.choice || "Sonstiges")}">${esc(mc?.choice || "ERROR")}</span>
              </div>
            </div>

            ${respHtml}
            <div class="meta-grid">${metaHtml}</div>
            ${bodyHtml}

            <div class="review-bar">
              <button class="review-btn ${rev.verdict === "ok" ? "active-ok" : ""}" data-id="${esc(item.content_id)}" data-verdict="ok">✓ Korrekt</button>
              <button class="review-btn ${rev.verdict === "wrong" ? "active-wrong" : ""}" data-id="${esc(item.content_id)}" data-verdict="wrong">✗ Falsch</button>
              <button class="review-btn ${rev.verdict === "unsure" ? "active-unsure" : ""}" data-id="${esc(item.content_id)}" data-verdict="unsure">? Unsicher</button>
              <input class="review-note" type="text" placeholder="Notiz zur Rollen-/Technikzuordnung..." data-id="${esc(item.content_id)}" value="${esc(rev.note || "")}" />
            </div>

            <details>
              <summary>Gesendete Metadaten &amp; vollständige JSON-Antwort</summary>
              <pre>${esc(item.metadata?.metadata_text || "")}</pre>
              <pre>${esc(JSON.stringify(item.decision_response, null, 2))}</pre>
            </details>
          </div>
        </article>
      `;
    }

    function openLightbox(src) {
      const lb = document.getElementById("lightbox");
      document.getElementById("lightbox-img").src = src;
      lb.classList.add("open");
    }

    document.getElementById("lightbox").addEventListener("click", () => {
      document.getElementById("lightbox").classList.remove("open");
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") document.getElementById("lightbox").classList.remove("open");
    });

    document.getElementById("search-input").addEventListener("input", () => { currentPage = 1; renderCards(); });
    document.getElementById("sort-select").addEventListener("change", () => { currentPage = 1; renderCards(); });
    document.getElementById("export-review-btn").addEventListener("click", () => {
      const payload = {
        exported_at: new Date().toISOString(),
        run_metadata: rawData.run_metadata,
        reviews: reviewState,
      };
      const blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "roles_media_review_notes.json";
      a.click();
      URL.revokeObjectURL(url);
    });

    async function init() {
      if (window.MUSENALM_ROLES_DATA) {
        rawData = window.MUSENALM_ROLES_DATA;
      } else {
        const res = await fetch("results.json");
        rawData = await res.json();
      }
      renderHeader();
      renderReviewSummary();
      renderCards();
    }

    init().catch((err) => {
      document.getElementById("visible-count").textContent = "Fehler beim Laden der Ergebnisse: " + err;
    });
  </script>
</body>
</html>
"""


def build_roles_viewer(results_dir: Path) -> None:
    results_json_path = results_dir / "results.json"
    data = json.loads(results_json_path.read_text(encoding="utf-8"))

    js_path = results_dir / "results_data.js"
    js_payload = (
        "window.MUSENALM_ROLES_DATA = "
        + json.dumps(data, ensure_ascii=False, indent=2)
        + ";\n"
    )
    js_path.write_text(js_payload, encoding="utf-8")

    html_path = results_dir / "index.html"
    html_path.write_text(HTML_TEMPLATE, encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description="Build HTML review viewer for roles & media.")
    parser.add_argument(
        "--results-dir",
        type=Path,
        default=Path(__file__).resolve().parent / "results_roles",
    )
    args = parser.parse_args()
    build_roles_viewer(args.results_dir)
    print(f"Viewer written to {args.results_dir / 'index.html'}")


if __name__ == "__main__":
    main()
