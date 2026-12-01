"use strict";

const state = { workspace: null, selected: new Set(), showHidden: false };

const $ = (id) => document.getElementById(id);
const api = async (method, url, body) => {
  const opts = { method, headers: { "Content-Type": "application/json" } };
  if (body !== undefined) opts.body = JSON.stringify(body);
  const res = await fetch(url, opts);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `请求失败 ${res.status}`);
  return data;
};
const esc = (s) => String(s ?? "").replace(/[&<>"']/g,
  (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

const typeLabel = { dev: "开发", test: "测试", accept: "验收" };
const statusLabel = { todo: "待办", in_progress: "进行中", done: "已完成" };

async function refresh(payload) {
  if (payload && payload.workspace) state.workspace = payload.workspace;
  else if (payload && payload.requirement) state.workspace = payload;
  else state.workspace = await api("GET", "/api/workspace");
  render();
}

function render() {
  const ws = state.workspace;
  const hasReq = ws.requirement && ws.requirement.version > 0;
  $("versionTag").textContent = hasReq ? `需求版本 v${ws.requirement.version}` : "未提交需求";
  if (hasReq && !$("rawInput").dataset.touched) $("rawInput").value = ws.requirement.rawText;
  renderConflicts(ws);
  renderTasks(ws);
}

function lifecycleTag(task) {
  if (task.deleted) return `<span class="tag tag-deleted">已删除</span>`;
  if (task.lifecycle === "obsolete") return `<span class="tag tag-obsolete">条目已废弃</span>`;
  if (task.lifecycle === "superseded") return `<span class="tag tag-superseded">已拆分/合并</span>`;
  return "";
}

function renderTasks(ws) {
  const body = $("taskBody");
  body.innerHTML = "";
  const tasks = ws.tasks.filter((t) => state.showHidden || (!t.deleted && t.lifecycle === "active"));
  $("emptyHint").hidden = tasks.length > 0;

  for (const task of tasks) {
    const tr = document.createElement("tr");
    if (task.deleted || task.lifecycle !== "active") tr.className = "row-hidden";
    const missing = (task.missingInfo || []).map((m) => `<div class="missing">⚠ ${esc(m)}</div>`).join("");
    const criteria = (task.criteria || []).map((c) => `
      <label class="criterion ${c.confirmed ? "confirmed" : ""}">
        <input type="checkbox" ${c.confirmed ? "checked" : ""}
          data-action="criterion" data-task="${task.id}" data-cid="${esc(c.id)}">
        <span>${esc(c.text)}</span>
      </label>`).join("");
    const lineage = (task.lineage || []).length
      ? `<div class="lineage">血缘: ${task.lineage.map(esc).join(", ")}</div>` : "";
    tr.innerHTML = `
      <td><input type="checkbox" data-action="select" data-id="${task.id}"
        ${state.selected.has(task.id) ? "checked" : ""} ${task.deleted ? "disabled" : ""}></td>
      <td>${esc(task.id)}</td>
      <td><span class="tag tag-${task.type}">${typeLabel[task.type]}</span></td>
      <td><input type="text" value="${esc(task.title)}" data-action="title" data-id="${task.id}"></td>
      <td><input type="text" value="${esc(task.owner)}" placeholder="未分配"
        data-action="owner" data-id="${task.id}"></td>
      <td>
        <select data-action="status" data-id="${task.id}">
          ${Object.entries(statusLabel).map(([v, l]) =>
            `<option value="${v}" ${task.status === v ? "selected" : ""}>${l}</option>`).join("")}
        </select>
        <div><span class="tag tag-${task.status === "done" ? "done" : task.status === "in_progress" ? "progress" : "todo"}">
          ${statusLabel[task.status]}</span></div>
        ${lifecycleTag(task)}
      </td>
      <td>${missing || '<span class="msg">无</span>'}</td>
      <td>${criteria}${lineage}</td>
      <td><button data-action="delete" data-id="${task.id}"
        ${task.deleted ? "disabled" : ""}>删除</button></td>`;
    body.appendChild(tr);
  }
  updateMergeState();
}

function updateMergeState() {
  const n = state.selected.size;
  $("mergeCount").textContent = n;
  $("mergeBtn").disabled = n < 2;
}

const kindLabel = {
  title_change: "模型建议修改已完成任务的标题",
  criteria_change: "模型建议修改已完成任务的验收条件",
  obsolete_done: "已完成任务对应的条目在新版本中被移除",
};

function renderConflicts(ws) {
  const open = (ws.conflicts || []).filter((c) => !c.resolved);
  $("conflictCard").hidden = open.length === 0;
  $("conflictList").innerHTML = open.map((c) => `
    <div class="conflict">
      <div><b>${esc(c.id)}</b> <span class="pill">${esc(kindLabel[c.kind] || c.kind)}</span>
        任务 ${esc(c.taskId)}</div>
      <div class="diff">当前内容：${esc(c.current || "（空）")}</div>
      <div class="diff">模型建议：${esc(c.proposed || "（空）")}</div>
      <button data-action="resolve" data-id="${esc(c.id)}" data-res="keep">保留当前</button>
      <button data-action="resolve" data-id="${esc(c.id)}" data-res="accept">采纳建议</button>
    </div>`).join("");
}

function showReport(report) {
  if (!report) return;
  $("reportCard").hidden = false;
  $("reportTitle").textContent = `v${report.fromVersion} → v${report.toVersion}`;
  const groups = [
    ["新增条目", report.added], ["移除条目", report.removed],
    ["拆分", report.split], ["合并", report.merged],
    ["冲突", report.conflicts], ["备注", report.notes],
  ];
  $("reportBody").innerHTML = groups.map(([label, list]) =>
    `<div class="report-group"><b>${label} (${(list || []).length})</b><div>${
      (list || []).length ? list.map(esc).join("<br>") : "—"
    }</div></div>`).join("");
}

function flash(text, ok) {
  const el = $("reqMsg");
  el.textContent = text;
  el.className = "msg " + (ok ? "ok" : "error");
  setTimeout(() => { el.textContent = ""; }, 4000);
}

async function submit(revise) {
  const rawText = $("rawInput").value.trim();
  if (!rawText) return flash("请先粘贴需求说明", false);
  try {
    const data = await api("POST", revise ? "/api/revisions" : "/api/requirements", { rawText });
    await refresh(data);
    showReport(data.report);
    flash(revise ? "修订对齐完成" : "任务已生成", true);
  } catch (err) {
    flash(err.message, false);
  }
}

document.addEventListener("DOMContentLoaded", () => {
  $("rawInput").addEventListener("input", () => { $("rawInput").dataset.touched = "1"; });
  $("submitBtn").addEventListener("click", () => submit(false));
  $("reviseBtn").addEventListener("click", () => submit(true));
  $("showHidden").addEventListener("change", (e) => {
    state.showHidden = e.target.checked;
    render();
  });
  $("selectAll").addEventListener("change", (e) => {
    for (const task of state.workspace.tasks) {
      if (task.deleted) continue;
      e.target.checked ? state.selected.add(task.id) : state.selected.delete(task.id);
    }
    render();
  });

  $("taskBody").addEventListener("change", async (e) => {
  const el = e.target;
  const action = el.dataset.action;
  if (!action) return;
  try {
    if (action === "select") {
      el.checked ? state.selected.add(el.dataset.id) : state.selected.delete(el.dataset.id);
      updateMergeState();
      return;
    }
    if (action === "title") {
      await api("PATCH", `/api/tasks/${el.dataset.id}`, { title: el.value });
    } else if (action === "owner") {
      await api("PATCH", `/api/tasks/${el.dataset.id}`, { owner: el.value });
    } else if (action === "status") {
      await api("PATCH", `/api/tasks/${el.dataset.id}`, { status: el.value });
    } else if (action === "criterion") {
      await api("PATCH",
        `/api/tasks/${el.dataset.task}/criteria/${encodeURIComponent(el.dataset.cid)}`,
        { confirmed: el.checked });
    }
    await refresh();
  } catch (err) {
    flash(err.message, false);
    await refresh();
  }
  });

  $("taskBody").addEventListener("click", async (e) => {
  const el = e.target;
  if (el.dataset.action !== "delete") return;
  if (!confirm("确认删除该任务？删除后可在“显示已删除/废弃”中查看。")) return;
  try {
    state.selected.delete(el.dataset.id);
    await refresh(await api("DELETE", `/api/tasks/${el.dataset.id}`));
  } catch (err) { flash(err.message, false); }
  });

  $("mergeBtn").addEventListener("click", async () => {
  const title = prompt("合并后的任务标题（留空保留首个任务标题）：", "");
  if (title === null) return;
  try {
    const data = await api("POST", "/api/tasks/merge",
      { ids: [...state.selected], title });
    state.selected.clear();
    await refresh(data);
    flash("任务已合并", true);
  } catch (err) { flash(err.message, false); }
  });

  $("conflictList").addEventListener("click", async (e) => {
  const el = e.target;
  if (el.dataset.action !== "resolve") return;
  try {
    await refresh(await api("POST",
      `/api/conflicts/${el.dataset.id}/resolve`, { resolution: el.dataset.res }));
    flash("冲突已处理", true);
  } catch (err) { flash(err.message, false); }
  });

  refresh().catch((err) => flash(err.message, false));
});
