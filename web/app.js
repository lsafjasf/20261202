"use strict";

const appState = {
  caps: null,
  catalog: null,
  busy: false,
  firstLoad: true,
  toastTimer: null,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

const planKindLabel = {
  initial: "初始开通",
  upgrade: "升级",
  downgrade: "降级",
  renewal: "续费",
  rollback: "回退",
};

const actionLabel = {
  "entitlement.initial": "初始权益",
  "entitlement.upgrade": "套餐升级",
  "entitlement.downgrade": "套餐降级",
  "entitlement.renewal": "套餐续费",
  "entitlement.rollback": "权益回退",
  "request.denied.token_quota_exceeded": "超额请求拒绝",
  "request.denied.concurrency_limit_exceeded": "并发超限拒绝",
  "request.denied.model_not_entitled": "模型权限拒绝",
  "request.denied.tool_not_entitled": "工具权限拒绝",
  "task.denied.token_quota_exceeded": "任务超额拒绝",
  "task.denied.concurrency_limit_exceeded": "任务并发拒绝",
};

const reasonLabel = {
  token_quota_exceeded: "Token 额度不足",
  concurrency_limit_exceeded: "并发额度不足",
  model_not_entitled: "模型未授权",
  model_not_found: "模型不存在",
  tool_not_entitled: "工具未授权",
  context_limit_exceeded: "上下文超限",
  billing_period_ended: "账期已结束",
  no_entitlement_version: "无可用权益版本",
};

const detailLabel = {
  reason_code: "原因码",
  requested_tokens: "请求 tokens",
  remaining_tokens: "剩余 tokens",
  used_tokens: "已用 tokens",
  included_tokens: "包含 tokens",
  entitlement_version: "权益版本",
  active_tasks: "运行中任务",
  concurrency_limit: "并发上限",
  context_tokens: "请求上下文",
  context_limit: "上下文上限",
  model_id: "模型",
  tool_id: "工具",
  request_id: "请求 ID",
  restored_from_event: "恢复来源事件",
  restored_from_version: "恢复来源版本",
};

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function fmtNumber(value) {
  return Number(value ?? 0).toLocaleString("zh-CN");
}

function fmtTokens(value) {
  const number = Number(value ?? 0);
  if (number >= 1_000_000) return `${(number / 1_000_000).toFixed(number % 1_000_000 === 0 ? 0 : 1)}M`;
  if (number >= 10_000) return `${(number / 10_000).toFixed(number % 10_000 === 0 ? 0 : 1)}万`;
  return fmtNumber(number);
}

function fmtCurrency(cents, currency = "CNY") {
  return new Intl.NumberFormat("zh-CN", {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
  }).format(Number(cents || 0) / 100);
}

function fmtDate(value, withSeconds = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    ...(withSeconds ? { second: "2-digit" } : {}),
  }).format(date);
}

function fmtDateLong(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

function fmtRange(start, end) {
  return `${fmtDateLong(start)} – ${fmtDateLong(end)}`;
}

function localInputValue(value = new Date()) {
  const date = new Date(value);
  const offset = date.getTimezoneOffset();
  const local = new Date(date.getTime() - offset * 60_000);
  return local.toISOString().slice(0, 16);
}

function inputToISO(value) {
  if (!value) return null;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return null;
  return date.toISOString();
}

function percent(value, digits = 0) {
  return `${Number(value || 0).toFixed(digits)}%`;
}

function planSnapshotText(snapshot) {
  if (!snapshot) return "—";
  return `${snapshot.plan_name || snapshot.plan_id} · v${Number(snapshot.tier || 0) ? "套餐" : ""}`;
}

function reasonText(code) {
  return reasonLabel[code] || code || "未知原因";
}

function toast(message, kind = "ok") {
  const element = $("#toast");
  if (!element) return;
  clearTimeout(appState.toastTimer);
  element.textContent = message;
  element.className = `toast show${kind === "error" ? " error" : ""}`;
  appState.toastTimer = setTimeout(() => {
    element.className = "toast";
  }, 3600);
}

async function api(path, options = {}) {
  const init = {
    headers: { "Content-Type": "application/json" },
    ...options,
  };
  const response = await fetch(path, init);
  let data = {};
  try {
    data = await response.json();
  } catch {
    throw new Error(`服务返回了无法解析的响应（HTTP ${response.status}）`);
  }
  if (!response.ok && !("allowed" in data)) {
    throw new Error(data.error?.message || `请求失败（HTTP ${response.status}）`);
  }
  return data;
}

async function loadAll({ quiet = false } = {}) {
  if (!quiet) setSync("正在同步", true);
  try {
    const caps = await api("/api/capabilities");
    appState.caps = caps;
    appState.catalog = caps.catalog;
    renderAll();
    setSync(`已同步 ${new Date().toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", second: "2-digit" })}`);
    if (appState.firstLoad) {
      initializeControls();
      appState.firstLoad = false;
    } else {
      populatePickers();
    }
  } catch (error) {
    setSync("同步失败", false);
    if (!quiet) toast(error.message, "error");
  }
}

function setSync(text, loading = false) {
  const status = $("#sync-status");
  if (status) status.textContent = text;
  const dot = $(".sync i");
  if (dot) dot.style.background = loading ? "#f0a323" : "#38e0ac";
}

function renderAll() {
  renderOverview();
  renderCapabilities();
  renderOptions();
  renderTasks();
  renderHistory();
  renderAudit();
  refreshPlanActions();
}

function renderOverview() {
  const caps = appState.caps;
  if (!caps) return;
  const snapshot = caps.resolution.snapshot;
  const usage = caps.usage;
  const remaining = Math.max(0, 100 - Number(usage.percent_used || 0));
  const maxContext = Math.max(...caps.catalog.plans.map((plan) => plan.context_limit), snapshot.context_limit);
  const allowedModels = snapshot.models || [];
  const allowedTools = snapshot.tools || [];

  $("#account-name").textContent = caps.account.name;
  $("#account-workspace").textContent = caps.account.workspace;
  $("#account-avatar").textContent = caps.account.name.slice(0, 1);
  $("#version-chip").textContent = `权益版本 v${caps.resolution.version} · ${planKindLabel[caps.resolution.kind] || caps.resolution.kind}`;
  $("#plan-name").textContent = `${snapshot.plan_name} 能力集`;
  $("#plan-tagline").textContent = `${caps.current_plan.tagline} · 事件 ${caps.resolution.event_id}`;
  $("#plan-status").textContent = usage.period_end && new Date(usage.period_end) > new Date() ? "权益有效" : "待续费";
  $("#plan-price").textContent = `${fmtCurrency(caps.current_plan.price_cents, caps.billing.currency)} / ${caps.current_plan.period_days || 30} 天`;

  $("#remaining-percent").textContent = percent(remaining);
  $("#quota-ring").style.setProperty("--p", `${remaining}%`);
  $("#remaining-tokens").textContent = fmtNumber(usage.remaining_tokens);
  $("#period-text").textContent = `${fmtRange(usage.period_start, usage.period_end)} · 按请求时间取版本`;

  $("#metric-models").textContent = `${allowedModels.length} / ${caps.catalog.models.length}`;
  $("#metric-models-note").textContent = `${caps.catalog.models.length - allowedModels.length} 个模型被当前版本限制`;
  $("#metric-context").textContent = fmtTokens(snapshot.context_limit);
  $("#metric-tools").textContent = `${allowedTools.length} / ${caps.catalog.tools.length}`;
  $("#metric-tools-note").textContent = allowedTools.length === caps.catalog.tools.length ? "全部工具已授权" : "部分工具需更高套餐";
  $("#metric-concurrency").textContent = `${usage.active_tasks} / ${snapshot.concurrency}`;

  $("#capability-version").textContent = `v${caps.resolution.version}`;
  $("#models-count").textContent = `${allowedModels.length} 可用`;
  $("#tools-count").textContent = `${allowedTools.length} 可用`;
  $("#context-number").textContent = `${fmtNumber(snapshot.context_limit)} tokens`;
  $("#context-fill").style.width = `${Math.min(100, snapshot.context_limit / maxContext * 100)}%`;

  $("#quota-state").textContent = usage.remaining_tokens <= 0 ? "额度耗尽" : usage.percent_used >= 80 ? "接近上限" : "额度正常";
  $("#quota-remaining").textContent = fmtTokens(usage.remaining_tokens);
  $("#quota-used").textContent = fmtTokens(usage.used_tokens);
  $("#quota-total").textContent = fmtTokens(usage.included_tokens);
  $("#quota-fill").style.width = `${Math.min(100, usage.percent_used)}%`;
  $("#quota-fill").classList.toggle("danger", usage.percent_used >= 80);
  $("#quota-period").textContent = fmtRange(usage.period_start, usage.period_end);
  $("#quota-requests").textContent = `准入 ${usage.admitted_requests} · 拒绝 ${usage.denied_requests}`;

  $("#billing-status").textContent = caps.billing.status === "mock" ? "Mock" : caps.billing.status;
  $("#billing-plan").textContent = fmtCurrency(caps.billing.plan_price_cents, caps.billing.currency);
  $("#billing-usage").textContent = fmtCurrency(caps.billing.usage_cents, caps.billing.currency);
  $("#billing-tax").textContent = fmtCurrency(caps.billing.tax_cents, caps.billing.currency);
  $("#billing-id").textContent = caps.billing.invoice_id;
  $("#billing-total").textContent = fmtCurrency(caps.billing.total_cents, caps.billing.currency);
}

function renderCapabilities() {
  const caps = appState.caps;
  const snapshot = caps.resolution.snapshot;
  const modelList = $("#model-list");
  const toolList = $("#tool-list");

  modelList.innerHTML = caps.catalog.models.map((model) => {
    const allowed = snapshot.models.includes(model.id);
    return `
      <div class="model-item ${allowed ? "" : "locked"}">
        <span class="model-glyph">${escapeHTML(model.name.slice(0, 1).toUpperCase())}</span>
        <div><strong>${escapeHTML(model.name)}</strong><small>${escapeHTML(model.vendor)} · ${fmtTokens(model.context_limit)} ctx</small></div>
        <span class="model-tag ${allowed ? "" : "locked"}">${allowed ? "已授权" : "未授权"}</span>
      </div>`;
  }).join("");

  toolList.innerHTML = caps.catalog.tools.map((tool) => {
    const allowed = snapshot.tools.includes(tool.id);
    return `<span class="tool-chip ${allowed ? "" : "locked"}" title="${escapeHTML(tool.description)}">${escapeHTML(tool.name)}</span>`;
  }).join("");
}

function renderOptions() {
  const caps = appState.caps;
  const current = caps.current_plan;
  const container = $("#option-grid");
  const currentCard = `
    <article class="option-card current">
      <div class="panel-head" style="margin-bottom:8px">
        <div><h4>${escapeHTML(current.name)}</h4><div class="option-price"><strong>${fmtCurrency(current.price_cents, caps.billing.currency)}</strong> / ${current.period_days} 天</div></div>
        <span class="current-label">当前版本</span>
      </div>
      <div class="option-diffs">
        <span><b>${current.models.length} 个模型</b><b>${fmtTokens(current.context_limit)} ctx</b></span>
        <span><b>${current.tools.length} 个工具</b><b>并发 ${current.concurrency}</b></span>
        <span><b>${fmtTokens(current.included_tokens)} tokens</b><b>已生效</b></span>
      </div>
      <button class="btn light" type="button" disabled>正在使用</button>
    </article>`;

  const options = caps.options.map((option) => {
    const plan = option.plan;
    const diffs = [];
    if (option.removed_models.length) diffs.push(`<span class="loss"><span>移除模型</span><b>${escapeHTML(option.removed_models.join("、"))}</b></span>`);
    if (option.added_models.length) diffs.push(`<span class="gain"><span>新增模型</span><b>${escapeHTML(option.added_models.join("、"))}</b></span>`);
    if (option.lost_tools.length) diffs.push(`<span class="loss"><span>移除工具</span><b>${escapeHTML(option.lost_tools.join("、"))}</b></span>`);
    if (option.gained_tools.length) diffs.push(`<span class="gain"><span>新增工具</span><b>${escapeHTML(option.gained_tools.join("、"))}</b></span>`);
    if (option.context_delta) diffs.push(`<span><span>上下文</span><b class="${option.context_delta < 0 ? "loss" : "gain"}">${option.context_delta > 0 ? "+" : ""}${fmtTokens(option.context_delta)}</b></span>`);
    if (option.concurrency_delta) diffs.push(`<span><span>并发额度</span><b class="${option.concurrency_delta < 0 ? "loss" : "gain"}">${option.concurrency_delta > 0 ? "+" : ""}${option.concurrency_delta}</b></span>`);
    if (option.tokens_delta) diffs.push(`<span><span>包含 tokens</span><b class="${option.tokens_delta < 0 ? "loss" : "gain"}">${option.tokens_delta > 0 ? "+" : ""}${fmtTokens(option.tokens_delta)}</b></span>`);
    if (!diffs.length) diffs.push("<span><span>能力范围</span><b>保持不变</b></span>");
    const label = option.kind === "downgrade" ? `降级至 ${plan.name}` : `升级至 ${plan.name}`;
    return `
      <article class="option-card">
        <h4>${escapeHTML(plan.name)}</h4>
        <div class="option-price"><strong>${fmtCurrency(plan.price_cents, caps.billing.currency)}</strong> / ${plan.period_days} 天</div>
        <div class="option-diffs">${diffs.join("")}</div>
        <button class="btn ${option.Kind === "downgrade" ? "light" : "dark"}" type="button"
          data-change-kind="${option.kind}" data-change-plan="${escapeHTML(plan.id)}">${escapeHTML(label)}</button>
      </article>`;
  }).join("");
  container.innerHTML = currentCard + options;
}

function populatePickers() {
  const caps = appState.caps;
  if (!caps) return;
  const snapshot = caps.resolution.snapshot;
  const selectHTML = caps.catalog.models.map((model) => {
    const allowed = snapshot.models.includes(model.id);
    return `<option value="${escapeHTML(model.id)}">${escapeHTML(model.name)}${allowed ? "" : " · 当前未授权"}</option>`;
  }).join("");

  ["#request-model", "#task-model"].forEach((selector) => {
    const select = $(selector);
    if (!select) return;
    const previous = select.value;
    select.innerHTML = selectHTML;
    const valid = caps.catalog.models.some((model) => model.id === previous);
    if (valid) {
      select.value = previous;
    } else {
      select.value = snapshot.models[0] || caps.catalog.models[0]?.id || "";
    }
  });

  buildToolPicker("#request-tools", "request-tool");
  buildToolPicker("#task-tools", "task-tool");
}

function buildToolPicker(selector, prefix) {
  const container = $(selector);
  if (!container) return;
  const snapshot = appState.caps.resolution.snapshot;
  const previous = new Map();
  $$("input", container).forEach((input) => previous.set(input.value, input.checked));
  container.innerHTML = appState.caps.catalog.tools.map((tool) => {
    const allowed = snapshot.tools.includes(tool.id);
    const checked = previous.has(tool.id) ? previous.get(tool.id) : false;
    return `
      <div class="tool-choice ${allowed ? "" : "denied"}">
        <input type="checkbox" id="${prefix}-${escapeHTML(tool.id)}" value="${escapeHTML(tool.id)}" ${checked ? "checked" : ""}>
        <label for="${prefix}-${escapeHTML(tool.id)}" title="${escapeHTML(tool.description)}">${escapeHTML(tool.name)}${allowed ? "" : " · 未授权"}</label>
      </div>`;
  }).join("");
}

function selectedTools(selector) {
  return $$(`${selector} input:checked`).map((input) => input.value);
}

function refreshPlanActions() {
  const caps = appState.caps;
  const rollback = $("#rollback-btn");
  const renew = $("#renew-btn");
  rollback.disabled = !caps?.previous_event_id || appState.busy;
  renew.disabled = !caps || appState.busy;
  rollback.title = caps?.previous_event_id ? "恢复上一权益版本的额度并创建新快照" : "没有更早的权益版本";
}

async function submitRequest(event) {
  event.preventDefault();
  if (appState.busy) return;
  const button = $("#request-submit");
  const original = button.textContent;
  appState.busy = true;
  button.disabled = true;
  button.textContent = "正在校验权益…";
  try {
    const custom = $("#request-custom-time").checked;
    const requestedAt = custom ? inputToISO($("#request-at").value) : null;
    if (custom && !requestedAt) throw new Error("请选择有效的请求时间");
    const body = {
      model_id: $("#request-model").value,
      prompt: $("#request-prompt").value,
      context_tokens: Number($("#request-context").value || 0),
      estimated_tokens: Number($("#request-tokens").value || 0),
      tools: selectedTools("#request-tools"),
      actor: appState.caps.account.name,
      ...(requestedAt ? { requested_at: requestedAt } : {}),
    };
    const result = await api("/api/requests", { method: "POST", body: JSON.stringify(body) });
    renderRequestResult(result);
    toast(result.allowed ? "请求已通过当前权益版本准入" : `请求被拒绝：${reasonText(result.reason?.code)}`, result.allowed ? "ok" : "error");
    await loadAll({ quiet: true });
  } catch (error) {
    toast(error.message, "error");
  } finally {
    appState.busy = false;
    button.disabled = false;
    button.textContent = original;
  }
}

function renderRequestResult(result) {
  const container = $("#request-result");
  const request = result.request || {};
  const allowed = Boolean(result.allowed);
  const resolution = result.resolution?.snapshot || {};
  const reason = result.reason;
  const model = appState.caps.catalog.models.find((item) => item.id === request.model_id);
  const toolNames = (request.tools || []).map((id) => appState.caps.catalog.tools.find((tool) => tool.id === id)?.name || id);

  const details = reason?.details ? Object.entries(reason.details)
    .filter(([key]) => !["available_models", "available_tools"].includes(key))
    .map(([key, value]) => `
      <div><span>${escapeHTML(detailLabel[key] || key)}</span><strong>${escapeHTML(formatValue(value))}</strong></div>`).join("") : "";

  container.innerHTML = `
    <div class="result-content">
      <div class="result-banner ${allowed ? "" : "denied"}">
        <span class="result-symbol">${allowed ? "✓" : "!"}</span>
        <div>
          <h3>${allowed ? "请求准入通过" : "请求准入被拒绝"}</h3>
          <p>${escapeHTML(allowed ? "请求在解析到的权益快照内完成，并已写入本地用量账本。" : reason?.message || request.reason_message || "未返回具体原因")}</p>
          ${reason?.code ? `<span class="reason-code">${escapeHTML(reason.code)} · ${escapeHTML(reasonText(reason.code))}</span>` : ""}
        </div>
      </div>
      <div class="result-grid">
        <div class="result-cell"><span>命中权益版本</span><strong>v${request.resolved_version ?? "—"} · ${escapeHTML(resolution.plan_name || resolution.plan_id || "—")}</strong></div>
        <div class="result-cell"><span>权益事件</span><strong>${escapeHTML(request.resolved_event_id || "—")}</strong></div>
        <div class="result-cell"><span>模型</span><strong>${escapeHTML(model?.name || request.model_id || "—")}</strong></div>
        <div class="result-cell"><span>请求 / 上下文 tokens</span><strong>${fmtNumber(request.total_tokens)} / ${fmtNumber(request.context_tokens)}</strong></div>
        <div class="result-cell"><span>工具</span><strong>${escapeHTML(toolNames.join("、") || "无")}</strong></div>
        <div class="result-cell"><span>Trace ID</span><strong>${escapeHTML(request.trace_id || "—")}</strong></div>
      </div>
      ${details ? `<div class="reason-details">${details}</div>` : ""}
      ${request.mock_response ? `<div class="mock-response">${escapeHTML(request.mock_response)}</div>` : ""}
    </div>`;
}

function formatValue(value) {
  if (Array.isArray(value)) return value.join("、");
  if (value && typeof value === "object") return JSON.stringify(value);
  return String(value ?? "—");
}

async function resolveVersion() {
  const button = $("#resolve-btn");
  const at = inputToISO($("#resolve-at").value);
  button.disabled = true;
  try {
    const query = at ? `?at=${encodeURIComponent(at)}` : "";
    const result = await api(`/api/entitlements/resolve${query}`);
    renderResolution(result);
  } catch (error) {
    toast(error.message, "error");
  } finally {
    button.disabled = false;
  }
}

function renderResolution(result) {
  const container = $("#resolve-result");
  if (!result.found) {
    container.innerHTML = `<div class="resolver-event"><span>未解析到权益版本</span><strong>${escapeHTML(result.reason || "该时间没有对应事件")}</strong><small>${escapeHTML(fmtDate(result.requested_at, true))}</small></div>`;
    return;
  }
  const selected = eventCard(result.selected, "active", "命中版本");
  const previous = result.previous ? eventCard(result.previous, "", "前一版本") : "";
  const next = result.next ? eventCard(result.next, "next", "下一版本") : "";
  const usage = result.usage
    ? `<div class="resolver-event"><span>该时间点可用额度</span><strong>${fmtNumber(result.usage.remaining_tokens)} / ${fmtNumber(result.usage.included_tokens)} tokens</strong><small>运行中任务 ${result.usage.active_tasks} · 并发上限 ${result.usage.concurrency_limit}</small></div>`
    : "";
  container.innerHTML = selected + previous + usage + next;
}

function eventCard(event, className, label) {
  if (!event) return "";
  const snapshot = event.snapshot || {};
  return `
    <div class="resolver-event ${className}">
      <span>${label} · 生效 ${escapeHTML(fmtDate(event.effective_at, true))}</span>
      <strong>v${event.version} · ${escapeHTML(snapshot.plan_name || event.plan_id)} · ${escapeHTML(planKindLabel[event.kind] || event.kind)}</strong>
      <small>${escapeHTML(snapshot.models?.length || 0)} 模型 · ${fmtTokens(snapshot.context_limit)} ctx · ${snapshot.tools?.length || 0} 工具 · 并发 ${snapshot.concurrency} · ${fmtTokens(snapshot.included_tokens)} tokens</small>
    </div>`;
}

async function submitTask(event) {
  event.preventDefault();
  if (appState.busy) return;
  const button = $("#task-submit");
  const original = button.textContent;
  appState.busy = true;
  button.disabled = true;
  button.textContent = "正在锁定权益快照…";
  try {
    const body = {
      name: $("#task-name").value,
      model_id: $("#task-model").value,
      prompt: $("#task-name").value,
      context_tokens: Number($("#task-context").value || 0),
      estimated_tokens: Number($("#task-tokens").value || 0),
      tools: selectedTools("#task-tools"),
      duration_ms: Math.max(1, Number($("#task-duration").value || 1)) * 1000,
      actor: appState.caps.account.name,
    };
    const result = await api("/api/tasks", { method: "POST", body: JSON.stringify(body) });
    if (result.allowed) {
      toast(`任务已启动，锁定权益版本 v${result.task.resolved_version}`);
      await loadAll({ quiet: true });
    } else {
      toast(`任务未启动：${result.reason?.message || reasonText(result.reason?.code)}`, "error");
      await loadAll({ quiet: true });
    }
  } catch (error) {
    toast(error.message, "error");
  } finally {
    appState.busy = false;
    button.disabled = false;
    button.textContent = original;
  }
}

function renderTasks() {
  const caps = appState.caps;
  if (!caps) return;
  const container = $("#task-list");
  const tasks = caps.tasks || [];
  const running = tasks.filter((task) => task.status === "running").length;
  $("#task-count-badge").textContent = `${running} 运行中 · ${tasks.length} 个任务`;
  const concurrency = caps.resolution.snapshot.concurrency;
  $("#metric-concurrency").textContent = `${running} / ${concurrency}`;

  if (!tasks.length) {
    container.innerHTML = `<div class="empty-state"><span>◷</span><h3>暂无后台任务</h3><p>启动任务后会在这里显示启动快照与实时状态。</p></div>`;
    return;
  }
  container.innerHTML = tasks.map((task) => {
    const snapshot = task.startup_snapshot || {};
    const start = new Date(task.started_at).getTime();
    const finish = new Date(task.finish_at).getTime();
    const now = Date.now();
    const progress = task.status === "completed" ? 100 : Math.max(0, Math.min(100, (now - start) / Math.max(1, finish - start) * 100));
    const toolNames = (task.tools || []).map((id) => caps.catalog.tools.find((tool) => tool.id === id)?.name || id);
    return `
      <div class="task-item">
        <div class="task-head">
          <div>
            <h4>${escapeHTML(task.name)}</h4>
            <small>${escapeHTML(task.id)} · 启动于 ${escapeHTML(fmtDate(task.started_at, true))}</small>
          </div>
          <span class="task-state ${task.status}">${task.status === "running" ? "运行中" : "已完成"}</span>
        </div>
        <div class="task-meta">
          <span>启动快照 v${task.resolved_version}</span>
          <span>${escapeHTML(snapshot.plan_name || snapshot.plan_id)}</span>
          <span>${fmtTokens(snapshot.context_limit)} ctx</span>
          <span>并发 ${snapshot.concurrency}</span>
          <span>${fmtTokens(task.planned_tokens)} tokens</span>
          <span>${escapeHTML(toolNames.join("、") || "无工具")}</span>
        </div>
        <div class="task-progress"><i style="width:${progress}%"></i></div>
        <div class="task-snapshot"><b>快照隔离：</b>任务只使用 ${escapeHTML(task.resolved_event_id)}（v${task.resolved_version}）的额度与工具，套餐变化不中断执行。<span class="trace-mono"> ${escapeHTML(task.trace_id)}</span></div>
      </div>`;
  }).join("");
}

async function pollTasks() {
  if (document.hidden || !appState.caps) return;
  try {
    const result = await api("/api/tasks");
    if (result.tasks) {
      appState.caps.tasks = result.tasks;
      renderTasks();
    }
  } catch {
    // Polling failures are non-fatal; the next full refresh will surface them.
  }
}

function renderHistory() {
  const caps = appState.caps;
  if (!caps) return;
  const container = $("#history-timeline");
  const permissionsByEvent = new Map(
    (caps.permission_records || []).filter((item) => item.event_id).map((item) => [item.event_id, item]),
  );
  if (!caps.history.length) {
    container.innerHTML = `<div class="empty-state"><span>◇</span><h3>暂无权益事件</h3></div>`;
    return;
  }
  container.innerHTML = caps.history.map((event, index) => {
    const snapshot = event.snapshot || {};
    const permission = permissionsByEvent.get(event.id);
    const beforePlan = permission?.before?.plan_name || (index === caps.history.length - 1 ? "—" : "旧版本");
    const isCurrent = event.id === caps.resolution.event_id;
    const canRollback = !isCurrent && new Date(event.effective_at) <= new Date(caps.server_time);
    return `
      <div class="timeline-item">
        <span class="timeline-node ${escapeHTML(event.kind)}">${isCurrent ? "当前" : `v${event.version}`}</span>
        <div class="timeline-body">
          <div class="timeline-top">
            <div class="timeline-title">
              <h4>${escapeHTML(beforePlan)} → ${escapeHTML(snapshot.plan_name)}</h4>
              <span class="kind-tag">${escapeHTML(planKindLabel[event.kind] || event.kind)}</span>
              ${isCurrent ? '<span class="kind-tag">当前生效</span>' : ""}
            </div>
            <span class="timeline-time">${escapeHTML(fmtDate(event.effective_at, true))}</span>
          </div>
          <p class="timeline-reason">${escapeHTML(event.reason)}</p>
          <div class="timeline-chips">
            <span>${escapeHTML(event.id)}</span>
            <span>${snapshot.models?.length || 0} 模型</span>
            <span>${fmtTokens(snapshot.context_limit)} ctx</span>
            <span>${snapshot.tools?.length || 0} 工具</span>
            <span>并发 ${snapshot.concurrency}</span>
            <span>${fmtTokens(snapshot.included_tokens)} tokens</span>
            ${event.source_event_id ? `<span>来源 ${escapeHTML(event.source_event_id)}</span>` : ""}
          </div>
          <div class="timeline-actions">
            ${canRollback ? `<button class="text-btn" type="button" data-rollback-target="${escapeHTML(event.id)}">回退至此快照</button>` : ""}
            <button class="text-btn" type="button" data-resolve-at="${escapeHTML(event.effective_at)}">查看该时间点</button>
            <span class="trace-mono">${escapeHTML(event.trace_id)}</span>
          </div>
        </div>
      </div>`;
  }).join("");
}

function renderAudit() {
  const caps = appState.caps;
  if (!caps) return;
  const query = ($("#audit-search")?.value || "").trim().toLowerCase();
  const records = (caps.permission_records || []).filter((record) => {
    if (!query) return true;
    return [record.action, record.reason, record.trace_id, record.event_id, record.request_id,
      record.before?.plan_name, record.after?.plan_name, JSON.stringify(record.details || {})]
      .filter(Boolean).join(" ").toLowerCase().includes(query);
  });
  const body = $("#audit-body");
  if (!records.length) {
    body.innerHTML = `<tr><td colspan="4"><div class="empty-state"><span>⌕</span><h3>没有匹配的权限记录</h3><p>尝试其他原因码、套餐名或 Trace ID。</p></div></td></tr>`;
    return;
  }
  body.innerHTML = records.map((record) => {
    const before = record.before;
    const after = record.after;
    const denied = record.action.startsWith("request.denied") || record.action.startsWith("task.denied");
    const sameSnapshot = before && after && before.plan_id === after.plan_id &&
      before.included_tokens === after.included_tokens && before.context_limit === after.context_limit;
    const kindClass = denied ? "denied" : record.action.includes("downgrade") ? "downgrade" :
      record.action.includes("renewal") ? "renewal" : record.action.includes("rollback") ? "rollback" : "";
    const evidence = auditEvidence(record);
    return `
      <tr>
        <td>
          <div class="audit-action"><span class="audit-kind ${kindClass}"></span>${escapeHTML(actionLabel[record.action] || record.action)}</div>
          <span class="audit-time">${escapeHTML(fmtDate(record.at, true))} · ${escapeHTML(record.id)}</span>
        </td>
        <td>
          ${before && after ? `<div class="perm-change"><b>${escapeHTML(before.plan_name)}</b><i>→</i><span>${escapeHTML(after.plan_name)}</span></div>
            <div class="audit-evidence">${sameSnapshot ? "<span>额度快照不变 · 拒绝留痕</span>" : `<span>${fmtTokens(before.included_tokens)} → ${fmtTokens(after.included_tokens)} tokens</span><span>ctx ${fmtTokens(before.context_limit)} → ${fmtTokens(after.context_limit)}</span><span>并发 ${before.concurrency} → ${after.concurrency}</span>`}</div>`
            : `<div class="perm-change"><i>—</i><span>初始快照</span><b>${escapeHTML(after?.plan_name || "—")}</b></div>`}
        </td>
        <td><div class="audit-reason">${escapeHTML(record.reason)}</div><div class="audit-evidence">${evidence}</div></td>
        <td class="trace-cell">${escapeHTML(record.trace_id)}<span>${escapeHTML(record.event_id || "—")}${record.request_id ? ` · ${escapeHTML(record.request_id)}` : ""}</span></td>
      </tr>`;
  }).join("");
}

function auditEvidence(record) {
  if (!record.details) return "";
  const keys = ["reason_code", "requested_tokens", "remaining_tokens", "used_tokens", "active_tasks",
    "concurrency_limit", "context_tokens", "context_limit", "restored_from_event"];
  return keys.filter((key) => record.details[key] !== undefined && record.details[key] !== null)
    .map((key) => `<span>${escapeHTML(detailLabel[key] || key)}: ${escapeHTML(formatValue(record.details[key]))}</span>`).join("");
}

function initializeControls() {
  populatePickers();
  $("#resolve-at").value = localInputValue();
  $("#request-at").value = localInputValue();
  const requestWeb = $("#request-tool-web_search");
  if (requestWeb) requestWeb.checked = true;
  const taskFile = $("#task-tool-file_reader");
  if (taskFile) taskFile.checked = true;
  bindEvents();
  resolveVersion();
  updateActiveNav();
}

function bindEvents() {
  $("#refresh-btn").addEventListener("click", () => loadAll());
  $("#request-form").addEventListener("submit", submitRequest);
  $("#task-form").addEventListener("submit", submitTask);
  $("#resolve-btn").addEventListener("click", resolveVersion);
  $("#request-custom-time").addEventListener("change", (event) => {
    $("#request-at").disabled = !event.target.checked;
  });
  $("#renew-btn").addEventListener("click", () => {
    const caps = appState.caps;
    openChangeDialog("renewal", caps.current_plan.id, "");
  });
  $("#rollback-btn").addEventListener("click", () => {
    if (!appState.caps?.previous_event_id) return;
    openChangeDialog("rollback", "", appState.caps.previous_event_id);
  });
  $("#option-grid").addEventListener("click", (event) => {
    const trigger = event.target.closest("[data-change-kind]");
    if (!trigger) return;
    openChangeDialog(trigger.dataset.changeKind, trigger.dataset.changePlan, "");
  });
  $("#history-timeline").addEventListener("click", (event) => {
    const rollback = event.target.closest("[data-rollback-target]");
    if (rollback) {
      openChangeDialog("rollback", "", rollback.dataset.rollbackTarget);
      return;
    }
    const resolve = event.target.closest("[data-resolve-at]");
    if (resolve) {
      $("#resolve-at").value = localInputValue(resolve.dataset.resolveAt);
      document.getElementById("lab").scrollIntoView({ behavior: "smooth", block: "start" });
      resolveVersion();
    }
  });
  $("#audit-search").addEventListener("input", renderAudit);
  $("#dialog-close").addEventListener("click", closeChangeDialog);
  $("#dialog-cancel").addEventListener("click", closeChangeDialog);
  $("#change-form").addEventListener("submit", submitChange);
  $("#change-dialog").addEventListener("click", (event) => {
    if (event.target === $("#change-dialog")) closeChangeDialog();
  });
  window.addEventListener("scroll", updateActiveNav, { passive: true });
}

function openChangeDialog(kind, planID, targetEventID) {
  const caps = appState.caps;
  if (!caps || appState.busy) return;
  const current = caps.resolution.snapshot;
  const dialog = $("#change-dialog");
  $("#change-kind").value = kind;
  $("#change-plan").value = planID || "";
  $("#change-target").value = targetEventID || "";
  $("#change-at").value = "";
  $("#change-reason").value = kind === "rollback"
    ? "撤销误操作，恢复历史权益额度。"
    : kind === "renewal"
      ? "续费当前套餐并开启新账期。"
      : "调整套餐以匹配当前使用规模。";

  let title = "确认权益变更";
  let copy = "变更将以新的权益事件写入历史。";
  let kicker = "ENTITLEMENT CHANGE";
  let impact = "";
  let confirmText = "确认变更";

  if (kind === "rollback") {
    const target = caps.history.find((event) => event.id === targetEventID);
    if (!target) {
      toast("目标权益版本不存在", "error");
      return;
    }
    title = `回退至权益版本 v${target.version}`;
    copy = "恢复该事件的额度与能力，但不会删除或改写任何历史快照。";
    kicker = "ENTITLEMENT ROLLBACK";
    confirmText = "确认回退";
    impact = `
      <div><span>当前版本</span><strong>v${caps.resolution.version} · ${escapeHTML(current.plan_name)}</strong></div>
      <div><span>恢复来源</span><strong>v${target.version} · ${escapeHTML(target.snapshot.plan_name)}</strong></div>
      <div><span>恢复后额度</span><strong>${fmtTokens(target.snapshot.included_tokens)} tokens</strong></div>
      <div><span>恢复后能力</span><strong>${target.snapshot.models.length} 模型 · ${target.snapshot.tools.length} 工具 · 并发 ${target.snapshot.concurrency}</strong></div>`;
  } else if (kind === "renewal") {
    title = "续费并开启新账期";
    copy = "续费会重置本期用量计数，并生成独立权益快照。";
    kicker = "SUBSCRIPTION RENEWAL";
    confirmText = "确认续费";
    impact = `
      <div><span>续费套餐</span><strong>${escapeHTML(caps.current_plan.name)}</strong></div>
      <div><span>新账期</span><strong>生效时起 ${caps.current_plan.period_days} 天</strong></div>
      <div><span>包含额度</span><strong>${fmtTokens(current.included_tokens)} tokens</strong></div>
      <div><span>运行中任务</span><strong>${caps.usage.active_tasks} 个继续执行</strong></div>`;
  } else {
    const option = caps.options.find((item) => item.plan.id === planID);
    if (!option) {
      toast("套餐选项不存在", "error");
      return;
    }
    const plan = option.plan;
    title = `${kind === "downgrade" ? "降级" : "升级"}至 ${plan.name}`;
    copy = kind === "downgrade"
      ? "降级会立即收紧新请求的模型、上下文、工具与并发额度。"
      : "升级会立即放宽新请求的可用能力，并保留全部历史版本。";
    kicker = kind === "downgrade" ? "PLAN DOWNGRADE" : "PLAN UPGRADE";
    confirmText = `确认${kind === "downgrade" ? "降级" : "升级"}`;
    const losses = [...option.removed_models, ...option.lost_tools];
    impact = `
      <div><span>${escapeHTML(current.plan_name)} → ${escapeHTML(plan.name)}</span><strong>${fmtTokens(plan.included_tokens)} tokens / 月</strong></div>
      <div><span>上下文与并发</span><strong>${fmtTokens(plan.context_limit)} ctx · 并发 ${plan.concurrency}</strong></div>
      <div><span>授权模型</span><strong>${plan.models.length} 个</strong></div>
      <div><span>授权工具</span><strong>${plan.tools.length} 个</strong></div>
      ${losses.length ? `<div style="grid-column:1/-1"><span>将移除的能力</span><strong>${escapeHTML(losses.join("、"))}</strong></div>` : ""}`;
  }

  $("#dialog-kicker").textContent = kicker;
  $("#dialog-title").textContent = title;
  $("#dialog-copy").textContent = copy;
  $("#dialog-impact").innerHTML = impact;
  $("#dialog-confirm").textContent = confirmText;
  dialog.showModal();
}

function closeChangeDialog() {
  const dialog = $("#change-dialog");
  if (dialog.open) dialog.close();
}

async function submitChange(event) {
  event.preventDefault();
  if (appState.busy) return;
  const button = $("#dialog-confirm");
  const original = button.textContent;
  appState.busy = true;
  button.disabled = true;
  button.textContent = "正在写入权益事件…";
  try {
    const kind = $("#change-kind").value;
    const reason = $("#change-reason").value.trim();
    if (!reason) throw new Error("请填写变更原因，权限记录需要确定原因");
    const effectiveAt = inputToISO($("#change-at").value);
    const body = {
      kind,
      reason,
      actor: `${appState.caps.account.name}（账号所有者）`,
      ...(effectiveAt ? { effective_at: effectiveAt } : {}),
      ...(kind === "rollback"
        ? { target_event_id: $("#change-target").value }
        : { plan_id: $("#change-plan").value }),
    };
    const result = await api("/api/entitlements/change", { method: "POST", body: JSON.stringify(body) });
    closeChangeDialog();
    const suffix = new Date(result.event.effective_at) > new Date() ? "（已排期）" : "";
    toast(`权益事件 v${result.event.version} 已写入${suffix}`);
    await loadAll({ quiet: true });
  } catch (error) {
    toast(error.message, "error");
  } finally {
    appState.busy = false;
    button.disabled = false;
    button.textContent = original;
    refreshPlanActions();
  }
}

function updateActiveNav() {
  const sections = ["overview", "lab", "tasks", "history", "audit"];
  let active = sections[0];
  for (const id of sections) {
    const section = document.getElementById(id);
    if (section && section.getBoundingClientRect().top <= 150) active = id;
  }
  $$(".nav a").forEach((link) => {
    link.classList.toggle("active", link.getAttribute("href") === `#${active}`);
  });
}

bindEvents();
loadAll();
setInterval(pollTasks, 2000);
