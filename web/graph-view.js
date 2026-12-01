(function () {
  "use strict";

  const TaskMap = window.TaskMap = window.TaskMap || {};
  const E = TaskMap.engine;
  const SVG_NS = "http://www.w3.org/2000/svg";
  const TYPE_COLORS = {
    finish_to_start: "#6674ef",
    artifact: "#9367df",
    review: "#d6962e",
    soft: "#9aa3b3",
    cycle: "#d9475b"
  };

  function renderGraph(options) {
    const graph = options.graph || { tasks: [], dependencies: [] };
    const cycle = options.cycle;
    const viewport = document.getElementById("graphViewport");
    const canvas = document.getElementById("graphCanvas");
    const levelLayer = document.getElementById("levelLayer");
    const edgeLayer = document.getElementById("edgeLayer");
    const nodeLayer = document.getElementById("nodeLayer");
    const emptyState = document.getElementById("emptyState");
    const tasks = graph.tasks || [];
    const deps = graph.dependencies || [];

    emptyState.hidden = tasks.length > 0;
    if (!tasks.length) {
      canvas.style.width = "100%";
      canvas.style.height = "100%";
      levelLayer.innerHTML = "";
      edgeLayer.innerHTML = "";
      nodeLayer.innerHTML = "";
      return;
    }

    const maxX = Math.max(...tasks.map((task) => (task.position?.x || 0) + E.NODE_WIDTH));
    const maxY = Math.max(...tasks.map((task) => (task.position?.y || 0) + E.NODE_HEIGHT));
    const width = Math.max(viewport.clientWidth || 0, maxX + 104, 900);
    const height = Math.max(viewport.clientHeight || 0, maxY + 104, 560);
    canvas.style.width = `${width}px`;
    canvas.style.height = `${height}px`;
    edgeLayer.setAttribute("viewBox", `0 0 ${width} ${height}`);
    edgeLayer.setAttribute("width", width);
    edgeLayer.setAttribute("height", height);

    renderLevels(levelLayer, tasks, width);
    renderEdges(edgeLayer, graph, cycle, options.selected);
    renderNodes(nodeLayer, graph, cycle, options.selected, options.mode);
  }

  function renderLevels(layer, tasks, width) {
    const rows = new Map();
    for (const task of tasks) {
      const y = Math.round(task.position?.y || 0);
      if (!rows.has(y)) rows.set(y, []);
      rows.get(y).push(task);
    }
    const sorted = [...rows.entries()].sort((a, b) => a[0] - b[0]);
    layer.innerHTML = "";
    sorted.forEach(([y, rowTasks], index) => {
      const band = document.createElement("div");
      band.className = "level-band";
      band.style.top = `${y + E.NODE_HEIGHT / 2}px`;
      band.style.width = `${width}px`;
      const stages = [...new Set(rowTasks.map((task) => task.stage))].join(" · ");
      band.innerHTML = `<span class="level-caption"><b>L${String(index + 1).padStart(2, "0")}</b>${E.escapeHTML(stages)}</span>`;
      layer.appendChild(band);
    });
  }

  function renderNodes(layer, graph, cycle, selected, mode) {
    const cycleIds = new Set(cycle?.taskIds || []);
    const incoming = new Map();
    const outgoing = new Map();
    for (const dep of graph.dependencies || []) {
      outgoing.set(dep.from, (outgoing.get(dep.from) || 0) + 1);
      incoming.set(dep.to, (incoming.get(dep.to) || 0) + 1);
    }
    const html = (graph.tasks || []).map((task) => {
      const classes = ["task-node"];
      if (cycleIds.has(task.id)) classes.push("cycle");
      if (selected?.kind === "task" && selected.id === task.id) classes.push("selected");
      const depCount = (incoming.get(task.id) || 0) + (outgoing.get(task.id) || 0);
      const x = Number(task.position?.x || 0);
      const y = Number(task.position?.y || 0);
      return `<article class="${classes.join(" ")}" data-task-id="${E.escapeHTML(task.id)}" data-stage="${E.escapeHTML(task.stage)}"
        style="left:${x}px;top:${y}px" tabindex="0" role="button" aria-label="${E.escapeHTML(task.code)} ${E.escapeHTML(task.title)}">
        <span class="node-connector top"></span>
        <div class="node-head">
          <span class="node-code">${E.escapeHTML(task.code)}</span>
          <span class="node-stage">${E.escapeHTML(task.stage)}</span>
          ${mode === "readonly" ? "" : '<span class="node-menu" aria-hidden="true">•••</span>'}
        </div>
        <h3 class="node-title">${E.escapeHTML(task.title)}</h3>
        <div class="node-foot">
          <span class="owner-avatar">${E.escapeHTML(E.initials(task.owner))}</span>
          <span class="node-module">${E.escapeHTML(task.owner || "待指派")}</span>
          <span class="node-dep-count">${depCount ? `${depCount} 依赖` : "无依赖"}</span>
        </div>
        <span class="node-connector bottom"></span>
      </article>`;
    }).join("");
    layer.innerHTML = html;
  }

  function renderEdges(layer, graph, cycle, selected) {
    const cycleEdges = new Set(cycle?.edgeIds || []);
    layer.innerHTML = "";
    const defs = document.createElementNS(SVG_NS, "defs");
    for (const [type, color] of Object.entries(TYPE_COLORS)) {
      defs.appendChild(createMarker(`arrow-${type}`, color));
    }
    layer.appendChild(defs);

    for (const dep of graph.dependencies || []) {
      const from = E.taskById(graph, dep.from);
      const to = E.taskById(graph, dep.to);
      if (!from || !to) continue;
      const geometry = edgeGeometry(from, to);
      const type = E.dependencyType(dep.type);
      const isCycle = cycleEdges.has(dep.id);
      const isSelected = selected?.kind === "edge" && selected.id === dep.id;
      const group = document.createElementNS(SVG_NS, "g");
      group.setAttribute("class", `edge ${type.className}${isCycle ? " cycle" : ""}${isSelected ? " selected" : ""}`);
      group.dataset.depId = dep.id;

      const path = document.createElementNS(SVG_NS, "path");
      path.setAttribute("class", "dep-line");
      path.setAttribute("d", geometry.path);
      path.setAttribute("marker-end", `url(#arrow-${isCycle ? "cycle" : dep.type})`);
      group.appendChild(path);

      const hit = document.createElementNS(SVG_NS, "path");
      hit.setAttribute("class", "edge-hit");
      hit.setAttribute("d", geometry.path);
      hit.dataset.depId = dep.id;
      group.appendChild(hit);

      const label = document.createElementNS(SVG_NS, "g");
      label.setAttribute("class", "edge-label");
      label.setAttribute("transform", `translate(${geometry.midX},${geometry.midY})`);
      const textValue = isCycle ? "循环" : type.label;
      const labelWidth = isCycle ? 34 : type.label.length * 8.2 + 14;
      const rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", -labelWidth / 2);
      rect.setAttribute("y", -8);
      rect.setAttribute("width", labelWidth);
      rect.setAttribute("height", 16);
      rect.setAttribute("rx", 8);
      label.appendChild(rect);
      const text = document.createElementNS(SVG_NS, "text");
      text.textContent = textValue;
      label.appendChild(text);
      group.appendChild(label);
      layer.appendChild(group);
    }
  }

  function createMarker(id, color) {
    const marker = document.createElementNS(SVG_NS, "marker");
    marker.setAttribute("id", id);
    marker.setAttribute("viewBox", "0 0 9 8");
    marker.setAttribute("refX", "8");
    marker.setAttribute("refY", "4");
    marker.setAttribute("markerWidth", "7");
    marker.setAttribute("markerHeight", "7");
    marker.setAttribute("orient", "auto-start-reverse");
    marker.setAttribute("markerUnits", "userSpaceOnUse");
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", "M 0 0 L 9 4 L 0 8 z");
    path.setAttribute("fill", color);
    marker.appendChild(path);
    return marker;
  }

  function edgeGeometry(from, to) {
    const fromX = from.position.x + E.NODE_WIDTH / 2;
    const fromY = from.position.y + E.NODE_HEIGHT + 1;
    const toX = to.position.x + E.NODE_WIDTH / 2;
    const toY = to.position.y - 2;
    if (to.position.y > from.position.y + 16) {
      const bend = Math.max(34, Math.min(82, (toY - fromY) * .55));
      const c1x = fromX;
      const c1y = fromY + bend;
      const c2x = toX;
      const c2y = toY - bend;
      return {
        path: `M ${fromX} ${fromY} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${toX} ${toY}`,
        midX: cubicPoint(fromX, c1x, c2x, toX, .5),
        midY: cubicPoint(fromY, c1y, c2y, toY, .5)
      };
    }
    const startX = from.position.x + E.NODE_WIDTH + 1;
    const startY = from.position.y + E.NODE_HEIGHT / 2;
    const endX = to.position.x + E.NODE_WIDTH + 1;
    const endY = to.position.y + E.NODE_HEIGHT / 2;
    const bend = Math.max(startX, endX) + Math.max(48, Math.abs(endY - startY) * .28);
    return {
      path: `M ${startX} ${startY} C ${bend} ${startY}, ${bend} ${endY}, ${endX} ${endY}`,
      midX: cubicPoint(startX, bend, bend, endX, .5),
      midY: cubicPoint(startY, startY, endY, endY, .5)
    };
  }

  function cubicPoint(p0, p1, p2, p3, t) {
    const one = 1 - t;
    return one * one * one * p0 + 3 * one * one * t * p1 + 3 * one * t * t * p2 + t * t * t * p3;
  }

  function renderSelection(panel, graph, selected, mode) {
    if (!selected) {
      panel.hidden = true;
      panel.innerHTML = "";
      return;
    }
    panel.hidden = false;
    if (selected.kind === "edge") {
      const dep = (graph.dependencies || []).find((item) => item.id === selected.id);
      if (!dep) {
        panel.hidden = true;
        return;
      }
      panel.innerHTML = edgePanelHTML(graph, dep, mode);
      return;
    }
    const task = E.taskById(graph, selected.id);
    if (!task) {
      panel.hidden = true;
      return;
    }
    const incoming = (graph.dependencies || []).filter((dep) => dep.to === task.id);
    const outgoing = (graph.dependencies || []).filter((dep) => dep.from === task.id);
    panel.innerHTML = `
      <div class="selection-head">
        <span class="selection-kicker">TASK DETAIL</span>
        <b>${E.escapeHTML(task.code)}</b>
        <button class="selection-close" data-close-selection aria-label="关闭">×</button>
      </div>
      <div class="selection-body">
        <h4 class="selected-task-title">${E.escapeHTML(task.title)}</h4>
        <div class="selected-task-meta">
          <span class="meta-chip">${E.escapeHTML(task.stage)}</span>
          <span class="meta-chip">${E.escapeHTML(task.module)}</span>
          <span class="meta-chip">${E.escapeHTML(task.owner || "待指派")}</span>
        </div>
        <p class="task-detail-summary">${E.escapeHTML(task.summary || "暂无补充说明")}</p>
        <div class="rel-mini-list">
          <div class="rel-mini-title">上游依赖 · ${incoming.length}</div>
          ${incoming.length ? incoming.map((dep) => {
            const from = E.taskById(graph, dep.from);
            return `<div class="rel-mini-row"><code>${E.escapeHTML(from?.code || "?")}</code><span>${E.escapeHTML(from?.title || "")}</span><span class="rel-arrow">→</span><span>${E.escapeHTML(E.dependencyType(dep.type).label)}</span></div>`;
          }).join("") : '<div class="rel-mini-empty">没有上游依赖</div>'}
          <div class="rel-mini-title" style="margin-top:9px">下游任务 · ${outgoing.length}</div>
          ${outgoing.length ? outgoing.map((dep) => {
            const to = E.taskById(graph, dep.to);
            return `<div class="rel-mini-row"><code>${E.escapeHTML(to?.code || "?")}</code><span>${E.escapeHTML(to?.title || "")}</span><span class="rel-arrow">→</span><span>${E.escapeHTML(E.dependencyType(dep.type).label)}</span></div>`;
          }).join("") : '<div class="rel-mini-empty">没有下游任务</div>'}
        </div>
      </div>`;
  }

  function edgePanelHTML(graph, dep, mode) {
    const summary = E.dependencySummary(graph, dep);
    return `
      <div class="selection-head">
        <span class="selection-kicker">DEPENDENCY</span>
        <b>依赖详情</b>
        <button class="selection-close" data-close-selection aria-label="关闭">×</button>
      </div>
      <div class="selection-body">
        <div class="edge-route">
          <code>${E.escapeHTML(summary.fromCode)}</code>
          <span class="route-arrow">→</span>
          <code>${E.escapeHTML(summary.toCode)}</code>
        </div>
        <div class="edge-route-names">${E.escapeHTML(summary.fromTitle)}<br>→ ${E.escapeHTML(summary.toTitle)}</div>
        <div class="edge-type-row">
          <span class="edge-type-pill ${summary.type.className}">${E.escapeHTML(summary.type.label)}</span>
          <span>${E.escapeHTML(summary.type.description)}</span>
        </div>
        <div class="edge-label-text">关系说明<b>${E.escapeHTML(dep.label || "未填写")}</b></div>
        <div class="panel-actions">
          <button class="panel-neutral" type="button" data-focus-edge="${E.escapeHTML(dep.id)}">定位连线</button>
          ${mode === "readonly" ? "" : `<button class="panel-delete" type="button" data-delete-edge="${E.escapeHTML(dep.id)}">删除这条依赖</button>`}
        </div>
      </div>`;
  }

  function scrollToTask(taskId, behavior = "smooth") {
    const viewport = document.getElementById("graphViewport");
    const task = document.querySelector(`[data-task-id="${CSS.escape(taskId)}"]`);
    if (!viewport || !task) return;
    const left = Math.max(0, task.offsetLeft - viewport.clientWidth / 2 + E.NODE_WIDTH / 2);
    const top = Math.max(0, task.offsetTop - viewport.clientHeight / 2 + E.NODE_HEIGHT / 2);
    viewport.scrollTo({ left, top, behavior });
  }

  function focusCycle(cycle) {
    if (!cycle?.taskIds?.length) return;
    scrollToTask(cycle.taskIds[0]);
    for (const id of cycle.taskIds) {
      const node = document.querySelector(`[data-task-id="${CSS.escape(id)}"]`);
      if (!node) continue;
      node.classList.remove("focus-ring");
      void node.offsetWidth;
      node.classList.add("focus-ring");
    }
  }

  TaskMap.view = {
    renderGraph,
    renderSelection,
    scrollToTask,
    focusCycle
  };
})();
