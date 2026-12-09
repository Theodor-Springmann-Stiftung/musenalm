#!/usr/bin/env python3
"""Generate a standalone HTML review viewer from results.json."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

HTML_TEMPLATE = """<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Musenalm Graphik – Gemini Decisions Review</title>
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
      background: rgba(255, 255, 255, 0.96);
      backdrop-filter: blur(8px);
      border-bottom: 1px solid var(--border);
      padding: 14px 20px;
    }
    .header-top {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      justify-content: space-between;
      gap: 10px 20px;
      max-width: 1480px;
      margin: 0 auto 10px;
    }
    h1 {
      margin: 0;
      font-size: 1.25rem;
      letter-spacing: -0.01em;
    }
    .run-meta {
      font-size: 0.85rem;
      color: var(--muted);
      display: flex;
      flex-wrap: wrap;
      gap: 12px;
    }
    .controls {
      max-width: 1480px;
      margin: 0 auto;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 10px;
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
    }
    .chip {
      border: 1px solid var(--border);
      background: var(--surface-alt);
      color: var(--text);
      padding: 4px 10px;
      border-radius: 999px;
      font-size: 0.82rem;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 6px;
      transition: all 0.12s ease;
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
      font-size: 0.78rem;
    }
    .spacer { flex: 1; }
    input[type="search"], select, button.btn {
      font-size: 0.86rem;
      padding: 6px 10px;
      border: 1px solid var(--border);
      border-radius: 6px;
      background: #fff;
      color: var(--text);
    }
    input[type="search"] { min-width: 220px; }
    button.btn { cursor: pointer; }
    button.btn:hover { border-color: var(--accent); color: var(--accent); }
    label.toggle {
      font-size: 0.84rem;
      color: var(--muted);
      display: inline-flex;
      align-items: center;
      gap: 5px;
      cursor: pointer;
      user-select: none;
    }
    main {
      max-width: 1480px;
      margin: 18px auto 60px;
      padding: 0 20px;
      display: flex;
      flex-direction: column;
      gap: 18px;
    }
    .status-line {
      font-size: 0.88rem;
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
      gap: 10px;
      flex-wrap: wrap;
      padding: 6px 0;
      font-size: 0.86rem;
      color: var(--muted);
    }
    .pager button:disabled {
      opacity: 0.45;
      cursor: not-allowed;
    }
    .card {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 10px;
      box-shadow: var(--shadow);
      overflow: hidden;
      display: grid;
      grid-template-columns: minmax(300px, 44%) 1fr;
    }
    @media (max-width: 960px) {
      .card { grid-template-columns: 1fr; }
    }
    .image-pane {
      background: #1c1b18;
      padding: 16px;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 12px;
      position: relative;
      min-height: 360px;
    }
    .image-pane img {
      max-width: 100%;
      max-height: 620px;
      object-fit: contain;
      border-radius: 4px;
      cursor: zoom-in;
      box-shadow: 0 4px 20px rgba(0, 0, 0, 0.45);
      background: #fff;
    }
    .image-caption {
      color: #c8c2b6;
      font-size: 0.78rem;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      word-break: break-all;
      text-align: center;
    }
    .info-pane {
      padding: 18px 22px;
      display: flex;
      flex-direction: column;
      gap: 14px;
    }
    .card-header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      gap: 12px;
      border-bottom: 1px solid var(--border);
      padding-bottom: 12px;
    }
    .card-title {
      margin: 0 0 4px;
      font-size: 1.08rem;
    }
    .sub-id {
      font-size: 0.8rem;
      color: var(--muted);
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    }
    .winner-box {
      text-align: right;
      flex-shrink: 0;
    }
    .badge {
      display: inline-block;
      padding: 4px 10px;
      border-radius: 999px;
      font-weight: 600;
      font-size: 0.88rem;
      background: var(--accent-soft);
      color: var(--accent);
      border: 1px solid #bfd7ed;
    }
    .badge.cat-Kupferstich { background: #e8f1fa; color: #1d4e89; border-color: #b7d2ef; }
    .badge.cat-Stahlstich { background: #ede9fe; color: #5b21b6; border-color: #c4b5fd; }
    .badge.cat-Lithographie { background: #e6f4ea; color: #1e6b43; border-color: #b4dfc3; }
    .badge.cat-Zeichnung { background: #fef3c7; color: #92400e; border-color: #fcd34d; }
    .badge.cat-Malerei { background: #fce7f3; color: #9d174d; border-color: #f9a8d4; }
    .badge.cat-Sonstiges { background: #f3f4f6; color: #374151; border-color: #d1d5db; }
    .badge.cat-ERROR { background: var(--bad-bg); color: var(--bad); border-color: #f8b4b4; }
    .conf-line {
      margin-top: 4px;
      font-size: 0.8rem;
      color: var(--muted);
      font-variant-numeric: tabular-nums;
    }
    .mismatch-pill {
      display: inline-block;
      margin-top: 4px;
      font-size: 0.74rem;
      padding: 2px 7px;
      border-radius: 4px;
      background: var(--warn-bg);
      color: var(--warn);
      border: 1px solid #f6d59c;
    }
    .meta-grid {
      display: grid;
      grid-template-columns: max-content 1fr;
      gap: 4px 12px;
      font-size: 0.86rem;
      background: var(--surface-alt);
      border: 1px solid #ece6dc;
      border-radius: 8px;
      padding: 10px 12px;
    }
    .meta-key {
      color: var(--muted);
      font-weight: 500;
    }
    .meta-val {
      color: var(--text);
      word-break: break-word;
    }
    .answers-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 14px;
    }
    @media (max-width: 1200px) {
      .answers-grid { grid-template-columns: 1fr; }
    }
    .panel {
      border: 1px solid var(--border);
      border-radius: 8px;
      padding: 12px 14px;
      background: #fff;
    }
    .panel h3 {
      margin: 0 0 10px;
      font-size: 0.85rem;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--muted);
    }
    .bar-row {
      display: grid;
      grid-template-columns: 108px 1fr 56px;
      align-items: center;
      gap: 8px;
      margin-bottom: 7px;
      font-size: 0.84rem;
    }
    .bar-row:last-child { margin-bottom: 0; }
    .bar-label {
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .bar-label.is-winner { font-weight: 700; color: var(--text); }
    .bar-track {
      height: 10px;
      background: #eeeae1;
      border-radius: 999px;
      overflow: hidden;
    }
    .bar-fill {
      height: 100%;
      border-radius: 999px;
      background: #7da0c4;
    }
    .bar-fill.high { background: #2c5282; }
    .bar-fill.yes { background: #2f855a; }
    .bar-fill.mid { background: #d69e2e; }
    .bar-fill.low { background: #cbd5e0; }
    .bar-pct {
      text-align: right;
      font-variant-numeric: tabular-nums;
      color: var(--muted);
      font-size: 0.82rem;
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
      font-size: 0.8rem;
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
      font-size: 0.82rem;
      padding: 4px 8px;
      border: 1px solid var(--border);
      border-radius: 6px;
    }
    details {
      font-size: 0.82rem;
      border: 1px solid #ece6dc;
      border-radius: 6px;
      padding: 6px 10px;
      background: var(--surface-alt);
    }
    summary {
      cursor: pointer;
      color: var(--muted);
      font-weight: 500;
    }
    pre {
      margin: 8px 0 0;
      white-space: pre-wrap;
      word-break: break-word;
      font-size: 0.76rem;
      max-height: 300px;
      overflow: auto;
      background: #fff;
      padding: 10px;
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
      box-shadow: 0 10px 40px rgba(0, 0, 0, 0.6);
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
    <div class="header-top">
      <h1>Musenalm Graphik &mdash; Gemini Decisions Review</h1>
      <div class="run-meta" id="run-meta"></div>
    </div>
    <div class="controls">
      <div class="chips" id="category-chips"></div>
      <div class="spacer"></div>
      <label class="toggle">
        <input type="checkbox" id="only-mismatch" />
        Nur Abweichung Choice / Ja-Nein
      </label>
      <input type="search" id="search-input" placeholder="Suche (Titel, ID, Jahr, Anmerkung, Person...)" />
      <select id="sort-select">
        <option value="index">Reihenfolge (Sample)</option>
        <option value="conf-asc">Konfidenz aufsteigend (unsicherste zuerst)</option>
        <option value="conf-desc">Konfidenz absteigend</option>
        <option value="year-asc">Jahr aufsteigend</option>
        <option value="year-desc">Jahr absteigend</option>
        <option value="noul-Kupferstich">P(Kupferstich) absteigend</option>
        <option value="noul-Stahlstich">P(Stahlstich) absteigend</option>
        <option value="noul-Lithographie">P(Lithographie) absteigend</option>
        <option value="noul-Zeichnung">P(Zeichnung) absteigend</option>
        <option value="noul-Malerei">P(Malerei) absteigend</option>
      </select>
      <button class="btn" id="export-review-btn" title="Eigene Bewertungen als JSON herunterladen">Review exportieren</button>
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
    const NOUL_KEYS = [
      { key: "ist_kupferstich", label: "Kupferstich" },
      { key: "ist_stahlstich", label: "Stahlstich" },
      { key: "ist_lithographie", label: "Lithographie" },
      { key: "ist_zeichnung", label: "Zeichnung" },
      { key: "ist_malerei", label: "Malerei" },
    ];
    const CHOICE_ORDER = [
      "Kupferstich",
      "Stahlstich",
      "Lithographie",
      "Zeichnung",
      "Malerei",
      "Sonstiges",
    ];
    const STORAGE_KEY = "musenalm_decisions_review_v1";

    let rawData = null;
    let activeCategory = "ALL";
    let reviewState = {};
    let currentPage = 1;
    const PAGE_SIZE = 50;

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

    function getChoice(item) {
      return item?.decision_response?.answers?.technik_choice || null;
    }

    function getNoul(item, key) {
      return item?.decision_response?.answers?.[key] || null;
    }

    function getTopNoul(item) {
      let best = null;
      for (const nk of NOUL_KEYS) {
        const ans = getNoul(item, nk.key);
        if (ans && typeof ans.noul === "number") {
          if (!best || ans.noul > best.prob) {
            best = { label: nk.label, prob: ans.noul };
          }
        }
      }
      return best;
    }

    function hasMismatch(item) {
      const ch = getChoice(item);
      const topNoul = getTopNoul(item);
      if (!ch || !topNoul) return false;
      if (ch.choice === "Sonstiges") {
        return topNoul.prob >= 0.5;
      }
      const corresponding = NOUL_KEYS.find((k) => k.label === ch.choice);
      const corrAns = corresponding ? getNoul(item, corresponding.key) : null;
      const corrLow = corrAns && typeof corrAns.noul === "number" && corrAns.noul < 0.5;
      return topNoul.label !== ch.choice || corrLow;
    }

    function renderHeader() {
      const meta = rawData.run_metadata || {};
      const items = rawData.items || [];
      const okCount = items.filter((i) => !i.error).length;
      const avgMs = Math.round(
        items.reduce((acc, i) => acc + (i.latency_ms || 0), 0) / Math.max(1, items.length)
      );
      const totalInputTokens = items.reduce(
        (acc, i) => acc + (i?.decision_response?.usage?.total_input_tokens || 0),
        0
      );

      document.getElementById("run-meta").innerHTML = [
        `<span><strong>Modell:</strong> ${esc(meta.model || "")}</span>`,
        `<span><strong>Sample:</strong> ${okCount}/${items.length} (Seed ${esc(meta.seed)})</span>`,
        `<span><strong>Auflösung:</strong> ${esc(meta.resolution || "default")}</span>`,
        `<span><strong>Ø Latenz:</strong> ${avgMs} ms</span>`,
        totalInputTokens ? `<span><strong>Input-Tokens:</strong> ${totalInputTokens.toLocaleString("de-DE")}</span>` : "",
      ].filter(Boolean).join("");

      const counts = { ALL: items.length };
      for (const c of CHOICE_ORDER) counts[c] = 0;
      counts.ERROR = 0;
      for (const item of items) {
        const ch = getChoice(item);
        const key = item.error || !ch ? "ERROR" : ch.choice;
        counts[key] = (counts[key] || 0) + 1;
      }

      const chipsEl = document.getElementById("category-chips");
      const allKeys = ["ALL", ...CHOICE_ORDER, ...(counts.ERROR ? ["ERROR"] : [])];
      chipsEl.innerHTML = allKeys
        .map((cat) => {
          const label = cat === "ALL" ? "Alle" : cat;
          const active = activeCategory === cat ? "active" : "";
          return `<button class="chip ${active}" data-cat="${esc(cat)}">${esc(label)} <span class="count">${counts[cat] || 0}</span></button>`;
        })
        .join("");

      chipsEl.querySelectorAll(".chip").forEach((btn) => {
        btn.addEventListener("click", () => {
          activeCategory = btn.dataset.cat;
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
      const el = document.getElementById("review-summary");
      if (!total) {
        el.textContent = "Noch keine Bewertungen markiert";
      } else {
        el.textContent = `Bewertet: ${total} (Korrekt: ${ok}, Falsch: ${wrong}, Unsicher: ${unsure})`;
      }
    }

    function matchesSearch(item, q) {
      if (!q) return true;
      const needle = q.toLowerCase();
      const hay = [
        item.content_id,
        item.musenalm_id,
        item.metadata?.content?.preferred_title,
        item.metadata?.content?.title_statement,
        item.metadata?.content?.responsibility_statement,
        item.metadata?.content?.annotation,
        item.metadata?.content?.year,
        item.metadata?.entry?.preferred_title,
        item.metadata?.entry?.title_statement,
        ...(item.metadata?.agents || []).map((a) => `${a.name} ${a.role}`),
        getChoice(item)?.choice,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return hay.includes(needle);
    }

    function sortItems(items, mode) {
      const copy = [...items];
      if (mode === "index") return copy;
      if (mode === "conf-asc") {
        return copy.sort((a, b) => (getChoice(a)?.confidence ?? -1) - (getChoice(b)?.confidence ?? -1));
      }
      if (mode === "conf-desc") {
        return copy.sort((a, b) => (getChoice(b)?.confidence ?? -1) - (getChoice(a)?.confidence ?? -1));
      }
      if (mode === "year-asc") {
        return copy.sort((a, b) => Number(a.metadata?.content?.year || 9999) - Number(b.metadata?.content?.year || 9999));
      }
      if (mode === "year-desc") {
        return copy.sort((a, b) => Number(b.metadata?.content?.year || 0) - Number(a.metadata?.content?.year || 0));
      }
      if (mode.startsWith("noul-")) {
        const target = mode.slice(5);
        const nk = NOUL_KEYS.find((k) => k.label === target);
        if (nk) {
          return copy.sort((a, b) => (getNoul(b, nk.key)?.noul ?? -1) - (getNoul(a, nk.key)?.noul ?? -1));
        }
      }
      return copy;
    }

    function renderCards() {
      const searchQ = document.getElementById("search-input").value.trim();
      const sortMode = document.getElementById("sort-select").value;
      const onlyMismatch = document.getElementById("only-mismatch").checked;

      let items = (rawData.items || []).filter((item) => {
        const ch = getChoice(item);
        const cat = item.error || !ch ? "ERROR" : ch.choice;
        if (activeCategory !== "ALL" && cat !== activeCategory) return false;
        if (onlyMismatch && !hasMismatch(item)) return false;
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
          : `Angezeigt: 0 von ${(rawData.items || []).length} Graphiken`;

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
          if (current.verdict === verdict) {
            delete current.verdict;
          } else {
            current.verdict = verdict;
          }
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
      const agents = item.metadata?.agents || [];
      const ch = getChoice(item);
      const winner = item.error || !ch ? "ERROR" : ch.choice;
      const mismatch = hasMismatch(item);
      const rev = reviewState[item.content_id] || {};

      const imagesHtml = (item.images || [])
        .map(
          (img) => `
          <img src="${esc(img.relative_path)}" alt="${esc(c.preferred_title || item.content_id)}" loading="lazy" />
          <div class="image-caption">${esc(img.original_filename)} (${Math.round((img.size_bytes || 0) / 1024)} KB)</div>
        `
        )
        .join("");

      const metaRows = [
        ["Jahr", c.year || e.year],
        ["Almanach", e.preferred_title || e.title_statement],
        ["Almanach-Titel", e.title_statement && e.title_statement !== e.preferred_title ? e.title_statement : ""],
        ["Verantwortlichkeit", c.responsibility_statement],
        ["Anmerkung", c.annotation],
        [
          "Beteiligte",
          agents.length
            ? agents.map((a) => `${a.name}${a.role ? " (" + a.role + ")" : ""}`).join("; ")
            : "",
        ],
        ["Umfang / Maße", [c.extent, c.dimensions].filter(Boolean).join(" | ")],
        ["Ort / Verlag", [c.place_statement || e.place_statement, c.publication_statement].filter(Boolean).join(" – ")],
      ].filter(([, v]) => v);

      const metaHtml = metaRows
        .map(([k, v]) => `<div class="meta-key">${esc(k)}</div><div class="meta-val">${esc(v)}</div>`)
        .join("");

      let answersHtml = "";
      if (item.error) {
        answersHtml = `<div class="error-box"><strong>API-Fehler:</strong> ${esc(item.error)}</div>`;
      } else {
        const probs = ch?.probabilities || {};
        const choiceRows = CHOICE_ORDER.map((opt) => {
          const p = probs[opt] ?? 0;
          const isWin = ch?.choice === opt;
          return `
            <div class="bar-row">
              <div class="bar-label ${isWin ? "is-winner" : ""}">${esc(opt)}</div>
              <div class="bar-track"><div class="bar-fill ${isWin ? "high" : ""}" style="width:${(p * 100).toFixed(1)}%"></div></div>
              <div class="bar-pct ${isWin ? "strong" : ""}">${pct(p)}</div>
            </div>
          `;
        }).join("");

        const noulRows = NOUL_KEYS.map(({ key, label }) => {
          const ans = getNoul(item, key);
          const p = ans?.noul ?? 0;
          const cls = p >= 0.6 ? "yes" : p >= 0.3 ? "mid" : "low";
          return `
            <div class="bar-row">
              <div class="bar-label ${p >= 0.5 ? "is-winner" : ""}">${esc(label)}</div>
              <div class="bar-track"><div class="bar-fill ${cls}" style="width:${(p * 100).toFixed(1)}%"></div></div>
              <div class="bar-pct ${p >= 0.5 ? "strong" : ""}">${pct(p)}</div>
            </div>
          `;
        }).join("");

        answersHtml = `
          <div class="answers-grid">
            <div class="panel">
              <h3>Single Choice (technik_choice)</h3>
              ${choiceRows}
            </div>
            <div class="panel">
              <h3>Ja / Nein (noul P(Ja))</h3>
              ${noulRows}
            </div>
          </div>
        `;
      }

      return `
        <article class="card">
          <div class="image-pane">
            ${imagesHtml}
          </div>
          <div class="info-pane">
            <div class="card-header">
              <div>
                <h2 class="card-title">#${esc(item.sample_index)} &middot; ${esc(c.preferred_title || c.title_statement || "[Ohne Titel]")}</h2>
                <div class="sub-id">musenalm_id: ${esc(item.musenalm_id)} &middot; content_id: ${esc(item.content_id)} &middot; ${esc(item.latency_ms ?? "–")} ms</div>
              </div>
              <div class="winner-box">
                <span class="badge cat-${esc(winner)}">${esc(winner)}</span>
                <div class="conf-line">Konfidenz: ${pct(ch?.confidence)}</div>
                ${mismatch ? '<div class="mismatch-pill">Choice ≠ Ja/Nein</div>' : ""}
              </div>
            </div>

            <div class="meta-grid">${metaHtml}</div>

            ${answersHtml}

            <div class="review-bar">
              <button class="review-btn ${rev.verdict === "ok" ? "active-ok" : ""}" data-id="${esc(item.content_id)}" data-verdict="ok">✓ Korrekt</button>
              <button class="review-btn ${rev.verdict === "wrong" ? "active-wrong" : ""}" data-id="${esc(item.content_id)}" data-verdict="wrong">✗ Falsch</button>
              <button class="review-btn ${rev.verdict === "unsure" ? "active-unsure" : ""}" data-id="${esc(item.content_id)}" data-verdict="unsure">? Unsicher</button>
              <input class="review-note" type="text" placeholder="Notiz / tatsächliche Technik..." data-id="${esc(item.content_id)}" value="${esc(rev.note || "")}" />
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

    function openLightbox(src) {
      const lb = document.getElementById("lightbox");
      document.getElementById("lightbox-img").src = src;
      lb.classList.add("open");
    }

    document.getElementById("lightbox").addEventListener("click", () => {
      document.getElementById("lightbox").classList.remove("open");
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        document.getElementById("lightbox").classList.remove("open");
      }
    });

    document.getElementById("search-input").addEventListener("input", () => { currentPage = 1; renderCards(); });
    document.getElementById("sort-select").addEventListener("change", () => { currentPage = 1; renderCards(); });
    document.getElementById("only-mismatch").addEventListener("change", () => { currentPage = 1; renderCards(); });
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
      a.download = "graphik_review_notes.json";
      a.click();
      URL.revokeObjectURL(url);
    });

    async function init() {
      if (window.MUSENALM_DECISIONS_DATA) {
        rawData = window.MUSENALM_DECISIONS_DATA;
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


def build_viewer(results_dir: Path) -> None:
    results_json_path = results_dir / "results.json"
    data = json.loads(results_json_path.read_text(encoding="utf-8"))

    # Write results_data.js so index.html works directly via file:// without CORS errors.
    js_path = results_dir / "results_data.js"
    js_payload = "window.MUSENALM_DECISIONS_DATA = " + json.dumps(
        data, ensure_ascii=False, indent=2
    ) + ";\n"
    js_path.write_text(js_payload, encoding="utf-8")

    html_path = results_dir / "index.html"
    html_path.write_text(HTML_TEMPLATE, encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description="Build HTML review viewer from results.json")
    parser.add_argument(
        "--results-dir",
        type=Path,
        default=Path(__file__).resolve().parent / "results",
        help="Directory containing results.json",
    )
    args = parser.parse_args()
    build_viewer(args.results_dir)
    print(f"Viewer written to {args.results_dir / 'index.html'}")


if __name__ == "__main__":
    main()
