"use strict";

const state = { data: null, draggingId: null };

const reasonText = {
  blocked: "依赖链中存在阻塞项",
  dependency: "依赖项未能排入计划",
  capacity: "时间窗内个人容量不足",
  deadline: "最早可行日期晚于截止时间",
  cycle: "依赖关系存在循环",
  locked_blocked: "锁定项被标记为阻塞，需人工处理",
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload.error || `请求失败 (${response.status})`);
  }
  return payload;
}

async function refresh() {
  state.data = await api("/api/state");
  render();
}

function taskById(id) {
  return state.data.tasks.find((task) => task.id === id);
}

function render() {
  renderSettings();
  renderBoard();
  renderUnscheduled();
  renderConflicts();
}

function renderSettings() {
  document.getElementById("start-day").value = state.data.settings.startDay;
  document.getElementById("daily-min").value = state.data.settings.dailyMin;
}

function renderBoard() {
  const board = document.getElementById("board");
  board.innerHTML = "";
  const days = orderedDays();
  if (days.length === 0) {
    board.innerHTML = '<p class="empty-tip">导入行动项后，这里会按天展示建议排期与每日负载。</p>';
    return;
  }
  const loads = Object.fromEntries(state.data.schedule.loads.map((item) => [item.day, item]));
  for (const day of days) {
    board.appendChild(buildDayColumn(day, loads[day]));
  }
}

function orderedDays() {
  const days = new Set(state.data.tasks.map((task) => task.day).filter(Boolean));
  state.data.schedule.loads.forEach((load) => days.add(load.day));
  return [...days].sort();
}

function buildDayColumn(day, load) {
  const column = document.createElement("div");
  column.className = "day-column";
  column.dataset.day = day;

  const head = document.createElement("div");
  head.className = "day-head";
  const strong = document.createElement("strong");
  strong.textContent = day;
  const span = document.createElement("span");
  const planned = load ? load.plannedMin : 0;
  span.textContent = `${planned}/${state.data.settings.dailyMin} 分钟`;
  head.append(strong, span);

  const bar = document.createElement("div");
  bar.className = "load-bar";
  const fill = document.createElement("i");
  const ratio = state.data.settings.dailyMin
    ? Math.min(planned / state.data.settings.dailyMin, 1)
    : 0;
  fill.style.width = `${ratio * 100}%`;
  if (planned > state.data.settings.dailyMin) fill.className = "over";
  else if (ratio >= 0.8) fill.className = "near";
  bar.appendChild(fill);

  column.append(head, bar);
  state.data.tasks
    .filter((task) => task.day === day)
    .sort((a, b) => a.id.localeCompare(b.id))
    .forEach((task) => column.appendChild(buildCard(task)));

  column.addEventListener("dragover", (event) => {
    event.preventDefault();
    column.classList.add("drag-over");
  });
  column.addEventListener("dragleave", () => column.classList.remove("drag-over"));
  column.addEventListener("drop", (event) => {
    event.preventDefault();
    column.classList.remove("drag-over");
    moveTask(state.draggingId, day);
  });
  return column;
}

function renderUnscheduled() {
  const container = document.getElementById("unscheduled-list");
  container.innerHTML = "";
  const items = state.data.tasks.filter((task) => !task.day);
  if (items.length === 0) {
    container.innerHTML = '<p class="empty-tip">无未排期任务</p>';
  }
  items.forEach((task) => container.appendChild(buildCard(task)));
}

function renderConflicts() {
  const panel = document.getElementById("conflict-panel");
  const list = document.getElementById("conflict-list");
  list.innerHTML = "";
  const conflicts = state.data.schedule.conflicts || [];
  panel.classList.toggle("hidden", conflicts.length === 0);
  for (const conflict of conflicts) {
    const task = taskById(conflict.taskId);
    const li = document.createElement("li");
    const strong = document.createElement("strong");
    strong.textContent = task ? task.title : conflict.taskId;
    li.append(strong, document.createTextNode(`：${reasonText[conflict.reason] || conflict.reason}`));
    const chain = document.createElement("div");
    chain.className = "chain";
    chain.textContent = `冲突链：${conflict.chain.join(" → ")}`;
    li.appendChild(chain);
    list.appendChild(li);
  }
}

function buildCard(task) {
  const template = document.getElementById("card-template");
  const node = template.content.firstElementChild.cloneNode(true);
  node.dataset.id = task.id;
  node.classList.add(task.blocked ? "blocked" : task.locked ? "locked" : "normal");

  node.querySelector(".card-title").textContent = task.title;
  const meta = node.querySelector(".card-meta");
  const duration = document.createElement("span");
  duration.className = "badge";
  duration.textContent = `${task.durationMin} 分钟`;
  const due = document.createElement("span");
  due.className = "badge" + (task.due && task.day && task.day > task.due ? " due-over" : "");
  due.textContent = task.due ? `截止 ${task.due}` : "无截止";
  const flags = document.createElement("span");
  flags.textContent = [
    task.blocked ? "阻塞" : "",
    task.locked ? "已锁定" : "",
    task.dependsOn.length ? `依赖 ${task.dependsOn.length}` : "",
  ].filter(Boolean).join(" · ") || "可拖动";
  meta.append(duration, due, flags);

  const durationInput = node.querySelector(".duration");
  durationInput.value = task.durationMin;
  durationInput.disabled = task.locked;
  durationInput.addEventListener("change", () =>
    patchTask(task.id, { durationMin: Number(durationInput.value) })
  );

  const blockBtn = node.querySelector(".block-btn");
  blockBtn.textContent = task.blocked ? "解除阻塞" : "标记阻塞";
  blockBtn.classList.toggle("on", task.blocked);
  blockBtn.addEventListener("click", () =>
    patchTask(task.id, { blocked: !task.blocked })
  );

  const lockBtn = node.querySelector(".lock-btn");
  lockBtn.textContent = task.locked ? "解锁" : "锁定";
  lockBtn.classList.toggle("on", task.locked);
  lockBtn.addEventListener("click", () =>
    patchTask(task.id, { locked: !task.locked })
  );

  node.addEventListener("dragstart", () => {
    state.draggingId = task.id;
    node.classList.add("dragging");
  });
  node.addEventListener("dragend", () => {
    state.draggingId = null;
    node.classList.remove("dragging");
  });
  return node;
}

async function moveTask(id, day) {
  if (!id) return;
  const task = taskById(id);
  if (task.locked && day !== task.day) {
    flashStatus("锁定项不能移动，请先解锁", true);
    return;
  }
  try {
    await api(`/api/tasks/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify({ day }),
    });
    await refresh();
    flashStatus(day ? `已移动到 ${day} 并完成重排` : "已移回未排期区并重排");
  } catch (error) {
    flashStatus(error.message, true);
  }
}

async function patchTask(id, payload) {
  try {
    await api(`/api/tasks/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
    await refresh();
  } catch (error) {
    flashStatus(error.message, true);
  }
}

function flashStatus(message, isError = false) {
  const el = document.getElementById("import-status");
  el.textContent = message;
  el.style.color = isError ? "#b91c1c" : "#047857";
  window.setTimeout(() => {
    el.textContent = "";
  }, 4000);
}

async function importActions() {
  const text = document.getElementById("import-text").value.trim();
  if (!text) {
    flashStatus("请先输入行动项", true);
    return;
  }
  try {
    await api("/api/import", { method: "POST", body: JSON.stringify({ text }) });
    document.getElementById("import-text").value = "";
    await refresh();
    flashStatus("导入成功，已按截止时间与容量给出建议排期");
  } catch (error) {
    flashStatus(error.message, true);
  }
}

async function saveSettings() {
  try {
    await api("/api/settings", {
      method: "PUT",
      body: JSON.stringify({
        startDay: document.getElementById("start-day").value,
        dailyMin: Number(document.getElementById("daily-min").value),
        maxHorizonDays: state.data.settings.maxHorizonDays,
      }),
    });
    await refresh();
    flashStatus("设置已保存并重新排期");
  } catch (error) {
    flashStatus(error.message, true);
  }
}

async function resetAll() {
  if (!window.confirm("确认清空全部行动项与排期？")) return;
  await api("/api/reset", { method: "POST" });
  await refresh();
}

document.getElementById("import-btn").addEventListener("click", importActions);
document.getElementById("save-settings").addEventListener("click", saveSettings);
document.getElementById("reset").addEventListener("click", resetAll);

const unscheduledContainer = document.getElementById("unscheduled-list");
unscheduledContainer.addEventListener("dragover", (event) => {
  event.preventDefault();
  unscheduledContainer.classList.add("drag-over");
});
unscheduledContainer.addEventListener("dragleave", () =>
  unscheduledContainer.classList.remove("drag-over")
);
unscheduledContainer.addEventListener("drop", (event) => {
  event.preventDefault();
  unscheduledContainer.classList.remove("drag-over");
  moveTask(state.draggingId, "");
});

refresh().catch((error) => flashStatus(error.message, true));
