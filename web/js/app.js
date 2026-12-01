/* GoalFlow application bootstrap and action orchestration. */

const App = {
  state: null,
  view: 'workspace',
  suggestion: null,
  vagueDraft: null,
  editor: null,
  rev: null,
  ui: {
    jobGoalText: '',
    suggestQuarter: '2027Q1',
    activeVague: -1,
    workspaceQuarter: 'ALL',
    reviewSelected: null,
    cascadeFilter: 'open',
    auditGoalId: null,
  },
};

async function refresh() {
  App.state = await API.state();
  renderTopbar();
  renderMain();
}

function setView(view) {
  App.view = view;
  document.querySelectorAll('#tabs .tab').forEach((t) => t.classList.toggle('active', t.dataset.view === view));
  renderMain();
  window.scrollTo({ top: 0, behavior: 'smooth' });
}

function confirmDialog(message) {
  return window.confirm(message);
}

function openNoteModal({ title, placeholder, confirmLabel, onConfirm }) {
  openModal(`
    <div class="modal-head"><h3>${esc(title)}</h3><button class="modal-close" data-modal-close>×</button></div>
    <div class="modal-body">
      <label class="field"><span>说明（写入审计日志，可留空）</span>
        <textarea id="noteInput" rows="3" placeholder="${esc(placeholder)}"></textarea>
      </label>
      <div id="noteError" class="error-text"></div>
    </div>
    <div class="modal-foot">
      <button class="btn" data-modal-close>取消</button>
      <button class="btn btn-primary" id="noteConfirmBtn">${esc(confirmLabel)}</button>
    </div>`, { narrow: true });
  document.getElementById('noteConfirmBtn').addEventListener('click', async () => {
    const note = document.getElementById('noteInput').value.trim();
    const err = document.getElementById('noteError');
    try {
      await onConfirm(note);
      closeModal();
    } catch (e) {
      err.textContent = e.message;
    }
  });
  setTimeout(() => document.getElementById('noteInput')?.focus(), 50);
}

function activeCpPatch() {
  if (App.rev && document.getElementById('revNote')) return App.rev.patch;
  if (App.editor) return App.editor.patch;
  return null;
}

function rerenderCpEditor() {
  const patch = activeCpPatch();
  const list = document.getElementById('cpEditorList');
  if (patch && list) list.innerHTML = cpEditorRowsHtml(patch.checkpoints);
}

async function saveSuggestion(idx, submitAfter = false) {
  const sg = App.suggestion.goals[idx];
  const patch = patchFromSuggestion(sg);
  const created = await API.createGoal(patch, 'mock-suggested');
  if (submitAfter) await API.submitGoal(created.id);
  App.suggestion.goals.splice(idx, 1);
  await refresh();
  toast(submitAfter ? '建议目标已保存并提交主管确认' : '建议目标已保存为草稿', 'success');
}

async function handleAction(action, el, ev) {
  const id = el.dataset.id;
  try {
    switch (action) {
      case 'reset-demo':
      case 'resetTop': {
        if (!confirmDialog('将清空当前 JSON 数据并恢复内置演示种子（含四层目标树与进度记录），确定继续？')) return;
        await API.reset();
        App.suggestion = null; App.vagueDraft = null; App.ui.activeVague = -1;
        await refresh();
        toast('演示数据已重置，可重新走一遍完整闭环', 'success');
        break;
      }
      case 'generate-suggest': {
        const textEl = document.getElementById('jobGoalText');
        const quarterEl = document.getElementById('suggestQuarter');
        const text = textEl.value.trim();
        const quarter = quarterEl.value;
        if (Array.from(text).length < 4) { toast('请先输入更完整的岗位目标描述', 'error'); return; }
        App.ui.jobGoalText = text; App.ui.suggestQuarter = quarter;
        const btn = document.getElementById('generateBtn');
        if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spinner"></span> Mock 模型生成中…'; }
        document.getElementById('suggestLoading')?.remove();
        const sug = await API.suggest(text, quarter);
        App.suggestion = sug;
        App.vagueDraft = { text, spans: sug.vagueSpans };
        App.ui.activeVague = -1;
        renderMain();
        toast(`已生成 ${sug.goals.length} 个可衡量目标，标记 ${sug.vagueSpans.length} 处模糊表述`, 'success');
        document.getElementById('vaguePanel')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        break;
      }
      case 'focus-vague': {
        const idx = Number(el.dataset.index);
        App.ui.activeVague = idx;
        document.querySelectorAll('[data-action="focus-vague"]').forEach((node) => {
          node.classList.toggle('active', Number(node.dataset.index) === idx);
        });
        const mark = document.querySelector(`.vague-mark[data-index="${idx}"]`);
        mark?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        break;
      }
      case 'edit-suggestion':
        openGoalEditor({ mode: 'create', suggestion: App.suggestion.goals[Number(el.dataset.idx)] });
        break;
      case 'remove-suggestion':
        App.suggestion.goals.splice(Number(el.dataset.idx), 1);
        renderMain();
        toast('已从建议列表删除（未保存到目标库）');
        break;
      case 'save-suggestion':
        await saveSuggestion(Number(el.dataset.idx));
        break;
      case 'save-all-suggestions': {
        const count = App.suggestion.goals.length;
        for (let i = count - 1; i >= 0; i--) {
          const sg = App.suggestion.goals[i];
          await API.createGoal(patchFromSuggestion(sg), 'mock-suggested');
        }
        App.suggestion = null;
        await refresh();
        toast(`已保存 ${count} 个建议目标为草稿，可在下方编辑或提交`, 'success');
        break;
      }
      case 'editor-save': {
        const patch = readEditorFields(App.editor.patch);
        if (!patch.title.trim() || !patch.targetValue.trim()) {
          document.getElementById('editorError').textContent = '目标名称和可衡量目标值不能为空';
          return;
        }
        if (App.editor.mode === 'create') {
          const created = await API.createGoal(patch, 'mock-suggested');
          if (el.dataset.submit === 'true') await API.submitGoal(created.id);
          closeModal(); App.editor = null;
          await refresh();
          toast(el.dataset.submit === 'true' ? '已保存并提交主管确认' : '草稿已保存', 'success');
        } else {
          await API.updateGoal(App.editor.goalId, patch);
          closeModal(); App.editor = null;
          await refresh();
          toast('目标已保存，生成新版本', 'success');
        }
        break;
      }
      case 'cp-add': {
        const patch = activeCpPatch();
        patch.checkpoints.push({ id: uid('cp'), title: '', deadline: new Date(Date.now() + 30 * 864e5).toISOString().slice(0, 10), deliverable: '' });
        rerenderCpEditor();
        break;
      }
      case 'cp-remove': {
        const patch = activeCpPatch();
        patch.checkpoints.splice(Number(el.dataset.cpIdx), 1);
        rerenderCpEditor();
        break;
      }
      case 'filter-quarter':
        App.ui.workspaceQuarter = el.dataset.quarter;
        renderMain();
        break;
      case 'edit-goal':
        openGoalEditor({ mode: 'edit', goal: goalById(id) });
        break;
      case 'delete-goal': {
        const g = goalById(id);
        if (!confirmDialog(`删除目标「${g.title}」？\n将做软删除，版本快照与进度记录仍保留在复核中心。`)) return;
        await API.deleteGoal(id);
        await refresh();
        toast('目标已删除（审计记录保留）', 'success');
        break;
      }
      case 'submit-goal':
        await API.submitGoal(id);
        await refresh();
        toast('已提交主管确认', 'success');
        break;
      case 'withdraw-goal':
        await API.withdrawGoal(id);
        await refresh();
        toast('已撤回，可继续编辑');
        break;
      case 'checkin-goal':
        openCheckinModal(id);
        break;
      case 'checkin':
        openCheckinModal(id, el.dataset.cp, el.dataset.kind || 'complete');
        break;
      case 'checkin-submit': {
        const goalId = App.checkinModal.goalId;
        const payload = {
          checkpointId: document.getElementById('ci-cp').value,
          kind: document.getElementById('ci-kind').value,
          note: document.getElementById('ci-note').value.trim(),
        };
        await API.addCheckin(goalId, payload);
        closeModal(); App.checkinModal = null;
        await refresh();
        toast('进度已记录（追加保存，绑定检查点 ID）', 'success');
        break;
      }
      case 'delete-checkin': {
        if (!el.dataset.rid) { toast('该检查点尚无完成记录', 'error'); return; }
        if (!confirmDialog('更正/删除这条完成记录？操作会写入审计日志。')) return;
        await API.deleteCheckin(el.dataset.rid);
        await refresh();
        toast('记录已更正并留痕');
        break;
      }
      case 'view-revisions':
        openRevisionsModal(id);
        break;
      case 'toggle-rev': {
        const box = document.getElementById(`rev-snap-${el.dataset.rid}`);
        if (box) box.hidden = !box.hidden;
        break;
      }
      case 'view-conflicts':
        openConflictsModal(id);
        break;
      case 'select-review':
        App.ui.reviewSelected = id;
        renderMain();
        break;
      case 'review-goal':
        App.ui.reviewSelected = id;
        closeModal();
        setView('review');
        break;
      case 'approve-goal':
        openNoteModal({
          title: `审核通过 · ${goalById(id).title}`,
          placeholder: '审核备注（可选），例如：目标可衡量、检查点清晰，同意。',
          confirmLabel: '确认通过',
          onConfirm: async (note) => {
            await API.approveGoal(id, note);
            await refresh();
            toast('已确认目标', 'success');
          },
        });
        break;
      case 'reject-goal':
        openNoteModal({
          title: `退回修改 · ${goalById(id).title}`,
          placeholder: '必须填写退回原因，员工将看到并可修改后重新提交',
          confirmLabel: '确认退回',
          onConfirm: async (note) => {
            if (!note) throw new Error('退回原因不能为空');
            await API.rejectGoal(id, note);
            await refresh();
            toast('已退回给员工', 'success');
          },
        });
        break;
      case 'edit-revision':
      case 'edit-upper':
        openRevisionFlowModal(id);
        break;
      case 'rev-preview': {
        const patch = readEditorFields(App.rev.patch);
        App.rev.patch = patch;
        const state = document.getElementById('revPreviewState');
        state.innerHTML = '<span class="spinner dark"></span> 正在计算字段差异与逐层传播…';
        try {
          const report = await API.previewChange(App.rev.goalId, patch);
          App.rev.report = report;
          document.getElementById('revReport').innerHTML = reportHtml(report);
          document.querySelectorAll('#revFoot [data-action="rev-apply"]').forEach((b) => { b.disabled = false; });
          state.textContent = `预览完成：${report.summary.conflictItems} 个冲突项，${report.summary.layers} 个传播层`;
        } catch (e) {
          state.textContent = '';
          document.getElementById('revReport').innerHTML = `<div class="banner banner-red">预览失败：${esc(e.message)}</div>`;
        }
        break;
      }
      case 'rev-apply': {
        const patch = readEditorFields(App.rev.patch);
        const note = document.getElementById('revNote').value.trim();
        const approve = el.dataset.approve === 'true';
        const buttons = document.querySelectorAll('#revFoot [data-action="rev-apply"]');
        buttons.forEach((b) => { b.disabled = true; });
        try {
          const result = await API.applyChange(App.rev.goalId, patch, note, approve);
          App.state = await API.state();
          renderTopbar();
          showApplyResult(result);
          renderMain();
          toast(approve ? '修订已应用并确认通过' : '修订已应用，冲突已登记', 'success');
        } catch (e) {
          buttons.forEach((b) => { b.disabled = false; });
          toast(`应用失败：${e.message}`, 'error');
        }
        break;
      }
      case 'goto-cascade':
        closeModal();
        setView('cascade');
        break;
      case 'open-tree-goal': {
        const g = goalById(id);
        openModal(`
          <div class="modal-head"><h3>${esc(g.title)}</h3><button class="modal-close" data-modal-close>×</button></div>
          <div class="modal-body">${goalCard(g, { context: canManage() ? 'review' : 'workspace' })}</div>
          <div class="modal-foot"><button class="btn btn-primary" data-modal-close>关闭</button></div>`);
        break;
      }
      case 'cascade-filter':
        App.ui.cascadeFilter = el.dataset.filter;
        renderMain();
        break;
      case 'resolve-conflict': {
        const cid = el.dataset.cid;
        const decision = el.dataset.decision;
        const labels = { align: '接受对齐并生成新版本', keep: '保留旧承诺', discuss: '发起协商', close: '主管关闭冲突' };
        openNoteModal({
          title: `冲突处理 · ${labels[decision] || decision}`,
          placeholder: '处理说明（写入冲突台账与审计）',
          confirmLabel: '确认处理',
          onConfirm: async (note) => {
            await API.resolveConflict(cid, decision, note);
            closeModal();
            await refresh();
            toast('冲突处理已记录，进度与旧承诺未被自动覆盖', 'success');
          },
        });
        break;
      }
      default:
        console.warn('未处理的 action:', action);
    }
  } catch (e) {
    console.error(e);
    toast(e.message || '操作失败', 'error');
  }
}

document.addEventListener('click', (e) => {
  const el = e.target.closest('[data-action]');
  if (!el) return;
  if (el.tagName === 'BUTTON' || el.matches('.vague-item') || el.matches('.vague-mark')) {
    e.preventDefault();
  }
  handleAction(el.dataset.action, el, e);
});

document.addEventListener('input', (e) => {
  const field = e.target.dataset?.cpField;
  if (!field) return;
  const patch = activeCpPatch();
  const idx = Number(e.target.dataset.cpIdx);
  if (patch && patch.checkpoints[idx]) patch.checkpoints[idx][field] = e.target.value;
});

document.addEventListener('change', (e) => {
  if (e.target.id === 'auditGoalSelect') {
    App.ui.auditGoalId = e.target.value;
    renderMain();
  }
  if (e.target.id === 'suggestQuarter') {
    App.ui.suggestQuarter = e.target.value;
  }
});

document.getElementById('tabs').addEventListener('click', (e) => {
  const tab = e.target.closest('.tab');
  if (tab) setView(tab.dataset.view);
});

document.getElementById('resetBtn').addEventListener('click', () => {
  handleAction('reset-demo', { dataset: {} });
});

document.addEventListener('DOMContentLoaded', async () => {
  try {
    App.state = await API.state();
    API.actorId = App.state.users[0]?.id || 'u-linlan';
    renderTopbar();
    renderMain();
  } catch (e) {
    document.getElementById('main').innerHTML =
      `<div class="empty"><div class="big">⚠️</div>无法连接后端 API：${esc(e.message)}<br>请先运行 <code>go run .</code> 并访问 http://localhost:8090/</div>`;
  }
});
