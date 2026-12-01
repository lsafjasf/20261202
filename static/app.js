"use strict";

// ---- 全局状态 ----
const state = {
  glossaries: [],
  projects: [],
  current: null, // 当前打开的项目
};

const $ = (id) => document.getElementById(id);

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ("请求失败 " + res.status));
  return data;
}

function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2500);
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

// 高亮文本中出现的词汇（大小写不敏感）。
function highlight(text, words, cls) {
  let html = esc(text);
  for (const w of words) {
    if (!w) continue;
    const re = new RegExp(w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "gi");
    html = html.replace(re, (m) => `<mark class="${cls}">${m}</mark>`);
  }
  return html;
}

// ---- 标签页 ----
document.querySelectorAll("nav .tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll("nav .tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab-page").forEach((p) => p.classList.remove("active"));
    btn.classList.add("active");
    $("tab-" + btn.dataset.tab).classList.add("active");
    if (btn.dataset.tab === "history") loadHistory();
  });
});

// ---- 初始化 ----
async function init() {
  state.glossaries = await api("/api/glossaries");
  state.projects = await api("/api/projects");
  renderGlossarySelects();
  renderProjectList();
  renderGlossaryEditor();
}

function renderGlossarySelects() {
  const opts = state.glossaries.map((g) => `<option value="${g.id}">${esc(g.name)}</option>`);
  $("proj-glossary").innerHTML = opts.join("");
  $("gl-select").innerHTML = opts.join("");
  fillVersions($("proj-version"), currentGlossary());
  const g = currentGlossary();
  fillVersions($("gl-version"), g);
  if (g) $("gl-version").value = String(g.versions[g.versions.length - 1].version);
}

function currentGlossary() {
  return state.glossaries.find((g) => g.id === $("proj-glossary").value) ||
    state.glossaries[0] || null;
}

function fillVersions(sel, g) {
  sel.innerHTML = g
    ? g.versions.map((v) => `<option value="${v.version}">v${v.version}</option>`).join("")
    : "";
}

$("proj-glossary").addEventListener("change", () => {
  fillVersions($("proj-version"), currentGlossary());
});

// ---- 项目 ----
function renderProjectList() {
  $("project-list").innerHTML = state.projects.map((p) => {
    const open = (p.issues || []).filter((i) => !i.resolved).length;
    return `<li data-id="${p.id}">
      <span>${esc(p.name || "(未命名)")}</span>
      <span class="muted">${p.segments.length} 段 · ${open} 个待处理</span>
    </li>`;
  }).join("");
  $("project-list").querySelectorAll("li").forEach((li) => {
    li.addEventListener("click", () => openProject(li.dataset.id));
  });
}

$("btn-create").addEventListener("click", async () => {
  try {
    const p = await api("/api/projects", "POST", {
      name: $("proj-name").value.trim(),
      source: $("proj-source").value,
      translation: $("proj-translation").value,
      glossaryId: $("proj-glossary").value,
      glossaryVersion: Number($("proj-version").value),
    });
    state.projects = await api("/api/projects");
    renderProjectList();
    toast(`分析完成：${p.issues.length} 处未采用指定译法`);
    openProject(p.id);
  } catch (e) { toast(e.message); }
});

async function openProject(id) {
  state.current = await api("/api/projects/" + id);
  renderProject();
}

async function reloadProjects() {
  state.projects = await api("/api/projects");
  renderProjectList();
}

// ---- 项目视图 ----
function renderProject() {
  const p = state.current;
  if (!p) return;
  $("project-view").classList.remove("hidden");
  $("pv-title").textContent = p.name || "(未命名项目)";
  const g = state.glossaries.find((x) => x.id === p.glossaryId);
  fillVersions($("pv-version"), g);
  $("pv-version").value = String(p.glossaryVersion);
  const issues = p.issues || [];
  const open = issues.filter((i) => !i.resolved).length;
  const affected = p.segments.filter((s) => s.affected).length;
  $("pv-summary").textContent =
    `术语表 v${p.glossaryVersion} · ${p.segments.length} 段 · ` +
    `${open} 处待处理 · ${affected} 段受版本切换影响`;

  const bySeg = {};
  for (const is of issues) {
    (bySeg[is.segmentId] = bySeg[is.segmentId] || []).push(is);
  }
  const container = $("segments");
  container.innerHTML = "";
  for (const seg of p.segments) {
    const issues = bySeg[seg.id] || [];
    const div = document.createElement("div");
    div.className = "seg" + (seg.affected ? " affected" : "");
    const srcTerms = issues.map((i) => i.source);
    const badWords = issues.filter((i) => !i.resolved && i.found).map((i) => i.found);
    div.innerHTML = `
      <div class="cols">
        <span class="idx">#${seg.index}</span>
        <div class="col src">${highlight(seg.source, srcTerms, "term")}</div>
        <div class="col tgt">${highlight(seg.translation, badWords, "bad")}
          ${seg.affected ? '<span class="tag">受版本影响</span>' : ""}
        </div>
      </div>
      <div class="issue-list"></div>`;
    const list = div.querySelector(".issue-list");
    for (const is of issues) {
      list.appendChild(renderIssue(is));
    }
    // 手动编辑译文
    const editBtn = document.createElement("button");
    editBtn.className = "secondary";
    editBtn.textContent = "编辑译文";
    editBtn.style.marginTop = "6px";
    editBtn.addEventListener("click", () => editSegment(seg, div));
    div.appendChild(editBtn);
    container.appendChild(div);
  }
}

function renderIssue(is) {
  const el = document.createElement("div");
  el.className = "issue" + (is.resolved ? " resolved" : "");
  const found = is.found ? `，当前译法「${esc(is.found)}」` : "，译稿中缺失该译法";
  el.innerHTML = is.resolved
    ? `✅ 「${esc(is.source)}」已统一为「${esc(is.expected)}」`
    : `⚠️ 「${esc(is.source)}」应译为「${esc(is.expected)}」${found}` +
      `<br><span class="reason">消歧依据：${esc(is.reason)}</span>`;
  if (!is.resolved) {
    const btn = document.createElement("button");
    btn.textContent = "应用替换";
    btn.addEventListener("click", async () => {
      try {
        state.current = await api(
          `/api/projects/${state.current.id}/apply/${is.id}`, "POST");
        renderProject();
        reloadProjects();
        toast("已替换并记录历史");
      } catch (e) { toast(e.message); }
    });
    el.appendChild(btn);
  }
  return el;
}

function editSegment(seg, div) {
  const tgt = div.querySelector(".tgt");
  const ta = document.createElement("textarea");
  ta.rows = 3;
  ta.value = seg.translation;
  const save = document.createElement("button");
  save.textContent = "保存";
  save.addEventListener("click", async () => {
    try {
      state.current = await api(
        `/api/projects/${state.current.id}/segments/${seg.id}`, "PUT",
        { translation: ta.value });
      renderProject();
      reloadProjects();
      toast("已保存并重新分析");
    } catch (e) { toast(e.message); }
  });
  tgt.replaceWith(ta);
  ta.after(save);
}

$("btn-switch-version").addEventListener("click", async () => {
  try {
    state.current = await api(
      `/api/projects/${state.current.id}/version`, "POST",
      { version: Number($("pv-version").value) });
    renderProject();
    const affected = state.current.segments.filter((s) => s.affected).length;
    toast(`已切换到 v${state.current.glossaryVersion}，${affected} 段受影响`);
  } catch (e) { toast(e.message); }
});

$("btn-reanalyze").addEventListener("click", async () => {
  try {
    state.current = await api(`/api/projects/${state.current.id}/reanalyze`, "POST");
    renderProject();
    toast("已重新分析");
  } catch (e) { toast(e.message); }
});

// ---- 修改历史 ----
async function loadHistory() {
  if (!state.current) return;
  $("hist-hint").textContent = `项目：${state.current.name || state.current.id}`;
  const list = await api(`/api/projects/${state.current.id}/history`);
  $("history-list").innerHTML = (list || []).slice().reverse().map((h) => {
    const t = new Date(h.timestamp).toLocaleString();
    let body = esc(h.detail || h.action);
    if (h.before !== undefined && h.before !== "") {
      body += `<br><span class="muted">前：${esc(h.before)}</span>` +
              `<br>后：${esc(h.after)}`;
    }
    return `<li><span>${body}</span><span class="muted">${t}</span></li>`;
  }).join("");
}

// ---- 术语表编辑器 ----
function selectedGlossary() {
  return state.glossaries.find((g) => g.id === $("gl-select").value) || null;
}

function selectedVersion() {
  const g = selectedGlossary();
  if (!g) return null;
  const v = Number($("gl-version").value);
  return g.versions.find((x) => x.version === v) || null;
}

function renderGlossaryEditor() {
  const tbody = $("term-table").querySelector("tbody");
  tbody.innerHTML = "";
  const gv = selectedVersion();
  if (!gv) return;
  for (const term of gv.terms) {
    tbody.appendChild(termRow(term));
  }
}

function termRow(term) {
  const tr = document.createElement("tr");
  tr.dataset.termId = term.id || "";
  const targets = (term.targets || []).map((t) =>
    `<div class="target-row">
       <input class="t-text" value="${esc(t.text)}" placeholder="译法">
       <input class="t-ctx" value="${esc((t.context || []).join(", "))}" placeholder="上下文关键词">
     </div>`).join("");
  tr.innerHTML = `
    <td><input class="t-source" value="${esc(term.source)}"></td>
    <td class="targets">${targets}<button class="secondary t-add-target">+ 译法</button></td>
    <td><input class="t-note" value="${esc(term.note || "")}"></td>
    <td><button class="secondary t-del">删除</button></td>`;
  tr.querySelector(".t-add-target").addEventListener("click", () => {
    const row = document.createElement("div");
    row.className = "target-row";
    row.innerHTML = `<input class="t-text" placeholder="译法">
                     <input class="t-ctx" placeholder="上下文关键词">`;
    tr.querySelector(".targets").insertBefore(row, tr.querySelector(".t-add-target"));
  });
  tr.querySelector(".t-del").addEventListener("click", () => tr.remove());
  return tr;
}

function collectTerms() {
  const terms = [];
  $("term-table").querySelectorAll("tbody tr").forEach((tr) => {
    const source = tr.querySelector(".t-source").value.trim();
    if (!source) return;
    const targets = [];
    tr.querySelectorAll(".target-row").forEach((row) => {
      const text = row.querySelector(".t-text").value.trim();
      if (!text) return;
      const ctx = row.querySelector(".t-ctx").value.split(/[,，]/)
        .map((s) => s.trim()).filter(Boolean);
      targets.push({ text, context: ctx });
    });
    terms.push({
      id: tr.dataset.termId || undefined,
      source,
      targets,
      note: tr.querySelector(".t-note").value.trim(),
    });
  });
  return terms;
}

$("btn-term-add").addEventListener("click", () => {
  $("term-table").querySelector("tbody")
    .appendChild(termRow({ source: "", targets: [{ text: "", context: [] }] }));
});

$("gl-select").addEventListener("change", () => {
  const g = selectedGlossary();
  fillVersions($("gl-version"), g);
  if (g) $("gl-version").value = String(g.versions[g.versions.length - 1].version);
  renderGlossaryEditor();
});
$("gl-version").addEventListener("change", renderGlossaryEditor);

$("btn-gl-create").addEventListener("click", async () => {
  try {
    await api("/api/glossaries", "POST",
      { name: $("gl-new-name").value.trim(), terms: [] });
    state.glossaries = await api("/api/glossaries");
    renderGlossarySelects();
    renderGlossaryEditor();
    toast("术语表已创建");
  } catch (e) { toast(e.message); }
});

$("btn-gl-save").addEventListener("click", async () => {
  const g = selectedGlossary();
  if (!g) return;
  try {
    await api(`/api/glossaries/${g.id}/versions/${$("gl-version").value}/terms`,
      "PUT", { terms: collectTerms() });
    state.glossaries = await api("/api/glossaries");
    renderGlossarySelects();
    toast("已保存到当前版本，相关项目请重新分析");
  } catch (e) { toast(e.message); }
});

$("btn-gl-save-as").addEventListener("click", async () => {
  const g = selectedGlossary();
  if (!g) return;
  try {
    const updated = await api(`/api/glossaries/${g.id}/versions`,
      "POST", { terms: collectTerms() });
    state.glossaries = await api("/api/glossaries");
    renderGlossarySelects();
    $("gl-version").value = String(updated.versions[updated.versions.length - 1].version);
    renderGlossaryEditor();
    toast("已另存为新版本，可在项目中切换");
  } catch (e) { toast(e.message); }
});

init().catch((e) => toast(e.message));
