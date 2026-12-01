/* Top-level views: workspace, review, cascade, audit. */

function renderTopbar() {
  const sel = document.getElementById('actorSelect');
  if (!sel.options.length) {
    sel.innerHTML = S().users.map((u) =>
      `<option value="${esc(u.id)}">${esc(u.name)} · ${esc(u.title)}</option>`).join('');
    sel.value = API.actorId;
    sel.addEventListener('change', () => {
      API.actorId = sel.value;
      App.ui.reviewSelected = null;
      refresh();
      toast(`已切换身份：${userNameShort(API.actorId)}`, 'success');
    });
  } else {
    sel.value = API.actorId;
  }
  document.getElementById('envPill').textContent = `📄 ${S().storePath} · ${new Date(S().now).toLocaleString('zh-CN')}`;
  const openConflicts = S().conflicts.filter((c) => c.status === 'open' || c.status === 'discuss').length;
  const submitted = S().goals.filter((g) => g.status === 'submitted').length;
  const rb = document.getElementById('reviewBadge');
  rb.textContent = submitted; rb.classList.toggle('show', submitted > 0);
  const cb = document.getElementById('conflictBadge');
  cb.textContent = openConflicts; cb.classList.toggle('show', openConflicts > 0);
}

function renderMain() {
  const main = document.getElementById('main');
  if (App.view === 'workspace') main.innerHTML = viewWorkspace();
  else if (App.view === 'review') main.innerHTML = viewReview();
  else if (App.view === 'cascade') main.innerHTML = viewCascade();
  else main.innerHTML = viewAudit();
}

/* ---------------- Employee workspace ---------------- */

function viewWorkspace() {
  const me = API.actorId;
  const myGoals = S().goals.filter((g) => g.ownerId === me && g.status !== 'deleted')
    .sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || ''));
  const quarter = App.ui.workspaceQuarter || 'ALL';
  const filtered = quarter === 'ALL' ? myGoals : myGoals.filter((g) => g.quarter === quarter);
  const quarters = ['ALL', ...Array.from(new Set(S().goals.map((g) => g.quarter))).sort().reverse()];
  const sug = App.suggestion;
  const vagueActive = App.ui.activeVague ?? -1;

  return `
  <div class="view-head">
    <div><h2>员工工作台 · 岗位目标 → 可衡量季度目标</h2>
      <div class="sub">输入你的岗位目标，本地 Mock 模型会建议可衡量的季度目标、检查点与截止日期，并标出描述模糊的位置。</div></div>
  </div>

  <section class="card">
    <div class="card-title"><h3>① 输入岗位目标</h3>
      <span class="badge badge-violet">本地 Mock 模型 ${esc(S() && 'v1')}</span></div>
    <div class="form-grid">
      <label class="field full"><span>岗位目标 / 职责描述（尽量写出对象、指标、时间）</span>
        <textarea id="jobGoalText" rows="4" placeholder="例如：我负责订单系统后端开发，希望提升系统性能和稳定性，优化接口响应速度，做好监控告警，加强代码质量。">${esc(App.ui.jobGoalText || '')}</textarea>
      </label>
      <label class="field"><span>建议目标所属季度</span>
        <select id="suggestQuarter">${['2026Q4', '2027Q1', '2027Q2'].map((q) =>
          `<option value="${q}" ${(App.ui.suggestQuarter || '2027Q1') === q ? 'selected' : ''}>${q}</option>`).join('')}</select>
      </label>
      <div style="align-self:end; display:flex; gap:8px">
        <button class="btn btn-primary" data-action="generate-suggest" id="generateBtn">✨ 生成建议（Mock）</button>
      </div>
    </div>
    <div id="suggestLoading"></div>
    <div id="vaguePanel">
      ${App.vagueDraft ? `
        <div class="card-title" style="margin-top:16px"><h3>② 模糊位置标注（${App.vagueDraft.spans.length} 处）</h3>
          <span class="small muted">点击标记或条目可定位</span></div>
        <div class="annotated" id="annotatedText">${annotatedHtml(App.vagueDraft.text, App.vagueDraft.spans, vagueActive)}</div>
        ${vagueListHtml(App.vagueDraft.spans, vagueActive)}` : ''}
    </div>
  </section>

  ${sug ? `
  <section class="card section-gap">
    <div class="card-title"><h3>③ 模型建议的季度目标（${sug.goals.length} 个）</h3>
      <span class="badge badge-info">${esc(sug.model)}</span>
      <span style="flex:1"></span>
      <button class="btn btn-success btn-sm" data-action="save-all-suggestions">全部保存为草稿</button>
    </div>
    <div class="hint" style="margin-bottom:12px">${sug.notes.map((n) => `• ${esc(n)}`).join('<br>')}</div>
    ${sug.goals.map((sg, i) => `
      <article class="goal-card" style="border-left-color:var(--violet)" data-suggest-idx="${i}">
        <div class="goal-head">
          <div>
            <div class="goal-title">${esc(sg.title)} <span class="badge badge-violet">建议 ${i + 1}</span></div>
            <div class="meta-line" style="margin-top:5px"><span>${esc(sg.sourceHint)}</span><span>权重 ${sg.weight}</span></div>
          </div>
        </div>
        <dl class="goal-metric">
          <dt>衡量指标</dt><dd>${esc(sg.metric)} <span class="muted">（基线：${esc(sg.baseline)}）</span></dd>
          <dt>目标值</dt><dd><b>${esc(sg.targetValue)}</b></dd>
          <dt>来源条款</dt><dd class="muted">${esc(sg.statement)}</dd>
        </dl>
        <div class="cp-list">${sg.checkpoints.map((cp) => `
          <div class="cp-item">
            <div class="cp-check">•</div>
            <div class="cp-body">
              <div class="cp-title">${esc(cp.title)}</div>
              <div class="cp-meta"><span>📅 ${esc(cp.deadline)}</span><span>📦 ${esc(cp.deliverable)}</span></div>
            </div>
          </div>`).join('')}</div>
        <div class="goal-actions">
          <button class="btn btn-sm btn-primary" data-action="edit-suggestion" data-idx="${i}">编辑该建议</button>
          <button class="btn btn-sm btn-success" data-action="save-suggestion" data-idx="${i}">保存为草稿</button>
          <button class="btn btn-sm btn-danger" data-action="remove-suggestion" data-idx="${i}">删除建议</button>
        </div>
      </article>`).join('')}
  </section>` : ''}

  <section class="section-gap">
    <div class="view-head" style="margin-bottom:12px">
      <div><h2 style="font-size:17px">我的季度目标（${filtered.length}）</h2>
        <div class="sub">草稿可编辑/删除/提交；已确认目标的进度与版本受保护。</div></div>
      <div class="chips">${quarters.map((q) =>
        `<button class="chip ${quarter === q ? 'active' : ''}" data-action="filter-quarter" data-quarter="${q}">${q === 'ALL' ? '全部季度' : q}</button>`).join('')}</div>
    </div>
    ${filtered.length ? filtered.map((g) => goalCard(g, { context: 'workspace' })).join('')
      : `<div class="empty"><div class="big">📝</div>${me === 'u-linlan' ? '还没有目标：在上方输入岗位目标并生成建议，或由主管/种子数据展示完整闭环。' : '当前身份下没有个人目标。'}</div>`}
  </section>`;
}

/* ---------------- Supervisor review ---------------- */

function viewReview() {
  if (!canManage()) {
    return `<div class="view-head"><div><h2>主管审核</h2></div></div>
      <div class="empty"><div class="big">🔐</div>当前身份是员工「${esc(actor()?.name)}」。请在右上角切换为 <b>周衡（研发主管）</b> 或 <b>陈远（研发总监）</b> 后进行审核与修订。</div>`;
  }
  const submitted = S().goals.filter((g) => g.status === 'submitted').sort((a, b) => (b.submittedAt || '').localeCompare(a.submittedAt || ''));
  const others = S().goals.filter((g) => g.status === 'approved' || g.status === 'rejected')
    .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  const selectedId = App.ui.reviewSelected && goalById(App.ui.reviewSelected) ? App.ui.reviewSelected : (submitted[0]?.id || others[0]?.id);
  const selected = selectedId ? goalById(selectedId) : null;

  const queueItem = (g) => `
    <button class="review-queue-item ${selected?.id === g.id ? 'active' : ''}" data-action="select-review" data-id="${esc(g.id)}">
      <div class="rq-title">${esc(g.title)} ${statusBadge(g.status)}</div>
      <div class="small muted">${esc(userNameShort(g.ownerId))} · ${esc(g.quarter)} · v${g.version}${g.openConflicts ? ` · <span style="color:var(--red);font-weight:700">${g.openConflicts} 冲突</span>` : ''}</div>
    </button>`;

  return `
  <div class="view-head">
    <div><h2>主管审核 · 逐项冲突复核</h2>
      <div class="sub">打开员工提交的目标，可直接通过、退回，或修改内容并预览逐项冲突；修订生成新版本，已完成进度不丢失。</div></div>
  </div>
  <div class="review-layout">
    <aside class="review-queue card" style="padding:10px;min-width:280px">
      <div class="small" style="font-weight:800;color:var(--text-2);padding:6px 8px">待确认（${submitted.length}）</div>
      ${submitted.length ? submitted.map(queueItem).join('') : '<div class="small muted" style="padding:8px">暂无待确认目标</div>'}
      <div class="small" style="font-weight:800;color:var(--text-2);padding:12px 8px 6px">已确认 / 已退回（可发起修订）</div>
      ${others.map(queueItem).join('')}
    </aside>
    <section style="flex:1;min-width:0">
      ${selected ? `
        <div class="card">
          <div class="card-title">
            <h3>${esc(selected.title)}</h3>${statusBadge(selected.status)}
            <span style="flex:1"></span>
            <span class="small muted">${esc(userNameShort(selected.ownerId))} · ${esc(selected.quarter)} · 当前 v${selected.version}</span>
          </div>
          <dl class="kv-grid" style="margin-bottom:12px">
            <dt>衡量指标</dt><dd>${esc(selected.metric)}（基线 ${esc(selected.baseline || '—')}）</dd>
            <dt>目标值</dt><dd><b>${esc(selected.targetValue)}</b></dd>
            <dt>岗位描述</dt><dd>${esc(selected.statement || '—')}</dd>
            <dt>提交/确认</dt><dd>${fmtDateTime(selected.submittedAt)} ${selected.approvedAt ? `→ ${fmtDateTime(selected.approvedAt)}` : ''}</dd>
          </dl>
          ${selected.rejectReason ? `<div class="banner banner-red">上次退回原因：${esc(selected.rejectReason)}</div>` : ''}
          ${checkpointHtml(selected, { interactive: false })}
          <div class="goal-actions" style="border-top:1px dashed var(--border);margin-top:14px;padding-top:14px">
            ${selected.status === 'submitted' ? `
              <button class="btn btn-success" data-action="approve-goal" data-id="${esc(selected.id)}">✓ 审核通过</button>
              <button class="btn btn-danger" data-action="reject-goal" data-id="${esc(selected.id)}">退回修改（填原因）</button>` : ''}
            <button class="btn btn-warn" data-action="edit-revision" data-id="${esc(selected.id)}">✎ 修改目标 · 预览逐项冲突</button>
            <button class="btn" data-action="view-revisions" data-id="${esc(selected.id)}">版本历史</button>
            ${selected.openConflicts ? `<button class="btn btn-danger" data-action="view-conflicts" data-id="${esc(selected.id)}">查看冲突 ${selected.openConflicts}</button>` : ''}
          </div>
        </div>
        <div class="card">
          <div class="card-title"><h3>该目标的冲突登记</h3></div>
          ${conflictsForGoal(selected.id).length
            ? conflictsForGoal(selected.id).slice().reverse().map((c) => conflictItemHtml(c, { showResolve: true })).join('')
            : '<div class="small muted">暂无冲突记录。修改目标时系统会在此登记逐项冲突与处理结果。</div>'}
        </div>`
      : '<div class="empty"><div class="big">📋</div>选择左侧目标开始审核</div>'}
    </section>
  </div>`;
}

/* ---------------- Cascade propagation ---------------- */

function viewCascade() {
  const allConflicts = S().conflicts.slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const open = allConflicts.filter((c) => c.status === 'open' || c.status === 'discuss');
  const resolved = allConflicts.filter((c) => c.status !== 'open' && c.status !== 'discuss');
  const filter = App.ui.cascadeFilter || 'open';
  const list = filter === 'open' ? open : filter === 'resolved' ? resolved : allConflicts;

  return `
  <div class="view-head">
    <div><h2>上级目标变更 · 逐层冲突传播</h2>
      <div class="sub">点击任意层级目标的「变更/修订」预览影响：变更沿对齐链接逐层传播，员工目标与旧承诺只登记冲突，不会被自动覆盖。</div></div>
    <div class="chips">
      <button class="chip ${filter === 'open' ? 'active' : ''}" data-action="cascade-filter" data-filter="open">待处理 ${open.length}</button>
      <button class="chip ${filter === 'resolved' ? 'active' : ''}" data-action="cascade-filter" data-filter="resolved">已处理 ${resolved.length}</button>
      <button class="chip ${filter === 'all' ? 'active' : ''}" data-action="cascade-filter" data-filter="all">全部 ${allConflicts.length}</button>
    </div>
  </div>

  <div class="card">
    <div class="card-title"><h3>目标拆解层级树</h3>
      <span class="small muted">提示：用「陈远」身份修改公司目标可看到 4 层传播；用「周衡」修改团队目标可看到直达员工层的冲突。</span></div>
    ${treeHtml()}
  </div>

  <section class="section-gap">
    <div class="card-title"><h3>冲突传播登记（按层级与路径可复核）</h3></div>
    ${list.length ? list.map((c) => conflictItemHtml(c, { showResolve: true })).join('')
      : `<div class="empty"><div class="big">🌊</div>${filter === 'open' ? '当前没有待处理的传播冲突。试着在上方层级树中变更一个上级目标。' : '暂无冲突记录。'}</div>`}
  </section>`;
}

/* ---------------- Audit / review center ---------------- */

function viewAudit() {
  const s = S();
  const openCount = s.conflicts.filter((c) => c.status === 'open' || c.status === 'discuss').length;
  const blocking = s.conflicts.filter((c) => c.severity === 'blocking').length;
  const selectedGoal = App.ui.auditGoalId || s.goals[0]?.id;
  const revs = revisionsForGoal(selectedGoal);

  return `
  <div class="view-head">
    <div><h2>复核中心 · 时间线 / 版本 / 冲突</h2>
      <div class="sub">所有动作写入 <code>data/store.json</code> 与追加式 <code>data/audit.jsonl</code>，可逐条复核闭环。</div></div>
    <button class="btn btn-danger" data-action="reset-demo">↺ 重置演示数据</button>
  </div>

  <div class="stat-grid">
    <div class="stat"><div class="num">${s.goals.filter((g) => g.status !== 'deleted').length}</div><div class="lbl">目标（含层级）</div></div>
    <div class="stat"><div class="num">${s.revisions.length}</div><div class="lbl">不可变版本快照</div></div>
    <div class="stat"><div class="num">${s.progress.length}</div><div class="lbl">追加式进度记录</div></div>
    <div class="stat"><div class="num" style="color:var(--red)">${openCount}</div><div class="lbl">待处理冲突</div></div>
    <div class="stat"><div class="num" style="color:var(--red)">${blocking}</div><div class="lbl">阻断级冲突</div></div>
    <div class="stat"><div class="num">${s.events.length}</div><div class="lbl">审计事件</div></div>
  </div>

  <div class="grid-2">
    <div class="card">
      <div class="card-title"><h3>审计时间线</h3></div>
      <div class="timeline">
        ${s.events.map((ev) => {
          const meta = EVENT_META[ev.type] || { label: ev.type, cls: '' };
          return `<div class="tl-item ${meta.cls}">
            <div class="tl-time">${fmtDateTime(ev.createdAt)} · ${esc(ev.actorName)} · <span class="badge badge-info" style="font-size:10.5px">${esc(meta.label)}</span></div>
            <div class="tl-summary">${esc(ev.summary)}</div>
            ${ev.detail ? `<div class="tl-detail">${esc(ev.detail)}</div>` : ''}
          </div>`;
        }).join('')}
      </div>
    </div>
    <div>
      <div class="card">
        <div class="card-title"><h3>版本快照浏览器</h3>
          <select id="auditGoalSelect" style="max-width:260px">
            ${s.goals.filter((g) => g.status !== 'deleted').map((g) =>
              `<option value="${esc(g.id)}" ${g.id === selectedGoal ? 'selected' : ''}>${esc(g.title)}（v${g.version}）</option>`).join('')}
          </select>
        </div>
        ${revs.map((r) => `
          <div class="conflict-item sev-info" style="margin-bottom:8px">
            <div class="conflict-top">
              <span class="badge badge-info">v${r.version}</span>
              <strong>${esc(r.changeKind)}</strong>
              <span class="small muted">${esc(r.actorName)} · ${fmtDateTime(r.createdAt)}</span>
            </div>
            <div class="small">${esc(r.changeNote || '')}</div>
            <div class="diff-snapshot" style="margin-top:6px">${esc(JSON.stringify({
              id: r.goal.id, quarter: r.goal.quarter, level: r.goal.level, ownerId: r.goal.ownerId,
              title: r.goal.title, metric: r.goal.metric, baseline: r.goal.baseline, targetValue: r.goal.targetValue,
              checkpoints: r.goal.checkpoints.map((c) => ({ id: c.id, title: c.title, deadline: c.deadline })),
            }, null, 2))}</div>
          </div>`).join('')}
      </div>
      <div class="card">
        <div class="card-title"><h3>冲突台账</h3></div>
        ${s.conflicts.length ? s.conflicts.slice().reverse().map((c) => `
          <div class="conflict-item sev-${c.severity}" style="margin-bottom:8px">
            <div class="conflict-top">${severityBadge(c.severity)}${conflictStatusBadge(c.status)}
              <span class="conflict-field">${esc(c.goalTitle)} · ${esc(c.label)}</span></div>
            <div class="small muted">${esc(c.id)} · 变更批次 ${esc(c.changeId)} · 第 ${c.layer} 层</div>
            <div class="diff-row" style="margin:4px 0">
              <div class="diff-val diff-old">${esc(c.oldValue || '（空）')}</div>
              <div class="diff-arrow">→</div>
              <div class="diff-val diff-new">${esc(c.newValue || '（空）')}</div>
            </div>
          </div>`).join('') : '<div class="small muted">暂无冲突台账。</div>'}
      </div>
    </div>
  </div>`;
}
