"use strict";

const state = {
  threads: [],
  thread: null,   // current thread detail {id, subject, messages[]}
  summary: null,  // current summary object
  editing: false,
};

const $ = (sel) => document.querySelector(sel);

function setStatus(text) {
  $("#status").textContent = text;
}

async function api(path, options) {
  const res = await fetch(path, options);
  if (!res.ok) {
    let msg = res.statusText;
    try { msg = (await res.json()).error || msg; } catch (_) {}
    throw new Error(msg);
  }
  return res.json();
}

async function loadThreads() {
  state.threads = await api("/api/threads");
  const ul = $("#threads");
  ul.innerHTML = "";
  for (const t of state.threads) {
    const li = document.createElement("li");
    li.dataset.id = t.id;
    li.innerHTML = `<div>${escapeHtml(t.subject)}</div>` +
      `<div class="count">${t.id} · ${t.messageCount} 封</div>`;
    li.onclick = () => selectThread(t.id);
    ul.appendChild(li);
  }
}

async function selectThread(id) {
  document.querySelectorAll("#thread-list li").forEach((li) =>
    li.classList.toggle("active", li.dataset.id === id));
  state.thread = await api(`/api/threads/${id}`);
  state.summary = null;
  state.editing = false;
  try {
    state.summary = await api(`/api/threads/${id}/summary`);
  } catch (_) { /* no summary yet */ }
  renderThread();
  renderSummary();
  updateButtons();
}

function renderThread() {
  const t = state.thread;
  $("#thread-title").textContent = `${t.subject}（按到达顺序，共 ${t.messages.length} 封）`;
  const box = $("#messages");
  box.innerHTML = "";
  for (const m of t.messages) {
    const div = document.createElement("div");
    div.className = "message";
    div.id = `msg-${m.id}`;
    const badges = [];
    if (m.copyOf) badges.push(`<span class="badge">副本 of ${m.copyOf}</span>`);
    const atts = (m.attachments || []).map((a) =>
      a.present ? `📎 ${escapeHtml(a.name)}`
                : `<span class="missing">📎 ${escapeHtml(a.name)}（缺失）</span>`);
    const sentences = m.sentences.map((s, i) =>
      `<span class="sentence" id="s-${m.id}-${i}">${escapeHtml(s)}</span>`).join(" ");
    div.innerHTML =
      `<div class="head"><span class="mid">${m.id}</span> · ${escapeHtml(m.from)} · ` +
      `发送 ${escapeHtml(m.sentAt)} · 到达序号 ${m.arrival}${badges.join("")}</div>` +
      `<div class="body">${sentences}</div>` +
      (atts.length ? `<div class="atts">${atts.join("，")}</div>` : "");
    box.appendChild(div);
  }
}

function renderSummary() {
  const box = $("#summary");
  box.innerHTML = "";
  const sum = state.summary;
  if (!sum) {
    $("#summary-meta").textContent = "尚未生成摘要，点击「生成 / 刷新」。";
    return;
  }
  $("#summary-meta").textContent =
    `更新于 ${sum.updatedAt} · 基于 ${sum.basedOnCount} 封邮件`;
  for (const sec of sum.sections) {
    const secDiv = document.createElement("div");
    secDiv.className = "section " + (sec.key === "gaps" ? "gaps" : "");
    const head = document.createElement("div");
    head.className = "section-head";
    head.innerHTML = `<h3>${sec.title}</h3>`;
    const lockBtn = document.createElement("button");
    lockBtn.className = "lock-btn" + (sec.locked ? " locked" : "");
    lockBtn.textContent = sec.locked ? "🔒 已锁定" : "🔓 未锁定";
    lockBtn.onclick = () => toggleLock(sec.key, !sec.locked);
    head.appendChild(lockBtn);
    secDiv.appendChild(head);
    sec.items.forEach((item, idx) => {
      secDiv.appendChild(state.editing ? editRow(sec.key, idx, item) : itemRow(item));
    });
    if (!sec.items.length) {
      const empty = document.createElement("div");
      empty.className = "item";
      empty.textContent = "（无）";
      secDiv.appendChild(empty);
    }
    box.appendChild(secDiv);
  }
}

function itemRow(item) {
  const div = document.createElement("div");
  div.className = "item";
  const span = document.createElement("span");
  span.textContent = item.text;
  div.appendChild(span);
  if (item.refs && item.refs.length) {
    const refs = document.createElement("span");
    refs.className = "refs";
    for (const r of item.refs) {
      const chip = document.createElement("span");
      chip.className = "ref-chip";
      chip.textContent = `${r.messageId}·句${r.sentence + 1}`;
      chip.title = "点击定位原文";
      chip.onclick = () => jumpToRef(r);
      refs.appendChild(chip);
    }
    div.appendChild(refs);
  }
  return div;
}

function editRow(secKey, idx, item) {
  const ta = document.createElement("textarea");
  ta.className = "item-edit";
  ta.rows = 2;
  ta.value = item.text;
  ta.dataset.section = secKey;
  ta.dataset.index = idx;
  return ta;
}

function jumpToRef(ref) {
  const el = document.getElementById(`s-${ref.messageId}-${ref.sentence}`) ||
             document.getElementById(`msg-${ref.messageId}`);
  if (!el) return;
  el.scrollIntoView({ behavior: "smooth", block: "center" });
  el.classList.add("highlight");
  setTimeout(() => el.classList.remove("highlight"), 2500);
}

async function generate() {
  if (!state.thread) return;
  state.summary = await api(`/api/threads/${state.thread.id}/summary`, { method: "POST" });
  state.editing = false;
  renderSummary();
  updateButtons();
  setStatus("摘要已生成（锁定部分保持不变）");
}

async function toggleLock(key, locked) {
  state.summary = await api(`/api/threads/${state.thread.id}/summary/lock`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ key, locked }),
  });
  renderSummary();
  setStatus(locked ? `已锁定「${key}」，新回复不会改动该部分` : `已解锁「${key}」`);
}

async function saveEdits() {
  const sum = JSON.parse(JSON.stringify(state.summary));
  document.querySelectorAll(".item-edit").forEach((ta) => {
    const sec = sum.sections.find((s) => s.key === ta.dataset.section);
    if (sec && sec.items[ta.dataset.index]) {
      sec.items[ta.dataset.index].text = ta.value;
    }
  });
  state.summary = await api(`/api/threads/${state.thread.id}/summary`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(sum),
  });
  state.editing = false;
  renderSummary();
  updateButtons();
  setStatus("已保存编辑");
}

function copySummary() {
  const sum = state.summary;
  if (!sum) return;
  const lines = [`# ${state.thread.subject} 摘要`, ""];
  for (const sec of sum.sections) {
    lines.push(`## ${sec.title}${sec.locked ? "（已锁定）" : ""}`);
    for (const item of sec.items) {
      const refs = (item.refs || []).map((r) => `${r.messageId}·句${r.sentence + 1}`).join(", ");
      lines.push(`- ${item.text}${refs ? `（来源：${refs}）` : ""}`);
    }
    lines.push("");
  }
  navigator.clipboard.writeText(lines.join("\n"))
    .then(() => setStatus("摘要已复制到剪贴板"))
    .catch(() => setStatus("复制失败，请检查浏览器权限"));
}

let replyCounter = 0;
async function simulateReply() {
  if (!state.thread) return;
  replyCounter += 1;
  const msg = {
    id: `reply-${Date.now()}`,
    from: "qa@example.com",
    to: ["pm@example.com"],
    subject: "Re: " + state.thread.subject,
    body: `补充回复 ${replyCounter}：测试计划已更新，请产品确认是否还需要补充用例。`,
    sentAt: new Date().toISOString(),
  };
  state.summary = await api(`/api/threads/${state.thread.id}/messages`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(msg),
  });
  state.thread = await api(`/api/threads/${state.thread.id}`);
  renderThread();
  renderSummary();
  updateButtons();
  setStatus("新回复已到达：仅未锁定部分已更新");
}

function updateButtons() {
  const hasThread = !!state.thread;
  const hasSummary = !!state.summary;
  $("#btn-generate").disabled = !hasThread;
  $("#btn-edit").disabled = !hasSummary;
  $("#btn-save").disabled = !hasSummary || !state.editing;
  $("#btn-copy").disabled = !hasSummary;
  $("#btn-new-reply").disabled = !hasThread;
  $("#btn-edit").textContent = state.editing ? "取消编辑" : "编辑";
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

$("#btn-generate").onclick = () => generate().catch((e) => setStatus("生成失败：" + e.message));
$("#btn-edit").onclick = () => {
  state.editing = !state.editing;
  renderSummary();
  updateButtons();
};
$("#btn-save").onclick = () => saveEdits().catch((e) => setStatus("保存失败：" + e.message));
$("#btn-copy").onclick = copySummary;
$("#btn-new-reply").onclick = () => simulateReply().catch((e) => setStatus("新回复失败：" + e.message));

loadThreads()
  .then(() => setStatus("就绪"))
  .catch((e) => setStatus("加载失败：" + e.message));
