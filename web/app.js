"use strict";

const state = {
  groups: [],
  tasks: {},
  records: [],
  filter: "pending",
  scanning: false,
};

const STATUS_LABEL = {
  pending: "待处理",
  merged: "已合并",
  kept: "已保留",
  ignored: "不重复",
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 (${res.status})`);
  }
  return body;
}

function toast(message, isError = false) {
  const el = $("#toast");
  el.textContent = message;
  el.className = isError ? "toast error" : "toast";
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => {
    el.hidden = true;
  }, 2600);
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function pct(value) {
  return `${Math.round((value ?? 0) * 100)}%`;
}

async function refresh() {
  const data = await api("/api/groups");
  state.groups = data.groups || [];
  state.tasks = data.tasks || {};
  state.records = data.records || [];
  render();
}

function render() {
  renderStats();
  renderTabs();
  renderGroups();
}

function renderStats() {
  const counts = countByStatus();
  const taskTotal = Object.keys(state.tasks).length;
  const flagged = new Set(state.groups.flatMap((g) => g.taskIds)).size;
  const stats = [
    { num: taskTotal, label: "任务总数" },
    { num: state.groups.length, label: "识别出的重复组" },
    { num: flagged, label: "被标记的任务" },
    { num: counts.pending, label: "待处理组" },
  ];
  $("#stats").innerHTML = stats.map((s) => `
    <div class="stat-card">
      <div class="num">${s.num}</div>
      <div class="label">${s.label}</div>
    </div>`).join("");
}

function renderTabs() {
  const counts = countByStatus();
  ["pending", "merged", "kept", "ignored"].forEach((status) => {
    $(`#count-${status}`).textContent = counts[status] || 0;
  });
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.classList.toggle("active", tab.dataset.filter === state.filter);
  });
}

function countByStatus() {
  const counts = { pending: 0, merged: 0, kept: 0, ignored: 0 };
  state.groups.forEach((g) => {
    counts[g.status] = (counts[g.status] || 0) + 1;
  });
  return counts;
}

function renderGroups() {
  const list = state.groups.filter((g) => g.status === state.filter);
  const container = $("#groupList");
  $("#emptyState").hidden = list.length > 0;
  container.innerHTML = list.map(renderGroup).join("");

  container.querySelectorAll("[data-action]").forEach((btn) => {
    btn.addEventListener("click", () => handleAction(btn.dataset.action, btn.dataset.id));
  });
}

function renderGroup(group) {
  const suggestion = group.suggestion || {};
  return `
  <article class="group-card" data-group-id="${group.id}">
    <div class="group-head">
      <h2>重复组 · ${group.taskIds.length} 条任务</h2>
      <div class="group-meta">
        <span class="pill score">最高相似度 ${pct(group.score)}</span>
        <span class="pill ${suggestion.crossProject ? "cross" : "same"}">
          ${suggestion.crossProject ? "跨项目" : "同项目"}
        </span>
        <span class="pill ${group.status}">${STATUS_LABEL[group.status] || group.status}</span>
      </div>
    </div>
    <div class="group-body">
      ${renderSuggestion(group)}
      ${renderReasons(group)}
      ${renderTasks(group)}
    </div>
    ${renderActions(group)}
  </article>`;
}

function renderSuggestion(group) {
  const s = group.suggestion || {};
  const cls = s.canMerge ? "allowed" : "blocked";
  const title = s.canMerge ? "合并建议：可以合并" : "合并建议：不建议合并";
  return `
  <div class="suggestion ${cls}">
    <strong>${title}</strong>
    <div>${escapeHtml(s.suggestedAction || "")}</div>
    <div class="compat-row">
      ${compatPill("负责人一致", s.assigneeMatch)}
      ${compatPill("截止时间一致", s.dueDateMatch)}
      ${compatPill("上下文兼容", s.contextCompat)}
    </div>
    ${s.blockReasons && s.blockReasons.length
      ? `<ul class="block-reasons">${s.blockReasons.map((r) => `<li>${escapeHtml(r)}</li>`).join("")}</ul>`
      : ""}
  </div>`;
}

function compatPill(label, pass) {
  return `<span class="compat ${pass ? "pass" : "fail"}">${pass ? "✓" : "✕"} ${label}</span>`;
}

function renderReasons(group) {
  const items = (group.reasons || []).map((r) => {
    const ta = state.tasks[r.taskId] || {};
    const tb = state.tasks[r.otherId] || {};
    const keywords = (r.sharedKeys || [])
      .map((k) => `<span class="keyword">${escapeHtml(k)}</span>`)
      .join("");
    return `
    <div class="reason-item">
      <div><strong>${escapeHtml(ta.title || r.taskId)}</strong> ↔ <strong>${escapeHtml(tb.title || r.otherId)}</strong></div>
      <div class="sim-line">标题 ${pct(r.titleSimilarity)} · 上下文 ${pct(r.contextSimilarity)} · 总分 ${pct(r.score)}</div>
      <div>${escapeHtml(r.detail || "")}</div>
      <div>${keywords}</div>
    </div>`;
  }).join("");
  return `<div class="reason-list"><strong style="font-size:13px">相似原因</strong>${items}</div>`;
}

function renderTasks(group) {
  const ids = group.taskIds.slice();
  if (group.mergedTaskId && state.tasks[group.mergedTaskId]) {
    ids.push(group.mergedTaskId);
  }
  const cards = ids.map((id) => {
    const task = state.tasks[id];
    if (!task) return "";
    const isMergedResult = id === group.mergedTaskId;
    const mergedFrom = (task.mergedFrom || [])
      .map((fid) => `<span class="tag">来自 ${escapeHtml(fid)}</span>`)
      .join("");
    return `
    <div class="task-card ${isMergedResult ? "merged-result" : ""}">
      <div class="task-title">${isMergedResult ? "🧩 合并结果：" : ""}${escapeHtml(task.title)}</div>
      <div class="task-context">${escapeHtml(task.context)}</div>
      <div class="task-tags">
        <span class="tag project">${escapeHtml(task.project)}</span>
        <span class="tag">负责人：${escapeHtml((task.assignees || []).join("、") || "未指派")}</span>
        <span class="tag">截止：${escapeHtml(task.dueDate || "无")}</span>
        ${task.status === "merged" ? `<span class="tag status-merged">已被合并</span>` : ""}
        ${mergedFrom}
      </div>
    </div>`;
  }).join("");
  return `<div class="task-grid">${cards}</div>`;
}

function renderActions(group) {
  const s = group.suggestion || {};
  let buttons = "";
  if (group.status === "pending") {
    buttons = `
      <button class="btn primary" data-action="merge" data-id="${group.id}" ${s.canMerge ? "" : "disabled"}>合并任务</button>
      <button class="btn warn" data-action="keep" data-id="${group.id}">保留（不合并）</button>
      <button class="btn danger" data-action="ignore" data-id="${group.id}">标记为不重复</button>`;
  } else if (group.status === "merged") {
    buttons = `
      <button class="btn ok" data-action="undo" data-id="${group.id}">撤销合并（完整拆分）</button>`;
  } else {
    buttons = `
      <button class="btn ghost" data-action="reset" data-id="${group.id}">恢复为待处理</button>`;
  }
  return `<div class="group-actions">${buttons}</div>`;
}

const ACTION_META = {
  merge: { path: "merge", done: "任务已合并，可随时撤销并完整拆分" },
  undo: { path: "undo", done: "已撤销合并，原始任务全部还原" },
  keep: { path: "keep", done: "已保留为独立任务" },
  ignore: { path: "ignore", done: "已标记为不重复" },
  reset: { path: "reset", done: "已恢复为待处理" },
};

async function handleAction(action, groupId) {
  const meta = ACTION_META[action];
  if (!meta) return;
  try {
    await api(`/api/groups/${encodeURIComponent(groupId)}/${meta.path}`, { method: "POST" });
    toast(meta.done);
    await refresh();
  } catch (err) {
    toast(err.message, true);
  }
}

async function runScan() {
  if (state.scanning) return;
  state.scanning = true;
  const btn = $("#scanBtn");
  btn.disabled = true;
  btn.textContent = "扫描中…";
  try {
    await api("/api/scan", { method: "POST" });
    $("#scanTime").textContent = `上次扫描：${new Date().toLocaleTimeString("zh-CN")}`;
    toast("扫描完成，已更新重复任务组");
    await refresh();
  } catch (err) {
    toast(err.message, true);
  } finally {
    state.scanning = false;
    btn.disabled = false;
    btn.textContent = "重新扫描";
  }
}

function init() {
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      state.filter = tab.dataset.filter;
      renderTabs();
      renderGroups();
    });
  });
  $("#scanBtn").addEventListener("click", runScan);
  refresh().catch((err) => toast(err.message, true));
}

init();
