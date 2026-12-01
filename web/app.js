"use strict";

const $ = (id) => document.getElementById(id);

const STYLE_META = {
  fact_clear: { label: "事实清晰", icon: "实", cls: "style-fact_clear" },
  improvement: { label: "支持改进", icon: "进", cls: "style-improvement" },
  concise: { label: "简洁直接", icon: "简", cls: "style-concise" },
};

const SECTION_META = {
  greeting: { label: "称谓开场", cls: "section-greeting" },
  fact: { label: "事实陈述", cls: "section-fact" },
  impact: { label: "影响说明", cls: "section-impact" },
  suggestion: { label: "改进建议", cls: "section-suggestion" },
  closing: { label: "鼓励收束", cls: "section-closing" },
};

const CHANGE_META = {
  greeting: "补充称谓开场",
  preserved: "原样保留",
  clarified: "客观化澄清",
  softened: "语气软化",
  restructured: "结构化归纳",
  actionable: "补充行动建议",
  concise: "压缩精简",
  closing: "收束语",
};

const STATUS_META = {
  draft: { label: "待生成", cls: "status-draft" },
  pending: { label: "待确认", cls: "status-pending" },
  current: { label: "已保存·有效", cls: "status-current" },
  stale: { label: "已失效·需改写", cls: "status-stale" },
};

const state = {
  meta: null,
  feedbacks: [],
  feedback: null,
  selectedBranchId: null,
  styleChoice: "fact_clear",
  view: { type: "proposal" },
  editingSentences: false,
  factDraft: null,
  compare: { left: "", right: "" },
  busy: false,
};

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindGlobalEvents();
  const savedManager = localStorage.getItem("fr.manager");
  if (savedManager) $("manager").value = savedManager;
  try {
    state.meta = await api("/api/meta");
    applyMeta();
    fillBranchModalOptions();
    await refreshRecent();
  } catch (error) {
    showToast("目录载入失败：" + error.message, "error");
    $("catalog-badge").textContent = "目录载入失败";
  }
}

function applyMeta() {
  const meta = state.meta;
  $("catalog-badge").textContent = `${meta.title} · ${meta.version}`;
  $("model-badge").textContent = `本地 Mock · ${meta.model.name}`;
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  let data = null;
  try {
    data = await response.json();
  } catch (_) {
    data = null;
  }
  if (!response.ok) {
    const message = data?.error?.message || `请求失败（HTTP ${response.status}）`;
    const error = new Error(message);
    error.status = response.status;
    error.data = data;
    throw error;
  }
  return data;
}

let toastTimer = null;
function showToast(message, kind = "info") {
  const toast = $("toast");
  toast.textContent = message;
  toast.className = "toast" + (kind === "error" ? " error" : kind === "success" ? " success" : "");
  toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { toast.hidden = true; }, 3600);
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[ch]);
}

function fmtTime(iso) {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleString("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  });
}

function setBusy(button, busy, busyText) {
  if (!button) return;
  if (busy) {
    button.dataset.origin = button.innerHTML;
    button.disabled = true;
    button.innerHTML = `<span class="spinner" aria-hidden="true"></span>${esc(busyText || "处理中…")}`;
  } else {
    button.disabled = false;
    if (button.dataset.origin) button.innerHTML = button.dataset.origin;
  }
}

function bindGlobalEvents() {
  $("create-form").addEventListener("submit", createFeedback);
  $("load-sample").addEventListener("click", () => loadSample("sample-payment"));
  $("load-sample2").addEventListener("click", () => loadSample("sample-onboarding"));
  $("refresh-recent").addEventListener("click", refreshRecent);
  $("add-branch-btn").addEventListener("click", openBranchModal);
  $("branch-modal-close").addEventListener("click", closeBranchModal);
  $("branch-cancel").addEventListener("click", closeBranchModal);
  $("branch-modal").addEventListener("click", (event) => {
    if (event.target === $("branch-modal")) closeBranchModal();
  });
  $("branch-form").addEventListener("submit", submitBranchForm);
  $("save-facts").addEventListener("click", saveFacts);
  $("add-fact").addEventListener("click", addFactRow);
  $("reset-facts").addEventListener("click", resetFactDraft);
  $("toggle-events").addEventListener("click", toggleEvents);
  $("run-compare").addEventListener("click", runCompare);
  $("recent-list").addEventListener("click", handleRecentClick);
  $("branch-tabs").addEventListener("click", handleBranchTabClick);
  $("branch-panel").addEventListener("click", handlePanelClick);
  $("branch-panel").addEventListener("change", handlePanelChange);
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !$("branch-modal").hidden) closeBranchModal();
  });
}

async function loadSample(sampleId) {
  try {
    const sample = await api(`/api/sample?id=${encodeURIComponent(sampleId)}`);
    $("manager").value = sample.manager || $("manager").value;
    $("title").value = sample.title || "";
    $("raw-text").value = sample.raw_text || "";
    $("form-error").hidden = true;
    showToast("已载入示例反馈，可直接创建工作台", "success");
  } catch (error) {
    showToast("载入示例失败：" + error.message, "error");
  }
}

async function createFeedback(event) {
  event.preventDefault();
  const manager = $("manager").value.trim();
  const rawText = $("raw-text").value.trim();
  const formError = $("form-error");
  if (!manager) {
    formError.textContent = "请填写管理者姓名";
    formError.hidden = false;
    $("manager").focus();
    return;
  }
  if (!rawText) {
    formError.textContent = "请输入原始反馈内容，或点击「载入示例反馈」";
    formError.hidden = false;
    $("raw-text").focus();
    return;
  }
  formError.hidden = true;
  localStorage.setItem("fr.manager", manager);
  const button = $("create-button");
  setBusy(button, true, "正在抽取事实…");
  try {
    const feedback = await api("/api/feedbacks", {
      method: "POST",
      body: { manager, title: $("title").value.trim(), raw_text: rawText },
    });
    state.feedbacks = [feedback, ...state.feedbacks.filter((item) => item.id !== feedback.id)];
    await refreshRecent(feedback.id);
    await openFeedback(feedback.id);
    showToast("工作台已建立：事实点已抽取，默认分支已就绪", "success");
  } catch (error) {
    formError.textContent = error.message;
    formError.hidden = false;
  } finally {
    setBusy(button, false);
  }
}

async function refreshRecent(selectId) {
  try {
    const data = await api("/api/feedbacks");
    state.feedbacks = data.feedbacks || [];
    renderRecent(selectId || state.feedback?.id);
  } catch (error) {
    $("recent-list").innerHTML = `<p class="recent-empty">记录加载失败：${esc(error.message)}</p>`;
  }
}

function renderRecent(activeId) {
  const list = $("recent-list");
  if (!state.feedbacks.length) {
    list.innerHTML = `<p class="recent-empty">还没有反馈记录，创建第一份吧。</p>`;
    return;
  }
  list.innerHTML = state.feedbacks.map((item) => {
    const chips = [
      `<span class="chip">${item.fact_count} 事实</span>`,
      `<span class="chip">${item.branch_count} 分支</span>`,
    ];
    if (item.stale_branch_count > 0) {
      chips.push(`<span class="chip chip-red">${item.stale_branch_count} 失效</span>`);
    }
    if (item.pending_branch_count > 0) {
      chips.push(`<span class="chip chip-purple">${item.pending_branch_count} 待确认</span>`);
    }
    chips.push(`<span class="chip chip-green">${item.version_count} 版本</span>`);
    return `
      <button type="button" class="recent-item ${item.id === activeId ? "active" : ""}" data-feedback-id="${esc(item.id)}">
        <span class="recent-title">${esc(item.title || "未命名反馈")}</span>
        <span class="recent-preview">${esc(item.raw_preview || "")}</span>
        <span class="recent-meta">
          <span>${esc(item.manager)}</span><span>·</span><span>${fmtTime(item.updated_at)}</span>
          <span class="chip-row" style="margin-left:auto">${chips.join("")}</span>
        </span>
      </button>`;
  }).join("");
}

function handleRecentClick(event) {
  const item = event.target.closest("[data-feedback-id]");
  if (!item) return;
  openFeedback(item.dataset.feedbackId);
}

async function openFeedback(id) {
  try {
    const feedback = await api(`/api/feedbacks/${encodeURIComponent(id)}`);
    state.feedback = feedback;
    state.selectedBranchId = feedback.branches[0]?.id || null;
    state.view = { type: "proposal" };
    state.editingSentences = false;
    state.factDraft = null;
    $("empty-state").hidden = true;
    $("workspace-root").hidden = false;
    renderAll();
    renderRecent(id);
    window.scrollTo({ top: 0, behavior: "smooth" });
  } catch (error) {
    showToast("打开反馈失败：" + error.message, "error");
  }
}

function renderAll() {
  renderFeedbackHeader();
  renderFacts();
  renderBranchTabs();
  renderBranchPanel();
  renderComparePickers();
  renderComparePlaceholder();
  renderEvents();
}

function currentBranch() {
  if (!state.feedback || !state.selectedBranchId) return null;
  return state.feedback.branches.find((b) => b.id === state.selectedBranchId) || state.feedback.branches[0] || null;
}

async function reloadFeedback(preferBranchId) {
  const id = state.feedback.id;
  const feedback = await api(`/api/feedbacks/${encodeURIComponent(id)}`);
  state.feedback = feedback;
  if (preferBranchId && feedback.branches.some((b) => b.id === preferBranchId)) {
    state.selectedBranchId = preferBranchId;
  }
  if (!feedback.branches.some((b) => b.id === state.selectedBranchId)) {
    state.selectedBranchId = feedback.branches[0]?.id || null;
  }
  renderAll();
  refreshRecent(id);
}

function renderFeedbackHeader() {
  const fb = state.feedback;
  $("fb-id").textContent = fb.id;
  $("fb-title").textContent = fb.title || "未命名反馈";
  $("fb-manager").textContent = `管理者：${fb.manager}`;
  $("fb-created").textContent = `创建于 ${fmtTime(fb.created_at)}`;

  const staleCount = fb.branches.filter((b) => b.status === "stale").length;
  const pendingCount = fb.branches.filter((b) => b.pending).length;
  const versionCount = fb.branches.reduce((n, b) => n + b.versions.length, 0);
  const pills = [
    `<span class="chip chip-brand">${fb.facts.length} 个事实点</span>`,
    `<span class="chip">${fb.branches.length} 个分支</span>`,
    `<span class="chip chip-green">${versionCount} 个已保存版本</span>`,
  ];
  if (pendingCount) pills.push(`<span class="chip chip-purple">${pendingCount} 个待确认提案</span>`);
  if (staleCount) pills.push(`<span class="chip chip-red">${staleCount} 个分支已失效</span>`);
  $("fb-pills").innerHTML = pills.join("");
  renderImpactBanner();
}

function collectAffectedInfo(fb) {
  const affectedFactCounts = new Map();
  const branchInfos = [];
  for (const branch of fb.branches) {
    const marks = [];
    const scan = (sentences, scope) => {
      for (const s of sentences || []) {
        if (!s.affected) continue;
        marks.push({ sentence: s, scope });
        for (const fid of s.fact_ids || []) {
          affectedFactCounts.set(fid, (affectedFactCounts.get(fid) || 0) + 1);
        }
      }
    };
    scan(branch.versions.find((v) => v.number === branch.current_version)?.sentences, "version");
    scan(branch.pending?.sentences, "pending");
    branchInfos.push({ branch, markCount: marks.length });
  }
  return { affectedFactCounts, branchInfos };
}

function renderImpactBanner() {
  const fb = state.feedback;
  const banner = $("impact-banner");
  const hasContent = fb.branches.some((b) => b.versions.length > 0 || b.pending);
  const { branchInfos } = collectAffectedInfo(fb);
  const affected = branchInfos.filter((info) => info.markCount > 0 || info.branch.status === "stale");
  if (!hasContent) {
    banner.hidden = true;
    banner.className = "impact-banner";
    return;
  }
  if (affected.length > 0) {
    const detail = affected
      .map((info) => `<li>${esc(branchLabel(info.branch))}：${info.markCount} 个句子被标记（${STATUS_META[info.branch.status]?.label || info.branch.status}）</li>`)
      .join("");
    const unaffected = branchInfos.filter((info) => info.markCount === 0 && info.branch.status !== "stale");
    const unaffectedText = unaffected.length
      ? `未受影响、仍保持有效的分支：${unaffected.map((i) => esc(branchLabel(i.branch))).join("、")}。`
      : "所有已有内容的分支都存在受影响句子。";
    banner.className = "impact-banner warn";
    banner.innerHTML = `<strong>检测到事实或称谓变更影响：</strong>共 ${affected.length} 个分支需要复核。
      <ul style="margin:6px 0 4px;padding-left:20px">${detail}</ul>${unaffectedText} 请在对应分支重新生成并确认。`;
    banner.hidden = false;
  } else {
    banner.className = "impact-banner ok";
    banner.innerHTML = `<strong>影响核对通过：</strong>当前所有已生成句子与最新事实点、分支称谓一致，没有被标记的受影响句子。`;
    banner.hidden = false;
  }
}

function renderFacts() {
  const fb = state.feedback;
  $("raw-text-view").textContent = fb.raw_text;
  if (!state.factDraft) {
    state.factDraft = fb.facts.map((fact) => ({
      id: fact.id,
      content: fact.content,
      anchorsText: (fact.anchors || []).join("，"),
    }));
  }
  const { affectedFactCounts } = collectAffectedInfo(fb);
  const editor = $("facts-editor");
  editor.innerHTML = state.factDraft.map((row, index) => {
    const affectedCount = row.id ? affectedFactCounts.get(row.id) || 0 : 0;
    const rowCls = ["fact-row"];
    if (affectedCount > 0) rowCls.push("affected");
    return `
      <div class="${rowCls.join(" ")}" data-index="${index}">
        <div class="fact-id">${row.id ? esc(row.id) : "新"}</div>
        <div class="fact-fields">
          <input class="fact-content-input" type="text" maxlength="500" data-field="content" data-index="${index}"
            value="${esc(row.content)}" placeholder="事实点内容（必须保留的信息）">
          <input class="fact-anchors-input" type="text" maxlength="300" data-field="anchorsText" data-index="${index}"
            value="${esc(row.anchorsText)}" placeholder="关键锚点，用逗号分隔，如：11月30日，支付模块">
        </div>
        <div class="fact-row-actions">
          ${affectedCount > 0 ? `<span class="fact-impact-tag">影响 ${affectedCount} 句</span>` : ""}
          <button type="button" class="button button-danger-quiet button-small" data-action="remove-fact" data-index="${index}">删除</button>
        </div>
      </div>`;
  }).join("");
  const dirty = isFactDraftDirty();
  $("fact-edit-state").textContent = dirty ? "有未保存的事实修改" : "";
  $("reset-facts").hidden = !dirty;
}

function isFactDraftDirty() {
  const original = state.feedback.facts;
  if (!state.factDraft) return false;
  if (state.factDraft.length !== original.length) return true;
  return state.factDraft.some((row, index) => {
    const old = original[index];
    if (!old || row.id !== old.id) return true;
    const anchors = splitAnchors(row.anchorsText);
    return row.content.trim() !== old.content.trim() ||
      anchors.length !== (old.anchors || []).length ||
      anchors.some((a, i) => a !== (old.anchors || [])[i]);
  });
}

function splitAnchors(text) {
  return String(text || "")
    .split(/[,，、;；\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

$("facts-editor").addEventListener("input", (event) => {
  const input = event.target.closest("input[data-field]");
  if (!input || !state.factDraft) return;
  const index = Number(input.dataset.index);
  const field = input.dataset.field;
  state.factDraft[index][field] = input.value;
  $("fact-edit-state").textContent = "有未保存的事实修改";
  $("reset-facts").hidden = false;
});

$("facts-editor").addEventListener("click", (event) => {
  const button = event.target.closest('[data-action="remove-fact"]');
  if (!button || !state.factDraft) return;
  const index = Number(button.dataset.index);
  state.factDraft.splice(index, 1);
  renderFacts();
});

function addFactRow() {
  if (!state.factDraft) state.factDraft = [];
  state.factDraft.push({ id: "", content: "", anchorsText: "" });
  renderFacts();
  const rows = $("facts-editor").querySelectorAll(".fact-content-input");
  const last = rows[rows.length - 1];
  if (last) last.focus();
}

function resetFactDraft() {
  state.factDraft = null;
  renderFacts();
  showToast("已撤销未保存的事实编辑");
}

async function saveFacts() {
  if (!state.factDraft) return;
  const payloadFacts = [];
  for (const row of state.factDraft) {
    const content = row.content.trim();
    if (!content) {
      showToast("存在内容为空的事实点，请填写或删除", "error");
      return;
    }
    payloadFacts.push({ id: row.id || undefined, content, anchors: splitAnchors(row.anchorsText) });
  }
  const button = $("save-facts");
  setBusy(button, true, "正在应用变更…");
  try {
    const updated = await api(`/api/feedbacks/${encodeURIComponent(state.feedback.id)}/facts`, {
      method: "PUT",
      body: { facts: payloadFacts },
    });
    state.feedback = updated;
    state.factDraft = null;
    renderAll();
    refreshRecent(state.feedback.id);
    const stale = updated.branches.filter((b) => b.status === "stale").length;
    showToast(stale > 0 ? `事实已保存：${stale} 个受影响分支已标记失效` : "事实已保存，所有分支均未受影响", stale > 0 ? "error" : "success");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setBusy(button, false);
  }
}

function branchLabel(b) {
  const recipient = [b.recipient_label, b.recipient_name].filter(Boolean).join("·");
  const template = [b.template_name || b.template_id, b.template_version].filter(Boolean).join(" ");
  return [recipient, template].filter(Boolean).join(" / ") || b.id;
}

function handleBranchTabClick(event) {
  const tab = event.target.closest("[data-branch-id]");
  if (!tab) return;
  state.selectedBranchId = tab.dataset.branchId;
  state.editingSentences = false;
  const b = currentBranch();
  state.view = b?.pending ? { type: "proposal" } : { type: "version", number: b?.current_version || 0 };
  renderBranchTabs();
  renderBranchPanel();
}

function renderBranchTabs() {
  const fb = state.feedback;
  if (!fb) return;
  $("branch-tabs").innerHTML = fb.branches.map((b) => {
    const meta = STATUS_META[b.status] || STATUS_META.draft;
    const selected = b.id === state.selectedBranchId;
    return `
      <button type="button" role="tab" aria-selected="${selected}"
        class="branch-tab ${selected ? "active" : ""}" data-branch-id="${esc(b.id)}">
        <span class="branch-tab-top">
          <span class="branch-tab-name">${esc(b.recipient_label)} · ${esc(b.recipient_name || "")}</span>
          <span class="status-pill ${meta.cls}">${meta.label}</span>
        </span>
        <span class="branch-tab-sub">${esc(b.template_name || b.template_id)} ${esc(b.template_version)} · 称谓「${esc(b.salutation)}」</span>
      </button>`;
  }).join("");
}

function renderBranchPanel() {
  const panel = $("branch-panel");
  const b = currentBranch();
  if (!b) {
    panel.innerHTML = `<div class="loading-inline">该反馈还没有分支，点击右上角「新增分支」创建。</div>`;
    return;
  }
  let viewHtml;
  if (state.view.type === "version" && b.versions.some((v) => v.number === state.view.number)) {
    viewHtml = renderVersionViewer(b, state.view.number);
  } else if (b.pending) {
    state.view = { type: "proposal" };
    viewHtml = renderProposal(b);
  } else if (b.current_version > 0) {
    state.view = { type: "version", number: b.current_version };
    viewHtml = renderVersionViewer(b, b.current_version);
  } else {
    viewHtml = `
      <div class="card" style="box-shadow:none;background:var(--surface-soft);text-align:center;padding:34px 20px">
        <p style="color:var(--ink-2);font-weight:600;margin-bottom:6px">分支已就绪，选择一种改写方式</p>
        <p class="field-hint">生成结果会先作为待确认提案展示；核对事实保留与修改说明后，确认才会保存为版本。</p>
      </div>`;
  }
  panel.innerHTML = `${renderBranchConfig(b)}${renderStylePicker(b)}${renderGenerateRow(b)}${viewHtml}${renderVersionHistory(b)}`;
}

function renderBranchConfig(b) {
  const fb = state.feedback;
  const templateOptions = (state.meta?.templates || []).map((tpl) =>
    `<option value="${esc(tpl.id)}@${esc(tpl.version)}" ${tpl.id === b.template_id && tpl.version === b.template_version ? "selected" : ""}>
      ${esc(tpl.name)}（${esc(tpl.version)}）· ${esc(tpl.audience)}
    </option>`).join("");
  const factChecks = fb.facts.map((fact) => {
    const checked = b.constraints.some((c) => c.fact_id === fact.id);
    return `<label class="check-item">
      <input type="checkbox" name="cfg-fact" value="${esc(fact.id)}" ${checked ? "checked" : ""}>
      <span><span class="mono">${esc(fact.id)}</span> ${esc(truncate(fact.content, 34))}</span>
    </label>`;
  }).join("");
  const staleReasons = (b.stale_reasons || []).length
    ? `<div class="affected-reasons" style="margin:0;grid-column:1/-1"><b>失效原因</b><ul>${b.stale_reasons.map((r) => `<li>${esc(r)}</li>`).join("")}</ul></div>`
    : "";
  return `
    <div class="config-grid">
      <label class="field">
        <span class="field-label">收件人（创建分支时确定）</span>
        <input type="text" value="${esc(b.recipient_label)} · ${esc(b.recipient_name || "")}" disabled>
      </label>
      <label class="field">
        <span class="field-label">称谓（修改后旧称谓句子会被标记）</span>
        <input type="text" id="cfg-salutation" maxlength="40" value="${esc(b.salutation)}">
      </label>
      <label class="field">
        <span class="field-label">模板版本（用于下次生成）</span>
        <select id="cfg-template">${templateOptions}</select>
      </label>
      <div class="field constraint-box">
        <span class="field-label">本分支独立追踪的事实约束</span>
        <div class="check-grid">${factChecks}</div>
      </div>
      ${staleReasons}
      <div class="config-actions">
        <button type="button" class="button button-quiet button-small" data-action="save-config">保存分支配置</button>
      </div>
    </div>`;
}

function truncate(text, n) {
  const chars = Array.from(String(text || ""));
  return chars.length > n ? chars.slice(0, n).join("") + "…" : chars.join("");
}

function renderStylePicker() {
  const cards = (state.meta?.styles || []).map((style) => {
    const meta = STYLE_META[style.value] || { icon: "文", cls: "" };
    const selected = state.styleChoice === style.value;
    return `
      <label class="style-card ${meta.cls} ${selected ? "selected" : ""}" data-style-card="${style.value}">
        <input type="radio" name="style-choice" value="${esc(style.value)}" ${selected ? "checked" : ""}>
        <span class="style-card-head">
          <span class="style-icon" aria-hidden="true">${meta.icon}</span>
          <span class="style-name">${esc(style.label)}</span>
        </span>
        <span class="style-tagline">${esc(style.tagline)}</span>
        <span class="style-desc">${esc(style.description)}</span>
      </label>`;
  }).join("");
  return `<div class="style-picker" role="radiogroup" aria-label="选择改写方式">${cards}</div>`;
}

function renderGenerateRow(b) {
  const hasContent = b.pending || b.versions.length > 0;
  return `
    <div class="generate-row">
      <button type="button" class="button button-primary" data-action="generate">
        ${hasContent ? "重新生成改写提案" : "生成改写提案"}
      </button>
      <span class="generate-hint">当前方式：<strong>${esc(STYLE_META[state.styleChoice]?.label || state.styleChoice)}</strong>；
        生成结果不会直接覆盖已保存版本，需在下方确认。</span>
    </div>`;
}

async function handlePanelChange(event) {
  const radio = event.target.closest('input[name="style-choice"]');
  if (radio) {
    state.styleChoice = radio.value;
    document.querySelectorAll("[data-style-card]").forEach((card) => {
      card.classList.toggle("selected", card.dataset.styleCard === radio.value);
    });
    const hint = document.querySelector(".generate-hint strong");
    if (hint) hint.textContent = STYLE_META[radio.value]?.label || radio.value;
  }
}

async function handlePanelClick(event) {
  const actionButton = event.target.closest("[data-action]");
  if (!actionButton) return;
  const b = currentBranch();
  if (!b) return;
  const action = actionButton.dataset.action;
  switch (action) {
    case "save-config":
      await saveBranchConfig(b, actionButton);
      break;
    case "generate":
      await generateRewrite(b, actionButton);
      break;
    case "edit-sentences":
      state.editingSentences = true;
      renderBranchPanel();
      break;
    case "cancel-edit":
      state.editingSentences = false;
      renderBranchPanel();
      break;
    case "save-edit":
      await saveProposalEdits(b, actionButton);
      break;
    case "discard-proposal":
      await discardProposal(b, actionButton);
      break;
    case "confirm":
      await confirmProposal(b, actionButton);
      break;
    case "view-version":
      state.view = { type: "version", number: Number(actionButton.dataset.version) };
      state.editingSentences = false;
      renderBranchPanel();
      break;
    case "view-proposal":
      state.view = { type: "proposal" };
      state.editingSentences = false;
      renderBranchPanel();
      break;
    case "add-to-compare":
      addToCompare(actionButton.dataset.ref);
      break;
    default:
      break;
  }
}

async function saveBranchConfig(b, button) {
  const salutation = $("cfg-salutation")?.value.trim() || "";
  const templateValue = $("cfg-template")?.value || "";
  const [templateId, templateVersion] = templateValue.split("@");
  const factIds = Array.from(document.querySelectorAll('input[name="cfg-fact"]:checked')).map((input) => input.value);
  if (!salutation) {
    showToast("称谓不能为空", "error");
    return;
  }
  if (factIds.length === 0) {
    showToast("每个分支至少保留一个事实约束", "error");
    return;
  }
  setBusy(button, true, "保存配置…");
  try {
    const updated = await api(`/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches/${encodeURIComponent(b.id)}`, {
      method: "PATCH",
      body: {
        recipient_name: b.recipient_name,
        salutation,
        template_id: templateId,
        template_version: templateVersion,
        fact_ids: factIds,
      },
    });
    state.feedback = updated;
    renderAll();
    refreshRecent(state.feedback.id);
    showToast("分支配置已保存；称谓/事实变更影响已重新计算", "success");
  } catch (error) {
    showToast(error.message, "error");
    setBusy(button, false);
  }
}

async function generateRewrite(b, button) {
  setBusy(button, true, "本地模型改写中…");
  try {
    const updated = await api(
      `/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches/${encodeURIComponent(b.id)}/generate`,
      { method: "POST", body: { style: state.styleChoice } },
    );
    state.feedback = updated;
    state.selectedBranchId = b.id;
    state.view = { type: "proposal" };
    state.editingSentences = false;
    renderAll();
    refreshRecent(state.feedback.id);
    showToast(`已生成「${STYLE_META[state.styleChoice].label}」提案，请核对事实点与修改说明`, "success");
  } catch (error) {
    showToast(error.message, "error");
    setBusy(button, false);
  }
}

function renderProposal(b) {
  const p = b.pending;
  const styleMeta = STYLE_META[p.style] || { label: p.style };
  const reports = p.fact_reports || [];
  const missingRequired = reports.filter((r) => r.required && !r.preserved);
  const managerDefault = localStorage.getItem("fr.manager") || state.feedback.manager || "";
  const confirmDisabled = state.editingSentences || missingRequired.length > 0;
  return `
    <div class="proposal-head">
      <div class="proposal-title">
        <span class="chip chip-purple">待确认提案</span>
        <span>「${esc(styleMeta.label)}」方式</span>
        <span class="chip">${esc(p.model)}</span>
        ${p.edited ? '<span class="chip chip-amber">已手动修订</span>' : ""}
        <span class="mono">${fmtTime(p.created_at)}</span>
      </div>
      <div class="proposal-actions">
        ${state.editingSentences
          ? `<button type="button" data-action="cancel-edit" class="button button-quiet button-small">取消编辑</button>
             <button type="button" data-action="save-edit" class="button button-quiet button-small">保存句子修改</button>`
          : `<button type="button" data-action="edit-sentences" class="button button-quiet button-small">编辑句子</button>`}
        <button type="button" data-action="discard-proposal" class="button button-danger-quiet button-small">放弃提案</button>
      </div>
    </div>
    ${renderFactReports(reports)}
    <div class="sentence-list">
      ${p.sentences.map((s, i) => renderSentenceCard(s, i, state.editingSentences)).join("")}
    </div>
    <div class="overall-notes">
      <h4>修改说明（整体）</h4>
      <ul>${(p.notes || []).map((n) => `<li>${esc(n)}</li>`).join("")}</ul>
    </div>
    <div class="confirm-bar">
      <label class="field">
        <span class="field-label">确认人</span>
        <input id="confirm-manager" type="text" maxlength="80" value="${esc(managerDefault)}" placeholder="管理者姓名">
      </label>
      <label class="field">
        <span class="field-label">确认备注（可选）</span>
        <input id="confirm-note" type="text" maxlength="500" placeholder="例如：事实已逐条核对，同意保存">
      </label>
      <button type="button" data-action="confirm" class="button button-success" ${confirmDisabled ? "disabled" : ""}>
        确认保存为 v${b.versions.length + 1}
      </button>
      ${state.editingSentences
        ? '<div class="confirm-blocked">句子编辑中：请先「保存句子修改」或「取消编辑」，再确认保存。</div>'
        : missingRequired.length
          ? `<div class="confirm-blocked">有 ${missingRequired.length} 个必保事实点未通过锚点核对（${missingRequired.map((r) => esc(r.fact_id)).join("、")}），请编辑句子或重新生成。</div>`
          : ""}
    </div>`;
}

function renderFactReports(reports) {
  if (!reports.length) return "";
  const preserved = reports.filter((r) => r.preserved).length;
  return `
    <div class="fact-report-panel">
      <div class="fact-report-head">
        <span>事实点保留核对</span>
        <span class="chip ${preserved === reports.length ? "chip-green" : "chip-red"}">${preserved}/${reports.length} 已保留</span>
      </div>
      <div class="fact-report-list">
        ${reports.map((r) => `
          <div class="fact-report-row">
            <span class="fact-check-icon ${r.preserved ? "ok" : "bad"}">${r.preserved ? "✓" : "✕"}</span>
            <div>
              <div class="fact-report-content"><span class="mono">${esc(r.fact_id)}</span> ${esc(truncate(r.content, 60))}</div>
              <div class="fact-report-anchors">
                ${(r.matched_anchors || []).map((a) => `<span class="anchor-tag">${esc(a)}</span>`).join("")}
                ${(r.missing_anchors || []).map((a) => `<span class="anchor-tag missing">${esc(a)}</span>`).join("")}
              </div>
            </div>
            <span class="fact-report-where">${(r.sentence_ids || []).length ? `覆盖句 ${r.sentence_ids.join("、")}` : "未覆盖"}</span>
          </div>`).join("")}
      </div>
    </div>`;
}

function renderSentenceCard(sentence, index, editing) {
  const section = SECTION_META[sentence.section] || { label: sentence.section || "句子", cls: "" };
  const changeLabel = CHANGE_META[sentence.change_type] || sentence.change_type || "改写";
  const factChips = [
    sentence.address_used ? '<span class="address-chip">称谓</span>' : "",
    ...(sentence.fact_ids || []).map((fid) => `<span class="fact-link-chip">${esc(fid)}</span>`),
  ].join("");
  const body = editing
    ? `<textarea class="sentence-text-edit" data-sentence-id="${esc(sentence.id)}" rows="2">${esc(sentence.text)}</textarea>`
    : `<div class="sentence-text">${esc(sentence.text)}</div>`;
  const source = sentence.source_text
    ? `<div class="sentence-source"><b>原始句：</b>${esc(sentence.source_text)}</div>`
    : "";
  const affected = sentence.affected
    ? `<div class="affected-reasons"><b>⚠ 受影响句子（事实/称谓变更）</b><ul>${(sentence.affected_reasons || []).map((r) => `<li>${esc(r)}</li>`).join("")}</ul></div>`
    : "";
  return `
    <article class="sentence-card ${sentence.affected ? "is-affected" : ""}">
      <div class="sentence-top">
        <span class="sentence-index">${sentence.index || index + 1}</span>
        <span class="section-tag ${section.cls}">${esc(section.label)}</span>
        <span class="change-tag">${esc(changeLabel)}</span>
        <span class="sentence-fact-chips">${factChips}</span>
      </div>
      ${body}
      ${source}
      <div class="change-note"><span class="note-icon">修改说明</span><span>${esc(sentence.change_note || "")}</span></div>
      ${affected}
    </article>`;
}

function renderVersionViewer(b, number) {
  const version = b.versions.find((v) => v.number === number);
  if (!version) return `<div class="loading-inline">版本不存在。</div>`;
  const styleMeta = STYLE_META[version.style] || { label: version.style };
  const isCurrent = number === b.current_version;
  const staleNow = isCurrent && b.status === "stale";
  return `
    <div class="version-view-banner">
      <strong>正在查看已保存版本 v${version.number}</strong>
      <span class="chip chip-brand">${esc(styleMeta.label)}</span>
      <span class="chip">${esc(version.template_name || "")} ${esc(version.template_version)}</span>
      <span class="chip">称谓「${esc(version.salutation)}」</span>
      <span class="chip ${staleNow ? "chip-red" : "chip-green"}">${staleNow ? "当前版本已被变更影响" : "已固化"}</span>
      <span class="mono">${esc(version.confirmed_by)} · ${fmtTime(version.confirmed_at)}</span>
      ${b.pending ? `<button type="button" class="button button-quiet button-small" data-action="view-proposal" style="margin-left:auto">返回待确认提案</button>` : ""}
    </div>
    ${renderFactReports(version.fact_reports || [])}
    <div class="sentence-list">${version.sentences.map((s, i) => renderSentenceCard(s, i, false)).join("")}</div>
    <div class="overall-notes">
      <h4>该版本修改说明</h4>
      <ul>${(version.notes || []).map((n) => `<li>${esc(n)}</li>`).join("")}</ul>
      ${version.confirm_note ? `<p style="margin-top:8px;font-size:12.8px;color:var(--ink-2)"><b>确认备注：</b>${esc(version.confirm_note)}</p>` : ""}
    </div>`;
}

function renderVersionHistory(b) {
  if (!b.versions.length) return "";
  const rows = [...b.versions].reverse().map((v) => {
    const styleMeta = STYLE_META[v.style] || { label: v.style };
    const isCurrent = v.number === b.current_version;
    const staleNow = isCurrent && b.status === "stale";
    return `
      <div class="version-row ${state.view.type === "version" && state.view.number === v.number ? "viewing" : ""}">
        <span class="version-num">v${v.number}</span>
        <span class="version-meta">
          <span class="chip chip-brand">${esc(styleMeta.label)}</span>
          <span>${esc(v.template_version)}</span>
          <span>称谓「${esc(v.salutation)}」</span>
          <span>${esc(v.confirmed_by)} · ${fmtTime(v.confirmed_at)}</span>
          ${isCurrent ? `<span class="status-pill ${staleNow ? "status-stale" : "status-current"}">${staleNow ? "当前·已失效" : "当前版本"}</span>` : '<span class="chip">历史版本</span>'}
        </span>
        <span class="version-actions">
          <button type="button" class="button button-quiet button-small" data-action="view-version" data-version="${v.number}">查看</button>
          <button type="button" class="button button-quiet button-small" data-action="add-to-compare" data-ref="${esc(b.id)}:${v.number}">加入比较</button>
        </span>
      </div>`;
  }).join("");
  return `<div class="version-history"><h4 style="font-size:13.5px;color:var(--ink-2);margin:4px 0 2px">已确认版本（不可变留痕）</h4>${rows}</div>`;
}

async function saveProposalEdits(b, button) {
  const edits = Array.from(document.querySelectorAll("textarea[data-sentence-id]")).map((textarea) => ({
    id: textarea.dataset.sentenceId,
    text: textarea.value,
  }));
  if (!edits.length) return;
  setBusy(button, true, "保存修订…");
  try {
    const updated = await api(
      `/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches/${encodeURIComponent(b.id)}/proposal`,
      { method: "PATCH", body: { sentences: edits } },
    );
    state.feedback = updated;
    state.editingSentences = false;
    renderAll();
    refreshRecent(state.feedback.id);
    const latest = updated.branches.find((x) => x.id === b.id);
    const missing = (latest?.pending?.fact_reports || []).filter((r) => r.required && !r.preserved);
    showToast(missing.length ? `修订已保存，但 ${missing.length} 个事实锚点未保留，确认会被拦截` : "句子修订已保存，事实保留已重新核对",
      missing.length ? "error" : "success");
  } catch (error) {
    showToast(error.message, "error");
    setBusy(button, false);
  }
}

async function confirmProposal(b, button) {
  if (state.editingSentences) {
    showToast("请先保存或取消句子编辑", "error");
    return;
  }
  const manager = ($("confirm-manager")?.value || "").trim();
  const note = ($("confirm-note")?.value || "").trim();
  if (!manager) {
    showToast("请填写确认人", "error");
    $("confirm-manager")?.focus();
    return;
  }
  localStorage.setItem("fr.manager", manager);
  setBusy(button, true, "正在保存版本…");
  try {
    const updated = await api(
      `/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches/${encodeURIComponent(b.id)}/confirm`,
      { method: "POST", body: { manager, note } },
    );
    const saved = updated.branches.find((x) => x.id === b.id);
    state.feedback = updated;
    state.view = { type: "version", number: saved?.current_version || 1 };
    state.editingSentences = false;
    renderAll();
    refreshRecent(state.feedback.id);
    showToast(`已确认并保存为 ${branchLabel(b)} 的 v${saved?.current_version || 1}`, "success");
  } catch (error) {
    showToast(error.message, "error");
    setBusy(button, false);
  }
}

async function discardProposal(b, button) {
  if (!window.confirm("放弃当前待确认提案？该提案不会保存为版本，已保存的历史版本不受影响。")) return;
  setBusy(button, true, "放弃中…");
  try {
    const updated = await api(
      `/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches/${encodeURIComponent(b.id)}/discard`,
      { method: "POST" },
    );
    state.feedback = updated;
    state.editingSentences = false;
    const latest = updated.branches.find((x) => x.id === b.id);
    state.view = latest?.current_version ? { type: "version", number: latest.current_version } : { type: "proposal" };
    renderAll();
    refreshRecent(state.feedback.id);
    showToast("提案已放弃，未产生正式版本");
  } catch (error) {
    showToast(error.message, "error");
    setBusy(button, false);
  }
}

function renderComparePlaceholder() {
  if (!state.compare.result) {
    $("compare-result").innerHTML =
      `<p class="placeholder-text">选择任意两个已保存版本（或待确认提案），这里会按句子对齐并标出相同、改写与独有内容。</p>`;
  }
}

function compareOptionRefs() {
  const refs = [];
  for (const b of state.feedback.branches) {
    for (const v of b.versions) {
      refs.push({ ref: `${b.id}:${v.number}`, label: `${branchLabel(b)} · v${v.number}（${STYLE_META[v.style]?.label || v.style}）` });
    }
    if (b.pending) {
      refs.push({ ref: `${b.id}:pending`, label: `${branchLabel(b)} · 待确认提案（${STYLE_META[b.pending.style]?.label || b.pending.style}）` });
    }
  }
  return refs;
}

function renderComparePickers() {
  const refs = compareOptionRefs();
  const leftSelect = $("compare-left");
  const rightSelect = $("compare-right");
  const optionsHtml = (selected) =>
    refs.map((r) => `<option value="${esc(r.ref)}" ${r.ref === selected ? "selected" : ""}>${esc(r.label)}</option>`).join("");

  const previousLeft = leftSelect.value || state.compare.left;
  const previousRight = rightSelect.value || state.compare.right;
  const leftVal = refs.some((r) => r.ref === previousLeft) ? previousLeft : (refs[0]?.ref || "");
  const leftBranch = leftVal.split(":")[0];
  let rightVal = refs.some((r) => r.ref === previousRight && r.ref !== leftVal) ? previousRight : "";
  if (!rightVal) {
    rightVal = refs.find((r) => r.ref.split(":")[0] !== leftBranch)?.ref || refs[0]?.ref || "";
  }
  state.compare.left = leftVal;
  state.compare.right = rightVal;
  leftSelect.innerHTML = optionsHtml(state.compare.left);
  rightSelect.innerHTML = optionsHtml(state.compare.right);
  if (state.compare.result) renderCompareResult(state.compare.result);
}

$("compare-left").addEventListener("change", (event) => { state.compare.left = event.target.value; });
$("compare-right").addEventListener("change", (event) => { state.compare.right = event.target.value; });

function addToCompare(ref) {
  state.compare.left = ref;
  $("compare-left").value = ref;
  document.querySelector(".compare-card")?.scrollIntoView({ behavior: "smooth", block: "start" });
  runCompare();
}

function parseCompareRef(value) {
  const [branchId, version] = String(value || "").split(":");
  if (!branchId) return null;
  if (version === "pending") return { branchId, query: "pending" };
  return { branchId, query: String(Number(version) || 0) };
}

async function runCompare() {
  const leftRef = parseCompareRef($("compare-left").value);
  const rightRef = parseCompareRef($("compare-right").value);
  if (!leftRef || !rightRef) {
    showToast("请先选择两个要比较的版本", "error");
    return;
  }
  const button = $("run-compare");
  setBusy(button, true, "正在对齐…");
  try {
    const query = `left_branch=${encodeURIComponent(leftRef.branchId)}&left_version=${encodeURIComponent(leftRef.query)}` +
      `&right_branch=${encodeURIComponent(rightRef.branchId)}&right_version=${encodeURIComponent(rightRef.query)}`;
    const result = await api(`/api/feedbacks/${encodeURIComponent(state.feedback.id)}/compare?${query}`);
    state.compare.result = result;
    renderCompareResult(result);
  } catch (error) {
    showToast("比较失败：" + error.message, "error");
  } finally {
    setBusy(button, false);
  }
}

const PAIR_LABELS = {
  equal: "相同",
  modified: "改写",
  only_left: "仅左侧",
  only_right: "仅右侧",
};

function compareCellHtml(sentence, pair) {
  if (!sentence) return `<div class="compare-empty-slot" style="color:var(--ink-3);font-size:12px;text-align:center;padding:18px 0">— 无对应句子 —</div>`;
  const factChips = (sentence.fact_ids || []).map((fid) => `<span class="fact-link-chip">${esc(fid)}</span>`).join("");
  const affected = sentence.affected
    ? `<div class="compare-affect">⚠ ${esc((sentence.affected_reasons || ["受影响句子"])[0])}</div>`
    : "";
  const similarity = pair.kind === "modified" && pair.similarity ? ` · 相似度 ${Math.round(pair.similarity * 100)}%` : "";
  return `
    <span class="pair-kind">${PAIR_LABELS[pair.kind] || pair.kind}${similarity}</span>
    <div class="sentence-text">${esc(sentence.text)}</div>
    <div class="sentence-fact-chips" style="margin-top:6px">${factChips}${sentence.address_used ? '<span class="address-chip">称谓</span>' : ""}</div>
    ${affected}`;
}

function renderCompareResult(result) {
  const stats = result.stats || {};
  const chips = [
    `<span class="chip chip-green">相同 ${stats.equal || 0}</span>`,
    `<span class="chip chip-amber">改写 ${stats.modified || 0}</span>`,
    `<span class="chip chip-purple">仅左 ${stats.only_left || 0}</span>`,
    `<span class="chip chip-purple">仅右 ${stats.only_right || 0}</span>`,
  ].join("");
  const head = (side) => `
    <div class="compare-cell">
      <div class="compare-col-head" style="border:none;padding:0;background:none">
        ${esc(side.branch_label)}
        <small>${esc(side.template_label || "")} · ${esc(domainStyleLabel(side.style))} · ${side.is_pending ? "待确认提案" : `v${side.version_number}`}${side.confirmed_by ? ` · ${esc(side.confirmed_by)}` : ""}</small>
      </div>
    </div>`;
  const rows = (result.pairs || []).map((pair) => `
    <div class="compare-row kind-${pair.kind}">
      <div class="compare-cell">${compareCellHtml(pair.left, pair)}</div>
      <div class="compare-cell">${compareCellHtml(pair.right, pair)}</div>
    </div>`).join("");
  $("compare-result").innerHTML = `
    <div class="compare-stats">${chips}</div>
    <div class="compare-row">${head(result.left)}${head(result.right)}</div>
    ${rows || '<p class="placeholder-text">没有可对齐的句子。</p>'}`;
}

function domainStyleLabel(value) {
  return STYLE_META[value]?.label || value || "";
}

function toggleEvents() {
  const card = $("events-card");
  card.hidden = !card.hidden;
  if (!card.hidden) renderEvents();
}

function renderEvents() {
  const events = [...(state.feedback?.events || [])].reverse();
  const list = $("events-list");
  if (!events.length) {
    list.innerHTML = `<li class="recent-empty">暂无操作事件。</li>`;
    return;
  }
  const toneFor = (type) => {
    if (type === "facts_updated" || type === "branch_updated" || type === "proposal_discarded") return "event-warning";
    if (type === "version_confirmed" || type === "feedback_created" || type === "branch_added") return "event-success";
    return "";
  };
  list.innerHTML = events.map((event) => `
    <li class="event-item ${toneFor(event.type)}">
      <div class="event-time">${fmtTime(event.at)} · ${esc(event.type)}</div>
      <div class="event-message">${event.actor ? `<span class="event-actor">${esc(event.actor)}</span>` : ""}${esc(event.message)}</div>
    </li>`).join("");
}

function fillBranchModalOptions() {
  const meta = state.meta;
  if (!meta) return;
  $("nb-recipient").innerHTML = meta.recipients.map((r) =>
    `<option value="${esc(r.id)}">${esc(r.label)}（默认称谓：${esc(r.default_salutation)}）</option>`).join("");
  $("nb-template").innerHTML = meta.templates.map((tpl) =>
    `<option value="${esc(tpl.id)}@${esc(tpl.version)}">${esc(tpl.name)} · ${esc(tpl.version)}（${esc(tpl.audience)}）</option>`).join("");
  fillRecipientDefaults();
}

$("nb-recipient").addEventListener("change", fillRecipientDefaults);

function fillRecipientDefaults() {
  const id = $("nb-recipient").value;
  const recipient = (state.meta?.recipients || []).find((r) => r.id === id);
  if (recipient) {
    if (!$("nb-name").value) $("nb-name").value = recipient.default_name;
    if (!$("nb-salutation").value) $("nb-salutation").value = recipient.default_salutation;
  }
}

function openBranchModal() {
  if (!state.feedback) return;
  $("branch-form-error").hidden = true;
  $("nb-name").value = "";
  $("nb-salutation").value = "";
  $("nb-recipient").value = state.meta.recipients[0]?.id || "custom";
  $("nb-template").value = `${state.meta.templates[0]?.id || ""}@${state.meta.templates[0]?.version || ""}`;
  fillRecipientDefaults();
  $("nb-facts").innerHTML = state.feedback.facts.map((fact) => `
    <label class="check-item">
      <input type="checkbox" name="nb-fact" value="${esc(fact.id)}" checked>
      <span><span class="mono">${esc(fact.id)}</span> ${esc(truncate(fact.content, 40))}</span>
    </label>`).join("");
  $("branch-modal").hidden = false;
  setTimeout(() => $("nb-name").focus(), 30);
}

function closeBranchModal() {
  $("branch-modal").hidden = true;
}

async function submitBranchForm(event) {
  event.preventDefault();
  const errorBox = $("branch-form-error");
  const recipientId = $("nb-recipient").value;
  const recipientName = $("nb-name").value.trim();
  const salutation = $("nb-salutation").value.trim();
  const [templateId, templateVersion] = ($("nb-template").value || "").split("@");
  const factIds = Array.from(document.querySelectorAll('input[name="nb-fact"]:checked')).map((input) => input.value);
  if (!recipientName) {
    errorBox.textContent = "请填写收件人姓名";
    errorBox.hidden = false;
    return;
  }
  if (!salutation) {
    errorBox.textContent = "请填写称谓（改写开场会使用）";
    errorBox.hidden = false;
    return;
  }
  if (factIds.length === 0) {
    errorBox.textContent = "请至少选择一个事实约束";
    errorBox.hidden = false;
    return;
  }
  errorBox.hidden = true;
  const submitButton = $("branch-form").querySelector('button[type="submit"]');
  setBusy(submitButton, true, "创建分支…");
  try {
    const updated = await api(`/api/feedbacks/${encodeURIComponent(state.feedback.id)}/branches`, {
      method: "POST",
      body: {
        recipient_id: recipientId,
        recipient_name: recipientName,
        salutation,
        template_id: templateId,
        template_version: templateVersion,
        fact_ids: factIds,
      },
    });
    state.feedback = updated;
    const created = updated.branches[updated.branches.length - 1];
    state.selectedBranchId = created?.id || null;
    state.view = { type: "proposal" };
    state.editingSentences = false;
    closeBranchModal();
    renderAll();
    refreshRecent(state.feedback.id);
    showToast("新分支已创建，可选择方式并生成改写", "success");
  } catch (error) {
    errorBox.textContent = error.message;
    errorBox.hidden = false;
  } finally {
    setBusy(submitButton, false);
  }
}
