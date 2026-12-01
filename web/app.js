"use strict";

const state = {
  rules: { scoringRuleVersion: 1, factRuleVersion: 1 },
  projects: [],
  current: null,
  selected: new Set(),
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 (${res.status})`);
  }
  return body;
}

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.style.background = isError ? "#c0392b" : "#16213a";
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 3200);
}

function fmtTime(iso) {
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function show(viewId) {
  ["listView", "createView", "detailView"].forEach((id) => {
    $(id).classList.toggle("hidden", id !== viewId);
  });
}

async function loadRules() {
  state.rules = await api("/api/rules");
  $("ruleBadges").innerHTML =
    `<span>评分规则 v${state.rules.scoringRuleVersion}</span>` +
    `<span>事实抽取规则 v${state.rules.factRuleVersion}</span>`;
}

async function loadProjects() {
  state.projects = await api("/api/projects");
  const box = $("projectList");
  if (state.projects.length === 0) {
    box.innerHTML = `<p class="hint">还没有任务，先在下方创建一个。</p>`;
    return;
  }
  box.innerHTML = state.projects.map((p) => {
    const choice = p.finalChoices.find((c) => c.id === p.activeChoice);
    const label = choice ? esc(choice.titleText) : "尚未确定最终标题";
    const preview = esc(p.summary.slice(0, 48));
    return `
      <div class="project-item">
        <div>
          <div>${preview}…</div>
          <div class="meta">候选 ${p.candidates.length} 条 · 最终标题：${label}</div>
        </div>
        <button class="small" data-open="${p.id}">打开</button>
      </div>`;
  }).join("");
  box.querySelectorAll("[data-open]").forEach((btn) => {
    btn.addEventListener("click", () => openProject(btn.dataset.open));
  });
}

async function refreshProject(id) {
  state.current = await api(`/api/projects/${id}`);
  state.selected = new Set();
  renderDetail();
}

async function openProject(id) {
  await refreshProject(id);
  show("detailView");
}

function init() {
  $("createBtn").addEventListener("click", createProject);
  $("backBtn").addEventListener("click", async () => {
    await loadProjects();
    show("listView");
  });
  $("bumpFactBtn").addEventListener("click", () =>
    guard(() => api(`/api/projects/${state.current.id}/bump-fact-rule`, { method: "POST" })));
  $("bumpScoreBtn").addEventListener("click", () =>
    guard(() => api(`/api/projects/${state.current.id}/bump-scoring-rule`, { method: "POST" })));
  loadRules().then(loadProjects).catch((e) => toast(e.message, true));
  show("listView");
}

async function guard(fn) {
  try {
    const project = await fn();
    if (project && project.id) state.current = project;
    await loadRules();
    renderDetail();
    toast("操作成功");
  } catch (e) {
    toast(e.message, true);
  }
}

document.addEventListener("DOMContentLoaded", init);

async function createProject() {
  const summary = $("summaryInput").value.trim();
  const errBox = $("createError");
  errBox.classList.add("hidden");
  try {
    const project = await api("/api/projects", {
      method: "POST",
      body: JSON.stringify({ summary }),
    });
    $("summaryInput").value = "";
    await loadProjects();
    await openProject(project.id);
  } catch (e) {
    errBox.textContent = e.message;
    errBox.classList.remove("hidden");
  }
}

function activeFact() {
  return state.current.facts.find((f) => f.version === state.current.activeFactVersion);
}

function renderFacts() {
  const p = state.current;
  const fact = activeFact();
  const chips = (items, cls = "") =>
    items.map((x) => `<span class="fact-chip ${cls}">${esc(x)}</span>`).join("") ||
    '<span class="hint">无</span>';
  $("factBox").innerHTML = `
    <div class="row" style="justify-content:space-between">
      <strong>事实约束（活动版本 v${fact.version}，抽取规则 v${fact.ruleVersion}）</strong>
      <span class="meta">共 ${p.facts.length} 个事实版本</span>
    </div>
    <div><b>实体：</b>${chips(fact.entities)}</div>
    <div><b>数字：</b>${chips(fact.numbers)}</div>
    <div><b>关键词：</b>${chips(fact.keywords)}</div>
    <details>
      <summary class="hint">查看历史事实版本</summary>
      ${p.facts.map((f) => `
        <div class="version-row ${f.version === p.activeFactVersion ? "active" : ""}">
          <span>事实 v${f.version} · 抽取规则 v${f.ruleVersion} · ${fmtTime(f.extractedAt)}</span>
          <span>${chips(f.entities.concat(f.numbers))}</span>
        </div>`).join("")}
    </details>`;
  $("summaryBox").textContent = p.summary;
}

function activeVersionOf(candidate) {
  return candidate.versions.find((v) => v.version === candidate.activeVersion);
}

function renderCandidates() {
  const p = state.current;
  $("candidateList").innerHTML = p.candidates.map((c) => {
    const v = activeVersionOf(c);
    const scoreStale = v.scoreSnapshot.ruleVersion !== state.rules.scoringRuleVersion;
    const factStale = v.factVersion !== p.activeFactVersion;
    const selected = state.selected.has(c.id);
    return `
      <div class="candidate ${selected ? "selected" : ""} ${factStale ? "stale" : ""}"
           data-candidate="${c.id}">
        <div class="row" style="justify-content:space-between">
          <label><input type="checkbox" data-check="${c.id}" ${selected ? "checked" : ""}/>
            加入比较</label>
          <span class="meta">候选 ${esc(c.id)} · 活动版本 v${v.version} / 共 ${c.versions.length} 版</span>
        </div>
        <div class="title-text">${esc(v.text)}</div>
        <div class="meta">事实 v${v.factVersion} · 评分规则 v${v.scoreSnapshot.ruleVersion}
          · ${esc(v.note)}</div>
        ${scoreStale ? `<div class="conflict">评分冲突：该快照基于评分规则 v${v.scoreSnapshot.ruleVersion}，
          当前规则为 v${state.rules.scoringRuleVersion}，请升级规则后查看并列差异。</div>` : ""}
        ${factStale ? `<div class="conflict">事实冲突：该版本依据事实 v${v.factVersion}，
          当前活动事实为 v${p.activeFactVersion}，可回切或重新抽取后核对。</div>` : ""}
        <div class="scores">
          <span class="score-pill">吸引点 <b>${v.scoreSnapshot.attraction}</b></span>
          <span class="score-pill">信息完整度 <b>${v.scoreSnapshot.completeness}</b></span>
          <span class="score-pill">长度适配 <b>${v.scoreSnapshot.lengthFit}</b>
            （${v.scoreSnapshot.length} 字）</span>
          <span class="score-pill">总分 <b>${v.scoreSnapshot.total}</b></span>
        </div>
        <div class="row">
          <input type="text" data-rewrite-input="${c.id}"
            placeholder="改写指令，如：改成问句 / 精简缩短" />
          <button class="small" data-rewrite="${c.id}">改写并保留事实约束</button>
        </div>
        <details>
          <summary class="hint">版本历史与回切（${c.versions.length} 个版本）</summary>
          ${c.versions.map((ver) => `
            <div class="version-row ${ver.version === c.activeVersion ? "active" : ""}">
              <span>v${ver.version} · ${esc(ver.text)}
                <span class="meta">[事实 v${ver.factVersion} / 评分 v${ver.scoreSnapshot.ruleVersion}
                · 总分 ${ver.scoreSnapshot.total}]</span></span>
              ${ver.version === c.activeVersion
                ? '<span class="meta">当前版本</span>'
                : `<button class="small ghost" data-rollback="${c.id}" data-version="${ver.version}">
                    回切到此版本</button>`}
            </div>`).join("")}
        </details>
      </div>`;
  }).join("");

  $("candidateList").querySelectorAll("[data-check]").forEach((box) => {
    box.addEventListener("change", () => {
      if (box.checked) {
        if (state.selected.size >= 2) {
          box.checked = false;
          toast("最多选择两条候选进行比较", true);
          return;
        }
        state.selected.add(box.dataset.check);
      } else {
        state.selected.delete(box.dataset.check);
      }
      renderCandidates();
      renderCompare();
    });
  });
  $("candidateList").querySelectorAll("[data-rewrite]").forEach((btn) => {
    btn.addEventListener("click", () => doRewrite(btn.dataset.rewrite));
  });
  $("candidateList").querySelectorAll("[data-rollback]").forEach((btn) => {
    btn.addEventListener("click", () =>
      guard(() => api(
        `/api/projects/${state.current.id}/candidates/${btn.dataset.rollback}/rollback`,
        { method: "POST", body: JSON.stringify({ version: Number(btn.dataset.version) }) })));
  });
}

async function doRewrite(candidateId) {
  const input = document.querySelector(`[data-rewrite-input="${candidateId}"]`);
  const instruction = input.value.trim();
  await guard(() => api(
    `/api/projects/${state.current.id}/candidates/${candidateId}/rewrite`,
    { method: "POST", body: JSON.stringify({ instruction }) }));
}

function renderDetail() {
  if (!state.current) return;
  renderFacts();
  renderCandidates();
  renderCompare();
  renderFinal();
}

function compareCell(candidate) {
  const v = activeVersionOf(candidate);
  const conflicts = [];
  if (v.scoreSnapshot.ruleVersion !== state.rules.scoringRuleVersion) {
    conflicts.push(`评分规则不一致（快照 v${v.scoreSnapshot.ruleVersion} / 当前 v${state.rules.scoringRuleVersion}）`);
  }
  if (v.factVersion !== state.current.activeFactVersion) {
    conflicts.push(`事实版本不一致（依据 v${v.factVersion} / 当前 v${state.current.activeFactVersion}）`);
  }
  return `
    <div class="compare-cell">
      <label><input type="radio" name="winner" value="${candidate.id}"/>
        <b>${esc(candidate.id)}</b>（活动 v${v.version}）</label>
      <div class="title-text">${esc(v.text)}</div>
      <div class="scores">
        <span class="score-pill">吸引点 <b>${v.scoreSnapshot.attraction}</b></span>
        <span class="score-pill">完整度 <b>${v.scoreSnapshot.completeness}</b></span>
        <span class="score-pill">长度 <b>${v.scoreSnapshot.lengthFit}</b></span>
        <span class="score-pill">总分 <b>${v.scoreSnapshot.total}</b></span>
      </div>
      ${conflicts.map((c) => `<div class="conflict">冲突：${esc(c)}</div>`).join("")}
    </div>`;
}

function renderCompare() {
  const p = state.current;
  const chosen = p.candidates.filter((c) => state.selected.has(c.id));
  const panel = $("comparePanel");
  if (chosen.length !== 2) {
    panel.innerHTML = `<p class="hint">请在上方勾选恰好两条候选（当前 ${chosen.length} 条）。</p>`;
    return;
  }
  panel.innerHTML = `
    <div class="compare-grid">
      ${chosen.map(compareCell).join("")}
    </div>
    <label for="compareReason">选择理由（必填，至少 4 个字符）</label>
    <input type="text" id="compareReason" placeholder="例如：A 的信息完整度更高且事实约束齐全" />
    <div class="row">
      <button id="saveCompareBtn" class="primary">保存并列比较记录</button>
    </div>
    <div id="compareHistory"></div>`;
  $("saveCompareBtn").addEventListener("click", async () => {
    const winner = document.querySelector('input[name="winner"]:checked');
    const reason = $("compareReason").value.trim();
    if (!winner) {
      toast("请选择一条胜出候选", true);
      return;
    }
    await guard(() => api(`/api/projects/${p.id}/comparisons`, {
      method: "POST",
      body: JSON.stringify({
        candidateAId: chosen[0].id,
        candidateBId: chosen[1].id,
        winnerId: winner.value,
        reason,
      }),
    }));
  });

  const hist = $("compareHistory");
  if (p.comparisons.length > 0) {
    hist.innerHTML = "<h4>历史比较</h4>" + p.comparisons.map((c) => `
      <div class="choice-item">
        ${fmtTime(c.createdAt)} · 胜出 <b>${esc(c.winnerId)}</b>
        （${esc(c.candidateA)} v${c.versionA} vs ${esc(c.candidateB)} v${c.versionB}）
        <div>理由：${esc(c.reason)}</div>
      </div>`).join("");
  }
}

function renderFinal() {
  const p = state.current;
  const panel = $("finalPanel");
  const latestComparison = p.comparisons.length
    ? p.comparisons[p.comparisons.length - 1].id
    : "";
  panel.innerHTML = `
    <label for="finalCandidate">最终候选</label>
    <select id="finalCandidate">
      ${p.candidates.map((c) => {
        const v = activeVersionOf(c);
        return `<option value="${c.id}">${esc(c.id)} v${v.version}：${esc(v.text)}</option>`;
      }).join("")}
    </select>
    <label for="finalBasis">选择依据（必填，至少 4 个字符，将随版本快照一并留档）</label>
    <input type="text" id="finalBasis" placeholder="例如：事实完整、长度适配新规则，且经并列比较胜出" />
    <div class="row">
      <button id="saveFinalBtn" class="primary">保存最终标题</button>
    </div>
    <div id="finalHistory"></div>`;

  $("saveFinalBtn").addEventListener("click", async () => {
    const candidateId = $("finalCandidate").value;
    const basis = $("finalBasis").value.trim();
    await guard(() => api(`/api/projects/${p.id}/final-choices`, {
      method: "POST",
      body: JSON.stringify({
        candidateId,
        basis,
        comparisonId: latestComparison,
      }),
    }));
  });

  const hist = $("finalHistory");
  if (p.finalChoices.length === 0) return;
  hist.innerHTML = "<h4>最终选择记录（可回切旧候选）</h4>" +
    p.finalChoices.map((choice) => `
      <div class="choice-item ${choice.id === p.activeChoice ? "active" : ""}">
        <b>${esc(choice.titleText)}</b>
        ${choice.id === p.activeChoice ? "（当前生效）" : ""}
        <div class="meta">${fmtTime(choice.createdAt)} · ${esc(choice.candidateId)}
          v${choice.titleVersion} · 事实 v${choice.factVersion} · 评分规则 v${choice.scoreRule}</div>
        <div>依据：${esc(choice.basis)}</div>
        ${choice.id === p.activeChoice ? "" : `
          <button class="small warn" data-revive="${choice.candidateId}"
            data-version="${choice.titleVersion}" data-basis="${esc(choice.basis)}">
            回切该旧候选并重新留档</button>`}
      </div>`).join("");
  hist.querySelectorAll("[data-revive]").forEach((btn) => {
    btn.addEventListener("click", () => reviveOldChoice(btn));
  });
}

async function reviveOldChoice(btn) {
  const p = state.current;
  const candidateId = btn.dataset.revive;
  const version = Number(btn.dataset.version);
  const basis = `回切旧候选：${btn.dataset.basis}`;
  try {
    await api(`/api/projects/${p.id}/candidates/${candidateId}/rollback`, {
      method: "POST",
      body: JSON.stringify({ version }),
    });
    state.current = await api(`/api/projects/${p.id}/final-choices`, {
      method: "POST",
      body: JSON.stringify({ candidateId, basis }),
    });
    await loadRules();
    renderDetail();
    toast("已回切旧候选并生成新的最终选择记录");
  } catch (e) {
    toast(e.message, true);
  }
}
