'use strict';

/* 专注复盘前端：纯原生 JS，无框架、无外部依赖。 */

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

const state = {
  meta: null,
  currentWeek: null,
  weekDetail: null,
  crossBuilt: false,
};

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch (_) { /* non-json */ }
  if (!res.ok) {
    throw new Error((data && data.error) || `请求失败（HTTP ${res.status}）`);
  }
  return data;
}

function esc(value) {
  return String(value === null || value === undefined ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function nl2br(text) {
  return esc(text).replace(/\n/g, '<br>');
}

function todayInput() {
  const d = new Date();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${d.getFullYear()}-${m}-${day}`;
}

let toastTimer = null;
function toast(message, isError = false) {
  const el = $('#toast');
  el.textContent = message;
  el.classList.toggle('error', isError);
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 2600);
}

function setText(id, text) { const el = $(id); if (el) el.textContent = text; }

function fmtSigned(n) { return (n > 0 ? '+' : '') + n; }

/* ---------- tab navigation ---------- */

function switchTab(name) {
  $$('.tab').forEach(btn => {
    const active = btn.dataset.tab === name;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  $$('.tab-panel').forEach(panel => {
    panel.hidden = panel.id !== `tab-${name}`;
    panel.classList.toggle('active', panel.id === `tab-${name}`);
  });
  if (name === 'reviews') loadReviews();
  if (name === 'cross' && !state.crossBuilt) {
    renderWeekPickers();
    buildReport();
  }
  if (name === 'rules') renderRules();
}

function bindTabs() {
  $$('.tab').forEach(btn => btn.addEventListener('click', () => switchTab(btn.dataset.tab)));
}

/* ---------- metadata (rules / weeks / tasks / catalog) ---------- */

async function refreshMeta() {
  state.meta = await api('GET', '/api/meta');
  return state.meta;
}

function renderMetaChrome() {
  const meta = state.meta;
  const cur = meta.currentRule;
  $('#ruleBadge').textContent = `当前评分 ${cur.version} · ${cur.name}`;
  $('#ruleBadge').title = cur.formula;
  $('#dataFileLabel').textContent = `数据文件：${meta.dataFile}`;

  const dl = $('#reasonDatalist');
  dl.innerHTML = meta.reasonCatalog.flatMap(c =>
    [c.label, ...c.keywords].map(k => `<option value="${esc(k)}">${esc(c.label)}</option>`)
  ).join('');

  renderTaskSelect();
  renderQuickReasons();
  renderWeekChips();
  renderWeekPickers();
}

function renderTaskSelect() {
  const sel = $('#fTaskSelect');
  const tasks = state.meta.tasks;
  let html = '';
  for (const t of tasks) {
    html += `<optgroup label="${esc(t.taskName)}">` +
      t.versions.map(v => `<option value="${esc(t.taskId)}||${esc(v)}">${esc(t.taskName)} · ${esc(v)}</option>`).join('') +
      `</optgroup>`;
  }
  html += `<option value="__new__">＋ 新建任务…</option>`;
  sel.innerHTML = html;
  const lastTask = tasks[tasks.length - 1];
  if (lastTask && lastTask.versions.length) {
    sel.value = `${lastTask.taskId}||${lastTask.versions[lastTask.versions.length - 1]}`;
  }
  syncNewTaskRow();
}

function syncNewTaskRow() {
  const isNew = $('#fTaskSelect').value === '__new__';
  $('#newTaskRow').hidden = !isNew;
  if (isNew) setTimeout(() => $('#fNewTaskName').focus(), 0);
}

function renderQuickReasons() {
  const box = $('#quickReasons');
  box.innerHTML = state.meta.reasonCatalog.map(c =>
    `<button type="button" class="chip" data-reason="${esc(c.label)}" title="${esc(c.advice)}">${esc(c.label)}</button>`
  ).join('');
  $$('.chip', box).forEach(btn => btn.addEventListener('click', () => addReasonRow(btn.dataset.reason, 1)));
}

function renderWeekChips() {
  const box = $('#weekChips');
  const weeks = state.meta.weeks;
  $('#weekStripHint').textContent = `${weeks.length} 个周`;
  box.innerHTML = weeks.map(w => {
    const flag = w.hasReview
      ? (w.comparable ? '<span class="badge ok">已复盘</span>' : '<span class="badge old">旧规则</span>')
      : '<span class="badge neutral">未复盘</span>';
    return `<button type="button" class="week-chip ${w.weekId === state.currentWeek ? 'active' : ''}" data-week="${esc(w.weekId)}">
      <div class="wc-id">${esc(w.weekId)} ${flag}</div>
      <div class="wc-range">${esc(w.startDate)} ~ ${esc(w.endDate)}</div>
      <div class="wc-meta">${w.sessionCount} 条记录 · 达成 ${w.adherencePct}%</div>
    </button>`;
  }).join('');
  $$('.week-chip', box).forEach(btn => btn.addEventListener('click', () => selectWeek(btn.dataset.week)));
}

function renderWeekPickers() {
  const box = $('#weekPickers');
  if (!state.meta) return;
  box.innerHTML = state.meta.weeks.map(w => `
    <label class="week-pick">
      <input type="checkbox" value="${esc(w.weekId)}" checked>
      <span>${esc(w.weekId)}</span>
      <span class="muted">${esc(w.startDate)}~${esc(w.endDate)}</span>
      ${w.comparable ? '' : '<span class="badge old">不可比</span>'}
    </label>`).join('');
}

// === part 2: session form + analysis + week editor ===

function addReasonRow(raw = '', count = 1) {
  const wrap = $('#interruptRows');
  const row = document.createElement('div');
  row.className = 'reason-row';
  row.innerHTML = `
    <input type="text" class="reason-text" list="reasonDatalist" maxlength="100"
           placeholder="中断原因，如：手机通知 / 微信消息 / 同事打断" value="${esc(raw)}">
    <div class="reason-count">
      <input type="number" class="reason-count-input" min="1" max="99" value="${count}" aria-label="次数">
    </div>
    <button type="button" class="icon-btn reason-del" title="删除该原因" aria-label="删除">×</button>`;
  $('.reason-del', row).addEventListener('click', () => {
    row.remove();
    if (!$$('.reason-row').length) addReasonRow();
  });
  wrap.appendChild(row);
  const input = $('.reason-text', row);
  input.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); addReasonRow(); } });
  return row;
}

function resetReasonRows() {
  $('#interruptRows').innerHTML = '';
  addReasonRow();
  addReasonRow();
}

function bindDurationChips() {
  $$('.chips').forEach(group => {
    const target = document.getElementById(group.dataset.target);
    const sync = () => $$('.chip', group).forEach(c => c.classList.toggle('active', Number(c.dataset.value) === Number(target.value)));
    $$('.chip', group).forEach(chip => chip.addEventListener('click', () => {
      target.value = chip.dataset.value;
      sync();
    }));
    target.addEventListener('input', sync);
    sync();
  });
}

function showFormError(msg) {
  const el = $('#formError');
  el.textContent = msg;
  el.hidden = false;
}

function collectSessionPayload() {
  const date = $('#fDate').value;
  if (!date) { showFormError('请选择专注日期'); return null; }
  const planned = Number($('#fPlanned').value);
  const actual = Number($('#fActual').value);
  if (!Number.isFinite(planned) || planned < 1 || planned > 600) { showFormError('计划专注时长需在 1-600 分钟之间'); return null; }
  if (!Number.isFinite(actual) || actual < 1 || actual > 600) { showFormError('实际专注时长需在 1-600 分钟之间'); return null; }

  const taskValue = $('#fTaskSelect').value;
  let taskId = '', taskName = '', taskVersion = 'v1';
  if (taskValue === '__new__') {
    taskName = $('#fNewTaskName').value.trim();
    taskVersion = $('#fNewTaskVersion').value.trim() || 'v1';
    if (!taskName) { showFormError('请填写新任务名称'); return null; }
  } else {
    const [id, ver] = taskValue.split('||');
    taskId = id; taskVersion = ver;
    const task = state.meta.tasks.find(t => t.taskId === id);
    taskName = task ? task.taskName : id;
  }

  const interruptions = [];
  for (const row of $$('.reason-row')) {
    const raw = $('.reason-text', row).value.trim();
    if (!raw) continue;
    const count = Number($('.reason-count-input', row).value) || 1;
    interruptions.push({ rawReason: raw, count: Math.min(99, Math.max(1, count)) });
  }
  return { date, taskId, taskName, taskVersion, plannedMin: planned, actualMin: actual, interruptions };
}

function renderAnalysis(a) {
  const card = $('#analysisCard');
  card.hidden = false;
  const currentVer = state.meta.currentRule.version;
  const scoreEl = $('#aScore');
  scoreEl.textContent = `评分 ${a.score} · ${a.ruleVersion}`;
  scoreEl.classList.toggle('old', a.ruleVersion !== currentVer);

  const ringPct = Math.max(0, Math.min(100, a.adherencePct));
  const reasons = a.commonReasons.length
    ? `<div class="reason-bars">${a.commonReasons.map(r => {
        const max = a.commonReasons[0].count || 1;
        const width = Math.round(r.count / max * 100);
        return `<div class="reason-bar-row">
          <span class="rb-label" title="${esc(r.label)}">${esc(r.label)}</span>
          <span class="reason-track"><span class="reason-fill" style="width:${width}%"></span></span>
          <span class="rb-count">${r.count}</span>
        </div>`;
      }).join('')}</div>`
    : `<p class="empty-note">本次没有记录中断，专注完整性很好。</p>`;

  $('#analysisBody').innerHTML = `
    <div class="dev-banner">
      <div class="dev-ring" style="--pct:${ringPct}"><span>${a.adherencePct}%</span></div>
      <div class="dev-text">
        <p class="dev-line">${esc(a.timeNote)}</p>
        <p class="dev-sub">偏差 <b class="${a.deviationMin < 0 ? 'delta-down' : 'delta-up'}">${fmtSigned(a.deviationMin)} 分钟</b>
          · 中断 ${a.interruptionCount} 次 · 评分口径 ${esc(a.ruleVersion)}</p>
      </div>
    </div>
    <div class="section-title">常见干扰（本地 mock 归并）</div>
    ${reasons}
    <div class="section-title">下一次调整建议</div>
    <ul class="suggestion-list">${a.suggestions.map(s => `<li>${esc(s)}</li>`).join('')}</ul>
    <div class="section-title">模型结论草稿</div>
    <div class="conclusion-preview">${esc(a.draftConclusion)}</div>`;
  card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
}

function renderWeekDetail(d) {
  state.weekDetail = d;
  state.currentWeek = d.weekId;
  $('#reviewWeekTag').textContent = d.weekId;
  const review = d.review;
  const comparable = review ? review.comparable : true;
  const status = $('#reviewStatus');
  if (review && !comparable) {
    status.textContent = '旧规则结论 · 不可直接比较';
    status.className = 'status-tag stale';
  } else if (review) {
    status.textContent = '已保存周复盘';
    status.className = 'status-tag saved';
  } else {
    status.textContent = '草稿 · 待保存';
    status.className = 'status-tag draft';
  }

  const m = d.metrics;
  const devCls = m.deviationMin < 0 ? 'neg' : 'pos';
  $('#weekMetrics').innerHTML = `
    <div class="metric"><div class="m-label">实际专注</div><div class="m-value">${m.actualMin}<span class="m-sub"> 分钟</span></div><div class="m-sub">计划 ${m.plannedMin} 分钟</div></div>
    <div class="metric"><div class="m-label">达成率</div><div class="m-value ${m.adherencePct >= 80 ? 'pos' : 'neg'}">${m.adherencePct}%</div><div class="m-sub">偏差 ${fmtSigned(m.deviationMin)} 分</div></div>
    <div class="metric"><div class="m-label">中断次数</div><div class="m-value">${m.interruptionCount}</div><div class="m-sub">人均 ${m.avgInterruptionsPerSession} 次/记录</div></div>
    <div class="metric"><div class="m-label">周评分</div><div class="m-value ${m.ruleVersion === state.meta.currentRule.version ? 'pos' : ''}">${m.score}</div><div class="m-sub">规则 ${esc(m.ruleVersion)}${m.sessionCount ? ` · ${m.sessionCount} 条` : ''}</div></div>`;

  $('#rConclusion').value = review ? review.conclusion : d.draft.conclusion;
  $('#rAdjustments').value = (review ? review.adjustments : d.draft.adjustments).join('\n');
  $('#rTitle').value = review ? review.title : d.draft.title;

  const note = $('#reviewRuleNote');
  if (review && !review.comparable) {
    note.hidden = false;
    note.textContent = '⚠ ' + review.incomparableReason + '。在下方编辑并再次保存后，该周结论将按当前规则 ' +
      state.meta.currentRule.version + ' 重新计算并转为可比；原始记录保持不变。';
  } else if (review && review.ruleVersion !== state.meta.currentRule.version) {
    note.hidden = false;
    note.textContent = scoringNoteFallback(review.ruleVersion);
  } else {
    note.hidden = true;
    note.textContent = '';
  }

  $('#sessionsTitle').textContent = `${d.weekId} 原始记录（${d.sessions.length} 条）`;
  $('#weekSessions').innerHTML = d.sessions.length
    ? d.sessions.map(renderSessionItem).join('')
    : '<p class="empty-note">本周还没有记录。</p>';
  renderWeekChips();
}

function scoringNoteFallback(version) {
  return `该周指标按规则 ${version} 汇总；当前规则为 ${state.meta.currentRule.version}。`;
}

function renderSessionItem(s) {
  const tags = (s.interruptions || []).map(it => {
    const merged = it.reasonKey && it.reasonKey.indexOf('raw:') !== 0;
    return `<span class="reason-tag ${merged ? 'merged' : ''}" title="归一化为：${esc(it.label || it.rawReason)}">${esc(it.rawReason)}${it.count > 1 ? ` ×${it.count}` : ''}</span>`;
  }).join('') || '<span class="reason-tag">无中断</span>';
  return `<div class="session-item">
    <div class="si-top">
      <span class="si-title">${esc(s.taskName)} · <span style="font-family:var(--mono)">${esc(s.taskVersion)}</span></span>
      <span class="si-date">${esc(s.date)} · ${esc(s.id)}</span>
    </div>
    <div class="si-nums">计划 ${s.plannedMin} 分钟 / 实际 ${s.actualMin} 分钟 · 评分 ${s.analysis ? s.analysis.score : '—'}（${esc(s.ruleVersion)}）</div>
    <div class="reason-tags">${tags}</div>
  </div>`;
}

async function selectWeek(weekId) {
  state.currentWeek = weekId;
  renderWeekChips();
  try {
    const d = await api('GET', `/api/weekly/${encodeURIComponent(weekId)}`);
    renderWeekDetail(d);
  } catch (err) {
    toast('加载周数据失败：' + err.message, true);
  }
}

function bindForm() {
  $('#fTaskSelect').addEventListener('change', syncNewTaskRow);
  $('#addReasonBtn').addEventListener('click', () => addReasonRow());
  $('#sessionForm').addEventListener('submit', onSubmitSession);
  $('#saveReviewBtn').addEventListener('click', onSaveReview);
  $('#resetBtn').addEventListener('click', onReset);
  $('#refreshReviewsBtn').addEventListener('click', loadReviews);
  $('#buildReportBtn').addEventListener('click', () => buildReport());
}

async function onSubmitSession(e) {
  e.preventDefault();
  $('#formError').hidden = true;
  const payload = collectSessionPayload();
  if (!payload) return;
  const btn = $('#submitBtn');
  btn.disabled = true;
  btn.textContent = '分析中…';
  try {
    const res = await api('POST', '/api/sessions', payload);
    state.meta = await api('GET', '/api/meta');
    renderMetaChrome();
    renderAnalysis(res.session.analysis);
    renderWeekDetail(res.week);
    resetReasonRows();
    toast('记录已保存，分析已生成');
  } catch (err) {
    showFormError(err.message);
  } finally {
    btn.disabled = false;
    btn.textContent = '生成分析并保存记录';
  }
}

async function onSaveReview() {
  if (!state.currentWeek) { toast('请先选择或提交一个周', true); return; }
  const conclusion = $('#rConclusion').value.trim();
  if (!conclusion) { toast('复盘结论不能为空', true); return; }
  const adjustments = $('#rAdjustments').value.split('\n').map(s => s.trim()).filter(Boolean);
  const title = $('#rTitle').value.trim();
  const msg = $('#saveReviewMsg');
  msg.classList.remove('error');
  msg.textContent = '保存中…';
  const btn = $('#saveReviewBtn');
  btn.disabled = true;
  try {
    const res = await api('PUT', `/api/weekly/${encodeURIComponent(state.currentWeek)}`, { title, conclusion, adjustments });
    renderWeekDetail(res.week);
    state.meta = await api('GET', '/api/meta');
    renderWeekChips();
    renderWeekPickers();
    msg.textContent = '✓ 已保存为周复盘';
    toast('周复盘已保存');
    setTimeout(() => { msg.textContent = ''; }, 3000);
  } catch (err) {
    msg.classList.add('error');
    msg.textContent = '保存失败：' + err.message;
  } finally {
    btn.disabled = false;
  }
}

async function onReset() {
  if (!window.confirm('将用内置示例数据覆盖当前 JSON 数据文件，确定继续？')) return;
  try {
    const res = await api('POST', '/api/admin/reset');
    state.crossBuilt = false;
    state.meta = await api('GET', '/api/meta');
    renderMetaChrome();
    $('#analysisCard').hidden = true;
    $('#reportArea').innerHTML = '';
    const weeks = state.meta.weeks;
    if (weeks.length) await selectWeek(weeks[weeks.length - 1].weekId);
    toast(`已重置示例数据（${res.sessions} 条记录 / ${res.reviews} 篇复盘）`);
  } catch (err) {
    toast('重置失败：' + err.message, true);
  }
}

// === part 3: reviews list + rules + cross-week report + init ===

async function loadReviews() {
  const box = $('#reviewsList');
  box.innerHTML = '<p class="loading-box">加载中…</p>';
  try {
    const data = await api('GET', '/api/weekly');
    if (!data.reviews.length) {
      box.innerHTML = '<p class="empty-note">还没有保存的周复盘，去「记录与复盘」提交第一条专注吧。</p>';
      return;
    }
    box.innerHTML = data.reviews.slice().reverse().map(r => `
      <article class="review-card ${r.comparable ? '' : 'old-rule'}">
        <div class="rc-top">
          <div>
            <div class="rc-week">${esc(r.weekId)}</div>
            <div class="rc-title">${esc(r.title || '')}</div>
          </div>
          <span class="compare-flag ${r.comparable ? 'ok' : 'no'}">
            ${r.comparable ? `规则 ${esc(r.ruleVersion)} · 可比` : `规则 ${esc(r.ruleVersion)} · 不可直接比较`}
          </span>
        </div>
        <div class="metric-grid" style="grid-template-columns:repeat(3,1fr)">
          <div class="metric"><div class="m-label">达成率</div><div class="m-value" style="font-size:16px">${r.metrics.adherencePct}%</div></div>
          <div class="metric"><div class="m-label">中断</div><div class="m-value" style="font-size:16px">${r.metrics.interruptionCount}</div></div>
          <div class="metric"><div class="m-label">评分</div><div class="m-value" style="font-size:16px">${r.score}</div></div>
        </div>
        <div class="rc-conclusion">${nl2br(r.conclusion)}</div>
        ${r.adjustments.length ? `<ul class="suggestion-list rc-adjust">${r.adjustments.map(a => `<li>${esc(a)}</li>`).join('')}</ul>` : ''}
        ${!r.comparable ? `<p class="rule-note" style="margin:0">${esc(r.incomparableReason || '')}</p>` : ''}
        <div class="rc-foot">
          <span class="muted">更新于 ${esc((r.updatedAt || '').replace('T', ' ').slice(0, 16))}</span>
          <button class="btn btn-ghost btn-sm" data-open-week="${esc(r.weekId)}">打开编辑</button>
        </div>
      </article>`).join('');
    $$('[data-open-week]', box).forEach(btn => btn.addEventListener('click', async () => {
      switchTab('record');
      await selectWeek(btn.dataset.openWeek);
      $('.review-card') && $('#reviewCard') && $('#rConclusion').focus();
    }));
  } catch (err) {
    box.innerHTML = `<p class="form-error">加载失败：${esc(err.message)}</p>`;
  }
}

function renderRules() {
  const box = $('#rulesList');
  if (!state.meta) return;
  const cur = state.meta.currentRule.version;
  box.innerHTML = state.meta.rules.slice().reverse().map(r => `
    <div class="rule-card ${r.version === cur ? 'current' : ''}">
      <div class="rc-rule-head">
        <span class="rc-version">${esc(r.version)}</span>
        <span class="status-tag ${r.version === cur ? 'saved' : 'draft'}">${r.version === cur ? '当前生效' : `生效于 ${esc(r.effectiveFrom)}`}</span>
        <span class="muted">${esc(r.name)}</span>
      </div>
      <div class="rc-formula">${esc(r.formula)}</div>
      <p class="rc-desc">${esc(r.description)}</p>
    </div>`).join('');
}

async function buildReport() {
  const picked = $$('#weekPickers input[type=checkbox]:checked').map(c => c.value);
  const msg = $('#reportMsg');
  msg.classList.remove('error');
  msg.textContent = '合并计算中…';
  const btn = $('#buildReportBtn');
  btn.disabled = true;
  try {
    const r = await api('POST', '/api/cross-week/report', { weekIds: picked });
    state.crossBuilt = true;
    renderReport(r);
    msg.textContent = `✓ 已合并 ${r.weekIds.length} 个周`;
    setTimeout(() => { msg.textContent = ''; }, 3000);
  } catch (err) {
    msg.classList.add('error');
    msg.textContent = '生成失败：' + err.message;
  } finally {
    btn.disabled = false;
  }
}

function deltaHtml(delta) {
  if (delta === null || delta === undefined) return '<span class="muted">—</span>';
  const cls = delta > 0 ? 'delta-up' : delta < 0 ? 'delta-down' : 'muted';
  return `<span class="${cls}">${fmtSigned(delta)} pp</span>`;
}

function verdictClass(v) { return v || 'unlinked'; }

function renderReport(r) {
  const area = $('#reportArea');
  const notes = r.notes.map(n => {
    const warn = n.indexOf('不可直接比较') >= 0 || n.indexOf('规则已由') >= 0;
    return `<li class="${warn ? 'warn' : ''}">${esc(n)}</li>`;
  }).join('');

  const weekRows = r.weeks.map(w => `
    <tr class="${w.comparable ? '' : 'row-old'}">
      <td><span class="cell-main">${esc(w.weekId)}</span><br><span class="muted" style="font-family:var(--mono)">${esc(w.startDate)} ~ ${esc(w.endDate)}</span></td>
      <td>${w.sessionCount}</td>
      <td>${w.plannedMin}</td>
      <td>${w.actualMin}</td>
      <td>${w.adherencePct}% ${deltaHtml(w.adherenceDelta)}</td>
      <td>${w.interruptionCount}</td>
      <td>${w.avgInterruptionsPerSession}</td>
      <td><b>${w.score}</b><br><span class="badge ${w.comparable ? 'ok' : 'old'}">${esc(w.ruleVersion)} · ${w.comparable ? '可比' : '不可比'}</span></td>
    </tr>`).join('');

  const mergedCards = r.mergedReasons.map(m => `
    <div class="merge-card">
      <div class="mc-head">
        <span class="mc-label">${esc(m.label)}</span>
        <span class="mc-total">${m.totalCount}</span>
      </div>
      <div class="mc-aliases">${m.aliases.map(a =>
        `<span class="alias-chip ${a === m.label ? '' : 'dup'}" title="原始写法">${esc(a)}</span>`).join('')}</div>
      <div class="mc-weeks">${m.weeks.map(wc =>
        `<span class="mc-week">${esc(wc.weekId)} <b>${wc.count}</b> 次/${wc.sessions}记录</span>`).join('')}</div>
    </div>`).join('');

  const alignCards = r.taskVersionAlignments.map(t => `
    <div class="align-card">
      <div class="align-head">
        <span class="ah-name">${esc(t.taskName)} <span class="muted" style="font-family:var(--mono)">${esc(t.taskId)}</span></span>
        <span class="trend-tag ${t.trend}">${esc(t.trendLabel)}</span>
      </div>
      <div class="align-versions">${t.versions.map(v => `
        <div class="version-cell">
          <div class="vc-ver">${esc(v.taskVersion)} <span class="badge ${v.comparable ? 'ok' : 'old'}">${esc(v.ruleVersion)}${v.comparable ? '' : '·不可比'}</span></div>
          <div class="vc-row"><span>所属周</span><span>${esc(v.weekId)}</span></div>
          <div class="vc-row"><span>记录 / 计划→实际</span><span>${v.sessions} 条 · ${v.plannedMin}→${v.actualMin}′</span></div>
          <div class="vc-row"><span>达成率</span><span>${v.adherencePct}%</span></div>
          <div class="vc-row"><span>中断 / 人均</span><span>${v.interruptionCount} 次 · ${v.avgInterruptionsPerSession}</span></div>
          <div class="vc-row"><span>评分</span><span>${v.score}</span></div>
        </div>`).join('')}
      </div>
    </div>`).join('');

  const effectCards = r.adjustmentEffects.map(e => `
    <div class="effect-card">
      <div class="ec-top">
        <span class="ec-adj">${esc(e.adjustment)}</span>
        <span class="verdict ${verdictClass(e.verdict)}">${esc(e.verdictLabel)}</span>
      </div>
      <div class="ec-flow">${esc(e.fromWeek)} → ${esc(e.toWeek || '下一周期')}${e.matchedLabel ? ` · 关联干扰：${esc(e.matchedLabel)}` : ''}</div>
      <p class="ec-detail">${esc(e.detail)}</p>
    </div>`).join('');

  const rawRows = r.rawSessions.map(s => {
    const rawReasons = (s.interruptions || []).map(i => esc(i.rawReason) + (i.count > 1 ? ` ×${i.count}` : '')).join('、') || '无中断';
    return `<tr>
      <td style="font-family:var(--mono)">${esc(s.date)}<br><span class="muted">${esc(s.id)}</span></td>
      <td>${esc(s.taskName)} · ${esc(s.taskVersion)}</td>
      <td>${s.plannedMin} → ${s.actualMin}′</td>
      <td style="text-align:left;white-space:normal;min-width:220px">${rawReasons}</td>
      <td><span class="badge ${s.ruleVersion === r.currentRuleVersion ? 'ok' : 'old'}">${esc(s.ruleVersion)}</span></td>
    </tr>`;
  }).join('');

  area.innerHTML = `
    <div class="card">
      <div class="card-head"><h2>合并概览</h2><span class="muted">生成于 ${esc(r.generatedAt.replace('T', ' ').slice(0, 19))}</span></div>
      <div class="report-summary">
        <div class="metric"><div class="m-label">合并周数</div><div class="m-value">${r.weekIds.length}</div><div class="m-sub">${r.weekIds.map(w => esc(w)).join(' / ')}</div></div>
        <div class="metric"><div class="m-label">原始记录保留</div><div class="m-value">${r.preservedRecordCount}</div><div class="m-sub">未改写、未删除</div></div>
        <div class="metric"><div class="m-label">归并原因类别</div><div class="m-value">${r.mergedReasons.length}</div><div class="m-sub">${r.distinctRawWording} 种原始写法</div></div>
        <div class="metric"><div class="m-label">识别重复写法</div><div class="m-value">${r.mergedDuplicateCount}</div><div class="m-sub">同义/重复原因合并</div></div>
      </div>
      <ul class="report-note-list">${notes}</ul>

      <div class="report-section-title">周度对比 <span class="count-pill">分数按各自规则口径</span></div>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>周</th><th>记录</th><th>计划(分)</th><th>实际(分)</th><th>达成率</th><th>中断</th><th>人均中断</th><th>评分 / 可比性</th></tr></thead>
          <tbody>${weekRows}</tbody>
        </table>
      </div>

      <div class="report-section-title">重复中断原因合并 <span class="count-pill">按归一化键去重</span></div>
      <div class="merge-grid">${mergedCards || '<p class="empty-note">所选周没有中断记录。</p>'}</div>

      <div class="report-section-title">按任务版本对齐 <span class="count-pill">同任务 v1 / v2 / v3 分开比较</span></div>
      ${alignCards || '<p class="empty-note">没有任务数据。</p>'}

      <div class="report-section-title">调整效果比较 <span class="count-pill">周复盘动作 → 下一周期指标</span></div>
      <div class="effect-list">${effectCards || '<p class="empty-note">所选周还没有保存的调整措施。</p>'}</div>

      <details class="raw-records">
        <summary>查看 ${r.preservedRecordCount} 条原始记录（中断原文原样保留）</summary>
        <div class="raw-body">
          <div class="table-wrap" style="margin:10px 0 0">
            <table class="data-table">
              <thead><tr><th>日期 / ID</th><th>任务版本</th><th>计划→实际</th><th>中断原文</th><th>评分规则</th></tr></thead>
              <tbody>${rawRows}</tbody>
            </table>
          </div>
        </div>
      </details>
    </div>`;
  area.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

/* ---------- bootstrap ---------- */

async function init() {
  bindTabs();
  bindForm();
  bindDurationChips();
  $('#fDate').value = todayInput();
  resetReasonRows();
  try {
    await refreshMeta();
    renderMetaChrome();
    renderRules();
    const weeks = state.meta.weeks;
    if (weeks.length) await selectWeek(weeks[weeks.length - 1].weekId);
  } catch (err) {
    toast('初始化失败：' + err.message, true);
  }
}

document.addEventListener('DOMContentLoaded', init);
// === app.js part 3 end ===
