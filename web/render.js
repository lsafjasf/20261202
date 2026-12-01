// 匹配结果主视图渲染。
function renderResult(view) {
  state.currentView = view;
  const candidate = findCandidate(view.candidate_id);
  const job = findJob(view.job_id);
  const latest = view.latest;

  document.getElementById("empty-state").classList.add("hidden");
  document.getElementById("result-root").classList.remove("hidden");
  document.getElementById("result-title").textContent =
    `${candidate.name} × ${job.title}（岗位 v${latest.job_version}）`;

  renderBanners(view);
  renderScoreSummary(latest);
  renderAssessments(view, candidate);
  renderSkillLists(latest);
  renderQuestions(latest);
  renderWeightEditor(view);
  renderManualForm(view);
  renderComparisons(view);
  renderSnapshots(view);
  renderOverview(view.candidate_id);
}

function renderBanners(view) {
  const banner = document.getElementById("manual-banner");
  if (view.manual) {
    const m = view.manual;
    const text = m.decision === "not_fit"
      ? `人工否定结论已锁定（${escapeHtml(m.by)} · ${m.at}）：${escapeHtml(m.note || "不匹配")}。重新计算只追加快照，不会覆盖该结论。`
      : `人工结论：匹配（${escapeHtml(m.by)} · ${m.at}）：${escapeHtml(m.note || "")}`;
    banner.textContent = text;
    banner.className = `banner ${m.decision === "not_fit" ? "locked" : "fit"}`;
  } else {
    banner.className = "banner hidden";
  }

  const conflict = document.getElementById("conflict-banner");
  if (view.conflicts && view.conflicts.length) {
    const detail = view.conflicts
      .map((c) => `${c.job_title} ${c.score} 分（${LEVEL_TEXT[c.level]}）`)
      .join("；");
    conflict.innerHTML =
      `多岗位评分冲突：当前岗位与 <strong>${escapeHtml(detail)}</strong> 分差 ≥ 25，已并列保留双方依据，人工结论不自动覆盖。`;
    conflict.className = "banner conflict";
  } else {
    conflict.className = "banner conflict hidden";
  }
}

function renderScoreSummary(latest) {
  const el = document.getElementById("score-summary");
  el.innerHTML = `
    <div class="score-cards">
      <div class="score-card">
        <div class="num level-${latest.level}">${latest.adjusted_score}</div>
        <div class="cap">调整后评分（${LEVEL_TEXT[latest.level]}）</div>
      </div>
      <div class="score-card">
        <div class="num">${latest.raw_score}</div>
        <div class="cap">原始评分</div>
      </div>
      <div class="score-card">
        <div class="num">${latest.matched_skills.length}</div>
        <div class="cap">匹配技能数</div>
      </div>
      <div class="score-card">
        <div class="num">${latest.gaps.length}</div>
        <div class="cap">缺口数</div>
      </div>
    </div>
    ${latest.manual_locked ? `<div class="banner locked">${escapeHtml(latest.manual_lock_message)}</div>` : ""}
  `;
}

function renderAssessments(view, candidate) {
  const marks = view.manual_marks || {};
  const el = document.getElementById("assessments");
  el.innerHTML = view.latest.assessments.map((a) => {
    const cases = a.case_ids
      .map((id) => findCase(candidate, id))
      .filter(Boolean)
      .map((c) => `<li><strong>${escapeHtml(c.title)}</strong>：${escapeHtml(c.description)}<br/>
        <span class="hint">来源：${escapeHtml(c.source)}｜标签：${c.tags.map(escapeHtml).join("、")}</span></li>`)
      .join("");
    return `
      <div class="assessment">
        <div class="assessment-head">
          <div>
            <strong>${escapeHtml(a.skill)}</strong>
            ${a.must_have ? '<span class="badge must">必备</span>' : ""}
            ${marks[a.skill] ? '<span class="badge gap">人工标记不匹配</span>' : ""}
          </div>
          <span class="badge ${a.status}">${STATUS_TEXT[a.status]} · 置信度 ${Math.round(a.confidence * 100)}%</span>
        </div>
        <p class="hint">${escapeHtml(a.reason)}｜当前权重 ${a.weight}</p>
        <ul class="case-refs">${cases || "<li>无直接案例依据</li>"}</ul>
      </div>`;
  }).join("");
}

function renderSkillLists(latest) {
  document.getElementById("matched-list").innerHTML = latest.matched_skills
    .map((s) => `<li>${escapeHtml(s)}</li>`).join("") || "<li>暂无</li>";
  document.getElementById("gap-list").innerHTML = latest.gaps
    .map((s) => `<li>${escapeHtml(s)}</li>`).join("") || "<li>无缺口</li>";
}

function renderQuestions(latest) {
  document.getElementById("question-list").innerHTML = latest.questions
    .map((q) => `<li>${escapeHtml(q)}</li>`).join("") || "<li>暂无待确认问题</li>";
}

function renderManualForm(view) {
  document.getElementById("reviewer").value = view.manual?.by || "";
  document.getElementById("manual-note").value = view.manual?.note || "";
  document.getElementById("manual-decision").value = view.manual?.decision || "fit";
}
