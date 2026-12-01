"use strict";

const state = {
  courses: [],
  currentCourseId: null,
  course: null,
  questions: [],
  papers: [],
  showInvalid: false,
};

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `请求失败 (${res.status})`);
  return data;
}

function toast(message, isError = false) {
  const el = $("#toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " err" : "");
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 2600);
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

const TYPE_LABEL = { single: "单选题", multiple: "多选题", judge: "判断题" };

// ---------- 课程 ----------

async function loadCourses(selectId) {
  const data = await api("/api/courses");
  state.courses = data.courses;
  renderCourseList();
  if (selectId && state.courses.some((c) => c.id === selectId)) {
    await selectCourse(selectId);
  } else if (state.currentCourseId) {
    await selectCourse(state.currentCourseId);
  }
}

function renderCourseList() {
  const ul = $("#course-list");
  if (!state.courses.length) {
    ul.innerHTML = `<li class="muted">暂无课程</li>`;
    return;
  }
  ul.innerHTML = state.courses.map((c) => `
    <li data-id="${c.id}" class="${c.id === state.currentCourseId ? "active" : ""}">
      <strong>${esc(c.title)}</strong>
      <div class="muted">${c.chapters.length} 个章节</div>
    </li>`).join("");
  ul.querySelectorAll("li[data-id]").forEach((li) =>
    li.addEventListener("click", () => selectCourse(li.dataset.id)));
}

async function selectCourse(id) {
  state.currentCourseId = id;
  const data = await api(`/api/courses/${id}`);
  state.course = data.course;
  state.questions = data.questions;
  state.papers = data.papers;
  $("#empty-hint").hidden = true;
  $("#course-panel").hidden = false;
  renderCourseList();
  renderCourseDetail();
  renderChapters();
  renderQuestions();
  renderPapers();
}

function renderCourseDetail() {
  const c = state.course;
  $("#course-title").textContent = c.title;
  const qCount = state.questions.length;
  const invalid = state.questions.filter((q) => !q.valid).length;
  const stale = state.papers.filter((p) => p.stale).length;
  $("#course-meta").textContent =
    `${c.chapters.length} 章节 · ${qCount} 道题（${invalid} 道失效）· ${state.papers.length} 份试卷（${stale} 份过期）`;
}

// ---------- 章节 ----------

function chapterName(id) {
  const ch = state.course.chapters.find((x) => x.id === id);
  return ch ? `${ch.title} v${ch.version}` : "未知章节";
}

function renderChapters() {
  const box = $("#chapter-list");
  box.innerHTML = state.course.chapters.map((ch) => {
    const count = state.questions.filter((q) => q.chapterId === ch.id).length;
    const invalid = state.questions.filter((q) => q.chapterId === ch.id && !q.valid).length;
    return `
    <div class="card" data-id="${ch.id}">
      <div class="card-head">
        <h3>${esc(ch.title)} <span class="tag">v${ch.version}</span></h3>
        <div class="tags">
          <span class="tag">${count} 道题</span>
          ${invalid ? `<span class="tag invalid">${invalid} 道失效</span>` : ""}
        </div>
      </div>
      <p class="evidence">${esc(ch.content.slice(0, 120))}${ch.content.length > 120 ? "…" : ""}</p>
      <div class="card-actions">
        <button class="btn small" data-act="edit-chapter">编辑章节（版本 +1）</button>
      </div>
    </div>`;
  }).join("") || `<p class="muted">还没有章节，先新增一个章节。</p>`;

  box.querySelectorAll("[data-act='edit-chapter']").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.closest(".card").dataset.id;
      openChapterModal(state.course.chapters.find((x) => x.id === id));
    });
  });
}

function openChapterModal(chapter) {
  const isEdit = Boolean(chapter);
  const ch = chapter || { title: "", content: "" };
  openModal(`
    <h3>${isEdit ? "编辑章节（保存后版本号 +1，旧题失效）" : "新增章节"}</h3>
    <div class="field">
      <label>章节标题</label>
      <input id="m-ch-title" value="${esc(ch.title)}" placeholder="例如：第三章 HTTP 协议" />
    </div>
    <div class="field">
      <label>课程文本</label>
      <textarea id="m-ch-content" placeholder="粘贴课程原文，生成题目时会保留原文依据">${esc(ch.content)}</textarea>
    </div>
    <div id="m-error" class="error-text"></div>
    <div class="modal-actions">
      <button class="btn" data-act="cancel">取消</button>
      <button class="btn primary" data-act="save">保存</button>
    </div>
  `);
  modalOn("save", async () => {
    const title = $("#m-ch-title").value.trim();
    const content = $("#m-ch-content").value;
	if (!title) return modalError("章节标题不能为空");
	try {
	  if (isEdit) {
		const res = await api(`/api/courses/${state.currentCourseId}/chapters/${chapter.id}`, {
		  method: "PUT",
		  body: JSON.stringify({ title, content }),
		});
		toast(`已更新到 v${res.chapter.version}：${res.invalidatedQuestions.length} 道题失效，${res.stalePapers.length} 份试卷标记过期`);
	  } else {
		await api(`/api/courses/${state.currentCourseId}/chapters`, {
		  method: "POST",
		  body: JSON.stringify({ title, content }),
		});
		toast("章节已新增");
	  }
	  closeModal();
	  await selectCourse(state.currentCourseId);
	} catch (e) {
	  modalError(e.message);
	}
  });
}

// ---------- 通用弹窗 ----------

function openModal(html) {
  $("#modal-root").innerHTML = `
    <div class="modal-mask">
      <div class="modal">${html}</div>
    </div>`;
  $("#modal-root .modal-mask").addEventListener("click", (e) => {
    if (e.target.classList.contains("modal-mask")) closeModal();
  });
}

function closeModal() { $("#modal-root").innerHTML = ""; }
function modalError(msg) {
  const el = $("#m-error");
  if (el) el.textContent = msg;
}
function modalOn(act, fn) {
  const btn = $(`#modal-root [data-act='${act}']`);
  if (btn) btn.addEventListener("click", fn);
  const cancel = $("#modal-root [data-act='cancel']");
  if (cancel) cancel.addEventListener("click", closeModal);
}

// ---------- 题库 ----------

function renderGenChapterOptions() {
  const sel = $("#gen-chapter");
  sel.innerHTML = state.course.chapters
    .map((ch) => `<option value="${ch.id}">${esc(ch.title)} v${ch.version}</option>`)
    .join("");
}

function renderQuestions() {
  renderGenChapterOptions();
  renderCourseDetail();
  const box = $("#question-list");
  const list = state.questions.filter((q) => state.showInvalid || q.valid);
  if (!list.length) {
    box.innerHTML = `<p class="muted">暂无题目。选择章节与题型后点击“生成题目”。</p>`;
    return;
  }
  box.innerHTML = list.map((q) => {
    const answerSet = new Set(q.answer);
    const options = q.options.map((opt, i) => `
      <div class="option ${answerSet.has(i) ? "correct" : ""}">
        <span>${String.fromCharCode(65 + i)}.</span><span>${esc(opt)}</span>
        ${answerSet.has(i) ? '<span class="tag valid">正确答案</span>' : ""}
      </div>`).join("");
    return `
    <div class="card ${q.valid ? "" : "invalid"}" data-id="${q.id}">
      <div class="card-head">
        <h3>${esc(q.stem)}</h3>
        <div class="tags">
          <span class="tag type-${q.type}">${TYPE_LABEL[q.type]}</span>
          <span class="tag">${esc(chapterName(q.chapterId))}</span>
          ${q.valid ? '<span class="tag valid">有效</span>' : '<span class="tag invalid">已失效</span>'}
        </div>
      </div>
      <div class="options">${options}</div>
      <div class="explanation"><strong>解析：</strong>${esc(q.explanation)}</div>
      <div class="evidence"><strong>原文依据：</strong>${esc(q.evidence)}</div>
      ${q.valid ? "" : `<div class="evidence" style="border-color:#d97706"><strong>失效原因：</strong>${esc(q.invalidReason)}</div>`}
      <div class="card-actions">
        <button class="btn small" data-act="edit-q">修改题目</button>
        <button class="btn small danger" data-act="del-q">删除</button>
      </div>
    </div>`;
  }).join("");

  box.querySelectorAll(".card").forEach((card) => {
    const q = state.questions.find((x) => x.id === card.dataset.id);
    card.querySelector("[data-act='edit-q']").addEventListener("click", () => openQuestionModal(q));
    card.querySelector("[data-act='del-q']").addEventListener("click", () => deleteQuestion(q));
  });
}

async function deleteQuestion(q) {
  if (!confirm(`确认删除题目？引用它的试卷会被标记为过期。\n\n${q.stem}`)) return;
  try {
    await api(`/api/questions/${q.id}`, { method: "DELETE" });
    toast("题目已删除，相关试卷已标记过期");
    await selectCourse(state.currentCourseId);
  } catch (e) {
    toast(e.message, true);
  }
}

function openQuestionModal(q) {
  const options = q.options.map((o) => esc(o)).join("\n");
  openModal(`
    <h3>修改题目</h3>
    <div class="field">
      <label>题型</label>
      <select id="m-q-type">
        <option value="single" ${q.type === "single" ? "selected" : ""}>单选题</option>
        <option value="multiple" ${q.type === "multiple" ? "selected" : ""}>多选题</option>
        <option value="judge" ${q.type === "judge" ? "selected" : ""}>判断题</option>
      </select>
    </div>
    <div class="field">
      <label>题干</label>
      <textarea id="m-q-stem">${esc(q.stem)}</textarea>
    </div>
    <div class="field">
      <label>选项（每行一个；判断题保持 正确 / 错误 两项）</label>
      <textarea id="m-q-options">${options}</textarea>
    </div>
    <div class="field">
      <label>正确答案选项字母（多选用逗号分隔，如 A,C）</label>
      <input id="m-q-answer" value="${q.answer.map((i) => String.fromCharCode(65 + i)).join(",")}" />
    </div>
    <div class="field">
      <label>解析</label>
      <textarea id="m-q-explanation">${esc(q.explanation)}</textarea>
    </div>
    <div id="m-error" class="error-text"></div>
    <div class="modal-actions">
      <button class="btn" data-act="cancel">取消</button>
      <button class="btn primary" data-act="save">保存</button>
    </div>`);
  modalOn("save", async () => {
    const optionList = $("#m-q-options").value.split("\n").map((s) => s.trim()).filter(Boolean);
    const answer = $("#m-q-answer").value.toUpperCase().split(",").map((s) => s.trim())
      .filter(Boolean).map((s) => s.charCodeAt(0) - 65);
	try {
	  await api(`/api/questions/${q.id}`, {
		method: "PUT",
		body: JSON.stringify({
		  type: $("#m-q-type").value,
		  stem: $("#m-q-stem").value,
		  options: optionList,
		  answer,
		  explanation: $("#m-q-explanation").value,
		}),
	  });
	  toast("题目已更新");
	  closeModal();
	  await selectCourse(state.currentCourseId);
	} catch (e) {
	  modalError(e.message);
	}
  });
}

function selectedTypes() {
  return $$("input[name='qtype']:checked").map((el) => el.value);
}

async function runGeneration(regenerate) {
  const chapterId = $("#gen-chapter").value;
  const types = selectedTypes();
  const count = Number($("#gen-count").value) || 5;
  if (!chapterId) return toast("请先选择章节", true);
  if (!types.length) return toast("至少选择一种题型", true);
  const path = `/api/courses/${state.currentCourseId}/questions/${regenerate ? "regenerate" : "generate"}`;
  try {
	const res = await api(path, {
	  method: "POST",
	  body: JSON.stringify({ chapterId, types, count }),
	});
	$("#gen-summary").textContent =
	  `本次生成 ${res.created.length} 道；去重跳过 ${res.duplicate} 道，校验未通过 ${res.invalid} 道。`;
	toast(regenerate ? "章节题目已重新生成，旧试卷已标记过期" : "题目生成完成");
	await selectCourse(state.currentCourseId);
  } catch (e) {
	toast(e.message, true);
  }
}

// ---------- 试卷 ----------

function renderPapers() {
  renderCourseDetail();
  const box = $("#paper-list");
  if (!state.papers.length) {
    box.innerHTML = `<p class="muted">还没有试卷，可从有效题目中组卷并导出。</p>`;
    return;
  }
  box.innerHTML = state.papers.map((p) => `
    <div class="card" data-id="${p.id}">
      <div class="card-head">
        <h3>${esc(p.title)}</h3>
        <div class="tags">
          <span class="tag">${p.questionIds.length} 道题</span>
          ${p.stale ? '<span class="tag stale">已过期</span>' : '<span class="tag valid">最新</span>'}
        </div>
      </div>
      ${p.stale ? `<div class="evidence" style="border-color:#b91c1c"><strong>过期原因：</strong>${esc((p.staleReasons || []).join("；"))}</div>` : ""}
      <div class="card-actions">
        <button class="btn small" data-act="preview">预览</button>
        <button class="btn small" data-act="export-html">导出 HTML</button>
        <button class="btn small danger" data-act="del-p">删除试卷</button>
      </div>
    </div>`).join("");

  box.querySelectorAll(".card").forEach((card) => {
    const p = state.papers.find((x) => x.id === card.dataset.id);
    card.querySelector("[data-act='preview']").addEventListener("click", () => previewPaper(p));
    card.querySelector("[data-act='export-html']").addEventListener("click", () => exportPaperHTML(p));
    card.querySelector("[data-act='del-p']").addEventListener("click", async () => {
      if (!confirm("确认删除该试卷？")) return;
      await api(`/api/papers/${p.id}`, { method: "DELETE" });
      toast("试卷已删除");
      await selectCourse(state.currentCourseId);
    });
  });
}

function openPaperModal() {
  const valid = state.questions.filter((q) => q.valid);
  if (!valid.length) return toast("没有有效题目，先生成题目", true);
  openModal(`
    <h3>新建试卷</h3>
    <div class="field">
      <label>试卷标题</label>
      <input id="m-p-title" placeholder="例如：第一章随堂测验" />
    </div>
    <div class="field">
      <label>选择题目（勾选后按顺序组卷）</label>
      <div class="options">
        ${valid.map((q) => `
          <label class="option">
            <input type="checkbox" value="${q.id}" />
            <span>[${TYPE_LABEL[q.type]}] ${esc(q.stem)} <span class="muted">（${esc(chapterName(q.chapterId))}）</span></span>
          </label>`).join("")}
      </div>
    </div>
    <div id="m-error" class="error-text"></div>
    <div class="modal-actions">
      <button class="btn" data-act="cancel">取消</button>
      <button class="btn primary" data-act="save">创建试卷</button>
    </div>`);
  modalOn("save", async () => {
    const title = $("#m-p-title").value.trim();
    const ids = $$("#modal-root input[type='checkbox']:checked").map((el) => el.value);
	if (!title) return modalError("请填写试卷标题");
	if (!ids.length) return modalError("至少选择一道题目");
	try {
	  await api(`/api/courses/${state.currentCourseId}/papers`, {
		method: "POST",
		body: JSON.stringify({ title, questionIds: ids }),
	  });
	  toast("试卷已创建");
	  closeModal();
	  await selectCourse(state.currentCourseId);
	} catch (e) {
	  modalError(e.message);
	}
  });
}

async function previewPaper(p) {
  const detail = await api(`/api/papers/${p.id}`);
  const body = detail.questions.map((q, i) => {
    const answerSet = new Set(q.answer);
    return `
      <div class="paper-q">
        <strong>${i + 1}. [${TYPE_LABEL[q.type]}] ${esc(q.stem)}</strong>
        ${!q.valid ? `<div class="tag invalid" style="display:inline-block;margin:6px 0">题目已失效：${esc(q.invalidReason)}</div>` : ""}
        <div class="options">
          ${q.options.map((o, j) => `<div class="option ${answerSet.has(j) ? "correct" : ""}">${String.fromCharCode(65 + j)}. ${esc(o)} ${answerSet.has(j) ? "✓" : ""}</div>`).join("")}
        </div>
        <div class="explanation">解析：${esc(q.explanation)}</div>
        <div class="evidence">原文依据：${esc(q.evidence)}</div>
      </div>`;
  }).join("");
  const missing = detail.missing.length
    ? `<div class="error-text">已删除题目：${detail.missing.map(esc).join("、")}</div>` : "";
  openModal(`
    <h3>${esc(p.title)} ${p.stale ? '<span class="tag stale">试卷已过期</span>' : '<span class="tag valid">最新</span>'}</h3>
    ${missing}
    ${body}
    <div class="modal-actions">
      <button class="btn" data-act="cancel">关闭</button>
      <button class="btn primary" data-act="export">导出 HTML</button>
    </div>`);
  modalOn("export", () => exportPaperHTML(p));
}

async function exportPaperHTML(p) {
  const detail = await api(`/api/papers/${p.id}`);
  const rows = detail.questions.map((q, i) => {
    const answerSet = new Set(q.answer);
    const options = q.options.map((o, j) =>
      `<li class="${answerSet.has(j) ? "ok" : ""}">${String.fromCharCode(65 + j)}. ${esc(o)}</li>`).join("");
    const answer = q.answer.map((j) => String.fromCharCode(65 + j)).join("、");
    return `<section><h3>${i + 1}. [${TYPE_LABEL[q.type]}] ${esc(q.stem)}</h3>
      <ol class="opts" type="A">${options}</ol>
      <p><b>答案：</b>${answer}</p>
      <p><b>解析：</b>${esc(q.explanation)}</p>
      <p class="ev"><b>原文依据：</b>${esc(q.evidence)}</p></section>`;
  }).join("");
  const html = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="UTF-8"><title>${esc(p.title)}</title>
  <style>body{font-family:"PingFang SC","Microsoft YaHei",sans-serif;max-width:820px;margin:32px auto;line-height:1.7;color:#1f2733}
  .opts li.ok{color:#166534;font-weight:600}.ev{background:#f7f9fc;border-left:3px solid #8fb3ea;padding:6px 10px}
  .stale{color:#991b1b}h1{border-bottom:2px solid #1f3a5f;padding-bottom:8px}</style></head><body>
  <h1>${esc(p.title)}</h1>
  <p class="${p.stale ? "stale" : ""}">导出时间：${new Date().toLocaleString()} ${p.stale ? "｜注意：该试卷已因章节更新而过期" : ""}</p>
  ${rows}</body></html>`;
  const blob = new Blob([html], { type: "text/html;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${p.title.replace(/[\\/:*?"<>|]/g, "_")}.html`;
  a.click();
  URL.revokeObjectURL(url);
  toast("试卷已导出为 HTML");
}

// ---------- 事件绑定与初始化 ----------

function bindEvents() {
  $("#btn-new-course").addEventListener("click", () => {
    openModal(`
      <h3>新建课程</h3>
      <div class="field"><label>课程标题</label><input id="m-c-title" placeholder="例如：计算机网络期中复习" /></div>
      <div id="m-error" class="error-text"></div>
      <div class="modal-actions">
        <button class="btn" data-act="cancel">取消</button>
        <button class="btn primary" data-act="save">创建</button>
      </div>`);
    modalOn("save", async () => {
      const title = $("#m-c-title").value.trim();
      if (!title) return modalError("课程标题不能为空");
      try {
        const c = await api("/api/courses", { method: "POST", body: JSON.stringify({ title }) });
        closeModal();
        toast("课程已创建");
        await loadCourses(c.id);
      } catch (e) {
        modalError(e.message);
      }
    });
  });

  $("#btn-add-chapter").addEventListener("click", () => openChapterModal(null));
  $("#btn-generate").addEventListener("click", () => runGeneration(false));
  $("#btn-regenerate").addEventListener("click", () => {
    if (confirm("重新生成会移除该章节当前有效题目（失效题保留留痕），并标记相关试卷过期，确认继续？")) {
      runGeneration(true);
    }
  });
  $("#show-invalid").addEventListener("change", (e) => {
    state.showInvalid = e.target.checked;
    renderQuestions();
  });
  $("#btn-new-paper").addEventListener("click", openPaperModal);

  $$(".tab").forEach((tab) => tab.addEventListener("click", () => {
    $$(".tab").forEach((t) => t.classList.toggle("active", t === tab));
    $$(".tab-view").forEach((v) => { v.hidden = v.id !== `tab-${tab.dataset.tab}`; });
  }));
}

bindEvents();
loadCourses().catch((e) => toast(e.message, true));
