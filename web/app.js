"use strict";

const state = {
  view: null,
  tasks: [],
  members: [],
};

async function api(path, body) {
  const options = body
    ? {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      }
    : { method: "GET" };
  const resp = await fetch(path, options);
  const data = await resp.json();
  if (!resp.ok) {
    throw new Error(data.error || `请求失败 (${resp.status})`);
  }
  return data;
}

function toast(message, isError) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.className = isError ? "toast error" : "toast";
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 3200);
}

async function refresh() {
  state.view = await api("/api/state");
  state.members = state.view.members;
  state.tasks = state.view.items.map((item) => item.Task);
  renderAll();
}

function renderAll() {
  renderMeta();
  renderCapacity();
  renderBanner();
  renderTasks();
  renderDependencyEditor();
}

function renderMeta() {
  const v = state.view;
  document.getElementById("iteration-meta").textContent =
    `${v.iteration_id} · ${v.iteration_name}` +
    (v.updated_at ? ` · 最近保存：${formatTime(v.updated_at)}` : " · 尚未保存");
}

function formatTime(rfc3339) {
  const d = new Date(rfc3339);
  return Number.isNaN(d.getTime())
    ? rfc3339
    : d.toLocaleString("zh-CN", { hour12: false });
}

function renderCapacity() {
  const v = state.view;
  const summary = document.getElementById("capacity-summary");
  const mode = v.overloaded ? "over" : "ok";
  summary.className = `capacity-summary ${mode}`;
  summary.innerHTML =
    `<div>总容量：<strong>${v.total_capacity}</strong> 人天</div>` +
    `<div>已排工作量：<strong>${v.used_estimate}</strong> 人天</div>` +
    `<div>剩余容量：<strong>${v.remaining}</strong> 人天</div>` +
    (v.overloaded
      ? `<div>超载：<strong>${v.overload_by}</strong> 人天</div>`
      : "");

  const list = document.getElementById("capacity-list");
  list.innerHTML = "";
  state.members.forEach((m) => {
    const row = document.createElement("div");
    row.className = "member-row";
    const label = document.createElement("label");
    label.textContent = `${m.name}（${m.member_id}）`;
    const input = document.createElement("input");
    input.type = "number";
    input.min = "0";
    input.value = String(m.capacity);
    input.addEventListener("change", () =>
      updateCapacity(m.member_id, Number(input.value))
    );
    row.append(label, input);
    list.appendChild(row);
  });
}

async function updateCapacity(memberId, capacity) {
  try {
    state.view = await api("/api/capacity", {
      member_id: memberId,
      capacity,
    });
    state.members = state.view.members;
    renderAll();
    toast("团队容量已更新，建议已重算（人工范围保留）");
  } catch (err) {
    toast(err.message, true);
  }
}

function renderBanner() {
  const v = state.view;
  const banner = document.getElementById("scope-banner");
  if (v.overloaded) {
    banner.className = "banner danger";
    banner.textContent =
      `当前范围超出容量 ${v.overload_by} 人天。` +
      "超载来自人工确认保留项，相关任务卡片已标注风险来源。";
  } else if (v.remaining === 0) {
    banner.className = "banner warn";
    banner.textContent = "容量已用满，剩余容量为 0 人天。";
  } else {
    banner.className = "banner ok";
    banner.textContent =
      `建议范围共 ${v.scope_ids.length} 个任务，占用 ${v.used_estimate}/${v.total_capacity} 人天，` +
      `剩余 ${v.remaining} 人天。`;
  }
}

function renderTasks() {
  const list = document.getElementById("task-list");
  list.innerHTML = "";
  state.view.items.forEach((item) => list.appendChild(taskCard(item)));
}

function taskCard(item) {
  const card = document.createElement("div");
  card.className = "task-card";
  if (item.in_scope) card.classList.add("in-scope");
  if (item.manual) card.classList.add("manual");
  if (item.risks.length > 0) card.classList.add("has-risk");

  const head = document.createElement("div");
  head.className = "task-head";
  const title = document.createElement("div");
  title.className = "task-title";
  title.textContent = `${item.id} · ${item.title}`;
  const tag = document.createElement("span");
  tag.className = "tag";
  if (item.manual) {
    tag.classList.add("tag-manual");
    tag.textContent = "人工确认";
  } else if (item.suggested) {
    tag.classList.add("tag-suggested");
    tag.textContent = "系统建议";
  } else {
    tag.classList.add("tag-out");
    tag.textContent = "未纳入";
  }
  head.append(title, tag);

  const meta = document.createElement("div");
  meta.className = "task-meta";
  const prio = document.createElement("span");
  prio.className = "tag tag-priority";
  prio.textContent = `优先级 ${item.priority}`;
  const est = document.createElement("span");
  est.textContent = `预估 ${item.estimate} 人天`;
  const deps = document.createElement("span");
  deps.textContent = item.depends_on.length
    ? `依赖：${item.depends_on.join("、")}`
    : "无前置依赖";
  meta.append(prio, est, deps);

  const reason = document.createElement("div");
  reason.className = "task-reason";
  reason.textContent = `建议理由：${item.reason}`;

  card.append(head, meta, reason);
  card.appendChild(riskBlock(item.risks));
  card.appendChild(taskActions(item));
  return card;
}

function riskBlock(risks) {
  const ul = document.createElement("ul");
  ul.className = "risk-list";
  risks.forEach((risk) => {
    const li = document.createElement("li");
    li.className = "risk-item";
    li.textContent = `风险：${risk.message}`;
    ul.appendChild(li);
  });
  return ul;
}

function taskActions(item) {
  const wrap = document.createElement("div");
  wrap.className = "task-actions";
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "btn";
  btn.textContent = item.manual ? "移出人工范围" : "移入人工范围";
  btn.addEventListener("click", () => toggleManual(item.id, !item.manual));
  wrap.appendChild(btn);
  return wrap;
}

async function toggleManual(taskId, selected) {
  try {
    state.view = await api("/api/tasks/select", {
      task_id: taskId,
      selected,
    });
    state.tasks = state.view.items.map((item) => item.Task);
    renderAll();
    toast(selected ? "任务已移入人工确认范围" : "任务已移出人工确认范围");
  } catch (err) {
    toast(err.message, true);
  }
}

function renderDependencyEditor() {
  const editor = document.getElementById("dependency-editor");
  editor.innerHTML = "";
  state.view.items.forEach((item) => {
    const card = document.createElement("div");
    card.className = "dep-card";

    const title = document.createElement("div");
    title.className = "dep-card-title";
    title.textContent = `${item.id} · ${item.title}`;
    card.appendChild(title);

    state.view.items
      .filter((other) => other.id !== item.id)
      .forEach((other) => {
        const option = document.createElement("label");
        option.className = "dep-option";
        const checkbox = document.createElement("input");
        checkbox.type = "checkbox";
        checkbox.checked = item.depends_on.includes(other.id);
        checkbox.addEventListener("change", () =>
          updateDependencies(item, other.id, checkbox.checked)
        );
        option.append(checkbox, document.createTextNode(`依赖 ${other.id}`));
        card.appendChild(option);
      });
    editor.appendChild(card);
  });
}

async function updateDependencies(item, depId, checked) {
  const next = new Set(item.depends_on);
  if (checked) next.add(depId);
  else next.delete(depId);
  try {
    state.view = await api("/api/dependencies", {
      task_id: item.id,
      depends_on: Array.from(next),
    });
    state.tasks = state.view.items.map((entry) => entry.Task);
    renderAll();
    toast("任务依赖已更新，建议已重算（人工范围保留）");
  } catch (err) {
    toast(err.message, true);
    await refresh();
  }
}

async function savePlan() {
  try {
    state.view = await api("/api/plan/save", {});
    state.tasks = state.view.items.map((item) => item.Task);
    renderAll();
    const scope = state.view.scope_ids.length;
    toast(`计划已保存，共 ${scope} 个任务`);
  } catch (err) {
    toast(err.message, true);
  }
}

async function recompute() {
  try {
    state.view = await api("/api/recompute");
    state.members = state.view.members;
    state.tasks = state.view.items.map((item) => item.Task);
    renderAll();
    toast("已按当前容量与依赖重新计算建议");
  } catch (err) {
    toast(err.message, true);
  }
}

document.getElementById("btn-save").addEventListener("click", savePlan);
document.getElementById("btn-recompute").addEventListener("click", recompute);

refresh().catch((err) => toast(err.message, true));
