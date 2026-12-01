const app = document.querySelector("#app");

const state = {
  bootstrap: null,
  date: "",
  summary: null,
  view: "summary",
  drawerOpen: false,
  editMode: false,
  generating: false,
  submitting: false,
  draftId: "",
};

const icons = {
  grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
  layers:
    '<path d="m12 3 8 4.5-8 4.5-8-4.5L12 3Z"/><path d="m4 12 8 4.5 8-4.5"/><path d="m4 16.5 8 4.5 8-4.5"/>',
  file: '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h4"/>',
  calendar:
    '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>',
  save: '<path d="M5 3h12l3 3v15H4V3h1Z"/><path d="M8 3v6h8V3M8 21v-7h8v7"/>',
  edit: '<path d="m4 20 4.5-1 10-10-3.5-3.5-10 10L4 20Z"/><path d="m13.5 7 3.5 3.5"/>',
  refresh:
    '<path d="M20 7v5h-5"/><path d="M4 17v-5h5"/><path d="M6.1 9a7 7 0 0 1 11.4-2L20 10M4 14l2.5 3a7 7 0 0 0 11.4-2"/>',
  spark:
    '<path d="m12 3 1.4 5.6L19 10l-5.6 1.4L12 17l-1.4-5.6L5 10l5.6-1.4L12 3Z"/><path d="m19 16 .6 2.4L22 19l-2.4.6L19 22l-.6-2.4L16 19l2.4-.6L19 16Z"/>',
  chevron: '<path d="m9 18 6-6-6-6"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  check: '<path d="m5 12 4 4L19 6"/>',
  funnel: '<path d="M4 5h16l-6 7v6l-4 2v-8L4 5Z"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14"/>',
  folder: '<path d="M3 6h7l2 2h9v12H3z"/>',
  arrow: '<path d="M5 12h14M14 7l5 5-5 5"/>',
};

const avatarClasses = ["a0", "a1", "a2", "a3", "a4", "a5"];
const accents = [
  "#c1774d",
  "#567f65",
  "#708da0",
  "#b28b43",
  "#8b7196",
  "#ae5e4b",
];

function icon(name, className = "") {
  return `<svg class="${className}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name] || ""}</svg>`;
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function avatarIndex(name) {
  let sum = 0;
  for (const char of String(name)) sum += char.codePointAt(0);
  return sum % avatarClasses.length;
}

function avatar(name, size = "") {
  const label = String(name || "?")
    .trim()
    .slice(0, 1)
    .toUpperCase();
  return `<span class="avatar ${avatarClasses[avatarIndex(name)]} ${size}" title="${escapeHTML(name)}">${escapeHTML(label)}</span>`;
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  if (response.status === 204) return null;
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || "请求失败，请稍后重试");
  return data;
}

function dateInfo(date) {
  const parsed = new Date(`${date}T12:00:00Z`);
  const weekdays = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  const enWeekdays = ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"];
  const months = [
    "JAN",
    "FEB",
    "MAR",
    "APR",
    "MAY",
    "JUN",
    "JUL",
    "AUG",
    "SEP",
    "OCT",
    "NOV",
    "DEC",
  ];
  if (Number.isNaN(parsed.getTime())) {
    return { label: date, weekday: "", eyebrow: date };
  }
  return {
    label: `${parsed.getUTCFullYear()}年${parsed.getUTCMonth() + 1}月${parsed.getUTCDate()}日`,
    weekday: weekdays[parsed.getUTCDay()],
    eyebrow: `${enWeekdays[parsed.getUTCDay()]} · ${String(parsed.getUTCDate()).padStart(2, "0")} ${months[parsed.getUTCMonth()]} ${parsed.getUTCFullYear()}`,
  };
}

function timezoneLabel(timezone) {
  const labels = {
    "Asia/Shanghai": "上海",
    "Asia/Singapore": "新加坡",
    "America/Los_Angeles": "洛杉矶",
    "Europe/Berlin": "柏林",
    "America/New_York": "纽约",
    "Europe/London": "伦敦",
    "Asia/Tokyo": "东京",
    "Australia/Sydney": "悉尼",
  };
  return labels[timezone] || timezone.split("/").pop().replaceAll("_", " ");
}

function localTime(timezone) {
  try {
    return new Intl.DateTimeFormat("zh-CN", {
      timeZone: timezone,
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    }).format(new Date());
  } catch {
    return "--:--";
  }
}

function formatEventTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  try {
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    }).format(date);
  } catch {
    return value.slice(5, 16).replace("T", " ");
  }
}

function toast(message, isError = false) {
  document.querySelector(".toast")?.remove();
  const element = document.createElement("div");
  element.className = `toast ${isError ? "error" : ""}`;
  element.textContent = message;
  document.body.appendChild(element);
  window.clearTimeout(toast.timer);
  toast.timer = window.setTimeout(() => element.remove(), 2800);
}

function openBlockers(summary) {
  if (!summary) return 0;
  return summary.sections
    .flatMap((section) => section.points)
    .filter((point) => point.status && point.status !== "resolved").length;
}

function allMembers(submissions) {
  const members = new Map();
  for (const submission of submissions) {
    const current = members.get(submission.person);
    if (!current || submission.reportedAt > current.reportedAt) {
      members.set(submission.person, submission);
    }
  }
  return [...members.values()];
}

async function loadBootstrap(date = state.date, keepSummary = false) {
  try {
    const query = date ? `?date=${encodeURIComponent(date)}` : "";
    const data = await api(`/api/bootstrap${query}`);
    state.bootstrap = data;
    state.date = data.date;
    if (!keepSummary || !state.summary) state.summary = data.summary;
    render();
  } catch (error) {
    toast(error.message, true);
  }
}

function render() {
  if (!state.bootstrap) {
    app.innerHTML = `
      <div class="loading-cover">
        <div class="loading-box">
          <div class="loader"></div>
          <strong>正在整理站会摘要</strong>
          <span>读取本地 JSON 数据</span>
        </div>
      </div>`;
    return;
  }

  const data = state.bootstrap;
  app.innerHTML = `
    <div class="app-shell">
      ${renderSidebar(data)}
      <main class="main">
        ${renderTopbar(data)}
        <div class="page">
          ${renderHero(data)}
          ${renderWorkspace(data)}
        </div>
      </main>
    </div>
    ${state.editMode ? renderEditDock() : ""}
    ${state.drawerOpen ? renderDrawer(data) : ""}
    ${state.generating ? renderLoading() : ""}
  `;
}

function renderSidebar(data) {
  const members = allMembers(data.submissions);
  return `
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark">${icon("layers")}</div>
        <div class="brand-word">
          <strong>merge</strong>
          <small>standup studio</small>
        </div>
      </div>
      <div class="workspace-switch">
        <span class="workspace-avatar">产</span>
        <span>产品研发组</span>
        ${icon("chevron")}
      </div>
      <nav class="side-nav" aria-label="工作区导航">
        <button class="nav-item ${state.view === "summary" ? "active" : ""}" data-action="nav" data-view="summary">
          <span class="nav-icon">${icon("grid")}</span>
          <span>摘要总览</span>
        </button>
        <button class="nav-item ${state.view === "sources" ? "active" : ""}" data-action="nav" data-view="sources">
          <span class="nav-icon">${icon("layers")}</span>
          <span>原始汇报</span>
          <span class="nav-count">${data.submissions.length}</span>
        </button>
        <button class="nav-item ${state.view === "drafts" ? "active" : ""}" data-action="nav" data-view="drafts">
          <span class="nav-icon">${icon("file")}</span>
          <span>草稿箱</span>
          <span class="nav-count">${data.drafts?.length || 0}</span>
        </button>
      </nav>
      <section class="side-section">
        <div class="side-label"><strong>本周成员</strong><span>${members.length} 人</span></div>
        <div class="member-list">
          ${members
            .map(
              (member) => `
                <div class="member-row">
                  ${avatar(member.person)}
                  <div class="member-copy">
                    <strong>${escapeHTML(member.person)}</strong>
                    <span>${escapeHTML(timezoneLabel(member.timezone))} · ${escapeHTML(member.timezone)}</span>
                  </div>
                  <time class="member-time">${localTime(member.timezone)}</time>
                </div>`,
            )
            .join("")}
        </div>
      </section>
      <div class="sidebar-foot">
        <div class="mock-status"><span class="live-dot"></span>本地 mock 模型在线</div>
        <p>JSON 持久化 · ${data.stats.submissions} 份汇报<br />最后同步 ${localTime("Asia/Shanghai")} CST</p>
      </div>
    </aside>`;
}

function renderTopbar(data) {
  return `
    <header class="topbar">
      <div class="crumb">
        <span>团队空间</span>${icon("chevron")}<strong>每日站会</strong>
      </div>
      <div class="top-actions">
        <label class="date-pill">
          ${icon("calendar")}
          <input id="dateInput" type="date" value="${escapeHTML(data.date)}" aria-label="选择站会日期" />
        </label>
        <button class="btn btn-primary top-submit" data-action="open-drawer">
          ${icon("plus")}<span>提交汇报</span>
        </button>
      </div>
    </header>`;
}

function renderHero(data) {
  const summary = state.summary;
  const info = dateInfo(data.date);
  const merged = summary?.mergedCount || 0;
  return `
    <section class="hero">
      <div class="hero-copy">
        <div class="eyebrow">
          <span class="eyebrow-line"></span>
          ${info.eyebrow}
          <span class="sync-pill">已同步</span>
        </div>
        <h1>站会摘要<span class="title-dot">.</span></h1>
        <p class="hero-intro">
          ${summary ? escapeHTML(summary.intro) : "还没有生成摘要。提交成员汇报后，本地 mock 模型会自动按人员与主题合并重复内容。"}
        </p>
        <div class="hero-actions">
          <button class="btn btn-primary" data-action="generate">
            ${icon("refresh")}${summary ? "重新生成" : "生成摘要"}
          </button>
          ${
            summary
              ? `<button class="btn btn-ghost" data-action="${state.editMode ? "cancel-edit" : "edit"}">${icon("edit")}${state.editMode ? "退出编辑" : "编辑摘要"}</button>
                 <button class="btn btn-ghost" data-action="copy">${icon("copy")}复制结果</button>
                 <button class="btn btn-ghost btn-icon" data-action="save-draft" title="保存为草稿">${icon("save")}</button>`
              : ""
          }
        </div>
      </div>
      <div class="hero-metrics">
        <div class="metric">
          <div class="metric-label">${icon("funnel")}合并去重</div>
          <strong>${merged}<small>条</small></strong>
        </div>
        <div class="metric">
          <div class="metric-label">${icon("layers")}议题主题</div>
          <strong>${summary?.sections?.length || 0}<small>个</small></strong>
        </div>
        <div class="metric">
          <div class="metric-label">${icon("clock")}待解阻塞</div>
          <strong>${openBlockers(summary)}<small>项</small></strong>
        </div>
        <div class="metric">
          <div class="metric-label">${icon("grid")}跨时区</div>
          <strong>${summary?.timezoneCount || data.stats.timezones || 0}<small>个</small></strong>
        </div>
      </div>
    </section>`;
}

function renderWorkspace(data) {
  return `
    <div class="workspace-grid">
      <div class="feed-column">
        ${state.view === "summary" ? renderSummaryFeed() : ""}
        ${state.view === "sources" ? renderSources(data) : ""}
        ${state.view === "drafts" ? renderDrafts(data) : ""}
      </div>
      ${renderRail(data)}
    </div>`;
}

function renderSummaryFeed() {
  if (!state.summary) {
    return `
      <div class="empty-state">
        <div class="empty-icon">${icon("spark")}</div>
        <h3>今天的摘要还没开始</h3>
        <p>先提交一份成员汇报，或直接生成摘要。系统会合并同一人员与主题的重复内容。</p>
        <button class="btn btn-primary" data-action="open-drawer">${icon("plus")}提交第一份汇报</button>
      </div>`;
  }
  const summary = state.summary;
  return `
    <div class="section-heading">
      <div>
        <span class="overline">Generated summary</span>
        <h2>按主题合并</h2>
      </div>
      <div class="merge-note">${icon("spark")}已按人员 × 主题去重</div>
    </div>
    <div class="topic-list">
      ${summary.sections.map((section, index) => renderTopicCard(section, index)).join("") || renderNoSections()}
    </div>`;
}

function renderNoSections() {
  return `
    <div class="empty-state">
      <div class="empty-icon">${icon("file")}</div>
      <h3>暂时没有可合并的内容</h3>
      <p>提交进展或阻塞事项后重新生成，摘要将自动按主题出现。</p>
    </div>`;
}

function renderTopicCard(section, index) {
  const accent = accents[index % accents.length];
  const owners = section.owners || [];
  return `
    <article class="topic-card" data-section-id="${escapeHTML(section.id)}" style="--accent:${accent}">
      <header class="topic-head">
        <div class="topic-index">${String(index + 1).padStart(2, "0")}</div>
        <div class="topic-copy">
          <h3>${escapeHTML(section.topic)}</h3>
          ${
            state.editMode
              ? `<textarea class="edit-area section-summary-edit" data-role="section-summary" aria-label="${escapeHTML(section.topic)}摘要">${escapeHTML(section.summary)}</textarea>`
              : `<p class="section-summary">${escapeHTML(section.summary)}</p>`
          }
        </div>
        <div class="owner-stack" aria-label="负责人">
          ${owners
            .slice(0, 4)
            .map((owner) => avatar(owner, "xs"))
            .join("")}
          ${owners.length > 4 ? `<span class="owner-stack-more">+${owners.length - 4}</span>` : ""}
        </div>
      </header>
      <div class="point-list">
        ${section.points.map((point) => renderPoint(point, accent, section.topic)).join("")}
      </div>
    </article>`;
}

function renderPoint(point, accent, topic) {
  const isBlocker =
    point.status || point.timeline?.length || topic === "阻塞与依赖";
  const owners = point.owners?.length ? point.owners : ["待认领"];
  const ownerHistory =
    owners.length > 1 ? `前任 ${owners.slice(1).join("、")}` : "";
  return `
    <div class="point-row ${isBlocker ? "blocker-row" : ""}" data-point-id="${escapeHTML(point.id)}">
      <span class="point-mark"></span>
      <div class="point-body">
        <div class="blocker-head">
          ${
            state.editMode
              ? `<textarea class="edit-area point-text-edit" data-role="point-text" aria-label="汇报内容">${escapeHTML(point.text)}</textarea>`
              : `<p class="point-text">${escapeHTML(point.text)}</p>`
          }
          ${isBlocker ? `<span class="status-chip status-${escapeHTML(point.status || "open")}">${statusLabel(point.status)}</span>` : ""}
        </div>
        <div class="point-meta">
          <span class="owner-label">
            ${avatar(owners[0], "xs")}${escapeHTML(owners[0])}
            ${ownerHistory ? `<span class="owner-history">· ${escapeHTML(ownerHistory)}</span>` : ""}
          </span>
          ${
            state.editMode
              ? `<input class="edit-field owner-edit" data-role="owner" value="${escapeHTML(owners[0])}" aria-label="负责人" />`
              : ""
          }
          ${sourceChips(point.sources)}
          ${hasCarryover(point.sources) ? '<span class="carry-tag">跨日合并</span>' : ""}
        </div>
        ${isBlocker ? renderTimeline(point.timeline) : ""}
      </div>
    </div>`;
}

function renderTimeline(timeline = []) {
  if (!timeline.length) return "";
  return `
    <ol class="timeline">
      ${timeline
        .map(
          (event) => `
            <li>
              <time>${escapeHTML(formatEventTime(event.at))}</time>
              <strong>${escapeHTML(event.owner)}</strong>
              <span>${statusLabel(event.status)}</span>
              ${event.note ? `<em>· ${escapeHTML(event.note)}</em>` : ""}
            </li>`,
        )
        .join("")}
    </ol>`;
}

function statusLabel(status) {
  return (
    { open: "待处理", in_progress: "处理中", resolved: "已解除" }[status] ||
    status ||
    "待处理"
  );
}

function sourceChips(sources = []) {
  if (!sources.length) return "";
  const grouped = new Map();
  for (const source of sources) {
    const current = grouped.get(source.person) || {
      person: source.person,
      timezone: source.timezone,
      count: 0,
      dates: new Set(),
    };
    current.count += 1;
    current.timezone = source.timezone || current.timezone;
    current.dates.add(source.date);
    grouped.set(source.person, current);
  }
  return [...grouped.values()]
    .slice(0, 3)
    .map((source) => {
      const detail = `${source.person} · ${timezoneLabel(source.timezone)} · ${[...source.dates].join(" / ")}`;
      return `<span class="source-chip" title="${escapeHTML(detail)}">${escapeHTML(source.person)} · ${escapeHTML(timezoneLabel(source.timezone))}${source.count > 1 ? ` +${source.count - 1}` : ""}</span>`;
    })
    .join("");
}

function hasCarryover(sources = []) {
  return new Set(sources.map((source) => source.date)).size > 1;
}

function renderRail(data) {
  return `
    <aside class="rail">
      ${renderMergeCard()}
      ${renderSourceCard(data)}
      ${renderDraftCard(data)}
    </aside>`;
}

function renderMergeCard() {
  const summary = state.summary;
  const merged = summary?.mergedCount || 0;
  const percent = Math.min(94, 45 + merged * 4);
  return `
    <section class="rail-card merge-card">
      <div class="rail-card-head">
        <h3>合并洞察</h3>
        <span class="mock-badge">LOCAL MOCK</span>
      </div>
      <div class="merge-figure">
        <div class="donut" style="--pct:${percent}%"><span>${merged}</span></div>
        <div class="merge-figure-copy">
          <strong>重复内容已收拢</strong>
          <span>同人多次提交、跨时区重复汇报<br />均合并为单一议题</span>
        </div>
      </div>
      <div class="merge-rule">
        ${icon("spark")}
        <span>按人员 × 主题判定，保留最终负责人与全部来源</span>
      </div>
    </section>`;
}

function renderSourceCard(data) {
  const summary = state.summary;
  const sources = summary?.sources || [];
  const counts = new Map();
  for (const source of sources) {
    counts.set(source.person, (counts.get(source.person) || 0) + 1);
  }
  const members = allMembers(data.submissions);
  return `
    <section class="rail-card">
      <div class="rail-card-head">
        <h3>来源与参与</h3>
        <button class="rail-link" data-action="nav" data-view="sources">查看全部</button>
      </div>
      <div class="source-team">
        ${members
          .slice(0, 5)
          .map(
            (member) => `
              <div class="source-person">
                ${avatar(member.person)}
                <div class="source-person-copy">
                  <strong>${escapeHTML(member.person)}</strong>
                  <span>${escapeHTML(timezoneLabel(member.timezone))} · ${counts.get(member.person) || 1} 条来源</span>
                </div>
                <time>${localTime(member.timezone)}</time>
              </div>`,
          )
          .join("")}
      </div>
    </section>`;
}

function renderDraftCard(data) {
  const drafts = (data.drafts || []).slice(0, 2);
  return `
    <section class="rail-card">
      <div class="rail-card-head">
        <h3>最近草稿</h3>
        <button class="rail-link" data-action="nav" data-view="drafts">草稿箱</button>
      </div>
      ${
        drafts.length
          ? `<div class="draft-mini-list">
              ${drafts
                .map(
                  (draft) => `
                    <div class="draft-mini" data-action="load-draft" data-id="${escapeHTML(draft.id)}">
                      <span class="draft-mini-icon">${icon("file")}</span>
                      <div class="draft-mini-copy">
                        <strong>${escapeHTML(draft.title)}</strong>
                        <span>${escapeHTML(formatEventTime(draft.updatedAt))}</span>
                      </div>
                      ${icon("chevron", "chevron")}
                    </div>`,
                )
                .join("")}
            </div>`
          : `<div class="rail-empty">还没有保存的草稿</div>`
      }
    </section>`;
}

function renderSources(data) {
  return `
    <div class="view-intro">
      <div>
        <span class="overline">Raw submissions</span>
        <h2>原始汇报</h2>
        <p>保留每次提交的原文、时区与阻塞状态，作为摘要的可追溯来源。</p>
      </div>
      <span class="count-stamp">${data.submissions.length} SUBMISSIONS</span>
    </div>
    ${
      data.submissions.length
        ? `<div class="source-list">${data.submissions.map(renderSourceItem).join("")}</div>`
        : `<div class="empty-state">
            <div class="empty-icon">${icon("layers")}</div>
            <h3>还没有原始汇报</h3>
            <p>提交第一份进展后，这里会保留每次汇报的完整来源。</p>
            <button class="btn btn-primary" data-action="open-drawer">${icon("plus")}提交汇报</button>
          </div>`
    }`;
}

function renderSourceItem(submission) {
  return `
    <article class="source-item">
      <header class="source-item-head">
        ${avatar(submission.person)}
        <div class="source-item-who">
          <strong>${escapeHTML(submission.person)}</strong>
          <span>${escapeHTML(timezoneLabel(submission.timezone))} · ${escapeHTML(submission.date)} · ${escapeHTML(formatEventTime(submission.reportedAt))}</span>
        </div>
        <span class="source-id">${escapeHTML(submission.id)}</span>
      </header>
      <div class="source-block-grid">
        ${renderSourceLines("昨日进展", submission.yesterday)}
        ${renderSourceLines("今日计划", submission.today)}
      </div>
      ${
        submission.blockers?.length
          ? `<div class="source-blockers">
              ${submission.blockers
                .map(
                  (blocker) => `
                    <span>
                      <span class="status-chip status-${escapeHTML(blocker.status || "open")}">${statusLabel(blocker.status)}</span>
                      ${escapeHTML(blocker.title)}${blocker.owner ? ` · ${escapeHTML(blocker.owner)}` : ""}
                    </span>`,
                )
                .join("")}
            </div>`
          : ""
      }
    </article>`;
}

function renderSourceLines(title, lines = []) {
  return `
    <div class="source-block">
      <h4>${title}</h4>
      <ul>${lines.map((line) => `<li>${escapeHTML(line)}</li>`).join("") || "<li>未填写</li>"}</ul>
    </div>`;
}

function renderDrafts(data) {
  return `
    <div class="view-intro">
      <div>
        <span class="overline">Saved drafts</span>
        <h2>草稿箱</h2>
        <p>草稿从当前摘要快照保存，可随时恢复继续编辑。</p>
      </div>
      <span class="count-stamp">${data.drafts?.length || 0} DRAFTS</span>
    </div>
    ${
      data.drafts?.length
        ? `<div class="draft-grid">${(data.drafts || []).map(renderDraftItem).join("")}</div>`
        : `<div class="empty-state">
            <div class="empty-icon">${icon("save")}</div>
            <h3>草稿箱是空的</h3>
            <p>生成摘要后点击保存，即可保留当前编辑版本。</p>
            <button class="btn btn-primary" data-action="nav" data-view="summary">${icon("arrow")}回到摘要</button>
          </div>`
    }`;
}

function renderDraftItem(draft) {
  return `
    <article class="draft-card">
      <div class="draft-card-head">
        <span class="draft-folder">${icon("folder")}</span>
        <button class="text-btn danger" data-action="delete-draft" data-id="${escapeHTML(draft.id)}">删除</button>
      </div>
      <h3>${escapeHTML(draft.title)}</h3>
      <p>${escapeHTML(draft.summary?.intro || "摘要草稿")}</p>
      <div class="draft-card-foot">
        <time>${escapeHTML(formatEventTime(draft.updatedAt))}</time>
        <div class="draft-actions">
          <button class="text-btn" data-action="load-draft" data-id="${escapeHTML(draft.id)}">打开</button>
        </div>
      </div>
    </article>`;
}

function renderEditDock() {
  return `
    <div class="edit-dock">
      <div class="edit-dock-copy">
        <strong>正在编辑摘要</strong>
        <span>修改主题摘要、事项内容与最终负责人</span>
      </div>
      <div class="edit-dock-actions">
        <button class="btn-dock-ghost" data-action="cancel-edit">取消</button>
        <button class="btn-dock-save" data-action="save-edit">保存修改</button>
      </div>
    </div>`;
}

function renderLoading() {
  return `
    <div class="loading-cover">
      <div class="loading-box">
        <div class="loader"></div>
        <strong>本地 mock 正在合并汇报</strong>
        <span>按人员 × 主题去重，整理负责人和时间线</span>
      </div>
    </div>`;
}

function renderDrawer(data) {
  const members = allMembers(data.submissions);
  const zones = [
    ["Asia/Shanghai", "上海 · Asia/Shanghai"],
    ["Asia/Singapore", "新加坡 · Asia/Singapore"],
    ["Asia/Tokyo", "东京 · Asia/Tokyo"],
    ["Europe/Berlin", "柏林 · Europe/Berlin"],
    ["Europe/London", "伦敦 · Europe/London"],
    ["America/Los_Angeles", "洛杉矶 · America/Los_Angeles"],
    ["America/New_York", "纽约 · America/New_York"],
    ["Australia/Sydney", "悉尼 · Australia/Sydney"],
  ];
  return `
    <div class="overlay" data-action="backdrop">
      <aside class="drawer" role="dialog" aria-modal="true" aria-labelledby="drawerTitle">
        <header class="drawer-head">
          <div>
            <span class="overline">New update</span>
            <h2 id="drawerTitle">提交站会汇报</h2>
            <p>每行一条内容，提交后自动合并生成摘要。</p>
          </div>
          <button class="close-btn" data-action="close-drawer" aria-label="关闭">${icon("close")}</button>
        </header>
        <form class="drawer-form" id="submissionForm">
          <div class="drawer-body">
            <div class="form-grid">
              <div class="form-field">
                <label for="personInput">汇报人</label>
                <input class="form-control" id="personInput" name="person" list="peopleList" placeholder="输入姓名" required autocomplete="off" />
                <datalist id="peopleList">${members.map((member) => `<option value="${escapeHTML(member.person)}"></option>`).join("")}</datalist>
              </div>
              <div class="form-field">
                <label for="timezoneInput">所在时区</label>
                <select class="form-control" id="timezoneInput" name="timezone">
                  ${zones.map(([value, label]) => `<option value="${value}" ${value === "Asia/Shanghai" ? "selected" : ""}>${label}</option>`).join("")}
                </select>
              </div>
            </div>
            <div class="form-field">
              <label for="reportDate">汇报日期</label>
              <input class="form-control" id="reportDate" type="date" name="date" value="${escapeHTML(data.date)}" required />
            </div>
            <div class="form-field">
              <label for="yesterdayInput">昨日进展 <small>每行一条</small></label>
              <textarea class="form-textarea" id="yesterdayInput" name="yesterday" rows="3" placeholder="完成了什么？取得了哪些结果？"></textarea>
            </div>
            <div class="form-field">
              <label for="todayInput">今日计划 <small>每行一条</small></label>
              <textarea class="form-textarea" id="todayInput" name="today" rows="3" placeholder="今天准备推进什么？"></textarea>
            </div>
            <section class="blocker-section">
              <div class="blocker-section-head">
                <span>阻塞事项 <small>可选</small></span>
                <button class="add-blocker-btn" type="button" data-action="add-blocker">${icon("plus")}添加阻塞</button>
              </div>
              <div class="blocker-input-list">${renderBlockerInput()}</div>
            </section>
          </div>
          <footer class="drawer-foot">
            <span>重复内容将按人员与主题自动合并</span>
            <button class="btn btn-primary" type="submit" id="submitReportBtn">${icon("spark")}提交并生成</button>
          </footer>
        </form>
      </aside>
    </div>`;
}

function renderBlockerInput() {
  return `
    <div class="blocker-input">
      <input class="form-control full blocker-title" placeholder="阻塞事项，例如：接口字段待确认" aria-label="阻塞事项" />
      <input class="form-control blocker-owner" placeholder="负责人" aria-label="阻塞负责人" />
      <select class="form-control blocker-status" aria-label="处理状态">
        <option value="open">待处理</option>
        <option value="in_progress">处理中</option>
        <option value="resolved">已解除</option>
      </select>
      <input class="form-control full blocker-note" placeholder="补充说明（可选）" aria-label="阻塞说明" />
      <div class="blocker-input-actions">
        <button class="remove-blocker" type="button" data-action="remove-blocker">移除此项</button>
      </div>
    </div>`;
}

function summaryToText(summary) {
  if (!summary) return "";
  const lines = [summary.title, summary.intro, ""];
  for (const [index, section] of summary.sections.entries()) {
    lines.push(`[${String(index + 1).padStart(2, "0")}] ${section.topic}`);
    lines.push(section.summary);
    for (const point of section.points) {
      lines.push(`- ${point.text}`);
      lines.push(`  负责人：${(point.owners || []).join(" → ") || "待认领"}`);
      if (point.sources?.length) {
        lines.push(
          `  来源：${point.sources.map((source) => `${source.person} / ${timezoneLabel(source.timezone)} / ${source.date}`).join("；")}`,
        );
      }
      if (point.status) lines.push(`  状态：${statusLabel(point.status)}`);
      if (point.timeline?.length) {
        for (const event of point.timeline) {
          lines.push(
            `  时间线：${formatEventTime(event.at)} ${event.owner} ${statusLabel(event.status)}${event.note ? ` · ${event.note}` : ""}`,
          );
        }
      }
    }
    lines.push("");
  }
  return lines.join("\n").trim();
}

function splitLines(value) {
  return String(value || "")
    .split(/\n|；;/)
    .map((line) => line.trim().replace(/^[-•]\s*/, ""))
    .filter(Boolean);
}

function collectEditedSummary() {
  if (!state.summary) return null;
  const next = structuredClone(state.summary);
  for (const section of next.sections) {
    const card = document.querySelector(
      `[data-section-id="${CSS.escape(section.id)}"]`,
    );
    if (!card) continue;
    const sectionInput = card.querySelector('[data-role="section-summary"]');
    if (sectionInput) section.summary = sectionInput.value.trim();
    for (const point of section.points) {
      const row = card.querySelector(
        `[data-point-id="${CSS.escape(point.id)}"]`,
      );
      if (!row) continue;
      const textInput = row.querySelector('[data-role="point-text"]');
      const ownerInput = row.querySelector('[data-role="owner"]');
      if (textInput) point.text = textInput.value.trim();
      if (ownerInput) {
        const owner = ownerInput.value.trim();
        if (owner) {
          point.owners = [
            owner,
            ...(point.owners || []).filter((item) => item !== owner),
          ];
        }
      }
    }
  }
  return next;
}

async function generateSummary() {
  if (state.generating) return;
  state.generating = true;
  render();
  try {
    const summary = await api("/api/summaries/generate", {
      method: "POST",
      body: JSON.stringify({ date: state.date }),
    });
    const data = await api(
      `/api/bootstrap?date=${encodeURIComponent(state.date)}`,
    );
    state.bootstrap = data;
    state.summary = data.summary || summary;
    state.editMode = false;
    state.draftId = "";
    state.view = "summary";
    state.generating = false;
    render();
    toast(`摘要已更新，合并 ${state.summary?.mergedCount || 0} 条重复内容`);
  } catch (error) {
    state.generating = false;
    render();
    toast(error.message, true);
  }
}

async function persistEdits() {
  const next = collectEditedSummary();
  if (!next) return null;
  const updated = await api(`/api/summaries/${encodeURIComponent(next.id)}`, {
    method: "PUT",
    body: JSON.stringify(next),
  });
  state.summary = updated;
  state.editMode = false;
  return updated;
}

async function copyResult() {
  if (!state.summary) return;
  const current = state.editMode ? collectEditedSummary() : state.summary;
  if (current) state.summary = current;
  const text = summaryToText(current || state.summary);
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else {
      const area = document.createElement("textarea");
      area.value = text;
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      document.execCommand("copy");
      area.remove();
    }
    toast("摘要已复制到剪贴板");
  } catch {
    toast("复制失败，请手动选择文本", true);
  }
}

async function saveDraft() {
  if (!state.summary) return;
  try {
    let summary = state.summary;
    if (state.editMode) summary = await persistEdits();
    const draft = await api("/api/drafts", {
      method: "POST",
      body: JSON.stringify({
        draftId: state.draftId,
        title: summary.title,
        summary,
      }),
    });
    state.draftId = draft.id;
    const data = await api(
      `/api/bootstrap?date=${encodeURIComponent(state.date)}`,
    );
    state.bootstrap = data;
    state.summary = summary;
    render();
    toast("已保存到草稿箱");
  } catch (error) {
    toast(error.message, true);
  }
}

async function loadDraft(id) {
  try {
    const draft = await api(`/api/drafts/${encodeURIComponent(id)}`);
    const date = draft.summary?.date || state.date;
    const data = await api(`/api/bootstrap?date=${encodeURIComponent(date)}`);
    state.bootstrap = data;
    state.date = date;
    state.summary = draft.summary;
    state.draftId = draft.id;
    state.editMode = false;
    state.view = "summary";
    render();
    toast(`已打开草稿「${draft.title}」`);
  } catch (error) {
    toast(error.message, true);
  }
}

async function deleteDraft(id) {
  if (!window.confirm("确定删除这份草稿吗？")) return;
  try {
    await api(`/api/drafts/${encodeURIComponent(id)}`, { method: "DELETE" });
    if (state.draftId === id) state.draftId = "";
    const data = await api(
      `/api/bootstrap?date=${encodeURIComponent(state.date)}`,
    );
    state.bootstrap = data;
    if (!state.summary) state.summary = data.summary;
    render();
    toast("草稿已删除");
  } catch (error) {
    toast(error.message, true);
  }
}

document.addEventListener("click", async (event) => {
  const actionElement = event.target.closest("[data-action]");
  if (!actionElement) return;
  const action = actionElement.dataset.action;

  if (action === "backdrop") {
    if (event.target === actionElement) {
      state.drawerOpen = false;
      render();
    }
    return;
  }
  if (action === "nav") {
    state.view = actionElement.dataset.view || "summary";
    state.editMode = false;
    render();
    return;
  }
  if (action === "open-drawer") {
    state.drawerOpen = true;
    render();
    window.setTimeout(
      () => document.querySelector("#personInput")?.focus(),
      80,
    );
    return;
  }
  if (action === "close-drawer") {
    state.drawerOpen = false;
    render();
    return;
  }
  if (action === "add-blocker") {
    const list = document.querySelector(".blocker-input-list");
    if (list) {
      list.insertAdjacentHTML("beforeend", renderBlockerInput());
      list.lastElementChild?.querySelector(".blocker-title")?.focus();
    }
    return;
  }
  if (action === "remove-blocker") {
    actionElement.closest(".blocker-input")?.remove();
    return;
  }
  if (action === "generate") {
    await generateSummary();
    return;
  }
  if (action === "edit") {
    state.editMode = true;
    render();
    window.setTimeout(
      () => document.querySelector(".section-summary-edit")?.focus(),
      60,
    );
    return;
  }
  if (action === "cancel-edit") {
    state.editMode = false;
    render();
    return;
  }
  if (action === "save-edit") {
    try {
      await persistEdits();
      render();
      toast("摘要修改已保存");
    } catch (error) {
      toast(error.message, true);
    }
    return;
  }
  if (action === "copy") {
    await copyResult();
    return;
  }
  if (action === "save-draft") {
    await saveDraft();
    return;
  }
  if (action === "load-draft") {
    await loadDraft(actionElement.dataset.id);
    return;
  }
  if (action === "delete-draft") {
    await deleteDraft(actionElement.dataset.id);
  }
});

document.addEventListener("change", async (event) => {
  if (event.target.id !== "dateInput") return;
  const date = event.target.value;
  if (!date) return;
  state.date = date;
  state.summary = null;
  state.editMode = false;
  state.draftId = "";
  state.view = "summary";
  await loadBootstrap(date);
});

document.addEventListener("submit", async (event) => {
  if (event.target.id !== "submissionForm") return;
  event.preventDefault();
  if (state.submitting) return;
  const form = event.target;
  const button = form.querySelector("#submitReportBtn");
  const payload = {
    person: form.querySelector('[name="person"]').value.trim(),
    timezone: form.querySelector('[name="timezone"]').value,
    date: form.querySelector('[name="date"]').value,
    yesterday: splitLines(form.querySelector('[name="yesterday"]').value),
    today: splitLines(form.querySelector('[name="today"]').value),
    blockers: [...form.querySelectorAll(".blocker-input")]
      .map((row) => ({
        title: row.querySelector(".blocker-title").value.trim(),
        owner: row.querySelector(".blocker-owner").value.trim(),
        status: row.querySelector(".blocker-status").value,
        note: row.querySelector(".blocker-note").value.trim(),
      }))
      .filter((blocker) => blocker.title),
  };
  state.submitting = true;
  button.disabled = true;
  button.textContent = "正在提交…";
  try {
    await api("/api/submissions", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    state.drawerOpen = false;
    state.generating = true;
    state.date = payload.date;
    render();
    const summary = await api("/api/summaries/generate", {
      method: "POST",
      body: JSON.stringify({ date: payload.date }),
    });
    const data = await api(
      `/api/bootstrap?date=${encodeURIComponent(payload.date)}`,
    );
    state.bootstrap = data;
    state.summary = data.summary || summary;
    state.view = "summary";
    state.editMode = false;
    state.draftId = "";
    state.submitting = false;
    state.generating = false;
    render();
    toast(`汇报已提交，新合并 ${state.summary?.mergedCount || 0} 条重复内容`);
  } catch (error) {
    state.generating = false;
    state.submitting = false;
    if (document.body.contains(button)) {
      button.disabled = false;
      button.textContent = "提交并生成";
    } else {
      render();
    }
    toast(error.message, true);
  }
});

document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape") return;
  if (state.drawerOpen) {
    state.drawerOpen = false;
    render();
  } else if (state.editMode) {
    state.editMode = false;
    render();
  }
});

loadBootstrap("");
