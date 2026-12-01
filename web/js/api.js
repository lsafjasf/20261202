/* GoalFlow front-end: API client and shared helpers (vanilla JS, no deps). */

const API = {
  actorId: 'u-linlan',

  async request(method, path, body) {
    const headers = { 'X-Actor-Id': API.actorId };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const res = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const raw = await res.text();
    let data = null;
    if (raw) {
      try { data = JSON.parse(raw); } catch { data = { raw }; }
    }
    if (!res.ok) {
      const message = data?.error?.message || `请求失败（HTTP ${res.status}）`;
      const err = new Error(message);
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return data;
  },

  state: () => API.request('GET', '/api/state'),
  audit: () => API.request('GET', '/api/audit'),
  suggest: (text, quarter) => API.request('POST', '/api/mock/suggest', { text, quarter }),
  createGoal: (patch, origin) => API.request('POST', '/api/goals', { ...patch, origin }),
  updateGoal: (id, patch) => API.request('PUT', `/api/goals/${encodeURIComponent(id)}`, patch),
  deleteGoal: (id) => API.request('DELETE', `/api/goals/${encodeURIComponent(id)}`),
  submitGoal: (id) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/submit`),
  withdrawGoal: (id) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/withdraw`),
  approveGoal: (id, note) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/approve`, { note }),
  rejectGoal: (id, reason) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/reject`, { reason }),
  addCheckin: (id, payload) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/checkins`, payload),
  deleteCheckin: (recordId) => API.request('DELETE', `/api/checkins/${encodeURIComponent(recordId)}`),
  previewChange: (id, patch) => API.request('POST', `/api/goals/${encodeURIComponent(id)}/preview-change`, patch),
  applyChange: (id, patch, note, approve) =>
    API.request('POST', `/api/goals/${encodeURIComponent(id)}/apply-change`, { patch, note, approve }),
  resolveConflict: (conflictId, decision, note) =>
    API.request('POST', `/api/conflicts/${encodeURIComponent(conflictId)}/resolve`, { decision, note }),
  reset: () => API.request('POST', '/api/admin/reset'),
};

/* ---------- helpers ---------- */

function esc(value) {
  if (value === null || value === undefined) return '';
  return String(value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function uid(prefix) {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

function fmtDateTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

function fmtDate(iso) {
  if (!iso) return '';
  return String(iso).slice(0, 10);
}

const STATUS_META = {
  draft: { label: '草稿', cls: 'badge-draft' },
  submitted: { label: '待主管确认', cls: 'badge-submitted' },
  approved: { label: '已确认', cls: 'badge-approved' },
  rejected: { label: '已退回', cls: 'badge-rejected' },
  deleted: { label: '已删除', cls: 'badge-deleted' },
};

const CONFLICT_STATUS_META = {
  open: { label: '待处理', cls: 'conf-open' },
  applied: { label: '修订已生效', cls: 'conf-applied' },
  aligned: { label: '已对齐', cls: 'conf-aligned' },
  kept: { label: '保留旧承诺', cls: 'conf-kept' },
  discuss: { label: '协商中', cls: 'conf-discuss' },
  closed: { label: '已关闭', cls: 'conf-closed' },
};

const SEVERITY_META = {
  blocking: { label: '阻断 · 涉及进度/承诺', cls: 'sev-blocking' },
  warning: { label: '需逐项复核', cls: 'sev-warning' },
  info: { label: '信息', cls: 'sev-info' },
};

const LEVEL_META = {
  company: { label: '公司级' },
  department: { label: '部门级' },
  team: { label: '团队级' },
  personal: { label: '个人级' },
};

const EVENT_META = {
  goal_created: { label: '创建目标', cls: '' },
  goal_edited: { label: '编辑保存', cls: '' },
  goal_deleted: { label: '删除目标', cls: 't-reject' },
  goal_submitted: { label: '提交确认', cls: '' },
  goal_withdrawn: { label: '撤回目标', cls: '' },
  goal_approved: { label: '主管通过', cls: 't-approve' },
  goal_rejected: { label: '退回修改', cls: 't-reject' },
  progress_logged: { label: '进度打卡', cls: 't-progress' },
  progress_corrected: { label: '进展更正', cls: 't-progress' },
  change_applied: { label: '版本修订', cls: 't-conflict' },
  conflict_aligned: { label: '冲突对齐', cls: 't-approve' },
  conflict_kept: { label: '保留承诺', cls: 't-conflict' },
  conflict_discuss: { label: '发起协商', cls: 't-conflict' },
  conflict_closed: { label: '关闭冲突', cls: 't-conflict' },
};

function statusBadge(status) {
  const m = STATUS_META[status] || { label: status, cls: 'badge-draft' };
  return `<span class="badge ${m.cls}">${esc(m.label)}</span>`;
}

function conflictStatusBadge(status) {
  const m = CONFLICT_STATUS_META[status] || { label: status, cls: 'conf-open' };
  return `<span class="badge ${m.cls}">${esc(m.label)}</span>`;
}

function severityBadge(sev) {
  const m = SEVERITY_META[sev] || SEVERITY_META.info;
  return `<span class="badge ${m.cls}">${esc(m.label)}</span>`;
}

function toast(message, type = 'info') {
  const root = document.getElementById('toastRoot');
  const el = document.createElement('div');
  el.className = `toast ${type === 'error' ? 'error' : type === 'success' ? 'success' : ''}`;
  el.textContent = message;
  root.appendChild(el);
  setTimeout(() => {
    el.style.opacity = '0';
    el.style.transition = 'opacity .3s';
    setTimeout(() => el.remove(), 320);
  }, 3600);
}

function openModal(innerHtml, { narrow = false } = {}) {
  const root = document.getElementById('modalRoot');
  root.innerHTML = `
    <div class="modal-overlay" data-modal-overlay>
      <div class="modal ${narrow ? 'narrow' : ''}" role="dialog" aria-modal="true">
        ${innerHtml}
      </div>
    </div>`;
  document.body.style.overflow = 'hidden';
  return root.querySelector('.modal');
}

function closeModal() {
  document.getElementById('modalRoot').innerHTML = '';
  document.body.style.overflow = '';
}

document.addEventListener('click', (e) => {
  if (e.target.matches('[data-modal-close]') || e.target.hasAttribute('data-modal-overlay')) {
    if (e.target.hasAttribute('data-modal-overlay')) closeModal();
  }
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && document.getElementById('modalRoot').children.length) closeModal();
});
