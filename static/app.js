// 绩效评价草稿生成器前端（原生 JS）
const state = {
  goals: [],
  achievements: [],
  feedbacks: [],
  draft: null,        // 当前打开的草稿（含全部版本）
  viewVersion: null,  // 正在查看的版本号
};

const $ = (sel) => document.querySelector(sel);

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2200);
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

async function boot() {
  const data = await api("/api/bootstrap");
  state.goals = data.goals || [];
  state.achievements = data.achievements || [];
  state.feedbacks = data.feedbacks || [];
  renderGoalList();
  renderDraftList(data.drafts || []);
}

function renderGoalList() {
  const box = $("#goal-list");
  box.innerHTML = "";
  for (const g of state.goals) {
    const div = document.createElement("div");
    div.className = "goal-block";
    const achs = state.achievements.filter((a) => a.goalId === g.id);
    const fbs = state.feedbacks.filter((f) => f.goalId === g.id);
    div.innerHTML = `
      <label><input type="checkbox" class="goal-check" value="${g.id}" checked>
      <h4 style="display:inline">${esc(g.title)}</h4></label>
      <div style="font-size:12px;color:#777">${esc(g.description)}（${g.periodStart} ~ ${g.periodEnd}）</div>
      ${achs.map((a) => `<label class="sub-item"><input type="checkbox" class="ach-check" value="${a.id}" checked> 成果：${esc(a.title)}（${a.date}）${a.supersededBy ? " ⚠️已被取代" : ""}</label>`).join("")}
      ${fbs.map((f) => `<label class="sub-item"><input type="checkbox" class="fb-check" value="${f.id}" checked> 反馈：${esc(f.author)}：${esc(f.text)}</label>`).join("")}
    `;
    box.appendChild(div);
  }
}

function renderDraftList(drafts) {
  const ul = $("#draft-list");
  ul.innerHTML = "";
  for (const d of drafts) {
    const li = document.createElement("li");
    li.textContent = `${d.employeeName} · ${d.period} · ${d.versions} 个版本`;
    li.onclick = () => openDraft(d.id);
    ul.appendChild(li);
  }
}

function checkedValues(cls) {
  return [...document.querySelectorAll("." + cls + ":checked")].map((el) => el.value);
}

async function generateDraft() {
  const req = {
    employeeName: $("#employee-name").value.trim(),
    period: $("#period").value.trim(),
    goalIds: checkedValues("goal-check"),
    achievementIds: checkedValues("ach-check"),
    feedbackIds: checkedValues("fb-check"),
  };
  try {
    const draft = await api("/api/drafts/generate", { method: "POST", body: JSON.stringify(req) });
    state.draft = draft;
    state.viewVersion = draft.versions.length;
    renderDraft();
    toast("草稿已生成，缺少证据的判断已标红");
  } catch (e) {
    toast("生成失败：" + e.message);
  }
}

async function openDraft(id) {
  state.draft = await api("/api/drafts/" + id);
  state.viewVersion = state.draft.versions.length;
  renderDraft();
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function evidenceLabel(ev) {
  if (ev.kind === "achievement") {
    const a = state.achievements.find((x) => x.id === ev.id);
    return "成果：" + (a ? a.title : ev.id);
  }
  if (ev.kind === "feedback") {
    const f = state.feedbacks.find((x) => x.id === ev.id);
    return "反馈：" + (f ? f.author : ev.id);
  }
  return "实例：" + (ev.note || ev.id);
}

function currentVersion() {
  return state.draft.versions[state.viewVersion - 1];
}

function renderDraft() {
  $("#panel-draft").classList.remove("hidden");
  const d = state.draft;
  $("#draft-meta").textContent = `${d.employeeName} · ${d.period} · 草稿 ${d.id}`;
  const sel = $("#version-select");
  sel.innerHTML = d.versions.map((v) =>
    `<option value="${v.version}" ${v.version === state.viewVersion ? "selected" : ""}>
      v${v.version} · ${new Date(v.savedAt).toLocaleString()} · ${esc(v.note || "")}
    </option>`).join("");
  renderStatements();
  renderExamples();
}

function renderStatements() {
  const box = $("#statement-list");
  box.innerHTML = "";
  const ver = currentVersion();
  ver.statements.forEach((st, idx) => {
    const div = document.createElement("div");
    div.className = "statement" + (st.unsupported ? " unsupported" : "");
    const chips = (st.evidence || []).map((ev) =>
      `<span class="evidence-chip ${ev.stale ? "stale" : ""}" title="${ev.stale ? "过期成果" : ""}">
        ${esc(evidenceLabel(ev))}${ev.stale ? "（已过期）" : ""}
      </span>`).join("");
    div.innerHTML = `
      <textarea rows="2" data-idx="${idx}">${esc(st.text)}</textarea>
      ${st.unsupported ? '<span class="badge warn">缺少证据</span>' : ""}
      ${st.editedBy === "manager" ? '<span class="badge edited">已人工修改</span>' : ""}
      <div>${chips}</div>
      <div class="stmt-actions">
        <button data-act="del" data-idx="${idx}">删除该判断</button>
      </div>
    `;
    box.appendChild(div);
  });
  box.querySelectorAll('button[data-act="del"]').forEach((btn) => {
    btn.onclick = () => {
      currentVersion().statements.splice(Number(btn.dataset.idx), 1);
      renderStatements();
      toast("已删除（保存新版本后生效）");
    };
  });
}

function renderExamples() {
  const box = $("#example-list");
  box.innerHTML = "";
  currentVersion().examples.forEach((ex, idx) => {
    const div = document.createElement("div");
    div.className = "example-item";
    div.innerHTML = `<span>${esc(ex.text)}</span><button data-idx="${idx}">删除</button>`;
    div.querySelector("button").onclick = () => {
      currentVersion().examples.splice(idx, 1);
      renderExamples();
    };
    box.appendChild(div);
  });
}

function collectEditorState() {
  const ver = currentVersion();
  document.querySelectorAll("#statement-list textarea").forEach((ta) => {
    ver.statements[Number(ta.dataset.idx)].text = ta.value;
  });
  return {
    statements: ver.statements,
    examples: ver.examples,
    note: $("#save-note").value.trim(),
  };
}

async function saveVersion() {
  try {
    const body = collectEditorState();
    const draft = await api(`/api/drafts/${state.draft.id}/versions`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    state.draft = draft;
    state.viewVersion = draft.versions.length;
    $("#save-note").value = "";
    renderDraft();
    toast(`已保存为 v${state.viewVersion}，旧版本已保留`);
  } catch (e) {
    toast("保存失败：" + e.message);
  }
}

async function mergeEvidence() {
  try {
    const res = await api(`/api/drafts/${state.draft.id}/merge-evidence`, { method: "POST" });
    state.draft = res.draft;
    state.viewVersion = state.draft.versions.length;
    renderDraft();
    const stale = (res.mergedEvidence || []).filter((e) => e.stale).length;
    toast(`证据已合并去重，标记过期成果 ${stale} 条`);
  } catch (e) {
    toast("合并失败：" + e.message);
  }
}

function addExample() {
  const input = $("#new-example");
  const text = input.value.trim();
  if (!text) return;
  currentVersion().examples.push({ id: "", text, addedAt: "" });
  input.value = "";
  renderExamples();
  toast("实例已添加（保存新版本后生效）");
}

$("#btn-generate").onclick = generateDraft;
$("#btn-save").onclick = saveVersion;
$("#btn-merge").onclick = mergeEvidence;
$("#btn-add-example").onclick = addExample;
$("#version-select").onchange = (e) => {
  state.viewVersion = Number(e.target.value);
  renderDraft();
};

boot();
