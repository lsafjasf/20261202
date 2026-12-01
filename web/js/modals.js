/* Modal builders: goal editor, check-in, revisions, conflicts, revision flow. */

function patchFromGoal(g) {
  return {
    title: g.title, statement: g.statement || '', metric: g.metric,
    baseline: g.baseline || '', targetValue: g.targetValue, weight: g.weight || 0,
    quarter: g.quarter, checkpoints: g.checkpoints.map((c) => ({ ...c })),
  };
}

function patchFromSuggestion(sg) {
  return {
    title: sg.title, statement: sg.statement || '', metric: sg.metric,
    baseline: sg.baseline || '', targetValue: sg.targetValue, weight: sg.weight || 0.2,
    quarter: App.suggestion?.quarter || '2027Q1',
    checkpoints: sg.checkpoints.map((c) => ({ id: c.id, title: c.title, deadline: c.deadline, deliverable: c.deliverable || '' })),
  };
}

function cpEditorRowsHtml(checkpoints) {
  return checkpoints.map((cp, i) => `
    <div class="checkpoint-editor" data-cp-idx="${i}">
      <div class="cp-editor-grid">
        <input type="text" data-cp-field="title" data-cp-idx="${i}" value="${esc(cp.title)}" placeholder="检查点标题（可衡量的里程碑）" />
        <input type="date" data-cp-field="deadline" data-cp-idx="${i}" value="${esc(cp.deadline)}" />
        <input type="text" data-cp-field="deliverable" data-cp-idx="${i}" value="${esc(cp.deliverable || '')}" placeholder="交付物 / 验收标准（可选）" />
        <button type="button" class="btn btn-sm btn-danger" data-action="cp-remove" data-cp-idx="${i}">删除</button>
      </div>
    </div>`).join('');
}

function editorFieldsHtml(patch) {
  const quarters = ['2026Q4', '2027Q1', '2027Q2'];
  return `
    <div class="form-grid">
      <label class="field full"><span>季度目标名称（含可衡量结果）*</span>
        <input type="text" id="ed-title" value="${esc(patch.title)}" placeholder="例如：订单核心接口 P95 延迟降至 ≤ 200ms" /></label>
      <label class="field"><span>季度</span>
        <select id="ed-quarter">${quarters.map((q) => `<option value="${q}" ${patch.quarter === q ? 'selected' : ''}>${q}</option>`).join('')}</select></label>
      <label class="field"><span>权重（0-1，可选）</span>
        <input type="number" id="ed-weight" step="0.05" min="0" max="1" value="${esc(patch.weight || 0)}" /></label>
      <label class="field"><span>衡量指标 *</span>
        <input type="text" id="ed-metric" value="${esc(patch.metric)}" placeholder="例如：订单核心接口 P95 延迟" /></label>
      <label class="field"><span>目标值 *</span>
        <input type="text" id="ed-target" value="${esc(patch.targetValue)}" placeholder="例如：≤ 200ms" /></label>
      <label class="field full"><span>基线（现状数据，便于复核）</span>
        <input type="text" id="ed-baseline" value="${esc(patch.baseline)}" placeholder="例如：约 380ms（10 月压测）" /></label>
      <label class="field full"><span>岗位目标 / 原始描述</span>
        <textarea id="ed-statement" rows="3">${esc(patch.statement)}</textarea></label>
      <div class="full">
        <div class="flex-between" style="margin-bottom:8px">
          <strong style="font-size:13.5px">检查点与截止日期</strong>
          <button type="button" class="btn btn-sm" data-action="cp-add">+ 新增检查点</button>
        </div>
        <div id="cpEditorList">${cpEditorRowsHtml(patch.checkpoints)}</div>
      </div>
    </div>
    <div id="editorError" class="error-text"></div>`;
}

function readEditorFields(patch) {
  patch.title = document.getElementById('ed-title').value;
  patch.quarter = document.getElementById('ed-quarter').value;
  patch.weight = parseFloat(document.getElementById('ed-weight').value || '0') || 0;
  patch.metric = document.getElementById('ed-metric').value;
  patch.targetValue = document.getElementById('ed-target').value;
  patch.baseline = document.getElementById('ed-baseline').value;
  patch.statement = document.getElementById('ed-statement').value;
  return patch;
}

function openGoalEditor({ mode, goal = null, suggestion = null }) {
  const patch = goal ? patchFromGoal(goal) : patchFromSuggestion(suggestion);
  App.editor = { mode, goalId: goal?.id || null, patch };
  const title = mode === 'edit' ? `编辑目标 · v${goal.version}` : '编辑建议目标';
  openModal(`
    <div class="modal-head"><h3>${title}</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">${editorFieldsHtml(patch)}</div>
    <div class="modal-foot">
      <button class="btn" data-modal-close>取消</button>
      ${mode === 'create'
        ? `<button class="btn btn-primary" data-action="editor-save" data-submit="false">保存为草稿</button>
           <button class="btn btn-success" data-action="editor-save" data-submit="true">保存并提交主管确认</button>`
        : `<button class="btn btn-primary" data-action="editor-save">保存修改（生成新版本）</button>`}
    </div>`);
}

function openCheckinModal(goalId, cpId = '', kind = 'complete') {
  const g = goalById(goalId);
  if (!g) return;
  App.checkinModal = { goalId };
  openModal(`
    <div class="modal-head"><h3>进度打卡 · ${esc(g.title)}</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      <label class="field"><span>检查点</span>
        <select id="ci-cp">${g.checkpoints.map((cp) => `<option value="${esc(cp.id)}" ${cp.id === cpId ? 'selected' : ''}>${esc(cp.title)}（截止 ${esc(cp.deadline)}）</option>`).join('')}</select>
      </label>
      <label class="field"><span>记录类型</span>
        <select id="ci-kind"><option value="complete" ${kind === 'complete' ? 'selected' : ''}>完成（标记检查点已完成）</option><option value="update" ${kind === 'update' ? 'selected' : ''}>进展更新（不标记完成）</option></select>
      </label>
      <label class="field"><span>进展说明（可复核证据 / 数据）</span>
        <textarea id="ci-note" rows="4" placeholder="例如：压测 P95 从 386ms 降至 196ms，附报告链接或结论"></textarea>
      </label>
      <div class="hint">进度记录为追加式，绑定检查点稳定 ID 与当前目标版本；后续换版本不会丢失。</div>
    </div>
    <div class="modal-foot">
      <button class="btn" data-modal-close>取消</button>
      <button class="btn btn-success" data-action="checkin-submit">提交记录</button>
    </div>`, { narrow: true });
}

function openRevisionsModal(goalId) {
  const g = goalById(goalId);
  const revs = revisionsForGoal(goalId);
  openModal(`
    <div class="modal-head"><h3>版本历史 · ${esc(g?.title || goalId)}</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      <div class="banner banner-blue">每个版本都是不可变快照；进度记录按检查点 ID 关联，跨版本保留。当前为 <b>v${g?.version || '?'}</b>。</div>
      ${revs.map((r) => `
        <div class="conflict-item sev-info" style="margin-bottom:10px">
          <div class="conflict-top">
            <span class="badge badge-info">v${r.version}</span>
            <strong>${esc({ created: '创建', edited: '编辑', submitted: '提交', approved: '审核通过', revised: '主管修订', aligned: '冲突对齐' }[r.changeKind] || r.changeKind)}</strong>
            <span class="small muted">${esc(r.actorName)} · ${fmtDateTime(r.createdAt)}</span>
            <button class="btn btn-sm btn-link" data-action="toggle-rev" data-rid="${esc(r.id)}">展开快照</button>
          </div>
          ${r.changeNote ? `<div class="small muted" style="margin-bottom:6px">${esc(r.changeNote)}</div>` : ''}
          <div id="rev-snap-${esc(r.id)}" hidden>
            <dl class="kv-grid">
              <dt>目标名称</dt><dd>${esc(r.goal.title)}</dd>
              <dt>指标 / 目标</dt><dd>${esc(r.goal.metric)} → <b>${esc(r.goal.targetValue)}</b></dd>
              <dt>基线</dt><dd>${esc(r.goal.baseline || '—')}</dd>
              <dt>检查点</dt><dd>${r.goal.checkpoints.map((c) => `${esc(c.title)}（${esc(c.deadline)}）`).join('；')}</dd>
            </dl>
          </div>
        </div>`).join('')}
    </div>
    <div class="modal-foot"><button class="btn btn-primary" data-modal-close>关闭</button></div>`);
}

function openConflictsModal(goalId) {
  const g = goalById(goalId);
  const cs = conflictsForGoal(goalId).slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  openModal(`
    <div class="modal-head"><h3>冲突与处理记录 · ${esc(g?.title || goalId)}</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      ${cs.length ? cs.map((c) => conflictItemHtml(c, { showResolve: true })).join('') : '<div class="empty"><div class="big">✅</div>该目标当前没有冲突记录</div>'}
    </div>
    <div class="modal-foot"><button class="btn btn-primary" data-modal-close>关闭</button></div>`);
}

function openRevisionFlowModal(goalId) {
  const g = goalById(goalId);
  if (!g) return;
  App.rev = { goalId, patch: patchFromGoal(g), report: null, note: '', loading: false };
  const permitted = canManage() || API.actorId === g.ownerId;
  const hasChildren = S().goals.some((x) => x.parentId === g.id && x.status !== 'deleted');
  const flowTitle = hasChildren ? '变更上级目标 · 逐层冲突传播预览' : '主管修订目标 · 逐项冲突预览';
  openModal(`
    <div class="modal-head"><h3>${flowTitle} · v${g.version}</h3>
      <button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      ${permitted ? '' : `<div class="banner banner-amber">当前身份「${esc(actor()?.name)}」无权应用修订；可预览分析结果，应用请切换到主管/总监身份。</div>`}
      <div id="revEditor">${editorFieldsHtml(App.rev.patch)}</div>
      <label class="field" style="margin-top:6px"><span>修订说明（写入版本与审计）</span>
        <input type="text" id="revNote" placeholder="例如：大促要求提前里程碑，P95 目标收紧到 150ms" /></label>
      <div class="btn-row" style="margin:6px 0 14px">
        <button class="btn btn-warn" data-action="rev-preview">🔍 预览逐项冲突 / 传播影响</button>
        <span id="revPreviewState" class="small muted"></span>
      </div>
      <div id="revReport"></div>
    </div>
    <div class="modal-foot" id="revFoot">
      <button class="btn" data-modal-close>取消</button>
      <button class="btn btn-primary" data-action="rev-apply" data-approve="false" disabled>应用修订 · 生成新版本</button>
      ${g.status === 'submitted' ? `<button class="btn btn-success" data-action="rev-apply" data-approve="true" disabled>应用修订并确认通过</button>` : ''}
    </div>`);
}

function showApplyResult(result) {
  App.lastApply = result;
  const root = document.getElementById('modalRoot');
  root.querySelector('.modal').innerHTML = `
    <div class="modal-head"><h3>✅ 修订已应用，闭环已记录</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      <div class="banner banner-green">根目标已生成 <b>v${result.goal.version}</b>；旧版本快照、检查点 ID 与全部进度记录完整保留。
        下游 ${result.report.summary.affectedGoals - 1 > 0 ? `${result.report.summary.affectedGoals - 1} 个目标的冲突已登记为「待处理」，<b>未自动修改任何员工目标或旧承诺</b>。` : '根目标的逐项冲突已记录为修订生效。'}</div>
      ${reportHtml(result.report)}
    </div>
    <div class="modal-foot">
      <button class="btn" data-modal-close>留在当前页</button>
      <button class="btn btn-primary" data-action="goto-cascade">前往冲突传播视图处理</button>
    </div>`;
}
