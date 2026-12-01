"use strict";

const state = { data: null, filter: { q: "", status: "" } };

const STATUS_LABEL = { normal: "正常", lagging: "滞后", interrupted: "中断" };
const ASSN_LABEL = { pending: "未提交", submitted: "已提交", late: "补交" };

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

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function pct(value) {
  return `${Math.round((value || 0) * 100)}%`;
}

function fmtTime(value) {
  if (!value) return "-";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? value : d.toLocaleString("zh-CN", { hour12: false });
}

async function refresh() {
  state.data = await api("/api/state");
  render();
}

function courseMap() {
  const map = {};
  for (const c of state.data.courses) map[c.id] = c;
  return map;
}

function visibleStudents() {
  const q = state.filter.q.trim().toLowerCase();
  return state.data.students.filter((stu) => {
    if (state.filter.status && stu.status !== state.filter.status) return false;
    if (!q) return true;
    return [stu.id, stu.name, stu.owner].some((f) =>
      String(f ?? "").toLowerCase().includes(q));
  });
}

function renderSummary(students) {
  const counts = { total: students.length, normal: 0, lagging: 0, interrupted: 0 };
  for (const stu of students) counts[stu.status] = (counts[stu.status] || 0) + 1;
  const openTasks = state.data.tasks.filter((t) => t.status === "open").length;
  document.getElementById("summary-cards").innerHTML = `
    <div class="card"><div class="label">学员总数</div><div class="num">${counts.total}</div></div>
    <div class="card"><div class="label">进度正常</div><div class="num" style="color:#166534">${counts.normal}</div></div>
    <div class="card"><div class="label">进度滞后</div><div class="num" style="color:#92400e">${counts.lagging}</div></div>
    <div class="card"><div class="label">中断 / 待跟进任务</div><div class="num" style="color:#991b1b">${counts.interrupted} / ${openTasks}</div></div>
  `;
}

function renderStudents(students, courses) {
  const tbody = document.getElementById("student-rows");
  if (!students.length) {
    tbody.innerHTML = `<tr><td colspan="7" class="muted">暂无符合条件的学员</td></tr>`;
    return;
  }
  tbody.innerHTML = students.map((stu) => {
    const course = courses[stu.courseId];
    const courseText = course ? `${esc(course.name)} · v${course.version}` : esc(stu.courseId);
    return `
      <tr>
        <td>
          <strong>${esc(stu.name)}</strong>
          <div class="muted">${esc(stu.id)}${stu.paused ? " · 已暂停" : ""}</div>
        </td>
        <td>${courseText}</td>
        <td>${esc(stu.owner)}</td>
        <td>
          <div class="progress">
            <div class="bar"><span style="width:${pct(stu.progress)}"></span></div>
            <span>${pct(stu.progress)}</span>
          </div>
        </td>
        <td><span class="badge ${stu.status}">${STATUS_LABEL[stu.status] || stu.status}</span></td>
        <td class="advice">${esc(stu.contactAdvice)}</td>
        <td>${rowActions(stu)}</td>
      </tr>`;
  }).join("");
}

function rowActions(stu) {
  const pauseBtn = stu.paused
    ? `<button class="btn subtle small" data-act="resume" data-id="${stu.id}">恢复学习</button>`
    : `<button class="btn subtle small" data-act="pause" data-id="${stu.id}">暂停课程</button>`;
  return `<div class="row-actions">
    ${pauseBtn}
    <button class="btn subtle small" data-act="detail" data-id="${stu.id}">详情</button>
    <button class="btn subtle small" data-act="submit" data-id="${stu.id}">补交/提交</button>
    <button class="btn small" data-act="task" data-id="${stu.id}">分派任务</button>
    <button class="btn subtle small" data-act="owner" data-id="${stu.id}">变更负责人</button>
  </div>`;
}
