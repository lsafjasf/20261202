"use strict";

const STATUS_TEXT = { adequate: "覆盖充分", insufficient: "人数不足", missing: "完全缺失" };

let currentAnalysis = null;
let currentVersion = 0;

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(data.error || `请求失败 (${resp.status})`);
  }
  return data;
}

function setMsg(id, text, ok) {
  const el = $(id);
  el.textContent = text || "";
  el.className = "msg " + (ok ? "ok" : "err");
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

async function loadSample() {
  const data = await api("/api/sample");
  $("importText").value = JSON.stringify(data, null, 2);
  setMsg("importMsg", "示例数据已载入，点击「导入并分析」开始。", true);
}

function readFile(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(new Error("文件读取失败"));
    reader.readAsText(file);
  });
}

async function handleImport() {
  const text = $("importText").value.trim();
  if (!text) {
    setMsg("importMsg", "请先粘贴或载入导入数据。", false);
    return;
  }
  let payload;
  try {
    payload = JSON.parse(text);
  } catch (err) {
    setMsg("importMsg", "JSON 解析失败: " + err.message, false);
    return;
  }
  try {
    const result = await api("/api/import", { method: "POST", body: JSON.stringify(payload) });
    currentAnalysis = result.analysis;
    currentVersion = result.version.version;
    $("versionBadge").textContent = "当前数据版本 v" + currentVersion;
    fillScopeFilters(result.version);
    renderAnalysis(result.analysis);
    showWorkSections();
    setMsg("importMsg",
      `已生成 v${result.version.version}，检测到 ${result.version.changes.length} 条变更并完成缺口重算。`,
      true);
    await refreshHistory();
  } catch (err) {
    setMsg("importMsg", err.message, false);
  }
}

function fillScopeFilters(version) {
  const roles = new Set();
  const depts = new Set();
  version.requirements.forEach((job) => {
    roles.add(job.role);
    if (job.department) depts.add(job.department);
  });
  const roleSel = $("roleFilter");
  const deptSel = $("deptFilter");
  roleSel.innerHTML = '<option value="">全部岗位</option>';
  deptSel.innerHTML = '<option value="">全部部门</option>';
  roles.forEach((r) => roleSel.add(new Option(r, r)));
  depts.forEach((d) => deptSel.add(new Option(d, d)));
}

function showWorkSections() {
  ["scopeSection", "resultSection", "trainingSection", "saveSection", "historySection"]
    .forEach((id) => $(id).classList.remove("hidden"));
}

async function reanalyze() {
  const scope = {
    roleFilter: $("roleFilter").value,
    departmentFilter: $("deptFilter").value,
  };
  try {
    currentAnalysis = await api("/api/analyze", {
      method: "POST",
      body: JSON.stringify({ version: currentVersion, scope }),
    });
    renderAnalysis(currentAnalysis);
  } catch (err) {
    alert(err.message);
  }
}

function resetScope() {
  $("roleFilter").value = "";
  $("deptFilter").value = "";
  reanalyze();
}

function renderAnalysis(analysis) {
  const s = analysis.summary || {};
  $("summary").innerHTML = [
    ["adequate", "覆盖充分", s.adequate || 0],
    ["insufficient", "人数不足", s.insufficient || 0],
    ["missing", "完全缺失", s.missing || 0],
  ].map(([cls, label, num]) =>
    `<div class="tile ${cls}"><div class="num">${num}</div><div>${label}</div></div>`
  ).join("");

  const tbody = $("gapTable").querySelector("tbody");
  tbody.innerHTML = analysis.gaps.map((g) => {
    const shorts = g.shortMembers.map((m) =>
      `${esc(m.name)}（${m.haveLevel}级，差${m.gap}级）`).join("、") || "—";
    return `<tr>
      <td><span class="status-tag ${g.status}">${STATUS_TEXT[g.status]}</span></td>
      <td>${esc(g.skill)}</td>
      <td>${esc(g.role)} / ${esc(g.department || "—")}</td>
      <td>${g.minLevel}</td>
      <td>${g.requiredCount}</td>
      <td>${g.coveredCount}</td>
      <td>${g.shortageCount}</td>
      <td>${esc(shorts)}</td>
    </tr>`;
  }).join("");

  const sugBody = $("sugTable").querySelector("tbody");
  if (!analysis.suggestions.length) {
    sugBody.innerHTML = '<tr><td colspan="7">所有技能覆盖充分，暂无培训建议。</td></tr>';
  } else {
    sugBody.innerHTML = analysis.suggestions.map((sg) => `<tr>
      <td>${esc(sg.id)}</td>
      <td>${esc(sg.skill)}</td>
      <td>${esc(sg.priority)}</td>
      <td>${esc(sg.method)}</td>
      <td>${sg.targetLevel}</td>
      <td>${esc((sg.audience || []).join("、") || "—")}</td>
      <td>${esc(sg.rationale)}</td>
    </tr>`).join("");
  }
}

async function saveReport() {
  const scope = currentAnalysis ? currentAnalysis.scope : {};
  try {
    const report = await api("/api/reports", {
      method: "POST",
      body: JSON.stringify({ title: $("reportTitle").value, scope }),
    });
    setMsg("saveMsg", `报告 ${report.id} 已保存，内嵌 v${report.version} 数据快照与培训依据。`, true);
    $("reportTitle").value = "";
    await refreshHistory();
  } catch (err) {
    setMsg("saveMsg", err.message, false);
  }
}

async function refreshHistory() {
  const state = await api("/api/state");
  if (state.modelId) $("modelBadge").textContent = "模型: " + state.modelId;
  if (state.currentVersion) {
    currentVersion = state.currentVersion;
    $("versionBadge").textContent = "当前数据版本 v" + state.currentVersion;
  }

  const vBody = $("versionTable").querySelector("tbody");
  vBody.innerHTML = state.versions.map((v) => {
    const changes = (v.changes || []).length
      ? `<ul class="change-list">${v.changes.map((c) => `<li>${esc(c.detail)}</li>`).join("")}</ul>`
      : "首次导入";
    return `<tr>
      <td>v${v.version}</td>
      <td>${esc(v.source || "—")}</td>
      <td>${esc(v.importedAt)}</td>
      <td>${v.requirementCount}</td>
      <td>${v.memberCount}</td>
      <td>${changes}</td>
    </tr>`;
  }).join("");

  const rBody = $("reportTable").querySelector("tbody");
  rBody.innerHTML = state.reports.length
    ? state.reports.map((r) => {
      const scopeText =
        `${r.scope.roleFilter || "全部岗位"} / ${r.scope.departmentFilter || "全部部门"}`;
      const summary = r.summary
        ? `充分 ${r.summary.adequate || 0}，不足 ${r.summary.insufficient || 0}，缺失 ${r.summary.missing || 0}`
        : "";
      return `<tr>
        <td>${esc(r.id)}</td>
        <td>${esc(r.title)}</td>
        <td>${esc(r.createdAt)}</td>
        <td>v${r.version}</td>
        <td>${esc(scopeText)}<br><small>${esc(summary)}</small></td>
        <td><button type="button" data-report="${esc(r.id)}">查看原报告</button></td>
      </tr>`;
    }).join("")
    : '<tr><td colspan="6">暂无历史报告。</td></tr>';

  rBody.querySelectorAll("button[data-report]").forEach((btn) => {
    btn.addEventListener("click", () => showReport(btn.dataset.report));
  });
}

async function showReport(id) {
  const report = await api("/api/reports/" + encodeURIComponent(id));
  const suggestions = report.analysis.suggestions.map((sg) =>
    `<li><b>${esc(sg.skill)}</b>（${esc(sg.priority)}优先级，${esc(sg.method)}）：${esc(sg.rationale)}</li>`
  ).join("") || "<li>当时所有技能覆盖充分，无培训建议。</li>";

  $("reportDetail").classList.remove("hidden");
  $("reportDetail").innerHTML = `
    <div class="report-box">
      <h3>${esc(report.title)} <small>(${esc(report.id)}，基于 v${report.version})</small></h3>
      <p>保存时间：${esc(report.createdAt)}　模型：${esc(report.analysis.suggestions[0]?.modelId || "local-mock-trainer-1")}</p>
      <p>该报告已固化导入时的数据快照与版本变更映射；即使后续重新导入数据，以下培训依据仍保持原样。</p>
      <h4>培训建议与原始依据</h4>
      <ul>${suggestions}</ul>
      <h4>快照中的岗位要求（${report.snapshot.requirements.length} 个岗位）</h4>
      <pre>${esc(JSON.stringify(report.snapshot.requirements, null, 2))}</pre>
      <h4>快照中的成员技能（${report.snapshot.members.length} 位成员）</h4>
      <pre>${esc(JSON.stringify(report.snapshot.members, null, 2))}</pre>
      <h4>版本变更映射</h4>
      <pre>${esc(JSON.stringify(report.changes || [], null, 2))}</pre>
    </div>`;
  $("reportDetail").scrollIntoView({ behavior: "smooth" });
}

function bindEvents() {
  $("loadSampleBtn").addEventListener("click", () => loadSample().catch((e) => setMsg("importMsg", e.message, false)));
  $("importBtn").addEventListener("click", handleImport);
  $("fileInput").addEventListener("change", async (ev) => {
    const file = ev.target.files[0];
    if (!file) return;
    try {
      $("importText").value = await readFile(file);
      setMsg("importMsg", `已读取文件 ${file.name}，点击「导入并分析」。`, true);
    } catch (e) {
      setMsg("importMsg", e.message, false);
    }
  });
  $("reanalyzeBtn").addEventListener("click", reanalyze);
  $("resetScopeBtn").addEventListener("click", resetScope);
  $("saveReportBtn").addEventListener("click", saveReport);
}

bindEvents();
refreshHistory().catch((err) => console.error(err));
