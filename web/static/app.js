const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `请求失败 (${res.status})`);
  return data;
}

function esc(text) {
  return String(text ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(el._timer);
  el._timer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function openModal(title, html) {
  $("modalTitle").textContent = title;
  $("modalContent").innerHTML = html;
  $("modal").classList.remove("hidden");
}

let draft = null;

async function loadTasks() {
  const tasks = await api("/api/tasks");
  const sel = $("taskSelect");
  sel.innerHTML = '<option value="">-- 请选择已完成任务 --</option>' +
    tasks.map((t) => {
      const disabled = t.status.toLowerCase() !== "done" ? " disabled" : "";
      return `<option value="${esc(t.id)}"${disabled}>${esc(t.title)}（${esc(t.status)}）</option>`;
    }).join("");
  sel.onchange = () => onTaskChange(sel.value);
}

async function onTaskChange(taskId) {
  $("draftCard").classList.add("hidden");
  $("similarCard").classList.add("hidden");
  $("taskMeta").textContent = "";
  if (!taskId) return;
  const task = await api(`/api/tasks/${taskId}`);
  $("taskMeta").textContent = `${task.category} · ${task.summary}`;
  const data = await api("/api/extract", {
    method: "POST",
    body: JSON.stringify({ taskId }),
  });
  draft = {
    id: "",
    name: data.name,
    description: data.description,
    scope: data.scope,
    status: "draft",
    sources: [data.source],
    steps: data.steps,
    fields: data.fields,
    nonReusableSteps: data.nonReusableSteps,
    mergedFrom: [],
    mergeRecords: [],
  };
  renderDraft();
  $("draftCard").classList.remove("hidden");
}

function renderDraft() {
  $("tplName").value = draft.name;
  $("tplScope").value = draft.scope;
  $("tplDesc").value = draft.description;

  const stepRows = draft.steps.map((step, idx) => `
    <tr>
      <td>
        <input type="text" value="${esc(step.name)}" data-kind="step-name" data-idx="${idx}">
        <input type="text" value="${esc(step.detail)}" data-kind="step-detail" data-idx="${idx}">
      </td>
      <td>
        <ul class="checkpoints">
          ${step.checkpoints.map((cp, ci) => `
            <li>
              <input type="text" value="${esc(cp.name)}"
                data-kind="cp-name" data-idx="${idx}" data-cidx="${ci}">
              <button class="mini danger" data-act="del-cp" data-idx="${idx}" data-cidx="${ci}">删检查点</button>
            </li>`).join("")}
        </ul>
        <button class="mini secondary" data-act="add-cp" data-idx="${idx}">加检查点</button>
      </td>
      <td><button class="mini danger" data-act="del-step" data-idx="${idx}">删除步骤</button></td>
    </tr>`).join("");
  $("stepsTable").querySelector("tbody").innerHTML = stepRows;

  const fieldRows = draft.fields.map((field, idx) => `
    <tr>
      <td><input type="text" value="${esc(field.key)}" data-kind="field-key" data-idx="${idx}"></td>
      <td><input type="text" value="${esc(field.label)}" data-kind="field-label" data-idx="${idx}"></td>
      <td><input type="checkbox" ${field.required ? "checked" : ""} data-kind="field-required" data-idx="${idx}"></td>
      <td><input type="checkbox" ${field.sensitive ? "checked" : ""} data-kind="field-sensitive" data-idx="${idx}"></td>
      <td><button class="mini danger" data-act="del-field" data-idx="${idx}">删除</button></td>
    </tr>`).join("");
  $("fieldsTable").querySelector("tbody").innerHTML = fieldRows;

  $("nonReusableList").innerHTML = draft.nonReusableSteps.map((n) =>
    `<li><strong>${esc(n.name)}</strong>（来源：${esc(n.taskTitle)}）— ${esc(n.reason)}</li>`
  ).join("") || "<li class='muted'>无</li>";

  $("sourceBox").innerHTML = draft.sources.map((src) => `
    <div class="similar-item">
      <div><strong>来源任务：</strong>${esc(src.taskTitle)} <span class="muted">(${esc(src.taskId)})</span></div>
      <div style="margin-top:6px"><strong>字段映射：</strong></div>
      <div>${src.fieldMapping.map((m) =>
        `<span class="src-tag">${esc(m.templateFieldLabel)} → ${esc(m.taskFieldLabel)}</span>`).join("")}</div>
    </div>`).join("");
}

function bindDraftEdits() {
  $("tplName").oninput = (e) => { draft.name = e.target.value; };
  $("tplScope").oninput = (e) => { draft.scope = e.target.value; };
  $("tplDesc").oninput = (e) => { draft.description = e.target.value; };

  $("stepsTable").onclick = (e) => {
    const btn = e.target.closest("button");
    if (!btn) return;
    const idx = Number(btn.dataset.idx);
    const step = draft.steps[idx];
    if (btn.dataset.act === "del-step") {
      draft.steps.splice(idx, 1);
    } else if (btn.dataset.act === "add-cp") {
      step.checkpoints.push({ id: `cp-new-${Date.now()}`, name: "新检查点", detail: "" });
    } else if (btn.dataset.act === "del-cp") {
      step.checkpoints.splice(Number(btn.dataset.cidx), 1);
    }
    renderDraft();
  };

  $("stepsTable").oninput = (e) => {
    const el = e.target;
    const idx = Number(el.dataset.idx);
    if (el.dataset.kind === "step-name") draft.steps[idx].name = el.value;
    if (el.dataset.kind === "step-detail") draft.steps[idx].detail = el.value;
    if (el.dataset.kind === "cp-name") {
      draft.steps[idx].checkpoints[Number(el.dataset.cidx)].name = el.value;
    }
  };

  $("fieldsTable").onclick = (e) => {
    const btn = e.target.closest("button");
    if (btn?.dataset.act === "del-field") {
      draft.fields.splice(Number(btn.dataset.idx), 1);
      renderDraft();
    }
  };

  $("fieldsTable").oninput = (e) => {
    const el = e.target;
    const idx = Number(el.dataset.idx);
    const field = draft.fields[idx];
    if (el.dataset.kind === "field-key") field.key = el.value;
    if (el.dataset.kind === "field-label") field.label = el.value;
    if (el.dataset.kind === "field-required") field.required = el.checked;
    if (el.dataset.kind === "field-sensitive") field.sensitive = el.checked;
  };
}

async function checkSimilar() {
  const list = await api(`/api/templates/${encodeURIComponent(draft.id || "new")}/similar`, {
    method: "POST",
    body: JSON.stringify({ draft }),
  });
  const card = $("similarCard");
  card.classList.remove("hidden");
  if (!list.length) {
    $("similarList").innerHTML = "<p class='muted'>未发现相似模板，可直接保存。</p>";
    return;
  }
  $("similarList").innerHTML = list.map((item) => `
    <div class="similar-item">
      <div class="head">
        <strong>${esc(item.template.name)}</strong>
        <span class="muted">相似度 ${(item.score * 100).toFixed(0)}%</span>
      </div>
      <table class="grid">
        <thead><tr><th>步骤</th><th>差异类型</th></tr></thead>
        <tbody>
          ${item.stepDiffs.map((d) => `
            <tr>
              <td>${esc(d.name)}</td>
              <td class="diff-${d.kind}">${diffLabel(d.kind)}</td>
            </tr>`).join("")}
        </tbody>
      </table>
      <div class="actions">
        <button class="primary mini" data-act="merge-similar" data-id="${esc(item.template.id)}">
          保存并与此模板合并
        </button>
      </div>
    </div>`).join("");
  card.dataset.similar = JSON.stringify(list.map((i) => i.template.id));
}

function diffLabel(kind) {
  return { common: "共有", changed: "检查点有差异", only_a: "仅当前草稿有", only_b: "仅相似模板有" }[kind] || kind;
}

async function saveDraft() {
  if (!draft.name.trim()) return toast("模板名称不能为空");
  const id = draft.id || `tpl-new-${Date.now()}`;
  const payload = { ...draft, id };
  try {
    const saved = await api(`/api/templates/${id}`, { method: "PUT", body: JSON.stringify(payload) });
    draft.id = saved.id;
    toast("模板已保存");
    await loadTemplates();
  } catch (err) {
    toast(err.message);
  }
}

async function mergeFromSimilar(templateBId) {
  if (!draft.id) await saveDraft();
  if (!draft.id) return;
  const merged = await api("/api/merge", {
    method: "POST",
    body: JSON.stringify({ templateAId: draft.id, templateBId }),
  });
  toast("合并完成，来源任务与差异步骤已保留");
  $("similarCard").classList.add("hidden");
  await loadTemplates();
  showTemplateDetail(merged.id);
}

async function loadTemplates() {
  const templates = await api("/api/templates");
  $("templatesTable").querySelector("tbody").innerHTML = templates.map((t) => `
    <tr>
      <td><a href="#" data-act="view" data-id="${esc(t.id)}">${esc(t.name)}</a></td>
      <td>${esc(t.scope)}</td>
      <td><span class="badge ${esc(t.status)}">${statusLabel(t.status)}</span></td>
      <td>${t.sources.map((s) => `<span class="src-tag">${esc(s.taskTitle)}</span>`).join("")}</td>
      <td>
        <button class="mini secondary" data-act="view" data-id="${esc(t.id)}">查看</button>
        ${t.mergedFrom.length === 2
          ? `<button class="mini primary" data-act="split" data-id="${esc(t.id)}">拆分</button>` : ""}
      </td>
    </tr>`).join("");
}

function statusLabel(status) {
  return { draft: "草稿", saved: "已保存", merged: "已被合并", archived: "已归档" }[status] || status;
}

async function showTemplateDetail(id) {
  const t = await api(`/api/templates/${id}`);
  const sources = t.sources.map((s) => `
    <div class="similar-item">
      <strong>${esc(s.taskTitle)}</strong> <span class="muted">(${esc(s.taskId)})</span>
      <div style="margin-top:6px">
        ${s.fieldMapping.map((m) =>
          `<span class="src-tag">${esc(m.templateFieldLabel)} → ${esc(m.taskFieldLabel)}</span>`).join("")}
      </div>
    </div>`).join("");
  const steps = t.steps.map((s) => `
    <tr>
      <td>${esc(s.name)}</td>
      <td class="diff-${esc(s.diffKind || "common")}">${diffLabel(s.diffKind || "common")}</td>
      <td>
        <ul class="checkpoints">${s.checkpoints.map((cp) => `<li>${esc(cp.name)}</li>`).join("")}</ul>
      </td>
      <td>${(s.sourceTaskIds || []).map((id2) => `<span class="src-tag">${esc(id2)}</span>`).join("")}</td>
    </tr>`).join("");
  const nonReusable = t.nonReusableSteps.map((n) =>
    `<li><strong>${esc(n.name)}</strong>（${esc(n.taskTitle)}）— ${esc(n.reason)}</li>`).join("");
  const mergeInfo = t.mergeRecords.length ? `
    <h3>合并记录与差异步骤</h3>
    ${t.mergeRecords.map((r) => `
      <div class="similar-item">
        <strong>${esc(r.templateName)}</strong>
        <div class="muted">${esc(r.mergedAt)}</div>
        <div>${r.diffSteps.map((d) => `<span class="src-tag">${esc(d)}</span>`).join("")}</div>
      </div>`).join("")}` : "";
  openModal(t.name, `
    <p class="muted">适用范围：${esc(t.scope)} · 状态：${statusLabel(t.status)}</p>
    <p>${esc(t.description)}</p>
    <h3>来源任务与字段映射</h3>${sources}
    <h3>步骤（含差异标记与检查点）</h3>
    <table class="grid">
      <thead><tr><th>步骤</th><th>差异</th><th>检查点</th><th>来源任务</th></tr></thead>
      <tbody>${steps}</tbody>
    </table>
    <h3>不可复用步骤</h3>
    <ul class="non-reusable">${nonReusable || "<li class='muted'>无</li>"}</ul>
    ${mergeInfo}
    ${t.mergedFrom.length === 2
      ? `<div class="actions"><button class="primary" data-act="split" data-id="${esc(t.id)}">拆分为原模板</button></div>` : ""}
  `);
}

async function splitTemplate(id) {
  const result = await api(`/api/split/${id}`, { method: "POST" });
  toast("已拆分，两个模板的检查点已恢复");
  $("modal").classList.add("hidden");
  await loadTemplates();
  openModal("拆分结果", `
    <p>已恢复模板：</p>
    <ul>
      <li><strong>${esc(result.restoredA.name)}</strong>（${result.restoredA.steps.length} 个步骤）</li>
      <li><strong>${esc(result.restoredB.name)}</strong>（${result.restoredB.steps.length} 个步骤）</li>
    </ul>
    <p class="muted">合并模板「${esc(result.merged.name)}」已归档，审计记录保留。</p>
  `);
}

function bindGlobalEvents() {
  document.querySelectorAll(".tab").forEach((tab) => {
    tab.onclick = () => {
      document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
      document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
      tab.classList.add("active");
      $(`tab-${tab.dataset.tab}`).classList.add("active");
      if (tab.dataset.tab === "templates") loadTemplates();
    };
  });

  $("checkSimilarBtn").onclick = checkSimilar;
  $("saveDraftBtn").onclick = saveDraft;
  $("modalClose").onclick = () => $("modal").classList.add("hidden");

  $("similarList").onclick = (e) => {
    const btn = e.target.closest("button");
    if (btn?.dataset.act === "merge-similar") mergeFromSimilar(btn.dataset.id);
  };

  $("templatesTable").onclick = (e) => {
    const btn = e.target.closest("[data-act]");
    if (!btn) return;
    e.preventDefault();
    if (btn.dataset.act === "view") showTemplateDetail(btn.dataset.id);
    if (btn.dataset.act === "split") splitTemplate(btn.dataset.id);
  };

  $("modalContent").onclick = (e) => {
    const btn = e.target.closest("[data-act]");
    if (btn?.dataset.act === "split") splitTemplate(btn.dataset.id);
  };
}

bindDraftEdits();
bindGlobalEvents();
loadTasks().catch((err) => toast(err.message));
