/* 内容主题缺口分析工作台 —— 原生 JavaScript，无构建、无外部依赖。 */
'use strict';

const TRIGGER_LABELS = {
  'article.import': '导入文章',
  'topic.import': '导入主题',
  'article.scope': '资料范围调整',
  'topic.na': '标记不适用',
  'topic.activate': '恢复主题',
  'settings': '阈值调整',
  'topic.merge': '主题合并',
  'topic.merge.undo': '撤销合并',
  'topic.split': '主题拆分',
  'topic.split.undo': '撤销拆分',
  'manual': '手动重算',
  'demo.load': '载入示例',
  'reset': '清空数据',
};

const CLASS_META = {
  sufficient: { label: '覆盖充分', pill: 'pill-sufficient', col: 'col-sufficient', color: '#1a9e6b' },
  sparse: { label: '内容偏少', pill: 'pill-sparse', col: 'col-sparse', color: '#c77b12' },
  missing: { label: '完全缺失', pill: 'pill-missing', col: 'col-missing', color: '#d2483d' },
  na: { label: '不适用', pill: 'pill-na', col: 'col-na', color: '#6b7488' },
};

const STATUS_LABELS = {
  active: '生效中',
  merged: '已合并',
  split: '已拆分',
  not_applicable: '不适用',
  reverted: '已撤销',
};

const state = {
  tab: 'dashboard',
  boot: null,
  viewing: null, // historical Report object while inspecting a snapshot
  selected: new Set(),
  lastImport: null,
};

async function api(path, options = {}) {
  const opts = { headers: {}, ...options };
  if (opts.body && typeof opts.body !== 'string') {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(opts.body);
  }
  const res = await fetch(path, opts);
  let data = null;
  const text = await res.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = { raw: text }; }
  }
  if (!res.ok) {
    const msg = (data && data.error) ? data.error : `请求失败（HTTP ${res.status}）`;
    const err = new Error(msg);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function esc(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function fmtTime(ts) {
  if (!ts) return '—';
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return '—';
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

function fmtClock(ts) {
  if (!ts) return '—';
  const d = new Date(ts);
  const p = (n) => String(n).padStart(2, '0');
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

function triggerLabel(t) { return TRIGGER_LABELS[t] || t || '重算'; }

function toast(message, type = 'info', timeout = 3600) {
  const root = document.getElementById('toast-root');
  const el = document.createElement('div');
  el.className = `toast toast-${type}`;
  const icon = type === 'success' ? '✓' : type === 'error' ? '✕' : type === 'warn' ? '!' : '•';
  el.innerHTML = `<span style="font-weight:800">${icon}</span><span>${esc(message)}</span>`;
  root.appendChild(el);
  setTimeout(() => {
    el.style.opacity = '0';
    el.style.transition = 'opacity .25s';
    setTimeout(() => el.remove(), 260);
  }, timeout);
}

const modalRoot = () => document.getElementById('modal-root');

function showModal(innerHtml, wide = false) {
  const root = modalRoot();
  root.hidden = false;
  root.innerHTML = `<div class="modal ${wide ? 'modal-wide' : ''}" role="dialog" aria-modal="true">${innerHtml}</div>`;
  root.querySelector('.modal-close')?.addEventListener('click', closeModal);
  root.addEventListener('click', function onBackdrop(e) {
    if (e.target === root) closeModal();
  }, { once: true });
  document.addEventListener('keydown', escClose, { once: true });
  return root.querySelector('.modal');
}

function escClose(e) { if (e.key === 'Escape') closeModal(); }

function closeModal() {
  const root = modalRoot();
  root.hidden = true;
  root.innerHTML = '';
}

function modalHead(title) {
  return `<div class="modal-head">
    <div class="modal-title">${esc(title)}</div>
    <button type="button" class="modal-close" aria-label="关闭">×</button>
  </div>`;
}

function confirmDialog({ title, message, confirmText = '确认', danger = true }) {
  return new Promise((resolve) => {
    const modal = showModal(`
      ${modalHead(esc(title))}
      <div class="modal-body"><p style="font-size:14px;line-height:1.7">${message}</p></div>
      <div class="modal-foot">
        <button type="button" class="btn" data-act="cancel">取消</button>
        <button type="button" class="btn ${danger ? 'btn-danger' : 'btn-primary'}" data-act="ok">${esc(confirmText)}</button>
      </div>`);
    modal.querySelector('[data-act=cancel]').addEventListener('click', () => { closeModal(); resolve(false); });
    modal.querySelector('[data-act=ok]').addEventListener('click', () => { closeModal(); resolve(true); });
  });
}

function promptReason({ title, label, placeholder = '请填写依据（必填）', confirmText = '提交', suggestions = [] }) {
  return new Promise((resolve) => {
    const sug = suggestions.length
      ? `<div class="hint" style="margin-top:6px">快捷依据：${suggestions.map((s) => `<button type="button" class="btn-link" data-sug="${esc(s)}">${esc(s)}</button>`).join('')}</div>`
      : '';
    const modal = showModal(`
      ${modalHead(esc(title))}
      <div class="modal-body">
        <label class="field"><span>${esc(label)}</span>
          <textarea id="reason-input" rows="3" placeholder="${esc(placeholder)}"></textarea>
        </label>${sug}
      </div>
      <div class="modal-foot">
        <button type="button" class="btn" data-act="cancel">取消</button>
        <button type="button" class="btn btn-primary" data-act="ok">${esc(confirmText)}</button>
      </div>`);
    const input = modal.querySelector('#reason-input');
    input.focus();
    modal.querySelectorAll('[data-sug]').forEach((b) => b.addEventListener('click', () => { input.value = b.dataset.sug; input.focus(); }));
    modal.querySelector('[data-act=cancel]').addEventListener('click', () => { closeModal(); resolve(null); });
    modal.querySelector('[data-act=ok]').addEventListener('click', () => {
      const v = input.value.trim();
      if (!v) { toast('请填写依据后再提交', 'warn'); input.focus(); return; }
      closeModal(); resolve(v);
    });
  });
}

async function refreshBoot() {
  state.boot = await api('/api/bootstrap');
}

function currentReport() {
  return state.viewing || (state.boot ? state.boot.latest : null);
}

function goTab(tab) {
  state.tab = tab;
  if (tab !== 'report') state.viewing = null;
  document.querySelectorAll('.tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === tab));
  render();
  window.scrollTo({ top: 0 });
}

document.getElementById('tabs').addEventListener('click', (e) => {
  const btn = e.target.closest('.tab');
  if (btn) goTab(btn.dataset.tab);
});

async function init() {
  try {
    await refreshBoot();
  } catch (err) {
    document.getElementById('app').innerHTML =
      `<div class="loading-card">工作台数据加载失败：${esc(err.message)}<br><br>请确认服务已启动（<code>go run .</code>）。</div>`;
    return;
  }
  render();
}

/* ---------------- 渲染分发与通用组件 ---------------- */

function render() {
  const app = document.getElementById('app');
  if (!state.boot) {
    app.innerHTML = '<div class="loading-card">正在加载工作台数据…</div>';
    return;
  }
  ({
    dashboard: renderDashboard,
    report: renderReport,
    import: renderImport,
    govern: renderGovern,
    evidence: renderEvidence,
  }[state.tab] || renderDashboard)();
}

function adviceHTML(adv, modelMock = true) {
  if (!adv) return '';
  const actions = (adv.actions || []).map((a) => `<li>${esc(a)}</li>`).join('');
  return `<div class="advice-box ${modelMock ? 'model-mock' : ''}">
    <div class="advice-head">
      <strong style="font-size:13px">分析建议</strong>
      <span class="advice-model">${esc(adv.model)} · ${adv.tokens} tok · ${adv.latencyMs}ms</span>
    </div>
    <div class="advice-text">${esc(adv.suggestion)}</div>
    ${actions ? `<ul class="advice-actions">${actions}</ul>` : ''}
    <div class="advice-meta" title="${esc(adv.promptPreview || '')}">Mock Prompt: ${esc((adv.promptPreview || '').slice(0, 120))}…</div>
  </div>`;
}

function evidenceItemHTML(m, excluded) {
  const kw = (m.hitKeywords || []).map((k) => `<span class="kw-chip">${esc(k)}</span>`).join('');
  return `<li class="evidence-item">
    <div class="evidence-title">${excluded ? '🚫 ' : '📄 '}${esc(m.title)}</div>
    <div class="evidence-sub">
      <span>${esc(m.source || '未知来源')}</span>
      <span class="muted">·</span>
      <span>${kw}</span>
    </div>
    <div class="basis-text">依据：${esc(m.basis || '关键词匹配')}</div>
    ${excluded && m.excludeReason ? `<div class="basis-text" style="color:var(--red)">排除依据：${esc(m.excludeReason)}</div>` : ''}
  </li>`;
}

function topicCardHTML(tr, readOnly) {
  const meta = CLASS_META[tr.classification] || CLASS_META.missing;
  const pct = tr.threshold > 0 ? Math.min(100, Math.round((tr.count / tr.threshold) * 100)) : 0;
  const kindPill = tr.kind === 'merged'
    ? '<span class="pill pill-kind">跨部门合并</span>'
    : tr.kind === 'split-child'
      ? '<span class="pill pill-kind">拆分衍生</span>'
      : '';
  const sources = (tr.sources || []).length
    ? `<div class="topic-meta">${tr.sources.map((s) => `<span class="pill pill-dept" title="来源部门：${esc(s.department)}">↳ ${esc(s.name)}（${esc(s.department)}）</span>`).join('')}</div>`
    : '';
  let actions = '';
  if (!readOnly) {
    if (tr.classification === 'na') {
      actions = `<button class="btn btn-sm btn-primary" onclick="activateTopic('${esc(tr.topicId)}')">恢复为生效主题</button>`;
    } else {
      actions = `<button class="btn btn-sm" onclick="naTopic('${esc(tr.topicId)}')">标记不适用</button>`;
    }
  }
  const excludedBlock = (tr.excludedMatches || []).length
    ? `<div class="excluded-block">
        <details class="evidence-details">
          <summary>另有 ${tr.excludedMatches.length} 篇候选被运营排除（查看排除依据）</summary>
          <ul class="evidence-list">${tr.excludedMatches.map((m) => evidenceItemHTML(m, true)).join('')}</ul>
        </details>
      </div>`
    : '';
  const naBlock = tr.classification === 'na'
    ? `<div class="banner banner-warn" style="margin:10px 0 0">不适用原因：${esc(tr.naReason || '未填写')}</div>`
    : '';
  return `<article class="topic-card">
    <div class="topic-card-head">
      <div>
        <div class="topic-name">${esc(tr.name)}</div>
        <div class="topic-meta">
          <span class="pill pill-dept">${esc(tr.department || '未分配部门')}</span>
          <span class="pill ${meta.pill}">${meta.label}</span>
          ${kindPill}
        </div>
        ${sources}
      </div>
    </div>
    ${naBlock}
    ${tr.classification !== 'na' ? `
      <div class="coverage-bar"><i style="width:${pct}%;--bar-color:${meta.color}"></i></div>
      <div class="coverage-label">
        <span>已纳入 <b>${tr.count}</b> 篇${tr.candidateCount > tr.count ? `（候选 ${tr.candidateCount}）` : ''}</span>
        <span>充分阈值 ≥ ${tr.threshold}</span>
      </div>
      <ul class="evidence-list">${(tr.matches || []).slice(0, 6).map((m) => evidenceItemHTML(m, false)).join('')}
        ${tr.matches && tr.matches.length > 6 ? `<li class="hint">…其余 ${tr.matches.length - 6} 篇见报告完整证据</li>` : ''}
      </ul>
      ${excludedBlock}
      ${adviceHTML(tr.advice)}
      <div class="topic-actions">${actions}</div>
    ` : adviceHTML(tr.advice)}
  </article>`;
}

function renderDashboard() {
  const b = state.boot;
  const r = b.latest;
  const s = r ? r.summary : null;
  const st = b.state;
  const hasAdjust = s && (s.excludedArticles > 0 || st.topics.some((t) => t.status === 'not_applicable') || st.settings.sufficientThreshold !== 3);
  const steps = [
    { title: '导入文章与主题', desc: '粘贴标题 / 上传文件', done: st.articles.length > 0 && st.topics.length > 0 },
    { title: '自动缺口分析', desc: '关键词匹配 + Mock 建议', done: !!r },
    { title: '调整范围或标记 N/A', desc: '阈值 / 排除依据 / 不适用', done: !!hasAdjust },
    { title: '合并与拆分治理', desc: '跨部门来源保留 + 撤销', done: st.mergeOps.length > 0 || st.splitOps.length > 0 },
    { title: '快照与审计追溯', desc: '每次重算留存报告', done: st.reports.length > 0 },
  ];
  const stepHTML = steps.map((sp, i) => `
    <div class="step ${sp.done ? 'done' : ''}">
      <div class="step-num">${sp.done ? '✓' : i + 1}</div>
      <div>
        <div class="step-title">${esc(sp.title)}</div>
        <div class="step-desc">${esc(sp.desc)}</div>
      </div>
    </div>`).join('');

  const kpi = (cls, label, value, foot) => `
    <div class="kpi ${cls}">
      <div class="kpi-label">${label}</div>
      <div class="kpi-value">${value}</div>
      <div class="kpi-foot">${foot}</div>
    </div>`;

  const reports = [...st.reports].sort((a, b2) => b2.seq - a.seq).slice(0, 6);
  const gapNames = r ? r.topics.filter((t) => t.classification === 'missing').map((t) => t.name) : [];
  const sparseNames = r ? r.topics.filter((t) => t.classification === 'sparse').map((t) => t.name) : [];

  document.getElementById('app').innerHTML = `
    <section class="card">
      <div class="card-head">
        <div><h2 class="card-title">完整分析流程</h2>
        <div class="card-sub">每一步操作都会写入 JSON 状态、审计日志，并在重算时生成不可变报告快照</div></div>
        <div class="btn-row">
          <button class="btn btn-primary" onclick="goTab('import')">＋ 导入资料</button>
          <button class="btn" onclick="goTab('report')">查看缺口报告</button>
        </div>
      </div>
      <div class="stepper">${stepHTML}</div>
    </section>

    <section class="grid grid-4">
      ${kpi('kpi-green', '覆盖充分主题', s ? s.sufficient : 0, `阈值 ≥ ${st.settings.sufficientThreshold} 篇纳入文章`)}
      ${kpi('kpi-amber', '内容偏少主题', s ? s.sparse : 0, '有覆盖但未达阈值')}
      ${kpi('kpi-red', '完全缺失主题', s ? s.missing : 0, '无任何命中文章')}
      ${kpi('kpi-gray', '标记不适用', s ? s.notApplicable : 0, '不参与缺口统计')}
    </section>

    <section class="grid grid-4 mt-16">
      ${kpi('kpi-blue', '已导入文章', s ? s.totalArticles : st.articles.length, `已纳入 ${s ? s.includedArticles : st.articles.filter((a) => !a.excluded).length} · 已排除 ${s ? s.excludedArticles : st.articles.filter((a) => a.excluded).length}`)}
      ${kpi('kpi-purple', '计划 / 治理主题', st.topics.length, `生效 ${st.topics.filter((t) => t.status === 'active').length} · 合并 ${st.mergeOps.length} · 拆分 ${st.splitOps.length}`)}
      ${kpi('kpi-blue', '报告快照', st.reports.length, r ? `最新 #${r.seq} · ${triggerLabel(r.trigger)}` : '尚未生成')}
      ${kpi('kpi-purple', '涉及部门', b.departments.length, b.departments.map((d) => esc(d)).join('、') || '—')}
    </section>

    ${r && r.overallAdvice ? `<section class="card mt-16">
      <div class="card-head"><div><h2 class="card-title">本轮总体分析建议</h2>
      <div class="card-sub">报告 #${r.seq} · ${fmtTime(r.createdAt)} · 触发：${triggerLabel(r.trigger)}${r.triggerDetail ? '（' + esc(r.triggerDetail) + '）' : ''}</div></div>
      <button class="btn btn-sm" onclick="openSnapshot('${esc(r.id)}')">查看完整报告</button></div>
      ${adviceHTML(r.overallAdvice)}
    </section>` : `<section class="card mt-16"><div class="loading-card" style="padding:28px">暂无报告，请先导入文章标题与计划主题，或点击「载入示例数据」。
      <div class="btn-row" style="justify-content:center;margin-top:14px">
        <button class="btn btn-primary" onclick="goTab('import')">前往导入</button>
        <button class="btn" onclick="loadDemo()">载入示例数据</button>
      </div></div></section>`}

    <section class="grid grid-2 mt-16">
      <div class="card mb-0">
        <div class="card-head"><h2 class="card-title">优先处理的缺口</h2>
        <button class="btn btn-sm" onclick="goTab('report')">进入报告</button></div>
        ${(!gapNames.length && !sparseNames.length) ? '<div class="hint">当前没有缺口主题，或尚无报告。</div>' : `
          <div style="margin-bottom:10px"><span class="pill pill-missing">完全缺失 ${gapNames.length}</span>
          <div class="mt-8">${gapNames.map((n) => `<span class="source-chip" style="display:inline-block;margin:3px"><b>${esc(n)}</b></span>`).join('') || '<span class="muted">无</span>'}</div></div>
          <div><span class="pill pill-sparse">内容偏少 ${sparseNames.length}</span>
          <div class="mt-8">${sparseNames.map((n) => `<span class="source-chip" style="display:inline-block;margin:3px"><b>${esc(n)}</b></span>`).join('') || '<span class="muted">无</span>'}</div></div>`}
      </div>
      <div class="card mb-0">
        <div class="card-head"><h2 class="card-title">报告快照历史</h2>
        <button class="btn btn-sm" onclick="goTab('report')">全部历史</button></div>
        <div class="report-history-list">
          ${reports.map((rp) => `<button type="button" class="history-row" onclick="openSnapshot('${esc(rp.id)}')">
            <div><div class="hr-title">报告 #${rp.seq} · ${triggerLabel(rp.trigger)}</div>
            <div class="hr-sub">${fmtTime(rp.createdAt)} · 充分 ${rp.summary.sufficient} / 偏少 ${rp.summary.sparse} / 缺失 ${rp.summary.missing} / N/A ${rp.summary.notApplicable}</div></div>
            <span class="pill pill-dept">查看</span>
          </button>`).join('') || '<div class="hint">暂无快照。每次导入、调整、合并、拆分或手动重算都会保留一份快照。</div>'}
        </div>
      </div>
    </section>`;
}

/* ---------------- 缺口报告视图 ---------------- */

function reportColumnHTML(key, topics, readOnly) {
  const meta = CLASS_META[key];
  return `<section class="report-col ${meta.col}">
    <div class="report-col-head"><span>${meta.label}</span><span class="count">${topics.length}</span></div>
    <div class="report-col-body">
      ${topics.length
        ? topics.map((t) => topicCardHTML(t, readOnly)).join('')
        : `<div class="col-empty">暂无${meta.label}主题</div>`}
    </div>
  </section>`;
}

function renderReport() {
  const b = state.boot;
  const r = currentReport();
  const app = document.getElementById('app');
  if (!r) {
    app.innerHTML = `<section class="card">
      <h2 class="card-title">缺口分析报告</h2>
      <p class="hint mt-8">还没有报告。请先导入文章标题与计划主题，系统会自动完成匹配、分类与 Mock 模型建议。</p>
      <div class="btn-row mt-12">
        <button class="btn btn-primary" onclick="goTab('import')">导入资料</button>
        <button class="btn" onclick="loadDemo()">载入示例数据</button>
      </div></section>`;
    return;
  }
  const readOnly = !!state.viewing;
  const groups = { missing: [], sparse: [], sufficient: [], na: [] };
  r.topics.forEach((t) => { (groups[t.classification] || groups.missing).push(t); });
  const history = [...b.state.reports].sort((a, c) => c.seq - a.seq);
  const currentID = state.viewing ? state.viewing.id : b.latest ? b.latest.id : '';

  app.innerHTML = `
    ${readOnly ? `<div class="banner banner-info">
      <span>📜 正在查看历史快照 <b>报告 #${r.seq}</b>（${fmtTime(r.createdAt)} · ${triggerLabel(r.trigger)}），内容为只读存档。</span>
      <button class="btn btn-sm btn-primary" style="margin-left:auto" onclick="backToLatest()">返回最新报告</button>
    </div>` : ''}

    <section class="card">
      <div class="card-head">
        <div>
          <h2 class="card-title">缺口分析报告 ${readOnly ? `<span class="pill pill-status">历史快照 #${r.seq}</span>` : `<span class="pill pill-ok">最新 #${r.seq}</span>`}</h2>
          <div class="card-sub">生成于 ${fmtTime(r.createdAt)} · 触发：${triggerLabel(r.trigger)}${r.triggerDetail ? ` · ${esc(r.triggerDetail)}` : ''} · 状态修订版本 r${r.revision}</div>
        </div>
        ${readOnly ? '' : `<div class="btn-row">
          <label class="btn" style="cursor:default">充分阈值
            <input id="threshold-input" type="number" min="1" max="20" value="${b.state.settings.sufficientThreshold}" style="width:64px;padding:4px 8px;margin-left:6px" aria-label="充分覆盖阈值"> 篇
          </label>
          <button class="btn" onclick="saveThreshold()">保存阈值并重算</button>
          <button class="btn btn-primary" id="recompute-btn" onclick="recomputeNow()">↻ 立即重算</button>
        </div>`}
      </div>
      <div class="hint">分类规则：纳入文章数 ≥ 阈值为「覆盖充分」；1 至阈值-1 为「内容偏少」；0 篇为「完全缺失」。排除的文章不计入数量，但会保留候选匹配与排除依据。</div>
    </section>

    <section class="report-columns">
      ${reportColumnHTML('missing', groups.missing, readOnly)}
      ${reportColumnHTML('sparse', groups.sparse, readOnly)}
      ${reportColumnHTML('sufficient', groups.sufficient, readOnly)}
    </section>

    ${groups.na.length ? `<section class="card mt-16">
      <div class="card-head"><h2 class="card-title">已标记不适用（${groups.na.length}）</h2>
      <div class="card-sub">这些主题由运营确认不参与当前范围的缺口计算</div></div>
      <div class="grid grid-2">${groups.na.map((t) => topicCardHTML(t, readOnly)).join('')}</div>
    </section>` : ''}

    <section class="card mt-16">
      <div class="card-head"><div><h2 class="card-title">报告快照历史</h2>
      <div class="card-sub">每次新增资料、调整范围、合并 / 拆分 / 撤销都会生成新快照，旧报告始终保留可追溯</div></div></div>
      <div class="grid grid-2">
        ${history.map((rp) => `<button type="button" class="history-row ${rp.id === currentID ? 'current' : ''}" onclick="openSnapshot('${esc(rp.id)}')">
          <div>
            <div class="hr-title">报告 #${rp.seq} · ${triggerLabel(rp.trigger)}${rp.id === currentID ? ' · 当前查看' : ''}</div>
            <div class="hr-sub">${fmtTime(rp.createdAt)}｜${esc(rp.triggerDetail || '')}</div>
            <div class="hr-sub">充分 ${rp.summary.sufficient} · 偏少 ${rp.summary.sparse} · 缺失 ${rp.summary.missing} · N/A ${rp.summary.notApplicable} · 文章 ${rp.summary.totalArticles}</div>
          </div>
          <span class="pill pill-dept">打开</span>
        </button>`).join('')}
      </div>
    </section>`;
}

async function openSnapshot(id) {
  try {
    const rep = await api(`/api/reports/${encodeURIComponent(id)}`);
    state.viewing = rep;
    state.tab = 'report';
    document.querySelectorAll('.tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === 'report'));
    render();
    window.scrollTo({ top: 0, behavior: 'smooth' });
  } catch (err) {
    toast(err.message, 'error');
  }
}

function backToLatest() {
  state.viewing = null;
  render();
}

async function saveThreshold() {
  const input = document.getElementById('threshold-input');
  const th = parseInt(input.value, 10);
  if (!Number.isInteger(th) || th < 1 || th > 20) {
    toast('阈值需为 1-20 的整数', 'warn');
    return;
  }
  try {
    await api('/api/settings', { method: 'PUT', body: { sufficientThreshold: th } });
    state.viewing = null;
    await refreshBoot();
    render();
    toast(`阈值已更新为 ${th} 篇并完成重算`, 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function recomputeNow() {
  const btn = document.getElementById('recompute-btn');
  if (btn) { btn.disabled = true; btn.textContent = '重算中…'; }
  try {
    const data = await api('/api/reports/recompute', { method: 'POST', body: {} });
    state.viewing = null;
    await refreshBoot();
    render();
    toast(`已生成报告快照 #${data.report.seq}`, 'success');
  } catch (err) {
    toast(err.message, 'error');
    if (btn) { btn.disabled = false; btn.textContent = '↻ 立即重算'; }
  }
}

async function naTopic(id) {
  const reason = await promptReason({
    title: '标记主题为不适用',
    label: '不适用原因（将写入审计与报告）',
    placeholder: '例如：该主题属于下季度规划，当前内容范围不覆盖',
    confirmText: '标记并重算',
    suggestions: ['本季度不纳入内容规划', '与现有业务方向无关', '由其他部门独立负责，不在本次范围'],
  });
  if (!reason) return;
  try {
    await api(`/api/topics/${encodeURIComponent(id)}/not-applicable`, { method: 'POST', body: { reason } });
    state.viewing = null;
    await refreshBoot();
    render();
    toast('已标记不适用并重新计算', 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function activateTopic(id) {
  try {
    await api(`/api/topics/${encodeURIComponent(id)}/activate`, { method: 'POST', body: {} });
    state.viewing = null;
    await refreshBoot();
    render();
    toast('主题已恢复生效并重新计算', 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ---------------- 导入视图 ---------------- */

function renderImport() {
  const b = state.boot;
  const app = document.getElementById('app');
  app.innerHTML = `
    <div class="banner banner-info">
      <span>📥 支持两种导入：<b>已有文章标题</b>（每行一个，可填来源）与<b>计划主题</b>（支持“部门 | 主题 | 关键词”格式）。导入后自动去重、匹配、分类并生成报告快照。</span>
    </div>

    <div class="grid grid-2">
      <section class="card">
        <div class="card-head">
          <div><h2 class="card-title">① 导入已有文章标题</h2>
          <div class="card-sub">当前已有 ${b.state.articles.length} 篇文章 · 排除 ${b.state.articles.filter((a) => a.excluded).length} 篇</div></div>
        </div>
        <form id="article-form">
          <label class="field"><span>来源名称（可选）</span>
            <input type="text" id="article-source" placeholder="例如：官方公众号 / 技术博客 / 内部资料" value="手动导入">
          </label>
          <label class="field"><span>文章标题（每行一个）</span>
            <textarea id="article-text" rows="9" placeholder="用户增长实战：从拉新到留存的完整漏斗拆解&#10;微服务拆分的边界原则：DDD 在团队的实践&#10;……"></textarea>
          </label>
          <label class="field"><span>或上传 .txt / .json 文件（JSON 可为标题数组或 {&quot;titles&quot;:[...]}）</span>
            <input type="file" id="article-file" accept=".txt,.json,text/plain,application/json">
          </label>
          <div class="btn-row">
            <button type="submit" class="btn btn-primary" id="article-submit">导入文章并重算</button>
            <button type="button" class="btn" onclick="document.getElementById('article-text').value=''">清空文本</button>
          </div>
        </form>
        <div id="article-result">${importResultHTML('article')}</div>
      </section>

      <section class="card">
        <div class="card-head">
          <div><h2 class="card-title">② 导入计划主题</h2>
          <div class="card-sub">当前已有 ${b.state.topics.length} 个主题（含合并 / 拆分衍生）</div></div>
        </div>
        <form id="topic-form">
          <label class="field"><span>主题清单（每行一个）</span>
            <textarea id="topic-text" rows="9" placeholder="产品部 | 用户增长 | 用户增长,拉新,获客,留存,活跃,转化&#10;技术部 | 微服务架构 | 微服务,架构,服务拆分,分布式&#10;市场部 | 品牌传播&#10;客户成功部 | 客户成功 | 客户成功,续约,续费"></textarea>
          </label>
          <div class="hint" style="margin:-4px 0 12px">
            格式：<code>部门 | 主题名称 | 关键词1,关键词2</code>；部门与关键词均可省略，省略关键词时以主题名作为匹配词。也支持 <code>部门:主题</code> 写法。
          </div>
          <div class="btn-row">
            <button type="submit" class="btn btn-primary" id="topic-submit">导入主题并重算</button>
            <button type="button" class="btn" onclick="document.getElementById('topic-text').value=''">清空文本</button>
          </div>
        </form>
        <div id="topic-result">${importResultHTML('topic')}</div>
      </section>
    </div>

    <section class="card">
      <div class="card-head">
        <div><h2 class="card-title">示例数据与工作区管理</h2>
        <div class="card-sub">首次启动已自动载入内置示例（30 篇文章、13 个跨部门主题），可随时重置后重新体验完整流程</div></div>
      </div>
      <div class="btn-row">
        <button class="btn btn-primary" onclick="loadDemo()">🎲 重新载入示例数据</button>
        <button class="btn btn-danger" onclick="resetAll()">🗑 清空全部数据与快照</button>
        <button class="btn" onclick="goTab('govern')">前往主题治理（合并 / 拆分）</button>
        <button class="btn" onclick="goTab('evidence')">查看资料与审计依据</button>
      </div>
      <div class="hint mt-12">
        流程说明：导入 → 自动匹配与三分类 → 生成 Mock 分析建议与报告快照 → 运营调整阈值 / 排除资料（填依据）/ 标记不适用 → 跨部门合并或拆分主题（保留来源与归属依据，可撤销重算）→ 所有动作进入审计日志，历史快照永久可查。
      </div>
    </section>`;

  bindArticleForm();
  bindTopicForm();
  bindFileReader();
}

function importResultHTML(kind) {
  const lr = state.lastImport;
  if (!lr || lr.kind !== kind) return '';
  const d = lr.data;
  const added = d.added || [];
  const dups = d.duplicates || [];
  const names = (added || []).slice(0, 8).map((x) => `<li>${esc(x.title || x.name)}</li>`).join('');
  return `<div class="banner banner-success mt-12" style="align-items:flex-start">
    <div style="flex:1">
      <b>导入完成：新增 ${added.length} 条${dups.length ? `，重复跳过 ${dups.length} 条` : ''}，已生成报告 #${d.report ? d.report.seq : '?'}</b>
      ${names ? `<ul style="margin:6px 0 0;padding-left:18px;font-size:12.5px">${names}${added.length > 8 ? `<li>…等 ${added.length} 条</li>` : ''}</ul>` : ''}
      ${dups.length ? `<div class="hint" style="color:var(--amber);margin-top:6px">重复项：${dups.slice(0, 5).map((x) => esc(x.title)).join('；')}${dups.length > 5 ? ' …' : ''}</div>` : ''}
      <div class="btn-row mt-8">
        <button class="btn btn-sm btn-primary" onclick="openSnapshot('${d.report ? d.report.id : ''}')">查看新报告</button>
        <button class="btn btn-sm" onclick="goTab('report')">进入缺口报告</button>
      </div>
    </div>
  </div>`;
}

function bindArticleForm() {
  document.getElementById('article-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const text = document.getElementById('article-text').value;
    if (!text.trim()) { toast('请先填写文章标题', 'warn'); return; }
    const btn = document.getElementById('article-submit');
    btn.disabled = true; btn.textContent = '导入与重算中…';
    try {
      const data = await api('/api/articles/import', {
        method: 'POST',
        body: { source: document.getElementById('article-source').value.trim(), text },
      });
      state.lastImport = { kind: 'article', data };
      await refreshBoot();
      render();
      toast(`文章导入完成：新增 ${data.added.length} 篇，报告 #${data.report.seq}`, 'success');
    } catch (err) {
      toast(err.message, 'error');
      btn.disabled = false; btn.textContent = '导入文章并重算';
    }
  });
}

function bindTopicForm() {
  document.getElementById('topic-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const text = document.getElementById('topic-text').value;
    if (!text.trim()) { toast('请先填写计划主题', 'warn'); return; }
    const btn = document.getElementById('topic-submit');
    btn.disabled = true; btn.textContent = '导入与重算中…';
    try {
      const data = await api('/api/topics/import', { method: 'POST', body: { text } });
      state.lastImport = { kind: 'topic', data };
      await refreshBoot();
      render();
      toast(`主题导入完成：新增 ${data.added.length} 个，报告 #${data.report.seq}`, 'success');
    } catch (err) {
      toast(err.message, 'error');
      btn.disabled = false; btn.textContent = '导入主题并重算';
    }
  });
}

function bindFileReader() {
  const input = document.getElementById('article-file');
  if (!input) return;
  input.addEventListener('change', () => {
    const file = input.files && input.files[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      let content = String(reader.result || '');
      if (file.name.toLowerCase().endsWith('.json')) {
        try {
          const parsed = JSON.parse(content);
          const titles = Array.isArray(parsed) ? parsed : parsed.titles || [];
          content = titles.map((t) => (typeof t === 'string' ? t : t.title || '')).filter(Boolean).join('\n');
        } catch { toast('JSON 解析失败，将按纯文本处理', 'warn'); }
      }
      document.getElementById('article-text').value = content;
      toast(`已读取文件 ${file.name}，请确认后导入`, 'success');
    };
    reader.readAsText(file, 'utf-8');
  });
}

async function loadDemo() {
  const ok = await confirmDialog({
    title: '载入示例数据',
    message: '将用内置示例工作区<b>替换当前全部文章、主题与治理记录</b>（历史报告快照文件会保留在 data/snapshots）。是否继续？',
    confirmText: '载入示例',
    danger: false,
  });
  if (!ok) return;
  try {
    const data = await api('/api/demo/load', { method: 'POST', body: {} });
    state.selected.clear();
    state.viewing = null;
    state.lastImport = null;
    await refreshBoot();
    toast(`示例数据已载入，生成报告 #${data.report.seq}`, 'success');
    goTab('report');
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function resetAll() {
  const ok = await confirmDialog({
    title: '清空全部数据',
    message: '将删除 <code>data/state.json</code> 中的文章、主题、合并 / 拆分记录、审计日志，以及 <code>data/snapshots/</code> 下的全部报告快照和模型调用日志。此操作不可撤销。',
    confirmText: '全部清空',
    danger: true,
  });
  if (!ok) return;
  try {
    await api('/api/reset', { method: 'POST', body: {} });
    state.selected.clear();
    state.viewing = null;
    state.lastImport = null;
    await refreshBoot();
    render();
    toast('工作区已清空', 'success');
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ---------------- 主题治理视图（合并 / 拆分 / 追溯） ---------------- */

function kwList(text) {
  return String(text || '')
    .split(/[,，、;；/]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function renderGovern() {
  const st = state.boot.state;
  const topicMap = new Map(st.topics.map((t) => [t.id, t]));
  const ordered = [...st.topics].sort((a, b) => {
    const rank = (t) => (t.status === 'active' ? 0 : t.status === 'not_applicable' ? 1 : 2);
    if (rank(a) !== rank(b)) return rank(a) - rank(b);
    return a.createdAt < b.createdAt ? -1 : 1;
  });
  const activeCount = st.topics.filter((t) => t.status === 'active').length;

  const rows = ordered.map((t) => {
    const selectable = t.status === 'active';
    const checked = state.selected.has(t.id) ? 'checked' : '';
    const parent = t.parentId ? topicMap.get(t.parentId) : null;
    let action = '';
    if (t.status === 'active') {
      action = `<button class="btn btn-sm" onclick="openSplitModal('${esc(t.id)}')">拆分</button>
        <button class="btn btn-sm" onclick="naTopic('${esc(t.id)}')">标记 N/A</button>`;
    } else if (t.status === 'not_applicable') {
      action = `<button class="btn btn-sm btn-primary" onclick="activateTopic('${esc(t.id)}')">恢复</button>`;
    } else if (t.status === 'merged') {
      const m = topicMap.get(t.mergedInto);
      action = `<span class="muted" style="font-size:12px">已并入「${esc(m ? m.name : t.mergedInto)}」</span>`;
    } else if (t.status === 'split') {
      action = `<span class="muted" style="font-size:12px">已拆分为 ${(t.splitInto || []).length} 个子主题</span>`;
    } else {
      action = `<span class="muted" style="font-size:12px">治理操作已撤销</span>`;
    }
    const sourceChain = (t.sources || []).length
      ? `<div class="cell-sub" style="margin-top:4px">来源保留：${t.sources.map((s) => `${esc(s.name)}（${esc(s.department)}）`).join(' + ')}</div>`
      : parent ? `<div class="cell-sub" style="margin-top:4px">拆分自：${esc(parent.name)}</div>` : '';
    return `<tr>
      <td class="checkbox-cell"><input type="checkbox" ${selectable ? '' : 'disabled'} ${checked}
        onchange="toggleSelect('${esc(t.id)}', this.checked)" aria-label="选择主题"></td>
      <td>
        <div class="cell-title">${esc(t.name)}
          ${t.kind === 'merged' ? '<span class="pill pill-kind" style="margin-left:6px">合并</span>' : ''}
          ${t.kind === 'split-child' ? '<span class="pill pill-kind" style="margin-left:6px">拆分</span>' : ''}
        </div>${sourceChain}
      </td>
      <td class="nowrap"><span class="pill pill-dept">${esc(t.department || '未分配部门')}</span></td>
      <td><div style="max-width:260px">${(t.keywords || []).slice(0, 6).map((k) => `<span class="kw-chip" style="display:inline-block;margin:1px">${esc(k)}</span>`).join('')}${(t.keywords || []).length > 6 ? `<span class="muted"> +${t.keywords.length - 6}</span>` : ''}</div></td>
      <td><span class="pill pill-status">${STATUS_LABELS[t.status] || t.status}</span>${t.naReason ? `<div class="cell-sub" style="color:var(--amber)">${esc(t.naReason)}</div>` : ''}</td>
      <td><div class="btn-row">${action}</div></td>
    </tr>`;
  }).join('');

  document.getElementById('app').innerHTML = `
    <section class="card">
      <div class="card-head">
        <div><h2 class="card-title">主题清单与范围治理</h2>
        <div class="card-sub">勾选 2 个以上生效主题可跨部门合并；每个生效主题可拆分为多个子主题。所有合并 / 拆分均保留来源与归属依据，并支持撤销后重算。</div></div>
      </div>
      <div class="btn-row" style="margin-bottom:12px">
        <label style="display:inline-flex;align-items:center;gap:7px;font-size:13px;font-weight:600;cursor:pointer">
          <input type="checkbox" id="select-all" style="width:16px;height:16px;accent-color:var(--primary)" onchange="toggleSelectAll(this.checked)"> 全选生效主题（${activeCount}）
        </label>
        <span class="pill pill-dept" id="sel-count">已选 ${state.selected.size} 个</span>
        <button class="btn btn-primary" id="merge-btn" ${state.selected.size < 2 ? 'disabled' : ''} onclick="openMergeModal()">🔗 合并选中主题</button>
      </div>
      <div class="table-wrap">
        <table class="data">
          <thead><tr><th class="checkbox-cell"></th><th>主题</th><th>部门</th><th>匹配关键词</th><th>状态 / 依据</th><th>操作</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    </section>

    <section class="card">
      <div class="card-head"><div><h2 class="card-title">合并记录（跨部门来源可追溯）</h2>
      <div class="card-sub">合并时快照保留每个来源主题的名称与部门；撤销合并会恢复来源主题并生成新报告快照</div></div></div>
      <div id="merge-history">${mergeHistoryHTML()}</div>
    </section>

    <section class="card">
      <div class="card-head"><div><h2 class="card-title">拆分记录（文章纳入 / 排除依据）</h2>
      <div class="card-sub">拆分时按子主题关键词逐篇归属，记录已归属、歧义与待分配决策及理由；撤销拆分恢复父主题</div></div></div>
      <div id="split-history">${splitHistoryHTML()}</div>
    </section>`;
}

function toggleSelect(id, checked) {
  if (checked) state.selected.add(id); else state.selected.delete(id);
  const count = document.getElementById('sel-count');
  if (count) count.textContent = `已选 ${state.selected.size} 个`;
  const btn = document.getElementById('merge-btn');
  if (btn) btn.disabled = state.selected.size < 2;
  const all = document.getElementById('select-all');
  if (all) {
    const activeIDs = state.boot.state.topics.filter((t) => t.status === 'active').map((t) => t.id);
    all.checked = activeIDs.length > 0 && activeIDs.every((id) => state.selected.has(id));
  }
}

function toggleSelectAll(checked) {
  state.boot.state.topics.filter((t) => t.status === 'active').forEach((t) => {
    if (checked) state.selected.add(t.id); else state.selected.delete(t.id);
  });
  renderGovern();
}

function openMergeModal() {
  const st = state.boot.state;
  const topics = [...state.selected].map((id) => st.topics.find((t) => t.id === id)).filter(Boolean);
  const active = topics.filter((t) => t.status === 'active');
  if (active.length < 2) { toast('请至少选择 2 个生效中的主题', 'warn'); return; }
  const sameDept = new Set(active.map((t) => t.department || '未分配部门')).size === 1;
  const defaultDept = sameDept ? (active[0].department || '未分配部门') : '跨部门合并';
  const defaultName = active.map((t) => t.name).join(' + ');
  const modal = showModal(`
    ${modalHead('合并主题：保留跨部门来源')}
    <div class="modal-body">
      <div class="source-chain">
        ${active.map((t) => `<span class="source-chip"><b>${esc(t.name)}</b><span>${esc(t.department || '未分配部门')}</span></span>`).join('<span class="arrow">＋</span>')}
      </div>
      <label class="field"><span>合并后主题名称</span>
        <input type="text" id="merge-name" value="${esc(defaultName)}"></label>
      <div class="form-row">
        <label class="field"><span>归属部门</span>
          <input type="text" id="merge-dept" value="${esc(defaultDept)}"></label>
        <label class="field"><span>关键词（逗号分隔，留空自动取并集）</span>
          <input type="text" id="merge-keywords" placeholder="例如：生命周期,复购,私域"></label>
      </div>
      <label class="field"><span>合并依据 / 说明（可选，写入审计）</span>
        <textarea id="merge-reason" rows="2" placeholder="例如：产品部与市场部的生命周期主题语义重叠，合并后统一匹配口径、避免重复选题"></textarea></label>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn" data-act="cancel">取消</button>
      <button type="button" class="btn btn-primary" id="merge-submit">确认合并并重算</button>
    </div>`, true);
  modal.querySelector('[data-act=cancel]').addEventListener('click', closeModal);
  modal.querySelector('#merge-submit').addEventListener('click', submitMerge);
}

async function submitMerge() {
  const body = {
    sourceIds: [...state.selected],
    name: document.getElementById('merge-name').value.trim(),
    department: document.getElementById('merge-dept').value.trim(),
    keywords: kwList(document.getElementById('merge-keywords').value),
    reason: document.getElementById('merge-reason').value.trim(),
  };
  const btn = document.getElementById('merge-submit');
  btn.disabled = true; btn.textContent = '合并与重算中…';
  try {
    const data = await api('/api/topics/merge', { method: 'POST', body });
    closeModal();
    state.selected.clear();
    await refreshBoot();
    render();
    toast(`已合并为「${data.op.mergedName}」并生成报告 #${data.report.seq}`, 'success', 4500);
  } catch (err) {
    toast(err.message, 'error');
    btn.disabled = false; btn.textContent = '确认合并并重算';
  }
}

function mergeHistoryHTML() {
  const ops = [...state.boot.state.mergeOps].reverse();
  if (!ops.length) return '<div class="hint">暂无合并记录。勾选多个生效主题后点击「合并选中主题」，跨部门来源会在此完整保留。</div>';
  return ops.map((op) => `
    <div class="history-item ${op.undone ? 'undone' : ''}">
      <div class="history-head">
        <span class="history-title">合并 #${op.seq}：${esc(op.mergedName)}</span>
        <span class="pill pill-dept">${esc(op.department || '跨部门合并')}</span>
        ${op.undone ? '<span class="pill pill-na">已撤销</span>' : '<span class="pill pill-ok">合并生效中</span>'}
        <span class="muted" style="font-size:12px">${fmtTime(op.createdAt)}</span>
      </div>
      <div class="source-chain">
        ${op.sources.map((s) => `<span class="source-chip"><b>${esc(s.name)}</b><span>${esc(s.department || '未分配部门')}</span></span>`).join('<span class="arrow">＋</span>')}
        <span class="arrow">→</span>
        <span class="source-chip" style="border-color:var(--purple);background:var(--purple-soft)"><b>${esc(op.mergedName)}</b><span>合并主题</span></span>
      </div>
      ${op.reason ? `<div class="tl-basis">合并依据：${esc(op.reason)}</div>` : ''}
      ${op.undone ? `<div class="tl-basis" style="border-left-color:var(--gray)">撤销时间：${fmtTime(op.undoneAt)}${op.undoReason ? `；撤销原因：${esc(op.undoReason)}` : '；来源主题已恢复生效'}</div>` : ''}
      <div class="btn-row mt-8">
        ${op.undone ? '' : `<button class="btn btn-sm btn-danger" onclick="undoMerge('${esc(op.id)}')">↩ 撤销合并并重算</button>`}
        ${op.reportId ? `<button class="btn btn-sm" onclick="openSnapshot('${esc(op.reportId)}')">查看合并后报告</button>` : ''}
        ${op.undoReportId ? `<button class="btn btn-sm" onclick="openSnapshot('${esc(op.undoReportId)}')">查看撤销后报告</button>` : ''}
      </div>
    </div>`).join('');
}

function splitHistoryHTML() {
  const ops = [...state.boot.state.splitOps].reverse();
  if (!ops.length) return '<div class="hint">暂无拆分记录。在主题行点击「拆分」，定义子主题与关键词后，系统会逐篇记录归属 / 歧义 / 待分配依据。</div>';
  return ops.map((op) => {
    const assignments = op.assignments || [];
    const count = (d) => assignments.filter((a) => a.decision === d).length;
    const decisionPill = (d) => d === 'assigned'
      ? '<span class="pill pill-ok">已归属</span>'
      : d === 'ambiguous' ? '<span class="pill pill-warn">歧义</span>' : '<span class="pill pill-na">待分配</span>';
    const rows = assignments.map((a) => `<tr>
      <td><div class="cell-title">${esc(a.title)}</div></td>
      <td>${decisionPill(a.decision)}</td>
      <td>${a.childName ? esc(a.childName) : '—'}</td>
      <td style="max-width:380px">${esc(a.reason)}${(a.hitKeywords || []).length ? `<div class="mt-8">${a.hitKeywords.map((k) => `<span class="kw-chip">${esc(k)}</span>`).join('')}</div>` : ''}</td>
    </tr>`).join('');
    return `<div class="history-item ${op.undone ? 'undone' : ''}">
      <div class="history-head">
        <span class="history-title">拆分 #${op.seq}：${esc(op.parentName)}</span>
        <span class="pill pill-dept">${esc(op.parentDepartment || '未分配部门')}</span>
        ${op.undone ? '<span class="pill pill-na">已撤销</span>' : '<span class="pill pill-ok">拆分生效中</span>'}
        <span class="muted" style="font-size:12px">${fmtTime(op.createdAt)}</span>
      </div>
      <div class="source-chain">
        <span class="source-chip"><b>${esc(op.parentName)}</b><span>父主题</span></span>
        <span class="arrow">→</span>
        ${op.children.map((c) => `<span class="source-chip" style="border-color:var(--purple);background:var(--purple-soft)"><b>${esc(c.name)}</b><span>子主题</span></span>`).join('<span class="arrow">＋</span>')}
      </div>
      <div class="btn-row" style="margin:6px 0">
        <span class="pill pill-ok">已归属 ${count('assigned')}</span>
        <span class="pill pill-warn">歧义 ${count('ambiguous')}</span>
        <span class="pill pill-na">待分配 ${count('unassigned')}</span>
      </div>
      ${op.reason ? `<div class="tl-basis">拆分依据：${esc(op.reason)}</div>` : ''}
      <details class="evidence-details mt-8" ${assignments.length ? '' : 'hidden'}>
        <summary>查看 ${assignments.length} 篇文章的纳入 / 归属依据</summary>
        <div class="table-wrap mt-8">
          <table class="data assignment-table">
            <thead><tr><th>文章标题</th><th>决策</th><th>归属子主题</th><th>追溯依据</th></tr></thead>
            <tbody>${rows}</tbody>
          </table>
        </div>
      </details>
      ${op.undone ? `<div class="tl-basis" style="border-left-color:var(--gray);margin-top:8px">撤销时间：${fmtTime(op.undoneAt)}${op.undoReason ? `；撤销原因：${esc(op.undoReason)}` : '；父主题已恢复生效'}</div>` : ''}
      <div class="btn-row mt-8">
        ${op.undone ? '' : `<button class="btn btn-sm btn-danger" onclick="undoSplit('${esc(op.id)}')">↩ 撤销拆分并重算</button>`}
        ${op.reportId ? `<button class="btn btn-sm" onclick="openSnapshot('${esc(op.reportId)}')">查看拆分后报告</button>` : ''}
        ${op.undoReportId ? `<button class="btn btn-sm" onclick="openSnapshot('${esc(op.undoReportId)}')">查看撤销后报告</button>` : ''}
      </div>
    </div>`;
  }).join('');
}

function openSplitModal(parentId) {
  const t = state.boot.state.topics.find((x) => x.id === parentId);
  if (!t) { toast('主题不存在', 'error'); return; }
  const rowHTML = (name = '', kws = '') => `
    <div class="split-child-row">
      <input type="text" class="child-name" placeholder="子主题名称（必填）" value="${esc(name)}">
      <input type="text" class="child-kw" placeholder="关键词，逗号分隔（留空则用子主题名匹配）" value="${esc(kws)}">
      <button type="button" class="btn btn-sm btn-danger" onclick="removeSplitChildRow(this)">删除</button>
    </div>`;
  const modal = showModal(`
    ${modalHead(`拆分主题：${t.name}`)}
    <div class="modal-body">
      <div class="banner banner-info" style="margin-bottom:14px">
        <span>父主题「<b>${esc(t.name)}</b>」（${esc(t.department || '未分配部门')}）将标记为已拆分；系统按子主题关键词自动归属文章，并逐篇记录依据。</span>
      </div>
      <label class="field"><span>子主题列表（至少 2 个）</span>
        <div id="split-children">
          ${rowHTML()}${rowHTML()}
        </div>
        <button type="button" class="btn btn-sm" onclick="addSplitChildRow()">＋ 添加子主题</button>
      </label>
      <label class="field"><span>拆分依据 / 说明（可选，写入审计）</span>
        <textarea id="split-reason" rows="2" placeholder="例如：该主题覆盖产品与技术两个方向，拆分为两个子主题分别运营"></textarea></label>
    </div>
    <div class="modal-foot">
      <button type="button" class="btn" data-act="cancel">取消</button>
      <button type="button" class="btn btn-primary" id="split-submit">确认拆分并重算</button>
    </div>`, true);
  modal.querySelector('[data-act=cancel]').addEventListener('click', closeModal);
  modal.querySelector('#split-submit').addEventListener('click', () => submitSplit(parentId));
}

function addSplitChildRow() {
  const container = document.getElementById('split-children');
  const div = document.createElement('div');
  div.innerHTML = `
    <div class="split-child-row">
      <input type="text" class="child-name" placeholder="子主题名称（必填）">
      <input type="text" class="child-kw" placeholder="关键词，逗号分隔（留空则用子主题名匹配）">
      <button type="button" class="btn btn-sm btn-danger" onclick="removeSplitChildRow(this)">删除</button>
    </div>`;
  container.appendChild(div.firstElementChild);
}

function removeSplitChildRow(btn) {
  const container = document.getElementById('split-children');
  if (container.querySelectorAll('.split-child-row').length <= 2) {
    toast('至少保留 2 个子主题', 'warn');
    return;
  }
  btn.closest('.split-child-row').remove();
}

async function submitSplit(parentId) {
  const rows = [...document.querySelectorAll('#split-children .split-child-row')];
  const children = rows.map((row) => ({
    name: row.querySelector('.child-name').value.trim(),
    keywords: kwList(row.querySelector('.child-kw').value),
  }));
  if (children.length < 2 || children.some((c) => !c.name)) {
    toast('请至少填写 2 个非空的子主题名称', 'warn');
    return;
  }
  const btn = document.getElementById('split-submit');
  btn.disabled = true; btn.textContent = '拆分与重算中…';
  try {
    const data = await api(`/api/topics/${encodeURIComponent(parentId)}/split`, {
      method: 'POST',
      body: { children, reason: document.getElementById('split-reason').value.trim() },
    });
    closeModal();
    await refreshBoot();
    render();
    const a = data.op.assignments || [];
    const ambiguous = a.filter((x) => x.decision === 'ambiguous').length;
    toast(`拆分完成：${data.op.children.length} 个子主题，${a.length} 篇文章已归属分析${ambiguous ? `，${ambiguous} 篇歧义待裁决` : ''}；报告 #${data.report.seq}`, 'success', 5000);
  } catch (err) {
    toast(err.message, 'error');
    btn.disabled = false; btn.textContent = '确认拆分并重算';
  }
}

async function undoMerge(opId) {
  const op = state.boot.state.mergeOps.find((o) => o.id === opId);
  const ok = await confirmDialog({
    title: '撤销合并',
    message: `将撤销合并「<b>${esc(op ? op.mergedName : opId)}</b>」：${op ? op.sources.length : ''} 个来源主题恢复为生效状态，合并主题标记为「已撤销」，并立即重新计算生成新的报告快照。合并记录与来源保留。`,
    confirmText: '撤销合并并重算',
    danger: true,
  });
  if (!ok) return;
  try {
    const data = await api(`/api/merge-ops/${encodeURIComponent(opId)}/undo`, { method: 'POST', body: {} });
    await refreshBoot();
    render();
    toast(`合并已撤销，来源主题恢复，报告 #${data.report.seq} 已生成`, 'success');
  } catch (err) { toast(err.message, 'error'); }
}

async function undoSplit(opId) {
  const op = state.boot.state.splitOps.find((o) => o.id === opId);
  const ok = await confirmDialog({
    title: '撤销拆分',
    message: `将撤销拆分「<b>${esc(op ? op.parentName : opId)}</b>」：父主题恢复为生效状态，${op ? op.children.length : ''} 个子主题标记为「已撤销」，拆分归属记录继续保留，并立即重新计算。`,
    confirmText: '撤销拆分并重算',
    danger: true,
  });
  if (!ok) return;
  try {
    const data = await api(`/api/split-ops/${encodeURIComponent(opId)}/undo`, { method: 'POST', body: {} });
    await refreshBoot();
    render();
    toast(`拆分已撤销，父主题恢复，报告 #${data.report.seq} 已生成`, 'success');
  } catch (err) { toast(err.message, 'error'); }
}

/* ---------------- 资料与审计视图 ---------------- */

function renderEvidence() {
  const b = state.boot;
  const st = b.state;
  const matchMap = new Map();
  if (b.latest) {
    for (const tr of b.latest.topics) {
      const push = (m, excluded) => {
        if (!matchMap.has(m.articleId)) matchMap.set(m.articleId, []);
        matchMap.get(m.articleId).push({ topic: tr.name, cls: tr.classification, excluded, reason: m.excludeReason });
      };
      (tr.matches || []).forEach((m) => push(m, false));
      (tr.excludedMatches || []).forEach((m) => push(m, true));
    }
  }
  const articles = [...st.articles].sort((a, c) => (a.createdAt < c.createdAt ? 1 : -1));
  const rows = articles.map((a) => {
    const matches = matchMap.get(a.id) || [];
    const topicChips = matches.length
      ? matches.map((m) => {
          const meta = CLASS_META[m.cls] || CLASS_META.missing;
          return `<span class="pill ${m.excluded ? 'pill-na' : meta.pill}" title="${m.excluded ? esc(m.reason || '已排除') : esc(m.topic)}">${m.excluded ? '🚫 ' : ''}${esc(m.topic)}</span>`;
        }).join(' ')
      : '<span class="muted" style="font-size:12px">未匹配任何生效主题</span>';
    return `<tr>
      <td style="min-width:280px">
        <div class="cell-title">${esc(a.title)}</div>
        <div class="cell-sub mono">${esc(a.id)} · 批次 ${esc(a.batchId || '—')}</div>
      </td>
      <td class="nowrap"><div>${esc(a.source || '未知来源')}</div><div class="cell-sub">${fmtTime(a.createdAt)}</div></td>
      <td><div style="display:flex;flex-wrap:wrap;gap:4px;max-width:300px">${topicChips}</div></td>
      <td>${a.excluded
        ? `<span class="pill pill-bad">已排除</span><div class="cell-sub" style="color:var(--red);max-width:220px">${esc(a.excludeReason || '')}</div>`
        : '<span class="pill pill-ok">已纳入</span>'}</td>
      <td><div class="btn-row">
        ${a.excluded
          ? `<button class="btn btn-sm btn-primary" onclick="includeArticle('${esc(a.id)}')">恢复纳入</button>`
          : `<button class="btn btn-sm btn-danger" onclick="excludeArticle('${esc(a.id)}')">排除（填依据）</button>`}
      </div></td>
    </tr>`;
  }).join('');

  const audit = [...st.audit].reverse();
  const timeline = audit.map((e) => {
    const tone = auditTone(e.action);
    return `<div class="tl-item ${tone}">
      <div class="tl-time">#${e.seq} · ${fmtTime(e.at)} · ${esc(e.actor || '运营')} · <span class="mono">${esc(e.action)}</span></div>
      <div class="tl-summary">${esc(e.summary)}</div>
      ${e.basis ? `<div class="tl-basis">依据：${esc(e.basis)}</div>` : ''}
    </div>`;
  }).join('');

  const calls = [...(b.modelCalls || [])].reverse();
  const callLog = calls.map((c) => `
    <div class="call-row">
      <div><b>${esc(c.purpose)}</b> · ${esc(c.model)} · ${c.tokens} tok · ${c.latencyMs}ms · ${fmtClock(c.at)}</div>
      <div class="call-prompt">Prompt: ${esc(c.prompt)}</div>
      <div class="call-out">Mock 输出: ${esc(c.output)}</div>
    </div>`).join('');

  document.getElementById('app').innerHTML = `
    <section class="card">
      <div class="card-head">
        <div><h2 class="card-title">资料清单与纳入 / 排除依据</h2>
        <div class="card-sub">匹配关系来自最新报告；排除操作必须填写依据，排除后不计入覆盖数量，但仍在报告“候选排除”中可查</div></div>
        <button class="btn btn-sm" onclick="goTab('report')">在报告中查看证据</button>
      </div>
      ${articles.length ? `<div class="table-wrap">
        <table class="data">
          <thead><tr><th>文章标题</th><th>来源 / 时间</th><th>匹配主题（最新报告）</th><th>范围状态</th><th>操作</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>` : '<div class="hint">暂无文章，请先到「导入资料」导入。</div>'}
    </section>

    <section class="grid grid-2">
      <div class="card mb-0">
        <div class="card-head"><div><h2 class="card-title">审计日志</h2>
        <div class="card-sub">全部操作按序号追加，包含动作、对象与依据</div></div>
        <span class="pill pill-dept">${audit.length} 条</span></div>
        <div class="timeline">${timeline || '<div class="hint">暂无审计记录。</div>'}</div>
      </div>
      <div class="card mb-0">
        <div class="card-head"><div><h2 class="card-title">本地 Mock 模型调用记录</h2>
        <div class="card-sub">每次重算对每个主题与总体建议各调用一次；完整日志见 <code>data/model-calls.jsonl</code></div></div>
        <span class="pill pill-kind">${(b.modelCalls || []).length} 条</span></div>
        <div class="call-log">${callLog || '<div class="hint">暂无模型调用记录。</div>'}</div>
      </div>
    </section>`;
}

function auditTone(action) {
  if (action === 'article.exclude' || action === 'topic.na') return 'tl-warn';
  if (action === 'article.include' || action === 'topic.activate' ||
      action === 'topic.merge.undo' || action === 'topic.split.undo') return 'tl-green';
  if (action === 'reset') return 'tl-danger';
  return '';
}

async function excludeArticle(id) {
  const reason = await promptReason({
    title: '排除文章',
    label: '排除依据（必填，将保留在审计与报告证据中）',
    placeholder: '例如：与已导入的某篇文章重复，或与计划主题无关',
    confirmText: '排除并重算',
    suggestions: ['与已有文章重复', '与计划主题无关', '内容质量不达标', '来源不可靠 / 转载存疑'],
  });
  if (!reason) return;
  try {
    await api(`/api/articles/${encodeURIComponent(id)}/decision`, { method: 'POST', body: { excluded: true, reason } });
    state.viewing = null;
    await refreshBoot();
    render();
    toast('文章已排除并重新计算', 'success');
  } catch (err) { toast(err.message, 'error'); }
}

async function includeArticle(id) {
  try {
    await api(`/api/articles/${encodeURIComponent(id)}/decision`, { method: 'POST', body: { excluded: false, reason: '' } });
    state.viewing = null;
    await refreshBoot();
    render();
    toast('文章已恢复纳入并重新计算', 'success');
  } catch (err) { toast(err.message, 'error'); }
}

init();
