(function () {
  "use strict";

  const E = window.TaskMap.engine;
  const V = window.TaskMap.view;

  const state = {
    project: null,
    current: null,
    graph: null,
    displayGraph: null,
    inputs: null,
    history: [],
    lastRun: null,
    selected: null,
    cycle: null,
    replacement: null,
    dirty: false,
    mode: "edit",
    previewRevision: null,
    previewGraph: null,
    currentDiff: null,
    selectedHistoryID: null,
    saving: false,
    extracting: false
  };

  const dom = {};
  let drag = null;
  let toastTimer = null;
  let resizeTimer = null;

  document.addEventListener("DOMContentLoaded", boot);

  async function boot() {
    cacheDOM();
    bindEvents();
    try {
      const data = await api("/api/state");
      applyServerState(data);
      renderAll();
    } catch (error) {
      showToast(error.message || "无法载入工作区", "error");
      setGraphMeta("载入失败，请刷新页面重试");
    }
  }

  function cacheDOM() {
    const ids = [
      "projectName", "extractForm", "requirementInput", "taskListInput", "documentsInput",
      "extractButton", "extractButtonLabel", "lastRunText", "historyMiniButton", "historyNav",
      "graphTitle", "versionBadge", "saveState", "graphMeta", "layoutButton",
      "addDependencyButton", "saveButton", "cycleBanner", "cycleBannerText", "focusCycleButton",
      "replaceBanner", "reviewReplacementButton", "previewBanner", "previewTitle", "backToDraftButton",
      "graphShell", "canvasMode", "graphViewport", "graphCanvas", "levelLayer", "edgeLayer",
      "nodeLayer", "emptyState", "selectionPanel", "dependencyModal", "dependencyForm",
      "dependencyFrom", "dependencyTo", "dependencyLabel", "dependencyError", "diffModal",
      "diffModalSubtitle", "blockerList", "diffVersions", "diffContent", "loadCurrentButton",
      "historyModal", "revisionList", "revisionDetail", "toast", "loadingOverlay", "helpButton"
    ];
    for (const id of ids) dom[id] = document.getElementById(id);
  }

  function applyServerState(data) {
    state.project = data.project;
    state.current = data.current;
    state.graph = E.cloneGraph(data.draft);
    state.inputs = data.inputs;
    state.history = data.history || [];
    state.lastRun = data.lastRun || null;
    state.selected = null;
    state.mode = "edit";
    state.previewRevision = null;
    state.previewGraph = null;
    state.dirty = false;
    dom.requirementInput.value = data.inputs?.requirement || "";
    dom.taskListInput.value = data.inputs?.taskList || "";
    dom.documentsInput.value = data.inputs?.documents || "";
    dom.projectName.textContent = data.project?.name || "未命名项目";
    updateLastRun();
  }

  function updateLastRun() {
    if (!state.lastRun) {
      dom.lastRunText.textContent = "等待提取";
      return;
    }
    dom.lastRunText.textContent = `上次提取 · ${E.formatDate(state.lastRun.createdAt, true)} · ${state.lastRun.durationMs}ms`;
  }

  function renderAll() {
    state.displayGraph = state.mode === "readonly" ? state.previewGraph : state.graph;
    if (!state.displayGraph) state.displayGraph = { tasks: [], dependencies: [] };
    state.cycle = E.findCycle(state.displayGraph);
    state.replacement = state.mode === "edit" && state.current
      ? E.compareTaskIdentity(state.current.graph, state.graph)
      : { added: [], removed: [], changed: [], total: 0 };
    state.dirty = state.mode === "edit" && state.current
      ? !sameGraph(state.current.graph, state.graph)
      : false;
    if (state.selected) {
      if (state.selected.kind === "edge" && !(state.displayGraph.dependencies || []).some((dep) => dep.id === state.selected.id)) {
        state.selected = null;
      }
      if (state.selected?.kind === "task" && !E.taskById(state.displayGraph, state.selected.id)) {
        state.selected = null;
      }
    }
    renderHeader();
    V.renderGraph({
      graph: state.displayGraph,
      cycle: state.cycle,
      selected: state.selected,
      mode: state.mode
    });
    V.renderSelection(dom.selectionPanel, state.displayGraph, state.selected, state.mode);
  }

  function renderHeader() {
    const graph = state.displayGraph || { tasks: [], dependencies: [] };
    const stats = E.graphStats(graph);
    const revision = state.mode === "readonly" ? state.previewRevision : state.current;
    dom.graphTitle.textContent = state.mode === "readonly" ? "历史依赖快照" : "任务依赖关系";
    dom.versionBadge.textContent = revision?.label || "—";
    dom.graphMeta.textContent = `${stats.tasks} 个任务 · ${stats.dependencies} 条依赖 · ${stats.levels} 个层级`;
    dom.saveState.className = "save-state";

    if (state.mode === "readonly") {
      dom.saveState.innerHTML = "<span class=\"state-dot\"></span>只读快照";
      dom.saveState.classList.add("dirty");
      dom.canvasMode.className = "canvas-mode readonly";
      dom.canvasMode.innerHTML = "<span></span>只读模式";
    } else if (state.cycle) {
      dom.saveState.innerHTML = "<span class=\"state-dot\"></span>循环阻断";
      dom.saveState.classList.add("blocked");
      dom.canvasMode.className = "canvas-mode";
      dom.canvasMode.innerHTML = "<span></span>编辑模式";
    } else if (state.replacement?.total) {
      dom.saveState.innerHTML = "<span class=\"state-dot\"></span>任务已变更";
      dom.saveState.classList.add("dirty");
      dom.canvasMode.className = "canvas-mode";
      dom.canvasMode.innerHTML = "<span></span>编辑模式";
    } else if (state.dirty) {
      dom.saveState.innerHTML = "<span class=\"state-dot\"></span>未保存";
      dom.saveState.classList.add("dirty");
      dom.canvasMode.className = "canvas-mode";
      dom.canvasMode.innerHTML = "<span></span>编辑模式";
    } else {
      dom.saveState.innerHTML = "<span class=\"state-dot\"></span>已保存";
      dom.canvasMode.className = "canvas-mode";
      dom.canvasMode.innerHTML = "<span></span>编辑模式";
    }

    dom.cycleBanner.hidden = !state.cycle || state.mode === "readonly";
    if (state.cycle) {
      dom.cycleBannerText.textContent = `${state.cycle.codes.join(" → ")}，修正前保存会被服务端阻断。`;
    }
    dom.replaceBanner.hidden = !state.replacement?.total || state.mode === "readonly";
    if (state.replacement?.total) {
      const bits = [];
      if (state.replacement.added.length) bits.push(`新增 ${state.replacement.added.length}`);
      if (state.replacement.removed.length) bits.push(`移除 ${state.replacement.removed.length}`);
      if (state.replacement.changed.length) bits.push(`替换 ${state.replacement.changed.length}`);
      dom.replaceBanner.querySelector("span:not(.notice-icon)").textContent = `${bits.join("，")}；保存时将被版本校验拦截。`;
    }
    dom.previewBanner.hidden = state.mode !== "readonly";
    if (state.mode === "readonly") {
      dom.previewTitle.textContent = `正在查看 ${state.previewRevision?.label || "历史"} 历史快照`;
    }
    dom.graphShell.classList.toggle("readonly", state.mode === "readonly");
    dom.layoutButton.disabled = state.mode === "readonly";
    dom.addDependencyButton.disabled = state.mode === "readonly" || (graph.tasks || []).length < 2;
    dom.saveButton.disabled = state.mode === "readonly" || state.saving;
  }

  function sameGraph(a, b) {
    return JSON.stringify(normalizeGraph(a)) === JSON.stringify(normalizeGraph(b));
  }

  function normalizeGraph(graph) {
    return {
      tasks: (graph?.tasks || []).map((task) => ({
        id: task.id, code: task.code, title: task.title, stage: task.stage,
        module: task.module, owner: task.owner, summary: task.summary,
        position: { x: Math.round(task.position?.x || 0), y: Math.round(task.position?.y || 0) }
      })).sort((a, b) => a.id.localeCompare(b.id)),
      dependencies: (graph?.dependencies || []).map((dep) => ({
        id: dep.id, from: dep.from, to: dep.to, type: dep.type, label: dep.label
      })).sort((a, b) => a.id.localeCompare(b.id))
    };
  }

  function setGraphMeta(text) {
    dom.graphMeta.textContent = text;
  }

  async function api(path, options = {}) {
    const request = { ...options, headers: { ...(options.headers || {}) } };
    if (request.body && typeof request.body !== "string") {
      request.headers["Content-Type"] = "application/json";
      request.body = JSON.stringify(request.body);
    }
    const response = await fetch(path, request);
    let payload = null;
    try {
      payload = await response.json();
    } catch (_) {
      payload = {};
    }
    if (!response.ok) {
      const error = new Error(payload.message || "请求失败");
      error.status = response.status;
      error.payload = payload;
      throw error;
    }
    return payload;
  }

  function showToast(message, kind = "") {
    clearTimeout(toastTimer);
    dom.toast.textContent = message;
    dom.toast.className = `toast ${kind} show`;
    toastTimer = setTimeout(() => {
      dom.toast.className = "toast";
    }, 2800);
  }

  function bindEvents() {
    dom.extractForm.addEventListener("submit", handleExtract);
    dom.saveButton.addEventListener("click", handleSave);
    dom.layoutButton.addEventListener("click", handleLayout);
    dom.addDependencyButton.addEventListener("click", openDependencyModal);
    dom.dependencyForm.addEventListener("submit", handleAddDependency);
    dom.nodeLayer.addEventListener("pointerdown", onNodePointerDown);
    dom.nodeLayer.addEventListener("keydown", onNodeKeyDown);
    dom.edgeLayer.addEventListener("click", onEdgeClick);
    dom.selectionPanel.addEventListener("click", onSelectionPanelClick);
    dom.focusCycleButton.addEventListener("click", () => V.focusCycle(state.cycle));
    dom.reviewReplacementButton.addEventListener("click", handleSave);
    dom.backToDraftButton.addEventListener("click", backToDraft);
    dom.historyNav.addEventListener("click", openHistory);
    dom.historyMiniButton.addEventListener("click", openHistory);
    dom.loadCurrentButton.addEventListener("click", loadCurrentRevision);
    dom.helpButton.addEventListener("click", showHelp);
    document.querySelectorAll("[data-close-modal]").forEach((element) => {
      element.addEventListener("click", () => closeModal(element.dataset.closeModal));
    });
    dom.revisionList.addEventListener("click", (event) => {
      const item = event.target.closest("[data-history-id]");
      if (item) loadHistoryDetail(item.dataset.historyId);
    });
    dom.revisionDetail.addEventListener("click", (event) => {
      const button = event.target.closest("[data-view-revision]");
      if (button) viewHistoryRevision(button.dataset.viewRevision);
    });
    window.addEventListener("pointermove", onNodePointerMove);
    window.addEventListener("pointerup", onNodePointerUp);
    window.addEventListener("pointercancel", endDrag);
    window.addEventListener("resize", onResize);
    window.addEventListener("keydown", onWindowKeyDown);
    dom.graphViewport.addEventListener("scroll", hideSelectionHint, { passive: true });
  }

  async function handleExtract(event) {
    event.preventDefault();
    if (state.extracting) return;
    const source = {
      requirement: dom.requirementInput.value.trim(),
      taskList: dom.taskListInput.value.trim(),
      documents: dom.documentsInput.value.trim()
    };
    if (!source.requirement) {
      showToast("请先填写需求描述", "error");
      dom.requirementInput.focus();
      return;
    }
    if (!source.taskList) {
      showToast("请至少填写一项任务", "error");
      dom.taskListInput.focus();
      return;
    }

    state.extracting = true;
    dom.extractButton.disabled = true;
    dom.extractButtonLabel.textContent = "正在梳理依赖…";
    dom.loadingOverlay.hidden = false;
    const minimumWait = new Promise((resolve) => setTimeout(resolve, 520));
    try {
      const [data] = await Promise.all([
        api("/api/extract", { method: "POST", body: source }),
        minimumWait
      ]);
      state.graph = E.cloneGraph(data.draft);
      state.inputs = data.inputs;
      state.lastRun = data.run;
      state.mode = "edit";
      state.previewRevision = null;
      state.previewGraph = null;
      state.selected = null;
      state.currentDiff = null;
      state.dirty = true;
      updateLastRun();
      renderAll();
      const warnings = data.run?.warnings?.length || 0;
      showToast(`已生成 ${data.draft.tasks.length} 个任务、${data.draft.dependencies.length} 条依赖${warnings ? `，${warnings} 条提示` : ""}`, "success");
    } catch (error) {
      showToast(error.message || "依赖提取失败", "error");
    } finally {
      state.extracting = false;
      dom.extractButton.disabled = false;
      dom.extractButtonLabel.textContent = "提取依赖关系";
      dom.loadingOverlay.hidden = true;
    }
  }

  async function handleSave() {
    if (state.mode === "readonly" || state.saving || !state.current) return;
    state.saving = true;
    const label = dom.saveButton.querySelector("span");
    const previousLabel = label.textContent;
    label.textContent = "版本校验中…";
    renderHeader();
    try {
      const result = await api("/api/revisions", {
        method: "POST",
        body: {
          baseRevisionId: state.current.id,
          graph: state.graph
        }
      });
      const data = await api("/api/state");
      applyServerState(data);
      renderAll();
      if (result.unchanged) {
        showToast("工作区与当前版本一致，无需新建版本");
      } else {
        showToast(`已保存为 ${result.revision.label}，历史版本已归档`, "success");
      }
    } catch (error) {
      if (error.status === 422 && error.payload) {
        state.currentDiff = error.payload;
        renderAll();
        openDiff(error.payload);
      } else if (error.status === 409) {
        showToast("版本已变化，正在重新载入最新工作区", "error");
        try {
          const data = await api("/api/state");
          applyServerState(data);
          renderAll();
        } catch (_) {
          showToast(error.message, "error");
        }
      } else {
        showToast(error.message || "保存失败", "error");
      }
    } finally {
      state.saving = false;
      if (label) label.textContent = previousLabel || "保存版本";
      renderHeader();
    }
  }

  function handleLayout() {
    if (state.mode === "readonly") return;
    state.graph = E.layoutGraph(state.graph);
    state.selected = null;
    renderAll();
    showToast("已按任务层级重新整理布局");
  }

  function openDependencyModal() {
    if (state.mode === "readonly") return;
    const tasks = state.graph.tasks || [];
    if (tasks.length < 2) {
      showToast("至少需要两个任务才能补充依赖", "error");
      return;
    }
    const options = tasks.map((task) =>
      `<option value="${E.escapeHTML(task.id)}">${E.escapeHTML(task.code)} · ${E.escapeHTML(task.title)}</option>`
    ).join("");
    dom.dependencyFrom.innerHTML = options;
    dom.dependencyTo.innerHTML = options;
    dom.dependencyFrom.value = tasks[0].id;
    dom.dependencyTo.value = tasks[1].id;
    dom.dependencyLabel.value = "";
    dom.dependencyError.hidden = true;
    dom.dependencyForm.querySelector('input[value="finish_to_start"]').checked = true;
    dom.dependencyModal.hidden = false;
    setTimeout(() => dom.dependencyFrom.focus(), 30);
  }

  function handleAddDependency(event) {
    event.preventDefault();
    const from = dom.dependencyFrom.value;
    const to = dom.dependencyTo.value;
    if (from === to) {
      dom.dependencyError.textContent = "起点和终点不能是同一个任务";
      dom.dependencyError.hidden = false;
      return;
    }
    if ((state.graph.dependencies || []).some((dep) => dep.from === from && dep.to === to)) {
      dom.dependencyError.textContent = "这两个任务之间已存在同方向依赖";
      dom.dependencyError.hidden = false;
      return;
    }
    const type = dom.dependencyForm.querySelector('input[name="dependencyType"]:checked')?.value || "finish_to_start";
    const customLabel = dom.dependencyLabel.value.trim();
    const typeInfo = E.dependencyType(type);
    const dep = {
      id: `edge-local-${Date.now()}`,
      from,
      to,
      type,
      label: customLabel || typeInfo.short
    };
    state.graph.dependencies.push(dep);
    state.selected = { kind: "edge", id: dep.id };
    closeModal("dependency");
    renderAll();
    if (state.cycle) {
      showToast(`依赖已添加，并形成循环：${state.cycle.codes.join(" → ")}`, "error");
    } else {
      showToast("依赖已添加，尚未保存");
    }
  }

  function onEdgeClick(event) {
    const edge = event.target.closest(".edge");
    if (!edge) return;
    const depId = edge.dataset.depId;
    if (!depId) return;
    state.selected = { kind: "edge", id: depId };
    V.renderGraph({
      graph: state.displayGraph,
      cycle: state.cycle,
      selected: state.selected,
      mode: state.mode
    });
    V.renderSelection(dom.selectionPanel, state.displayGraph, state.selected, state.mode);
  }

  function onSelectionPanelClick(event) {
    if (event.target.closest("[data-close-selection]")) {
      state.selected = null;
      renderAll();
      return;
    }
    const deleteButton = event.target.closest("[data-delete-edge]");
    if (deleteButton) {
      deleteDependency(deleteButton.dataset.deleteEdge);
      return;
    }
    const focusButton = event.target.closest("[data-focus-edge]");
    if (focusButton) focusEdge(focusButton.dataset.focusEdge);
  }

  function deleteDependency(depId) {
    if (state.mode === "readonly") return;
    state.graph.dependencies = (state.graph.dependencies || []).filter((dep) => dep.id !== depId);
    state.selected = null;
    renderAll();
    showToast(state.cycle ? "依赖已删除，但仍存在其他循环" : "依赖已删除，循环风险已重新校验");
  }

  function focusEdge(depId) {
    const group = document.querySelector(`.edge[data-dep-id="${CSS.escape(depId)}"]`);
    const viewport = dom.graphViewport;
    if (!group || !viewport) return;
    const path = group.querySelector(".edge-hit");
    if (!path) return;
    const box = path.getBoundingClientRect();
    const view = viewport.getBoundingClientRect();
    viewport.scrollBy({
      left: box.left - view.left - view.width / 2 + box.width / 2,
      top: box.top - view.top - view.height / 2 + box.height / 2,
      behavior: "smooth"
    });
  }

  function onNodePointerDown(event) {
    if (event.button !== 0) return;
    const node = event.target.closest(".task-node");
    if (!node) return;
    const task = E.taskById(state.graph, node.dataset.taskId);
    if (!task) return;
    if (state.mode === "readonly") {
      state.selected = { kind: "task", id: task.id };
      renderAll();
      return;
    }
    drag = {
      node,
      task,
      pointerId: event.pointerId,
      startClientX: event.clientX,
      startClientY: event.clientY,
      startX: task.position.x,
      startY: task.position.y,
      moved: false
    };
    node.classList.add("dragging");
    try { node.setPointerCapture(event.pointerId); } catch (_) { /* pointer capture is optional */ }
    event.preventDefault();
  }

  function onNodePointerMove(event) {
    if (!drag || event.pointerId !== drag.pointerId) return;
    const dx = event.clientX - drag.startClientX;
    const dy = event.clientY - drag.startClientY;
    if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
    if (!drag.moved) return;
    const maxX = Math.max(16, dom.graphCanvas.clientWidth - E.NODE_WIDTH - 16);
    const maxY = Math.max(54, dom.graphCanvas.clientHeight - E.NODE_HEIGHT - 16);
    drag.task.position.x = Math.round(Math.min(maxX, Math.max(16, drag.startX + dx)));
    drag.task.position.y = Math.round(Math.min(maxY, Math.max(54, drag.startY + dy)));
    drag.node.style.left = `${drag.task.position.x}px`;
    drag.node.style.top = `${drag.task.position.y}px`;
  }

  function onNodePointerUp(event) {
    if (!drag || event.pointerId !== drag.pointerId) return;
    const finished = drag;
    endDrag();
    state.selected = { kind: "task", id: finished.task.id };
    if (finished.moved) {
      showToast("节点位置已更新，保存后写入新版本");
    }
    renderAll();
  }

  function endDrag() {
    if (!drag) return;
    drag.node.classList.remove("dragging");
    try { drag.node.releasePointerCapture(drag.pointerId); } catch (_) { /* noop */ }
    drag = null;
  }

  function onNodeKeyDown(event) {
    if (event.key !== "Enter" && event.key !== " ") return;
    const node = event.target.closest(".task-node");
    if (!node) return;
    event.preventDefault();
    state.selected = { kind: "task", id: node.dataset.taskId };
    renderAll();
  }

  function hideSelectionHint() {
    const hint = document.querySelector(".drop-hint");
    if (hint) hint.style.opacity = "0";
  }

  function onWindowKeyDown(event) {
    if (event.key === "Escape") {
      if (!dom.dependencyModal.hidden) return closeModal("dependency");
      if (!dom.diffModal.hidden) return closeModal("diff");
      if (!dom.historyModal.hidden) return closeModal("history");
      if (state.selected) {
        state.selected = null;
        renderAll();
      }
      return;
    }
    const tag = document.activeElement?.tagName;
    const editing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
    if (!editing && (event.key === "Delete" || event.key === "Backspace") &&
        state.selected?.kind === "edge" && state.mode === "edit") {
      event.preventDefault();
      deleteDependency(state.selected.id);
    }
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      handleSave();
    }
  }

  function onResize() {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      V.renderGraph({
        graph: state.displayGraph,
        cycle: state.cycle,
        selected: state.selected,
        mode: state.mode
      });
      V.renderSelection(dom.selectionPanel, state.displayGraph, state.selected, state.mode);
    }, 110);
  }

  function showHelp() {
    showToast("拖动节点调整位置 · 点击连线删除 · 用“补充依赖”建立新关系 · ⌘/Ctrl+S 保存");
  }

  function closeModal(name) {
    const modal = {
      dependency: dom.dependencyModal,
      diff: dom.diffModal,
      history: dom.historyModal
    }[name];
    if (modal) modal.hidden = true;
  }

  function backToDraft() {
    state.mode = "edit";
    state.previewRevision = null;
    state.previewGraph = null;
    state.selected = null;
    renderAll();
  }

  async function loadCurrentRevision() {
    if (!state.current) return;
    closeModal("diff");
    try {
      await api("/api/revisions", {
        method: "POST",
        body: { baseRevisionId: state.current.id, graph: state.current.graph }
      });
      const data = await api("/api/state");
      applyServerState(data);
      renderAll();
      showToast(`已载入 ${state.current.label}，工作区已恢复`, "success");
    } catch (error) {
      state.graph = E.cloneGraph(state.current.graph);
      state.inputs = state.current.source;
      dom.requirementInput.value = state.inputs.requirement || "";
      dom.taskListInput.value = state.inputs.taskList || "";
      dom.documentsInput.value = state.inputs.documents || "";
      state.selected = null;
      state.mode = "edit";
      renderAll();
      showToast(error.message || "已恢复当前版本的工作区");
    }
  }

  function openHistory() {
    dom.historyModal.hidden = false;
    renderRevisionList();
    const initial = state.current?.id || state.history[0]?.id;
    if (initial) loadHistoryDetail(initial);
  }

  function renderRevisionList() {
    if (!state.history.length) {
      dom.revisionList.innerHTML = '<div class="history-empty">还没有已保存的版本</div>';
      return;
    }
    dom.revisionList.innerHTML = state.history.map((revision) => {
      const isCurrent = revision.id === state.current?.id;
      return `<button class="revision-item${revision.id === state.selectedHistoryID ? " active" : ""}" type="button" data-history-id="${E.escapeHTML(revision.id)}">
        <span class="revision-item-top">
          <span class="revision-tag${isCurrent ? " current" : ""}">${E.escapeHTML(revision.label)}</span>
          <time>${E.escapeHTML(E.formatDate(revision.createdAt))}</time>
        </span>
        <b>${E.escapeHTML(revision.summary || "版本快照")}</b>
        <small><span>${revision.taskCount} 任务</span><span>${revision.edgeCount} 依赖</span>${isCurrent ? "<span>当前版本</span>" : ""}</small>
      </button>`;
    }).join("");
  }

  async function loadHistoryDetail(id) {
    state.selectedHistoryID = id;
    renderRevisionList();
    dom.revisionDetail.innerHTML = '<div class="history-loading">正在读取版本快照…</div>';
    try {
      const data = await api(`/api/revisions/${encodeURIComponent(id)}`);
      if (state.selectedHistoryID !== id) return;
      state.historyCache = state.historyCache || {};
      state.historyCache[id] = data;
      renderHistoryDetail(data);
    } catch (error) {
      dom.revisionDetail.innerHTML = `<div class="history-loading">${E.escapeHTML(error.message || "版本读取失败")}</div>`;
    }
  }

  function renderHistoryDetail(data) {
    const revision = data.revision;
    const diff = data.diff;
    const isCurrent = revision.id === state.current?.id;
    const edges = revision.graph?.dependencies || [];
    const tasks = E.tasksById(revision.graph);
    const delta = diff ? diffDeltaText(diff) : "首个版本基线";
    dom.revisionDetail.innerHTML = `
      <div class="detail-title-line">
        <h4>${E.escapeHTML(revision.label)} 快照</h4>
        ${isCurrent ? '<span class="detail-current">当前版本</span>' : ""}
      </div>
      <div class="detail-sub">
        <span>${E.escapeHTML(E.formatDate(revision.createdAt, true))}</span>
        <span>${revision.parentId ? "由上一版本派生" : "初始基线"}</span>
      </div>
      <div class="detail-summary">
        <span>VERSION SUMMARY</span>
        <p>${E.escapeHTML(revision.summary || "版本快照")}</p>
      </div>
      <div class="detail-metrics">
        <div class="metric-card"><b>${revision.graph.tasks.length}</b><small>任务节点</small></div>
        <div class="metric-card"><b>${edges.length}</b><small>依赖关系</small></div>
        <div class="metric-card"><b>${diff ? (diff.dependenciesAdded.length + diff.dependenciesRemoved.length) : 0}</b><small>依赖变化</small></div>
      </div>
      <div class="detail-actions">
        <span class="graph-meta">${E.escapeHTML(delta)}</span>
        <button class="primary-btn" type="button" data-view-revision="${E.escapeHTML(revision.id)}">只读查看图谱</button>
      </div>
      <div class="history-section-title"><span>依赖关系快照</span><span>${edges.length} 条</span></div>
      ${edges.length ? edges.map((dep) => {
        const from = tasks.get(dep.from);
        const to = tasks.get(dep.to);
        const type = E.dependencyType(dep.type);
        return `<div class="history-edge">
          <code>${E.escapeHTML(from?.code || "?")}</code>
          <span>${E.escapeHTML(from?.title || "未知任务")}</span>
          <span class="edge-arrow">→</span>
          <code>${E.escapeHTML(to?.code || "?")}</code>
          <span>${E.escapeHTML(to?.title || "未知任务")}</span>
          <span class="edge-type ${type.className}">${E.escapeHTML(type.label)}</span>
        </div>`;
      }).join("") : '<div class="history-empty">该版本没有依赖关系</div>'}
      <div class="history-section-title"><span>需求原文</span></div>
      <p class="source-quote">${E.escapeHTML(revision.source?.requirement || "未记录需求描述")}</p>`;
  }

  function diffDeltaText(diff) {
    const parts = [];
    if (diff.tasksAdded.length) parts.push(`+${diff.tasksAdded.length} 任务`);
    if (diff.tasksRemoved.length) parts.push(`−${diff.tasksRemoved.length} 任务`);
    if (diff.tasksChanged.length) parts.push(`~${diff.tasksChanged.length} 任务`);
    if (diff.dependenciesAdded.length) parts.push(`+${diff.dependenciesAdded.length} 依赖`);
    if (diff.dependenciesRemoved.length) parts.push(`−${diff.dependenciesRemoved.length} 依赖`);
    if (diff.dependenciesChanged.length) parts.push(`~${diff.dependenciesChanged.length} 依赖`);
    if (diff.layoutChanged) parts.push("布局调整");
    return parts.length ? `较上一版本 ${parts.join(" · ")}` : "与上一版本结构一致";
  }

  function viewHistoryRevision(id) {
    const cached = state.historyCache?.[id];
    if (!cached) return;
    state.mode = "readonly";
    state.previewRevision = cached.revision;
    state.previewGraph = E.cloneGraph(cached.revision.graph);
    state.selected = null;
    closeModal("history");
    renderAll();
    dom.graphViewport.scrollTo({ left: 0, top: 0 });
    showToast(`正在只读查看 ${cached.revision.label}，工作区草稿未被修改`);
  }

  function openDiff(payload) {
    const blockers = payload.blockers || [];
    const diff = payload.diff || {
      fromLabel: state.current?.label || "—",
      toLabel: "工作区",
      tasksAdded: [], tasksRemoved: [], tasksChanged: [],
      dependenciesAdded: [], dependenciesRemoved: [], dependenciesChanged: [],
      layoutChanged: false
    };
    dom.diffModal.hidden = false;
    dom.diffModalSubtitle.textContent = blockers.length
      ? `${blockers.length} 个阻断项阻止了新版本生成，服务端已返回与 ${diff.fromLabel} 的差异。`
      : "工作区校验未通过，请查看版本差异。";
    renderBlockers(blockers);
    renderDiff(diff);
  }

  function renderBlockers(blockers) {
    if (!blockers.length) {
      dom.blockerList.innerHTML = '<div class="blocker-card"><span class="blocker-badge">BLOCKED</span><div><b>保存校验未通过</b><p>请修正工作区后再次保存。</p></div></div>';
      return;
    }
    dom.blockerList.innerHTML = blockers.map((blocker) => {
      if (blocker.type === "cycle") {
        const cycle = blocker.cycle || [];
        return `<div class="blocker-card">
          <span class="blocker-badge">循环依赖</span>
          <div><b>${E.escapeHTML(blocker.message)}</b>
          <div class="cycle-chips">${cycle.map((code, index) =>
            `${index ? '<span class="cycle-arrow">→</span>' : ""}<span class="cycle-chip">${E.escapeHTML(code)}</span>`
          ).join("")}</div></div>
        </div>`;
      }
      const bits = [];
      for (const task of blocker.addedTasks || []) bits.push(`新增 ${task.code} ${task.title}`);
      for (const task of blocker.removedTasks || []) bits.push(`移除 ${task.code} ${task.title}`);
      for (const task of blocker.changedTasks || []) bits.push(`替换 ${task.code} ${task.title}`);
      return `<div class="blocker-card">
        <span class="blocker-badge">任务替换</span>
        <div><b>${E.escapeHTML(blocker.message)}</b><p>${E.escapeHTML(bits.join("；") || "任务身份发生变化")}</p></div>
      </div>`;
    }).join("");
  }

  function renderDiff(diff) {
    dom.diffVersions.innerHTML = `
      <span class="diff-version"><b>${E.escapeHTML(diff.fromLabel || "基线")}</b>已归档快照</span>
      <span class="line"></span>
      <span>${E.escapeHTML(diffDeltaText({ ...emptyDiff(), ...diff }))}</span>
      <span class="line"></span>
      <span class="diff-version workspace"><b>${E.escapeHTML(diff.toLabel || "工作区")}</b>当前草稿</span>`;

    const taskRows = [];
    if ((diff.tasksAdded || []).length) {
      taskRows.push(diffGroup("新增任务", diff.tasksAdded.map((task) =>
        `<div class="diff-row add"><span class="diff-mark">+</span><span><code>${E.escapeHTML(task.code)}</code> ${E.escapeHTML(task.title)}</span></div>`
      )));
    }
    if ((diff.tasksRemoved || []).length) {
      taskRows.push(diffGroup("移除任务", diff.tasksRemoved.map((task) =>
        `<div class="diff-row remove"><span class="diff-mark">−</span><span><code>${E.escapeHTML(task.code)}</code> ${E.escapeHTML(task.title)}</span></div>`
      )));
    }
    if ((diff.tasksChanged || []).length) {
      taskRows.push(diffGroup("替换任务", diff.tasksChanged.map((change) => {
        const fields = (change.fields || []).map((field) => FIELD_LABELS[field] || field).join("、");
        return `<div class="diff-row change"><span class="diff-mark">~</span><span><code>${E.escapeHTML(change.code)}</code> ${E.escapeHTML(change.before?.title || "")} → ${E.escapeHTML(change.after?.title || "")}<br><small>${E.escapeHTML(fields)}</small></span></div>`;
      })));
    }
    if (diff.layoutChanged) {
      taskRows.push(diffGroup("节点布局", [
        '<div class="diff-row change"><span class="diff-mark">~</span><span>节点位置已调整</span></div>'
      ]));
    }
    if (!taskRows.length) taskRows.push('<div class="diff-empty">任务集合与身份无变化</div>');

    const taskMap = new Map();
    for (const task of [
      ...(state.current?.graph?.tasks || []),
      ...(state.graph?.tasks || []),
      ...(state.previewGraph?.tasks || [])
    ]) taskMap.set(task.id, task);

    const dependencyRows = [];
    if ((diff.dependenciesAdded || []).length) {
      dependencyRows.push(diffGroup("新增依赖", diff.dependenciesAdded.map((dep) =>
        dependencyDiffRow("add", "+", dep, taskMap)
      )));
    }
    if ((diff.dependenciesRemoved || []).length) {
      dependencyRows.push(diffGroup("移除依赖", diff.dependenciesRemoved.map((dep) =>
        dependencyDiffRow("remove", "−", dep, taskMap)
      )));
    }
    if ((diff.dependenciesChanged || []).length) {
      dependencyRows.push(diffGroup("调整依赖", diff.dependenciesChanged.map((change) => {
        const beforeType = E.dependencyType(change.before?.type).label;
        const afterType = E.dependencyType(change.after?.type).label;
        const from = taskMap.get(change.after?.from || change.before?.from)?.code || "?";
        const to = taskMap.get(change.after?.to || change.before?.to)?.code || "?";
        return `<div class="diff-row change"><span class="diff-mark">~</span><span><code>${E.escapeHTML(from)} → ${E.escapeHTML(to)}</code> ${E.escapeHTML(beforeType)} → ${E.escapeHTML(afterType)}</span></div>`;
      })));
    }
    if (!dependencyRows.length) dependencyRows.push('<div class="diff-empty">依赖关系无变化</div>');

    dom.diffContent.innerHTML = `
      <div class="diff-column"><h4>任务身份 · TASK IDENTITY</h4>${taskRows.join("")}</div>
      <div class="diff-column"><h4>依赖关系 · DEPENDENCIES</h4>${dependencyRows.join("")}</div>`;
  }

  const FIELD_LABELS = {
    title: "标题", stage: "阶段", module: "模块", owner: "负责人", summary: "说明", type: "类型", label: "关系说明"
  };

  function emptyDiff() {
    return {
      tasksAdded: [], tasksRemoved: [], tasksChanged: [],
      dependenciesAdded: [], dependenciesRemoved: [], dependenciesChanged: [], layoutChanged: false
    };
  }

  function diffGroup(title, rows) {
    return `<div class="diff-group"><div class="diff-group-title">${E.escapeHTML(title)} <span class="count">${rows.length}</span></div>${rows.join("")}</div>`;
  }

  function dependencyDiffRow(kind, mark, dep, taskMap) {
    const from = taskMap.get(dep.from)?.code || dep.from;
    const to = taskMap.get(dep.to)?.code || dep.to;
    const type = E.dependencyType(dep.type);
    return `<div class="diff-row ${kind}"><span class="diff-mark">${mark}</span><span><code>${E.escapeHTML(from)} → ${E.escapeHTML(to)}</code> ${E.escapeHTML(type.label)}${dep.label ? `<br><small>${E.escapeHTML(dep.label)}</small>` : ""}</span></div>`;
  }

})();
