"use strict";

const app = {
  data: null,
  selectedTaskId: null,
  suggestion: null,
  priority: "all",
  view: "tasks",
  recordFilter: "all",
  modal: null,
  busy: false,
  managerId: "mgr-linlan",
};

const elements = {
  managerSelect: document.querySelector("#managerSelect"),
  managerAvatar: document.querySelector("#managerAvatar"),
  tasksView: document.querySelector("#tasksView"),
  recordsView: document.querySelector("#recordsView"),
  metricGrid: document.querySelector("#metricGrid"),
  priorityFilters: document.querySelector("#priorityFilters"),
  taskList: document.querySelector("#taskList"),
  queueCount: document.querySelector("#queueCount"),
  suggestionPanel: document.querySelector("#suggestionPanel"),
  recordNavCount: document.querySelector("#recordNavCount"),
  recordsBody: document.querySelector("#recordsBody"),
  recordFilters: document.querySelector("#recordFilters"),
  ledgerSummary: document.querySelector("#ledgerSummary"),
  eventTimeline: document.querySelector("#eventTimeline"),
  modalBackdrop: document.querySelector("#modalBackdrop"),
  modal: document.querySelector("#modal"),
  toastStack: document.querySelector("#toastStack"),
  scenarioButton: document.querySelector("#scenarioButton"),
  todayLabel: document.querySelector("#todayLabel"),
  syncLabel: document.querySelector("#syncLabel"),
};

class ApiError extends Error {
  constructor(payload, status) {
    super(payload?.error?.message || `请求失败（${status}）`);
    this.name = "ApiError";
    this.payload = payload;
    this.status = status;
  }
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const contentType = response.headers.get("content-type") || "";
  const payload = contentType.includes("application/json")
    ? await response.json()
    : null;
  if (!response.ok) {
    throw new ApiError(payload, response.status);
  }
  return payload;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[character]));
}

function toneFor(id) {
  let hash = 0;
  for (const character of String(id || "")) {
    hash = (hash * 31 + character.charCodeAt(0)) % 997;
  }
  return `tone-${hash % 10}`;
}

function avatar(member, size = "") {
  if (!member) return `<span class="avatar ${size} tone-7">?</span>`;
  return `<span class="avatar ${size} ${toneFor(member.id)}" aria-hidden="true">${escapeHTML(member.initials)}</span>`;
}

function memberById(id) {
  return app.data?.members.find((member) => member.id === id);
}

function taskById(id) {
  return app.data?.tasks.find((task) => task.id === id || task.code === id);
}

function managerById(id) {
  return app.data?.managers.find((manager) => manager.id === id);
}

function currentManager() {
  return managerById(app.managerId) || app.data?.managers[0];
}

function priorityRank(priority) {
  return { P0: 0, P1: 1, P2: 2, P3: 3 }[priority] ?? 9;
}

function sortedPendingTasks() {
  return (app.data?.tasks || [])
    .filter((task) => task.status === "pending")
    .sort((left, right) => {
      const priorityDiff = priorityRank(left.priority) - priorityRank(right.priority);
      if (priorityDiff !== 0) return priorityDiff;
      return left.deadline.localeCompare(right.deadline);
    });
}

function priorityBadge(priority) {
  return `<span class="priority-badge ${priority.toLowerCase()}">${escapeHTML(priority)}</span>`;
}

function deadlineLabel(date) {
  const deadline = new Date(`${date}T12:00:00`);
  const today = new Date();
  today.setHours(12, 0, 0, 0);
  const days = Math.round((deadline - today) / 86400000);
  if (days === 0) return "今天截止";
  if (days === 1) return "明天截止";
  if (days < 0) return `逾期 ${Math.abs(days)} 天`;
  return `${deadline.getMonth() + 1}/${deadline.getDate()} 截止`;
}

function loadBarClass(active, capacity) {
  const ratio = active / Math.max(capacity, 1);
  if (ratio >= 1) return "level-5";
  if (ratio >= .8) return "level-4";
  if (ratio >= .65) return "level-3";
  if (ratio >= .5) return "level-2";
  if (ratio >= .3) return "level-1";
  return "level-0";
}

async function bootstrap({ selectFirst = true } = {}) {
  const data = await api("/api/bootstrap");
  app.data = data;
  if (!managerById(app.managerId)) {
    app.managerId = data.managers[0]?.id;
  }
  renderManagers();
  renderMetrics();
  renderTaskQueue();
  renderRecords();
  renderEvents();
  updateViewChrome();
  if (selectFirst && !taskById(app.selectedTaskId)) {
    app.selectedTaskId = sortedPendingTasks()[0]?.id || null;
  }
}

function renderManagers() {
  if (!app.data?.managers?.length) return;
  const compact = window.matchMedia("(max-width: 560px)").matches;
  elements.managerSelect.innerHTML = app.data.managers
    .map((manager) => `<option value="${escapeHTML(manager.id)}">${escapeHTML(manager.name)}${compact ? "" : ` · ${escapeHTML(manager.title)}`}</option>`)
    .join("");
  elements.managerSelect.value = app.managerId;
  const manager = currentManager();
  elements.managerAvatar.textContent = manager?.initials || "?";
  elements.managerAvatar.className = `manager-avatar ${toneFor(manager?.id)}`;
}

function renderMetrics() {
  const metrics = app.data.metrics;
  const cards = [
    { label: "待委派任务", value: metrics.pendingTasks, suffix: "单", foot: `其中 ${metrics.urgentTasks} 单为 P0/P1`, tone: "is-dark" },
    { label: "今日已委派", value: metrics.delegatedToday, suffix: "次", foot: "均记录操作者与任务版本", tone: "" },
    { label: "冲突已拦截", value: metrics.conflictPrevented, suffix: "次", foot: "版本与状态双校验", tone: "is-accent" },
    { label: "可撤销记录", value: activeRecordCount(), suffix: "条", foot: `${metrics.undoneRecords} 条已被撤销`, tone: "" },
  ];
  elements.metricGrid.innerHTML = cards.map((card) => `
    <article class="metric-card ${card.tone}">
      <span class="metric-label">${escapeHTML(card.label)}</span>
      <div class="metric-value">${card.value}<small>${escapeHTML(card.suffix)}</small></div>
      <div class="metric-foot">${escapeHTML(card.foot)}</div>
    </article>
  `).join("");
}

function activeRecordCount() {
  return (app.data?.delegations || []).filter((record) =>
    record.status === "active" && record.action !== "undo"
  ).length;
}

function renderTaskQueue() {
  const pending = sortedPendingTasks();
  const filters = [
    { value: "all", label: "全部", count: pending.length },
    ...["P0", "P1", "P2", "P3"].map((priority) => ({
      value: priority,
      label: priority,
      count: pending.filter((task) => task.priority === priority).length,
    })),
  ];
  elements.priorityFilters.innerHTML = filters.map((filter) => `
    <button class="filter-chip ${app.priority === filter.value ? "is-active" : ""}"
      type="button" data-priority="${filter.value}">
      ${escapeHTML(filter.label)} <span aria-hidden="true">${filter.count}</span>
    </button>
  `).join("");
  elements.queueCount.textContent = `${pending.length} 待委派`;

  const visible = pending.filter((task) =>
    app.priority === "all" || task.priority === app.priority
  );
  if (!visible.length) {
    elements.taskList.innerHTML = `<div class="empty-state">当前筛选下没有待委派任务。<br>所有超载任务都已得到处理。</div>`;
    return;
  }
  elements.taskList.innerHTML = visible.map((task) => {
    const owner = memberById(task.ownerId);
    const isHot = owner && owner.activeTasks >= owner.capacity;
    return `
      <button class="task-card ${task.id === app.selectedTaskId ? "is-selected" : ""}"
        type="button" data-task-id="${escapeHTML(task.id)}" aria-pressed="${task.id === app.selectedTaskId}">
        <span class="task-topline">
          ${priorityBadge(task.priority)}
          <span class="task-code">${escapeHTML(task.code)}</span>
          <span class="task-deadline">${escapeHTML(deadlineLabel(task.deadline))}</span>
        </span>
        <span class="task-title">${escapeHTML(task.title)}</span>
        <span class="task-meta">
          ${avatar(owner, "mini-avatar")}
          <span>${escapeHTML(owner?.name || "待认领")} · ${escapeHTML(task.requiredRole)}</span>
          <span class="task-load ${isHot ? "is-hot" : ""}">${owner ? `${owner.activeTasks}/${owner.capacity}` : "—"}</span>
        </span>
        <span class="task-skill-row">
          ${task.skills.slice(0, 3).map((skill) => `<span class="skill-tag">${escapeHTML(skill)}</span>`).join("")}
        </span>
      </button>
    `;
  }).join("");
}

function updateViewChrome() {
  elements.tasksView.hidden = app.view !== "tasks";
  elements.recordsView.hidden = app.view !== "records";
  document.querySelectorAll(".nav-link").forEach((link) => {
    link.classList.toggle("is-active", link.dataset.view === app.view);
  });
  elements.recordNavCount.textContent = app.data?.delegations?.length || 0;
}

async function loadSuggestion(taskId, { quiet = false } = {}) {
  if (!taskId) {
    elements.suggestionPanel.innerHTML = `<div class="empty-state">没有待委派任务，暂时不需要做出接手建议。</div>`;
    return;
  }
  if (!quiet) {
    elements.suggestionPanel.innerHTML = `
      <div class="panel-loading"><span class="spinner"></span>正在评估职责与负载…</div>
    `;
  }
  try {
    const suggestion = await api(`/api/tasks/${encodeURIComponent(taskId)}/suggestions`);
    if (app.selectedTaskId !== taskId) return;
    app.suggestion = suggestion;
    renderSuggestion();
  } catch (error) {
    if (app.selectedTaskId !== taskId) return;
    elements.suggestionPanel.innerHTML = `
      <div class="empty-state">无法生成建议。<br>${escapeHTML(error.message)}</div>
    `;
  }
}

function renderSuggestion() {
  const suggestion = app.suggestion;
  const task = suggestion?.task;
  if (!suggestion || !task || app.selectedTaskId !== task.id) return;
  const owner = memberById(task.ownerId);
  const candidates = suggestion.candidates || [];

  elements.suggestionPanel.innerHTML = `
    <div class="suggestion-head">
      <div class="suggestion-crumb">
        ${priorityBadge(task.priority)}
        <span>${escapeHTML(task.project)}</span>
        <span aria-hidden="true">/</span>
        <span>${escapeHTML(task.code)}</span>
        <span class="version-pill">TASK v${task.version}</span>
      </div>
      <h2 class="suggestion-title">${escapeHTML(task.title)}</h2>
      <p class="suggestion-summary">${escapeHTML(task.summary)}</p>
      <div class="task-facts">
        <span class="fact"><small>所需职责</small>${escapeHTML(task.requiredRole)}</span>
        <span class="fact"><small>截止</small>${escapeHTML(deadlineLabel(task.deadline))}</span>
        <span class="fact"><small>预估</small>${task.estimateHours} 小时</span>
        <span class="fact"><small>来源</small>${escapeHTML(task.source)}</span>
        <span class="fact"><small>当前负责人</small>${escapeHTML(owner?.name || "未知")}</span>
      </div>
      <div class="overload-note">
        <strong>超载原因</strong>
        <span>${escapeHTML(task.overloadReason)}</span>
      </div>
    </div>
    <div class="suggestion-body">
      <div class="recommend-header">
        <div>
          <h3>推荐接手人</h3>
          <p>按职责匹配、技能覆盖、近 14 天任务数和当前余量综合排序</p>
        </div>
        <span class="model-label">${escapeHTML(suggestion.model)}</span>
      </div>
      ${candidates.length ? `<div class="candidate-list">${candidates.map(renderCandidate).join("")}</div>` : `
        <div class="empty-state">暂无满足职责与余量条件的接手人。<br>可取消任务，或先调整成员职责后再评估。</div>
      `}
      <div class="suggestion-footer">
        <p>建议生成于 ${escapeHTML(formatTime(suggestion.generatedAt))} · 状态修订 #${suggestion.stateRevision}<br>提交时将校验任务版本与最新成员状态。</p>
        <button class="cancel-link" type="button" data-cancel-task="${escapeHTML(task.id)}">取消任务</button>
      </div>
    </div>
  `;
}

function renderCandidate(candidate) {
  const isTop = candidate.rank === 1;
  const visibleReasons = candidate.reasons.slice(0, 4);
  return `
    <article class="candidate-card ${isTop ? "is-top" : ""}">
      <span class="candidate-rank" aria-label="推荐排名 ${candidate.rank}">${String(candidate.rank).padStart(2, "0")}</span>
      <div class="candidate-main">
        <div class="candidate-identity">
          <span class="avatar candidate-avatar ${toneFor(candidate.memberId)}" aria-hidden="true">${escapeHTML(candidate.initials)}</span>
          <div>
            <div class="candidate-name">
              ${escapeHTML(candidate.name)}
              ${isTop ? `<span class="top-label">最佳匹配</span>` : ""}
            </div>
            <div class="candidate-role">${escapeHTML(candidate.title)} · ${escapeHTML(candidate.department)}</div>
          </div>
          <div class="candidate-load">
            <span class="load-track" aria-hidden="true">
              <span class="load-fill ${loadBarClass(candidate.activeTasks, candidate.capacity)}"></span>
            </span>
            <span>${candidate.activeTasks}/${candidate.capacity}</span>
          </div>
        </div>
        <div class="candidate-reasons">
          ${visibleReasons.map((reason) => `<span class="reason">${escapeHTML(reason)}</span>`).join("")}
        </div>
      </div>
      <div class="candidate-action">
        <div class="score">
          <span class="score-value">${candidate.score}</span>
          <span class="score-label">匹配分</span>
        </div>
        <button class="assign-button ${isTop ? "" : "secondary"}" type="button"
          data-assign="${isTop ? "accept" : "reassign"}"
          data-candidate-id="${escapeHTML(candidate.memberId)}">
          ${isTop ? "接受建议" : "改派给 TA"}
        </button>
      </div>
    </article>
  `;
}

function openModal({ title, subtitle, icon = "↗", iconClass = "", body, wide = false }) {
  elements.modal.className = `modal ${wide ? "is-wide" : ""}`;
  elements.modal.innerHTML = `
    <div class="modal-top">
      <span class="modal-icon ${iconClass}" aria-hidden="true">${escapeHTML(icon)}</span>
      <div class="modal-heading">
        <h2 id="modalTitle">${escapeHTML(title)}</h2>
        <p>${escapeHTML(subtitle)}</p>
      </div>
      <button class="modal-close" type="button" data-modal-action="close" aria-label="关闭弹窗">×</button>
    </div>
    ${body}
  `;
  elements.modalBackdrop.hidden = false;
  document.body.classList.add("modal-open");
  const firstInput = elements.modal.querySelector("textarea, select, input");
  if (firstInput) {
    window.setTimeout(() => firstInput.focus(), 40);
  } else {
    elements.modal.querySelector("[data-modal-action]")?.focus();
  }
}

function closeModal() {
  elements.modalBackdrop.hidden = true;
  elements.modal.innerHTML = "";
  app.modal = null;
  document.body.classList.remove("modal-open");
}

function openDelegateConfirm(action, candidateId) {
  if (!app.suggestion || !candidateId) {
    toast("建议状态已更新，请重新选择接手人", "warning");
    return;
  }
  const candidate = app.suggestion.candidates.find((item) => item.memberId === candidateId);
  if (!candidate) {
    toast("该接手人已不在最新建议中", "warning");
    return;
  }
  const task = app.suggestion.task;
  const isAccept = action === "accept";
  app.modal = { type: "delegate", action, candidateId, taskId: task.id };
  openModal({
    title: isAccept ? "接受委派建议" : "改派任务",
    subtitle: `${task.code} · ${task.title}`,
    icon: isAccept ? "✓" : "↔",
    body: `
      <div class="selected-person">
        <span class="avatar ${toneFor(candidate.memberId)}" aria-hidden="true">${escapeHTML(candidate.initials)}</span>
        <div>
          <strong>${escapeHTML(candidate.name)}</strong>
          <small>${escapeHTML(candidate.title)} · 当前 ${candidate.activeTasks}/${candidate.capacity} · 近 14 天 ${candidate.recentTasks} 单</small>
        </div>
        <span class="modal-score">${candidate.score}</span>
      </div>
      <div class="field">
        <label for="delegateNote">交接备注 <span aria-hidden="true">· 选填</span></label>
        <textarea id="delegateNote" rows="3" maxlength="240"
          placeholder="补充上下文、依赖或需要优先确认的事项…"></textarea>
        <p class="field-hint">提交时会校验任务 v${task.version} 与状态修订 #${app.suggestion.stateRevision}。若其他管理者已处理，本操作会被安全拦截。</p>
      </div>
      <div class="modal-actions">
        <button class="modal-button" type="button" data-modal-action="close">返回</button>
        <button class="modal-button primary" type="button" data-modal-action="confirm-delegate">
          ${isAccept ? "确认接受" : "确认改派"}
        </button>
      </div>
    `,
  });
}

async function submitDelegation() {
  if (!app.modal || app.modal.type !== "delegate" || !app.suggestion) return;
  const { action, candidateId, taskId } = app.modal;
  const note = document.querySelector("#delegateNote")?.value || "";
  const button = elements.modal.querySelector("[data-modal-action='confirm-delegate']");
  if (app.busy) return;
  app.busy = true;
  if (button) {
    button.disabled = true;
    button.textContent = "校验并提交中…";
  }
  try {
    const result = await api(`/api/tasks/${encodeURIComponent(taskId)}/delegate`, {
      method: "POST",
      body: JSON.stringify({
        action,
        actorId: app.managerId,
        candidateId,
        expectedTaskVersion: app.suggestion.task.version,
        expectedStateRevision: app.suggestion.stateRevision,
        note,
      }),
    });
    closeModal();
    app.suggestion = null;
    await refreshAfterAction(taskId);
    toast(
      action === "accept"
        ? `${result.delegation.taskCode} 已交给 ${result.delegation.toOwnerName}`
        : `${result.delegation.taskCode} 已改派给 ${result.delegation.toOwnerName}`,
      "success",
    );
  } catch (error) {
    handleActionError(error, taskId);
  } finally {
    app.busy = false;
    if (button && !elements.modalBackdrop.hidden) {
      button.disabled = false;
      button.textContent = action === "accept" ? "确认接受" : "确认改派";
    }
  }
}

function openCancelConfirm(taskId) {
  const task = taskById(taskId) || app.suggestion?.task;
  if (!task || !app.suggestion) return;
  app.modal = { type: "cancel", taskId };
  openModal({
    title: "取消任务",
    subtitle: `${task.code} · 取消后将进入委派记录，可在版本一致时撤销`,
    icon: "×",
    iconClass: "danger",
    body: `
      <div class="overload-note">
        <strong>请确认</strong>
        <span>取消会释放当前负责人的任务余量。系统会记录你的操作身份，不会删除任务历史。</span>
      </div>
      <div class="field">
        <label for="cancelNote">取消原因</label>
        <textarea id="cancelNote" rows="3" maxlength="240" placeholder="例如：需求已合并、客户取消上线…"></textarea>
        <p class="field-hint">任务版本 v${task.version}；若状态已被其他管理者更新，将提示重新评估。</p>
      </div>
      <div class="modal-actions">
        <button class="modal-button" type="button" data-modal-action="close">保留任务</button>
        <button class="modal-button danger" type="button" data-modal-action="confirm-cancel">确认取消任务</button>
      </div>
    `,
  });
}

async function submitCancel() {
  if (!app.modal || app.modal.type !== "cancel" || !app.suggestion) return;
  const taskId = app.modal.taskId;
  const note = document.querySelector("#cancelNote")?.value || "";
  const button = elements.modal.querySelector("[data-modal-action='confirm-cancel']");
  if (app.busy) return;
  app.busy = true;
  if (button) {
    button.disabled = true;
    button.textContent = "提交中…";
  }
  try {
    const result = await api(`/api/tasks/${encodeURIComponent(taskId)}/delegate`, {
      method: "POST",
      body: JSON.stringify({
        action: "cancel",
        actorId: app.managerId,
        expectedTaskVersion: app.suggestion.task.version,
        expectedStateRevision: app.suggestion.stateRevision,
        note,
      }),
    });
    closeModal();
    app.suggestion = null;
    await refreshAfterAction(taskId);
    toast(`${result.delegation.taskCode} 已取消，记录已保留`, "warning");
  } catch (error) {
    handleActionError(error, taskId);
  } finally {
    app.busy = false;
  }
}

async function refreshAfterAction(taskId) {
  await bootstrap({ selectFirst: false });
  const selected = taskById(taskId);
  if (!selected || selected.status !== "pending") {
    app.selectedTaskId = sortedPendingTasks()[0]?.id || null;
  }
  renderTaskQueue();
  await loadSuggestion(app.selectedTaskId);
}

function handleActionError(error, taskId) {
  if (error instanceof ApiError && error.status === 409 && error.payload?.error) {
    showConflictModal(error.payload.error, taskId);
    return;
  }
  closeModal();
  toast(error.message || "操作失败，请重试", "error");
}

function showConflictModal(conflict, taskId) {
  const code = conflict.code || "CONFLICT";
  const settings = {
    TASK_VERSION_CHANGED: {
      title: "另一位管理者刚刚处理了此任务",
      subtitle: "任务版本已变化，本次提交已被安全拦截，不会覆盖他人的操作。",
      icon: "!",
    },
    STATE_CHANGED: {
      title: "职责或负载刚刚发生变化",
      subtitle: "旧建议已经失效。系统已按最新成员状态重新计算接手人。",
      icon: "↻",
    },
    CANDIDATE_CHANGED: {
      title: "首选接手人已经变化",
      subtitle: "最新评估中，原接手人不再满足职责或余量条件。",
      icon: "↻",
    },
    TASK_ALREADY_HANDLED: {
      title: "任务已被处理",
      subtitle: "该任务已完成委派或取消，不能再次提交。",
      icon: "!",
    },
    RECORD_NOT_UNDOABLE: {
      title: "该记录无法撤销",
      subtitle: "记录已经撤销、已被后续操作覆盖或类型不支持撤销。",
      icon: "!",
    },
    MEMBER_VERSION_CHANGED: {
      title: "成员状态已被其他操作者更新",
      subtitle: "职责或负载版本不一致，请刷新后按最新状态查看。",
      icon: "!",
    },
  }[code] || {
    title: "操作发生冲突",
    subtitle: conflict.message || "最新状态与提交时的快照不一致。",
    icon: "!",
  };
  const suggestion = conflict.suggestion;
  const top = suggestion?.candidates?.[0];
  app.modal = { type: "conflict", taskId };
  openModal({
    title: settings.title,
    subtitle: settings.subtitle,
    icon: settings.icon,
    iconClass: "warning",
    body: `
      <div class="conflict-strip">
        <strong>${escapeHTML(code)}</strong>
        <span>${escapeHTML(conflict.message || "")}</span>
      </div>
      <div class="conflict-grid">
        <div class="conflict-stat">最新任务版本<strong>v${suggestion?.task?.version ?? conflict.task?.version ?? "—"}</strong></div>
        <div class="conflict-stat">最新状态修订<strong>#${suggestion?.stateRevision ?? "—"}</strong></div>
        <div class="conflict-stat">最新推荐接手人<strong>${escapeHTML(top?.name || "暂无")}</strong></div>
        <div class="conflict-stat">推荐匹配分<strong>${top ? top.score : "—"}</strong></div>
      </div>
      ${top ? `
        <div class="selected-person spaced">
          <span class="avatar ${toneFor(top.memberId)}" aria-hidden="true">${escapeHTML(top.initials)}</span>
          <div>
            <strong>${escapeHTML(top.name)}</strong>
            <small>${escapeHTML(top.reasons?.[0] || "")} · 当前 ${top.activeTasks}/${top.capacity}</small>
          </div>
        </div>
      ` : ""}
      <div class="modal-actions">
        <button class="modal-button" type="button" data-modal-action="close">稍后处理</button>
        <button class="modal-button primary" type="button" data-modal-action="refresh-conflict">
          刷新并重新评估
        </button>
      </div>
    `,
  });
}

async function refreshAfterConflict() {
  const preferred = app.modal?.taskId;
  closeModal();
  app.suggestion = null;
  await bootstrap({ selectFirst: false });
  const task = taskById(preferred);
  if (task?.status === "pending") {
    app.selectedTaskId = task.id;
  } else {
    app.selectedTaskId = sortedPendingTasks()[0]?.id || null;
  }
  renderTaskQueue();
  await loadSuggestion(app.selectedTaskId);
  toast("已按最新状态重新评估", "success");
}

function openUndoConfirm(recordId) {
  const record = app.data.delegations.find((item) => item.id === recordId);
  if (!record) return;
  app.modal = { type: "undo", recordId };
  openModal({
    title: "撤销这条委派记录",
    subtitle: `${record.taskCode} · 原操作由 ${record.actorName} 在 ${formatTime(record.createdAt)} 提交`,
    icon: "↶",
    iconClass: "warning",
    body: `
      <div class="selected-person">
        <span class="avatar ${toneFor(record.fromOwnerId)}" aria-hidden="true">${escapeHTML(initialsOf(record.fromOwnerName))}</span>
        <div>
          <strong>${escapeHTML(record.fromOwnerName || "未知")} → ${escapeHTML(record.toOwnerName || "任务取消")}</strong>
          <small>${escapeHTML(record.taskTitle)}</small>
        </div>
      </div>
      <div class="overload-note">
        <strong>撤销将恢复任务</strong>
        <span>任务恢复给 ${escapeHTML(record.fromOwnerName)}，并写入一条新的撤销记录。你的操作者身份同样会被保留。</span>
      </div>
      <div class="field">
        <label for="undoNote">撤销说明</label>
        <textarea id="undoNote" rows="3" maxlength="240" placeholder="说明撤销原因，便于其他管理者追溯…"></textarea>
        <p class="field-hint">需要任务仍停留在版本 v${record.taskVersionAfter}，否则会触发版本冲突。</p>
      </div>
      <div class="modal-actions">
        <button class="modal-button" type="button" data-modal-action="close">保留记录</button>
        <button class="modal-button primary" type="button" data-modal-action="confirm-undo">确认撤销</button>
      </div>
    `,
  });
}

async function submitUndo() {
  if (!app.modal || app.modal.type !== "undo") return;
  const recordId = app.modal.recordId;
  const note = document.querySelector("#undoNote")?.value || "";
  const button = elements.modal.querySelector("[data-modal-action='confirm-undo']");
  if (app.busy) return;
  app.busy = true;
  if (button) {
    button.disabled = true;
    button.textContent = "撤销中…";
  }
  try {
    const result = await api(`/api/delegations/${encodeURIComponent(recordId)}/undo`, {
      method: "POST",
      body: JSON.stringify({ actorId: app.managerId, note }),
    });
    closeModal();
    await bootstrap({ selectFirst: false });
    renderTaskQueue();
    if (app.view === "tasks") {
      const pending = taskById(result.task.id);
      if (pending?.status === "pending") app.selectedTaskId = pending.id;
      await loadSuggestion(app.selectedTaskId);
    }
    toast(`${result.delegation.taskCode} 已恢复给 ${result.delegation.toOwnerName}`, "success");
  } catch (error) {
    handleActionError(error, app.modal?.taskId);
  } finally {
    app.busy = false;
  }
}

function renderRecords() {
  if (!app.data) return;
  const records = [...app.data.delegations].sort(byCreatedAtDesc);
  const filtered = records.filter((record) => {
    if (app.recordFilter === "active") return record.status === "active";
    if (app.recordFilter === "undone") return record.status === "undone";
    return true;
  });
  const active = records.filter((record) =>
    record.status === "active" && record.action !== "undo"
  ).length;
  const undone = records.filter((record) => record.status === "undone").length;
  const actors = new Set(records.map((record) => record.actorId)).size;
  elements.ledgerSummary.innerHTML = `
    <div class="ledger-stat"><strong>${records.length}</strong><span>全部记录</span></div>
    <div class="ledger-stat"><strong>${active}</strong><span>当前可撤销</span></div>
    <div class="ledger-stat"><strong>${undone}</strong><span>已撤销</span></div>
    <div class="ledger-stat"><strong>${actors}</strong><span>参与操作者</span></div>
  `;

  if (!filtered.length) {
    elements.recordsBody.innerHTML = `
      <tr><td colspan="7"><div class="empty-state">当前筛选下没有委派记录。</div></td></tr>
    `;
    return;
  }
  elements.recordsBody.innerHTML = filtered.map((record) => {
    const status = recordStatus(record);
    const manager = managerById(record.actorId);
    const action = actionMeta(record.action);
    return `
      <tr>
        <td><span class="action-tag action-${escapeHTML(record.action)}">${escapeHTML(action.label)}</span></td>
        <td class="record-task">
          <strong>${escapeHTML(record.taskTitle)}</strong>
          <small>${escapeHTML(record.taskCode)}</small>
          ${record.note ? `<div class="record-undo-note">${escapeHTML(record.note)}</div>` : ""}
        </td>
        <td>
          <div class="handoff">
            ${handoffAvatar(record.fromOwnerId, record.fromOwnerName)}
            <span class="handoff-arrow">→</span>
            ${record.toOwnerName
              ? handoffAvatar(record.toOwnerId, record.toOwnerName)
              : `<span class="status-pill status-undone">已取消</span>`}
          </div>
        </td>
        <td>
          <div class="actor">
            <span class="term-avatar ${toneFor(record.actorId)}" aria-hidden="true">${escapeHTML(initialsOf(record.actorName))}</span>
            <span>${escapeHTML(record.actorName)}${manager ? `<small> · ${escapeHTML(manager.title)}</small>` : ""}</span>
          </div>
        </td>
        <td>
          <div class="record-time">${escapeHTML(formatTime(record.createdAt))}
            <small>v${record.taskVersionBefore} → v${record.taskVersionAfter}</small>
          </div>
        </td>
        <td>
          <span class="status-pill ${status.className}">${escapeHTML(status.label)}</span>
          ${record.status === "undone" ? `<div class="record-undo-note">${escapeHTML(record.undoneByName)} 撤销</div>` : ""}
        </td>
        <td>
          ${record.status === "active" && record.action !== "undo"
            ? `<button class="undo-button" type="button" data-undo-id="${escapeHTML(record.id)}">撤销</button>`
            : ""}
        </td>
      </tr>
    `;
  }).join("");
}

function actionMeta(action) {
  return {
    accept: { label: "接受建议" },
    reassign: { label: "改派" },
    cancel: { label: "取消任务" },
    undo: { label: "撤销委派" },
  }[action] || { label: action };
}

function recordStatus(record) {
  if (record.status === "undone") {
    return { label: "已撤销", className: "status-undone" };
  }
  if (record.action === "undo" || record.status === "recorded") {
    return { label: "撤销动作", className: "status-recorded" };
  }
  return { label: "可撤销", className: "status-active" };
}

function handoffAvatar(id, name) {
  return `<span class="term-avatar ${toneFor(id)}" title="${escapeHTML(name)}" aria-label="${escapeHTML(name)}">${escapeHTML(initialsOf(name))}</span>`;
}

function renderEvents() {
  const events = [...(app.data?.events || [])]
    .sort(byCreatedAtDesc)
    .slice(0, 8);
  if (!events.length) {
    elements.eventTimeline.innerHTML = `<div class="empty-state">暂无操作流水。</div>`;
    return;
  }
  elements.eventTimeline.innerHTML = events.map((event) => `
    <div class="event">
      <span class="event-dot kind-${escapeHTML(event.kind)}" aria-hidden="true"></span>
      <div class="event-copy">
        <strong>${escapeHTML(event.summary)}</strong>
        <small>${escapeHTML(event.actorName)} · ${escapeHTML(formatTime(event.createdAt))} · rev #${event.revision}</small>
      </div>
    </div>
  `).join("");
}

function openScenarioModal() {
  if (!app.suggestion) {
    toast("请先选择一个待委派任务", "warning");
    return;
  }
  const task = app.suggestion.task;
  const candidates = app.suggestion.candidates.slice(0, 3);
  const otherManager = app.data.managers.find((manager) => manager.id !== app.managerId);
  const top = candidates[0];
  app.modal = { type: "scenario" };
  openModal({
    title: "冲突演练",
    subtitle: `${task.code} · 当前任务 v${task.version} · 状态修订 #${app.suggestion.stateRevision}`,
    icon: "⚡",
    iconClass: "warning",
    wide: true,
    body: `
      <p class="scenario-note">这些操作会真实修改本地 JSON 数据，但不会立即刷新右侧建议。提交委派时，旧快照将触发服务端冲突校验。</p>
      <div class="scenario-controls">
        ${top && otherManager ? `
          <div class="scenario-person">
            <span class="avatar ${toneFor(otherManager.id)}" aria-hidden="true">${escapeHTML(otherManager.initials)}</span>
            <div>
              <strong>模拟 ${escapeHTML(otherManager.name)} 抢先接受</strong>
              <small>以另一位管理者身份把任务交给 ${escapeHTML(top.name)}</small>
            </div>
            <button class="small-action" type="button" data-scenario-action="preempt">立即模拟</button>
          </div>
        ` : ""}
        ${candidates.map((candidate) => {
          const member = memberById(candidate.memberId);
          return `
            <div class="scenario-person">
              <span class="avatar ${toneFor(candidate.memberId)}" aria-hidden="true">${escapeHTML(candidate.initials)}</span>
              <div>
                <strong>${escapeHTML(candidate.name)}</strong>
                <small>当前 ${candidate.activeTasks}/${candidate.capacity} · 近 14 天 ${candidate.recentTasks} 单</small>
              </div>
              <code>v${member?.version ?? "—"}</code>
            </div>
            <div class="scenario-action-row">
              <button class="small-action" type="button" data-scenario-action="load" data-member-id="${escapeHTML(candidate.memberId)}">负载 +2，触发重评估</button>
              <button class="small-action" type="button" data-scenario-action="role" data-member-id="${escapeHTML(candidate.memberId)}">调整职责，触发重评估</button>
            </div>
          `;
        }).join("")}
      </div>
      <div class="modal-actions">
        <button class="modal-button" type="button" data-modal-action="close">关闭演练</button>
      </div>
    `,
  });
}

async function runScenario(action, memberId) {
  if (app.busy) return;
  app.busy = true;
  const source = app.suggestion;
  if (!source) {
    app.busy = false;
    return;
  }
  try {
    if (action === "preempt") {
      const otherManager = app.data.managers.find((manager) => manager.id !== app.managerId);
      const top = source.candidates[0];
      if (!otherManager || !top) throw new Error("当前没有可用于演练的其他管理者或接手人");
      await api(`/api/tasks/${encodeURIComponent(source.task.id)}/delegate`, {
        method: "POST",
        body: JSON.stringify({
          action: "accept",
          actorId: otherManager.id,
          candidateId: top.memberId,
          expectedTaskVersion: source.task.version,
          expectedStateRevision: source.stateRevision,
          note: "冲突演练：另一位管理者抢先接受",
        }),
      });
      closeModal();
      await bootstrap({ selectFirst: false });
      renderTaskQueue();
      toast(`${otherManager.name} 已抢先接受 ${source.task.code}；现在再次提交将命中任务版本冲突`, "warning");
    } else if (action === "load") {
      const member = memberById(memberId);
      if (!member) return;
      await api(`/api/members/${encodeURIComponent(memberId)}/load`, {
        method: "POST",
        body: JSON.stringify({
          actorId: app.managerId,
          recentTasks: member.recentTasks + 2,
          activeTasks: member.activeTasks + 2,
          expectedMemberVersion: member.version,
        }),
      });
      closeModal();
      await bootstrap({ selectFirst: false });
      renderTaskQueue();
      toast(`${member.name} 的负载已更新；右侧建议快照已过期`, "warning");
    } else if (action === "role") {
      const member = memberById(memberId);
      if (!member) return;
      const desired = source.task.requiredRole;
      let responsibilities = [...member.responsibilities];
      if (responsibilities.includes(desired) && responsibilities.length > 1) {
        responsibilities = responsibilities.filter((role) => role !== desired);
      } else {
        responsibilities = ["协作支持"];
      }
      await api(`/api/members/${encodeURIComponent(memberId)}/role`, {
        method: "POST",
        body: JSON.stringify({
          actorId: app.managerId,
          responsibilities,
          expectedMemberVersion: member.version,
        }),
      });
      closeModal();
      await bootstrap({ selectFirst: false });
      renderTaskQueue();
      toast(`${member.name} 的职责已调整；右侧建议快照已过期`, "warning");
    }
  } catch (error) {
    if (error instanceof ApiError && error.status === 409 && error.payload?.error) {
      showConflictModal(error.payload.error, source.task.id);
    } else {
      closeModal();
      toast(error.message || "演练操作失败", "error");
    }
  } finally {
    app.busy = false;
  }
}

function bindEvents() {
  elements.priorityFilters.addEventListener("click", (event) => {
    const button = event.target.closest("[data-priority]");
    if (!button) return;
    app.priority = button.dataset.priority;
    renderTaskQueue();
  });

  elements.taskList.addEventListener("click", (event) => {
    const card = event.target.closest("[data-task-id]");
    if (!card) return;
    const taskId = card.dataset.taskId;
    if (taskId === app.selectedTaskId && app.suggestion?.task?.id === taskId) return;
    app.selectedTaskId = taskId;
    app.suggestion = null;
    renderTaskQueue();
    loadSuggestion(taskId);
  });

  elements.suggestionPanel.addEventListener("click", (event) => {
    const assignButton = event.target.closest("[data-assign]");
    if (assignButton) {
      openDelegateConfirm(assignButton.dataset.assign, assignButton.dataset.candidateId);
      return;
    }
    const cancelButton = event.target.closest("[data-cancel-task]");
    if (cancelButton) {
      openCancelConfirm(cancelButton.dataset.cancelTask);
    }
  });

  elements.managerSelect.addEventListener("change", () => {
    app.managerId = elements.managerSelect.value;
    try {
      localStorage.setItem("relay-manager", app.managerId);
    } catch {
      // Storage can be unavailable in private browsing; the in-memory identity still works.
    }
    renderManagers();
    toast(`已切换操作者：${currentManager()?.name || "未知"}`, "success");
  });

  elements.recordFilters.addEventListener("click", (event) => {
    const button = event.target.closest("[data-filter]");
    if (!button) return;
    app.recordFilter = button.dataset.filter;
    elements.recordFilters.querySelectorAll(".segment").forEach((segment) => {
      segment.classList.toggle("is-active", segment === button);
    });
    renderRecords();
  });

  elements.recordsBody.addEventListener("click", (event) => {
    const button = event.target.closest("[data-undo-id]");
    if (button) openUndoConfirm(button.dataset.undoId);
  });

  elements.modal.addEventListener("click", (event) => {
    const scenarioButton = event.target.closest("[data-scenario-action]");
    if (scenarioButton) {
      runScenario(scenarioButton.dataset.scenarioAction, scenarioButton.dataset.memberId);
      return;
    }
    const actionButton = event.target.closest("[data-modal-action]");
    if (!actionButton) return;
    const action = actionButton.dataset.modalAction;
    if (action === "close") closeModal();
    if (action === "confirm-delegate") submitDelegation();
    if (action === "confirm-cancel") submitCancel();
    if (action === "refresh-conflict") refreshAfterConflict();
    if (action === "confirm-undo") submitUndo();
  });

  elements.modalBackdrop.addEventListener("click", (event) => {
    if (event.target === elements.modalBackdrop) closeModal();
  });

  elements.scenarioButton.addEventListener("click", openScenarioModal);

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !elements.modalBackdrop.hidden) closeModal();
  });

  document.querySelectorAll(".nav-link").forEach((link) => {
    link.addEventListener("click", () => {
      const view = link.dataset.view;
      app.view = view;
      updateViewChrome();
    });
  });

  window.addEventListener("hashchange", resolveView);
  window.addEventListener("resize", () => {
    if (app.data) renderManagers();
  });
}

function resolveView() {
  app.view = location.hash.replace("#", "") === "records" ? "records" : "tasks";
  updateViewChrome();
}

function setupDate() {
  elements.todayLabel.textContent = new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "long",
    day: "numeric",
    weekday: "short",
  }).format(new Date());
}

function initialsOf(name) {
  return String(name || "?").trim().slice(0, 1) || "?";
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value || "");
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  const hour = String(date.getHours()).padStart(2, "0");
  const minute = String(date.getMinutes()).padStart(2, "0");
  return `${month}-${day} ${hour}:${minute}`;
}

function byCreatedAtDesc(left, right) {
  return new Date(right.createdAt).getTime() - new Date(left.createdAt).getTime();
}

function toast(message, type = "success", duration = 3600) {
  const item = document.createElement("div");
  item.className = `toast ${type}`;
  item.textContent = message;
  elements.toastStack.appendChild(item);
  window.setTimeout(() => {
    item.remove();
  }, duration);
}

async function init() {
  bindEvents();
  setupDate();
  try {
    app.managerId = localStorage.getItem("relay-manager") || app.managerId;
  } catch {
    // Keep the default manager.
  }
  resolveView();
  try {
    await bootstrap();
    elements.syncLabel.textContent = `本地 Mock 模型 · ${new Date().toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit" })} 同步`;
    await loadSuggestion(app.selectedTaskId);
  } catch (error) {
    elements.suggestionPanel.innerHTML = `
      <div class="empty-state">无法连接本地服务。<br>${escapeHTML(error.message)}</div>
    `;
    toast("服务初始化失败，请确认 Go 服务已启动", "error", 10000);
  }
}

document.addEventListener("DOMContentLoaded", init);
