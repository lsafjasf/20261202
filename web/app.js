"use strict";

const state = {
  hypotheses: [],
  note: "",
  reports: [],
  catalog: [],
  lastIssueKeys: new Set(),
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data;
}

function toast(msg, isError = false) {
  const el = $("toast");
  el.textContent = msg;
  el.className = "toast" + (isError ? " err" : "");
  clearTimeout(toast._timer);
  toast._timer = setTimeout(() => el.classList.add("hidden"), 3200);
}

function fmtTime(t) {
  if (!t) return "";
  return new Date(t).toLocaleString("zh-CN", { hour12: false });
}

function valueText(h) {
  return h.value === null || h.value === undefined ? "" : String(h.value);
}

function metricOf(key) {
  return state.catalog.find((m) => m.key === key);
}

function issueKeys(report) {
  const set = new Set();
  if (!report || !report.issues) return set;
  for (const issue of report.issues) {
    for (const key of issue.keys || []) set.add(key);
  }
  return set;
}

function loadAll() {
  return Promise.all([
    api("/api/state"),
    api("/api/catalog"),
  ]).then(([s, catalog]) => {
    state.hypotheses = s.hypotheses || [];
    state.note = s.currentNote || "";
    state.reports = s.reports || [];
    state.catalog = catalog;
    state.lastIssueKeys = new Set();
    renderAll();
  });
}

function renderAll() {
  $("noteInput").value = state.note;
  $("updatedAt").textContent = state.updatedAt
    ? "最近更新 " + fmtTime(state.updatedAt)
    : "";
  renderTable();
  renderSummary(null);
  renderReports();
  renderGraph();
}

function currentPayload() {
  return { hypotheses: state.hypotheses, note: $("noteInput").value };
}

function rowClass(h) {
  const classes = [];
  if (state.lastIssueKeys.has(h.key)) classes.push("row-error");
  if (h.stale) classes.push("row-stale");
  if (h.locked) classes.push("row-locked");
  return classes.join(" ");
}

function statusBadges(h) {
  const badges = [];
  if (state.lastIssueKeys.has(h.key)) badges.push('<span class="badge error">有问题</span>');
  if (h.stale) {
    badges.push('<span class="badge stale" title="上游已变化：' +
      (h.staleFrom || []).join(", ") + '">失效待复核</span>');
  }
  if (h.locked) badges.push('<span class="badge locked">已锁定</span>');
  if (!badges.length) badges.push('<span class="badge ok">正常</span>');
  return badges.join(" ");
}

function renderTable() {
  const tbody = $("hypTbody");
  tbody.innerHTML = "";
  state.hypotheses.forEach((h, idx) => {
    const tr = document.createElement("tr");
    tr.className = rowClass(h);

    const label = h.label || (metricOf(h.key) || {}).label || h.key;
    const unit = h.unit || (metricOf(h.key) || {}).unit || "";
    const upstream = (h.upstream || []).join(", ");

    tr.innerHTML = `
      <td>
        <div><strong>${esc(label)}</strong> <span class="muted small mono">${esc(h.key)}${unit ? " · " + esc(unit) : ""}</span></div>
      </td>
      <td class="num-col">
        <input type="number" step="any" data-field="value" data-idx="${idx}"
               value="${esc(valueText(h))}" ${h.locked ? "disabled" : ""} />
      </td>
      <td><input type="text" class="wide" data-field="note" data-idx="${idx}" value="${esc(h.note || "")}" /></td>
      <td class="small muted mono">${esc(upstream) || "—"}</td>
      <td>${statusBadges(h)}</td>
      <td class="row-actions" style="margin:0">
        <button class="small" data-action="lock" data-idx="${idx}">${h.locked ? "解锁" : "锁定"}</button>
        <button class="small danger" data-action="delete" data-idx="${idx}">删除</button>
      </td>`;
    tbody.appendChild(tr);
  });
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function readRowEdits() {
  document.querySelectorAll("#hypTbody input[data-field]").forEach((input) => {
    const idx = Number(input.dataset.idx);
    const h = state.hypotheses[idx];
    if (input.dataset.field === "value") {
      h.value = input.value === "" ? null : Number(input.value);
    } else {
      h.note = input.value;
    }
  });
}

async function saveCurrent(successMsg) {
  readRowEdits();
  const saved = await api("/api/state", {
    method: "POST",
    body: JSON.stringify(currentPayload()),
  });
  state.hypotheses = saved.hypotheses;
  state.note = saved.currentNote;
  state.updatedAt = saved.updatedAt;
  $("updatedAt").textContent = "最近更新 " + fmtTime(saved.updatedAt);
  if (successMsg) toast(successMsg);
}

const KIND_LABEL = {
  missing: "缺失",
  conflict: "冲突",
  deviation: "偏离历史",
  stale: "失效",
};

async function runCheck() {
  try {
    readRowEdits();
    const report = await api("/api/checks", {
      method: "POST",
      body: JSON.stringify(currentPayload()),
    });
    state.hypotheses = report.hypotheses;
    state.note = $("noteInput").value;
    state.lastIssueKeys = issueKeys(report);
    const stateData = await api("/api/state");
    state.reports = stateData.reports;
    renderTable();
    renderIssues(report);
    renderReports();
    renderGraph();
    $("updatedAt").textContent = "最近更新 " + fmtTime(stateData.updatedAt);
    toast(report.errorCount === 0
      ? `检查完成：${report.issueCount} 条提示，无严重问题`
      : `检查完成：${report.errorCount} 个严重问题 / ${report.issueCount} 条提示`);
  } catch (err) {
    toast(err.message, true);
  }
}

function renderSummary(report) {
  const el = $("summary");
  if (!report) {
    el.className = "summary muted";
    el.textContent = "尚未执行检查。";
    return;
  }
  el.className = "summary";
  const extras = [];
  if (report.recomputed?.length) extras.push("已重算：" + report.recomputed.join(", "));
  if (report.skippedLock?.length) extras.push("锁定跳过：" + report.skippedLock.join(", "));
  el.innerHTML = `<strong>${report.errorCount}</strong> 个严重问题，<strong>${report.issueCount - report.errorCount}</strong> 条预警
    <div class="small muted">${extras.map(esc).join("；")}</div>`;
}

function renderIssues(report) {
  renderSummary(report);
  const list = $("issueList");
  list.innerHTML = "";
  if (!report.issues.length) {
    list.innerHTML = '<div class="issue info"><span class="kind">通过</span><span class="msg">未发现缺失、冲突或明显偏离历史的假设。</span></div>';
    return;
  }
  for (const issue of report.issues) {
    const div = document.createElement("div");
    div.className = "issue " + issue.severity;
    div.innerHTML = `
      <span class="kind">${KIND_LABEL[issue.kind] || issue.kind}</span>
      <span class="badge ${issue.severity === "error" ? "error" : "warn"}">${issue.severity}</span>
      <div class="msg">${esc(issue.message)}</div>
      <div class="sug">建议：${esc(issue.suggestion)}</div>
      <div class="keys">${(issue.keys || []).map((k) =>
        `<span class="key-chip" data-key="${esc(k)}">${esc(k)}</span>`).join("")}</div>`;
    list.appendChild(div);
  }
}

function renderReports() {
  const el = $("reportList");
  if (!state.reports.length) {
    el.className = "report-list muted";
    el.textContent = "暂无报告。";
    return;
  }
  el.className = "report-list";
  el.innerHTML = "";
  state.reports.forEach((meta) => {
    const row = document.createElement("div");
    row.className = "report-item";
    row.innerHTML = `
      <span class="mono small">${esc(meta.id)}</span>
      <span>${fmtTime(meta.createdAt)}</span>
      <span class="${meta.errorCount ? "" : "muted"}">
        ${meta.errorCount} 严重 / ${meta.issueCount} 总计
      </span>
      <button class="small" data-report="${esc(meta.id)}">查看报告</button>`;
    el.appendChild(row);
  });
}

async function openReport(id) {
  try {
    const report = await api("/api/reports/" + encodeURIComponent(id));
    $("modalTitle").textContent = "检查报告 " + report.id;
    const body = $("modalBody");
    body.innerHTML = `
      <p class="muted small">生成于 ${fmtTime(report.createdAt)}</p>
      <div id="modalIssues"></div>`;
    renderIssuesInto(report, $("modalIssues"));
    $("modal").classList.remove("hidden");
  } catch (err) {
    toast(err.message, true);
  }
}

function renderIssuesInto(report, container) {
  if (!report.issues.length) {
    container.innerHTML = '<div class="issue info">未发现问题。</div>';
    return;
  }
  container.innerHTML = report.issues.map((issue) => `
    <div class="issue ${issue.severity}">
      <span class="kind">${KIND_LABEL[issue.kind] || issue.kind}</span>
      <div class="msg">${esc(issue.message)}</div>
      <div class="sug">建议：${esc(issue.suggestion)}</div>
    </div>`).join("");
}

function renderGraph() {
  const container = $("graph");
  const hyps = state.hypotheses;
  if (!hyps.length) {
    container.innerHTML = '<p class="muted small">暂无假设。</p>';
    return;
  }

  const present = new Set(hyps.map((h) => h.key));
  const depth = {};
  const byKey = Object.fromEntries(hyps.map((h) => [h.key, h]));
  const calcDepth = (key, guard) => {
    if (depth[key] !== undefined) return depth[key];
    if (guard.has(key)) return 0;
    guard.add(key);
    const ups = (byKey[key].upstream || []).filter((u) => present.has(u));
    depth[key] = ups.length ? 1 + Math.max(...ups.map((u) => calcDepth(u, guard))) : 0;
    return depth[key];
  };
  hyps.forEach((h) => calcDepth(h.key, new Set()));

  const levels = {};
  hyps.forEach((h) => {
    const d = depth[h.key];
    (levels[d] = levels[d] || []).push(h.key);
  });
  const colW = 190, rowH = 56, padX = 20, padY = 16;
  const cols = Object.keys(levels).map(Number).sort((a, b) => a - b);
  const maxRows = Math.max(...cols.map((d) => levels[d].length));
  const width = padX * 2 + cols.length * colW;
  const height = padY * 2 + maxRows * rowH;
  const pos = {};
  cols.forEach((d) => {
    levels[d].forEach((key, i) => {
      pos[key] = { x: padX + d * colW, y: padY + i * rowH };
    });
  });

  const edgeSvg = [];
  hyps.forEach((h) => {
    (h.upstream || []).filter((u) => present.has(u)).forEach((u) => {
      const a = pos[u], b = pos[h.key];
      edgeSvg.push(`<path class="edge" d="M${a.x + 150},${a.y + 18} C${a.x + 175},${a.y + 18} ${b.x - 25},${b.y + 18} ${b.x},${b.y + 18}" />`);
    });
  });

  const nodeSvg = hyps.map((h) => {
    const p = pos[h.key];
    const cls = ["node"];
    if (state.lastIssueKeys.has(h.key)) cls.push("error");
    else if (h.stale) cls.push("stale");
    if (h.locked) cls.push("locked");
    const label = (h.label || h.key).slice(0, 8);
    const val = valueText(h) || "—";
    return `<g class="${cls.join(" ")}" transform="translate(${p.x},${p.y})">
      <rect width="150" height="36" rx="7" />
      <text x="8" y="15">${esc(label)}${h.locked ? " 🔒" : ""}</text>
      <text x="8" y="30" class="muted">${esc(val)} ${esc(h.unit || "")}</text>
    </g>`;
  }).join("");

  container.innerHTML = `<svg width="${width}" height="${height}" role="img">
    <defs><marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto">
      <path d="M0,0 L7,3 L0,6 Z" fill="#8aa0b6" /></marker></defs>
    ${edgeSvg.join("")}${nodeSvg}</svg>`;
}

function focusKey(key) {
  const idx = state.hypotheses.findIndex((h) => h.key === key);
  if (idx < 0) return;
  const target = document.querySelectorAll("#hypTbody tr")[idx];
  target.scrollIntoView({ behavior: "smooth", block: "center" });
  target.style.outline = "2px solid #2364aa";
  setTimeout(() => (target.style.outline = ""), 1600);
}

async function toggleLock(idx) {
  readRowEdits();
  const h = state.hypotheses[idx];
  const path = h.locked ? "unlock" : "lock";
  try {
    const saved = await api(`/api/hypotheses/${encodeURIComponent(h.key)}/${path}`, { method: "POST" });
    state.hypotheses = saved.hypotheses;
    renderTable();
    renderGraph();
    toast(h.locked ? `已解锁 ${h.key}` : `已锁定 ${h.key}，重算不会覆盖该假设`);
  } catch (err) {
    toast(err.message, true);
  }
}

function deleteRow(idx) {
  readRowEdits();
  const h = state.hypotheses[idx];
  if (!confirm(`确认删除假设「${h.label || h.key}」？`)) return;
  state.hypotheses.splice(idx, 1);
  state.hypotheses.forEach((other) => {
    other.upstream = (other.upstream || []).filter((u) => u !== h.key);
  });
  saveCurrent(`已删除 ${h.key}`).then(() => {
    renderTable();
    renderGraph();
  }).catch((err) => toast(err.message, true));
}

function addHypothesisRow() {
  const key = prompt("新假设的英文 key（如 fx_usdcny）：");
  if (!key) return;
  const metric = metricOf(key.trim());
  state.hypotheses.push({
    key: key.trim(),
    label: metric ? metric.label : key.trim(),
    unit: metric ? metric.unit : "",
    value: null,
    note: "",
    locked: false,
    upstream: metric ? [...metric.upstream] : [],
    stale: false,
  });
  saveCurrent("已新增假设，请填写假设值").then(() => {
    renderTable();
    renderGraph();
  }).catch((err) => toast(err.message, true));
}

function parseCsv(text) {
  const lines = text.trim().split(/\r?\n/);
  const rows = lines.slice(1).map((line) => line.split(",").map((c) => c.trim()));
  const imported = [];
  for (const cols of rows) {
    if (!cols[0]) continue;
    const metric = metricOf(cols[0]);
    imported.push({
      key: cols[0],
      label: cols[1] || (metric ? metric.label : cols[0]),
      unit: cols[2] || (metric ? metric.unit : ""),
      value: cols[3] === "" || cols[3] === undefined ? null : Number(cols[3]),
      note: cols[4] || "",
      upstream: (cols[5] || "").split("|").map((s) => s.trim()).filter(Boolean),
      locked: false,
      stale: false,
    });
  }
  return imported;
}

function bindEvents() {
  $("btnCheck").addEventListener("click", runCheck);
  $("btnRecheck").addEventListener("click", runCheck);
  $("btnSaveNote").addEventListener("click", () =>
    saveCurrent("已保存当前表格与说明").catch((err) => toast(err.message, true)));
  $("btnAdd").addEventListener("click", addHypothesisRow);
  $("modalClose").addEventListener("click", () => $("modal").classList.add("hidden"));
  $("modal").addEventListener("click", (e) => {
    if (e.target === $("modal")) $("modal").classList.add("hidden");
  });

  $("hypTbody").addEventListener("click", (e) => {
    const btn = e.target.closest("button[data-action]");
    if (!btn) return;
    const idx = Number(btn.dataset.idx);
    if (btn.dataset.action === "lock") toggleLock(idx);
    if (btn.dataset.action === "delete") deleteRow(idx);
  });

  $("issueList").addEventListener("click", (e) => {
    const chip = e.target.closest(".key-chip");
    if (chip) focusKey(chip.dataset.key);
  });

  $("reportList").addEventListener("click", (e) => {
    const btn = e.target.closest("button[data-report]");
    if (btn) openReport(btn.dataset.report);
  });

  $("csvFile").addEventListener("change", (e) => {
    const file = e.target.files[0];
    if (!file) return;
    file.text().then((text) => {
      try {
        state.hypotheses = parseCsv(text);
        return saveCurrent(`已从 CSV 导入 ${state.hypotheses.length} 条假设`);
      } catch (err) {
        toast("CSV 解析失败: " + err.message, true);
      }
    }).then(() => {
      renderTable();
      renderGraph();
      e.target.value = "";
    }).catch((err) => toast(err.message, true));
  });
}

loadAll()
  .then(bindEvents)
  .catch((err) => toast("初始化失败: " + err.message, true));
