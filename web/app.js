const ICONS = {
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-3.6-3.6"/>',
  chevron: '<path d="m9 18 6-6-6-6"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>',
  play: '<path d="m8 5 11 7-11 7V5Z"/>',
  close: '<path d="M18 6 6 18M6 6l12 12"/>',
  alert: '<path d="M12 9v4"/><path d="M12 17h.01"/><path d="M10.3 3.9 2.4 17.7A2 2 0 0 0 4.1 20h15.8a2 2 0 0 0 1.7-2.3L13.7 3.9a2 2 0 0 0-3.4 0Z"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/>',
  record: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v7c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12v7c0 1.7 3.6 3 8 3s8-1.3 8-3v-7"/>',
  external: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.4 2.5 3.7 5.6 3.7 9S14.4 18.5 12 21c-2.4-2.5-3.7-5.6-3.7-9S9.6 5.5 12 3Z"/>',
  model: '<rect x="5" y="5" width="14" height="14" rx="3"/><path d="M9 9h6v6H9zM9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>',
  shield: '<path d="M12 22s8-3.6 8-10V5l-8-3-8 3v7c0 6.4 8 10 8 10Z"/><path d="m9 12 2 2 4-4"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.5.5l2-2a5 5 0 0 0-7-7l-1.2 1.2"/><path d="M14 11a5 5 0 0 0-7.5-.5l-2 2a5 5 0 0 0 7 7l1.2-1.2"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>',
  inbox: '<path d="M4 4h16v8h-5l-2 3h-2l-2-3H4Z"/><path d="M4 12v6a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-6"/>',
  filter: '<path d="M3 5h18l-7 8v6l-4 2v-8Z"/>',
  spark: '<path d="m12 3 1.4 4.6L18 9l-4.6 1.4L12 15l-1.4-4.6L6 9l4.6-1.4Z"/><path d="m18 16 .8 2.2L21 19l-2.2.8L18 22l-.8-2.2L15 19l2.2-.8Z"/>',
  bolt: '<path d="m13 2-9 12h7l-1 8 10-12h-7l1-8Z"/>',
  terminal: '<path d="m8 9-4 3 4 3M12 17h7"/><rect x="2" y="4" width="20" height="16" rx="2"/>',
  retry: '<path d="M4 12a8 8 0 1 1 2.3 5.7"/><path d="M4 18v-6h6"/>',
  fallback: '<path d="M4 7h10a4 4 0 0 1 0 8H8"/><path d="m11 12-3 3 3 3"/><path d="M20 17h-3"/>',
  comp: '<path d="M7 4 3 8l4 4"/><path d="M3 8h11a5 5 0 0 1 5 5v1"/><path d="M17 20l4-4-4-4"/>',
}

const STATUS_LABEL = {
  success: '成功',
  failed: '失败',
  degraded: '降级',
  running: '进行中',
  skipped: '已跳过',
}

const PERMISSION_LABEL = {
  read: '读取',
  write: '写入',
  external: '外部',
  internal: '内部推理',
  auto: '自动授权',
  approved: '人工批准',
  restricted: '受限',
}

const IMPACT_LABEL = {
  file: '文件',
  record: '记录',
  external: '外部动作',
}

const IMPACT_STATE_LABEL = {
  unchanged: '未变更',
  partial: '部分生效',
  failed: '失败',
  created: '已创建',
  recovered: '已恢复',
  rolled_back: '已回滚',
}

const RELATION_LABEL = {
  retry: '重试',
  fallback: '降级',
  compensation: '补偿',
}

const state = {
  data: null,
  filters: { query: '', status: 'all', tool: 'all', abnormal: false },
  expanded: new Set(),
  selectedTaskId: null,
  selectedCallId: null,
  toastTimer: null,
  running: false,
}

function icon(name, extraClass = '') {
  const path = ICONS[name] || ICONS.terminal
  return `<span class="icon ${extraClass}" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${path}</svg></span>`
}

function escapeHTML(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#039;')
}

function formatDuration(ms) {
  if (!ms && ms !== 0) return '—'
  if (ms < 1000) return `${ms} ms`
  return `${(ms / 1000).toFixed(ms < 10000 ? 2 : 1)} s`
}

function formatClock(iso) {
  if (!iso) return '—'
  const value = String(iso)
  const match = value.match(/T(\d{2}:\d{2}:\d{2})/)
  return match ? match[1] : value
}

function formatDate(iso) {
  if (!iso) return '—'
  return String(iso).slice(5, 10).replace('-', '/')
}

function statusChip(status, label) {
  const safe = STATUS_LABEL[status] ? status : 'running'
  return `<span class="status-chip ${safe}">${escapeHTML(label || STATUS_LABEL[status] || status)}</span>`
}

function categoryIcon(category) {
  const names = { file: 'file', record: 'record', external: 'external', model: 'model' }
  return names[category] || 'terminal'
}

function toolIcon(category, extra = '') {
  return `<span class="tool-icon ${escapeHTML(category)} ${extra}">${icon(categoryIcon(category))}</span>`
}

function sideEffectClass(effect) {
  const value = String(effect)
  if (value.startsWith('external:') || value.startsWith('notification:')) return 'external'
  if (value.includes(':write') || value.includes(':create') || value.includes(':update') || value.includes(':append') || value.includes(':assign') || value.includes(':attempt')) return 'write'
  return ''
}

function retryCount(tasks) {
  return tasks.reduce((total, task) => total + task.retryCount + task.fallbackCount + task.compensationCount, 0)
}

function summarizeTotals(tasks) {
  return tasks.reduce((result, task) => {
    result.files += task.impactSummary.files
    result.records += task.impactSummary.records
    result.external += task.impactSummary.external
    result.failed += task.impactSummary.failed
    result.masked += task.maskedCount
    result.retry += task.retryCount
    result.fallback += task.fallbackCount
    result.compensation += task.compensationCount
    return result
  }, { files: 0, records: 0, external: 0, failed: 0, masked: 0, retry: 0, fallback: 0, compensation: 0 })
}

function currentTask() {
  if (!state.data) return null
  return state.data.tasks.find((task) => task.id === state.selectedTaskId) || null
}

function currentCall() {
  const task = currentTask()
  if (!task) return null
  const index = task.allCalls.findIndex((call) => call.id === state.selectedCallId)
  if (index < 0) return null
  return { ...task.allCalls[index], nodeIndex: index + 1, task }
}

async function fetchOverview() {
  const response = await fetch('/api/tasks', { headers: { Accept: 'application/json' } })
  if (!response.ok) throw new Error(`加载失败 (${response.status})`)
  return response.json()
}

async function boot() {
  renderLoading()
  try {
    const data = await fetchOverview()
    applyData(data, true)
  } catch (error) {
    renderFatal(error)
  }
}

function applyData(data, initial = false) {
  state.data = data
  if (!data.tasks.length) {
    state.selectedTaskId = null
    state.selectedCallId = null
    renderApp()
    return
  }

  if (initial || !data.tasks.some((task) => task.id === state.selectedTaskId)) {
    const first = data.tasks[0]
    state.expanded.add(first.id)
    const target = first.allCalls.find((call) => call.status === 'failed' && call.impacts?.length)
      || first.allCalls.find((call) => call.status === 'failed')
      || first.allCalls[0]
    state.selectedTaskId = first.id
    state.selectedCallId = target?.id || null
  }
  renderApp()
}

function renderLoading() {
  document.querySelector('#app').innerHTML = `
    <header class="topbar">
      ${brandMarkup()}
      <div class="topbar-right"><span class="freshness"><span class="live-dot"></span>连接本地追踪库</span></div>
    </header>
    <div class="page-head">
      <div>
        <div class="eyebrow">Agent observability</div>
        <h1>智能体工具调用 <span>追踪台</span></h1>
        <p class="page-sub">正在读取本地 JSON 追踪记录…</p>
      </div>
    </div>
    <div class="skeleton-list">
      <div class="skeleton"></div><div class="skeleton"></div><div class="skeleton"></div>
    </div>`
}

function renderFatal(error) {
  document.querySelector('#app').innerHTML = `
    <header class="topbar">${brandMarkup()}</header>
    <div class="empty-state" style="margin-top:40px">
      ${icon('alert')}
      <h3>无法读取追踪数据</h3>
      <p>${escapeHTML(error.message)}</p>
      <button class="btn" data-action="refresh">${icon('refresh')}重新加载</button>
    </div>`
}

function brandMarkup() {
  return `<div class="brand">
    <div class="brand-mark">T</div>
    <div>
      <div class="brand-name">Traceboard</div>
      <div class="brand-sub">Agent tool telemetry</div>
    </div>
  </div>`
}

function statsMarkup() {
  const stats = state.data.stats
  const totals = summarizeTotals(state.data.tasks)
  return `<div class="stats-grid">
    <div class="stat-card">
      <div class="stat-label"><span>任务总数</span><span class="stat-dot"></span></div>
      <div class="stat-value">${stats.taskCount}</div>
      <div class="stat-foot">${stats.degradedCount} 个降级任务待复核</div>
    </div>
    <div class="stat-card">
      <div class="stat-label"><span>工具调用</span>${icon('terminal')}</div>
      <div class="stat-value">${stats.callCount}</div>
      <div class="stat-foot">本地 mock · JSON 持久化</div>
    </div>
    <div class="stat-card">
      <div class="stat-label"><span>失败调用</span><span class="stat-dot red"></span></div>
      <div class="stat-value">${stats.failureCount}</div>
      <div class="stat-foot">${totals.retry} 重试 · ${totals.fallback} 降级 · ${totals.compensation} 补偿</div>
    </div>
    <div class="stat-card">
      <div class="stat-label"><span>平均节点耗时</span>${icon('clock')}</div>
      <div class="stat-value">${formatDuration(stats.averageLatency).replace(' ms', '<small>ms</small>').replace(' s', '<small>s</small>')}</div>
      <div class="stat-foot">跨 ${stats.callCount} 个调用节点</div>
    </div>
    <div class="stat-card">
      <div class="stat-label"><span>影响对象</span><span class="stat-dot amber"></span></div>
      <div class="stat-value">${stats.affectedTotal}</div>
      <div class="stat-foot">${totals.files} 文件 · ${totals.records} 记录 · ${totals.external} 外部</div>
    </div>
  </div>`
}

function toolbarMarkup() {
  const tools = [...new Set(state.data.tasks.flatMap((task) => task.allCalls.map((call) => call.tool)))].sort()
  return `<div class="toolbar">
    <div class="search-wrap">
      ${icon('search')}
      <input id="search-input" class="search-input" type="search" value="${escapeHTML(state.filters.query)}" placeholder="搜索任务、工具、参数或影响对象…" autocomplete="off" />
      <button class="search-clear" data-action="clear-search" aria-label="清空搜索">${icon('close')}</button>
    </div>
    <div class="segmented" aria-label="任务状态筛选">
      ${['all', 'failed', 'degraded', 'success'].map((value) => `<button class="segment" data-status="${value}" data-role="status-filter">${value === 'all' ? '全部' : STATUS_LABEL[value]}</button>`).join('')}
    </div>
    <div class="select-wrap">
      <select id="tool-filter" class="filter-select" aria-label="工具筛选">
        <option value="all">全部工具</option>
        ${tools.map((tool) => `<option value="${escapeHTML(tool)}">${escapeHTML(tool)}</option>`).join('')}
      </select>
      ${icon('filter')}
    </div>
    <button class="toggle" data-action="toggle-abnormal">
      <span class="toggle-track"></span>
      仅异常任务
    </button>
  </div>`
}

function appMarkup() {
  return `<header class="topbar">
    ${brandMarkup()}
    <div class="topbar-right">
      <span class="local-pill"><span class="live-dot"></span>LOCAL MOCK</span>
      <span class="freshness" id="freshness">更新于 ${new Date().toLocaleTimeString('zh-CN', { hour12: false })}</span>
      <button class="btn btn-ghost btn-icon" data-action="refresh" title="刷新追踪数据">${icon('refresh')}</button>
      <button class="btn btn-primary" data-action="run-mock">${icon('play')}<span>运行 Mock 任务</span></button>
    </div>
  </header>
  <section>
    <div class="page-head">
      <div>
        <div class="eyebrow">Agent observability / tool traces</div>
        <h1>智能体工具调用 <span>追踪台</span></h1>
        <p class="page-sub">逐节点审计参数、权限、耗时与副作用；从失败点定位受影响的文件、记录和外部动作。</p>
      </div>
      <div class="page-actions">
        <button class="btn" data-action="expand-all">${icon('terminal')}展开全部</button>
        <button class="btn" data-action="collapse-all">${icon('chevron')}收起调用链</button>
      </div>
    </div>
    ${statsMarkup()}
    ${toolbarMarkup()}
    <div class="result-meta">
      <span class="result-count" id="result-count"></span>
      <span id="filter-hint">${state.data.stats.callCount} 个调用节点 · 字段展示前已脱敏</span>
    </div>
    <div class="workspace-grid">
      <div class="task-list" id="task-list"></div>
      <aside class="inspector-column" id="inspector-column"></aside>
    </div>
  </section>
  <div id="toast" class="toast">${icon('spark')}<span></span></div>`
}

function renderApp() {
  document.querySelector('#app').innerHTML = appMarkup()
  syncToolbar()
  renderTaskList()
  renderInspector()
}

function syncToolbar() {
  const search = document.querySelector('#search-input')
  if (search) {
    search.value = state.filters.query
    document.querySelector('.search-clear').style.display = state.filters.query ? 'grid' : 'none'
  }
  document.querySelectorAll('[data-role="status-filter"]').forEach((button) => {
    button.classList.toggle('active', button.dataset.status === state.filters.status)
  })
  const select = document.querySelector('#tool-filter')
  if (select) select.value = state.filters.tool
  document.querySelector('[data-action="toggle-abnormal"]')?.classList.toggle('active', state.filters.abnormal)
}

function taskMatches(task) {
  if (state.filters.status !== 'all' && task.status !== state.filters.status) return false
  if (state.filters.tool !== 'all' && !task.allCalls.some((call) => call.tool === state.filters.tool)) return false
  if (state.filters.abnormal && task.status === 'success' && task.failureCount === 0) return false

  const query = state.filters.query.trim().toLowerCase()
  if (!query) return true
  const haystack = [
    task.id,
    task.title,
    task.goal,
    task.agent,
    task.model,
    task.trigger,
    ...task.allCalls.flatMap((call) => [
      call.label,
      call.tool,
      call.paramSummary,
      call.returnStatus,
      call.error || '',
      ...(call.sideEffects || []),
      ...(call.impacts || []).flatMap((item) => [item.id, item.label, item.detail]),
    ]),
  ].join(' ').toLowerCase()
  return haystack.includes(query)
}

function filteredTasks() {
  return state.data.tasks.filter(taskMatches)
}

function renderTaskList() {
  const list = document.querySelector('#task-list')
  if (!list) return
  const tasks = filteredTasks()
  const callTotal = tasks.reduce((total, task) => total + task.callCount, 0)
  const count = document.querySelector('#result-count')
  if (count) {
    count.innerHTML = `<strong>${tasks.length}</strong> 个任务 / <strong>${callTotal}</strong> 个调用节点`
  }

  if (!tasks.length) {
    list.innerHTML = `<div class="empty-state">
      ${icon('inbox')}
      <h3>没有匹配的追踪记录</h3>
      <p>尝试放宽状态、工具或关键词筛选。</p>
      <button class="btn" data-action="reset-filters">${icon('refresh')}清除筛选</button>
    </div>`
    return
  }

  list.innerHTML = tasks.map(taskCardMarkup).join('')
}

function taskCardMarkup(task) {
  if (!task) return ''
  const expanded = state.expanded.has(task.id)
  const impactTotal = task.impactSummary.files + task.impactSummary.records + task.impactSummary.external
  const selected = state.selectedTaskId === task.id
  const cardClass = [
    'task-card',
    expanded ? 'expanded' : '',
    task.failureCount > 0 ? 'has-failure' : '',
    task.status === 'degraded' ? 'has-degraded' : '',
    selected ? 'selected' : '',
  ].filter(Boolean).join(' ')

  return `<article class="${cardClass}" data-task-card="${escapeHTML(task.id)}">
    <header class="task-head" data-toggle-task="${escapeHTML(task.id)}">
      <button class="chevron-btn" aria-label="${expanded ? '收起' : '展开'}调用链">${icon('chevron')}</button>
      <div class="task-content">
        <div class="task-kicker"><span>${escapeHTML(formatDate(task.startedAt))}</span><code>${escapeHTML(task.id)}</code><span>·</span><span>${escapeHTML(task.agent)}</span></div>
        <div class="task-title-row">
          ${statusChip(task.status)}
          <h2 class="task-title">${escapeHTML(task.title)}</h2>
        </div>
        <p class="task-goal">${escapeHTML(task.goal)}</p>
        <div class="task-meta">
          <span>${icon('clock')}${escapeHTML(formatClock(task.startedAt))} 启动</span>
          <span>${icon('model')}${escapeHTML(task.model)}</span>
          <span>${icon('bolt')}${escapeHTML(task.trigger)}</span>
        </div>
      </div>
      <div class="task-aside">
        <div class="task-metrics">
          <div class="task-metric"><span>调用</span><strong>${task.callCount}</strong></div>
          <div class="task-metric"><span>失败</span><strong class="${task.failureCount ? 'danger' : ''}">${task.failureCount}</strong></div>
          <div class="task-metric"><span>链路耗时</span><strong>${escapeHTML(formatDuration(task.durationMs))}</strong></div>
        </div>
        ${impactTotal ? `<button class="impact-jump" data-impact-task="${escapeHTML(task.id)}">${icon('alert')}<strong>${impactTotal}</strong> 处影响 · 定位</button>` : ''}
      </div>
    </header>
    ${expanded ? taskFlowMarkup(task) : ''}
  </article>`
}

function taskFlowMarkup(task) {
  return `<div class="task-flow">
    <div class="flow-head">
      <div class="flow-title">${icon('terminal')}<strong>调用链</strong><span>${task.callCount} 节点 · ${task.retryCount + task.fallbackCount + task.compensationCount} 个关联分支</span></div>
      <div class="flow-legend">
        <span class="legend-item"><span class="legend-dot retry"></span>重试</span>
        <span class="legend-item"><span class="legend-dot comp"></span>降级 / 补偿</span>
      </div>
    </div>
    <div class="chain">
      ${task.calls.map((call) => callNodeMarkup(task, call, 0)).join('')}
    </div>
  </div>`
}

function callNodeMarkup(task, call, depth) {
  const allIndex = task.allCalls.findIndex((item) => item.id === call.id)
  const nodeIndex = allIndex + 1
  const selected = state.selectedTaskId === task.id && state.selectedCallId === call.id
  const relation = call.relation
  const relationClass = relation ? relation.type : ''
  const impactCount = call.impacts?.length || 0
  const sideEffects = call.sideEffects || []
  const visibleEffects = sideEffects.slice(0, 3)
  const children = call.children || []
  const nodeClasses = [
    'chain-node',
    depth === 0 ? 'is-root' : '',
    `status-${call.status}`,
    selected ? 'status-selected' : '',
  ].filter(Boolean).join(' ')

  return `<div class="${nodeClasses}" style="--depth:${depth}">
    <span class="node-index">${String(nodeIndex).padStart(2, '0')}</span>
    <div class="call-card status-${escapeHTML(call.status)} ${selected ? 'selected' : ''}" data-call-id="${escapeHTML(call.id)}" data-task-id="${escapeHTML(task.id)}" tabindex="0" role="button" aria-label="查看 ${escapeHTML(call.label)} 节点详情">
      <div class="call-row">
        ${toolIcon(call.category)}
        <span class="call-label">${escapeHTML(call.label)}</span>
        <code class="call-tool">${escapeHTML(call.tool)}</code>
        ${relation ? `<span class="relation-pill ${relationClass}" data-origin-call="${escapeHTML(relation.originCallId)}" title="${escapeHTML(relation.reason)}">${icon(relationClass === 'retry' ? 'retry' : relationClass === 'fallback' ? 'fallback' : 'comp')}${RELATION_LABEL[relation.type]} → ${String(call.originNodeIndex).padStart(2, '0')}</span>` : ''}
        <span class="call-row-spacer"></span>
        <span class="call-status ${escapeHTML(call.status)}">${escapeHTML(STATUS_LABEL[call.status] || call.status)}</span>
        <span class="call-duration">${escapeHTML(formatDuration(call.durationMs))}</span>
      </div>
      <div class="call-param-line">${escapeHTML(call.paramSummary || '无参数')}</div>
      <div class="call-flags">
        <span class="mini-chip permission">${icon('shield')}${escapeHTML(PERMISSION_LABEL[call.permission.scope] || call.permission.scope)} · ${escapeHTML(PERMISSION_LABEL[call.permission.mode] || call.permission.mode)}</span>
        ${visibleEffects.map((effect) => `<span class="mini-chip side-effect ${sideEffectClass(effect)}">${escapeHTML(effect)}</span>`).join('')}
        ${sideEffects.length > visibleEffects.length ? `<span class="mini-chip">+${sideEffects.length - visibleEffects.length}</span>` : ''}
        ${impactCount ? `<span class="mini-chip impact">${icon('alert')}${impactCount} 处影响</span>` : ''}
      </div>
    </div>
    ${children.map((child) => callNodeMarkup(task, child, depth + 1)).join('')}
  </div>`
}

function renderInspector() {
  const column = document.querySelector('#inspector-column')
  if (!column) return
  const call = currentCall()
  if (!call) {
    column.innerHTML = `<div class="inspector">
      <div class="inspector-head"><span class="inspector-title"><span class="pulse"></span>节点检查器</span></div>
      <div class="inspector-empty">${icon('terminal')}<p>选择调用链中的一个节点查看详情</p></div>
    </div>`
    return
  }

  const impacts = call.impacts || []
  const effects = call.sideEffects || []
  const params = Object.entries(call.params || {}).sort(([a], [b]) => a.localeCompare(b))
  const conditionClass = call.status === 'failed' ? 'danger' : call.status === 'degraded' ? 'warn' : 'accent'

  column.innerHTML = `<aside class="inspector">
    <div class="inspector-head">
      <span class="inspector-title"><span class="pulse"></span>节点检查器</span>
      <span class="inspector-id">NODE-${String(call.nodeIndex).padStart(2, '0')}</span>
    </div>
    <div class="inspector-body">
      <div class="node-hero">
        <div class="node-hero-top">
          ${toolIcon(call.category)}
          <div class="node-hero-copy">
            <div class="node-eyebrow">
              <span class="node-number">STEP ${String(call.nodeIndex).padStart(2, '0')}</span>
              <span class="mini-chip">${escapeHTML(IMPACT_LABEL[call.category] || call.category)}</span>
            </div>
            <h2>${escapeHTML(call.label)}</h2>
            <code class="node-tool">${escapeHTML(call.tool)}</code>
          </div>
          <div class="node-hero-status">
            ${statusChip(call.status)}
            <span class="node-number">${escapeHTML(formatClock(call.startedAt))}</span>
          </div>
        </div>
        <div class="meta-grid">
          <div class="meta-cell"><span>耗时</span><strong>${escapeHTML(formatDuration(call.durationMs))}</strong></div>
          <div class="meta-cell"><span>返回状态</span><strong class="${conditionClass}">${escapeHTML(call.returnStatus || '—')}</strong></div>
          <div class="meta-cell"><span>权限</span><strong>${escapeHTML(PERMISSION_LABEL[call.permission.scope] || call.permission.scope)} · ${escapeHTML(PERMISSION_LABEL[call.permission.mode] || call.permission.mode)}</strong></div>
          <div class="meta-cell"><span>风险级别</span><strong class="${call.permission.risk === 'high' ? 'danger' : call.permission.risk === 'medium' ? 'warn' : 'accent'}">${escapeHTML(riskLabel(call.permission.risk))}</strong></div>
        </div>
      </div>
      ${call.relation ? relationCallout(call) : ''}
      <section class="detail-section">
        <div class="section-title">
          <h3>参数摘要</h3>
          ${call.maskedCount > 0 ? `<span class="masked-note">${icon('shield')}${call.maskedCount} 项已脱敏</span>` : '<span class="section-count">原始参数</span>'}
        </div>
        <div class="param-summary">${escapeHTML(call.paramSummary || '无参数')}</div>
        <div class="param-list">
          ${params.length ? params.map(([key, value]) => `<div class="param-row">
            <span class="param-key">${escapeHTML(key)}</span>
            <pre class="param-value ${call.maskedFields?.includes(key) ? 'masked' : ''}">${escapeHTML(formatParamValue(value))}</pre>
          </div>`).join('') : '<div class="param-row"><span class="param-key">—</span><pre class="param-value">无参数</pre></div>'}
        </div>
        ${call.maskedFields?.length ? `<div class="sensitive-list">${call.maskedFields.map((field) => `<span class="sensitive-chip">${icon('shield')}${escapeHTML(field)}</span>`).join('')}</div>` : ''}
      </section>
      <section class="detail-section">
        <div class="section-title"><h3>权限与副作用</h3><span class="section-count">${effects.length} 个关键词</span></div>
        <div class="permission-card">
          <div class="permission-main">
            <strong>${escapeHTML(PERMISSION_LABEL[call.permission.scope] || call.permission.scope)} · ${escapeHTML(PERMISSION_LABEL[call.permission.mode] || call.permission.mode)}</strong>
            <span>${escapeHTML(call.permission.grantedBy)} · ${escapeHTML(call.permission.resource)}</span>
          </div>
          <span class="risk-badge ${escapeHTML(call.permission.risk)}">${escapeHTML(riskLabel(call.permission.risk))}</span>
        </div>
        <div class="effect-list">
          ${effects.length ? effects.map((effect) => `<span class="effect-chip ${sideEffectClass(effect)}">${icon(sideEffectIcon(effect))}${escapeHTML(effect)}</span>`).join('') : '<span class="effect-chip">无副作用</span>'}
        </div>
      </section>
      <section class="detail-section">
        <div class="section-title"><h3>返回结果</h3><span class="section-count">${escapeHTML(call.category)}</span></div>
        <div class="return-box">
          <div class="return-head"><span>RETURN STATUS</span><code>${escapeHTML(call.returnStatus || '—')}</code></div>
          <div class="return-body ${call.error ? 'error' : ''}">${escapeHTML(call.error || call.returnSummary || '无返回摘要')}</div>
        </div>
      </section>
      ${impacts.length ? impactSectionMarkup(impacts) : ''}
      ${call.status === 'failed' && !impacts.length ? `<section class="detail-section"><div class="section-title"><h3>影响定位</h3></div><div class="return-body">该失败节点没有记录可定位的影响对象。</div></section>` : ''}
    </div>
  </aside>`
}

function riskLabel(risk) {
  return { high: '高风险', medium: '中风险', low: '低风险' }[risk] || risk
}

function sideEffectIcon(effect) {
  if (String(effect).startsWith('external:')) return 'external'
  if (String(effect).startsWith('file:')) return 'file'
  if (String(effect).startsWith('record:') || String(effect).startsWith('database:') || String(effect).startsWith('audit:')) return 'record'
  if (String(effect).startsWith('model:')) return 'model'
  return 'bolt'
}

function formatParamValue(value) {
  if (value === null) return 'null'
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value, null, 2)
    } catch {
      return String(value)
    }
  }
  return String(value)
}

function relationCallout(call) {
  const type = call.relation.type
  return `<div class="relation-callout ${escapeHTML(type)}">
    ${icon(type === 'retry' ? 'retry' : type === 'fallback' ? 'fallback' : 'comp')}
    <div class="relation-copy">
      <strong>${escapeHTML(RELATION_LABEL[type] || type)}关联 · 原节点 ${String(call.originNodeIndex).padStart(2, '0')}</strong>
      ${escapeHTML(call.relation.reason)}
    </div>
    <button class="origin-link" data-origin-call="${escapeHTML(call.relation.originCallId)}">${icon('link')}定位原节点</button>
  </div>`
}

function impactSectionMarkup(impacts) {
  const failureText = impacts.some((item) => item.state === 'failed' || item.state === 'partial') ? '失败影响定位' : '变更落点'
  return `<section class="detail-section">
    <div class="section-title"><h3>${failureText}</h3><span class="section-count">${impacts.length} 个对象</span></div>
    <div class="impact-list">
      ${impacts.map((item) => `<div class="impact-item ${escapeHTML(item.state)}">
        <span class="impact-icon ${escapeHTML(item.kind)}">${icon(categoryIcon(item.kind))}</span>
        <div class="impact-copy">
          <strong>${escapeHTML(item.label)}</strong>
          <code>${escapeHTML(item.id)}</code>
          <p>${escapeHTML(item.detail)}</p>
        </div>
        <div class="impact-action">
          <span class="impact-state ${escapeHTML(item.state)}">${escapeHTML(IMPACT_STATE_LABEL[item.state] || item.state)}</span>
          <button class="copy-btn" data-copy="${escapeHTML(item.id)}" title="复制影响对象标识" aria-label="复制影响对象标识">${icon('copy')}</button>
        </div>
      </div>`).join('')}
    </div>
  </section>`
}

function selectTaskCall(taskId, callId) {
  state.selectedTaskId = taskId
  state.selectedCallId = callId
  state.expanded.add(taskId)
  renderTaskList()
  renderInspector()
}

function pickInterestingCall(task) {
  return task.allCalls.find((call) => call.status === 'failed' && call.impacts?.length)
    || task.allCalls.find((call) => call.status === 'failed')
    || task.allCalls.find((call) => call.status === 'degraded' && call.impacts?.length)
    || task.allCalls.find((call) => call.impacts?.length)
    || task.allCalls[0]
}

function toggleTask(taskId) {
  if (state.expanded.has(taskId)) {
    state.expanded.delete(taskId)
  } else {
    state.expanded.add(taskId)
    const task = state.data.tasks.find((item) => item.id === taskId)
    if (task) {
      const target = pickInterestingCall(task)
      state.selectedTaskId = taskId
      state.selectedCallId = target?.id || null
    }
  }
  renderTaskList()
  renderInspector()
}

function showToast(message) {
  const toast = document.querySelector('#toast')
  if (!toast) return
  toast.querySelector('span').textContent = message
  toast.classList.add('visible')
  clearTimeout(state.toastTimer)
  state.toastTimer = setTimeout(() => toast.classList.remove('visible'), 3200)
}

async function refreshData() {
  const button = document.querySelector('[data-action="refresh"]')
  if (button) button.disabled = true
  try {
    const data = await fetchOverview()
    applyData(data, false)
    showToast('追踪数据已刷新')
  } catch (error) {
    showToast(`刷新失败：${error.message}`)
  }
}

async function runMockTask() {
  if (state.running) return
  state.running = true
  const button = document.querySelector('[data-action="run-mock"]')
  if (button) {
    button.disabled = true
    button.querySelector('span').textContent = '运行中…'
  }
  try {
    const response = await fetch('/api/mock/run', { method: 'POST', headers: { Accept: 'application/json' } })
    if (!response.ok) throw new Error(`Mock 任务执行失败 (${response.status})`)
    const created = await response.json()
    const data = await fetchOverview()
    applyData(data, false)
    state.expanded.add(created.id)
    const task = state.data.tasks.find((item) => item.id === created.id)
    const target = task ? pickInterestingCall(task) : null
    state.selectedTaskId = created.id
    state.selectedCallId = target?.id || null
    renderTaskList()
    renderInspector()
    showToast(`Mock 任务已写入 JSON：${created.title}`)
  } catch (error) {
    showToast(`运行失败：${error.message}`)
  } finally {
    state.running = false
    if (button) {
      button.disabled = false
      button.querySelector('span').textContent = '运行 Mock 任务'
    }
  }
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    showToast(`已复制：${text}`)
  } catch {
    const field = document.createElement('textarea')
    field.value = text
    field.style.position = 'fixed'
    field.style.opacity = '0'
    document.body.appendChild(field)
    field.select()
    document.execCommand('copy')
    field.remove()
    showToast(`已复制：${text}`)
  }
}

document.addEventListener('click', async (event) => {
  const target = event.target

  const copyButton = target.closest('[data-copy]')
  if (copyButton) {
    event.stopPropagation()
    await copyText(copyButton.dataset.copy)
    return
  }

  const originButton = target.closest('[data-origin-call]')
  if (originButton) {
    event.stopPropagation()
    const originId = originButton.dataset.originCall
    const task = state.data.tasks.find((item) => item.allCalls.some((call) => call.id === originId))
    if (task) selectTaskCall(task.id, originId)
    return
  }

  const impactButton = target.closest('[data-impact-task]')
  if (impactButton) {
    event.stopPropagation()
    const task = state.data.tasks.find((item) => item.id === impactButton.dataset.impactTask)
    if (!task) return
    const targetCall = task.allCalls.find((call) => call.status === 'failed' && call.impacts?.length)
      || task.allCalls.find((call) => call.impacts?.length)
    if (targetCall) selectTaskCall(task.id, targetCall.id)
    return
  }

  const callCard = target.closest('[data-call-id]')
  if (callCard) {
    selectTaskCall(callCard.dataset.taskId, callCard.dataset.callId)
    return
  }

  const taskHead = target.closest('[data-toggle-task]')
  if (taskHead) {
    toggleTask(taskHead.dataset.toggleTask)
    return
  }

  const statusButton = target.closest('[data-role="status-filter"]')
  if (statusButton) {
    state.filters.status = statusButton.dataset.status
    syncToolbar()
    renderTaskList()
    return
  }

  const actionButton = target.closest('[data-action]')
  if (!actionButton) return
  const action = actionButton.dataset.action

  if (action === 'clear-search' || action === 'reset-filters') {
    state.filters = { query: '', status: 'all', tool: 'all', abnormal: false }
    syncToolbar()
    renderTaskList()
  } else if (action === 'toggle-abnormal') {
    state.filters.abnormal = !state.filters.abnormal
    syncToolbar()
    renderTaskList()
  } else if (action === 'expand-all') {
    state.data.tasks.forEach((task) => state.expanded.add(task.id))
    renderTaskList()
  } else if (action === 'collapse-all') {
    state.expanded.clear()
    renderTaskList()
  } else if (action === 'refresh') {
    await refreshData()
  } else if (action === 'run-mock') {
    await runMockTask()
  }
})

document.addEventListener('input', (event) => {
  if (!event.target.matches('#search-input')) return
  state.filters.query = event.target.value
  const clearButton = document.querySelector('.search-clear')
  if (clearButton) clearButton.style.display = state.filters.query ? 'grid' : 'none'
  renderTaskList()
})

document.addEventListener('change', (event) => {
  if (!event.target.matches('#tool-filter')) return
  state.filters.tool = event.target.value
  renderTaskList()
})

document.addEventListener('keydown', (event) => {
  if (event.key !== 'Enter' && event.key !== ' ') return
  const callCard = event.target.closest('[data-call-id]')
  if (callCard) {
    event.preventDefault()
    selectTaskCall(callCard.dataset.taskId, callCard.dataset.callId)
    return
  }
  const taskHead = event.target.closest('[data-toggle-task]')
  if (taskHead && !event.target.closest('button')) {
    event.preventDefault()
    toggleTask(taskHead.dataset.toggleTask)
  }
})

boot()
