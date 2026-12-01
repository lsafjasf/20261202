const state = {
  registry: null,
  statuses: [],
  previewEntries: [],
  editingConfig: null,
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await response.json();
  if (!response.ok) {
    throw new Error(body.error || `HTTP ${response.status}`);
  }
  return body;
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function escapeHTML(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

async function loadStatuses() {
  const body = await api("/api/statuses");
  state.registry = body.registry;
  state.statuses = body.statuses;
  renderStatusBar();
  renderLocalePickers();
  renderEditLocaleOptions();
}

function renderStatusBar() {
  const bar = document.getElementById("status-bar");
  bar.replaceChildren();
  const available = state.statuses.filter((s) => s.available).length;
  const conflicts = state.statuses.filter((s) => s.ruleConflict);
  const missing = state.statuses.filter((s) => !s.available);

  bar.append(
    `默认语言 ${state.registry.defaultLocale} · 支持 ${state.statuses.length} 个区域 · ` +
    `已有版本 ${available} 个 · 缺失 ${missing.length} 个`
  );
  if (conflicts.length) {
    const span = el("span", "badge conflict", `回退规则冲突 ${conflicts.length}`);
    span.style.marginLeft = "8px";
    bar.appendChild(span);
  }
}

function statusOf(locale) {
  return state.statuses.find((s) => s.locale === locale);
}

document.querySelectorAll(".tab").forEach((button) => {
  button.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
    button.classList.add("active");
    document.getElementById(`tab-${button.dataset.tab}`).classList.add("active");
    if (button.dataset.tab === "changes") loadChanges();
  });
});

function renderLocalePickers() {
  const container = document.getElementById("locale-pickers");
  container.replaceChildren();
  for (const status of state.statuses) {
    const label = document.createElement("label");
    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.value = status.locale;
    checkbox.checked = true;
    const text = document.createElement("span");
    text.textContent = status.locale + (status.available ? "" : "（缺失）");
    label.append(checkbox, text);
    container.appendChild(label);
  }
}

document.getElementById("btn-select-all").addEventListener("click", () => {
  document.querySelectorAll("#locale-pickers input").forEach((cb) => {
    cb.checked = true;
  });
});

document.getElementById("btn-preview").addEventListener("click", runPreview);

async function runPreview() {
  const input = document.getElementById("preview-input").value;
  const locales = Array.from(document.querySelectorAll("#locale-pickers input:checked"))
    .map((cb) => cb.value);
  const button = document.getElementById("btn-preview");
  button.disabled = true;
  button.textContent = "生成中…";
  try {
    const body = await api("/api/preview", {
      method: "POST",
      body: JSON.stringify({ input, locales }),
    });
    state.previewEntries = body.entries;
    renderPreviewResults(body.entries);
    renderDiffSelectors(body.entries);
  } catch (err) {
    alert(err.message);
  } finally {
    button.disabled = false;
    button.textContent = "生成各语言预览";
  }
}

function renderPreviewResults(entries) {
  const root = document.getElementById("preview-results");
  root.replaceChildren();
  for (const entry of entries) {
    const resolution = entry.resolution;
    const card = el("div", "result-card");
    const header = el("h3");
    header.appendChild(el("span", null, resolution.requested));

    if (resolution.error) {
      header.appendChild(el("span", "badge error", "不可解析"));
      card.appendChild(header);
      card.appendChild(el("p", "meta", resolution.error));
      root.appendChild(card);
      continue;
    }

    header.appendChild(el(
      "span",
      resolution.directHit ? "badge ok" : "badge fallback",
      resolution.directHit ? "直接命中" : `回退生效：${resolution.effectiveLocale}`
    ));
    if (resolution.conflicts.length) {
      header.appendChild(el("span", "badge conflict", "规则冲突已裁决"));
    }
    card.appendChild(header);

    card.appendChild(renderChain(resolution));
    card.appendChild(el("p", "meta",
      `生效版本 v${entry.config.version} · 日期格式 ${entry.config.regionalFormats.date} · 货币 ${entry.config.regionalFormats.currency}`
    ));

    const promptTitle = el("label", null, "最终 Prompt（整份配置，未混用其他语言规则）");
    card.appendChild(promptTitle);
    card.appendChild(el("pre", null, entry.prompt.full));

    const mock = entry.mock;
    const mockBox = el("div", mock.compliant ? "mock-compliant" : "mock-noncompliant");
    mockBox.appendChild(el("p", "meta",
      `本地 Mock 响应（确定性 ID ${mock.deterministicId}）`
    ));
    mockBox.appendChild(el("pre", null, mock.text));
    const compliance = el(
      "p",
      "meta",
      mock.compliant
        ? "禁止表达检查：通过"
        : "禁止表达检查：命中 " + mock.forbiddenHit.join("、")
    );
    mockBox.appendChild(compliance);
    if (mock.appliedTerms.length) {
      mockBox.appendChild(el("p", "meta", "应用术语：" + mock.appliedTerms.join("；")));
    }
    card.appendChild(mockBox);
    root.appendChild(card);
  }
}

function renderChain(resolution) {
  const box = el("div", "chain");
  box.appendChild(el("strong", null, "回退链："));
  box.appendChild(el("span", "hop", resolution.requested));
  if (!resolution.chain.length) {
    box.appendChild(document.createTextNode("（直接命中，无回退）"));
    return box;
  }
  for (const hop of resolution.chain) {
    const node = el("span", "hop");
    node.textContent = `${hop.reason} → ${hop.to}`;
    if (hop.conflict) node.title = hop.detail;
    box.appendChild(node);
  }
  return box;
}

function renderDiffSelectors(entries) {
  const selectA = document.getElementById("diff-a");
  const selectB = document.getElementById("diff-b");
  selectA.replaceChildren();
  selectB.replaceChildren();

  const usable = entries.filter((e) => e.prompt);
  usable.forEach((entry, index) => {
    const label = entry.resolution.requested +
      (entry.resolution.directHit ? "" : ` → ${entry.resolution.effectiveLocale}`);
    selectA.appendChild(new Option(label, index));
    selectB.appendChild(new Option(label, index));
  });
  if (usable.length > 1) selectB.value = "1";
  updateDiff(usable);
}

function updateDiff(usable) {
  const output = document.getElementById("diff-output");
  output.replaceChildren();
  const list = usable || state.previewEntries.filter((e) => e.prompt);
  const indexA = Number(document.getElementById("diff-a").value || 0);
  const indexB = Number(document.getElementById("diff-b").value || 0);
  const entryA = list[indexA];
  const entryB = list[indexB];
  if (!entryA || !entryB) {
    output.textContent = "至少需要两个可预览的语言。";
    return;
  }
  const rows = lineDiff(entryA.prompt.full, entryB.prompt.full);
  const table = renderDiffTable(rows);
  output.appendChild(table);
}

document.getElementById("diff-a").addEventListener("change", () => updateDiff());
document.getElementById("diff-b").addEventListener("change", () => updateDiff());

function renderEditLocaleOptions() {
  const select = document.getElementById("edit-locale");
  select.replaceChildren();
  for (const status of state.statuses) {
    const option = new Option(
      status.locale + (status.available ? ` v${status.version}` : "（缺失，暂不可编辑）"),
      status.locale
    );
    option.disabled = !status.available;
    select.appendChild(option);
  }
  select.addEventListener("change", () => loadConfigForEdit(select.value), { once: false });
  if (select.value) loadConfigForEdit(select.value);
}

async function loadConfigForEdit(locale) {
  const result = document.getElementById("edit-result");
  result.textContent = "";
  try {
    state.editingConfig = await api(`/api/configs/${encodeURIComponent(locale)}`);
    fillEditForm(state.editingConfig);
  } catch (err) {
    alert(err.message);
  }
}

function fillEditForm(cfg) {
  const status = statusOf(cfg.locale);
  document.getElementById("edit-meta").textContent =
    `${cfg.locale} · 当前版本 v${cfg.version} · 更新于 ${cfg.updatedAt}` +
    (status.ruleConflict ? ` · 注意：${status.conflictDetail}` : "");
  document.getElementById("edit-system").value = cfg.systemPrompt;
  document.getElementById("edit-template").value = cfg.template;
  document.getElementById("edit-forbidden").value = cfg.forbidden.join("\n");
  document.getElementById("edit-notes").value = cfg.notes || "";

  const termsBody = document.querySelector("#edit-terms tbody");
  termsBody.replaceChildren();
  cfg.terminology.forEach((term) => termsBody.appendChild(termRow(term)));

  const formats = document.getElementById("edit-formats");
  formats.replaceChildren();
  for (const [key, value] of Object.entries(cfg.regionalFormats)) {
    const label = document.createElement("label");
    label.textContent = key;
    const input = document.createElement("input");
    input.dataset.formatKey = key;
    input.value = value;
    label.appendChild(input);
    formats.appendChild(label);
  }
}

function termRow(term = { key: "", source: "", target: "" }) {
  const tr = document.createElement("tr");
  for (const field of ["key", "source", "target"]) {
    const td = document.createElement("td");
    const input = document.createElement("input");
    input.dataset.field = field;
    input.value = term[field] || "";
    td.appendChild(input);
    tr.appendChild(td);
  }
  const action = document.createElement("td");
  const removeButton = document.createElement("button");
  removeButton.textContent = "删除";
  removeButton.addEventListener("click", () => tr.remove());
  action.appendChild(removeButton);
  tr.appendChild(action);
  return tr;
}

document.getElementById("btn-add-term").addEventListener("click", () => {
  document.querySelector("#edit-terms tbody").appendChild(termRow());
});

document.getElementById("btn-save").addEventListener("click", saveConfig);

async function saveConfig() {
  const cfg = state.editingConfig;
  if (!cfg) return;
  const terminology = Array.from(document.querySelectorAll("#edit-terms tbody tr"))
    .map((tr) => ({
      key: tr.querySelector('[data-field="key"]').value.trim(),
      source: tr.querySelector('[data-field="source"]').value.trim(),
      target: tr.querySelector('[data-field="target"]').value.trim(),
    }))
    .filter((term) => term.key);

  const regionalFormats = {};
  document.querySelectorAll("#edit-formats input").forEach((input) => {
    regionalFormats[input.dataset.formatKey] = input.value;
  });

  const payload = {
    systemPrompt: document.getElementById("edit-system").value,
    template: document.getElementById("edit-template").value,
    terminology,
    regionalFormats,
    forbidden: document.getElementById("edit-forbidden").value
      .split("\n").map((s) => s.trim()).filter(Boolean),
    notes: document.getElementById("edit-notes").value,
  };

  try {
    const body = await api(`/api/configs/${encodeURIComponent(cfg.locale)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    });
    state.editingConfig = body.config;
    fillEditForm(body.config);
    document.getElementById("edit-result").textContent =
      `已保存为 v${body.change.newVersion}；受影响语言：${body.change.affectedLocales.join("、")}`;
    await loadStatuses();
  } catch (err) {
    alert(err.message);
  }
}

document.getElementById("btn-refresh-changes").addEventListener("click", loadChanges);

async function loadChanges() {
  const records = await api("/api/changes");
  const root = document.getElementById("changes-list");
  root.replaceChildren();
  if (!records.length) {
    root.textContent = "暂无变更记录。";
    return;
  }
  for (const record of [...records].reverse()) {
    const card = el("div", "change-card");
    card.appendChild(el("h3", null,
      `${record.changedLocale} → v${record.newVersion}（${record.changedAt}）`
    ));
    card.appendChild(el("p", "meta", "变更字段：" + record.fields.join("、")));
    const affected = el("div", "affected");
    affected.appendChild(el("strong", null, "受影响语言："));
    record.affectedLocales.forEach((locale) => {
      affected.appendChild(el("span", null, locale));
    });
    card.appendChild(affected);
    root.appendChild(card);
  }
}

loadStatuses().catch((err) => {
  document.getElementById("status-bar").textContent = "加载失败：" + err.message;
});
