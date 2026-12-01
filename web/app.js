"use strict";

const REASON_TAGS = [
  "事实有误",
  "引用更充分",
  "覆盖更完整",
  "表达更清晰",
  "遗漏关键约束",
  "存在误导",
];

const CHOICES = [
  { value: "A", label: "A" },
  { value: "tie", label: "平局" },
  { value: "B", label: "B" },
  { value: "unable", label: "拿不准" },
];

const state = {
  task: null,
  evaluatorId: getEvaluatorId(),
  requestId: "",
  selectedTags: new Set(),
  busy: false,
  activeView: "evaluate",
  toastTimer: 0,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

function getEvaluatorId() {
  const key = "blindeval_evaluator_v1";
  try {
    const existing = localStorage.getItem(key);
    if (existing) {
      return existing;
    }
    const created = makeClientId("reviewer");
    localStorage.setItem(key, created);
    return created;
  } catch {
    return makeClientId("reviewer");
  }
}

function makeClientId(prefix) {
  if (window.crypto && typeof window.crypto.randomUUID === "function") {
    return `${prefix}_${window.crypto.randomUUID()}`;
  }
  return `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2, 12)}`;
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    throw new Error(payload && payload.error ? payload.error : `请求失败（${response.status}）`);
  }
  return payload;
}

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) {
    node.className = className;
  }
  if (text !== undefined && text !== null) {
    node.textContent = String(text);
  }
  return node;
}

function showToast(message, isError = false) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.toggle("is-error", isError);
  toast.classList.add("is-visible");
  window.clearTimeout(state.toastTimer);
  state.toastTimer = window.setTimeout(() => {
    toast.classList.remove("is-visible");
  }, 3600);
}

function switchView(view, options = {}) {
  state.activeView = view;
  $$(".nav-tab").forEach((tab) => {
    tab.classList.toggle("is-active", tab.dataset.view === view);
  });
  $("#evaluate-view").hidden = view !== "evaluate";
  $("#summary-view").hidden = view !== "summary";
  if (view === "summary") {
    loadSummary();
  }
  if (options.scroll !== false) {
    window.scrollTo({ top: 0, behavior: "smooth" });
  }
}

async function loadTask(excludeTaskId = "") {
  if (state.busy) {
    return;
  }
  setBusy(true);
  $("#receipt").hidden = true;
  $("#judgment-form").hidden = false;
  $("#task-area").hidden = true;
  $("#task-loading").hidden = false;
  $("#task-loading").innerHTML = '<span class="spinner" aria-hidden="true"></span>正在准备匿名响应…';

  const query = new URLSearchParams({ evaluator_id: state.evaluatorId });
  if (excludeTaskId) {
    query.set("exclude", excludeTaskId);
  }
  try {
    const task = await api(`/api/tasks/next?${query.toString()}`);
    renderTask(task);
    $("#task-loading").hidden = true;
    $("#task-area").hidden = false;
  } catch (error) {
    $("#task-loading").innerHTML = "";
    const message = element("span", "", `无法载入任务：${error.message}`);
    const retry = element("button", "button button-quiet", "重试");
    retry.type = "button";
    retry.addEventListener("click", () => loadTask(excludeTaskId));
    $("#task-loading").append(message, retry);
    showToast(error.message, true);
  } finally {
    setBusy(false);
  }
}

function setBusy(busy) {
  state.busy = busy;
  const skip = $("#skip-button");
  if (skip) {
    skip.disabled = busy;
  }
  const submit = $("#submit-button");
  if (submit) {
    submit.disabled = busy;
  }
}

function renderTask(task) {
  state.task = task;
  state.requestId = makeClientId("request");
  state.selectedTags.clear();

  $("#input-domain").textContent = task.input.domain || "匿名评测";
  $("#input-title").textContent = task.input.title;
  $("#input-prompt").textContent = task.input.prompt;
  $("#input-context").textContent = task.input.context || "";

  const requirements = $("#input-requirements");
  requirements.innerHTML = "";
  (task.input.requirements || []).forEach((requirement) => {
    requirements.append(element("span", "requirement", requirement));
  });

  const badge = $("#attempt-badge");
  badge.classList.toggle("is-repeat", task.prior_reviews > 0);
  if (task.prior_reviews > 0) {
    badge.textContent = `该组合第 ${task.attempt} 次 · 仅最新版计入`;
  } else {
    badge.textContent = "首次评测 · 判断独立保存";
  }

  renderResponse("a", task.left);
  renderResponse("b", task.right);
  renderDimensions(task.dimensions);
  renderReasonTags();
  resetJudgmentForm();
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function renderResponse(side, response) {
  $(`#response-text-${side}`).textContent = response.text;
  $(`#response-text-${side}`).scrollTop = 0;
  $(`#citation-count-${side}`).textContent = `${response.citations.length} 条引用`;
  const list = $(`#citations-${side}`);
  list.innerHTML = "";
  if (!response.citations.length) {
    list.append(element("span", "citation-empty", "该响应未提供引用"));
    return;
  }
  response.citations.forEach((citation, index) => {
    const item = document.createElement(citation.url ? "a" : "div");
    item.className = "citation-item";
    if (citation.url) {
      item.href = citation.url;
      item.target = "_blank";
      item.rel = "noreferrer noopener";
    }
    item.title = citation.quote || citation.title;
    const number = element("span", "citation-index", String(index + 1).padStart(2, "0"));
    const copy = element("span", "citation-copy");
    copy.append(element("strong", "", citation.title));
    copy.append(element("small", "", citation.source || "本地 mock 来源"));
    if (citation.quote) {
      copy.append(element("small", "citation-quote", citation.quote));
    }
    item.append(number, copy);
    list.append(item);
  });
}

function renderDimensions(dimensions) {
  const grid = $("#dimension-grid");
  grid.innerHTML = "";
  dimensions.forEach((dimension) => {
    const row = element("div", "dimension-row");
    row.dataset.key = dimension.key;

    const name = element("div", "dimension-name");
    name.append(
      element("strong", "", dimension.label),
      element("span", "", dimension.description),
    );

    const options = element("div", "dimension-options");
    options.setAttribute("role", "radiogroup");
    options.setAttribute("aria-label", dimension.label);
    CHOICES.forEach((choice) => {
      const label = element("label", "choice");
      label.dataset.choice = choice.value;
      const input = document.createElement("input");
      input.type = "radio";
      input.name = `dimension_${dimension.key}`;
      input.value = choice.value;
      input.setAttribute("aria-label", `${dimension.label}：${choice.label}`);
      input.addEventListener("change", () => row.classList.remove("is-missing"));
      label.append(input, element("span", "", choice.label));
      options.append(label);
    });

    row.append(name, options);
    grid.append(row);
  });
}

function renderReasonTags() {
  const container = $("#reason-tags");
  container.innerHTML = "";
  REASON_TAGS.forEach((tag) => {
    const button = element("button", "reason-tag", tag);
    button.type = "button";
    button.setAttribute("aria-pressed", "false");
    button.addEventListener("click", () => {
      if (state.selectedTags.has(tag)) {
        state.selectedTags.delete(tag);
      } else {
        state.selectedTags.add(tag);
      }
      const selected = state.selectedTags.has(tag);
      button.classList.toggle("is-selected", selected);
      button.setAttribute("aria-pressed", String(selected));
    });
    container.append(button);
  });
}

function resetJudgmentForm() {
  const form = $("#judgment-form");
  form.reset();
  $$(".dimension-row.is-missing, .preference-options.is-missing", form).forEach((node) => {
    node.classList.remove("is-missing");
  });
  $$(".reason-tag.is-selected", form).forEach((tag) => {
    tag.classList.remove("is-selected");
    tag.setAttribute("aria-pressed", "false");
  });
  state.selectedTags.clear();
  $("#submit-button").textContent = "提交这次判断";
}

function bindNavigation() {
  $$(".nav-tab").forEach((tab) => {
    tab.addEventListener("click", () => switchView(tab.dataset.view));
  });
  $("#skip-button").addEventListener("click", () => {
    if (!state.task || state.busy) {
      return;
    }
    loadTask(state.task.task_id);
  });
  $("#refresh-summary").addEventListener("click", loadSummary);
}

function bindJudgmentForm() {
  $("#judgment-form").addEventListener("submit", submitJudgment);
}

async function submitJudgment(event) {
  event.preventDefault();
  if (!state.task || state.busy) {
    return;
  }

  const form = $("#judgment-form");
  const dimensions = {};
  const missingRows = [];
  $$(".dimension-row", form).forEach((row) => {
    const checked = $("input[type='radio']:checked", row);
    if (checked) {
      dimensions[row.dataset.key] = checked.value;
    } else {
      row.classList.add("is-missing");
      missingRows.push(row);
    }
  });

  const preferenceInput = $("input[name='preference']:checked", form);
  const preferenceOptions = $(".preference-options");
  preferenceOptions.classList.remove("is-missing");
  if (!preferenceInput) {
    preferenceOptions.classList.add("is-missing");
  }
  if (missingRows.length || !preferenceInput) {
    const target = missingRows[0] || preferenceOptions;
    target.scrollIntoView({ behavior: "smooth", block: "center" });
    showToast(
      missingRows.length
        ? "请完成事实、引用、完整性和表达四项判断"
        : "请选择你的总体偏好",
      true,
    );
    return;
  }

  setBusy(true);
  const submit = $("#submit-button");
  submit.textContent = "正在保存判断…";
  try {
    const result = await api("/api/evaluations", {
      method: "POST",
      body: JSON.stringify({
        task_id: state.task.task_id,
        evaluator_id: state.evaluatorId,
        request_id: state.requestId,
        preference: preferenceInput.value,
        dimensions,
        reason: $("#reason-input").value.trim(),
        reason_tags: Array.from(state.selectedTags),
      }),
    });
    renderReceipt(result);
    state.requestId = makeClientId("request");
  } catch (error) {
    showToast(error.message, true);
    submit.textContent = "提交这次判断";
  } finally {
    setBusy(false);
  }
}

function renderReceipt(result) {
  const evaluation = result.evaluation;
  const receipt = $("#receipt");
  receipt.innerHTML = "";

  const head = element("div", "receipt-head");
  const headCopy = element("div");
  const isReview = evaluation.consistency.status === "review";
  headCopy.append(
    element("h2", "", isReview ? "判断已记录，建议复核" : "判断已记录"),
    element("p", "", result.message),
  );
  const version = element(
    "span",
    "receipt-version",
    result.created ? `版本 V${result.version}` : "幂等请求 · 未新增版本",
  );
  head.append(headCopy, version);

  const body = element("div", "receipt-body");
  const summaryCard = element("div", "receipt-summary-card");
  summaryCard.append(element("span", "", "YOUR JUDGMENT"));
  const pref = element("div", "receipt-pref");
  const prefMark = element(
    "span",
    "receipt-pref-mark",
    evaluation.preference === "tie" ? "≈" : evaluation.preference,
  );
  prefMark.dataset.pref = evaluation.preference;
  const prefCopy = element("div", "receipt-pref-copy");
  prefCopy.append(
    element("strong", "", preferenceLabel(evaluation.preference)),
    element("span", "", evaluation.preference === "tie" ? "总体判断：两者相当" : "总体判断已记录"),
  );
  pref.append(prefMark, prefCopy);
  summaryCard.append(pref);

  const dimensionBox = element("div", "receipt-dimensions");
  const dimensionOrder = state.task ? state.task.dimensions : [];
  dimensionOrder.forEach((dimension) => {
    const row = element("div", "receipt-dimension");
    row.append(
      element("span", "", dimension.label),
      element("strong", "", choiceLabel(evaluation.dimensions[dimension.key])),
    );
    dimensionBox.append(row);
  });
  summaryCard.append(dimensionBox);

  const reasonBlock = element("div", "receipt-reason");
  reasonBlock.append(element("span", "receipt-section-title", "REASON"));
  const quote = element(
    "blockquote",
    "",
    evaluation.reason || "未填写文字理由；该记录会在一致性检查中标记为待复核。",
  );
  reasonBlock.append(quote);
  if (evaluation.reason_tags.length) {
    const tags = element("div", "receipt-tags");
    evaluation.reason_tags.forEach((tag) => tags.append(element("span", "", tag)));
    reasonBlock.append(tags);
  }
  summaryCard.append(reasonBlock);

  const consistencyBox = element(
    "div",
    `consistency-box${isReview ? " is-review" : ""}`,
  );
  const consistencyTop = element("div", "consistency-top");
  consistencyTop.append(
    element("span", "consistency-icon", isReview ? "!" : "✓"),
  );
  const consistencyCopy = element("div");
  consistencyCopy.append(
    element("strong", "", isReview ? "一致性检查：需要复核" : "一致性检查：通过"),
    element("small", "", evaluation.consistency.summary),
  );
  consistencyTop.append(consistencyCopy);
  consistencyBox.append(consistencyTop);

  const checks = element("ul", "consistency-list");
  evaluation.consistency.checks.forEach((check) => {
    const item = element("li", "consistency-check");
    if (!check.passed) {
      item.classList.add("is-failed");
    } else if (check.warning) {
      item.classList.add("is-warning");
    }
    item.append(
      element("span", "consistency-check-icon", !check.passed || check.warning ? "!" : "✓"),
    );
    const copy = element("span");
    copy.append(
      element("strong", "", check.label),
      element("span", "", check.detail),
    );
    item.append(copy);
    checks.append(item);
  });
  consistencyBox.append(checks);
  consistencyBox.append(
    element(
      "p",
      "dedupe-note",
      `当前共保留 ${result.retained_total} 条历史评测。同一评测者、输入和响应组合只取最新版计入汇总；旧版本不会被删除。`,
    ),
  );

  body.append(summaryCard, consistencyBox);

  const actions = element("div", "receipt-actions");
  const summaryButton = element("button", "button button-quiet", "查看汇总");
  summaryButton.type = "button";
  summaryButton.addEventListener("click", () => switchView("summary"));
  const nextButton = element("button", "button button-primary", "继续下一组");
  nextButton.type = "button";
  nextButton.addEventListener("click", () => {
    const currentTaskId = state.task ? state.task.task_id : "";
    loadTask(currentTaskId);
  });
  actions.append(summaryButton, nextButton);

  receipt.append(head, body, actions);
  receipt.hidden = false;
  $("#judgment-form").hidden = true;
  $("#submit-button").textContent = "提交这次判断";
  window.setTimeout(() => {
    receipt.scrollIntoView({ behavior: "smooth", block: "start" });
  }, 60);
}

function preferenceLabel(value) {
  if (value === "A") {
    return "更偏好响应 A";
  }
  if (value === "B") {
    return "更偏好响应 B";
  }
  return "两者相当";
}

function choiceLabel(value) {
  if (value === "A") {
    return "A";
  }
  if (value === "B") {
    return "B";
  }
  if (value === "unable") {
    return "拿不准";
  }
  return "平局";
}

async function loadSummary() {
  const loading = $("#summary-loading");
  const content = $("#summary-content");
  loading.hidden = false;
  loading.innerHTML = '<span class="spinner" aria-hidden="true"></span>正在读取去重后的评测记录…';
  content.hidden = true;
  try {
    const summary = await api("/api/summary");
    renderSummary(summary);
    loading.hidden = true;
    content.hidden = false;
  } catch (error) {
    loading.innerHTML = "";
    loading.append(element("span", "", `汇总读取失败：${error.message}`));
    showToast(error.message, true);
  }
}

function renderSummary(summary) {
  const content = $("#summary-content");
  content.innerHTML = "";

  const hero = element(
    "section",
    `summary-hero${summary.status === "ready" ? " is-ready" : summary.status === "inconclusive" ? " is-inconclusive" : ""}`,
  );
  const heroCopy = element("div");
  const statusLine = element(
    "div",
    "summary-status-line",
    summary.status === "insufficient"
      ? "SAMPLE INSUFFICIENT · 样本不足"
      : summary.status === "ready"
        ? "EVIDENCE READY · 样本达标"
        : "NO CLEAR LEAD · 暂未分出高下",
  );
  statusLine.prepend(element("span", "summary-status-dot"));
  const title =
    summary.status === "insufficient"
      ? "暂不产生胜负结论"
      : summary.leader
        ? `${summary.leader.alias} 在当前样本中领先`
        : "样本已达标，但暂未分出胜负";
  heroCopy.append(
    statusLine,
    element("h2", "", title),
    element("p", "summary-hero-copy", summary.conclusion),
  );

  const required = summary.threshold.required_samples;
  const progress = Math.min(100, required > 0 ? (summary.sample_size / required) * 100 : 0);
  const progressBox = element("div", "sample-progress");
  const progressLabel = element("div", "progress-label");
  progressLabel.append(
    element("span", "", "去重后有效样本"),
    element("strong", "", `${summary.sample_size} / ${required}`),
  );
  const track = element("div", "progress-track");
  const fill = element("div", "progress-fill");
  fill.style.width = `${progress}%`;
  track.append(fill);
  const remaining = Math.max(0, required - summary.sample_size);
  progressBox.append(
    progressLabel,
    track,
    element(
      "p",
      "progress-note",
      remaining > 0
        ? `还需 ${remaining} 条去重样本才进入结论判断`
        : "已达到最低样本门槛；仍保留逐项样本门槛",
    ),
  );
  hero.append(heroCopy, progressBox);
  content.append(hero);

  const metrics = element("div", "summary-metrics");
  metrics.append(
    metricCard("有效去重样本", summary.sample_size, "每个评测系列只计最新版"),
    metricCard("保留历史版本", summary.retained_total, "重复评测不删除"),
    metricCard("已去重旧版本", summary.deduplicated, "未计入有效样本"),
    metricCard("匿名方案", summary.models.length, "来源始终不展示"),
  );
  content.append(metrics);

  if (summary.sample_size === 0) {
    content.append(buildEmptySummary());
    content.append(buildMethodNote(summary));
    return;
  }

  content.append(buildModelSection(summary));
  content.append(buildDimensionSection(summary));
  content.append(buildMethodNote(summary));
}

function metricCard(label, value, note) {
  const card = element("div", "metric-card");
  card.append(
    element("span", "", label),
    element("strong", "", value),
    element("small", "", note),
  );
  return card;
}

function buildEmptySummary() {
  const empty = element("section", "empty-summary");
  const inner = element("div");
  inner.append(
    element("div", "empty-summary-mark", "0"),
    element("h2", "", "还没有可汇总的判断"),
    element(
      "p",
      "",
      "完成第一次盲评后，这里会出现去重后的样本进度。未达到最低样本数之前，系统不会创建排名或胜者。",
    ),
  );
  const start = element("button", "button button-primary", "开始第一次盲评");
  start.type = "button";
  start.style.marginTop = "18px";
  start.addEventListener("click", () => switchView("evaluate"));
  inner.append(start);
  empty.append(inner);
  return empty;
}

function buildModelSection(summary) {
  const section = summarySection(
    "匿名方案观察",
    summary.status === "insufficient"
      ? "样本未达门槛，仅展示原始计数，不构成排名或胜负"
      : "所有统计均来自去重后的最新版本",
  );
  const wrap = element("div", "table-wrap");
  const table = element("table", "data-table");
  const thead = element("thead");
  const headRow = element("tr");
  ["匿名方案", "参与样本", "胜 / 平 / 负", "分项领先", "总体胜率", "样本状态"].forEach(
    (label) => headRow.append(element("th", "", label)),
  );
  thead.append(headRow);

  const tbody = element("tbody");
  summary.models.forEach((model, index) => {
    const row = element("tr");
    const name = element("div", "model-name");
    const ordinal = model.alias.match(/(\d+)/);
    name.append(
      element(
        "span",
        "model-avatar",
        ordinal ? ordinal[1].padStart(2, "0") : String(index + 1).padStart(2, "0"),
      ),
      element("span", "", model.alias),
    );
    const nameCell = element("td");
    nameCell.append(name);

    const totalDimensionWins = Object.values(model.dimension_wins || {}).reduce(
      (total, count) => total + count,
      0,
    );
    row.append(
      nameCell,
      element("td", "numeric", model.decisions),
      element("td", "numeric", `${model.wins} / ${model.ties} / ${model.losses}`),
      element("td", "numeric", totalDimensionWins),
      element("td", "numeric", formatRate(model.win_rate)),
    );
    const statusCell = element("td");
    statusCell.append(statusChip(model.status));
    row.append(statusCell);
    tbody.append(row);
  });

  table.append(thead, tbody);
  wrap.append(table);
  section.append(wrap);
  return section;
}

function buildDimensionSection(summary) {
  const section = summarySection(
    "四项分项信号",
    "分项独立统计；样本不足时不产生分项领先者",
  );
  const grid = element("div", "dimension-summary-grid");
  summary.dimensions.forEach((dimension) => {
    const card = element("article", "dimension-summary-card");
    const top = element("div", "dimension-summary-card-top");
    top.append(element("strong", "", dimension.label), statusChip(dimension.status));

    const value = element(
      "div",
      `dimension-summary-value${dimension.status === "ready" ? "" : " is-muted"}`,
    );
    if (dimension.status === "ready" && dimension.leader) {
      value.textContent = `${dimension.leader} · ${formatRate(dimension.leader_rate)}`;
    } else if (dimension.status === "inconclusive") {
      value.textContent = "未分高下";
    } else {
      value.textContent = "等待样本";
    }

    const detail = element(
      "p",
      "",
      `有效分项 ${dimension.decisions}/${summary.threshold.dimension_votes} · 平局或拿不准 ${dimension.ties}`,
    );
    card.append(top, value, detail);
    grid.append(card);
  });
  section.append(grid);
  return section;
}

function summarySection(title, note) {
  const section = element("section", "summary-section");
  const head = element("div", "summary-section-head");
  head.append(element("h3", "", title), element("p", "", note));
  section.append(head);
  return section;
}

function statusChip(status) {
  const labels = {
    insufficient: "样本不足",
    ready: "样本达标",
    inconclusive: "未分高下",
    sufficient: "样本达标",
  };
  const style = status === "sufficient" ? "ready" : status;
  return element("span", `status-chip is-${style}`, labels[status] || status);
}

function formatRate(rate) {
  if (typeof rate !== "number" || Number.isNaN(rate)) {
    return "—";
  }
  return `${Math.round(rate * 100)}%`;
}

function buildMethodNote(summary) {
  const note = element("section", "method-note");
  note.append(element("span", "method-note-icon", "§"));
  const copy = element("div");
  copy.append(
    element("strong", "", "统计口径"),
    element(
      "p",
      "",
      `总体至少需要 ${summary.threshold.required_samples} 条有效去重样本；每个匿名方案至少 ${summary.threshold.model_decisions} 次比较；每项分项至少 ${summary.threshold.dimension_votes} 次有效判断。样本不足时保留原始计数，但不产生胜负结论。`,
    ),
  );
  const rules = element("ul", "method-rules");
  [
    "评测者 + 输入 + 响应组合形成版本序列",
    "同一序列仅最新版本计入汇总",
    "隐藏模型来源，汇总仍使用匿名代号",
    "平局计入样本，但不计为胜负",
  ].forEach((rule) => rules.append(element("li", "", rule)));
  copy.append(rules);
  note.append(copy);
  return note;
}

document.addEventListener("DOMContentLoaded", () => {
  bindNavigation();
  bindJudgmentForm();
  loadTask();
});
