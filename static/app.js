// 团队决策记录前端：提交讨论 -> mock 提取 -> 编辑 -> 保存 -> 筛选/导出 -> 沿革合并
const $ = (sel) => document.querySelector(sel);

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2500);
}

const STANCE_LABEL = { support: "支持", oppose: "异议", neutral: "中立" };

// ---- 标签页切换 ----
document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    btn.classList.add("active");
    $("#tab-" + btn.dataset.tab).classList.add("active");
    if (btn.dataset.tab === "list") loadList();
    if (btn.dataset.tab === "merged") loadMergedTopics();
  });
});

// ---- 提交讨论 -> 提取 -> 编辑草稿 -> 保存 ----
let draft = null;

$("#btn-extract").addEventListener("click", async () => {
  try {
    draft = await api("/api/extract", {
      method: "POST",
      body: JSON.stringify({
        topic: $("#sub-topic").value,
        title: $("#sub-title").value,
        text: $("#sub-text").value,
      }),
    });
    renderRecordForm($("#draft-form"), draft);
    $("#draft-area").classList.remove("hidden");
    toast("提取完成，请校对后保存");
  } catch (e) {
    toast(e.message);
  }
});

$("#btn-save").addEventListener("click", async () => {
  try {
    collectForm($("#draft-form"), draft);
    await api("/api/records", {
      method: "POST",
      body: JSON.stringify({ record: draft, actor: $("#sub-actor").value }),
    });
    toast("已保存决策记录");
    $("#draft-area").classList.add("hidden");
    $("#sub-text").value = "";
  } catch (e) {
    toast(e.message);
  }
});

// ---- 可编辑记录表单（草稿与详情共用）----
function renderRecordForm(container, rec) {
  container.innerHTML = "";
  const mk = (html) => {
    const d = document.createElement("div");
    d.innerHTML = html;
    return d;
  };
  container.appendChild(mk(`<div class="row">
    <label>主题 <input class="f-topic" value="${esc(rec.topic)}"></label>
    <label>标题 <input class="f-title" value="${esc(rec.title)}"></label>
    <label>决定人 <input class="f-decidedby" value="${esc(rec.decided_by)}"></label>
  </div>
  <label>最终决定 <input class="f-decision" style="width:100%" value="${esc(rec.decision)}"></label>
  <h3>选项</h3><div class="opts"></div>
  <h3>观点（保留提出人）</h3><div class="vps"></div>
  <h3>待跟进动作</h3><div class="acts"></div>`));

  const opts = container.querySelector(".opts");
  const vps = container.querySelector(".vps");
  const acts = container.querySelector(".acts");

  const addOpt = (o = {}) => opts.appendChild(mk(`<div class="opt">
    <input class="o-title" placeholder="选项名" value="${esc(o.title || "")}">
    <input class="o-desc" placeholder="描述" value="${esc(o.description || "")}">
    <button class="small danger" onclick="this.parentNode.remove()">删</button></div>`));
  const addVp = (v = {}) => vps.appendChild(mk(`<div class="vp" data-id="${esc(v.id || "")}">
    <input class="proposer" placeholder="提出人" value="${esc(v.proposer || "")}">
    <select class="stance">
      ${["support", "oppose", "neutral"].map((s) =>
        `<option value="${s}" ${v.stance === s ? "selected" : ""}>${STANCE_LABEL[s]}</option>`).join("")}
    </select>
    <input class="v-content" placeholder="观点内容" value="${esc(v.content || "")}">
    <button class="small danger" onclick="this.parentNode.remove()">删</button></div>`));
  const addAct = (a = {}) => acts.appendChild(mk(`<div class="act">
    <input class="a-task" placeholder="任务" value="${esc(a.task || "")}">
    <input class="a-owner" placeholder="负责人" style="max-width:100px" value="${esc(a.owner || "")}">
    <input class="a-due" placeholder="截止" style="max-width:110px" value="${esc(a.due || "")}">
    <button class="small danger" onclick="this.parentNode.remove()">删</button></div>`));

  (rec.options || []).forEach(addOpt);
  (rec.viewpoints || []).forEach(addVp);
  (rec.actions || []).forEach(addAct);
  container.appendChild(mk(`<div class="row">
    <button class="small secondary" data-add="opt">+ 选项</button>
    <button class="small secondary" data-add="vp">+ 观点</button>
    <button class="small secondary" data-add="act">+ 行动</button>
  </div>`));
  container.querySelector('[data-add="opt"]').onclick = () => addOpt();
  container.querySelector('[data-add="vp"]').onclick = () => addVp();
  container.querySelector('[data-add="act"]').onclick = () => addAct();
}

// 把表单内容写回 rec 对象。
function collectForm(container, rec) {
  rec.topic = container.querySelector(".f-topic").value.trim();
  rec.title = container.querySelector(".f-title").value.trim();
  rec.decided_by = container.querySelector(".f-decidedby").value.trim();
  rec.decision = container.querySelector(".f-decision").value.trim();
  rec.options = [...container.querySelectorAll(".opt")].map((d) => ({
    title: d.querySelector(".o-title").value.trim(),
    description: d.querySelector(".o-desc").value.trim(),
  }));
  rec.viewpoints = [...container.querySelectorAll(".vp")].map((d) => ({
    id: d.dataset.id || "",
    proposer: d.querySelector(".proposer").value.trim() || "未署名",
    stance: d.querySelector(".stance").value,
    content: d.querySelector(".v-content").value.trim(),
  }));
  rec.actions = [...container.querySelectorAll(".act")].map((d) => ({
    task: d.querySelector(".a-task").value.trim(),
    owner: d.querySelector(".a-owner").value.trim(),
    due: d.querySelector(".a-due").value.trim(),
    status: "open",
  }));
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

// ---- 记录列表（按主题/状态筛选）----
async function loadTopicsInto(sel, keepValue = true) {
  const topics = await api("/api/topics");
  const prev = keepValue ? sel.value : "";
  sel.innerHTML = '<option value="">全部</option>' +
    topics.map((t) => `<option ${t === prev ? "selected" : ""}>${esc(t)}</option>`).join("");
}

async function loadList() {
  await loadTopicsInto($("#filter-topic"));
  const topic = $("#filter-topic").value;
  const status = $("#filter-status").value;
  for (const [id, fmt] of [["#export-json", "json"], ["#export-md", "md"], ["#export-csv", "csv"]]) {
    $(id).href = `/api/export?format=${fmt}&topic=${encodeURIComponent(topic)}`;
  }
  const recs = await api(`/api/records?topic=${encodeURIComponent(topic)}&status=${status}`);
  $("#record-list").innerHTML = recs.length ? "" : "<p>暂无记录</p>";
  for (const r of recs || []) {
    const card = document.createElement("div");
    card.className = "card";
    card.innerHTML = `<b>[${esc(r.topic)}] ${esc(r.title)}</b>
      <span class="badge ${r.status}">${r.status === "active" ? "有效" : "已废止"}</span>
      <span class="badge neutral">v${r.version}</span>
      <div>决定：${esc(r.decision)}（${esc(r.decided_by)}）</div>`;
    card.onclick = () => showDetail(r.id);
    $("#record-list").appendChild(card);
  }
}

$("#filter-topic").addEventListener("change", loadList);
$("#filter-status").addEventListener("change", loadList);

// ---- 详情：编辑、修订（废止旧版本）、沿革 ----
let current = null;

async function showDetail(id) {
  current = await api("/api/records/" + id);
  const el = $("#record-detail");
  el.classList.remove("hidden");
  el.innerHTML = `<h2>记录详情（v${current.version}，
    ${current.status === "active" ? "有效" : "已废止"}）</h2>
    <div id="detail-form"></div>
    <div class="row">
      <label>操作人 <input id="op-actor"></label>
      <label>变更说明 <input id="op-note" placeholder="如：复盘会后修订"></label>
    </div>
    <button id="btn-update" ${current.status !== "active" ? "disabled" : ""}>保存修改</button>
    <button id="btn-revise" class="danger" ${current.status !== "active" ? "disabled" : ""}>
      废止并修订为新版本</button>
    <h3>沿革</h3><div class="history">${(current.history || []).map((h) =>
      `<div>[v${h.version}] ${esc(h.at)} ${esc(h.actor)} ${esc(h.type)}：${esc(h.note)}</div>`).join("")}
    </div>`;
  renderRecordForm($("#detail-form"), current);
  $("#btn-update").onclick = () => submitDetail("PUT");
  $("#btn-revise").onclick = () => {
    if (confirm("将以当前内容生成新版本，旧版本标记为已废止。确认？")) submitDetail("revise");
  };
  el.scrollIntoView({ behavior: "smooth" });
}

async function submitDetail(mode) {
  try {
    collectForm($("#detail-form"), current);
    const body = JSON.stringify({
      record: current, actor: $("#op-actor").value, note: $("#op-note").value,
    });
    const saved = mode === "revise"
      ? await api(`/api/records/${current.id}/revise`, { method: "POST", body })
      : await api(`/api/records/${current.id}`, { method: "PUT", body });
    toast(mode === "revise" ? `已生成新版本 v${saved.version}` : "已保存修改");
    loadList();
    showDetail(saved.id);
  } catch (e) {
    toast(e.message);
  }
}

// ---- 议题沿革：跨版本合并，异议不丢失 ----
async function loadMergedTopics() {
  const topics = await api("/api/topics");
  const sel = $("#merged-topic");
  sel.innerHTML = topics.map((t) => `<option>${esc(t)}</option>`).join("");
  if (topics.length) loadMerged();
}

$("#merged-topic").addEventListener("change", loadMerged);

async function loadMerged() {
  const topic = $("#merged-topic").value;
  if (!topic) return;
  const m = await api(`/api/topics/${encodeURIComponent(topic)}/merged`);
  const el = $("#merged-view");
  el.innerHTML = `<h3>决定沿革（${m.versions.length} 个版本）</h3>` +
    m.versions.map((v) => `<div class="version-block ${v.status}">
      <b>v${v.version}</b> ${esc(v.title)}
      <span class="badge ${v.status}">${v.status === "active" ? "有效" : "已废止"}</span>
      <div>决定：${esc(v.decision)}（决定人：${esc(v.decided_by)}）</div>
      <div class="history">${(v.history || []).map((h) =>
        `<div>${esc(h.at)} ${esc(h.actor)} ${esc(h.type)}：${esc(h.note)}</div>`).join("")}</div>
    </div>`).join("") +
    `<h3>全部观点（跨版本合并，共 ${m.viewpoints.length} 条，其中异议 ${m.dissents.length} 条）</h3>` +
    m.viewpoints.map((vp) => `<div class="vp">
      <span class="badge ${vp.stance}">${STANCE_LABEL[vp.stance]}</span>
      <b>${esc(vp.proposer)}</b><span>${esc(vp.content)}</span>
      <small>（首次见于 ${esc(vp.source)}）</small></div>`).join("");
}

// ---- 初始化 ----
loadList();
