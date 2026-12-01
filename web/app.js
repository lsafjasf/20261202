(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const app = {
    state: null,
    filter: "all",
    search: "",
    extraction: null,
    loading: true,
    busy: false,
    toastTimer: null,
  };

  const STATUS_LABELS = {
    active: "执行中",
    reopened: "待重议",
    superseded: "已废止",
    open: "待开始",
    in_progress: "进行中",
    blocked: "受阻",
    done: "已完成",
    cancelled: "已取消",
  };

  const HEALTH_LABELS = {
    on_track: "正常",
    due_soon: "临期",
    overdue: "逾期",
    done: "已完成",
    blocked: "受阻",
    superseded: "已废止",
    reopened: "待重议",
  };

  document.addEventListener("DOMContentLoaded", init);

  async function init() {
    bindEvents();
    renderLoading();
    await refreshState(true);
    window.setInterval(() => {
      if (document.visibilityState === "visible" && !$("#modal-root").firstElementChild) {
        refreshState(true);
      }
    }, 60000);
  }

  async function refreshState(quiet = false) {
    try {
      const state = await request("/api/state");
      app.state = normalizeState(state);
      app.loading = false;
      renderAll();
      if (!quiet) toast("工作区已载入");
    } catch (error) {
      app.loading = false;
      renderAll();
      toast(error.message || "无法载入工作区", true);
    }
  }

  function normalizeState(state) {
    state.decisions ||= [];
    state.actions ||= [];
    state.followUps ||= [];
    state.events ||= [];
    state.recalcs ||= [];
    state.derived ||= {};
    for (const decision of state.decisions) {
      decision.statusHistory ||= [];
    }
    for (const action of state.actions) {
      action.statusHistory ||= [];
      action.ownerHistory ||= [];
      action.evidence ||= [];
    }
    for (const task of state.followUps) {
      task.statusHistory ||= [];
    }
    return state;
  }

  async function request(path, options = {}) {
    const config = {
      method: options.method || "GET",
      headers: { Accept: "application/json" },
    };
    if (options.body !== undefined) {
      config.headers["Content-Type"] = "application/json";
      config.body = JSON.stringify(options.body);
    }
    const response = await fetch(path, config);
    const payload = await response.json().catch(() => ({ error: "响应格式错误" }));
    if (!response.ok) {
      throw new Error(payload.error || `请求失败（${response.status}）`);
    }
    return payload;
  }

  function renderLoading() {
    const list = $("#decision-list");
    list.innerHTML = '<div class="loading-card"></div><div class="loading-card"></div><div class="loading-card"></div>';
  }

  function renderAll() {
    if (!app.state) {
      renderLoading();
      return;
    }
    renderHeader();
    renderMetrics();
    renderRail();
    renderFilters();
    renderDecisions();
  }

  function renderHeader() {
    const state = app.state;
    $("#meeting-title").textContent = state.meeting?.title || "会议工作区";
    $("#revision-label").textContent = `REV ${state.revision}`;
    $("#updated-label").textContent = relativeTime(state.updatedAt);
    $("#today-label").textContent = new Intl.DateTimeFormat("zh-CN", {
      month: "long", day: "numeric", weekday: "short",
    }).format(new Date());
  }

  function renderMetrics() {
    const decisions = liveDecisions();
    const liveActions = app.state.actions.filter((item) => item.status !== "superseded");
    const attention = attentionNodes();
    $("#metric-decisions").textContent = decisions.length;
    $("#metric-decisions-note").textContent = `${decisions.filter((d) => d.status === "reopened").length} 项待重议`;
    $("#metric-actions").textContent = liveActions.filter((item) => item.status !== "done").length;
    $("#metric-actions-note").textContent = `共连接 ${app.state.followUps.length} 项后续任务`;
    $("#metric-attention").textContent = attention.length;
    $("#metric-attention-note").textContent = `${overdueNodes().length} 项已逾期`;
    $("#metric-events").textContent = app.state.events.length;
  }

  function renderRail() {
    const liveActions = app.state.actions.filter((item) => item.status !== "superseded");
    const done = liveActions.filter((item) => item.status === "done").length;
    const percent = liveActions.length ? Math.round((done / liveActions.length) * 100) : 0;
    const ring = $("#progress-ring");
    ring.style.setProperty("--progress", percent);
    $("#progress-value").textContent = `${percent}%`;
    $("#done-count").textContent = done;
    $("#overdue-count").textContent = overdueNodes().length;
    $("#progress-note").textContent = liveActions.length
      ? `${done} / ${liveActions.length} 项行动已落实，${attentionNodes().length} 个节点需要关注。`
      : "还没有可执行的行动项。";

    renderRecalc();
    renderAudit();
  }

  function renderRecalc() {
    const runs = app.state.recalcs;
    if (!runs.length) {
      $("#recalc-summary").innerHTML = '<span class="recalc-pulse"></span><span>尚无重算记录</span>';
      $("#recalc-nodes").innerHTML = "";
      return;
    }
    const latest = runs[runs.length - 1];
    const triggerLabels = {
      date_sweep: "日期扫描",
      evidence_added: "证据变更",
      owner_change: "负责人变更",
      rediscuss: "发起重议",
      decision_created: "新增决定",
      mock_import: "纪要导入",
      bootstrap: "初始建模",
    };
    $("#recalc-summary").innerHTML =
      `<span class="recalc-pulse"></span><span>${escapeHTML(triggerLabels[latest.trigger] || latest.trigger)} · 仅影响 ${latest.affected.length} 个节点</span>`;
    $("#recalc-nodes").innerHTML = latest.affected.slice(0, 6).map((id, index) =>
      `<span class="node-chip ${index < latest.seeds.length ? "affected" : ""}">${escapeHTML(id)}</span>`
    ).join("") + (latest.affected.length > 6
      ? `<span class="node-chip">+${latest.affected.length - 6}</span>` : "");
  }

  function renderAudit() {
    const events = app.state.events.slice(-6).reverse();
    $("#audit-count").textContent = app.state.events.length;
    if (!events.length) {
      $("#audit-list").innerHTML = '<div class="muted-empty">还没有状态变化</div>';
      return;
    }
    const warnKinds = new Set(["superseded", "owner_change", "rediscuss"]);
    const goodKinds = new Set(["evidence_added", "decision_created", "followup_created"]);
    $("#audit-list").innerHTML = events.map((event) => {
      const kind = warnKinds.has(event.kind) ? "warn" : goodKinds.has(event.kind) ? "good" : "";
      return `<div class="audit-item">
        <span class="audit-marker ${kind}"></span>
        <div class="audit-copy">
          <strong title="${escapeAttr(event.summary)}">${escapeHTML(event.summary)}</strong>
          <small>${relativeTime(event.at)} · ${escapeHTML(event.actor || "系统")} · REV ${event.revision || "—"}</small>
        </div>
      </div>`;
    }).join("");
  }

  function renderFilters() {
    const counts = {
      all: app.state.decisions.length,
      attention: app.state.decisions.filter((d) => decisionMatches(d, "attention")).length,
      overdue: app.state.decisions.filter((d) => decisionMatches(d, "overdue")).length,
      reopened: app.state.decisions.filter((d) => decisionMatches(d, "reopened")).length,
      superseded: app.state.decisions.filter((d) => decisionMatches(d, "superseded")).length,
    };
    for (const [filter, count] of Object.entries(counts)) {
      const element = $(`#tab-${filter}`);
      if (element) element.textContent = count;
    }
    $$(".filter-tab").forEach((tab) => {
      const active = tab.dataset.filter === app.filter;
      tab.classList.toggle("active", active);
      tab.setAttribute("aria-selected", String(active));
    });
  }

  function liveDecisions() {
    return app.state.decisions.filter((item) => item.status !== "superseded");
  }

  function actionForDecision(decision) {
    return app.state.actions.filter((action) => action.decisionId === decision.id);
  }

  function followUpsForDecision(decision) {
    return app.state.followUps.filter((task) => task.decisionId === decision.id);
  }

  function derived(id) {
    return app.state.derived[id] || {};
  }

  function nodeAttention(id) {
    return Boolean(derived(id).attention);
  }

  function actionAttention(action) {
    const view = derived(action.id);
    return view.attention || view.overdue || action.status === "blocked";
  }

  function overdueNodes() {
    return Object.values(app.state.derived).filter((node) => node.overdue);
  }

  function attentionNodes() {
    return Object.values(app.state.derived)
      .filter((node) => node.attention && node.health !== "superseded")
      .map((node) => node.nodeId);
  }

  function renderDecisions() {
    const list = $("#decision-list");
    const visible = app.state.decisions
      .filter((decision) => decisionMatches(decision, app.filter))
      .filter(matchesSearch)
      .sort((left, right) => {
        const priority = { reopened: 0, active: 1, superseded: 2 };
        const delta = (priority[left.status] ?? 3) - (priority[right.status] ?? 3);
        return delta || String(right.updatedAt).localeCompare(String(left.updatedAt));
      });

    $("#stream-count").textContent =
      `显示 ${visible.length} 项决定 · ${visible.reduce((sum, d) => sum + actionForDecision(d).length, 0)} 项行动`;
    $("#empty-state").hidden = visible.length > 0;
    list.hidden = visible.length === 0;
    list.innerHTML = visible.map(renderDecisionCard).join("");
  }

  function renderDecisionCard(decision) {
    const actions = actionForDecision(decision);
    const tasks = followUpsForDecision(decision);
    const attention = decisionHasAttention(decision);
    const done = actions.filter((action) => action.status === "done").length;
    const statusClass = decision.status === "reopened" ? "reopened" : decision.status === "superseded" ? "superseded" : "";
    const titleClass = decision.status === "superseded" ? "is-superseded" : "";
    const actionMarkup = actions.length
      ? actions.map(renderActionRow).join("")
      : '<div class="muted-empty" style="margin:8px 7px">该决定还没有行动项</div>';
    const taskMarkup = tasks.length ? `
      <div class="followups-wrap">
        <div class="followups-head"><span class="branch">↳</span> 后续任务 · ${tasks.length}</div>
        <div class="followup-list">${tasks.map(renderFollowUpChip).join("")}</div>
      </div>` : "";
    const supersededMarkup = decision.status === "superseded" ? `
      <div class="superseded-banner">
        <span aria-hidden="true">⊘</span>
        <span>已被 <b>${escapeHTML(decision.supersededBy || "新决定")}</b> 替代；未完成行动已自动停止推进。</span>
      </div>` : "";
    const quoteMarkup = decision.sourceQuote ? `
      <blockquote class="quote-line"><span>“</span><div>${escapeHTML(decision.sourceQuote)}</div></blockquote>` : "";

    return `<article class="decision-card ${decision.status === "superseded" ? "is-superseded" : ""} ${attention && decision.status !== "superseded" ? "is-attention" : ""}">
      <div class="decision-head">
        <div>
          <div class="decision-meta">
            <span class="id-tag">${escapeHTML(decision.id)}</span>
            <span class="status-pill ${statusClass}">${STATUS_LABELS[decision.status] || decision.status}</span>
            <span class="meeting-tag">${escapeHTML(decision.meeting || "会议记录")}</span>
          </div>
          <h2 class="decision-title ${titleClass}">${escapeHTML(decision.title)}</h2>
          <p class="decision-summary">${escapeHTML(decision.summary || "")}</p>
        </div>
        <div class="decision-owner">
          <span class="avatar avatar-small">${escapeHTML(initials(decision.owner))}</span>
          <div>
            <strong>${escapeHTML(decision.owner || "待指派")}</strong>
            <small>决定负责人</small>
          </div>
        </div>
      </div>
      ${quoteMarkup}
      <div class="actions-wrap">
        <div class="actions-label"><span>行动项</span><b>${done} / ${actions.length} 已落实</b></div>
        ${actionMarkup}
      </div>
      ${taskMarkup}
      ${supersededMarkup}
      <div class="card-footer">
        <span class="dependency-note"><i></i> ${actions.length + tasks.length} 个依赖节点 · ${escapeHTML(decision.id)}</span>
        <div class="card-footer-actions">
          <button class="mini-btn" type="button" data-action="detail-decision" data-decision-id="${escapeAttr(decision.id)}">查看链路</button>
          <button class="mini-btn" type="button" data-action="copy-id" data-copy="${escapeAttr(decision.id)}">复制编号</button>
        </div>
      </div>
    </article>`;
  }

  function renderActionRow(action) {
    const view = derived(action.id);
    const health = view.health || action.status;
    const overdue = Boolean(view.overdue);
    const statusClass = overdue ? "overdue"
      : action.status === "done" ? "done"
      : action.status === "superseded" ? "superseded"
      : action.status === "blocked" ? "blocked" : "";
    const icon = action.status === "done" ? "✓"
      : overdue ? "!"
      : action.status === "superseded" ? "×"
      : action.status === "blocked" ? "!"
      : "○";
    const due = dueInfo(action, view);
    const titleClass = action.status === "done" || action.status === "superseded" ? "is-done" : "";
    const ownerChanged = action.ownerHistory?.length
      ? `<span class="owner-changed">↺ 负责人已变更</span>` : "";
    const evidence = action.evidence?.length
      ? `<span>◫ ${action.evidence.length} 份证据</span>` : "";
    return `<div class="action-row ${overdue ? "is-overdue" : ""}">
      <span class="action-status ${statusClass}" title="${escapeAttr(HEALTH_LABELS[health] || health)}">${icon}</span>
      <div class="action-main">
        <span class="action-title ${titleClass}" title="${escapeAttr(action.title)}">${escapeHTML(action.title)}</span>
        <span class="action-sub">
          <span class="id-inline">${escapeHTML(action.id)}</span>
          ${evidence}
          ${ownerChanged}
          ${action.status === "superseded" ? "<span>已停止推进</span>" : ""}
        </span>
      </div>
      <span class="due-chip ${due.className}">${escapeHTML(due.label)}</span>
      <span class="action-people" title="负责人：${escapeAttr(action.owner)}">
        <span class="avatar avatar-mini">${escapeHTML(initials(action.owner))}</span>
        <span>${escapeHTML(action.owner || "待指派")}</span>
      </span>
      <div class="action-tools">
        <button class="mini-btn" type="button" data-action="evidence" data-action-id="${escapeAttr(action.id)}" title="补充完成证据">补证据</button>
        <button class="mini-btn" type="button" data-action="owner" data-action-id="${escapeAttr(action.id)}" title="变更负责人">换人</button>
        <button class="mini-btn" type="button" data-action="reopen" data-action-id="${escapeAttr(action.id)}" title="发起重新讨论">重议</button>
        <button class="mini-btn icon-only" type="button" data-action="action-detail" data-action-id="${escapeAttr(action.id)}" title="查看完整留痕">⋯</button>
      </div>
    </div>`;
  }

  function renderFollowUpChip(task) {
    const view = derived(task.id);
    const kind = view.overdue ? "overdue" : task.status === "done" ? "done" : "";
    const type = task.type === "rediscuss" ? "重议 · " : "";
    return `<button class="followup-chip ${kind}" type="button" data-action="task-detail" data-task-id="${escapeAttr(task.id)}">
      <i></i>
      <span>${escapeHTML(type + task.title)}</span>
      <span class="task-id">${escapeHTML(task.id)}</span>
      <span class="task-due">${escapeHTML(formatDay(task.dueDate))}</span>
    </button>`;
  }

  function dueInfo(action, view) {
    if (action.status === "done") return { label: "已完成", className: "done" };
    if (action.status === "superseded") return { label: "已停止", className: "" };
    if (!action.dueDate) return { label: "无截止日", className: "" };
    const days = view.daysToDue;
    if (typeof days === "number") {
      if (days < 0) return { label: `逾期 ${Math.abs(days)} 天`, className: "overdue" };
      if (days === 0) return { label: "今天截止", className: "soon" };
      if (days <= 3) return { label: `${formatDay(action.dueDate)} · 临期`, className: "soon" };
    }
    return { label: formatDay(action.dueDate), className: "" };
  }

  function decisionHasAttention(decision) {
    if (derived(decision.id).attention) return true;
    return actionForDecision(decision).some(actionAttention)
      || followUpsForDecision(decision).some((task) => nodeAttention(task.id));
  }

  function decisionMatches(decision, filter) {
    switch (filter) {
      case "attention":
        return decision.status !== "superseded" && decisionHasAttention(decision);
      case "overdue":
        return Object.values(app.state.derived).some((view) =>
          view.overdue && (view.nodeId === decision.id
            || actionForDecision(decision).some((a) => a.id === view.nodeId)
            || followUpsForDecision(decision).some((t) => t.id === view.nodeId)));
      case "reopened":
        return decision.status === "reopened";
      case "superseded":
        return decision.status === "superseded";
      default:
        return true;
    }
  }

  function matchesSearch(decision) {
    const query = app.search.trim().toLocaleLowerCase("zh-CN");
    if (!query) return true;
    const haystack = [
      decision.id, decision.title, decision.summary, decision.owner, decision.meeting,
      ...actionForDecision(decision).flatMap((action) => [action.id, action.title, action.owner]),
      ...followUpsForDecision(decision).flatMap((task) => [task.id, task.title, task.owner]),
    ].join(" ").toLocaleLowerCase("zh-CN");
    return haystack.includes(query);
  }

  function bindEvents() {
    document.addEventListener("click", handleClick);
    document.addEventListener("submit", handleSubmit);
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && $(".modal-layer")) closeModal();
    });
    $("#search-input").addEventListener("input", (event) => {
      app.search = event.target.value;
      renderDecisions();
    });
  }

  async function handleClick(event) {
    if (event.target.classList.contains("modal-scrim")) {
      closeModal();
      return;
    }
    const filter = event.target.closest("[data-filter]");
    if (filter) {
      app.filter = filter.dataset.filter;
      renderFilters();
      renderDecisions();
      return;
    }
    const trigger = event.target.closest("[data-action]");
    if (!trigger || trigger.disabled) return;
    const action = trigger.dataset.action;

    switch (action) {
      case "open-decision":
        openDecisionModal();
        break;
      case "open-mock":
        openMockModal();
        break;
      case "refresh":
        await refreshState();
        break;
      case "focus-audit":
        $(".audit-panel").scrollIntoView({ behavior: "smooth", block: "center" });
        break;
      case "show-calc":
        openCalcModal();
        break;
      case "close-modal":
        closeModal();
        break;
      case "evidence":
        openEvidenceModal(trigger.dataset.actionId);
        break;
      case "owner":
        openOwnerModal(trigger.dataset.actionId);
        break;
      case "reopen":
        openReopenModal(trigger.dataset.actionId);
        break;
      case "action-detail":
        openActionDetail(trigger.dataset.actionId);
        break;
      case "task-detail":
        openTaskDetail(trigger.dataset.taskId);
        break;
      case "detail-decision":
        openDecisionDetail(trigger.dataset.decisionId);
        break;
      case "copy-id":
        await copyText(trigger.dataset.copy);
        break;
      case "add-action-row":
        appendActionBuilderRow();
        break;
      case "remove-action-row":
        trigger.closest(".action-builder-row")?.remove();
        break;
      case "mock-parse":
        await parseMock(trigger);
        break;
      case "mock-import":
        await importMock(trigger);
        break;
      default:
        break;
    }
  }

  async function handleSubmit(event) {
    event.preventDefault();
    const form = event.target;
    if (form.dataset.form === "evidence") {
      const actionId = form.dataset.actionId;
      const data = new FormData(form);
      await submitMutation(`/api/actions/${encodeURIComponent(actionId)}/evidence`, {
        summary: data.get("summary"),
        link: data.get("link"),
        actor: data.get("actor") || "林岚",
        complete: data.get("complete") === "on",
      }, "完成证据已记录，受影响节点已重算");
    }
    if (form.dataset.form === "owner") {
      const actionId = form.dataset.actionId;
      const data = new FormData(form);
      await submitMutation(`/api/actions/${encodeURIComponent(actionId)}/owner`, {
        owner: data.get("owner"),
        note: data.get("note"),
        actor: data.get("actor") || "林岚",
      }, "负责人变更已留痕");
    }
    if (form.dataset.form === "reopen") {
      const actionId = form.dataset.actionId;
      const data = new FormData(form);
      await submitMutation(`/api/actions/${encodeURIComponent(actionId)}/reopen`, {
        reason: data.get("reason"),
        owner: data.get("owner"),
        dueDate: data.get("dueDate"),
      }, "已发起重新讨论并创建后续任务");
    }
    if (form.dataset.form === "decision") {
      const data = new FormData(form);
      const actions = $$(".action-builder-row", form).map((row) => ({
        title: $('[data-field="title"]', row)?.value.trim(),
        owner: $('[data-field="owner"]', row)?.value.trim(),
        dueDate: $('[data-field="dueDate"]', row)?.value,
      })).filter((item) => item.title);
      const body = {
        title: data.get("title"),
        summary: data.get("summary"),
        owner: data.get("owner"),
        meeting: data.get("meeting"),
        sourceQuote: data.get("sourceQuote"),
        actor: data.get("actor") || "林岚",
        supersedes: data.getAll("supersedes"),
        actions,
      };
      const created = await submitMutation("/api/decisions", body, "决定已创建，依赖图已增量更新");
      if (created) {
        app.filter = "all";
        app.search = "";
        $("#search-input").value = "";
        renderFilters();
        renderDecisions();
      }
    }
  }

  async function submitMutation(path, body, successMessage) {
    if (app.busy) return false;
    const form = $(".modal-card form");
    setFormBusy(form, true);
    try {
      const state = await request(path, { method: "POST", body });
      applyState(state);
      app.busy = false;
      closeModal();
      toast(successMessage);
      return true;
    } catch (error) {
      app.busy = false;
      showFormError(form, error.message || "操作失败");
      toast(error.message || "操作失败", true);
      setFormBusy(form, false);
      return false;
    }
  }

  function applyState(state) {
    app.state = normalizeState(state);
    renderAll();
  }

  function openEvidenceModal(actionId) {
    const action = findAction(actionId);
    if (!action) return;
    openModal({
      kicker: "COMPLETION EVIDENCE",
      title: "补充完成证据",
      description: `${action.id} · ${action.title}`,
      body: `<form data-form="evidence" data-action-id="${escapeAttr(action.id)}">
        <div class="form-grid">
          <div class="form-field full">
            <label for="evidence-summary">证据摘要</label>
            <textarea id="evidence-summary" name="summary" required placeholder="例如：灰度结果、评审记录、发布单号或数据截图说明"></textarea>
          </div>
          <div class="form-field full">
            <label for="evidence-link">证据链接 <span>可选</span></label>
            <input id="evidence-link" name="link" type="url" placeholder="https://…">
          </div>
          <div class="form-field">
            <label for="evidence-actor">操作人</label>
            <input id="evidence-actor" name="actor" value="林岚" autocomplete="off">
          </div>
          <div class="form-field">
            <label>同时完成行动</label>
            <label class="check-row">
              <input type="checkbox" name="complete" ${action.status === "done" ? "" : "checked"}>
              <span>标记为已完成<small>旧状态会保留在时间线中</small></span>
            </label>
          </div>
        </div>
        <div class="field-error"></div>
        <div class="form-note"><strong>IMPACT</strong><span>只重算该行动、所属决定及其后续任务；其他决定不受影响。</span></div>
        <div class="form-actions">
          <button class="btn btn-ghost" type="button" data-action="close-modal">取消</button>
          <button class="btn btn-primary" type="submit">记录证据</button>
        </div>
      </form>`,
    });
  }

  function openOwnerModal(actionId) {
    const action = findAction(actionId);
    if (!action) return;
    openModal({
      kicker: "OWNER TRANSFER",
      title: "变更负责人",
      description: `${action.id} · 当前负责人 ${action.owner}`,
      body: `<form data-form="owner" data-action-id="${escapeAttr(action.id)}">
        <div class="form-grid">
          <div class="form-field">
            <label for="owner-name">新负责人</label>
            <input id="owner-name" name="owner" required autocomplete="off" placeholder="输入姓名">
          </div>
          <div class="form-field">
            <label for="owner-actor">操作人</label>
            <input id="owner-actor" name="actor" value="林岚" autocomplete="off">
          </div>
          <div class="form-field full">
            <label for="owner-note">变更说明 <span>可选</span></label>
            <textarea id="owner-note" name="note" placeholder="例如：原负责人转岗，由新同学接手指标口径"></textarea>
          </div>
        </div>
        <div class="field-error"></div>
        <div class="form-note"><strong>HISTORY</strong><span>原负责人、变更时间与操作人会永久保存在行动项留痕中。</span></div>
        <div class="form-actions">
          <button class="btn btn-ghost" type="button" data-action="close-modal">取消</button>
          <button class="btn btn-primary" type="submit">确认变更</button>
        </div>
      </form>`,
    });
  }

  function openReopenModal(actionId) {
    const action = findAction(actionId);
    if (!action) return;
    const decision = findDecision(action.decisionId);
    const defaultDue = new Date();
    defaultDue.setDate(defaultDue.getDate() + 3);
    openModal({
      kicker: "REOPEN DECISION",
      title: "发起重新讨论",
      description: `${decision?.id || "决定"} · 完成状态与证据都会保留`,
      body: `<form data-form="reopen" data-action-id="${escapeAttr(action.id)}">
        <div class="form-grid">
          <div class="form-field full">
            <label for="reopen-reason">重新讨论的原因</label>
            <textarea id="reopen-reason" name="reason" required placeholder="说明什么新信息让原决定需要重新评估"></textarea>
          </div>
          <div class="form-field">
            <label for="reopen-owner">讨论负责人</label>
            <input id="reopen-owner" name="owner" value="${escapeAttr(action.owner || "林岚")}" autocomplete="off">
          </div>
          <div class="form-field">
            <label for="reopen-due">讨论截止</label>
            <input id="reopen-due" name="dueDate" type="date" value="${localISODate(defaultDue)}">
          </div>
        </div>
        <div class="field-error"></div>
        <div class="form-note"><strong>TRACE</strong><span>会新建后续任务并保留行动项已完成的历史，不覆盖原结论或证据。</span></div>
        <div class="form-actions">
          <button class="btn btn-ghost" type="button" data-action="close-modal">取消</button>
          <button class="btn btn-primary" type="submit">发起重议</button>
        </div>
      </form>`,
    });
  }

  function openDecisionModal() {
    const live = app.state.decisions.filter((decision) => decision.status !== "superseded");
    const today = new Date();
    const due = new Date();
    due.setDate(due.getDate() + 7);
    openModal({
      wide: true,
      kicker: "NEW DECISION",
      title: "记录新的会议决定",
      description: "决定与行动项使用稳定编号绑定，后续变化只影响这个分支。",
      body: `<form data-form="decision">
        <div class="form-grid">
          <div class="form-field full">
            <label for="decision-title">决定标题</label>
            <input id="decision-title" name="title" required autocomplete="off" placeholder="一句话说清楚最终决定了什么">
          </div>
          <div class="form-field full">
            <label for="decision-summary">执行口径</label>
            <textarea id="decision-summary" name="summary" placeholder="范围、边界、验收方式或明确不做什么"></textarea>
          </div>
          <div class="form-field">
            <label for="decision-owner">决定负责人</label>
            <input id="decision-owner" name="owner" value="林岚" autocomplete="off">
          </div>
          <div class="form-field">
            <label for="decision-meeting">会议 / 场景</label>
            <input id="decision-meeting" name="meeting" value="${escapeAttr(localISODate(today))} · 即时决策" autocomplete="off">
          </div>
          <div class="form-field full">
            <label for="decision-quote">现场原话 <span>可选</span></label>
            <input id="decision-quote" name="sourceQuote" autocomplete="off" placeholder="保留决定的来源语境">
          </div>
        </div>
        <div class="action-builder">
          <div class="builder-head">
            <strong>行动项</strong>
            <button type="button" data-action="add-action-row">＋ 添加一行</button>
          </div>
          <div class="action-builder-rows">
            ${actionBuilderRow("行动项标题", "负责人", localISODate(due))}
          </div>
        </div>
        <div class="action-builder" style="margin-top:9px">
          <div class="builder-head"><strong>废止旧决定 <span style="color:var(--muted);font-weight:400">可选</span></strong></div>
          <div class="supersede-picker">
            ${live.length ? live.map((decision) => `<label class="supersede-option">
              <input type="checkbox" name="supersedes" value="${escapeAttr(decision.id)}">
              <span><b style="font-family:var(--mono);font-size:8px;color:var(--muted)">${escapeHTML(decision.id)}</b> ${escapeHTML(decision.title)}</span>
            </label>`).join("") : '<span class="muted-empty">当前没有可废止的有效决定</span>'}
          </div>
        </div>
        <input type="hidden" name="actor" value="林岚">
        <div class="field-error"></div>
        <div class="form-note"><strong>RECALC</strong><span>创建后仅重算新决定、被废止分支及其行动/后续任务；其他分支保持原版本。</span></div>
        <div class="form-actions">
          <button class="btn btn-ghost" type="button" data-action="close-modal">取消</button>
          <button class="btn btn-primary" type="submit">创建并连接</button>
        </div>
      </form>`,
    });
  }

  function appendActionBuilderRow() {
    const rows = $(".action-builder-rows");
    if (!rows) return;
    const due = new Date();
    due.setDate(due.getDate() + 7);
    rows.insertAdjacentHTML("beforeend", actionBuilderRow("行动项标题", "负责人", localISODate(due)));
    const last = rows.lastElementChild;
    $('[data-field="title"]', last)?.focus();
  }

  function actionBuilderRow(titlePlaceholder, ownerPlaceholder, dueValue) {
    return `<div class="action-builder-row">
      <input data-field="title" placeholder="${escapeAttr(titlePlaceholder)}" autocomplete="off">
      <input data-field="owner" placeholder="${escapeAttr(ownerPlaceholder)}" value="林岚" autocomplete="off">
      <input data-field="dueDate" type="date" value="${escapeAttr(dueValue)}">
      <button class="builder-remove" type="button" data-action="remove-action-row" aria-label="移除行动项">×</button>
    </div>`;
  }

  function openMockModal() {
    app.extraction = null;
    const sample = [
      "决定：支付失败页增加人工客服入口，首轮覆盖企业版订单",
      "行动：完成客服入口灰度发布｜负责人：江屿｜截止：2026-12-05",
      "行动：补齐支付失败原因埋点｜负责人：陈墨｜截止：2026-12-08",
      "决定：邀请奖励切换为阶梯返现，设置单账号月上限",
      "行动：配置阶梯返利规则与限额｜负责人：苏禾｜截止：2026-12-12",
      "跟进：与财务复核审批 SLA｜负责人：罗晴｜截止：2026-12-04",
    ].join("\n");
    openModal({
      wide: true,
      kicker: "LOCAL MODEL MOCK",
      title: "整理会议纪要",
      description: "本地规则 Mock，不发起任何外部请求；确认后再写入追踪工作区。",
      body: `<div class="mock-grid">
        <div class="mock-input-area">
          <div class="form-field">
            <label for="mock-transcript">会议纪要</label>
            <textarea id="mock-transcript">${escapeHTML(sample)}</textarea>
          </div>
          <div class="form-note"><strong>MOCK</strong><span>支持“决定：”“行动：”“跟进：”行，以及负责人、截止日期字段。</span></div>
        </div>
        <div>
          <div class="mock-preview" id="mock-preview">
            <div class="mock-preview-empty">点击“本地解析”<br>查看决定与行动建议</div>
          </div>
        </div>
      </div>
      <div class="mock-actions">
        <button class="btn btn-ghost" type="button" data-action="close-modal">取消</button>
        <button class="btn btn-quiet" type="button" data-action="mock-parse">本地解析</button>
        <button class="btn btn-primary" type="button" data-action="mock-import" disabled>导入追踪</button>
      </div>`,
    });
  }

  async function parseMock(button) {
    const textarea = $("#mock-transcript");
    if (!textarea?.value.trim()) {
      toast("请先输入会议纪要", true);
      return;
    }
    button.disabled = true;
    button.textContent = "解析中…";
    try {
      app.extraction = await request("/api/mock/extract", {
        method: "POST",
        body: { transcript: textarea.value },
      });
      renderMockPreview();
      const importButton = $('[data-action="mock-import"]');
      if (importButton) importButton.disabled = false;
    } catch (error) {
      toast(error.message || "解析失败", true);
    } finally {
      button.disabled = false;
      button.textContent = "本地解析";
    }
  }

  function renderMockPreview() {
    const preview = $("#mock-preview");
    if (!preview || !app.extraction) return;
    const data = app.extraction;
    preview.innerHTML = `
      <span class="model-badge">✦ ${escapeHTML(data.model)}</span>
      <p class="preview-summary">${escapeHTML(data.summary)}</p>
      ${data.decisions.map((decision) => `<div class="preview-decision">
        <strong>${escapeHTML(decision.title)}</strong>
        <small>${escapeHTML(decision.summary || "由会议纪要自动整理")}</small>
        <ul class="preview-actions">
          ${(decision.actions || []).map((action) => `<li>${escapeHTML(action.title)} <b>· ${escapeHTML(action.owner)} · ${escapeHTML(formatDay(action.dueDate))}</b></li>`).join("")}
        </ul>
      </div>`).join("")}`;
  }

  async function importMock(button) {
    if (!app.extraction || app.busy) return;
    button.disabled = true;
    button.textContent = "导入中…";
    try {
      const state = await request("/api/import", {
        method: "POST",
        body: { decisions: app.extraction.decisions, actor: "林岚" },
      });
      applyState(state);
      closeModal();
      toast("Mock 解析结果已写入追踪工作区");
    } catch (error) {
      toast(error.message || "导入失败", true);
      button.disabled = false;
      button.textContent = "导入追踪";
    }
  }

  function openActionDetail(actionId) {
    const action = findAction(actionId);
    if (!action) return;
    const decision = findDecision(action.decisionId);
    const view = derived(action.id);
    const statusEvents = action.statusHistory?.length
      ? action.statusHistory.map((change) => ({
        title: `${STATUS_LABELS[change.from] || change.from} → ${STATUS_LABELS[change.to] || change.to}`,
        detail: change.reason,
        at: change.at,
        actor: change.actor,
        kind: change.to === "done" ? "good" : change.to === "superseded" ? "warn" : "",
      }))
      : [{ title: `初始状态：${STATUS_LABELS[action.status] || action.status}`, detail: "尚无后续状态变化", at: action.createdAt, actor: "系统", kind: "" }];
    const ownerEvents = (action.ownerHistory || []).map((change) => ({
      title: `${change.from} → ${change.to}`,
      detail: change.note || "负责人发生变更",
      at: change.at,
      actor: change.actor,
      kind: "warn",
    }));
    const evidenceMarkup = action.evidence?.length
      ? action.evidence.slice().reverse().map((item) => `<div class="evidence-box">
        <strong>${escapeHTML(item.summary)}</strong>
        <small>${escapeHTML(item.addedBy)} · ${formatDateTime(item.at)}</small>
        ${item.link ? `<a href="${escapeAttr(safeHref(item.link))}" target="_blank" rel="noreferrer">查看证据链接 ↗</a>` : ""}
      </div>`).join("")
      : '<div class="muted-empty">还没有完成证据</div>';

    openModal({
      detail: true,
      kicker: "ACTION TRACE",
      title: action.title,
      description: `${action.id} · ${decision?.id || action.decisionId} · 负责人 ${action.owner}`,
      body: `<div class="decision-meta">
        <span class="detail-id">${escapeHTML(action.id)}</span>
        <span class="status-pill ${view.overdue ? "reopened" : ""}">${HEALTH_LABELS[view.health] || action.status}</span>
        <span class="meeting-tag">截止 ${escapeHTML(action.dueDate)}</span>
      </div>
      <section class="detail-section">
        <h4>完成证据 · ${action.evidence?.length || 0}</h4>
        ${evidenceMarkup}
      </section>
      <section class="detail-section">
        <h4>状态变化</h4>
        ${renderTimeline(statusEvents)}
      </section>
      <section class="detail-section">
        <h4>负责人变化</h4>
        ${ownerEvents.length ? renderTimeline(ownerEvents) : '<div class="muted-empty">负责人没有变化</div>'}
      </section>
      <div class="form-actions">
        <button class="btn btn-ghost" type="button" data-action="close-modal">关闭</button>
        <button class="btn btn-quiet" type="button" data-action="owner" data-action-id="${escapeAttr(action.id)}">变更负责人</button>
        <button class="btn btn-primary" type="button" data-action="evidence" data-action-id="${escapeAttr(action.id)}">补充证据</button>
      </div>`,
    });
  }

  function openTaskDetail(taskId) {
    const task = findTask(taskId);
    if (!task) return;
    const action = findAction(task.actionId);
    const decision = findDecision(task.decisionId);
    const view = derived(task.id);
    const changes = (task.statusHistory || []).map((change) => ({
      title: `${STATUS_LABELS[change.from] || change.from} → ${STATUS_LABELS[change.to] || change.to}`,
      detail: change.reason,
      at: change.at,
      actor: change.actor,
      kind: change.to === "done" ? "good" : change.to === "superseded" ? "warn" : "",
    }));
    openModal({
      detail: true,
      kicker: "FOLLOW-UP TRACE",
      title: task.title,
      description: `${task.id} · 来自 ${task.actionId} · ${decision?.title || task.decisionId}`,
      body: `<div class="decision-meta">
        <span class="detail-id">${escapeHTML(task.id)}</span>
        <span class="status-pill ${view.overdue ? "reopened" : ""}">${HEALTH_LABELS[view.health] || task.status}</span>
        <span class="meeting-tag">${task.type === "rediscuss" ? "重新讨论任务" : "后续任务"}</span>
      </div>
      <section class="detail-section">
        <h4>任务信息</h4>
        <div class="evidence-box">
          <strong>负责人 ${escapeHTML(task.owner)} · 截止 ${escapeHTML(task.dueDate)}</strong>
          <small>上游行动：${escapeHTML(action?.title || task.actionId)}</small>
        </div>
      </section>
      <section class="detail-section">
        <h4>状态变化</h4>
        ${changes.length ? renderTimeline(changes) : '<div class="muted-empty">任务仍保持初始状态</div>'}
      </section>
      <div class="form-actions">
        <button class="btn btn-primary" type="button" data-action="close-modal">关闭</button>
      </div>`,
    });
  }

  function openDecisionDetail(decisionId) {
    const decision = findDecision(decisionId);
    if (!decision) return;
    const actions = actionForDecision(decision);
    const tasks = followUpsForDecision(decision);
    const changes = (decision.statusHistory || []).map((change) => ({
      title: `${STATUS_LABELS[change.from] || change.from} → ${STATUS_LABELS[change.to] || change.to}`,
      detail: change.reason,
      at: change.at,
      actor: change.actor,
      kind: change.to === "superseded" ? "warn" : "",
    }));
    const nodeRows = [
      ...actions.map((action) => `<div class="evidence-box">
        <strong>${escapeHTML(action.title)}</strong>
        <small>${escapeHTML(action.id)} · ${STATUS_LABELS[action.status] || action.status} · ${escapeHTML(action.owner)}</small>
      </div>`),
      ...tasks.map((task) => `<div class="evidence-box">
        <strong>${escapeHTML(task.title)}</strong>
        <small>${escapeHTML(task.id)} · 后续任务 · ${STATUS_LABELS[task.status] || task.status}</small>
      </div>`),
    ];
    openModal({
      detail: true,
      kicker: "DECISION DEPENDENCY",
      title: decision.title,
      description: `${decision.id} · ${decision.meeting || "会议记录"} · 负责人 ${decision.owner}`,
      body: `<div class="decision-meta">
        <span class="detail-id">${escapeHTML(decision.id)}</span>
        <span class="status-pill ${decision.status === "reopened" ? "reopened" : decision.status === "superseded" ? "superseded" : ""}">${STATUS_LABELS[decision.status] || decision.status}</span>
        ${decision.supersededBy ? `<span class="meeting-tag">被 ${escapeHTML(decision.supersededBy)} 替代</span>` : ""}
      </div>
      <section class="detail-section">
        <h4>依赖节点 · ${actions.length + tasks.length}</h4>
        ${nodeRows.length ? nodeRows.join("") : '<div class="muted-empty">还没有行动项或后续任务</div>'}
      </section>
      <section class="detail-section">
        <h4>决定状态变化</h4>
        ${changes.length ? renderTimeline(changes) : '<div class="muted-empty">决定仍保持初始状态</div>'}
      </section>
      <div class="form-actions">
        <button class="btn btn-primary" type="button" data-action="close-modal">关闭</button>
      </div>`,
    });
  }

  function openCalcModal() {
    const runs = app.state.recalcs.slice().reverse();
    const triggerLabels = {
      date_sweep: "日期扫描", evidence_added: "补充证据", owner_change: "负责人变更",
      rediscuss: "发起重议", decision_created: "新增决定", mock_import: "Mock 纪要导入", bootstrap: "初始建模",
    };
    openModal({
      detail: true,
      kicker: "INCREMENTAL RECALC",
      title: "增量重算记录",
      description: "每次变更只闭包受影响节点；未关联的决定不会进入重算范围。",
      body: `<div class="calc-list">${runs.length ? runs.map((run) => `<div class="calc-item">
        <div class="calc-top">
          <strong>${escapeHTML(triggerLabels[run.trigger] || run.trigger)} · REV ${run.revision}</strong>
          <small>${formatDateTime(run.at)}</small>
        </div>
        <p>${escapeHTML(run.reason || "")} · ${run.affected.length} 个节点 · ${run.durationMs ?? 0}ms</p>
        <div class="calc-nodes">${run.affected.map((id) => `<span>${escapeHTML(id)}</span>`).join("")}</div>
      </div>`).join("") : '<div class="muted-empty">尚无重算记录</div>'}</div>
      <div class="form-actions"><button class="btn btn-primary" type="button" data-action="close-modal">关闭</button></div>`,
    });
  }

  function renderTimeline(items) {
    return `<div class="timeline">${items.map((item) => `<div class="timeline-item ${item.kind || ""}">
      <strong>${escapeHTML(item.title)}</strong>
      <p>${escapeHTML(item.detail || "")}</p>
      <small>${formatDateTime(item.at)} · ${escapeHTML(item.actor || "系统")}</small>
    </div>`).join("")}</div>`;
  }

  function openModal({ kicker, title, description, body, wide = false, detail = false }) {
    const root = $("#modal-root");
    root.innerHTML = `<div class="modal-layer">
      <button class="modal-scrim" type="button" data-action="close-modal" aria-label="关闭弹窗"></button>
      <div class="modal-card ${wide ? "wide" : ""} ${detail ? "detail" : ""}" role="dialog" aria-modal="true" aria-labelledby="modal-title">
        <div class="modal-head">
          <div>
            <span class="modal-kicker">${escapeHTML(kicker || "")}</span>
            <h2 id="modal-title">${escapeHTML(title || "")}</h2>
            ${description ? `<p>${escapeHTML(description)}</p>` : ""}
          </div>
          <button class="modal-close" type="button" data-action="close-modal" aria-label="关闭">×</button>
        </div>
        ${body}
      </div>
    </div>`;
    document.body.style.overflow = "hidden";
    requestAnimationFrame(() => {
      const focusable = $("input:not([type=hidden]):not([disabled]), textarea:not([disabled]), .modal-close", root);
      focusable?.focus();
    });
  }

  function closeModal() {
    $("#modal-root").innerHTML = "";
    document.body.style.overflow = "";
  }

  function setFormBusy(form, busy) {
    app.busy = busy;
    if (!form) return;
    const submit = $('button[type="submit"]', form);
    if (submit) {
      submit.disabled = busy;
      if (!busy && submit.dataset.label) submit.textContent = submit.dataset.label;
      if (busy) {
        submit.dataset.label = submit.textContent;
        submit.textContent = "处理中…";
      }
    }
  }

  function showFormError(form, message) {
    const target = form?.querySelector(".field-error");
    if (target) target.textContent = message;
  }

  function toast(message, error = false) {
    const element = $("#toast");
    element.textContent = message;
    element.classList.toggle("error", error);
    element.classList.add("visible");
    window.clearTimeout(app.toastTimer);
    app.toastTimer = window.setTimeout(() => element.classList.remove("visible"), 3300);
  }

  async function copyText(value) {
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
      toast(`已复制 ${value}`);
    } catch {
      toast("浏览器未允许剪贴板访问", true);
    }
  }

  function findAction(id) {
    return app.state?.actions.find((action) => action.id === id);
  }

  function findTask(id) {
    return app.state?.followUps.find((task) => task.id === id);
  }

  function findDecision(id) {
    return app.state?.decisions.find((decision) => decision.id === id);
  }

  function initials(name) {
    const value = String(name || "待").trim();
    return Array.from(value)[0] || "待";
  }

  function formatDay(value) {
    if (!value) return "—";
    const date = new Date(`${value}T00:00:00`);
    if (Number.isNaN(date.getTime())) return value;
    return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit" })
      .format(date).replace("/", ".");
  }

  function formatDateTime(value) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return String(value);
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
    }).format(date);
  }

  function relativeTime(value) {
    if (!value) return "刚刚";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "刚刚";
    const delta = Math.floor((Date.now() - date.getTime()) / 1000);
    if (delta < 45) return "刚刚";
    if (delta < 3600) return `${Math.floor(delta / 60)} 分钟前`;
    if (delta < 86400) return `${Math.floor(delta / 3600)} 小时前`;
    if (delta < 604800) return `${Math.floor(delta / 86400)} 天前`;
    return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit" }).format(date);
  }

  function localISODate(date) {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, "0");
    const day = String(date.getDate()).padStart(2, "0");
    return `${year}-${month}-${day}`;
  }

  function escapeHTML(value) {
    return String(value ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function escapeAttr(value) {
    return escapeHTML(value);
  }

  function safeHref(value) {
    try {
      const url = new URL(value, window.location.origin);
      return url.protocol === "http:" || url.protocol === "https:" ? url.href : "#";
    } catch {
      return "#";
    }
  }
})();
