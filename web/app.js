"use strict";

const state = { data: null, filter: { keyword: "", status: "" } };

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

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

function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function fmtTime(t) {
  if (!t) return "-";
  return new Date(t).toLocaleString("zh-CN", { hour12: false });
}

const STATUS_LABEL = {
  pending: "待审核",
  needs_recheck: "待重新确认",
  accepted: "已接受",
  rejected: "已驳回",
};

const CHECK_LABEL = {
  parse: "文本解析",
  merchant_known: "商户登记",
  merchant_status: "商户状态",
  date_range: "日期窗口",
  date_future: "未来日期",
  amount_positive: "金额为正",
  policy_amount_limit: "政策金额限制",
  supplier_amount_limit: "供应商日限额",
  supplier_contract_expiry: "合同有效期",
  duplicate: "重复发票",
};

async function refresh() {
  state.data = await api("/api/state");
  renderAll();
}

function renderAll() {
  renderStats();
  renderInvoices();
  renderSuppliers();
  renderPolicies();
}

function renderStats() {
  const d = state.data;
  const counts = { pending: 0, needs_recheck: 0, accepted: 0, rejected: 0 };
  let openIssues = 0;
  d.invoices.forEach((inv) => {
    counts[inv.status] = (counts[inv.status] || 0) + 1;
    inv.issues.forEach((iss) => { if (iss.status === "open") openIssues++; });
  });
  $("#stats").innerHTML = `
    <span class="stat">发票总数<b>${d.invoices.length}</b></span>
    <span class="stat">待审核<b>${counts.pending}</b></span>
    <span class="stat">待重新确认<b>${counts.needs_recheck}</b></span>
    <span class="stat">未解决问题<b>${openIssues}</b></span>
    <span class="stat">政策版本<b>v${d.policies.at(-1).version}</b></span>`;
}

function renderInvoices() {
  const kw = state.filter.keyword.trim().toLowerCase();
  const list = state.data.invoices
    .filter((inv) => !state.filter.status || inv.status === state.filter.status)
    .filter((inv) => {
      if (!kw) return true;
      return [inv.id, inv.merchant, inv.invoiceNo].some((v) =>
        String(v ?? "").toLowerCase().includes(kw));
    })
    .sort((a, b) => new Date(b.uploadedAt) - new Date(a.uploadedAt));

  const host = $("#invoice-list");
  if (list.length === 0) {
    host.innerHTML = `<div class="card hint">暂无符合条件的发票。</div>`;
    return;
  }
  host.innerHTML = list.map(invoiceCard).join("");
}

function invoiceCard(inv) {
  const openIssues = inv.issues.filter((i) => i.status === "open");
  const issueHtml = openIssues.length
    ? `<ul class="issue-list">${openIssues.map(issueItem).join("")}</ul>`
    : `<ul class="issue-list"><li class="issue resolved">自动检查未发现问题</li></ul>`;
  return `
  <article class="invoice-card" data-id="${esc(inv.id)}">
    <div class="invoice-head">
      <div>
        <div class="invoice-title">${esc(inv.merchant || "(未解析商户)")}
          <span class="badge ${esc(inv.status)}">${STATUS_LABEL[inv.status] || inv.status}</span>
        </div>
        <div class="invoice-meta">
          <span>${esc(inv.id)}</span>
          <span>金额: ${inv.amount ? inv.amount.toFixed(2) + " " + esc(inv.currency) : "-"}</span>
          <span>日期: ${esc(inv.invoiceDate || "-")}</span>
          <span>发票号: ${esc(inv.invoiceNo || "-")}</span>
          <span>上传: ${fmtTime(inv.uploadedAt)}</span>
          <span>检查于 v${inv.policyVersion}/供应商v${inv.supplierVersion}</span>
        </div>
      </div>
      <div class="row" style="margin-top:0">
        <button class="btn small ghost act-detail">详情/审核</button>
        <button class="btn small ghost act-recheck">重新检查</button>
      </div>
    </div>
    ${issueHtml}
  </article>`;
}

function issueItem(iss) {
  const related = iss.relatedIds && iss.relatedIds.length
    ? `（关联: ${iss.relatedIds.map(esc).join(", ")}）` : "";
  return `<li class="issue">
    <code>${esc(CHECK_LABEL[iss.code] || iss.code)}</code>
    ${esc(iss.message)}${related}
    <div class="reason">问题编号 ${esc(iss.id)} · 政策 v${iss.policyVersion} · 供应商 v${iss.supplierVersion}</div>
  </li>`;
}

function renderSuppliers() {
  $("#supplier-rows").innerHTML = state.data.suppliers.map((sup) => `
    <tr>
      <td>${esc(sup.id)}</td>
      <td>${esc(sup.name)}</td>
      <td>${esc((sup.aliases || []).join(", "))}</td>
      <td><span class="badge ${sup.status === "active" ? "accepted" : "rejected"}">${esc(sup.status)}</span></td>
      <td>${sup.dailyLimit.toFixed(2)}</td>
      <td>${esc(sup.contractExpiry || "-")}</td>
      <td>v${sup.version}</td>
      <td><button class="btn small ghost act-edit-supplier" data-id="${esc(sup.id)}">更新</button></td>
    </tr>`).join("");
}

function renderPolicies() {
  const rows = [...state.data.policies].reverse();
  $("#policy-rows").innerHTML = rows.map((p) => `
    <tr>
      <td>${esc(p.id)}</td>
      <td>v${p.version}${p.version === state.data.policies.at(-1).version ? " <b>(当前)</b>" : ""}</td>
      <td>${p.minAmount.toFixed(2)}</td>
      <td>${p.maxAmount.toFixed(2)}</td>
      <td>${p.allowedDateDays}</td>
      <td>${esc(p.notes || "-")}</td>
      <td>${fmtTime(p.updatedAt)}</td>
    </tr>`).join("");
}

function openDetail(invoiceID) {
  detailID = invoiceID;
  const inv = state.data.invoices.find((i) => i.id === invoiceID);
  if (!inv) return;
  const allIssues = inv.issues.map((iss) => {
    const base = issueItem(iss);
    if (iss.status === "resolved") {
      return base.replace('class="issue"', 'class="issue resolved"') +
        `<div class="reason">已解决: ${esc(iss.resolveReason)} · ${fmtTime(iss.resolvedAt)}</div>`;
    }
    return "";
  }).join("");

  $("#detail-content").innerHTML = `
    <h2>${esc(inv.merchant || "(未解析商户)")}
      <span class="badge ${esc(inv.status)}">${STATUS_LABEL[inv.status] || inv.status}</span></h2>
    <div class="detail-section">
      <h3>发票字段</h3>
      <dl class="kv">
        <dt>编号</dt><dd>${esc(inv.id)}</dd>
        <dt>商户</dt><dd>${esc(inv.merchant || "-")}（匹配供应商: ${esc(inv.matchedTo || "无")}）</dd>
        <dt>金额</dt><dd>${inv.amount ? inv.amount.toFixed(2) + " " + esc(inv.currency) : "-"}</dd>
        <dt>开票日期</dt><dd>${esc(inv.invoiceDate || "-")}</dd>
        <dt>发票号</dt><dd>${esc(inv.invoiceNo || "-")}</dd>
        <dt>解析状态</dt><dd>${inv.parseOk ? "成功" : "失败: " + esc(inv.parseError || "")}</dd>
      </dl>
    </div>
    <div class="detail-section">
      <h3>原始上传文本</h3><pre class="raw">${esc(inv.rawText)}</pre>
    </div>
    <div class="detail-section">
      <h3>检查问题（含已解决的历史问题）</h3>
      <ul class="issue-list">${allIssues || '<li class="issue resolved">暂无问题</li>'}</ul>
    </div>
    <div class="detail-section">
      <h3>人工审核（接受 / 驳回 / 备注）</h3>
      <div class="form-grid">
        <label>审核人 <input id="review-reviewer" placeholder="请输入姓名" /></label>
        <label class="wide">备注 <input id="review-note" placeholder="补充说明（可选）" /></label>
      </div>
      <div class="row">
        <button class="btn accept act-review" data-decision="accept">接受</button>
        <button class="btn danger act-review" data-decision="reject">驳回</button>
        <span class="msg" id="review-msg"></span>
      </div>
    </div>
    <div class="detail-section">
      <h3>审核历史（结论不可覆盖，证据快照随记录保存）</h3>
      ${reviewHistory(inv)}
    </div>`;
  $("#detail-modal").classList.remove("hidden");
}

function reviewHistory(inv) {
  if (!inv.reviews || inv.reviews.length === 0) {
    return `<p class="hint">暂无审核记录。</p>`;
  }
  return inv.reviews.map((rev) => `
    <div class="review-entry">
      <div class="head">
        <strong><span class="badge ${esc(rev.decision)}">${rev.decision === "accept" ? "接受" : "驳回"}</span>
          ${esc(rev.reviewer)}</strong>
        <span class="hint">${esc(rev.id)} · ${fmtTime(rev.at)}</span>
      </div>
      <div class="hint">备注: ${esc(rev.note || "（无）")} · 依据 政策 v${rev.policyVersion} / 供应商 v${rev.supplierVersion}
        · 未解决问题 ${rev.evidence.openIssueIds.length} 项</div>
      <details class="evidence">
        <summary>查看证据快照</summary>
        <pre class="raw">${esc(JSON.stringify(rev.evidence, null, 2))}</pre>
      </details>
    </div>`).join("");
}

async function submitReview(invoiceID, decision) {
  const reviewer = $("#review-reviewer").value.trim();
  const note = $("#review-note").value.trim();
  const msg = $("#review-msg");
  if (!reviewer) {
    msg.className = "msg error";
    msg.textContent = "请填写审核人";
    return;
  }
  try {
    await api(`/api/invoices/${encodeURIComponent(invoiceID)}/reviews`, {
      method: "POST",
      body: JSON.stringify({ decision, reviewer, note }),
    });
    await refresh();
    openDetail(invoiceID);
  } catch (err) {
    msg.className = "msg error";
    msg.textContent = err.message;
  }
}

const SAMPLE_TEXT = `商户: 云岭科技
发票号: INV-DEMO-001
金额: ￥3,200.00
开票日期: 2026-11-20`;

function bindEvents() {
  $$(".tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      $$(".tab").forEach((t) => t.classList.remove("active"));
      $$(".tab-panel").forEach((p) => p.classList.remove("active"));
      tab.classList.add("active");
      $(`#tab-${tab.dataset.tab}`).classList.add("active");
    });
  });

  $("#btn-sample").addEventListener("click", () => {
    $("#invoice-text").value = SAMPLE_TEXT;
  });

  $("#btn-upload").addEventListener("click", async () => {
    const text = $("#invoice-text").value.trim();
    const msg = $("#upload-msg");
    if (!text) {
      msg.className = "msg error";
      msg.textContent = "请先粘贴发票文本";
      return;
    }
    try {
      const inv = await api("/api/invoices", { method: "POST", body: JSON.stringify({ text }) });
      $("#invoice-text").value = "";
      msg.className = "msg ok";
      msg.textContent = `已上传 ${inv.id}，自动检查完成`;
      await refresh();
    } catch (err) {
      msg.className = "msg error";
      msg.textContent = err.message;
    }
  });

  $("#filter-keyword").addEventListener("input", (e) => {
    state.filter.keyword = e.target.value;
    renderInvoices();
  });
  $("#filter-status").addEventListener("change", (e) => {
    state.filter.status = e.target.value;
    renderInvoices();
  });

  $("#invoice-list").addEventListener("click", async (e) => {
    const card = e.target.closest(".invoice-card");
    if (!card) return;
    if (e.target.classList.contains("act-detail")) {
      openDetail(card.dataset.id);
    } else if (e.target.classList.contains("act-recheck")) {
      try {
        await api(`/api/invoices/${encodeURIComponent(card.dataset.id)}/recheck`, { method: "POST" });
        await refresh();
      } catch (err) {
        alert(err.message);
      }
    }
  });

  $("#btn-recheck-all").addEventListener("click", async () => {
    try {
      await api("/api/recheck-all", { method: "POST" });
      await refresh();
    } catch (err) {
      alert(err.message);
    }
  });

  $("#modal-close").addEventListener("click", () => $("#detail-modal").classList.add("hidden"));
  $("#detail-modal").addEventListener("click", (e) => {
    if (e.target.id === "detail-modal") $("#detail-modal").classList.add("hidden");
  });
  $("#detail-content").addEventListener("click", (e) => {
    const btn = e.target.closest(".act-review");
    if (!btn) return;
    submitReview(currentDetailID(), btn.dataset.decision);
  });

  $("#supplier-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const f = new FormData(e.target);
    const body = {
      name: f.get("name"),
      aliases: String(f.get("aliases") || "").split(",").map((s) => s.trim()).filter(Boolean),
      status: f.get("status"),
      dailyLimit: Number(f.get("dailyLimit") || 0),
      contractExpiry: f.get("contractExpiry") || "",
    };
    try {
      await api("/api/suppliers", { method: "POST", body: JSON.stringify(body) });
      e.target.reset();
      await refresh();
      flash("supplier-msg", "已新增并重新检查相关发票", false);
    } catch (err) {
      flash("supplier-msg", err.message, true);
    }
  });

  $("#supplier-rows").addEventListener("click", async (e) => {
    const btn = e.target.closest(".act-edit-supplier");
    if (!btn) return;
    const sup = state.data.suppliers.find((s) => s.id === btn.dataset.id);
    const next = prompt(
      `更新供应商 ${sup.name}（当前 v${sup.version}）。\n` +
      `请输入: 新名称|状态(active/suspended)|日限额|合同到期(YYYY-MM-DD)\n` +
      `留空的字段保持不变。`,
      `${sup.name}|${sup.status}|${sup.dailyLimit}|${sup.contractExpiry}`);
    if (next === null) return;
    const [name, status, dailyLimit, contractExpiry] = next.split("|").map((s) => s.trim());
    try {
      await api(`/api/suppliers/${encodeURIComponent(sup.id)}`, {
        method: "PUT",
        body: JSON.stringify({
          name: name || undefined,
          status: status || undefined,
          dailyLimit: Number(dailyLimit) || 0,
          contractExpiry: contractExpiry || "",
        }),
      });
      await refresh();
    } catch (err) {
      alert(err.message);
    }
  });

  $("#policy-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const f = new FormData(e.target);
    const body = {
      minAmount: Number(f.get("minAmount")),
      maxAmount: Number(f.get("maxAmount")),
      allowedDateDays: Number(f.get("allowedDateDays")),
      notes: f.get("notes") || "",
    };
    try {
      await api("/api/policies", { method: "POST", body: JSON.stringify(body) });
      e.target.reset();
      await refresh();
      flash("policy-msg", "新政策版本已发布，全部发票已重新检查", false);
    } catch (err) {
      flash("policy-msg", err.message, true);
    }
  });
}

let detailID = "";
function currentDetailID() { return detailID; }

function flash(elID, text, isError) {
  const el = document.getElementById(elID);
  el.className = "msg " + (isError ? "error" : "ok");
  el.textContent = text;
}

bindEvents();
refresh().catch((err) => {
  document.body.insertAdjacentHTML("afterbegin",
    `<div style="padding:16px;color:#dc2626">加载失败: ${esc(err.message)}</div>`);
});
