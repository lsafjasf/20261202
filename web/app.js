"use strict";

const state = {
  courses: [],
  people: [],
  comparison: null,
  selectedKey: null,
  filter: "all",
  excludeKey: null,
  busy: false,
  toastTimer: null,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

const KIND = {
  added: { label: "新增", className: "kind-added" },
  deleted: { label: "删除", className: "kind-deleted" },
  rewritten: { label: "改写", className: "kind-rewritten" },
  propagated: { label: "先修传播", className: "kind-propagated" },
};

const STATUS = {
  reviewing: "评审中",
  confirmed: "已确认",
  tasks_generated: "任务已生成",
};

const TASK_STATUS = {
  todo: "待处理",
  doing: "处理中",
  done: "已完成",
};

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function personByID(id) {
  return state.people.find((person) => person.id === id) || {
    id, name: id || "未指派", role: "负责人", avatar: "?",
  };
}

function currentCourse() {
  return state.courses.find((course) => course.id === $("#course-select").value);
}

function versionLabel(id) {
  const course = currentCourse();
  const version = course?.versions.find((item) => item.id === id);
  return version?.label || id || "–";
}

function timeAgo(value) {
  if (!value) return "";
  const timestamp = new Date(value);
  if (Number.isNaN(timestamp.getTime())) return "";
  const seconds = Math.max(0, Math.floor((Date.now() - timestamp.getTime()) / 1000));
  if (seconds < 60) return "刚刚更新";
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分钟前更新`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} 小时前更新`;
  return `${Math.floor(seconds / 86400)} 天前更新`;
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch (_) {
    payload = null;
  }
  if (!response.ok) {
    throw new Error(payload?.error || `请求失败（${response.status}）`);
  }
  return payload;
}

async function bootstrap() {
  try {
    const data = await api("/api/bootstrap");
    state.courses = data.courses || [];
    state.people = data.people || [];
    state.comparison = data.comparison?.courseId ? data.comparison : null;
    updateModelBadge(data.model);
    populateCourseSelect();
    if (state.comparison) {
      $("#course-select").value = state.comparison.courseId;
      populateVersionSelects(state.comparison.courseId, state.comparison);
      state.selectedKey = firstSelectableKey();
      renderAll();
    } else if (state.courses.length) {
      $("#course-select").value = state.courses[0].id;
      populateVersionSelects(state.courses[0].id);
      await analyzeVersions();
    }
  } catch (error) {
    showToast(error.message, true);
    $("#change-list").innerHTML = emptyState("加载失败", "请刷新页面后重试。");
  }
}

function updateModelBadge(model) {
  if (!model) return;
  $("#model-status").innerHTML =
    '<span class="status-dot"></span><span>本地模型 · ' +
    escapeHTML(model.model || "ready") + "</span>";
  $("#model-status").title = `Provider: ${model.provider || "local-mock"}`;
}

function populateCourseSelect() {
  $("#course-select").innerHTML = state.courses
    .map((course) => `<option value="${escapeHTML(course.id)}">${escapeHTML(course.title)}</option>`)
    .join("");
}

function populateVersionSelects(courseID, comparison = null) {
  const course = state.courses.find((item) => item.id === courseID);
  if (!course) return;
  const options = course.versions
    .map((version) => `<option value="${escapeHTML(version.id)}">${escapeHTML(version.label)}</option>`)
    .join("");
  $("#from-version").innerHTML = options;
  $("#to-version").innerHTML = options;
  if (comparison) {
    $("#from-version").value = comparison.from.id;
    $("#to-version").value = comparison.to.id;
  } else {
    $("#from-version").selectedIndex = 0;
    $("#to-version").selectedIndex = Math.max(0, course.versions.length - 1);
  }
}

function firstSelectableKey() {
  if (!state.comparison) return null;
  const visible = filteredChanges();
  return visible[0]?.key || state.comparison.chapters[0]?.key || null;
}

async function analyzeVersions() {
  const courseId = $("#course-select").value;
  const fromVersion = $("#from-version").value;
  const toVersion = $("#to-version").value;
  if (!courseId || !fromVersion || !toVersion) return;
  if (fromVersion === toVersion) {
    showToast("请选择两个不同的课程版本", true);
    return;
  }
  setBusy(true);
  try {
    const comparison = await api("/api/reviews", {
      method: "POST",
      body: JSON.stringify({ courseId, fromVersion, toVersion }),
    });
    state.comparison = comparison;
    state.selectedKey = firstSelectableKey();
    renderAll();
    showToast("版本对照已更新");
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
}

async function performAction(type, chapterKey = "", reason = "") {
  if (!state.comparison) return;
  setBusy(true);
  try {
    const result = await api(`/api/reviews/${encodeURIComponent(state.comparison.review.id)}/actions`, {
      method: "POST",
      body: JSON.stringify({ type, chapterKey, reason }),
    });
    state.comparison = result.comparison;
    if (!state.comparison.chapters.some((change) => change.key === state.selectedKey)) {
      state.selectedKey = firstSelectableKey();
    }
    renderAll();
    showToast(result.message, false, type !== "undo");
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
    $("#exclude-dialog").close();
  }
}

async function updateTask(taskID, status) {
  setBusy(true);
  try {
    const result = await api(`/api/tasks/${encodeURIComponent(taskID)}`, {
      method: "PATCH",
      body: JSON.stringify({ status }),
    });
    state.comparison = result.comparison;
    renderAll();
    showToast(result.message);
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
}

function setBusy(busy) {
  state.busy = busy;
  $("#loading-layer").hidden = !busy;
  $$("button").forEach((button) => {
    if (button.id === "toast-close" || button.id === "toast-action") return;
    button.disabled = busy;
  });
  if (!busy) renderAll();
}

function showToast(message, isError = false, canUndo = false) {
  clearTimeout(state.toastTimer);
  const toast = $("#toast");
  $("#toast-message").textContent = message;
  $("#toast-mark").textContent = isError ? "!" : "✓";
  toast.classList.toggle("is-error", isError);
  $("#toast-action").hidden = !canUndo;
  toast.hidden = false;
  state.toastTimer = setTimeout(() => { toast.hidden = true; }, 5200);
}

function hideToast() {
  clearTimeout(state.toastTimer);
  $("#toast").hidden = true;
}

function emptyState(title, note) {
  return `<div class="empty-task"><span class="empty-task-icon">⌕</span><strong>${escapeHTML(title)}</strong><small>${escapeHTML(note)}</small></div>`;
}

function filteredChanges() {
  if (!state.comparison) return [];
  const changes = state.comparison.chapters || [];
  if (state.filter === "all") return changes;
  if (state.filter === "excluded") return changes.filter((change) => change.excluded);
  return changes.filter((change) => change.kind === state.filter && !change.excluded);
}

function renderAll() {
  if (!state.comparison) return;
  const comparison = state.comparison;
  const summary = comparison.impactSummary;
  const counts = comparison.directCounts;
  $("#course-code").textContent = comparison.courseCode;
  $("#metric-added").textContent = counts.added;
  $("#metric-deleted").textContent = counts.deleted;
  $("#metric-rewritten").textContent = counts.rewritten;
  $("#metric-propagated").textContent = summary.propagatedChapters;
  $("#metric-lessons").textContent = summary.lessons;
  $("#metric-practices").textContent = `练习 ${summary.practices} 项`;
  $("#metric-learners").textContent = summary.retainedLearners;
  $("#metric-arrangements").textContent = `班次 ${summary.arrangements} 个`;
  $("#legend-from").textContent = comparison.from.label;
  $("#legend-to").textContent = comparison.to.label;
  $("#comparison-id").textContent = comparison.review.id;
  $("#console-updated").textContent = timeAgo(comparison.generatedAt);
  $("#review-state-pill").textContent = STATUS[comparison.review.status] || comparison.review.status;
  $("#review-state-pill").className = "review-state-pill state-" + comparison.review.status;
  renderFilters();
  renderChangeList();
  renderWorkflow();
  renderTasks();
  renderHistory();
}

function renderFilters() {
  const changes = state.comparison.chapters || [];
  const counts = {
    all: changes.length,
    added: changes.filter((change) => change.kind === "added" && !change.excluded).length,
    deleted: changes.filter((change) => change.kind === "deleted" && !change.excluded).length,
    rewritten: changes.filter((change) => change.kind === "rewritten" && !change.excluded).length,
    propagated: changes.filter((change) => change.kind === "propagated" && !change.excluded).length,
    excluded: changes.filter((change) => change.excluded).length,
  };
  $$(".filter-chip").forEach((chip) => {
    const filter = chip.dataset.filter;
    chip.classList.toggle("is-active", filter === state.filter);
    const badge = $("span", chip);
    if (badge) badge.textContent = counts[filter] ?? 0;
  });
}

function renderChangeList() {
  const list = $("#change-list");
  const changes = filteredChanges();
  if (!changes.length) {
    list.innerHTML = emptyState("此筛选下没有章节", "切换筛选条件查看其他版本变化。");
    return;
  }
  list.innerHTML = changes.map(renderChangeCard).join("");
}

function renderChangeCard(change) {
  const kind = KIND[change.kind] || KIND.rewritten;
  const isSelected = change.key === state.selectedKey;
  const owner = change.new?.ownerId || change.old?.ownerId;
  const fieldTags = (change.changedFields || [])
    .map((field) => `<span class="field-tag">${escapeHTML(field)}</span>`)
    .join("");
  const path = renderPropagationPath(change.propagationPath);
  return `
    <article class="change-card ${isSelected ? "is-selected" : ""} ${change.excluded ? "is-excluded" : ""}" data-key="${escapeHTML(change.key)}">
      <button class="change-summary" data-select-key="${escapeHTML(change.key)}" aria-expanded="${isSelected}" type="button">
        <div class="change-main">
          <div class="change-topline">
            <span class="kind-badge ${kind.className}">${kind.label}</span>
            <span class="change-code">${escapeHTML(change.key)}</span>
            ${change.excluded ? '<span class="excluded-badge">已排除 · 不计入范围</span>' : ""}
          </div>
          <div class="change-title-row">
            <h3 class="change-title">${escapeHTML(change.title)}</h3>
            ${owner ? `<span class="chapter-owner">负责人 ${escapeHTML(personByID(owner).name)}</span>` : ""}
          </div>
          <p class="change-reason">${escapeHTML(change.reason)}</p>
          ${fieldTags ? `<div class="field-tags">${fieldTags}</div>` : ""}
          ${path}
          ${renderSideBySide(change)}
          ${renderImpactStrip(change)}
        </div>
        <div class="change-side">
          <span class="impact-total"><strong>${impactItemCount(change.impact)}</strong><span>影响项</span></span>
          <span class="card-chevron">⌄</span>
        </div>
      </button>
      <div class="change-toolbar">
        ${renderScopeControls(change)}
      </div>
      ${change.excluded ? `<div class="excluded-reason">排除原因：${escapeHTML(change.exclusionReason || "人工复核")}</div>` : ""}
      ${isSelected ? renderImpactDetail(change) : ""}
    </article>`;
}

function renderScopeControls(change) {
  if (state.comparison.review.status !== "reviewing") {
    return `<span class="toolbar-lock">范围已锁定 · 可在撤销后调整</span>`;
  }
  if (change.excluded) {
    return `<button class="toolbar-button is-restore" data-restore-key="${escapeHTML(change.key)}" type="button">恢复影响项</button>`;
  }
  return `<button class="toolbar-button" data-exclude-key="${escapeHTML(change.key)}" type="button">排除误报</button>`;
}

function renderPropagationPath(path) {
  if (!path?.length) return "";
  return `<div class="propagation-path">${path.map((node, index) =>
    `<span class="path-node">${escapeHTML(node)}</span>${index < path.length - 1 ? '<span class="path-arrow">→</span>' : ""}`
  ).join("")}</div>`;
}

function renderSideBySide(change) {
  const fromLabel = state.comparison.from.label;
  const toLabel = state.comparison.to.label;
  return `<div class="change-sidebyside">
    ${renderSidePanel(change.old, `旧版 · ${fromLabel}`, false)}
    <span class="side-arrow">→</span>
    ${renderSidePanel(change.new, `新版 · ${toLabel}`, true)}
  </div>`;
}

function renderSidePanel(chapter, label, isNew) {
  if (!chapter) {
    return `<div class="side-panel side-empty"><span class="side-label">${escapeHTML(label)}</span><span>版本中无此章节</span></div>`;
  }
  const owner = personByID(chapter.ownerId);
  return `<div class="side-panel ${isNew ? "side-new" : ""}">
    <span class="side-label">${escapeHTML(label)}</span>
    <span class="side-title">${escapeHTML(chapter.title)}</span>
    <span class="side-text">${escapeHTML(chapter.summary || "暂无章节摘要")}</span>
    <div class="side-meta">
      <span>${chapter.duration} 分钟</span>
      <span>${chapter.materials?.length || 0} 份资料</span>
      <span>${escapeHTML(owner.name)}</span>
    </div>
  </div>`;
}

function renderImpactStrip(change) {
  const impact = change.impact;
  const retained = (impact.retained || []).reduce((sum, item) => sum + item.learners, 0);
  return `<div class="impact-strip">
    <span class="impact-chip"><strong>${impact.lessons?.length || 0}</strong> 课时</span>
    <span class="impact-chip"><strong>${impact.practices?.length || 0}</strong> 练习</span>
    <span class="impact-chip"><strong>${impact.arrangements?.length || 0}</strong> 班次</span>
    <span class="impact-chip"><strong>${impact.owners?.length || 0}</strong> 负责人</span>
    ${impact.materialIssues?.length ? `<span class="impact-chip chip-warn"><strong>${impact.materialIssues.length}</strong> 份资料需替代</span>` : ""}
    ${retained ? `<span class="impact-chip chip-retained"><strong>${retained}</strong> 名已学学员保留</span>` : ""}
  </div>`;
}

function impactItemCount(impact) {
  return (impact.lessons?.length || 0) + (impact.practices?.length || 0) +
    (impact.arrangements?.length || 0) + (impact.materialIssues?.length || 0);
}

function renderImpactDetail(change) {
  const impact = change.impact;
  const owners = (impact.owners || []).map((person) =>
    `<span class="mini-owner"><span class="avatar avatar-small">${escapeHTML(person.avatar || person.name.slice(0, 1))}</span>${escapeHTML(person.name)}</span>`
  ).join("");
  const blocks = [];
  if (impact.materialIssues?.length) {
    blocks.push(`<div class="detail-block full">
      <div class="detail-block-head"><span>停用资料与替代内容</span><small>已由本地模型生成，可随任务交付</small></div>
      ${impact.materialIssues.map(renderMaterialIssue).join("")}
    </div>`);
  }
  if (impact.retained?.length) {
    blocks.push(`<div class="detail-block full">
      <div class="detail-block-head"><span>已学习章节保留</span><small>不要求学员重新学习</small></div>
      <div class="retained-box">
        ${impact.retained.map((item) => `
          <div class="retained-item">
            <strong>${escapeHTML(item.cohortName)} · ${item.learners} 名</strong>
            <span>${escapeHTML(item.note)}</span>
            <div class="retained-names">${escapeHTML((item.learnerNames || []).join("、"))}</div>
          </div>`).join("")}
      </div>
    </div>`);
  }
  if (impact.lessons?.length) {
    blocks.push(`<div class="detail-block">
      <div class="detail-block-head"><span>受影响课时</span><small>${impact.lessons.length} 项</small></div>
      <div class="detail-list">${impact.lessons.map(renderLessonRow).join("")}</div>
    </div>`);
  }
  if (impact.practices?.length) {
    blocks.push(`<div class="detail-block">
      <div class="detail-block-head"><span>受影响练习</span><small>${impact.practices.length} 项</small></div>
      <div class="detail-list">${impact.practices.map(renderPracticeRow).join("")}</div>
    </div>`);
  }
  if (impact.arrangements?.length) {
    blocks.push(`<div class="detail-block full">
      <div class="detail-block-head"><span>受影响学员安排</span><small>${impact.arrangements.length} 个班次</small></div>
      <div class="detail-list">${impact.arrangements.map(renderArrangementRow).join("")}</div>
    </div>`);
  }
  if (!blocks.length) {
    blocks.push(`<div class="detail-block full"><div class="empty-detail">当前章节没有关联课时、练习或班次。</div></div>`);
  }
  return `<div class="impact-detail">
    <div class="impact-detail-head">
      <h4>影响明细</h4>
      <div class="detail-owner-list">${owners || '<span class="chapter-owner">暂无负责人</span>'}</div>
    </div>
    <div class="detail-grid">${blocks.join("")}</div>
  </div>`;
}

function renderMaterialIssue(issue) {
  const substitute = issue.substitute || {};
  return `<div class="material-issue">
    <span class="material-warning">!</span>
    <div class="material-issue-copy">
      <strong>${escapeHTML(issue.title)} · ${escapeHTML(issue.type)}</strong>
      <p>${escapeHTML(issue.reason)}</p>
      <div class="substitute">
        <div class="substitute-title">
          <strong>${escapeHTML(substitute.title || "待生成替代内容")}</strong>
          <span class="model-badge">${escapeHTML(substitute.source || "LOCAL MOCK")}</span>
        </div>
        <p>${escapeHTML(substitute.summary || "")} · ${escapeHTML(substitute.format || "")}</p>
        <ol class="substitute-steps">${(substitute.steps || []).map((step) => `<li>${escapeHTML(step)}</li>`).join("")}</ol>
      </div>
    </div>
  </div>`;
}

function renderLessonRow(lesson) {
  return `<div class="detail-row">
    <div class="detail-row-copy">
      <strong>${escapeHTML(lesson.title)}</strong>
      <small>${escapeHTML(lesson.date)} ${escapeHTML(lesson.time)} · ${lesson.duration} 分钟 · ${escapeHTML(personByID(lesson.ownerId).name)}</small>
    </div>
    <span class="version-tag ${isNewVersion(lesson.version) ? "is-new" : ""}">${escapeHTML(lesson.versionLabel)}</span>
  </div>`;
}

function renderPracticeRow(practice) {
  return `<div class="detail-row">
    <div class="detail-row-copy">
      <strong>${escapeHTML(practice.title)}</strong>
      <small>${escapeHTML(practice.type)} · 截止 ${escapeHTML(practice.due)} · ${escapeHTML(personByID(practice.ownerId).name)}</small>
    </div>
    <span class="version-tag ${isNewVersion(practice.version) ? "is-new" : ""}">${escapeHTML(practice.versionLabel)}</span>
  </div>`;
}

function renderArrangementRow(arrangement) {
  return `<div class="detail-row">
    <div class="detail-row-copy">
      <strong>${escapeHTML(arrangement.name)}</strong>
      <small>${arrangement.learners} 名学员 · ${escapeHTML(arrangement.schedule)} · ${escapeHTML(arrangement.status)}</small>
    </div>
    <span class="version-tag ${isNewVersion(arrangement.version) ? "is-new" : ""}">${escapeHTML(arrangement.versionLabel)}</span>
  </div>`;
}

function isNewVersion(versionID) {
  return state.comparison && versionID === state.comparison.to.id;
}

function renderWorkflow() {
  const review = state.comparison.review;
  const status = review.status;
  const summary = state.comparison.impactSummary;
  $("#workflow-status").textContent = STATUS[status] || status;
  $("#workflow-status").className = "workflow-status state-" + status;
  $("#affected-count").textContent = `${summary.affectedChapters} 个章节`;
  $("#overview-lessons").textContent = summary.lessons;
  $("#overview-practices").textContent = summary.practices;
  $("#overview-arrangements").textContent = summary.arrangements;
  $("#overview-owners").textContent = summary.owners;
  const exclusions = review.exclusions || [];
  $("#exclusion-note").textContent = exclusions.length
    ? `已排除 ${exclusions.length} 个误报章节，不计入影响统计`
    : "尚无排除项";
  $$(".step").forEach((step) => {
    const stepName = step.dataset.step;
    step.classList.remove("is-done", "is-current");
    if (stepName === "compare") step.classList.add("is-done");
    if (stepName === "confirm") {
      if (status === "reviewing") step.classList.add("is-current");
      else step.classList.add("is-done");
    }
    if (stepName === "tasks") {
      if (review.taskIds?.length) step.classList.add("is-done");
      else if (status === "confirmed") step.classList.add("is-current");
    }
  });
  renderPrimaryActions();
}

function renderPrimaryActions() {
  const review = state.comparison.review;
  const container = $("#primary-actions");
  let html = "";
  if (review.status === "reviewing") {
    html = `<button class="button button-primary" data-action="confirm" type="button">
      <span>确认影响范围</span>
      <svg viewBox="0 0 24 24" width="15" height="15" fill="none" aria-hidden="true"><path d="m5 12 4 4L19 6" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/></svg>
    </button>`;
    $("#action-hint").textContent = `可先排除误报，再确认 ${state.comparison.impactSummary.affectedChapters} 个章节的影响范围。`;
  } else if (review.status === "confirmed") {
    html = `<button class="button button-primary" data-action="generate_tasks" type="button">
      <span>生成更新任务</span>
      <svg viewBox="0 0 24 24" width="15" height="15" fill="none" aria-hidden="true"><path d="M12 5v14M5 12h14" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>
    </button>`;
    $("#action-hint").textContent = "将按章节负责人拆分为可跟踪任务。";
  } else {
    html = `<button class="button button-ghost" data-action="refresh" type="button">
      <span>刷新任务状态</span>
    </button>`;
    $("#action-hint").textContent = "任务状态已保存在 JSON，刷新页面不会丢失。";
  }
  container.innerHTML = html;
  const latest = latestAction();
  $("#undo-bar").hidden = !latest;
  $("#last-action-text").textContent = latest?.message || "–";
}

function latestAction() {
  const history = state.comparison?.review?.history || [];
  return history.slice().reverse().find((action) =>
    !action.undone && ["exclude", "restore", "confirm", "generate_tasks"].includes(action.type)
  ) || null;
}

function renderTasks() {
  const tasks = state.comparison.tasks || [];
  $("#task-count").textContent = tasks.length;
  const list = $("#tasks-list");
  if (!tasks.length) {
    const generated = state.comparison.review.status === "tasks_generated";
    list.innerHTML = `<div class="empty-task">
      <span class="empty-task-icon">◷</span>
      <strong>${generated ? "任务已回退" : "尚未生成任务"}</strong>
      <small>${generated ? "可通过撤销记录查看历史状态。" : "确认影响范围后，按章节与负责人生成任务。"}</small>
    </div>`;
    return;
  }
  list.innerHTML = tasks.map(renderTask).join("");
}

function renderTask(task) {
  const assignee = personByID(task.assigneeId);
  const kindLabel = KIND[task.kind]?.label || "更新";
  const retainedLearners = (task.retainedLearners || []).reduce((sum, item) => sum + item.learners, 0);
  const itemChips = [
    task.items?.lessons ? `${task.items.lessons} 课时` : "",
    task.items?.practices ? `${task.items.practices} 练习` : "",
    task.items?.arrangements ? `${task.items.arrangements} 班次` : "",
    task.items?.materialIssues ? `${task.items.materialIssues} 替代资料` : "",
  ].filter(Boolean).map((label) => `<span class="task-item-chip">${escapeHTML(label)}</span>`).join("");
  let action = "";
  if (task.status === "todo") {
    action = `<button class="toolbar-button" data-task-id="${escapeHTML(task.id)}" data-task-status="doing" type="button">开始处理</button>`;
  } else if (task.status === "doing") {
    action = `<button class="toolbar-button" data-task-id="${escapeHTML(task.id)}" data-task-status="done" type="button">标记完成</button>`;
  } else {
    action = `<button class="toolbar-button" data-task-id="${escapeHTML(task.id)}" data-task-status="todo" type="button">重新打开</button>`;
  }
  return `<article class="task-item ${task.status === "done" ? "is-done" : ""}">
    <div class="task-top">
      <div class="task-copy">
        <span class="task-kind">${escapeHTML(kindLabel)}</span>
        <h3 class="task-title">${escapeHTML(task.title)}</h3>
        <div class="task-meta">
          <span class="avatar avatar-small">${escapeHTML(assignee.avatar || assignee.name.slice(0, 1))}</span>
          <span>${escapeHTML(assignee.name)}</span>
          <span>·</span>
          <span>截止 ${escapeHTML(task.due)}</span>
        </div>
      </div>
      <span class="task-status ${escapeHTML(task.status)}">${escapeHTML(TASK_STATUS[task.status] || task.status)}</span>
    </div>
    ${itemChips ? `<div class="task-items">${itemChips}</div>` : ""}
    ${retainedLearners ? `<div class="task-retained">已学习章节保留：${retainedLearners} 名学员不要求重学</div>` : ""}
    <div class="task-actions">${action}</div>
  </article>`;
}

function renderHistory() {
  const actions = (state.comparison.review.history || []).slice(-9).reverse();
  const list = $("#history-list");
  list.innerHTML = actions.map((action) => `
    <li class="${action.undone ? "is-undone" : ""}">
      ${escapeHTML(action.message)}
      <span class="history-time">${escapeHTML(formatTime(action.createdAt))}${action.undone ? " · 已撤销" : ""}</span>
    </li>`).join("");
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleString("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  });
}

async function refreshReview() {
  if (!state.comparison) return;
  setBusy(true);
  try {
    state.comparison = await api(`/api/reviews/${encodeURIComponent(state.comparison.review.id)}`);
    renderAll();
    showToast("已读取最新评审与任务状态");
  } catch (error) {
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
}

function openExcludeDialog(key) {
  const change = state.comparison?.chapters.find((item) => item.key === key);
  if (!change) return;
  state.excludeKey = key;
  $("#exclude-chapter-title").textContent = change.title;
  $("#exclude-reason").value = "";
  $("#exclude-dialog").showModal();
  setTimeout(() => $("#exclude-reason").focus(), 30);
}

function bindEvents() {
  $("#course-select").addEventListener("change", async () => {
    populateVersionSelects($("#course-select").value);
    await analyzeVersions();
  });
  $("#analyze-button").addEventListener("click", analyzeVersions);
  $("#from-version").addEventListener("change", () => {
    if ($("#from-version").value === $("#to-version").value) {
      showToast("旧版本与新版本不能相同", true);
    }
  });
  $("#to-version").addEventListener("change", () => {
    if ($("#from-version").value === $("#to-version").value) {
      showToast("旧版本与新版本不能相同", true);
    }
  });
  $("#filter-chips").addEventListener("click", (event) => {
    const chip = event.target.closest(".filter-chip");
    if (!chip) return;
    state.filter = chip.dataset.filter;
    const visible = filteredChanges();
    if (!visible.some((change) => change.key === state.selectedKey)) {
      state.selectedKey = visible[0]?.key || null;
    }
    renderFilters();
    renderChangeList();
  });
  $("#change-list").addEventListener("click", (event) => {
    const selectButton = event.target.closest("[data-select-key]");
    if (selectButton) {
      state.selectedKey = selectButton.dataset.selectKey;
      renderChangeList();
      return;
    }
    const excludeButton = event.target.closest("[data-exclude-key]");
    if (excludeButton) {
      openExcludeDialog(excludeButton.dataset.excludeKey);
      return;
    }
    const restoreButton = event.target.closest("[data-restore-key]");
    if (restoreButton) {
      performAction("restore", restoreButton.dataset.restoreKey);
    }
  });
  $("#primary-actions").addEventListener("click", (event) => {
    const button = event.target.closest("[data-action]");
    if (!button) return;
    const action = button.dataset.action;
    if (action === "refresh") refreshReview();
    else performAction(action);
  });
  $("#undo-button").addEventListener("click", () => performAction("undo"));
  $("#toast-action").addEventListener("click", () => {
    hideToast();
    performAction("undo");
  });
  $("#toast-close").addEventListener("click", hideToast);
  $("#exclude-cancel").addEventListener("click", () => $("#exclude-dialog").close());
  $("#exclude-form").addEventListener("submit", (event) => {
    event.preventDefault();
    if (!state.excludeKey) return;
    performAction("exclude", state.excludeKey, $("#exclude-reason").value.trim());
  });
  $("#tasks-list").addEventListener("click", (event) => {
    const button = event.target.closest("[data-task-id]");
    if (!button) return;
    updateTask(button.dataset.taskId, button.dataset.taskStatus);
  });
  $("#history-toggle").addEventListener("click", () => {
    const list = $("#history-list");
    const expanded = $("#history-toggle").getAttribute("aria-expanded") === "true";
    $("#history-toggle").setAttribute("aria-expanded", String(!expanded));
    list.hidden = expanded;
  });
}

bindEvents();
bootstrap();
