'use strict';

/* ============================ 常量与状态 ============================ */
const KIND_LABEL = { missing: '缺失值', duplicate: '重复记录', format: '格式异常', outlier: '疑似异常数值' };
const STATE_LABEL = { active: '待处理', ignored: '已忽略', resolved: '已消失' };
const SEV_LABEL = { high: '高', medium: '中', low: '低' };

const state = {
  datasets: [],
  currentId: null,
  detail: null,
  issues: { items: [], total: 0, page: 1, pageSize: 20, counts: null },
  filters: { kind: '', state: 'open', q: '' },
  selected: new Set(),
  mappingDraft: null,
  fileMode: 'import',
};

/* ============================ 工具函数 ============================ */
function esc(value) {
  if (value === null || value === undefined) return '';
  return String(value).replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function fmtTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

function kindBadge(kind) {
  return `<span class="badge kind-${esc(kind)}">${esc(KIND_LABEL[kind] || kind)}</span>`;
}
function stateBadge(st) {
  return `<span class="badge ${esc(st)}">${esc(STATE_LABEL[st] || st)}</span>`;
}
function sevBadge(sev) {
  return `<span class="badge sev-${esc(sev || 'medium')}">${esc(SEV_LABEL[sev] || sev)}</span>`;
}

async function api(path, options = {}) {
  const opts = { method: options.method || 'GET', headers: {} };
  if (options.body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(options.body);
  }
  const resp = await fetch(path, opts);
  const text = await resp.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = { raw: text }; }
  if (!resp.ok) {
    const msg = (data && data.error) ? data.error : `请求失败（HTTP ${resp.status}）`;
    throw new Error(msg);
  }
  return data;
}

function toast(message, type = 'info', timeout = 3600) {
  const root = document.getElementById('toast-root');
  const el = document.createElement('div');
  el.className = `toast ${type}`;
  el.innerHTML = `<span>${esc(message)}</span>`;
  root.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; setTimeout(() => el.remove(), 320); }, timeout);
}

function openModal(contentHTML, { wide = false } = {}) {
  const root = document.getElementById('modal-root');
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.innerHTML = `<div class="modal ${wide ? 'wide' : ''}" role="dialog" aria-modal="true">${contentHTML}</div>`;
  root.appendChild(overlay);
  const close = () => overlay.remove();
  overlay.addEventListener('click', (e) => { if (e.target === overlay) close(); });
  overlay.querySelectorAll('[data-close]').forEach((btn) => btn.addEventListener('click', close));
  document.addEventListener('keydown', function escClose(e) {
    if (e.key === 'Escape') { close(); document.removeEventListener('keydown', escClose); }
  });
  return { overlay, close };
}

function confirmDialog(message) {
  return new Promise((resolve) => {
    let settled = false;
    const finish = (val) => { if (!settled) { settled = true; close(); resolve(val); } };
    const modal = openModal(`
      <div class="modal-head"><h3>请确认</h3><button class="modal-close" data-close>×</button></div>
      <div class="modal-body"><p style="margin:0;font-size:14px;line-height:1.7">${esc(message)}</p></div>
      <div class="modal-foot">
        <button class="btn" id="confirm-cancel">取消</button>
        <button class="btn primary" id="confirm-ok">确认</button>
      </div>`);
    const { close, overlay } = modal;
    document.getElementById('confirm-ok').addEventListener('click', () => finish(true));
    document.getElementById('confirm-cancel').addEventListener('click', () => finish(false));
    overlay.querySelector('.modal-close').addEventListener('click', () => finish(false));
    overlay.addEventListener('click', (e) => { if (e.target === overlay) finish(false); });
  });
}

function withBusy(btn, fn) {
  if (!btn) return fn();
  const original = btn.innerHTML;
  btn.disabled = true;
  btn.innerHTML = `<span class="spinner dark"></span> 处理中…`;
  return Promise.resolve()
    .then(fn)
    .catch((err) => { toast(err.message || String(err), 'error', 5200); throw err; })
    .finally(() => { btn.disabled = false; btn.innerHTML = original; });
}

/* ============================ 数据加载 ============================ */
async function loadDatasets(selectId) {
  const data = await api('/api/datasets');
  state.datasets = data.datasets || [];
  const sel = document.getElementById('dataset-select');
  sel.innerHTML = state.datasets.map((d) =>
    `<option value="${esc(d.id)}">${esc(d.name)}（${d.rowCount} 行 · ${d.counts.total} 问题）</option>`).join('');
  const wanted = selectId || state.currentId || (state.datasets[0] && state.datasets[0].id);
  state.currentId = wanted && state.datasets.some((d) => d.id === wanted) ? wanted : (state.datasets[0] && state.datasets[0].id);
  if (state.currentId) sel.value = state.currentId;
  await loadDataset();
}

async function loadDataset({ keepPage = false } = {}) {
  if (!state.currentId) { state.detail = null; return; }
  state.detail = await api(`/api/datasets/${encodeURIComponent(state.currentId)}`);
  document.getElementById('model-badge').textContent = `${state.detail.modelName} · 本地`;
  if (!keepPage) state.issues.page = 1;
  state.selected.clear();
  renderRunSummary();
  renderCards();
  renderMapping();
  renderRules();
  await loadIssues();
  if (document.querySelector('.tab.active')?.dataset.tab === 'audit') await loadAudit();
}

/* ============================ 标签页与全局绑定 ============================ */
function switchTab(name) {
  document.querySelectorAll('.tab').forEach((t) => t.classList.toggle('active', t.dataset.tab === name));
  document.querySelectorAll('.tab-panel').forEach((p) => p.classList.toggle('active', p.id === `tab-${name}`));
  if (name === 'audit') loadAudit();
  if (name === 'mapping') renderMapping();
  if (name === 'rules') renderRules();
}

function bindStatic() {
  document.querySelectorAll('.tab').forEach((t) => t.addEventListener('click', () => switchTab(t.dataset.tab)));
  document.getElementById('dataset-select').addEventListener('change', (e) => {
    state.currentId = e.target.value;
    state.filters = { kind: '', state: 'open', q: '' };
    document.getElementById('filter-kind').value = '';
    document.getElementById('filter-state').value = 'open';
    document.getElementById('filter-q').value = '';
    loadDataset();
  });

  document.getElementById('btn-import').addEventListener('click', openImportModal);
  document.getElementById('btn-reimport').addEventListener('click', () => {
    state.fileMode = 'reimport';
    document.getElementById('file-input').click();
  });
  document.getElementById('btn-reset').addEventListener('click', async () => {
    if (!await confirmDialog('将清空当前所有数据集、忽略记录与审计日志，并重新写入内置示例数据。确定继续吗？')) return;
    await api('/api/admin/reset', { method: 'POST' });
    toast('已重置为内置示例数据', 'success');
    await loadDatasets('ds_demo');
  });

  const fileInput = document.getElementById('file-input');
  fileInput.addEventListener('change', async () => {
    const file = fileInput.files && fileInput.files[0];
    fileInput.value = '';
    if (!file) return;
    const text = await file.text();
    try {
      if (state.fileMode === 'import') {
        const created = await api('/api/datasets', { body: { name: file.name, csv: text } });
        toast(`导入成功：${created.revision.rowCount} 行、${created.revision.header.length} 列，发现 ${created.counts.total} 个问题`, 'success', 5200);
        await loadDatasets(created.id);
        switchTab('issues');
      } else {
        const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/reimport`,
          { body: { name: file.name, csv: text } });
        toast(`重新导入完成：重跑 ${res.run.reranRules} 条、复用 ${res.run.reusedRules} 条规则；当前 ${res.run.totalIssues} 个问题`, 'success', 6000);
        await loadDataset();
        switchTab('mapping');
      }
    } catch (err) {
      toast('导入失败：' + err.message, 'error', 6000);
    }
  });

  document.getElementById('filter-kind').addEventListener('change', (e) => { state.filters.kind = e.target.value; state.issues.page = 1; loadIssues(); });
  document.getElementById('filter-state').addEventListener('change', (e) => { state.filters.state = e.target.value; state.issues.page = 1; loadIssues(); });
  let qTimer = null;
  document.getElementById('filter-q').addEventListener('input', (e) => {
    clearTimeout(qTimer);
    qTimer = setTimeout(() => { state.filters.q = e.target.value; state.issues.page = 1; loadIssues(); }, 250);
  });
  document.getElementById('page-prev').addEventListener('click', () => { if (state.issues.page > 1) { state.issues.page--; loadIssues(); } });
  document.getElementById('page-next').addEventListener('click', () => {
    if (state.issues.page * state.issues.pageSize < state.issues.total) { state.issues.page++; loadIssues(); }
  });
  document.getElementById('check-all').addEventListener('change', toggleSelectAll);
  document.getElementById('btn-bulk-ignore').addEventListener('click', openBulkIgnoreModal);
  document.getElementById('btn-export-csv').addEventListener('click', () => exportIssues('csv'));
  document.getElementById('btn-export-json').addEventListener('click', () => exportIssues('json'));

  document.getElementById('btn-run').addEventListener('click', (e) => runChecks(e.currentTarget, false));
  document.getElementById('btn-run-force').addEventListener('click', (e) => runChecks(e.currentTarget, true));
  document.getElementById('btn-run-plan').addEventListener('click', showPlan);
  document.getElementById('btn-ai-summary').addEventListener('click', showMockSummary);

  document.getElementById('btn-save-mapping').addEventListener('click', saveMapping);
  document.getElementById('btn-autofill-mapping').addEventListener('click', () => { state.mappingDraft = null; renderMapping(); toast('已恢复为服务器自动匹配结果', 'info'); });
  document.getElementById('btn-new-rule').addEventListener('click', openRuleModal);
  document.getElementById('btn-refresh-audit').addEventListener('click', loadAudit);
}

/* ============================ 结果卡片与运行面板 ============================ */
function renderCards() {
  const c = state.detail?.counts;
  const box = document.getElementById('summary-cards');
  if (!c) { box.innerHTML = ''; return; }
  const cards = [
    { key: '', cls: 'kind-total', label: '未解决问题总数', num: c.total, sub: `待处理 ${c.active} · 已忽略 ${c.ignored}`, icon: '●' },
    { key: 'missing', cls: 'kind-missing', label: '缺失值', num: c.byKind.missing || 0, sub: '空单元格 / 缺失标记', icon: '○' },
    { key: 'duplicate', cls: 'kind-duplicate', label: '重复记录', num: c.byKind.duplicate || 0, sub: '整行或关键字段重复', icon: '⧉' },
    { key: 'format', cls: 'kind-format', label: '格式异常', num: c.byKind.format || 0, sub: '邮箱/手机/日期/正则等', icon: '∷' },
    { key: 'outlier', cls: 'kind-outlier', label: '疑似异常数值', num: c.byKind.outlier || 0, sub: 'IQR / Z-Score 离群', icon: '📈' },
  ];
  box.innerHTML = cards.map((card) => {
    const active = state.filters.kind === card.key;
    return `<div class="card ${card.cls} ${active ? 'active' : ''}" data-kind="${card.key}" role="button" tabindex="0">
      <div class="card-label"><span class="dot"></span>${card.label}</div>
      <div class="card-num">${card.num}</div>
      <div class="card-sub">${card.sub}</div>
    </div>`;
  }).join('');
  box.querySelectorAll('.card').forEach((el) => {
    const apply = () => {
      state.filters.kind = el.dataset.kind;
      document.getElementById('filter-kind').value = state.filters.kind;
      state.issues.page = 1;
      renderCards();
      loadIssues();
    };
    el.addEventListener('click', apply);
    el.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); apply(); } });
  });
}

function renderRunSummary() {
  const el = document.getElementById('run-summary');
  const d = state.detail;
  if (!d) { el.textContent = '暂无数据'; return; }
  const last = d.runs && d.runs.length ? d.runs[d.runs.length - 1] : null;
  const rev = d.revision || {};
  if (!last) {
    el.innerHTML = `数据集 <strong>${esc(d.name)}</strong>（${rev.rowCount || 0} 行 / ${(rev.header || []).length} 列）尚未执行检查。`;
    return;
  }
  const triggerLabel = { import: '导入', reimport: '重新导入', mapping: '映射变更', field: '字段变更', rule: '规则变更', manual: '手动检查', seed: '初始化', reset: '重置' }[last.trigger] || last.trigger;
  el.innerHTML = `数据集 <strong>${esc(d.name)}</strong> · ${esc(rev.filename || '')}（${rev.rowCount || 0} 行 / ${(rev.header || []).length} 列）<br>
    最近检查：<strong>${fmtTime(last.at)}</strong>（触发：${esc(triggerLabel)}${last.force ? ' · 强制全量' : ''}）｜
    重跑规则 <strong style="color:var(--brand)">${last.reranRules}</strong> ·
    复用 <strong style="color:var(--green)">${last.reusedRules}</strong> ·
    跳过 ${last.skippedRules}｜当前问题 <strong>${last.totalIssues}</strong> 个`;
}

async function runChecks(btn, force) {
  await withBusy(btn, async () => {
    const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/run`, {
      method: 'POST', body: { force, trigger: force ? 'manual-force' : 'manual' },
    });
    const r = res.run;
    toast(`${force ? '全量重跑' : '增量检查'}完成：重跑 ${r.reranRules} 条、复用 ${r.reusedRules} 条规则，问题 ${r.totalIssues} 个`,
      r.reranRules > 0 ? 'success' : 'info', 5200);
    await loadDataset({ keepPage: true });
    renderPlanEntries(res.plan);
    document.getElementById('plan-box').classList.remove('hidden');
  });
}

async function showPlan() {
  const box = document.getElementById('plan-box');
  box.classList.remove('hidden');
  box.innerHTML = '<div class="hint">正在计算增量计划…</div>';
  const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/run-plan`);
  renderPlanEntries(res.plan);
}

function renderPlanEntries(plan) {
  const box = document.getElementById('plan-box');
  if (!plan || !plan.length) { box.innerHTML = ''; return; }
  const willRun = plan.filter((p) => p.willRun).length;
  box.innerHTML = `<div class="hint" style="margin-bottom:8px">增量计划：<strong>${willRun}</strong> 条规则将重跑，<strong>${plan.length - willRun}</strong> 条复用缓存结果（指纹一致）。</div>
    <div class="plan-grid">${plan.map((p) => `
      <div class="plan-item">
        <span class="badge ${p.willRun ? 'ran' : (p.code === 'disabled' ? 'skipped' : 'reused')}">${p.willRun ? '重跑' : (p.code === 'disabled' ? '跳过' : '复用')}</span>
        <div style="min-width:0">
          <div class="p-name" title="${esc(p.name)}">${esc(p.name)}</div>
          <div class="p-reason" title="${esc(p.reason)}">${esc(p.reason)}</div>
        </div>
      </div>`).join('')}</div>`;
}

/* ============================ 问题列表 ============================ */
async function loadIssues() {
  if (!state.currentId) return;
  const f = state.filters;
  const params = new URLSearchParams({
    kind: f.kind, state: f.state, q: f.q,
    page: String(state.issues.page), pageSize: String(state.issues.pageSize),
  });
  const data = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/issues?${params}`);
  state.issues.items = data.items || [];
  state.issues.total = data.total || 0;
  if (data.counts) { state.detail = state.detail || {}; state.detail.counts = data.counts; renderCards(); }
  renderIssuesTable();
  renderPager();
}

function ruleMap() {
  const m = {};
  (state.detail?.rules || []).forEach((r) => { m[r.id] = r; });
  return m;
}

function renderIssuesTable() {
  const tbody = document.getElementById('issues-tbody');
  const items = state.issues.items;
  const rules = ruleMap();
  if (!items.length) {
    tbody.innerHTML = `<tr class="empty-row"><td colspan="9">没有符合筛选条件的问题。可尝试切换状态筛选或清空搜索。</td></tr>`;
    syncSelectionUI();
    return;
  }
  tbody.innerHTML = items.map((iss) => {
    const rule = rules[iss.ruleId];
    const checked = state.selected.has(iss.key) ? 'checked' : '';
    const rowCls = iss.state === 'ignored' ? 'row-ignored' : (iss.state === 'resolved' ? 'row-resolved' : '');
    const fieldCell = iss.fieldId
      ? `<div class="field-name">${esc(iss.fieldName || '—')}</div><div class="field-id" title="${esc(iss.fieldId)}">${esc(iss.fieldId)}</div>`
      : `<div class="field-name">记录级</div><div class="field-id">（整行）</div>`;
    const actionBtn = iss.state === 'ignored'
      ? `<button class="btn link" data-action="unignore" data-key="${esc(iss.key)}">取消忽略</button>`
      : (iss.state === 'active' ? `<button class="btn link" data-action="ignore" data-key="${esc(iss.key)}">忽略</button>` : '');
    return `<tr class="${rowCls}" data-key="${esc(iss.key)}">
      <td class="col-check"><input type="checkbox" class="row-check" data-key="${esc(iss.key)}" ${checked} aria-label="选择问题" /></td>
      <td>${stateBadge(iss.state)}${iss.ignored ? `<div class="field-id" title="${esc(iss.ignored.reason)}" style="color:var(--green);max-width:90px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">理由已留痕</div>` : ''}</td>
      <td>${kindBadge(iss.kind)}<div style="margin-top:4px">${sevBadge(iss.severity)}</div></td>
      <td>
        <div class="loc-main">第 ${iss.rowIndex + 1} 条数据</div>
        <div class="loc-sub">CSV 第 ${iss.lineNo} 行${iss.columnIndex >= 0 ? ` · 列 ${iss.columnIndex + 1}` : ''}</div>
      </td>
      <td class="col-field">${fieldCell}</td>
      <td class="col-value"><span class="cell-value" title="${esc(iss.value)}">${esc(iss.value === '' ? '（空）' : (iss.value || '—'))}</span></td>
      <td class="msg-text">
        <div class="msg-title">${esc(iss.title)}</div>
        <div class="msg-body">${esc(iss.message)}</div>
        ${iss.expected ? `<div class="msg-body" style="color:var(--brand-dark);margin-top:3px">建议：${esc(iss.expected)}</div>` : ''}
        ${iss.state === 'ignored' && iss.ignored ? `<div class="audit-reason" style="margin-top:6px">忽略理由：${esc(iss.ignored.reason)}<br><span style="opacity:.75">${esc(iss.ignored.actor)} · ${fmtTime(iss.ignored.at)}</span></div>` : ''}
      </td>
      <td class="col-rule">
        <div class="rule-name">${esc(rule ? rule.name : iss.ruleId)}</div>
        <div class="rule-ver">${esc(iss.ruleId)} · v${iss.ruleVersion}</div>
      </td>
      <td class="col-actions">
        <div class="row-actions">
          <button class="btn link" data-action="insight" data-key="${esc(iss.key)}">✦ AI 解读</button>
          ${actionBtn}
        </div>
      </td>
    </tr>`;
  }).join('');
  syncSelectionUI();
}

function renderPager() {
  const { total, page, pageSize } = state.issues;
  const pages = Math.max(1, Math.ceil(total / pageSize));
  document.getElementById('pager-info').textContent = `共 ${total} 个问题 · 第 ${page}/${pages} 页`;
  document.getElementById('page-num').textContent = `${page} / ${pages}`;
  document.getElementById('page-prev').disabled = page <= 1;
  document.getElementById('page-next').disabled = page >= pages;
}

function toggleSelectAll(e) {
  const checked = e.target.checked;
  state.issues.items.forEach((iss) => {
    if (checked) state.selected.add(iss.key); else state.selected.delete(iss.key);
  });
  document.querySelectorAll('.row-check').forEach((cb) => { cb.checked = checked; });
  syncSelectionUI();
}

function syncSelectionUI() {
  const count = state.selected.size;
  document.getElementById('selected-count').textContent = count;
  document.getElementById('btn-bulk-ignore').classList.toggle('hidden', count === 0);
  const all = document.getElementById('check-all');
  const pageKeys = state.issues.items.map((i) => i.key);
  all.checked = pageKeys.length > 0 && pageKeys.every((k) => state.selected.has(k));
  all.indeterminate = !all.checked && pageKeys.some((k) => state.selected.has(k));
  document.querySelectorAll('.row-check').forEach((cb) => {
    cb.checked = state.selected.has(cb.dataset.key);
  });
}

document.getElementById('issues-tbody')?.addEventListener('change', (e) => {
  const cb = e.target.closest('.row-check');
  if (!cb) return;
  if (cb.checked) state.selected.add(cb.dataset.key); else state.selected.delete(cb.dataset.key);
  syncSelectionUI();
});

document.getElementById('issues-tbody')?.addEventListener('click', (e) => {
  const btn = e.target.closest('button[data-action]');
  if (!btn) return;
  const key = btn.dataset.key;
  if (btn.dataset.action === 'ignore') openIgnoreModal(key);
  if (btn.dataset.action === 'unignore') unignoreIssue(key);
  if (btn.dataset.action === 'insight') openInsightModal(key);
});

/* ============================ 忽略 / 取消忽略 ============================ */
function findIssue(key) {
  return state.issues.items.find((i) => i.key === key) || null;
}

function issueContextHTML(iss) {
  return `<div class="issue-context">
    <div class="ctx-line"><span class="ctx-k">类别</span><span>${kindBadge(iss.kind)} ${esc(iss.title)}</span></div>
    <div class="ctx-line"><span class="ctx-k">位置</span><span>第 ${iss.rowIndex + 1} 条数据 / CSV 第 ${iss.lineNo} 行${iss.fieldName ? ' · 字段「' + esc(iss.fieldName) + '」' : ' · 记录级'}</span></div>
    <div class="ctx-line"><span class="ctx-k">原始值</span><span style="font-family:var(--mono);word-break:break-all">${esc(iss.value === '' ? '（空）' : iss.value)}</span></div>
    <div class="ctx-line"><span class="ctx-k">描述</span><span>${esc(iss.message)}</span></div>
  </div>`;
}

function openIgnoreModal(key) {
  const iss = findIssue(key);
  if (!iss) { toast('该问题不在当前页，请刷新列表', 'error'); return; }
  const modal = openModal(`
    <div class="modal-head"><h3>忽略问题（理由将审计留痕）</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body">
      ${issueContextHTML(iss)}
      <div class="form-row">
        <label for="ignore-reason">忽略理由（必填，会随问题与审计日志永久保留）</label>
        <textarea id="ignore-reason" placeholder="例如：已与业务确认该值为真实大额订单 / 内部测试数据 / 历史编码有效…"></textarea>
      </div>
    </div>
    <div class="modal-foot">
      <button class="btn" data-close>取消</button>
      <button class="btn primary" id="ignore-confirm">确认忽略</button>
    </div>`);
  const ta = document.getElementById('ignore-reason');
  setTimeout(() => ta.focus(), 50);
  document.getElementById('ignore-confirm').addEventListener('click', async (e) => {
    const reason = ta.value.trim();
    if (!reason) { toast('请填写忽略理由', 'error'); ta.focus(); return; }
    await withBusy(e.currentTarget, async () => {
      await api(`/api/datasets/${encodeURIComponent(state.currentId)}/issues/${encodeURIComponent(key)}/ignore`,
        { method: 'POST', body: { reason, actor: '当前用户' } });
      modal.close();
      toast('已忽略，理由已写入审计日志', 'success');
      await loadDataset({ keepPage: true });
    }).catch(() => {});
  });
}

async function unignoreIssue(key) {
  try {
    await api(`/api/datasets/${encodeURIComponent(state.currentId)}/issues/${encodeURIComponent(key)}/unignore`, { method: 'POST' });
    toast('已取消忽略，问题恢复为待处理', 'success');
    await loadDataset({ keepPage: true });
  } catch (err) { toast(err.message, 'error'); }
}

function openBulkIgnoreModal() {
  const keys = Array.from(state.selected);
  if (!keys.length) return;
  const modal = openModal(`
    <div class="modal-head"><h3>批量忽略 ${keys.length} 个问题</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body">
      <p class="hint" style="margin-top:0">选中的问题将使用同一条忽略理由；每个问题的忽略记录与操作事件都会进入审计日志。</p>
      <div class="form-row">
        <label for="bulk-reason">统一忽略理由（必填）</label>
        <textarea id="bulk-reason" placeholder="例如：本批为已知测试数据，由数据负责人确认无需处理"></textarea>
      </div>
    </div>
    <div class="modal-foot">
      <button class="btn" data-close>取消</button>
      <button class="btn primary" id="bulk-confirm">批量忽略</button>
    </div>`);
  const ta = document.getElementById('bulk-reason');
  setTimeout(() => ta.focus(), 50);
  document.getElementById('bulk-confirm').addEventListener('click', async (e) => {
    const reason = ta.value.trim();
    if (!reason) { toast('请填写统一忽略理由', 'error'); return; }
    await withBusy(e.currentTarget, async () => {
      const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/issues/ignore-bulk`,
        { method: 'POST', body: { keys, reason, actor: '当前用户' } });
      modal.close();
      state.selected.clear();
      toast(`已批量忽略 ${res.ignored} 个问题`, 'success');
      await loadDataset({ keepPage: true });
    }).catch(() => {});
  });
}

/* ============================ 本地 Mock AI 解读 / 摘要 ============================ */
function openInsightModal(key) {
  const iss = findIssue(key);
  const modal = openModal(`
    <div class="modal-head"><h3>✦ 问题解读（本地 Mock 模型）</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body">
      ${iss ? issueContextHTML(iss) : ''}
      <div id="insight-body"><div class="hint"><span class="spinner dark"></span> 正在调用本地 Mock 模型…</div></div>
    </div>
    <div class="modal-foot"><button class="btn primary" data-close>关闭</button></div>` , { wide: true });
  api('/api/mock/insight', { method: 'POST', body: { datasetId: state.currentId, issueKey: key } })
    .then((res) => {
      const o = res.insight;
      const body = document.getElementById('insight-body');
      if (!body) return;
      body.innerHTML = `
        <div class="insight-text">${esc(o.text)}</div>
        <ul class="suggestions">${o.suggestions.map((s) => `<li>${esc(s)}</li>`).join('')}</ul>
        <div class="mock-meta">
          <span>模型：${esc(o.model)}</span><span>置信度：${(o.confidence * 100).toFixed(0)}%</span>
          <span>Tokens：${o.tokensIn} → ${o.tokensOut}</span><span>耗时：${o.latencyMs}ms（本地）</span>
        </div>`;
    })
    .catch((err) => {
      const body = document.getElementById('insight-body');
      if (body) body.innerHTML = `<div class="run-result rr-err">Mock 解读失败：${esc(err.message)}</div>`;
    });
}

function showMockSummary() {
  const modal = openModal(`
    <div class="modal-head"><h3>✦ 数据质量摘要（本地 Mock 模型）</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body"><div id="summary-body"><div class="hint"><span class="spinner dark"></span> 正在生成本地 Mock 摘要…</div></div></div>
    <div class="modal-foot"><button class="btn primary" data-close>关闭</button></div>`, { wide: true });
  api('/api/mock/summary', { method: 'POST', body: { datasetId: state.currentId } })
    .then((res) => {
      const o = res.summary;
      const body = document.getElementById('summary-body');
      if (!body) return;
      body.innerHTML = `<div class="insight-text">${esc(o.text)}</div>
        <h4 style="margin:14px 0 6px">建议处理优先级</h4>
        <ul class="suggestions">${o.priorities.map((p) => `<li>${esc(p)}</li>`).join('')}</ul>
        <div class="mock-meta"><span>模型：${esc(o.model)}</span><span>Tokens：${o.tokensIn} → ${o.tokensOut}</span><span>耗时：${o.latencyMs}ms（本地，无网络）</span></div>`;
    })
    .catch((err) => { const b = document.getElementById('summary-body'); if (b) b.innerHTML = `<div class="run-result rr-err">摘要生成失败：${esc(err.message)}</div>`; });
}

/* ============================ 导出 ============================ */
async function exportIssues(format) {
  const url = `/api/datasets/${encodeURIComponent(state.currentId)}/export?format=${format}`;
  try {
    const resp = await fetch(url);
    if (!resp.ok) {
      let msg = `导出失败（HTTP ${resp.status}）`;
      try { const j = await resp.json(); msg = j.error || msg; } catch {}
      throw new Error(msg);
    }
    const blob = await resp.blob();
    const disp = resp.headers.get('Content-Disposition') || '';
    const m = disp.match(/filename="?([^"]+)"?/);
    const filename = m ? m[1] : `quality-issues.${format}`;
    const link = document.createElement('a');
    link.href = URL.createObjectURL(blob);
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(link.href), 4000);
    toast(`已导出 ${filename}（含状态与忽略理由）`, 'success');
  } catch (err) { toast(err.message, 'error', 5000); }
}

/* ============================ 导入弹窗 ============================ */
function openImportModal() {
  const modal = openModal(`
    <div class="modal-head"><h3>导入 CSV 表格</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body">
      <div class="drop-zone" id="drop-zone" tabindex="0">
        <div class="dz-icon">⬆</div>
        <p><strong>点击选择</strong> 或将 CSV 文件拖拽到此处</p>
        <p class="hint" style="margin:4px 0 0">支持逗号 / 分号 / Tab / 竖线分隔，UTF-8 编码，最大 12MB</p>
        <input type="file" id="import-file" accept=".csv,text/csv" class="hidden" />
        <div class="file-name" id="import-file-name"></div>
      </div>
      <p style="margin:14px 0 0">没有文件？
        <button class="btn link" id="load-sample">载入内置示例客户表（含四类典型问题）</button>
      </p>
    </div>
    <div class="modal-foot">
      <button class="btn" data-close>取消</button>
      <button class="btn primary" id="import-confirm" disabled>开始检查</button>
    </div>`);
  const fileInput = document.getElementById('import-file');
  const zone = document.getElementById('drop-zone');
  const nameEl = document.getElementById('import-file-name');
  const confirmBtn = document.getElementById('import-confirm');
  let chosen = null;

  const pick = (file) => {
    if (!file) return;
    chosen = file;
    nameEl.textContent = `已选择：${file.name}（${(file.size / 1024).toFixed(1)} KB）`;
    confirmBtn.disabled = false;
  };
  zone.addEventListener('click', (e) => { if (e.target.tagName !== 'BUTTON') fileInput.click(); });
  zone.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); fileInput.click(); } });
  fileInput.addEventListener('click', (e) => e.stopPropagation());
  fileInput.addEventListener('change', () => pick(fileInput.files[0]));
  ['dragover', 'dragenter'].forEach((ev) => zone.addEventListener(ev, (e) => { e.preventDefault(); zone.classList.add('drag'); }));
  ['dragleave', 'drop'].forEach((ev) => zone.addEventListener(ev, (e) => { e.preventDefault(); zone.classList.remove('drag'); }));
  zone.addEventListener('drop', (e) => pick(e.dataTransfer.files[0]));

  const submitCSV = async (name, text) => {
    await withBusy(confirmBtn, async () => {
      const created = await api('/api/datasets', { body: { name, csv: text } });
      modal.close();
      toast(`导入成功：${created.revision.rowCount} 行、${created.revision.header.length} 列，发现 ${created.counts.total} 个问题`, 'success', 5200);
      await loadDatasets(created.id);
      switchTab('issues');
    }).catch(() => {});
  };
  confirmBtn.addEventListener('click', () => { if (chosen) chosen.text().then((t) => submitCSV(chosen.name, t)); });
  document.getElementById('load-sample').addEventListener('click', async (e) => {
    const btn = e.currentTarget;
    btn.disabled = true;
    try {
      const resp = await fetch('sample.csv');
      const text = await resp.text();
      await submitCSV('客户订单示例.csv', text);
    } catch (err) { toast('示例加载失败：' + err.message, 'error'); btn.disabled = false; }
  });
}

/* ============================ 字段映射 ============================ */
const FIELD_TYPES = [
  ['string', '文本 string'], ['integer', '整数 integer'], ['number', '数值 number'],
  ['boolean', '布尔 boolean'], ['date', '日期 date'], ['email', '邮箱 email'], ['phone', '手机号 phone'],
];

function fieldTypeLabel(t) {
  const found = FIELD_TYPES.find(([v]) => v === t);
  return found ? found[1] : t;
}

function ensureMappingDraft() {
  const d = state.detail;
  if (!d || !d.mapping || !d.revision) return null;
  if (state.mappingDraft) return state.mappingDraft;
  const fieldByID = Object.fromEntries((d.fields || []).map((f) => [f.id, f]));
  state.mappingDraft = d.mapping.entries.map((e) => {
    const f = e.fieldId ? fieldByID[e.fieldId] : null;
    return {
      columnIndex: e.columnIndex,
      columnName: e.columnName,
      bind: e.fieldId || '',
      type: f ? f.type : 'string',
      createName: e.columnName,
      createType: 'string',
    };
  });
  return state.mappingDraft;
}

function columnPreviewText(d, colIndex) {
  const rows = d.revision.preview || [];
  for (const r of rows) {
    const v = r.cells && r.cells[colIndex];
    if (v !== undefined && v.trim() !== '') return v;
  }
  return '—';
}

function renderMapping() {
  const d = state.detail;
  const tbody = document.getElementById('mapping-tbody');
  const meta = document.getElementById('mapping-meta');
  if (!d || !d.mapping || !d.revision) { tbody.innerHTML = ''; meta.innerHTML = ''; return; }
  const draft = ensureMappingDraft();
  const fieldOptions = (selected) => (d.fields || []).map((f) =>
    `<option value="${esc(f.id)}" ${f.id === selected ? 'selected' : ''}>${esc(f.name)}（${esc(f.type)} · ${esc(f.id.slice(0, 10))}…）</option>`).join('');

  meta.innerHTML = `当前版本：<b>${esc(d.revision.filename)}</b> · 映射版本 <b>v${d.mapping.version}</b> ·
    ${d.revision.rowCount} 行 × ${d.revision.header.length} 列 · 已注册稳定字段 <b>${d.fields.length}</b> 个`;

  tbody.innerHTML = draft.map((row, idx) => {
    const isCreate = row.bind === '__create__';
    const typeDisabled = !row.bind || isCreate ? '' : '';
    const typeValue = isCreate ? row.createType : row.type;
    return `<tr data-idx="${idx}">
      <td>${row.columnIndex + 1}</td>
      <td><strong>${esc(row.columnName)}</strong></td>
      <td><span class="preview-cell" title="${esc(columnPreviewText(d, row.columnIndex))}">${esc(columnPreviewText(d, row.columnIndex))}</span></td>
      <td>
        <select class="bind-select" aria-label="绑定稳定字段">
          <option value="" ${row.bind === '' ? 'selected' : ''}>— 不映射（跳过字段规则）—</option>
          ${fieldOptions(row.bind.startsWith('fld_') ? row.bind : '')}
          <option value="__create__" ${isCreate ? 'selected' : ''}>＋ 新建稳定字段…</option>
        </select>
        <div class="create-box ${isCreate ? '' : 'hidden'}" style="margin-top:6px;display:flex;gap:6px">
          <input type="text" class="create-name" value="${esc(row.createName)}" placeholder="新字段名称" style="flex:1;min-width:0;padding:6px 8px;border:1px solid var(--line);border-radius:7px;font-size:12.5px" />
          <select class="create-type" style="padding:6px 8px;border:1px solid var(--line);border-radius:7px;font-size:12.5px">
            ${FIELD_TYPES.map(([v, label]) => `<option value="${v}" ${row.createType === v ? 'selected' : ''}>${label}</option>`).join('')}
          </select>
        </div>
      </td>
      <td>
        <select class="type-select" ${!row.bind || isCreate ? 'disabled' : ''} aria-label="字段类型">
          ${FIELD_TYPES.map(([v, label]) => `<option value="${v}" ${typeValue === v ? 'selected' : ''}>${label}</option>`).join('')}
        </select>
      </td>
      <td class="fid-cell">${row.bind && row.bind.startsWith('fld_') ? esc(row.bind) : (isCreate ? '保存后生成' : '—')}</td>
    </tr>`;
  }).join('');
  updateMappingDirty();
}

function updateMappingDirty() {
  const d = state.detail;
  const draft = state.mappingDraft;
  const hint = document.getElementById('mapping-dirty');
  if (!d || !draft || !d.mapping) { hint?.classList.add('hidden'); return; }
  const serverByCol = Object.fromEntries(d.mapping.entries.map((e) => [e.columnIndex, e]));
  const fieldByID = Object.fromEntries((d.fields || []).map((f) => [f.id, f]));
  let dirty = false;
  draft.forEach((row) => {
    const srv = serverByCol[row.columnIndex];
    const srvField = srv ? srv.fieldId : '';
    if (row.bind === '__create__' || (row.bind || '') !== (srvField || '')) dirty = true;
    if (row.bind && row.bind.startsWith('fld_') && fieldByID[row.bind] && fieldByID[row.bind].type !== row.type) dirty = true;
  });
  hint?.classList.toggle('hidden', !dirty);
}

document.getElementById('mapping-tbody')?.addEventListener('change', (e) => {
  const tr = e.target.closest('tr[data-idx]');
  if (!tr || !state.mappingDraft) return;
  const idx = Number(tr.dataset.idx);
  const row = state.mappingDraft[idx];
  if (e.target.classList.contains('bind-select')) {
    row.bind = e.target.value;
    if (row.bind === '__create__') {
      row.createName = row.columnName;
    } else if (row.bind) {
      const f = state.detail.fields.find((x) => x.id === row.bind);
      if (f) row.type = f.type;
    }
    renderMapping();
  } else if (e.target.classList.contains('type-select')) {
    row.type = e.target.value;
    updateMappingDirty();
  } else if (e.target.classList.contains('create-type')) {
    row.createType = e.target.value;
    updateMappingDirty();
  }
});
document.getElementById('mapping-tbody')?.addEventListener('input', (e) => {
  const tr = e.target.closest('tr[data-idx]');
  if (!tr || !state.mappingDraft) return;
  const row = state.mappingDraft[Number(tr.dataset.idx)];
  if (e.target.classList.contains('create-name')) row.createName = e.target.value;
});

async function saveMapping() {
  const draft = ensureMappingDraft();
  if (!draft) return;
  const entries = [];
  const types = {};
  for (const row of draft) {
    if (row.bind === '__create__') {
      const name = row.createName.trim() || row.columnName;
      entries.push({ columnIndex: row.columnIndex, fieldId: '', createName: name, type: row.createType });
    } else if (row.bind) {
      entries.push({ columnIndex: row.columnIndex, fieldId: row.bind });
      const f = state.detail.fields.find((x) => x.id === row.bind);
      if (f && row.type !== f.type) types[row.bind] = row.type;
    } else {
      entries.push({ columnIndex: row.columnIndex, fieldId: '' });
    }
  }
  const btn = document.getElementById('btn-save-mapping');
  const resultBox = document.getElementById('mapping-result');
  await withBusy(btn, async () => {
    const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/mapping`, {
      method: 'PUT', body: { entries, types, actor: '当前用户' },
    });
    state.mappingDraft = null;
    const r = res.run;
    const ranNames = r.rules.filter((x) => x.status === 'ran').map((x) => x.name);
    resultBox.innerHTML = `<div class="rr-box rr-ok">
      映射已保存（v${res.mapping.version}）。增量重跑 <b>${r.reranRules}</b> 条规则、复用 <b>${r.reusedRules}</b> 条；
      ${ranNames.length ? `重跑规则：${ranNames.map(esc).join('、')}` : '所有规则指纹一致，全部复用。'}<br>
      稳定字段标识保持不变，已忽略问题的理由继续保留。</div>`;
    toast(`映射已保存：重跑 ${r.reranRules} 条、复用 ${r.reusedRules} 条`, 'success', 5200);
    await loadDataset({ keepPage: true });
  }).catch((err) => {
    resultBox.innerHTML = `<div class="rr-box rr-err">保存失败：${esc(err.message)}</div>`;
  });
}

/* ============================ 规则与版本 ============================ */
function ruleConfigSummary(rule) {
  const c = rule.config || {};
  switch (rule.kind) {
    case 'missing':
      return `缺失标记：${(c.missingTokens || []).join('、') || '默认标记集'}`;
    case 'duplicate': {
      const keys = (c.keyFieldIds || []).map((id) => fieldNameById(id)).filter(Boolean);
      return `重复键：${keys.length ? keys.join('、') : '整行全部列'}；忽略大小写：${c.caseSensitive ? '否' : '是'}；去空格：${c.trimSpace ? '是' : '否'}`;
    }
    case 'format':
      return `格式：${c.formatType}${c.pattern ? `；正则 ${c.pattern}` : ''}${c.dateLayout ? `；日期布局 ${c.dateLayout}` : ''}`;
    case 'outlier':
      return `方法：${c.method === 'zscore' ? 'Z-Score' : 'IQR'}；灵敏度：${c.sensitivity}`;
    default:
      return '';
  }
}

function fieldNameById(id) {
  const f = (state.detail?.fields || []).find((x) => x.id === id);
  return f ? f.name : id;
}

function renderRules() {
  const box = document.getElementById('rules-list');
  const d = state.detail;
  if (!d) { box.innerHTML = ''; return; }
  const states = d.runStates || {};
  box.innerHTML = (d.rules || []).map((rule) => {
    const rs = states[rule.id];
    const boundNames = (rule.fieldIds || []).map(fieldNameById).filter(Boolean);
    const last = rule.lastRunAt ? fmtTime(rule.lastRunAt) : (rs ? fmtTime(rs.ranAt) : '未执行');
    const runBadge = rs
      ? `<span class="badge ${rs.status === 'ran' ? 'ran' : 'reused'}">上次${rs.status === 'ran' ? '重跑' : '复用'} · ${rs.issueCount} 问题</span>`
      : '<span class="badge skipped">未执行</span>';
    return `<div class="rule-card ${rule.enabled ? '' : 'disabled'}" data-rule-id="${esc(rule.id)}">
      <div class="rule-top">
        ${kindBadge(rule.kind)}
        <span class="rule-name" title="${esc(rule.name)}">${esc(rule.name)}</span>
        <span class="badge ran">v${rule.version}</span>
        <label class="switch" title="启用 / 停用">
          <input type="checkbox" class="rule-enabled" ${rule.enabled ? 'checked' : ''} data-rule-id="${esc(rule.id)}" />
          <span class="track"></span>
        </label>
      </div>
      <div class="rule-meta">
        <span>绑定字段：${boundNames.length ? boundNames.map(esc).join('、') : '全部已映射字段'}</span>
        <span class="rule-config">${esc(ruleConfigSummary(rule))}</span>
        <span>最近执行：${last}${rs && rs.durationMs ? ` · 耗时 ${rs.durationMs}ms` : ''} · 扫描 ${rs ? rs.scannedCells : 0} 单元格</span>
        <span>${runBadge}${rule.builtin ? '<span class="badge reused">内置规则</span>' : '<span class="badge reused">自定义</span>'}</span>
      </div>
      <div class="rule-foot">
        <button class="btn small" data-rule-action="edit" data-rule-id="${esc(rule.id)}">编辑 / 升版本</button>
        <button class="btn small" data-rule-action="issues" data-rule-id="${esc(rule.id)}">查看该类问题</button>
        ${rule.builtin ? '' : `<button class="btn small danger-soft" data-rule-action="delete" data-rule-id="${esc(rule.id)}">删除</button>`}
      </div>
    </div>`;
  }).join('');
}

document.getElementById('rules-list')?.addEventListener('change', async (e) => {
  const cb = e.target.closest('.rule-enabled');
  if (!cb) return;
  const ruleId = cb.dataset.ruleId;
  try {
    const res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/rules/${encodeURIComponent(ruleId)}`,
      { method: 'PUT', body: { enabled: cb.checked } });
    toast(cb.checked ? '规则已启用并完成增量检查' : '规则已停用，其问题标记为已消失', 'info');
    await loadDataset({ keepPage: true });
  } catch (err) { toast(err.message, 'error'); cb.checked = !cb.checked; }
});

document.getElementById('rules-list')?.addEventListener('click', (e) => {
  const btn = e.target.closest('button[data-rule-action]');
  if (!btn) return;
  const ruleId = btn.dataset.ruleId;
  if (btn.dataset.ruleAction === 'edit') openRuleModal(ruleId);
  if (btn.dataset.ruleAction === 'delete') deleteRule(ruleId);
  if (btn.dataset.ruleAction === 'issues') {
    const rule = state.detail.rules.find((r) => r.id === ruleId);
    state.filters.kind = rule ? rule.kind : '';
    document.getElementById('filter-kind').value = state.filters.kind;
    switchTab('issues');
    loadIssues();
  }
});

function fieldCheckboxes(selectedIds, namePrefix) {
  const fields = state.detail?.fields || [];
  if (!fields.length) return '<p class="hint">暂无稳定字段，请先在「字段映射」中导入。</p>';
  return `<div class="field-check-grid" style="display:grid;grid-template-columns:1fr 1fr;gap:4px 12px;max-height:150px;overflow:auto;border:1px solid var(--line);border-radius:8px;padding:8px 10px">
    ${fields.map((f) => `<label class="check-row"><input type="checkbox" name="${namePrefix}" value="${esc(f.id)}" ${selectedIds.includes(f.id) ? 'checked' : ''} />
      <span>${esc(f.name)} <code style="font-size:10px">${esc(f.type)}</code></span></label>`).join('')}
  </div>`;
}

function openRuleModal(ruleId) {
  const existing = ruleId ? state.detail.rules.find((r) => r.id === ruleId) : null;
  const kind = existing ? existing.kind : 'format';
  const c = existing?.config || {};
  const selectedFields = existing?.fieldIds || [];
  const modal = openModal(`
    <div class="modal-head"><h3>${existing ? '编辑规则（保存后版本 +1，仅重跑该规则）' : '新建规则'}</h3><button class="modal-close" data-close>×</button></div>
    <div class="modal-body">
      <div class="form-row">
        <label>规则名称</label>
        <input type="text" id="rule-name" value="${esc(existing?.name || '')}" placeholder="例如：格式检查 · 订单编号（正则）" />
      </div>
      <div class="form-row">
        <label>规则类型</label>
        ${existing
          ? `<div>${kindBadge(kind)} <span class="hint" style="margin:0">类型创建后不可更改</span></div>`
          : `<select id="rule-kind">
              <option value="missing" ${kind === 'missing' ? 'selected' : ''}>缺失值检查</option>
              <option value="duplicate" ${kind === 'duplicate' ? 'selected' : ''}>重复记录检查</option>
              <option value="format" ${kind === 'format' ? 'selected' : ''}>格式异常检查</option>
              <option value="outlier" ${kind === 'outlier' ? 'selected' : ''}>疑似异常数值（离群）</option>
            </select>`}
      </div>
      <div class="form-row">
        <label>绑定稳定字段（${kind === 'missing' || kind === 'duplicate' ? '留空 = 全部已映射字段' : '格式/离群规则通常绑定一个字段'}）</label>
        <div id="rule-fields">${fieldCheckboxes(selectedFields, 'rule-field')}</div>
      </div>
      <div id="rule-config-form"></div>
    </div>
    <div class="modal-foot">
      <button class="btn" data-close>取消</button>
      <button class="btn primary" id="rule-save">${existing ? '保存并增量重跑' : '创建并执行'}</button>
    </div>`, { wide: true });

  const kindSelect = document.getElementById('rule-kind');
  const renderConfig = () => {
    const k = existing ? existing.kind : kindSelect.value;
    const cfgBox = document.getElementById('rule-config-form');
    if (k === 'missing') {
      cfgBox.innerHTML = `<div class="form-row">
        <label>缺失标记（每行一个，或用逗号分隔；留空使用默认标记集）</label>
        <textarea id="cfg-tokens" placeholder="NA&#10;N/A&#10;未知&#10;待补">${esc((c.missingTokens || []).join('\n'))}</textarea>
      </div>`;
    } else if (k === 'duplicate') {
      cfgBox.innerHTML = `<div class="form-row">
        <label>重复判定关键字段（留空 = 整行完全一致）</label>
        ${fieldCheckboxes(c.keyFieldIds || [], 'dup-key')}
      </div>
      <div class="form-grid">
        <label class="check-row"><input type="checkbox" id="cfg-case" ${c.caseSensitive ? 'checked' : ''} /> 区分大小写</label>
        <label class="check-row"><input type="checkbox" id="cfg-trim" ${c.trimSpace !== false ? 'checked' : ''} /> 比较前去首尾空格</label>
      </div>`;
    } else if (k === 'format') {
      const ft = c.formatType || 'regex';
      cfgBox.innerHTML = `<div class="form-grid">
        <div class="form-row"><label>格式类型</label>
          <select id="cfg-format-type">
            ${['email', 'phone', 'date', 'integer', 'number', 'boolean', 'regex'].map((v) =>
              `<option value="${v}" ${ft === v ? 'selected' : ''}>${FIELD_TYPES.find((t) => t[0] === v)?.[1] || v}</option>`).join('')}
          </select></div>
        <div class="form-row" id="cfg-layout-row"><label>日期布局（Go time 布局）</label>
          <input type="text" id="cfg-layout" value="${esc(c.dateLayout || '2006-01-02')}" /></div>
      </div>
      <div class="form-row" id="cfg-pattern-row"><label>正则表达式（格式类型 = 自定义正则时生效）</label>
        <input type="text" id="cfg-pattern" value="${esc(c.pattern || '')}" placeholder="^[ABC]$" /></div>`;
      const syncFormat = () => {
        const v = document.getElementById('cfg-format-type').value;
        document.getElementById('cfg-layout-row').style.display = v === 'date' ? '' : 'none';
        document.getElementById('cfg-pattern-row').style.display = v === 'regex' ? '' : 'none';
      };
      document.getElementById('cfg-format-type').addEventListener('change', syncFormat);
      syncFormat();
    } else if (k === 'outlier') {
      const m = c.method || 'iqr';
      const sens = c.sensitivity || (m === 'zscore' ? 3 : 1.5);
      cfgBox.innerHTML = `<div class="form-grid">
        <div class="form-row"><label>检测方法</label>
          <select id="cfg-method">
            <option value="iqr" ${m === 'iqr' ? 'selected' : ''}>IQR 四分位距（k 通常 1.5）</option>
            <option value="zscore" ${m === 'zscore' ? 'selected' : ''}>Z-Score（阈值通常 3）</option>
          </select></div>
        <div class="form-row"><label>灵敏度（IQR 的 k 或 Z 阈值）</label>
          <input type="text" id="cfg-sens" value="${sens}" /></div>
      </div>`;
    }
  };
  if (kindSelect) kindSelect.addEventListener('change', renderConfig);
  renderConfig();

  document.getElementById('rule-save').addEventListener('click', async (e) => {
    const name = document.getElementById('rule-name').value.trim();
    if (!name) { toast('请填写规则名称', 'error'); return; }
    const k = existing ? existing.kind : kindSelect.value;
    const fieldIds = Array.from(document.querySelectorAll('input[name="rule-field"]:checked')).map((cb) => cb.value);
    if ((k === 'format' || k === 'outlier') && fieldIds.length === 0) {
      toast('格式/离群规则至少绑定一个稳定字段', 'error'); return;
    }
    const config = {};
    if (k === 'missing') {
      const raw = document.getElementById('cfg-tokens').value;
      config.missingTokens = raw.split(/[\n,，;；]/).map((s) => s.trim()).filter(Boolean);
    } else if (k === 'duplicate') {
      config.keyFieldIds = Array.from(document.querySelectorAll('input[name="dup-key"]:checked')).map((cb) => cb.value);
      config.caseSensitive = document.getElementById('cfg-case').checked;
      config.trimSpace = document.getElementById('cfg-trim').checked;
    } else if (k === 'format') {
      config.formatType = document.getElementById('cfg-format-type').value;
      config.dateLayout = document.getElementById('cfg-layout').value.trim();
      config.pattern = document.getElementById('cfg-pattern').value.trim();
    } else if (k === 'outlier') {
      config.method = document.getElementById('cfg-method').value;
      const sens = parseFloat(document.getElementById('cfg-sens').value);
      if (Number.isNaN(sens) || sens <= 0) { toast('灵敏度需为正数', 'error'); return; }
      config.sensitivity = sens;
    }
    await withBusy(e.currentTarget, async () => {
      let res;
      if (existing) {
        res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/rules/${encodeURIComponent(existing.id)}`,
          { method: 'PUT', body: { name, fieldIds, config } });
      } else {
        res = await api(`/api/datasets/${encodeURIComponent(state.currentId)}/rules`,
          { method: 'POST', body: { name, kind: k, fieldIds, config } });
      }
      modal.close();
      const rr = res.run;
      toast(`规则已保存，增量重跑 ${rr.reranRules} 条、复用 ${rr.reusedRules} 条`, 'success', 5200);
      await loadDataset({ keepPage: true });
      switchTab('rules');
    }).catch(() => {});
  });
}

async function deleteRule(ruleId) {
  const rule = state.detail.rules.find((r) => r.id === ruleId);
  if (!rule) return;
  if (!await confirmDialog(`确定删除自定义规则「${rule.name}」吗？该规则产生的问题将一并移除，审计历史保留。`)) return;
  try {
    await api(`/api/datasets/${encodeURIComponent(state.currentId)}/rules/${encodeURIComponent(ruleId)}`, { method: 'DELETE' });
    toast('规则已删除', 'success');
    await loadDataset({ keepPage: true });
  } catch (err) { toast(err.message, 'error'); }
}

/* ============================ 审计与模型调用 ============================ */
const AUDIT_META = {
  dataset_import: { icon: '📥', cls: '' },
  dataset_reimport: { icon: '🔄', cls: '' },
  mapping_commit: { icon: '🔗', cls: '' },
  field_create: { icon: '🏷️', cls: 'purple' },
  field_update: { icon: '🏷️', cls: 'purple' },
  field_type_migration: { icon: '🔀', cls: 'purple' },
  rule_create: { icon: '📋', cls: 'purple' },
  rule_update: { icon: '🔢', cls: 'purple' },
  rule_toggle: { icon: '⚙️', cls: 'warn' },
  rule_delete: { icon: '🗑️', cls: 'danger' },
  issue_ignore: { icon: '✅', cls: 'ignore' },
  issue_ignore_bulk: { icon: '✅', cls: 'ignore' },
  issue_unignore: { icon: '↩️', cls: 'warn' },
  run: { icon: '▶️', cls: '' },
  export: { icon: '📤', cls: '' },
};

async function loadAudit() {
  if (!state.currentId) return;
  const [aud, calls] = await Promise.all([
    api(`/api/datasets/${encodeURIComponent(state.currentId)}/audit?limit=200`),
    api(`/api/model-calls?datasetId=${encodeURIComponent(state.currentId)}&limit=50`),
  ]);
  const list = document.getElementById('audit-list');
  list.innerHTML = (aud.events || []).map((ev) => {
    const meta = AUDIT_META[ev.action] || { icon: '•', cls: '' };
    return `<div class="audit-item">
      <div class="audit-icon ${meta.cls}">${meta.icon}</div>
      <div class="audit-body">
        <div class="audit-summary">${esc(ev.summary)}</div>
        <div class="audit-meta"><span>#${ev.seq}</span><span>${esc(ev.actor || '—')}</span><span>${fmtTime(ev.at)}</span><span>${esc(ev.action)}</span></div>
        ${ev.reason ? `<div class="audit-reason">忽略理由：${esc(ev.reason)}</div>` : ''}
      </div>
    </div>`;
  }).join('') || '<div class="empty-row" style="padding:30px;text-align:center;color:var(--ink-soft)">暂无审计事件</div>';

  const callsBox = document.getElementById('model-calls');
  callsBox.innerHTML = (calls.calls || []).map((c) => `<div class="call-card">
    <div class="call-head">
      <span class="badge kind-outlier">${esc(c.op)}</span>
      <strong>${esc(c.model)}</strong>
      <span>${fmtTime(c.at)}</span>
      <span>Tokens ${c.tokensIn}→${c.tokensOut} · ${c.latencyMs}ms</span>
    </div>
    <div class="call-output">${esc(c.output)}</div>
  </div>`).join('') || '<p class="hint">暂无模型调用记录。点击问题行的「AI 解读」或顶部「AI 质检摘要」试试。</p>';
}

init().catch((err) => {
  document.body.insertAdjacentHTML('beforeend',
    `<div style="position:fixed;top:12px;left:50%;transform:translateX(-50%);background:#7f1d1d;color:#fff;padding:10px 18px;border-radius:8px;z-index:999">初始化失败：${esc(err.message)}</div>`);
});

async function init() {
  bindStatic();
  await loadDatasets();
}
