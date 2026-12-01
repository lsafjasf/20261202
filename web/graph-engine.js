(function () {
  "use strict";

  const TaskMap = window.TaskMap = window.TaskMap || {};
  const NODE_WIDTH = 208;
  const NODE_HEIGHT = 94;
  const STAGE_RANK = { "需求": 0, "设计": 1, "开发": 2, "测试": 3, "发布": 4 };

  const DEPENDENCY_TYPES = {
    finish_to_start: {
      label: "完成→开始", short: "完成⇢开始", className: "finish",
      description: "前置任务完成后，当前任务才能开始"
    },
    artifact: {
      label: "交付物", short: "交付物就绪", className: "artifact",
      description: "需要前置任务产出的文档或产物就绪"
    },
    review: {
      label: "评审", short: "评审通过", className: "review",
      description: "需要前置结果完成评审并确认通过"
    },
    soft: {
      label: "建议", short: "可并行", className: "soft",
      description: "软依赖，可与前置任务并行推进"
    }
  };

  function taskById(graph, id) {
    return (graph.tasks || []).find((task) => task.id === id) || null;
  }

  function tasksById(graph) {
    return new Map((graph.tasks || []).map((task) => [task.id, task]));
  }

  function dependencyType(type) {
    return DEPENDENCY_TYPES[type] || DEPENDENCY_TYPES.finish_to_start;
  }

  function findCycle(graph) {
    const tasks = tasksById(graph);
    const adjacency = new Map();
    for (const dep of graph.dependencies || []) {
      if (!adjacency.has(dep.from)) adjacency.set(dep.from, []);
      adjacency.get(dep.from).push(dep);
    }
    for (const list of adjacency.values()) {
      list.sort((a, b) => a.to.localeCompare(b.to));
    }
    const state = new Map();
    const stack = [];
    const edgeStack = [];
    let result = null;

    function visit(id) {
      state.set(id, 1);
      stack.push(id);
      for (const dep of adjacency.get(id) || []) {
        const nextState = state.get(dep.to) || 0;
        if (nextState === 0) {
          edgeStack.push(dep);
          if (visit(dep.to)) return true;
          edgeStack.pop();
        } else if (nextState === 1) {
          const index = stack.lastIndexOf(dep.to);
          const taskIds = index >= 0 ? stack.slice(index) : [dep.to];
          taskIds.push(dep.to);
          const edgeIds = index >= 0 ? edgeStack.slice(index).map((edge) => edge.id) : [];
          edgeIds.push(dep.id);
          result = {
            taskIds,
            edgeIds,
            codes: taskIds.map((taskId) => tasks.get(taskId)?.code || taskId)
          };
          return true;
        }
      }
      stack.pop();
      state.set(id, 2);
      return false;
    }

    for (const task of [...(graph.tasks || [])].sort((a, b) => a.id.localeCompare(b.id))) {
      if (!state.get(task.id) && visit(task.id)) break;
    }
    return result;
  }

  function levelMap(graph) {
    const tasks = tasksById(graph);
    const incoming = new Map();
    const outgoing = new Map();
    const levels = new Map();
    for (const task of graph.tasks || []) incoming.set(task.id, 0);
    for (const dep of graph.dependencies || []) {
      if (!tasks.has(dep.from) || !tasks.has(dep.to)) continue;
      incoming.set(dep.to, (incoming.get(dep.to) || 0) + 1);
      if (!outgoing.has(dep.from)) outgoing.set(dep.from, []);
      outgoing.get(dep.from).push(dep.to);
    }
    const queue = (graph.tasks || [])
      .filter((task) => !incoming.get(task.id))
      .sort(taskStageOrder);
    for (const task of queue) levels.set(task.id, 0);
    const visited = new Set();
    while (queue.length) {
      const id = queue.shift();
      if (visited.has(id)) continue;
      visited.add(id);
      for (const next of outgoing.get(id) || []) {
        levels.set(next, Math.max(levels.get(next) || 0, (levels.get(id) || 0) + 1));
        incoming.set(next, incoming.get(next) - 1);
        if (incoming.get(next) === 0) {
          queue.push(next);
          queue.sort((a, b) => taskStageOrder(tasks.get(a), tasks.get(b)));
        }
      }
    }
    for (const task of graph.tasks || []) {
      if (!visited.has(task.id)) levels.set(task.id, STAGE_RANK[task.stage] ?? 0);
    }
    return levels;
  }

  function taskStageOrder(a, b) {
    const rankA = STAGE_RANK[a?.stage] ?? 9;
    const rankB = STAGE_RANK[b?.stage] ?? 9;
    if (rankA !== rankB) return rankA - rankB;
    return String(a?.code || "").localeCompare(String(b?.code || ""));
  }

  function layoutGraph(input) {
    const graph = cloneGraph(input);
    const levels = levelMap(graph);
    const rows = new Map();
    for (const task of graph.tasks || []) {
      const level = levels.get(task.id) || 0;
      if (!rows.has(level)) rows.set(level, []);
      rows.get(level).push(task);
    }
    for (const tasks of rows.values()) tasks.sort(taskStageOrder);

    const left = 84;
    const top = 64;
    const gapX = 48;
    const stepY = 122;
    let width = 900;
    for (const tasks of rows.values()) {
      const rowWidth = tasks.length * NODE_WIDTH + Math.max(0, tasks.length - 1) * gapX + left * 2;
      width = Math.max(width, rowWidth);
    }
    for (const [row, tasks] of rows.entries()) {
      const rowWidth = tasks.length * NODE_WIDTH + Math.max(0, tasks.length - 1) * gapX;
      const start = Math.max(left, (width - rowWidth) / 2);
      tasks.forEach((task, index) => {
        const target = graph.tasks.find((item) => item.id === task.id);
        target.position = { x: start + index * (NODE_WIDTH + gapX), y: top + row * stepY };
      });
    }
    return graph;
  }

  function cloneGraph(graph) {
    return {
      tasks: (graph.tasks || []).map((task) => ({ ...task, position: { ...task.position } })),
      dependencies: (graph.dependencies || []).map((dep) => ({ ...dep }))
    };
  }

  function graphStats(graph) {
    const cycle = findCycle(graph);
    return {
      tasks: (graph.tasks || []).length,
      dependencies: (graph.dependencies || []).length,
      levels: Math.max(0, ...new Set([...levelMap(graph).values()].map((value) => value + 1)).values(), 0),
      cycle
    };
  }

  function compareTaskIdentity(base, draft) {
    const baseMap = tasksById(base);
    const draftMap = tasksById(draft);
    const added = [];
    const removed = [];
    const changed = [];
    for (const task of draft.tasks || []) {
      const before = baseMap.get(task.id);
      if (!before) {
        added.push(task);
        continue;
      }
      if (["title", "stage", "module", "owner", "summary"].some((field) => before[field] !== task[field])) {
        changed.push({ before, after: task });
      }
    }
    for (const task of base.tasks || []) {
      if (!draftMap.has(task.id)) removed.push(task);
    }
    return { added, removed, changed, total: added.length + removed.length + changed.length };
  }

  function dependencySummary(graph, dep) {
    const tasks = tasksById(graph);
    const from = tasks.get(dep.from);
    const to = tasks.get(dep.to);
    return {
      fromCode: from?.code || "?",
      toCode: to?.code || "?",
      fromTitle: from?.title || "未知任务",
      toTitle: to?.title || "未知任务",
      type: dependencyType(dep.type)
    };
  }

  function escapeHTML(value) {
    return String(value ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#039;");
  }

  function formatDate(value, withTime = false) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    const options = withTime
      ? { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }
      : { year: "numeric", month: "2-digit", day: "2-digit" };
    return new Intl.DateTimeFormat("zh-CN", options).format(date);
  }

  function initials(name) {
    const value = String(name || "待").trim();
    return value.length <= 2 ? value : value.slice(0, 1);
  }

  TaskMap.engine = {
    NODE_WIDTH,
    NODE_HEIGHT,
    DEPENDENCY_TYPES,
    taskById,
    tasksById,
    dependencyType,
    findCycle,
    levelMap,
    layoutGraph,
    cloneGraph,
    graphStats,
    compareTaskIdentity,
    dependencySummary,
    escapeHTML,
    formatDate,
    initials
  };
})();
