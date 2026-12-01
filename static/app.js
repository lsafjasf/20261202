'use strict';

// 预算差异说明页面：原生 JavaScript，无构建步骤。
const state = {
  boot: null,
  expanded: new Set(),
  drafts: {},
  actor: (localStorage.getItem('bv_actor') || ''),
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function fmtMoney(value) {
  return '¥' + Math.round(Number(value) || 0).toLocaleString('zh-CN');
}

function fmtWan(value) {
  return (Math.abs(Number(value) || 0) / 10000).toFixed(1) + ' 万';
}

function fmtPct(rate) {
  const pct = (Number(rate) || 0) * 100;
  return (pct > 0 ? '+' : '') + pct.toFixed(1) + '%';
}

function fmtDateTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso);
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function signedMoney(value) {
  const v = Number(value) || 0;
  return (v > 0 ? '+' : '') + fmtMoney(v);
}

let toastTimer = null;
function toast(message, kind = 'info') {
  const el = $('#toast');
  el.textContent = message;
  el.className = 'toast' + (kind === 'error' ? ' error' : kind === 'success' ? ' success' : '');
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 3600);
}

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const resp = await fetch(path, opts);
  let data = null;
  try { data = await resp.json(); } catch (_) { data = null; }
  if (!resp.ok) {
    const err = new Error((data && data.error) || `请求失败（${resp.status}）`);
    err.status = resp.status;
    err.data = data;
    throw err;
  }
  return data;
}

function currentActor() {
  const input = $('#actorInput');
  const name = (input && input.value.trim()) || state.actor || '财务专员';
  state.actor = name;
  localStorage.setItem('bv_actor', name);
  return name;
}

async function loadBoot() {
  state.boot = await api('GET', '/api/state');
  renderAll();
}

function reportToast(prefix, report) {
  if (!report) { toast(prefix, 'success'); return; }
  const stale = (report.staleNotes || []).length;
  const reopened = (report.reopened || []).length;
  let msg = `${prefix}：重算 ${report.totalAccounts || 0} 个科目，大额 ${report.flaggedAccounts || 0} 个`;
  if (stale) msg += `；${stale} 条人工说明保留并标记依据过期`;
  if (reopened) msg += `；${reopened} 条已完成记录回到待处理`;
  toast(msg, stale || reopened ? 'info' : 'success');
}

function bindEvents() {
  const actorInput = $('#actorInput');
  actorInput.value = state.actor;
  actorInput.addEventListener('input', () => {
    state.actor = actorInput.value.trim();
    localStorage.setItem('bv_actor', state.actor);
  });

  $('#applyBudgetBtn').addEventListener('click', applyBudgetVersion);
  $('#refreshActualBtn').addEventListener('click', refreshActual);
  $('#rollbackActualBtn').addEventListener('click', rollbackActual);
  $('#recomputeBtn').addEventListener('click', recompute);
  $('#resetBtn').addEventListener('click', resetDemo);

  $('#searchInput').addEventListener('input', renderTable);
  ['#scopeFilter', '#statusFilter', '#severityFilter', '#sortSelect'].forEach((sel) => {
    $(sel).addEventListener('change', renderTable);
  });
  $('#staleFilter').addEventListener('change', renderTable);

  $('#recordsBody').addEventListener('click', onTableClick);
}

async function applyBudgetVersion() {
  const versionId = $('#budgetSelect').value;
  if (!versionId) { toast('请选择预算版本', 'error'); return; }
  const btn = $('#applyBudgetBtn');
  btn.disabled = true;
  try {
    const data = await api('POST', `/api/budget/versions/${encodeURIComponent(versionId)}/activate`, { actor: currentActor() });
    state.boot = data.bootstrap;
    renderAll();
    reportToast(`预算版本已切换为「${data.report.budgetVersionName}」`, data.report);
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    btn.disabled = false;
  }
}

async function refreshActual() {
  const btn = $('#refreshActualBtn');
  btn.disabled = true;
  try {
    const data = await api('POST', '/api/actuals/refresh', { actor: currentActor() });
    state.boot = data.bootstrap;
    renderAll();
    reportToast(`实际值已回刷为「${data.snapshot.name}」`, data.report);
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    btn.disabled = false;
  }
}

async function rollbackActual() {
  const btn = $('#rollbackActualBtn');
  btn.disabled = true;
  try {
    const data = await api('POST', '/api/actuals/rollback', { actor: currentActor() });
    state.boot = data.bootstrap;
    renderAll();
    reportToast('实际值已回滚', data.report);
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    btn.disabled = false;
  }
}

async function recompute() {
  const btn = $('#recomputeBtn');
  btn.disabled = true;
  try {
    const data = await api('POST', '/api/recompute', { actor: currentActor() });
    await loadBoot();
    reportToast('已按当前预算版本与实际快照重新计算', data.report);
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    btn.disabled = false;
  }
}

async function resetDemo() {
  if (!window.confirm('确定重置为种子演示数据？当前所有人工说明、完成标记与版本切换都会被清除。')) return;
  try {
    const data = await api('POST', '/api/admin/reset', {});
    state.expanded.clear();
    state.boot = data.bootstrap;
    renderAll();
    toast('演示数据已重置', 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

document.addEventListener('DOMContentLoaded', async () => {
  bindEvents();
  try {
    await loadBoot();
  } catch (err) {
    toast('无法连接后端接口：' + err.message, 'error');
  }
});

function renderAll() {
  renderBasis();
  renderCards();
  renderTable();
  renderAudit();
}

function renderBasis() {
  const b = state.boot;
  const sel = $('#budgetSelect');
  if (sel.options.length !== b.budgetVersions.length) {
    sel.innerHTML = b.budgetVersions
      .map((v) => `<option value="${esc(v.id)}">${esc(v.name)}（${esc(v.period || '')}）</option>`)
      .join('');
  }
  sel.value = b.activeBudgetVersionId;
  const curActual = b.actualSnapshots.find((a) => a.id === b.activeActualSnapshotId);
  const badge = $('#actualBadge');
  badge.textContent = curActual ? `${curActual.name} · ${curActual.source}` : '—';
  badge.title = curActual ? (curActual.note || '') : '';
  $('#rollbackActualBtn').disabled = (b.actualStack || []).length < 2;
  $('#refreshActualBtn').disabled = b.refreshSeq >= (b.refreshBatches || []).length;
}

function cardHTML(label, value, sub, valueClass = '') {
  return `<div class="card">
    <div class="card-label">${label}</div>
    <div class="card-value ${valueClass}">${value}</div>
    <div class="card-sub">${sub || ''}</div>
  </div>`;
}

function renderCards() {
  const s = state.boot.summary;
  const w = s.workflow;
  const sev = s.bySeverity || {};
  const ratePct = Math.round((w.completionRate || 0) * 100);
  $('#summaryCards').innerHTML = [
    cardHTML('预算合计 · 顶层科目', fmtMoney(s.totals.budget), esc(s.basis.budgetVersionName || '')),
    cardHTML('实际合计 · 顶层科目', fmtMoney(s.totals.actual), esc(s.basis.actualSnapshotName || '')),
    cardHTML('净差异（实际 − 预算）', signedMoney(s.totals.variance), `整体影响金额 ${fmtMoney(s.totals.impact)}`),
    cardHTML('大额差异影响金额', fmtMoney(s.flaggedImpact),
      `重大 ${sev.high ? sev.high.count : 0} 项 · 较大 ${sev.medium ? sev.medium.count : 0} 项`),
    cardHTML('大额偏差科目', `${w.flaggedTotal} 个`,
      `待处理 ${w.open} · 已完成 ${w.completed} · 全部记录 ${s.recordsTotal}`),
    `<div class="card">
       <div class="card-label">处理进度（大额科目）</div>
       <div class="card-value">${ratePct}%</div>
       <div class="progress"><div class="progress-fill" style="width:${ratePct}%"></div></div>
       <div class="card-sub">已完成 ${w.completed}/${w.flaggedTotal} · 说明过期 ${w.noteStale} · 保留上次确认 ${w.lastConfirmed}</div>
     </div>`,
  ].join('');
}

function getFilteredRecords() {
  const q = $('#searchInput').value.trim().toLowerCase();
  const scope = $('#scopeFilter').value;
  const status = $('#statusFilter').value;
  const severity = $('#severityFilter').value;
  const staleOnly = $('#staleFilter').checked;
  const sort = $('#sortSelect').value;

  const list = state.boot.records.filter((r) => {
    if (scope !== 'all' && !r.flagged) return false;
    if (status && r.status !== status) return false;
    if (severity && r.severity !== severity) return false;
    if (staleOnly && !r.noteStale) return false;
    if (q) {
      const hay = `${r.code} ${r.name} ${r.path} ${r.note}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
  const sorters = {
    'impact-desc': (a, b) => b.impact - a.impact,
    'rate-desc': (a, b) => Math.abs(b.varianceRate) - Math.abs(a.varianceRate),
    'code-asc': (a, b) => (a.code < b.code ? -1 : a.code > b.code ? 1 : 0),
  };
  return list.sort(sorters[sort] || sorters['impact-desc']);
}

function severityBadge(r) {
  if (r.severity === 'high') return '<span class="badge sev-high">重大偏差</span>';
  if (r.severity === 'medium') return '<span class="badge sev-medium">较大偏差</span>';
  return '<span class="badge sev-none">未达阈值</span>';
}

function statusBadge(r) {
  return r.status === 'completed'
    ? '<span class="badge st-completed">已完成</span>'
    : '<span class="badge st-open">待处理</span>';
}

function moneyCell(r, value, signed) {
  const text = signed ? signedMoney(value) : fmtMoney(value);
  const cls = r.unfavorable ? 'var-up' : 'var-down';
  return `<td class="num ${cls}">${text}</td>`;
}

function noteStatusCell(r) {
  if (r.noteStale) {
    return '<span class="note-flag" title="人工说明所依据的预算版本或实际值已变化">⚠ 说明依据已过期</span>';
  }
  if (r.note) return '<span class="note-ok">✓ 已编辑人工说明</span>';
  return '<span class="note-empty">未填写说明</span>';
}

function rowHTML(r) {
  const expanded = state.expanded.has(r.code);
  const indent = 10 + (r.level - 1) * 18;
  const row = `<tr class="record-row${expanded ? ' expanded' : ''}" data-code="${esc(r.code)}">
    <td class="col-account">
      <div style="padding-left:${indent}px">
        <span class="account-code">${esc(r.code)}</span>
        <span class="account-name">${esc(r.name)}</span>
        <span class="row-toggle">${expanded ? '收起 ▲' : '详情 / 说明 ▼'}</span>
        <div class="account-path">${esc(r.path)}</div>
      </div>
    </td>
    <td class="num">${fmtMoney(r.budget)}</td>
    <td class="num">${fmtMoney(r.actual)}</td>
    ${moneyCell(r, r.variance, true)}
    <td class="num ${r.unfavorable ? 'var-up' : 'var-down'}">${fmtPct(r.varianceRate)}</td>
    <td class="num money">${fmtMoney(r.impact)}</td>
    <td>${severityBadge(r)}</td>
    <td>${statusBadge(r)}</td>
    <td>${noteStatusCell(r)}</td>
  </tr>`;
  return row + (expanded ? detailRowHTML(r) : '');
}

function renderTable() {
  if (!state.boot) return;
  const list = getFilteredRecords();
  $('#resultCount').textContent = `显示 ${list.length} / ${state.boot.records.length} 个科目记录`;
  $('#emptyState').hidden = list.length !== 0;
  $('#recordsBody').innerHTML = list.map(rowHTML).join('');
}

function toggleExpand(code) {
  if (state.expanded.has(code)) state.expanded.delete(code);
  else state.expanded.add(code);
  renderTable();
}

function confirmCardHTML(c, stale) {
  return `<div class="confirm-card${stale ? ' stale-confirm' : ''}">
    <div class="confirm-title">上次确认结果${stale ? '（当前依据已变化）' : ''} · ${esc(c.actor)} · ${fmtDateTime(c.confirmedAt)}</div>
    <div class="confirm-grid">
      <span>预算版本：${esc(c.budgetVersionName)}</span>
      <span>实际快照：${esc(c.actualSnapshotName)}</span>
      <span>预算：${fmtMoney(c.budget)}</span>
      <span>实际：${fmtMoney(c.actual)}</span>
      <span>差异：${signedMoney(c.variance)}（${fmtPct(c.varianceRate)}）</span>
      <span>影响金额：${fmtMoney(c.impact)}</span>
    </div>
    ${c.note ? `<div class="confirm-note">确认时说明：${esc(c.note)}</div>` : ''}
  </div>`;
}

function detailRowHTML(r) {
  const a = r.analysis;
  const draft = state.drafts[r.code] !== undefined ? state.drafts[r.code] : r.note;
  const confStale = !!r.lastConfirmation && (
    r.lastConfirmation.budgetVersionId !== state.boot.activeBudgetVersionId ||
    r.lastConfirmation.actualSnapshotId !== state.boot.activeActualSnapshotId);
  const causes = a && Array.isArray(a.causes) && a.causes.length
    ? a.causes.map((c) => `<li>${esc(c)}</li>`).join('')
    : '<li>暂无模型分析，点击右上角“重新生成”。</li>';
  const checks = a && Array.isArray(a.checks) && a.checks.length
    ? a.checks.map((c) => `<li>${esc(c)}</li>`).join('')
    : '<li>暂无待核实事项。</li>';
  const meta = a
    ? `${esc(a.provider)} / ${esc(a.model)} · 置信度 ${Math.round((a.confidence || 0) * 100)}% · 生成于 ${fmtDateTime(a.generatedAt)}`
    : '模型：本地确定性 mock，无外部网络调用';
  const footer = r.status === 'completed'
    ? `<button class="btn btn-sm" data-action="reopen" data-code="${esc(r.code)}">重新打开</button>
       <span class="note-meta">完成人：${esc(r.completedBy || '')} · ${fmtDateTime(r.completedAt)}</span>`
    : `<button class="btn btn-success btn-sm" data-action="complete" data-code="${esc(r.code)}">✓ 标记完成</button>
       <span class="note-meta">标记完成会同步汇总，并冻结当前依据下的“上次确认结果”</span>`;
  return `<tr class="detail-row"><td colspan="9"><div class="detail-cell"><div class="detail-grid">
    <div class="detail-col">
      <h3>可能原因（本地 Mock 模型）
        <button class="btn btn-sm" type="button" data-action="analyze" data-code="${esc(r.code)}">重新生成</button>
      </h3>
      <ul class="bullet-list causes">${causes}</ul>
      <h3 style="margin-top:14px">待核实事项</h3>
      <ul class="bullet-list checks">${checks}</ul>
      <p class="model-meta">${meta}</p>
    </div>
    <div class="detail-col">
      <h3>人工原因说明</h3>
      ${r.noteStale ? `<div class="stale-banner">⚠ ${esc(r.noteStaleReason || '该说明所依据的预算 / 实际数据已变化，已标记过期，请核对后重新保存或标记完成。')}</div>` : ''}
      <textarea class="note-textarea" data-note-input data-code="${esc(r.code)}"
        placeholder="填写差异原因、责任人和后续核实动作…">${esc(draft)}</textarea>
      <div class="note-actions">
        <button class="btn btn-primary btn-sm" type="button" data-action="save-note" data-code="${esc(r.code)}">保存说明</button>
        <span class="note-meta">${r.noteEditor ? `上次编辑：${esc(r.noteEditor)} · ${fmtDateTime(r.noteUpdatedAt)}` : '尚未保存过人工说明'}</span>
      </div>
      ${r.lastConfirmation ? confirmCardHTML(r.lastConfirmation, confStale) : ''}
      <div class="detail-footer">${footer}</div>
    </div>
  </div></div></td></tr>`;
}

function renderAudit() {
  const audits = (state.boot.audits || []).slice().reverse();
  const list = $('#auditList');
  if (!audits.length) {
    list.innerHTML = '<li class="audit-detail">暂无操作记录</li>';
    return;
  }
  list.innerHTML = audits.slice(0, 15).map((a) => `<li>
    <span class="audit-time">${fmtDateTime(a.at)}</span>
    <span class="audit-action">${esc(a.action)}</span>
    <span class="audit-detail">${esc(a.actor || '')}${a.target ? ' · ' + esc(a.target) : ''} — ${esc(a.detail || '')}</span>
  </li>`).join('');
}

function onTableClick(event) {
  const actionEl = event.target.closest('[data-action]');
  if (actionEl) {
    void handleRecordAction(actionEl);
    return;
  }
  const row = event.target.closest('tr.record-row');
  if (row && row.dataset.code) toggleExpand(row.dataset.code);
}

$('#recordsBody').addEventListener('input', (event) => {
  const ta = event.target.closest('[data-note-input]');
  if (ta) state.drafts[ta.dataset.code] = ta.value;
});

async function handleRecordAction(btn) {
  const code = btn.dataset.code;
  const action = btn.dataset.action;
  const actor = currentActor();
  btn.disabled = true;
  try {
    if (action === 'save-note') {
      const ta = document.querySelector(`textarea[data-note-input][data-code="${code}"]`);
      const note = ta ? ta.value : (state.drafts[code] || '');
      await api('PUT', `/api/records/${encodeURIComponent(code)}/note`, { note, actor });
      delete state.drafts[code];
      toast('人工说明已保存', 'success');
      await loadBoot();
    } else if (action === 'analyze') {
      await api('POST', `/api/records/${encodeURIComponent(code)}/analyze`, { actor });
      toast('本地 mock 模型已重新生成可能原因与待核实事项', 'success');
      await loadBoot();
    } else if (action === 'complete') {
      await api('POST', `/api/records/${encodeURIComponent(code)}/complete`, { actor });
      delete state.drafts[code];
      toast('已标记完成：汇总同步更新，上次确认结果已保留', 'success');
      await loadBoot();
    } else if (action === 'reopen') {
      await api('POST', `/api/records/${encodeURIComponent(code)}/reopen`, { actor });
      toast('记录已重新打开，历史确认结果保留', 'success');
      await loadBoot();
    }
  } catch (err) {
    toast(err.message, 'error');
    btn.disabled = false;
  }
}
