// csvscope dashboard: hash-routed pages over /api/state, live via SSE.
"use strict";
(() => {
  const $ = (s, el = document) => el.querySelector(s);
  const view = $("#view");
  const tip = $("#tip");
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const nf = new Intl.NumberFormat("en-US");

  // ---- token, theme --------------------------------------------------
  const params = new URLSearchParams(location.search);
  let token = params.get("token") || sessionStorage.getItem("csvscope-token") || "";
  if (params.get("token")) sessionStorage.setItem("csvscope-token", token);

  const savedTheme = params.get("theme") || localStorage.getItem("csvscope-theme");
  const prefersDark = matchMedia("(prefers-color-scheme: dark)").matches;
  setTheme(savedTheme || (prefersDark ? "dark" : "light"), false);
  function setTheme(t, save) {
    document.documentElement.dataset.theme = t;
    if (save) localStorage.setItem("csvscope-theme", t);
  }
  $("#themeBtn").addEventListener("click", () => {
    setTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark", true);
    render();
  });

  // ---- helpers -------------------------------------------------------
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const fmtN = (n) => nf.format(Math.round(n || 0));
  const sum = (a) => a.reduce((x, y) => x + y, 0);
  const clamp = (x, lo, hi) => Math.max(lo, Math.min(hi, x));
  function pct(part, total, digits = 1) {
    if (!total) return "0%";
    const p = (100 * part) / total;
    if (p > 0 && p < 0.1) return "<0.1%";
    return (Math.round(p * 10 ** digits) / 10 ** digits) + "%";
  }
  function fmtBytes(n) {
    if (!n) return "unknown size";
    const u = ["B", "KB", "MB", "GB"];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i ? n.toFixed(1) : n) + " " + u[i];
  }
  function fmtVal(x, type) {
    if (x == null || Number.isNaN(x)) return "-";
    if (type === "date") return new Date(Math.round(x * 86400) * 1000).toISOString().slice(0, 10);
    const a = Math.abs(x);
    if (a >= 1e6) return x.toExponential(2);
    if (a !== 0 && a < 1e-3) return x.toExponential(2);
    if (type === "int" && Number.isInteger(x)) return nf.format(x);
    return nf.format(Math.round(x * 100) / 100);
  }
  const cssv = (n) => getComputedStyle(document.documentElement).getPropertyValue(n).trim();
  function rgb(hex) {
    const h = hex.replace("#", "");
    const v = h.length === 3 ? h.split("").map((c) => c + c).join("") : h;
    return [0, 2, 4].map((i) => parseInt(v.slice(i, i + 2), 16));
  }
  const mix = (a, b, t) => a.map((x, i) => Math.round(x + (b[i] - x) * t));
  const rgba = (c, a = 1) => `rgba(${c[0]},${c[1]},${c[2]},${a})`;

  function sparkline(vals, w, h, color) {
    if (!vals.length) return "";
    const max = Math.max(...vals, 1e-9);
    const step = vals.length > 1 ? w / (vals.length - 1) : w;
    const pts = vals.map((v, i) => [i * step, h - 2 - (v / max) * (h - 6)]);
    const line = pts.map((p, i) => (i ? "L" : "M") + p[0].toFixed(1) + " " + p[1].toFixed(1)).join("");
    const area = line + `L${w} ${h}L0 ${h}Z`;
    return `<svg class="mini" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" aria-hidden="true">
      <path d="${area}" fill="${color}" opacity=".16"/><path d="${line}" fill="none" stroke="${color}" stroke-width="1.8" stroke-linejoin="round"/></svg>`;
  }
  function miniBars(vals, w, h, color) {
    if (!vals.length) return "";
    const max = Math.max(...vals, 1e-9);
    const bw = w / vals.length;
    const bars = vals.map((v, i) => {
      const bh = v > 0 ? Math.max(2, (v / max) * (h - 2)) : 1;
      return `<rect x="${(i * bw + 1).toFixed(1)}" y="${(h - bh).toFixed(1)}" width="${Math.max(1, bw - 2).toFixed(1)}" height="${bh.toFixed(1)}" rx="1.5" fill="${color}" opacity="${v > 0 ? 0.9 : 0.25}"/>`;
    }).join("");
    return `<svg class="mini" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" aria-hidden="true">${bars}</svg>`;
  }
  function donut(frac, size, color, track) {
    const r = size / 2 - 5, c = 2 * Math.PI * r;
    const f = clamp(frac, 0, 1);
    return `<svg class="mini" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true">
      <circle cx="${size / 2}" cy="${size / 2}" r="${r}" fill="none" stroke="${track}" stroke-width="7"/>
      <circle cx="${size / 2}" cy="${size / 2}" r="${r}" fill="none" stroke="${color}" stroke-width="7" stroke-linecap="round"
        stroke-dasharray="${(c * Math.max(f, f > 0 ? 0.02 : 0)).toFixed(2)} ${c.toFixed(2)}" transform="rotate(-90 ${size / 2} ${size / 2})"/></svg>`;
  }
  function histSVG(col, w, h, opts = {}) {
    const hgm = col.histogram || {};
    const counts = hgm.counts || [];
    if (!counts.length) return `<svg width="${w}" height="${h}" aria-hidden="true"><line x1="0" y1="${h - 1}" x2="${w}" y2="${h - 1}" stroke="${cssv("--rule")}"/></svg>`;
    const max = Math.max(...counts, 1);
    const n = counts.length;
    const bw = w / n;
    const numeric = hgm.kind === "numeric";
    const color = numeric ? cssv("--navy-bar") : cssv("--mustard");
    let shade = "";
    if (numeric && opts.fences && col.stats && hgm.hi > hgm.lo) {
      const xOf = (v) => clamp(((v - hgm.lo) / (hgm.hi - hgm.lo)) * w, 0, w);
      const lf = xOf(col.stats.lower_fence), uf = xOf(col.stats.upper_fence);
      if (lf > 0) shade += `<rect x="0" y="0" width="${lf}" height="${h}" fill="${cssv("--terra")}" opacity=".08"/>`;
      if (uf < w) shade += `<rect x="${uf}" y="0" width="${w - uf}" height="${h}" fill="${cssv("--terra")}" opacity=".08"/>`;
    }
    const bars = counts.map((v, i) => {
      const bh = v > 0 ? Math.max(1.5, (v / max) * (h - 4)) : 0;
      let fill = color;
      if (numeric && col.stats && hgm.hi > hgm.lo) {
        const mid = hgm.lo + ((i + 0.5) / n) * (hgm.hi - hgm.lo);
        if (mid < col.stats.lower_fence || mid > col.stats.upper_fence) fill = cssv("--terra");
      }
      const gap = bw > 6 ? 1.5 : 0.5;
      return `<rect x="${(i * bw + gap / 2).toFixed(2)}" y="${(h - 1 - bh).toFixed(2)}" width="${Math.max(0.5, bw - gap).toFixed(2)}" height="${bh.toFixed(2)}" rx="${bw > 8 ? 2 : 0.5}" fill="${fill}">
        ${opts.titles ? `<title>${esc(numeric ? fmtVal(hgm.lo + (i / n) * (hgm.hi - hgm.lo), col.type) + " to " + fmtVal(hgm.lo + ((i + 1) / n) * (hgm.hi - hgm.lo), col.type) : hgm.labels[i])}: ${fmtN(v)}</title>` : ""}</rect>`;
    }).join("");
    return `<svg width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" aria-hidden="true">${shade}${bars}
      <line x1="0" y1="${h - 0.5}" x2="${w}" y2="${h - 0.5}" stroke="${cssv("--rule")}"/></svg>`;
  }
  const typeBadge = (c) => `<span class="badge t-${esc(c.type)}">${esc(c.type)}${c.date_layout ? " " + esc(c.date_layout) : ""}</span>`;
  const kindBadge = (k) => `<span class="badge k-${esc(k)}">${esc(k)}</span>`;
  const issues = (c) => c.missing + c.malformed + c.outliers;

  function emptyState(kind, title, text, extra = "") {
    const art = {
      scan: `<svg viewBox="0 0 150 120" aria-hidden="true"><rect class="ill-fill ill-line" x="30" y="14" width="78" height="96" rx="8"/>
        <path class="ill-line" d="M44 36h50M44 50h50M44 64h34"/><circle class="ill-mustard" cx="100" cy="80" r="20"/><path class="ill-line" d="M114 94l16 16"/></svg>`,
      rules: `<svg viewBox="0 0 150 120" aria-hidden="true"><rect class="ill-fill ill-line" x="34" y="18" width="70" height="90" rx="8"/><rect class="ill-mustard" x="52" y="10" width="34" height="14" rx="4"/>
        <path class="ill-line" d="M48 48l5 5 9-10M70 48h22M48 70l5 5 9-10M70 70h22M48 92h44"/><rect class="ill-terra" x="96" y="56" width="40" height="12" rx="3" transform="rotate(-30 116 62)"/></svg>`,
      clean: `<svg viewBox="0 0 150 120" aria-hidden="true"><rect class="ill-fill ill-line" x="20" y="22" width="110" height="78" rx="8"/>
        <path class="ill-line" d="M20 44h110M56 22v78M93 22v78M20 66h110M20 88h110" opacity=".5"/><circle class="ill-mustard" cx="112" cy="30" r="16"/><path class="ill-line" d="M105 30l5 5 9-10"/></svg>`,
      lock: `<svg viewBox="0 0 150 120" aria-hidden="true"><rect class="ill-terra" x="45" y="52" width="60" height="50" rx="8"/><path class="ill-line" d="M58 52V40a17 17 0 0 1 34 0v12"/><circle cx="75" cy="76" r="5" fill="currentColor"/></svg>`,
    }[kind] || "";
    return `<div class="card empty">${art}<h2>${esc(title)}</h2><p>${text}</p>${extra}</div>`;
  }

  // ---- state and live updates ---------------------------------------
  let S = null;
  let loaded = 0;
  let live = "connecting";

  async function api(path, opts = {}) {
    const res = await fetch(path, { ...opts, headers: { "X-Csvscope-Token": token } });
    if (res.status === 401) throw Object.assign(new Error("unauthorized"), { code: 401 });
    if (!res.ok) throw new Error(res.statusText);
    return res.json();
  }
  async function load() {
    try {
      S = await api("api/state");
      loaded = S.version;
      if (live === "connecting") setLive(S.status === "scanning" ? "scanning" : "live");
      chrome();
      render();
    } catch (e) {
      if (e.code === 401) {
        S = null;
        view.innerHTML = emptyState("lock", "Token required", "Open the address printed by <code>csvscope serve</code>; it carries the access token as <code>?token=...</code>.");
        setLive("locked");
      }
    }
  }
  function setLive(s) {
    live = s;
    const el = $("#live");
    el.className = "live " + (s === "live" ? "on" : s === "scanning" ? "busy" : "");
    el.querySelector("span").textContent = s;
  }
  function connect() {
    if (!window.EventSource) return;
    const es = new EventSource("api/events?token=" + encodeURIComponent(token));
    es.addEventListener("state", (ev) => {
      const d = JSON.parse(ev.data);
      if (d.status === "scanning") {
        setLive("scanning");
        showProgress({ phase: "profile", rows: 0, bytes: 0, total: S && S.report ? S.report.size_bytes : 0 });
      } else {
        setLive("live");
        $("#progress").hidden = true;
      }
      if (d.version !== loaded || d.status !== (S && S.status)) load();
    });
    es.addEventListener("progress", (ev) => showProgress(JSON.parse(ev.data)));
    es.onerror = () => setLive("offline");
    es.onopen = () => { if (live !== "scanning") setLive("live"); };
  }
  function showProgress(p) {
    const box = $("#progress");
    box.hidden = false;
    const frac = p.total ? clamp(p.bytes / p.total, 0, 1) : 0;
    const phase = { profile: "Profiling", check: "Checking values", validate: "Validating rules" }[p.phase] || "Scanning";
    $("#progressBar").style.width = (p.total ? frac * 100 : 30) + "%";
    $("#progressText").textContent = `${phase} · ${fmtN(p.rows)} rows${p.total ? " · " + pct(p.bytes, p.total, 0) : ""}`;
  }
  $("#rescan").addEventListener("click", () => api("api/rescan", { method: "POST" }).catch(() => {}));

  function chrome() {
    if (!S) return;
    const name = (S.file || "").split(/[\\/]/).pop();
    $("#fileName").textContent = name || "no file";
    $("#fileChip").title = S.file || "";
    const r = S.report;
    $("#fileMeta").textContent = r ? `${fmtN(r.rows)} rows · ${r.columns.length} columns · ${fmtBytes(r.size_bytes)}` : S.status;
    $("#scanned").textContent = r ? `scanned ${new Date(r.scanned_at).toLocaleString("en-US", { dateStyle: "medium", timeStyle: "short" })} in ${fmtN(r.duration_ms)} ms` : "";
    document.title = name ? `${name} · csvscope` : "csvscope";
  }

  // ---- routing -------------------------------------------------------
  const pages = { overview, matrix, columns, rules, problems, about };
  const titles = {
    overview: ["data quality report", "Overview"],
    matrix: ["where values are missing", "Missing-value matrix"],
    columns: ["types, ranges and shapes", "Columns"],
    rules: ["declared expectations", "Rules"],
    problems: ["rows worth a second look", "Problem rows"],
    about: ["how csvscope reads a file", "About"],
  };
  function route() {
    const parts = location.hash.replace(/^#\/?/, "").split("/");
    const page = pages[parts[0]] ? parts[0] : "overview";
    return { page, arg: parts[1] };
  }
  let cleanup = null;
  function render() {
    const { page, arg } = route();
    document.querySelectorAll(".nav a").forEach((a) => a.classList.toggle("active", a.dataset.page === page));
    const [eb, t] = titles[page];
    $("#eyebrow").textContent = eb;
    $("#title").textContent = t;
    if (cleanup) { cleanup(); cleanup = null; }
    hideTip();
    if (!S) return;
    if (page !== "about" && !S.report) {
      view.innerHTML = S.status === "error"
        ? emptyState("scan", "The file could not be read", esc(S.error))
        : emptyState("scan", "Reading the file", "csvscope is streaming the file; the report appears as soon as the scan finishes.");
      return;
    }
    view.style.animation = "none";
    void view.offsetWidth;
    view.style.animation = "";
    pages[page](S, arg);
  }
  addEventListener("hashchange", render);
  let resizeTimer;
  addEventListener("resize", () => { clearTimeout(resizeTimer); resizeTimer = setTimeout(render, 150); });
  addEventListener("keydown", (e) => {
    if (e.target.closest("input, textarea") || e.metaKey || e.ctrlKey || e.altKey) return;
    const keys = { 1: "overview", 2: "matrix", 3: "columns", 4: "rules", 5: "problems", 6: "about" };
    if (keys[e.key]) location.hash = "#/" + keys[e.key];
    if (e.key === "t") $("#themeBtn").click();
  });

  function showTip(html, x, y) {
    tip.innerHTML = html;
    tip.hidden = false;
    const r = tip.getBoundingClientRect();
    tip.style.left = clamp(x + 14, 8, innerWidth - r.width - 8) + "px";
    tip.style.top = clamp(y + 14, 8, innerHeight - r.height - 8) + "px";
  }
  function hideTip() { tip.hidden = true; }

  // ---- overview ------------------------------------------------------
  function scoreColor(s) { return s >= 90 ? cssv("--sage") : s >= 75 ? cssv("--mustard") : cssv("--terra"); }
  function grade(s) { return s >= 95 ? "Clean" : s >= 85 ? "Good" : s >= 70 ? "Fair" : "Needs work"; }

  function overview(S) {
    const r = S.report;
    const cols = r.columns;
    const bins = r.matrix.bins;
    const ncol = cols.length || 1;
    const missingShare = bins.map((b) => sum(b.hits) / Math.max(1, b.rows * ncol));
    const R = 70, C = 2 * Math.PI * R;
    const sc = scoreColor(r.score);
    const types = {};
    cols.forEach((c) => { types[c.type] = (types[c.type] || 0) + 1; });
    const typeColor = { int: "--navy-bar", float: "--terra-soft", date: "--sage", email: "--terra", bool: "--mustard", string: "--rule" };
    const worst = [...cols].filter((c) => issues(c) > 0).sort((a, b) => issues(b) - issues(a)).slice(0, 7);
    const maxRows = Math.max(1, ...cols.map((c) => c.filled + c.missing));
    const v = S.validation;
    const failing = v ? v.rules.filter((x) => x.violations > 0 && x.severity === "error").length : 0;

    view.innerHTML = `
      <div class="grid ov-top">
        <div class="card score-card">
          <div class="ring">
            <svg viewBox="0 0 170 170"><circle class="track" cx="85" cy="85" r="${R}"/><circle class="tick" cx="85" cy="85" r="${R}"/>
              <circle class="val" id="ringVal" cx="85" cy="85" r="${R}" stroke="${sc}" stroke-dasharray="${C.toFixed(2)}" stroke-dashoffset="${reduce ? (C * (1 - r.score / 100)).toFixed(2) : C.toFixed(2)}"/></svg>
            <div class="center"><div><b>${Math.round(r.score)}</b><span>quality</span></div></div>
          </div>
          <div>
            <span class="label">Overall</span>
            <h2 style="font-size:24px;margin-top:2px">${grade(r.score)}</h2>
            <span class="grade" style="background:color-mix(in srgb, ${sc} 16%, transparent);color:${sc}">${r.score.toFixed(1)} / 100</span>
            <dl class="meta">
              <dt>Rows</dt><dd class="num">${fmtN(r.rows)}</dd>
              <dt>Columns</dt><dd class="num">${cols.length}</dd>
              <dt>Size</dt><dd>${fmtBytes(r.size_bytes)}</dd>
              <dt>Delimiter</dt><dd>${esc(r.delimiter)}${r.bom ? " · BOM" : ""}</dd>
              <dt>Reads</dt><dd>${r.passes === 2 ? "2, exact" : "1, estimated"}</dd>
            </dl>
          </div>
        </div>
        <div class="grid kpis">
          <div class="card kpi" style="--accent:var(--terra)">
            <span class="label">Missing cells</span>
            <div class="big">${fmtN(r.missing_cells)}</div>
            <div class="sub">${pct(r.missing_cells, r.cells)} of ${fmtN(r.cells)} cells · ${fmtN(r.problem_counts.missing)} rows affected</div>
            ${sparkline(missingShare, 132, 56, cssv("--terra"))}
          </div>
          <div class="card kpi" style="--accent:var(--mustard)">
            <span class="label">Malformed values</span>
            <div class="big">${fmtN(r.malformed_cells)}</div>
            <div class="sub">in ${cols.filter((c) => c.malformed > 0).length} of ${cols.length} columns</div>
            ${miniBars(cols.map((c) => c.malformed), 132, 56, cssv("--mustard"))}
          </div>
          <div class="card kpi" style="--accent:var(--sage)">
            <span class="label">Duplicate rows</span>
            <div class="big">${r.duplicates_approximate ? "&ge; " : ""}${fmtN(r.duplicate_rows)}</div>
            <div class="sub">${pct(r.duplicate_rows, r.rows)} of rows · ${fmtN(r.ragged_rows)} ragged</div>
            ${donut(r.rows ? r.duplicate_rows / r.rows : 0, 62, cssv("--sage"), cssv("--grid"))}
          </div>
          <div class="card kpi" style="--accent:var(--navy-bar)">
            <span class="label">Outliers</span>
            <div class="big">${r.passes < 2 ? "~" : ""}${fmtN(r.outlier_cells)}</div>
            <div class="sub">${r.outlier_method === "zscore" ? "z-score" : "IQR fences"} over ${cols.filter((c) => c.stats).length} numeric and date columns</div>
            ${miniBars(cols.map((c) => c.outliers), 132, 56, cssv("--navy-bar"))}
          </div>
        </div>
      </div>
      <div class="grid ov-mid" style="margin-top:16px">
        <div class="card">
          <div class="card-head"><div><h2>Where the problems are</h2><p>missing, malformed and outlying values per column</p></div><a class="link" href="#/columns">all columns</a></div>
          ${worst.length ? `<div class="worst">${worst.map((c) => `
            <a href="#/columns/${c.index}"><span class="nm">${esc(c.name)}</span>
              <span class="stack" title="${fmtN(c.missing)} missing, ${fmtN(c.malformed)} malformed, ${fmtN(c.outliers)} outliers">
                <i style="width:${(100 * c.missing) / maxRows}%;background:var(--terra)"></i><i style="width:${(100 * c.malformed) / maxRows}%;background:var(--mustard)"></i><i style="width:${(100 * c.outliers) / maxRows}%;background:var(--navy-bar)"></i>
              </span><span class="ct">${fmtN(issues(c))}</span></a>`).join("")}</div>
            <div class="legend" style="margin-top:12px"><span><i style="background:var(--terra)"></i>missing</span><span><i style="background:var(--mustard)"></i>malformed</span><span><i style="background:var(--navy-bar)"></i>outliers</span></div>`
            : `<p class="muted">Every column is complete and well-formed.</p>`}
        </div>
        <div class="card">
          <div class="card-head"><div><h2>Column types</h2><p>inferred from every value, majority wins</p></div></div>
          <div class="typestrip">${Object.entries(types).map(([t, n]) => `<i style="flex:${n};background:var(${typeColor[t] || "--rule"})" title="${n} ${t}"></i>`).join("")}</div>
          <div class="legend">${Object.entries(types).map(([t, n]) => `<span><i style="background:var(${typeColor[t] || "--rule"})"></i>${n} ${t}</span>`).join("")}</div>
          <div style="margin-top:18px;display:grid;grid-template-columns:1fr 1fr;gap:12px">
            <div><span class="label">Unique columns</span><div class="big" style="font-size:24px">${cols.filter((c) => c.unique).length}</div><div class="sub">${esc(cols.filter((c) => c.unique).map((c) => c.name).slice(0, 3).join(", ") || "none")}</div></div>
            <div><span class="label">Rules</span><div class="big" style="font-size:24px">${v ? `${failing}<span class="muted" style="font-size:16px"> / ${v.rules.length} failing</span>` : "-"}</div><div class="sub">${v ? `${fmtN(v.violations)} violations` : "no rules file loaded"}</div></div>
          </div>
        </div>
      </div>
      <div class="card" style="margin-top:16px">
        <div class="card-head"><div><h2>Missing-value matrix</h2><p>${fmtN(r.rows)} rows folded into ${bins.length} bands; darker means more empty cells</p></div><a class="link" href="#/matrix">open the matrix</a></div>
        <a class="preview" href="#/matrix" aria-label="Open the missing-value matrix"><canvas id="mxPreview"></canvas></a>
      </div>`;

    if (!reduce) requestAnimationFrame(() => requestAnimationFrame(() => {
      const el = $("#ringVal");
      if (el) el.style.strokeDashoffset = (C * (1 - r.score / 100)).toFixed(2);
    }));
    const cv = $("#mxPreview");
    const m = new Matrix(cv, r, { compact: true, width: cv.parentElement.clientWidth });
    cleanup = () => m.stop();
  }

  // ---- matrix (signature) -------------------------------------------
  let mxSort = "file";
  class Matrix {
    constructor(cv, rep, opts) {
      this.cv = cv; this.rep = rep; this.o = opts;
      this.order = rep.columns.map((c) => c.index);
      if (opts.sort === "missing") this.order.sort((a, b) => rep.columns[b].missing - rep.columns[a].missing || a - b);
      this.colors = {
        grid: cssv("--grid"), soft: rgb(cssv("--terra-soft")), terra: rgb(cssv("--terra")), ink: cssv("--ink"),
        ink2: cssv("--ink-2"), muted: cssv("--muted"), rule: cssv("--rule"), navy: cssv("--navy-bar"),
        mustard: cssv("--mustard"), paper: cssv("--card-solid"),
      };
      this.layout();
      this.hover = null;
      this.t = reduce ? 1 : 0;
      if (!opts.compact) this.bind();
      this.start = performance.now();
      this.frame = this.frame.bind(this);
      this.raf = requestAnimationFrame(this.frame);
    }
    layout() {
      const o = this.o, n = this.order.length || 1, bins = this.rep.matrix.bins.length || 1;
      if (o.compact) {
        this.L = 0; this.T = 0; this.R = 0; this.B = 0;
        this.colW = o.width / n;
        this.cellsH = 150;
      } else {
        this.L = 74; this.namesH = 92; this.histH = 52; this.T = this.namesH + this.histH + 12; this.R = 96; this.B = 34;
        this.colW = clamp((o.width - this.L - this.R) / n, 30, 110);
        this.cellsH = clamp(bins * 7, 300, 470);
      }
      this.binH = this.cellsH / bins;
      this.W = this.L + this.colW * n + this.R;
      this.H = this.T + this.cellsH + this.B;
      const dpr = window.devicePixelRatio || 1;
      this.cv.width = Math.round(this.W * dpr); this.cv.height = Math.round(this.H * dpr);
      this.cv.style.width = this.W + "px"; this.cv.style.height = this.H + "px";
      this.ctx = this.cv.getContext("2d");
      this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    }
    stop() { cancelAnimationFrame(this.raf); this.stopped = true; }
    frame(now) {
      if (this.stopped) return;
      if (!reduce) this.t = clamp((now - this.start) / 1300, 0, 1);
      this.draw();
      if (this.t < 1) this.raf = requestAnimationFrame(this.frame);
    }
    reveal(ci, y) {
      if (this.t >= 1) return 1;
      const n = this.order.length || 1;
      const d = (ci / n) * 0.45 + y * 0.35;
      return clamp((this.t * 1.8 - d) / 0.35, 0, 1);
    }
    cellColor(ratio) {
      const k = this.colors;
      if (ratio <= 0) return null;
      return rgba(mix(k.soft, k.terra, Math.sqrt(ratio)));
    }
    draw() {
      const { ctx, rep, o, colors: k } = this;
      const bins = rep.matrix.bins, cols = rep.columns;
      ctx.clearRect(0, 0, this.W, this.H);
      const x0 = this.L, y0 = this.T;
      // grid backdrop
      ctx.fillStyle = k.grid;
      ctx.fillRect(x0, y0, this.colW * this.order.length, this.cellsH);
      // cells
      const gapX = this.colW > 12 ? 2 : 0.5;
      for (let ci = 0; ci < this.order.length; ci++) {
        const col = this.order[ci];
        const x = x0 + ci * this.colW;
        for (let bi = 0; bi < bins.length; bi++) {
          const b = bins[bi];
          const ratio = b.rows ? b.hits[col] / b.rows : 0;
          const y = y0 + bi * this.binH;
          const a = this.reveal(ci, bi / bins.length);
          if (ratio > 0 && a > 0) {
            ctx.globalAlpha = a;
            ctx.fillStyle = this.cellColor(ratio);
            ctx.fillRect(x + gapX / 2, y, this.colW - gapX, Math.max(this.binH - (this.binH > 4 ? 1 : 0), 0.6));
          }
        }
        ctx.globalAlpha = 1;
        // column separators
        ctx.fillStyle = o.compact ? "transparent" : k.paper;
        if (!o.compact && ci > 0) ctx.fillRect(x - 0.5, y0, 1, this.cellsH);
      }
      if (o.compact) return;
      ctx.strokeStyle = k.rule;
      ctx.lineWidth = 1;
      ctx.strokeRect(x0 - 0.5, y0 - 0.5, this.colW * this.order.length + 1, this.cellsH + 1);

      // names and mini histograms
      ctx.font = "12px \"Segoe UI\", \"Helvetica Neue\", Arial, sans-serif";
      for (let ci = 0; ci < this.order.length; ci++) {
        const c = cols[this.order[ci]];
        const cx = x0 + ci * this.colW + this.colW / 2;
        ctx.save();
        ctx.translate(cx - 4, this.namesH - 6);
        ctx.rotate(-Math.PI / 5);
        ctx.fillStyle = this.hover && this.hover.ci === ci ? k.ink : k.ink2;
        const label = c.name.length > 20 ? c.name.slice(0, 19) + "…" : c.name;
        ctx.fillText(label, 0, 0);
        ctx.restore();
        this.drawHist(c, x0 + ci * this.colW + 4, this.namesH + 4, this.colW - 8, this.histH - 10);
      }
      // row labels
      ctx.font = "11px Consolas, \"Cascadia Mono\", Menlo, monospace";
      ctx.fillStyle = k.muted;
      ctx.textAlign = "right";
      ctx.textBaseline = "middle";
      const ticks = Math.min(bins.length, 7);
      for (let i = 0; i < ticks; i++) {
        const bi = Math.round((i / Math.max(1, ticks - 1)) * (bins.length - 1));
        const b = bins[bi];
        if (!b) continue;
        ctx.fillText("row " + fmtN(b.start + 1), x0 - 10, y0 + bi * this.binH + this.binH / 2);
      }
      // per-band profile on the right
      const px = x0 + this.colW * this.order.length + 12, pw = this.R - 24;
      const shares = bins.map((b) => sum(b.hits) / Math.max(1, b.rows * cols.length));
      const maxS = Math.max(...shares, 1e-9);
      ctx.textAlign = "left";
      ctx.fillStyle = k.muted;
      ctx.fillText("per band", px, y0 - 10);
      for (let bi = 0; bi < bins.length; bi++) {
        const w = (shares[bi] / maxS) * pw * this.t;
        if (w <= 0) continue;
        ctx.fillStyle = rgba(k.terra, 0.75);
        ctx.fillRect(px, y0 + bi * this.binH, w, Math.max(this.binH - (this.binH > 4 ? 1 : 0), 0.6));
      }
      // missing share under each column
      ctx.textAlign = "center";
      ctx.textBaseline = "top";
      for (let ci = 0; ci < this.order.length; ci++) {
        const c = cols[this.order[ci]];
        const total = c.filled + c.missing;
        ctx.fillStyle = c.missing ? rgba(k.terra) : k.muted;
        ctx.fillText(c.missing ? pct(c.missing, total, 0) : "0", x0 + ci * this.colW + this.colW / 2, y0 + this.cellsH + 9);
      }
      // hover
      if (this.hover) {
        const { ci, bi } = this.hover;
        ctx.strokeStyle = k.ink;
        ctx.lineWidth = 1.5;
        ctx.strokeRect(x0 + ci * this.colW + 0.75, y0 + 0.75, this.colW - 1.5, this.cellsH - 1.5);
        if (bi != null) {
          ctx.fillStyle = "rgba(127,127,127,.12)";
          ctx.fillRect(x0, y0 + bi * this.binH, this.colW * this.order.length, Math.max(this.binH, 2));
        }
      }
    }
    drawHist(c, x, y, w, h) {
      const { ctx, colors: k } = this;
      const counts = (c.histogram && c.histogram.counts) || [];
      ctx.fillStyle = k.rule;
      ctx.fillRect(x, y + h, w, 1);
      if (!counts.length) return;
      const max = Math.max(...counts, 1);
      const bw = w / counts.length;
      ctx.fillStyle = c.histogram.kind === "numeric" ? k.navy : k.mustard;
      ctx.globalAlpha = 0.9;
      counts.forEach((v, i) => {
        if (!v) return;
        const bh = Math.max(1, (v / max) * h * this.t);
        ctx.fillRect(x + i * bw + (bw > 3 ? 0.5 : 0), y + h - bh, Math.max(0.6, bw - (bw > 3 ? 1 : 0)), bh);
      });
      ctx.globalAlpha = 1;
    }
    bind() {
      const cv = this.cv;
      const at = (e) => {
        const r = cv.getBoundingClientRect();
        const x = e.clientX - r.left, y = e.clientY - r.top;
        const ci = Math.floor((x - this.L) / this.colW);
        if (ci < 0 || ci >= this.order.length) return null;
        if (y >= this.T && y < this.T + this.cellsH) return { ci, bi: clamp(Math.floor((y - this.T) / this.binH), 0, this.rep.matrix.bins.length - 1) };
        if (y < this.T) return { ci, bi: null };
        return null;
      };
      cv.addEventListener("mousemove", (e) => {
        const h = at(e);
        this.hover = h;
        if (this.t >= 1) this.draw();
        if (!h) return hideTip();
        const c = this.rep.columns[this.order[h.ci]];
        if (h.bi == null) {
          showTip(`<b>${esc(c.name)}</b> <small>${esc(c.type)} · ${fmtN(c.missing)} missing (${pct(c.missing, c.filled + c.missing)}) · ${fmtN(c.distinct)} distinct</small>`, e.clientX, e.clientY);
        } else {
          const b = this.rep.matrix.bins[h.bi];
          showTip(`<b>${esc(c.name)}</b><small>rows ${fmtN(b.start + 1)}–${fmtN(b.start + b.rows)}</small>${fmtN(b.hits[this.order[h.ci]])} of ${fmtN(b.rows)} empty (${pct(b.hits[this.order[h.ci]], b.rows)})`, e.clientX, e.clientY);
        }
      });
      cv.addEventListener("mouseleave", () => { this.hover = null; hideTip(); if (this.t >= 1) this.draw(); });
      cv.addEventListener("click", (e) => { const h = at(e); if (h) location.hash = "#/columns/" + this.order[h.ci]; });
    }
  }

  function matrix(S) {
    const r = S.report;
    const cols = r.columns, bins = r.matrix.bins;
    const worstCol = [...cols].sort((a, b) => b.missing - a.missing)[0];
    let worstBin = null, worstShare = 0;
    bins.forEach((b) => {
      const s = sum(b.hits) / Math.max(1, b.rows * cols.length);
      if (s > worstShare) { worstShare = s; worstBin = b; }
    });
    const complete = r.rows - (r.problem_counts.missing || 0);
    view.innerHTML = `
      <div class="card mx-card">
        <div class="card-head">
          <div><h2>Columns × rows</h2><p>${fmtN(r.rows)} rows in ${bins.length} bands of ${fmtN(r.matrix.bin_size)}; each cell is the share of empty values in that band. A histogram of the column's values sits on top.</p></div>
          <div class="mx-tools"><button class="btn small ${mxSort === "file" ? "on" : ""}" data-sort="file" type="button">File order</button><button class="btn small ${mxSort === "missing" ? "on" : ""}" data-sort="missing" type="button">Most missing first</button></div>
        </div>
        <div class="mx-wrap" id="mxWrap"><canvas id="mx" role="img" aria-label="Missing-value matrix"></canvas></div>
        <div class="mx-legend"><span>complete</span><span class="ramp"></span><span>all empty</span><span style="margin-left:18px"><svg width="22" height="12"><rect x="1" y="2" width="5" height="10" fill="var(--navy-bar)"/><rect x="8" y="5" width="5" height="7" fill="var(--navy-bar)"/><rect x="15" y="8" width="5" height="4" fill="var(--navy-bar)"/></svg></span><span>value histogram</span><span><svg width="22" height="12"><rect x="1" y="1" width="5" height="11" fill="var(--mustard)"/><rect x="8" y="6" width="5" height="6" fill="var(--mustard)"/><rect x="15" y="9" width="5" height="3" fill="var(--mustard)"/></svg></span><span>most common values</span></div>
      </div>
      <div class="grid mx-side" style="margin-top:16px">
        <div class="card callout"><span class="dot" style="background:var(--terra-soft);color:var(--terra)">%</span><div><span class="label">Most incomplete column</span><h3>${worstCol && worstCol.missing ? esc(worstCol.name) : "none"}</h3><p class="sub">${worstCol && worstCol.missing ? `${fmtN(worstCol.missing)} empty cells, ${pct(worstCol.missing, worstCol.filled + worstCol.missing)} of the column` : "no column has empty cells"}</p></div></div>
        <div class="card callout"><span class="dot" style="background:var(--mustard-soft);color:var(--mustard)">≡</span><div><span class="label">Emptiest stretch of rows</span><h3>${worstBin ? `rows ${fmtN(worstBin.start + 1)}–${fmtN(worstBin.start + worstBin.rows)}` : "none"}</h3><p class="sub">${worstBin ? `${pct(worstShare, 1)} of the cells in this band are empty` : "every band is complete"}</p></div></div>
        <div class="card callout"><span class="dot" style="background:var(--sage-soft);color:var(--sage)">✓</span><div><span class="label">Complete rows</span><h3>${fmtN(complete)} of ${fmtN(r.rows)}</h3><p class="sub">${pct(complete, r.rows)} of rows have a value in every column</p></div></div>
      </div>`;
    let m;
    const draw = () => {
      if (m) m.stop();
      m = new Matrix($("#mx"), r, { width: $("#mxWrap").clientWidth, sort: mxSort });
    };
    draw();
    view.querySelectorAll("[data-sort]").forEach((b) => b.addEventListener("click", () => {
      mxSort = b.dataset.sort;
      view.querySelectorAll("[data-sort]").forEach((x) => x.classList.toggle("on", x === b));
      draw();
    }));
    cleanup = () => m && m.stop();
  }

  // ---- columns -------------------------------------------------------
  function trio(c) {
    if (c.stats) return [["min", fmtVal(c.stats.min, c.type)], ["median", fmtVal(c.stats.p50, c.type)], ["max", fmtVal(c.stats.max, c.type)]];
    const top = c.top && c.top[0];
    return [["distinct", (c.distinct_approximate ? "~" : "") + fmtN(c.distinct)], ["top", top && top.count > 1 ? top.value : "-"], ["length", c.filled ? `${c.min_length}–${c.max_length}` : "-"]];
  }
  function columns(S, arg) {
    const r = S.report;
    if (arg !== undefined && r.columns[+arg]) return columnDetail(S, r.columns[+arg]);
    view.innerHTML = `<div class="grid cols">${r.columns.map((c) => {
      const total = c.filled + c.missing || 1;
      const valid = c.filled - c.malformed;
      return `<a class="card col-card" href="#/columns/${c.index}">
        <div style="display:flex;justify-content:space-between;gap:8px;align-items:center"><span class="nm" title="${esc(c.name)}">${esc(c.name)}</span><span class="badge t-${esc(c.type)}" title="${esc(c.date_layout || c.type)}">${esc(c.type)}</span></div>
        <div class="flags">${c.unique ? `<span class="badge t-date">unique</span>` : ""}${c.missing ? `<span class="badge k-missing">${pct(c.missing, total)} empty</span>` : ""}${c.malformed ? `<span class="badge k-malformed">${fmtN(c.malformed)} malformed</span>` : ""}${c.outliers ? `<span class="badge k-outlier">${c.outliers_estimated ? "~" : ""}${fmtN(c.outliers)} outliers</span>` : ""}</div>
        ${histSVG(c, 252, 58, { fences: true })}
        <div class="fill" title="${fmtN(valid)} valid, ${fmtN(c.malformed)} malformed, ${fmtN(c.missing)} missing"><i style="width:${(100 * valid) / total}%"></i><i class="bad" style="width:${(100 * c.malformed) / total}%"></i></div>
        <div class="trio">${trio(c).map(([k, v]) => `<div><span>${k}</span><b title="${esc(v)}">${esc(v)}</b></div>`).join("")}</div>
      </a>`;
    }).join("")}</div>`;
    view.querySelectorAll(".col-card svg").forEach((s) => { s.style.width = "100%"; });
  }

  function boxPlot(c, w) {
    const s = c.stats, h = c.histogram;
    if (!s || !(h.hi > h.lo)) return "";
    const x = (v) => clamp(((v - h.lo) / (h.hi - h.lo)) * w, 0, w);
    const ink = cssv("--ink"), terra = cssv("--terra");
    return `<svg width="100%" height="46" viewBox="0 0 ${w} 46" preserveAspectRatio="none" aria-label="box plot">
      <line x1="${x(s.min)}" x2="${x(s.max)}" y1="23" y2="23" stroke="${ink}" stroke-width="1.3"/>
      <line x1="${x(s.lower_fence)}" x2="${x(s.lower_fence)}" y1="8" y2="38" stroke="${terra}" stroke-dasharray="3 3"/>
      <line x1="${x(s.upper_fence)}" x2="${x(s.upper_fence)}" y1="8" y2="38" stroke="${terra}" stroke-dasharray="3 3"/>
      <rect x="${x(s.p25)}" y="12" width="${Math.max(2, x(s.p75) - x(s.p25))}" height="22" rx="4" fill="${cssv("--mustard-soft")}" stroke="${ink}" stroke-width="1.3"/>
      <line x1="${x(s.p50)}" x2="${x(s.p50)}" y1="12" y2="34" stroke="${ink}" stroke-width="2.4"/>
      <line x1="${x(s.min)}" x2="${x(s.min)}" y1="16" y2="30" stroke="${ink}" stroke-width="1.3"/>
      <line x1="${x(s.max)}" x2="${x(s.max)}" y1="16" y2="30" stroke="${ink}" stroke-width="1.3"/></svg>`;
  }

  function columnDetail(S, c) {
    const r = S.report;
    $("#eyebrow").textContent = `column ${c.index + 1} of ${r.columns.length}`;
    $("#title").textContent = c.name;
    const total = c.filled + c.missing;
    const s = c.stats;
    const stat = (k, v) => `<div><span>${k}</span><b>${v}</b></div>`;
    const kinds = Object.entries(c.kinds || {}).sort((a, b) => b[1] - a[1]);
    const kindMax = Math.max(1, ...kinds.map((k) => k[1]));
    const topMax = Math.max(1, ...(c.top || []).map((t) => t.count));
    const probs = r.problems.filter((p) => p.column === c.name || (p.kind === "missing" && (p.column || "").split(", ").includes(c.name))).slice(0, 12);
    const hg = c.histogram;
    view.innerHTML = `
      <a class="back" href="#/columns">← all columns</a>
      <div class="grid detail-top">
        <div class="card">
          <div class="card-head"><div><h2>${hg.kind === "numeric" ? "Distribution" : "Most common values"}</h2>
            <p>${hg.kind === "numeric" ? `${hg.counts.length} equal-width bins${hg.estimated ? ", estimated from a sample" : ""}; shaded areas lie beyond the outlier fences` : "share of filled values"}</p></div>${typeBadge(c)}</div>
          ${hg.kind === "numeric" ? `<div id="bigHist"></div>
            <div style="display:flex;justify-content:space-between;font-family:var(--mono);font-size:12px;color:var(--muted);margin-top:4px"><span>${fmtVal(hg.lo, c.type)}</span><span>${fmtVal((hg.lo + hg.hi) / 2, c.type)}</span><span>${fmtVal(hg.hi, c.type)}</span></div>
            <div style="margin-top:12px">${boxPlot(c, 700)}</div>`
            : `<div class="bars">${(c.top || []).map((t) => `<div class="row"><span class="v" title="${esc(t.value)}">${esc(t.value)}</span><span class="track"><i style="width:${(100 * t.count) / topMax}%"></i></span><span class="n">${fmtN(t.count)}</span></div>`).join("") || `<p class="muted">No values.</p>`}</div>
              ${c.top_approximate ? `<p class="sub" style="margin-top:10px">Counts cover the first 1,000 distinct values seen.</p>` : ""}`}
        </div>
        <div class="card">
          <div class="card-head"><h2>Summary</h2>${c.unique ? `<span class="badge t-date">unique</span>` : ""}</div>
          <div class="stats">
            ${stat("filled", fmtN(c.filled))}${stat("missing", pct(c.missing, total))}${stat("malformed", fmtN(c.malformed))}${stat("outliers", (c.outliers_estimated ? "~" : "") + fmtN(c.outliers))}
            ${stat("distinct", (c.distinct_approximate ? "~" : "") + fmtN(c.distinct))}${stat("length", c.filled ? `${c.min_length}–${c.max_length}` : "-")}
            ${s ? stat("mean", fmtVal(s.mean, c.type)) + stat("std dev", c.type === "date" ? fmtN(s.stddev) + " d" : fmtVal(s.stddev, "float")) +
              stat("min", fmtVal(s.min, c.type)) + stat("p25", fmtVal(s.p25, c.type)) + stat("median", fmtVal(s.p50, c.type)) + stat("p75", fmtVal(s.p75, c.type)) +
              stat("max", fmtVal(s.max, c.type)) + stat("fences", `${fmtVal(s.lower_fence, c.type)} … ${fmtVal(s.upper_fence, c.type)}`) : ""}
          </div>
        </div>
      </div>
      <div class="grid detail-top" style="margin-top:16px">
        <div class="card">
          <div class="card-head"><div><h2>Problem rows</h2><p>examples from this column</p></div><a class="link" href="#/problems">all problems</a></div>
          ${probs.length ? `<table><thead><tr><th>Row</th><th>Kind</th><th>Value</th><th>Detail</th></tr></thead><tbody>
            ${probs.map((p) => `<tr><td class="r">${fmtN(p.row)}</td><td>${kindBadge(p.kind)}</td><td class="val">${p.value ? `<mark>${esc(p.value)}</mark>` : "<span class=muted>empty</span>"}</td><td>${esc(p.detail)}</td></tr>`).join("")}</tbody></table>`
            : emptyState("clean", "Nothing to flag", "No example rows were recorded for this column.").replace("card empty", "empty")}
        </div>
        <div class="card">
          <div class="card-head"><div><h2>What the values look like</h2><p>every filled value classified on its own</p></div></div>
          <div class="bars">${kinds.map(([k, n]) => `<div class="row"><span class="v">${esc(k)}</span><span class="track"><i style="width:${(100 * n) / kindMax}%;background:${k === c.type || (c.type === "float" && k === "int") ? "var(--navy-bar)" : "var(--mustard)"}"></i></span><span class="n">${fmtN(n)}</span></div>`).join("")}</div>
          ${c.malformed_examples && c.malformed_examples.length ? `<div style="margin-top:16px"><span class="label">Do not fit ${esc(c.type)}</span><div class="chips" style="margin-top:8px">${c.malformed_examples.map((v) => `<span class="chip">${esc(v)}</span>`).join("")}</div></div>` : ""}
        </div>
      </div>`;
    const bh = $("#bigHist");
    if (bh) bh.innerHTML = histSVG(c, Math.max(300, bh.clientWidth), 200, { fences: true, titles: true });
  }

  // ---- rules ---------------------------------------------------------
  function strip(vals, w, h) {
    if (!vals || !vals.length) return "";
    const max = Math.max(...vals, 1);
    const bw = w / vals.length;
    return `<svg width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" aria-hidden="true"><rect width="${w}" height="${h}" rx="6" fill="${cssv("--grid")}"/>
      ${vals.map((v, i) => v ? `<rect x="${(i * bw).toFixed(1)}" y="${(h - 3 - (v / max) * (h - 8)).toFixed(1)}" width="${Math.max(1.2, bw - 1).toFixed(1)}" height="${((v / max) * (h - 8)).toFixed(1)}" rx="1" fill="${cssv("--terra")}"/>` : "").join("")}</svg>`;
  }
  function rules(S) {
    if (!S.rules_file) {
      view.innerHTML = emptyState("rules", "No rules loaded", "Describe what the data should look like in a JSON file and start the dashboard with <code>-rules rules.json</code>. The same file drives <code>csvscope validate</code>, which exits with status 1 when an error-severity rule fails.",
        `<pre class="code" style="text-align:left">{
  "rules": [
    { "column": "customer_id", "type": "unique" },
    { "column": "email", "type": "regex", "pattern": "^[^@]+@example\\\\.com$" },
    { "column": "age", "type": "range", "min": 18, "max": 100 },
    { "column": "plan", "type": "enum", "values": ["free", "pro"] },
    { "column": "signup_date", "type": "date_format", "format": "YYYY-MM-DD" },
    { "column": "country", "type": "not_null", "severity": "warn" }
  ]
}</pre>`);
      return;
    }
    if (S.rules_error || !S.validation) {
      view.innerHTML = `<div class="card err"><h2>The rules could not be applied</h2><p class="sub">${esc(S.rules_error || "no result yet")}</p></div>`;
      return;
    }
    const v = S.validation;
    const st = (x) => x.violations === 0 ? "pass" : x.severity === "warn" ? "warn" : "fail";
    const n = { pass: 0, fail: 0, warn: 0 };
    v.rules.forEach((x) => n[st(x)]++);
    const total = v.rules.length || 1;
    view.innerHTML = `
      <div class="grid rule-sum">
        <div class="card kpi" style="--accent:var(--ink)"><span class="label">Rules</span><div class="big">${v.rules.length}</div><div class="sub">${esc((S.rules_file || "").split(/[\\/]/).pop())} · ${fmtN(v.rows)} rows</div>${donut(1, 58, cssv("--ink-2"), cssv("--grid"))}</div>
        <div class="card kpi" style="--accent:var(--sage)"><span class="label">Passed</span><div class="big sage">${n.pass}</div><div class="sub">${pct(n.pass, total, 0)} of rules</div>${donut(n.pass / total, 58, cssv("--sage"), cssv("--grid"))}</div>
        <div class="card kpi" style="--accent:var(--terra)"><span class="label">Failed</span><div class="big terra">${n.fail}</div><div class="sub">${v.failed ? "validate exits with status 1" : "validate exits with status 0"}</div>${donut(n.fail / total, 58, cssv("--terra"), cssv("--grid"))}</div>
        <div class="card kpi" style="--accent:var(--mustard)"><span class="label">Warnings</span><div class="big mustard">${n.warn}</div><div class="sub">${fmtN(v.violations)} violations in all</div>${donut(n.warn / total, 58, cssv("--mustard"), cssv("--grid"))}</div>
      </div>
      <div class="rules-list" style="margin-top:16px">
        ${v.rules.map((x, i) => `<div class="card rule">
          <span class="rubber ${st(x)}" style="animation-delay:${reduce ? 0 : i * 60}ms">${st(x).toUpperCase()}</span>
          <div class="what"><h3>${esc(x.label)}</h3><p>${esc(x.column)} · ${esc(x.description)}</p></div>
          <div class="strip" title="violations along the file, top to bottom">${strip(x.strip, 220, 38)}</div>
          <div class="cnt"><b class="${x.violations ? (x.severity === "warn" ? "mustard" : "terra") : "sage"}">${x.approximate ? "&ge;" : ""}${fmtN(x.violations)}</b><span>of ${fmtN(x.checked)} checked</span></div>
          ${x.examples.length ? `<details><summary>${x.examples.length} example${x.examples.length > 1 ? "s" : ""}</summary>
            <table style="margin-top:8px"><thead><tr><th>Row</th><th>Line</th><th>Value</th><th>Why</th></tr></thead><tbody>
            ${x.examples.map((e) => `<tr><td class="r">${fmtN(e.row)}</td><td class="r">${fmtN(e.line)}</td><td class="val">${e.value.trim() ? `<mark>${esc(e.value)}</mark>` : "<span class=muted>empty</span>"}</td><td>${esc(e.detail)}</td></tr>`).join("")}
            </tbody></table></details>` : ""}
        </div>`).join("")}
      </div>`;
  }

  // ---- problem rows --------------------------------------------------
  let probFilter = "all";
  const openRows = new Set();
  function problems(S) {
    const r = S.report;
    const kinds = ["malformed", "outlier", "duplicate", "ragged", "missing", "parse"].filter((k) => (r.problem_counts[k] || 0) > 0);
    if (!kinds.length) {
      view.innerHTML = emptyState("clean", "No problem rows", "Every row has a value in every column, every value fits its column type, and no row repeats another.");
      return;
    }
    if (probFilter !== "all" && !kinds.includes(probFilter)) probFilter = "all";
    const list = r.problems.filter((p) => probFilter === "all" || p.kind === probFilter);
    const names = r.columns.map((c) => c.name);
    const shown = r.problems.filter((p) => probFilter === "all" || p.kind === probFilter).length;
    const totalFor = probFilter === "all" ? sum(kinds.map((k) => r.problem_counts[k])) : r.problem_counts[probFilter];
    view.innerHTML = `
      <div class="card">
        <div class="card-head" style="flex-wrap:wrap">
          <div class="filters">
            <button type="button" data-k="all" class="${probFilter === "all" ? "on" : ""}">All <b>${fmtN(r.problems.length)}</b></button>
            ${kinds.map((k) => `<button type="button" data-k="${k}" class="${probFilter === k ? "on" : ""}">${k} <b>${fmtN(r.problem_counts[k])}</b></button>`).join("")}
          </div>
          <p>showing ${fmtN(shown)} example rows of ${fmtN(totalFor)} findings · click a row to see the whole record</p>
        </div>
        <table><thead><tr><th style="width:70px">Row</th><th style="width:60px">Line</th><th style="width:110px">Kind</th><th>Column</th><th>Value</th><th>Detail</th></tr></thead>
        <tbody>${list.map((p, i) => {
          const id = `${p.kind}-${p.row}-${i}`;
          const hot = new Set((p.column || "").split(", "));
          return `<tr class="click" data-id="${id}"><td class="r">${fmtN(p.row)}</td><td class="r">${fmtN(p.line)}</td><td>${kindBadge(p.kind)}</td>
            <td>${esc(p.column || "-")}</td><td class="val">${p.value ? `<mark>${esc(p.value)}</mark>` : `<span class="muted">-</span>`}</td><td>${esc(p.detail)}</td></tr>
            ${openRows.has(id) && p.record ? `<tr><td></td><td colspan="5"><div class="record">${p.record.map((v, j) => `<span class="${hot.has(names[j]) ? "hot" : ""}"><small>${esc(names[j] || "extra")}</small>${esc(v) || "<em>empty</em>"}</span>`).join("")}</div></td></tr>` : ""}`;
        }).join("")}</tbody></table>
      </div>`;
    view.querySelectorAll("[data-k]").forEach((b) => b.addEventListener("click", () => { probFilter = b.dataset.k; render(); }));
    view.querySelectorAll("tr.click").forEach((tr) => tr.addEventListener("click", () => {
      const id = tr.dataset.id;
      if (openRows.has(id)) openRows.delete(id); else openRows.add(id);
      render();
    }));
  }

  // ---- about ---------------------------------------------------------
  function about(S) {
    const r = S.report;
    view.innerHTML = `
      <div class="grid about">
        <div class="card">
          <div class="card-head"><div><h2>Streaming, in constant memory</h2><p>the file is read row by row and never held in memory</p></div></div>
          <svg class="pipeline" viewBox="0 0 640 230" role="img" aria-label="csvscope pipeline">
            <defs><marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="var(--terra)"/></marker></defs>
            <rect class="box" x="10" y="80" width="96" height="62" rx="10"/><text x="58" y="107" text-anchor="middle">file.csv</text><text class="s" x="58" y="124" text-anchor="middle">any size</text>
            <rect class="box" x="140" y="80" width="110" height="62" rx="10"/><text x="195" y="104" text-anchor="middle">sniff</text><text class="s" x="195" y="121" text-anchor="middle">BOM, delimiter</text><text class="s" x="195" y="134" text-anchor="middle">, ; tab |</text>
            <rect class="box hot" x="284" y="18" width="150" height="100" rx="10"/><text x="359" y="40" text-anchor="middle">pass 1: sketches</text>
            <text class="s" x="359" y="60" text-anchor="middle">types · Welford mean/var</text><text class="s" x="359" y="75" text-anchor="middle">P² quantiles · reservoir</text><text class="s" x="359" y="90" text-anchor="middle">HyperLogLog · row hashes</text><text class="s" x="359" y="105" text-anchor="middle">binned missing matrix</text>
            <rect class="box" x="284" y="146" width="150" height="66" rx="10"/><text x="359" y="170" text-anchor="middle">pass 2: checks</text><text class="s" x="359" y="188" text-anchor="middle">malformed rows, exact</text><text class="s" x="359" y="202" text-anchor="middle">outliers and histograms</text>
            <rect class="box" x="470" y="80" width="150" height="62" rx="10"/><text x="545" y="104" text-anchor="middle">report</text><text class="s" x="545" y="121" text-anchor="middle">table · json · markdown</text><text class="s" x="545" y="134" text-anchor="middle">this dashboard</text>
            <path class="flow" d="M106 111H138" marker-end="url(#ah)"/><path class="flow" d="M250 104C266 104 266 70 282 70" marker-end="url(#ah)"/>
            <path class="flow" d="M250 118C266 118 266 178 282 178" marker-end="url(#ah)"/><path class="flow" d="M434 68C452 68 452 104 468 104" marker-end="url(#ah)"/><path class="flow" d="M434 178C452 178 452 120 468 120" marker-end="url(#ah)"/>
          </svg>
          <p class="sub" style="margin-top:8px">Memory depends on the number of columns, not rows. The second read runs only when the input is a file; from standard input csvscope reads once and estimates outliers from a sample.</p>
        </div>
        <div class="card">
          <div class="card-head"><h2>This scan</h2></div>
          <dl class="defs">
            <dt>Outlier method</dt><dd>${r ? (r.outlier_method === "zscore" ? "z-score beyond the threshold" : "Tukey fences, 1.5 IQR by default") : "-"}</dd>
            <dt>Reads</dt><dd>${r ? (r.passes === 2 ? "two (exact outliers and malformed rows)" : "one (sampled estimates)") : "-"}</dd>
            <dt>Matrix bands</dt><dd>${r ? `${r.matrix.bins.length} bands of ${fmtN(r.matrix.bin_size)} rows` : "-"}</dd>
            <dt>Duplicates</dt><dd>${r ? (r.duplicates_approximate ? "approximate: the hash set reached its cap" : "exact, by 64-bit row hash") : "-"}</dd>
          </dl>
          <h3 style="margin-top:20px">Keys</h3>
          <div class="keys" style="margin-top:8px"><kbd>1</kbd><span>to <kbd>6</kbd> switch pages</span><kbd>t</kbd><span>light or dark theme</span></div>
        </div>
      </div>
      <div class="card" style="margin-top:16px">
        <div class="card-head"><h2>What the numbers mean</h2></div>
        <dl class="defs">
          <dt>Missing</dt><dd>An empty or blank cell, or a null token such as NA, N/A, null, none, nil, nan, - or ? (configurable with <code>-null</code>).</dd>
          <dt>Type</dt><dd>Each value is classified as bool, int, float, date, email or string. A column takes the most specific type that covers at least half of its filled values; ints count towards float. For dates, the most common layout wins, so a day-first file is not misread month-first.</dd>
          <dt>Malformed</dt><dd>A filled value that does not fit the column type, including dates written in a different layout.</dd>
          <dt>Outlier</dt><dd>A numeric or date value beyond Q1 − k·IQR or Q3 + k·IQR (k = 1.5), or with |z| above 3 when <code>-outliers zscore</code> is used. Quartiles come from P² estimators.</dd>
          <dt>Duplicate</dt><dd>A row whose fields are identical to an earlier row.</dd>
          <dt>Ragged</dt><dd>A row with more or fewer fields than the header.</dd>
          <dt>Score</dt><dd>100 minus up to 70 points for cell problems and up to 30 for row problems, each scaled so a third of cells or rows affected costs the full amount.</dd>
        </dl>
      </div>`;
  }

  // ---- start ---------------------------------------------------------
  render();
  load().then(connect);
})();
