"use strict";

const state = {
  groups: [],
  lastResult: null,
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

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " error" : "");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), 2600);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

const METRIC_LABELS = { scale: "日均规模", retention: "留存率", conversion: "转化率" };
const STATUS_LABELS = { current: "当前可用", stale: "不可直接用", incomparable: "不可比" };

function fmt(metric, value) {
  if (metric === "scale") return Math.round(value).toLocaleString("zh-CN") + " 人";
  return (value * 100).toFixed(2) + "%";
}

function fmtSigned(metric, value) {
  const sign = value > 0 ? "+" : "";
  if (metric === "scale") return sign + Math.round(value).toLocaleString("zh-CN");
  return sign + (value * 100).toFixed(2) + "pp";
}

function initTabs() {
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
      document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
      tab.classList.add("active");
      $("tab-" + tab.dataset.tab).classList.add("active");
      if (tab.dataset.tab === "history") loadHistory();
      if (tab.dataset.tab === "admin") loadAdmin();
    });
  });
}

async function loadMeta() {
  const meta = await api("/api/meta");
  const backfill = meta.lastBackfill ? "，最近回填 " + esc(meta.lastBackfill) : "";
  $("meta").textContent = `数据版本 v${meta.dataVersion}${backfill}`;
}

async function loadGroups() {
  const data = await api("/api/groups");
  state.groups = data.groups;
  const options = data.groups
    .map((g) => `<option value="${esc(g.id)}">${esc(g.name)}（${esc(g.segment)} v${g.version}）</option>`)
    .join("");
  $("leftGroup").innerHTML = options;
  $("rightGroup").innerHTML = options;
  $("backfillGroup").innerHTML = data.groups
    .map((g) => `<option value="${esc(g.id)}">${esc(g.name)}</option>`)
    .join("");
  if (data.groups.length > 1) $("rightGroup").selectedIndex = 1;
}

function comparePayload() {
  return {
    leftId: $("leftGroup").value,
    rightId: $("rightGroup").value,
    start: $("startDate").value,
    end: $("endDate").value,
    metric: $("focusMetric").value,
  };
}

function renderWarnings(warnings) {
  const box = $("compareWarnings");
  box.innerHTML = (warnings || []).map((w) => `<div>${esc(w)}</div>`).join("");
}

function renderResult(result) {
  state.lastResult = result;
  $("resultCard").classList.remove("hidden");
  const rows = result.diffs.map((d) => {
    const cls = d.absolute > 0 ? "pos" : d.absolute < 0 ? "neg" : "";
    return `<tr>
      <td>${esc(METRIC_LABELS[d.metric])}</td>
      <td class="num">${esc(fmt(d.metric, d.left))}</td>
      <td class="num">${esc(fmt(d.metric, d.right))}</td>
      <td class="num ${cls}">${esc(fmtSigned(d.metric, d.absolute))}</td>
      <td class="num ${cls}">${(d.relative * 100).toFixed(1)}%</td>
    </tr>`;
  }).join("");
  $("diffTable").innerHTML = `<table>
    <thead><tr><th>指标</th><th class="num">群组 A</th><th class="num">群组 B</th>
    <th class="num">差值（A-B）</th><th class="num">相对差异</th></tr></thead>
    <tbody>${rows}</tbody></table>`;
  $("explanation").textContent = result.explanation;
}

async function runCompare() {
  try {
    const result = await api("/api/compare", {
      method: "POST",
      body: JSON.stringify(comparePayload()),
    });
    renderWarnings(result.warnings);
    renderResult(result);
  } catch (err) {
    toast(err.message, true);
  }
}

async function saveCompare() {
  if (!state.lastResult) {
    toast("请先计算对比");
    return;
  }
  try {
    const saved = await api("/api/comparisons", {
      method: "POST",
      body: JSON.stringify({ ...comparePayload(), title: $("cmpTitle").value.trim() }),
    });
    toast(`已保存对比 ${saved.id}，状态：${STATUS_LABELS[saved.status]}`);
  } catch (err) {
    toast(err.message, true);
  }
}

function statusBadge(status) {
  return `<span class="badge ${esc(status)}">${esc(STATUS_LABELS[status] || status)}</span>`;
}

async function loadHistory() {
  const data = await api("/api/comparisons");
  const box = $("historyList");
  if (!data.comparisons.length) {
    box.innerHTML = '<p class="hint">还没有保存过对比。</p>';
    return;
  }
  box.innerHTML = data.comparisons.map((c) => `
    <div class="cmp-item">
      <div class="cmp-head">
        <div>
          <div class="cmp-title">${esc(c.title)} ${statusBadge(c.status)}</div>
          <div class="cmp-sub">
            ${esc(c.left.group.name)} vs ${esc(c.right.group.name)} ｜
            时间窗 ${esc(c.window.start)} ~ ${esc(c.window.end)} ｜
            保存于 ${esc(c.createdAt)}
          </div>
        </div>
        <div class="cmp-actions">
          <button class="small" onclick="openDetail('${esc(c.id)}')">查看快照</button>
          <button class="small" onclick="recompute('${esc(c.id)}', false)">按当前数据重算</button>
          <button class="small" onclick="recompute('${esc(c.id)}', true)">改时间窗重算</button>
          <button class="small" onclick="toggleMark('${esc(c.id)}', ${!c.manualIncomparable})">
            ${c.manualIncomparable ? "取消不可比标记" : "标记不可比"}
          </button>
          <button class="small" onclick="ackWindow('${esc(c.id)}')">确认窗口变化</button>
          <button class="small danger" onclick="removeComparison('${esc(c.id)}')">删除</button>
        </div>
      </div>
      ${(c.driftNotes || []).map((n) => `<div class="drift">${esc(n)}</div>`).join("")}
    </div>`).join("");
}

async function openDetail(id) {
  const c = await api("/api/comparisons/" + encodeURIComponent(id));
  const diffRows = c.diffs.map((d) => `<tr>
      <td>${esc(METRIC_LABELS[d.metric])}</td>
      <td class="num">${esc(fmt(d.metric, d.left))}</td>
      <td class="num">${esc(fmt(d.metric, d.right))}</td>
      <td class="num">${esc(fmtSigned(d.metric, d.absolute))}</td>
      <td class="num">${(d.relative * 100).toFixed(1)}%</td></tr>`).join("");
  const history = (c.history || []).map((h) => `
    <div class="history-entry">
      <strong>${esc(h.at)} ｜ ${esc(h.reason)}</strong>
      <div>旧时间窗：${esc(h.oldWindow.start)} ~ ${esc(h.oldWindow.end)} →
        新时间窗：${esc(h.newWindow.start)} ~ ${esc(h.newWindow.end)}</div>
      <div>旧口径：${esc(h.oldSummary)}</div>
      <div>旧解释：${esc(h.oldExplan)}</div>
      <div>状态变化：${esc(STATUS_LABELS[h.oldStatus] || h.oldStatus)} →
        ${esc(STATUS_LABELS[h.newStatus] || h.newStatus)}</div>
      <ul>${(h.driftNotes || []).map((n) => `<li>${esc(n)}</li>`).join("")}</ul>
    </div>`).join("") || '<p class="hint">暂无重算历史。</p>';
  $("modalContent").innerHTML = `
    <h2>${esc(c.title)} ${statusBadge(c.status)}</h2>
    <p class="hint">快照口径：
      ${esc(c.left.group.segment)} / <code>${esc(c.left.group.criteria)}</code> vs
      ${esc(c.right.group.segment)} / <code>${esc(c.right.group.criteria)}</code>
      ｜数据版本 v${c.left.dataVersion}</p>
    <table><thead><tr><th>指标</th><th class="num">A</th><th class="num">B</th>
      <th class="num">差值</th><th class="num">相对</th></tr></thead>
      <tbody>${diffRows}</tbody></table>
    <h3>解释</h3><p class="explanation">${esc(c.explanation)}</p>
    <h3>重算历史（旧口径与差异说明均保留）</h3>${history}`;
  $("modal").classList.remove("hidden");
}

async function recompute(id, changeWindow) {
  let payload = { reason: changeWindow ? "分析员调整时间窗重算" : "数据回填后重算" };
  if (changeWindow) {
    const start = prompt("输入新的开始日期（YYYY-MM-DD）", $("startDate").value);
    const end = prompt("输入新的结束日期（YYYY-MM-DD）", $("endDate").value);
    if (!start || !end) return;
    payload = { ...payload, start, end };
  }
  try {
    const updated = await api(`/api/comparisons/${encodeURIComponent(id)}/recompute`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    toast(`重算完成，状态：${STATUS_LABELS[updated.status]}`);
    loadHistory();
  } catch (err) {
    toast(err.message, true);
  }
}

async function toggleMark(id, mark) {
  let reason = "";
  if (mark) {
    reason = prompt("请输入标记不可比的原因（可留空）") || "";
  }
  try {
    const updated = await api(`/api/comparisons/${encodeURIComponent(id)}/mark`, {
      method: "POST",
      body: JSON.stringify({ incomparable: mark, reason, acknowledgeWindow: !mark }),
    });
    toast(`标记已更新，状态：${STATUS_LABELS[updated.status]}`);
    loadHistory();
  } catch (err) {
    toast(err.message, true);
  }
}

async function ackWindow(id) {
  if (!confirm("确认当前时间窗口口径有效？确认后将清除窗口变化导致的不可比标记。")) return;
  try {
    const updated = await api(`/api/comparisons/${encodeURIComponent(id)}/mark`, {
      method: "POST",
      body: JSON.stringify({ incomparable: false, reason: "", acknowledgeWindow: true }),
    });
    toast(`已确认，状态：${STATUS_LABELS[updated.status]}`);
    loadHistory();
  } catch (err) {
    toast(err.message, true);
  }
}

async function removeComparison(id) {
  if (!confirm("确认删除该对比记录？")) return;
  await api("/api/comparisons/" + encodeURIComponent(id), { method: "DELETE" });
  toast("已删除");
  loadHistory();
}

async function loadAdmin() {
  const data = await api("/api/groups");
  $("groupList").innerHTML = data.groups.map((g) => `
    <div class="group-row">
      <div class="group-main">
        ${esc(g.name)} <span class="seg-tag">${esc(g.segment)}</span>
        <div class="group-meta">条件 <code>${esc(g.criteria)}</code> ｜ v${g.version} ｜
          口径哈希 <code>${esc(g.criteriaHash)}</code> ｜ 更新于 ${esc(g.updatedAt)}</div>
      </div>
      <button class="small" onclick="editGroup('${esc(g.id)}')">编辑定义</button>
    </div>`).join("");
}

async function editGroup(id) {
  const name = prompt("新的群组名称");
  if (name === null) return;
  const criteria = prompt("新的分组条件（改变条件会升级版本并使历史对比失效）");
  if (criteria === null) return;
  const segment = prompt("分组口径：city / channel / level", "city");
  if (segment === null) return;
  try {
    await api("/api/groups/" + encodeURIComponent(id), {
      method: "PUT",
      body: JSON.stringify({ name, criteria, segment }),
    });
    toast("群组定义已更新，相关历史对比已重新评估");
    await Promise.all([loadGroups(), loadMeta(), loadAdmin()]);
  } catch (err) {
    toast(err.message, true);
  }
}

async function createGroup() {
  const payload = {
    name: $("newGroupName").value.trim(),
    segment: $("newGroupSegment").value,
    criteria: $("newGroupCriteria").value.trim(),
  };
  if (!payload.name || !payload.criteria) {
    toast("名称和条件必填", true);
    return;
  }
  try {
    await api("/api/groups", { method: "POST", body: JSON.stringify(payload) });
    toast("群组已创建");
    $("newGroupName").value = "";
    $("newGroupCriteria").value = "";
    await Promise.all([loadGroups(), loadMeta(), loadAdmin()]);
  } catch (err) {
    toast(err.message, true);
  }
}

async function runBackfill() {
  const payload = {
    groupId: $("backfillGroup").value,
    scaleAdj: parseFloat($("bfScale").value) || 0,
    retAdj: parseFloat($("bfRet").value) || 0,
    convAdj: parseFloat($("bfConv").value) || 0,
    note: $("bfNote").value.trim(),
  };
  try {
    const res = await api("/api/metrics/backfill", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    toast(`回填完成，数据版本推进到 v${res.dataVersion}`);
    loadMeta();
  } catch (err) {
    toast(err.message, true);
  }
}

function bindEvents() {
  $("runCompare").addEventListener("click", runCompare);
  $("saveCompare").addEventListener("click", saveCompare);
  $("createGroup").addEventListener("click", createGroup);
  $("runBackfill").addEventListener("click", runBackfill);
  $("modalClose").addEventListener("click", () => $("modal").classList.add("hidden"));
  $("modal").addEventListener("click", (e) => {
    if (e.target === $("modal")) $("modal").classList.add("hidden");
  });
}

window.openDetail = openDetail;
window.recompute = recompute;
window.toggleMark = toggleMark;
window.ackWindow = ackWindow;
window.removeComparison = removeComparison;
window.editGroup = editGroup;

async function init() {
  initTabs();
  bindEvents();
  await Promise.all([loadMeta(), loadGroups()]);
}

init().catch((err) => toast(err.message, true));
