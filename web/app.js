(() => {
  "use strict";

  const CATEGORY_COLORS = {
    spelling: "var(--coral)",
    punctuation: "var(--amber)",
    repeat: "var(--violet)",
    consistency: "var(--teal)",
  };

  const SEVERITY_LABELS = {
    critical: "高风险",
    warning: "中风险",
    info: "提示",
  };

  const STATUS_LABELS = {
    open: "待处理",
    accepted: "已接受",
    ignored: "已忽略",
  };

  const HISTORY_LABELS = {
    merged: "规则合并",
    accept: "接受建议",
    ignore: "忽略问题",
    reopen: "重新打开",
    note: "添加备注",
    archived: "移入归档",
  };

  const state = {
    report: null,
    filter: { category: "all", severity: "all", status: "all" },
    expanded: new Set(),
    noteOpen: new Set(),
    busy: false,
    dirty: false,
    toastTimer: null,
  };

  const els = {
    docTitle: document.getElementById("docTitle"),
    editor: document.getElementById("editor"),
    docMeta: document.getElementById("docMeta"),
    docStats: document.getElementById("docStats"),
    syncState: document.getElementById("syncState"),
    modelName: document.getElementById("modelName"),
    runMeta: document.getElementById("runMeta"),
    criticalCount: document.getElementById("criticalCount"),
    openCount: document.getElementById("openCount"),
    acceptedCount: document.getElementById("acceptedCount"),
    ignoredCount: document.getElementById("ignoredCount"),
    totalBadge: document.getElementById("totalBadge"),
    categoryFilters: document.getElementById("categoryFilters"),
    severityFilter: document.getElementById("severityFilter"),
    statusFilter: document.getElementById("statusFilter"),
    issueList: document.getElementById("issueList"),
    emptyState: document.getElementById("emptyState"),
    emptyTitle: document.getElementById("emptyTitle"),
    emptyCopy: document.getElementById("emptyCopy"),
    clearFiltersBtn: document.getElementById("clearFiltersBtn"),
    summaryGrid: document.getElementById("summaryGrid"),
    checkBtn: document.getElementById("checkBtn"),
    saveBtn: document.getElementById("saveBtn"),
    resetBtn: document.getElementById("resetBtn"),
    toast: document.getElementById("toast"),
    locatorGlow: document.getElementById("locatorGlow"),
  };

  init();

  function init() {
    bindEvents();
    updateDocStats();
    loadState();
  }

  async function loadState() {
    try {
      const report = await request("/api/state");
      renderReport(report, { syncEditor: true });
    } catch (error) {
      showToast(error.message || "载入失败", true);
      setSyncState("载入失败", true);
    }
  }

  async function request(url, options = {}) {
    const response = await fetch(url, {
      headers: { "Content-Type": "application/json" },
      ...options,
    });
    let payload = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    if (!response.ok) {
      throw new Error((payload && payload.error) || `请求失败（${response.status}）`);
    }
    return payload;
  }

  function bindEvents() {
    els.checkBtn.addEventListener("click", runCheck);
    els.saveBtn.addEventListener("click", saveDocument);
    els.resetBtn.addEventListener("click", resetDemo);
    els.editor.addEventListener("input", onEditorInput);
    els.docTitle.addEventListener("input", onEditorInput);

    els.categoryFilters.addEventListener("click", (event) => {
      const button = event.target.closest("[data-category]");
      if (!button) return;
      state.filter.category = button.dataset.category;
      renderIssueArea();
    });

    els.severityFilter.addEventListener("change", () => {
      state.filter.severity = els.severityFilter.value;
      renderIssueArea();
    });

    els.statusFilter.addEventListener("change", () => {
      state.filter.status = els.statusFilter.value;
      renderIssueArea();
    });

    els.summaryGrid.addEventListener("click", (event) => {
      const card = event.target.closest("[data-severity], [data-status]");
      if (!card) return;
      if (card.dataset.severity) {
        state.filter.severity =
          state.filter.severity === card.dataset.severity ? "all" : card.dataset.severity;
      }
      if (card.dataset.status) {
        state.filter.status =
          state.filter.status === card.dataset.status ? "all" : card.dataset.status;
      }
      renderIssueArea();
    });

    els.clearFiltersBtn.addEventListener("click", () => {
      state.filter = { category: "all", severity: "all", status: "all" };
      renderIssueArea();
    });

    document.addEventListener("keydown", (event) => {
      if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
        event.preventDefault();
        runCheck();
      }
    });
  }

  function renderReport(report, options = {}) {
    state.report = report;
    const documentData = report.document;

    if (options.syncEditor) {
      els.docTitle.value = documentData.title;
      els.editor.value = documentData.text;
      state.dirty = false;
    }

    els.modelName.textContent = `${report.model.name} · ${report.model.version}`;
    els.docMeta.textContent = `${documentData.author} · 第 ${documentData.version} 版 · ${formatDate(documentData.updatedAt)}`;
    updateDocStats();
    setSyncState(state.dirty ? "有未校对修改" : "已同步", state.dirty);

    els.criticalCount.textContent = report.stats.critical;
    els.openCount.textContent = report.stats.open;
    els.acceptedCount.textContent = report.stats.accepted;
    els.ignoredCount.textContent = report.stats.ignored;

    renderRunMeta(report);
    renderCategoryFilters(report);
    els.severityFilter.value = state.filter.severity;
    els.statusFilter.value = state.filter.status;
    renderIssueArea();
  }

  function renderRunMeta(report) {
    if (!report.checkRun) {
      els.runMeta.textContent = "尚未运行校对";
      return;
    }
    const run = report.checkRun;
    els.runMeta.innerHTML = [
      `本地 mock <b>${escapeHTML(run.model)}</b>`,
      `${run.ruleCount} 条规则 · ${run.rawFindingCount} 条命中`,
      `合并为 <b>${run.mergedIssueCount}</b> 个问题 · ${run.durationMs} ms`,
      formatDate(run.finishedAt),
    ]
      .map((line) => `<div>${line}</div>`)
      .join("");
  }

  function renderCategoryFilters(report) {
    const fragments = [];
    fragments.push(categoryChip("all", "全部", report.stats.total, "var(--ink-soft)"));
    for (const category of report.categories) {
      const count = report.stats.byCategory[category.id] || 0;
      fragments.push(
        categoryChip(category.id, category.label, count, CATEGORY_COLORS[category.id] || "var(--muted)")
      );
    }
    els.categoryFilters.innerHTML = fragments.join("");
  }

  function categoryChip(id, label, count, color) {
    const active = state.filter.category === id ? " active" : "";
    const title = id === "all" ? "全部问题" : `含「${label}」规则的问题数`;
    return `<button class="category-chip${active}" type="button" data-category="${escapeAttr(id)}" aria-pressed="${active ? "true" : "false"}" title="${escapeAttr(title)}">
      <span class="chip-dot" style="background:${escapeAttr(color)}"></span>
      <span>${escapeHTML(label)}</span>
      <span class="chip-count">${count}</span>
    </button>`;
  }

  function renderIssueArea() {
    if (!state.report) return;
    els.categoryFilters.querySelectorAll("[data-category]").forEach((button) => {
      const active = button.dataset.category === state.filter.category;
      button.classList.toggle("active", active);
      button.setAttribute("aria-pressed", active ? "true" : "false");
    });
    els.severityFilter.value = state.filter.severity;
    els.statusFilter.value = state.filter.status;
    els.summaryGrid.querySelectorAll(".summary-card").forEach((card) => {
      const active =
        (card.dataset.severity && card.dataset.severity === state.filter.severity) ||
        (card.dataset.status && card.dataset.status === state.filter.status);
      card.classList.toggle("active", Boolean(active));
    });
    renderIssues();
  }

  function filteredIssues() {
    return state.report.issues.filter((issue) => {
      const categories = issue.categories && issue.categories.length ? issue.categories : [issue.category];
      if (state.filter.category !== "all" && !categories.includes(state.filter.category)) return false;
      if (state.filter.severity !== "all" && issue.severity !== state.filter.severity) return false;
      if (state.filter.status !== "all" && issue.status !== state.filter.status) return false;
      return true;
    });
  }

  function renderIssues() {
    const filtered = filteredIssues();
    const total = state.report.issues.length;
    els.totalBadge.textContent = filtered.length === total ? String(total) : `${filtered.length}/${total}`;
    els.issueList.replaceChildren();
    els.emptyState.hidden = filtered.length > 0;

    if (filtered.length === 0) {
      if (total === 0) {
        els.emptyTitle.textContent = "还没有校对结果";
        els.emptyCopy.textContent = "点击「重新校对」运行本地 mock 模型，检查拼写、标点、重复词与前后一致性。";
        els.clearFiltersBtn.hidden = true;
      } else {
        els.emptyTitle.textContent = "没有匹配的问题";
        els.emptyCopy.textContent = "当前筛选条件下没有问题。调整类别、严重度或处理状态后再看。";
        els.clearFiltersBtn.hidden = false;
      }
      return;
    }

    const fragment = document.createDocumentFragment();
    for (const issue of filtered) {
      fragment.appendChild(createIssueCard(issue));
    }
    els.issueList.appendChild(fragment);
  }

  function createIssueCard(issue) {
    const card = element("article", `issue-card severity-${issue.severity} status-${issue.status}`);
    card.dataset.issueId = issue.id;

    const top = element("div", "issue-topline");
    top.appendChild(element("span", `severity-badge ${issue.severity}`, SEVERITY_LABELS[issue.severity] || issue.severity));
    const categories = issue.categories && issue.categories.length ? issue.categories : [issue.category];
    const categoryBadge = element(
      "span",
      `category-badge ${issue.category}`,
      categories.length > 1 ? `${categoryLabel(issue.category)} +${categories.length - 1}` : categoryLabel(issue.category)
    );
    categoryBadge.title = `涉及类别：${categories.map(categoryLabel).join("、")}`;
    top.appendChild(categoryBadge);
    top.appendChild(element("span", "priority-badge", `P${issue.priority}`));
    if (issue.status !== "open") {
      top.appendChild(element("span", `status-badge ${issue.status}`, STATUS_LABELS[issue.status] || issue.status));
    }
    if (issue.rules.length > 1) {
      top.appendChild(element("span", "merge-count", `合并 ${issue.rules.length} 条规则`));
    }
    const locate = element("button", "locate-btn", `定位 ${issue.line}:${issue.column}`);
    locate.type = "button";
    locate.title = "在原文中选中该位置";
    locate.addEventListener("click", () => locateIssue(issue));
    top.appendChild(locate);
    card.appendChild(top);

    const body = element("div", "issue-body");
    body.appendChild(element("h3", "issue-title", issue.title));
    body.appendChild(element("p", "issue-message", issue.message));
    body.appendChild(buildSentenceQuote(issue));

    if (issue.suggestion !== issue.original || !issue.original) {
      const change = element("div", "change-row");
      change.appendChild(element("span", "change-label", "原文"));
      change.appendChild(element("span", "original-text", issue.original || "（句末）"));
      change.appendChild(element("span", "change-arrow", "→"));
      change.appendChild(element("span", "change-label", "建议"));
      change.appendChild(element("span", "suggestion-text", issue.suggestion || "（删除）"));
      body.appendChild(change);
    }

    if (issue.note) {
      body.appendChild(element("div", "note-preview", issue.note));
    }
    card.appendChild(body);

    const actions = element("div", "issue-actions");
    if (issue.status === "open") {
      actions.appendChild(actionButton("接受建议", "accept", () => act(issue.id, "accept")));
      actions.appendChild(actionButton("忽略", "ignore", () => act(issue.id, "ignore")));
    } else {
      actions.appendChild(actionButton("重新打开", "", () => act(issue.id, "reopen")));
    }
    actions.appendChild(textAction("定位原文", () => locateIssue(issue)));
    actions.appendChild(textAction(issue.note ? "编辑备注" : "添加备注", () => toggleNote(issue.id)));
    actions.appendChild(element("span", "action-spacer"));
    card.appendChild(actions);

    if (state.noteOpen.has(issue.id)) {
      card.appendChild(buildNoteForm(issue));
    }

    card.appendChild(buildDetails(issue));
    return card;
  }

  function buildSentenceQuote(issue) {
    const quote = element("blockquote", "sentence-quote");
    const sentence = issue.sentence || issue.original;
    if (!sentence) {
      quote.textContent = "（无法定位原句）";
      return quote;
    }
    if (!issue.original) {
      quote.appendChild(document.createTextNode(sentence));
      quote.appendChild(element("mark", "", "（句末插入）"));
      return quote;
    }
    const index = sentence.indexOf(issue.original);
    if (index < 0) {
      quote.textContent = sentence;
      return quote;
    }
    quote.appendChild(document.createTextNode(sentence.slice(0, index)));
    quote.appendChild(element("mark", "", issue.original));
    quote.appendChild(document.createTextNode(sentence.slice(index + issue.original.length)));
    return quote;
  }

  function buildNoteForm(issue) {
    const form = element("form", "note-form");
    const input = document.createElement("textarea");
    input.value = issue.note || "";
    input.placeholder = "记录判断依据、待确认事项或与编辑的沟通结果…";
    input.setAttribute("aria-label", "问题备注");
    form.appendChild(input);

    const actions = element("div", "note-form-actions");
    const cancel = element("button", "action-btn", "取消");
    cancel.type = "button";
    cancel.addEventListener("click", () => toggleNote(issue.id));
    const save = element("button", "action-btn accept", "保存备注");
    save.type = "submit";
    actions.append(cancel, save);
    form.appendChild(actions);
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      const note = input.value.trim();
      if (!note) {
        showToast("备注不能为空", true);
        input.focus();
        return;
      }
      act(issue.id, "note", note);
    });
    requestAnimationFrame(() => input.focus());
    return form;
  }

  function buildDetails(issue) {
    const details = element("div", "issue-details");
    const open = state.expanded.has(issue.id);
    const toggle = element("button", "details-toggle");
    toggle.type = "button";
    toggle.setAttribute("aria-expanded", open ? "true" : "false");
    toggle.innerHTML = `<span class="toggle-caret">›</span><span>规则版本 ${issue.rules.length} · 处理历史 ${issue.history.length}</span>`;
    const body = element("div", `details-body${open ? " open" : ""}`);

    body.appendChild(element("div", "details-section-title", "规则版本 · 按优先级排列"));
    const stack = element("div", "rule-stack");
    for (const rule of issue.rules) {
      stack.appendChild(buildRuleVersion(rule));
    }
    body.appendChild(stack);

    body.appendChild(element("div", "details-section-title", "处理轨迹 · 逐条保留"));
    const history = element("div", "history");
    [...issue.history].reverse().forEach((event) => history.appendChild(buildHistoryItem(event)));
    body.appendChild(history);

    toggle.addEventListener("click", () => {
      const isOpen = body.classList.toggle("open");
      toggle.setAttribute("aria-expanded", isOpen ? "true" : "false");
      if (isOpen) state.expanded.add(issue.id);
      else state.expanded.delete(issue.id);
    });

    details.append(toggle, body);
    return details;
  }

  function buildRuleVersion(rule) {
    const row = element("div", "rule-version");
    row.appendChild(element("span", "rule-priority", `P${rule.priority}`));
    row.appendChild(element("span", "rule-name", rule.ruleName));
    row.appendChild(element("span", "rule-confidence", `${Math.round(Number(rule.confidence) * 100)}%`));
    row.appendChild(element("span", "rule-id", `${rule.ruleId}@${rule.ruleVersion}`));
    row.appendChild(element("div", "rule-message", rule.message));
    if (rule.suggestion !== rule.original || !rule.original) {
      const change = element("div", "rule-change");
      change.appendChild(element("em", "", rule.original || "（句末）"));
      change.appendChild(document.createTextNode(" → "));
      change.appendChild(element("b", "", rule.suggestion || "（删除）"));
      row.appendChild(change);
    }
    return row;
  }

  function buildHistoryItem(event) {
    const item = element("div", `history-item${event.actor !== "系统" ? " author" : ""}`);
    const meta = element("div", "history-meta");
    meta.appendChild(element("b", "", event.actor || "系统"));
    meta.appendChild(element("span", "", HISTORY_LABELS[event.action] || event.action));
    meta.appendChild(element("span", "", formatDateTime(event.at)));
    item.appendChild(meta);
    item.appendChild(element("div", "history-summary", event.summary));
    if (event.note) {
      item.appendChild(element("div", "history-note", event.note));
    }
    return item;
  }

  async function runCheck() {
    if (state.busy) return;
    setBusy(true, "校对中");
    try {
      const report = await request("/api/check", {
        method: "POST",
        body: JSON.stringify({ text: els.editor.value }),
      });
      renderReport(report, { syncEditor: true });
      const run = report.checkRun;
      showToast(
        run
          ? `校对完成：${run.rawFindingCount} 条命中合并为 ${report.stats.total} 个问题`
          : "校对完成"
      );
    } catch (error) {
      showToast(error.message || "校对失败", true);
    } finally {
      setBusy(false);
    }
  }

  async function saveDocument() {
    if (state.busy) return;
    const title = els.docTitle.value.trim();
    if (!title) {
      showToast("标题不能为空", true);
      els.docTitle.focus();
      return;
    }
    setBusy(true, "保存中");
    try {
      const report = await request("/api/document", {
        method: "PUT",
        body: JSON.stringify({ title, text: els.editor.value }),
      });
      state.dirty = false;
      renderReport(report, { syncEditor: false });
      showToast("正文已保存；重新校对可刷新问题定位");
    } catch (error) {
      showToast(error.message || "保存失败", true);
    } finally {
      setBusy(false);
    }
  }

  async function resetDemo() {
    if (state.busy) return;
    if (!window.confirm("重置为示例文章会清空当前作者处理记录，确定继续吗？")) return;
    setBusy(true, "重置中");
    try {
      const report = await request("/api/reset", { method: "POST", body: "{}" });
      state.filter = { category: "all", severity: "all", status: "all" };
      state.expanded.clear();
      state.noteOpen.clear();
      renderReport(report, { syncEditor: true });
      showToast("已恢复示例文章与初始校对结果");
    } catch (error) {
      showToast(error.message || "重置失败", true);
    } finally {
      setBusy(false);
    }
  }

  async function act(issueId, action, note = "") {
    if (state.busy) return;
    setBusy(true);
    try {
      const report = await request(`/api/issues/${encodeURIComponent(issueId)}/action`, {
        method: "POST",
        body: JSON.stringify({ action, note }),
      });
      state.noteOpen.delete(issueId);
      renderReport(report, { syncEditor: false });
      const messages = {
        accept: "已接受该建议，处理记录已保存",
        ignore: "已忽略该问题，处理记录已保存",
        reopen: "已重新打开该问题",
        note: "备注已添加",
      };
      showToast(messages[action] || "操作完成");
    } catch (error) {
      showToast(error.message || "操作失败", true);
    } finally {
      setBusy(false);
    }
  }

  function toggleNote(issueId) {
    if (state.noteOpen.has(issueId)) state.noteOpen.delete(issueId);
    else state.noteOpen.add(issueId);
    renderIssues();
  }

  function locateIssue(issue) {
    const text = els.editor.value;
    const start = runeToUTF16(text, issue.start);
    const end = runeToUTF16(text, issue.end);
    els.editor.focus();
    els.editor.setSelectionRange(start, Math.max(start, end));

    const before = text.slice(0, start);
    const lineIndex = before.split("\n").length - 1;
    const style = window.getComputedStyle(els.editor);
    const lineHeight = Number.parseFloat(style.lineHeight) || 36;
    const target = Math.max(0, lineIndex * lineHeight - els.editor.clientHeight * 0.32);
    els.editor.scrollTop = target;
    els.locatorGlow.classList.remove("pulse");
    void els.locatorGlow.offsetWidth;
    els.locatorGlow.classList.add("pulse");
    showToast(`已定位到第 ${issue.line} 行第 ${issue.column} 列`);
  }

  function onEditorInput() {
    if (!state.report) return;
    state.dirty =
      els.editor.value !== state.report.document.text ||
      els.docTitle.value.trim() !== state.report.document.title;
    setSyncState(state.dirty ? "有未校对修改" : "已同步", state.dirty);
    updateDocStats();
  }

  function updateDocStats() {
    const text = els.editor.value;
    const chars = Array.from(text).length;
    const lines = text.length === 0 ? 0 : text.split("\n").length;
    els.docStats.textContent = `${chars} 字 · ${lines} 行`;
  }

  function setSyncState(label, dirty) {
    els.syncState.textContent = label;
    els.syncState.classList.toggle("dirty", Boolean(dirty));
  }

  function setBusy(busy, label = "") {
    state.busy = busy;
    els.checkBtn.disabled = busy;
    els.saveBtn.disabled = busy;
    els.resetBtn.disabled = busy;
    els.checkBtn.classList.toggle("is-loading", busy);
    const labelEl = els.checkBtn.querySelector(".btn-label");
    if (labelEl) labelEl.textContent = busy && label ? label : "重新校对";
  }

  function showToast(message, isError = false) {
    window.clearTimeout(state.toastTimer);
    els.toast.textContent = message;
    els.toast.classList.toggle("error", isError);
    els.toast.classList.add("show");
    state.toastTimer = window.setTimeout(() => {
      els.toast.classList.remove("show");
    }, 2800);
  }

  function categoryLabel(categoryId) {
    if (!state.report) return categoryId;
    const category = state.report.categories.find((item) => item.id === categoryId);
    return category ? category.label : categoryId;
  }

  function runeToUTF16(text, runeIndex) {
    const chars = Array.from(text);
    let offset = 0;
    const limit = Math.max(0, Math.min(runeIndex, chars.length));
    for (let i = 0; i < limit; i += 1) {
      offset += chars[i].length;
    }
    return offset;
  }

  function formatDate(value) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(date);
  }

  function formatDateTime(value) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(date);
  }

  function element(tag, className = "", text = "") {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text) node.textContent = text;
    return node;
  }

  function actionButton(label, kind, handler) {
    const button = element("button", `action-btn${kind ? ` ${kind}` : ""}`, label);
    button.type = "button";
    button.addEventListener("click", handler);
    return button;
  }

  function textAction(label, handler) {
    const button = element("button", "text-action accent", label);
    button.type = "button";
    button.addEventListener("click", handler);
    return button;
  }

  function escapeHTML(value) {
    return String(value)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function escapeAttr(value) {
    return escapeHTML(value);
  }
})();
