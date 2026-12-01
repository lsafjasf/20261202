'use strict';

/* 指标异常解释工作台 — 原生 JavaScript 单页应用 */

const state = {
  data: null,
  health: null,
  selectedId: null,
  causeFilter: 'all',
  pendingWithdrawId: null,
  lastBackfill: null,
  busy: false,
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

async function api(path, options = {}) {
  const opts = { headers: { 'Content-Type': 'application/json' }, ...options };
  if (opts.body && typeof opts.body !== 'string') opts.body = JSON.stringify(opts.body);
  const resp = await fetch(path, opts);
  let payload = null;
  try { payload = await resp.json(); } catch (_) { /* non-json */ }
  if (!resp.ok) {
    const msg = payload && payload.error ? payload.error : `请求失败（HTTP ${resp.status}）`;
    const err = new Error(msg);
    err.status = resp.status;
    err.payload = payload;
    throw err;
  }
  return payload;
}

function currentAnalyst() {
  const input = $('#analyst-input');
  const typed = input && input.value.trim();
  return typed || (state.data && state.data.analyst) || '值班分析员';
}

function parseTime(rfc) {
  if (!rfc) return null;
  const d = new Date(rfc);
  return Number.isNaN(d.getTime()) ? null : d;
}

function fmtDateTime(rfc) {
  const d = parseTime(rfc);
  if (!d) return esc(rfc || '');
  return d.toLocaleString('zh-CN', {
    timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hour12: false,
  }).replace(/\//g, '-');
}

function fmtTimeOnly(rfc) {
  const d = parseTime(rfc);
  if (!d) return esc(rfc || '');
  return d.toLocaleString('zh-CN', {
    timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hour12: false,
  });
}

function fmtDateShort(rfc) {
  const d = parseTime(rfc);
  if (!d) return '';
  return d.toLocaleDateString('zh-CN', { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit' }).replace(/\//g, '-');
}

let toastTimer = null;
function toast(message, kind = 'info') {
  const el = $('#toast');
  el.textContent = message;
  el.className = `toast ${kind === 'error' ? 'error' : kind === 'success' ? 'success' : ''}`.trim();
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 3600);
}

function triggerLabel(t) {
  return ({ data_backfill: '数据回刷', event_withdrawn: '相关事件撤回', manual: '手动重开' })[t] || t;
}

function decisionLabel(d) {
  return ({ confirmed: '已确认', excluded: '已排除', pending: '待判断' })[d] || d;
}

function categoryLabel(c) {
  return ({
    deploy: '发布变更', incident: '渠道事件', campaign: '营销活动',
    pipeline: '数据管道', capacity: '容量瓶颈', batch: '批处理',
  })[c] || c;
}

function evidenceKindLabel(k) {
  return ({ metric: '指标', dimension: '维度', event: '事件', log: '日志', pipeline: '管道', similar: '历史' })[k] || k;
}

function anomalyById(id) {
  return (state.data?.anomalies || []).find((a) => a.id === id) || null;
}

async function loadState() {
  state.data = await api('/api/state');
  renderAll();
}

async function refreshModelCalls() {
  try {
    const data = await api('/api/model-calls?limit=30');
    renderModelCalls(data.calls || []);
  } catch (err) { /* telemetry is non-critical */ }
}

function selectAnomaly(id, writeHash = true) {
  if (!anomalyById(id)) return;
  state.selectedId = id;
  state.causeFilter = 'all';
  $$('#cause-filters .chip').forEach((chip) => chip.classList.toggle('active', chip.dataset.filter === 'all'));
  if (writeHash && location.hash !== `#/anomaly/${id}`) {
    history.replaceState(null, '', `#/anomaly/${id}`);
  }
  $('#note-text').value = '';
  renderAnomalyList();
  renderChart();
  renderDetail();
}

function renderAll() {
  if (!state.data) return;
  const analystInput = $('#analyst-input');
  if (document.activeElement !== analystInput && !analystInput.value) {
    analystInput.value = state.data.analyst || '';
  }
  $('#data-version-badge').textContent = `数据 v${state.data.dataVersion}`;
  $('#anomaly-count').textContent = String(state.data.anomalies.length);
  if (state.health) $('#model-badge').textContent = `本地 Mock · ${state.health.model}`;

  if (!state.selectedId || !anomalyById(state.selectedId)) {
    const fromHash = location.hash.match(/^#\/anomaly\/([\w-]+)/);
    state.selectedId = (fromHash && anomalyById(fromHash[1])) ? fromHash[1] : state.data.anomalies[0]?.id || null;
  }
  renderAnomalyList();
  renderChart();
  renderDetail();
  renderSidePanels();
  renderAudit();
}

/* ---------- 侧栏：回刷 / 事件 / 审计 / 模型记录 ---------- */

function renderBackfillPanel() {
  const result = $('#backfill-result');
  const lb = state.lastBackfill;
  if (lb && lb.record) {
    const r = lb.record;
    if (lb.alreadyApplied || r.alreadyApplied) {
      result.className = 'action-result warn';
      result.innerHTML = `该回刷场景已应用（数据 v${r.dataVersionTo}），页面展示的是最新重新验证结果。`;
    } else {
      const flags = (r.flaggedCauses || []).map((f) =>
        `· ${esc(f.causeTitle)}（${decisionLabel(f.decision)}，证据已变化）`).join('<br/>');
      result.className = 'action-result ok';
      result.innerHTML = `
        <b>回刷完成：数据 v${r.dataVersionFrom} → v${r.dataVersionTo}</b><br/>
        修正指标点 ${r.changedPoints.length} 个；覆盖异常 ${(lb.scopedAnomalies || []).length} 个；
        重开结论 ${r.reopenedAnomalies.length} 个；标记证据变化的人工项 ${r.flaggedCauses.length} 条。
        ${flags ? `<div style="margin-top:6px">${flags}</div>` : ''}`;
    }
  } else {
    result.className = 'action-result';
    result.innerHTML = '';
  }
  const hist = $('#backfill-history');
  const bfs = (state.data.backfills || []).slice().reverse();
  hist.innerHTML = bfs.length ? bfs.map((r) => `
    <div class="bf-item" data-testid="backfill-item">
      <div class="bf-title">${esc(r.title)}</div>
      <div class="bf-meta">${fmtDateTime(r.at)} · v${r.dataVersionFrom}→v${r.dataVersionTo} · 修正 ${r.changedPoints.length} 点 · 重开 ${r.reopenedAnomalies.length} · 证据标记 ${r.flaggedCauses.length}</div>
    </div>`).join('') : '<div class="muted small">尚未执行回刷。</div>';
}

function renderEventList() {
  const host = $('#event-list');
  host.innerHTML = state.data.events.map((ev) => {
    const withdrawn = ev.status === 'withdrawn';
    return `
    <div class="event-item ${withdrawn ? 'withdrawn' : ''}" data-testid="event-item">
      <div class="event-top">
        <div style="min-width:0">
          <div class="event-title">${esc(ev.title)}</div>
          <div class="event-time">${fmtDateTime(ev.start)}${ev.end ? ` ~ ${fmtTimeOnly(ev.end)}` : ''}</div>
        </div>
        <div style="display:flex;flex-direction:column;gap:4px;align-items:flex-end;flex:none">
          <span class="tag tag-event-type">${esc(categoryLabel(ev.type))}</span>
          ${withdrawn ? '<span class="tag tag-event-withdrawn">已撤回</span>' : '<span class="tag tag-active-ev">生效中</span>'}
        </div>
      </div>
      <div class="event-detail">${esc(ev.detail)}</div>
      ${ev.impact ? `<div class="event-impact">影响：${esc(ev.impact)}</div>` : ''}
      ${withdrawn
        ? `<div class="event-withdraw-info">撤回原因：${esc(ev.withdrawReason || '')}<br/>${esc(ev.withdrawnBy || '')} · ${fmtDateTime(ev.withdrawnAt)}</div>`
        : `<div class="event-actions"><button class="btn btn-outline-red" data-withdraw-id="${esc(ev.id)}" data-testid="withdraw-event-btn" type="button">撤回事件</button></div>`}
    </div>`;
  }).join('');
}

function renderSidePanels() {
  renderBackfillPanel();
  renderEventList();
}

function renderAudit() {
  const host = $('#audit-list');
  const entries = (state.data.audit || []).slice().reverse().slice(0, 80);
  host.innerHTML = entries.map((e) => {
    const cls = e.action.includes('reopened') || e.action.includes('withdraw')
      ? 'act-danger'
      : (e.action.includes('backfill') || e.action.includes('reverify')) ? 'act-warn'
      : e.action.includes('conclude') ? 'act-ok' : '';
    return `
    <div class="audit-item" data-testid="audit-item">
      <span class="audit-dot ${cls}"></span>
      <div class="audit-body">
        <div class="audit-summary">${esc(e.summary)}</div>
        <div class="audit-meta">#${e.seq} · ${esc(e.actor || 'system')} · ${fmtDateTime(e.at)}</div>
      </div>
    </div>`;
  }).join('');
}

function renderModelCalls(calls) {
  $('#model-call-count').textContent = `（${calls.length}）`;
  const host = $('#model-call-list');
  if (!calls.length) {
    host.innerHTML = '<div class="muted small">暂无调用记录。</div>';
    return;
  }
  host.innerHTML = calls.slice().reverse().slice(0, 12).map((c) => `
    <div class="mc-item">
      <div class="mc-head"><span>${esc(c.op)}</span><span>${c.latencyMs}ms · tokens ${c.tokensIn}/${c.tokensOut}</span></div>
      <div class="mc-meta">${esc(c.model)} · ${fmtDateTime(c.at)}</div>
    </div>`).join('');
}

/* ---------- 动作 ---------- */

async function runAction(path, body, successMessage) {
  if (state.busy) return null;
  state.busy = true;
  try {
    const resp = await api(path, { method: 'POST', body });
    await loadState();
    refreshModelCalls();
    if (successMessage) toast(successMessage, 'success');
    return resp;
  } catch (err) {
    toast(err.message || '操作失败', 'error');
    return null;
  } finally {
    state.busy = false;
  }
}

function openWithdrawModal(eventId) {
  const ev = state.data.events.find((x) => x.id === eventId);
  if (!ev) return;
  state.pendingWithdrawId = eventId;
  $('#withdraw-event-name').textContent = `${ev.title}（${fmtDateTime(ev.start)}）`;
  $('#withdraw-reason').value = '经核实该事件为误报/重复通告，相关影响不成立，予以撤回。';
  $('#withdraw-modal').hidden = false;
  setTimeout(() => $('#withdraw-reason').focus(), 30);
}

function closeWithdrawModal() {
  $('#withdraw-modal').hidden = true;
  state.pendingWithdrawId = null;
}

function bindEvents() {
  $('#anomaly-list').addEventListener('click', (ev) => {
    const item = ev.target.closest('[data-anomaly-id]');
    if (item) selectAnomaly(item.dataset.anomalyId);
  });

  $('#cause-list').addEventListener('click', async (ev) => {
    const btn = ev.target.closest('button[data-decision]');
    if (!btn) return;
    const card = btn.closest('.cause-card');
    const causeId = btn.dataset.causeId;
    const decision = btn.dataset.decision;
    const note = card.querySelector('.decision-note-input')?.value || '';
    const verb = decision === 'confirmed' ? '确认' : decision === 'excluded' ? '排除' : '恢复待判断';
    await runAction(
      `/api/anomalies/${encodeURIComponent(state.selectedId)}/causes/${encodeURIComponent(causeId)}/decision`,
      { decision, note, analyst: currentAnalyst() },
      `已${verb}原因，页面状态已更新`,
    );
  });

  $('#cause-filters').addEventListener('click', (ev) => {
    const chip = ev.target.closest('.chip');
    if (!chip) return;
    state.causeFilter = chip.dataset.filter;
    $$('#cause-filters .chip').forEach((c) => c.classList.toggle('active', c === chip));
    renderCauses(anomalyById(state.selectedId));
  });

  $('#btn-save-note').addEventListener('click', async () => {
    const text = $('#note-text').value.trim();
    if (!text) { toast('请先填写备注内容', 'error'); return; }
    const resp = await runAction(
      `/api/anomalies/${encodeURIComponent(state.selectedId)}/notes`,
      { text, analyst: currentAnalyst() },
      '分析备注已保存',
    );
    if (resp) $('#note-text').value = '';
  });

  $('#btn-conclude').addEventListener('click', () => {
    const summary = $('#conclusion-summary').value;
    runAction(
      `/api/anomalies/${encodeURIComponent(state.selectedId)}/conclude`,
      { summary, analyst: currentAnalyst() },
      '异常结论已完成；后续回刷/撤回将按规则重开并保留人工项',
    );
  });

  $('#btn-manual-reopen').addEventListener('click', () => {
    runAction(
      `/api/anomalies/${encodeURIComponent(state.selectedId)}/reopen`,
      { reason: '分析员手动重新打开结论，继续补充分析', analyst: currentAnalyst() },
      '结论已重新打开',
    );
  });

  $('#btn-backfill').addEventListener('click', async () => {
    const btn = $('#btn-backfill');
    btn.disabled = true;
    const original = btn.textContent;
    btn.textContent = '回刷验证中…';
    try {
      const resp = await api('/api/data/backfill', {
        method: 'POST', body: { analyst: currentAnalyst() },
      });
      state.lastBackfill = resp;
      await loadState();
      refreshModelCalls();
      if (resp.alreadyApplied) {
        toast('该回刷场景已应用，当前为最新状态', 'info');
      } else {
        toast(`回刷完成：重开结论 ${resp.reopenedAnomalies?.length || 0} 个，证据变化标记 ${resp.flaggedCauses?.length || 0} 条`, 'success');
      }
    } catch (err) {
      toast(err.message || '回刷失败', 'error');
    } finally {
      btn.disabled = false;
      btn.textContent = original;
    }
  });

  $('#event-list').addEventListener('click', (ev) => {
    const btn = ev.target.closest('[data-withdraw-id]');
    if (btn) openWithdrawModal(btn.dataset.withdrawId);
  });
  $('#withdraw-cancel').addEventListener('click', closeWithdrawModal);
  $('#withdraw-modal').addEventListener('click', (ev) => {
    if (ev.target.id === 'withdraw-modal') closeWithdrawModal();
  });
  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape' && !$('#withdraw-modal').hidden) closeWithdrawModal();
  });
  $('#withdraw-confirm').addEventListener('click', async () => {
    const eventId = state.pendingWithdrawId;
    if (!eventId) return;
    const reason = $('#withdraw-reason').value.trim() || '人工撤回（未填写原因）';
    const btn = $('#withdraw-confirm');
    btn.disabled = true;
    try {
      const resp = await api(`/api/events/${encodeURIComponent(eventId)}/withdraw`, {
        method: 'POST', body: { reason, analyst: currentAnalyst() },
      });
      closeWithdrawModal();
      await loadState();
      refreshModelCalls();
      if (resp.alreadyWithdrawn) {
        toast('该事件已处于撤回状态', 'info');
      } else {
        toast(`事件已撤回：影响异常 ${resp.affectedAnomalies?.length || 0} 个，结论重开 ${resp.reopenedAnomalies?.length || 0} 个`, 'success');
      }
    } catch (err) {
      toast(err.message || '撤回失败', 'error');
    } finally {
      btn.disabled = false;
    }
  });

  $('#btn-reset').addEventListener('click', async () => {
    try {
      await api('/api/reset', { method: 'POST' });
      state.lastBackfill = null;
      state.selectedId = null;
      history.replaceState(null, '', '#');
      await loadState();
      refreshModelCalls();
      toast('已重置为初始演示数据', 'success');
    } catch (err) {
      toast(err.message || '重置失败', 'error');
    }
  });

  $('#btn-refresh-audit').addEventListener('click', () => loadState());

  window.addEventListener('hashchange', () => {
    const m = location.hash.match(/^#\/anomaly\/([\w-]+)/);
    if (m && anomalyById(m[1])) selectAnomaly(m[1], false);
  });
}

async function boot() {
  bindEvents();
  try {
    state.health = await api('/api/health');
  } catch (_) { /* health optional */ }
  await loadState();
  await refreshModelCalls();
}

boot().catch((err) => toast(`初始化失败：${err.message}`, 'error'));

/* ---------- 趋势图（原生 SVG） ---------- */

function currentMetric() {
  const a = anomalyById(state.selectedId);
  const id = a ? a.metricId : state.data.metrics[0]?.id;
  return state.data.metrics.find((m) => m.id === id) || state.data.metrics[0];
}

function renderChart() {
  const host = $('#chart');
  const metric = currentMetric();
  if (!metric) { host.innerHTML = ''; return; }
  $('#chart-title').textContent = `${metric.name}趋势（${metric.unit}）`;

  const W = 980, H = 330, padL = 48, padR = 18, padT = 16, padB = 38;
  const pts = metric.series;
  const n = pts.length;
  const allVals = pts.map((p) => p.v).concat([metric.baseline]);
  let yMin = Math.floor((Math.min(...allVals) - 0.8) * 2) / 2;
  let yMax = Math.ceil((Math.max(...allVals) + 0.8) * 2) / 2;
  if (yMax - yMin < 4) { yMin -= 2; yMax += 2; }

  const xOf = (i) => padL + (n === 1 ? 0 : (i * (W - padL - padR)) / (n - 1));
  const yOf = (v) => padT + ((yMax - v) / (yMax - yMin)) * (H - padT - padB);
  const idxByTime = new Map(pts.map((p, i) => [p.t, i]));

  const linePath = (indexes) => indexes.map((i, k) => `${k === 0 ? 'M' : 'L'}${xOf(i).toFixed(1)},${yOf(pts[i].v).toFixed(1)}`).join(' ');
  const allIdx = pts.map((_, i) => i);
  const areaPath = `${linePath(allIdx)} L${xOf(n - 1).toFixed(1)},${H - padB} L${xOf(0).toFixed(1)},${H - padB} Z`;

  let grid = '';
  const step = 1;
  for (let v = Math.ceil(yMin); v <= yMax; v += step) {
    const y = yOf(v);
    grid += `<line class="chart-grid-line" x1="${padL}" y1="${y}" x2="${W - padR}" y2="${y}"/>`;
    grid += `<text class="chart-axis-text" x="${padL - 8}" y="${y + 3.5}" text-anchor="end">${v}${metric.unit}</text>`;
  }
  const tickIdx = [0, 8, 16, 24, 32, 40, 48].filter((i) => i < n);
  let xLabels = '';
  for (const i of tickIdx) {
    const d = parseTime(pts[i].t);
    const label = d ? d.toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hour12: false }) : '';
    const day = d ? d.toLocaleDateString('zh-CN', { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit' }) : '';
    xLabels += `<text class="chart-axis-text" x="${xOf(i)}" y="${H - padB + 18}" text-anchor="middle">${esc(label)}</text>`;
    xLabels += `<text class="chart-axis-text" x="${xOf(i)}" y="${H - padB + 32}" text-anchor="middle" opacity=".7">${esc(day)}</text>`;
  }

  const backfillIdx = allIdx.filter((i) => pts[i].backfilled);
  let backfillPath = '';
  if (backfillIdx.length > 1) backfillPath = `<path class="chart-line-backfill" d="${linePath(backfillIdx)}"/>`;
  const backfillDots = backfillIdx.map((i) => `<circle cx="${xOf(i)}" cy="${yOf(pts[i].v)}" r="3.4" fill="#0ea5e9" stroke="#fff" stroke-width="1.4"/>`).join('');

  const baselineY = yOf(metric.baseline);
  let markers = '';
  for (const a of state.data.anomalies) {
    const i = idxByTime.get(a.pointTime);
    if (i === undefined) continue;
    const cx = xOf(i);
    const cy = yOf(pts[i].v);
    const selected = a.id === state.selectedId ? ' selected' : '';
    markers += `
      <g class="chart-anomaly-marker${selected}" data-anomaly-id="${esc(a.id)}" data-testid="anomaly-point" tabindex="0" role="button" aria-label="${esc(a.title)}">
        <title>${esc(a.title)} · ${fmtDateTime(a.pointTime)} · 当前 ${a.actualValue}${metric.unit}</title>
        <circle class="pulse" cx="${cx}" cy="${cy}" r="7"/>
        <rect class="diamond" x="${cx - 6.5}" y="${cy - 6.5}" width="13" height="13" rx="2.5" transform="rotate(45 ${cx} ${cy})"/>
        <circle class="chart-hit" cx="${cx}" cy="${cy}" r="20"/>
      </g>`;
  }

  host.innerHTML = `
    <svg viewBox="0 0 ${W} ${H}" role="img" aria-label="指标时序图，点击异常点查看解释">
      <defs>
        <linearGradient id="chartAreaGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#2f5fe0" stop-opacity=".16"/>
          <stop offset="100%" stop-color="#2f5fe0" stop-opacity="0"/>
        </linearGradient>
      </defs>
      ${grid}
      <line class="chart-baseline-line" x1="${padL}" y1="${baselineY}" x2="${W - padR}" y2="${baselineY}"/>
      <text class="chart-axis-text" x="${W - padR}" y="${baselineY - 5}" text-anchor="end">基线 ${metric.baseline}${metric.unit}</text>
      <path class="chart-area" d="${areaPath}"/>
      <path class="chart-line" d="${linePath(allIdx)}"/>
      ${backfillPath}
      ${backfillDots}
      ${xLabels}
      <rect id="chart-overlay" x="${padL}" y="${padT}" width="${W - padL - padR}" height="${H - padT - padB}" fill="transparent"/>
      ${markers}
    </svg>`;

  const tip = $('#chart-tip');
  const overlay = $('#chart-overlay', host);
  overlay.addEventListener('mousemove', (ev) => {
    const svg = host.querySelector('svg');
    const rect = svg.getBoundingClientRect();
    const scaleX = W / rect.width;
    const mx = (ev.clientX - rect.left) * scaleX;
    let best = 0, bestDist = Infinity;
    for (let i = 0; i < n; i++) {
      const d = Math.abs(xOf(i) - mx);
      if (d < bestDist) { bestDist = d; best = i; }
    }
    const p = pts[best];
    const anomaly = state.data.anomalies.find((a) => a.pointTime === p.t);
    tip.innerHTML = `<b>${fmtDateTime(p.t)}</b><br/>${esc(metric.name)}：<b>${p.v}${metric.unit}</b>${p.backfilled ? ' <span style="color:#7dd3fc">（回刷修正）</span>' : ''}${anomaly ? `<br/><span style="color:#ff9d9d">● ${esc(anomaly.title)}</span>` : ''}`;
    tip.hidden = false;
    const wrapRect = $('#chart-wrap').getBoundingClientRect();
    tip.style.left = `${Math.min(ev.clientX - wrapRect.left + 14, wrapRect.width - 250)}px`;
    tip.style.top = `${ev.clientY - wrapRect.top + 12}px`;
  });
  overlay.addEventListener('mouseleave', () => { tip.hidden = true; });
  overlay.addEventListener('click', (ev) => {
    const svg = host.querySelector('svg');
    const rect = svg.getBoundingClientRect();
    const scaleX = W / rect.width;
    const mx = (ev.clientX - rect.left) * scaleX;
    let best = 0, bestDist = Infinity;
    for (let i = 0; i < n; i++) {
      const d = Math.abs(xOf(i) - mx);
      if (d < bestDist) { bestDist = d; best = i; }
    }
    const anomaly = state.data.anomalies.find((a) => a.pointTime === pts[best].t);
    if (anomaly) selectAnomaly(anomaly.id);
  });

  $$('.chart-anomaly-marker', host).forEach((g) => {
    g.addEventListener('click', (ev) => {
      ev.stopPropagation();
      selectAnomaly(g.dataset.anomalyId);
    });
    g.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter' || ev.key === ' ') {
        ev.preventDefault();
        selectAnomaly(g.dataset.anomalyId);
      }
    });
  });
}

/* ---------- 异常列表 ---------- */

function renderAnomalyList() {
  const host = $('#anomaly-list');
  const list = state.data.anomalies;
  host.innerHTML = list.map((a) => {
    const active = a.id === state.selectedId ? ' active' : '';
    const severityTag = { high: '<span class="tag tag-high">高严重度</span>', medium: '<span class="tag tag-medium">中严重度</span>', low: '<span class="tag tag-low">低严重度</span>' }[a.severity] || '';
    const statusTag = {
      analyzing: '<span class="tag tag-analyzing">分析中</span>',
      concluded: '<span class="tag tag-concluded">已结论</span>',
      reopened: `<span class="tag tag-reopened">已重开 · ${esc(triggerLabel(a.reopenReason))}</span>`,
    }[a.status] || '';
    const changedCount = a.causes.filter((c) => c.evidenceChanged).length;
    const changedChip = changedCount ? `<span class="tag tag-evchanged">证据已变化 ×${changedCount}</span>` : '';
    const confirmedCount = a.causes.filter((c) => c.decision === 'confirmed').length;
    return `
      <div class="anomaly-item${active}" data-anomaly-id="${esc(a.id)}" data-testid="anomaly-item" role="button" tabindex="0">
        <div class="ai-top">
          <span class="ai-title">${esc(a.title)}</span>
          ${severityTag}
        </div>
        <div class="ai-time">${fmtDateTime(a.pointTime)} · ${esc(state.data.metrics.find((m) => m.id === a.metricId)?.name || '')}</div>
        <div class="ai-meta">
          ${statusTag}
          ${confirmedCount ? `<span class="tag tag-confirmed">已确认 ${confirmedCount}</span>` : ''}
          ${changedChip}
          <span class="tag tag-cat">${a.actualValue}%</span>
        </div>
      </div>`;
  }).join('');

  $$('.anomaly-item', host).forEach((item) => {
    const pick = () => selectAnomaly(item.dataset.anomalyId);
    item.addEventListener('click', pick);
    item.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); pick(); }
    });
  });
}

/* ---------- 异常详情 ---------- */

function renderDetail() {
  const a = anomalyById(state.selectedId);
  $('#detail-empty').hidden = !!a;
  $('#detail').hidden = !a;
  if (!a) return;

  renderBanner(a);
  renderCauses(a);
  renderDimensions(a);
  renderSimilar(a);
  renderNotes(a);
  renderConclusion(a);
}

function renderBanner(a) {
  const host = $('#detail-banner');
  if (a.status === 'reopened') {
    const flagged = a.causes.filter((c) => c.evidenceChanged && c.decision === 'confirmed');
    const lines = flagged.map((c) =>
      `<div>🟠 人工确认项保留并标记「证据已变化」：<b>${esc(c.title)}</b>（${esc(c.decidedBy || '分析员')} 确认）</div>`).join('');
    host.innerHTML = `
      <div class="banner banner-reopen" data-testid="reopen-banner">
        <strong>⚠ 异常结论已重开（${esc(triggerLabel(a.reopenReason))}）· ${fmtDateTime(a.reopenedAt)}</strong>
        <div>${esc(a.reopenSummary || '数据或相关事件发生变化，系统已重新验证原因。')}</div>
        ${lines ? `<div class="banner-flags">${lines}</div>` : ''}
      </div>`;
  } else if (a.status === 'concluded') {
    host.innerHTML = `
      <div class="banner banner-concluded" data-testid="concluded-banner">
        <strong>✓ 异常结论已完成 · ${esc(a.concludedBy || '分析员')} · ${fmtDateTime(a.concludedAt)}</strong>
        <div>${esc(a.conclusionSummary || '（未填写结论摘要）')}</div>
      </div>`;
  } else {
    const changedDecided = a.causes.filter((c) => c.evidenceChanged && c.decision !== 'pending');
    const changeNotice = changedDecided.length ? `
      <div class="banner-flags">
        ${changedDecided.map((c) => `<div>🟠 证据已变化，人工${c.decision === 'confirmed' ? '确认' : '排除'}项保留：<b>${esc(c.title)}</b></div>`).join('')}
      </div>` : '';
    host.innerHTML = `
      <div class="banner banner-info">
        <strong>分析中 · ${esc(a.title)}</strong>
        <div>检测时间 ${fmtDateTime(a.pointTime)}；初次检测值 ${a.detectedActualValue}%，当前数据值 ${a.actualValue}%，基线 ${a.expectedValue}%。请核对下方原因与证据，确认/排除并保存备注后完成结论。</div>
        ${changeNotice}
      </div>`;
  }
}

function renderCauses(a) {
  const host = $('#cause-list');
  $('#cause-count').textContent = `（${a.causes.length} 个候选）`;
  const filter = state.causeFilter;
  const causes = a.causes.filter((c) => filter === 'all' || c.decision === filter);
  if (causes.length === 0) {
    host.innerHTML = `<p class="muted" style="padding:8px 2px">当前筛选下没有原因。</p>`;
    return;
  }
  host.innerHTML = causes.map((c) => {
    const cardCls = [
      'cause-card',
      c.decision === 'confirmed' ? 'is-confirmed' : '',
      c.decision === 'excluded' ? 'is-excluded' : '',
      c.evidenceChanged ? 'has-evchanged' : '',
    ].join(' ');
    const decisionTag = c.decision === 'confirmed'
      ? '<span class="tag tag-confirmed">✓ 已确认</span>'
      : c.decision === 'excluded'
        ? '<span class="tag tag-excluded">✕ 已排除</span>'
        : '<span class="tag tag-pending">待判断</span>';
    const verifyTag = c.evidenceChanged
      ? `<span class="tag tag-evchanged">证据已变化</span>`
      : (c.verifyState && c.verifyState !== 'supported' ? `<span class="tag tag-verify">${esc(verifyLabel(c.verifyState))}</span>` : '');
    const evidence = c.evidence.map((e) => `
      <div class="evidence-item ${e.status === 'invalid' ? 'is-invalid' : ''}" data-testid="evidence-item">
        <span class="ev-kind kind-${esc(e.kind)}">${esc(evidenceKindLabel(e.kind))}</span>
        <div class="ev-body">
          <div class="ev-title">${esc(e.title)}${e.value ? `<span class="ev-value">${esc(e.value)}</span>` : ''}
            ${e.status === 'invalid' ? '<span class="tag tag-invalid">证据失效</span>' : '<span class="tag tag-active-ev">有效</span>'}
          </div>
          <div class="ev-detail">${esc(e.detail)}</div>
          ${e.status === 'invalid' && e.invalidReason ? `<div class="invalid-note">撤回说明：${esc(e.invalidReason)}</div>` : ''}
          <div class="ev-meta">来源：${esc(e.source)}${e.ref ? ` · 引用：${esc(e.ref)}` : ''}${e.updatedAt ? ` · 更新于 ${fmtDateTime(e.updatedAt)}` : ''}</div>
        </div>
      </div>`).join('');

    const changeLines = (c.changes || [])
      .filter((ch) => ch.kind === 'evidence_value' || ch.kind === 'evidence_invalid')
      .map((ch) => `<div class="change-line">${esc(ch.summary)}</div>`).join('');
    const allChanges = (c.changes || []).map((ch) => `
      <div class="cl-item"><span class="cl-time">${fmtDateTime(ch.at)}</span>${esc(ch.summary)}</div>`).join('');

    return `
    <div class="${cardCls}" data-cause-id="${esc(c.id)}" data-testid="cause-card">
      <div class="cause-top">
        <div class="cause-title">${esc(c.title)}</div>
        <div class="cause-tags">
          <span class="tag tag-cat">${esc(categoryLabel(c.category))}</span>
          ${verifyTag}
          ${decisionTag}
        </div>
      </div>
      <p class="cause-summary">${esc(c.summary)}</p>
      <div class="confidence-row">
        <div class="confidence-bar"><i style="width:${Math.round(c.confidence * 100)}%"></i></div>
        <span class="confidence-val">Mock 置信度 ${(c.confidence * 100).toFixed(0)}%</span>
      </div>
      <div class="evidence-list">${evidence}</div>
      ${c.evidenceChanged ? `
        <div class="evchanged-box" data-testid="evidence-changed">
          <div class="evchanged-title">🟠 证据已变化 · ${fmtDateTime(c.evidenceChangedAt)}</div>
          ${changeLines || '<div class="change-line">回刷/撤回后证据指纹发生变化，人工判断保持不变。</div>'}
        </div>` : ''}
      ${c.verifyNote ? `<div class="ev-meta" style="margin:-4px 0 10px">重新验证：${esc(c.verifyNote)}</div>` : ''}
      <div class="cause-decision">
        <div class="decision-row">
          <input type="text" class="decision-note-input" data-cause-id="${esc(c.id)}" maxlength="300"
            value="${esc(c.decisionNote || '')}" placeholder="判断依据（可选，随确认/排除一起保存）" data-testid="decision-note-input" />
          <button class="btn btn-green" data-decision="confirmed" data-cause-id="${esc(c.id)}" data-testid="confirm-cause-btn" type="button">确认原因</button>
          <button class="btn btn-outline-red" data-decision="excluded" data-cause-id="${esc(c.id)}" data-testid="exclude-cause-btn" type="button">排除原因</button>
          ${c.decision !== 'pending' ? `<button class="link-btn" data-decision="pending" data-cause-id="${esc(c.id)}" type="button">恢复待判断</button>` : ''}
        </div>
        ${c.decidedAt ? `<div class="decision-meta">${decisionLabel(c.decision)} · 分析员 <b>${esc(c.decidedBy)}</b> · ${fmtDateTime(c.decidedAt)}${c.decisionNote ? ` · 判断依据：${esc(c.decisionNote)}` : ''}</div>` : ''}
      </div>
      ${allChanges ? `
        <details class="changes-details">
          <summary>模型重新验证记录（${c.changes.length}）</summary>
          <div class="change-log">${allChanges}</div>
        </details>` : ''}
    </div>`;
  }).join('');
}

function verifyLabel(v) {
  return ({ supported: '证据仍支持', strengthened: '证据增强', weakened: '证据减弱', contradicted: '证据矛盾', uncertain: '仍不确定' })[v] || v;
}

function renderDimensions(a) {
  const host = $('#dimension-list');
  const maxAbs = Math.max(0.1, ...a.dimensions.flatMap((d) => d.slices.map((s) => Math.abs(s.delta))));
  host.innerHTML = a.dimensions.map((d) => `
    <div class="dim-group">
      <div class="dim-label">${esc(d.label)}</div>
      ${d.slices.map((s) => {
        const w = Math.min(50, (Math.abs(s.delta) / maxAbs) * 50);
        const left = s.delta < 0 ? 50 - w : 50;
        const deltaCls = s.delta < 0 ? 'dim-delta' : 'dim-delta ok';
        return `
        <div class="dim-row" data-testid="dimension-row">
          <div class="dim-name">${esc(s.name)}${s.note ? `<span class="dim-note">${esc(s.note)}</span>` : ''}</div>
          <div class="dim-bar-track"><span class="dim-bar ${s.anomalous ? 'anom' : ''}" style="left:${left}%;width:${w}%"></span></div>
          <div class="dim-vals">
            <span class="${deltaCls}">${s.delta > 0 ? '+' : ''}${s.delta.toFixed(1)}pp</span>
            <span class="dim-sub"> · ${s.value.toFixed(1)}% / 基线 ${s.baseline.toFixed(1)}%</span>
          </div>
        </div>`;
      }).join('')}
    </div>`).join('');
}

function renderSimilar(a) {
  const host = $('#similar-list');
  const similar = a.similar || [];
  if (!similar.length) {
    host.innerHTML = '<p class="muted">没有相似度达标的历史区间。</p>';
    return;
  }
  host.innerHTML = similar.map((s) => `
    <div class="similar-card" data-testid="similar-card">
      <div class="similar-head">
        <div class="similar-title">${esc(s.title)}</div>
        <span class="similar-score">相似度 ${(s.score * 100).toFixed(0)}%</span>
      </div>
      <div class="similar-time">${fmtDateTime(s.start)} ~ ${fmtTimeOnly(s.end)} · 持续 ${s.durationMin} 分钟 · 最低 ${s.minValue}%</div>
      <ul class="similar-reasons">${(s.reasons || []).map((r) => `<li>${esc(r)}</li>`).join('')}</ul>
      <div class="similar-outcome">当时处置：${esc(s.outcome)}</div>
      <div class="similar-cause">历史结论：${esc(s.confirmedCause)}</div>
    </div>`).join('');
}

function renderNotes(a) {
  const host = $('#note-list');
  const notes = a.notes || [];
  if (!notes.length) {
    host.innerHTML = '<p class="muted small">暂无备注，分析过程会保存在这里并进入审计时间线。</p>';
    return;
  }
  host.innerHTML = notes.slice().reverse().map((n) => `
    <div class="note-item" data-testid="note-item">
      <div class="note-meta"><b>${esc(n.author)}</b> · ${fmtDateTime(n.createdAt)}</div>
      <div class="note-text">${esc(n.text)}</div>
    </div>`).join('');
}

function renderConclusion(a) {
  $('#conclusion-status').innerHTML = {
    analyzing: '<span class="tag tag-analyzing">分析中</span>',
    concluded: '<span class="tag tag-concluded">已结论</span>',
    reopened: `<span class="tag tag-reopened">已重开 · ${esc(triggerLabel(a.reopenReason))}</span>`,
  }[a.status] || '';
  const ta = $('#conclusion-summary');
  if (document.activeElement !== ta) ta.value = a.conclusionSummary || '';
  $('#conclusion-meta').innerHTML = a.concludedAt
    ? `结论由 <b>${esc(a.concludedBy || '分析员')}</b> 于 ${fmtDateTime(a.concludedAt)} 保存；后续数据回刷或事件撤回会重开结论，人工确认项保留并标记证据变化。`
    : '完成结论前可先确认/排除候选原因；系统不会因回刷或撤回静默覆盖你的判断。';
}
