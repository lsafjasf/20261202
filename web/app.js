"use strict";

const state = {
  messages: [],
  tasks: [],
  stats: { inbox: 0, tasks: 0 },
  selected: new Set(),
  kind: "all",
  query: "",
  quick: "",
  view: "tasks",
  draft: null,
  mergeMode: false,
  mergeSelected: new Set(),
  highlightTask: "",
  sourceModal: null
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const icons = {
  mail: '<svg><use href="#i-mail"></use></svg>',
  chat: '<svg><use href="#i-chat"></use></svg>',
  calendar: '<svg><use href="#i-calendar"></use></svg>',
  link: '<svg><use href="#i-link"></use></svg>',
  merge: '<svg><use href="#i-merge"></use></svg>',
  close: '<svg><use href="#i-close"></use></svg>',
  check: '<svg><use href="#i-check"></use></svg>',
  spark: '<svg><use href="#i-spark"></use></svg>',
  trash: '<svg><use href="#i-trash"></use></svg>',
  clock: '<svg><use href="#i-clock"></use></svg>',
  list: '<svg><use href="#i-list"></use></svg>'
};

function esc(value = "") {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(payload.error || `请求失败 (${response.status})`);
  return payload;
}

function toast(message, type = "") {
  const element = $("#toast");
  element.textContent = message;
  element.className = `toast visible ${type}`.trim();
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => element.classList.remove("visible"), 3200);
}

function iconFor(kind) {
  return kind === "email" ? icons.mail : icons.chat;
}

function shortTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false });
}

function shortDate(value) {
  const date = new Date(`${value}T00:00:00`);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString("zh-CN", { month: "numeric", day: "numeric" });
}

function dueInfo(task) {
  const due = new Date(`${task.due_at}T00:00:00`);
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const days = Math.round((due - today) / 86400000);
  if (task.status === "done") return { label: `完成于 ${shortDate(task.due_at)}`, className: "" };
  if (days < 0) return { label: `逾期 ${Math.abs(days)} 天`, className: "overdue" };
  if (days === 0) return { label: "今天截止", className: "overdue" };
  if (days === 1) return { label: "明天截止", className: "soon" };
  if (days <= 3) return { label: `${days} 天后 · ${shortDate(task.due_at)}`, className: "soon" };
  return { label: `${shortDate(task.due_at)} 截止`, className: "" };
}

async function loadState() {
  const data = await api("/api/state");
  state.messages = data.messages || [];
  state.tasks = data.tasks || [];
  state.stats = data.stats || { inbox: state.messages.length, tasks: state.tasks.length };
  const activeIDs = new Set(state.messages.map((message) => message.id));
  state.selected = new Set([...state.selected].filter((id) => activeIDs.has(id)));

  $("#nav-inbox-count").textContent = state.stats.inbox;
  $("#nav-task-count").textContent = state.stats.tasks;
  $("#inbox-count").textContent = state.stats.inbox;
  $("#sync-time").textContent = "刚刚";
}

async function init() {
  bindEvents();
  try {
    await loadState();
    renderInbox();
    renderContent();
  } catch (error) {
    $("#message-list").innerHTML = `<div class="empty-messages">无法读取数据<br>${esc(error.message)}</div>`;
    $("#content-panel").innerHTML = `<div class="empty-tasks"><h3>服务暂不可用</h3><p>${esc(error.message)}</p></div>`;
  }
}

function filteredMessages() {
  const query = state.query.trim().toLowerCase();
  return state.messages.filter((message) => {
    if (state.kind !== "all" && message.kind !== state.kind) return false;
    if (state.quick === "unread" && !message.unread) return false;
    if (!query) return true;
    const haystack = [message.title, message.sender, message.sender_role, message.body, ...(message.labels || [])]
      .join(" ")
      .toLowerCase();
    return haystack.includes(query);
  });
}

function renderInbox() {
  const messages = filteredMessages();
  const list = $("#message-list");
  if (!messages.length) {
    list.innerHTML = `<div class="empty-messages">没有匹配的消息<br><span style="font-size:9px;color:var(--faint)">换一个关键词，或清除快捷筛选</span></div>`;
  } else {
    list.innerHTML = messages.map((message, index) => {
      const selected = state.selected.has(message.id);
      const labels = (message.labels || []).map((label, labelIndex) =>
        `<span class="meta-tag ${labelIndex === 0 && /风险|上线|阻塞/.test(label) ? "alert" : ""}">${esc(label)}</span>`
      ).join("");
      return `
        <article class="message-card ${selected ? "selected" : ""}" data-message-card="${esc(message.id)}"
          role="checkbox" aria-checked="${selected}" tabindex="0" style="animation-delay:${Math.min(index * 24, 180)}ms">
          <span class="message-check" aria-hidden="true">${icons.check}</span>
          <div class="message-top">
            <span class="kind-icon ${message.kind === "chat" ? "chat" : ""}">${iconFor(message.kind)}</span>
            <span class="message-sender">${esc(message.sender)}</span>
            <span class="sender-role">${esc(message.sender_role)}</span>
            ${message.unread ? '<span class="unread-dot" title="未读"></span>' : ""}
            <time class="message-time">${esc(shortTime(message.occurred_at))}</time>
          </div>
          <h3 class="message-title">${esc(message.title)}</h3>
          <p class="message-snippet">${esc(message.body)}</p>
          <div class="message-meta">
            ${labels}
            <button class="meta-tag js-open-message" data-open-message="${esc(message.id)}" type="button" aria-label="查看原文">查看原文</button>
          </div>
        </article>`;
    }).join("");
  }
  renderSelectionBar();
}

function renderSelectionBar() {
  const bar = $("#selection-bar");
  $("#selected-count").textContent = state.selected.size;
  bar.classList.toggle("visible", state.selected.size > 0);
  $("#draft-button").disabled = false;
}

function toggleMessage(id) {
  if (state.selected.has(id)) state.selected.delete(id);
  else state.selected.add(id);
  renderInbox();
}

function renderContent() {
  if (state.view === "draft" && state.draft) renderDraft();
  else if (state.view === "audit") renderAudit();
  else renderTasks();
}

function renderTasks() {
  const active = state.tasks.filter((task) => task.status !== "done");
  const done = state.tasks.filter((task) => task.status === "done");
  const dueSoon = active.filter((task) => {
    const days = Math.round((new Date(`${task.due_at}T00:00:00`) - new Date().setHours(0, 0, 0, 0)) / 86400000);
    return days <= 3;
  }).length;
  const audited = state.tasks.filter((task) => task.sources.some((source) => source.deleted)).length;
  const mergeMode = state.mergeMode;

  $("#content-panel").innerHTML = `
    <div class="content-inner">
      <header class="content-heading">
        <div>
          <span class="eyebrow">TASK WORKSPACE</span>
          <h2>任务工作台</h2>
          <p>${state.tasks.length ? "每个任务都保留可回溯的原文依据。" : "从左侧选择一条消息，生成第一项任务。"}</p>
        </div>
        <div class="heading-actions">
          ${state.tasks.length > 1 ? `<button class="secondary-button ${mergeMode ? "active" : ""}" data-toggle-merge>
            ${icons.merge}${mergeMode ? "取消合并" : "合并任务"}</button>` : ""}
        </div>
      </header>
      <section class="task-summary" aria-label="任务概览">
        <div class="summary-card"><span>进行中</span><strong>${active.length}<small>项</small></strong></div>
        <div class="summary-card"><span>三日内到期</span><strong>${dueSoon}<small>项</small></strong></div>
        <div class="summary-card"><span>来源审计</span><strong>${audited}<small>项</small></strong></div>
      </section>
      ${active.length ? taskSection("进行中", active) : ""}
      ${done.length ? taskSection("已完成", done) : ""}
      ${!state.tasks.length ? emptyTasks() : ""}
      ${mergeMode && state.mergeSelected.size >= 2 ? `
        <div class="merge-bar">
          <span>已选择 ${state.mergeSelected.size} 个任务 · 将按来源并集生成稳定任务标识</span>
          <button data-do-merge>合并任务</button>
        </div>` : ""}
    </div>`;
}

function taskSection(label, tasks) {
  return `
    <div class="task-section-label"><h3>${label}</h3><span>${tasks.length} 项</span></div>
    <div class="task-list">${tasks.map(renderTaskCard).join("")}</div>`;
}

function renderTaskCard(task) {
  const due = dueInfo(task);
  const deletedCount = task.sources.filter((source) => source.deleted).length;
  const selected = state.mergeSelected.has(task.id);
  const priorityLabel = task.priority === "high" ? "高优先" : task.priority === "low" ? "低优先" : "常规";
  return `
    <article class="task-card ${task.status === "done" ? "done" : ""} ${state.highlightTask === task.id ? "highlight" : ""} ${selected ? "merge-selected" : ""}"
      data-task-card="${esc(task.id)}">
      <div class="task-card-top">
        <button class="task-check" data-toggle-task="${esc(task.id)}" aria-label="${task.status === "done" ? "恢复任务" : "完成任务"}">
          ${icons.check}
        </button>
        <div class="task-title-wrap">
          <div class="task-kicker">
            <span class="priority ${esc(task.priority)}">${priorityLabel}</span>
            <span class="task-id">${esc(task.id)}</span>
          </div>
          <h3 class="task-title">${esc(task.title)}</h3>
        </div>
        ${state.mergeMode ? `
          <button class="task-action" data-merge-pick="${esc(task.id)}" aria-label="选择合并">
            ${selected ? icons.check : icons.merge}
          </button>` : ""}
        <span class="task-due ${due.className}">${icons.calendar}${esc(due.label)}</span>
      </div>
      <p class="task-background">${esc(task.background)}</p>
      <div class="task-footer">
        <div class="source-stack">
          ${task.sources.map((source) => `
            <a class="source-link ${source.deleted ? "deleted" : ""}" href="${esc(source.url)}" data-source-id="${esc(source.message_id)}" data-task-id="${esc(task.id)}"
              title="${source.deleted ? "来源已删除，查看审计快照" : "查看原文"}">
              ${icons.link}${esc(source.kind === "email" ? "邮件" : "聊天")} · ${esc(source.sender)}
              ${source.deleted ? " · 已删除" : ""}
            </a>`).join("")}
        </div>
        <div class="task-actions">
          <button class="task-action" data-toggle-task="${esc(task.id)}" title="标记完成">${icons.check}</button>
        </div>
      </div>
      ${deletedCount ? `<div class="audit-note">${deletedCount} 条来源已删除，任务保留发送者、时间与原文片段</div>` : ""}
    </article>`;
}

function emptyTasks() {
  return `
    <div class="empty-tasks">
      <span class="empty-icon">${icons.list}</span>
      <h3>任务列表还是空的</h3>
      <p>在左侧勾选聊天记录或邮件，系统会生成标题、截止时间与必要背景。</p>
    </div>`;
}

function renderAudit() {
  const records = [];
  for (const task of state.tasks) {
    for (const source of task.sources) {
      if (source.deleted) records.push({ task, source });
    }
  }
  $("#content-panel").innerHTML = `
    <div class="content-inner">
      <header class="content-heading">
        <div>
          <span class="eyebrow">SOURCE AUDIT</span>
          <h2>来源审计</h2>
          <p>来源删除后，任务仍保留必要的发送者、时间与原文快照。</p>
        </div>
        <button class="secondary-button" data-show-tasks>${icons.list}返回任务</button>
      </header>
      ${records.length ? `<div class="task-list">${records.map(({ task, source }) => `
        <article class="task-card">
          <div class="task-card-top">
            <span class="kind-icon ${source.kind === "chat" ? "chat" : ""}">${iconFor(source.kind)}</span>
            <div class="task-title-wrap">
              <div class="task-kicker"><span class="priority high">来源已删除</span><span class="task-id">${esc(task.id)}</span></div>
              <h3 class="task-title">${esc(source.title)}</h3>
            </div>
            <span class="task-due overdue">${icons.clock}${esc(shortDate(source.deleted_at.slice(0, 10)))} 删除</span>
          </div>
          <p class="task-background">发送者：${esc(source.sender)} · ${source.kind === "email" ? "邮件" : "聊天记录"} · 发生于 ${esc(shortDate(source.occurred_at.slice(0, 10)))}</p>
          <div class="source-evidence" style="margin-left:28px">
            <span>ORIGINAL EVIDENCE · 快照</span>
            <blockquote>${esc(source.quote)}</blockquote>
          </div>
          <div class="audit-note" style="margin-left:28px">关联任务：${esc(task.title)} · ${esc(task.id)}</div>
        </article>`).join("")}</div>` : `
        <div class="empty-tasks">
          <span class="empty-icon">${icons.clock}</span>
          <h3>暂无删除来源</h3>
          <p>删除消息后，审计快照会自动出现在这里。</p>
        </div>`}
    </div>`;
}

function renderDraft() {
  const draft = state.draft;
  const related = draft.related_tasks || [];
  const isExisting = Boolean(draft.existing_task);
  $("#content-panel").innerHTML = `
    <div class="draft-shell">
      <header class="draft-top">
        <div>
          <span class="eyebrow">TASK DRAFT · ${esc(draft.model)}</span>
          <h2>核对任务草稿</h2>
          <p>模型已整理标题、截止时间与必要背景。确认前，你可以直接修改。</p>
        </div>
        <button class="draft-close" data-close-draft aria-label="放弃草稿">${icons.close}</button>
      </header>

      ${isExisting ? `<div class="draft-banner">${icons.check}<div><strong>同一来源已生成过任务。</strong>
        确认后会更新任务 <span style="font-family:monospace">${esc(draft.existing_task.id)}</span>，不会产生重复任务。</div></div>` : ""}
      ${!isExisting && related.length ? `<div class="draft-banner">${icons.merge}<div>
        <strong>检测到共享来源。</strong>确认后会自动并入 ${related.length} 个已有任务，并按来源并集生成稳定任务标识。</div></div>` : ""}

      <form class="draft-form" id="draft-form" autocomplete="off">
        <div class="form-grid">
          <label class="field field-title">
            <span class="field-label">任务标题 <small>可编辑</small></span>
            <input id="draft-title" name="title" value="${esc(draft.title)}" maxlength="80" required>
          </label>
          <label class="field">
            <span class="field-label">截止时间 <small>从原文推断</small></span>
            <input id="draft-due" name="due_at" type="date" value="${esc(draft.due_at)}" required>
          </label>
          <label class="field">
            <span class="field-label">优先级</span>
            <select id="draft-priority" name="priority">
              <option value="high" ${draft.priority === "high" ? "selected" : ""}>高</option>
              <option value="normal" ${draft.priority === "normal" ? "selected" : ""}>常规</option>
              <option value="low" ${draft.priority === "low" ? "selected" : ""}>低</option>
            </select>
          </label>
        </div>
        <label class="field">
          <span class="field-label">必要背景 <small>汇总自 ${draft.sources.length} 条来源</small></span>
          <textarea id="draft-background" name="background" rows="5" required>${esc(draft.background)}</textarea>
        </label>

        <div class="draft-sources">
          ${draft.sources.map((source) => `
            <div class="draft-source">
              <span class="kind-icon ${source.kind === "chat" ? "chat" : ""}">${iconFor(source.kind)}</span>
              <div><strong>${esc(source.title)}</strong><small>${esc(source.sender)} · ${source.kind === "email" ? "邮件" : "聊天"} · ${esc(shortTime(source.occurred_at))}</small></div>
              <button type="button" data-open-message="${esc(source.message_id)}">查看原文</button>
            </div>`).join("")}
        </div>
      </form>

      <div class="evidence-heading">
        <h3>原文依据</h3><span>${draft.evidence.length} 条摘录 · 将随任务保存</span>
      </div>
      <div class="evidence-list">
        ${draft.evidence.map((evidence) => {
          const source = draft.sources.find((item) => item.message_id === evidence.message_id) || {};
          return `
            <article class="evidence-card">
              <blockquote>${esc(evidence.quote)}</blockquote>
              <div class="evidence-meta">
                <b>${esc(evidence.label)}</b><span>·</span><span>${esc(source.sender || "来源")}</span>
                <button type="button" data-open-message="${esc(evidence.message_id)}">定位原文 →</button>
              </div>
            </article>`;
        }).join("")}
      </div>

      <div class="draft-actions" style="margin-top:18px;border:0;padding:0">
        <p>任务 ID 由来源集合确定性生成<br>重复转换或合并不会改变同一来源集合的标识。</p>
        <button class="primary-button confirm-button" data-confirm-draft type="button">
          ${icons.check}确认加入任务
        </button>
      </div>
    </div>`;
}

async function generateDraft() {
  if (!state.selected.size) return;
  const button = $("#draft-button");
  button.disabled = true;
  try {
    const draft = await api("/api/drafts", {
      method: "POST",
      body: JSON.stringify({ message_ids: [...state.selected] })
    });
    state.draft = draft;
    state.view = "draft";
    renderContent();
    $("#content-panel").scrollTo({ top: 0, behavior: "smooth" });
  } catch (error) {
    toast(error.message, "error");
  } finally {
    button.disabled = false;
  }
}

async function confirmDraft() {
  const draft = state.draft;
  if (!draft) return;
  const button = $("[data-confirm-draft]");
  button.disabled = true;
  const relatedIDs = (draft.related_tasks || []).map((task) => task.id);
  try {
    const result = await api("/api/tasks", {
      method: "POST",
      body: JSON.stringify({
        title: $("#draft-title").value,
        due_at: $("#draft-due").value,
        background: $("#draft-background").value,
        priority: $("#draft-priority").value,
        source_ids: draft.sources.map((source) => source.message_id),
        merge_task_ids: relatedIDs
      })
    });
    await loadState();
    state.draft = null;
    state.view = "tasks";
    state.selected.clear();
    state.highlightTask = result.task.id;
    renderInbox();
    renderContent();
    toast(`${result.created ? "已加入任务列表" : "已更新任务"} · ${result.task.id}`);
    setTimeout(() => {
      state.highlightTask = "";
      const highlighted = $(`.task-card[data-task-card="${CSS.escape(result.task.id)}"]`);
      highlighted?.scrollIntoView({ behavior: "smooth", block: "center" });
    }, 1100);
  } catch (error) {
    toast(error.message, "error");
    button.disabled = false;
  }
}

async function toggleTask(id) {
  const task = state.tasks.find((item) => item.id === id);
  if (!task) return;
  try {
    await api(`/api/tasks/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify({ status: task.status === "done" ? "todo" : "done" })
    });
    await loadState();
    renderContent();
    toast(task.status === "done" ? "任务已恢复" : "任务已完成");
  } catch (error) {
    toast(error.message, "error");
  }
}

async function mergeTasks() {
  if (state.mergeSelected.size < 2) return;
  try {
    const result = await api("/api/tasks/merge", {
      method: "POST",
      body: JSON.stringify({ task_ids: [...state.mergeSelected] })
    });
    state.mergeMode = false;
    state.mergeSelected.clear();
    await loadState();
    state.highlightTask = result.task.id;
    renderContent();
    toast(`任务已合并 · 稳定标识 ${result.task.id}`);
  } catch (error) {
    toast(error.message, "error");
  }
}

function fullDate(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("zh-CN", {
    year: "numeric", month: "long", day: "numeric", hour: "2-digit", minute: "2-digit", hour12: false
  });
}

function openSource(messageID, taskID = "") {
  const message = state.messages.find((item) => item.id === messageID);
  const task = state.tasks.find((item) => item.id === taskID);
  const draftSource = state.draft?.sources?.find((item) => item.message_id === messageID);
  const source = task?.sources.find((item) => item.message_id === messageID) ||
    state.draft?.sources?.find((item) => item.message_id === messageID) ||
    [...state.tasks].flatMap((item) => item.sources).find((item) => item.message_id === messageID);
  if (!message && !source) {
    toast("找不到这条来源", "error");
    return;
  }
  const kind = message?.kind || source?.kind || "chat";
  const title = message?.title || source?.title || "来源快照";
  const sender = message?.sender || source?.sender || "未知发送者";
  const role = message?.sender_role || "";
  const occurred = message?.occurred_at || source?.occurred_at || "";
  const body = message?.body || "";
  const deleted = !message || Boolean(source?.deleted);
  const quote = source?.quote || draftSource?.quote || body;

  $("#source-modal-content").innerHTML = `
    <div class="source-kicker">
      <span class="kind-icon ${kind === "chat" ? "chat" : ""}">${iconFor(kind)}</span>
      <span>${kind === "email" ? "EMAIL SOURCE" : "CHAT SOURCE"}${deleted ? " · ARCHIVED" : ""}</span>
    </div>
    <h2 id="source-modal-title">${esc(title)}</h2>
    <div class="source-byline">
      <span><b>${esc(sender)}</b>${role ? ` · ${esc(role)}` : ""}</span>
      <span>${esc(fullDate(occurred))}</span>
      ${task ? `<span>关联任务 · ${esc(task.id)}</span>` : ""}
    </div>
    ${deleted ? `
      <div class="audit-panel">
        <strong>${icons.clock}来源已从收件箱删除</strong>
        任务保留必要的审计信息：来源类型、发送者、发生时间、关联任务与原文片段。
        ${source?.deleted_at ? `<br>删除时间：${esc(fullDate(source.deleted_at))}` : ""}
      </div>
      <blockquote class="source-body">${esc(quote)}</blockquote>
    ` : `
      <p class="source-body">${esc(body)}</p>
      ${source?.quote ? `
        <div class="source-evidence">
          <span>ORIGINAL EVIDENCE · 任务依据</span>
          <blockquote>${esc(source.quote)}</blockquote>
        </div>` : ""}
    `}
    <div class="source-modal-actions">
      <button class="text-button" data-close-source>关闭</button>
      ${deleted ? "" : `<button class="danger-button" data-delete-source="${esc(messageID)}">${icons.trash}删除来源</button>`}
    </div>`;
  state.sourceModal = { messageID, taskID };
  $("#source-modal").hidden = false;
  document.body.style.overflow = "hidden";
  $("#close-source-modal").focus();
}

function closeSource() {
  $("#source-modal").hidden = true;
  state.sourceModal = null;
  document.body.style.overflow = "";
}

async function deleteSource(messageID) {
  const confirmed = window.confirm("删除这条来源？消息会离开收件箱，但关联任务会保留审计快照。");
  if (!confirmed) return;
  try {
    const result = await api(`/api/messages/${encodeURIComponent(messageID)}`, { method: "DELETE" });
    closeSource();
    state.selected.delete(messageID);
    if (state.draft?.sources?.some((source) => source.message_id === messageID)) {
      state.draft = null;
      state.view = "tasks";
    }
    await loadState();
    renderInbox();
    renderContent();
    toast(`来源已删除，${result.tasks_updated} 个任务的审计快照已保留`);
  } catch (error) {
    toast(error.message, "error");
  }
}

function setNav(name) {
  $$(".nav-item").forEach((button) => button.classList.toggle("active", button.dataset.nav === name));
}

function bindEvents() {
  $("#refresh-button").addEventListener("click", async () => {
    try {
      await loadState();
      renderInbox();
      renderContent();
      toast("消息与任务已刷新");
    } catch (error) {
      toast(error.message, "error");
    }
  });

  $$(".filter-chip").forEach((button) => {
    button.addEventListener("click", () => {
      state.kind = button.dataset.kind;
      state.quick = "";
      $$(".filter-chip").forEach((chip) => chip.classList.toggle("active", chip === button));
      renderInbox();
    });
  });

  $("#message-search").addEventListener("input", (event) => {
    state.query = event.target.value;
    renderInbox();
  });

  $("#message-list").addEventListener("click", (event) => {
    const opener = event.target.closest("[data-open-message]");
    if (opener) {
      event.stopPropagation();
      openSource(opener.dataset.openMessage);
      return;
    }
    const card = event.target.closest("[data-message-card]");
    if (card) toggleMessage(card.dataset.messageCard);
  });

  $("#message-list").addEventListener("keydown", (event) => {
    const card = event.target.closest("[data-message-card]");
    if (card && (event.key === " " || event.key === "Enter")) {
      event.preventDefault();
      toggleMessage(card.dataset.messageCard);
    }
  });

  $("#draft-button").addEventListener("click", generateDraft);
  $("#close-source-modal").addEventListener("click", closeSource);
  $("#source-modal").addEventListener("click", (event) => {
    if (event.target === $("#source-modal")) closeSource();
  });
  $("#source-modal-content").addEventListener("click", (event) => {
    if (event.target.closest("[data-close-source]")) closeSource();
    const deleteButton = event.target.closest("[data-delete-source]");
    if (deleteButton) deleteSource(deleteButton.dataset.deleteSource);
  });

  $("#content-panel").addEventListener("click", (event) => {
    const complete = event.target.closest("[data-toggle-task]");
    if (complete) {
      event.stopPropagation();
      toggleTask(complete.dataset.toggleTask);
      return;
    }
    const source = event.target.closest("[data-source-id]");
    if (source) {
      event.preventDefault();
      openSource(source.dataset.sourceId, source.dataset.taskId);
      return;
    }
    const message = event.target.closest("[data-open-message]");
    if (message) {
      openSource(message.dataset.openMessage);
      return;
    }
    if (event.target.closest("[data-close-draft]")) {
      state.draft = null;
      state.view = "tasks";
      renderContent();
      return;
    }
    if (event.target.closest("[data-confirm-draft]")) {
      confirmDraft();
      return;
    }
    if (event.target.closest("[data-toggle-merge]")) {
      state.mergeMode = !state.mergeMode;
      state.mergeSelected.clear();
      renderContent();
      return;
    }
    const mergePick = event.target.closest("[data-merge-pick]");
    if (mergePick) {
      const id = mergePick.dataset.mergePick;
      if (state.mergeSelected.has(id)) state.mergeSelected.delete(id);
      else state.mergeSelected.add(id);
      renderContent();
      return;
    }
    if (event.target.closest("[data-do-merge]")) {
      mergeTasks();
      return;
    }
    if (event.target.closest("[data-show-tasks]")) {
      state.view = "tasks";
      setNav("tasks");
      renderContent();
    }
  });

  $$(".nav-item").forEach((button) => {
    button.addEventListener("click", () => {
      const name = button.dataset.nav;
      if (name === "audit") state.view = "audit";
      else {
        state.view = "tasks";
        state.draft = null;
      }
      setNav(name);
      renderContent();
    });
  });

  $$(".quiet-link").forEach((button) => {
    button.addEventListener("click", () => {
      const filter = button.dataset.filter;
      if (filter === "unread") {
        state.quick = state.quick === "unread" ? "" : "unread";
        state.kind = "all";
        $$(".filter-chip").forEach((chip) => chip.classList.toggle("active", chip.dataset.kind === "all"));
        renderInbox();
      } else if (filter === "due") {
        state.view = "tasks";
        setNav("tasks");
        renderContent();
        toast("三日内到期的任务已在工作台顶部汇总");
      } else if (filter === "deleted") {
        state.view = "audit";
        setNav("audit");
        renderContent();
      }
    });
  });

  document.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      $("#message-search").focus();
    }
    if (event.key === "Escape") {
      if (!$("#source-modal").hidden) closeSource();
    }
  });
}

document.addEventListener("DOMContentLoaded", init);
