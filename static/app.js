const state = { weeks: [], summary: null, dataVersion: null, specVersion: null };

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await resp.json();
  return { ok: resp.ok, status: resp.status, body };
}

function showBanner(msg, isInfo) {
  const el = $("#banner");
  el.textContent = msg;
  el.classList.toggle("info", !!isInfo);
  el.classList.remove("hidden");
}

function hideBanner() {
  $("#banner").classList.add("hidden");
}

async function loadWeeks() {
  const { body } = await api("/api/weeks");
  state.weeks = body.weeks;
  state.dataVersion = body.dataVersion;
  state.specVersion = body.specVersion;
  const opts = state.weeks
    .map((w) => `<option value="${w.week}">${w.week}（${w.start} ~ ${w.end}）</option>`)
    .join("");
  $("#this-week").innerHTML = opts;
  $("#last-week").innerHTML = opts;
  if (state.weeks.length >= 2) {
    $("#this-week").value = state.weeks[state.weeks.length - 1].week;
    $("#last-week").value = state.weeks[state.weeks.length - 2].week;
  }
  renderVersionBadges();
}

function renderVersionBadges() {
  const parts = [`数据版本 v${state.dataVersion}`, `口径版本 v${state.specVersion}`];
  if (state.summary) {
    parts.push(`摘要基于 数据 v${state.summary.dataVersion} / 口径 v${state.summary.specVersion}`);
  }
  $("#version-badges").innerHTML = parts.map((p) => `<span class="badge">${p}</span>`).join("");
}

async function loadSummary() {
  const { body } = await api("/api/summary");
  state.summary = body.summary;
  render();
}

async function generate() {
  hideBanner();
  const { ok, body } = await api("/api/summary/generate", {
    method: "POST",
    body: JSON.stringify({ thisWeek: $("#this-week").value, lastWeek: $("#last-week").value }),
  });
  if (!ok) {
    state.summary = body.summary || state.summary; // 失败时保留上一版结论
    showBanner(`生成失败：${body.error}（当前数据版本 v${body.dataVersion}），已保留上一版结论`);
  } else {
    state.summary = body.summary;
  }
  render();
}

async function recompute() {
  hideBanner();
  const { body } = await api("/api/summary/recompute", { method: "POST" });
  state.summary = body.summary || state.summary;
  if (body.error) {
    showBanner(`重算失败：${body.error}（数据版本 v${body.dataVersion}），已保留上一版结论`);
  } else if (state.summary && state.summary.notice) {
    showBanner(state.summary.notice, true);
  } else {
    showBanner(`已重算 ${body.recomputed} 个受影响段落，其余段落保留旧分析结论`, true);
  }
  render();
}

async function save() {
  if (!state.summary) return;
  const sections = state.summary.sections.map((sec) => ({
    metricId: sec.metricId,
    analysis: document.querySelector(`textarea[data-metric="${sec.metricId}"]`).value,
  }));
  const { ok, body } = await api("/api/summary", { method: "PUT", body: JSON.stringify({ sections }) });
  if (ok) {
    state.summary = body.summary;
    showBanner("已保存编辑", true);
    render();
  } else {
    showBanner(`保存失败：${body.error}`);
  }
}

const GROUPS = [
  { key: "up", label: "上升项目" },
  { key: "down", label: "下降项目" },
  { key: "flat", label: "持平项目" },
];

function fmtNum(v) {
  return v.toLocaleString("zh-CN", { maximumFractionDigits: 2 });
}

function render() {
  const sum = state.summary;
  renderVersionBadges();
  $("#btn-recompute").disabled = !sum;
  $("#btn-save").disabled = !sum;
  const main = $("#summary");
  main.innerHTML = "";
  if (!sum) {
    $("#period").textContent = "请选择本周与上周后点击“生成摘要”。";
    return;
  }
  $("#period").textContent = sum.period + (sum.updatedAt ? `　更新于 ${new Date(sum.updatedAt).toLocaleString("zh-CN")}` : "");
  if (sum.stale) {
    showBanner("指标口径或数据版本已变化，摘要已过期，建议重算受影响段落", true);
  }
  const maxAbs = Math.max(...sum.sections.map((s) => Math.abs(s.changePct)));
  for (const group of GROUPS) {
    const secs = sum.sections.filter((s) => s.trend === group.key);
    if (secs.length === 0) continue;
    const title = document.createElement("h2");
    title.className = `group-title ${group.key}`;
    title.textContent = `${group.label}（${secs.length}）`;
    main.appendChild(title);
    for (const sec of secs) {
      main.appendChild(renderSection(sec, Math.abs(sec.changePct) === maxAbs && maxAbs > 1));
    }
  }
}

function renderSection(sec, isBiggest) {
  const node = $("#section-tpl").content.cloneNode(true);
  const card = node.querySelector(".section-card");
  card.classList.toggle("stale", sec.stale);
  node.querySelector(".metric-name").textContent = sec.name;
  node.querySelector(".stale").classList.toggle("hidden", !sec.stale);
  node.querySelector(".edited").classList.toggle("hidden", !sec.edited);
  node.querySelector(".biggest").classList.toggle("hidden", !isBiggest);
  const sign = sec.changePct > 0 ? "+" : "";
  node.querySelector(".numbers").innerHTML =
    `本周 <b>${fmtNum(sec.this)}</b> ${sec.unit}　上周 ${fmtNum(sec.last)} ${sec.unit}` +
    `　<span class="pct-${sec.trend}">${sign}${sec.changePct}%</span>`;
  const ta = node.querySelector("textarea");
  ta.value = sec.analysis;
  ta.dataset.metric = sec.metricId;
  return node;
}

$("#btn-generate").addEventListener("click", generate);
$("#btn-recompute").addEventListener("click", recompute);
$("#btn-save").addEventListener("click", save);

(async function init() {
  await loadWeeks();
  await loadSummary();
})();
