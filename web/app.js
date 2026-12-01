(() => {
  "use strict";

  const state = {
    releases: [],
    current: null,
    filter: "all",
    expanded: new Set(),
    focusedFactId: null,
    loadingCount: 0,
  };

  const categoryLabels = {
    company: "公司",
    product: "产品",
    time: "时间",
    number: "数字",
    quote: "引用",
  };

  const kindLabels = {
    official: "官方来源",
    media: "媒体报道",
    internal: "内部资料",
    other: "其他来源",
  };

  const statusLabels = {
    unverified: "未核验",
    confirmed: "已核验",
    invalidated: "已失效",
  };

  const levelLabels = {
    high: "高风险",
    medium: "中风险",
    low: "低风险",
  };

  const sampleRelease = `星澜科技今日宣布，公司于2026年12月2日在上海发布星澜 X1 智能眼镜，并同步开放企业版预约。

星澜 X1 智能眼镜整机重量38克，官方标称单次充电续航12小时。星澜科技称，首批产品将于2027年1月15日发货，起售价为2499元。

星澜科技创始人周明表示：“我们希望让轻量AI眼镜真正进入日常工作，而不是停留在演示视频里。”公司预计，新品首年出货量将达到40万台，较上一代增长35%。

市场研究机构远望咨询在报告中指出，2026年国内AI眼镜市场增速约为18%。星澜科技没有披露具体融资规模。`;

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

  const els = {
    releaseList: $("#release-list"),
    releaseCount: $("#release-count"),
    document: $("#release-document"),
    docStatus: $("#doc-status"),
    factCount: $("#fact-count"),
    factsSubtitle: $("#facts-subtitle"),
    factList: $("#fact-list"),
    progressRing: $("#progress-ring"),
    filterRow: $("#filter-row"),
    statStrip: $("#stat-strip"),
    newDialog: $("#new-release-dialog"),
    newForm: $("#new-release-form"),
    sourceDialog: $("#source-dialog"),
    sourceForm: $("#source-form"),
    confirmDialog: $("#confirm-dialog"),
    confirmForm: $("#confirm-form"),
    loading: $("#loading-veil"),
    loadingText: $("#loading-text"),
    toastStack: $("#toast-stack"),
    sidebar: $("#sidebar"),
  };

  function escapeHTML(value) {
    return String(value ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#039;");
  }

  function escapeAttr(value) {
    return escapeHTML(value).replaceAll("`", "&#096;");
  }

  function formatDate(value, withTime = false) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    const options = { month: "2-digit", day: "2-digit" };
    if (withTime) {
      options.hour = "2-digit";
      options.minute = "2-digit";
      options.hour12 = false;
    }
    return new Intl.DateTimeFormat("zh-CN", options).format(date).replaceAll("/", ".");
  }

  function relativeDate(value) {
    if (!value) return "—";
    const date = new Date(value);
    const diff = Date.now() - date.getTime();
    if (diff < 60_000) return "刚刚";
    if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
    if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
    if (diff < 604_800_000) return `${Math.floor(diff / 86_400_000)} 天前`;
    return formatDate(value);
  }

  function runeLength(value) {
    return Array.from(String(value || "")).length;
  }

  function positionLabel(fact) {
    const span = fact.span || {};
    const end = (span.column || 1) + runeLength(fact.value) - 1;
    return `第 ${span.paragraph || 1} 段 · 第 ${span.column || 1}–${end} 字`;
  }

  function showLoading(text = "正在处理…") {
    state.loadingCount += 1;
    els.loadingText.textContent = text;
    els.loading.classList.remove("hidden");
  }

  function hideLoading() {
    state.loadingCount = Math.max(0, state.loadingCount - 1);
    if (state.loadingCount === 0) {
      els.loading.classList.add("hidden");
    }
  }

  function toast(message, type = "success") {
    const el = document.createElement("div");
    el.className = `toast ${type}`;
    el.innerHTML = `<i></i><span>${escapeHTML(message)}</span>`;
    els.toastStack.append(el);
    window.setTimeout(() => {
      el.classList.add("out");
      window.setTimeout(() => el.remove(), 220);
    }, 3600);
  }

  async function api(path, options = {}) {
    const response = await fetch(path, {
      headers: { "Content-Type": "application/json", ...(options.headers || {}) },
      ...options,
    });
    let payload = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    if (!response.ok) {
      throw new Error(payload?.error || `请求失败 (${response.status})`);
    }
    return payload;
  }

  async function refreshReleases() {
    const payload = await api("/api/releases");
    state.releases = payload.releases || [];
    renderReleaseList();
  }

  async function loadRelease(id, options = {}) {
    if (!id) {
      state.current = null;
      renderAll();
      return;
    }
    if (!options.silent) showLoading("正在打开核对稿…");
    try {
      state.current = await api(`/api/releases/${encodeURIComponent(id)}`);
      state.focusedFactId = null;
      state.expanded.clear();
      history.replaceState(null, "", `#${state.current.id}`);
      renderAll();
    } catch (error) {
      toast(error.message, "error");
      state.current = null;
      renderAll();
    } finally {
      if (!options.silent) hideLoading();
    }
  }

  async function adoptView(view) {
    state.current = view;
    renderAll();
    await refreshReleases();
  }

  function releaseStatus(release) {
    const stats = release.stats || {};
    if (stats.conflicts > 0) return { className: "conflict", label: "存在冲突" };
    if (stats.total > 0 && stats.confirmed === stats.total) return { className: "done", label: "核验完成" };
    if (stats.invalidated > 0) return { className: "review", label: "有待复核" };
    return { className: "review", label: "核验中" };
  }

  function renderReleaseList() {
    els.releaseCount.textContent = state.releases.length;
    if (!state.releases.length) {
      els.releaseList.innerHTML = `
        <div class="rail-empty">
          <p>还没有新闻稿。<br>提交一篇开始事实核对。</p>
        </div>`;
      return;
    }
    els.releaseList.innerHTML = state.releases.map((release) => {
      const active = state.current?.id === release.id;
      const status = releaseStatus(release);
      const done = release.progress === 100 ? "done" : "";
      return `
        <button class="release-item ${active ? "active" : ""}" type="button" data-release-id="${escapeAttr(release.id)}">
          <span class="release-item-top">
            <span class="release-time">${escapeHTML(relativeDate(release.updatedAt))}</span>
            <span class="release-mini-status ${done}"><i></i>${escapeHTML(status.label)}</span>
          </span>
          <h3>${escapeHTML(release.title)}</h3>
          <span class="release-progress">
            <span class="progress-track"><i style="--width:${release.progress}%"></i></span>
            <span>${release.stats.confirmed}/${release.stats.total}</span>
          </span>
        </button>`;
    }).join("");
  }

  function renderAll() {
    renderReleaseList();
    renderDocument();
    renderFactsHeader();
    renderFacts();
  }

  function renderDocument() {
    const release = state.current;
    if (!release) {
      els.docStatus.className = "doc-status";
      els.docStatus.innerHTML = "<i></i> 等待稿件";
      els.document.innerHTML = `
        <div class="document-empty">
          <span class="empty-orb"><i></i></span>
          <h3>还没有打开的稿件</h3>
          <p>从左侧选择一篇，或提交一篇新的新闻稿开始核对。</p>
          <button class="primary-button" type="button" data-open-new>提交第一篇新闻稿</button>
        </div>`;
      return;
    }
    const status = releaseStatus(release);
    els.docStatus.className = `doc-status ${status.className}`;
    els.docStatus.innerHTML = `<i></i> ${escapeHTML(status.label)}`;
    const body = release.body || "";
    const runes = Array.from(body);
    const facts = [...(release.facts || [])].sort((a, b) => a.span.start - b.span.start);
    const paragraphs = paragraphRanges(runes);
    const paragraphHTML = paragraphs.map((range) => {
      const inner = renderHighlightedRange(runes, range, facts);
      if (!inner.trim()) return "";
      return `<p class="doc-paragraph">${inner}</p>`;
    }).join("");
    els.document.innerHTML = `
      <div class="doc-meta">
        <span class="docx">新闻稿原文</span>
        <span>本地抽取</span>
        <span>${release.facts.length} 条候选事实</span>
      </div>
      <h2 class="doc-title">${escapeHTML(release.title)}</h2>
      <div class="doc-deck">
        <b>${escapeHTML(release.editor || "值班编辑")}</b>
        <span class="divider"></span>
        <span>${escapeHTML(formatDate(release.createdAt, true))}</span>
        <span class="divider"></span>
        <span>${release.stats.unverified} 条待核 · ${release.stats.conflicts} 条冲突</span>
      </div>
      <div class="doc-body">${paragraphHTML || '<p class="doc-paragraph">新闻稿正文为空。</p>'}</div>
      <div class="doc-source-note">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3l8 4v5c0 5-3.5 8-8 9-4.5-1-8-4-8-9V7z"/><path d="M9 12l2 2 4-4"/></svg>
        <div>
          <strong>原文位置已锁定</strong>
          <p>每条事实都保留段落、行与字符区间。来源修改后不会改动原文，只会重新计算证据与风险。</p>
        </div>
      </div>`;
  }

  function paragraphRanges(runes) {
    const ranges = [];
    let start = 0;
    for (let i = 0; i <= runes.length; i += 1) {
      if (i === runes.length || runes[i] === "\n") {
        if (i > start) ranges.push({ start, end: i });
        start = i + 1;
      }
    }
    return ranges;
  }

  function renderHighlightedRange(runes, range, facts) {
    const relevant = facts.filter((fact) =>
      fact.span.start >= range.start &&
      fact.span.start < range.end &&
      fact.span.end <= range.end
    );
    let cursor = range.start;
    let html = "";
    for (const fact of relevant) {
      if (fact.span.start < cursor || fact.span.end <= fact.span.start) continue;
      html += escapeHTML(runes.slice(cursor, fact.span.start).join(""));
      const text = runes.slice(fact.span.start, fact.span.end).join("");
      const classes = ["fact-highlight", fact.category];
      if (fact.conflict) classes.push("conflict");
      if (state.focusedFactId === fact.id) classes.push("active");
      html += `<button class="${classes.join(" ")}" type="button" data-fact-focus="${escapeAttr(fact.id)}"
        title="${escapeAttr(`${categoryLabels[fact.category] || "事实"} · ${positionLabel(fact)}`)}">${escapeHTML(text)}</button>`;
      cursor = fact.span.end;
    }
    html += escapeHTML(runes.slice(cursor, range.end).join(""));
    return html;
  }

  function filteredFacts() {
    if (!state.current) return [];
    return (state.current.facts || []).filter((fact) => {
      switch (state.filter) {
        case "unverified":
          return fact.status === "unverified";
        case "confirmed":
          return fact.status === "confirmed";
        case "invalidated":
          return fact.status === "invalidated";
        case "conflict":
          return fact.conflict;
        case "high":
          return fact.level === "high";
        default:
          return true;
      }
    });
  }

  function renderFactsHeader() {
    const release = state.current;
    const stats = release?.stats || { total: 0, unverified: 0, confirmed: 0, invalidated: 0, conflicts: 0, highRisk: 0 };
    els.factCount.textContent = stats.total;
    els.progressRing.style.setProperty("--progress", release?.progress || 0);
    els.progressRing.innerHTML = `<span>${release?.progress || 0}<small>%</small></span>`;
    els.factsSubtitle.textContent = release
      ? `共 ${stats.total} 条事实，${stats.conflicts} 条存在来源冲突；${stats.unverified} 条尚未核验。`
      : "选择稿件后，这里会列出全部待核对事实。";
    const values = {
      total: stats.total,
      conflict: stats.conflicts,
      invalidated: stats.invalidated,
    };
    $$(".stat-card", els.statStrip).forEach((button) => {
      const key = button.dataset.stat;
      const value = $("strong", button);
      if (value) value.textContent = values[key] ?? 0;
      const mapped = key === "total" ? "all" : key;
      button.classList.toggle("active", state.filter === mapped);
    });
    $$(".filter-chip", els.filterRow).forEach((button) => {
      button.classList.toggle("active", button.dataset.filter === state.filter);
    });
  }

  function factCardHTML(fact, index) {
    const expanded = state.expanded.has(fact.id);
    const focused = state.focusedFactId === fact.id;
    const classes = ["fact-card"];
    if (fact.conflict) classes.push("is-conflict");
    else if (fact.status === "invalidated") classes.push("is-invalidated");
    else if (fact.status === "confirmed") classes.push("is-confirmed");
    if (focused) classes.push("focused");
    const status = statusLabels[fact.status] || "未核验";
    const level = fact.level || "medium";
    const sourceCount = fact.sources?.length || 0;
    const confirmation = fact.confirmation;
    return `
      <article class="${classes.join(" ")}" data-fact-id="${escapeAttr(fact.id)}" data-fact-card="${escapeAttr(fact.id)}">
        <div class="fact-card-head" data-action="focus-fact" data-fact-id="${escapeAttr(fact.id)}">
          <span class="fact-index">${String(index + 1).padStart(2, "0")}</span>
          <div class="fact-main">
            <div class="fact-meta">
              <span class="fact-category ${escapeAttr(fact.category)}">${escapeHTML(categoryLabels[fact.category] || "事实")}</span>
              <span>${escapeHTML(positionLabel(fact))}</span>
            </div>
            <h3 class="fact-value">${escapeHTML(fact.value)}</h3>
            <div class="fact-context" title="${escapeAttr(fact.context)}">${escapeHTML(fact.context)}</div>
          </div>
          <div class="fact-status-stack">
            <span class="status-badge ${escapeAttr(fact.status)}">${escapeHTML(status)}</span>
            ${fact.conflict ? `<span class="status-badge conflict">多源冲突</span>` : ""}
            <span class="level-badge ${escapeAttr(level)}"><i></i>${escapeHTML(levelLabels[level] || "待分级")}</span>
          </div>
        </div>
        <div class="fact-summary">
          ${fact.conflict ? `<strong>${fact.conflictCount} 组证据</strong><span>·</span>` : ""}
          <span>${escapeHTML(fact.riskNote || "等待核验")}</span>
        </div>
        ${confirmation ? confirmationHTML(fact) : ""}
        <div class="fact-actions">
          <button class="mini-button primary" type="button" data-action="confirm" data-fact-id="${escapeAttr(fact.id)}"
            ${fact.conflict ? 'disabled title="来源存在冲突，请先处理证据分歧"' : ""}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l4 4L19 6"/></svg>
            ${fact.status === "confirmed" ? "更新确认" : fact.status === "invalidated" ? "重新确认" : "确认无误"}
          </button>
          <button class="mini-button" type="button" data-action="add-source" data-fact-id="${escapeAttr(fact.id)}">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
            来源
          </button>
          <span class="spacer"></span>
          <button class="details-toggle" type="button" data-action="toggle-details" data-fact-id="${escapeAttr(fact.id)}"
            aria-expanded="${expanded}">
            证据 ${sourceCount}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 10l5 5 5-5"/></svg>
          </button>
        </div>
        ${expanded ? factDetailsHTML(fact) : ""}
      </article>`;
  }

  function confirmationHTML(fact) {
    if (fact.status === "invalidated") {
      return `
        <div class="confirmation-strip invalid">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 8v5M12 16h.01"/><circle cx="12" cy="12" r="9"/></svg>
          <span>原确认：${escapeHTML(fact.confirmation.by)} · ${escapeHTML(formatDate(fact.confirmation.at, true))}
          ${fact.invalidatedReason ? ` · ${escapeHTML(fact.invalidatedReason)}` : ""}</span>
        </div>`;
    }
    return `
      <div class="confirmation-strip">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l4 4L19 6"/></svg>
        <span>${escapeHTML(fact.confirmation.by)} 于 ${escapeHTML(formatDate(fact.confirmation.at, true))} 确认
        ${fact.confirmation.note ? ` · ${escapeHTML(fact.confirmation.note)}` : ""}</span>
      </div>`;
  }

  function factDetailsHTML(fact) {
    const sourceMap = new Map((fact.sources || []).map((source) => [source.id, source]));
    const groups = fact.evidence || [];
    const evidenceHTML = groups.length
      ? groups.map((group) => {
        const sources = (group.sourceIds || []).map((id) => sourceMap.get(id)).filter(Boolean);
        return `
          <div class="evidence-group">
            <div class="evidence-group-head">
              <strong>${escapeHTML(group.value)}</strong>
              <span class="evidence-count">${group.sourceCount} 源合并</span>
            </div>
            ${sources.map((source) => `
              <div class="evidence-source">
                <i class="source-kind-dot ${escapeAttr(source.kind)}"></i>
                <div>
                  <strong>${escapeHTML(source.name)}</strong>
                  · ${escapeHTML(kindLabels[source.kind] || "来源")} · v${source.version || 1}
                  ${source.quote ? `<div class="source-quote">“${escapeHTML(source.quote)}”</div>` : ""}
                </div>
                <button class="source-edit-link" type="button" data-action="edit-source" data-fact-id="${escapeAttr(fact.id)}"
                  data-source-id="${escapeAttr(source.id)}">编辑</button>
              </div>`).join("")}
          </div>`;
      }).join("")
      : `<div class="source-empty">尚无来源。补充官方材料、报道或其他证据后再确认。</div>`;
    const history = [...(fact.history || [])].reverse();
    return `
      <div class="fact-details">
        <section class="detail-section">
          <h4>合并证据 <span>${groups.length} 组 / ${fact.sources?.length || 0} 条来源</span></h4>
          ${evidenceHTML}
        </section>
        <section class="detail-section">
          <h4>核对记录 <span>${history.length} 条</span></h4>
          <ol class="history-list">
            ${history.map((event) => `
              <li class="history-item">
                <strong>${escapeHTML(event.actor || "系统")}</strong> · ${escapeHTML(event.message)}
                <time>${escapeHTML(formatDate(event.at, true))}</time>
              </li>`).join("")}
          </ol>
        </section>
      </div>`;
  }

  function renderFacts() {
    if (!state.current) {
      els.factList.innerHTML = `<div class="facts-empty"><span>∅</span><p>暂无事实</p></div>`;
      return;
    }
    const facts = filteredFacts();
    if (!facts.length) {
      const hasAny = state.current.facts.length > 0;
      els.factList.innerHTML = `
        <div class="fact-filter-empty">
          <strong>${hasAny ? "当前筛选没有事实" : "没有抽取到候选事实"}</strong>
          ${hasAny ? "切换到“全部”查看其他事实。" : "可尝试换一篇包含公司、产品、时间、数字或直接引语的稿件。"}
        </div>`;
      return;
    }
    els.factList.innerHTML = facts.map((fact, index) => factCardHTML(fact, index)).join("");
  }

  function getFact(factId) {
    return state.current?.facts?.find((fact) => fact.id === factId) || null;
  }

  function setFilter(filter) {
    state.filter = filter;
    renderFactsHeader();
    renderFacts();
  }

  function focusFact(factId, options = {}) {
    state.focusedFactId = factId;
    renderDocument();
    renderFacts();
    window.requestAnimationFrame(() => {
      const card = $(`[data-fact-card="${CSS.escape(factId)}"]`);
      if (card) {
        card.scrollIntoView({ block: "nearest", behavior: options.smooth ? "smooth" : "auto" });
        if (options.expand) {
          state.expanded.add(factId);
          renderFacts();
        }
      }
    });
  }

  function openNewRelease() {
    els.newForm.reset();
    els.newDialog.showModal();
    window.setTimeout(() => $('input[name="title"]', els.newForm)?.focus(), 60);
  }

  function closeDialog(dialog) {
    if (dialog?.open) dialog.close();
  }

  function openSourceDialog(factId, sourceId = null) {
    const fact = getFact(factId);
    if (!fact) return;
    const source = sourceId ? fact.sources.find((item) => item.id === sourceId) : null;
    els.sourceForm.reset();
    els.sourceForm.dataset.releaseId = state.current.id;
    els.sourceForm.dataset.factId = fact.id;
    els.sourceForm.dataset.sourceId = source?.id || "";
    els.sourceDialog.dataset.mode = source ? "edit" : "add";
    $("#source-dialog-kicker").textContent = source ? "UPDATE EVIDENCE" : "NEW EVIDENCE";
    $("#source-dialog-title").textContent = source ? "更新来源" : "补充来源";
    $("#source-fact-reference").innerHTML = `
      <div>${escapeHTML(fact.value)}</div>
      <small>${escapeHTML(categoryLabels[fact.category] || "事实")} · ${escapeHTML(positionLabel(fact))}</small>`;
    const form = els.sourceForm;
    $('input[name="name"]', form).value = source?.name || "";
    $('input[name="url"]', form).value = source?.url || "";
    $('select[name="kind"]', form).value = source?.kind || "official";
    $('input[name="claim"]', form).value = source?.claim || fact.value;
    $('textarea[name="quote"]', form).value = source?.quote || "";
    $("#delete-source").classList.toggle("hidden", !source);
    $("#save-source").textContent = source ? "保存更新" : "保存来源";
    els.sourceDialog.showModal();
    window.setTimeout(() => $('input[name="name"]', form)?.focus(), 60);
  }

  function openConfirmDialog(factId) {
    const fact = getFact(factId);
    if (!fact || fact.conflict) return;
    els.confirmForm.dataset.releaseId = state.current.id;
    els.confirmForm.dataset.factId = fact.id;
    $("#confirm-fact-reference").innerHTML = `
      <div>${escapeHTML(fact.value)}</div>
      <small>${escapeHTML(categoryLabels[fact.category] || "事实")} · ${escapeHTML(positionLabel(fact))} · ${fact.sources.length} 条来源</small>`;
    els.confirmDialog.showModal();
    window.setTimeout(() => $('input[name="editor"]', els.confirmForm)?.focus(), 60);
  }

  async function submitNewRelease(event) {
    event.preventDefault();
    const formData = new FormData(els.newForm);
    const body = String(formData.get("body") || "").trim();
    if (!body) {
      toast("请先粘贴新闻稿正文", "error");
      return;
    }
    const button = $("#submit-release");
    button.disabled = true;
    showLoading("本地 Mock 模型正在抽取事实…");
    try {
      const view = await api("/api/releases", {
        method: "POST",
        body: JSON.stringify({
          title: String(formData.get("title") || ""),
          body,
          editor: "林知夏",
        }),
      });
      closeDialog(els.newDialog);
      state.filter = "all";
      await adoptView(view);
      history.replaceState(null, "", `#${view.id}`);
      toast(`已抽取 ${view.facts.length} 条待核对事实`);
      window.setTimeout(() => $("#fact-list")?.scrollIntoView({ behavior: "smooth", block: "nearest" }), 120);
    } catch (error) {
      toast(error.message, "error");
    } finally {
      button.disabled = false;
      hideLoading();
    }
  }

  async function submitSource(event) {
    event.preventDefault();
    const form = els.sourceForm;
    const formData = new FormData(form);
    const releaseId = form.dataset.releaseId;
    const factId = form.dataset.factId;
    const sourceId = form.dataset.sourceId;
    const payload = {
      name: String(formData.get("name") || ""),
      url: String(formData.get("url") || ""),
      kind: String(formData.get("kind") || "media"),
      claim: String(formData.get("claim") || ""),
      quote: String(formData.get("quote") || ""),
      actor: "林知夏",
    };
    const before = getFact(factId);
    const button = $("#save-source");
    button.disabled = true;
    showLoading(sourceId ? "正在更新来源并重算冲突…" : "正在合并证据并重算风险…");
    try {
      const path = sourceId
        ? `/api/releases/${releaseId}/facts/${factId}/sources/${sourceId}`
        : `/api/releases/${releaseId}/facts/${factId}/sources`;
      const view = await api(path, {
        method: sourceId ? "PUT" : "POST",
        body: JSON.stringify(payload),
      });
      closeDialog(els.sourceDialog);
      await adoptView(view);
      const after = getFact(factId);
      if (after?.status === "invalidated") {
        toast("来源已更新；原确认已失效，请重新核验");
      } else if (after?.conflict) {
        toast(`证据已合并，检测到 ${after.conflictCount} 组冲突，风险等级已重新计算`);
      } else if (before?.conflict && after && !after.conflict) {
        toast("冲突已解除，证据已重新分级");
      } else {
        toast(sourceId ? "来源引用已更新" : "来源已补充");
      }
    } catch (error) {
      toast(error.message, "error");
    } finally {
      button.disabled = false;
      hideLoading();
    }
  }

  async function deleteSource() {
    const form = els.sourceForm;
    const releaseId = form.dataset.releaseId;
    const factId = form.dataset.factId;
    const sourceId = form.dataset.sourceId;
    if (!sourceId) return;
    const fact = getFact(factId);
    if (!window.confirm(`确定移除这条来源？该操作会重新计算“${fact?.value || "事实"}”的证据与风险。`)) {
      return;
    }
    showLoading("正在移除来源并重算证据…");
    try {
      const view = await api(
        `/api/releases/${releaseId}/facts/${factId}/sources/${sourceId}?actor=${encodeURIComponent("林知夏")}`,
        { method: "DELETE" }
      );
      closeDialog(els.sourceDialog);
      await adoptView(view);
      toast("来源已移除，证据已重新合并");
    } catch (error) {
      toast(error.message, "error");
    } finally {
      hideLoading();
    }
  }

  async function submitConfirmation(event) {
    event.preventDefault();
    const formData = new FormData(els.confirmForm);
    const releaseId = els.confirmForm.dataset.releaseId;
    const factId = els.confirmForm.dataset.factId;
    showLoading("正在写入确认记录…");
    try {
      const view = await api(`/api/releases/${releaseId}/facts/${factId}/confirm`, {
        method: "POST",
        body: JSON.stringify({
          editor: String(formData.get("editor") || ""),
          note: String(formData.get("note") || ""),
        }),
      });
      closeDialog(els.confirmDialog);
      await adoptView(view);
      toast("确认已写入，确认人与时间已留痕");
    } catch (error) {
      toast(error.message, "error");
    } finally {
      hideLoading();
    }
  }

  function handleFactListClick(event) {
    const actionEl = event.target.closest("[data-action]");
    if (!actionEl) return;
    const action = actionEl.dataset.action;
    const factId = actionEl.dataset.factId;
    if (action === "focus-fact") {
      focusFact(factId);
    } else if (action === "toggle-details") {
      if (state.expanded.has(factId)) state.expanded.delete(factId);
      else state.expanded.add(factId);
      renderFacts();
    } else if (action === "add-source") {
      openSourceDialog(factId);
    } else if (action === "edit-source") {
      event.stopPropagation();
      openSourceDialog(factId, actionEl.dataset.sourceId);
    } else if (action === "confirm") {
      openConfirmDialog(factId);
    }
  }

  function bindEvents() {
    $("#top-new-release").addEventListener("click", openNewRelease);
    $("#rail-new-release").addEventListener("click", openNewRelease);
    $$("[data-open-new]").forEach((button) => button.addEventListener("click", openNewRelease));
    els.newForm.addEventListener("submit", submitNewRelease);
    els.sourceForm.addEventListener("submit", submitSource);
    els.confirmForm.addEventListener("submit", submitConfirmation);
    $("#delete-source").addEventListener("click", deleteSource);
    $("#fill-sample").addEventListener("click", () => {
      $("#release-body-input").value = sampleRelease;
      $('input[name="title"]', els.newForm).value = "星澜科技发布 X1 智能眼镜，首年目标 40 万台";
      $("#release-body-input").focus();
    });
    els.releaseList.addEventListener("click", (event) => {
      const button = event.target.closest("[data-release-id]");
      if (button) loadRelease(button.dataset.releaseId);
    });
    els.factList.addEventListener("click", handleFactListClick);
    els.document.addEventListener("click", (event) => {
      const highlight = event.target.closest("[data-fact-focus]");
      if (highlight) focusFact(highlight.dataset.factFocus, { smooth: true });
    });
    $$(".filter-chip", els.filterRow).forEach((button) => {
      button.addEventListener("click", () => setFilter(button.dataset.filter));
    });
    $$(".stat-card", els.statStrip).forEach((button) => {
      button.addEventListener("click", () => setFilter(button.dataset.filter));
    });
    $$("[data-close-dialog]").forEach((button) => {
      button.addEventListener("click", () => closeDialog(button.closest("dialog")));
    });
    $$("[data-toast]").forEach((button) => {
      button.addEventListener("click", () => toast(button.dataset.toast));
    });
    $("#copy-link").addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(window.location.href);
        toast("稿件链接已复制");
      } catch {
        toast("浏览器未允许复制，请从地址栏复制", "error");
      }
    });
    $("#mobile-menu").addEventListener("click", () => {
      const open = els.sidebar.classList.toggle("open");
      let scrim = $(".sidebar-scrim");
      if (open && !scrim) {
        scrim = document.createElement("button");
        scrim.className = "sidebar-scrim";
        scrim.type = "button";
        scrim.setAttribute("aria-label", "关闭导航");
        document.body.append(scrim);
      }
      if (scrim) scrim.classList.toggle("hidden", !open);
    });
    document.addEventListener("click", (event) => {
      if (event.target.closest(".sidebar-scrim")) {
        els.sidebar.classList.remove("open");
        $(".sidebar-scrim")?.classList.add("hidden");
      }
      if (event.target.closest("#sidebar .nav-item")) {
        els.sidebar.classList.remove("open");
        $(".sidebar-scrim")?.classList.add("hidden");
      }
    });
    window.addEventListener("hashchange", () => {
      const id = window.location.hash.slice(1);
      if (id && id !== state.current?.id) loadRelease(id, { silent: true });
    });
  }

  async function init() {
    const formatter = new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "long",
      day: "numeric",
      weekday: "short",
    });
    $("#today-label").textContent = formatter.format(new Date());
    bindEvents();
    showLoading("正在载入本地稿件…");
    try {
      await refreshReleases();
      const hashId = window.location.hash.slice(1);
      const targetId = state.releases.some((release) => release.id === hashId)
        ? hashId
        : state.releases[0]?.id;
      if (targetId) {
        await loadRelease(targetId, { silent: true });
      } else {
        renderAll();
      }
    } catch (error) {
      toast(error.message, "error");
      renderAll();
    } finally {
      hideLoading();
    }
  }

  init();
})();
