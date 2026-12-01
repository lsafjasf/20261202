"use strict";

const state = {
  scenarios: [],
  cases: [],
  current: null,
};

const el = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data;
}

function toast(message, isError = false) {
  const node = el("toast");
  node.textContent = message;
  node.className = `toast ${isError ? "error" : ""}`;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => node.classList.add("hidden"), 3200);
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[ch]));
}

function fmtTime(iso) {
  if (!iso) return "-";
  const d = new Date(iso);
  return d.toLocaleString("zh-CN", { hour12: false });
}

function fmtCost(v) {
  return `$${Number(v || 0).toFixed(6)}`;
}

function roleLabel(role) {
  return role === "primary" ? "主模型" : role === "backup" ? "备用模型" : "-";
}

function statusLabel(status) {
  return { agree: "一致", conflict: "冲突", missing: "缺失" }[status] || status;
}

async function loadScenarios() {
  state.scenarios = await api("/api/scenarios");
  const select = el("scenario-select");
  select.innerHTML = state.scenarios
    .map((s) => `<option value="${escapeHtml(s.id)}">${escapeHtml(s.name)}</option>`)
    .join("");
  renderScenarioPrompt();
  select.addEventListener("change", renderScenarioPrompt);
}

function renderScenarioPrompt() {
  const selected = state.scenarios.find((s) => s.id === el("scenario-select").value);
  el("scenario-prompt").textContent = selected ? `请求：${selected.prompt}` : "";
}

async function loadCases() {
  state.cases = await api("/api/cases");
  renderCaseList();
}

function renderCaseList() {
  const ul = el("case-list");
  if (!state.cases.length) {
    ul.innerHTML = `<li class="cell-absent">暂无仲裁单</li>`;
    return;
  }
  ul.innerHTML = state.cases.map((c) => {
    const active = state.current && state.current.id === c.id ? "active" : "";
    const statusBadge = c.status === "finalized"
      ? '<span class="badge finalized">已裁决</span>'
      : '<span class="badge pending">待裁决</span>';
    return `
      <li class="${active}" data-id="${escapeHtml(c.id)}">
        <div class="title">${escapeHtml(c.title)}</div>
        <div class="meta">
          ${statusBadge}
          <span>${escapeHtml(c.id)}</span>
          <span>${fmtCost(c.cost_total)}</span>
        </div>
      </li>`;
  }).join("");

  ul.querySelectorAll("li[data-id]").forEach((li) => {
    li.addEventListener("click", () => openCase(li.dataset.id));
  });
}

async function createCase(event) {
  event.preventDefault();
  const button = event.target.querySelector("button");
  button.disabled = true;
  try {
    const created = await api("/api/cases", {
      method: "POST",
      body: JSON.stringify({
        title: el("case-title").value.trim(),
        scenario: el("scenario-select").value,
      }),
    });
    el("case-title").value = "";
    await loadCases();
    await openCase(created.id);
    toast("仲裁单已创建，双模型响应已完成解析");
  } catch (err) {
    toast(err.message, true);
  } finally {
    button.disabled = false;
  }
}

async function openCase(id) {
  try {
    state.current = await api(`/api/cases/${encodeURIComponent(id)}`);
    renderCaseList();
    renderDetail();
  } catch (err) {
    toast(err.message, true);
  }
}

function renderDetail() {
  const c = state.current;
  el("empty-state").classList.add("hidden");
  const root = el("case-detail");
  root.classList.remove("hidden");

  const agree = c.comparison.filter((e) => e.status === "agree").length;
  const conflict = c.comparison.filter((e) => e.status === "conflict").length;
  const missing = c.comparison.filter((e) => e.status === "missing").length;
  const statusBadge = c.status === "finalized"
    ? '<span class="badge finalized">已裁决</span>'
    : '<span class="badge pending">待裁决</span>';

  root.innerHTML = `
    <div class="detail-head">
      <h2>${escapeHtml(c.title)} ${statusBadge}</h2>
      <div class="model-meta">编号 <strong>${escapeHtml(c.id)}</strong>
        · 创建于 ${fmtTime(c.created_at)} · 最近更新 ${fmtTime(c.updated_at)}
        · 累计成本 <strong>${fmtCost(c.cost_total)}</strong></div>
      <div class="prompt-box">${escapeHtml(c.prompt)}</div>
      <div class="summary-chips">
        <span class="badge agree">一致 ${agree}</span>
        <span class="badge conflict">冲突 ${conflict}</span>
        <span class="badge missing">缺失 ${missing}</span>
      </div>
    </div>
    <div class="model-grid">
      ${renderModelCard(c, "primary")}
      ${renderModelCard(c, "backup")}
    </div>
    ${renderComparison(c)}
    ${renderArbitration(c)}`;

  bindDetailEvents(c);
}

function renderModelCard(c, role) {
  const responses = role === "primary" ? c.primary_responses : c.backup_responses;
  const latest = responses[responses.length - 1];
  const rawId = `raw-${role}`;
  return `
    <div class="model-card">
      <h3>${roleLabel(role)}</h3>
      <div class="model-meta">
        模型：<strong>${escapeHtml(latest.model)}</strong><br/>
        版本：<strong>${escapeHtml(latest.version)}</strong><br/>
        当前轮次：<strong>第 ${latest.round} 轮</strong>（共 ${responses.length} 次调用）<br/>
        Token：输入 ${latest.tokens_in} / 输出 ${latest.tokens_out}<br/>
        本轮成本：<strong>${fmtCost(latest.cost_usd)}</strong> · 延迟 ${latest.latency_ms} ms<br/>
        响应时间：${fmtTime(latest.answered_at)}
      </div>
      <p class="hint">摘要：${escapeHtml(latest.summary)}</p>
      <div class="card-actions">
        <button class="btn ghost small" data-action="toggle-raw" data-target="${rawId}">查看原文</button>
        <button class="btn ghost small" data-action="reanswer" data-role="${role}"
          ${c.status === "finalized" ? "disabled" : ""}>要求重答（新增一轮）</button>
      </div>
      <pre class="raw-box hidden" id="${rawId}">${escapeHtml(latest.raw_text)}</pre>
    </div>`;
}

function renderComparison(c) {
  const rows = c.comparison.map((entry) => {
    const primaryCell = entry.primary
      ? `<span class="cell-value">${escapeHtml(entry.primary.object)}</span>`
      : '<span class="cell-absent">无此主张</span>';
    const backupCell = entry.backup
      ? `<span class="cell-value">${escapeHtml(entry.backup.object)}</span>`
      : '<span class="cell-absent">无此主张</span>';
    const note = entry.note ? `<div class="hint">${escapeHtml(entry.note)}</div>` : "";
    const adoptDisabled = c.status === "finalized" ? "disabled" : "";
    const pChosen = entry.adopted === "primary" ? "chosen-primary" : "";
    const bChosen = entry.adopted === "backup" ? "chosen-backup" : "";
    return `
      <tr>
        <td>
          <strong>${escapeHtml(entry.subject)}</strong>
          <div class="model-meta">${escapeHtml(entry.predicate)}</div>
        </td>
        <td>${primaryCell}</td>
        <td>${backupCell}</td>
        <td><span class="badge ${entry.status}">${statusLabel(entry.status)}</span>${note}</td>
        <td>
          <div class="adopt-group">
            <button data-action="adopt" data-key="${escapeHtml(entry.key)}" data-adopt="primary"
              class="${pChosen}" ${adoptDisabled} ${entry.primary ? "" : "disabled"}>采纳主模型</button>
            <button data-action="adopt" data-key="${escapeHtml(entry.key)}" data-adopt="backup"
              class="${bChosen}" ${adoptDisabled} ${entry.backup ? "" : "disabled"}>采纳备用</button>
            <button data-action="adopt" data-key="${escapeHtml(entry.key)}" data-adopt=""
              ${adoptDisabled}>清除</button>
          </div>
        </td>
      </tr>`;
  }).join("");

  return `
    <div class="panel">
      <h2>事实主张比对与逐条采纳</h2>
      <table>
        <thead>
          <tr><th>主体 / 谓词</th><th>主模型结论</th><th>备用模型结论</th><th>状态</th><th>采纳选择</th></tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

function renderArbitration(c) {
  if (c.status === "finalized") {
    const a = c.arbitration;
    return `
      <div class="arbiter-panel">
        <h2>最终仲裁结果（已锁定）</h2>
        <div class="finalized-note">
          最终责任人：<strong>${roleLabel(a.responsible)}</strong><br/>
          仲裁人：<strong>${escapeHtml(a.arbitrator || "未署名")}</strong><br/>
          裁决时间：${fmtTime(a.decided_at)}<br/>
          最终答复：${escapeHtml(a.final_answer || "（未填写）")}<br/>
          裁决理由：${escapeHtml(a.reason || "（未填写）")}
        </div>
      </div>`;
  }

  const adoptedCount = c.comparison.filter((e) => e.adopted).length;
  return `
    <div class="arbiter-panel">
      <h2>最终仲裁</h2>
      <p class="hint">已逐条采纳 ${adoptedCount} / ${c.comparison.length} 条主张。
        仲裁将锁定仲裁单，并保留模型版本、累计成本与最终责任人。</p>
      <form id="finalize-form" class="arbiter-form">
        <label>最终责任人
          <select name="responsible" required>
            <option value="primary">主模型（${escapeHtml(c.primary_responses.at(-1).model)}
              ${escapeHtml(c.primary_responses.at(-1).version)}）</option>
            <option value="backup">备用模型（${escapeHtml(c.backup_responses.at(-1).model)}
              ${escapeHtml(c.backup_responses.at(-1).version)}）</option>
          </select>
        </label>
        <label>仲裁人
          <input type="text" name="arbitrator" placeholder="请输入姓名或工号" required />
        </label>
        <label class="full">最终答复
          <textarea name="final_answer" placeholder="填写对外给出的最终结论" required></textarea>
        </label>
        <label class="full">裁决理由
          <textarea name="reason" placeholder="说明采纳依据、冲突取舍与缺失项处理"></textarea>
        </label>
        <div class="full">
          <button type="submit" class="btn success">确认仲裁并锁定</button>
        </div>
      </form>
    </div>`;
}

function bindDetailEvents(c) {
  document.querySelectorAll("[data-action='toggle-raw']").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = el(btn.dataset.target);
      target.classList.toggle("hidden");
      btn.textContent = target.classList.contains("hidden") ? "查看原文" : "收起原文";
    });
  });

  document.querySelectorAll("[data-action='reanswer']").forEach((btn) => {
    btn.addEventListener("click", () => reanswer(btn.dataset.role));
  });

  document.querySelectorAll("[data-action='adopt']").forEach((btn) => {
    btn.addEventListener("click", () => adopt(btn.dataset.key, btn.dataset.adopt));
  });

  const form = el("finalize-form");
  if (form) {
    form.addEventListener("submit", finalize);
  }
}

async function reanswer(role) {
  if (!state.current) return;
  try {
    state.current = await api(`/api/cases/${encodeURIComponent(state.current.id)}/reanswer`, {
      method: "POST",
      body: JSON.stringify({ role }),
    });
    renderDetail();
    renderCaseList();
    toast(`${roleLabel(role)}已生成新一轮响应并重新比对`);
  } catch (err) {
    toast(err.message, true);
  }
}

async function adopt(key, adopted) {
  if (!state.current) return;
  try {
    state.current = await api(`/api/cases/${encodeURIComponent(state.current.id)}/adopt`, {
      method: "POST",
      body: JSON.stringify({ key, adopted }),
    });
    renderDetail();
    toast(adopted ? "采纳选择已记录" : "已清除该主张的采纳选择");
  } catch (err) {
    toast(err.message, true);
  }
}

async function finalize(event) {
  event.preventDefault();
  if (!state.current) return;
  const form = event.target;
  const payload = {
    responsible: form.responsible.value,
    arbitrator: form.arbitrator.value.trim(),
    final_answer: form.final_answer.value.trim(),
    reason: form.reason.value.trim(),
  };
  const button = form.querySelector("button[type='submit']");
  button.disabled = true;
  try {
    state.current = await api(`/api/cases/${encodeURIComponent(state.current.id)}/finalize`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    renderDetail();
    renderCaseList();
    toast("仲裁已锁定，责任人与成本已留痕");
  } catch (err) {
    toast(err.message, true);
    button.disabled = false;
  }
}

async function init() {
  el("create-form").addEventListener("submit", createCase);
  el("refresh-list").addEventListener("click", () => {
    loadCases().then(() => toast("列表已刷新")).catch((err) => toast(err.message, true));
  });
  try {
    await loadScenarios();
    await loadCases();
  } catch (err) {
    toast(err.message, true);
  }
}

init();
