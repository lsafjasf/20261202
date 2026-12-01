const DIMENSIONS = ["系统设计", "编码能力", "沟通协作", "问题排查"];
let currentId = null;

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)];

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `请求失败 ${res.status}`);
  return body;
}

function fmtTime(iso) {
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

async function loadList() {
  const list = await api("/api/interviews");
  const ul = $("#interview-list");
  ul.innerHTML = "";
  for (const it of list) {
    const li = document.createElement("li");
    li.className = it.id === currentId ? "active" : "";
    li.innerHTML = `<div>${it.candidate} · ${it.position}
      <span class="badge ${it.reviewed ? "reviewed" : "pending"}">${it.reviewed ? "已审阅" : "待审阅"}</span></div>
      <div class="meta">${it.feedbacks} 份评价${it.hasSummary ? " · 已生成汇总" : ""}</div>`;
    li.onclick = () => { currentId = it.id; render(); };
    ul.appendChild(li);
  }
}

async function render() {
  await loadList();
  const main = $("#main");
  if (!currentId) return;
  const iv = await api(`/api/interviews/${currentId}`);
  main.innerHTML = "";
  main.appendChild($("#tpl-main").content.cloneNode(true));
  $('[data-f="title"]', main).textContent = `${iv.candidate} · ${iv.position}`;
  renderAggregate(iv, main);
  renderSummary(iv, main);
  renderFeedbacks(iv, main);
  renderForm(main);
  bindActions(main);
}

function srcHtml(e) {
  return `<div class="src"><span class="who">${e.interviewer}</span>
    <span class="rubric">标准 ${e.rubricVersion}</span>
    <span class="score">${e.score} 分</span>
    <div>${e.excerpt || "（无评语）"}</div></div>`;
}

function renderDim(container, dims, emptyText) {
  if (!dims || dims.length === 0) {
    container.innerHTML = `<div class="reason">${emptyText}</div>`;
    return;
  }
  container.innerHTML = dims.map(d => `<div class="dim">
    <div class="name">${d.dimension}${d.rubricMixed ? ' <span class="tag supv">标准不一致</span>' : ""}</div>
    <div class="reason">${d.reason}</div>
    ${d.entries.map(srcHtml).join("")}
  </div>`).join("");
}

function renderAggregate(iv, main) {
  const agg = iv.aggregate;
  if (!agg) {
    $('[data-f="strengths"]', main).innerHTML = "尚未生成汇总，点击右上角“重新汇总”。";
    return;
  }
  renderDim($('[data-f="strengths"]', main), agg.strengths, "暂无共同优势");
  renderDim($('[data-f="disagreements"]', main), agg.disagreements, "暂无分歧");
  renderDim($('[data-f="gaps"]', main), agg.gaps, "暂无能力缺口");
  renderDim($('[data-f="unmergeable"]', main), agg.unmergeable, "无版本冲突");
}

function renderSummary(iv, main) {
  const s = iv.summary;
  $('[data-f="conclusion"]', main).value = s ? s.conclusion : "";
  $('[data-f="reviewed"]', main).checked = !!(s && s.reviewed);
  const versions = iv.versions || [];
  $('[data-f="verCount"]', main).textContent = versions.length + (s ? 1 : 0);
  const ul = $('[data-f="versions"]', main);
  const items = [];
  if (s) items.push({ ...s, note: "当前版本" });
  items.push(...[...versions].reverse());
  ul.innerHTML = items.map(v => `<li>
    <div class="meta">v${v.version} · ${v.updatedBy} · ${fmtTime(v.updatedAt)}
      ${v.reviewed ? "· 已审阅" : ""}${v.note ? " · " + v.note : ""}</div>
    <pre>${v.conclusion}</pre></li>`).join("");
}

function renderFeedbacks(iv, main) {
  const ul = $('[data-f="feedbacks"]', main);
  ul.innerHTML = iv.feedbacks.map(f => {
    const scores = Object.entries(f.scores).map(([d, s]) => `<span>${d} <b>${s}</b></span>`).join("");
    const superseded = f.supersededBy
      ? `<span class="tag sup">已被 ${f.supersededBy} 覆盖（原文保留）</span>` : "";
    const role = f.role === "supervisor" ? '<span class="tag supv">主管</span>' : "";
    return `<li class="${f.supersededBy ? "superseded" : ""}">
      <div class="meta">${f.id} · ${f.interviewer}${role} · 标准 ${f.rubricVersion} · ${fmtTime(f.submittedAt)}${superseded}</div>
      <div class="scores-line">${scores}</div>
      <div class="comment">${f.comment || "（无评语）"}</div>
      <div class="actions"><button data-edit="${f.id}">主管修改（保留原文）</button></div>
    </li>`;
  }).join("");
  $$('[data-edit]', ul).forEach(btn => btn.onclick = () => startEdit(iv, btn.dataset.edit, main));
}

function renderForm(main) {
  const box = $('[data-f="fScores"]', main);
  box.innerHTML = DIMENSIONS.map(d =>
    `<label>${d} <input type="number" min="1" max="5" value="3" data-dim="${d}"></label>`).join("");
}

function startEdit(iv, fid, main) {
  const f = iv.feedbacks.find(x => x.id === fid);
  if (!f) return;
  $('[data-f="formTitle"]', main).textContent = `主管修改 ${fid}（原文保留，可回看）`;
  $('[data-f="supersedes"]', main).value = fid;
  $('[data-f="fInterviewer"]', main).value = f.interviewer;
  $('[data-f="fRole"]', main).value = "supervisor";
  $('[data-f="fRubric"]', main).value = f.rubricVersion;
  $('[data-f="fComment"]', main).value = f.comment;
  $$('[data-dim]', main).forEach(inp => { inp.value = f.scores[inp.dataset.dim] ?? 3; });
  $('[data-a="cancel-edit"]', main).classList.remove("hidden");
  $('[data-f="fComment"]', main).focus();
}

function resetForm(main) {
  $('[data-f="formTitle"]', main).textContent = "提交面试评价";
  $('[data-f="supersedes"]', main).value = "";
  $('[data-f="fInterviewer"]', main).value = "";
  $('[data-f="fRole"]', main).value = "interviewer";
  $('[data-f="fComment"]', main).value = "";
  $('[data-a="cancel-edit"]', main).classList.add("hidden");
}

function bindActions(main) {
  $('[data-a="rebuild"]', main).onclick = async () => {
    await api(`/api/interviews/${currentId}/aggregate`, { method: "POST" });
    render();
  };
  $('[data-a="save-summary"]', main).onclick = async () => {
    try {
      await api(`/api/interviews/${currentId}/summary`, {
        method: "PUT",
        body: JSON.stringify({
          conclusion: $('[data-f="conclusion"]', main).value,
          reviewed: $('[data-f="reviewed"]', main).checked,
          updatedBy: $('[data-f="updatedBy"]', main).value,
          note: $('[data-f="note"]', main).value,
        }),
      });
      render();
    } catch (e) { alert(e.message); }
  };
  $('[data-a="submit-feedback"]', main).onclick = async () => {
    const scores = {};
    $$('[data-dim]', main).forEach(inp => { scores[inp.dataset.dim] = Number(inp.value); });
    try {
      await api(`/api/interviews/${currentId}/feedback`, {
        method: "POST",
        body: JSON.stringify({
          interviewer: $('[data-f="fInterviewer"]', main).value,
          role: $('[data-f="fRole"]', main).value,
          rubricVersion: $('[data-f="fRubric"]', main).value,
          scores,
          comment: $('[data-f="fComment"]', main).value,
          supersedes: $('[data-f="supersedes"]', main).value || undefined,
        }),
      });
      render();
    } catch (e) { alert(e.message); }
  };
  $('[data-a="cancel-edit"]', main).onclick = () => resetForm(main);
}

loadList().then(() => {
  if (!currentId) {
    const first = $("#interview-list li");
    if (first) first.click();
  }
});
