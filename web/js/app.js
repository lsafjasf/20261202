/* 应用控制器：状态管理 + 事件委托 + 工作流动作 + 并发冲突合并。原生 JS，无框架。 */
(function () {
  "use strict";
  const U = window.U;
  const Render = window.Render;
  const Modals = window.Modals;
  const API = window.API;
  const { esc, fmtTime, actionLabel, statusLabel } = U;

  const ROLE_DEFAULTS = { editor: "林岚", reviewer: "周明" };

  const state = {
    role: localStorage.getItem("wf-role") === "reviewer" ? "reviewer" : "editor",
    names: {
      editor: localStorage.getItem("wf-name-editor") || ROLE_DEFAULTS.editor,
      reviewer: localStorage.getItem("wf-name-reviewer") || ROLE_DEFAULTS.reviewer,
    },
    userName: "",
    articles: [],
    currentId: null,
    article: null,
    draft: null,
    contentMode: "edit",
    reviewForm: { action: "return", comment: "", anchors: [] },
    activeAnchorId: null,
    pendingSelection: null,
    busy: false,
    loading: false,
    remoteRevNotice: false,
    conflictChoices: {},
    confirmResolver: null,
    pollTimer: null,
  };
  state.userName = state.names[state.role];
  window.WF = { state };

  const workspaceEl = document.getElementById("workspace");
  const listEl = document.getElementById("articleList");
  const modalRoot = document.getElementById("modalRoot");
  const toastRoot = document.getElementById("toastRoot");

  // ---------- 通用 UI ----------
  function toast(message, type) {
    const el = document.createElement("div");
    el.className = `toast ${type || "info"}`;
    el.textContent = message;
    toastRoot.appendChild(el);
    setTimeout(() => {
      el.style.opacity = "0";
      el.style.transition = "opacity .25s";
      setTimeout(() => el.remove(), 260);
    }, 3400);
  }

  function openModal(html) {
    modalRoot.innerHTML = html;
    const firstInput = modalRoot.querySelector("input, textarea");
    if (firstInput && firstInput.id !== "userName") {
      setTimeout(() => firstInput.focus(), 30);
    }
  }

  function closeModal() {
    modalRoot.innerHTML = "";
    state.confirmResolver = null;
    state.pendingSelection = null;
    hideSelectionPop();
  }

  function confirmDialog(opts) {
    openModal(Modals.confirm(opts));
    return new Promise((resolve) => {
      state.confirmResolver = resolve;
    });
  }

  function renderList() {
    listEl.innerHTML = Render.articleList(state.articles, state.currentId);
  }

  function renderWorkspace() {
    workspaceEl.innerHTML = Render.workspace(state);
    autosizeTextareas();
  }

  function renderAll() {
    syncRoleUI();
    renderList();
    renderWorkspace();
  }

  function syncRoleUI() {
    document.querySelectorAll(".role-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.role === state.role);
    });
    const nameInput = document.getElementById("userName");
    if (nameInput && document.activeElement !== nameInput) nameInput.value = state.userName;
    nameInput.value = state.userName;
  }

  function autosizeTextareas() {
    workspaceEl.querySelectorAll("textarea.para-textarea").forEach((ta) => {
      ta.style.height = "auto";
      ta.style.height = `${ta.scrollHeight}px`;
    });
  }

  function autosizeOne(ta) {
    ta.style.height = "auto";
    ta.style.height = `${ta.scrollHeight}px`;
  }

  function draftFromArticle(a) {
    return { title: a.title, paragraphs: a.paragraphs.map((p) => ({ id: p.id, text: p.text })) };
  }

  async function loadList() {
    const data = await API.listArticles();
    state.articles = data.articles || [];
    renderList();
  }

  async function selectArticle(id) {
    state.currentId = id;
    state.loading = true;
    state.remoteRevNotice = false;
    state.activeAnchorId = null;
    state.reviewForm = { action: "return", comment: "", anchors: [] };
    state.contentMode = state.role === "reviewer" ? "preview" : "edit";
    renderList();
    renderWorkspace();
    try {
      const data = await API.getArticle(id);
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
    } catch (err) {
      state.article = null;
      toast(err.message || "加载文章失败", "error");
    } finally {
      state.loading = false;
      renderWorkspace();
    }
  }

  async function refreshCurrent() {
    if (!state.currentId) return;
    try {
      const data = await API.getArticle(state.currentId);
      const hadDraft = state.draft && (state.draft.title !== state.article?.title ||
        JSON.stringify(state.draft.paragraphs) !== JSON.stringify(state.article?.paragraphs));
      state.article = data.article;
      if (!hadDraft) state.draft = draftFromArticle(data.article);
      state.remoteRevNotice = false;
      renderWorkspace();
      toast("已刷新为服务器最新内容", "success");
    } catch (err) {
      toast(err.message, "error");
    }
  }

  // ---------- 审批 ----------
  async function doReview() {
    if (!state.article || state.busy) return;
    const form = state.reviewForm;
    if (!form.comment.trim()) {
      toast("请填写审批意见后再提交", "error");
      const c = document.getElementById("reviewComment");
      if (c) c.focus();
      return;
    }
    state.busy = true;
    renderWorkspace();
    try {
      const payload = {
        action: form.action,
        comment: form.comment.trim(),
        reviewer: state.userName || "审阅人",
        anchors: form.anchors.map((a) => ({
          id: a.id || "", paragraphId: a.paragraphId, quote: a.quote || "", note: a.note || "",
        })),
        baseRevision: state.article.revision,
      };
      const data = await API.addReview(state.currentId, payload);
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      state.reviewForm = { action: "return", comment: "", anchors: [] };
      state.activeAnchorId = null;
      state.remoteRevNotice = false;
      await loadList();
      renderAll();
      toast(`审批已提交：${actionLabel(payload.action)}，状态更新为「${statusLabel(data.article.status)}」，意见与 v${data.article.versionNo} 已留痕`, "success");
    } catch (err) {
      handleActionError(err, "review");
    } finally {
      state.busy = false;
      renderWorkspace();
    }
  }

  // ---------- 错误与字段级冲突 ----------
  function handleActionError(err, mode) {
    if (err.status === 409 && err.data && err.data.conflict) {
      openConflict(err.data.conflict, mode);
      return;
    }
    toast(err.message || "操作失败", "error");
  }

  function openConflict(conflict, mode) {
    state._conflict = conflict;
    state._conflictMode = mode;
    state.conflictChoices = {};
    openModal(Modals.conflict(conflict, mode, state.conflictChoices));
  }

  function conflictChoice(f) {
    if (f.change === "both") return state.conflictChoices[f.key] || "mine";
    return f.change === "server" ? "server" : "mine";
  }

  async function resolveConflict() {
    const c = state._conflict;
    const mode = state._conflictMode;
    if (!c) { closeModal(); return; }

    if (mode === "review") {
      closeModal();
      toast("正在加载服务器最新版本，随后重新提交意见…", "info");
      try {
        const data = await API.getArticle(state.currentId);
        state.article = data.article;
        state.draft = draftFromArticle(data.article);
        state.remoteRevNotice = false;
        renderWorkspace();
        await doReview();
      } catch (err) {
        toast(err.message, "error");
      }
      return;
    }

    // article：按逐字段选择合并草稿，并用冲突响应中的当前修订号作为新基线。
    const merged = {
      title: state.draft.title,
      paragraphs: state.draft.paragraphs.map((p) => ({ id: p.id, text: p.text })),
    };
    for (const f of c.fields) {
      if (f.kind === "title") {
        if (f.change === "server" || (f.change === "both" && conflictChoice(f) === "server")) {
          merged.title = f.server;
        }
      } else if (f.kind === "paragraph") {
        const adoptServer = f.change === "server" || (f.change === "both" && conflictChoice(f) === "server");
        if (!adoptServer) continue;
        const pid = f.paragraphId;
        if (f.server === "") {
          merged.paragraphs = merged.paragraphs.filter((p) => p.id !== pid);
        } else {
          const existing = merged.paragraphs.find((p) => p.id === pid);
          if (existing) existing.text = f.server;
          else merged.paragraphs.push({ id: pid, text: f.server });
        }
      }
    }
    closeModal();
    state.busy = true;
    renderWorkspace();
    try {
      const data = await API.saveArticle(state.currentId, {
        title: merged.title,
        paragraphs: merged.paragraphs,
        baseRevision: c.currentRevision,
        author: state.userName,
        note: "字段级冲突合并保存",
      });
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      state.remoteRevNotice = false;
      await loadList();
      renderAll();
      toast("字段级冲突已按选择合并，保存成功", "success");
    } catch (err) {
      if (err.status === 409 && err.data && err.data.conflict) {
        openConflict(err.data.conflict, "article");
      } else {
        toast(err.message, "error");
      }
    } finally {
      state.busy = false;
      renderWorkspace();
    }
  }

  async function resolveConflictReload() {
    const mode = state._conflictMode;
    closeModal();
    try {
      const data = await API.getArticle(state.currentId);
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      state.remoteRevNotice = false;
      renderAll();
      toast(mode === "review" ? "已重载最新文章，意见内容保留，可再次提交" : "已放弃本地修改并刷新为服务器版本", "success");
    } catch (err) {
      toast(err.message, "error");
    }
  }

  // ---------- 锚点与定位 ----------
  function showSelectionPopForCurrentSelection() {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) { hideSelectionPop(); return; }
    const text = sel.toString().trim();
    if (text.length < 2) { hideSelectionPop(); return; }
    const node = sel.anchorNode;
    const el = node && (node.nodeType === 1 ? node : node.parentElement);
    const paraEl = el && el.closest ? el.closest(".preview-para") : null;
    if (!paraEl) { hideSelectionPop(); return; }
    const pid = paraEl.dataset.pid;
    const idx = state.article.paragraphs.findIndex((p) => p.id === pid);
    state.pendingSelection = { pid, quote: text.slice(0, 200), label: `第 ${idx + 1} 段` };
    const pop = document.getElementById("selectionPop");
    const rect = sel.getRangeAt(0).getBoundingClientRect();
    pop.hidden = false;
    pop.style.position = "fixed";
    pop.style.top = `${Math.max(8, rect.top - 42)}px`;
    pop.style.left = `${Math.min(window.innerWidth - 150, Math.max(8, rect.left + rect.width / 2 - 55))}px`;
  }

  function anchorFromPreviewSelection() {
    if (!state.pendingSelection) {
      toast("请先在正文中选中文字", "info");
      return;
    }
    hideSelectionPop();
    openModal(Modals.anchorComposer(state.pendingSelection, ""));
  }

  function anchorFromTextarea(pid) {
    const ta = workspaceEl.querySelector(`.para-textarea[data-pid="${pid}"]`);
    if (!ta) return;
    const start = ta.selectionStart;
    const end = ta.selectionEnd;
    const quote = (ta.value.slice(start, end) || "").trim();
    if (quote.length < 2) {
      toast("请先在该段中用鼠标选中要定位的文字，再点击此按钮", "info");
      ta.focus();
      return;
    }
    const idx = state.draft.paragraphs.findIndex((p) => p.id === pid);
    state.pendingSelection = { pid, quote: quote.slice(0, 200), label: `第 ${idx + 1} 段` };
    openModal(Modals.anchorComposer(state.pendingSelection, ""));
  }

  function saveAnchorComposer() {
    const noteEl = document.getElementById("anchorNote");
    const note = noteEl ? noteEl.value.trim() : "";
    const sel = state.pendingSelection;
    if (!sel) { closeModal(); return; }
    state.reviewForm.anchors.push({
      id: U.uid("anc"),
      paragraphId: sel.pid,
      quote: sel.quote,
      note: note || "问题位置，请审阅此处",
      createdAt: new Date().toISOString(),
    });
    closeModal();
    renderWorkspace();
    toast("已加入问题定位，提交审批后随意见保存", "success");
  }

  function removeAnchor(index) {
    state.reviewForm.anchors.splice(index, 1);
    renderWorkspace();
  }

  function locateAnchor(anchorId) {
    const all = Render.collectAnchors(state.article, state.reviewForm.anchors);
    const an = all.find((x) => x.id === anchorId);
    if (!an) return;
    state.activeAnchorId = anchorId;

    const ta = workspaceEl.querySelector(`.para-textarea[data-pid="${an.paragraphId}"]`);
    if (ta) {
      const row = document.getElementById(`para-row-${an.paragraphId}`);
      ta.scrollIntoView({ behavior: "smooth", block: "center" });
      if (row) { row.classList.add("pulse"); setTimeout(() => row.classList.remove("pulse"), 1800); }
      ta.focus();
      if (an.quote) {
        const idx = ta.value.indexOf(an.quote);
        if (idx >= 0) ta.setSelectionRange(idx, idx + an.quote.length);
      }
      return;
    }

    if (state.contentMode !== "preview") {
      state.contentMode = "preview";
      renderWorkspace();
    }
    requestAnimationFrame(() => {
      const mark = workspaceEl.querySelector(`.anchor-mark[data-aid="${anchorId}"]`);
      const para = document.getElementById(`preview-para-${an.paragraphId}`);
      (mark || para).scrollIntoView({ behavior: "smooth", block: "center" });
      if (mark) mark.classList.add("active");
      if (para) { para.classList.add("pulse"); setTimeout(() => para.classList.remove("pulse"), 1800); }
    });
  }

  function locateIssue(pid) {
    state.activeAnchorId = null;
    const ta = workspaceEl.querySelector(`.para-textarea[data-pid="${pid}"]`);
    if (ta) {
      const row = document.getElementById(`para-row-${pid}`);
      ta.scrollIntoView({ behavior: "smooth", block: "center" });
      if (row) { row.classList.add("pulse"); setTimeout(() => row.classList.remove("pulse"), 1800); }
      ta.focus();
      return;
    }
    if (state.contentMode !== "preview") { state.contentMode = "preview"; renderWorkspace(); }
    requestAnimationFrame(() => {
      const para = document.getElementById(`preview-para-${pid}`);
      if (para) {
        para.scrollIntoView({ behavior: "smooth", block: "center" });
        para.classList.add("pulse");
        setTimeout(() => para.classList.remove("pulse"), 1800);
      }
    });
  }

  // ---------- 版本历史与回退 ----------
  function openHistory() {
    if (!state.article) return;
    openModal(Modals.history(state.article));
  }

  function toggleVersionSnapshot(no) {
    const el = document.getElementById(`snapshot-${no}`);
    if (el) el.hidden = !el.hidden;
  }

  async function onRollback(no) {
    if (!state.article) return;
    const target = state.article.versions.find((v) => v.no === no);
    if (!target) return;
    const ok = await confirmDialog({
      title: `回退到 v${no}`,
      message: `将以 v${no}（${target.kind === "create" ? "创建" : target.note || kindLabelSafe(target.kind)}）的内容快照生成一个新版本，文章状态回到「草稿」并需重新提交。当前版本、全部历史版本与审批意见都会保留。`,
      confirmText: `回退到 v${no}`, danger: true,
    });
    if (!ok) { openHistory(); return; }
    try {
      const data = await API.rollback(state.currentId, {
        targetVersion: no,
        baseRevision: state.article.revision,
        author: state.userName,
      });
      closeModal();
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      state.reviewForm = { action: "return", comment: "", anchors: [] };
      await loadList();
      renderAll();
      toast(`已回退：基于 v${no} 生成新版本 v${data.article.versionNo}，历史完整保留`, "success");
    } catch (err) {
      if (err.status === 409 && err.data && err.data.conflict) {
        toast("版本在你操作期间被更新，已刷新历史", "error");
        await refreshCurrentSilent();
        openHistory();
      } else {
        toast(err.message, "error");
        openHistory();
      }
    }
  }

  async function refreshCurrentSilent() {
    try {
      const data = await API.getArticle(state.currentId);
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      renderWorkspace();
    } catch (_) { /* ignore */ }
  }

  function kindLabelSafe(kind) { return U.kindLabel(kind); }

  function scrollToId(id) {
    const el = document.getElementById(id);
    if (el) el.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function hideSelectionPop() {
    const pop = document.getElementById("selectionPop");
    if (pop) { pop.hidden = true; pop.style.top = ""; pop.style.left = ""; }
  }

  // ---------- 初始化 ----------
  async function init() {
    bindEvents();
    syncRoleUI();
    try {
      await loadList();
      const hashId = (location.hash || "").replace("#article=", "");
      const target = state.articles.find((a) => a.id === hashId) || state.articles[0];
      if (target) await selectArticle(target.id);
      else renderWorkspace();
    } catch (err) {
      workspaceEl.innerHTML = `<div class="empty-state"><div class="empty-icon">⚠️</div><h3>无法连接后端服务</h3><p>${esc(err.message)}</p><p>请在项目根目录运行 <code>go run .</code>（默认端口 8080）后刷新页面。</p></div>`;
    }
    startPolling();
  }

  function startPolling() {
    setInterval(async () => {
      if (document.hidden || modalRoot.innerHTML) return;
      try {
        const data = await API.listArticles();
        state.articles = data.articles || [];
        renderList();
        const cur = state.articles.find((a) => a.id === state.currentId);
        if (cur && state.article && cur.revision !== state.article.revision) {
          if (!state.remoteRevNotice) {
            state.remoteRevNotice = true;
            renderWorkspace();
          }
        }
      } catch (_) { /* 轮询静默失败 */ }
    }, 8000);
  }

  document.addEventListener("DOMContentLoaded", init);

  // ---------- 事件绑定（委托） ----------
  function bindEvents() {
    document.addEventListener("click", onDocumentClick);
    document.addEventListener("input", onDocumentInput);
    document.addEventListener("change", onDocumentChange);
    document.addEventListener("keydown", onDocumentKeydown);
    document.addEventListener("mouseup", onSelectionMouseUp);
    document.addEventListener("keyup", onSelectionMouseUp);
    document.addEventListener("mousedown", (e) => {
      const pop = document.getElementById("selectionPop");
      if (pop && !pop.hidden && !pop.contains(e.target)) hideSelectionPop();
    });

    document.querySelectorAll(".role-btn").forEach((btn) => {
      btn.addEventListener("click", () => switchRole(btn.dataset.role));
    });
    document.getElementById("userName").addEventListener("input", (e) => {
      state.userName = e.target.value;
      localStorage.setItem(`wf-name-${state.role}`, e.target.value);
    });
    document.getElementById("newArticleBtn").addEventListener("click", () => openModal(Modals.createArticle()));
    document.getElementById("resetBtn").addEventListener("click", onReset);
  }

  function onDocumentClick(e) {
    const mark = e.target.closest ? e.target.closest(".anchor-mark") : null;
    if (mark) { locateAnchor(mark.dataset.aid); return; }

    const el = e.target.closest ? e.target.closest("[data-action]") : null;
    if (!el) return;
    const action = el.dataset.action;

    if (action === "close-modal-mask" && e.target !== el) return; // 点击弹窗内部

    switch (action) {
      case "select-article": selectArticle(el.dataset.id); break;
      case "new-article": openModal(Modals.createArticle()); break;
      case "create-article": onCreateArticle(); break;
      case "close-modal": closeModal(); break;
      case "close-modal-mask": closeModal(); break;
      case "confirm-ok":
        if (state.confirmResolver) { const r = state.confirmResolver; state.confirmResolver = null; closeModal(); r(true); }
        break;
      case "confirm-cancel":
        if (state.confirmResolver) { const r = state.confirmResolver; state.confirmResolver = null; closeModal(); r(false); }
        break;
      case "refresh": refreshCurrent(); break;
      case "goto-timeline": scrollToId("timelineCard"); break;
      case "open-history": openHistory(); break;
      case "toggle-version": toggleVersionSnapshot(Number(el.dataset.no)); break;
      case "rollback": onRollback(Number(el.dataset.no)); break;
      case "set-mode": setContentMode(el.dataset.mode); break;
      case "append-paragraph": appendParagraph(null); break;
      case "add-paragraph": appendParagraph(el.dataset.pid); break;
      case "delete-paragraph": deleteParagraph(el.dataset.pid); break;
      case "anchor-from-textarea": anchorFromTextarea(el.dataset.pid); break;
      case "anchor-selection": anchorFromPreviewSelection(); break;
      case "save-anchor": saveAnchorComposer(); break;
      case "remove-anchor": removeAnchor(Number(el.dataset.index)); break;
      case "locate-anchor": locateAnchor(el.dataset.aid); break;
      case "locate-issue": locateIssue(el.dataset.pid); break;
      case "save-draft": doSave(false); break;
      case "submit-article": doSave(true); break;
      case "submit-review": doReview(); break;
      case "conflict-resolve": resolveConflict(); break;
      case "conflict-reload": resolveConflictReload(); break;
      case "conflict-history": closeModal(); openHistory(); break;
      default: break;
    }
  }

  function onDocumentInput(e) {
    const t = e.target;
    if (t.id === "titleInput" && state.draft) {
      state.draft.title = t.value;
    } else if (t.classList && t.classList.contains("para-textarea")) {
      const pid = t.dataset.pid;
      const p = state.draft && state.draft.paragraphs.find((x) => x.id === pid);
      if (p) { p.text = t.value; autosizeOne(t); }
    } else if (t.id === "reviewComment") {
      state.reviewForm.comment = t.value;
    }
  }

  function onDocumentChange(e) {
    const t = e.target;
    if (t.name === "reviewAction") {
      state.reviewForm.action = t.value;
    } else if (t.dataset && t.dataset.conflictKey) {
      state.conflictChoices[t.dataset.conflictKey] = t.value;
    }
  }

  function onDocumentKeydown(e) {
    if (e.key === "Escape" && modalRoot.innerHTML) { closeModal(); return; }
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      if (e.target.id === "reviewComment") { e.preventDefault(); doReview(); }
      else if (e.target.classList && e.target.classList.contains("para-textarea")) { e.preventDefault(); doSave(false); }
    }
  }

  function onSelectionMouseUp() {
    showSelectionPopForCurrentSelection();
  }

  function switchRole(role) {
    if (state.role === role) return;
    state.role = role;
    localStorage.setItem("wf-role", role);
    state.userName = state.names[role];
    if (!state.names[role] || state.names[role] === ROLE_DEFAULTS[role === "editor" ? "reviewer" : "editor"]) {
      state.names[role] = ROLE_DEFAULTS[role];
      state.userName = ROLE_DEFAULTS[role];
    }
    state.contentMode = role === "reviewer" ? "preview" : "edit";
    syncRoleUI();
    renderWorkspace();
  }

  function setContentMode(mode) {
    state.contentMode = mode;
    renderWorkspace();
  }

  // ---------- 文章与草稿操作 ----------
  function appendParagraph(afterPid) {
    if (!state.draft) return;
    const np = { id: U.uid("p"), text: "" };
    if (!afterPid) state.draft.paragraphs.push(np);
    else {
      const idx = state.draft.paragraphs.findIndex((p) => p.id === afterPid);
      state.draft.paragraphs.splice(idx + 1, 0, np);
    }
    renderWorkspace();
    const ta = workspaceEl.querySelector(`.para-textarea[data-pid="${np.id}"]`);
    if (ta) { ta.focus(); autosizeOne(ta); }
  }

  function deleteParagraph(pid) {
    if (!state.draft || state.draft.paragraphs.length <= 1) return;
    state.draft.paragraphs = state.draft.paragraphs.filter((p) => p.id !== pid);
    renderWorkspace();
    toast("已删除段落（保存后生效；历史意见锚点仍保留在审批记录中）", "info");
  }

  function buildContentPayload() {
    return {
      title: state.draft.title,
      paragraphs: state.draft.paragraphs.map((p) => ({ id: p.id, text: p.text })),
      baseRevision: state.article.revision,
      author: state.userName,
    };
  }

  async function doSave(submit) {
    if (!state.article || state.busy) return;
    if (!state.draft.title.trim()) { toast("标题不能为空", "error"); return; }
    state.busy = true;
    renderWorkspace();
    try {
      const payload = buildContentPayload();
      payload.note = submit ? "提交审批" : "编辑保存";
      const data = submit
        ? await API.submitArticle(state.currentId, payload)
        : await API.saveArticle(state.currentId, payload);
      state.article = data.article;
      state.draft = draftFromArticle(data.article);
      state.remoteRevNotice = false;
      await loadList();
      renderAll();
      if (submit) {
        toast(`已提交审批：v${data.article.versionNo}，AI 分析与问题位置已生成`, "success");
        if (state.role === "editor") toast("可切换到「审阅人」身份进行审批", "info");
      } else {
        toast(`草稿已保存，生成版本 v${data.article.versionNo}`, "success");
      }
    } catch (err) {
      handleActionError(err, "article");
    } finally {
      state.busy = false;
      renderWorkspace();
    }
  }

  async function onCreateArticle() {
    const titleEl = document.getElementById("newTitle");
    const bodyEl = document.getElementById("newBody");
    const title = titleEl.value.trim();
    if (!title) { toast("请填写文章标题", "error"); titleEl.focus(); return; }
    const paragraphs = bodyEl.value.split(/\n+/).map((t) => t.trim()).filter(Boolean)
      .map((text) => ({ text }));
    try {
      const data = await API.createArticle({ title, paragraphs, owner: state.userName });
      closeModal();
      state.role = "editor";
      localStorage.setItem("wf-role", "editor");
      state.contentMode = "edit";
      await loadList();
      await selectArticle(data.article.id);
      toast("文章已创建（v1 草稿）", "success");
    } catch (err) {
      toast(err.message, "error");
    }
  }

  async function onReset() {
    const ok = await confirmDialog({
      title: "重置演示数据",
      message: "将清空 data/store.json 中的当前状态，并恢复内置的三篇演示文章（含退回锚点、待审阅分析与已通过流程）。确定继续吗？",
      confirmText: "重置", danger: true,
    });
    if (!ok) return;
    try {
      await API.reset();
      closeModal();
      state.reviewForm = { action: "return", comment: "", anchors: [] };
      await loadList();
      await selectArticle("art-demo-001");
      toast("演示数据已重置", "success");
    } catch (err) {
      toast(err.message, "error");
    }
  }
})();
