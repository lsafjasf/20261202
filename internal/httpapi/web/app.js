"use strict";

const state = {
  articles: [],
  briefing: null,
  selected: new Set(),
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data;
}

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = isError ? "toast error" : "toast";
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 2600);
}

function articleById(id) {
  return state.articles.find((a) => a.id === id);
}

function refsOfSection(sectionId) {
  return state.briefing.refs
    .filter((r) => r.sectionId === sectionId)
    .sort((a, b) => a.position - b.position);
}

function renderArticles() {
  const host = $("article-list");
  host.innerHTML = "";
  state.articles.forEach((article) => {
    const row = document.createElement("label");
    row.className = "article-item";
    const used = state.briefing && state.briefing.selectedArticleIds.includes(article.id);
    row.innerHTML = `
      <input type="checkbox" data-id="${article.id}" ${state.selected.has(article.id) ? "checked" : ""} />
      <span class="topic">${article.topic}</span>
      <span class="title">${article.title}${used ? ' <span class="hint">（已在简报中）</span>' : ""}</span>`;
    row.querySelector("input").addEventListener("change", (e) => {
      if (e.target.checked) state.selected.add(article.id);
      else state.selected.delete(article.id);
    });
    host.appendChild(row);
  });
}

function renderBriefingMeta() {
  const b = state.briefing;
  $("briefing-empty").hidden = true;
  $("briefing-workspace").hidden = false;
  $("briefing-title").value = b.title;
  $("briefing-intro").value = b.intro;
  $("lock-title").checked = b.titleLocked;
  $("lock-intro").checked = b.introLocked;
}

function renderSections() {
  const host = $("sections");
  host.innerHTML = "";
  const b = state.briefing;
  b.sections.sort((x, y) => x.position - y.position).forEach((section, secIdx) => {
    const card = document.createElement("div");
    card.className = "section";

    const head = document.createElement("div");
    head.className = "section-head";
    head.innerHTML = `
      <span class="pos">${section.position}</span>
      <input value="${escapeHtml(section.name)}" aria-label="栏目名称" />
      <span class="topic-tag">主题：${section.topic}</span>
      <button class="tiny" data-act="section-up" ${secIdx === 0 ? "disabled" : ""}>↑</button>
      <button class="tiny" data-act="section-down" ${secIdx === b.sections.length - 1 ? "disabled" : ""}>↓</button>
      <button class="tiny danger" data-act="section-remove">删除</button>`;
    head.querySelector("input").addEventListener("change", (e) =>
      renameSection(section.id, e.target.value));
    head.querySelector('[data-act="section-up"]').addEventListener("click", () => moveSection(secIdx, -1));
    head.querySelector('[data-act="section-down"]').addEventListener("click", () => moveSection(secIdx, 1));
    head.querySelector('[data-act="section-remove"]').addEventListener("click", () => removeSection(section.id));
    card.appendChild(head);

    refsOfSection(section.id).forEach((ref, refIdx, arr) => {
      card.appendChild(renderRef(ref, section, refIdx, arr.length));
    });
    card.appendChild(renderAddRow(section));
    host.appendChild(card);
  });
}

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function renderAll() {
  renderArticles();
  if (state.briefing) {
    renderBriefingMeta();
    renderSections();
  } else {
    $("briefing-empty").hidden = false;
    $("briefing-workspace").hidden = true;
  }
}
