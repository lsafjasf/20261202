/* 表单帮助文案工作台 —— 原生 JavaScript，无框架、无构建步骤。 */
'use strict';

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

let S = null;
let currentTab = 'form';
let selectedFieldId = null;   // 文案工具当前选中字段
let ruleFieldId = null;       // 规则编辑器当前字段
let lastImpact = null;        // 最近一次影响分析结果
let lastChangedId = null;
let modelLogs = null;
let busy = false;

const TYPE_LABEL = {
  text: '单行文本', textarea: '多行文本', email: '邮箱', phone: '手机号',
  number: '数字', date: '日期', select: '下拉选择', radio: '单选',
};
const OP_LABEL = {
  eq: '等于', neq: '不等于', in: '属于', nonempty: '已填写',
  empty: '未填写', gte: '不小于', lte: '不大于',
};
const CROSS_LABEL = { none: '无跨字段校验', gte: '不早于 (≥)', lte: '不晚于 (≤)', eq: '一致 (=)', neq: '不一致 (≠)' };

function escapeHtml(v) {
  return String(v == null ? '' : v)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function fmtTime(t) {
  if (!t) return '—';
  const d = new Date(t);
  if (isNaN(d)) return String(t).replace('T', ' ').slice(0, 19);
  const p = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

function fieldById(id) { return (S.fields || []).find(f => f.id === id); }

function statusBadge(f) {
  if (f.conflict) return '<span class="badge conflict">⚠ 待确认冲突</span>';
  if (f.applied && f.applied.origin === 'manual') return '<span class="badge manual">✍ 人工版本 r' + f.applied.revision + '</span>';
  if (f.applied && f.applied.origin === 'mock') return '<span class="badge mock">✓ 已采纳 r' + f.applied.revision + '</span>';
  if (f.proposal) return '<span class="badge draft">建议待采纳</span>';
  return '<span class="badge gray">未生成</span>';
}

function toast(message, type = 'info', ms = 3200) {
  const stack = $('#toast-stack');
  const el = document.createElement('div');
  el.className = 'toast ' + type;
  el.textContent = message;
  stack.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; }, ms - 300);
  setTimeout(() => el.remove(), ms);
}

async function copyText(text, label = '内容') {
  try {
    if (navigator.clipboard && window.isSecureContext !== false) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
    }
    toast(`${label}已复制到剪贴板`, 'success');
  } catch (e) {
    toast('复制失败，请手动选择文本复制', 'error');
  }
}

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json; charset=utf-8';
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch (_) { /* non-json */ }
  if (!res.ok || (data && data.ok === false)) {
    throw new Error((data && data.error) || `请求失败（${res.status}）`);
  }
  return data;
}

async function mutation(method, path, body, successMsg) {
  if (busy) return null;
  busy = true;
  try {
    const resp = await api(method, path, body);
    if (resp.state) { S = resp.state; }
    updateConflictBadges();
    renderAll();
    if (successMsg) toast(successMsg, 'success');
    return resp;
  } catch (e) {
    toast(e.message, 'error', 5200);
    throw e;
  } finally {
    busy = false;
  }
}

function updateConflictBadges() {
  const n = (S.fields || []).filter(f => f.conflict).length;
  for (const id of ['badge-conflicts-top', 'badge-conflicts-rules']) {
    const el = document.getElementById(id);
    if (!el) continue;
    el.textContent = String(n);
    el.hidden = n === 0;
  }
}

function switchTab(tab) {
  currentTab = tab;
  $$('.tab-btn').forEach(b => b.classList.toggle('active', b.dataset.tab === tab));
  for (const t of ['form', 'writer', 'rules', 'logs']) {
    const panel = $('#panel-' + t);
    if (panel) panel.hidden = t !== tab;
  }
  if (tab === 'logs') loadModelLogs();
  if (tab === 'rules') renderRules();
  if (tab === 'writer') renderWriter();
  if (tab === 'form') renderForm();
}

function renderAll() {
  if (!S) return;
  updateConflictBadges();
  renderForm();
  renderWriter();
  renderRules();
  renderLogsEvents();
  if (currentTab === 'logs') loadModelLogs();
}

document.addEventListener('DOMContentLoaded', boot);

async function boot() {
  $$('.tab-btn').forEach(btn => btn.addEventListener('click', () => switchTab(btn.dataset.tab)));
  $('#btn-refresh').addEventListener('click', async () => {
    try { await loadState(); renderAll(); toast('数据已刷新', 'success'); }
    catch (e) { toast(e.message, 'error'); }
  });
  $('#btn-reset').addEventListener('click', confirmReset);
  try {
    await loadState();
    if (!selectedFieldId && S.fields.length) selectedFieldId = S.fields[0].id;
    if (!ruleFieldId && S.fields.length) ruleFieldId = S.fields[0].id;
    renderAll();
  } catch (e) {
    $('#panel-form').innerHTML = `<div class="empty-state"><div class="big">⚠️</div>
      <p>无法连接后端服务：${escapeHtml(e.message)}</p><p class="small">请先运行 <code>go run .</code> 并访问对应端口。</p></div>`;
  }
}

async function loadState() { S = await api('GET', '/api/state'); }

async function confirmReset() {
  if (!window.confirm('确定重置为内置示例工作区吗？当前所有字段、文案与冲突状态都会恢复为初始数据（模型调用日志会清空）。')) return;
  try {
    const resp = await api('POST', '/api/reset');
    S = resp.state;
    lastImpact = null; lastChangedId = null; modelLogs = null;
    if (S.fields.length) { selectedFieldId = S.fields[0].id; ruleFieldId = S.fields[0].id; }
    updateConflictBadges();
    renderAll();
    toast('已重置为内置示例工作区', 'success');
  } catch (e) { toast(e.message, 'error'); }
}
/* ---------------- 歧义标注高亮 ---------------- */

function renderMarked(text, marks, target = 'help') {
  if (!text) return '';
  const chars = Array.from(text);
  const intervals = [];
  for (let i = 0; i < (marks || []).length; i++) {
    const m = marks[i];
    if (target && m.target && m.target !== target) continue;
    if (!(m.end > m.start)) continue;
    if (chars.slice(m.start, m.end).join('') !== m.quote) continue;
    intervals.push({ start: m.start, end: m.end, m, midx: i });
  }
  intervals.sort((a, b) => a.start - b.start || b.end - a.end);
  const chosen = [];
  let cursor = 0;
  for (const iv of intervals) {
    if (iv.start < cursor) continue;
    chosen.push(iv);
    cursor = iv.end;
  }
  let html = '';
  let pos = 0;
  for (const iv of chosen) {
    html += escapeHtml(chars.slice(pos, iv.start).join(''));
    const kind = iv.m.kind || 'constraint';
    const tip = (iv.m.reason || '') + (iv.m.suggestion ? ' 建议：' + iv.m.suggestion : '');
    html += `<mark class="amb kind-${escapeHtml(kind)}" title="${escapeHtml(tip)}" data-midx="${iv.midx}" data-quote="${escapeHtml(iv.m.quote)}">`
      + escapeHtml(chars.slice(iv.start, iv.end).join('')) + '</mark>';
    pos = iv.end;
  }
  html += escapeHtml(chars.slice(pos).join(''));
  return html;
}

/* ---------------- 宿主表单页（现有页面） ---------------- */

let formBuiltSig = null;

function formSignature() {
  return JSON.stringify(S.fields.map(f => [f.id, f.label, f.type, f.order, f.rules]));
}

function renderForm() {
  const panel = $('#panel-form');
  if (!S) return;
  const sig = formSignature();
  if (formBuiltSig === sig && $('#host-form')) {
    updateFormHelp();
    applyFormVisibility();
    return;
  }
  formBuiltSig = sig;
  const edgeCount = buildEdges(S.fields).length;
  const manualCount = S.fields.filter(f => f.applied && f.applied.origin === 'manual').length;
  const conflictCount = S.fields.filter(f => f.conflict).length;
  panel.innerHTML = `
    <div class="page-head">
      <div>
        <h2>📋 ${escapeHtml(S.formTitle)}</h2>
        <p>这是承载帮助文案工具的<strong>现有表单页面</strong>：每个字段下方实时展示已采纳的说明与示例；
           条件显示、跨字段依赖与校验在浏览器端即时生效。在「文案工具」中采纳或改写的文案会立刻出现在这里。</p>
      </div>
      <button class="btn btn-primary" type="button" data-goto="writer">✍️ 打开文案工具</button>
    </div>
    <div class="form-layout">
      <form class="card host-form-card" id="host-form" novalidate>
        <div class="host-form-head">
          <h3>${escapeHtml(S.formTitle)}</h3>
          <p>带 <span style="color:var(--red)">*</span> 为必填；条件字段仅在满足显示规则时参与校验。</p>
        </div>
        <div class="host-form-grid">${S.fields.map(hostFieldHTML).join('')}</div>
        <div class="form-actions">
          <button type="submit" class="btn btn-primary">提交表单</button>
          <button type="button" class="btn" id="host-reset">清空重填</button>
          <button type="button" class="btn btn-teal" data-goto="writer">为这些字段生成帮助文案</button>
          <div class="form-success" id="form-success"></div>
        </div>
      </form>
      <aside class="card side-card">
        <h3>页面与依赖概览</h3>
        <ul class="legend-list">
          <li><span class="legend-dot" style="background:#4f46e5"></span><span>字段说明来自文案工具的「采纳」或「人工改写」版本。</span></li>
          <li><span class="legend-dot" style="background:#f59e0b"></span><span>琥珀色高亮为 Mock 标记的歧义位置，悬停可看原因与建议。</span></li>
          <li><span class="legend-dot" style="background:#dc2626"></span><span>条件显示与跨字段依赖构成依赖链，规则变更会沿链传播重算。</span></li>
        </ul>
        <div class="side-stat">
          <div class="stat"><b>${S.fields.length}</b><span>字段</span></div>
          <div class="stat"><b>${edgeCount}</b><span>依赖边</span></div>
          <div class="stat"><b>${manualCount}</b><span>人工版本</span></div>
          <div class="stat"><b style="color:var(--red)">${conflictCount}</b><span>待确认</span></div>
        </div>
      </aside>
    </div>`;

  const form = $('#host-form');
  form.addEventListener('submit', onHostSubmit);
  form.addEventListener('input', onHostInput);
  form.addEventListener('change', onHostInput);
  $('#host-reset').addEventListener('click', () => {
    form.reset();
    $$('.host-field', form).forEach(w => w.classList.remove('invalid'));
    const box = $('#form-success');
    box.classList.remove('show');
    applyFormVisibility();
    toast('表单已清空', 'info', 1600);
  });
  $$('[data-goto]', panel).forEach(btn => btn.addEventListener('click', () => switchTab(btn.dataset.goto)));
  updateFormHelp();
  applyFormVisibility();
}

function hostFieldHTML(f) {
  const full = f.type === 'textarea' ? ' full' : '';
  const reqStar = f.rules.required ? '<span class="req">*</span>' : '';
  let control = '';
  const pid = 'ctrl-' + f.id;
  if (f.type === 'select') {
    control = `<select class="select" id="${pid}" name="${f.id}">
      <option value="">请选择${escapeHtml(f.label)}</option>
      ${(f.rules.options || []).map(o => `<option value="${escapeHtml(o.value)}">${escapeHtml(o.label)}</option>`).join('')}
    </select>`;
  } else if (f.type === 'radio') {
    control = `<div class="radio-group" role="radiogroup" aria-label="${escapeHtml(f.label)}">
      ${(f.rules.options || []).map(o => `<label class="radio-pill"><input type="radio" name="${f.id}" value="${escapeHtml(o.value)}"><span>${escapeHtml(o.label)}</span></label>`).join('')}
    </div>`;
  } else if (f.type === 'textarea') {
    control = `<textarea class="textarea" id="${pid}" name="${f.id}" rows="3" placeholder="${escapeHtml(f.placeholder || '')}"></textarea>`;
  } else {
    const inputType = f.type === 'email' ? 'email' : f.type === 'phone' ? 'tel' : f.type === 'number' ? 'number' : f.type === 'date' ? 'date' : 'text';
    const bounds = [];
    if (f.type === 'number') {
      if (f.rules.min != null) bounds.push(`min="${f.rules.min}"`);
      if (f.rules.max != null) bounds.push(`max="${f.rules.max}"`);
    }
    control = `<input class="input" id="${pid}" name="${f.id}" type="${inputType}" placeholder="${escapeHtml(f.placeholder || '')}" ${bounds.join(' ')} autocomplete="off">`;
  }
  return `<div class="host-field${full}" data-field="${f.id}">
    <label class="field-label" for="${pid}">${escapeHtml(f.label)}${reqStar}</label>
    <div class="control">${control}</div>
    <div class="field-help" data-help="${f.id}"></div>
    <div class="field-error" data-error="${f.id}"></div>
  </div>`;
}

function updateFormHelp() {
  for (const f of S.fields) {
    const el = $(`[data-help="${f.id}"]`);
    if (!el) continue;
    if (!f.applied) {
      el.className = 'field-help empty';
      el.innerHTML = '暂无帮助文案，可在「文案工具」中生成并采纳。';
      continue;
    }
    el.className = 'field-help';
    const origin = f.applied.origin === 'manual'
      ? '<span class="badge manual help-origin">人工版本</span>'
      : '<span class="badge mock help-origin">Mock 采纳</span>';
    const example = f.applied.example
      ? `<div class="small muted" style="margin-top:5px">示例：<span class="mono">${escapeHtml(f.applied.example)}</span>
         <button type="button" class="btn-link btn-sm" data-copy-example="${f.id}">复制</button></div>`
      : '';
    el.innerHTML = origin + `<span class="copy-text" style="font-size:12.8px;line-height:1.7">${renderMarked(f.applied.help, f.applied.marks || [])}</span>` + example;
    const copyBtn = el.querySelector(`[data-copy-example]`);
    if (copyBtn) copyBtn.addEventListener('click', () => copyText(f.applied.example, '示例'));
  }
}

function collectFormValues(form) {
  const fd = new FormData(form);
  const values = {};
  for (const f of S.fields) values[f.id] = (fd.get(f.id) || '').toString();
  return values;
}

function evalCondition(c, values) {
  const v = values[c.field] || '';
  switch (c.op) {
    case 'eq': return v === c.value;
    case 'neq': return v !== c.value;
    case 'in': return c.value.split('|').map(s => s.trim()).includes(v);
    case 'nonempty': return v.trim() !== '';
    case 'empty': return v.trim() === '';
    case 'gte': return Number(v) >= Number(c.value);
    case 'lte': return Number(v) <= Number(c.value);
    default: return true;
  }
}

function evalVisibility(vis, values) {
  if (!vis || !vis.conditions || !vis.conditions.length) return true;
  const results = vis.conditions.map(c => evalCondition(c, values));
  return vis.mode === 'any' ? results.some(Boolean) : results.every(Boolean);
}

function applyFormVisibility() {
  const form = $('#host-form');
  if (!form) return;
  const values = collectFormValues(form);
  for (const f of S.fields) {
    const wrap = $(`.host-field[data-field="${f.id}"]`, form);
    if (!wrap) continue;
    const visible = evalVisibility(f.rules.visibleWhen, values);
    wrap.hidden = !visible;
    if (!visible) wrap.classList.remove('invalid');
  }
}

function onHostInput(e) {
  const form = $('#host-form');
  if (!form || !form.contains(e.target)) return;
  const wrap = e.target.closest('.host-field');
  if (wrap) wrap.classList.remove('invalid');
  const box = $('#form-success');
  if (box) box.classList.remove('show');
  applyFormVisibility();
}

function validateHostForm(form) {
  const values = collectFormValues(form);
  const errors = {};
  const runeLen = s => Array.from(s).length;
  for (const f of S.fields) {
    const wrap = $(`.host-field[data-field="${f.id}"]`, form);
    if (wrap && wrap.hidden) continue;
    const raw = (values[f.id] || '').trim();
    const r = f.rules;
    if (r.required && raw === '') { errors[f.id] = '该字段为必填项，请填写'; continue; }
    if (raw === '') continue;
    if (r.minLength && runeLen(raw) < r.minLength) errors[f.id] = `长度至少 ${r.minLength} 个字符（当前 ${runeLen(raw)}）`;
    else if (r.maxLength && runeLen(raw) > r.maxLength) errors[f.id] = `长度最多 ${r.maxLength} 个字符（当前 ${runeLen(raw)}）`;
    if (!errors[f.id] && r.pattern) {
      try { if (!new RegExp(r.pattern).test(raw)) errors[f.id] = r.patternHint ? `格式不正确：${r.patternHint}` : '格式不符合要求'; } catch (_) {}
    }
    if (!errors[f.id] && f.type === 'number') {
      const n = Number(raw);
      if (isNaN(n)) errors[f.id] = '请输入数字';
      else if (r.min != null && n < r.min) errors[f.id] = `数值不能小于 ${r.min}`;
      else if (r.max != null && n > r.max) errors[f.id] = `数值不能大于 ${r.max}`;
    }
    if (!errors[f.id] && (f.type === 'select' || f.type === 'radio') && r.options) {
      if (!r.options.some(o => o.value === raw)) errors[f.id] = '请从给定选项中选择';
    }
    if (!errors[f.id] && r.cross) {
      const other = values[r.cross.field] || '';
      if (other !== '') {
        let ok = true;
        const a = Number(raw), b = Number(other);
        const numeric = !isNaN(a) && !isNaN(b) && raw !== '' && other !== '';
        const cmp = numeric ? (a - b) : raw.localeCompare(other);
        if (r.cross.type === 'gte') ok = cmp >= 0;
        else if (r.cross.type === 'lte') ok = cmp <= 0;
        else if (r.cross.type === 'eq') ok = cmp === 0;
        else if (r.cross.type === 'neq') ok = cmp !== 0;
        if (!ok) errors[f.id] = r.cross.message || `需满足跨字段约束（${r.cross.type}）`;
      }
    }
  }
  return errors;
}

function onHostSubmit(e) {
  e.preventDefault();
  const form = $('#host-form');
  const errors = validateHostForm(form);
  let firstInvalid = null;
  for (const f of S.fields) {
    const wrap = $(`.host-field[data-field="${f.id}"]`, form);
    const errEl = $(`[data-error="${f.id}"]`, form);
    if (errors[f.id]) {
      wrap.classList.add('invalid');
      errEl.textContent = '⚠ ' + errors[f.id];
      if (!firstInvalid) firstInvalid = wrap.querySelector('input,select,textarea');
    } else {
      wrap.classList.remove('invalid');
      errEl.textContent = '';
    }
  }
  const box = $('#form-success');
  if (Object.keys(errors).length) {
    box.classList.remove('show');
    toast(`表单有 ${Object.keys(errors).length} 个字段需要修正`, 'error');
    if (firstInvalid) firstInvalid.focus();
    return;
  }
  const visibleCount = S.fields.filter(f => {
    const wrap = $(`.host-field[data-field="${f.id}"]`, form);
    return wrap && !wrap.hidden;
  }).length;
  box.textContent = `✅ 提交成功！已校验 ${visibleCount} 个可见字段（含条件显示与跨字段依赖规则）。帮助文案链路工作正常。`;
  box.classList.add('show');
  toast('表单校验通过，提交成功', 'success');
  box.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
}
/* ---------------- 文案工具页 ---------------- */

let rewriteEditingId = null;

function renderWriter() {
  const panel = $('#panel-writer');
  if (!S) return;
  if (!selectedFieldId || !fieldById(selectedFieldId)) selectedFieldId = S.fields[0]?.id || null;
  const f = fieldById(selectedFieldId);
  const conflictTotal = S.fields.filter(x => x.conflict).length;
  panel.innerHTML = `
    <div class="page-head">
      <div>
        <h2>✍️ 表单帮助文案工具</h2>
        <p>提交字段名、用途与常见错误后，本地 Mock 模型生成简短说明与示例，并标注歧义位置。
           可逐字段<strong>采纳</strong>、<strong>改写</strong>或<strong>复制示例</strong>；人工版本在规则重算时始终保留。</p>
      </div>
      <div class="row-inline">
        <button class="btn" type="button" id="wb-gen-missing">补全未生成字段</button>
        <button class="btn btn-primary" type="button" id="wb-new">＋ 新增字段并生成</button>
      </div>
    </div>
    <div class="writer-layout">
      <aside class="card field-list-card">
        <div class="field-list-head">
          <h3>字段（${S.fields.length}）</h3>
          ${conflictTotal ? '<span class="badge conflict">' + conflictTotal + ' 冲突</span>' : ''}
        </div>
        ${S.fields.map(writerFieldItem).join('')}
      </aside>
      <div class="detail-stack" id="wb-detail">${f ? writerDetail(f) : '<div class="empty-state">暂无字段，请先新增。</div>'}</div>
    </div>`;

  $$('.field-item', panel).forEach(btn => btn.addEventListener('click', () => {
    selectedFieldId = btn.dataset.id;
    rewriteEditingId = null;
    renderWriter();
  }));
  $('#wb-new').addEventListener('click', openNewFieldModal);
  $('#wb-gen-missing').addEventListener('click', wbGenerateMissing);
  const detail = $('#wb-detail');
  if (detail) detail.addEventListener('click', onWriterDetailClick);
}

function writerFieldItem(f) {
  const selected = f.id === selectedFieldId ? ' selected' : '';
  const depCount = buildEdges(S.fields).filter(e => e.from === f.id).length;
  return `<button type="button" class="field-item${selected}" data-id="${f.id}">
    <div class="fi-top">
      <span class="fi-label">${escapeHtml(f.label)}</span>
      <span class="fi-status">${statusBadge(f)}</span>
    </div>
    <div class="fi-meta">
      <span>${TYPE_LABEL[f.type] || f.type}</span>
      ${f.rules.required ? '<span>必填</span>' : '<span>选填</span>'}
      ${depCount ? `<span>→ ${depCount} 个下游</span>` : ''}
      ${f.rules.visibleWhen ? '<span>条件显示</span>' : ''}
      ${f.rules.cross ? '<span>跨字段</span>' : ''}
    </div>
  </button>`;
}

function writerDetail(f) {
  const p = f.proposal;
  const sigCurrent = p && p.sig;
  return `
  <div class="card">
    <div class="detail-head">
      <div>
        <h2>${escapeHtml(f.label)} <span class="id-chip">${escapeHtml(f.id)}</span></h2>
        <div class="row-inline" style="margin-top:8px">
          ${statusBadge(f)}
          <span class="badge gray">${TYPE_LABEL[f.type] || f.type}</span>
          ${f.rules.required ? '<span class="badge amber">必填</span>' : '<span class="badge gray">选填</span>'}
          ${f.rules.visibleWhen ? '<span class="badge amber">条件显示</span>' : ''}
          ${f.rules.cross ? '<span class="badge amber">跨字段依赖</span>' : ''}
        </div>
      </div>
    </div>
  </div>

  ${f.conflict ? conflictBanner(f) : ''}

  <div class="card">
    <div class="card-title"><h2>① 字段信息</h2><span class="sub">字段名、用途、常见错误是生成依据；修改后请重新生成</span></div>
    <div class="meta-grid">
      <div>
        <label class="field-label" for="meta-label">字段名</label>
        <input class="input" id="meta-label" value="${escapeHtml(f.label)}" maxlength="60">
      </div>
      <div>
        <label class="field-label" for="meta-type">控件类型</label>
        <select class="select" id="meta-type">
          ${Object.entries(TYPE_LABEL).map(([v, l]) => `<option value="${v}" ${f.type === v ? 'selected' : ''}>${l}</option>`).join('')}
        </select>
      </div>
      <div class="full">
        <label class="field-label" for="meta-purpose">用途</label>
        <textarea class="textarea" id="meta-purpose" rows="2" placeholder="这个字段用来收集什么信息、在什么业务环节使用？">${escapeHtml(f.purpose)}</textarea>
      </div>
      <div class="full">
        <label class="field-label" for="meta-errors">常见错误<span class="field-hint-text">多条可用换行、顿号或分号分隔</span></label>
        <textarea class="textarea" id="meta-errors" rows="2" placeholder="例如：填写简称；字数超限；字母小写">${escapeHtml(f.commonErrors)}</textarea>
      </div>
    </div>
    <div class="action-bar">
      <button class="btn" type="button" data-act="save-meta">保存字段信息</button>
      <button class="btn btn-primary" type="button" data-act="save-meta-gen">保存并重新生成</button>
    </div>
  </div>

  ${p ? proposalCard(f, p) : `<div class="card empty-state"><div class="big">🤖</div><p>该字段还没有生成建议。</p>
    <button class="btn btn-primary" type="button" data-act="generate" style="margin-top:10px">生成帮助文案与示例</button></div>`}

  ${f.applied ? appliedCard(f) : ''}
  ${rewriteEditingId === f.id ? rewriteEditor(f) : ''}
  `;
}

function conflictBanner(f) {
  const c = f.conflict;
  return `<div class="card" style="border-color:#fecaca;background:#fff5f5">
    <div class="applied-banner conflict" style="margin:0;border:0;background:transparent;padding:0">
      <span class="ab-icon">⚠️</span>
      <div class="ab-body">
        <div class="ab-title">该字段存在待逐字段确认的冲突（${c.reasons.length} 条理由）</div>
        <div class="ab-text">规则变更沿依赖链重算后，人工版本已保留；请在「规则与依赖 → 冲突队列」中确认，或直接在此处理。</div>
        <div class="action-bar" style="margin-top:10px">
          <button class="btn btn-primary btn-sm" type="button" data-act="conflict-adopt">采纳新建议</button>
          <button class="btn btn-sm" type="button" data-act="conflict-keep">保留人工版本</button>
          <button class="btn btn-sm" type="button" data-act="rewrite">改写后保存</button>
          <button class="btn btn-link btn-sm" type="button" data-act="goto-rules">前往冲突队列 →</button>
        </div>
      </div>
    </div>
  </div>`;
}

function proposalCard(f, p) {
  const amb = (p.marks || []).filter(m => m.target === 'help' || !m.target);
  return `<div class="card">
    <div class="card-title">
      <h2>② Mock 生成建议</h2>
      <span class="badge mock">${escapeHtml(p.model || 'local-mock')}</span>
      <span class="sub">${fmtTime(p.generatedAt)} · ${p.tokens} tokens · ${p.latencyMs}ms</span>
      <span class="spacer"></span>
      <button class="btn btn-sm" type="button" data-act="generate">🔄 重新生成</button>
    </div>
    <div class="copy-text" id="proposal-help">${renderMarked(p.help, p.marks || [])}</div>
    <div class="example-box">
      <code>${escapeHtml(p.example)}</code>
      <button class="btn btn-sm" type="button" data-act="copy-proposal-example">📋 复制示例</button>
    </div>
    ${amb.length ? `<div style="margin-top:14px">
      <div class="field-label">🚩 可能引起歧义的位置（${amb.length}）<span class="field-hint-text">点击条目可定位高亮</span></div>
      <div class="ambig-list">
        ${amb.map((m, i) => `
          <div class="ambig-item kind-${escapeHtml(m.kind || 'constraint')}" data-midx="${i}">
            <div class="ai-quote">「${escapeHtml(m.quote)}」<span class="badge gray" style="margin-left:6px">${ambigKindLabel(m.kind)}</span></div>
            <div class="ai-reason">${escapeHtml(m.reason)}</div>
            <div class="ai-tip">💡 ${escapeHtml(m.suggestion)}</div>
          </div>`).join('')}
      </div>
    </div>` : '<p class="small muted" style="margin-top:12px">本次未检测到需要特别标注的歧义位置。</p>'}
    <div class="action-bar">
      <button class="btn btn-primary" type="button" data-act="adopt">✓ 采纳为字段说明</button>
      <button class="btn" type="button" data-act="rewrite">✍️ 改写</button>
      <button class="btn" type="button" data-act="copy-proposal">复制说明全文</button>
    </div>
  </div>`;
}

function ambigKindLabel(kind) {
  return { constraint: '约束口径', conditional: '条件依赖', option: '枚举选项', vague: '模糊措辞' }[kind] || '歧义';
}

function appliedCard(f) {
  const a = f.applied;
  const isManual = a.origin === 'manual';
  return `<div class="card">
    <div class="card-title">
      <h2>③ 当前生效文案</h2>
      <span class="badge ${isManual ? 'manual' : 'mock'}">${isManual ? '人工版本' : '采纳自 Mock'} · r${a.revision}</span>
      <span class="sub">更新于 ${fmtTime(a.updatedAt)}</span>
      <span class="spacer"></span>
      <button class="btn btn-sm" type="button" data-act="copy-applied">复制</button>
    </div>
    <div class="copy-text">${renderMarked(a.help, a.marks || [])}</div>
    ${a.example ? `<div class="example-box" style="background:#f1f5f9;margin-top:12px">
      <code style="color:#334155">${escapeHtml(a.example)}</code>
      <button class="btn btn-sm" type="button" data-act="copy-applied-example" style="background:#fff;color:#334155;border-color:var(--line-strong)">📋 复制示例</button>
    </div>` : ''}
    ${(f.history || []).length ? `<details class="log-detail" style="margin-top:12px">
      <summary class="small muted" style="cursor:pointer">历史版本（${f.history.length}，人工版本永久保留）</summary>
      ${f.history.slice().reverse().map(h => `<div class="log-item" style="margin-top:8px">
        <div class="log-head"><span class="badge ${h.origin === 'manual' ? 'manual' : 'mock'}">${h.origin === 'manual' ? '人工' : 'Mock'} r${h.revision}</span>
        <span class="log-time">${fmtTime(h.at)}</span>${h.note ? `<span class="small muted">${escapeHtml(h.note)}</span>` : ''}</div>
        <div class="copy-text small" style="margin-top:6px">${escapeHtml(h.help)}</div>
        ${h.example ? `<div class="mono small muted" style="margin-top:4px">示例：${escapeHtml(h.example)}</div>` : ''}
      </div>`).join('')}
    </details>` : ''}
  </div>`;
}

function rewriteEditor(f) {
  const initialHelp = f.applied ? f.applied.help : (f.proposal ? f.proposal.help : '');
  const initialExample = f.applied ? f.applied.example : (f.proposal ? f.proposal.example : '');
  return `<div class="card" style="border-color:#c7cbff">
    <div class="card-title"><h2>✍️ 改写人工版本</h2><span class="sub">保存后标记为人工版本；后续规则批量重算不会覆盖，只会生成冲突建议请你确认</span></div>
    <label class="field-label" for="rw-help">简短说明</label>
    <textarea class="textarea" id="rw-help" rows="4">${escapeHtml(initialHelp)}</textarea>
    <label class="field-label" for="rw-example" style="margin-top:12px">示例</label>
    <input class="input" id="rw-example" value="${escapeHtml(initialExample)}">
    <div class="action-bar">
      <button class="btn btn-primary" type="button" data-act="save-rewrite">保存人工版本</button>
      <button class="btn" type="button" data-act="cancel-rewrite">取消</button>
    </div>
  </div>`;
}
function onWriterDetailClick(e) {
  const amb = e.target.closest('.ambig-item');
  if (amb) {
    const midx = amb.dataset.midx;
    const mark = $(`mark.amb[data-midx="${midx}"]`, $('#wb-detail'));
    if (mark) {
      mark.classList.remove('pulse');
      void mark.offsetWidth;
      mark.classList.add('pulse');
      mark.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
    return;
  }
  const btn = e.target.closest('[data-act]');
  if (!btn) return;
  const id = selectedFieldId;
  const f = fieldById(id);
  switch (btn.dataset.act) {
    case 'save-meta': wbSaveMeta(id, false); break;
    case 'save-meta-gen': wbSaveMeta(id, true); break;
    case 'generate': wbGenerate(id); break;
    case 'adopt':
      mutation('POST', `/api/fields/${id}/adopt`, undefined, '已采纳为表单帮助文案'); break;
    case 'rewrite':
      rewriteEditingId = id; renderWriter();
      setTimeout(() => { const ta = $('#rw-help'); if (ta) { ta.focus(); ta.setSelectionRange(ta.value.length, ta.value.length); } }, 30);
      break;
    case 'cancel-rewrite': rewriteEditingId = null; renderWriter(); break;
    case 'save-rewrite': wbSaveRewrite(id); break;
    case 'copy-proposal-example': copyText(f.proposal.example, '示例'); break;
    case 'copy-proposal': copyText(f.proposal.help, '说明全文'); break;
    case 'copy-applied': copyText(f.applied.help, '说明'); break;
    case 'copy-applied-example': copyText(f.applied.example, '示例'); break;
    case 'conflict-adopt': resolveConflict(id, 'adopt'); break;
    case 'conflict-keep': resolveConflict(id, 'keep'); break;
    case 'goto-rules': ruleFieldId = id; switchTab('rules'); break;
  }
}

async function wbSaveMeta(id, andGenerate) {
  const labelEl = $('#meta-label');
  if (!labelEl) return;
  const body = {
    label: labelEl.value.trim(),
    type: $('#meta-type').value,
    purpose: $('#meta-purpose').value,
    commonErrors: $('#meta-errors').value,
  };
  if (!body.label) { toast('字段名不能为空', 'error'); return; }
  try {
    await mutation('PUT', `/api/fields/${id}`, body, '字段信息已保存');
    if (andGenerate) await mutation('POST', `/api/fields/${id}/generate`, undefined, '已按最新信息重新生成');
  } catch (_) { /* 错误已提示 */ }
}

async function wbGenerate(id) {
  try { await mutation('POST', `/api/fields/${id}/generate`, undefined, 'Mock 模型已生成最新建议'); } catch (_) {}
}

async function wbSaveRewrite(id) {
  const help = $('#rw-help') ? $('#rw-help').value.trim() : '';
  const example = $('#rw-example') ? $('#rw-example').value.trim() : '';
  if (!help) { toast('说明文案不能为空', 'error'); return; }
  rewriteEditingId = null;
  try { await mutation('PUT', `/api/fields/${id}/copy`, { help, example }, '人工版本已保存，重算时将保留'); } catch (_) {}
}

async function resolveConflict(id, decision, editPayload) {
  const body = { decision };
  if (decision === 'edit') {
    body.help = editPayload.help;
    body.example = editPayload.example;
  }
  const msg = decision === 'adopt' ? '已逐字段确认：采纳新建议'
    : decision === 'keep' ? '已逐字段确认：保留人工版本'
    : '已逐字段确认：以改写版本为准';
  try { await mutation('POST', `/api/fields/${id}/conflict/resolve`, body, msg); } catch (_) {}
}

async function wbGenerateMissing() {
  const missing = S.fields.filter(f => !f.proposal);
  if (!missing.length) { toast('所有字段都已有生成建议', 'info'); return; }
  toast(`开始为 ${missing.length} 个字段调用本地 Mock 模型…`, 'info', 2000);
  try {
    for (const f of missing) await api('POST', `/api/fields/${f.id}/generate`);
    await loadState(); renderAll();
    toast(`已补全 ${missing.length} 个字段的建议`, 'success');
  } catch (e) { toast(e.message, 'error'); }
}

function closeModal() { $('#modal-root').innerHTML = ''; }

document.addEventListener('keydown', e => { if (e.key === 'Escape') closeModal(); });

function openNewFieldModal() {
  $('#modal-root').innerHTML = `
  <div class="modal-mask" id="modal-mask">
    <div class="modal" role="dialog" aria-modal="true" aria-label="新增字段">
      <h3>新增字段并生成帮助文案</h3>
      <div class="form-grid">
        <div class="full">
          <label class="field-label" for="nf-label">字段名 <span class="req">*</span></label>
          <input class="input" id="nf-label" placeholder="例如：发票备注、推荐人">
        </div>
        <div class="full">
          <label class="field-label" for="nf-purpose">用途</label>
          <textarea class="textarea" id="nf-purpose" rows="2" placeholder="这个字段收集什么信息、用在哪个环节？"></textarea>
        </div>
        <div class="full">
          <label class="field-label" for="nf-errors">常见错误</label>
          <textarea class="textarea" id="nf-errors" rows="2" placeholder="多个常见错误可用换行、顿号或分号分隔"></textarea>
        </div>
        <div>
          <label class="field-label" for="nf-type">控件类型</label>
          <select class="select" id="nf-type">${Object.entries(TYPE_LABEL).map(([v, l]) => `<option value="${v}">${l}</option>`).join('')}</select>
        </div>
        <div>
          <label class="field-label" for="nf-maxlen">最大长度（可选）</label>
          <input class="input" id="nf-maxlen" type="number" min="1" placeholder="如 50">
        </div>
      </div>
      <div class="modal-actions">
        <button class="btn" type="button" id="nf-cancel">取消</button>
        <button class="btn btn-primary" type="button" id="nf-submit">提交并生成</button>
      </div>
    </div>
  </div>`;
  $('#nf-cancel').addEventListener('click', closeModal);
  $('#modal-mask').addEventListener('click', e => { if (e.target.id === 'modal-mask') closeModal(); });
  $('#nf-submit').addEventListener('click', submitNewField);
  setTimeout(() => $('#nf-label') && $('#nf-label').focus(), 40);
}

async function submitNewField() {
  const label = $('#nf-label').value.trim();
  if (!label) { toast('请填写字段名', 'error'); return; }
  const maxLen = parseInt($('#nf-maxlen').value, 10);
  const body = {
    label,
    purpose: $('#nf-purpose').value,
    commonErrors: $('#nf-errors').value,
    type: $('#nf-type').value,
    rules: { required: false, ...(maxLen > 0 ? { maxLength: maxLen } : {}) },
    generate: true,
  };
  try {
    const resp = await api('POST', '/api/fields', body);
    S = resp.state;
    updateConflictBadges();
    const created = S.fields.find(f => f.label === label);
    if (created) selectedFieldId = created.id;
    rewriteEditingId = null;
    closeModal();
    switchTab('writer');
    renderAll();
    toast('字段已创建，Mock 建议与歧义标注已生成', 'success');
  } catch (e) { toast(e.message, 'error', 5200); }
}
/* ---------------- 规则与依赖页 ---------------- */

let lastResult = null;
let conflictEditId = null;

function buildEdges(fields) {
  const byId = {};
  fields.forEach(f => { byId[f.id] = f; });
  const edges = [];
  const seen = new Set();
  const add = (from, to, via, reason) => {
    if (!from || !to || from === to || !byId[from]) return;
    const key = from + '->' + to + '|' + via;
    if (seen.has(key)) return;
    seen.add(key);
    edges.push({ from, to, via, reason });
  };
  for (const f of fields) {
    const r = f.rules || {};
    if (r.visibleWhen) {
      for (const c of r.visibleWhen.conditions || []) {
        add(c.field, f.id, 'visibility', `「${f.label}」的条件显示引用「${byId[c.field] ? byId[c.field].label : c.field}」`);
      }
    }
    if (r.cross) add(r.cross.field, f.id, 'cross', `「${f.label}」与「${byId[r.cross.field] ? byId[r.cross.field].label : r.cross.field}」存在跨字段校验`);
    for (const d of r.dependsOn || []) add(d, f.id, 'explicit', `「${f.label}」显式依赖「${byId[d] ? byId[d].label : d}」`);
  }
  return edges;
}

function renderRules() {
  const panel = $('#panel-rules');
  if (!S) return;
  if (!ruleFieldId || !fieldById(ruleFieldId)) ruleFieldId = S.fields[0]?.id || null;
  panel.innerHTML = `
    <div class="page-head">
      <div>
        <h2>🔗 字段规则与依赖传播</h2>
        <p>修改字段规则后，系统沿<strong>条件显示 / 跨字段 / 显式依赖</strong>构成的依赖链找出受影响文案并批量重算；
           Mock 来源自动更新，<strong>人工版本保留并逐字段确认冲突</strong>。</p>
      </div>
    </div>
    <div style="display:grid;grid-template-columns:minmax(380px,470px) minmax(0,1fr);gap:18px;align-items:start" id="rules-grid">
      <div class="card" id="rule-editor-card">
        <div class="card-title"><h2>字段规则编辑</h2></div>
        <div class="alert-box" id="rule-alert"></div>
        <label class="field-label" for="rule-field-select">选择字段</label>
        <select class="select" id="rule-field-select">
          ${S.fields.map(f => `<option value="${f.id}" ${f.id === ruleFieldId ? 'selected' : ''}>${escapeHtml(f.label)}（${escapeHtml(f.id)}）</option>`).join('')}
        </select>
        <div id="rule-editor-wrap" style="margin-top:14px"></div>
      </div>
      <div>
        <div class="card" id="graph-card">
          <div class="card-title"><h2>依赖关系图</h2><span class="sub">箭头方向：规则变更传播方向；点击节点编辑该字段</span></div>
          <div class="graph-wrap" id="graph-wrap"></div>
        </div>
        <div class="card" id="impact-card">
          <div class="card-title"><h2>影响分析与批量重算</h2></div>
          <div id="impact-inner"></div>
        </div>
      </div>
    </div>
    <div id="conflict-wrap" style="margin-top:18px"></div>`;

  $('#rule-field-select').addEventListener('change', e => { ruleFieldId = e.target.value; renderRuleEditor(); renderGraph(); });
  $('#rule-editor-wrap').addEventListener('click', onRuleEditorClick);
  $('#graph-wrap').addEventListener('click', onGraphClick);
  $('#impact-inner').addEventListener('click', onImpactClick);
  $('#conflict-wrap').addEventListener('click', onConflictQueueClick);
  renderRuleEditor();
  renderGraph();
  renderImpact();
  renderConflictQueue();
}

function ruleEditorHTML(f) {
  const r = f.rules || {};
  const optSection = (f.type === 'select' || f.type === 'radio') ? `
    <div class="rule-section">
      <h4>选项（${f.type === 'radio' ? '单选' : '下拉'}）</h4>
      <div id="r-options">
        ${(r.options || []).map(o => optionRow(o.value, o.label)).join('')}
      </div>
      <button class="btn btn-sm" type="button" data-rule-act="add-option">＋ 添加选项</button>
    </div>` : '';
  const conds = (r.visibleWhen && r.visibleWhen.conditions) ? r.visibleWhen.conditions : [];
  const crossType = r.cross ? r.cross.type : 'none';
  const depSet = new Set(r.dependsOn || []);
  const fieldOptions = (selected) => S.fields.map(x =>
    `<option value="${x.id}" ${x.id === selected ? 'selected' : ''}>${escapeHtml(x.label)}</option>`).join('');
  return `
    <div class="rule-section">
      <h4>基础约束</h4>
      <label class="check-row"><input type="checkbox" id="r-required" ${r.required ? 'checked' : ''}> 必填（条件字段在显示后必填）</label>
      <div class="form-grid" style="margin-top:10px">
        <div><label class="field-label" for="r-minlen">最小长度（字符）</label><input class="input" id="r-minlen" type="number" min="0" value="${r.minLength || ''}"></div>
        <div><label class="field-label" for="r-maxlen">最大长度（字符）</label><input class="input" id="r-maxlen" type="number" min="0" value="${r.maxLength || ''}"></div>
        <div class="full"><label class="field-label" for="r-pattern">校验正则（Go RE2）</label><input class="input mono" id="r-pattern" value="${escapeHtml(r.pattern || '')}" placeholder="如 ^1[3-9]\\d{9}$"></div>
        <div class="full"><label class="field-label" for="r-pattern-hint">格式的人话说明</label><input class="input" id="r-pattern-hint" value="${escapeHtml(r.patternHint || '')}" placeholder="如 11 位大陆手机号"></div>
        ${f.type === 'number' ? `
        <div><label class="field-label" for="r-min">数值下限</label><input class="input" id="r-min" type="number" step="any" value="${r.min == null ? '' : r.min}"></div>
        <div><label class="field-label" for="r-max">数值上限</label><input class="input" id="r-max" type="number" step="any" value="${r.max == null ? '' : r.max}"></div>` : ''}
      </div>
    </div>
    ${optSection}
    <div class="rule-section">
      <h4>条件显示（依赖上游字段取值）</h4>
      <div class="row-inline" style="margin-bottom:8px">
        <span class="small muted">条件组合：</span>
        <select class="select" id="r-vis-mode" style="width:auto">
          <option value="all" ${(!r.visibleWhen || r.visibleWhen.mode === 'all') ? 'selected' : ''}>全部满足（且）</option>
          <option value="any" ${r.visibleWhen && r.visibleWhen.mode === 'any' ? 'selected' : ''}>任一满足（或）</option>
        </select>
      </div>
      <div id="r-conds">
        ${conds.length ? conds.map(c => conditionRow(c)).join('') : conditionRow({ field: S.fields.find(x => x.id !== f.id)?.id || '', op: 'eq', value: '' })}
      </div>
      <button class="btn btn-sm" type="button" data-rule-act="add-cond">＋ 添加条件</button>
    </div>
    <div class="rule-section">
      <h4>跨字段校验</h4>
      <div class="form-grid">
        <div><label class="field-label" for="r-cross-type">比较类型</label>
          <select class="select" id="r-cross-type">
            ${Object.entries(CROSS_LABEL).map(([v, l]) => `<option value="${v}" ${crossType === v ? 'selected' : ''}>${l}</option>`).join('')}
          </select></div>
        <div><label class="field-label" for="r-cross-field">关联字段</label>
          <select class="select" id="r-cross-field">${fieldOptions(r.cross ? r.cross.field : '')}</select></div>
      </div>
    </div>
    <div class="rule-section">
      <h4>显式依赖（仅用于传播重算）</h4>
      <div class="dep-checks">
        ${S.fields.filter(x => x.id !== f.id).map(x => `<label class="check-row"><input type="checkbox" class="r-dep" value="${x.id}" ${depSet.has(x.id) ? 'checked' : ''}>${escapeHtml(x.label)}</label>`).join('')}
      </div>
    </div>
    <div class="action-bar">
      <button class="btn btn-primary" type="button" data-rule-act="save-analyze">💾 保存规则并分析影响</button>
      <button class="btn" type="button" data-rule-act="analyze">仅分析当前已保存规则</button>
    </div>`;
}

function optionRow(value, label) {
  return `<div class="opt-row">
    <input class="input" data-opt="value" value="${escapeHtml(value)}" placeholder="选项值（如 special）">
    <input class="input" data-opt="label" value="${escapeHtml(label)}" placeholder="选项文案（如 增值税专用发票）">
    <button class="btn btn-sm btn-danger" type="button" data-rule-remove="opt">删除</button>
  </div>`;
}

function conditionRow(c) {
  const fieldOpts = S.fields.map(x => `<option value="${x.id}" ${x.id === c.field ? 'selected' : ''}>${escapeHtml(x.label)}</option>`).join('');
  const opOpts = Object.entries(OP_LABEL).map(([v, l]) => `<option value="${v}" ${c.op === v ? 'selected' : ''}>${l}</option>`).join('');
  return `<div class="cond-row">
    <select class="select" data-cond="field">${fieldOpts}</select>
    <select class="select" data-cond="op">${opOpts}</select>
    <input class="input" data-cond="value" value="${escapeHtml(c.value || '')}" placeholder="比较值（eq/in 时填写，in 用 | 分隔）">
    <button class="btn btn-sm btn-danger" type="button" data-rule-remove="cond">删除</button>
  </div>`;
}

function renderRuleEditor() {
  const wrap = $('#rule-editor-wrap');
  if (!wrap) return;
  const f = fieldById(ruleFieldId);
  wrap.innerHTML = f ? ruleEditorHTML(f) : '<div class="empty-state">请选择字段</div>';
}

function onRuleEditorClick(e) {
  const removeOpt = e.target.closest('[data-rule-remove="opt"]');
  const removeCond = e.target.closest('[data-rule-remove="cond"]');
  const actBtn = e.target.closest('[data-rule-act]');
  if (removeOpt) { removeOpt.closest('.opt-row').remove(); return; }
  if (removeCond) { removeCond.closest('.cond-row').remove(); return; }
  if (!actBtn) return;
  const act = actBtn.dataset.ruleAct;
  if (act === 'add-option') {
    $('#r-options').insertAdjacentHTML('beforeend', optionRow('', ''));
  } else if (act === 'add-cond') {
    $('#r-conds').insertAdjacentHTML('beforeend', conditionRow({ field: S.fields[0]?.id || '', op: 'eq', value: '' }));
  } else if (act === 'save-analyze') {
    saveRulesAndAnalyze();
  } else if (act === 'analyze') {
    analyzeCurrentImpact();
  }
}

function intInput(id) {
  const el = $('#' + id);
  if (!el || el.value.trim() === '') return 0;
  const n = parseInt(el.value, 10);
  return isNaN(n) ? 0 : n;
}

function floatInput(id) {
  const el = $('#' + id);
  if (!el || el.value.trim() === '') return null;
  const n = Number(el.value);
  return isNaN(n) ? null : n;
}

function collectRulesFromForm() {
  const rules = {
    required: $('#r-required').checked,
    minLength: intInput('r-minlen'),
    maxLength: intInput('r-maxlen'),
    pattern: $('#r-pattern').value.trim(),
    patternHint: $('#r-pattern-hint').value.trim(),
  };
  const min = floatInput('r-min');
  const max = floatInput('r-max');
  if (min != null) rules.min = min;
  if (max != null) rules.max = max;
  const optRows = $$('#r-options .opt-row');
  if (optRows.length) {
    rules.options = optRows.map(row => ({
      value: row.querySelector('[data-opt="value"]').value.trim(),
      label: row.querySelector('[data-opt="label"]').value.trim(),
    }));
  }
  const condRows = $$('#r-conds .cond-row');
  if (condRows.length) {
    rules.visibleWhen = {
      mode: $('#r-vis-mode').value,
      conditions: condRows.map(row => ({
        field: row.querySelector('[data-cond="field"]').value,
        op: row.querySelector('[data-cond="op"]').value,
        value: row.querySelector('[data-cond="value"]').value.trim(),
      })),
    };
  }
  const crossType = $('#r-cross-type').value;
  if (crossType !== 'none') {
    rules.cross = { type: crossType, field: $('#r-cross-field').value };
  }
  const deps = $$('.r-dep:checked').map(c => c.value);
  if (deps.length) rules.dependsOn = deps;
  return rules;
}

function showRuleAlert(msg) {
  const el = $('#rule-alert');
  if (!el) return;
  el.className = 'alert-box error';
  el.textContent = '⚠ ' + msg;
}

async function saveRulesAndAnalyze() {
  const alertEl = $('#rule-alert');
  alertEl.className = 'alert-box';
  alertEl.textContent = '';
  const rules = collectRulesFromForm();
  try {
    const resp = await mutation('PUT', `/api/fields/${ruleFieldId}/rules`, { rules }, null);
    lastImpact = resp.impact;
    lastChangedId = ruleFieldId;
    lastResult = null;
    renderGraph();
    renderImpact();
    toast(`规则已保存：影响 ${resp.impact.affected.length} 个字段（含自身），可批量重算`, 'success', 4200);
  } catch (e) {
    showRuleAlert(e.message);
  }
}

async function analyzeCurrentImpact() {
  try {
    const report = await api('POST', '/api/impact', { fieldId: ruleFieldId });
    lastImpact = report;
    lastChangedId = ruleFieldId;
    lastResult = null;
    renderGraph();
    renderImpact();
    toast(`影响分析完成：${report.affected.length} 个字段在传播链上`, 'info');
  } catch (e) { toast(e.message, 'error'); }
}
function truncate(s, n) {
  const chars = Array.from(String(s || ''));
  return chars.length > n ? chars.slice(0, n - 1).join('') + '…' : chars.join('');
}

function renderGraph() {
  const wrap = $('#graph-wrap');
  if (!wrap || !S) return;
  const fields = S.fields;
  const edges = buildEdges(fields);
  const byId = {};
  fields.forEach(f => { byId[f.id] = f; });
  const incoming = {};
  edges.forEach(e => { (incoming[e.to] = incoming[e.to] || []).push(e.from); });
  const depthMemo = {};
  const depthOf = (id, visiting = new Set()) => {
    if (depthMemo[id] != null) return depthMemo[id];
    const preds = incoming[id] || [];
    if (!preds.length) return (depthMemo[id] = 0);
    if (visiting.has(id)) return 0;
    visiting.add(id);
    let d = 0;
    for (const p of preds) d = Math.max(d, depthOf(p, visiting) + 1);
    visiting.delete(id);
    depthMemo[id] = d;
    return d;
  };
  fields.forEach(f => depthOf(f.id));
  const columns = {};
  fields.forEach(f => { const d = depthMemo[f.id] || 0; (columns[d] = columns[d] || []).push(f); });
  Object.values(columns).forEach(col => col.sort((a, b) => a.order - b.order));
  const nodeW = 172, nodeH = 50, colGap = 56, rowGap = 18, padX = 18, padY = 14;
  const maxDepth = Math.max(0, ...Object.keys(columns).map(Number));
  const maxCol = Math.max(...Object.values(columns).map(c => c.length));
  const width = padX * 2 + maxDepth * (nodeW + colGap) + nodeW;
  const height = padY * 2 + maxCol * (nodeH + rowGap) - rowGap;
  const pos = {};
  for (const [dStr, col] of Object.entries(columns)) {
    const d = Number(dStr);
    col.forEach((f, i) => { pos[f.id] = { x: padX + d * (nodeW + colGap), y: padY + i * (nodeH + rowGap) }; });
  }
  const affectedSet = new Set(lastImpact ? lastImpact.affected.map(n => n.fieldId) : []);
  const edgeHTML = edges.map(e => {
    const a = pos[e.from], b = pos[e.to];
    if (!a || !b) return '';
    const sx = a.x + nodeW, sy = a.y + nodeH / 2;
    const tx = b.x, ty = b.y + nodeH / 2;
    const dx = Math.max(46, (tx - sx) / 2);
    const hl = lastImpact && affectedSet.has(e.from) && affectedSet.has(e.to);
    return `<path class="graph-edge${hl ? ' hl' : ''}" d="M ${sx} ${sy} C ${sx + dx} ${sy}, ${tx - dx} ${ty}, ${tx} ${ty}"
      marker-end="url(#${hl ? 'arrow-hl' : 'arrow-gray'})"><title>${escapeHtml(e.reason)}</title></path>`;
  }).join('');
  const nodeHTML = fields.map(f => {
    const p = pos[f.id];
    if (!p) return '';
    const cls = ['graph-node'];
    if (lastChangedId === f.id) cls.push('changed');
    else if (affectedSet.has(f.id)) cls.push('affected');
    return `<g class="${cls.join(' ')}" transform="translate(${p.x},${p.y})" data-node="${f.id}">
      <title>${escapeHtml(f.label)}（${f.id}）${f.rules.visibleWhen ? ' · 条件显示' : ''}${f.rules.cross ? ' · 跨字段' : ''}</title>
      <rect width="${nodeW}" height="${nodeH}" rx="11"></rect>
      <text x="13" y="22">${escapeHtml(truncate(f.label, 11))}</text>
      <text class="gn-sub" x="13" y="39">${escapeHtml(TYPE_LABEL[f.type] || f.type)}${f.conflict ? ' · ⚠冲突' : f.applied && f.applied.origin === 'manual' ? ' · 人工' : ''}</text>
    </g>`;
  }).join('');
  wrap.innerHTML = `<svg class="graph-svg" viewBox="0 0 ${width} ${height}" role="img" aria-label="字段依赖关系图">
    <defs>
      <marker id="arrow-gray" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M 0 0 L 10 5 L 0 10 z" fill="#b6bdd6"></path>
      </marker>
      <marker id="arrow-hl" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M 0 0 L 10 5 L 0 10 z" fill="#f59e0b"></path>
      </marker>
    </defs>
    ${edgeHTML}${nodeHTML}
  </svg>`;
}

function onGraphClick(e) {
  const node = e.target.closest('.graph-node');
  if (!node) return;
  ruleFieldId = node.dataset.node;
  const sel = $('#rule-field-select');
  if (sel) sel.value = ruleFieldId;
  renderRuleEditor();
  renderGraph();
}

function chainPathHTML(ids, rootId) {
  return `<div class="chain-path">${ids.map((id, i) => {
    const f = fieldById(id);
    const label = f ? f.label : id;
    const cls = i === 0 && id === rootId ? 'node root' : 'node';
    return `${i > 0 ? '<span class="arrow">→</span>' : ''}<span class="${cls}">${escapeHtml(label)}</span>`;
  }).join('')}</div>`;
}

function renderImpact() {
  const inner = $('#impact-inner');
  if (!inner) return;
  if (!lastImpact) {
    inner.innerHTML = `<div class="empty-state"><div class="big">🧭</div>
      <p>在左侧编辑并保存字段规则后，这里会列出受影响字段与<strong>依赖链传播路径</strong>，随后可一键批量重算。</p></div>`;
    return;
  }
  const nodes = lastImpact.affected || [];
  const autoN = lastResult ? (lastResult.autoUpdated || []).length : 0;
  const conflictN = lastResult ? (lastResult.conflicts || []).length : 0;
  inner.innerHTML = `
    <div class="row-inline" style="margin-bottom:10px">
      <span class="badge conflict">源头：${escapeHtml(lastImpact.changedLabel)}</span>
      <span class="badge">受影响 ${nodes.length} 个字段（含自身）</span>
      ${lastResult ? `<span class="badge mock">自动更新 ${autoN}</span><span class="badge conflict">待确认冲突 ${conflictN}</span>` : ''}
      <span class="spacer" style="flex:1"></span>
      <button class="btn btn-primary btn-sm" type="button" data-impact-act="recompute">⚡ 批量重算受影响文案</button>
    </div>
    <div class="impact-summary">
      ${nodes.map(n => `
        <div class="impact-node">
          <span class="depth ${n.depth === 0 ? 'd0' : ''}">${n.depth === 0 ? '变更源头' : '第 ' + n.depth + ' 层'}</span>
          <strong>${escapeHtml(n.label)}</strong>
          <span class="mono muted small">${escapeHtml(n.fieldId)}</span>
          ${chainPathHTML(n.path, lastImpact.changedFieldId)}
          ${(n.via || []).length ? `<div class="via">🔗 ${n.via.map(escapeHtml).join('；')}</div>` : ''}
        </div>`).join('')}
    </div>
    ${lastResult ? `<p class="small muted" style="margin-top:10px">重算覆盖 ${lastResult.regenerated.length} 个字段：
      Mock 来源文案已按新规则自动更新并归档旧版；人工版本保持不动，冲突已进入下方队列逐字段确认。</p>` : ''}`;
}

function onImpactClick(e) {
  const btn = e.target.closest('[data-impact-act="recompute"]');
  if (btn) recomputeAndRender();
}

async function recomputeAndRender() {
  if (!lastChangedId) { toast('请先保存或分析一条字段规则', 'warn'); return; }
  try {
    const resp = await mutation('POST', '/api/recompute', { changedFieldId: lastChangedId }, null);
    lastResult = resp.result;
    renderImpact();
    renderConflictQueue();
    const r = resp.result;
    const cN = (r.conflicts || []).length;
    toast(`批量重算完成：重算 ${(r.regenerated || []).length}，自动更新 ${(r.autoUpdated || []).length}，待确认冲突 ${cN}`,
      cN ? 'warn' : 'success', 5200);
  } catch (_) {}
}
function renderConflictQueue() {
  const wrap = $('#conflict-wrap');
  if (!wrap || !S) return;
  const conflicts = S.fields.filter(f => f.conflict);
  if (!conflicts.length) {
    wrap.innerHTML = `<div class="card">
      <div class="card-title"><h2>⚖️ 冲突确认队列</h2><span class="sub">逐字段确认，不提供批量覆盖</span></div>
      <div class="empty-state"><div class="big">✅</div><p>暂无待确认冲突。</p>
      <p class="small">规则变更触发依赖链重算时，人工版本会原样保留；若新建议与人工文案/新规则存在冲突，会在这里逐字段列出新旧对比。</p></div></div>`;
    return;
  }
  wrap.innerHTML = `<div class="card" style="border-left:4px solid var(--red)">
    <div class="card-title"><h2>⚖️ 冲突确认队列</h2>
      <span class="badge conflict">${conflicts.length} 个字段待逐字段确认</span>
      <span class="sub">每个字段可独立「采纳新建议 / 保留人工版本 / 改写」</span></div></div>`
    + conflicts.map(conflictCard).join('');
}

function conflictCard(f) {
  const c = f.conflict;
  const editing = conflictEditId === f.id;
  return `<div class="conflict-card" data-conflict="${f.id}">
    <div class="conflict-head">
      <h3 style="font-size:16px">${escapeHtml(f.label)}</h3>
      <span class="id-chip mono">${escapeHtml(f.id)}</span>
      <span class="badge conflict">待确认</span>
      <span class="log-time" style="margin-left:auto">${fmtTime(c.createdAt)}</span>
    </div>
    ${chainPathHTML(c.chain || [f.id], c.chain && c.chain[0])}
    <ul class="reason-list">${(c.reasons || []).map(r => `<li>${escapeHtml(r)}</li>`).join('')}</ul>
    <div class="compare-grid">
      <div class="compare-col old">
        <h4>✍️ 保留的人工版本</h4>
        <div class="copy-text">${escapeHtml(c.oldHelp)}</div>
        ${c.oldExample ? `<div class="ex">示例：${escapeHtml(c.oldExample)}</div>` : ''}
      </div>
      <div class="compare-col new">
        <h4>🤖 基于新规则的建议（${escapeHtml(c.newProposal.model || 'mock')}）</h4>
        <div class="copy-text">${renderMarked(c.newProposal.help, c.newProposal.marks || [])}</div>
        ${c.newProposal.example ? `<div class="ex">示例：${escapeHtml(c.newProposal.example)}</div>` : ''}
      </div>
    </div>
    ${editing ? `
      <label class="field-label" for="ce-help-${f.id}">改写说明</label>
      <textarea class="textarea" id="ce-help-${f.id}" rows="3">${escapeHtml(c.oldHelp)}</textarea>
      <label class="field-label" for="ce-example-${f.id}" style="margin-top:8px">示例</label>
      <input class="input" id="ce-example-${f.id}" value="${escapeHtml(c.oldExample || '')}">
      <div class="conflict-actions" style="margin-top:12px">
        <button class="btn btn-primary btn-sm" type="button" data-cact="save-edit" data-id="${f.id}">保存改写并确认</button>
        <button class="btn btn-sm" type="button" data-cact="cancel-edit" data-id="${f.id}">取消</button>
      </div>` : `
      <div class="conflict-actions">
        <button class="btn btn-primary" type="button" data-cact="adopt" data-id="${f.id}">✓ 采纳新建议</button>
        <button class="btn" type="button" data-cact="keep" data-id="${f.id}">保留人工版本</button>
        <button class="btn" type="button" data-cact="edit" data-id="${f.id}">✍️ 改写后确认</button>
      </div>`}
  </div>`;
}

async function onConflictQueueClick(e) {
  const btn = e.target.closest('[data-cact]');
  if (!btn) return;
  const id = btn.dataset.id;
  const act = btn.dataset.cact;
  if (act === 'edit') { conflictEditId = id; renderConflictQueue(); const ta = $(`#ce-help-${id}`); if (ta) ta.focus(); return; }
  if (act === 'cancel-edit') { conflictEditId = null; renderConflictQueue(); return; }
  conflictEditId = null;
  if (act === 'save-edit') {
    const help = $(`#ce-help-${id}`).value.trim();
    const example = $(`#ce-example-${id}`).value.trim();
    if (!help) { toast('说明文案不能为空', 'error'); return; }
    await resolveConflict(id, 'edit', { help, example });
    return;
  }
  await resolveConflict(id, act);
}

/* ---------------- 运行记录页 ---------------- */

const EVENT_LABEL = {
  'field-created': '新增字段', 'field-meta-updated': '更新字段信息',
  'rules-updated': '规则变更', 'copy-generated': '生成文案',
  'copy-adopted': '采纳建议', 'copy-manual-saved': '人工改写',
  'copy-auto-updated': '链上自动更新', 'batch-recomputed': '批量重算',
  'conflict-pending': '冲突待确认', 'conflict-resolved': '冲突已确认',
  'workspace-seeded': '初始化工作区',
};

function eventLabel(t) { return EVENT_LABEL[t] || t; }

function eventTargetLabel(id) {
  const f = fieldById(id);
  return f ? f.label : id;
}

function renderLogsEvents() {
  const panel = $('#panel-logs');
  if (!panel || !S) return;
  if (!panel.dataset.ready) {
    panel.innerHTML = `
      <div class="page-head">
        <div><h2>📜 运行记录</h2>
        <p>审计时间线记录字段、规则、文案与冲突的全部动作；本地 Mock 模型的每次 Prompt/输出/ token 记录追加到 <code>data/model-calls.jsonl</code>。</p></div>
        <button class="btn" id="logs-reload" type="button">刷新模型日志</button>
      </div>
      <div class="card">
        <div class="card-title"><h2>审计事件</h2><span class="sub" id="events-count"></span></div>
        <div id="events-list"></div>
      </div>
      <div class="card">
        <div class="card-title"><h2>Mock 模型调用</h2><span class="sub">模型：local-mock-copy-v1（确定性模板，可替换为真实客户端）</span></div>
        <div id="model-logs-list"><div class="empty-state">加载中…</div></div>
      </div>`;
    $('#logs-reload').addEventListener('click', loadModelLogs);
    panel.dataset.ready = '1';
  }
  const events = (S.events || []).slice().reverse();
  const countEl = $('#events-count');
  if (countEl) countEl.textContent = `共 ${S.events.length} 条（最新在前，最多保留 500 条）`;
  $('#events-list').innerHTML = events.map(ev => `
    <div class="log-item">
      <div class="log-head">
        <span class="event-type t-${escapeHtml(ev.type)}">${escapeHtml(eventLabel(ev.type))}</span>
        <span class="log-time">${fmtTime(ev.at)}</span>
        ${ev.target ? `<span class="badge gray">${escapeHtml(eventTargetLabel(ev.target))}</span>` : ''}
      </div>
      <div style="margin-top:6px;font-size:13.5px">${escapeHtml(ev.summary)}</div>
      ${ev.detail ? `<details class="log-detail"><summary class="small muted" style="cursor:pointer">详情 JSON</summary>
        <pre>${escapeHtml(JSON.stringify(ev.detail, null, 2))}</pre></details>` : ''}
    </div>`).join('') || '<div class="empty-state">暂无事件</div>';
  renderModelLogs();
}

async function loadModelLogs() {
  try {
    const resp = await api('GET', '/api/logs/model?order=desc');
    modelLogs = resp.calls || [];
    renderModelLogs();
  } catch (e) { toast(e.message, 'error'); }
}

function renderModelLogs() {
  const box = $('#model-logs-list');
  if (!box) return;
  if (!modelLogs) { box.innerHTML = '<div class="empty-state">切换到本页时自动加载。</div>'; return; }
  if (!modelLogs.length) { box.innerHTML = '<div class="empty-state">暂无模型调用记录。</div>'; return; }
  const shown = modelLogs.slice(0, 60);
  box.innerHTML = `<p class="small muted" style="margin:0 0 10px">共 ${modelLogs.length} 次调用，展示最新 ${shown.length} 条。</p>` + shown.map(c => `
    <div class="log-item">
      <div class="log-head">
        <span class="badge mock">${escapeHtml(c.model)}</span>
        <strong>${escapeHtml(c.fieldLabel || c.fieldId)}</strong>
        <span class="log-time">${fmtTime(c.at)}</span>
        <span class="badge gray">${c.tokens} tokens</span>
        <span class="badge gray">${c.latencyMs}ms</span>
      </div>
      <details class="log-detail"><summary class="small muted" style="cursor:pointer">查看 Prompt 与 Mock 输出</summary>
        <pre>${escapeHtml(c.prompt)}\n\n—— OUTPUT ——\n${escapeHtml(c.output)}</pre></details>
    </div>`).join('');
}
