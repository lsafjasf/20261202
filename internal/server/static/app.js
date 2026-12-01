"use strict";

const state = {
  tasks: [],
  meetings: [],
  risks: [],
  reports: [],
  currentReportId: null,
  currentDetail: null,
  versionView: 0,
};

const sectionOrder = ["achievements", "issues", "plans"];
const sectionNames = { achievements: "本周成果", issues: "问题与风险", plans: "下周计划" };
const typeNames = { task: "任务", meeting: "会议", risk: "风险" };
const statusNames = { todo: "待办", in_progress: "进行中", done: "已完成" };

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const contentType = response.headers.get("Content-Type") || "";
  if (!response.ok) {
    let message = `请求失败 (${response.status})`;
    if (contentType.includes("application/json")) {
      const body = await response.json();
      message = body.error || message;
    }
    throw new Error(message);
  }
  return contentType.includes("application/json") ? response.json() : response.text();
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function fmtTime(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("zh-CN", { hour12: false });
}

function recordNode(record, type, meta) {
  const template = document.getElementById("record-template");
  const label = template.content.firstElementChild.cloneNode(true);
  label.dataset.id = record.id;
  label.dataset.type = type;
  label.querySelector(".record-check").value = record.id;
  const body = label.querySelector(".record-body");
  body.appendChild(el("div", "record-title", record.title));
  body.appendChild(el("div", "record-meta", meta));
  return label;
}

function renderSources() {
  const taskList = document.getElementById("task-list");
  taskList.innerHTML = "";
  state.tasks.forEach((task) => {
    taskList.appendChild(recordNode(task, "task",
      `${statusNames[task.status] || task.status} · 负责人 ${task.owner || "未分配"} · 截止 ${task.dueDate || "-"}`));
  });

  const meetingList = document.getElementById("meeting-list");
  meetingList.innerHTML = "";
  state.meetings.forEach((meeting) => {
    meetingList.appendChild(recordNode(meeting, "meeting",
      `${meeting.date} · ${meeting.attendees.length} 人参与 · ${meeting.decisions.length} 条决议`));
  });

  const riskList = document.getElementById("risk-list");
  riskList.innerHTML = "";
  state.risks.forEach((risk) => {
    riskList.appendChild(recordNode(risk, "risk",
      `${risk.level} 风险 · ${risk.status === "open" ? "未关闭" : "已关闭"}`));
  });
}

function selectedIds(type) {
  return Array.from(document.querySelectorAll(`.record[data-type="${type}"] .record-check:checked`))
    .map((input) => input.value);
}

function renderTaskStatusPanel() {
  const container = document.getElementById("task-status-list");
  container.innerHTML = "";
  state.tasks.forEach((task) => {
    const row = el("div", "task-row");
    row.appendChild(el("div", "record-title", task.title));
    row.appendChild(el("div", "record-meta", `当前：${statusNames[task.status] || task.status}`));
    const select = el("select");
    ["todo", "in_progress", "done"].forEach((status) => {
      const option = document.createElement("option");
      option.value = status;
      option.textContent = statusNames[status];
      if (status === task.status) option.selected = true;
      select.appendChild(option);
    });
    select.addEventListener("change", async () => {
      try {
        const result = await api(`/api/tasks/${task.id}/status`, {
          method: "PUT",
          body: JSON.stringify({ status: select.value }),
        });
        Object.assign(task, result.task);
        renderSources();
        renderTaskStatusPanel();
        await refreshReports();
        if (result.regressed) {
          alert(`检测到任务「${task.title}」状态回退，相关草稿的未锁定段落需要重算。`);
        }
      } catch (error) {
        alert(error.message);
        renderTaskStatusPanel();
      }
    });
    row.appendChild(select);
    container.appendChild(row);
  });
}

async function loadAll() {
  [state.tasks, state.meetings, state.risks, state.reports] = await Promise.all([
    api("/api/tasks"),
    api("/api/meetings"),
    api("/api/risks"),
    api("/api/reports"),
  ]);
  renderSources();
  renderTaskStatusPanel();
  renderReportSwitcher();
  if (state.currentReportId) {
    await loadReport(state.currentReportId);
  }
}

async function refreshReports() {
  state.reports = await api("/api/reports");
  renderReportSwitcher();
  if (state.currentReportId) await loadReport(state.currentReportId);
}

function renderReportSwitcher() {
  const container = document.getElementById("report-switcher");
  container.innerHTML = "";
  if (state.reports.length === 0) {
    container.appendChild(el("span", "empty", "暂无草稿，先选择来源并生成。"));
    return;
  }
  if (!state.reports.some((report) => report.id === state.currentReportId)) {
    state.currentReportId = state.reports[state.reports.length - 1].id;
    state.versionView = 0;
  }
  state.reports.forEach((report) => {
    const button = el("button", report.id === state.currentReportId ? "active" : "",
      `${report.weekStart} ~ ${report.weekEnd}${report.status === "sent" ? " · 已发送" : ""}`);
    button.addEventListener("click", () => {
      state.currentReportId = report.id;
      state.versionView = 0;
      renderReportSwitcher();
      loadReport(report.id);
    });
    container.appendChild(button);
  });
}

async function loadReport(id) {
  state.currentDetail = await api(`/api/reports/${id}`);
  renderDetail();
}

function renderDetail() {
  const detail = state.currentDetail;
  if (!detail) return;
  const container = document.getElementById("report-detail");
  container.innerHTML = "";

  const head = el("div", "meta-line");
  const pill = el("span", `status-pill ${detail.status === "sent" ? "status-sent" : "status-draft"}`,
    detail.status === "sent" ? "已发送" : "草稿");
  head.appendChild(pill);
  head.appendChild(document.createTextNode(
    `　版本 v${detail.version}　更新于 ${fmtTime(detail.updatedAt)}${detail.sentAt ? `　发送于 ${fmtTime(detail.sentAt)}` : ""}`));
  container.appendChild(head);

  renderTriggers(detail);

  const editable = detail.status !== "sent" && state.versionView === 0;
  const sections = state.versionView > 0 ? versionSections(detail, state.versionView) : detail.sections;
  sectionOrder.forEach((key) => {
    if (sections[key]) container.appendChild(renderSection(detail, key, sections[key], editable));
  });

  renderVersions(detail, container);
  renderRecalcLog(detail, container);

  document.getElementById("export-btn").disabled = false;
  document.getElementById("send-btn").disabled = detail.status === "sent" || state.versionView > 0;
}

function versionSections(detail, version) {
  const found = detail.versions.find((item) => item.version === version);
  return found ? found.sections : detail.sections;
}

function renderTriggers(detail) {
  const banner = document.getElementById("trigger-banner");
  banner.innerHTML = "";
  const triggers = detail.triggers || [];
  if (triggers.length === 0 || detail.status === "sent" || state.versionView > 0) {
    banner.classList.add("hidden");
    return;
  }
  banner.classList.remove("hidden");
  triggers.forEach((trigger) => {
    banner.appendChild(el("div", "", trigger.detail));
  });
  const actions = el("div", "banner-actions");
  const button = el("button", "primary", `重算未锁定段落（${triggers.length} 项触发）`);
  button.addEventListener("click", async () => {
    for (const trigger of triggers) {
      await runRecalc(trigger.reason, trigger.detail);
    }
  });
  actions.appendChild(button);
  banner.appendChild(actions);
}

function renderSection(detail, key, section, editable) {
  const card = el("div", `section-card${section.locked ? " locked" : ""}`);
  const title = el("div", "section-title");
  title.appendChild(el("strong", "", `${sectionNames[key]}（${section.items.length} 条）`));
  const right = el("div");
  if (section.locked) right.appendChild(el("span", "lock-tag", "已锁定"));
  if (editable) {
    const lockButton = el("button", "", section.locked ? "解锁段落" : "锁定段落");
    lockButton.addEventListener("click", () => toggleLock(key, !section.locked));
    right.appendChild(lockButton);
  }
  title.appendChild(right);
  card.appendChild(title);

  if (section.items.length === 0) {
    card.appendChild(el("div", "empty", "本段落暂无内容。"));
  }
  section.items.forEach((item) => card.appendChild(renderItem(detail, key, item, editable, section.locked)));
  return card;
}

function renderItem(detail, sectionKey, item, editable, sectionLocked) {
  const wrapper = el("div", `draft-item${sectionLocked ? " locked-text" : ""}`);
  const textarea = document.createElement("textarea");
  textarea.value = item.text;
  textarea.disabled = !editable || sectionLocked;
  wrapper.appendChild(textarea);

  const tags = el("div", "source-tags");
  item.sourceRefs.forEach((ref) => {
    const snapshot = ref.snapshot || {};
    const tag = el("span", "source-tag",
      `[${typeNames[ref.type] || ref.type}] ${snapshot.title || ref.id} · ${ref.id}`);
    tag.title = `来源类型：${typeNames[ref.type] || ref.type}
来源 ID：${ref.id}
生成时状态：${snapshot.status || "-"}
生成时标题：${snapshot.title || "-"}`;
    tags.appendChild(tag);
  });
  wrapper.appendChild(tags);

  if (editable && !sectionLocked) {
    const actions = el("div", "item-actions");
    const save = el("button", "primary", "保存修改");
    save.addEventListener("click", async () => {
      try {
        await api(`/api/reports/${detail.id}/sections/${sectionKey}/items/${item.id}`, {
          method: "PUT",
          body: JSON.stringify({ text: textarea.value }),
        });
        await refreshReports();
      } catch (error) {
        alert(error.message);
      }
    });
    actions.appendChild(save);
    wrapper.appendChild(actions);
  }
  return wrapper;
}

async function toggleLock(sectionKey, locked) {
  try {
    await api(`/api/reports/${state.currentDetail.id}/sections/${sectionKey}/lock`, {
      method: "PUT",
      body: JSON.stringify({ locked }),
    });
    await refreshReports();
  } catch (error) {
    alert(error.message);
  }
}

function renderVersions(detail, container) {
  if (!detail.versions || detail.versions.length === 0) return;
  const block = el("div", "versions");
  block.appendChild(el("strong", "", `已发送版本（${detail.versions.length} 个，内容不可变）`));
  detail.versions.forEach((version) => {
    const card = el("div", "version-card");
    const row = el("div", "row");
    row.appendChild(el("span", "", `v${version.version} · 发送于 ${fmtTime(version.at)}`));
    const buttons = el("div", "item-actions");
    const view = el("button", state.versionView === version.version ? "active" : "",
      state.versionView === version.version ? "返回当前草稿" : "查看该版本");
    view.addEventListener("click", () => {
      state.versionView = state.versionView === version.version ? 0 : version.version;
      renderDetail();
    });
    const exportVersion = el("button", "", "导出此版本");
    exportVersion.addEventListener("click", () => downloadExport(version.version));
    buttons.appendChild(view);
    buttons.appendChild(exportVersion);
    row.appendChild(buttons);
    card.appendChild(row);

    const itemCount = sectionOrder.reduce((sum, key) => {
      const section = version.sections[key];
      return sum + (section ? section.items.length : 0);
    }, 0);
    card.appendChild(el("div", "record-meta", `快照条目 ${itemCount} 条，各条目保留来源引用，可逐项追溯。`));
    block.appendChild(card);
  });
  container.appendChild(block);
}

function renderRecalcLog(detail, container) {
  if (!detail.recalcLog || detail.recalcLog.length === 0) return;
  const block = el("div", "version-card");
  block.appendChild(el("strong", "", "重算记录"));
  const list = document.createElement("ul");
  list.className = "recalc-log";
  detail.recalcLog.slice().reverse().forEach((event) => {
    const sections = (event.sections || []).map((key) => sectionNames[key]).join("、") || "无段落变更";
    const reason = event.reason === "month_cross" ? "跨月重算"
      : event.reason === "status_regression" ? "状态回退重算" : "手动重算";
    list.appendChild(el("li", "", `${fmtTime(event.at)} · ${reason} · ${sections}${event.detail ? ` · ${event.detail}` : ""}`));
  });
  block.appendChild(list);
  container.appendChild(block);
}

function downloadExport(version) {
  const suffix = version ? `?version=${version}` : "";
  const url = `/api/reports/${state.currentDetail.id}/export${suffix}`;
  const link = document.createElement("a");
  link.href = url;
  link.download = "";
  link.click();
}

async function generateReport() {
  const taskIds = selectedIds("task");
  const meetingIds = selectedIds("meeting");
  const riskIds = selectedIds("risk");
  if (taskIds.length + meetingIds.length + riskIds.length === 0) {
    alert("请至少选择一条来源记录。");
    return;
  }
  const weekStart = document.getElementById("week-start").value;
  const weekEnd = document.getElementById("week-end").value;
  if (!weekStart || !weekEnd) {
    alert("请选择周报周期。");
    return;
  }
  try {
    const report = await api("/api/reports", {
      method: "POST",
      body: JSON.stringify({ weekStart, weekEnd, taskIds, meetingIds, riskIds }),
    });
    state.currentReportId = report.id;
    state.versionView = 0;
    await refreshReports();
  } catch (error) {
    alert(error.message);
  }
}

async function sendReport() {
  const detail = state.currentDetail;
  if (!detail) return;
  if (!confirm("标记已发送后将生成不可变快照并锁定全部段落，确认继续？")) return;
  try {
    await api(`/api/reports/${detail.id}/send`, { method: "POST" });
    await refreshReports();
    alert("已标记为发送，版本快照已保存。");
  } catch (error) {
    alert(error.message);
  }
}

function defaultWeekRange() {
  const now = new Date("2026-12-02T00:00:00Z");
  const day = (now.getUTCDay() + 6) % 7;
  const monday = new Date(now);
  monday.setUTCDate(now.getUTCDate() - day);
  const sunday = new Date(monday);
  sunday.setUTCDate(monday.getUTCDate() + 6);
  const iso = (date) => date.toISOString().slice(0, 10);
  document.getElementById("week-start").value = iso(monday);
  document.getElementById("week-end").value = iso(sunday);
}

document.addEventListener("DOMContentLoaded", async () => {
  defaultWeekRange();
  document.getElementById("generate-btn").addEventListener("click", generateReport);
  document.getElementById("export-btn").addEventListener("click", () => downloadExport(0));
  document.getElementById("send-btn").addEventListener("click", sendReport);
  try {
    await loadAll();
  } catch (error) {
    alert("初始化失败：" + error.message);
  }
});

async function runRecalc(reason, detail) {
  try {
    const result = await api(`/api/reports/${state.currentDetail.id}/recalculate`, {
      method: "POST",
      body: JSON.stringify({ reason, detail }),
    });
    const names = (result.recalculatedSections || []).map((key) => sectionNames[key]).join("、");
    alert(names ? `已重算段落：${names}。锁定段落保持不变。` : "所有段落均已锁定，没有段落被重算。");
    await refreshReports();
  } catch (error) {
    alert(error.message);
  }
}
