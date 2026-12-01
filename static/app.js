const listEl = document.getElementById('list');
const tpl = document.getElementById('thread-tpl');
const searchEl = document.getElementById('search');
const filterEl = document.getElementById('filter');
const statusEl = document.getElementById('status');

const PRIO_LABEL = { high: '高', medium: '中', low: '低' };
let currentFilter = '';
let debounceTimer = null;

async function api(path, options) {
  const res = await fetch(path, options);
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || res.statusText);
  }
  return res.json();
}

function fmtTime(iso) {
  const d = new Date(iso);
  return d.toLocaleString('zh-CN', { hour12: false });
}

function effectivePriority(t) {
  return t.override ? t.override.priority : t.autoPriority;
}

async function load() {
  const q = encodeURIComponent(searchEl.value.trim());
  const threads = await api('/api/threads?q=' + q);
  render(threads);
}

function render(threads) {
  listEl.innerHTML = '';
  const visible = threads.filter(t => !currentFilter || effectivePriority(t) === currentFilter);
  if (visible.length === 0) {
    listEl.innerHTML = '<div class="empty">没有匹配的邮件</div>';
    return;
  }
  for (const t of visible) listEl.appendChild(renderCard(t));
}

function renderCard(t) {
  const node = tpl.content.cloneNode(true);
  const card = node.querySelector('.card');
  const prio = effectivePriority(t);
  card.classList.add('p-' + prio);
  if (t.override) card.classList.add('overridden');

  const badge = node.querySelector('.badge');
  badge.textContent = PRIO_LABEL[prio];
  badge.classList.add(prio);

  node.querySelector('.subject').textContent = t.subject;

  const latest = t.messages[t.messages.length - 1];
  const accounts = (t.accounts || []).join('、');
  node.querySelector('.meta').textContent =
    `${latest.from} · ${t.messages.length} 封邮件 · 来源账号：${accounts} · 更新于 ${fmtTime(t.updatedAt)}`;

  const reasonsEl = node.querySelector('.reasons');
  for (const r of t.reasons || []) {
    const li = document.createElement('li');
    li.textContent = r;
    reasonsEl.appendChild(li);
  }

  if (t.override) {
    node.querySelector('.override-info').textContent =
      `人工覆盖为「${PRIO_LABEL[t.override.priority]}」` +
      (t.override.reason ? `：${t.override.reason}` : '') +
      `（${fmtTime(t.override.at)}）`;
  }

  const select = node.querySelector('.prio-select');
  select.value = prio;
  const reasonInput = node.querySelector('.reason-input');

  node.querySelector('.apply').addEventListener('click', async () => {
    await api(`/api/threads/${t.id}/override`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ priority: select.value, reason: reasonInput.value.trim() }),
    });
    flash('已保存人工覆盖');
    await load();
  });

  node.querySelector('.clear').addEventListener('click', async () => {
    await api(`/api/threads/${t.id}/override`, { method: 'DELETE' });
    flash('已恢复自动排序');
    await load();
  });

  const detail = node.querySelector('.detail');
  node.querySelector('.toggle-detail').addEventListener('click', () => {
    detail.hidden = !detail.hidden;
  });

  const msgsEl = node.querySelector('.messages');
  for (const m of t.messages) {
    const div = document.createElement('div');
    div.className = 'message';
    const meta = document.createElement('div');
    meta.className = 'm-meta';
    meta.textContent = `${m.from} → ${(m.to || []).join(', ')} · 账号 ${m.account} · ${fmtTime(m.date)}`;
    const body = document.createElement('div');
    body.textContent = m.body;
    div.append(meta, body);
    msgsEl.appendChild(div);
  }

  const histEl = node.querySelector('.history');
  for (const h of t.history || []) {
    const li = document.createElement('li');
    li.textContent = `${fmtTime(h.at)}：${PRIO_LABEL[h.from]} → ${PRIO_LABEL[h.to]}` +
      `（来源邮件 ${h.sourceMessage}${h.sourceAccount ? ' / 账号 ' + h.sourceAccount : ''}` +
      `${h.overrideReason ? '，覆盖理由：' + h.overrideReason : ''}）`;
    histEl.appendChild(li);
  }
  if (!t.history || t.history.length === 0) {
    const li = document.createElement('li');
    li.textContent = '暂无变更';
    histEl.appendChild(li);
  }
  return node;
}

function flash(msg) {
  statusEl.textContent = msg;
  setTimeout(() => { statusEl.textContent = ''; }, 2500);
}

searchEl.addEventListener('input', () => {
  clearTimeout(debounceTimer);
  debounceTimer = setTimeout(load, 250);
});
filterEl.addEventListener('change', () => {
  currentFilter = filterEl.value;
  load();
});

// Live refresh: server pushes an event whenever mail arrives or an override
// changes, so the sorted list updates instantly without a manual reload.
function connectEvents() {
  const es = new EventSource('/api/events');
  es.onmessage = () => { load(); flash('收件箱已刷新'); };
  es.onerror = () => { es.close(); setTimeout(connectEvents, 3000); };
}

// --- demo: simulate incoming mail -------------------------------------
const demoPool = [
  () => ({
    messageId: '<sec-' + Date.now() + '@corp.com>', account: 'work@corp.com',
    from: 'security@corp.com', to: ['me@corp.com'],
    subject: '账号异常登录提醒', body: '检测到异常登录，请务必今天内确认，action required。',
  }),
  () => ({
    messageId: '<promo-' + Date.now() + '@shop.com>', account: 'personal@gmail.com',
    from: 'deals@shop.com', to: ['me@gmail.com'],
    subject: '限时优惠通知', body: '本周特价商品一览。',
  }),
  () => ({
    messageId: '<deploy-' + Date.now() + '@corp.com>', account: 'work@corp.com',
    from: 'pm@corp.com', to: ['team@corp.com'],
    subject: 'Re: 发布窗口确认', body: '再次提醒：请尽快回复确认，截止今天。',
  }),
  () => ({
    messageId: '<q4-plan-1@corp.com>', account: 'backup@corp.com',
    from: 'boss@corp.com', to: ['me@corp.com'],
    subject: 'Q4 规划评审 - 请审批', body: '请在明天前完成 Q4 规划文档的审批，action required。截止明天 18:00。',
  }),
];
let demoIdx = 0;
document.getElementById('simulate').addEventListener('click', async () => {
  const mail = demoPool[demoIdx++ % demoPool.length]();
  await api('/api/ingest', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(mail),
  });
  // SSE will trigger the refresh; load() here is a fallback.
  await load();
});

load();
connectEvents();
