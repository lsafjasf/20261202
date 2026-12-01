// 权重编辑器、对比视图、快照时间线与候选人概览渲染。
function renderWeightEditor(view) {
  const marks = view.manual_marks || {};
  const el = document.getElementById("weight-editor");
  el.innerHTML = view.latest.assessments.map((a) => `
    <div class="weight-row">
      <label>${escapeHtml(a.skill)} ${a.must_have ? '<span class="badge must">必备</span>' : ""}</label>
      <input type="number" min="1" max="100" data-skill="${escapeHtml(a.skill)}"
        class="weight-input" value="${a.weight}" />
      <label>
        <input type="checkbox" class="mark-input" data-skill="${escapeHtml(a.skill)}"
          ${marks[a.skill] ? "checked" : ""} /> 不匹配
      </label>
    </div>`).join("");
}

function readWeights() {
  const weights = {};
  document.querySelectorAll(".weight-input").forEach((input) => {
    weights[input.dataset.skill] = Math.max(1, parseInt(input.value, 10) || 1);
  });
  return weights;
}

function readMarks() {
  const marks = [];
  document.querySelectorAll(".mark-input").forEach((input) => {
    if (input.checked) marks.push(input.dataset.skill);
  });
  return marks;
}

function renderComparisons(view) {
  const el = document.getElementById("comparisons");
  if (!view.comparisons.length) {
    el.innerHTML = '<p class="hint">暂无变更，首次分析后调整权重或升级岗位版本即可生成对比。</p>';
    return;
  }
  el.innerHTML = view.comparisons.map((cmp) => {
    const rows = cmp.skill_scores.map((s) => `
      <tr>
        <td>${escapeHtml(s.skill)}</td>
        <td>${s.old_score}（${STATUS_TEXT[s.old_status] || "新增项"}）</td>
        <td>${s.new_score}（${STATUS_TEXT[s.new_status]}）</td>
        <td class="${s.delta >= 0 ? "delta-up" : "delta-down"}">${s.delta >= 0 ? "+" : ""}${s.delta}</td>
      </tr>`).join("");
    return `
      <div class="comparison">
        <strong>${REASON_TEXT[cmp.reason] || cmp.reason}（岗位 v${cmp.job_version}）</strong>
        <p>总分：${cmp.old_score} → ${cmp.new_score}
          <span class="${cmp.delta >= 0 ? "delta-up" : "delta-down"}">
            （${cmp.delta >= 0 ? "+" : ""}${cmp.delta}）
          </span>
        </p>
        <table>
          <thead><tr><th>技能</th><th>旧评分</th><th>新评分</th><th>变化</th></tr></thead>
          <tbody>${rows}</tbody>
        </table>
      </div>`;
  }).join("");
}

function renderSnapshots(view) {
  const el = document.getElementById("snapshots");
  el.innerHTML = view.snapshots.map((snap, idx) => `
    <div class="snapshot">
      <strong>#${idx + 1} ${REASON_TEXT[snap.reason] || snap.reason}</strong>
      <p class="hint">${snap.created_at}｜岗位 v${snap.job_version}｜原始 ${snap.raw_score}｜调整后 ${snap.adjusted_score}</p>
      ${snap.manual_locked ? `<p class="marked-note">${escapeHtml(snap.manual_lock_message)}</p>` : ""}
    </div>`).join("");
}

async function renderOverview(candidateId) {
  const section = document.getElementById("overview-section");
  const list = document.getElementById("overview-list");
  const data = await api.overview(candidateId);
  if (!data.views.length) {
    section.classList.add("hidden");
    return;
  }
  section.classList.remove("hidden");
  list.innerHTML = data.views.map((v) => {
    const job = findJob(v.job_id);
    const conflict = v.conflicts?.length
      ? `<span class="conflict-tag">与 ${v.conflicts.map((c) => escapeHtml(c.job_title)).join("、")} 评分冲突</span>`
      : "";
    return `
      <div class="overview-item ${v.job_id === selectedJobId() ? "active" : ""}" data-job="${v.job_id}">
        <strong>${escapeHtml(job?.title || v.job_id)}</strong>
        <p>${v.latest.adjusted_score} 分（${LEVEL_TEXT[v.latest.level]}）
          ${v.manual?.decision === "not_fit" ? '<span class="badge gap">人工否定</span>' : ""}</p>
        ${conflict}
      </div>`;
  }).join("");
  list.querySelectorAll(".overview-item").forEach((item) => {
    item.addEventListener("click", () => {
      document.getElementById("job-select").value = item.dataset.job;
      loadCurrentMatch();
    });
  });
}
