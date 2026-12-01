"use strict";

const state = {
  metrics: [],
  assets: [],
  selectedMetric: null,
  currentChange: null,
};

const $ = (sel) => document.querySelector(sel);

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

function toast(message, isError = false) {
  const el = $("#toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " error" : "");
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 3600);
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function currentVersion(metric) {
  return metric.versions.find((v) => v.version === metric.currentVersion)
    || metric.versions[metric.versions.length - 1];
}

async function loadMetrics() {
  state.metrics = await api("/api/metrics");
  state.assets = await api("/api/assets");
  renderMetricList();
  renderAssetsTab();
  loadReviewTasks();
  loadChangesTab();
}

function renderMetricList() {
  $("#metric-list").innerHTML = state.metrics.map((m) => {
    const v = currentVersion(m);
    const selected = state.selectedMetric?.id === m.id ? " selected" : "";
    return `
      <div class="metric-card${selected}" data-id="${m.id}">
        <span class="ver">当前 v${m.currentVersion}</span>
        <div class="name">${escapeHTML(m.name)}</div>
        <div class="meta">${escapeHTML(m.category)} · 负责人 ${escapeHTML(v.owner)} · 共 ${m.versions.length} 个历史版本</div>
      </div>`;
  }).join("");
  document.querySelectorAll(".metric-card").forEach((card) => {
    card.addEventListener("click", () => selectMetric(card.dataset.id));
  });
}

function selectMetric(id) {
  state.selectedMetric = state.metrics.find((m) => m.id === id);
  renderMetricList();
  renderDraftForm();
  $("#draft-panel").hidden = false;
  $("#draft-panel").scrollIntoView({ behavior: "smooth" });
}

const DRAFT_FIELDS = [
  { key: "formula", label: "计算公式", textarea: true },
  { key: "scope", label: "统计范围", textarea: true },
  { key: "timeWindow", label: "时间窗", textarea: false },
  { key: "description", label: "口径描述", textarea: true },
  { key: "owner", label: "负责人", textarea: false },
];

function renderDraftForm() {
  const metric = state.selectedMetric;
  const v = currentVersion(metric);
  $("#draft-metric").textContent = `${metric.name} · 旧版 v${v.version}`;
  const rows = DRAFT_FIELDS.map((f) => `
    <div class="field-row">
      <div class="label">${f.label}</div>
      <div class="cell old">${escapeHTML(v[f.key])}</div>
      ${f.textarea
        ? `<textarea class="cell" name="${f.key}" rows="2">${escapeHTML(v[f.key])}</textarea>`
        : `<input class="cell" name="${f.key}" value="${escapeHTML(v[f.key])}" />`}
    </div>`).join("");
  $("#compare-grid").innerHTML =
    `<div class="field-row">
       <div></div><div class="col-head">旧版口径（v${v.version}，只读）</div>
       <div class="col-head">新版口径（可编辑）</div>
     </div>` + rows;
  const today = new Date();
  today.setDate(today.getDate() + 7);
  $("#draft-form").elements.effectiveAt.value = today.toISOString().slice(0, 10);
}

$("#reset-draft").addEventListener("click", () => {
  if (state.selectedMetric) renderDraftForm();
});

$("#draft-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const form = ev.target;
  const payload = {
    metricId: state.selectedMetric.id,
    submittedBy: form.elements.submittedBy.value || "分析员",
    draft: {
      formula: form.elements.formula.value,
      scope: form.elements.scope.value,
      timeWindow: form.elements.timeWindow.value,
      description: form.elements.description.value,
      owner: form.elements.owner.value,
      note: form.elements.note.value,
      effectiveAt: form.elements.effectiveAt.value,
    },
  };
  try {
    state.currentChange = await api("/api/changes", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    renderResult();
    $("#result-panel").hidden = false;
    $("#result-panel").scrollIntoView({ behavior: "smooth" });
    toast("分析完成：已生成前后对照与影响清单");
  } catch (err) {
    toast(err.message, true);
  }
});

const STATUS_TEXT = {
  analyzing: "分析中（可排除误报）",
  reviewing: "复核中",
  approved: "已通过",
  rejected: "已驳回",
};

const TYPE_TEXT = { chart: "图表", report: "报表", automation: "自动化任务" };

function renderResult() {
  const change = state.currentChange;
  $("#change-status").textContent = `${change.id} · ${STATUS_TEXT[change.status] || change.status}`;
  $("#change-status").className = `badge status-${change.status}`;

  $("#explanations").innerHTML = change.explanations
    .map((text) => `<div class="explain-item">🤖 ${escapeHTML(text)}</div>`)
    .join("");

  const diffRows = change.diffs.map((d) => `
    <tr class="${d.changed ? "changed" : ""} ${d.excluded ? "excluded" : ""}">
      <td>${escapeHTML(d.label)}${d.changed ? ' <span class="tag chart">变化</span>' : ""}
          ${d.excluded ? '<span class="tag excluded">误报已排除</span>' : ""}</td>
      <td>${escapeHTML(d.oldValue)}</td>
      <td>${escapeHTML(d.newValue)}</td>
      <td>${renderExcludeControl("field", d.field, d.excluded, d.excludeReason, change.status)}</td>
    </tr>`).join("");
  $("#diff-table").innerHTML = `
    <table>
      <thead><tr><th>口径字段</th><th>修改前</th><th>修改后</th><th style="width:150px">误报处理</th></tr></thead>
      <tbody>${diffRows}</tbody>
    </table>`;

  const impactRows = change.impacts.map((item) => `
    <tr class="${item.excluded ? "excluded" : ""}">
      <td>
        <span class="tag ${item.assetType}">${TYPE_TEXT[item.assetType] || item.assetType}</span>
        ${item.published ? '<span class="tag published">已发布·旧快照</span>' : '<span class="tag draft">未发布</span>'}
        ${item.published ? `<span class="tag pending">待重发 v${item.snapshotVer}→v${change.newVersion || "新"}</span>` : ""}
        <div><strong>${escapeHTML(item.assetName)}</strong> <span class="mono muted">${item.assetId}</span></div>
        <div class="muted">${escapeHTML(item.path)}</div>
      </td>
      <td>${escapeHTML(item.owner)}</td>
      <td>${item.backfill ? renderBackfill(item.backfill) : '<span class="muted">无需补数</span>'}</td>
      <td>${renderExcludeControl("impact", item.assetId, item.excluded, item.excludeReason, change.status)}</td>
    </tr>`).join("");
  $("#impact-table").innerHTML = `
    <table>
      <thead><tr><th>受影响产物</th><th>负责人</th><th>需要补数的时间段</th><th style="width:150px">误报处理</th></tr></thead>
      <tbody>${impactRows}</tbody>
    </table>`;

  const lockActions = change.status !== "analyzing";
  $("#confirm-actions").innerHTML = lockActions
    ? `<span class="muted">该变更单已确认，复核任务 ${escapeHTML(change.reviewTaskId || "-")} 已生成，误报标记与确认操作已锁定。</span>`
    : `<button class="primary" id="confirm-btn">确认变更并生成复核任务</button>`;
  if (!lockActions) {
    $("#confirm-btn").addEventListener("click", confirmChange);
  }
  bindExcludeButtons();
}

function renderBackfill(bf) {
  return `<div class="backfill">
      <strong class="mono">${bf.start} ~ ${bf.end}</strong>
      <div class="muted">${escapeHTML(bf.reason)}</div>
    </div>`;
}

function renderExcludeControl(target, key, excluded, reason, status) {
  if (status !== "analyzing") {
    return excluded
      ? `<span class="tag excluded">已排除</span><div class="muted">${escapeHTML(reason || "")}</div>`
      : '<span class="muted">已锁定</span>';
  }
  return excluded
    ? `<button class="small" data-action="restore" data-target="${target}" data-key="${escapeHTML(key)}">恢复</button>
       <div class="muted">${escapeHTML(reason || "")}</div>`
    : `<button class="small danger" data-action="exclude" data-target="${target}" data-key="${escapeHTML(key)}">标记误报</button>`;
}

function bindExcludeButtons() {
  document.querySelectorAll("[data-action='exclude'], [data-action='restore']").forEach((btn) => {
    btn.addEventListener("click", () => handleExclude(btn));
  });
}

async function handleExclude(btn) {
  const exclude = btn.dataset.action === "exclude";
  let reason = "";
  if (exclude) {
    reason = prompt("请输入误报排除原因（可留空）") ?? "";
  }
  try {
    state.currentChange = await api(`/api/changes/${state.currentChange.id}/exclude`, {
      method: "POST",
      body: JSON.stringify({
        target: btn.dataset.target,
        key: btn.dataset.key,
        exclude,
        reason,
      }),
    });
    renderResult();
    toast(exclude ? "已标记为误报并重新计算影响" : "已恢复该条目");
  } catch (err) {
    toast(err.message, true);
  }
}

async function loadReviewTasks() {
  const tasks = await api("/api/review-tasks");
  $("#tab-reviews").innerHTML = tasks.length === 0
    ? '<p class="muted">暂无复核任务。确认一条口径变更后将自动生成。</p>'
    : tasks.map((t) => `
      <div class="review-card">
        <div class="title">${escapeHTML(t.title)} <span class="badge status-${t.status}">${STATUS_TEXT[t.status] || t.status}</span></div>
        <div class="muted">${t.id} · 变更单 ${escapeHTML(t.changeId)} · 创建于 ${new Date(t.createdAt).toLocaleString("zh-CN")}</div>
        <div style="margin-top:6px">复核负责人：${t.assignees.map(escapeHTML).join("、") || "—"}</div>
        ${t.backfills.length ? `<div style="margin-top:6px">补数时间段：
          ${t.backfills.map((b) => `<span class="backfill mono">${b.start} ~ ${b.end}</span>`).join(" ")}</div>` : ""}
        <ul class="checkpoints">${t.checkpoints.map((c) => `<li>${escapeHTML(c)}</li>`).join("")}</ul>
        ${t.status === "reviewing"
          ? `<button class="small primary" data-task="${t.id}">复核通过</button>`
          : `<span class="tag published">已于 ${new Date(t.doneAt).toLocaleString("zh-CN")} 完成</span>`}
      </div>`).join("");
  document.querySelectorAll("[data-task]").forEach((btn) => {
    btn.addEventListener("click", () => completeReview(btn.dataset.task));
  });
}

async function completeReview(taskId) {
  try {
    await api(`/api/review-tasks/${taskId}/complete`, { method: "POST" });
    await loadReviewTasks();
    await loadChangesTab();
    toast("复核已通过，变更单状态已更新");
  } catch (err) {
    toast(err.message, true);
  }
}

async function loadChangesTab() {
  const changes = await api("/api/changes");
  $("#tab-changes").innerHTML = changes.length === 0
    ? '<p class="muted">暂无历史变更单。</p>'
    : changes.map((c) => {
      const changedFields = c.diffs.filter((d) => d.changed && !d.excluded)
        .map((d) => d.label).join("、") || "无实质变化";
      const excludedCount = c.diffs.filter((d) => d.excluded).length
        + c.impacts.filter((i) => i.excluded).length;
      return `
      <div class="change-card">
        <div class="title">${escapeHTML(c.metricName)}
          <span class="badge status-${c.status}">${STATUS_TEXT[c.status] || c.status}</span></div>
        <div class="muted">${c.id} · v${c.oldVersion} → v${c.newVersion || "待生成"} ·
          提交人 ${escapeHTML(c.submittedBy)} · ${new Date(c.createdAt).toLocaleString("zh-CN")}</div>
        <div style="margin-top:6px">变化字段：${escapeHTML(changedFields)}</div>
        <div class="muted">受影响产物 ${c.impacts.length} 个 · 误报排除 ${excludedCount} 项 ·
          复核任务 ${escapeHTML(c.reviewTaskId || "未生成")}</div>
      </div>`;
    }).join("");
}

function renderAssetsTab() {
  const metricName = (id) => state.metrics.find((m) => m.id === id)?.name || id;
  $("#tab-assets").innerHTML = `
    <table>
      <thead><tr><th>产物</th><th>类型</th><th>负责人</th><th>引用指标与口径快照</th><th>发布状态</th><th>操作</th></tr></thead>
      <tbody>${state.assets.map((a) => `
        <tr>
          <td><strong>${escapeHTML(a.name)}</strong>
            <div class="muted mono">${a.id} · ${escapeHTML(a.path)}</div></td>
          <td><span class="tag ${a.type}">${TYPE_TEXT[a.type] || a.type}</span></td>
          <td>${escapeHTML(a.owner)}</td>
          <td>${a.metricRefs.map((ref) => {
            const snap = a.snapshotVersion?.[ref];
            const metric = state.metrics.find((m) => m.id === ref);
            const stale = a.published && snap && metric && snap < metric.currentVersion;
            return `<div>${escapeHTML(metricName(ref))}：
              <span class="mono ${stale ? "" : "muted"}">v${snap ?? "—"}${stale ? "（旧）" : ""}</span></div>`;
          }).join("")}</td>
          <td>${a.published
            ? `<span class="tag published">已发布</span>${a.pendingRepublish ? '<span class="tag pending">待重新发布</span>' : ""}`
            : '<span class="tag draft">未发布</span>'}</td>
          <td>${a.pendingRepublish
            ? `<button class="small primary" data-republish="${a.id}">重新发布</button>`
            : '<span class="muted">—</span>'}</td>
        </tr>`).join("")}
      </tbody>
    </table>`;
  document.querySelectorAll("[data-republish]").forEach((btn) => {
    btn.addEventListener("click", () => republish(btn.dataset.republish));
  });
}

async function republish(assetId) {
  try {
    await api(`/api/assets/${assetId}/republish`, { method: "POST" });
    state.assets = await api("/api/assets");
    renderAssetsTab();
    toast("已重新发布，口径快照升级到当前版本");
  } catch (err) {
    toast(err.message, true);
  }
}

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    tab.classList.add("active");
    document.querySelectorAll(".tab-body").forEach((body) => { body.hidden = true; });
    $(`#tab-${tab.dataset.tab}`).hidden = false;
  });
});

loadMetrics().catch((err) => toast(err.message, true));

async function confirmChange() {
  const activeImpacts = state.currentChange.impacts.filter((i) => !i.excluded).length;
  if (!confirm(`确认后将写入指标新版本，向 ${activeImpacts} 个受影响产物传播并生成复核任务。是否继续？`)) {
    return;
  }
  try {
    const result = await api(`/api/changes/${state.currentChange.id}/confirm`, { method: "POST" });
    state.currentChange = result.change;
    renderResult();
    await loadMetrics();
    await loadReviewTasks();
    await loadChangesTab();
    toast(`已确认：新版本 v${result.change.newVersion}，复核任务 ${result.reviewTask.id} 已生成`);
  } catch (err) {
    toast(err.message, true);
  }
}
