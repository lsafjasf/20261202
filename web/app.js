(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

  const app = {
    state: null,
    loading: true,
    saving: false,
    search: "",
    conceptFilter: "all",
    reviewFilter: "all",
    editingSummaries: new Set(),
    toastTimer: null,
  };

  const SAMPLES = [
    `第一章 机器学习基础
概念：监督学习
摘要：监督学习从带标签的训练样本中学习输入到输出的映射，再用未见过的数据检验泛化能力。
示例：根据历史邮件及其“垃圾/正常”标签训练分类器，预测新邮件类别。
待复习问题：监督学习的训练数据有什么特点？；为什么需要用测试集评估模型？
复习清单：能区分训练集与测试集；复述过拟合与欠拟合的差异

概念：过拟合
摘要：模型过度记忆训练数据的细节和噪声，训练表现很好，但面对新数据时泛化能力下降。
示例：决策树无限生长后几乎记住每个训练样本，却在验证集上准确率骤降。
待复习问题：过拟合的常见信号是什么？；正则化为什么能缓解过拟合？

第二章 模型评估
概念：交叉验证
摘要：把数据划分为若干折，轮流用其中一折验证、其余折训练，以更稳定地估计模型表现。
示例：五折交叉验证中，每次取 20% 数据验证，重复五次后取平均指标。
待复习问题：交叉验证相比单次留出法有什么优势？；K 折中的 K 如何选择？`,
    `第一章 机器学习基础
概念：监督学习
摘要：监督学习利用带标签样本学习预测函数；评估重点是模型对未见数据的泛化，而不是训练集分数。
示例：银行用历史交易标签训练欺诈检测模型，并对新交易实时打分。
待复习问题：训练误差和泛化误差有什么区别？
复习清单：解释标签在监督学习中的作用

概念：特征
摘要：特征是描述样本、供模型使用的可度量属性，需要与预测目标相关且尽可能有信息量。
示例：预测房价时，面积、楼层、地段编码都可以作为特征。
待复习问题：特征与标签的区别是什么？；为什么需要特征缩放？

第二章 模型评估
概念：混淆矩阵
摘要：混淆矩阵按真实类别和预测类别交叉计数，是分类模型错误分析的基础工具。
示例：二分类模型得到 TP、FP、TN、FN 四个格子，可据此计算精确率与召回率。
待复习问题：精确率和召回率分别关注什么？；什么场景更应优先提高召回率？`,
  ];

  async function api(path, options = {}) {
    setSaving(true);
    const request = { ...options, headers: { ...(options.headers || {}) } };
    if (options.body && typeof options.body !== "string") {
      request.body = JSON.stringify(options.body);
      request.headers["Content-Type"] = "application/json";
    }
    try {
      const response = await fetch(path, request);
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        throw new Error(data.error || `请求失败（${response.status}）`);
      }
      if (data && Array.isArray(data.concepts)) {
        app.state = data;
      }
      setSaved();
      renderAll();
      return data;
    } catch (error) {
      setSaveError();
      showToast(error.message || "网络请求失败", true);
      throw error;
    }
  }

  async function loadState() {
    app.loading = true;
    $("#conceptList").innerHTML = '<div class="skeleton"></div><div class="skeleton"></div>';
    try {
      const response = await fetch("/api/state", { headers: { Accept: "application/json" } });
      const data = await response.json();
      if (!response.ok) {
        throw new Error(data.error || "无法读取笔记");
      }
      app.state = data;
      app.loading = false;
      setSaved("已同步");
      renderAll();
    } catch (error) {
      app.loading = false;
      $("#conceptList").innerHTML = "";
      $("#emptyState").hidden = false;
      $("#emptyState h2").textContent = "暂时无法载入笔记";
      $("#emptyState p").textContent = error.message;
      setSaveError();
      showToast(error.message, true);
    }
  }

  function setSaving(active) {
    app.saving = active;
    const status = $("#saveStatus");
    status.classList.toggle("saving", active);
    status.classList.toggle("error", false);
    if (active) {
      status.textContent = "正在保存…";
    }
    $$(".button").forEach((button) => {
      if (button.dataset.keepEnabled !== "true") {
        button.disabled = active;
      }
    });
  }

  function setSaved(prefix = "已保存") {
    app.saving = false;
    const status = $("#saveStatus");
    status.classList.remove("saving", "error");
    status.textContent = `${prefix} · ${timeText(new Date())}`;
    $$(".button").forEach((button) => {
      button.disabled = false;
    });
  }

  function setSaveError() {
    app.saving = false;
    const status = $("#saveStatus");
    status.classList.remove("saving");
    status.classList.add("error");
    status.textContent = "保存失败";
    $$(".button").forEach((button) => {
      button.disabled = false;
    });
  }

  function showToast(message, isError = false) {
    const toast = $("#toast");
    toast.textContent = message;
    toast.classList.toggle("error", isError);
    toast.classList.add("show");
    clearTimeout(app.toastTimer);
    app.toastTimer = setTimeout(() => toast.classList.remove("show"), 3200);
  }

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>"']/g, (char) => ({
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;",
    })[char]);
  }

  function safeURL(value) {
    if (!value) return "";
    try {
      const url = new URL(value, window.location.origin);
      return ["http:", "https:"].includes(url.protocol) ? url.href : "";
    } catch {
      return "";
    }
  }

  function dateText(value) {
    if (!value) return "日期未记录";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return String(value);
    return new Intl.DateTimeFormat("zh-CN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(date);
  }

  function timeText(value) {
    return new Intl.DateTimeFormat("zh-CN", {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    }).format(value);
  }

  function todayValue() {
    const now = new Date();
    const offset = now.getTimezoneOffset() * 60_000;
    return new Date(now.getTime() - offset).toISOString().slice(0, 10);
  }

  function fillSample() {
    const hasImports = (app.state?.imports || []).length > 0;
    const sample = hasImports ? SAMPLES[1] : SAMPLES[0];
    $("#classText").value = sample;
    $("#importTitle").value = hasImports ? "第二次课 · 模型评估补充" : "第 1—2 章 · 机器学习基础";
    $("#sessionDate").value = todayValue();
    $("#chapterHint").value = hasImports ? "第 2 章" : "第 1—2 章";
    saveDraft();
    $("#classText").focus();
    showToast(hasImports ? "已填入第二次课堂记录，可体验概念合并" : "已填入示例课堂记录");
  }

  function saveDraft() {
    try {
      localStorage.setItem("classroom-notes-draft", JSON.stringify({
        text: $("#classText").value,
        title: $("#importTitle").value,
        chapterHint: $("#chapterHint").value,
      }));
    } catch {
      // Draft persistence is best-effort.
    }
  }

  function restoreDraft() {
    try {
      const draft = JSON.parse(localStorage.getItem("classroom-notes-draft") || "{}");
      if (draft.text) $("#classText").value = draft.text;
      if (draft.title) $("#importTitle").value = draft.title;
      if (draft.chapterHint) $("#chapterHint").value = draft.chapterHint;
    } catch {
      // Ignore malformed local drafts.
    }
    $("#sessionDate").value = todayValue();
  }

  function findConcept(id) {
    return (app.state?.concepts || []).find((concept) => concept.id === id);
  }

  function findMaterial(id) {
    return (app.state?.materials || []).find((material) => material.id === id);
  }

  function activeLinks(concept) {
    return (concept.materialLinks || []).filter((link) => link.active);
  }

  function sourceCount(concept) {
    return (concept.sources || []).length + activeLinks(concept).length;
  }

  function renderAll() {
    if (!app.state) return;
    renderCourse();
    renderStats();
    renderImports();
    renderConcepts();
    renderReview();
    renderMaterials();
  }

  function renderCourse() {
    $("#courseNameBtn").textContent = app.state.course?.name || "我的课程";
    document.title = `${app.state.course?.name || "课程笔记"} · 课堂织记`;
  }

  function renderStats() {
    const stats = app.state.stats || {};
    const cards = [
      [stats.concepts || 0, "概念"],
      [stats.imports || 0, "课堂记录"],
      [stats.highlights || 0, "人工重点"],
      [stats.openConflicts || 0, "待处理冲突"],
    ];
    $("#statsStrip").innerHTML = cards.map(([value, label]) => (
      `<div class="stat-card"><strong>${escapeHTML(value)}</strong><span>${escapeHTML(label)}</span></div>`
    )).join("");
  }

  function renderImports() {
    const imports = [...(app.state.imports || [])].reverse();
    $("#importCount").textContent = imports.length;
    if (!imports.length) {
      $("#importHistory").innerHTML = '<div class="history-empty">还没有导入记录</div>';
      return;
    }
    $("#importHistory").innerHTML = imports.slice(0, 8).map((item) => {
      const date = item.sessionDate || dateText(item.createdAt);
      const conflicts = item.conflictCount ? ` · ${item.conflictCount} 处冲突` : "";
      return `<div class="history-item">
        <strong title="${escapeHTML(item.title)}">${escapeHTML(item.title)}</strong>
        <small>${escapeHTML(date)} · ${item.conceptIds?.length || 0} 个概念${escapeHTML(conflicts)}</small>
      </div>`;
    }).join("");
  }

  function renderConcepts() {
    const empty = $("#emptyState");
    const list = $("#conceptList");
    const concepts = app.state.concepts || [];

    if (!concepts.length) {
      empty.hidden = false;
      list.innerHTML = "";
      return;
    }
    empty.hidden = true;

    const search = app.search.trim().toLocaleLowerCase("zh-CN");
    const filtered = concepts.filter((concept) => {
      if (search) {
        const haystack = `${concept.title} ${concept.chapter} ${concept.summary}`.toLocaleLowerCase("zh-CN");
        if (!haystack.includes(search)) return false;
      }
      if (app.conceptFilter === "highlighted") return concept.highlighted;
      if (app.conceptFilter === "conflicts") {
        return (concept.conflicts || []).some((conflict) => !conflict.acknowledgedAt);
      }
      return true;
    });

    if (!filtered.length) {
      list.innerHTML = `<div class="panel review-empty">没有符合当前筛选条件的概念。</div>`;
      return;
    }
    list.innerHTML = filtered.map(renderConceptCard).join("");
  }

  function renderConceptCard(concept) {
    const highlighted = Boolean(concept.highlighted);
    const openConflicts = (concept.conflicts || []).filter((conflict) => !conflict.acknowledgedAt);
    const links = activeLinks(concept);
    const editing = app.editingSummaries.has(concept.id);
    const tags = [
      `<span class="chapter-tag">${escapeHTML(concept.chapter || "未分章")}</span>`,
      `<span class="version-tag">v${escapeHTML(concept.version || 1)}</span>`,
    ];
    if (concept.summaryOrigin === "manual") {
      tags.push('<span class="manual-tag">人工摘要</span>');
    }
    if (openConflicts.length) {
      tags.push(`<span class="conflict-tag">${openConflicts.length} 处冲突</span>`);
    }

    const summary = editing
      ? `<textarea class="summary-textarea" id="summary-${escapeHTML(concept.id)}">${escapeHTML(concept.summary)}</textarea>
         <div class="summary-actions">
           <button class="button ghost" type="button" data-action="cancel-summary" data-id="${escapeHTML(concept.id)}">取消</button>
           <button class="button soft" type="button" data-action="save-summary" data-id="${escapeHTML(concept.id)}">保存摘要</button>
         </div>`
      : `<p class="summary-text">${escapeHTML(concept.summary)}</p>
         <div class="summary-actions">
           <button class="text-button" type="button" data-action="edit-summary" data-id="${escapeHTML(concept.id)}">编辑摘要</button>
         </div>`;

    const examples = (concept.examples || []).map((item) => (
      `<li>${escapeHTML(item.text)}<span class="item-source">${escapeHTML(importLabel(item.importId))} · v${escapeHTML(item.version)}</span></li>`
    )).join("") || '<li class="review-empty">暂无示例</li>';
    const questions = (concept.reviewQuestions || []).map((item) => (
      `<li>${escapeHTML(item.text)}<span class="item-source">${escapeHTML(importLabel(item.importId))} · v${escapeHTML(item.version)}</span></li>`
    )).join("") || '<li class="review-empty">暂无问题</li>';

    const sourceChips = sourceChipHTML(concept);
    const pickerHTML = renderMaterialPicker(concept);
    const versionsHTML = renderVersions(concept);
    const sourcesHTML = renderSources(concept);
    const auditHTML = renderHighlightAudit(concept);
    const conflictsHTML = renderConflicts(concept);

    return `<article class="concept-card ${highlighted ? "is-highlighted" : ""}" id="concept-${escapeHTML(concept.id)}" data-concept-id="${escapeHTML(concept.id)}">
      <div class="card-main">
        <div class="card-top">
          <div>
            <div class="concept-kicker">${tags.join("")}</div>
            <h3 class="concept-title">${escapeHTML(concept.title)}</h3>
          </div>
          <div class="card-actions">
            <button class="star-button ${highlighted ? "active" : ""}" type="button"
              data-action="toggle-highlight" data-id="${escapeHTML(concept.id)}"
              title="${highlighted ? "撤销重点标记（会记录审计）" : "标记为人工重点"}">${highlighted ? "★" : "☆"}</button>
          </div>
        </div>

        <section class="summary-section">
          <div class="summary-header">
            <h4>摘要</h4>
            <span class="version-tag">${concept.summaryOrigin === "manual" ? "学生编辑" : "模型整理"}</span>
          </div>
          ${summary}
        </section>

        <div class="content-grid">
          <section class="content-block">
            <div class="block-heading"><h4>示例</h4><span class="block-count">${(concept.examples || []).length}</span></div>
            <ul class="note-list">${examples}</ul>
          </section>
          <section class="content-block">
            <div class="block-heading"><h4>待复习问题</h4><span class="block-count">${(concept.reviewQuestions || []).length}</span></div>
            <ul class="note-list question-list">${questions}</ul>
          </section>
        </div>

        ${conflictsHTML}

        <details class="material-picker">
          <summary>关联课程资料 · 已关联 ${links.length} 项</summary>
          ${pickerHTML}
        </details>

        ${auditHTML}
        ${versionsHTML}
        ${sourcesHTML}
      </div>

      <div class="card-footer">
        <div class="source-strip">
          <span class="source-label">来源</span>
          ${sourceChips}
        </div>
        <div class="footer-actions">
          <button class="icon-button" type="button" data-action="show-sources" data-id="${escapeHTML(concept.id)}">查看来源</button>
          <button class="icon-button" type="button" data-action="copy-concept" data-id="${escapeHTML(concept.id)}">复制内容</button>
        </div>
      </div>
    </article>`;
  }

  function importLabel(importId) {
    const item = (app.state.imports || []).find((entry) => entry.id === importId);
    return item ? item.title : "历史版本";
  }

  function sourceChipHTML(concept) {
    const chips = [];
    (concept.sources || []).slice(-3).forEach((source) => {
      chips.push(`<button class="source-chip" type="button" data-action="show-sources" data-id="${escapeHTML(concept.id)}" title="${escapeHTML(source.excerpt)}">
        ${escapeHTML(source.title)} <span class="source-version">v${escapeHTML(source.version)}</span>
      </button>`);
    });
    activeLinks(concept).slice(0, 2).forEach((link) => {
      const material = findMaterial(link.materialId);
      if (material) {
        chips.push(`<button class="source-chip" type="button" data-action="show-sources" data-id="${escapeHTML(concept.id)}" title="课程资料">
          ${escapeHTML(material.title)} <span class="source-version">资料</span>
        </button>`);
      }
    });
    if (!chips.length) {
      chips.push('<span class="source-chip">尚无来源</span>');
    }
    return chips.join("");
  }

  function renderConflicts(concept) {
    const conflicts = concept.conflicts || [];
    if (!conflicts.length) return "";
    return `<section class="conflict-section">
      <h4>合并冲突 · 双方说明并列保留</h4>
      ${conflicts.map((conflict) => {
        const acknowledged = Boolean(conflict.acknowledgedAt);
        return `<div class="conflict-item">
          <div class="conflict-meta">
            <span>${conflict.field === "chapter" ? "章节不一致" : "摘要不一致"} · v${escapeHTML(conflict.version)} · ${escapeHTML(importLabel(conflict.importId))}</span>
            <span class="conflict-tag">${acknowledged ? "已阅，仍保留" : "待确认"}</span>
          </div>
          <div class="conflict-grid">
            <div class="conflict-side">
              <strong>${escapeHTML(conflict.existingLabel || "已有版本")}</strong>
              <p>${escapeHTML(conflict.existingValue)}</p>
            </div>
            <div class="conflict-side incoming">
              <strong>${escapeHTML(conflict.incomingLabel || "本次导入")}</strong>
              <p>${escapeHTML(conflict.incomingValue)}</p>
            </div>
          </div>
          ${acknowledged ? "" : `<div class="conflict-actions">
            <button class="text-button conflict-ack" type="button" data-action="acknowledge"
              data-id="${escapeHTML(concept.id)}" data-conflict-id="${escapeHTML(conflict.id)}">已阅，保留双方说明</button>
          </div>`}
        </div>`;
      }).join("")}
    </section>`;
  }

  function renderMaterialPicker(concept) {
    const materials = app.state.materials || [];
    if (!materials.length) {
      return '<div class="material-empty">资料库还是空的，可在右侧添加教材、课件或论文。</div>';
    }
    return `<div class="picker-list">${materials.map((material) => {
      const link = (concept.materialLinks || []).find((item) => item.materialId === material.id);
      const checked = Boolean(link?.active);
      const historical = Boolean(link && !link.active);
      return `<label class="picker-row">
        <input type="checkbox" class="material-link-toggle" data-concept-id="${escapeHTML(concept.id)}"
          data-material-id="${escapeHTML(material.id)}" ${checked ? "checked" : ""}>
        <span class="picker-copy">
          <strong>${escapeHTML(material.title)}</strong>
          <small>${escapeHTML(material.kind)}${material.chapter ? ` · ${escapeHTML(material.chapter)}` : ""}${historical ? " · 曾关联" : ""}</small>
        </span>
        <span class="picker-state">${checked ? "已关联" : historical ? "可恢复" : ""}</span>
      </label>`;
    }).join("")}</div>`;
  }

  function renderVersions(concept) {
    const versions = [...(concept.versions || [])].reverse();
    if (!versions.length) return "";
    return `<details class="version-box">
      <summary>概念版本 · ${versions.length} 个版本（当前 v${escapeHTML(concept.version)}）</summary>
      <div class="version-list">${versions.map((version) => `<div class="version-item">
        <header><strong>v${escapeHTML(version.version)} · ${escapeHTML(version.chapter || "未分章")}</strong><time>${escapeHTML(dateText(version.createdAt))}</time></header>
        <p>${escapeHTML(version.summary || "（该版本没有摘要）")}</p>
      </div>`).join("")}</div>
    </details>`;
  }

  function renderHighlightAudit(concept) {
    const audit = [...(concept.highlightAudit || [])].reverse();
    if (!audit.length) return "";
    return `<details class="version-box">
      <summary>重点审计 · ${audit.length} 条（撤销不删除历史）</summary>
      <div class="version-list">${audit.map((entry) => `<div class="version-item">
        <header>
          <strong>${entry.action === "marked" ? "标记重点" : "撤销重点"}</strong>
          <time>${escapeHTML(dateText(entry.createdAt))} ${escapeHTML(timeText(new Date(entry.createdAt)))}</time>
        </header>
        <p>${escapeHTML(entry.reason || "未填写原因")}</p>
      </div>`).join("")}</div>
    </details>`;
  }

  function renderSources(concept) {
    const sources = [...(concept.sources || [])].reverse();
    const links = [...(concept.materialLinks || [])].reverse();
    return `<details class="source-box" id="sources-${escapeHTML(concept.id)}">
      <summary>来源记录 · ${escapeHTML(sourceCount(concept))} 项（旧来源只追加）</summary>
      <div class="source-list">
        ${sources.map((source) => `<div class="source-item">
          <header><strong>${escapeHTML(source.title)}</strong><time>${escapeHTML(source.sessionDate || dateText(source.createdAt))} · v${escapeHTML(source.version)}</time></header>
          <p>${escapeHTML(source.excerpt)}</p>
        </div>`).join("")}
        ${links.map((link) => {
          const material = findMaterial(link.materialId);
          if (!material) return "";
          const href = safeURL(material.url);
          return `<div class="source-item ${link.active ? "" : "detached"}">
            <header><strong>${escapeHTML(material.title)}</strong><time>${link.active ? "已关联" : "已解除关联（记录保留）"}</time></header>
            <p>${escapeHTML(material.kind)}${material.citation ? ` · ${escapeHTML(material.citation)}` : ""}</p>
            ${href ? `<a href="${escapeHTML(href)}" target="_blank" rel="noopener noreferrer">打开资料 ↗</a>` : ""}
          </div>`;
        }).join("")}
        ${!sources.length && !links.length ? '<div class="review-empty">暂无来源记录</div>' : ""}
      </div>
    </details>`;
  }

  function renderReview() {
    const all = app.state.reviewChecklist || [];
    const done = all.filter((item) => item.done).length;
    const percent = all.length ? Math.round((done / all.length) * 100) : 0;
    $("#reviewProgressLabel").textContent = all.length ? `已完成 ${done} / ${all.length} 项` : "还没有复习项";
    $("#reviewProgressValue").textContent = `${percent}%`;
    $("#reviewProgressBar").style.width = `${percent}%`;

    const filtered = all.filter((item) => {
      if (app.reviewFilter === "open") return !item.done;
      if (app.reviewFilter === "done") return item.done;
      return true;
    });
    $("#reviewList").innerHTML = filtered.length
      ? filtered.map((item) => `<label class="review-item ${item.done ? "done" : ""}">
          <input type="checkbox" data-review-id="${escapeHTML(item.id)}"
            data-concept-id="${escapeHTML(item.conceptId)}" ${item.done ? "checked" : ""}>
          <span class="review-copy">
            <span>${escapeHTML(item.text)}</span>
            <small>${escapeHTML(item.chapter)} · ${escapeHTML(item.conceptTitle)}</small>
          </span>
        </label>`).join("")
      : '<div class="review-empty">当前筛选下没有复习项。</div>';
  }

  function renderMaterials() {
    const materials = [...(app.state.materials || [])].reverse();
    $("#materialCount").textContent = materials.length;
    if (!materials.length) {
      $("#materialList").innerHTML = '<div class="material-empty">还没有课程资料</div>';
      return;
    }
    $("#materialList").innerHTML = materials.map((material) => {
      const href = safeURL(material.url);
      return `<div class="material-card">
        <strong title="${escapeHTML(material.title)}">${escapeHTML(material.title)}</strong>
        <small>${escapeHTML(material.kind)}${material.chapter ? ` · ${escapeHTML(material.chapter)}` : ""}${material.citation ? ` · ${escapeHTML(material.citation)}` : ""}</small>
        ${href ? `<a href="${escapeHTML(href)}" target="_blank" rel="noopener noreferrer">打开资料 ↗</a>` : ""}
      </div>`;
    }).join("");
  }

  function conceptToText(concept) {
    const lines = [
      `# ${concept.title}`,
      `章节：${concept.chapter}　版本：v${concept.version}`,
      "",
      "摘要：",
      concept.summary,
      "",
      "示例：",
      ...(concept.examples || []).map((item, index) => `${index + 1}. ${item.text}`),
      "",
      "待复习问题：",
      ...(concept.reviewQuestions || []).map((item, index) => `${index + 1}. ${item.text}`),
    ];
    const links = activeLinks(concept);
    if (links.length) {
      lines.push("", "关联资料：");
      links.forEach((link) => {
        const material = findMaterial(link.materialId);
        if (material) lines.push(`- ${material.title}（${material.kind}${material.chapter ? ` · ${material.chapter}` : ""}）`);
      });
    }
    if ((concept.sources || []).length) {
      lines.push("", "来源：");
      concept.sources.forEach((source) => {
        lines.push(`- ${source.title}${source.sessionDate ? `（${source.sessionDate}）` : ""} · v${source.version}`);
      });
    }
    const conflicts = (concept.conflicts || []).filter((conflict) => !conflict.acknowledgedAt);
    if (conflicts.length) {
      lines.push("", "待处理冲突：");
      conflicts.forEach((conflict) => {
        lines.push(`- ${conflict.existingLabel}：${conflict.existingValue}`);
        lines.push(`  ${conflict.incomingLabel}：${conflict.incomingValue}`);
      });
    }
    return lines.join("\n").trim();
  }

  function checklistToText() {
    const items = app.state.reviewChecklist || [];
    if (!items.length) return "复习清单为空";
    return ["课程复习清单", ...items.map((item, index) => (
      `${index + 1}. [${item.done ? "x" : " "}] ${item.text}（${item.chapter} · ${item.conceptTitle}）`
    ))].join("\n");
  }

  async function copyText(text, successMessage) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const textarea = document.createElement("textarea");
        textarea.value = text;
        textarea.style.position = "fixed";
        textarea.style.opacity = "0";
        document.body.appendChild(textarea);
        textarea.select();
        document.execCommand("copy");
        textarea.remove();
      }
      showToast(successMessage || "已复制到剪贴板");
    } catch {
      showToast("复制失败，请手动选择文本", true);
    }
  }

  async function submitImport(event) {
    event.preventDefault();
    if (app.saving) return;
    const text = $("#classText").value.trim();
    if (!text) {
      showToast("请先粘贴课堂记录", true);
      $("#classText").focus();
      return;
    }
    try {
      const data = await api("/api/imports", {
        method: "POST",
        body: {
          title: $("#importTitle").value,
          sessionDate: $("#sessionDate").value,
          chapterHint: $("#chapterHint").value,
          text,
        },
      });
      $("#classText").value = "";
      $("#importTitle").value = "";
      saveDraft();
      const result = data.importResult || {};
      const conflictText = result.conflictCount ? `，${result.conflictCount} 处冲突已并列保留` : "";
      showToast(`已整理 ${result.versionCount || 0} 个概念${conflictText}`);
      const latestImport = app.state.imports[app.state.imports.length - 1];
      const targetID = result.newConceptIds?.[0] || latestImport?.conceptIds?.[0];
      if (targetID) {
        requestAnimationFrame(() => {
          $(`#concept-${CSS.escape(targetID)}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
        });
      }
    } catch {
      // api() already reported the error and kept the draft in the form.
    }
  }

  async function submitMaterial(event) {
    event.preventDefault();
    if (app.saving) return;
    const form = event.currentTarget;
    const values = Object.fromEntries(new FormData(form).entries());
    try {
      await api("/api/materials", { method: "POST", body: values });
      form.reset();
      showToast("课程资料已加入资料库");
    } catch {
      // api() already reported the error.
    }
  }

  function toggleSummaryEditor(conceptID, editing) {
    if (editing) {
      app.editingSummaries.add(conceptID);
    } else {
      app.editingSummaries.delete(conceptID);
    }
    renderConcepts();
  }

  async function handleAction(action, target) {
    if (app.saving) return;
    const conceptID = target.dataset.id;
    const concept = findConcept(conceptID);
    if (!concept && action !== "show-sources") return;

    switch (action) {
      case "edit-summary":
        toggleSummaryEditor(conceptID, true);
        requestAnimationFrame(() => $(`#summary-${CSS.escape(conceptID)}`)?.focus());
        break;
      case "cancel-summary":
        toggleSummaryEditor(conceptID, false);
        break;
      case "save-summary": {
        const value = $(`#summary-${CSS.escape(conceptID)}`)?.value.trim();
        if (!value) {
          showToast("摘要不能为空", true);
          return;
        }
        app.editingSummaries.delete(conceptID);
        try {
          await api(`/api/concepts/${encodeURIComponent(conceptID)}`, {
            method: "PATCH",
            body: { summary: value },
          });
          showToast("摘要已保存，后续导入不会静默覆盖");
        } catch {
          // api() already reported the error.
        }
        break;
      }
      case "toggle-highlight": {
        const next = !concept.highlighted;
        const reason = next ? "学生手动标记重点" : "学生手动撤销重点，历史标记保留";
        try {
          await api(`/api/concepts/${encodeURIComponent(conceptID)}/highlight`, {
            method: "POST",
            body: { highlighted: next, reason },
          });
          showToast(next ? "已标记为重点，操作已审计" : "已撤销重点，审计记录仍保留");
        } catch {
          // api() already reported the error.
        }
        break;
      }
      case "copy-concept":
        await copyText(conceptToText(concept), "已复制概念内容");
        break;
      case "show-sources": {
        const details = $(`#sources-${CSS.escape(conceptID)}`);
        if (details) {
          details.open = true;
          details.scrollIntoView({ behavior: "smooth", block: "center" });
        }
        break;
      }
      case "acknowledge": {
        const conflictID = target.dataset.conflictId;
        try {
          await api(`/api/concepts/${encodeURIComponent(conceptID)}/conflicts/${encodeURIComponent(conflictID)}/acknowledge`, {
            method: "POST",
          });
          showToast("已确认阅读，双方说明仍完整保留");
        } catch {
          // api() already reported the error.
        }
        break;
      }
      default:
        break;
    }
  }

  function bindEvents() {
    $("#importForm").addEventListener("submit", submitImport);
    $("#materialForm").addEventListener("submit", submitMaterial);
    $("#sampleBtn").addEventListener("click", fillSample);
    $("#emptySampleBtn").addEventListener("click", () => {
      fillSample();
      $("#classText").scrollIntoView({ behavior: "smooth", block: "center" });
    });
    $("#classText").addEventListener("input", saveDraft);
    $("#importTitle").addEventListener("input", saveDraft);
    $("#chapterHint").addEventListener("input", saveDraft);

    $("#conceptSearch").addEventListener("input", (event) => {
      app.search = event.target.value;
      renderConcepts();
    });
    $("#conceptFilter").addEventListener("change", (event) => {
      app.conceptFilter = event.target.value;
      renderConcepts();
    });
    $("#reviewFilters").addEventListener("click", (event) => {
      const button = event.target.closest("[data-review-filter]");
      if (!button) return;
      app.reviewFilter = button.dataset.reviewFilter;
      $$("#reviewFilters button").forEach((item) => item.classList.toggle("active", item === button));
      renderReview();
    });

    $("#copyChecklistBtn").addEventListener("click", () => copyText(checklistToText(), "复习清单已复制"));

    $("#courseNameBtn").addEventListener("click", async () => {
      if (app.saving) return;
      const current = app.state.course?.name || "我的课程";
      const name = window.prompt("修改课程名称", current);
      if (name === null || !name.trim() || name.trim() === current) return;
      try {
        await api("/api/course", { method: "PATCH", body: { name: name.trim() } });
        showToast("课程名称已保存");
      } catch {
        // api() already reported the error.
      }
    });

    document.addEventListener("click", (event) => {
      const target = event.target.closest("[data-action]");
      if (target) {
        event.preventDefault();
        handleAction(target.dataset.action, target);
      }
    });

    document.addEventListener("change", (event) => {
      const materialToggle = event.target.closest(".material-link-toggle");
      if (materialToggle) {
        if (app.saving) {
          materialToggle.checked = !materialToggle.checked;
          return;
        }
        const conceptID = materialToggle.dataset.conceptId;
        const materialID = materialToggle.dataset.materialId;
        api(`/api/concepts/${encodeURIComponent(conceptID)}/materials/${encodeURIComponent(materialID)}`, {
          method: "PUT",
          body: { linked: materialToggle.checked },
        }).then(() => {
          showToast(materialToggle.checked ? "课程资料已关联" : "已解除关联，来源记录仍保留");
        }).catch(() => {});
        return;
      }

      const reviewToggle = event.target.closest("[data-review-id]");
      if (reviewToggle) {
        if (app.saving) {
          reviewToggle.checked = !reviewToggle.checked;
          return;
        }
        api(`/api/checklist/${encodeURIComponent(reviewToggle.dataset.conceptId)}/${encodeURIComponent(reviewToggle.dataset.reviewId)}`, {
          method: "PATCH",
          body: { done: reviewToggle.checked },
        }).then(() => {
          showToast(reviewToggle.checked ? "复习项已完成" : "已恢复为未完成");
        }).catch(() => {});
      }
    });
  }

  restoreDraft();
  bindEvents();
  loadState();
})();
