"use strict";

const elements = {
  jobTitle: document.querySelector("#job-title"),
  versionBadge: document.querySelector("#version-badge"),
  headerJob: document.querySelector("#header-job"),
  competencyList: document.querySelector("#competency-list"),
  competencyTemplate: document.querySelector("#competency-template"),
  addCompetency: document.querySelector("#add-competency"),
  saveJob: document.querySelector("#save-job"),
  saveState: document.querySelector("#save-state"),
  experience: document.querySelector("#experience"),
  experienceCount: document.querySelector("#experience-count"),
  generate: document.querySelector("#generate"),
  statActive: document.querySelector("#stat-active"),
  statStale: document.querySelector("#stat-stale"),
  statFavorite: document.querySelector("#stat-favorite"),
  filterCompetency: document.querySelector("#filter-competency"),
  filterStatus: document.querySelector("#filter-status"),
  filterFavorite: document.querySelector("#filter-favorite"),
  search: document.querySelector("#search"),
  clearFilters: document.querySelector("#clear-filters"),
  showHistory: document.querySelector("#show-history"),
  questionCount: document.querySelector("#question-count"),
  questionList: document.querySelector("#question-list"),
  questionTemplate: document.querySelector("#question-template"),
  emptyState: document.querySelector("#empty-state"),
  loadingLine: document.querySelector("#loading-line"),
  toastRegion: document.querySelector("#toast-region"),
  confirmDialog: document.querySelector("#confirm-dialog"),
  confirmTitle: document.querySelector("#confirm-title"),
  confirmMessage: document.querySelector("#confirm-message"),
  confirmAccept: document.querySelector("#confirm-accept")
};

const app = {
  job: null,
  candidateExperience: "",
  questions: [],
  stats: { total: 0, active: 0, stale: 0, favorite: 0, archived: 0 },
  dirty: false,
  pending: 0,
  candidateTimer: null,
  filters: {
    competency: "",
    status: "active",
    favorite: false,
    search: "",
    history: false
  }
};

async function requestJSON(path, options = {}) {
  const config = { ...options, headers: { ...(options.headers || {}) } };
  if (config.body && typeof config.body !== "string") {
    config.headers["Content-Type"] = "application/json";
    config.body = JSON.stringify(config.body);
  }
  let response;
  try {
    response = await fetch(path, config);
  } catch {
    throw new Error("无法连接本地服务，请确认 Go 服务仍在运行");
  }
  let data = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  if (!response.ok) {
    throw new Error(data?.error || `请求失败（${response.status}）`);
  }
  return data;
}

function setPending(delta) {
  app.pending = Math.max(0, app.pending + delta);
  elements.loadingLine.hidden = app.pending === 0;
  elements.generate.disabled = app.pending > 0;
  elements.saveJob.disabled = app.pending > 0;
}

function showToast(message, type = "success", duration = 3800) {
  const toast = document.createElement("div");
  toast.className = `toast ${type === "error" ? "error" : ""}`.trim();
  toast.textContent = message;
  elements.toastRegion.append(toast);
  window.setTimeout(() => {
    toast.classList.add("leaving");
    window.setTimeout(() => toast.remove(), 200);
  }, duration);
}

function setDirty(dirty) {
  app.dirty = dirty;
  elements.saveState.textContent = dirty ? "有未保存修改" : "已保存";
  elements.saveState.classList.toggle("dirty", dirty);
}

function markJobDirty() {
  setDirty(true);
}

function updateExperienceCount() {
  const length = Array.from(elements.experience.value).length;
  elements.experienceCount.textContent = `${length} / 4000`;
}

function renderJobEditor() {
  if (!app.job) return;
  elements.jobTitle.value = app.job.title;
  elements.versionBadge.textContent = `岗位 v${app.job.version}`;
  elements.headerJob.textContent = `${app.job.title} · v${app.job.version}`;
  elements.competencyList.replaceChildren();
  for (const competency of app.job.competencies) {
    appendCompetencyRow(competency);
  }
  setDirty(false);
}

function appendCompetencyRow(competency = { id: "", name: "", description: "" }) {
  const row = elements.competencyTemplate.content.firstElementChild.cloneNode(true);
  row.dataset.id = competency.id || "";
  const name = row.querySelector(".competency-name");
  const description = row.querySelector(".competency-desc");
  name.value = competency.name || "";
  description.value = competency.description || "";
  name.addEventListener("input", markJobDirty);
  description.addEventListener("input", markJobDirty);
  row.querySelector(".remove-competency").addEventListener("click", () => {
    if (elements.competencyList.children.length === 1) {
      showToast("至少保留一项岗位能力", "error");
      return;
    }
    row.remove();
    markJobDirty();
  });
  elements.competencyList.append(row);
}

function readCompetencies() {
  return Array.from(elements.competencyList.querySelectorAll(".competency-row")).map((row) => ({
    id: row.dataset.id || "",
    name: row.querySelector(".competency-name").value.trim(),
    description: row.querySelector(".competency-desc").value.trim()
  }));
}

function renderFilterOptions() {
  const selected = app.filters.competency;
  const options = [];
  const seen = new Set();
  for (const competency of app.job?.competencies || []) {
    options.push({ id: competency.id, name: competency.name });
    seen.add(competency.id);
  }
  for (const question of app.questions) {
    if (!seen.has(question.competencyId)) {
      options.push({ id: question.competencyId, name: question.competencyName || "已移除能力" });
      seen.add(question.competencyId);
    }
  }
  elements.filterCompetency.replaceChildren(new Option("全部能力", ""));
  for (const option of options) {
    elements.filterCompetency.append(new Option(option.name, option.id));
  }
  if (selected && !seen.has(selected)) {
    app.filters.competency = "";
  }
  elements.filterCompetency.value = app.filters.competency;
}

function applyState(next, { renderEditor = false } = {}) {
  app.job = next.job;
  app.candidateExperience = next.candidateExperience || "";
  app.questions = Array.isArray(next.questions) ? next.questions : [];
  app.stats = next.stats || app.stats;
  if (renderEditor) {
    renderJobEditor();
    elements.experience.value = app.candidateExperience;
    updateExperienceCount();
  }
  renderFilterOptions();
  renderStats();
  renderQuestions();
}

function renderStats() {
  elements.statActive.textContent = String(app.stats.active || 0);
  elements.statStale.textContent = String(app.stats.stale || 0);
  elements.statFavorite.textContent = String(app.stats.favorite || 0);
}

function selectedQuestions() {
  const query = app.filters.search.trim().toLocaleLowerCase("zh-CN");
  return app.questions.filter((question) => {
    if (question.archived && !app.filters.history) return false;
    if (app.filters.status === "active" && question.stale) return false;
    if (app.filters.status === "stale" && !question.stale) return false;
    if (app.filters.favorite && !question.favorite) return false;
    if (app.filters.competency && question.competencyId !== app.filters.competency) return false;
    if (!query) return true;
    const haystack = [
      question.text,
      question.assessmentPoint,
      question.competencyName,
      ...(question.followUps || [])
    ].join(" ").toLocaleLowerCase("zh-CN");
    return haystack.includes(query);
  });
}

function renderQuestions() {
  const visible = selectedQuestions();
  elements.questionList.replaceChildren();
  for (const question of visible) {
    elements.questionList.append(questionCard(question));
  }

  const suffix = app.filters.history && app.stats.archived
    ? ` · 含 ${app.stats.archived} 道替换历史`
    : "";
  elements.questionCount.textContent = `${visible.length} 道题${suffix}`;
  const noMatch = visible.length === 0;
  elements.emptyState.hidden = !noMatch;
  if (noMatch) {
    const title = elements.emptyState.querySelector("h3");
    const copy = elements.emptyState.querySelector("p");
    if (app.questions.length === 0) {
      title.textContent = "题库还是空的";
      copy.textContent = "填写左侧候选人经历，点击“生成行为面试题”开始。";
    } else {
      title.textContent = "没有符合筛选的题目";
      copy.textContent = "试试清除筛选条件，或打开“显示已替换变体”查看历史。";
    }
  }
}

function questionCard(question) {
  const card = elements.questionTemplate.content.firstElementChild.cloneNode(true);
  card.dataset.id = question.id;
  card.title = `题目 ID：${question.id}`;

  const competencyTag = card.querySelector(".competency-tag");
  competencyTag.textContent = question.competencyName || "未命名能力";

  const versionTag = card.querySelector(".version-tag");
  versionTag.textContent = `引用岗位 v${question.jobVersion}`;

  const staleTag = card.querySelector(".stale-tag");
  staleTag.hidden = !question.stale;
  const archiveTag = card.querySelector(".archive-tag");
  archiveTag.hidden = !question.archived;

  const staleReason = card.querySelector(".stale-reason");
  if (question.stale && question.staleReason) {
    staleReason.hidden = false;
    staleReason.textContent = question.staleReason;
  }

  const favorite = card.querySelector(".favorite-button");
  favorite.setAttribute("aria-pressed", String(Boolean(question.favorite)));
  favorite.setAttribute("aria-label", question.favorite ? "取消收藏" : "收藏题目");
  favorite.querySelector("span").textContent = question.favorite ? "★" : "☆";

  card.querySelector(".question-text").textContent = question.text;
  card.querySelector(".assessment-value").textContent = question.assessmentPoint;

  const followupList = card.querySelector(".followup-list");
  for (const followup of question.followUps || []) {
    const item = document.createElement("li");
    item.textContent = followup;
    followupList.append(item);
  }

  const sourceDetails = card.querySelector(".source-details");
  if (question.source) {
    sourceDetails.hidden = false;
    const relation = question.source.relation === "replacement" ? "由被替换题生成" : "同考点变体";
    sourceDetails.querySelector("summary").textContent = `查看变体来源 · ${relation}`;
    sourceDetails.querySelector(".source-text").textContent = `「${question.source.question}」`;
    sourceDetails.querySelector(".source-meta").textContent =
      `来源 ${shortID(question.source.questionId)} · 岗位 v${question.source.jobVersion} · 来源快照已保留`;
  }

  card.querySelector(".variant-label").textContent =
    question.variantNo > 0 ? `变体 ${String(question.variantNo).padStart(2, "0")}` : "原始题";
  card.querySelector(".origin-label").textContent =
    question.origin === "replacement" ? "替换生成" : question.source ? "同考点延伸" : "首版生成";

  if (question.archived) {
    const replaceButton = card.querySelector(".replace-action");
    replaceButton.hidden = true;
  }
  return card;
}

function shortID(id) {
  if (!id) return "未知";
  return id.length > 13 ? `${id.slice(0, 10)}…` : id;
}

function findQuestion(id) {
  return app.questions.find((question) => question.id === id);
}

function askConfirmation(title, message, acceptLabel = "确认") {
  elements.confirmTitle.textContent = title;
  elements.confirmMessage.textContent = message;
  elements.confirmAccept.textContent = acceptLabel;
  elements.confirmDialog.returnValue = "";
  elements.confirmDialog.showModal();
  return new Promise((resolve) => {
    const onClose = () => {
      elements.confirmDialog.removeEventListener("close", onClose);
      resolve(elements.confirmDialog.returnValue === "confirm");
    };
    elements.confirmDialog.addEventListener("close", onClose);
  });
}

async function saveJob({ quiet = false } = {}) {
  const title = elements.jobTitle.value.trim();
  const competencies = readCompetencies();
  if (!title) {
    showToast("请填写岗位名称", "error");
    elements.jobTitle.focus();
    return false;
  }
  if (competencies.some((item) => !item.name)) {
    showToast("每项能力都需要填写名称", "error");
    return false;
  }
  if (!app.dirty) {
    if (!quiet) showToast("岗位内容没有变化");
    return true;
  }

  const oldVersion = app.job?.version || 0;
  setPending(1);
  try {
    const next = await requestJSON("/api/job", {
      method: "PUT",
      body: { title, competencies }
    });
    const changed = next.job.version > oldVersion;
    applyState(next, { renderEditor: true });
    if (changed && !quiet) {
      showToast(`岗位已更新到 v${next.job.version}，旧版本题目已标记过期`, "success", 5000);
    }
    return true;
  } catch (error) {
    showToast(error.message, "error");
    return false;
  } finally {
    setPending(-1);
  }
}

function scheduleCandidateSave() {
  window.clearTimeout(app.candidateTimer);
  const experience = elements.experience.value;
  app.candidateTimer = window.setTimeout(async () => {
    try {
      await requestJSON("/api/candidate", {
        method: "PUT",
        body: { experience }
      });
    } catch {
      // The next explicit generation will surface connectivity errors.
    }
  }, 700);
}

async function generateQuestions() {
  const experience = elements.experience.value.trim();
  if (!experience) {
    showToast("请先填写候选人经历", "error");
    elements.experience.focus();
    return;
  }
  if (app.dirty && !(await saveJob({ quiet: true }))) return;

  setPending(1);
  try {
    const result = await requestJSON("/api/generate", {
      method: "POST",
      body: { experience }
    });
    applyState(result.state, { renderEditor: true });
    const details = result.skipReasons?.length ? ` ${result.skipReasons.join("；")}` : "";
    showToast(result.message + details, result.added?.length ? "success" : "error", 6000);
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setPending(-1);
  }
}

async function toggleFavorite(question) {
  setPending(1);
  try {
    const next = await requestJSON(`/api/questions/${encodeURIComponent(question.id)}/favorite`, {
      method: "PUT",
      body: { favorite: !question.favorite }
    });
    applyState(next);
    showToast(next.stats.favorite > 0 && !question.favorite ? "已加入收藏" : "已更新收藏状态");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setPending(-1);
  }
}

async function replaceQuestion(question) {
  setPending(1);
  try {
    const result = await requestJSON(`/api/questions/${encodeURIComponent(question.id)}/replace`, {
      method: "POST",
      body: { experience: elements.experience.value }
    });
    applyState(result.state);
    showToast(result.message, "success", 5000);
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setPending(-1);
  }
}

async function deleteQuestion(question) {
  const confirmed = await askConfirmation(
    "删除这道题？",
    "题目会从当前题库隐藏，已有变体的来源快照仍会保留。",
    "删除题目"
  );
  if (!confirmed) return;

  setPending(1);
  try {
    const next = await requestJSON(`/api/questions/${encodeURIComponent(question.id)}`, {
      method: "DELETE"
    });
    applyState(next);
    showToast("题目已删除");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setPending(-1);
  }
}

function resetFilters() {
  app.filters = {
    competency: "",
    status: "active",
    favorite: false,
    search: "",
    history: false
  };
  elements.filterCompetency.value = "";
  elements.filterStatus.value = "active";
  elements.filterFavorite.setAttribute("aria-pressed", "false");
  elements.filterFavorite.querySelector("span").textContent = "☆";
  elements.search.value = "";
  elements.showHistory.checked = false;
  renderQuestions();
}

function bindEvents() {
  elements.addCompetency.addEventListener("click", () => {
    appendCompetencyRow();
    markJobDirty();
    const rows = elements.competencyList.querySelectorAll(".competency-name");
    rows[rows.length - 1]?.focus();
  });

  elements.jobTitle.addEventListener("input", markJobDirty);
  elements.saveJob.addEventListener("click", () => saveJob());
  elements.generate.addEventListener("click", generateQuestions);

  elements.experience.addEventListener("input", () => {
    updateExperienceCount();
    scheduleCandidateSave();
  });
  elements.experience.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      event.preventDefault();
      generateQuestions();
    }
  });

  elements.filterCompetency.addEventListener("change", () => {
    app.filters.competency = elements.filterCompetency.value;
    renderQuestions();
  });
  elements.filterStatus.addEventListener("change", () => {
    app.filters.status = elements.filterStatus.value;
    renderQuestions();
  });
  elements.search.addEventListener("input", () => {
    app.filters.search = elements.search.value;
    renderQuestions();
  });
  elements.filterFavorite.addEventListener("click", () => {
    app.filters.favorite = !app.filters.favorite;
    elements.filterFavorite.setAttribute("aria-pressed", String(app.filters.favorite));
    elements.filterFavorite.querySelector("span").textContent = app.filters.favorite ? "★" : "☆";
    renderQuestions();
  });
  elements.showHistory.addEventListener("change", () => {
    app.filters.history = elements.showHistory.checked;
    if (app.filters.history && app.filters.status === "active") {
      app.filters.status = "all";
      elements.filterStatus.value = "all";
    }
    renderQuestions();
  });
  elements.clearFilters.addEventListener("click", resetFilters);

  elements.questionList.addEventListener("click", (event) => {
    const action = event.target.closest("button");
    const card = event.target.closest(".question-card");
    if (!action || !card) return;
    const question = findQuestion(card.dataset.id);
    if (!question) return;
    if (action.classList.contains("favorite-button")) {
      toggleFavorite(question);
    } else if (action.classList.contains("replace-action")) {
      replaceQuestion(question);
    } else if (action.classList.contains("delete-action")) {
      deleteQuestion(question);
    }
  });

  window.addEventListener("beforeunload", (event) => {
    if (!app.dirty) return;
    event.preventDefault();
    event.returnValue = "";
  });
}

async function boot() {
  bindEvents();
  updateExperienceCount();
  setPending(1);
  try {
    const state = await requestJSON("/api/state");
    applyState(state, { renderEditor: true });
  } catch (error) {
    showToast(error.message, "error", 8000);
    elements.emptyState.hidden = false;
    elements.emptyState.querySelector("h3").textContent = "无法载入题库";
    elements.emptyState.querySelector("p").textContent = "请确认 Go 服务已启动，然后刷新页面。";
  } finally {
    setPending(-1);
  }
}

boot();
