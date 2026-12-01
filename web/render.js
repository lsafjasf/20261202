import { icon } from "./icons.js";

export const CATEGORY_META = {
  account: {
    label: "账号与权限",
    short: "账号",
    description: "企业账号、设备与系统访问权限",
    icon: "mail",
  },
  training: {
    label: "培训与成长",
    short: "培训",
    description: "合规培训、岗位学习与实战演练",
    icon: "book",
  },
  documents: {
    label: "资料与合规",
    short: "资料",
    description: "合同、档案与制度确认",
    icon: "file",
  },
  contact: {
    label: "联系人与融入",
    short: "联系人",
    description: "主管、导师与团队沟通安排",
    icon: "users",
  },
};

export function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

export function avatarText(name) {
  const value = String(name || "?");
  return escapeHTML(value.length > 2 ? value.slice(-2) : value);
}

export function initialsFor(name) {
  const value = String(name || "?");
  return value.length > 2 ? value.slice(-1) : value;
}

export function parseDate(value) {
  const parts = String(value || "").split("-").map(Number);
  if (parts.length !== 3 || parts.some((part) => !Number.isFinite(part))) {
    return null;
  }
  return new Date(parts[0], parts[1] - 1, parts[2], 12, 0, 0);
}

export function today() {
  const value = new Date();
  return new Date(value.getFullYear(), value.getMonth(), value.getDate(), 12, 0, 0);
}

export function formatDateCN(value, withYear = false) {
  const date = parseDate(value);
  if (!date) return "日期待定";
  const label = `${date.getMonth() + 1}月${date.getDate()}日`;
  return withYear ? `${date.getFullYear()}年${label}` : label;
}

export function formatStartDate(value) {
  const date = parseDate(value);
  if (!date) return "日期待定";
  const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  return `${formatDateCN(value, true)} · ${weekdays[date.getDay()]}`;
}

export function daysUntil(value) {
  const date = parseDate(value);
  if (!date) return 0;
  return Math.round((date.getTime() - today().getTime()) / 86400000);
}

export function dueLabel(value) {
  const days = daysUntil(value);
  if (days === 0) return "今天";
  if (days === 1) return "明天";
  if (days === -1) return "逾期 1 天";
  if (days < 0) return `逾期 ${Math.abs(days)} 天`;
  return `${days} 天后`;
}

export function offsetLabel(offset) {
  if (offset === 0) return "入职当天";
  if (offset < 0) return `入职前 ${Math.abs(offset)} 天`;
  return `入职后 ${offset} 天`;
}

export function timeAgo(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const diff = Date.now() - date.getTime();
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days} 天前`;
  return `${date.getMonth() + 1}月${date.getDate()}日`;
}

export function progressOf(checklist) {
  const total = checklist.tasks.length;
  const completed = checklist.tasks.filter((task) => task.status === "completed").length;
  return { total, completed, percent: total ? Math.round((completed / total) * 100) : 0 };
}

export function dashboardStats(items) {
  const allTasks = items.reduce((sum, item) => sum + item.total, 0);
  const completed = items.reduce((sum, item) => sum + item.completed, 0);
  const upcoming = items.filter((item) => {
    const days = daysUntil(item.startDate);
    return days >= 0 && days <= 7;
  }).length;
  const pending = Math.max(0, allTasks - completed);
  const percent = allTasks ? Math.round((completed / allTasks) * 100) : 0;
  return { active: items.length, pending, upcoming, percent, completed, allTasks };
}

function completionFor(item) {
  return item.total ? Math.round((item.completed / item.total) * 100) : 0;
}

function cardUrgency(item) {
  const days = daysUntil(item.startDate);
  if (item.overdue > 0) return { text: `${item.overdue} 项已逾期`, urgent: true };
  if (days === 0) return { text: "今天入职", urgent: true };
  if (days > 0) return { text: `距入职 ${days} 天`, urgent: days <= 3 };
  return { text: "已入职", urgent: false };
}

export function dashboardView(items, filter = "all") {
  const stats = dashboardStats(items);
  let visible = items;
  if (filter === "week") {
    visible = items.filter((item) => {
      const days = daysUntil(item.startDate);
      return days >= 0 && days <= 7;
    });
  } else if (filter === "attention") {
    visible = items.filter((item) => item.overdue > 0 || completionFor(item) < 50);
  }
  return `
    <section class="dash-hero">
      <div class="hero-copy">
        <span class="eyebrow">People Operations · Onboarding</span>
        <h1>让每个人的第一天，<br>都已经<em>准备就绪</em>。</h1>
        <p>从合同、账号到导师见面，根据岗位和入职日期自动生成计划。安排变化时，只重算必要环节。</p>
        <div class="hero-actions">
          <button class="button button-lime" type="button" data-action="new-checklist">
            ${icon("plus")} 新建入职清单
          </button>
          <button class="button button-ghost" style="color:rgba(255,255,255,.72)" type="button" data-action="open-guide">
            ${icon("book")} 查看操作路径
          </button>
        </div>
      </div>
      <div class="hero-visual" aria-hidden="true">
        <div class="orbit">
          <span class="orbit-dot one">${icon("mail")}</span>
          <span class="orbit-dot two">${icon("file")}</span>
          <span class="orbit-dot three">${icon("check")}</span>
          <span class="orbit-core">${icon("users")}</span>
          <span class="hero-caption">${stats.active} 位新同事 · ${stats.allTasks} 个准备事项</span>
        </div>
      </div>
    </section>

    <section class="stats" aria-label="入职概览">
      ${statCard("briefcase", stats.active, "进行中清单", "覆盖所有待入职同事")}
      ${statCard("clock", stats.pending, "待完成任务", "含账号、培训与融入")}
      ${statCard("calendar", stats.upcoming, "7 天内入职", "需要优先关注的安排")}
      ${statCard("check", `${stats.percent}%`, "整体完成率", `${stats.completed}/${stats.allTasks} 项已完成`)}
    </section>

    <section>
      <div class="section-head">
        <div>
          <h2>入职清单</h2>
          <p>按入职日期排序，点击任意清单查看任务与交接记录。</p>
        </div>
        <div class="section-head-actions">
          <div class="filter-pills" role="group" aria-label="筛选清单">
            ${filterButton("all", "全部", filter)}
            ${filterButton("week", "本周", filter)}
            ${filterButton("attention", "需关注", filter)}
          </div>
          <button class="button button-small" type="button" data-action="new-checklist">
            ${icon("plus")} 新建
          </button>
        </div>
      </div>
      ${visible.length ? `<div class="checklist-grid">${visible.map(checklistCard).join("")}</div>` : emptyState(filter)}
    </section>
  `;
}

function statCard(iconName, value, label, hint) {
  return `
    <article class="stat-card">
      <span class="stat-icon">${icon(iconName)}</span>
      <div>
        <div class="stat-value"><strong>${escapeHTML(value)}</strong><span>${escapeHTML(label)}</span></div>
        <p>${escapeHTML(hint)}</p>
      </div>
    </article>
  `;
}

function filterButton(value, label, active) {
  return `<button class="${active === value ? "active" : ""}" type="button" data-action="filter-dashboard" data-filter="${value}">${label}</button>`;
}

function checklistCard(item) {
  const percent = completionFor(item);
  const urgency = cardUrgency(item);
  return `
    <article class="checklist-card" tabindex="0" role="link" data-action="open-checklist" data-id="${escapeHTML(item.id)}">
      <div class="card-top">
        <span class="role-tag">${escapeHTML(item.positionName)}</span>
        <span class="card-date">${escapeHTML(formatDateCN(item.startDate))}</span>
      </div>
      <div class="person-line">
        <span class="person-avatar">${avatarText(item.employeeName)}</span>
        <div>
          <h3>${escapeHTML(item.employeeName)}</h3>
          <p>${escapeHTML(item.department)} · ${escapeHTML(formatStartDate(item.startDate))}</p>
        </div>
      </div>
      <div class="progress-block">
        <div class="progress-meta">
          <span>准备进度</span>
          <strong>${item.completed} / ${item.total}</strong>
        </div>
        <div class="progress-track"><i style="--progress:${percent}%"></i></div>
      </div>
      <div class="card-footer">
        <span class="${urgency.urgent ? "urgent" : ""}">${icon("clock")} ${escapeHTML(urgency.text)}</span>
        <span class="card-arrow">${icon("arrow")}</span>
      </div>
    </article>
  `;
}

function emptyState(filter) {
  const message = filter === "all"
    ? "还没有入职清单。选择岗位和入职日期，系统会生成账号、培训、资料与联系人任务。"
    : "当前筛选条件下没有清单，切换筛选或新建一份清单。";
  return `
    <div class="empty-panel">
      <span class="empty-art">${icon("layers")}</span>
      <h3>${filter === "all" ? "从第一份入职清单开始" : "这里暂时没有安排"}</h3>
      <p>${message}</p>
      <button class="button button-dark" type="button" data-action="new-checklist">${icon("plus")} 新建入职清单</button>
    </div>
  `;
}

export function detailView(checklist) {
  const progress = progressOf(checklist);
  const latestLog = checklist.changeLogs.find((log) => log.id === checklist.latestImpactLog);
  const affectedByTask = {};
  if (latestLog) {
    for (const item of latestLog.affected || []) {
      if (!affectedByTask[item.taskId]) affectedByTask[item.taskId] = [];
      affectedByTask[item.taskId].push(item.action);
    }
  }
  const allTasksByID = Object.fromEntries(checklist.tasks.map((task) => [task.id, task]));
  const categoryOrder = ["account", "training", "documents", "contact"];
  return `
    <div class="detail-topline">
      <button class="back-link" type="button" data-action="back-dashboard">${icon("chevronLeft")} 返回入职工作台</button>
      <div class="detail-actions">
        <button class="button button-small" type="button" data-action="open-change">
          ${icon("swap")} <span>调整岗位或日期</span>
        </button>
      </div>
    </div>

    <section class="detail-hero">
      <div class="detail-person">
        <span class="person-avatar">${avatarText(checklist.employeeName)}</span>
        <div>
          <h1>${escapeHTML(checklist.employeeName)}<span style="font-size:13px;font-weight:500;color:var(--muted);margin-left:10px">的入职清单</span></h1>
          <div class="detail-meta">
            <span class="meta-chip">${icon("briefcase")} ${escapeHTML(checklist.positionName)}</span>
            <span class="meta-chip">${icon("calendar")} ${escapeHTML(formatStartDate(checklist.startDate))}</span>
            <span class="meta-chip">${icon("users")} ${escapeHTML(checklist.department)}</span>
          </div>
        </div>
      </div>
      <div class="detail-progress">
        <span class="progress-ring" style="--value:${progress.percent}" data-label="${progress.percent}%"></span>
        <div class="ring-copy">
          <strong>${progress.completed} / ${progress.total} 项已完成</strong>
          <p>${checklist.tasks.filter((task) => task.status !== "completed" && daysUntil(task.dueDate) < 0).length} 项逾期<br>所有变更均有记录</p>
        </div>
      </div>
    </section>

    ${latestLog ? impactBanner(latestLog) : ""}

    <div class="detail-grid">
      <div class="detail-main">
        <div class="task-summary">
          <div>
            <h2>准备任务</h2>
            <p>按账号、培训、资料与联系人分组；建议完成时间会随依赖关系自动调整。</p>
          </div>
          <div class="task-summary-actions">
            <button class="button button-small" type="button" data-action="open-add-task">${icon("plus")} <span>新增任务</span></button>
          </div>
        </div>
        ${categoryOrder.map((category) => renderCategory(category, checklist, affectedByTask, allTasksByID)).join("")}
      </div>
      ${detailSidebar(checklist, progress)}
    </div>
  `;
}

function impactBanner(log) {
  return `
    <div class="impact-banner">
      <span class="impact-icon">${icon("refresh")}</span>
      <div class="impact-copy">
        <strong>${escapeHTML(log.title)} · ${escapeHTML(timeAgo(log.at))}</strong>
        <span>${escapeHTML(log.summary)} 已完成项保留，可查看受影响的依赖环节。</span>
      </div>
      <button class="button button-small" type="button" data-action="show-impact" data-log-id="${escapeHTML(log.id)}">查看影响</button>
    </div>
  `;
}

function renderCategory(category, checklist, affectedByTask, allTasksByID) {
  const meta = CATEGORY_META[category];
  const tasks = checklist.tasks.filter((task) => task.category === category);
  if (!tasks.length) return "";
  const completed = tasks.filter((task) => task.status === "completed").length;
  return `
    <section class="category-section" data-category="${category}">
      <div class="category-head">
        <span class="category-icon">${icon(meta.icon)}</span>
        <div>
          <h3>${meta.label}</h3>
          <p>${meta.description}</p>
        </div>
        <span class="category-count">${completed} / ${tasks.length} 已完成</span>
      </div>
      <div class="task-list">
        ${tasks.map((task) => renderTask(task, checklist, affectedByTask[task.id] || [], allTasksByID)).join("")}
      </div>
    </section>
  `;
}

function renderTask(task, checklist, impactActions, allTasksByID) {
  const completed = task.status === "completed";
  const overdue = !completed && daysUntil(task.dueDate) < 0;
  const dependencies = (task.dependsOn || []).map((id) => allTasksByID[id]).filter(Boolean);
  const impactTag = taskImpactTag(impactActions);
  return `
    <article class="task-row ${completed ? "is-completed" : ""}" data-task-id="${escapeHTML(task.id)}">
      <button class="task-check" type="button" data-action="toggle-task" data-id="${escapeHTML(task.id)}"
        aria-label="${completed ? "重新打开" : "标记完成"}：${escapeHTML(task.title)}">
        ${icon("check")}
      </button>
      <div class="task-info">
        <div class="task-title-line">
          <span class="task-title">${escapeHTML(task.title)}</span>
          ${task.manual ? '<span class="micro-tag">自定义</span>' : ""}
          ${task.legacy ? `<span class="micro-tag legacy" title="${escapeHTML(task.legacyReason)}">历史保留</span>` : ""}
          ${dependencies.length ? `<span class="micro-tag" title="前置任务：${escapeHTML(dependencies.map((item) => item.title).join("、"))}">${icon("link")} 依赖 ${dependencies.length}</span>` : ""}
          ${impactTag}
        </div>
        <p class="task-desc" title="${escapeHTML(task.description)}">${escapeHTML(task.description)}</p>
      </div>
      <div class="task-due ${overdue ? "overdue" : ""}">
        <strong>${escapeHTML(formatDateCN(task.dueDate))} ${completed ? "" : `· ${escapeHTML(dueLabel(task.dueDate))}`}</strong>
        <span>${completed ? "完成于 " + escapeHTML(formatDateCN((task.completedAt || "").slice(0, 10))) : escapeHTML(offsetLabel(task.offsetDays))}</span>
      </div>
      <button class="owner-button" type="button" data-action="assign-owner" data-id="${escapeHTML(task.id)}" title="调整负责人">
        <span class="owner-mini">${avatarText(task.owner)}</span>
        <span class="owner-name">
          <strong>${escapeHTML(task.owner)}</strong>
          <span>${escapeHTML(task.ownerRole)}</span>
        </span>
      </button>
      <div class="task-more">
        <button class="task-more-button" type="button" data-action="toggle-task-menu" data-id="${escapeHTML(task.id)}" aria-label="更多操作">${icon("dots")}</button>
        <div class="task-menu" data-menu-for="${escapeHTML(task.id)}" hidden>
          <button type="button" data-action="assign-owner" data-id="${escapeHTML(task.id)}">${icon("swap")} 调整负责人</button>
          <button type="button" data-action="toggle-task" data-id="${escapeHTML(task.id)}">${icon(completed ? "refresh" : "check")} ${completed ? "重新打开" : "标记完成"}</button>
          <button class="danger" type="button" data-action="delete-task" data-id="${escapeHTML(task.id)}">${icon("trash")} 删除任务</button>
        </div>
      </div>
    </article>
  `;
}

function taskImpactTag(actions) {
  if (actions.includes("preserved")) return '<span class="micro-tag legacy">已完成保留</span>';
  if (actions.includes("owner_changed")) return '<span class="micro-tag warn">负责人已更新</span>';
  if (actions.includes("added")) return '<span class="micro-tag">新岗位任务</span>';
  if (actions.includes("rescheduled")) return '<span class="micro-tag warn">已重排</span>';
  return "";
}

function detailSidebar(checklist, progress) {
  const logs = [...checklist.changeLogs].reverse();
  const categoryRows = Object.entries(CATEGORY_META).map(([key, meta]) => {
    const tasks = checklist.tasks.filter((task) => task.category === key);
    const done = tasks.filter((task) => task.status === "completed").length;
    const percent = tasks.length ? Math.round((done / tasks.length) * 100) : 0;
    return `
      <div class="category-progress-row">
        <span class="category-icon">${icon(meta.icon)}</span>
        <span>${meta.short}</span>
        <strong>${done}/${tasks.length}</strong>
        <div class="mini-track"><i style="width:${percent}%"></i></div>
      </div>
    `;
  }).join("");
  return `
    <aside class="detail-sidebar">
      <section class="side-card">
        <div class="side-card-head">
          <h3>入职安排建议</h3>
          <span class="model-badge"><i></i> LOCAL MOCK</span>
        </div>
        <p class="model-summary">${escapeHTML(checklist.modelSummary)}</p>
        <ul class="model-tips">${(checklist.modelTips || []).map((tip) => `<li>${escapeHTML(tip)}</li>`).join("")}</ul>
      </section>
      <section class="side-card">
        <div class="side-card-head">
          <h3>分类进度</h3>
          <span style="font-size:8px;color:var(--muted)">${progress.percent}%</span>
        </div>
        <div class="category-progress">${categoryRows}</div>
      </section>
      <section class="side-card">
        <div class="side-card-head">
          <h3>变更与交接</h3>
          <button class="button-ghost button button-small" type="button" data-action="show-activity" style="padding:0 5px;min-height:24px">全部</button>
        </div>
        ${activityList(logs.slice(0, 4), checklist.latestImpactLog)}
      </section>
    </aside>
  `;
}

export function activityList(logs, highlightID = "") {
  if (!logs.length) return '<div class="impact-empty">暂无变更记录</div>';
  return `
    <div class="activity-list">
      ${logs.map((log) => `
        <div class="activity-item ${log.id === highlightID ? "highlight" : ""}">
          <span class="activity-dot"></span>
          <div class="activity-copy">
            <strong>${escapeHTML(log.title)}</strong>
            <p>${escapeHTML(log.summary)}</p>
            <span>${escapeHTML(log.actor || "系统")} · ${escapeHTML(timeAgo(log.at))}${log.reason ? " · " + escapeHTML(log.reason) : ""}</span>
          </div>
        </div>
      `).join("")}
    </div>
  `;
}

export function createDialog(options, defaults = {}) {
  const selected = defaults.position || options.positions[0]?.key || "";
  return dialogShell({
    wide: true,
    eyebrow: "NEW CHECKLIST",
    title: "生成一份入职清单",
    subtitle: "选择岗位和入职日期，系统会按依赖关系排出账号、培训、资料和联系人任务。",
    body: `
      <form data-form="create-checklist" novalidate>
        <div class="modal-body">
          <div class="create-layout">
            <div>
              <div class="field-row">
                <div class="field">
                  <label for="employee-name">新同事姓名 <span>*</span></label>
                  <input class="input" id="employee-name" name="employeeName" maxlength="30" placeholder="例如：周小满" autocomplete="off" value="${escapeHTML(defaults.employeeName || "")}">
                </div>
                <div class="field">
                  <label for="start-date">入职日期 <span>*</span></label>
                  <input class="input" id="start-date" name="startDate" type="date" value="${escapeHTML(defaults.startDate || "")}">
                </div>
              </div>
              <div class="field">
                <label>岗位 <span>*</span></label>
                <div class="position-grid">
                  ${options.positions.map((position) => `
                    <label class="position-option ${position.key === selected ? "selected" : ""}">
                      <input type="radio" name="position" value="${escapeHTML(position.key)}" ${position.key === selected ? "checked" : ""}>
                      <strong>${escapeHTML(position.name)}</strong>
                      <span>${escapeHTML(position.department)}</span>
                    </label>
                  `).join("")}
                </div>
              </div>
              <p class="field-hint">生成后仍可增删任务、调整负责人，或重新调整岗位和日期。已完成项会作为历史记录保留。</p>
              <div class="form-error" data-form-error></div>
            </div>
            <aside id="create-preview">${createPreview(options, selected, defaults.startDate)}</aside>
          </div>
        </div>
        <div class="modal-footer">
          <span class="footer-note">本地 Mock 模型只读取岗位、日期与任务状态。</span>
          <button class="button" type="button" data-action="close-dialog">取消</button>
          <button class="button button-dark" type="submit">${icon("spark")} 生成清单</button>
        </div>
      </form>
    `,
  });
}

export function createPreview(options, positionKey, dateValue) {
  const position = options.positions.find((item) => item.key === positionKey) || options.positions[0];
  if (!position) return "";
  const start = parseDate(dateValue) || new Date();
  const dateAt = (offset) => {
    const value = new Date(start);
    value.setDate(value.getDate() + offset);
    return `${value.getMonth() + 1}/${value.getDate()}`;
  };
  return `
    <div class="create-preview">
      <span class="preview-label">自动生成预览</span>
      <p class="preview-name">${escapeHTML(position.name)}入职计划</p>
      <p class="preview-role">${escapeHTML(position.department)} · ${escapeHTML(position.summary)}</p>
      <div class="preview-groups">
        ${previewGroup("account", "账号与权限", 2)}
        ${previewGroup("training", "培训与成长", 3)}
        ${previewGroup("documents", "资料与合规", 3)}
        ${previewGroup("contact", "联系人与融入", 3)}
      </div>
      <div class="preview-timeline">
        <div class="preview-time"><strong>${dateAt(-14)}</strong><span>合同与保密协议签署</span></div>
        <div class="preview-time"><strong>${dateAt(-7)}</strong><span>企业账号与单点登录开通</span></div>
        <div class="preview-time"><strong>${dateAt(-3)}</strong><span>设备领取与岗位权限</span></div>
        <div class="preview-time"><strong>${dateAt(0)}</strong><span>${escapeHTML(position.name)}基础培训</span></div>
        <div class="preview-time"><strong>${dateAt(2)}</strong><span>岗位实战演练与复盘</span></div>
      </div>
      <div class="preview-total"><span>建议任务总数</span><strong>11 <small>项</small></strong></div>
    </div>
  `;
}

function previewGroup(category, label, count) {
  return `<div class="preview-group"><span>${icon(CATEGORY_META[category].icon)}</span>${label}<strong>${count}</strong></div>`;
}

export function changeDialog(checklist, options) {
  return dialogShell({
    eyebrow: "RESCHEDULE",
    title: "调整岗位或入职日期",
    subtitle: "未完成任务会按新岗位模板和依赖关系重算；已完成项保留，负责人变化会留下交接记录。",
    body: `
      <form data-form="change-details" novalidate>
        <div class="modal-body">
          <div class="field-row">
            <div class="field">
              <label for="change-position">岗位</label>
              <select class="select" id="change-position" name="position">
                ${options.positions.map((position) => `
                  <option value="${escapeHTML(position.key)}" ${position.key === checklist.position ? "selected" : ""}>${escapeHTML(position.name)} · ${escapeHTML(position.department)}</option>
                `).join("")}
              </select>
            </div>
            <div class="field">
              <label for="change-date">入职日期</label>
              <input class="input" id="change-date" name="startDate" type="date" value="${escapeHTML(checklist.startDate)}">
            </div>
          </div>
          <div class="field">
            <label for="change-reason">变更原因</label>
            <textarea class="textarea" id="change-reason" name="reason" placeholder="例如：候选人入职时间调整，岗位由产品经理转为体验设计师">${escapeHTML("")}</textarea>
            <span class="field-hint">原因会写入变更记录，并通过历史交接记录关联到相关负责人。</span>
          </div>
          <div class="impact-banner" style="margin:0">
            <span class="impact-icon">${icon("info")}</span>
            <div class="impact-copy">
              <strong>当前已有 ${checklist.tasks.filter((task) => task.status === "completed").length} 项完成</strong>
              <span>这些记录不会被覆盖或重新指派。</span>
            </div>
          </div>
          <div class="form-error" data-form-error></div>
        </div>
        <div class="modal-footer">
          <button class="button" type="button" data-action="close-dialog">取消</button>
          <button class="button button-dark" type="submit">${icon("refresh")} 重算依赖任务</button>
        </div>
      </form>
    `,
  });
}

export function assignDialog(task, options) {
  const history = [...(task.ownerHistory || [])].reverse();
  return dialogShell({
    narrow: true,
    eyebrow: "OWNER HANDOFF",
    title: "调整负责人",
    subtitle: "交接会记录原负责人、新负责人、原因与操作时间。",
    body: `
      <form data-form="assign-task" data-task-id="${escapeHTML(task.id)}" novalidate>
        <div class="modal-body">
          <div class="handoff-current">
            <span class="owner-mini">${avatarText(task.owner)}</span>
            <div>
              <strong>${escapeHTML(task.owner)}</strong>
              <span>${escapeHTML(task.ownerRole)} · 当前负责人</span>
            </div>
            <span>${task.status === "completed" ? "已完成" : "待完成"}</span>
          </div>
          <div class="field">
            <label>新负责人 <span>*</span></label>
            <div class="owner-grid">
              ${options.team.map((member) => `
                <label class="owner-option ${member.name === task.owner ? "selected" : ""}">
                  <input type="radio" name="owner" value="${escapeHTML(member.name)}" ${member.name === task.owner ? "checked" : ""}>
                  <span class="owner-mini">${escapeHTML(member.initials)}</span>
                  <span><strong>${escapeHTML(member.name)}</strong><small>${escapeHTML(member.role)}</small></span>
                </label>
              `).join("")}
            </div>
          </div>
          <div class="field">
            <label for="handoff-note">交接说明</label>
            <textarea class="textarea" id="handoff-note" name="note" placeholder="说明交接背景、待办事项或需要同步的信息"></textarea>
          </div>
          <div class="history">
            <div class="history-head"><strong>负责人历史</strong><span>${history.length} 条记录</span></div>
            ${history.map((event) => `
              <div class="history-item">
                <i></i>
                <div>
                  <p>${event.from ? `${escapeHTML(event.from)} → ${escapeHTML(event.to)}` : `指派给 ${escapeHTML(event.to)}`}</p>
                  <span>${escapeHTML(event.reason)} · ${escapeHTML(event.actor)} · ${escapeHTML(timeAgo(event.at))}</span>
                </div>
              </div>
            `).join("")}
          </div>
          <div class="form-error" data-form-error></div>
        </div>
        <div class="modal-footer">
          <button class="button" type="button" data-action="close-dialog">取消</button>
          <button class="button button-dark" type="submit">${icon("swap")} 确认交接</button>
        </div>
      </form>
    `,
  });
}

export function addTaskDialog(checklist, options) {
  return dialogShell({
    narrow: true,
    eyebrow: "CUSTOM TASK",
    title: "新增准备任务",
    subtitle: "自定义任务会加入当前清单，并保留创建人与负责人记录。",
    body: `
      <form data-form="add-task" novalidate>
        <div class="modal-body">
          <div class="field">
            <label for="task-title">任务名称 <span>*</span></label>
            <input class="input" id="task-title" name="title" maxlength="80" placeholder="例如：准备首周项目背景材料">
          </div>
          <div class="field-row">
            <div class="field">
              <label for="task-category">任务分类</label>
              <select class="select" id="task-category" name="category">
                ${Object.entries(CATEGORY_META).map(([key, meta]) => `<option value="${key}">${meta.label}</option>`).join("")}
              </select>
            </div>
            <div class="field">
              <label for="task-due">建议完成日期</label>
              <input class="input" id="task-due" name="dueDate" type="date" value="${escapeHTML(checklist.startDate)}">
            </div>
          </div>
          <div class="field">
            <label for="task-owner">负责人</label>
            <select class="select" id="task-owner" name="owner">
              ${options.team.map((member) => `<option value="${escapeHTML(member.name)}">${escapeHTML(member.name)} · ${escapeHTML(member.role)}</option>`).join("")}
            </select>
          </div>
          <div class="field">
            <label for="task-note">补充说明</label>
            <textarea class="textarea" id="task-note" name="note" placeholder="补充任务背景或交付标准"></textarea>
          </div>
          <div class="form-error" data-form-error></div>
        </div>
        <div class="modal-footer">
          <button class="button" type="button" data-action="close-dialog">取消</button>
          <button class="button button-dark" type="submit">${icon("plus")} 添加任务</button>
        </div>
      </form>
    `,
  });
}

function dialogShell({ eyebrow, title, subtitle, body, wide = false, narrow = false }) {
  const size = wide ? " modal-wide" : narrow ? " modal-narrow" : "";
  return `
    <div class="modal-backdrop" data-dialog-backdrop>
      <div class="modal${size}" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <div class="modal-header">
          <div>
            <span class="eyebrow">${escapeHTML(eyebrow)}</span>
            <h2 id="modal-title">${escapeHTML(title)}</h2>
            <p>${escapeHTML(subtitle)}</p>
          </div>
          <button class="modal-close" type="button" data-action="close-dialog" aria-label="关闭">${icon("x")}</button>
        </div>
        ${body}
      </div>
    </div>
  `;
}

export function impactDialog(checklist, log, impact = null) {
  const affected = log.affected || [];
  const counts = {
    rescheduled: impact?.rescheduled ?? affected.filter((item) => item.action === "rescheduled").length,
    ownerChanged: impact?.ownerChanged ?? affected.filter((item) => item.action === "owner_changed").length,
    added: impact?.added ?? affected.filter((item) => item.action === "added").length,
    preserved: impact?.preserved ?? affected.filter((item) => item.action === "preserved").length,
  };
  const actionLabels = {
    rescheduled: "重排",
    owner_changed: "交接",
    added: "新增",
    removed: "移除",
    preserved: "保留",
  };
  const positionChanged = log.fromPosition && log.toPosition && log.fromPosition !== log.toPosition;
  const dateChanged = log.fromStartDate && log.toStartDate && log.fromStartDate !== log.toStartDate;
  return dialogShell({
    wide: true,
    eyebrow: "IMPACT REPORT",
    title: "变更影响报告",
    subtitle: "以下是本次变更实际影响的环节。已完成事项保持原样，所有负责人变化均可追溯。",
    body: `
      <div class="modal-body">
        <div class="impact-hero">
          <span class="impact-hero-icon">${icon("refresh")}</span>
          <div>
            <strong>${escapeHTML(log.title)}</strong>
            <p>${escapeHTML(log.summary)}</p>
          </div>
        </div>
        ${(positionChanged || dateChanged) ? `
          <div class="change-compare">
            <div class="change-box">
              <span>${positionChanged && dateChanged ? "原岗位 / 日期" : positionChanged ? "原岗位" : "原入职日期"}</span>
              <strong>${escapeHTML(positionChanged ? log.fromPosition : formatDateCN(log.fromStartDate, true))}${positionChanged && dateChanged ? " · " + escapeHTML(formatDateCN(log.fromStartDate, true)) : ""}</strong>
            </div>
            <span class="change-arrow">${icon("arrow")}</span>
            <div class="change-box to">
              <span>${positionChanged && dateChanged ? "新岗位 / 日期" : positionChanged ? "新岗位" : "新入职日期"}</span>
              <strong>${escapeHTML(positionChanged ? log.toPosition : formatDateCN(log.toStartDate, true))}${positionChanged && dateChanged ? " · " + escapeHTML(formatDateCN(log.toStartDate, true)) : ""}</strong>
            </div>
          </div>
        ` : ""}
        <div class="impact-stats">
          <div class="impact-stat"><strong>${counts.rescheduled}</strong><span>依赖任务已重排</span></div>
          <div class="impact-stat"><strong>${counts.ownerChanged}</strong><span>负责人已交接</span></div>
          <div class="impact-stat"><strong>${counts.added}</strong><span>新任务已加入</span></div>
          <div class="impact-stat"><strong>${counts.preserved}</strong><span>已完成项保留</span></div>
        </div>
        <div class="impact-detail">
          ${affected.length ? affected.map((item) => `
            <div class="impact-row">
              <span class="impact-action ${escapeHTML(item.action)}">${escapeHTML(actionLabels[item.action] || item.action)}</span>
              <div>
                <strong>${escapeHTML(item.title)}</strong>
                <p>${escapeHTML(item.detail)}</p>
              </div>
            </div>
          `).join("") : '<div class="impact-empty">本次调整没有需要重排的任务。</div>'}
        </div>
      </div>
      <div class="modal-footer">
        <span class="footer-note">操作人：${escapeHTML(log.actor || "管理员")} · ${escapeHTML(timeAgo(log.at))}</span>
        <button class="button button-dark" type="button" data-action="close-dialog">知道了</button>
      </div>
    `,
  });
}

export function activityDialog(checklist) {
  const logs = [...checklist.changeLogs].reverse();
  return dialogShell({
    wide: true,
    eyebrow: "AUDIT TRAIL",
    title: "变更与交接记录",
    subtitle: `${checklist.employeeName}的入职清单共留下 ${logs.length} 条操作记录，按时间倒序排列。`,
    body: `
      <div class="modal-body">
        <div class="activity-list">
          ${logs.map((log) => `
            <div class="activity-item ${log.id === checklist.latestImpactLog ? "highlight" : ""}">
              <span class="activity-dot"></span>
              <div class="activity-copy">
                <strong>${escapeHTML(log.title)}</strong>
                <p>${escapeHTML(log.summary)}</p>
                <span>${escapeHTML(log.actor || "系统")} · ${escapeHTML(timeAgo(log.at))}${log.reason ? " · " + escapeHTML(log.reason) : ""}</span>
              </div>
            </div>
          `).join("")}
        </div>
      </div>
      <div class="modal-footer">
        <button class="button button-dark" type="button" data-action="close-dialog">关闭</button>
      </div>
    `,
  });
}

export function deleteDialog(task) {
  return dialogShell({
    narrow: true,
    eyebrow: "DELETE TASK",
    title: "删除这项任务？",
    subtitle: "删除后将无法恢复，但操作会保留在变更记录中。",
    body: `
      <form data-form="delete-task" data-task-id="${escapeHTML(task.id)}" novalidate>
        <div class="modal-body">
          <p class="confirm-copy">你正在从当前入职清单中删除以下任务：</p>
          <div class="confirm-target">
            <strong>${escapeHTML(task.title)}</strong>
            <span>${escapeHTML(task.owner)} 负责 · 建议 ${escapeHTML(formatDateCN(task.dueDate, true))} 完成</span>
          </div>
          <div class="field">
            <label for="delete-reason">删除原因</label>
            <input class="input" id="delete-reason" name="reason" placeholder="例如：该岗位不需要此环节">
          </div>
          <div class="form-error" data-form-error></div>
        </div>
        <div class="modal-footer">
          <button class="button" type="button" data-action="close-dialog">取消</button>
          <button class="button button-danger" type="submit">${icon("trash")} 确认删除</button>
        </div>
      </form>
    `,
  });
}

export function guideDialog() {
  return dialogShell({
    eyebrow: "HOW IT WORKS",
    title: "一条完整的入职操作路径",
    subtitle: "从创建清单到变更交接，每一步都落到可追踪的任务记录。",
    body: `
      <div class="modal-body">
        <ol class="guide-list">
          <li>
            <strong>选择岗位与入职日期</strong>
            <p>系统匹配岗位模板，并以入职日为锚点排出合同、账号、设备、培训与联系人时间。</p>
          </li>
          <li>
            <strong>自动生成四方任务</strong>
            <p>账号与权限、培训与成长、资料与合规、联系人与融入四类任务同步生成，并分配默认负责人。</p>
          </li>
          <li>
            <strong>按建议时间推进</strong>
            <p>任务卡显示建议完成日期、相对入职日偏移和前置依赖，完成后自动更新整体进度。</p>
          </li>
          <li>
            <strong>管理员调整执行安排</strong>
            <p>可新增自定义任务、删除不需要的环节，或把任一负责人交接给其他团队成员。</p>
          </li>
          <li>
            <strong>变更时重算依赖</strong>
            <p>调整岗位或入职日期后，未完成任务按新模板和依赖图重排；已完成项保持原记录。</p>
          </li>
          <li>
            <strong>查看影响与历史</strong>
            <p>变更影响报告列出重排、新增、移除和保留的任务；负责人历史记录每次交接的原因与时间。</p>
          </li>
        </ol>
      </div>
      <div class="modal-footer">
        <span class="footer-note">数据通过 JSON 文件持久化，建议由本地 Mock 模型生成。</span>
        <button class="button button-dark" type="button" data-action="close-dialog">开始使用</button>
      </div>
    `,
  });
}
