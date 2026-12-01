"use strict";

const state = {
  meta: null,
  check: null,
  selectedRevision: null,
  busy: false,
};

const $ = (id) => document.getElementById(id);

const APPLICABILITY = {
  likely: { label: "很可能适用", className: "badge-likely" },
  possible: { label: "可能适用", className: "badge-possible" },
  conditional: { label: "条件适用", className: "badge-conditional" },
};

const DECISIONS = {
  applicable: { label: "确认适用", className: "badge-confirmed" },
  not_applicable: { label: "确认不适用", className: "badge-rejected" },
  needs_more_info: { label: "仍需补充", className: "badge-needs-info" },
};

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindEvents();
  const savedManager = localStorage.getItem("handbook.manager");
  if (savedManager) {
    $("manager").value = savedManager;
  }

  try {
    const meta = await api("/api/meta");
    state.meta = meta;
    applyMeta();
    await refreshRecent();
  } catch (error) {
    showToast(error.message, true);
    $("policy-badge").textContent = "政策载入失败";
  }
}

function bindEvents() {
  $("create-form").addEventListener("submit", createCheck);
  $("reassess-form").addEventListener("submit", reassessCheck);
  $("refresh-recent").addEventListener("click", refreshRecent);
  $("assessment-list").addEventListener("click", handleAssessmentClick);
  $("revision-list").addEventListener("click", handleRevisionClick);
  $("recent-list").addEventListener("click", handleRecentClick);
}

function applyMeta() {
  const { policy, employment_types: types, work_locations: locations, model } = state.meta;
  $("policy-badge").textContent = `${policy.title} · 政策 ${policy.version}`;
  $("model-badge").textContent = `本地 Mock · ${model.name}`;

  fillSelect($("employment-type"), types, "请选择");
  fillSelect($("work-location"), locations, "请选择");
  fillSelect($("reassess-employment-type"), types, "请选择");
  fillSelect($("reassess-work-location"), locations, "请选择");
}

function fillSelect(select, options, placeholder) {
  const previous = select.value;
  select.replaceChildren();
  const empty = document.createElement("option");
  empty.value = "";
  empty.textContent = placeholder;
  select.append(empty);
  for (const option of options) {
    const node = document.createElement("option");
    node.value = option.value;
    node.textContent = option.label;
    select.append(node);
  }
  if ([...select.options].some((option) => option.value === previous)) {
    select.value = previous;
  }
}

async function createCheck(event) {
  event.preventDefault();
  if (state.busy) return;

  const manager = $("manager").value.trim();
  const input = {
    employment_type: $("employment-type").value,
    work_location: $("work-location").value,
    situation: $("situation").value.trim(),
  };

  const error = validateInput(input, manager);
  if (error) {
    showFormError("form-error", error);
    return;
  }
  hideFormError("form-error");
  localStorage.setItem("handbook.manager", manager);

  await runBusy($("create-button"), async () => {
    try {
      const check = await api("/api/checks", {
        method: "POST",
        body: JSON.stringify(input),
      });
      state.check = check;
      state.selectedRevision = check.current_revision;
      renderCheck();
      await refreshRecent();
      showToast("判定结果已保存，可逐条确认。");
      if (window.matchMedia("(max-width: 820px)").matches) {
        $("result-root").scrollIntoView({ behavior: "smooth", block: "start" });
      }
    } catch (requestError) {
      showFormError("form-error", requestError.message);
    }
  });
}

async function reassessCheck(event) {
  event.preventDefault();
  if (state.busy || !state.check) return;

  const current = currentRevision();
  if (!current) return;
  const input = {
    employment_type: $("reassess-employment-type").value,
    work_location: $("reassess-work-location").value,
    situation: current.context.situation,
  };
  const error = validateContext(input);
  if (error) {
    showFormError("reassess-error", error);
    return;
  }
  hideFormError("reassess-error");

  await runBusy($("reassess-button"), async () => {
    try {
      const check = await api(`/api/checks/${encodeURIComponent(state.check.id)}/reassess`, {
        method: "POST",
        body: JSON.stringify(input),
      });
      state.check = check;
      state.selectedRevision = check.current_revision;
      renderCheck();
      await refreshRecent();
      showToast("已生成新的判定版本，旧版本和确认记录均已保留。");
    } catch (requestError) {
      showFormError("reassess-error", requestError.message);
    }
  });
}

function validateInput(input, manager) {
  if (!manager) return "请填写本次检查的确认人。";
  if (!input.employment_type) return "请选择员工雇佣类型。";
  if (!input.work_location) return "请选择工作地点。";
  if (!input.situation) return "请描述具体情形。";
  if ([...input.situation].length > 4000) return "情形描述不能超过 4000 个字符。";
  return "";
}

function validateContext(input) {
  if (!input.employment_type) return "请选择新的雇佣类型。";
  if (!input.work_location) return "请选择新的工作地点。";
  return "";
}

async function refreshRecent() {
  try {
    const data = await api("/api/checks");
    renderRecent(data.checks || []);
  } catch (error) {
    showToast(error.message, true);
  }
}

async function handleRecentClick(event) {
  const button = event.target.closest("[data-check-id]");
  if (!button || state.busy) return;
  await runBusy(button, async () => {
    try {
      const check = await api(`/api/checks/${encodeURIComponent(button.dataset.checkId)}`);
      state.check = check;
      state.selectedRevision = check.current_revision;
      renderCheck();
      $("result-root").scrollIntoView({ behavior: "smooth", block: "start" });
    } catch (error) {
      showToast(error.message, true);
    }
  });
}

async function handleAssessmentClick(event) {
  const button = event.target.closest("[data-decision]");
  if (!button || state.busy || !state.check) return;
  const card = button.closest(".assessment-item");
  if (!card) return;

  const manager = $("manager").value.trim();
  if (!manager) {
    showToast("请先在左侧填写确认人。", true);
    $("manager").focus();
    return;
  }
  localStorage.setItem("handbook.manager", manager);

  const payload = {
    revision: state.selectedRevision,
    clause_id: card.dataset.clauseId,
    decision: button.dataset.decision,
    note: card.querySelector(".confirm-note").value.trim(),
    manager,
  };

  await runBusy(button, async () => {
    try {
      const check = await api(`/api/checks/${encodeURIComponent(state.check.id)}/confirmations`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      state.check = check;
      renderCheck();
      await refreshRecent();
      showToast(`已记录：${DECISIONS[payload.decision].label}。`);
    } catch (error) {
      showToast(error.message, true);
    }
  });
}

function handleRevisionClick(event) {
  const button = event.target.closest("[data-revision]");
  if (!button || !state.check) return;
  state.selectedRevision = Number(button.dataset.revision);
  renderCheck();
}

function currentRevision() {
  if (!state.check) return null;
  return state.check.revisions.find((revision) => revision.number === state.check.current_revision) || null;
}

function selectedRevision() {
  if (!state.check) return null;
  return state.check.revisions.find((revision) => revision.number === state.selectedRevision) || currentRevision();
}

async function runBusy(button, task) {
  state.busy = true;
  button.disabled = true;
  document.body.setAttribute("aria-busy", "true");
  try {
    await task();
  } finally {
    state.busy = false;
    button.disabled = false;
    document.body.removeAttribute("aria-busy");
  }
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  const body = await response.json().catch(() => null);
  if (!response.ok) {
    throw new Error(body?.error?.message || `请求失败（${response.status}）`);
  }
  return body;
}

function showFormError(id, message) {
  const node = $(id);
  node.textContent = message;
  node.hidden = false;
}

function hideFormError(id) {
  const node = $(id);
  node.hidden = true;
  node.textContent = "";
}

let toastTimer;
function showToast(message, isError = false) {
  const node = $("toast");
  node.textContent = message;
  node.classList.toggle("is-error", isError);
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    node.hidden = true;
  }, 4200);
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function formatFullDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function optionLabel(options, value) {
  return options.find((option) => option.value === value)?.label || value;
}

function clauseTitle(clauseId) {
  if (!state.check) return clauseId;
  for (const revision of state.check.revisions) {
    const assessment = revision.assessments.find((item) => item.clause_id === clauseId);
    if (assessment) return assessment.clause_title;
  }
  return clauseId;
}

function latestConfirmation(revisionNumber, clauseId) {
  if (!state.check) return null;
  let latest = null;
  for (const confirmation of state.check.confirmations) {
    if (confirmation.revision !== revisionNumber || confirmation.clause_id !== clauseId) continue;
    if (!latest || confirmation.confirmed_at >= latest.confirmed_at) {
      latest = confirmation;
    }
  }
  return latest;
}

function renderCheck() {
  if (!state.check || !state.meta) return;
  const check = state.check;
  const selected = selectedRevision();
  const current = currentRevision();
  if (!selected || !current) return;

  $("empty-state").hidden = true;
  $("result-root").hidden = false;
  $("check-id").textContent = `${check.id} · 创建于 ${formatFullDate(check.created_at)}`;
  $("save-state").textContent = `已保存 · ${formatDate(check.updated_at)}`;
  $("result-title").textContent = `${selected.assessments.length} 条条款需要核对`;
  $("result-context").textContent = selected.context.situation;
  $("result-context").title = selected.context.situation;
  $("current-revision").textContent = `v${selected.number}`;
  updateRevisionLabel(selected.number === check.current_revision);

  const types = state.meta.employment_types;
  const locations = state.meta.work_locations;
  $("result-chips").innerHTML = [
    chip(optionLabel(types, selected.context.employment_type), true),
    chip(optionLabel(locations, selected.context.work_location), true),
    chip(`政策 ${selected.policy_version}`),
    chip(`摘要 ${selected.policy_digest}`),
    chip(`模型 ${selected.model}`),
    chip(`${current.assessments.length} 条潜在条款`),
  ].join("");

  $("reassess-employment-type").value = current.context.employment_type;
  $("reassess-work-location").value = current.context.work_location;
  $("assessment-count").textContent = `${selected.assessments.length} 条`;
  $("revision-count").textContent = `${check.revisions.length} 个版本`;
  $("confirmation-count").textContent = `${check.confirmations.length} 条`;
  $("historical-notice").hidden = selected.number === check.current_revision;

  renderAssessments(selected, current);
  renderRevisions();
  renderConfirmations();
}

function updateRevisionLabel(isCurrent) {
  const label = document.querySelector(".revision-stamp span");
  if (label) {
    label.textContent = isCurrent ? "当前版本" : "历史版本";
  }
}

function chip(label, accent = false) {
  return `<span class="chip${accent ? " chip-accent" : ""}">${escapeHTML(label)}</span>`;
}

function renderAssessments(revision, current) {
  const list = $("assessment-list");
  if (!revision.assessments.length) {
    list.innerHTML = '<div class="empty-inline">当前事实下没有匹配到潜在适用条款，请补充更具体的时间、地点或经过。</div>';
    return;
  }

  list.innerHTML = revision.assessments.map((assessment, index) => {
    const confirmation = latestConfirmation(revision.number, assessment.clause_id);
    const applicability = APPLICABILITY[assessment.applicability] || APPLICABILITY.conditional;
    const decision = confirmation ? DECISIONS[confirmation.decision] : null;
    const isCurrent = revision.number === current.number;

    const exceptions = (assessment.exceptions || []).length
      ? assessment.exceptions.map((item) => `<li>${escapeHTML(item)}</li>`).join("")
      : "<li>未列出特别例外，仍需结合完整条款核对。</li>";
    const facts = (assessment.facts_to_confirm || []).length
      ? assessment.facts_to_confirm.map((fact) => (
        `<li>${escapeHTML(fact.question)}<span class="fact-reason">${escapeHTML(fact.reason)}</span></li>`
      )).join("")
      : "<li>请核对实际事实是否满足条款全部条件。</li>";

    return `
      <article class="assessment-item${confirmation ? " is-confirmed" : ""}" data-clause-id="${escapeHTML(assessment.clause_id)}">
        <div class="assessment-main">
          <div class="assessment-topline">
            <div>
              <div class="clause-heading">
                <span class="clause-index">${String(index + 1).padStart(2, "0")}</span>
                <h3>${escapeHTML(assessment.clause_title)}</h3>
              </div>
              <p class="location-text">${escapeHTML(assessment.location)}</p>
            </div>
            <div class="badge-stack">
              <span class="badge ${applicability.className}">${escapeHTML(applicability.label)}</span>
              ${decision ? `<span class="badge ${decision.className}">${escapeHTML(decision.label)}</span>` : ""}
            </div>
          </div>
          <p class="clause-summary">${escapeHTML(assessment.summary)}</p>
          <p class="rationale">${escapeHTML(assessment.rationale)}</p>
          <div class="detail-grid">
            <section class="detail-block">
              <h4>例外与注意事项</h4>
              <ul>${exceptions}</ul>
            </section>
            <section class="detail-block">
              <h4>仍需确认的事实</h4>
              <ul>${facts}</ul>
            </section>
          </div>
        </div>
        ${confirmation ? renderCurrentConfirmation(confirmation) : ""}
        ${isCurrent ? renderConfirmStrip(confirmation) : ""}
      </article>
    `;
  }).join("");
}

function renderCurrentConfirmation(confirmation) {
  const decision = DECISIONS[confirmation.decision] || { label: confirmation.decision };
  return `
    <div class="current-confirmation">
      <strong>最近确认：${escapeHTML(decision.label)}</strong>
      · ${escapeHTML(confirmation.manager)}
      · <time datetime="${escapeHTML(confirmation.confirmed_at)}">${escapeHTML(formatFullDate(confirmation.confirmed_at))}</time>
      ${confirmation.note ? `<br>备注：${escapeHTML(confirmation.note)}` : ""}
    </div>
  `;
}

function renderConfirmStrip(confirmation) {
  const placeholder = confirmation ? "补充说明（可选，再次确认会追加记录）" : "确认备注（可选）";
  return `
    <div class="confirm-strip">
      <input class="confirm-note" type="text" maxlength="2000" placeholder="${placeholder}" aria-label="确认备注">
      <div class="confirm-actions">
        <button class="decision-button" type="button" data-decision="applicable" title="确认该条款适用">适用</button>
        <button class="decision-button" type="button" data-decision="not_applicable" title="确认该条款不适用">不适用</button>
        <button class="decision-button" type="button" data-decision="needs_more_info" title="标记仍需补充事实">待补充</button>
      </div>
    </div>
  `;
}

function renderRevisions() {
  const check = state.check;
  const types = state.meta.employment_types;
  const locations = state.meta.work_locations;
  const revisions = [...check.revisions].sort((a, b) => b.number - a.number);
  $("revision-list").innerHTML = revisions.map((revision) => {
    const count = check.confirmations.filter((item) => item.revision === revision.number).length;
    return `
      <button class="revision-item${revision.number === state.selectedRevision ? " is-active" : ""}" type="button" data-revision="${revision.number}">
        <span class="revision-number">v${revision.number}</span>
        <span class="revision-copy">
          <strong>${escapeHTML(revision.reason)}${revision.number === check.current_revision ? " · 当前" : ""}</strong>
          <span>${escapeHTML(optionLabel(types, revision.context.employment_type))} · ${escapeHTML(optionLabel(locations, revision.context.work_location))} · ${escapeHTML(formatFullDate(revision.created_at))} · ${count} 条确认</span>
        </span>
        <span class="revision-policy"><b>${escapeHTML(revision.policy_version)}</b>政策版本</span>
      </button>
    `;
  }).join("");
}

function renderConfirmations() {
  const list = $("confirmation-list");
  const confirmations = [...state.check.confirmations].sort((a, b) => {
    return new Date(b.confirmed_at) - new Date(a.confirmed_at);
  });
  if (!confirmations.length) {
    list.innerHTML = '<div class="empty-inline">尚未人工确认。选择一个条款后点击“适用 / 不适用 / 待补充”。</div>';
    return;
  }

  list.innerHTML = confirmations.map((confirmation) => {
    const decision = DECISIONS[confirmation.decision] || { label: confirmation.decision };
    return `
      <article class="confirmation-item">
        <span class="confirmation-marker" aria-hidden="true"></span>
        <div class="confirmation-copy">
          <strong>${escapeHTML(clauseTitle(confirmation.clause_id))} · ${escapeHTML(decision.label)}</strong>
          <p>${escapeHTML(confirmation.manager)}${confirmation.note ? ` · ${escapeHTML(confirmation.note)}` : ""}</p>
        </div>
        <div class="confirmation-meta">
          <b>v${confirmation.revision} · 政策 ${escapeHTML(confirmation.policy_version)}</b>
          <time datetime="${escapeHTML(confirmation.confirmed_at)}">${escapeHTML(formatFullDate(confirmation.confirmed_at))}</time>
        </div>
      </article>
    `;
  }).join("");
}

function renderRecent(checks) {
  $("recent-section").hidden = checks.length === 0;
  if (!checks.length) {
    $("recent-list").replaceChildren();
    return;
  }

  const types = state.meta.employment_types;
  const locations = state.meta.work_locations;
  $("recent-list").innerHTML = checks.slice(0, 6).map((check) => `
    <button class="recent-item" type="button" data-check-id="${escapeHTML(check.id)}">
      <strong>
        <span>${escapeHTML(optionLabel(types, check.employment_type))} · ${escapeHTML(optionLabel(locations, check.work_location))}</span>
        <em>v${check.current_revision}</em>
      </strong>
      <span>${escapeHTML(check.situation)}</span>
    </button>
  `).join("");
}
