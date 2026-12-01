"use strict";

const state = { meta: null };

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await resp.json();
  if (!resp.ok) throw new Error(data.error || "请求失败");
  return data;
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function scopeTags(scopes) {
  return `<span class="scopes">${(scopes || []).map((s) => `<span>${esc(s)}</span>`).join("")}</span>`;
}

function fillSelect(select, entries, withBlank = false) {
  const current = select.value;
  select.innerHTML = "";
  if (withBlank) select.appendChild(new Option("不限定", ""));
  for (const [value, label] of entries) {
    select.appendChild(new Option(label, value));
  }
  if (current) select.value = current;
}

async function loadMeta() {
  state.meta = await api("/api/meta");
  const tenants = [...new Set(Object.values(state.meta.users).map((u) => u.tenantId))];
  fillSelect($("tenantId"), tenants.map((t) => [t, t]));
  fillSelect($("invTenant"), tenants.map((t) => [t, t]));
  fillSelect($("modelVersion"), Object.entries(state.meta.modelVersions));
  fillSelect($("invModel"), Object.entries(state.meta.modelVersions), true);
  fillSelect($("indexId"), Object.entries(state.meta.indexes).map(([id, m]) => [id, `${id}（${m.version}）`]));
  fillSelect($("invIndex"), Object.entries(state.meta.indexes).map(([id, m]) => [id, `${id}（${m.version}）`]), true);
  syncUsers();
}

function currentUserScopes() {
  const user = state.meta.users[$("userId").value];
  return user ? user.scopes : [];
}

function syncUsers() {
  const tenant = $("tenantId").value;
  const users = Object.entries(state.meta.users)
    .filter(([, u]) => u.tenantId === tenant)
    .map(([id, u]) => [id, `${id} · ${u.name} · 权限[${u.scopes.join(",")}]`]);
  fillSelect($("userId"), users);
}

async function ask(regenerate) {
  const payload = {
    tenantId: $("tenantId").value,
    userId: $("userId").value,
    question: $("question").value.trim(),
    modelVersion: $("modelVersion").value,
    indexId: $("indexId").value,
    permScopes: currentUserScopes(),
    regenerate,
  };
  if (!payload.question) {
    alert("请输入问题");
    return;
  }
  try {
    const data = await api("/api/query", { method: "POST", body: JSON.stringify(payload) });
    renderAnswer(data);
    await refreshAll();
  } catch (err) {
    alert(err.message);
  }
}

function renderAnswer(data) {
  const box = $("answer");
  box.classList.remove("hidden");
  const badge = data.fromCache
    ? '<span class="badge hit">缓存命中</span>'
    : '<span class="badge miss">未命中 · 新生成</span>';
  const cites = (data.citations || []).map((c) => `
    <div class="cite">
      <b>${esc(c.docId)} · ${esc(c.title)}</b>
      <div class="kv">权限：${scopeTags(c.scopes)}</div>
      <div>${esc(c.snippet)}</div>
    </div>`).join("") || '<div class="kv">无引用（当前权限范围内未检索到文档）</div>';
  const miss = (data.missReasons || []).length
    ? `<ul class="miss-reasons">${data.missReasons.map((r) => `<li>${esc(r)}</li>`).join("")}</ul>` : "";
  box.innerHTML = `
    <div>${badge} <span class="kv">缓存 ID：<b>${esc(data.cacheId)}</b></span></div>
    ${data.fromCache ? `<div class="kv">命中原因：${esc(data.hitReason)}</div>
      <div class="kv">相似度：<b>${data.score.toFixed(3)}</b></div>` : ""}
    ${miss ? `<div class="kv">未命中原因：</div>${miss}` : ""}
    <div class="kv">模型 <b>${esc(data.modelVersion)}</b> · 索引 <b>${esc(data.indexId)}@${esc(data.indexVersion)}</b> · 权限 ${scopeTags(data.permScopes)}</div>
    <p>${esc(data.answer)}</p>
    <h4>引用（随缓存保留）</h4>${cites}`;
}

$("btnAsk").addEventListener("click", () => ask(false));
$("btnRegen").addEventListener("click", () => ask(true));
$("tenantId").addEventListener("change", syncUsers);
$("btnRefresh").addEventListener("click", refreshAll);

async function invalidate() {
  const scopes = $("invScopes").value.split(",").map((s) => s.trim()).filter(Boolean);
  const payload = {
    tenantId: $("invTenant").value,
    modelVersion: $("invModel").value,
    indexId: $("invIndex").value,
    indexVersion: $("invIndexVersion").value.trim(),
    permScopes: scopes,
    reason: $("invReason").value.trim() || "手动分层淘汰",
  };
  try {
    const result = await api("/api/invalidate", { method: "POST", body: JSON.stringify(payload) });
    renderInvalidation(result);
    await refreshAll();
  } catch (err) {
    alert(err.message);
  }
}

function renderInvalidation(result) {
  const rows = result.items.map((item) => `
    <tr>
      <td>${esc(item.cacheId)}</td>
      <td>${esc(item.tenantId)}</td>
      <td>${esc(item.modelVersion)}</td>
      <td>${esc(item.indexId)}@${esc(item.indexVersion)}</td>
      <td>${scopeTags(item.permScopes)}</td>
      <td class="${item.removed ? "removed" : "kept"}">${item.removed ? "清理" : "保留"}</td>
      <td>${esc(item.reason)}</td>
    </tr>`).join("");
  $("invResult").innerHTML = `
    <p class="kv">清理 <b class="removed">${result.removed}</b> 条，保留 <b class="kept">${result.kept}</b> 条</p>
    <div class="table-wrap"><table>
      <thead><tr><th>缓存 ID</th><th>租户</th><th>模型</th><th>索引</th><th>权限</th><th>动作</th><th>原因</th></tr></thead>
      <tbody>${rows || '<tr><td colspan="7">当前租户暂无缓存条目</td></tr>'}</tbody>
    </table></div>`;
}

async function loadCache() {
  const entries = await api(`/api/cache?tenantId=${encodeURIComponent($("tenantId").value)}`);
  if (!entries.length) {
    $("cacheList").innerHTML = '<p class="hint">该租户暂无缓存</p>';
    return;
  }
  const rows = entries.map((e) => `
    <tr>
      <td>${esc(e.id)}<div class="kv">命中 ${e.hits} 次</div></td>
      <td>${esc(e.question)}<div class="kv">规范化：${esc(e.normQuestion)}</div></td>
      <td>${esc(e.modelVersion)}</td>
      <td>${esc(e.indexId)}@${esc(e.indexVersion)}</td>
      <td>${scopeTags(e.permScopes)}</td>
      <td>${(e.citations || []).map((c) => esc(c.docId)).join(", ") || "—"}</td>
      <td>${new Date(e.createdAt).toLocaleString()}</td>
    </tr>`).join("");
  $("cacheList").innerHTML = `<table>
    <thead><tr><th>ID / 命中次数</th><th>问题</th><th>模型</th><th>索引版本</th><th>权限范围</th><th>引用</th><th>创建时间</th></tr></thead>
    <tbody>${rows}</tbody></table>`;
}

async function loadAudits() {
  const events = await api(`/api/audits?tenantId=${encodeURIComponent($("tenantId").value)}`);
  if (!events.length) {
    $("auditList").innerHTML = '<p class="hint">暂无审计事件</p>';
    return;
  }
  const rows = events.map((ev) => `
    <tr>
      <td>${new Date(ev.at).toLocaleTimeString()}</td>
      <td><span class="badge kind-${esc(ev.kind)}">${esc(ev.kind)}</span></td>
      <td>${esc(ev.question) || "—"}<div class="kv">${esc(ev.normQuestion)}</div></td>
      <td>${esc(ev.modelVersion) || "—"}<div class="kv">${esc(ev.indexId)}${ev.indexVersion ? "@" + esc(ev.indexVersion) : ""}</div></td>
      <td>${scopeTags(ev.permScopes)}</td>
      <td>${esc(ev.cacheId) || "—"}${ev.score ? `<div class="kv">相似度 ${ev.score.toFixed(3)}</div>` : ""}</td>
      <td>${esc(ev.reason)}${ev.detail ? `<div class="kv">${esc(ev.detail)}</div>` : ""}</td>
    </tr>`).join("");
  $("auditList").innerHTML = `<table>
    <thead><tr><th>时间</th><th>类型</th><th>问题</th><th>模型/索引</th><th>权限</th><th>缓存</th><th>原因</th></tr></thead>
    <tbody>${rows}</tbody></table>`;
}

async function refreshAll() {
  await Promise.all([loadCache(), loadAudits()]);
}

$("btnInvalidate").addEventListener("click", invalidate);

loadMeta().then(refreshAll).catch((err) => alert(err.message));
