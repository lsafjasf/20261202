"use strict";

const state = {
  feedbacks: [],
  selectedFeedback: null,
  draft: null,
  existingCard: null,
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || `请求失败 (${res.status})`);
  }
  return body;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function toast(message) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2600);
}

function channelLabel(ch) {
  return {
    app_store: "App Store",
    in_app_feedback: "应用内反馈",
    customer_ticket: "客服工单",
    wechat: "微信",
    weibo: "微博",
  }[ch] || ch;
}

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    document.getElementById(`tab-${tab.dataset.tab}`).classList.add("active");
    if (tab.dataset.tab === "pool") loadCards();
  });
});

async function loadFeedbacks() {
  state.feedbacks = await api("/api/feedbacks");
  renderFeedbackList();
}

function renderFeedbackList() {
  const container = document.getElementById("feedback-list");
  if (state.feedbacks.length === 0) {
    container.innerHTML = '<div class="empty">暂无反馈</div>';
    return;
  }
  container.innerHTML = state.feedbacks.map((fb) => {
    const merged = fb.evidence.length > 1;
    const channels = fb.evidence.map((ev) => escapeHTML(channelLabel(ev.Channel || ev.channel))).join("、");
    return `
      <div class="feedback-item ${state.selectedFeedback?.id === fb.id ? "selected" : ""}" data-id="${fb.id}">
        <div class="content">${escapeHTML(fb.content)}</div>
        <div class="meta">
          <span class="chip">${escapeHTML(channels)}</span>
          <span class="chip">提交 ${fb.submission_count} 次</span>
          <span class="chip">${fb.affected_user_ids.length} 名用户</span>
          ${merged ? '<span class="chip merged">已跨渠道合并</span>' : ""}
          ${fb.status === "converted" ? '<span class="chip merged">已转需求</span>' : ""}
        </div>
      </div>`;
  }).join("");

  container.querySelectorAll(".feedback-item").forEach((item) => {
    item.addEventListener("click", () => selectFeedback(item.dataset.id));
  });
}

async function selectFeedback(id) {
  const fb = state.feedbacks.find((item) => item.id === id);
  if (!fb) return;
  state.selectedFeedback = fb;
  state.existingCard = fb.card_id ? await api(`/api/cards/${fb.card_id}`) : null;
  renderFeedbackList();
  renderDetail();

  const draftArea = document.getElementById("draft-area");
  draftArea.classList.remove("hidden");
  const draft = state.existingCard ? cardToDraft(state.existingCard) : await api(`/api/feedbacks/${id}/analyze`);
  state.draft = draft;
  fillDraftForm(draft);
}

function renderDetail() {
  const fb = state.selectedFeedback;
  document.getElementById("detail-title").textContent = "反馈详情";
  const evidenceHTML = fb.evidence.map((ev) => `
    <div class="evidence-row">
      <strong>${escapeHTML(channelLabel(ev.channel))}</strong> · 上报 ${ev.count} 次
      <div>${escapeHTML(ev.excerpt)}</div>
      <div class="meta">用户：${ev.user_ids.map(escapeHTML).join("、") || "匿名"}</div>
    </div>`).join("");
  document.getElementById("feedback-detail").innerHTML = `
    <div class="detail-block"><h4>原始内容</h4><p>${escapeHTML(fb.content)}</p></div>
    <div class="detail-block"><h4>提交情况</h4>
      <p>累计提交 ${fb.submission_count} 次，受影响用户 ${fb.affected_user_ids.length} 名：
      ${fb.affected_user_ids.map(escapeHTML).join("、") || "待确认"}</p></div>
    <div class="detail-block"><h4>合并证据（${fb.evidence.length} 个渠道）</h4>${evidenceHTML}</div>`;
}

function cardToDraft(card) {
  return {
    problem_description: card.problem_description,
    affected_users: card.affected_users,
    evidence: card.evidence,
    expected_outcome: card.expected_outcome,
    priority: card.priority,
    owner: card.owner,
    pending_fields: card.pending_fields,
  };
}

function fillDraftForm(draft) {
  const form = document.getElementById("draft-form");
  form.problem_description.value = draft.problem_description || "";
  form.affected_users.value = draft.affected_users || "";
  form.evidence.value = (draft.evidence || []).join("\n");
  form.expected_outcome.value = draft.expected_outcome || "";
  form.priority.value = draft.priority || "P3";
  form.owner.value = draft.owner || "";
  form.inPool.checked = state.existingCard ? state.existingCard.in_pool : true;
  form.reason.value = "";

  document.querySelectorAll(".badge.pending").forEach((badge) => {
    const pending = draft.pending_fields?.[badge.dataset.field];
    badge.classList.toggle("show", Boolean(pending));
  });

  form.querySelector("button[type=submit]").textContent =
    state.existingCard ? "保存修改（优先级/负责人变化将留存旧版本）" : "确认并加入需求池";
}

function collectDraft() {
  const form = document.getElementById("draft-form");
  const pending = {};
  document.querySelectorAll(".badge.pending").forEach((badge) => {
    pending[badge.dataset.field] = badge.classList.contains("show");
  });
  return {
    problem_description: form.problem_description.value.trim(),
    affected_users: form.affected_users.value.trim(),
    evidence: form.evidence.value.split("\n").map((s) => s.trim()).filter(Boolean),
    expected_outcome: form.expected_outcome.value.trim(),
    priority: form.priority.value,
    owner: form.owner.value.trim(),
    pending_fields: pending,
    in_pool: form.inPool.checked,
    reason: form.reason.value.trim(),
  };
}

document.getElementById("draft-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const payload = collectDraft();
  if (!payload.problem_description) {
    toast("问题描述不能为空");
    return;
  }
  try {
    const fb = state.selectedFeedback;
    const saved = state.existingCard
      ? await api(`/api/cards/${state.existingCard.id}`, { method: "PUT", body: JSON.stringify(payload) })
      : await api(`/api/feedbacks/${fb.id}/cards`, { method: "POST", body: JSON.stringify(payload) });

    const versioned = saved.history.length > (state.existingCard?.history.length || 1);
    toast(versioned ? "已保存，并保留变更前的历史版本" : "需求卡已保存");
    state.existingCard = saved;
    await loadFeedbacks();
    state.selectedFeedback = state.feedbacks.find((item) => item.id === fb.id) || null;
    renderDetail();
  } catch (err) {
    toast(err.message);
  }
});

const feedbackDialog = document.getElementById("feedback-dialog");
document.getElementById("btn-new-feedback").addEventListener("click", () => feedbackDialog.showModal());
document.getElementById("dialog-cancel").addEventListener("click", () => feedbackDialog.close());

document.getElementById("feedback-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.target;
  const payload = {
    content: form.content.value.trim(),
    channel: form.channel.value,
    user_id: form.user_id.value.trim(),
    excerpt: form.excerpt.value.trim(),
  };
  try {
    const result = await api("/api/feedbacks", { method: "POST", body: JSON.stringify(payload) });
    feedbackDialog.close();
    form.reset();
    if (result.merged) toast("检测到跨渠道重复反馈，已合并证据");
    else if (result.deduped) toast("相同反馈已存在，已累加提交次数");
    else toast("新反馈已录入");
    await loadFeedbacks();
    await selectFeedback(result.feedback.id);
  } catch (err) {
    toast(err.message);
  }
});

async function loadCards() {
  const poolOnly = document.getElementById("pool-filter").checked;
  const cards = await api(`/api/cards?pool=${poolOnly}`);
  const container = document.getElementById("card-list");
  if (cards.length === 0) {
    container.innerHTML = '<div class="empty">需求池为空</div>';
    return;
  }
  container.innerHTML = cards.map((card) => `
    <div class="req-card">
      <h3>${escapeHTML(card.problem_description)}</h3>
      <div class="card-meta">
        <span class="priority ${card.priority}">${card.priority}</span>
        <span class="chip">负责人：${escapeHTML(card.owner || "待分配")}</span>
        <span class="status-pool ${card.in_pool ? "in" : "draft"}">${card.in_pool ? "已入池" : "草稿"}</span>
        <span class="chip">v${card.history.length}</span>
      </div>
      <p class="meta">${escapeHTML(card.affected_users)}</p>
      <div class="card-actions">
        <button class="btn secondary small" data-edit="${card.id}">编辑</button>
        <button class="btn secondary small" data-history="${card.id}">历史版本 (${card.history.length})</button>
      </div>
    </div>`).join("");

  container.querySelectorAll("[data-history]").forEach((btn) =>
    btn.addEventListener("click", () => showHistory(btn.dataset.history)));
  container.querySelectorAll("[data-edit]").forEach((btn) =>
    btn.addEventListener("click", () => editCardFromPool(btn.dataset.edit)));
}

document.getElementById("pool-filter").addEventListener("change", loadCards);

async function editCardFromPool(cardId) {
  const card = await api(`/api/cards/${cardId}`);
  document.querySelector('.tab[data-tab="feedback"]').click();
  await selectFeedback(card.feedback_id);
}

async function showHistory(cardId) {
  const history = await api(`/api/cards/${cardId}/history`);
  const reasonText = { created: "创建需求卡", priority_change: "优先级变化", owner_change: "负责人变化" };
  document.getElementById("history-list").innerHTML = history.slice().reverse().map((version) => `
    <div class="history-item">
      <h4>版本 v${version.version} · ${escapeHTML(reasonText[version.reason] || version.reason)}
        · ${escapeHTML(version.created_at)}</h4>
      <div>变更字段：${version.changed_fields.map(escapeHTML).join("、")}</div>
      <div class="basis">历史依据：${escapeHTML(version.evidence_basis || "无")}</div>
      <div>优先级：<strong>${escapeHTML(version.snapshot.priority)}</strong>
        ｜负责人：<strong>${escapeHTML(version.snapshot.owner || "待分配")}</strong></div>
      <div class="basis">${escapeHTML(version.snapshot.problem_description)}</div>
    </div>`).join("");
  document.getElementById("history-dialog").showModal();
}

document.getElementById("history-close").addEventListener("click", () =>
  document.getElementById("history-dialog").close());

loadFeedbacks().catch((err) => toast(err.message));
