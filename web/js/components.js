/* Reusable render components for GoalFlow. All functions return HTML strings. */

function S() { return App.state; }

function userName(id) {
  const u = S()?.users.find((x) => x.id === id);
  return u ? `${u.name}（${u.title}）` : id || '—';
}
function userNameShort(id) {
  const u = S()?.users.find((x) => x.id === id);
  return u ? u.name : id || '—';
}
function goalById(id) { return S()?.goals.find((g) => g.id === id); }
function conflictsForGoal(goalId) { return S()?.conflicts.filter((c) => c.goalId === goalId) || []; }
function progressForGoal(goalId) { return S()?.progress.filter((p) => p.goalId === goalId) || []; }
function revisionsForGoal(goalId) {
  return (S()?.revisions || []).filter((r) => r.goalId === goalId).sort((a, b) => b.version - a.version || b.createdAt.localeCompare(a.createdAt));
}
function actor() { return S()?.users.find((u) => u.id === API.actorId); }
function canManage() { const a = actor(); return a && (a.role === 'manager' || a.role === 'director'); }

function annotatedHtml(text, spans, activeIndex = -1) {
  if (!spans || !spans.length) return esc(text).replace(/\n/g, '<br>');
  const runes = Array.from(text);
  let html = '';
  let cursor = 0;
  spans.forEach((sp, i) => {
    if (sp.start > cursor) html += esc(runes.slice(cursor, sp.start).join(''));
    const cls = `vague-mark${i === activeIndex ? ' active' : ''}`;
    html += `<mark class="${cls}" data-action="focus-vague" data-index="${i}" title="${esc(sp.reason)}">${esc(runes.slice(sp.start, sp.end).join(''))}</mark>`;
    cursor = sp.end;
  });
  if (cursor < runes.length) html += esc(runes.slice(cursor).join(''));
  return html;
}

function vagueListHtml(spans, activeIndex = -1) {
  if (!spans || !spans.length) {
    return `<div class="banner banner-green">未检测到明显模糊表述，目标描述已包含较明确的方向。仍建议补充基线数值与验收标准。</div>`;
  }
  return `<div class="vague-list">${spans.map((sp, i) => `
    <div class="vague-item${i === activeIndex ? ' active' : ''}" data-action="focus-vague" data-index="${i}">
      <div><span class="v-term">「${esc(sp.term)}」</span>
        <span class="small muted">位置 ${sp.start + 1}-${sp.end} · 所在句：${esc(sp.sentence)}</span></div>
      <div class="v-reason">⚠ ${esc(sp.reason)}</div>
      <div class="v-sug">建议：${esc(sp.suggestion)}</div>
    </div>`).join('')}</div>`;
}

function checkpointHtml(g, { interactive = false } = {}) {
  const records = progressForGoal(g.id);
  const doneSet = new Set(g.doneCheckpointIds || []);
  return `<div class="cp-list">${g.checkpoints.map((cp) => {
    const done = doneSet.has(cp.id);
    const cpRecs = records.filter((r) => r.checkpointId === cp.id);
    const latest = cpRecs[cpRecs.length - 1];
    return `
    <div class="cp-item ${done ? 'done' : ''}">
      <div class="cp-check">${done ? '✓' : ''}</div>
      <div class="cp-body">
        <div class="cp-title">${esc(cp.title)}</div>
        <div class="cp-meta">
          <span>📅 截止 ${esc(cp.deadline)}</span>
          ${cp.deliverable ? `<span>📦 ${esc(cp.deliverable)}</span>` : ''}
          <span>${done ? '✅ 已完成' : (cpRecs.length ? '🕓 有进展记录' : '未开始')}</span>
          ${cpRecs.length ? `<span class="muted">${cpRecs.length} 条记录 · v${cpRecs[0].revision} 起绑定</span>` : ''}
        </div>
        ${latest && latest.note ? `<div class="cp-progress-note">${esc(userNameShort(latest.actorId))} · ${fmtDateTime(latest.createdAt)}：${esc(latest.note)}</div>` : ''}
        ${interactive && !done ? `<div class="btn-row" style="margin-top:6px">
          <button class="btn btn-sm btn-success" data-action="checkin" data-id="${esc(g.id)}" data-cp="${esc(cp.id)}" data-kind="complete">打卡完成</button>
          <button class="btn btn-sm" data-action="checkin" data-id="${esc(g.id)}" data-cp="${esc(cp.id)}" data-kind="update">记录进展</button>
        </div>` : ''}
        ${interactive && done ? `<div class="btn-row" style="margin-top:6px">
          <button class="btn btn-sm btn-link danger" data-action="delete-checkin" data-rid="${esc(cpRecs.find((r) => r.kind === 'complete')?.id || '')}">更正完成记录</button>
        </div>` : ''}
      </div>
    </div>`;
  }).join('')}</div>`;
}

function goalCard(g, opts = {}) {
  const openConflicts = conflictsForGoal(g.id).filter((c) => c.status === 'open' || c.status === 'discuss');
  const rejected = g.status === 'rejected';
  const allRecs = progressForGoal(g.id);
  const currentCpIds = new Set(g.checkpoints.map((c) => c.id));
  const orphanRecs = allRecs.filter((r) => !currentCpIds.has(r.checkpointId));
  const actions = [];
  const isOwner = API.actorId === g.ownerId;

  if (opts.context === 'workspace') {
    if ((g.status === 'draft' || g.status === 'rejected') && isOwner) {
      actions.push(`<button class="btn btn-sm btn-primary" data-action="edit-goal" data-id="${esc(g.id)}">编辑</button>`);
      actions.push(`<button class="btn btn-sm btn-success" data-action="submit-goal" data-id="${esc(g.id)}">${g.status === 'rejected' ? '重新提交确认' : '提交主管确认'}</button>`);
      actions.push(`<button class="btn btn-sm btn-danger" data-action="delete-goal" data-id="${esc(g.id)}">删除</button>`);
    }
    if (g.status === 'submitted' && isOwner) {
      actions.push(`<button class="btn btn-sm" data-action="withdraw-goal" data-id="${esc(g.id)}">撤回编辑</button>`);
    }
    if (g.status === 'approved' && isOwner) {
      actions.push(`<button class="btn btn-sm btn-primary" data-action="checkin-goal" data-id="${esc(g.id)}">进度打卡</button>`);
    }
    if (canManage() && g.status === 'submitted') {
      actions.push(`<button class="btn btn-sm btn-warn" data-action="review-goal" data-id="${esc(g.id)}">去审核</button>`);
    }
    if (canManage() && (g.status === 'approved' || g.status === 'submitted')) {
      actions.push(`<button class="btn btn-sm" data-action="edit-revision" data-id="${esc(g.id)}">主管修订 · 冲突预览</button>`);
    }
  }
  if (opts.context === 'review') {
    actions.push(`<button class="btn btn-sm btn-primary" data-action="review-goal" data-id="${esc(g.id)}">打开审核</button>`);
  }
  actions.push(`<button class="btn btn-sm btn-link" data-action="view-revisions" data-id="${esc(g.id)}">版本历史 v${g.version}</button>`);
  if (openConflicts.length) {
    actions.push(`<button class="btn btn-sm btn-danger" data-action="view-conflicts" data-id="${esc(g.id)}">冲突待处理 ${openConflicts.length}</button>`);
  }

  return `
  <article class="goal-card status-${g.status} ${openConflicts.length ? 'has-open-conflict' : ''}" data-goal-id="${esc(g.id)}">
    <div class="goal-head">
      <div>
        <div class="goal-title">${esc(g.title)} ${statusBadge(g.status)}</div>
        <div class="meta-line" style="margin-top:5px">
          <span class="tree-level-tag">${(LEVEL_META[g.level] || {}).label || g.level}</span>
          <span>负责人：<b>${esc(userNameShort(g.ownerId))}</b></span>
          <span>季度 ${esc(g.quarter)}</span>
          <span>版本 v${g.version}</span>
          ${g.parentId ? `<span>承接：${esc(goalById(g.parentId)?.title || g.parentId)}</span>` : ''}
        </div>
      </div>
    </div>
    <dl class="goal-metric">
      <dt>衡量指标</dt><dd>${esc(g.metric)} <span class="muted">（基线：${esc(g.baseline || '—')}）</span></dd>
      <dt>目标值</dt><dd><b>${esc(g.targetValue)}</b>${g.weight ? ` · 权重 ${g.weight}` : ''}</dd>
      ${g.statement ? `<dt>岗位目标</dt><dd class="muted">${esc(g.statement)}</dd>` : ''}
    </dl>
    ${rejected && g.rejectReason ? `<div class="banner banner-red" style="margin-top:10px">主管退回原因：${esc(g.rejectReason)}</div>` : ''}
    ${g.submittedAt ? `<div class="meta-line" style="margin-top:8px">提交时间 ${fmtDateTime(g.submittedAt)}${g.approvedAt ? ` · 确认时间 ${fmtDateTime(g.approvedAt)}` : ''}</div>` : ''}
    ${checkpointHtml(g, { interactive: opts.context === 'workspace' && (g.status === 'approved') })}
    ${orphanRecs.length ? `<div class="cp-orphan">
      <div class="cp-history">🛡 以下检查点已在后续版本移出当前计划，但其完成/进展记录作为历史永久保留：</div>
      ${orphanRecs.map((r) => `<div class="cp-progress-note" style="margin-top:4px">检查点 <code>${esc(r.checkpointId)}</code> · v${r.revision} · ${esc(userNameShort(r.actorId))} · ${fmtDateTime(r.createdAt)}${r.note ? `：${esc(r.note)}` : ''}</div>`).join('')}
    </div>` : ''}
    <div class="goal-actions">${actions.join('')}</div>
  </article>`;
}

function conflictItemHtml(c, { showResolve = false } = {}) {
  const meta = SEVERITY_META[c.severity] || SEVERITY_META.info;
  const path = (c.path || []).map((n, i) =>
    `${i === 0 ? '' : '<span class="muted">→</span>'}<b>${esc(n.title)}</b><span class="muted">(${esc(userNameShort(n.ownerId))})</span>`).join(' ');
  let resolve = '';
  if (showResolve && (c.status === 'open' || c.status === 'discuss')) {
    const isOwner = API.actorId === c.ownerId;
    resolve = `<div class="resolve-row">
      ${isOwner ? `<button class="btn btn-sm btn-success" data-action="resolve-conflict" data-cid="${esc(c.id)}" data-decision="align">接受对齐 · 生成新版本</button>
                 <button class="btn btn-sm btn-warn" data-action="resolve-conflict" data-cid="${esc(c.id)}" data-decision="keep">保留旧承诺</button>
                 <button class="btn btn-sm" data-action="resolve-conflict" data-cid="${esc(c.id)}" data-decision="discuss">发起协商</button>` : ''}
      ${canManage() ? `<button class="btn btn-sm btn-danger" data-action="resolve-conflict" data-cid="${esc(c.id)}" data-decision="close">主管关闭</button>` : ''}
    </div>`;
  }
  return `
  <div class="conflict-item sev-${c.severity}" data-conflict-id="${esc(c.id)}">
    <div class="conflict-top">
      ${severityBadge(c.severity)}
      <span class="conflict-field">${esc(c.label)}</span>
      ${conflictStatusBadge(c.status)}
      <span class="small muted">第 ${c.layer} 层 · ${esc(c.goalTitle)} · ${esc(userNameShort(c.ownerId))}</span>
    </div>
    ${path ? `<div class="path-crumb">传播路径：${path}</div>` : ''}
    <div class="diff-row">
      <div class="diff-val diff-old"><span class="diff-label">旧值 / 现有承诺</span>${esc(c.oldValue || '（空）')}</div>
      <div class="diff-arrow">→</div>
      <div class="diff-val diff-new"><span class="diff-label">新值 / 传播值</span>${esc(c.newValue || '（空）')}</div>
    </div>
    ${c.hasProgress ? `<div class="banner banner-red" style="margin:6px 0">🛡 该检查点/目标关联 ${c.doneCount || 0} 条完成记录、${c.totalCount || 0} 条进展；进度绑定稳定 ID，换版本不丢失。</div>` : ''}
    ${c.reason ? `<div class="conflict-reason">${esc(c.reason)}</div>` : ''}
    ${c.resolution ? `<div class="banner banner-blue" style="margin-top:8px">处理记录（${esc(userNameShort(c.resolvedBy))} · ${fmtDateTime(c.resolvedAt)}）：${esc(c.resolution)}</div>` : ''}
    ${resolve}
  </div>`;
}

function reportHtml(report) {
  const s = report.summary;
  return `
  <div class="report-summary">
    <span class="badge badge-info">${report.mode === 'upper-change' ? '上级目标变更 · 逐层传播' : '主管修订 · 逐项冲突'}</span>
    <span class="badge sev-info">字段变更 ${s.changedFields}</span>
    <span class="badge sev-info">影响目标 ${s.affectedGoals}</span>
    <span class="badge sev-warning">冲突项 ${s.conflictItems}</span>
    <span class="badge sev-blocking">阻断 ${s.blockingItems}</span>
    <span class="badge badge-approved">进度保护 ${s.progressProtected}</span>
    <span class="badge badge-violet">传播层 ${s.layers}</span>
  </div>
  ${report.layers.map((layer) => `
    <div class="layer-block">
      <div class="layer-head">
        <span class="layer-num">${layer.layer}</span>
        <strong>${esc(layer.goalTitle)}</strong>
        <span class="tree-level-tag">${(LEVEL_META[layer.level] || {}).label || layer.level}</span>
        <span class="small muted">负责人 ${esc(userNameShort(layer.ownerId))}</span>
        <span style="flex:1"></span>
        ${layer.conflicts.length ? `<span class="badge ${layer.conflicts.some((c) => c.severity === 'blocking') ? 'sev-blocking' : 'sev-warning'}">${layer.conflicts.length} 个冲突项</span>` : '<span class="badge badge-approved">本层无字段冲突</span>'}
      </div>
      <div class="layer-body">
        ${layer.conflicts.length ? layer.conflicts.map((c) => conflictItemHtml(c)).join('') : `<div class="small muted">变更沿对齐链接继续向下传播；本层当前承诺内容不被自动修改。</div>`}
      </div>
    </div>`).join('')}`;
}

function treeHtml() {
  const roots = S().goals.filter((g) => !g.parentId && g.status !== 'deleted').sort((a, b) => a.level.localeCompare(b.level));
  const renderNode = (g, depth) => {
    const open = conflictsForGoal(g.id).filter((c) => c.status === 'open' || c.status === 'discuss').length;
    const children = S().goals.filter((x) => x.parentId === g.id && x.status !== 'deleted').sort((a, b) => a.id.localeCompare(b.id));
    return `
    <div class="tree-node" data-level="${g.level}">
      <div class="tree-card clickable" data-action="open-tree-goal" data-id="${esc(g.id)}">
        <span class="tree-level-tag">${(LEVEL_META[g.level] || {}).label}</span>
        <div style="flex:1;min-width:0">
          <div style="font-weight:700">${esc(g.title)} ${statusBadge(g.status)}</div>
          <div class="small muted">${esc(g.metric)}：${esc(g.targetValue)} · 负责人 ${esc(userNameShort(g.ownerId))} · v${g.version}</div>
        </div>
        ${open ? `<span class="badge conf-open">${open} 个待处理冲突</span>` : ''}
        <button class="btn btn-sm ${canManage() ? 'btn-warn' : ''}" data-action="edit-upper" data-id="${esc(g.id)}">变更/修订</button>
      </div>
      ${children.length ? `<div class="tree-spine">${children.map((c) => renderNode(c, depth + 1)).join('')}</div>` : ''}
    </div>`;
  };
  return `<div class="tree">${roots.map((g) => renderNode(g, 0)).join('')}</div>`;
}
