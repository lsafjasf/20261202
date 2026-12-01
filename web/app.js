// 页面初始化与交互事件编排。
async function init() {
  try {
    [state.candidates, state.jobs] = await Promise.all([
      api.candidates(),
      api.jobs(),
    ]);
  } catch (err) {
    showToast(err.message, true);
    return;
  }

  fillSelect("candidate-select", state.candidates, (c) =>
    `${c.name}｜${c.title}`);
  fillSelect("job-select", state.jobs, (j) =>
    `${j.title}（v${j.version}）`);

  document.getElementById("candidate-select")
    .addEventListener("change", onSelectionChange);
  document.getElementById("job-select")
    .addEventListener("change", onSelectionChange);
  document.getElementById("analyze-btn")
    .addEventListener("click", onAnalyze);
  document.getElementById("recalc-btn")
    .addEventListener("click", onRecalculate);
  document.getElementById("save-marks-btn")
    .addEventListener("click", onSaveMarks);
  document.getElementById("save-manual-btn")
    .addEventListener("click", onSaveManual);
  document.getElementById("save-version-btn")
    .addEventListener("click", onSaveVersion);

  renderMeta();
  await refreshExistingMatch();
}

function fillSelect(id, items, label) {
  const select = document.getElementById(id);
  select.innerHTML = items
    .map((it) => `<option value="${it.id}">${escapeHtml(label(it))}</option>`)
    .join("");
}

function onSelectionChange() {
  renderMeta();
  refreshExistingMatch();
}

function renderMeta() {
  const candidate = findCandidate(selectedCandidateId());
  const job = findJob(selectedJobId());

  document.getElementById("candidate-meta").classList.remove("hidden");
  document.getElementById("candidate-meta").innerHTML = `
    <p><strong>${escapeHtml(candidate.name)}</strong>（${escapeHtml(candidate.title)}）</p>
    <p>${escapeHtml(candidate.resume)}</p>
    <p class="hint">技能：${candidate.skills.map(escapeHtml).join("、")}</p>`;

  document.getElementById("job-meta").classList.remove("hidden");
  document.getElementById("job-meta").innerHTML = `
    <p><strong>${escapeHtml(job.title)}</strong>（当前版本 v${job.version}）</p>
    <p>${escapeHtml(job.description)}</p>`;
  renderVersionEditor(job);
}

function renderVersionEditor(job) {
  const panel = document.getElementById("job-version-panel");
  panel.classList.remove("hidden");
  document.getElementById("version-editor").innerHTML = job.requirements.map((r) => `
    <div class="weight-row">
      <label>${escapeHtml(r.name)}</label>
      <input type="number" min="1" max="100" class="version-weight"
        data-skill="${escapeHtml(r.name)}" value="${r.weight}" />
      <label>
        <input type="checkbox" class="version-must" data-skill="${escapeHtml(r.name)}"
          ${r.must_have ? "checked" : ""} /> 必备
      </label>
    </div>`).join("");
}

async function refreshExistingMatch() {
  try {
    const view = await api.getMatch(selectedCandidateId(), selectedJobId());
    renderResult(view);
  } catch {
    document.getElementById("result-root").classList.add("hidden");
    document.getElementById("empty-state").classList.remove("hidden");
    renderOverview(selectedCandidateId());
  }
}

async function loadCurrentMatch() {
  renderMeta();
  await refreshExistingMatch();
}

async function onAnalyze() {
  try {
    const view = await api.createMatch(selectedCandidateId(), selectedJobId());
    renderResult(view);
    showToast("匹配分析已生成");
  } catch (err) {
    showToast(err.message, true);
  }
}

async function onRecalculate() {
  try {
    const view = await api.recalculate(
      selectedCandidateId(),
      selectedJobId(),
      readWeights(),
    );
    renderResult(view);
    showToast("已按新权重追加快照，旧评分保留对比");
  } catch (err) {
    showToast(err.message, true);
  }
}

async function onSaveMarks() {
  try {
    const view = await api.saveMarks(
      selectedCandidateId(),
      selectedJobId(),
      readMarks(),
    );
    renderResult(view);
    showToast("人工不匹配标记已保存，调整后评分已更新");
  } catch (err) {
    showToast(err.message, true);
  }
}

async function onSaveManual() {
  const reviewer = document.getElementById("reviewer").value.trim();
  if (!reviewer) {
    showToast("请填写操作人后再保存人工结论", true);
    return;
  }
  try {
    const view = await api.saveManual(selectedCandidateId(), selectedJobId(), {
      decision: document.getElementById("manual-decision").value,
      note: document.getElementById("manual-note").value.trim(),
      by: reviewer,
    });
    renderResult(view);
    showToast("人工结论已保存，后续重算不会覆盖");
  } catch (err) {
    showToast(err.message, true);
  }
}

async function onSaveVersion() {
  const requirements = [];
  document.querySelectorAll(".version-weight").forEach((input) => {
    requirements.push({
      name: input.dataset.skill,
      weight: Math.max(1, parseInt(input.value, 10) || 1),
      must_have: document
        .querySelector(`.version-must[data-skill="${CSS.escape(input.dataset.skill)}"]`)
        .checked,
    });
  });
  try {
    const job = await api.bumpJobVersion(selectedJobId(), requirements);
    state.jobs = state.jobs.map((j) => (j.id === job.id ? job : j));
    renderMeta();
    await refreshExistingMatch();
    showToast(`岗位已升级到 v${job.version}，相关候选人已追加旧/新评分快照`);
  } catch (err) {
    showToast(err.message, true);
  }
}

document.addEventListener("DOMContentLoaded", init);
