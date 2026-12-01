const listEl = document.getElementById("question-list");
const importMsg = document.getElementById("import-msg");
let currentFilter = "all";

const EVENT_LABELS = {
  raised: "提出",
  answered: "答复",
  closed: "关闭",
  reopened: "重新打开",
  restored: "恢复",
};

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function fmtTime(iso) {
  const d = new Date(iso);
  return d.toLocaleString("zh-CN", { hour12: false });
}

function esc(s) {
  const div = document.createElement("div");
  div.textContent = s == null ? "" : String(s);
  return div.innerHTML;
}

async function loadQuestions() {
  const questions = await api("/api/questions");
  render(questions);
}

function render(questions) {
  const visible = questions.filter(
    (q) => currentFilter === "all" || q.status === currentFilter
  );
  if (visible.length === 0) {
    listEl.innerHTML = '<div class="empty">暂无问题，请先导入会议记录。</div>';
    return;
  }
  listEl.innerHTML = "";
  for (const q of visible) {
    listEl.appendChild(renderQuestion(q));
  }
}

function renderQuestion(q) {
  const div = document.createElement("div");
  div.className = "q";
  const statusLabel = q.status === "open" ? "待办" : "已关闭";

  const head = document.createElement("div");
  head.className = "q-head";
  head.innerHTML =
    `<span class="q-text">${esc(q.text)}</span>` +
    `<span class="badge ${q.status}">${statusLabel}</span>` +
    (q.owner ? `<span class="owner">负责人：${esc(q.owner)}</span>` : "");
  div.appendChild(head);

  if (q.excerpt) {
    const ex = document.createElement("div");
    ex.className = "excerpt";
    ex.textContent = "原文依据：" + q.excerpt;
    div.appendChild(ex);
  }

  const actions = document.createElement("div");
  actions.className = "actions";
  if (q.status === "open") {
    const input = document.createElement("input");
    input.type = "text";
    input.placeholder = "输入答复…";
    const answerBtn = button("提交答复", async () => {
      if (!input.value.trim()) return;
      await api(`/api/questions/${q.id}/answer`, {
        method: "POST",
        body: JSON.stringify({ answer: input.value.trim() }),
      });
      await loadQuestions();
    });
    const closeBtn = button("标记关闭", () => act(q.id, "close"), "btn-close");
    actions.append(input, answerBtn, closeBtn);
  } else {
    const reopenBtn = button("重新打开", () => act(q.id, "reopen"), "btn-reopen");
    const restoreBtn = button("恢复", () => act(q.id, "restore"), "btn-restore");
    actions.append(reopenBtn, restoreBtn);
  }
  div.appendChild(actions);

  const history = document.createElement("details");
  history.className = "history";
  const items = (q.history || [])
    .map((e) => {
      const parts = [`<span class="t">${fmtTime(e.at)}</span><b>${EVENT_LABELS[e.type] || e.type}</b>`];
      if (e.meeting) parts.push(`会议：${esc(e.meeting)}`);
      if (e.excerpt) parts.push(`依据：${esc(e.excerpt)}`);
      if (e.answer) parts.push(`答复：${esc(e.answer)}`);
      if (e.note) parts.push(esc(e.note));
      return `<li>${parts.join("　")}</li>`;
    })
    .join("");
  history.innerHTML = `<summary>历史记录（${(q.history || []).length} 条）</summary><ul>${items}</ul>`;
  div.appendChild(history);

  return div;
}

function button(label, onClick, cls) {
  const b = document.createElement("button");
  b.textContent = label;
  if (cls) b.className = cls;
  b.addEventListener("click", async () => {
    try {
      await onClick();
    } catch (err) {
      alert(err.message);
    }
  });
  return b;
}

async function act(id, action) {
  await api(`/api/questions/${id}/${action}`, { method: "POST" });
  await loadQuestions();
}

document.getElementById("import-btn").addEventListener("click", async () => {
  const title = document.getElementById("meeting-title").value.trim();
  const content = document.getElementById("meeting-content").value.trim();
  if (!title || !content) {
    importMsg.textContent = "请填写会议标题和内容";
    return;
  }
  try {
    const res = await api("/api/meetings/import", {
      method: "POST",
      body: JSON.stringify({ title, content }),
    });
    importMsg.textContent =
      `导入完成：新建 ${res.created.length} 项，合并 ${res.merged.length} 项，恢复 ${res.restored.length} 项`;
    document.getElementById("meeting-content").value = "";
    await loadQuestions();
  } catch (err) {
    importMsg.textContent = err.message;
  }
});

document.querySelectorAll(".filter").forEach((b) => {
  b.addEventListener("click", () => {
    document.querySelectorAll(".filter").forEach((x) => x.classList.remove("active"));
    b.classList.add("active");
    currentFilter = b.dataset.filter;
    loadQuestions();
  });
});

loadQuestions();
