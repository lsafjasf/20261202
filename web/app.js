"use strict";

const state = {
  teams: [],
  requests: [],
  currentId: null,
  pollTimer: null,
};

const $ = (id) => document.getElementById(id);

function operator() {
  return ($("operator").value || "").trim();
}

function ensureOperator() {
  const name = operator();
  if (!name) {
    toast("请先在右上角填写当前处理人", true);
    $("operator").focus();
    return "";
  }
  return name;
}

async function api(method, url, body) {
  const opts = {
    method,
    headers: { "Content-Type": "application/json" },
  };
  if (operator()) opts.headers["X-Operator"] = operator();
  if (body !== undefined) opts.body = JSON.stringify(body);
  const resp = await fetch(url, opts);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(data.error || `请求失败（${resp.status}）`);
  }
  return data;
}

let toastTimer = null;
function toast(msg, isErr) {
  const el = $("toast");
  el.textContent = msg;
  el.className = "toast" + (isErr ? " err" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add("hidden"), 3200);
}

function fmtTime(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  return d.toLocaleString("zh-CN", { hour12: false });
}

function teamName(id) {
  const t = state.teams.find((x) => x.id === id);
  return t ? t.name : (id || "未分配");
}

async function loadTeams() {
  state.teams = await api("GET", "/api/teams");
  renderTeams();
  renderTeamFilter();
}

function renderTeamFilter() {
  const sel = $("filter-team");
  const keep = sel.value;
  sel.innerHTML = '<option value="">全部队列</option>' +
    state.teams.map((t) => `<option value="${t.id}">${t.name}</option>`).join("");
  sel.value = keep;
}

function renderTeams() {
  $("teams").innerHTML = state.teams.map((t) => {
    const full = t.available <= 0;
    return `
      <div class="team">
        <div class="row">
          <span class="name">${t.name}</span>
          <span class="cap ${full ? "full" : ""}">占用 ${t.used}/${t.capacity}</span>
        </div>
        <div class="duty">${t.duty}</div>
        <div class="muted">所需材料：${t.materials.join("、")}</div>
        <div class="cap-editor">
          <input type="number" min="0" value="${t.capacity}" data-team="${t.id}" class="cap-input" />
          <button data-cap-team="${t.id}" class="cap-save">调整容量</button>
        </div>
      </div>`;
  }).join("");

  document.querySelectorAll(".cap-save").forEach((btn) => {
    btn.addEventListener("click", async () => {
      if (!ensureOperator()) return;
      const id = btn.dataset.capTeam;
      const input = document.querySelector(`.cap-input[data-team="${id}"]`);
      const capacity = Math.max(0, parseInt(input.value, 10) || 0);
      try {
        await api("PUT", `/api/teams/${id}/capacity`, { capacity });
        toast("队列容量已更新");
        await refreshAll();
      } catch (e) {
        toast(e.message, true);
      }
    });
  });
}

$("submit-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  try {
    const created = await api("POST", "/api/requests", {
      title: $("f-title").value.trim(),
      content: $("f-content").value.trim(),
      submitter: $("f-submitter").value.trim(),
    });
    $("submit-form").reset();
    toast(`已提交 ${created.id}，建议进入「${teamName(created.suggested.teamId)}」`);
    await loadRequests();
    openDrawer(created.id);
  } catch (e) {
    toast(e.message, true);
  }
});

async function loadRequests() {
  const params = new URLSearchParams();
  const q = $("search").value.trim();
  const status = $("filter-status").value;
  const team = $("filter-team").value;
  if (q) params.set("q", q);
  if (status) params.set("status", status);
  if (team) params.set("team", team);
  state.requests = await api("GET", `/api/requests?${params.toString()}`);
  renderList();
}

function statusBadge(status) {
  const map = {
    submitted: "待分流",
    triaged: "已分流",
    confirmed: "已确认",
    closed: "已关闭",
  };
  return `<span class="badge b-${status}">${map[status] || status}</span>`;
}

function renderList() {
  const box = $("request-list");
  if (!state.requests.length) {
    box.innerHTML = '<div class="empty">没有符合条件的请求</div>';
    return;
  }
  box.innerHTML = state.requests.map((r) => {
    const lock = r.lock && new Date(r.lock.expires) > new Date()
      ? `<span class="badge lock-tag">${r.lock.holder} 处理中</span>` : "";
    return `
      <div class="req" data-id="${r.id}">
        <div class="line1">
          <span class="title">${r.id} · ${escapeHtml(r.title)}</span>
          ${statusBadge(r.status)}
        </div>
        <div class="meta">
          <span>队列：${teamName(r.teamId)}</span>
          <span>负责人：${r.owner || "待指定"}</span>
          <span>提交人：${escapeHtml(r.submitter)}</span>
          <span>材料 ${r.materials.length} 份</span>
          ${lock}
          <span>${fmtTime(r.updatedAt)}</span>
        </div>
      </div>`;
  }).join("");

  box.querySelectorAll(".req").forEach((el) => {
    el.addEventListener("click", () => openDrawer(el.dataset.id));
  });
}

function escapeHtml(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

async function refreshAll() {
  await Promise.all([loadTeams(), loadRequests()]);
  if (state.currentId) {
    try {
      const fresh = await api("GET", `/api/requests/${state.currentId}`);
      renderDrawer(fresh);
    } catch (e) {
      closeDrawer();
    }
  }
}

$("refresh").addEventListener("click", refreshAll);
["search", "filter-status", "filter-team"].forEach((id) => {
  $(id).addEventListener("input", loadRequests);
});

function closeDrawer() {
  state.currentId = null;
  $("drawer").classList.add("hidden");
}
$("drawer-close").addEventListener("click", closeDrawer);
$("drawer-mask").addEventListener("click", closeDrawer);

async function openDrawer(id) {
  state.currentId = id;
  $("drawer").classList.remove("hidden");
  try {
    const r = await api("GET", `/api/requests/${id}`);
    renderDrawer(r);
  } catch (e) {
    toast(e.message, true);
  }
}

function renderDrawer(r) {
  const now = new Date();
  const lockValid = r.lock && new Date(r.lock.expires) > now;
  const mine = lockValid && r.lock.holder === operator();
  const teamOptions = state.teams
    .map((t) => `<option value="${t.id}" ${t.id === r.teamId ? "selected" : ""}>${t.name}</option>`)
    .join("");

  let actions = "";
  if (!lockValid) {
    actions += `<button data-act="lock" class="primary">锁定并开始处理</button>`;
  } else if (mine) {
    actions += `<button data-act="release">释放锁定</button>`;
  } else {
    actions += `<span class="badge lock-tag">${r.lock.holder} 正在处理（至 ${fmtTime(r.lock.expires)}）</span>`;
  }
  if (mine) {
    if (r.status === "submitted") actions += `<button data-act="confirm" class="primary">确认建议并入队</button>`;
    if (r.status === "triaged") actions += `<button data-act="confirm" class="primary">负责人确认受理</button>`;
    if (r.status === "triaged" || r.status === "confirmed") {
      actions += `<button data-act="rollback" class="danger">回退最近分流</button>`;
    }
  }

  const sug = r.suggested;
  $("drawer-body").innerHTML = `
    <div class="section">
      <h3>基本信息</h3>
      <div class="kv"><span class="k">编号</span><span>${r.id}</span></div>
      <div class="kv"><span class="k">标题</span><span>${escapeHtml(r.title)}</span></div>
      <div class="kv"><span class="k">内容</span><span>${escapeHtml(r.content)}</span></div>
      <div class="kv"><span class="k">状态</span><span>${statusBadge(r.status)}</span></div>
      <div class="kv"><span class="k">队列</span><span>${teamName(r.teamId)}</span></div>
      <div class="kv"><span class="k">负责人</span><span>${r.owner || "待指定"}</span></div>
    </div>
    <div class="section">
      <h3>模型受理建议（本地 mock）</h3>
      ${sug ? `
        <div class="kv"><span class="k">建议队列</span><span>${teamName(sug.teamId)}</span></div>
        <div class="kv"><span class="k">建议负责人</span><span>${escapeHtml(sug.owner)}</span></div>
        <div class="kv"><span class="k">置信度</span><span>${Math.round(sug.confidence * 100)}%</span></div>
        <div class="kv"><span class="k">判断依据</span><span>${(sug.reasons || []).map(escapeHtml).join("；")}</span></div>
        <div class="kv"><span class="k">所需材料</span><span>${(sug.materials || []).map(escapeHtml).join("、")}</span></div>
      ` : '<div class="muted">暂无建议</div>'}
    </div>
    <div class="section">
      <h3>操作</h3>
      <div class="actions">${actions || '<span class="muted">锁定后才能执行分流操作</span>'}</div>
      ${mine ? `
        <div class="inline-form">
          <div class="row">
            <select id="reassign-team">${teamOptions}</select>
            <input id="reassign-owner" type="text" placeholder="新负责人（可选）" value="${escapeHtml(r.owner)}" />
          </div>
          <input id="reassign-note" type="text" placeholder="改派原因（可选）" />
          <button data-act="reassign">改派到所选队列</button>
        </div>
        <div class="inline-form">
          <input id="mat-title" type="text" placeholder="补充材料标题" />
          <textarea id="mat-content" rows="3" placeholder="补充信息内容，可能触发重新分类"></textarea>
          <button data-act="supplement" class="primary">补充信息并重新分类</button>
        </div>` : ""}
    </div>
    <div class="section">
      <h3>补充材料（${r.materials.length}）</h3>
      ${r.materials.length ? r.materials.map((m) => `
        <div class="material-item">
          <strong>${escapeHtml(m.title)}</strong>
          <div class="muted">${escapeHtml(m.addedBy)} · ${fmtTime(m.addedAt)}</div>
          <div>${escapeHtml(m.content)}</div>
        </div>`).join("") : '<div class="muted">暂无材料</div>'}
    </div>
    <div class="section">
      <h3>处理与改派历史</h3>
      ${r.history.slice().reverse().map((h) => `
        <div class="history-item">
          <div><strong>${actionText(h.action)}</strong> <span class="at">${fmtTime(h.at)} · ${escapeHtml(h.operator)}</span></div>
          ${h.fromTeam || h.toTeam ? `<div>${teamName(h.fromTeam)} → ${teamName(h.toTeam)}</div>` : ""}
          ${h.fromOwner || h.toOwner ? `<div class="muted">负责人：${escapeHtml(h.fromOwner || "—")} → ${escapeHtml(h.toOwner || "—")}</div>` : ""}
          ${h.note ? `<div>${escapeHtml(h.note)}</div>` : ""}
          ${h.reason ? `<div class="muted">${escapeHtml(h.reason)}</div>` : ""}
        </div>`).join("")}
    </div>`;

  bindDrawerActions(r);
}

function actionText(a) {
  return {
    submit: "提交问题",
    triage: "确认入队",
    confirm: "确认受理",
    reassign: "手动改派",
    supplement: "补充材料",
    reclassify: "补充触发重分类",
    reclassify_blocked: "重分类被容量阻断",
    rollback: "分类回退",
  }[a] || a;
}

function bindDrawerActions(r) {
  const wrap = $("drawer-body");
  wrap.querySelectorAll("[data-act]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      if (!ensureOperator()) return;
      const act = btn.dataset.act;
      try {
        if (act === "lock") {
          await api("POST", `/api/requests/${r.id}/lock`, {});
          toast("已锁定，其他处理人无法同时操作");
        } else if (act === "release") {
          await api("DELETE", `/api/requests/${r.id}/lock`, {});
          toast("已释放锁定");
        } else if (act === "confirm") {
          const out = await api("POST", `/api/requests/${r.id}/confirm`, {});
          toast(out.status === "confirmed" ? "已确认受理" : "已按建议入队并占用容量");
        } else if (act === "reassign") {
          await api("POST", `/api/requests/${r.id}/reassign`, {
            teamId: $("reassign-team").value,
            owner: $("reassign-owner").value.trim(),
            note: $("reassign-note").value.trim(),
          });
          toast("改派完成，历史已记录");
        } else if (act === "supplement") {
          const title = $("mat-title").value.trim();
          const content = $("mat-content").value.trim();
          if (!title || !content) throw new Error("请填写材料标题和内容");
          const out = await api("POST", `/api/requests/${r.id}/supplement`, { title, content });
          const moved = out.request.teamId !== r.teamId;
          toast(moved
            ? `已重分类到「${teamName(out.request.teamId)}」，原负责人与材料保留`
            : "材料已保存，队列未变化");
        } else if (act === "rollback") {
          const note = prompt("请填写回退原因（可留空）") || "";
          await api("POST", `/api/requests/${r.id}/rollback`, { note });
          toast("已回退，负责人和材料均保留");
        }
        await refreshAll();
      } catch (e) {
        toast(e.message, true);
      }
    });
  });
}

function startPolling() {
  state.pollTimer = setInterval(refreshAll, 8000);
}

loadTeams().then(loadRequests).then(startPolling).catch((e) => toast(e.message, true));
