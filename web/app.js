import { hydrateIcons, icon } from "./icons.js";
import {
  activityDialog,
  addTaskDialog,
  assignDialog,
  changeDialog,
  createDialog,
  createPreview,
  dashboardView,
  deleteDialog,
  detailView,
  escapeHTML,
  guideDialog,
  impactDialog,
} from "./render.js";

const view = document.querySelector("#app-view");
const dialogRoot = document.querySelector("#dialog-root");
const toastRegion = document.querySelector("#toast-region");
const breadcrumb = document.querySelector("#breadcrumb");

const state = {
  options: null,
  items: [],
  filter: "all",
  checklist: null,
  route: { name: "dashboard" },
  routeToken: 0,
};

const api = {
  async request(path, options = {}) {
    const response = await fetch(path, {
      headers: { "Content-Type": "application/json" },
      ...options,
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(payload.error || "请求失败，请稍后重试");
    }
    return payload;
  },
  options() {
    return this.request("/api/options");
  },
  list() {
    return this.request("/api/checklists");
  },
  getChecklist(id) {
    return this.request(`/api/checklists/${encodeURIComponent(id)}`);
  },
  createChecklist(payload) {
    return this.request("/api/checklists", { method: "POST", body: JSON.stringify(payload) });
  },
  updateDetails(id, payload) {
    return this.request(`/api/checklists/${encodeURIComponent(id)}/details`, {
      method: "PUT",
      body: JSON.stringify(payload),
    });
  },
  updateTask(id, taskID, payload) {
    return this.request(`/api/checklists/${encodeURIComponent(id)}/tasks/${encodeURIComponent(taskID)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
  },
  addTask(id, payload) {
    return this.request(`/api/checklists/${encodeURIComponent(id)}/tasks`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
  deleteTask(id, taskID, payload) {
    return this.request(`/api/checklists/${encodeURIComponent(id)}/tasks/${encodeURIComponent(taskID)}`, {
      method: "DELETE",
      body: JSON.stringify(payload),
    });
  },
};

async function init() {
  hydrateIcons(document);
  renderLoading();
  try {
    const [options, list] = await Promise.all([api.options(), api.list()]);
    state.options = options;
    state.items = list.items || [];
    await resolveRoute(true);
  } catch (error) {
    view.innerHTML = errorPanel(error.message);
    toast("加载失败", error.message, true);
  }
}

function currentRoute() {
  const match = location.hash.match(/^#\/checklists\/([^/?#]+)/);
  if (match) return { name: "detail", id: decodeURIComponent(match[1]) };
  return { name: "dashboard" };
}

async function resolveRoute(initial = false) {
  const route = currentRoute();
  const token = ++state.routeToken;
  state.route = route;
  if (route.name === "dashboard") {
    state.checklist = null;
    if (!initial && !state.items.length) {
      try {
        const list = await api.list();
        state.items = list.items || [];
      } catch (error) {
        toast("刷新失败", error.message, true);
      }
    }
    render();
    return;
  }
  renderLoading(true);
  try {
    const payload = await api.getChecklist(route.id);
    if (token !== state.routeToken) return;
    state.checklist = payload.checklist;
    render();
  } catch (error) {
    if (token !== state.routeToken) return;
    location.hash = "#/";
    toast("无法打开清单", error.message, true);
  }
}

function render() {
  if (state.route.name === "detail" && state.checklist) {
    breadcrumb.innerHTML = `<span>People Ops</span><span data-icon="chevron"></span><strong>${escapeHTML(state.checklist.employeeName)} · 入职清单</strong>`;
    hydrateIcons(breadcrumb);
    view.innerHTML = detailView(state.checklist);
    return;
  }
  breadcrumb.innerHTML = '<span>People Ops</span><span data-icon="chevron"></span><strong>入职工作台</strong>';
  hydrateIcons(breadcrumb);
  view.innerHTML = dashboardView(state.items, state.filter);
}

function renderLoading(detail = false) {
  if (detail) {
    view.innerHTML = `
      <div class="loading-dashboard">
        <div class="skeleton" style="height:42px;width:210px"></div>
        <div class="skeleton" style="height:174px"></div>
        <div class="detail-grid">
          <div class="skeleton" style="height:430px"></div>
          <div class="skeleton" style="height:340px"></div>
        </div>
      </div>
    `;
    return;
  }
  view.innerHTML = `
    <div class="loading-dashboard">
      <div class="skeleton loading-hero"></div>
      <div class="loading-grid">
        <div class="skeleton loading-card"></div>
        <div class="skeleton loading-card"></div>
        <div class="skeleton loading-card"></div>
      </div>
    </div>
  `;
}

function errorPanel(message) {
  return `
    <div class="empty-panel">
      <span class="empty-art">${icon("alert")}</span>
      <h3>暂时无法读取入职数据</h3>
      <p>${escapeHTML(message)}</p>
      <button class="button button-dark" type="button" data-action="retry">重新加载</button>
    </div>
  `;
}

function localDate(offsetDays = 0) {
  const value = new Date();
  value.setDate(value.getDate() + offsetDays);
  const month = String(value.getMonth() + 1).padStart(2, "0");
  const day = String(value.getDate()).padStart(2, "0");
  return `${value.getFullYear()}-${month}-${day}`;
}

function toast(title, message = "", isError = false) {
  while (toastRegion.children.length >= 3) {
    toastRegion.firstElementChild.remove();
  }
  const element = document.createElement("div");
  element.className = `toast${isError ? " error" : ""}`;
  element.innerHTML = `
    <span class="toast-icon">${icon(isError ? "alert" : "check")}</span>
    <div><strong>${escapeHTML(title)}</strong>${message ? `<span>${escapeHTML(message)}</span>` : ""}</div>
  `;
  toastRegion.append(element);
  window.setTimeout(() => {
    element.style.opacity = "0";
    element.style.transform = "translateY(5px)";
    window.setTimeout(() => element.remove(), 180);
  }, 3000);
}

function openDialog(html) {
  closeDialog();
  dialogRoot.innerHTML = html;
  document.body.style.overflow = "hidden";
  window.requestAnimationFrame(() => {
    const target = dialogRoot.querySelector("input:not([type=radio]), textarea, select, button");
    if (target) target.focus({ preventScroll: true });
  });
}

function closeDialog() {
  dialogRoot.innerHTML = "";
  document.body.style.overflow = "";
}

function findTask(taskID) {
  return state.checklist?.tasks.find((task) => task.id === taskID);
}

function showFormError(form, message) {
  const target = form.querySelector("[data-form-error]");
  if (!target) return;
  target.textContent = message;
  target.classList.add("visible");
}

function clearFormError(form) {
  const target = form.querySelector("[data-form-error]");
  if (!target) return;
  target.textContent = "";
  target.classList.remove("visible");
}

async function withFormSubmit(form, action) {
  clearFormError(form);
  const button = form.querySelector('button[type="submit"]');
  const original = button?.innerHTML;
  if (button) {
    button.disabled = true;
    button.textContent = "处理中…";
  }
  try {
    await action();
  } catch (error) {
    showFormError(form, error.message);
  } finally {
    if (button && button.isConnected) {
      button.disabled = false;
      button.innerHTML = original;
    }
  }
}

async function handleAction(element) {
  const action = element.dataset.action;
  if (!action) return;
  switch (action) {
    case "new-checklist":
      openDialog(createDialog(state.options, {
        startDate: localDate(7),
        position: state.options.positions[0]?.key,
      }));
      break;
    case "open-guide":
      openDialog(guideDialog());
      break;
    case "close-dialog":
      closeDialog();
      break;
    case "open-checklist":
      if (element.dataset.id) location.hash = `#/checklists/${encodeURIComponent(element.dataset.id)}`;
      break;
    case "back-dashboard":
      location.hash = "#/";
      break;
    case "filter-dashboard":
      state.filter = element.dataset.filter || "all";
      render();
      break;
    case "retry":
      init();
      break;
    case "toggle-task-menu":
      toggleTaskMenu(element.dataset.id);
      break;
    case "toggle-task":
      await toggleTask(element.dataset.id);
      break;
    case "assign-owner": {
      const task = findTask(element.dataset.id);
      if (!task) return;
      openDialog(assignDialog(task, state.options));
      break;
    }
    case "open-change":
      openDialog(changeDialog(state.checklist, state.options));
      break;
    case "open-add-task":
      openDialog(addTaskDialog(state.checklist, state.options));
      break;
    case "delete-task": {
      const task = findTask(element.dataset.id);
      if (task) openDialog(deleteDialog(task));
      break;
    }
    case "show-activity":
      openDialog(activityDialog(state.checklist));
      break;
    case "show-impact": {
      const log = state.checklist?.changeLogs.find((item) => item.id === element.dataset.logId);
      if (log) openDialog(impactDialog(state.checklist, log));
      break;
    }
    default:
      break;
  }
}

function toggleTaskMenu(taskID) {
  const target = document.querySelector(`[data-menu-for="${CSS.escape(taskID)}"]`);
  const wasHidden = target?.hidden;
  document.querySelectorAll(".task-menu").forEach((menu) => {
    menu.hidden = true;
  });
  if (target) target.hidden = !wasHidden;
}

function closeTaskMenus() {
  document.querySelectorAll(".task-menu").forEach((menu) => {
    menu.hidden = true;
  });
}

async function toggleTask(taskID) {
  const task = findTask(taskID);
  if (!task || !state.checklist) return;
  const completing = task.status !== "completed";
  try {
    const payload = await api.updateTask(state.checklist.id, taskID, {
      action: completing ? "complete" : "reopen",
      actor: "管理员",
      note: completing ? "" : "管理员重新打开任务",
    });
    state.checklist = payload.checklist;
    render();
    refreshItems();
    toast(completing ? "任务已完成" : "任务已重新打开", task.title);
  } catch (error) {
    toast("操作失败", error.message, true);
  }
}

async function refreshItems() {
  try {
    const payload = await api.list();
    state.items = payload.items || [];
  } catch {
    // The detail view remains usable if the dashboard refresh is unavailable.
  }
}

function updateCreatePreview(form) {
  const preview = document.querySelector("#create-preview");
  if (!preview) return;
  const selected = form.querySelector('input[name="position"]:checked')?.value;
  const date = form.querySelector('[name="startDate"]')?.value;
  preview.innerHTML = createPreview(state.options, selected, date);
  form.querySelectorAll(".position-option").forEach((option) => {
    const input = option.querySelector('input[name="position"]');
    option.classList.toggle("selected", Boolean(input?.checked));
  });
}

document.addEventListener("click", async (event) => {
  const actionElement = event.target.closest("[data-action]");
  if (actionElement) {
    if (actionElement.dataset.action !== "toggle-task-menu") closeTaskMenus();
    try {
      await handleAction(actionElement);
    } catch (error) {
      toast("操作失败", error.message, true);
    }
    return;
  }
  closeTaskMenus();
});

document.addEventListener("change", (event) => {
  const form = event.target.closest('form[data-form="create-checklist"]');
  if (form) updateCreatePreview(form);
  const assignForm = event.target.closest('form[data-form="assign-task"]');
  if (assignForm && event.target.name === "owner") {
    assignForm.querySelectorAll(".owner-option").forEach((option) => {
      option.classList.toggle("selected", Boolean(option.querySelector("input:checked")));
    });
  }
});

document.addEventListener("input", (event) => {
  const form = event.target.closest('form[data-form="create-checklist"]');
  if (form && event.target.name !== "position") updateCreatePreview(form);
});

document.addEventListener("submit", async (event) => {
  const form = event.target.closest("form[data-form]");
  if (!form) return;
  event.preventDefault();
  const kind = form.dataset.form;
  if (kind === "create-checklist") await submitCreate(form);
  if (kind === "change-details") await submitChange(form);
  if (kind === "assign-task") await submitAssignment(form);
  if (kind === "add-task") await submitAddTask(form);
  if (kind === "delete-task") await submitDeleteTask(form);
});

async function submitCreate(form) {
  const data = new FormData(form);
  const employeeName = String(data.get("employeeName") || "").trim();
  const position = String(data.get("position") || "");
  const startDate = String(data.get("startDate") || "");
  if (!employeeName) {
    showFormError(form, "请输入新同事姓名");
    return;
  }
  if (!position) {
    showFormError(form, "请选择岗位");
    return;
  }
  if (!startDate) {
    showFormError(form, "请选择入职日期");
    return;
  }
  await withFormSubmit(form, async () => {
    const payload = await api.createChecklist({ employeeName, position, startDate, actor: "管理员" });
    closeDialog();
    await refreshItems();
    state.checklist = payload.checklist;
    location.hash = `#/checklists/${encodeURIComponent(payload.checklist.id)}`;
    toast("入职清单已生成", `${employeeName} · ${payload.checklist.tasks.length} 项准备任务`);
  });
}

async function submitChange(form) {
  if (!state.checklist) return;
  const data = new FormData(form);
  const position = String(data.get("position") || "");
  const startDate = String(data.get("startDate") || "");
  const reason = String(data.get("reason") || "").trim();
  if (!startDate) {
    showFormError(form, "请选择入职日期");
    return;
  }
  await withFormSubmit(form, async () => {
    const payload = await api.updateDetails(state.checklist.id, {
      position,
      startDate,
      reason,
      actor: "管理员",
    });
    state.checklist = payload.checklist;
    closeDialog();
    render();
    refreshItems();
    const log = payload.checklist.changeLogs.find((item) => item.id === payload.checklist.latestImpactLog);
    if (log) openDialog(impactDialog(payload.checklist, log, payload.impact));
  });
}

async function submitAssignment(form) {
  if (!state.checklist) return;
  const data = new FormData(form);
  const owner = String(data.get("owner") || "");
  const note = String(data.get("note") || "").trim();
  const task = findTask(form.dataset.taskId);
  if (!task) return;
  if (!owner || owner === task.owner) {
    showFormError(form, owner === task.owner ? "请选择不同的新负责人" : "请选择新负责人");
    return;
  }
  await withFormSubmit(form, async () => {
    const payload = await api.updateTask(state.checklist.id, task.id, {
      action: "assign",
      owner,
      note,
      actor: "管理员",
    });
    state.checklist = payload.checklist;
    closeDialog();
    render();
    refreshItems();
    toast("负责人已交接", `${task.owner} → ${owner}`);
  });
}

async function submitAddTask(form) {
  if (!state.checklist) return;
  const data = new FormData(form);
  const title = String(data.get("title") || "").trim();
  if (!title) {
    showFormError(form, "请输入任务名称");
    return;
  }
  await withFormSubmit(form, async () => {
    const payload = await api.addTask(state.checklist.id, {
      title,
      category: data.get("category"),
      owner: data.get("owner"),
      dueDate: data.get("dueDate"),
      note: data.get("note"),
      actor: "管理员",
    });
    state.checklist = payload.checklist;
    closeDialog();
    render();
    refreshItems();
    toast("任务已添加", title);
  });
}

async function submitDeleteTask(form) {
  if (!state.checklist) return;
  const task = findTask(form.dataset.taskId);
  if (!task) return;
  const data = new FormData(form);
  await withFormSubmit(form, async () => {
    const payload = await api.deleteTask(state.checklist.id, task.id, {
      actor: "管理员",
      reason: String(data.get("reason") || "").trim(),
    });
    state.checklist = payload.checklist;
    closeDialog();
    render();
    refreshItems();
    toast("任务已删除", task.title);
  });
}

window.addEventListener("hashchange", () => {
  resolveRoute();
});

dialogRoot.addEventListener("click", (event) => {
  if (event.target.matches("[data-dialog-backdrop]")) closeDialog();
});

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    if (dialogRoot.children.length) {
      closeDialog();
      return;
    }
    closeTaskMenus();
  }
  if ((event.key === "Enter" || event.key === " ") && event.target.matches(".checklist-card")) {
    event.preventDefault();
    handleAction(event.target);
  }
});

init();
