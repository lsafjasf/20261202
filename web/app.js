/* Meeting Agenda Studio — native HTML/JS frontend (no build, no dependencies). */
'use strict';

/* ---------------- DOM / formatting helpers ---------------- */

const $ = (sel, root = document) => root.querySelector(sel);

function uid(prefix) {
  return prefix + '_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
}

function esc(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function pad2(n) { return String(n).padStart(2, '0'); }

function toLocalInput(d) {
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

function nextHourLocal() {
  const d = new Date();
  d.setMinutes(0, 0, 0);
  d.setHours(d.getHours() + 1);
  return toLocalInput(d);
}

// Parses "2026-12-02T10:00" / "10:00" as local time.
function parseLocal(raw) {
  if (!raw) return null;
  const m = /^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})/.exec(raw);
  if (m) return new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], 0, 0);
  const hm = /^(\d{2}):(\d{2})$/.exec(raw);
  if (hm) {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth(), now.getDate(), +hm[1], +hm[2], 0, 0);
  }
  const d = new Date(raw);
  return isNaN(d) ? null : d;
}

function hm(d) { return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`; }

function formatStartFull(raw) {
  const d = parseLocal(raw);
  if (!d) return raw || '';
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日 ${hm(d)}`;
}

class ApiError extends Error {
  constructor(message, status, code) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    method: options.method || 'GET',
    headers: { 'Content-Type': 'application/json' },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  let data = null;
  try { data = await res.json(); } catch (_) { /* non-JSON error */ }
  if (!res.ok) {
    const message = data && data.error && data.error.message
      ? data.error.message
      : `请求失败（HTTP ${res.status}）`;
    throw new ApiError(message, res.status, data && data.error && data.error.code);
  }
  return data;
}

function toast(message, type = 'info', options = {}) {
  const container = $('#toastContainer');
  const el = document.createElement('div');
  el.className = `toast ${type}`;
  const text = document.createElement('span');
  text.textContent = message;
  el.appendChild(text);
  let timer;
  const dismiss = () => {
    clearTimeout(timer);
    el.classList.add('leaving');
    setTimeout(() => el.remove(), 260);
  };
  if (options.actionLabel) {
    const action = document.createElement('button');
    action.type = 'button';
    action.className = 'toast-action';
    action.textContent = options.actionLabel;
    action.addEventListener('click', () => { options.onAction && options.onAction(); dismiss(); });
    el.appendChild(action);
  }
  container.appendChild(el);
  timer = setTimeout(dismiss, options.timeout || 3400);
  return dismiss;
}

async function copyText(text) {
  try {
    if (navigator.clipboard && window.isSecureContext !== false) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (_) { /* fall through to legacy path */ }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (_) { ok = false; }
  ta.remove();
  return ok;
}

/* ---------------- Application state ---------------- */

const state = {
  meta: null,
  form: {
    goalId: 'decision',
    startAt: nextHourLocal(),
    title: '',
    attendees: [
      { id: uid('att'), name: '张伟' },
      { id: uid('att'), name: '李娜' },
      { id: uid('att'), name: '王强' },
    ],
    materials: [
      { id: uid('mat'), title: '新版方案对比（A/B）', kind: 'doc', pages: 12 },
      { id: uid('mat'), title: '核心指标数据周报', kind: 'sheet', pages: 8 },
    ],
  },
  agenda: null,
  savedId: null,
  saveStatus: 'none', // none | new | dirty | saved | loaded
  recalcTimer: null,
  recalcSeq: 0,
  saveFault: false,
};

const KIND_LABELS = {
  opening: '开场',
  material: '资料讨论',
  closing: '收尾决策',
  extra: '专题讨论',
  custom: '自定义',
};

/* ---------------- Config panel ---------------- */

function goalById(id) {
  return (state.meta && state.meta.goals.find((g) => g.id === id)) || null;
}

function materialKindLabel(id) {
  const k = state.meta && state.meta.materialKinds.find((x) => x.id === id);
  return k ? k.label : id;
}

function renderGoalOptions() {
  const select = $('#goalSelect');
  if (!state.meta) return;
  select.innerHTML = state.meta.goals
    .map((g) => `<option value="${esc(g.id)}">${esc(g.label)}（目标 ${g.plannedMin} 分钟）</option>`)
    .join('');
  if (!goalById(state.form.goalId)) state.form.goalId = state.meta.goals[0].id;
  select.value = state.form.goalId;
  renderGoalHint();
}

function renderGoalHint() {
  const g = goalById(state.form.goalId);
  $('#goalHint').textContent = g ? `${g.description}；建议总时长 ${g.plannedMin} 分钟。` : '';
}

function renderAttendees() {
  const box = $('#attendeeList');
  box.innerHTML = state.form.attendees.map((a) => `
    <div class="dyn-row" data-att-id="${esc(a.id)}">
      <input type="text" data-att-field="name" value="${esc(a.name)}" placeholder="参会人姓名" aria-label="参会人姓名" maxlength="30" />
      <button type="button" class="icon-btn att-remove" data-att-remove="${esc(a.id)}" title="删除该参会人" aria-label="删除参会人">✕</button>
    </div>`).join('');
  $('#attendeeCount').textContent = String(state.form.attendees.length);
}

function renderMaterials() {
  const kinds = (state.meta && state.meta.materialKinds) || [
    { id: 'doc', label: '文档' }, { id: 'sheet', label: '表格' },
    { id: 'slides', label: '演示文稿' }, { id: 'link', label: '链接资料' },
  ];
  const box = $('#materialList');
  box.innerHTML = state.form.materials.map((m) => `
    <div class="dyn-row material-row" data-mat-id="${esc(m.id)}">
      <input type="text" data-mat-field="title" value="${esc(m.title)}" placeholder="资料标题" aria-label="资料标题" maxlength="80" />
      <select data-mat-field="kind" aria-label="资料类型">
        ${kinds.map((k) => `<option value="${esc(k.id)}"${k.id === m.kind ? ' selected' : ''}>${esc(k.label)}</option>`).join('')}
      </select>
      <input type="number" data-mat-field="pages" min="0" max="500" step="1" value="${Number(m.pages) || 0}" aria-label="页数或规模" title="页数 / 规模" />
      <button type="button" class="icon-btn mat-remove" data-mat-remove="${esc(m.id)}" title="删除该资料" aria-label="删除资料">✕</button>
    </div>`).join('');
  $('#materialCount').textContent = String(state.form.materials.length);
}

function bindConfigEvents() {
  $('#goalSelect').addEventListener('change', (e) => {
    state.form.goalId = e.target.value;
    renderGoalHint();
    scheduleRecalc();
  });

  $('#startAt').addEventListener('input', (e) => {
    state.form.startAt = e.target.value;
    if (state.agenda) {
      state.agenda.startAt = e.target.value;
      applyLocalSchedule(state.agenda);
      renderAgenda();
    }
  });

  $('#agendaTitleInput').addEventListener('input', (e) => {
    state.form.title = e.target.value;
    if (state.agenda) {
      state.agenda.title = e.target.value.trim() || (goalById(state.form.goalId)?.label || '会议') + '会议议程';
      $('#agendaTitleView').textContent = state.agenda.title;
    }
  });

  $('#addAttendeeBtn').addEventListener('click', () => {
    const a = { id: uid('att'), name: '' };
    state.form.attendees.push(a);
    renderAttendees();
    const input = document.querySelector(`[data-att-id="${a.id}"] input`);
    if (input) input.focus();
  });

  $('#attendeeList').addEventListener('input', (e) => {
    const row = e.target.closest('[data-att-id]');
    if (!row) return;
    const att = state.form.attendees.find((x) => x.id === row.dataset.attId);
    if (att && e.target.dataset.attField === 'name') att.name = e.target.value;
    scheduleRecalc();
  });

  $('#attendeeList').addEventListener('click', (e) => {
    const btn = e.target.closest('[data-att-remove]');
    if (!btn) return;
    state.form.attendees = state.form.attendees.filter((a) => a.id !== btn.dataset.attRemove);
    renderAttendees();
    scheduleRecalc();
  });

  $('#addMaterialBtn').addEventListener('click', () => {
    const m = { id: uid('mat'), title: '', kind: 'doc', pages: 5 };
    state.form.materials.push(m);
    renderMaterials();
    const input = document.querySelector(`[data-mat-id="${m.id}"][data-mat-field="title"]`);
    if (input) input.focus();
  });

  $('#materialList').addEventListener('input', (e) => {
    const row = e.target.closest('[data-mat-id]');
    if (!row) return;
    const mat = state.form.materials.find((x) => x.id === row.dataset.matId);
    if (!mat) return;
    const field = e.target.dataset.matField;
    if (field === 'title') mat.title = e.target.value;
    else if (field === 'kind') mat.kind = e.target.value;
    else if (field === 'pages') mat.pages = Math.max(0, parseInt(e.target.value, 10) || 0);
    scheduleRecalc();
  });

  $('#materialList').addEventListener('change', (e) => {
    const row = e.target.closest('[data-mat-id]');
    if (!row) return;
    const mat = state.form.materials.find((x) => x.id === row.dataset.matId);
    if (!mat) return;
    const field = e.target.dataset.matField;
    if (field === 'kind') mat.kind = e.target.value;
    else if (field === 'pages') mat.pages = Math.max(0, parseInt(e.target.value, 10) || 0);
    scheduleRecalc();
  });

  $('#materialList').addEventListener('click', (e) => {
    const btn = e.target.closest('[data-mat-remove]');
    if (!btn) return;
    state.form.materials = state.form.materials.filter((m) => m.id !== btn.dataset.matRemove);
    renderMaterials();
    scheduleRecalc();
  });
}

function validateConfig() {
  if (state.form.attendees.length === 0) {
    toast('请至少添加一位参会人', 'error');
    return false;
  }
  const emptyAtt = state.form.attendees.find((a) => !a.name.trim());
  if (emptyAtt) {
    toast('有参会人未填写姓名', 'error');
    const input = document.querySelector(`[data-att-id="${emptyAtt.id}"] input`);
    if (input) input.focus();
    return false;
  }
  const emptyMat = state.form.materials.find((m) => !m.title.trim());
  if (emptyMat) {
    toast('有资料未填写标题，或删除该资料后再生成', 'error');
    const input = document.querySelector(`[data-mat-id="${emptyMat.id}"][data-mat-field="title"]`);
    if (input) input.focus();
    return false;
  }
  if (!state.form.startAt) {
    toast('请选择会议开始时间', 'error');
    return false;
  }
  return true;
}

/* ---------------- Schedule math (mirrors server planner) ---------------- */

function applyLocalSchedule(a) {
  const start = parseLocal(a.startAt) || new Date();
  const cursor = new Date(start.getTime());
  let total = 0;
  for (const it of a.items) {
    if (!Number.isFinite(it.durationMin) || it.durationMin < 1) it.durationMin = 5;
    it.startLabel = hm(cursor);
    cursor.setMinutes(cursor.getMinutes() + it.durationMin);
    it.endLabel = hm(cursor);
    total += it.durationMin;
    if (it.locked && it.suggestedDurationMin > 0) {
      it.overtimeMin = Math.max(0, it.durationMin - it.suggestedDurationMin);
    } else if (!it.locked) {
      it.overtimeMin = 0;
    }
  }
  a.totalMin = total;
  const g = goalById(a.goalId);
  a.plannedMin = g ? g.plannedMin : (a.plannedMin || 0);
  a.overtimeMin = Math.max(0, total - a.plannedMin);
  a.warnings = buildWarnings(a);
}

function buildWarnings(a) {
  const warnings = [];
  for (const it of a.items) {
    if (it.locked && it.overtimeMin > 0) {
      warnings.push(`锁定议题《${it.title}》时长 ${it.durationMin} 分钟，超出建议时长 ${it.suggestedDurationMin} 分钟（+${it.overtimeMin}），已保持锁定不自动移动。`);
    }
    if (it.sourceMissing) {
      warnings.push(`锁定议题《${it.title}》对应的资料或目标块已移除，按锁定要求继续保留。`);
    }
  }
  if (a.overtimeMin > 0) {
    warnings.push(`议程总时长 ${a.totalMin} 分钟，超出${a.goalLabel || '目标'}时长 ${a.plannedMin} 分钟（+${a.overtimeMin}）。`);
  }
  return warnings;
}

/* ---------------- Request payloads ---------------- */

function buildInputPayload() {
  return {
    goalId: state.form.goalId,
    title: state.form.title.trim(),
    startAt: state.form.startAt,
    attendees: state.form.attendees.map((a) => ({ id: a.id, name: a.name.trim() })),
    materials: state.form.materials.map((m) => ({
      id: m.id,
      title: m.title.trim(),
      kind: m.kind,
      pages: Number(m.pages) || 0,
    })),
  };
}

function buildRecalcPayload() {
  return {
    ...buildInputPayload(),
    id: state.agenda && state.agenda.id ? state.agenda.id : '',
    items: state.agenda.items.map((it) => ({
      id: it.id,
      sourceKey: it.sourceKey || '',
      kind: it.kind || 'custom',
      title: it.title,
      goal: it.goal || '',
      durationMin: it.durationMin,
      locked: !!it.locked,
    })),
  };
}

function scheduleRecalc() {
  if (!state.agenda) return;
  clearTimeout(state.recalcTimer);
  state.recalcTimer = setTimeout(doRecalculate, 550);
}

async function doGenerate() {
  if (!validateConfig()) return;
  state.form.title = $('#agendaTitleInput').value;
  const btn = $('#generateBtn');
  btn.disabled = true;
  $('.btn-label', btn).textContent = '模型生成中…';
  $('.spinner', btn).hidden = false;
  try {
    const agenda = await api('/api/agendas/generate', { method: 'POST', body: buildInputPayload() });
    state.agenda = agenda;
    state.savedId = null;
    state.saveStatus = 'new';
    $('#saveErrorBox').hidden = true;
    $('#emptyState').hidden = true;
    $('#agendaPanel').hidden = false;
    renderAgenda();
    toast(`议程已生成：${agenda.items.length} 个议题，总时长 ${agenda.totalMin} 分钟`, 'success', 4200);
    $('#agendaPanel').scrollIntoView({ behavior: 'smooth', block: 'start' });
  } catch (err) {
    toast(err.message, 'error', 5200);
  } finally {
    btn.disabled = false;
    $('.btn-label', btn).textContent = '生成议程';
    $('.spinner', btn).hidden = true;
  }
}

async function doRecalculate() {
  if (!state.agenda) return;
  const seq = ++state.recalcSeq;
  try {
    const agenda = await api('/api/agendas/recalculate', { method: 'POST', body: buildRecalcPayload() });
    if (seq !== state.recalcSeq) return; // a newer recalc is in flight
    state.agenda = agenda;
    state.saveStatus = 'dirty';
    renderAgenda();
  } catch (err) {
    if (seq === state.recalcSeq) toast(`自动重算失败：${err.message}`, 'error', 5000);
  }
}

/* ---------------- Agenda rendering ---------------- */

function captureFocus() {
  const el = document.activeElement;
  if (el && el.dataset && el.dataset.focusKey) {
    return { key: el.dataset.focusKey, start: el.selectionStart, end: el.selectionEnd };
  }
  return null;
}

function restoreFocus(focus) {
  if (!focus) return;
  const el = document.querySelector(`[data-focus-key="${focus.key}"]`);
  if (!el) return;
  el.focus();
  try {
    if (typeof focus.start === 'number' && el.setSelectionRange) el.setSelectionRange(focus.start, focus.end);
  } catch (_) { /* number inputs may not support caret */ }
}

function renderAgenda() {
  const a = state.agenda;
  if (!a) return;
  const focus = captureFocus();

  $('#agendaTitleView').textContent = a.title || '会议议程';
  $('#agendaGoalBadge').textContent = `${a.goalLabel || ''} · 目标 ${a.plannedMin || 0} 分钟`;

  const attendeeNames = (a.attendees || []).map((x) => x.name).filter(Boolean).join('、') || '—';
  const materialTitles = (a.materials || []).map((m) => `《${m.title}》`).join('、') || '无';
  $('#agendaMeta').innerHTML = `
    <span>🕒 ${esc(formatStartFull(a.startAt))} 开始</span>
    <span>👥 参会人 ${(a.attendees || []).length} 人：${esc(attendeeNames)}</span>
    <span>📎 资料 ${(a.materials || []).length} 份：${esc(materialTitles)}</span>`;

  renderSummary(a);
  $('#itemList').innerHTML = a.items.map((it, idx) => renderItemRow(it, idx)).join('');
  renderSaveState();
  restoreFocus(focus);
}

function renderSummary(a) {
  $('#statItemCount').textContent = String(a.items.length);
  $('#statTotal').textContent = `${a.totalMin} 分钟`;
  $('#statPlanned').textContent = `${a.plannedMin} 分钟`;
  const first = a.items[0];
  const last = a.items[a.items.length - 1];
  $('#statRange').textContent = first && last ? `${first.startLabel || '--:--'}–${last.endLabel || '--:--'}` : '--:--';

  const badge = $('#overtimeBadge');
  badge.hidden = false;
  if (a.overtimeMin > 0) {
    badge.classList.remove('ok');
    badge.textContent = `⚠ 总时长超出目标 +${a.overtimeMin} 分钟`;
  } else {
    badge.classList.add('ok');
    badge.textContent = '✓ 总时长在目标范围内';
  }

  const fill = $('#durationFill');
  const ratio = a.plannedMin > 0 ? Math.min(100, (a.totalMin / a.plannedMin) * 100) : 100;
  fill.style.width = `${ratio}%`;
  fill.classList.toggle('over', a.overtimeMin > 0);

  const warningBox = $('#warningBox');
  const warnings = a.warnings && a.warnings.length ? a.warnings : buildWarnings(a);
  if (warnings.length) {
    warningBox.hidden = false;
    $('#warningList').innerHTML = warnings.map((w) => `<li>${esc(w)}</li>`).join('');
  } else {
    warningBox.hidden = true;
  }
}

function itemTagsHtml(it) {
  return [
    `<span class="tag kind-${esc(it.kind || 'custom')}">${esc(KIND_LABELS[it.kind] || '议题')}</span>`,
    it.locked ? '<span class="tag locked-tag">🔒 已锁定 · 重算不移动</span>' : '',
    it.overtimeMin > 0 ? `<span class="tag overtime-tag">⏱ 超时 +${it.overtimeMin} 分钟</span>` : '',
    it.sourceMissing ? '<span class="tag missing-tag">资料/目标已移除</span>' : '',
  ].join('');
}

// Updates only the dynamic bits of one row after an in-place edit, keeping
// the focused input (and any IME composition) intact.
function updateRowDynamic(row, it) {
  row.classList.toggle('locked', !!it.locked);
  row.classList.toggle('overtime', it.overtimeMin > 0);
  const tags = row.querySelector('.item-tags');
  if (tags) tags.innerHTML = itemTagsHtml(it);
  const chip = row.querySelector('.time-chip');
  if (chip) chip.textContent = `${it.startLabel || '--:--'}–${it.endLabel || '--:--'}`;
  const lockBtn = row.querySelector('.lock-btn');
  if (lockBtn) {
    lockBtn.setAttribute('aria-pressed', it.locked ? 'true' : 'false');
    lockBtn.textContent = it.locked ? '🔒' : '🔓';
  }
}

function renderItemRow(it, idx) {
  const classes = ['agenda-item'];
  if (it.locked) classes.push('locked');
  if (it.overtimeMin > 0) classes.push('overtime');
  const lockTitle = it.locked
    ? '已锁定：重算不会覆盖时长或移动位置，点击解锁'
    : '锁定该议题：参会人/资料/目标变化时保持不变';
  return `
  <li class="${classes.join(' ')}" data-item-id="${esc(it.id)}">
    <div class="item-main">
      <div class="item-index">${idx + 1}</div>
      <div class="item-body">
        <div class="item-title-row">
          <input type="text" class="item-title-input" data-focus-key="title:${esc(it.id)}"
                 data-field="title" value="${esc(it.title)}" maxlength="80" aria-label="议题标题" />
          <span class="item-tags">${itemTagsHtml(it)}</span>
        </div>
        <input type="text" class="item-goal-input" data-focus-key="goal:${esc(it.id)}"
               data-field="goal" value="${esc(it.goal || '')}" maxlength="160"
               placeholder="该议题的讨论目标（系统生成，可修改）" aria-label="讨论目标" />
      </div>
      <div class="item-controls">
        <span class="time-chip" title="该议题的计划时间区间">${esc(it.startLabel || '--:--')}–${esc(it.endLabel || '--:--')}</span>
        <label class="duration-edit">
          <input type="number" min="1" max="240" step="1"
                 data-focus-key="dur:${esc(it.id)}" data-field="duration"
                 value="${Number(it.durationMin) || 5}" aria-label="议题时长（分钟）" />
          <span>分钟</span>
        </label>
        <button type="button" class="lock-btn" data-action="toggle-lock" data-id="${esc(it.id)}"
                aria-pressed="${it.locked ? 'true' : 'false'}" title="${esc(lockTitle)}">${it.locked ? '🔒' : '🔓'}</button>
        <button type="button" class="icon-btn move-btn" data-action="move-up" data-id="${esc(it.id)}" title="上移议题" aria-label="上移">↑</button>
        <button type="button" class="icon-btn move-btn" data-action="move-down" data-id="${esc(it.id)}" title="下移议题" aria-label="下移">↓</button>
        <button type="button" class="icon-btn" data-action="remove-item" data-id="${esc(it.id)}" title="删除议题" aria-label="删除议题">🗑</button>
      </div>
    </div>
  </li>`;
}

function renderSaveState() {
  const el = $('#saveStateText');
  el.classList.remove('saved');
  if (state.saveStatus === 'saved') {
    el.textContent = `已保存到 JSON 状态文件（${state.savedId || ''}）· ${new Date().toLocaleTimeString('zh-CN', { hour12: false })}`;
    el.classList.add('saved');
  } else if (state.saveStatus === 'loaded') {
    el.textContent = `已载入保存版本 ${state.savedId || ''}，修改后请重新保存`;
  } else if (state.saveStatus === 'dirty') {
    el.textContent = '有未保存的修改，点击「保存议程」写入 JSON';
  } else {
    el.textContent = '尚未保存到 JSON 状态文件';
  }
}

/* ---------------- Agenda item interactions ---------------- */

function findItem(id) {
  return state.agenda ? state.agenda.items.find((it) => it.id === id) : null;
}

function markDirty() {
  if (state.saveStatus !== 'saved') state.saveStatus = 'dirty';
  else state.saveStatus = 'dirty';
  renderSaveState();
}

function bindItemEvents() {
  const list = $('#itemList');

  list.addEventListener('input', (e) => {
    const input = e.target.closest('input[data-field]');
    if (!input || !state.agenda) return;
    const row = e.target.closest('[data-item-id]');
    const item = row && findItem(row.dataset.itemId);
    if (!item) return;
    const field = input.dataset.field;
    if (field === 'title') item.title = input.value;
    else if (field === 'goal') item.goal = input.value;
    else if (field === 'duration') {
      const v = parseInt(input.value, 10);
      if (Number.isFinite(v)) item.durationMin = Math.min(240, Math.max(1, v));
      applyLocalSchedule(state.agenda);
    }
    markDirty();
    if (field === 'duration') updateRowDynamic(row, item);
    renderSummary(state.agenda);
  });

  list.addEventListener('click', (e) => {
    const btn = e.target.closest('button[data-action]');
    if (!btn || !state.agenda) return;
    const item = findItem(btn.dataset.id);
    if (!item) return;
    const idx = state.agenda.items.indexOf(item);
    const action = btn.dataset.action;

    if (action === 'toggle-lock') {
      item.locked = !item.locked;
      applyLocalSchedule(state.agenda);
      markDirty();
      renderAgenda();
      toast(item.locked
        ? `已锁定《${item.title}》：重算时不覆盖、不移动${item.overtimeMin > 0 ? `，当前超时 +${item.overtimeMin} 分钟` : ''}`
        : `已解锁《${item.title}》：下次重算将恢复建议时长`,
        item.locked && item.overtimeMin > 0 ? 'info' : 'success', 3600);
    } else if (action === 'move-up' && idx > 0) {
      [state.agenda.items[idx - 1], state.agenda.items[idx]] = [state.agenda.items[idx], state.agenda.items[idx - 1]];
      applyLocalSchedule(state.agenda);
      markDirty();
      renderAgenda();
    } else if (action === 'move-down' && idx < state.agenda.items.length - 1) {
      [state.agenda.items[idx + 1], state.agenda.items[idx]] = [state.agenda.items[idx], state.agenda.items[idx + 1]];
      applyLocalSchedule(state.agenda);
      markDirty();
      renderAgenda();
    } else if (action === 'remove-item') {
      const removed = state.agenda.items.splice(idx, 1)[0];
      applyLocalSchedule(state.agenda);
      markDirty();
      renderAgenda();
      toast(`已删除议题《${removed.title}》`, 'info', {
        actionLabel: '撤销',
        timeout: 5000,
        onAction: () => {
          if (!state.agenda) return;
          state.agenda.items.splice(Math.min(idx, state.agenda.items.length), 0, removed);
          applyLocalSchedule(state.agenda);
          markDirty();
          renderAgenda();
          toast('已恢复该议题', 'success');
        },
      });
    }
  });

  $('#addItemForm').addEventListener('submit', (e) => {
    e.preventDefault();
    if (!state.agenda) return;
    const title = $('#newItemTitle').value.trim();
    if (!title) { toast('请填写新议题标题', 'error'); $('#newItemTitle').focus(); return; }
    const goal = $('#newItemGoal').value.trim() || '组织者自定义讨论目标：明确该环节需要达成的结论。';
    const duration = Math.min(240, Math.max(1, parseInt($('#newItemDuration').value, 10) || 10));
    state.agenda.items.push({
      id: uid('it'),
      sourceKey: 'custom',
      kind: 'custom',
      title, goal,
      durationMin: duration,
      suggestedDurationMin: duration,
      locked: false,
      overtimeMin: 0,
    });
    applyLocalSchedule(state.agenda);
    markDirty();
    renderAgenda();
    $('#newItemTitle').value = '';
    $('#newItemGoal').value = '';
    $('#newItemDuration').value = '10';
    $('#newItemTitle').focus();
    toast(`已添加议题《${title}》（${duration} 分钟）`, 'success');
  });
}

/* ---------------- Copy agenda ---------------- */

function agendaToText(a) {
  const lines = [];
  lines.push(`【会议议程】${a.title || '会议议程'}`);
  lines.push(`会议目标：${a.goalLabel || ''}（目标时长 ${a.plannedMin || 0} 分钟）`);
  const first = a.items[0];
  const last = a.items[a.items.length - 1];
  lines.push(`会议时间：${formatStartFull(a.startAt)} 开始，共 ${a.totalMin} 分钟${first && last ? `（${first.startLabel}–${last.endLabel}）` : ''}`);
  lines.push(`参会人（${(a.attendees || []).length} 人）：${(a.attendees || []).map((x) => x.name).join('、') || '—'}`);
  lines.push(`待讨论资料（${(a.materials || []).length} 份）：${(a.materials || []).map((m) => `《${m.title}》(${materialKindLabel(m.kind)}${m.pages ? `, ${m.pages} 页` : ''})`).join('；') || '无'}`);
  lines.push('————————————————————');
  a.items.forEach((it, i) => {
    const clock = it.startLabel ? `[${it.startLabel}–${it.endLabel}] ` : '';
    const lock = it.locked ? ' 🔒已锁定' : '';
    const over = it.overtimeMin > 0 ? ` ⚠超时+${it.overtimeMin}分钟` : '';
    lines.push(`${i + 1}. ${clock}${it.title}（${it.durationMin} 分钟）${lock}${over}`);
    if (it.goal) lines.push(`   讨论目标：${it.goal}`);
  });
  if (a.overtimeMin > 0) lines.push(`⚠ 总时长超出目标 ${a.overtimeMin} 分钟，请调整或确认。`);
  lines.push('————————————————————');
  lines.push('由 Meeting Agenda Studio 生成（本地 Mock 模型 · 原生 HTML/JS + Go 标准库）');
  return lines.join('\n');
}

async function handleCopy() {
  if (!state.agenda) return;
  const ok = await copyText(agendaToText(state.agenda));
  toast(ok ? '议程文本已复制到剪贴板，可粘贴到日历/群聊' : '复制失败，请手动选择议程文本', ok ? 'success' : 'error', 4200);
}

/* ---------------- Save with failure retention & retry ---------------- */

async function handleSave() {
  if (!state.agenda) return;
  const btn = $('#saveBtn');
  btn.disabled = true;
  const origin = btn.textContent;
  btn.textContent = '保存中…';
  try {
    const res = await api('/api/agendas', { method: 'POST', body: state.agenda });
    // Success: replace with server-normalized state (id, version, timestamps, labels).
    state.agenda = res.agenda;
    state.savedId = res.agenda.id;
    state.saveStatus = 'saved';
    $('#saveErrorBox').hidden = true;
    renderAgenda();
    loadSavedList();
    toast(`议程已保存：data/agendas/${res.agenda.id}.json`, 'success', 4600);
  } catch (err) {
    // Critical requirement: do NOT clear or rebuild the editor; the current
    // arrangement stays in state.agenda and the user can resubmit it.
    $('#saveErrorMessage').textContent = err.message || '网络异常，请确认后端服务后重试。';
    $('#saveErrorBox').hidden = false;
    toast('保存失败：当前编排已保留，可直接重新提交', 'error', 4600);
  } finally {
    btn.disabled = false;
    btn.textContent = origin;
  }
}

/* ---------------- Fault injection + model calls ---------------- */

function bindDevEvents() {
  $('#faultToggle').addEventListener('change', async (e) => {
    const on = e.target.checked;
    try {
      const res = await api('/api/dev/faults', { method: 'POST', body: { saveFault: on } });
      state.saveFault = !!res.saveFault;
      toast(on ? '已注入保存故障：下一次保存将失败（编排不会丢失）' : '已关闭保存故障，重试即可保存成功', on ? 'info' : 'success', 4200);
    } catch (err) {
      e.target.checked = !on;
      toast('故障开关设置失败：' + err.message, 'error');
    }
  });

  $('#refreshCallsBtn').addEventListener('click', async () => {
    const pre = $('#callsLog');
    pre.hidden = false;
    pre.textContent = '正在读取 Mock 调用记录…';
    try {
      const res = await api('/api/dev/model-calls');
      pre.textContent = res.calls.length
        ? res.calls.map((c) => `${c.at.replace('T', ' ').slice(0, 19)}  ${c.kind.padEnd(11)} goal=${c.goalId.padEnd(9)} 参会${c.attendees} 资料${c.materials} 议题${c.outputItems} ${c.durationMs}ms ${c.id}`).join('\n')
        : '暂无模型调用记录：先点击「生成议程」或修改配置触发重算。';
    } catch (err) {
      pre.textContent = '读取失败：' + err.message;
    }
  });
}

async function refreshFaultState() {
  try {
    const res = await api('/api/dev/faults');
    state.saveFault = !!res.saveFault;
    $('#faultToggle').checked = state.saveFault;
  } catch (_) { /* dev endpoint optional */ }
}

/* ---------------- Saved agendas ---------------- */

async function loadSavedList() {
  try {
    const res = await api('/api/agendas');
    renderSavedList(res.agendas || []);
  } catch (err) {
    $('#savedList').innerHTML = `<div class="saved-empty">已保存列表读取失败：${esc(err.message)}</div>`;
  }
}

function renderSavedList(list) {
  const box = $('#savedList');
  if (!list.length) {
    box.innerHTML = '<div class="saved-empty">还没有保存过议程。编排完成后点击「保存议程」，状态会写入后端 JSON 文件。</div>';
    return;
  }
  box.innerHTML = list.map((a) => `
    <div class="saved-row" data-saved-id="${esc(a.id)}">
      <div class="saved-info">
        <div class="saved-title">${esc(a.title)}</div>
        <div class="saved-meta">
          <span>${esc(a.goalLabel)}</span>
          <span>${a.itemCount} 议题 · ${a.totalMin} 分钟${a.overtimeMin ? ` · 超时 +${a.overtimeMin}` : ''}</span>
          <span>${esc((a.updatedAt || '').replace('T', ' ').slice(0, 19))}</span>
        </div>
      </div>
      <div class="saved-actions">
        <button type="button" class="btn btn-small btn-secondary" data-saved-action="load" data-id="${esc(a.id)}">载入</button>
        <button type="button" class="btn btn-small btn-ghost" data-saved-action="delete" data-id="${esc(a.id)}">删除</button>
      </div>
    </div>`).join('');
}

async function loadAgendaById(id) {
  try {
    const res = await api(`/api/agendas/${encodeURIComponent(id)}`);
    const a = res.agenda;
    state.agenda = a;
    state.savedId = a.id;
    state.saveStatus = 'loaded';
    state.form.goalId = a.goalId;
    state.form.startAt = a.startAt;
    state.form.title = a.title || '';
    state.form.attendees = (a.attendees || []).map((x) => ({ id: x.id, name: x.name }));
    state.form.materials = (a.materials || []).map((m) => ({ id: m.id, title: m.title, kind: m.kind, pages: m.pages }));
    $('#goalSelect').value = a.goalId;
    renderGoalHint();
    $('#startAt').value = a.startAt;
    $('#agendaTitleInput').value = a.title || '';
    renderAttendees();
    renderMaterials();
    applyLocalSchedule(state.agenda);
    $('#saveErrorBox').hidden = true;
    $('#emptyState').hidden = true;
    $('#agendaPanel').hidden = false;
    renderAgenda();
    toast(`已载入议程《${a.title}》`, 'success');
    $('#agendaPanel').scrollIntoView({ behavior: 'smooth', block: 'start' });
  } catch (err) {
    toast('载入失败：' + err.message, 'error', 5000);
  }
}

async function deleteAgendaById(id) {
  if (!window.confirm('确定删除这份已保存的议程 JSON 文件吗？')) return;
  try {
    await api(`/api/agendas/${encodeURIComponent(id)}`, { method: 'DELETE' });
    if (state.savedId === id) {
      state.savedId = null;
      if (state.agenda) state.saveStatus = 'dirty';
      renderSaveState();
    }
    toast('已删除保存的议程', 'success');
    loadSavedList();
  } catch (err) {
    toast('删除失败：' + err.message, 'error', 5000);
  }
}

function bindSavedEvents() {
  $('#savedList').addEventListener('click', (e) => {
    const btn = e.target.closest('button[data-saved-action]');
    if (!btn) return;
    if (btn.dataset.savedAction === 'load') loadAgendaById(btn.dataset.id);
    if (btn.dataset.savedAction === 'delete') deleteAgendaById(btn.dataset.id);
  });
  $('#refreshSavedBtn').addEventListener('click', loadSavedList);
}

/* ---------------- Boot ---------------- */

async function boot() {
  $('#startAt').value = state.form.startAt;
  renderAttendees();
  renderMaterials();
  bindConfigEvents();
  bindItemEvents();
  bindDevEvents();
  bindSavedEvents();
  $('#generateBtn').addEventListener('click', doGenerate);
  $('#copyBtn').addEventListener('click', handleCopy);
  $('#saveBtn').addEventListener('click', handleSave);
  $('#retrySaveBtn').addEventListener('click', handleSave);

  try {
    const meta = await api('/api/meta');
    state.meta = meta;
    if (!goalById(state.form.goalId)) state.form.goalId = meta.goals[0].id;
    renderGoalOptions();
    $('#healthBadge').classList.remove('offline');
  } catch (err) {
    $('#healthBadge').classList.add('offline');
    $('#healthBadge').innerHTML = '<span class="dot"></span>服务未连接';
    toast('无法连接后端服务，请先启动 Go 服务（go run .）', 'error', 7000);
  }

  await Promise.allSettled([loadSavedList(), refreshFaultState()]);
}

document.addEventListener('DOMContentLoaded', boot);
