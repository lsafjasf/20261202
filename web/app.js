const state = {
  job: null,
  selectedVersionId: null,
  comparison: null,
  dirty: false,
  busy: false,
};

const ORIGIN_LABELS = {
  generated: "初稿",
  manual: "手动保存",
  conflict: "冲突副本",
  merged: "合并版本",
  localized: "本地化",
  aligned: "需求对齐",
};

const KIND_LABELS = {
  mock: "本地 mock 生成",
  manual: "人工修改",
  merge: "多版本合并",
  localization: "本地化",
  alignment: "需求对齐",
  conflict: "冲突提交",
  legacy: "历史版本",
};

const TYPE_LABELS = {
  summary: "概述",
  responsibility: "职责",
  skill: "要求",
  team: "团队",
  custom: "补充",
};

const CONFLICT_LABELS = {
  stale_save: "并发保存",
  locked_clause: "锁定冲突",
  manual_clause: "人工措辞",
  merge_choice: "合并差异",
};

const $ = (id) => document.getElementById(id);

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatDate(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

async function api(path, options = {}) {
  const config = { ...options };
  config.headers = { "Content-Type": "application/json", ...(options.headers || {}) };
  if (config.body && typeof config.body !== "string") {
    config.body = JSON.stringify(config.body);
  }
  const response = await fetch(path, config);
  let data = {};
  try {
    data = await response.json();
  } catch {
    data = {};
  }
  if (!response.ok) {
    const error = new Error(data.error || `请求失败（${response.status}）`);
    error.status = response.status;
    error.data = data;
    throw error;
  }
  return data;
}

function showToast(message, tone = "") {
  const toast = document.createElement("div");
  toast.className = `toast ${tone}`.trim();
  toast.textContent = message;
  $("toastRegion").append(toast);
  window.setTimeout(() => toast.remove(), 4800);
}

function setBusy(button, busy, busyLabel = "处理中…") {
  if (!button) return;
  if (busy) {
    button.dataset.originalLabel = button.textContent;
    button.textContent = busyLabel;
    button.disabled = true;
  } else {
    button.textContent = button.dataset.originalLabel || button.textContent;
    button.disabled = false;
  }
}

function currentVersion() {
  if (!state.job) return null;
  return state.job.versions.find((version) => version.id === state.selectedVersionId) || null;
}

function versionById(id) {
  return state.job?.versions.find((version) => version.id === id) || null;
}

function sectionById(version, id) {
  return version?.sections.find((section) => section.id === id) || null;
}

function originLabel(origin) {
  return ORIGIN_LABELS[origin] || origin || "草稿";
}

function originClass(origin) {
  return ["conflict", "merged", "aligned", "localized"].includes(origin) ? origin : "";
}

function typeLabel(type) {
  return TYPE_LABELS[type] || "条款";
}

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindEvents();
  try {
    const data = await api("/api/jobs");
    const jobs = data.jobs || [];
    if (!jobs.length) {
      renderNoJob();
      return;
    }
    state.job = jobs[0];
    state.selectedVersionId = state.job.versions?.[0]?.id || null;
    renderInputs();
    renderAll();
  } catch (error) {
    console.error(error);
    showToast(error.message, "error");
    $("editor").innerHTML = `<div class="loading">无法载入工作台：${escapeHTML(error.message)}</div>`;
    $("editor").classList.remove("hidden");
  }
}

function renderNoJob() {
  $("emptyState").classList.remove("hidden");
  $("editor").classList.add("hidden");
  renderVersionList();
}

function bindEvents() {
  $("addResponsibility").addEventListener("click", () => {
    addInputRow($("responsibilityList"), "", "描述一项具体职责与预期结果");
  });
  $("addSkill").addEventListener("click", () => {
    addInputRow($("skillList"), "", "描述可验证的技能、年限或场景");
  });
  $("generateButton").addEventListener("click", generateDraft);
  $("saveButton").addEventListener("click", saveVersion);
  $("saveAsButton").addEventListener("click", saveAsVersion);
  $("alignButton").addEventListener("click", alignVersion);
  $("localizeButton").addEventListener("click", localizeVersion);
  $("addSectionButton").addEventListener("click", addSection);
  $("compareButton").addEventListener("click", () => openCompare());
  $("runCompare").addEventListener("click", runCompare);
  $("swapVersions").addEventListener("click", swapCompareVersions);
  $("mergeButton").addEventListener("click", mergeVersions);
  $("compareLeft").addEventListener("change", runCompare);
  $("compareRight").addEventListener("change", runCompare);
  $("versionName").addEventListener("input", markDirty);

  $("versionList").addEventListener("click", (event) => {
    const item = event.target.closest("[data-version-id]");
    if (!item) return;
    selectVersion(item.dataset.versionId);
  });

  $("sectionList").addEventListener("input", (event) => {
    if (event.target.matches("textarea")) autoSize(event.target);
    markDirty();
  });
  $("sectionList").addEventListener("change", (event) => {
    if (event.target.matches(".lock-toggle input")) {
      event.target.closest(".clause-card")?.classList.toggle("locked", event.target.checked);
      markDirty();
    }
  });
  $("sectionList").addEventListener("click", (event) => {
    const quality = event.target.closest("[data-quality-id]");
    if (quality) focusQuality(quality.dataset.qualityId);
  });
  $("qualityList").addEventListener("click", (event) => {
    const jump = event.target.closest("[data-jump-section]");
    if (jump) focusSection(jump.dataset.jumpSection);
  });
  $("conflictList").addEventListener("click", (event) => {
    const compare = event.target.closest("[data-compare-left]");
    if (compare) {
      openCompare(compare.dataset.compareLeft, compare.dataset.compareRight);
      return;
    }
    const jump = event.target.closest("[data-jump-section]");
    if (jump) focusSection(jump.dataset.jumpSection);
  });

  document.querySelectorAll("[data-close-modal]").forEach((button) => {
    button.addEventListener("click", closeCompare);
  });
  $("compareModal").addEventListener("click", (event) => {
    if (event.target === $("compareModal")) closeCompare();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closeCompare();
  });
}

function markDirty() {
  state.dirty = true;
  $("saveState").textContent = "有未保存修改";
  $("saveState").style.color = "var(--amber)";
}

function markClean() {
  state.dirty = false;
  $("saveState").textContent = "所有修改已保存";
  $("saveState").style.color = "";
}

function renderInputs() {
  if (!state.job) return;
  $("jobTitle").value = state.job.title || "";
  $("teamBackground").value = state.job.teamBackground || "";
  renderInputList($("responsibilityList"), state.job.responsibilities || [], "描述一项具体职责与预期结果");
  renderInputList($("skillList"), state.job.skills || [], "描述可验证的技能、年限或场景");
}

function renderInputList(container, values, placeholder) {
  container.innerHTML = "";
  values.forEach((value) => addInputRow(container, value, placeholder));
  if (!values.length) addInputRow(container, "", placeholder);
}

function addInputRow(container, value, placeholder) {
  const row = document.createElement("div");
  row.className = "input-row";
  row.innerHTML = `
    <textarea rows="2" placeholder="${escapeHTML(placeholder)}">${escapeHTML(value)}</textarea>
    <button class="remove-input" type="button" title="删除" aria-label="删除">×</button>
  `;
  row.querySelector("button").addEventListener("click", () => {
    row.remove();
    if (!container.children.length) addInputRow(container, "", placeholder);
  });
  row.querySelector("textarea").addEventListener("input", (event) => autoSize(event.target));
  container.append(row);
  autoSize(row.querySelector("textarea"));
}

function collectInput() {
  return {
    title: $("jobTitle").value.trim(),
    teamBackground: $("teamBackground").value.trim(),
    responsibilities: [...$("responsibilityList").querySelectorAll("textarea")]
      .map((input) => input.value.trim())
      .filter(Boolean),
    skills: [...$("skillList").querySelectorAll("textarea")]
      .map((input) => input.value.trim())
      .filter(Boolean),
  };
}

function autoSize(textarea) {
  if (!textarea) return;
  textarea.style.height = "auto";
  textarea.style.height = `${Math.max(textarea.scrollHeight, textarea.classList.contains("section-text-input") ? 58 : 34)}px`;
}

function autoSizeAll() {
  document.querySelectorAll(".section-text-input, .input-row textarea").forEach(autoSize);
}

function renderAll() {
  renderVersionList();
  renderEditor();
  renderInsights();
}

function refreshJob(job, selectedId = state.selectedVersionId) {
  state.job = job;
  if (selectedId && versionById(selectedId)) state.selectedVersionId = selectedId;
  else state.selectedVersionId = job.versions?.[0]?.id || null;
  renderVersionList();
  renderEditor();
  renderInsights();
}

function selectVersion(versionId) {
  if (versionId === state.selectedVersionId) return;
  if (state.dirty && !window.confirm("当前修改尚未保存，确定切换版本吗？")) return;
  state.selectedVersionId = versionId;
  state.dirty = false;
  renderAll();
}

function renderVersionList() {
  const list = $("versionList");
  const versions = state.job?.versions || [];
  $("versionCount").textContent = String(versions.length);
  list.innerHTML = versions.map((version) => {
    const active = version.id === state.selectedVersionId ? " active" : "";
    const conflicted = version.conflicts?.length ? " conflicted" : "";
    const conflictDot = version.conflicts?.length
      ? `<span class="conflict-dot" title="${version.conflicts.length} 个冲突"></span>`
      : "";
    return `
      <button class="version-item${active}${conflicted}" type="button" data-version-id="${escapeHTML(version.id)}">
        <span class="version-item-title">
          <span>${escapeHTML(version.name)}</span>
          ${conflictDot}
        </span>
        <span class="version-item-meta">
          <span class="origin-tag ${originClass(version.origin)}">${escapeHTML(originLabel(version.origin))}</span>
          <span>${escapeHTML(version.locale)}</span>
          <span>r${version.revision}</span>
          <span>${escapeHTML(formatDate(version.createdAt))}</span>
        </span>
      </button>
    `;
  }).join("");
}

function renderEditor() {
  const version = currentVersion();
  if (!version) {
    $("editor").classList.add("hidden");
    $("emptyState").classList.remove("hidden");
    return;
  }
  $("emptyState").classList.add("hidden");
  $("editor").classList.remove("hidden");
  $("versionName").value = version.name;

  const basedOn = version.basedOn ? versionById(version.basedOn) : null;
  $("versionMeta").innerHTML = `
    <span class="origin-tag ${originClass(version.origin)}">${escapeHTML(originLabel(version.origin))}</span>
    <span class="meta-tag">${escapeHTML(version.locale)}</span>
    <span class="meta-tag">修订 ${version.revision}</span>
    <span>${escapeHTML(formatDate(version.updatedAt || version.createdAt))}</span>
    ${basedOn ? `<span>基于「${escapeHTML(basedOn.name)}」</span>` : ""}
    ${version.conflicts?.length ? `<span class="meta-tag" style="color:var(--rust)">${version.conflicts.length} 个冲突</span>` : ""}
  `;

  const broadCount = (version.quality || []).filter((flag) => flag.kind === "broad").length;
  const duplicateCount = (version.quality || []).filter((flag) => flag.kind === "duplicate").length;
  $("qualityStrip").innerHTML = broadCount || duplicateCount
    ? `<span class="strip-item"><b>${broadCount}</b> 条可能过于宽泛</span>
       <span class="strip-item"><b>${duplicateCount}</b> 组可能重复</span>`
    : "";

  const flagsBySection = new Map();
  (version.quality || []).forEach((flag) => {
    flag.sectionIds.forEach((id) => {
      if (!flagsBySection.has(id)) flagsBySection.set(id, []);
      flagsBySection.get(id).push(flag);
    });
  });

  $("sectionList").innerHTML = version.sections.map((section) => {
    const tags = (flagsBySection.get(section.id) || []).map((flag) => `
      <button class="quality-tag ${flag.kind}" type="button" data-quality-id="${escapeHTML(flag.id)}"
        title="${escapeHTML(flag.suggestion)}">${flag.kind === "broad" ? "宽泛" : "重复"}</button>
    `).join("");
    const sourceClass = section.locked
      ? "locked"
      : section.source.kind === "manual"
        ? "manual"
        : ["merge", "alignment", "localization"].includes(section.source.kind) ? "merge" : "";
    const provenance = (section.provenance || []).map((entry) => `
      <li>
        ${escapeHTML(entry.label)}
        <small>${escapeHTML(entry.versionName || "")} ${escapeHTML(formatDate(entry.at))}</small>
      </li>
    `).join("");
    return `
      <article class="clause-card${section.locked ? " locked" : ""}" data-section-id="${escapeHTML(section.id)}" data-type="${escapeHTML(section.type)}">
        <div class="clause-top">
          <span class="section-type ${escapeHTML(section.type)}">${typeLabel(section.type)}</span>
          <div class="clause-tools">
            ${section.locked ? `<span class="lock-chip">已锁定</span>` : ""}
            <label class="lock-toggle">
              <input type="checkbox" ${section.locked ? "checked" : ""}>
              锁定措辞
            </label>
          </div>
        </div>
        <input class="section-heading-input" value="${escapeHTML(section.heading)}" aria-label="条款标题">
        <textarea class="section-text-input" aria-label="条款内容">${escapeHTML(section.text)}</textarea>
        <div class="clause-footer">
          <div class="source-line">
            <span class="source-badge ${sourceClass}">${escapeHTML(section.source.label || KIND_LABELS[section.source.kind] || "来源未知")}</span>
            <details class="provenance">
              <summary>${section.provenance?.length || 0} 条来源</summary>
              <div class="provenance-panel"><ol>${provenance || "<li>无来源记录</li>"}</ol></div>
            </details>
          </div>
          <div class="quality-tags">${tags}</div>
        </div>
      </article>
    `;
  }).join("");
  autoSizeAll();
  if (state.dirty) markDirty();
  else markClean();
}

function renderInsights() {
  const version = currentVersion();
  const quality = version?.quality || [];
  const conflicts = version?.conflicts || [];
  $("qualityCount").textContent = String(quality.length);
  $("conflictCount").textContent = String(conflicts.length);

  $("qualityList").innerHTML = quality.map((flag) => `
    <article class="flag-card ${flag.kind}">
      <div class="flag-card-head">
        <span class="flag-icon">${flag.kind === "broad" ? "!" : "≡"}</span>
        <span class="flag-message">${escapeHTML(flag.message)}</span>
      </div>
      <p class="flag-suggestion">${escapeHTML(flag.suggestion)}</p>
      <div class="flag-sections">
        ${flag.sectionIds.map((id) => `
          <button class="section-jump" type="button" data-jump-section="${escapeHTML(id)}">
            ${escapeHTML(sectionShortLabel(version, id))}
          </button>
        `).join("")}
      </div>
    </article>
  `).join("");

  $("conflictList").innerHTML = conflicts.map((conflict) => {
    const canCompare = conflict.left?.versionId && conflict.right?.versionId;
    return `
      <article class="conflict-card">
        <div class="conflict-card-head">
          <span class="conflict-kind">${escapeHTML(CONFLICT_LABELS[conflict.kind] || "版本差异")}</span>
          ${conflict.left?.locked || conflict.right?.locked ? `<span class="lock-chip">锁定</span>` : ""}
        </div>
        <p class="conflict-message">${escapeHTML(conflict.message)}</p>
        <p class="conflict-hint">${escapeHTML(conflict.resolutionHint || "")}</p>
        <div class="conflict-actions">
          ${canCompare ? `<button class="mini-button" type="button"
            data-compare-left="${escapeHTML(conflict.left.versionId)}"
            data-compare-right="${escapeHTML(conflict.right.versionId)}">查看两份草稿</button>` : ""}
          ${conflict.sectionId ? `<button class="mini-button" type="button" data-jump-section="${escapeHTML(conflict.sectionId)}">定位条款</button>` : ""}
        </div>
      </article>
    `;
  }).join("");
}

function sectionShortLabel(version, sectionId) {
  const section = sectionById(version, sectionId);
  if (!section) return "未知条款";
  const sameType = version.sections.filter((item) => item.type === section.type);
  const index = sameType.findIndex((item) => item.id === sectionId) + 1;
  return `${typeLabel(section.type)} ${index}`;
}

function focusSection(sectionId) {
  const card = document.querySelector(`.clause-card[data-section-id="${CSS.escape(sectionId)}"]`);
  if (!card) return;
  card.scrollIntoView({ behavior: "smooth", block: "center" });
  card.classList.remove("flash");
  void card.offsetWidth;
  card.classList.add("flash");
  card.querySelector(".section-text-input")?.focus({ preventScroll: true });
}

function focusQuality(flagId) {
  const card = $("qualityList").querySelector(`[data-quality-id="${CSS.escape(flagId)}"]`);
  if (card) card.closest(".flag-card")?.scrollIntoView({ behavior: "smooth", block: "center" });
}

function collectSections() {
  const version = currentVersion();
  return [...document.querySelectorAll(".clause-card")].map((card) => {
    const id = card.dataset.sectionId;
    const existing = sectionById(version, id);
    return {
      id,
      type: card.dataset.type || existing?.type || "custom",
      heading: card.querySelector(".section-heading-input").value.trim(),
      text: card.querySelector(".section-text-input").value.trim(),
      locked: card.querySelector(".lock-toggle input").checked,
    };
  });
}

function addSection() {
  const version = currentVersion();
  if (!version) return;
  if (!version.sections) version.sections = [];
  version.sections.push({
    id: `custom-${Date.now()}`,
    type: "custom",
    heading: "补充说明",
    text: "",
    locked: false,
    source: { kind: "manual", label: "人工新增" },
    provenance: [],
  });
  renderEditor();
  markDirty();
  const cards = document.querySelectorAll(".clause-card");
  const last = cards[cards.length - 1];
  last?.scrollIntoView({ behavior: "smooth", block: "center" });
  last?.querySelector(".section-text-input")?.focus();
}

async function generateDraft() {
  if (state.busy || !state.job) return;
  const input = collectInput();
  if (!input.title || !input.responsibilities.length || !input.skills.length) {
    showToast("请填写岗位名称，并至少填写一条职责和一条技能要求。", "warning");
    return;
  }
  state.busy = true;
  const button = $("generateButton");
  setBusy(button, true, "本地生成中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/generate`, {
      method: "POST",
      body: input,
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    renderInputs();
    renderAll();
    showToast("新草稿已生成，并完成宽泛与重复检查。");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = false;
    setBusy(button, false);
  }
}

async function saveVersion() {
  if (state.busy) return;
  const version = currentVersion();
  if (!version) return;
  state.busy = true;
  const button = $("saveButton");
  setBusy(button, true, "保存中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/versions/${encodeURIComponent(version.id)}`, {
      method: "PUT",
      body: {
        name: $("versionName").value.trim() || version.name,
        expectedRevision: version.revision,
        sections: collectSections(),
      },
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    renderAll();
    markClean();
    showToast(`已保存为修订 ${data.version.revision}。`);
  } catch (error) {
    if (error.status === 409 && error.data?.job) {
      refreshJob(error.data.job, state.selectedVersionId);
      state.dirty = false;
      showToast(error.data.error || "版本冲突，两份草稿均已保留。", "warning");
      const conflict = error.data.conflict;
      if (conflict?.left?.versionId && conflict?.right?.versionId) {
        await openCompare(conflict.left.versionId, conflict.right.versionId);
      }
    } else {
      showToast(error.message, "error");
    }
  } finally {
    state.busy = false;
    setBusy(button, false);
  }
}

async function saveAsVersion() {
  if (state.busy) return;
  const version = currentVersion();
  if (!version) return;
  const name = window.prompt("新版本名称", `${version.name} · 副本`);
  if (name === null) return;
  state.busy = true;
  const button = $("saveAsButton");
  setBusy(button, true, "保存中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/versions`, {
      method: "POST",
      body: {
        sourceVersionId: version.id,
        name: name.trim() || `${version.name} · 副本`,
        sections: collectSections(),
      },
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    renderAll();
    markClean();
    showToast("已另存为新版本，原版本保持不动。");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = false;
    setBusy(button, false);
  }
}

async function alignVersion() {
  if (state.busy) return;
  const version = currentVersion();
  if (!version) return;
  const input = collectInput();
  if (!input.title || !input.responsibilities.length || !input.skills.length) {
    showToast("请先补齐岗位名称、职责和技能要求。", "warning");
    return;
  }
  state.busy = true;
  const button = $("alignButton");
  setBusy(button, true, "对齐中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/versions/${encodeURIComponent(version.id)}/align`, {
      method: "POST",
      body: input,
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    renderInputs();
    renderAll();
    markClean();
    const conflicts = data.version.conflicts?.length || 0;
    showToast(conflicts
      ? `已生成对齐版本；${conflicts} 处人工或锁定措辞仅提示冲突，未被覆盖。`
      : "已按最新职责和技能生成对齐版本。", conflicts ? "warning" : "");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = false;
    setBusy(button, false);
  }
}

async function localizeVersion() {
  if (state.busy) return;
  const version = currentVersion();
  if (!version) return;
  if (version.locale === "en-US") {
    showToast("当前已是本地化版本。", "warning");
    return;
  }
  state.busy = true;
  const button = $("localizeButton");
  setBusy(button, true, "本地化中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/versions/${encodeURIComponent(version.id)}/localize`, {
      method: "POST",
      body: { locale: "en-US" },
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    renderAll();
    markClean();
    const conflicts = data.version.conflicts?.length || 0;
    showToast(conflicts
      ? `本地化版本已生成；${conflicts} 个锁定条款保持原文并标注冲突。`
      : "本地化版本已生成，条款来源已保留。", conflicts ? "warning" : "");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = false;
    setBusy(button, false);
  }
}

async function openCompare(leftId, rightId) {
  const versions = state.job?.versions || [];
  if (versions.length < 2) {
    showToast("至少需要两个版本才能比较。", "warning");
    return;
  }
  let left = leftId || state.selectedVersionId || versions[0].id;
  let right = rightId || versions.find((version) => version.id !== left)?.id;
  if (!right) right = versions.find((version) => version.id !== left)?.id;
  if (left === right) left = versions.find((version) => version.id !== right)?.id || left;

  const options = versions.map((version) => `
    <option value="${escapeHTML(version.id)}">${escapeHTML(version.name)} · r${version.revision}</option>
  `).join("");
  $("compareLeft").innerHTML = options;
  $("compareRight").innerHTML = options;
  $("compareLeft").value = left;
  $("compareRight").value = right;
  $("mergeName").value = "";
  $("mergeName").placeholder = `合并版本 · ${originLabel(versionById(left)?.origin)} + ${originLabel(versionById(right)?.origin)}`;
  $("compareModal").classList.remove("hidden");
  await runCompare();

  const base = versionById(left);
  const incoming = versionById(right);
  if (base && incoming) {
    $("compareLeft").value = left;
    $("compareRight").value = right;
  }
}

function closeCompare() {
  $("compareModal").classList.add("hidden");
  state.comparison = null;
  $("mergeButton").disabled = true;
}

function swapCompareVersions() {
  const left = $("compareLeft").value;
  $("compareLeft").value = $("compareRight").value;
  $("compareRight").value = left;
  runCompare();
}

async function runCompare() {
  const left = $("compareLeft").value;
  const right = $("compareRight").value;
  if (!left || !right) return;
  if (left === right) {
    showToast("请选择两个不同的版本。", "warning");
    return;
  }
  $("compareBody").innerHTML = `<div class="loading">正在计算条款差异…</div>`;
  try {
    const query = new URLSearchParams({ left, right });
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/compare?${query}`);
    state.comparison = data.comparison;
    renderComparison(data.comparison);
  } catch (error) {
    $("compareBody").innerHTML = `<div class="compare-empty">${escapeHTML(error.message)}</div>`;
    $("mergeButton").disabled = true;
  }
}

function renderComparison(comparison) {
  const changedCount = comparison.clauses.filter((clause) => clause.status !== "same").length;
  $("mergeButton").disabled = changedCount === 0;
  $("mergeHint").textContent = changedCount
    ? `${changedCount} 处差异。锁定条款只能保留，不能被自动覆盖。`
    : "两个版本的条款内容一致。";

  if (!comparison.clauses.length) {
    $("compareBody").innerHTML = `<div class="compare-empty">没有可比较的条款。</div>`;
    return;
  }

  $("compareBody").innerHTML = comparison.clauses.map((clause) => {
    const statusLabel = {
      same: "一致",
      changed: "有差异",
      added: "新增",
      removed: "移除",
    }[clause.status] || clause.status;
    const locked = clause.left?.locked || clause.right?.locked;
    return `
      <section class="diff-row" data-diff-section="${escapeHTML(clause.sectionId)}">
        <div class="diff-row-head">
          <h3>${escapeHTML(clause.heading || typeLabel(clause.left?.type || clause.right?.type || "custom"))}</h3>
          <span class="diff-status ${escapeHTML(clause.status)}">${escapeHTML(statusLabel)}</span>
          ${locked ? `<span class="lock-chip">锁定条款</span>` : ""}
          ${clause.conflict ? `<span class="resolution-note">需要确认保留来源</span>` : ""}
        </div>
        <div class="diff-grid">
          ${renderDiffSide(clause.left, clause.leftDiff, "基础版本")}
          ${renderDiffSide(clause.right, clause.rightDiff, "传入版本")}
        </div>
        ${renderResolution(clause)}
      </section>
    `;
  }).join("");
}

function renderDiffSide(section, spans, fallbackLabel) {
  if (!section) {
    return `<div class="diff-side empty">${escapeHTML(fallbackLabel)}无此条款</div>`;
  }
  const side = fallbackLabel === "基础版本" ? "base" : "incoming";
  const diff = (spans || [{ type: "same", text: section.text }]).map((span) => {
    if (span.type === "del") return `<del class="diff-del">${escapeHTML(span.text)}</del>`;
    if (span.type === "add") return `<ins class="diff-add">${escapeHTML(span.text)}</ins>`;
    return escapeHTML(span.text);
  }).join("");
  return `
    <div class="diff-side ${side}">
      <div class="diff-text">${diff}</div>
      <div class="diff-source">
        <span>${escapeHTML(section.source?.label || KIND_LABELS[section.source?.kind] || "来源未知")}</span>
        <span>· ${section.provenance?.length || 0} 条来源</span>
        ${section.locked ? `<span class="lock-chip">已锁定</span>` : ""}
      </div>
    </div>
  `;
}

function renderResolution(clause) {
  if (clause.status !== "changed") return "";
  const leftLocked = Boolean(clause.left?.locked);
  const rightLocked = Boolean(clause.right?.locked);
  const bothLocked = leftLocked && rightLocked;
  let selected = clause.resolution === "incoming" ? "incoming" : "base";
  if (leftLocked) selected = "base";
  if (rightLocked && !leftLocked) selected = "incoming";
  return `
    <div class="resolution-row">
      ${bothLocked ? `<span class="resolution-note">两侧均已锁定，只记录差异，不覆盖任何措辞</span>` : ""}
      <label for="resolution-${escapeHTML(clause.sectionId)}">合并时保留</label>
      <select id="resolution-${escapeHTML(clause.sectionId)}" data-resolution="${escapeHTML(clause.sectionId)}">
        <option value="base" ${selected === "base" ? "selected" : ""} ${rightLocked ? "disabled" : ""}>基础版本</option>
        <option value="incoming" ${selected === "incoming" ? "selected" : ""} ${leftLocked ? "disabled" : ""}>传入版本</option>
      </select>
    </div>
  `;
}

async function mergeVersions() {
  if (!state.comparison || state.busy) return;
  const choices = {};
  document.querySelectorAll("[data-resolution]").forEach((select) => {
    if (!select.disabled) choices[select.dataset.resolution] = select.value;
  });
  const button = $("mergeButton");
  state.busy = true;
  setBusy(button, true, "合并中…");
  try {
    const data = await api(`/api/jobs/${encodeURIComponent(state.job.id)}/merge`, {
      method: "POST",
      body: {
        baseVersionId: $("compareLeft").value,
        incomingVersionId: $("compareRight").value,
        name: $("mergeName").value.trim(),
        choices,
      },
    });
    state.job = data.job;
    state.selectedVersionId = data.version.id;
    state.dirty = false;
    closeCompare();
    renderAll();
    markClean();
    const conflicts = data.version.conflicts?.length || 0;
    showToast(conflicts
      ? `已生成合并版本；${conflicts} 处差异与来源已记录，锁定措辞未被覆盖。`
      : "已生成合并版本，条款来源已保留。", conflicts ? "warning" : "");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    state.busy = false;
    setBusy(button, false);
    $("mergeButton").disabled = false;
  }
}
