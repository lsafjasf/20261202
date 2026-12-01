"use strict";

const state = {
  materials: [],
  briefings: [],
  tasks: [],
  currentBriefingId: null,
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const payload = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(payload.error || `请求失败 (${res.status})`);
  }
  return payload.data;
}

function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.className = isError ? "toast err" : "toast";
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function esc(text) {
  const div = document.createElement("div");
  div.textContent = text == null ? "" : String(text);
  return div.innerHTML;
}

function fmtTime(value) {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString("zh-CN", { hour12: false });
}

function switchTab(name) {
  document.querySelectorAll(".tab").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.tab === name);
  });
  document.querySelectorAll(".view").forEach((view) => {
    view.classList.toggle("active", view.id === `view-${name}`);
  });
  if (name === "materials") renderMaterials();
  if (name === "tasks") loadTasks();
  if (name === "briefings") renderBriefings();
}

document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => switchTab(btn.dataset.tab));
});

const KIND_LABEL = { title: "标题方向", question: "内容问题", material: "资料建议" };
const STATUS_LABEL = {
  active: "可用",
  archived: "已归档",
  withdrawn: "已撤回",
  pending: "待写",
  merged: "已合并",
};

async function loadBriefings() {
  state.briefings = await api("/api/briefings");
  renderBriefings();
}

function renderBriefings() {
  const list = document.getElementById("briefing-list");
  if (!state.briefings.length) {
    list.innerHTML = '<div class="empty">还没有简报，输入关键词和目标读者生成一份。</div>';
    return;
  }
  list.innerHTML = state.briefings.map((b) => {
    const staleCount = b.suggestions.filter((s) => s.stale).length;
    return `
      <div class="item">
        <div class="item-title">${esc(b.keyword)} · 面向 ${esc(b.audience)}</div>
        <div class="item-sub">
          第 ${b.generation} 版 · ${b.suggestions.length} 条建议
          ${staleCount ? `<span class="stale-tag">${staleCount} 条过期</span>` : ""}
          · 更新于 ${fmtTime(b.updatedAt)}
        </div>
        <div class="item-actions">
          <button class="small primary" data-open="${esc(b.id)}">查看建议</button>
        </div>
      </div>`;
  }).join("");
  list.querySelectorAll("[data-open]").forEach((btn) => {
    btn.addEventListener("click", () => openBriefing(btn.dataset.open));
  });
}

document.getElementById("btn-create-briefing").addEventListener("click", async () => {
  const keyword = document.getElementById("brief-keyword").value;
  const audience = document.getElementById("brief-audience").value;
  try {
    const briefing = await api("/api/briefings", {
      method: "POST",
      body: { keyword, audience },
    });
    document.getElementById("brief-keyword").value = "";
    document.getElementById("brief-audience").value = "";
    await loadBriefings();
    await openBriefing(briefing.id);
    toast("简报已生成");
  } catch (err) {
    toast(err.message, true);
  }
});

async function openBriefing(id) {
  state.currentBriefingId = id;
  const b = await api(`/api/briefings/${id}`);
  const idx = state.briefings.findIndex((item) => item.id === id);
  if (idx >= 0) state.briefings[idx] = b;

  document.getElementById("briefing-detail").classList.remove("hidden");
  document.getElementById("briefing-title").textContent = `${b.keyword} · 面向 ${b.audience}`;
  document.getElementById("briefing-meta").textContent =
    `简报 ${b.id} · 第 ${b.generation} 代建议 · 更新于 ${fmtTime(b.updatedAt)}`;

  renderSuggestions(b);
  renderEvents(b);
  renderHistory(b);
  renderBriefings();
}

function sourceChips(sources) {
  if (!sources || !sources.length) return '<div class="sources">无引用来源</div>';
  const chips = sources
    .map((s) => `<span class="source-chip">${esc(s.title)} @ ${esc(s.version)}</span>`)
    .join("");
  return `<div class="sources">资料来源：${chips}</div>`;
}

function renderSuggestions(b) {
  const groups = [
    ["title", "标题方向"],
    ["question", "内容问题"],
    ["material", "内部资料建议"],
  ];
  const root = document.getElementById("suggestion-groups");
  root.innerHTML = groups.map(([kind, label]) => {
    const items = b.suggestions.filter((s) => s.kind === kind);
    const body = items.length
      ? items.map((s) => `
          <div class="sug ${s.stale ? "stale" : ""}">
            <div class="sug-head">
              <span class="badge kind-${esc(s.kind)}">${KIND_LABEL[s.kind]}</span>
              ${s.stale ? '<span class="stale-tag">已过期</span>' : ""}
              ${kind === "material" ? `<span class="item-sub">相关度 ${s.relevance}</span>` : ""}
            </div>
            <div class="sug-content">${esc(s.content)}</div>
            ${s.stale && s.staleReason ? `<div class="stale-reason">${esc(s.staleReason)}</div>` : ""}
            ${sourceChips(s.sources)}
            <div class="item-actions">
              <button class="small primary" data-task="${esc(s.id)}">添加为待写任务</button>
            </div>
          </div>`).join("")
      : '<div class="empty">本类暂无建议</div>';
    return `<div class="group-title">${label}</div>${body}`;
  }).join("");

  root.querySelectorAll("[data-task]").forEach((btn) => {
    btn.addEventListener("click", () => createTask(b.id, btn.dataset.task));
  });
}

function renderEvents(b) {
  const el = document.getElementById("briefing-events");
  el.innerHTML = b.events
    .slice()
    .reverse()
    .map((e) => `<li>${fmtTime(e.at)} · ${esc(e.reason)}：${esc(e.detail)}</li>`)
    .join("");
}

function renderHistory(b) {
  const el = document.getElementById("briefing-history");
  if (!b.history.length) {
    el.innerHTML = '<div class="empty">尚无历史版本</div>';
    return;
  }
  el.innerHTML = b.history
    .slice()
    .reverse()
    .map((gen) => `
      <details>
        <summary>第 ${gen.number} 代 · ${esc(gen.reason)} · ${fmtTime(gen.createdAt)} · ${gen.suggestions.length} 条</summary>
        <div>${gen.suggestions.map((s) => `
          <div class="sug ${s.stale ? "stale" : ""}">
            <span class="badge kind-${esc(s.kind)}">${KIND_LABEL[s.kind]}</span>
            <span class="sug-content">${esc(s.content)}</span>
            ${sourceChips(s.sources)}
          </div>`).join("")}</div>
      </details>`)
    .join("");
}

document.getElementById("btn-close-detail").addEventListener("click", () => {
  document.getElementById("briefing-detail").classList.add("hidden");
  state.currentBriefingId = null;
});

document.getElementById("btn-recompute").addEventListener("click", async () => {
  if (!state.currentBriefingId) return;
  try {
    await api(`/api/briefings/${state.currentBriefingId}/recompute`, { method: "POST" });
    await openBriefing(state.currentBriefingId);
    toast("建议已重算");
  } catch (err) {
    toast(err.message, true);
  }
});

async function loadMaterials() {
  state.materials = await api("/api/materials");
  if (!document.getElementById("view-materials").classList.contains("active")) return;
  renderMaterials();
}

function renderMaterials() {
  const root = document.getElementById("material-list");
  if (!state.materials.length) {
    root.innerHTML = '<div class="empty">暂无内部资料。</div>';
    return;
  }
  root.innerHTML = state.materials.map((m) => `
    <div class="item" data-mat="${esc(m.id)}">
      <div class="item-title">
        ${esc(m.title)}
        <span class="badge status-${esc(m.status)}">${STATUS_LABEL[m.status] || m.status}</span>
      </div>
      <div class="item-sub">${esc(m.summary)}</div>
      <div class="item-sub">标签：${(m.tags || []).map(esc).join(" / ") || "无"}</div>
      <div class="versions">
        ${m.versions.map((v) => `
          <span class="version-pill ${v.version === m.currentVersion ? "current" : ""}"
                data-switch="${esc(v.version)}" title="${esc(v.note)}">
            ${esc(v.version)}${v.version === m.currentVersion ? "（当前）" : ""}
          </span>`).join("")}
      </div>
      <div class="inline-form">
        <input type="text" placeholder="新版本号，如 v3.1" data-new-version>
        <input type="text" placeholder="版本说明（可选）" data-new-note>
        <button class="small primary" data-publish>发布新版本</button>
        ${m.status === "active"
          ? `<button class="small" data-status="archived">归档</button>
             <button class="small" data-status="withdrawn">撤回</button>`
          : `<button class="small" data-status="active">恢复可用</button>`}
      </div>
    </div>`).join("");

  root.querySelectorAll("[data-mat]").forEach((card) => {
    const id = card.dataset.mat;
    card.querySelector("[data-publish]").addEventListener("click", async () => {
      const version = card.querySelector("[data-new-version]").value;
      const note = card.querySelector("[data-new-note]").value;
      try {
        await api(`/api/materials/${id}/versions`, { method: "POST", body: { version, note } });
        toast("新版本已发布，相关建议标记为过期");
        await refreshAll();
      } catch (err) {
        toast(err.message, true);
      }
    });
    card.querySelectorAll("[data-switch]").forEach((pill) => {
      if (pill.classList.contains("current")) return;
      pill.addEventListener("click", async () => {
        try {
          await api(`/api/materials/${id}/switch`, {
            method: "POST",
            body: { version: pill.dataset.switch },
          });
          toast("版本已切换，相关简报建议已重算");
          await refreshAll();
        } catch (err) {
          toast(err.message, true);
        }
      });
    });
    card.querySelectorAll("[data-status]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          await api(`/api/materials/${id}/status`, {
            method: "POST",
            body: { status: btn.dataset.status },
          });
          toast("资料状态已更新");
          await refreshAll();
        } catch (err) {
          toast(err.message, true);
        }
      });
    });
  });
}

document.getElementById("btn-create-material").addEventListener("click", async () => {
  const title = document.getElementById("mat-title").value;
  const summary = document.getElementById("mat-summary").value;
  const tags = document.getElementById("mat-tags").value
    .split(/[,，、]/)
    .map((t) => t.trim())
    .filter(Boolean);
  try {
    await api("/api/materials", { method: "POST", body: { title, summary, tags } });
    document.getElementById("mat-title").value = "";
    document.getElementById("mat-summary").value = "";
    document.getElementById("mat-tags").value = "";
    await loadMaterials();
    toast("资料已新增");
  } catch (err) {
    toast(err.message, true);
  }
});

async function createTask(briefingId, suggestionId) {
  try {
    await api(`/api/briefings/${briefingId}/tasks`, {
      method: "POST",
      body: { suggestionId },
    });
    toast("已添加为待写任务");
  } catch (err) {
    toast(err.message, true);
  }
}

async function loadTasks() {
  state.tasks = await api("/api/tasks");
  renderTasks();
}

function renderTasks() {
  const root = document.getElementById("task-list");
  if (!state.tasks.length) {
    root.innerHTML = '<div class="empty">还没有待写任务，可在简报详情中添加。</div>';
    return;
  }
  root.innerHTML = state.tasks
    .slice()
    .reverse()
    .map((t) => `
      <div class="item">
        <div class="item-title">
          <span class="badge kind-${esc(t.kind)}">${KIND_LABEL[t.kind]}</span>
          <span class="badge task-${esc(t.status)}">${STATUS_LABEL[t.status]}</span>
          ${esc(t.content)}
        </div>
        <div class="item-sub">来源简报：${esc(t.briefingId)} · 创建于 ${fmtTime(t.createdAt)}</div>
        ${sourceChips(t.sources)}
        ${t.status === "pending" ? `
          <div class="inline-form">
            <input type="text" placeholder="合并说明（可选）" data-merge-note>
            <button class="small primary" data-merge="${esc(t.id)}">合并任务并触发重算</button>
          </div>` : `<div class="item-sub">合并于 ${fmtTime(t.mergedAt)} ${t.note ? `· ${esc(t.note)}` : ""}</div>`}
      </div>`).join("");

  root.querySelectorAll("[data-merge]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const note = btn.closest(".item").querySelector("[data-merge-note]").value;
      try {
        await api(`/api/tasks/${btn.dataset.merge}/merge`, { method: "POST", body: { note } });
        toast("任务已合并，简报建议已重算");
        await refreshAll();
      } catch (err) {
        toast(err.message, true);
      }
    });
  });
}

async function refreshAll() {
  await Promise.all([loadMaterials(), loadBriefings(), loadTasks()]);
  if (state.currentBriefingId) {
    await openBriefing(state.currentBriefingId);
  }
}

loadMaterials();
loadBriefings();
