"use strict";

function renderRef(ref, section, refIdx, total) {
  const article = articleById(ref.articleId);
  const box = document.createElement("div");
  box.className = "ref";
  box.innerHTML = `
    <div class="ref-top">
      <span class="idx">${ref.position}.</span>
      <input value="${escapeHtml(ref.generatedTitle)}" aria-label="引用标题" />
      ${ref.titleLocked ? '<span class="locked-badge">🔒 标题已锁</span>' : ""}
    </div>
    <textarea rows="2" aria-label="引用摘要">${escapeHtml(ref.generatedSummary)}</textarea>
    <div class="ref-controls">
      <button class="tiny" data-act="ref-up" ${refIdx === 0 ? "disabled" : ""}>↑</button>
      <button class="tiny" data-act="ref-down" ${refIdx === total - 1 ? "disabled" : ""}>↓</button>
      <label class="lock"><input type="checkbox" data-act="lock-title" ${ref.titleLocked ? "checked" : ""}/>锁标题</label>
      <label class="lock"><input type="checkbox" data-act="lock-summary" ${ref.summaryLocked ? "checked" : ""}/>锁摘要</label>
      <select data-act="move-to" aria-label="移动到栏目">
        ${state.briefing.sections.map((s) =>
          `<option value="${s.id}" ${s.id === section.id ? "selected" : ""}>移到：${s.name}</option>`).join("")}
      </select>
      <button class="tiny" data-act="save-ref">保存编辑</button>
      <button class="tiny danger" data-act="remove-ref">移除</button>
    </div>
    <div class="hint">来源：${article ? escapeHtml(article.title) : ref.articleId}</div>`;

  const titleInput = box.querySelector(".ref-top input");
  const summaryInput = box.querySelector("textarea");
  box.querySelector('[data-act="ref-up"]').addEventListener("click", () => moveRefInSection(section.id, refIdx, -1));
  box.querySelector('[data-act="ref-down"]').addEventListener("click", () => moveRefInSection(section.id, refIdx, 1));
  box.querySelector('[data-act="lock-title"]').addEventListener("change", (e) =>
    updateRef(ref.id, { titleLocked: e.target.checked }));
  box.querySelector('[data-act="lock-summary"]').addEventListener("change", (e) =>
    updateRef(ref.id, { summaryLocked: e.target.checked }));
  box.querySelector('[data-act="move-to"]').addEventListener("change", (e) =>
    moveRef(ref.id, e.target.value));
  box.querySelector('[data-act="save-ref"]').addEventListener("click", () =>
    updateRef(ref.id, { title: titleInput.value, summary: summaryInput.value }));
  box.querySelector('[data-act="remove-ref"]').addEventListener("click", () => removeRef(ref.id));
  return box;
}

function renderAddRow(section) {
  const row = document.createElement("div");
  row.className = "add-row";
  const options = state.articles
    .filter((a) => !refsOfSection(section.id).some((r) => r.articleId === a.id))
    .map((a) => `<option value="${a.id}">${a.topic}｜${a.title}</option>`)
    .join("");
  row.innerHTML = `
    <select aria-label="选择文章">${options}</select>
    <button class="tiny primary" type="button">加入本栏目</button>`;
  row.querySelector("button").addEventListener("click", () => {
    const articleId = row.querySelector("select").value;
    if (articleId) addArticle(section.id, articleId);
  });
  return row;
}

async function applyBriefing(data) {
  state.briefing = data.briefing;
  renderAll();
}

async function safeRun(fn, okMessage) {
  try {
    await fn();
    if (okMessage) toast(okMessage);
  } catch (err) {
    toast(err.message, true);
    renderAll();
  }
}

async function generateBriefing() {
  const ids = [...state.selected];
  if (ids.length === 0) return toast("请至少选择一篇文章", true);
  await safeRun(async () => {
    const data = await api("/api/briefing/generate", {
      method: "POST",
      body: JSON.stringify({ articleIds: ids }),
    });
    await applyBriefing(data);
  }, "简报已生成");
}

async function renameSection(sectionId, name) {
  await safeRun(async () => {
    const data = await api(`/api/sections/${sectionId}`, {
      method: "PUT",
      body: JSON.stringify({ name }),
    });
    await applyBriefing(data);
  });
}

async function moveSection(index, delta) {
  const sections = [...state.briefing.sections].sort((a, b) => a.position - b.position);
  const target = index + delta;
  if (target < 0 || target >= sections.length) return;
  [sections[index], sections[target]] = [sections[target], sections[index]];
  await safeRun(async () => {
    const data = await api("/api/sections/reorder", {
      method: "POST",
      body: JSON.stringify({ ids: sections.map((s) => s.id) }),
    });
    await applyBriefing(data);
  }, "栏目顺序已更新");
}

async function removeSection(sectionId) {
  if (!confirm("删除该栏目会同时移除其中的文章引用，确认继续？")) return;
  await safeRun(async () => {
    const data = await api(`/api/sections/${sectionId}`, { method: "DELETE" });
    await applyBriefing(data);
  }, "栏目已删除");
}

async function addArticle(sectionId, articleId) {
  await safeRun(async () => {
    const data = await api(`/api/sections/${sectionId}/refs`, {
      method: "POST",
      body: JSON.stringify({ articleId }),
    });
    await applyBriefing(data);
  }, "文章已加入栏目");
}

async function moveRefInSection(sectionId, index, delta) {
  const refs = refsOfSection(sectionId);
  const target = index + delta;
  if (target < 0 || target >= refs.length) return;
  [refs[index], refs[target]] = [refs[target], refs[index]];
  await safeRun(async () => {
    const data = await api("/api/refs/reorder", {
      method: "POST",
      body: JSON.stringify({ sectionId, ids: refs.map((r) => r.id) }),
    });
    await applyBriefing(data);
  }, "文章顺序已更新");
}

async function moveRef(refId, toSectionId) {
  await safeRun(async () => {
    const data = await api(`/api/refs/${refId}/move`, {
      method: "POST",
      body: JSON.stringify({ toSectionId }),
    });
    await applyBriefing(data);
  }, "引用已移动栏目");
}

async function updateRef(refId, payload) {
  await safeRun(async () => {
    const data = await api(`/api/refs/${refId}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    });
    await applyBriefing(data);
  });
}

async function removeRef(refId) {
  await safeRun(async () => {
    const data = await api(`/api/refs/${refId}`, { method: "DELETE" });
    await applyBriefing(data);
  }, "引用已移除");
}

async function saveBriefingMeta(kind) {
  const payload = kind === "title"
    ? { title: $("briefing-title").value, titleLocked: $("lock-title").checked }
    : { intro: $("briefing-intro").value, introLocked: $("lock-intro").checked };
  await safeRun(async () => {
    const data = await api("/api/briefing", {
      method: "PUT",
      body: JSON.stringify(payload),
    });
    await applyBriefing(data);
  }, "已保存");
}

function renderPreview() {
  const b = state.briefing;
  if (!b) return toast("请先生成简报", true);
  const sections = [...b.sections].sort((a, c) => a.position - c.position);
  $("preview-content").innerHTML = `
    <h3 class="p-title">${escapeHtml(b.title)}</h3>
    <p class="p-intro">${escapeHtml(b.intro)}</p>
    ${sections.map((section) => `
      <h3>${section.position}. ${escapeHtml(section.name)}</h3>
      ${refsOfSection(section.id).map((ref) => `
        <div class="p-ref">
          <b>${escapeHtml(ref.generatedTitle)}</b>
          <span>${escapeHtml(ref.generatedSummary)}</span>
        </div>`).join("")}`).join("")}`;
  $("preview-modal").hidden = false;
}

async function init() {
  const [articleData, briefingData] = await Promise.all([
    api("/api/articles"),
    api("/api/briefing"),
  ]);
  state.articles = articleData.articles;
  state.briefing = briefingData.briefing;
  renderAll();

  $("btn-generate").addEventListener("click", generateBriefing);
  $("btn-regenerate").addEventListener("click", () =>
    safeRun(async () => applyBriefing(await api("/api/briefing/regenerate", { method: "POST" })),
      "未锁定内容已重新生成"));
  $("btn-preview").addEventListener("click", renderPreview);
  $("preview-close").addEventListener("click", () => { $("preview-modal").hidden = true; });
  $("save-title").addEventListener("click", () => saveBriefingMeta("title"));
  $("save-intro").addEventListener("click", () => saveBriefingMeta("intro"));
}

init().catch((err) => toast(err.message, true));
