const CATEGORY_NAMES = { delay: "延期", dependency: "依赖", resource: "资源" };
const LEVEL_NAMES = { high: "高", medium: "中", low: "低" };
const STATUS_NAMES = { open: "待确认", confirmed: "已确认", ignored: "已忽略" };
const SOURCE_NAMES = { task_update: "任务更新", meeting_summary: "会议摘要" };

const listEl = document.getElementById("risk-list");
const emptyEl = document.getElementById("empty");
const countEl = document.getElementById("count");

function filterParams() {
  const p = new URLSearchParams();
  const c = document.getElementById("f-category").value;
  const l = document.getElementById("f-level").value;
  const s = document.getElementById("f-status").value;
  if (c) p.set("category", c);
  if (l) p.set("level", l);
  if (s) p.set("status", s);
  if (document.getElementById("f-conflict").checked) p.set("conflict", "true");
  if (document.getElementById("f-stale").checked) p.set("stale", "true");
  return p.toString();
}

async function api(path, options) {
  const res = await fetch(path, options);
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || ("请求失败: " + res.status));
  }
  return res.json();
}

async function loadRisks() {
  const risks = await api("/api/risks?" + filterParams());
  countEl.textContent = "共 " + risks.length + " 项";
  emptyEl.hidden = risks.length > 0;
  listEl.innerHTML = "";
  risks.forEach((r) => listEl.appendChild(renderRisk(r)));
}

function fmtTime(iso) {
  const d = new Date(iso);
  return d.toLocaleString("zh-CN", { hour12: false });
}

function badge(text, cls) {
  const b = document.createElement("span");
  b.className = "badge " + cls;
  b.textContent = text;
  return b;
}

function renderRisk(r) {
  const card = document.createElement("div");
  card.className = "risk-card level-" + r.level;

  const head = document.createElement("div");
  head.className = "risk-head";
  const title = document.createElement("span");
  title.className = "title";
  title.textContent = r.id + " · " + r.title;
  head.appendChild(title);
  head.appendChild(badge(CATEGORY_NAMES[r.category] || r.category, ""));
  head.appendChild(badge("等级:" + (LEVEL_NAMES[r.level] || r.level), "level-" + r.level));
  head.appendChild(badge(STATUS_NAMES[r.status] || r.status, "status-" + r.status));
  if (r.conflict) head.appendChild(badge("信号冲突", "warn"));
  if (r.stale) head.appendChild(badge("证据过期", "warn"));
  if (r.needsReconfirm) head.appendChild(badge("待重新确认", "warn"));
  card.appendChild(head);

  const sug = document.createElement("div");
  sug.className = "suggestion";
  sug.textContent = "建议动作:" + r.suggestion;
  card.appendChild(sug);

  const signals = document.createElement("div");
  signals.className = "signals";
  r.signals.forEach((s) => {
    const row = document.createElement("div");
    row.className = "signal" + (s.stale ? " stale" : "");
    const meta = document.createElement("span");
    meta.className = "meta";
    meta.textContent =
      "[" + (SOURCE_NAMES[s.source] || s.source) + " · " + (s.ref || "-") +
      " · " + fmtTime(s.at) + " · 等级:" + (LEVEL_NAMES[s.level] || s.level) + "]";
    row.appendChild(meta);
    row.appendChild(document.createTextNode(s.evidence));
    if (s.stale) {
      const tag = document.createElement("span");
      tag.className = "stale-tag";
      tag.textContent = "(证据已过期,仍并列保留)";
      row.appendChild(tag);
    }
    signals.appendChild(row);
  });
  card.appendChild(signals);

  const actions = document.createElement("div");
  actions.className = "risk-actions";
  const owner = document.createElement("span");
  owner.className = "owner";
  owner.textContent = r.owner ? "负责人:" + r.owner : "未指派负责人";
  actions.appendChild(owner);

  const confirmBtn = document.createElement("button");
  confirmBtn.textContent = "确认";
  confirmBtn.onclick = () => act("/api/risks/" + r.id + "/confirm");
  actions.appendChild(confirmBtn);

  const ignoreBtn = document.createElement("button");
  ignoreBtn.className = "ghost";
  ignoreBtn.textContent = "忽略";
  ignoreBtn.onclick = () => act("/api/risks/" + r.id + "/ignore");
  actions.appendChild(ignoreBtn);

  if (r.status === "ignored") {
    const reopenBtn = document.createElement("button");
    reopenBtn.className = "ghost";
    reopenBtn.textContent = "重新打开";
    reopenBtn.onclick = () => act("/api/risks/" + r.id + "/reopen");
    actions.appendChild(reopenBtn);
  }

  const ownerInput = document.createElement("input");
  ownerInput.type = "text";
  ownerInput.placeholder = "负责人姓名";
  actions.appendChild(ownerInput);
  const assignBtn = document.createElement("button");
  assignBtn.className = "ghost";
  assignBtn.textContent = "指派";
  assignBtn.onclick = () => {
    const name = ownerInput.value.trim();
    if (!name) return;
    act("/api/risks/" + r.id + "/assign", { owner: name });
  };
  actions.appendChild(assignBtn);
  card.appendChild(actions);
  return card;
}

async function act(path, body) {
  try {
    await api(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    });
    await loadRisks();
  } catch (e) {
    alert(e.message);
  }
}

document.getElementById("ingest-btn").onclick = async () => {
  const msg = document.getElementById("ingest-msg");
  msg.textContent = "";
  const payload = {
    kind: document.getElementById("ingest-kind").value,
    ref: document.getElementById("ingest-ref").value.trim(),
    text: document.getElementById("ingest-text").value.trim(),
  };
  if (!payload.text) {
    msg.textContent = "请先填写内容";
    return;
  }
  try {
    const res = await api("/api/ingest", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    msg.textContent = "识别出 " + res.count + " 项风险";
    document.getElementById("ingest-text").value = "";
    await loadRisks();
  } catch (e) {
    msg.textContent = e.message;
  }
};

const DEMO = [
  {
    kind: "task_update",
    ref: "TASK-101",
    text: "支付模块联调延期 3 天,测试排期需要顺延。登录接口开发进度正常。",
  },
  {
    kind: "meeting_summary",
    ref: "周会-1202",
    text: "数据组反馈报表接口依赖第三方未交付,目前阻塞。前端人手不足,两名成员请假,资源紧张。",
  },
  {
    kind: "task_update",
    ref: "TASK-101",
    text: "支付模块联调严重延期,可能影响整体交付。",
  },
];

document.getElementById("demo-btn").onclick = async () => {
  const msg = document.getElementById("ingest-msg");
  for (const d of DEMO) {
    await api("/api/ingest", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(d),
    });
  }
  msg.textContent = "示例数据已导入";
  await loadRisks();
};

["f-category", "f-level", "f-status", "f-conflict", "f-stale"].forEach((id) => {
  document.getElementById(id).addEventListener("change", loadRisks);
});

loadRisks();
