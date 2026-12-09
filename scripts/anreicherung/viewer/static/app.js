(() => {
  const MEDIA_ORDER = ["Stich", "Lithographie", "Zeichnung", "Malerei", "Sonstiges"];
  const MEDIA_NOULS = [
    { key: "media_ist_stich", label: "Stich" },
    { key: "media_ist_lithographie", label: "Lithographie" },
    { key: "media_ist_zeichnung", label: "Zeichnung" },
    { key: "media_ist_malerei", label: "Malerei" },
  ];
  const ROLE_ORDER = [
    "Stecher:in",
    "Zeichner:in",
    "Maler:in",
    "Lithograph:in",
    "Druck",
    "Künstler:in",
  ];
  const ROLE_NOULS = [
    { suffix: "ist_stecher", label: "Stecher:in" },
    { suffix: "ist_zeichner", label: "Zeichner:in" },
    { suffix: "ist_maler", label: "Maler:in" },
    { suffix: "ist_lithograph", label: "Lithograph:in" },
    { suffix: "ist_druck", label: "Druck" },
  ];

  const state = {
    abbrevs: [],
    agents: [],
    allItems: [],
    byId: new Map(),
    filtered: [],

    cardCache: new Map(),
    detailCache: new Map(),
    drafts: new Map(),
    cardUi: new Map(), // cid -> { scanIdx, openProbs: Set<number>, showMedia, showFields, dataTab, showEmpty, saving }
    showAllProbs: false,
    statsThreshold: 0.8,
    statsOnlyFiltered: false,

    filters: {
      q: "",
      media: "ALL",
      role: "ALL",
      mtype: "ALL",
      uncertainty: "ALL",
      max_conf: "",
      review: "ALL",
      scan: "ALL",
      sort: "agent_conf_asc",
      page: 1,
      page_size: 50,
    },
  };

  let lbZoom = 1;
  let searchTimer = null;
  let renderSeq = 0;

  function esc(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function pct(val, digits = 1) {
    if (typeof val !== "number" || Number.isNaN(val)) return "–";
    return (val * 100).toFixed(digits) + "%";
  }

  function isNonZeroPct(p) {
    return typeof p === "number" && !Number.isNaN(p) && Math.round(p * 1000) > 0;
  }

  function confClass(val) {
    if (typeof val !== "number" || Number.isNaN(val)) return "conf-mid";
    if (val >= 0.85) return "conf-high";
    if (val >= 0.65) return "conf-mid";
    return "conf-low";
  }

  function toast(msg, kind = "") {
    const el = document.createElement("div");
    el.className = `toast ${kind}`;
    el.textContent = msg;
    document.getElementById("toast-container").appendChild(el);
    setTimeout(() => el.remove(), 2800);
  }

  async function apiJson(url, opts = {}) {
    const res = await fetch(url, opts);
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    return data;
  }

  function getCardUi(cid) {
    if (!state.cardUi.has(cid)) {
      state.cardUi.set(cid, {
        scanIdx: 0,
        openProbs: new Set(),
        showMedia: false,
        showFields: false,
        dataTab: "content",
        showEmpty: false,
        saving: false,
      });
    }
    return state.cardUi.get(cid);
  }

  function ensureDraft(card) {
    const cid = card.content_id;
    if (!state.drafts.has(cid)) {
      const ud = card.user_decision;
      const evals = card.agent_evaluations || [];
      const udByRel = new Map();
      const addedFromUd = [];

      if (ud && Array.isArray(ud.agent_roles)) {
        for (const ar of ud.agent_roles) {
          if (ar.added) {
            addedFromUd.push({
              relation_id: "",
              agent_id: ar.agent_id || "",
              agent_musenalm_id: ar.agent_musenalm_id || "",
              name: ar.name || ar.agent_id || "",
              biographical_data: "",
              added: true,
              removed: false,
              ai_roles: [],
              roles: [...(ar.roles || ["Künstler:in"])],
              ev: null,
            });
          } else {
            udByRel.set(ar.relation_id || ar.agent_id, ar);
          }
        }
      }

      const existingRows = evals.map((ev) => {
        const key = ev.relation_id || ev.agent_id;
        const saved = udByRel.get(key);
        return {
          relation_id: ev.relation_id || "",
          agent_id: ev.agent_id || "",
          name: ev.name || ev.agent_id || "",
          biographical_data: ev.biographical_data || "",
          added: false,
          removed: Boolean(saved?.removed),
          ai_roles: [...(ev.suggested_roles || [])],
          roles: saved ? [...(saved.roles || [])] : [...(ev.suggested_roles || ["Künstler:in"])],
          ev,
        };
      });

      state.drafts.set(cid, {
        media_choice: ud?.media_choice || card.media_choice || "Stich",
        note: ud?.note || "",
        defaultAddRole: "Stecher:in",
        agent_roles: [...existingRows, ...addedFromUd],
      });
    }
    return state.drafts.get(cid);
  }

  function isDraftDifferentFromAI(card, draft) {
    if (!card || !draft) return false;
    if ((draft.media_choice || "") !== (card.media_choice || "")) return true;
    for (const ar of draft.agent_roles) {
      if (ar.added || ar.removed) return true;
      if ([...(ar.roles || [])].sort().join("|") !== [...(ar.ai_roles || [])].sort().join("|")) {
        return true;
      }
    }
    return false;
  }

  function effectiveEvConf(ev) {
    if (!ev) return null;
    const ch = ev.choice_answer || {};
    if (ev.is_double_role && ch.probabilities) {
      return (ev.suggested_roles || []).reduce((acc, r) => acc + (ch.probabilities[r] || 0), 0);
    }
    return typeof ch.confidence === "number" ? ch.confidence : null;
  }

  // ---- Client-Side Filtering & Sorting ----
  function matchesFilters(item, f) {
    if (f.media && f.media !== "ALL" && item.mc !== f.media) return false;

    if (f.role && f.role !== "ALL") {
      if (f.role === "DOUBLE") {
        if (!item.dbl) return false;
      } else if (f.role === "NO_KUENSTLER") {
        if (item.kc !== 0) return false;
      } else if (!item.roles.includes(f.role)) {
        return false;
      }
    }

    if (f.mtype && f.mtype !== "ALL" && item.mt !== f.mtype) return false;

    if (f.uncertainty && f.uncertainty !== "ALL") {
      const u = f.uncertainty;
      if (u === "agent_lt_50" && !(item.aconf != null && item.aconf < 0.5)) return false;
      if (u === "agent_lt_70" && !(item.aconf != null && item.aconf < 0.7)) return false;
      if (u === "agent_lt_80" && !(item.aconf != null && item.aconf < 0.8)) return false;
      if (u === "media_lt_80" && !(item.mconf != null && item.mconf < 0.8)) return false;
      if (u === "mismatch" && !item.mis) return false;
      if (u === "agent_mismatch" && !item.am) return false;
      if (u === "doppel_borderline" && !(item.dunc != null && item.dunc <= 0.15)) return false;
    }

    if (f.max_conf !== "" && f.max_conf != null) {
      const limit = Number(f.max_conf) / 100;
      if (!Number.isNaN(limit) && limit >= 0 && limit <= 1) {
        if (item.aconf == null || item.aconf > limit) return false;
      }
    }

    if (f.review && f.review !== "ALL") {
      if (f.review === "unreviewed" && item.ud !== "") return false;
      if (f.review === "decided" && item.ud === "") return false;
      if (
        (f.review === "confirmed" || f.review === "corrected" || f.review === "flagged") &&
        item.ud !== f.review
      ) {
        return false;
      }
    }

    if (f.scan && f.scan !== "ALL") {
      if (f.scan === "with_scan" && !item.hs) return false;
      if (f.scan === "without_scan" && item.hs) return false;
      if (f.scan === "blocked_fallback" && !item.blk) return false;
      if (f.scan === "multi_scan" && item.sc <= 1) return false;
    }

    if (f.q) {
      const terms = f.q.toLowerCase().trim().split(/\s+/).filter(Boolean);
      for (const term of terms) {
        if (!item.q.includes(term)) return false;
      }
    }

    return true;
  }

  function sortItems(arr, mode) {
    const numAsc = (a, b, fallback = 1e12) => (a ?? fallback) - (b ?? fallback);
    const numDesc = (a, b, fallback = -1e12) => (b ?? fallback) - (a ?? fallback);

    arr.sort((a, b) => {
      switch (mode) {
        case "agent_conf_asc":
          return numAsc(a.aconf, b.aconf, 2) || numAsc(a.mconf, b.mconf, 2);
        case "agent_conf_desc":
          return numDesc(a.aconf, b.aconf, -1) || numDesc(a.mconf, b.mconf, -1);
        case "doppel_uncertain":
          return numAsc(a.dunc, b.dunc, 2) || numAsc(a.aconf, b.aconf, 2);
        case "media_conf_asc":
          return numAsc(a.mconf, b.mconf, 2) || numAsc(a.mid_n, b.mid_n);
        case "musenalm_id_asc":
          return numAsc(a.mid_n, b.mid_n);
        case "musenalm_id_desc":
          return numDesc(a.mid_n, b.mid_n);
        case "year_asc":
          return numAsc(a.yr_n, b.yr_n, 9999) || numAsc(a.mid_n, b.mid_n);
        case "year_desc":
          return numDesc(a.yr_n, b.yr_n, -1) || numAsc(a.mid_n, b.mid_n);
        case "agents_desc":
          return (b.kc - a.kc) || (b.ac - a.ac) || numAsc(a.aconf, b.aconf, 2);
        case "reviewed_desc":
          if (a.ud_at !== b.ud_at) return b.ud_at.localeCompare(a.ud_at);
          return numAsc(a.mid_n, b.mid_n);
        default:
          return numAsc(a.aconf, b.aconf, 2);
      }
    });
    return arr;
  }

  function updateFilterIndicators() {
    const f = state.filters;
    let activeCount = 0;
    if (f.media !== "ALL") activeCount++;
    if (f.role !== "ALL") activeCount++;
    if (f.mtype !== "ALL") activeCount++;
    if (f.uncertainty !== "ALL") activeCount++;
    if (f.max_conf !== "") activeCount++;
    if (f.scan !== "ALL") activeCount++;

    const dot = document.getElementById("filter-active-count");
    dot.textContent = String(activeCount);
    dot.classList.toggle("hidden", activeCount === 0);

    // Sync segmented review buttons
    document.querySelectorAll("#quick-review-seg .seg-btn").forEach((b) => {
      const r = b.dataset.review;
      const isMatch =
        f.review === r ||
        (r === "decided" && ["confirmed", "corrected", "flagged"].includes(f.review));
      b.classList.toggle("active", isMatch);
    });

    // Sync quick preset pills
    document.querySelectorAll("#quick-presets .qpill").forEach((b) => {
      const p = b.dataset.preset;
      const active =
        (p === "agent_lt_80" && f.uncertainty === "agent_lt_80") ||
        (p === "agent_mismatch" && f.uncertainty === "agent_mismatch") ||
        (p === "kuenstler" && f.role === "Künstler:in") ||
        (p === "double" && f.role === "DOUBLE") ||
        (p === "flagged" && f.review === "flagged");
      b.classList.toggle("active", active);
    });
  }

  function renderHeaderStatsAndChips() {
    const items = state.allItems;
    const total = items.length;
    const mediaCounts = {};
    const roleCounts = { DOUBLE: 0, NO_KUENSTLER: 0 };
    const mtypeCounts = {};
    let confirmed = 0, corrected = 0, flagged = 0;

    for (const it of items) {
      mediaCounts[it.mc] = (mediaCounts[it.mc] || 0) + 1;
      for (const r of it.roles) roleCounts[r] = (roleCounts[r] || 0) + 1;
      if (it.dbl) roleCounts.DOUBLE++;
      if (it.kc === 0) roleCounts.NO_KUENSTLER++;
      mtypeCounts[it.mt] = (mtypeCounts[it.mt] || 0) + 1;
      if (it.ud === "confirmed") confirmed++;
      else if (it.ud === "corrected") corrected++;
      else if (it.ud === "flagged") flagged++;
    }

    const decided = confirmed + corrected + flagged;
    document.getElementById("global-review-pill").textContent =
      `${decided.toLocaleString("de-DE")} geprüft`;

    const mtypeSel = document.getElementById("filter-mtype");
    const prevMtype = state.filters.mtype;
    const mtypeEntries = Object.entries(mtypeCounts).sort((a, b) => b[1] - a[1]);
    mtypeSel.innerHTML =
      `<option value="ALL">Alle</option>` +
      mtypeEntries
        .map(([k, v]) => `<option value="${esc(k)}">${esc(k || "(leer)")} (${v.toLocaleString("de-DE")})</option>`)
        .join("");
    mtypeSel.value = prevMtype;

    const roleEl = document.getElementById("role-chips");
    const roleKeys = ["ALL", ...ROLE_ORDER, "DOUBLE", "NO_KUENSTLER"];
    roleEl.innerHTML =
      `<span class="group-label">Rolle:</span>` +
      roleKeys
        .map((r) => {
          const label =
            r === "ALL" ? "Alle" : r === "DOUBLE" ? "Doppelrolle" : r === "NO_KUENSTLER" ? "Ohne Künstler:in" : r;
          const cnt = r === "ALL" ? total : (roleCounts[r] || 0);
          return `<button type="button" class="chip ${state.filters.role === r ? "active" : ""}" data-role="${esc(r)}">${esc(label)} <span class="cnt">${cnt.toLocaleString("de-DE")}</span></button>`;
        })
        .join("");
    roleEl.querySelectorAll(".chip").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filters.role = btn.dataset.role;
        state.filters.page = 1;
        renderHeaderStatsAndChips();
        applyFiltersAndRender();
      });
    });

    const mediaEl = document.getElementById("media-chips");
    mediaEl.innerHTML =
      `<span class="group-label">Technik:</span>` +
      ["ALL", ...MEDIA_ORDER]
        .map((m) => {
          const cnt = m === "ALL" ? total : (mediaCounts[m] || 0);
          return `<button type="button" class="chip ${state.filters.media === m ? "active" : ""}" data-media="${esc(m)}">${esc(m === "ALL" ? "Alle" : m)} <span class="cnt">${cnt.toLocaleString("de-DE")}</span></button>`;
        })
        .join("");
    mediaEl.querySelectorAll(".chip").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filters.media = btn.dataset.media;
        state.filters.page = 1;
        renderHeaderStatsAndChips();
        applyFiltersAndRender();
      });
    });

    updateFilterIndicators();
  }

  function renderAbbrevsModal() {
    document.getElementById("abbrevs-body").innerHTML = (state.abbrevs || [])
      .map(
        (g) => `
        <div class="abbrev-group">
          <h4>${esc(g.category)}</h4>
          <div class="abbrev-terms">
            ${(g.terms || []).map((t) => `<span class="abbrev-term">${esc(t)}</span>`).join("")}
          </div>
        </div>
      `
      )
      .join("");
  }

  // ---- Statistics Dashboard ----
  function renderStatsModal() {
    const items = state.statsOnlyFiltered ? state.filtered : state.allItems;
    const thresh = state.statsThreshold;
    const threshPct = Math.round(thresh * 100);
    const totalItems = items.length;

    let withK = 0, withoutK = 0, withScan = 0, blocked = 0;
    let udConfirmed = 0, udCorrected = 0, udFlagged = 0;
    let roleLt80 = 0, roleLt50 = 0, roleMismatch = 0, mediaMismatch = 0, doppelBorder = 0;

    let totalRels = 0, sureRels = 0, doubleRels = 0, sureDoubleRels = 0;

    const roleStats = {}; // role -> { total, sure, unsure }
    for (const r of ROLE_ORDER) roleStats[r] = { total: 0, sure: 0, unsure: 0 };

    const comboStats = {}; // "Zeichner:in + Stecher:in" -> { total, sure }
    const mediaStats = {}; // media -> { total, sure, unsure }
    for (const m of MEDIA_ORDER) mediaStats[m] = { total: 0, sure: 0, unsure: 0 };

    const mtypeCounts = {};
    const decadeStats = {}; // "1820er" -> { total, Stich, Lithographie }
    const agentCounts = {}; // name -> { total, sure, roles: {} }

    const roleBuckets = [
      { label: "≥ 95%", min: 0.95, max: 2, count: 0, cls: "stat-seg-sure" },
      { label: "90% – 95%", min: 0.90, max: 0.95, count: 0, cls: "stat-seg-sure" },
      { label: "80% – 90%", min: 0.80, max: 0.90, count: 0, cls: "stat-seg-blue" },
      { label: "65% – 80%", min: 0.65, max: 0.80, count: 0, cls: "stat-seg-unsure" },
      { label: "50% – 65%", min: 0.50, max: 0.65, count: 0, cls: "stat-seg-unsure" },
      { label: "< 50%", min: -1, max: 0.50, count: 0, cls: "stat-seg-bad" },
    ];
    const mediaBuckets = roleBuckets.map((b) => ({ ...b, count: 0 }));

    for (const it of items) {
      if (it.kc > 0) withK++;
      else withoutK++;
      if (it.hs) withScan++;
      if (it.blk) blocked++;

      if (it.ud === "confirmed") udConfirmed++;
      else if (it.ud === "corrected") udCorrected++;
      else if (it.ud === "flagged") udFlagged++;

      if (it.aconf != null && it.aconf < 0.8) roleLt80++;
      if (it.aconf != null && it.aconf < 0.5) roleLt50++;
      if (it.am) roleMismatch++;
      if (it.mm) mediaMismatch++;
      if (it.dunc != null && it.dunc <= 0.15) doppelBorder++;

      // Media stats
      const mKey = it.mc || "Sonstiges";
      if (!mediaStats[mKey]) mediaStats[mKey] = { total: 0, sure: 0, unsure: 0 };
      mediaStats[mKey].total++;
      if (it.mconf != null && it.mconf >= thresh) mediaStats[mKey].sure++;
      else mediaStats[mKey].unsure++;

      if (it.mconf != null) {
        for (const b of mediaBuckets) {
          if (it.mconf >= b.min && it.mconf < b.max) {
            b.count++;
            break;
          }
        }
      }

      // musenalm_type
      const mtKey = it.mt || "(leer)";
      mtypeCounts[mtKey] = (mtypeCounts[mtKey] || 0) + 1;

      // Decade
      if (it.yr_n && it.yr_n >= 1750 && it.yr_n <= 1900) {
        const dec = `${Math.floor(it.yr_n / 10) * 10}er`;
        if (!decadeStats[dec]) decadeStats[dec] = { total: 0, Stich: 0, Lithographie: 0 };
        decadeStats[dec].total++;
        if (it.mc === "Stich") decadeStats[dec].Stich++;
        if (it.mc === "Lithographie") decadeStats[dec].Lithographie++;
      }

      // Person role evaluations
      for (const ev of it.rs || []) {
        totalRels++;
        const isSure = ev.c != null && ev.c >= thresh;
        if (isSure) sureRels++;
        if (ev.d) {
          doubleRels++;
          if (isSure) sureDoubleRels++;
        }

        if (ev.c != null) {
          for (const b of roleBuckets) {
            if (ev.c >= b.min && ev.c < b.max) {
              b.count++;
              break;
            }
          }
        }

        const roles = ev.r || [];
        for (const r of roles) {
          if (!roleStats[r]) roleStats[r] = { total: 0, sure: 0, unsure: 0 };
          roleStats[r].total++;
          if (isSure) roleStats[r].sure++;
          else roleStats[r].unsure++;
        }

        if (roles.length >= 2) {
          const comboKey = [...roles].sort().join(" + ");
          if (!comboStats[comboKey]) comboStats[comboKey] = { total: 0, sure: 0 };
          comboStats[comboKey].total++;
          if (isSure) comboStats[comboKey].sure++;
        }

        if (ev.n) {
          if (!agentCounts[ev.n]) agentCounts[ev.n] = { total: 0, sure: 0, roles: {} };
          agentCounts[ev.n].total++;
          if (isSure) agentCounts[ev.n].sure++;
          for (const r of roles) {
            agentCounts[ev.n].roles[r] = (agentCounts[ev.n].roles[r] || 0) + 1;
          }
        }
      }
    }

    const totalDecided = udConfirmed + udCorrected + udFlagged;
    const totalSureRoleAssignments = Object.values(roleStats).reduce((acc, s) => acc + s.sure, 0);
    const maxRoleTotal = Math.max(1, ...Object.values(roleStats).map((s) => s.total));
    const maxMediaTotal = Math.max(1, ...Object.values(mediaStats).map((s) => s.total));

    const roleRowsHtml = ROLE_ORDER.map((r) => {
      const s = roleStats[r] || { total: 0, sure: 0, unsure: 0 };
      const sureW = (s.sure / maxRoleTotal) * 100;
      const unsureW = (s.unsure / maxRoleTotal) * 100;
      const shareOfSure = totalSureRoleAssignments ? (s.sure / totalSureRoleAssignments) * 100 : 0;
      const sureRate = s.total ? (s.sure / s.total) * 100 : 0;
      return `
        <tr class="clickable" data-stat-filter-role="${esc(r)}" title="Klicken zum Filtern nach ${esc(r)}">
          <td><strong>${esc(r)}</strong></td>
          <td style="width:36%;">
            <div class="stat-stack-track">
              <div class="stat-seg-sure" style="width:${sureW.toFixed(2)}%"></div>
              <div class="stat-seg-unsure" style="width:${unsureW.toFixed(2)}%"></div>
            </div>
          </td>
          <td class="num"><strong>${s.sure.toLocaleString("de-DE")}</strong></td>
          <td class="num">${s.unsure.toLocaleString("de-DE")}</td>
          <td class="num">${s.total.toLocaleString("de-DE")}</td>
          <td class="num">${sureRate.toFixed(1)}%</td>
          <td class="num">${shareOfSure.toFixed(1)}%</td>
        </tr>
      `;
    }).join("");

    const comboRowsHtml = Object.entries(comboStats)
      .sort((a, b) => b[1].total - a[1].total)
      .slice(0, 8)
      .map(([k, v]) => {
        const w = (v.total / Math.max(1, doubleRels)) * 100;
        const sureW = (v.sure / Math.max(1, doubleRels)) * 100;
        const unsureW = w - sureW;
        return `
          <div class="stat-row">
            <div class="stat-label" title="${esc(k)}">${esc(k)}</div>
            <div class="stat-stack-track">
              <div class="stat-seg-sure" style="width:${sureW.toFixed(2)}%"></div>
              <div class="stat-seg-unsure" style="width:${unsureW.toFixed(2)}%"></div>
            </div>
            <div class="stat-nums"><strong>${v.sure.toLocaleString("de-DE")}</strong> sicher / ${v.total.toLocaleString("de-DE")}</div>
          </div>
        `;
      })
      .join("");

    const renderHist = (buckets, denom) =>
      buckets
        .map((b) => {
          const share = denom ? (b.count / denom) * 100 : 0;
          return `
            <div class="stat-row">
              <div class="stat-label">${esc(b.label)}</div>
              <div class="stat-stack-track">
                <div class="${b.cls}" style="width:${share.toFixed(2)}%"></div>
              </div>
              <div class="stat-nums"><strong>${b.count.toLocaleString("de-DE")}</strong> (${share.toFixed(1)}%)</div>
            </div>
          `;
        })
        .join("");

    const mediaRowsHtml = MEDIA_ORDER.map((m) => {
      const s = mediaStats[m] || { total: 0, sure: 0, unsure: 0 };
      const sureW = (s.sure / maxMediaTotal) * 100;
      const unsureW = (s.unsure / maxMediaTotal) * 100;
      return `
        <div class="stat-row clickable" data-stat-filter-media="${esc(m)}" title="Klicken zum Filtern nach ${esc(m)}">
          <div class="stat-label">${esc(m)}</div>
          <div class="stat-stack-track">
            <div class="stat-seg-sure" style="width:${sureW.toFixed(2)}%"></div>
            <div class="stat-seg-unsure" style="width:${unsureW.toFixed(2)}%"></div>
          </div>
          <div class="stat-nums"><strong>${s.sure.toLocaleString("de-DE")}</strong> / ${s.total.toLocaleString("de-DE")}</div>
        </div>
      `;
    }).join("");

    const topAgentsHtml = Object.entries(agentCounts)
      .sort((a, b) => b[1].total - a[1].total)
      .slice(0, 15)
      .map(([name, info]) => {
        const topRole = Object.entries(info.roles).sort((a, b) => b[1] - a[1])[0]?.[0] || "–";
        const sureRate = info.total ? (info.sure / info.total) * 100 : 0;
        return `
          <tr class="clickable" data-stat-search="${esc(name)}" title="Nach ${esc(name)} suchen">
            <td><strong>${esc(name)}</strong></td>
            <td>${esc(topRole)}</td>
            <td class="num">${info.sure.toLocaleString("de-DE")}</td>
            <td class="num">${info.total.toLocaleString("de-DE")}</td>
            <td class="num">${sureRate.toFixed(0)}%</td>
          </tr>
        `;
      })
      .join("");

    const decadeKeys = Object.keys(decadeStats).sort();
    const maxDec = Math.max(1, ...decadeKeys.map((k) => decadeStats[k].total));
    const decadeHtml = decadeKeys
      .map((dec) => {
        const d = decadeStats[dec];
        const stichW = (d.Stich / maxDec) * 100;
        const lithW = (d.Lithographie / maxDec) * 100;
        const restW = ((d.total - d.Stich - d.Lithographie) / maxDec) * 100;
        return `
          <div class="stat-row">
            <div class="stat-label">${esc(dec)}</div>
            <div class="stat-stack-track">
              <div class="stat-seg-blue" style="width:${stichW.toFixed(2)}%" title="Stich: ${d.Stich}"></div>
              <div class="stat-seg-sure" style="width:${lithW.toFixed(2)}%" title="Lithographie: ${d.Lithographie}"></div>
              <div class="stat-seg-unsure" style="width:${restW.toFixed(2)}%"></div>
            </div>
            <div class="stat-nums"><strong>${d.total.toLocaleString("de-DE")}</strong> (Lith: ${d.Lithographie})</div>
          </div>
        `;
      })
      .join("");

    const mtypeHtml = Object.entries(mtypeCounts)
      .sort((a, b) => b[1] - a[1])
      .map(([k, v]) => `<span class="chip" style="cursor:default;">${esc(k)} <span class="cnt">${v.toLocaleString("de-DE")}</span></span>`)
      .join(" ");

    const body = document.getElementById("stats-body");
    body.innerHTML = `
      <div class="stats-kpis">
        <div class="kpi-card">
          <div class="kpi-label">Eintr&auml;ge</div>
          <div class="kpi-value">${totalItems.toLocaleString("de-DE")}</div>
          <div class="kpi-sub">${withK.toLocaleString("de-DE")} mit K&uuml;nstler:in &middot; ${withoutK.toLocaleString("de-DE")} ohne</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Sichere Rollen (&ge; ${threshPct}%)</div>
          <div class="kpi-value" style="color:var(--ok);">${sureRels.toLocaleString("de-DE")} <span style="font-size:0.95rem;font-weight:600;">(${totalRels ? ((sureRels / totalRels) * 100).toFixed(1) : "0.0"}%)</span></div>
          <div class="kpi-sub">von ${totalRels.toLocaleString("de-DE")} Relationen &middot; ${(totalRels - sureRels).toLocaleString("de-DE")} unsicher</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Doppelrollen</div>
          <div class="kpi-value">${doubleRels.toLocaleString("de-DE")}</div>
          <div class="kpi-sub">${sureDoubleRels.toLocaleString("de-DE")} sicher (&ge; ${threshPct}%)</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Gepr&uuml;ft (user_decision)</div>
          <div class="kpi-value">${totalDecided.toLocaleString("de-DE")}</div>
          <div class="kpi-sub">${udConfirmed} best&auml;tigt &middot; ${udCorrected} korrigiert &middot; ${udFlagged} markiert</div>
        </div>
      </div>

      <div class="stats-panel">
        <h3>
          <span>Verteilung der Personen-Rollen (Sicher &ge; ${threshPct}% vs. Unsicher)</span>
          <span class="stats-legend">
            <span><span class="legend-dot" style="background:var(--ok);"></span>Sicher (&ge; ${threshPct}%)</span>
            <span><span class="legend-dot" style="background:#e2a23b;"></span>Unsicher (&lt; ${threshPct}%)</span>
          </span>
        </h3>
        <table class="stats-table">
          <thead>
            <tr>
              <th>Rolle</th>
              <th>Verteilung</th>
              <th class="num">Sicher (&ge; ${threshPct}%)</th>
              <th class="num">Unsicher</th>
              <th class="num">Gesamt</th>
              <th class="num">Sicher-Quote</th>
              <th class="num">Anteil an Sicheren</th>
            </tr>
          </thead>
          <tbody>${roleRowsHtml}</tbody>
        </table>
      </div>

      <div class="stats-grid-2">
        <div class="stats-panel">
          <h3><span>Konfidenz-Verteilung: Personen-Rollen</span><span>${totalRels.toLocaleString("de-DE")} Relationen</span></h3>
          ${renderHist(roleBuckets, totalRels)}
        </div>
        <div class="stats-panel">
          <h3><span>Konfidenz-Verteilung: Medientyp / Technik</span><span>${totalItems.toLocaleString("de-DE")} Eintr&auml;ge</span></h3>
          ${renderHist(mediaBuckets, totalItems)}
        </div>
      </div>

      <div class="stats-grid-2">
        <div class="stats-panel">
          <h3><span>Doppelrollen-Kombinationen</span><span>${doubleRels.toLocaleString("de-DE")} gesamt</span></h3>
          ${comboRowsHtml || `<div style="color:var(--muted);font-size:0.86rem;">Keine Doppelrollen in dieser Auswahl.</div>`}
        </div>
        <div class="stats-panel">
          <h3><span>Medientyp / Technik (Sicher &ge; ${threshPct}% / Gesamt)</span></h3>
          ${mediaRowsHtml}
        </div>
      </div>

      <div class="stats-grid-2">
        <div class="stats-panel">
          <h3><span>Top 15 Personen (K&uuml;nstler:in)</span><span>Klick sucht</span></h3>
          <table class="stats-table">
            <thead>
              <tr>
                <th>Person</th>
                <th>Hauptrolle</th>
                <th class="num">Sicher</th>
                <th class="num">Gesamt</th>
                <th class="num">Quote</th>
              </tr>
            </thead>
            <tbody>${topAgentsHtml}</tbody>
          </table>
        </div>
        <div style="display:flex;flex-direction:column;gap:14px;">
          <div class="stats-panel">
            <h3>
              <span>Nach Jahrzehnt</span>
              <span class="stats-legend">
                <span><span class="legend-dot" style="background:var(--accent);"></span>Stich</span>
                <span><span class="legend-dot" style="background:var(--ok);"></span>Lithographie</span>
              </span>
            </h3>
            ${decadeHtml}
          </div>
          <div class="stats-panel">
            <h3><span>Pr&uuml;fbedarf &amp; Scans</span></h3>
            <div style="display:flex;flex-wrap:wrap;gap:6px;margin-bottom:10px;">
              <button type="button" class="chip" data-stat-unc="agent_lt_80">Rolle &lt; 80% <span class="cnt">${roleLt80.toLocaleString("de-DE")}</span></button>
              <button type="button" class="chip" data-stat-unc="agent_lt_50">Rolle &lt; 50% <span class="cnt">${roleLt50.toLocaleString("de-DE")}</span></button>
              <button type="button" class="chip" data-stat-unc="agent_mismatch">Rolle &ne; Ja/Nein <span class="cnt">${roleMismatch.toLocaleString("de-DE")}</span></button>
              <button type="button" class="chip" data-stat-unc="doppel_borderline">Doppelrolle knapp <span class="cnt">${doppelBorder.toLocaleString("de-DE")}</span></button>
              <span class="chip" style="cursor:default;">Technik &ne; Ja/Nein <span class="cnt">${mediaMismatch.toLocaleString("de-DE")}</span></span>
              <span class="chip" style="cursor:default;">Mit Scan <span class="cnt">${withScan.toLocaleString("de-DE")}</span></span>
              <span class="chip" style="cursor:default;">Ohne Scan <span class="cnt">${(totalItems - withScan).toLocaleString("de-DE")}</span></span>
              <span class="chip" style="cursor:default;">Bildfilter-Fallback <span class="cnt">${blocked}</span></span>
            </div>
            <div style="font-size:0.76rem;color:var(--muted);margin-bottom:5px;text-transform:uppercase;font-weight:700;">Inhaltstypen (musenalm_type)</div>
            <div style="display:flex;flex-wrap:wrap;gap:5px;">${mtypeHtml}</div>
          </div>
        </div>
      </div>
    `;

    // Interactive click-to-filter inside stats modal
    const closeStats = () => document.getElementById("stats-modal").classList.add("hidden");

    body.querySelectorAll("[data-stat-filter-role]").forEach((el) => {
      el.addEventListener("click", () => {
        state.filters.role = el.dataset.statFilterRole;
        state.filters.page = 1;
        renderHeaderStatsAndChips();
        applyFiltersAndRender();
        closeStats();
      });
    });

    body.querySelectorAll("[data-stat-filter-media]").forEach((el) => {
      el.addEventListener("click", () => {
        state.filters.media = el.dataset.statFilterMedia;
        state.filters.page = 1;
        renderHeaderStatsAndChips();
        applyFiltersAndRender();
        closeStats();
      });
    });

    body.querySelectorAll("[data-stat-unc]").forEach((el) => {
      el.addEventListener("click", () => {
        state.filters.uncertainty = el.dataset.statUnc;
        document.getElementById("filter-uncertainty").value = state.filters.uncertainty;
        state.filters.page = 1;
        applyFiltersAndRender();
        closeStats();
      });
    });

    body.querySelectorAll("[data-stat-search]").forEach((el) => {
      el.addEventListener("click", () => {
        const name = el.dataset.statSearch;
        state.filters.q = name;
        document.getElementById("filter-q").value = name;
        state.filters.page = 1;
        applyFiltersAndRender();
        closeStats();
      });
    });
  }

  // ---- Non-Zero Sorted Probability Bars ----
  function renderChoiceBarsNonZero(options, probs, winner) {
    const scored = options.map((opt) => ({
      opt,
      p: typeof probs?.[opt] === "number" ? probs[opt] : 0,
      isWin: winner === opt,
    }));
    scored.sort((a, b) => b.p - a.p);
    const visible = scored.filter((x) => x.isWin || isNonZeroPct(x.p));
    const omitted = scored.length - visible.length;
    const rows = visible
      .map(
        ({ opt, p, isWin }) => `
        <div class="bar-row">
          <div class="bar-label ${isWin ? "winner" : ""}">${esc(opt)}</div>
          <div class="bar-track"><div class="bar-fill ${isWin ? "win" : ""}" style="width:${(p * 100).toFixed(2)}%"></div></div>
          <div class="bar-pct ${isWin ? "strong" : ""}">${pct(p, 1)}</div>
        </div>
      `
      )
      .join("");
    return rows + (omitted > 0 ? `<div class="zero-omitted-note">${omitted} mit 0,0% ausgeblendet</div>` : "");
  }

  function renderNoulBarsNonZero(items, getter, extraRowHtml = "") {
    const scored = items.map((it) => {
      const ans = getter(it) || {};
      const p = typeof ans.noul === "number" ? ans.noul : 0;
      return { label: it.label, p, c: ans.confidence };
    });
    scored.sort((a, b) => b.p - a.p);
    const visible = scored.filter((x) => isNonZeroPct(x.p));
    const omitted = scored.length - visible.length;
    const rows = visible
      .map(({ label, p, c }) => {
        const cls = p >= 0.6 ? "yes" : p >= 0.3 ? "mid" : "low";
        return `
          <div class="bar-row with-conf">
            <div class="bar-label ${p >= 0.5 ? "winner" : ""}">${esc(label)}</div>
            <div class="bar-track"><div class="bar-fill ${cls}" style="width:${(p * 100).toFixed(2)}%"></div></div>
            <div class="bar-pct ${p >= 0.5 ? "strong" : ""}">${pct(p, 1)}<span class="bar-conf-sub">(c:${pct(c, 0)})</span></div>
          </div>
        `;
      })
      .join("");
    return (
      rows +
      (!visible.length ? `<div class="zero-omitted-note">Alle 0,0%</div>` : "") +
      extraRowHtml +
      (visible.length && omitted > 0 ? `<div class="zero-omitted-note">${omitted} mit 0,0% ausgeblendet</div>` : "")
    );
  }

  function renderPersonProbsHtml(ev) {
    if (!ev) return "";
    const ch = ev.choice_answer || {};
    const nouls = ev.noul_answers || {};
    const dop = ev.doppelrolle_answer || {};
    const dProb = dop.noul ?? 0;
    const choiceBars = renderChoiceBarsNonZero(ROLE_ORDER, ch.probabilities, ch.choice);
    const doppelRow =
      ev.is_double_role || isNonZeroPct(dProb)
        ? `
          <div class="bar-row with-conf" style="margin-top:5px;padding-top:5px;border-top:1px dashed #dcd4c5;">
            <div class="bar-label ${dProb >= 0.5 ? "winner" : ""}">Doppelrolle</div>
            <div class="bar-track"><div class="bar-fill ${dProb >= 0.5 ? "doppel" : "low"}" style="width:${(dProb * 100).toFixed(2)}%"></div></div>
            <div class="bar-pct ${dProb >= 0.5 ? "strong" : ""}">${pct(dProb, 1)}<span class="bar-conf-sub">(c:${pct(dop.confidence, 0)})</span></div>
          </div>
        `
        : "";
    const noulBars = renderNoulBarsNonZero(ROLE_NOULS, (it) => nouls[it.suffix], doppelRow);

    return `
      <div class="person-probs-detail">
        <div class="two-col">
          <div>
            <div class="sub-heading">Single Choice</div>
            ${choiceBars}
          </div>
          <div>
            <div class="sub-heading">Ja / Nein (noul)</div>
            ${noulBars}
          </div>
        </div>
      </div>
    `;
  }

  function renderMediaPanelHtml(card, draft) {
    const answers = card.answers || {};
    const mc = answers.media_choice || null;
    const mediaPills = MEDIA_ORDER.map((m) => {
      const p = mc?.probabilities?.[m] ?? 0;
      const sel = draft.media_choice === m ? "selected" : "";
      const pBadge = isNonZeroPct(p)
        ? `<span class="pill-pct ${p >= 0.7 ? "high" : p >= 0.3 ? "mid" : ""}">${pct(p, 0)}</span>`
        : "";
      return `<button type="button" class="role-pill ${sel}" data-dec-media="${esc(m)}">${esc(m)}${pBadge}</button>`;
    }).join("");

    return `
      <div class="secondary-panel">
        <div class="sub-heading">Medientyp / Technik ausw&auml;hlen</div>
        <div class="role-pills" style="margin-bottom:12px;">${mediaPills}</div>
        <div class="two-col">
          <div>
            <div class="sub-heading">Single Choice (media_choice)</div>
            ${renderChoiceBarsNonZero(MEDIA_ORDER, mc?.probabilities, mc?.choice)}
          </div>
          <div>
            <div class="sub-heading">Ja / Nein (media_ist_* noul)</div>
            ${renderNoulBarsNonZero(MEDIA_NOULS, (it) => answers[it.key])}
          </div>
        </div>
      </div>
    `;
  }

  // ---- Original XML Fields ----
  function renderFieldsTable(obj, showEmpty, orderedKeys = null) {
    const keys = orderedKeys
      ? [...orderedKeys, ...Object.keys(obj || {}).filter((k) => !orderedKeys.includes(k))]
      : Object.keys(obj || {}).sort();

    let filled = 0;
    const rows = keys
      .map((k) => {
        const rawVal = obj?.[k];
        const strVal = Array.isArray(rawVal) ? rawVal.join(", ") : String(rawVal ?? "");
        const isEmpty = !strVal || strVal === "[]";
        if (!isEmpty) filled++;
        if (isEmpty && !showEmpty) return "";
        const display = isEmpty
          ? "(leer)"
          : strVal.startsWith("http://") || strVal.startsWith("https://")
          ? `<a href="${esc(strVal)}" target="_blank" rel="noopener">${esc(strVal)}</a>`
          : esc(strVal);
        return `<tr class="${isEmpty ? "is-empty" : ""}"><th>${esc(k)}</th><td>${display}</td></tr>`;
      })
      .join("");

    return `
      <div class="fields-toolbar">
        <span>${filled} von ${keys.length} Feldern bef&uuml;llt</span>
        <label style="display:inline-flex;align-items:center;gap:5px;cursor:pointer;">
          <input type="checkbox" data-toggle-empty="1" ${showEmpty ? "checked" : ""} />
          Alle ${keys.length} Felder anzeigen
        </label>
      </div>
      <table class="fields-table"><tbody>${rows}</tbody></table>
    `;
  }

  function renderOriginalDataHtml(detail, ui) {
    const tab = ui.dataTab || "content";
    const rels = detail.raw_relations || [];

    const contentPriority = [
      "musenalm_id", "id", "preferred_title", "title_statement", "subtitle_statement",
      "parallel_title", "variant_title", "incipit_statement", "responsibility_statement",
      "musenalm_type", "content_type", "year", "numbering", "extent", "dimensions",
      "musenalm_pagination", "annotation", "place_statement", "publication_statement",
      "language", "pseudonym", "scans", "entries", "edit_state", "edit_comment",
      "editor", "created", "updated",
    ];
    const entryPriority = [
      "musenalm_id", "id", "preferred_title", "title_statement", "subtitle_statement",
      "responsibility_statement", "year", "edition", "place_statement", "_place_names",
      "publication_statement", "extent", "dimensions", "annotation", "refs",
      "_series_title", "series", "carrier_type", "content_type", "language",
    ];

    let body = "";
    if (tab === "content") {
      body = renderFieldsTable(detail.raw_content || {}, ui.showEmpty, contentPriority);
    } else if (tab === "persons") {
      body = !rels.length
        ? `<div style="color:var(--muted);">Keine Relationen in R_contents_agents.xml.</div>`
        : rels
            .map((pair, idx) => {
              const rel = pair.relation || {};
              const ag = pair.agent || {};
              return `
                <div class="person-full-card">
                  <div class="person-full-head">
                    <strong>#${idx + 1} &middot; ${esc(ag.name || rel.agents || "[Unbekannt]")}${ag.biographical_data ? ` (${esc(ag.biographical_data)})` : ""}</strong>
                    <span class="badge media-pill">${esc(rel.type || "ohne Rolle")}</span>
                  </div>
                  <div class="two-col">
                    <div>
                      <div class="sub-heading">Relation (R_contents_agents.xml)</div>
                      ${renderFieldsTable(rel, ui.showEmpty, ["id", "type", "conjecture", "uncertain", "annotation", "edit_comment", "agents", "contents"])}
                    </div>
                    <div>
                      <div class="sub-heading">Person (agents.xml)</div>
                      ${renderFieldsTable(ag, ui.showEmpty, ["musenalm_id", "id", "name", "biographical_data", "profession", "pseudonyms", "annotation", "refs", "uri"])}
                    </div>
                  </div>
                </div>
              `;
            })
            .join("");
    } else if (tab === "entry") {
      body = renderFieldsTable(detail.raw_entry || {}, ui.showEmpty, entryPriority);
    } else {
      body = `
        <div class="fields-toolbar">
          <span>Latenz: ${detail.latency_ms ?? "–"} ms</span>
          <button type="button" class="btn btn-sm" data-copy-json="1">JSON kopieren</button>
        </div>
        <pre class="raw-json-pre">${esc(
          JSON.stringify(
            {
              content_id: detail.content_id,
              musenalm_id: detail.musenalm_id,
              user_decision: detail.user_decision,
              decision_response: detail.decision_response,
            },
            null,
            2
          )
        )}</pre>
      `;
    }

    return `
      <div class="secondary-panel">
        <div class="inner-tabs">
          <button type="button" class="inner-tab ${tab === "content" ? "active" : ""}" data-dtab="content">Inhalt (${Object.keys(detail.raw_content || {}).length})</button>
          <button type="button" class="inner-tab ${tab === "persons" ? "active" : ""}" data-dtab="persons">Personen (${rels.length})</button>
          <button type="button" class="inner-tab ${tab === "entry" ? "active" : ""}" data-dtab="entry">Almanach (${Object.keys(detail.raw_entry || {}).length})</button>
          <button type="button" class="inner-tab ${tab === "raw" ? "active" : ""}" data-dtab="raw">Raw JSON</button>
        </div>
        ${body}
      </div>
    `;
  }

  // ---- Unified Card Rendering & Wiring ----
  function renderCardRightPaneHtml(card, idxNumber) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    const draft = ensureDraft(card);
    const ud = card.user_decision;
    const diff = isDraftDifferentFromAI(card, draft);

    let savedPill = "";
    if (ud?.status === "confirmed") savedPill = `<span class="badge dec-confirmed">✓ Gespeichert</span>`;
    else if (ud?.status === "corrected") savedPill = `<span class="badge dec-corrected">✎ Korrigiert</span>`;
    else if (ud?.status === "flagged") savedPill = `<span class="badge dec-flagged">⚑ Markiert</span>`;

    const personsHtml = draft.agent_roles.length
      ? draft.agent_roles
          .map((ar, idx) => {
            const ev = ar.ev;
            const probs = ev?.choice_answer?.probabilities || {};
            const effConf = effectiveEvConf(ev);
            const isUncertain = !ar.added && !ar.removed && ((effConf != null && effConf < 0.8) || ev?.has_mismatch);
            const isDouble = !ar.removed && (ar.roles || []).length > 1;
            const showDetail = ev && (state.showAllProbs || ui.openProbs.has(idx));

            const rolePills = ROLE_ORDER.map((r) => {
              const sel = !ar.removed && (ar.roles || []).includes(r) ? "selected" : "";
              const p = ev ? probs[r] : null;
              const pctBadge =
                ev && typeof p === "number" && Math.round(p * 100) >= 1
                  ? `<span class="pill-pct ${p >= 0.7 ? "high" : p >= 0.25 ? "mid" : ""}">${pct(p, 0)}</span>`
                  : "";
              return `<button type="button" class="role-pill ${sel}" data-dec-agent="${idx}" data-dec-role="${esc(r)}" ${ar.removed ? "disabled" : ""}>${esc(r)}${pctBadge}</button>`;
            }).join("");

            const rowCls = ar.added
              ? "is-added"
              : ar.removed
              ? "is-removed"
              : isUncertain
              ? "is-uncertain"
              : "";

            return `
              <div class="person-block ${rowCls}">
                <div class="person-top">
                  <div class="person-identity">
                    <span class="person-name">${esc(ar.name)}</span>
                    ${ar.biographical_data ? `<span class="person-bio">(${esc(ar.biographical_data)})</span>` : ""}
                    ${ar.added ? `<span class="badge dec-corrected">Neu</span>` : ""}
                    ${ar.removed ? `<span class="badge mismatch">Entfernt</span>` : ""}
                    ${ev?.fallback_reason ? `<span class="badge warn-pill">Unsicher &rarr; K&uuml;nstler:in</span>` : ""}
                    ${isDouble ? `<span class="badge role-Doppel">Doppelrolle</span>` : ""}
                    ${ev?.has_mismatch ? `<span class="badge mismatch">Choice &ne; Ja/Nein</span>` : ""}
                  </div>
                  <div class="person-tools">
                    ${
                      ev
                        ? `<button type="button" class="link-btn" data-toggle-probs="${idx}">${showDetail ? "Werte ▴" : "Werte ▾"}</button>`
                        : ""
                    }
                    ${
                      ar.added
                        ? `<button type="button" class="link-btn danger" data-remove-added="${idx}">Entfernen</button>`
                        : `<button type="button" class="link-btn ${ar.removed ? "" : "danger"}" data-toggle-remove="${idx}">${ar.removed ? "Wiederherstellen" : "Entfernen"}</button>`
                    }
                  </div>
                </div>
                <div class="role-pills">${rolePills}</div>
                ${showDetail ? renderPersonProbsHtml(ev) : ""}
              </div>
            `;
          })
          .join("")
      : `<div style="color:var(--muted);font-size:0.9rem;">Keine K&uuml;nstler:in-Relation vorhanden &mdash; unten bei Bedarf eine Person hinzuf&uuml;gen.</div>`;

    const otherRels = card.other_relations || [];
    const otherRelsHtml = otherRels.length
      ? `<div class="other-persons-bar"><span>Weitere Personen:</span> ${otherRels
          .map((r) => `<span class="badge media-pill">${esc(r.name || r.agent_id)} (${esc(r.role)})</span>`)
          .join(" ")}</div>`
      : "";

    const roleOptsHtml = ROLE_ORDER.map(
      (r) => `<option value="${esc(r)}" ${draft.defaultAddRole === r ? "selected" : ""}>${esc(r)}</option>`
    ).join("");

    const saveBtnClass = diff ? "btn-primary" : "btn-ok";
    const saveBtnLabel = diff
      ? "✎ Änderung speichern"
      : ud?.status === "confirmed"
      ? "✓ Bestätigt"
      : "✓ Bestätigen";

    return `
      <div class="feed-card-head">
        <h2 class="feed-title">
          #${idxNumber} &middot; ${esc(card.preferred_title || card.title_statement || "[Ohne Titel]")}
          <span class="title-id">ID ${esc(card.musenalm_id || "–")}</span>
        </h2>
        <div class="head-status">
          ${
            card.min_agent_confidence != null
              ? `<span class="badge ${confClass(card.min_agent_confidence)}">${pct(card.min_agent_confidence, 0)}</span>`
              : ""
          }
          ${savedPill}
        </div>
      </div>

      ${
        card.responsibility_statement
          ? `<div class="resp-banner">${esc(card.responsibility_statement)}</div>`
          : `<div class="resp-banner is-empty">Keine Verantwortlichkeitsangabe (responsibility_statement)</div>`
      }

      <div class="persons-stack">
        ${personsHtml}
        ${otherRelsHtml}
        <div class="add-person-box">
          <div class="add-person-controls">
            <input
              type="text"
              class="add-person-input"
              data-agent-search="1"
              placeholder="+ Person aus agents.xml hinzufügen…"
              autocomplete="off"
            />
            <select class="add-person-role-select" data-add-role-select="1" title="Startrolle">
              ${roleOptsHtml}
            </select>
          </div>
          <div class="agent-dropdown hidden" data-agent-dropdown="1"></div>
        </div>
      </div>

      <div class="card-action-bar">
        <button type="button" class="btn ${saveBtnClass}" data-dec-save="1" ${ui.saving ? "disabled" : ""}>
          ${saveBtnLabel}
        </button>
        <button type="button" class="btn btn-warn" data-dec-flag="1" ${ui.saving ? "disabled" : ""}>
          ⚑ Markieren
        </button>
        ${ud ? `<button type="button" class="link-btn danger" data-dec-delete="1" ${ui.saving ? "disabled" : ""}>Zurücksetzen</button>` : ""}
        <input
          type="text"
          class="note-inline"
          data-dec-note="1"
          placeholder="Notiz…"
          value="${esc(draft.note || "")}"
        />
        <div class="card-secondary-links">
          <button type="button" class="link-btn" data-toggle-media="1">
            ${esc(draft.media_choice || card.media_choice || "Technik")} ${pct(card.media_confidence, 0)} ${ui.showMedia ? "▴" : "▾"}
          </button>
          <button type="button" class="link-btn" data-toggle-fields="1">
            Originaldaten ${ui.showFields ? "▴" : "▾"}
          </button>
        </div>
      </div>

      ${ui.showMedia ? renderMediaPanelHtml(card, draft) : ""}
      <div data-fields-slot="1"></div>
    `;
  }

  function renderFeedCardShellHtml(card, idxNumber) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    const scans = card.scans || [];
    const ud = card.user_decision;
    const borderCls = ud ? `dec-border-${ud.status}` : "";

    let imgHtml = `<div class="no-scan-box">Kein Scan vorhanden</div>`;
    if (scans.length) {
      const sIdx = Math.min(ui.scanIdx, scans.length - 1);
      const cur = scans[sIdx];
      const thumbs =
        scans.length > 1
          ? `<div class="scan-thumbs">${scans
              .map(
                (s, i) => `
              <button type="button" class="scan-thumb-btn ${i === sIdx ? "active" : ""}" data-scan-idx="${i}">
                <img src="${esc(s.url)}" alt="" loading="lazy" />
              </button>
            `
              )
              .join("")}</div>`
          : "";
      imgHtml = `
        <img class="main-scan" src="${esc(cur.url)}" alt="${esc(card.preferred_title || cid)}" loading="lazy" data-open-lb="1" />
        <div class="image-caption">${esc(cur.filename)}${scans.length > 1 ? ` · ${sIdx + 1}/${scans.length}` : ""}</div>
        ${card.image_blocked_fallback ? `<span class="badge warn-pill">Bildfilter-Fallback</span>` : ""}
        ${thumbs}
      `;
    }

    return `
      <article class="feed-card ${borderCls}" data-card-cid="${esc(cid)}" data-card-idx="${idxNumber}">
        <div class="feed-image-pane">${imgHtml}</div>
        <div class="feed-info-pane" data-right-pane="1">
          ${renderCardRightPaneHtml(card, idxNumber)}
        </div>
      </article>
    `;
  }

  function wireImagePane(cardEl, card) {
    const cid = card.content_id;
    const ui = getCardUi(cid);

    cardEl.querySelector("[data-open-lb]")?.addEventListener("click", () => {
      const scans = card.scans || [];
      const cur = scans[Math.min(ui.scanIdx, scans.length - 1)];
      if (cur) openLightbox(cur.url, `${cur.filename} · ${card.preferred_title || cid}`);
    });

    cardEl.querySelectorAll("[data-scan-idx]").forEach((btn) => {
      btn.addEventListener("click", () => {
        ui.scanIdx = Number(btn.dataset.scanIdx);
        const cur = card.scans[ui.scanIdx];
        if (!cur) return;
        const mainImg = cardEl.querySelector(".main-scan");
        const cap = cardEl.querySelector(".image-caption");
        if (mainImg) mainImg.src = cur.url;
        if (cap) cap.textContent = `${cur.filename} · ${ui.scanIdx + 1}/${card.scans.length}`;
        cardEl.querySelectorAll("[data-scan-idx]").forEach((b) => {
          b.classList.toggle("active", Number(b.dataset.scanIdx) === ui.scanIdx);
        });
      });
    });
  }

  function rerenderRightPane(cardEl, card, idxNumber) {
    const rightPane = cardEl.querySelector("[data-right-pane]");
    const ud = card.user_decision;
    cardEl.classList.remove("dec-border-confirmed", "dec-border-corrected", "dec-border-flagged");
    if (ud) cardEl.classList.add(`dec-border-${ud.status}`);

    rightPane.innerHTML = renderCardRightPaneHtml(card, idxNumber);
    wireRightPane(cardEl, card, idxNumber);
  }

  async function renderFieldsSlot(cardEl, card) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    const slot = cardEl.querySelector("[data-fields-slot]");
    if (!slot) return;
    if (!ui.showFields) {
      slot.innerHTML = "";
      return;
    }

    let detail = state.detailCache.get(cid);
    if (!detail) {
      slot.innerHTML = `<div class="secondary-panel" style="color:var(--muted);">Lade Originaldaten…</div>`;
      detail = await apiJson(`/api/item/${encodeURIComponent(cid)}`);
      state.detailCache.set(cid, detail);
    }

    slot.innerHTML = renderOriginalDataHtml(detail, ui);
    slot.querySelectorAll("[data-dtab]").forEach((b) => {
      b.addEventListener("click", () => {
        ui.dataTab = b.dataset.dtab;
        renderFieldsSlot(cardEl, card);
      });
    });
    slot.querySelectorAll("[data-toggle-empty]").forEach((cb) => {
      cb.addEventListener("change", () => {
        ui.showEmpty = cb.checked;
        renderFieldsSlot(cardEl, card);
      });
    });
    slot.querySelector("[data-copy-json]")?.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(
          JSON.stringify(
            {
              content_id: detail.content_id,
              musenalm_id: detail.musenalm_id,
              user_decision: detail.user_decision,
              decision_response: detail.decision_response,
            },
            null,
            2
          )
        );
        toast("JSON kopiert", "ok");
      } catch {
        toast("Kopieren fehlgeschlagen", "err");
      }
    });
  }

  function wireRightPane(cardEl, card, idxNumber) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    const draft = ensureDraft(card);
    const rightPane = cardEl.querySelector("[data-right-pane]");

    // Role pills (click directly on person!)
    rightPane.querySelectorAll("[data-dec-agent]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = Number(btn.dataset.decAgent);
        const role = btn.dataset.decRole;
        const ar = draft.agent_roles[idx];
        if (!ar || ar.removed) return;
        const pos = ar.roles.indexOf(role);
        if (pos >= 0) {
          if (ar.roles.length > 1) ar.roles.splice(pos, 1);
        } else if (role !== "Künstler:in" && ar.roles.length === 1 && ar.roles[0] === "Künstler:in") {
          ar.roles = [role];
        } else if (role === "Künstler:in") {
          ar.roles = ["Künstler:in"];
        } else {
          ar.roles.push(role);
        }
        rerenderRightPane(cardEl, card, idxNumber);
      });
    });

    // Toggle probability bars per person
    rightPane.querySelectorAll("[data-toggle-probs]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = Number(btn.dataset.toggleProbs);
        if (ui.openProbs.has(idx)) ui.openProbs.delete(idx);
        else ui.openProbs.add(idx);
        rerenderRightPane(cardEl, card, idxNumber);
      });
    });

    // Remove / restore person
    rightPane.querySelectorAll("[data-remove-added]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = Number(btn.dataset.removeAdded);
        if (draft.agent_roles[idx]?.added) {
          draft.agent_roles.splice(idx, 1);
          rerenderRightPane(cardEl, card, idxNumber);
        }
      });
    });

    rightPane.querySelectorAll("[data-toggle-remove]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = Number(btn.dataset.toggleRemove);
        const ar = draft.agent_roles[idx];
        if (ar && !ar.added) {
          ar.removed = !ar.removed;
          rerenderRightPane(cardEl, card, idxNumber);
        }
      });
    });

    // Add person from agents.xml
    const addRoleSel = rightPane.querySelector("[data-add-role-select]");
    if (addRoleSel) {
      addRoleSel.addEventListener("change", () => {
        draft.defaultAddRole = addRoleSel.value;
      });
    }

    const agInput = rightPane.querySelector("[data-agent-search]");
    const agDrop = rightPane.querySelector("[data-agent-dropdown]");
    if (agInput && agDrop) {
      const addAgent = (ag) => {
        draft.agent_roles.push({
          relation_id: "",
          agent_id: ag.id,
          agent_musenalm_id: ag.mid || "",
          name: ag.name,
          biographical_data: ag.bio || "",
          added: true,
          removed: false,
          ai_roles: [],
          roles: [draft.defaultAddRole || "Stecher:in"],
          ev: null,
        });
        rerenderRightPane(cardEl, card, idxNumber);
      };

      const renderMatches = () => {
        const raw = agInput.value.trim().toLowerCase();
        if (!raw) {
          agDrop.classList.add("hidden");
          agDrop.innerHTML = "";
          return;
        }
        const terms = raw.split(/\s+/).filter(Boolean);
        const existingIds = new Set(draft.agent_roles.map((ar) => ar.agent_id));
        const matches = [];
        for (const ag of state.agents) {
          if (existingIds.has(ag.id)) continue;
          let ok = true;
          for (const t of terms) {
            if (!ag._q.includes(t)) {
              ok = false;
              break;
            }
          }
          if (ok) {
            matches.push(ag);
            if (matches.length >= 25) break;
          }
        }
        if (!matches.length) {
          agDrop.innerHTML = `<div style="padding:9px 12px;color:var(--muted);font-size:0.86rem;">Keine Person gefunden</div>`;
          agDrop.classList.remove("hidden");
          return;
        }
        agDrop.innerHTML = matches
          .map(
            (ag) => `
            <button type="button" class="agent-option" data-pick-agent="${esc(ag.id)}">
              <span><strong>${esc(ag.name)}</strong>${ag.bio ? ` (${esc(ag.bio)})` : ""}</span>
              <span class="agent-option-meta">${esc([ag.prof, ag.mid ? "ID " + ag.mid : ""].filter(Boolean).join(" · "))}</span>
            </button>
          `
          )
          .join("");
        agDrop.classList.remove("hidden");
        agDrop.querySelectorAll("[data-pick-agent]").forEach((btn) => {
          btn.addEventListener("mousedown", (ev) => {
            ev.preventDefault();
            const picked = matches.find((a) => a.id === btn.dataset.pickAgent);
            if (picked) addAgent(picked);
          });
        });
      };

      agInput.addEventListener("input", renderMatches);
      agInput.addEventListener("focus", renderMatches);
      agDrop.addEventListener("mousedown", (ev) => ev.preventDefault());
      agInput.addEventListener("blur", () => {
        setTimeout(() => agDrop.classList.add("hidden"), 150);
      });
      agInput.addEventListener("keydown", (ev) => {
        if (ev.key === "Enter") {
          const firstBtn = agDrop.querySelector("[data-pick-agent]");
          if (firstBtn) {
            ev.preventDefault();
            firstBtn.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
          }
        }
      });
    }

    // Note input
    rightPane.querySelector("[data-dec-note]")?.addEventListener("input", (e) => {
      draft.note = e.target.value;
    });

    // Save / Flag / Delete
    rightPane.querySelector("[data-dec-save]")?.addEventListener("click", () => {
      const status = isDraftDifferentFromAI(card, draft) ? "corrected" : "confirmed";
      saveDecision(cardEl, card, idxNumber, status);
    });

    rightPane.querySelector("[data-dec-flag]")?.addEventListener("click", () => {
      saveDecision(cardEl, card, idxNumber, "flagged");
    });

    rightPane.querySelector("[data-dec-delete]")?.addEventListener("click", () => {
      deleteDecision(cardEl, card, idxNumber);
    });

    // Media panel toggle & pills
    rightPane.querySelector("[data-toggle-media]")?.addEventListener("click", () => {
      ui.showMedia = !ui.showMedia;
      rerenderRightPane(cardEl, card, idxNumber);
    });

    rightPane.querySelectorAll("[data-dec-media]").forEach((btn) => {
      btn.addEventListener("click", () => {
        draft.media_choice = btn.dataset.decMedia;
        rerenderRightPane(cardEl, card, idxNumber);
      });
    });

    // Original XML fields toggle
    rightPane.querySelector("[data-toggle-fields]")?.addEventListener("click", () => {
      ui.showFields = !ui.showFields;
      rerenderRightPane(cardEl, card, idxNumber);
    });

    if (ui.showFields) {
      renderFieldsSlot(cardEl, card);
    }
  }

  async function saveDecision(cardEl, card, idxNumber, status) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    const draft = ensureDraft(card);
    if (ui.saving) return;
    ui.saving = true;
    rerenderRightPane(cardEl, card, idxNumber);

    try {
      const payload = {
        status,
        media_choice: draft.media_choice,
        note: draft.note || "",
        agent_roles: draft.agent_roles.map((ar) => ({
          relation_id: ar.relation_id,
          agent_id: ar.agent_id,
          agent_musenalm_id: ar.agent_musenalm_id || "",
          name: ar.name,
          added: Boolean(ar.added),
          removed: Boolean(ar.removed),
          roles: ar.removed ? [] : ar.roles,
        })),
      };
      const res = await apiJson(`/api/item/${encodeURIComponent(cid)}/decision`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });

      card.user_decision = res.user_decision;
      if (state.detailCache.has(cid)) state.detailCache.get(cid).user_decision = res.user_decision;
      const idxItem = state.byId.get(cid);
      if (idxItem) {
        idxItem.ud = res.user_decision.status;
        idxItem.ud_at = res.user_decision.decided_at;
        if (payload.note && !idxItem.q.includes(payload.note.toLowerCase())) {
          idxItem.q += " " + payload.note.toLowerCase();
        }
      }
      toast(`Gespeichert (${res.elapsed_ms} ms)`, "ok");
      renderHeaderStatsAndChips();
    } catch (err) {
      toast(`Fehler: ${err.message}`, "err");
    } finally {
      ui.saving = false;
      rerenderRightPane(cardEl, card, idxNumber);
    }
  }

  async function deleteDecision(cardEl, card, idxNumber) {
    const cid = card.content_id;
    const ui = getCardUi(cid);
    if (ui.saving) return;
    ui.saving = true;
    rerenderRightPane(cardEl, card, idxNumber);

    try {
      const res = await apiJson(`/api/item/${encodeURIComponent(cid)}/decision`, { method: "DELETE" });
      card.user_decision = null;
      if (state.detailCache.has(cid)) state.detailCache.get(cid).user_decision = null;
      state.drafts.delete(cid);
      const idxItem = state.byId.get(cid);
      if (idxItem) {
        idxItem.ud = "";
        idxItem.ud_at = "";
      }
      toast(`Zurückgesetzt (${res.elapsed_ms} ms)`, "ok");
      renderHeaderStatsAndChips();
    } catch (err) {
      toast(`Fehler: ${err.message}`, "err");
    } finally {
      ui.saving = false;
      rerenderRightPane(cardEl, card, idxNumber);
    }
  }

  // ---- Pagination & Feed ----
  function renderPager(elId, page, totalPages) {
    const el = document.getElementById(elId);
    if (totalPages <= 1) {
      el.innerHTML = "";
      return;
    }
    el.innerHTML = `
      <button class="btn btn-sm" data-go="1" ${page <= 1 ? "disabled" : ""}>«</button>
      <button class="btn btn-sm" data-go="${page - 1}" ${page <= 1 ? "disabled" : ""}>‹</button>
      <span><strong>${page}</strong> / ${totalPages}</span>
      <button class="btn btn-sm" data-go="${page + 1}" ${page >= totalPages ? "disabled" : ""}>›</button>
      <button class="btn btn-sm" data-go="${totalPages}" ${page >= totalPages ? "disabled" : ""}>»</button>
    `;
    el.querySelectorAll("button[data-go]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filters.page = Number(btn.dataset.go);
        renderBrowsePage();
        window.scrollTo({ top: 0, behavior: "smooth" });
      });
    });
  }

  function applyFiltersAndRender() {
    const f = state.filters;
    const matched = state.allItems.filter((it) => matchesFilters(it, f));
    sortItems(matched, f.sort);
    state.filtered = matched;

    const totalPages = Math.max(1, Math.ceil(matched.length / f.page_size));
    if (f.page > totalPages) f.page = totalPages;

    updateFilterIndicators();
    renderBrowsePage();
  }

  async function renderBrowsePage() {
    const mySeq = ++renderSeq;
    const { page, page_size } = state.filters;
    const total = state.filtered.length;
    const totalPages = Math.max(1, Math.ceil(total / page_size));
    const start = (page - 1) * page_size;
    const pageSlice = state.filtered.slice(start, start + page_size);

    document.getElementById("list-count").textContent =
      total > 0
        ? `${(start + 1).toLocaleString("de-DE")}–${(start + pageSlice.length).toLocaleString("de-DE")} von ${total.toLocaleString("de-DE")}`
        : `0 Treffer`;

    renderPager("pager-top", page, totalPages);
    renderPager("pager-bottom", page, totalPages);

    const feedEl = document.getElementById("cards-feed");
    if (!pageSlice.length) {
      feedEl.innerHTML = `<div class="empty-state">Keine Einträge für diese Filter gefunden.</div>`;
      return;
    }

    const neededIds = pageSlice.map((it) => it.id).filter((id) => !state.cardCache.has(id));
    if (neededIds.length) {
      feedEl.innerHTML = `<div class="empty-state">Lade ${pageSlice.length} Einträge…</div>`;
      const resp = await apiJson("/api/items/batch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ids: neededIds }),
      });
      if (mySeq !== renderSeq) return;
      for (const c of resp.items || []) {
        state.cardCache.set(c.content_id, c);
      }
    }

    const cards = pageSlice.map((it) => state.cardCache.get(it.id)).filter(Boolean);
    feedEl.innerHTML = cards.map((c, idx) => renderFeedCardShellHtml(c, start + idx + 1)).join("");

    feedEl.querySelectorAll(".feed-card").forEach((el) => {
      const card = state.cardCache.get(el.dataset.cardCid);
      const idxNum = Number(el.dataset.cardIdx);
      if (card) {
        wireImagePane(el, card);
        wireRightPane(el, card, idxNum);
      }
    });
  }

  // ---- Lightbox ----
  function openLightbox(url, caption) {
    lbZoom = 1;
    document.getElementById("lightbox-img").src = url;
    document.getElementById("lightbox-caption").textContent = caption || "";
    document.getElementById("lb-open-raw").href = url;
    applyLightboxZoom();
    document.getElementById("lightbox").classList.remove("hidden");
  }

  function applyLightboxZoom() {
    const stage = document.getElementById("lightbox-stage");
    const img = document.getElementById("lightbox-img");
    const label = document.getElementById("lb-zoom-label");
    if (lbZoom <= 1) {
      stage.classList.remove("zoomed");
      img.style.width = "";
      label.textContent = "Fit";
    } else {
      stage.classList.add("zoomed");
      img.style.width = `${Math.round(lbZoom * 100)}%`;
      label.textContent = `${Math.round(lbZoom * 100)}%`;
    }
  }

  function closeLightbox() {
    document.getElementById("lightbox").classList.add("hidden");
  }

  function wireGlobalEvents() {
    const qInput = document.getElementById("filter-q");
    qInput.addEventListener("input", () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        state.filters.q = qInput.value.trim();
        state.filters.page = 1;
        applyFiltersAndRender();
      }, 130);
    });

    document.getElementById("btn-clear-q").addEventListener("click", () => {
      qInput.value = "";
      state.filters.q = "";
      state.filters.page = 1;
      applyFiltersAndRender();
    });

    // Collapsible filter drawer
    document.getElementById("btn-toggle-filters").addEventListener("click", () => {
      document.getElementById("filter-drawer").classList.toggle("hidden");
    });

    // Global "Details" toggle (show all probability bars on all cards)
    document.getElementById("toggle-show-probs").addEventListener("change", (e) => {
      state.showAllProbs = e.target.checked;
      document.querySelectorAll(".feed-card").forEach((el) => {
        const card = state.cardCache.get(el.dataset.cardCid);
        if (card) rerenderRightPane(el, card, Number(el.dataset.cardIdx));
      });
    });

    // Segmented review status
    document.querySelectorAll("#quick-review-seg .seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.filters.review = btn.dataset.review;
        document.getElementById("filter-review-detail").value = btn.dataset.review;
        state.filters.page = 1;
        applyFiltersAndRender();
      });
    });

    // Quick preset pills
    document.querySelectorAll("#quick-presets .qpill").forEach((btn) => {
      btn.addEventListener("click", () => {
        const p = btn.dataset.preset;
        const already = btn.classList.contains("active");
        if (p === "agent_lt_80" || p === "agent_mismatch") {
          state.filters.uncertainty = already ? "ALL" : p;
          document.getElementById("filter-uncertainty").value = state.filters.uncertainty;
        } else if (p === "kuenstler") {
          state.filters.role = already ? "ALL" : "Künstler:in";
          renderHeaderStatsAndChips();
        } else if (p === "double") {
          state.filters.role = already ? "ALL" : "DOUBLE";
          renderHeaderStatsAndChips();
        } else if (p === "flagged") {
          state.filters.review = already ? "ALL" : "flagged";
          document.getElementById("filter-review-detail").value = state.filters.review;
        }
        state.filters.page = 1;
        applyFiltersAndRender();
      });
    });

    const bindSelect = (id, key, isNum = false) => {
      document.getElementById(id).addEventListener("change", (e) => {
        state.filters[key] = isNum ? Number(e.target.value) : e.target.value;
        state.filters.page = 1;
        applyFiltersAndRender();
      });
    };
    bindSelect("filter-sort", "sort");
    bindSelect("filter-uncertainty", "uncertainty");
    bindSelect("filter-review-detail", "review");
    bindSelect("filter-scan", "scan");
    bindSelect("filter-mtype", "mtype");
    bindSelect("filter-page-size", "page_size", true);

    const maxConfEl = document.getElementById("filter-max-conf");
    maxConfEl.addEventListener("input", () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        state.filters.max_conf = maxConfEl.value.trim();
        state.filters.page = 1;
        applyFiltersAndRender();
      }, 150);
    });

    document.getElementById("btn-reset-filters").addEventListener("click", () => {
      state.filters = {
        q: "",
        media: "ALL",
        role: "ALL",
        mtype: "ALL",
        uncertainty: "ALL",
        max_conf: "",
        review: "ALL",
        scan: "ALL",
        sort: "agent_conf_asc",
        page: 1,
        page_size: Number(document.getElementById("filter-page-size").value) || 50,
      };
      qInput.value = "";
      maxConfEl.value = "";
      document.getElementById("filter-sort").value = "agent_conf_asc";
      document.getElementById("filter-uncertainty").value = "ALL";
      document.getElementById("filter-review-detail").value = "ALL";
      document.getElementById("filter-scan").value = "ALL";
      document.getElementById("filter-mtype").value = "ALL";
      renderHeaderStatsAndChips();
      applyFiltersAndRender();
    });

    // Lightbox
    document.getElementById("lb-close").addEventListener("click", closeLightbox);
    document.getElementById("lb-zoom-in").addEventListener("click", () => {
      lbZoom = lbZoom <= 1 ? 1.5 : Math.min(4, lbZoom + 0.5);
      applyLightboxZoom();
    });
    document.getElementById("lb-zoom-out").addEventListener("click", () => {
      lbZoom = lbZoom <= 1.5 ? 1 : lbZoom - 0.5;
      applyLightboxZoom();
    });
    document.getElementById("lb-zoom-reset").addEventListener("click", () => {
      lbZoom = 1;
      applyLightboxZoom();
    });
    document.getElementById("lightbox-stage").addEventListener("click", (e) => {
      if (e.target.id === "lightbox-stage") closeLightbox();
    });

    // Stats modal
    document.getElementById("btn-stats").addEventListener("click", () => {
      renderStatsModal();
      document.getElementById("stats-modal").classList.remove("hidden");
    });
    document.getElementById("btn-close-stats").addEventListener("click", () => {
      document.getElementById("stats-modal").classList.add("hidden");
    });
    document.getElementById("stats-modal").addEventListener("click", (e) => {
      if (e.target.id === "stats-modal") document.getElementById("stats-modal").classList.add("hidden");
    });
    document.querySelectorAll("#stats-thresh-seg .seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.statsThreshold = Number(btn.dataset.sthresh);
        document.querySelectorAll("#stats-thresh-seg .seg-btn").forEach((b) => {
          b.classList.toggle("active", b === btn);
        });
        renderStatsModal();
      });
    });
    document.getElementById("stats-only-filtered").addEventListener("change", (e) => {
      state.statsOnlyFiltered = e.target.checked;
      renderStatsModal();
    });

    // Abbrevs modal
    document.getElementById("btn-abbrevs").addEventListener("click", () => {
      document.getElementById("abbrevs-modal").classList.remove("hidden");
    });
    document.getElementById("btn-close-abbrevs").addEventListener("click", () => {
      document.getElementById("abbrevs-modal").classList.add("hidden");
    });
    document.getElementById("abbrevs-modal").addEventListener("click", (e) => {
      if (e.target.id === "abbrevs-modal") document.getElementById("abbrevs-modal").classList.add("hidden");
    });

    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") {
        closeLightbox();
        document.getElementById("abbrevs-modal").classList.add("hidden");
        document.getElementById("stats-modal").classList.add("hidden");
      }
    });
  }

  async function init() {
    wireGlobalEvents();
    document.getElementById("list-count").textContent = "Lade 20.911 Einträge…";
    const data = await apiJson("/api/index");
    state.abbrevs = data.abbrevs || [];
    state.agents = (data.agents || []).map((ag) => ({
      ...ag,
      _q: `${ag.name} ${ag.bio} ${ag.pseud} ${ag.prof} ${ag.mid}`.toLowerCase(),
    }));
    state.allItems = data.items || [];
    state.byId = new Map(state.allItems.map((it) => [it.id, it]));

    renderAbbrevsModal();
    renderHeaderStatsAndChips();
    applyFiltersAndRender();
  }

  init().catch((err) => {
    document.getElementById("list-count").textContent = "Fehler: " + err.message;
    toast("Fehler beim Laden: " + err.message, "err");
  });
})();
