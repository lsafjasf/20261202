/* 纯字符串渲染层：所有交互通过事件委托（data-action）绑定，保持无框架。 */
(function () {
  "use strict";
  const U = window.U;
  const { esc, truncate, fmtTime, fmtRelative, statusLabel, actionLabel, kindLabel, severityLabel, diffHtml, escapeRegExp } = U;

  function paraIndexById(article, pid) {
    return article.paragraphs.findIndex((p) => p.id === pid);
  }

  function paraLabel(article, pid) {
    const idx = paraIndexById(article, pid);
    return idx >= 0 ? `第 ${idx + 1} 段` : "段落已删除";
  }

  // 汇总当前文章全部历史锚点 + 审阅表单中尚未提交的锚点。
  function collectAnchors(article, pending) {
    const all = [];
    (article.reviews || []).forEach((r) => {
      (r.anchors || []).forEach((an) => all.push({ ...an, source: "review", reviewAction: r.action, reviewer: r.reviewer }));
    });
    (pending || []).forEach((an) => all.push({ ...an, source: "pending" }));
    return all;
  }

  function anchorsForPid(article, pending, pid) {
    return collectAnchors(article, pending).filter((an) => an.paragraphId === pid);
  }

  // 在段落文本中把锚点引文包成 <mark>，返回安全 HTML。
  function highlightParagraph(text, anchors) {
    const quotes = Array.from(new Set(anchors.map((a) => a.quote).filter((q) => q && q.trim())));
    if (!quotes.length) return esc(text);
    quotes.sort((x, y) => y.length - x.length);
    const re = new RegExp(`(${quotes.map(escapeRegExp).join("|")})`, "g");
    let out = "";
    let last = 0;
    let m;
    while ((m = re.exec(text)) !== null) {
      out += esc(text.slice(last, m.index));
      const quote = m[0];
      const matchAnchor = anchors.find((a) => a.quote === quote) || anchors[0];
      const active = matchAnchor.id === window.WF?.state?.activeAnchorId ? " active" : "";
      out += `<mark class="anchor-mark${active}" data-aid="${esc(matchAnchor.id)}" title="点击定位该审批意见">${esc(quote)}</mark>`;
      last = m.index + quote.length;
      if (m.index === re.lastIndex) re.lastIndex++;
    }
    out += esc(text.slice(last));
    return out;
  }

  function articleList(summaries, currentId) {
    if (!summaries.length) {
      return `<li class="article-item" style="cursor:default"><div class="article-item-title">还没有文章</div><div class="article-item-sub">点击右上角“新建文章”开始</div></li>`;
    }
    return summaries.map((s) => {
      const active = s.id === currentId ? " active" : "";
      const actionText = s.latestAction ? ` · 最近：${actionLabel(s.latestAction)}` : "";
      return `
      <li>
        <button type="button" class="article-item${active}" data-action="select-article" data-id="${esc(s.id)}">
          <div class="article-item-title">${esc(s.title || "未命名文章")}</div>
          <div class="article-item-meta">
            <span class="status-badge status-${esc(s.status)}">${statusLabel(s.status)}</span>
            <span class="mock-tag" style="color:var(--ink-2);background:var(--bg);border-color:var(--line)">v${s.versionNo} · r${s.revision}</span>
          </div>
          <div class="article-item-sub">
            <span>${esc(s.owner || "未署名")} · ${fmtRelative(s.updatedAt)}</span>
            <span>${s.reviewCount} 条意见${actionText}</span>
          </div>
        </button>
      </li>`;
    }).join("");
  }

  function loadingHtml(text) {
    return `<div class="loading-box"><div class="spinner"></div><div>${esc(text || "加载中…")}</div></div>`;
  }

  function emptyHtml() {
    return `
    <div class="empty-state">
      <div class="empty-icon">📝</div>
      <h3>内容审批工作流</h3>
      <p>左侧选择一篇文章，或点击“新建文章”开始编辑。<br>
      编辑提交后，切换到「审阅人」身份即可查看 AI 摘要、修改清单与问题位置，并执行通过 / 退回 / 要求补充。</p>
      <p><button type="button" class="btn primary" data-action="new-article">＋ 新建第一篇文章</button></p>
    </div>`;
  }

  function workspace(state) {
    if (state.loading) return loadingHtml("正在加载文章…");
    if (!state.article) return emptyHtml();
    const a = state.article;
    return `
      ${detailHead(state)}
      ${statusBanners(state)}
      <div class="workspace-grid">
        <div class="col-content">
          ${contentCard(state)}
          ${timelineCard(state)}
        </div>
        <aside class="col-side">
          ${aiCard(state)}
          ${sideActionCard(state)}
        </aside>
      </div>`;
  }

  function detailHead(state) {
    const a = state.article;
    const busy = state.busy ? "disabled" : "";
    return `
    <section class="card detail-head">
      <div class="detail-title-row">
        <span class="status-badge status-${esc(a.status)}">${statusLabel(a.status)}</span>
        <h2 class="detail-title">${esc(a.title)}</h2>
      </div>
      <div class="meta-row">
        <span>文章 ID <code>${esc(a.id)}</code></span>
        <span>负责人 <strong>${esc(a.owner)}</strong></span>
        <span>当前版本 <code>v${a.versionNo}</code></span>
        <span>聚合修订 <code>r${a.revision}</code></span>
        <span>更新于 ${fmtTime(a.updatedAt)}</span>
      </div>
      <div class="head-actions">
        <button type="button" class="btn" data-action="open-history">🕘 版本历史 / 回退</button>
        <button type="button" class="btn" data-action="refresh" ${busy}>↻ 刷新</button>
        ${state.remoteRevNotice ? `<button type="button" class="btn warning small" data-action="refresh">服务器已有更新，点击刷新</button>` : ""}
        <span style="flex:1"></span>
        <span class="hint" style="margin:0;align-self:center">当前身份：<strong>${state.role === "reviewer" ? "审阅人" : "编辑"} · ${esc(state.userName)}</strong></span>
      </div>
    </section>`;
  }

  function statusBanners(state) {
    const a = state.article;
    const lastReview = a.reviews.length ? a.reviews[a.reviews.length - 1] : null;
    if (a.status === "returned" && lastReview) {
      return `
      <div class="notice-banner notice-returned">
        <span class="notice-icon">↩️</span>
        <div><strong>文章已被退回（${esc(lastReview.reviewer)} · ${fmtTime(lastReview.createdAt)}，基于 v${lastReview.versionNo}）。</strong>
        请在下方正文区按段落定位的历史意见继续修改，完成后点击「重新提交审批」；旧版本与意见不会丢失。</div>
        <button type="button" class="btn tiny danger" data-action="goto-timeline">查看意见</button>
      </div>`;
    }
    if (a.status === "supplement_requested" && lastReview) {
      return `
      <div class="notice-banner notice-supplement">
        <span class="notice-icon">📎</span>
        <div><strong>审阅人要求补充材料（${esc(lastReview.reviewer)} · ${fmtTime(lastReview.createdAt)}，基于 v${lastReview.versionNo}）。</strong>
        请对照带段落定位的意见补充内容，然后重新提交；历史版本完整保留。</div>
        <button type="button" class="btn tiny warning" data-action="goto-timeline">查看意见</button>
      </div>`;
    }
    if (a.status === "approved") {
      return `
      <div class="notice-banner notice-info">
        <span class="notice-icon">✅</span>
        <div><strong>文章已审批通过并归档。</strong>所有审批意见与版本快照可在「版本历史」与「审批记录」中追溯；如需改稿，可回退到任意历史版本生成新修订。</div>
        <button type="button" class="btn tiny primary" data-action="open-history">版本历史</button>
      </div>`;
    }
    return "";
  }

  function contentCard(state) {
    const a = state.article;
    const mode = state.contentMode;
    const isEditor = state.role === "editor";
    const modeSwitch = `
      <div class="content-mode-switch" role="tablist">
        <button type="button" class="content-mode-btn ${mode === "edit" ? "active" : ""}" data-action="set-mode" data-mode="edit">编辑正文</button>
        <button type="button" class="content-mode-btn ${mode === "preview" ? "active" : ""}" data-action="set-mode" data-mode="preview">预览 · 定位</button>
      </div>`;
    return `
    <section class="card content-card" id="contentCard">
      <div class="card-head">
        <h3>正文与段落定位</h3>
        ${modeSwitch}
      </div>
      <div class="card-body">
        ${mode === "edit" ? editorView(state, isEditor) : previewView(state)}
        <div class="selection-pop" id="selectionPop" hidden>
          <button type="button" data-action="anchor-selection">📍 标记问题位置</button>
        </div>
      </div>
    </section>`;
  }

  function editorView(state) {
    const draft = state.draft || { title: "", paragraphs: [] };
    const locked = state.article.status === "approved";
    const rows = draft.paragraphs.map((p, i) => {
      const anchors = anchorsForPid(state.article, state.reviewForm.anchors, p.id);
      const dots = anchors.map((an, idx) => `
        <button type="button" class="anchor-dot" data-action="locate-anchor" data-aid="${esc(an.id)}"
          title="${esc(`意见${idx + 1}：${an.note || ""}${an.quote ? "（原文：" + an.quote + "）" : ""}`)}">${idx + 1}</button>`).join("");
      const last = i === draft.paragraphs.length - 1;
      return `
      <div class="para-row" data-pid="${esc(p.id)}" id="para-row-${esc(p.id)}">
        <div class="para-gutter">
          <span class="para-index">${i + 1}</span>
          <div class="para-anchors">${dots}</div>
        </div>
        <div class="para-main">
          <textarea class="para-textarea" data-pid="${esc(p.id)}" rows="3" ${locked ? "disabled" : ""}
            placeholder="第 ${i + 1} 段正文…">${esc(p.text)}</textarea>
          ${locked ? "" : `
          <div class="para-tools">
            <button type="button" class="para-tool" data-action="anchor-from-textarea" data-pid="${esc(p.id)}">选中文字后定位</button>
            <button type="button" class="para-tool" data-action="add-paragraph" data-pid="${esc(p.id)}">＋ 段后插入</button>
            <button type="button" class="para-tool danger" data-action="delete-paragraph" data-pid="${esc(p.id)}" ${draft.paragraphs.length <= 1 ? "disabled" : ""}>删除本段</button>
          </div>`}
        </div>
      </div>`;
    }).join("");
    return `
      <label class="editor-title-label" for="titleInput">文章标题</label>
      <input id="titleInput" class="title-input" type="text" value="${esc(draft.title)}" ${locked ? "disabled" : ""} placeholder="请输入标题">
      <div class="para-list">${rows}</div>
      ${locked ? "" : `<button type="button" class="btn block append-para-btn" data-action="append-paragraph">＋ 在末尾添加段落</button>`}
      <p class="hint">提示：每段拥有稳定 ID；历史审批意见通过段落 ID + 引文锚定。修改段落文字不会丢失定位；若引文仍在文中，点击意见或序号可直接选中对应文字。</p>`;
  }

  function previewView(state) {
    const a = state.article;
    const pending = state.reviewForm.anchors;
    const paras = (state.draft && state.draft.paragraphs) || a.paragraphs;
    const html = paras.map((p, i) => {
      const anchors = anchorsForPid(a, pending, p.id);
      const marks = anchors.map((an, idx) => `
        <button type="button" class="loc-chip" data-action="locate-anchor" data-aid="${esc(an.id)}"
          title="${esc(an.note || "")}">
          <span class="loc-pin">📍</span>${i + 1}-${idx + 1} ${esc(truncate(an.quote || an.note || "问题位置", 18))}
        </button>`).join("");
      return `
      <p class="preview-para" data-pid="${esc(p.id)}" id="preview-para-${esc(p.id)}">
        <span class="para-num">${i + 1}</span>
        <span class="para-text">${highlightParagraph(p.text, anchors)}</span>
        ${marks ? `<span class="para-marks">${marks}</span>` : ""}
      </p>`;
    }).join("");
    return `
      <article class="preview-article">
        <h2 class="preview-title">${esc((state.draft && state.draft.title) || a.title)}</h2>
        ${html}
      </article>
      <p class="hint">${state.role === "reviewer"
        ? "在任意段落中用鼠标选中文字，松开后点击「标记问题位置」，即可把审批意见锚定到具体段落。"
        : "预览模式用于核对段落定位与高亮；切换到「编辑正文」可继续修改。"}</p>`;
  }

  function timelineCard(state) {
    const a = state.article;
    const reviews = a.reviews || [];
    const items = reviews.slice().reverse().map((r) => {
      const anchors = (r.anchors || []).map((an) => {
        const idx = paraIndexById(a, an.paragraphId);
        const exists = idx >= 0;
        const label = exists ? `第 ${idx + 1} 段` : "原段落（当前版本已删除）";
        return `
        <li class="review-anchor">
          <div class="review-anchor-row">
            <button type="button" class="loc-chip" data-action="locate-anchor" data-aid="${esc(an.id)}"
              ${exists ? "" : "disabled title=\"该段落已在后续修改中删除\""}>
              <span class="loc-pin">📍</span>${esc(label)}${an.quote ? ` · “${esc(truncate(an.quote, 22))}”` : ""}
            </button>
            ${exists ? `<button type="button" class="btn tiny" data-action="locate-anchor" data-aid="${esc(an.id)}">定位</button>` : `<span class="anchor-gone">锚点段落已删除，意见保留</span>`}
          </div>
          ${an.note ? `<p class="anchor-note">${esc(an.note)}</p>` : ""}
        </li>`;
      }).join("");
      return `
      <li class="review-item action-${esc(r.action)}" id="review-${esc(r.id)}">
        <div class="review-head">
          <span class="action-badge action-${esc(r.action)}">${actionLabel(r.action)}</span>
          <span class="review-meta"><strong>${esc(r.reviewer)}</strong> · ${fmtTime(r.createdAt)}</span>
          <span class="review-meta">基于 <code>v${r.versionNo}</code> · 修订 <code>r${r.revision}</code></span>
        </div>
        <p class="review-comment">${esc(r.comment)}</p>
        ${anchors ? `<ul class="review-anchors">${anchors}</ul>` : ""}
      </li>`;
    }).join("");
    return `
    <section class="card timeline-card" id="timelineCard">
      <div class="card-head">
        <h3>审批记录 · 意见段落定位</h3>
        <span class="count">${reviews.length} 条</span>
      </div>
      ${reviews.length ? `<ol class="timeline">${items}</ol>` : `<div class="timeline-empty">暂无审批记录。审阅人提交「通过 / 退回 / 要求补充」后，意见、所基于版本与状态会保存在这里，锚点可点击定位到具体段落。</div>`}
    </section>`;
  }

  function pickAnalysis(a) {
    const keys = Object.keys(a.analyses || {}).map(Number).sort((x, y) => x - y);
    if (!keys.length) return { analysis: null, stale: false };
    const current = a.versionNo;
    if (a.analyses[String(current)]) return { analysis: a.analyses[String(current)], stale: false };
    const older = keys.filter((k) => k < current);
    const key = older.length ? older[older.length - 1] : keys[keys.length - 1];
    return { analysis: a.analyses[String(key)], stale: key !== current };
  }

  function aiCard(state) {
    const a = state.article;
    const { analysis, stale } = pickAnalysis(a);
    let body;
    if (!analysis) {
      body = `<div class="ai-empty">当前版本 <code>v${a.versionNo}</code> 还没有 AI 分析。<br>编辑点击「提交审批」后，本地 Mock 模型会生成 AI 摘要、修改清单与问题位置。</div>`;
    } else {
      const changes = (analysis.changeList || []).map((c) => {
        const diff = (c.kind === "paragraph_edit" || c.kind === "title") && c.oldText && c.newText
          ? diffHtml(c.oldText, c.newText) : "";
        const locAction = c.paragraphId
          ? `<button type="button" class="btn tiny" data-action="locate-issue" data-pid="${esc(c.paragraphId)}">定位段落</button>` : "";
        return `
        <li class="change-item">
          <div class="change-item-head">
            <span class="change-kind ${esc(c.kind)}">${changeKindLabel(c.kind)}</span>
            <span class="change-location">${esc(c.location)}</span>
            ${locAction}
          </div>
          <div class="change-detail">${esc(c.detail)}</div>
          ${diff}
        </li>`;
      }).join("");
      const issues = (analysis.issues || []).map((is, idx) => `
        <li>
          <button type="button" class="issue-item" style="width:100%;text-align:left" data-action="locate-issue" data-pid="${esc(is.paragraphId)}" data-issue-index="${idx}">
            <div class="issue-head">
              <span class="severity severity-${esc(is.severity)}">${severityLabel(is.severity)}</span>
              <span class="issue-title">${esc(is.title)}</span>
              <span class="loc-chip" style="margin-left:auto">📍 ${esc(is.location)}</span>
            </div>
            ${is.quote ? `<p class="issue-quote">“${esc(truncate(is.quote, 90))}”</p>` : ""}
            <p class="issue-suggestion">建议：${esc(is.suggestion)}</p>
          </button>
        </li>`).join("");
      body = `
        ${stale ? `<div class="stale-note">⚠️ 以下 AI 分析针对 v${analysis.versionNo}；当前内容为 v${a.versionNo}（${a.status === "submitted" ? "审阅期间正文可能已被编辑" : "重新提交后将生成新分析"}）。</div>` : ""}
        <div class="ai-summary">${esc(analysis.summary)}</div>
        <div class="ai-section-title">📋 修改清单（相对上一版本）</div>
        <ul class="change-list">${changes || "<li class='hint'>无</li>"}</ul>
        <div class="ai-section-title">🔎 问题位置（本地 Mock 模型检出，点击定位段落）</div>
        <ul class="issue-list">${issues || "<li class='hint'>未检出问题。</li>"}</ul>
        <p class="hint">模型响应来自本地 Mock（${esc(analysis.model)}），不发起网络请求；问题位置可作为审阅锚点参考。</p>`;
    }
    return `
    <section class="card ai-card">
      <div class="card-head"><h3>AI 审阅辅助</h3><span class="mock-tag">本地 Mock 模型</span></div>
      <div class="card-body">${body}</div>
    </section>`;
  }

  function changeKindLabel(kind) {
    return {
      title: "标题修改", paragraph_add: "新增段落", paragraph_remove: "删除段落",
      paragraph_edit: "段落修改", unchanged: "无改动",
    }[kind] || kind;
  }

  function sideActionCard(state) {
    return state.role === "reviewer" ? reviewPanel(state) : editorActions(state);
  }

  function editorActions(state) {
    const a = state.article;
    const locked = a.status === "approved";
    const submittedWaiting = a.status === "submitted";
    const canSubmit = !locked;
    const submitLabel = a.status === "draft" ? "提交审批"
      : a.status === "returned" || a.status === "supplement_requested" ? "重新提交审批"
      : "再次提交";
    return `
    <section class="card review-card">
      <div class="card-head"><h3>编辑操作</h3><span class="mock-tag">编辑视角</span></div>
      <div class="card-body">
        <button type="button" class="btn primary block big" data-action="save-draft" ${state.busy || locked ? "disabled" : ""}>💾 保存草稿（生成新版本）</button>
        <div style="height:10px"></div>
        <button type="button" class="btn success block big" data-action="submit-article" ${state.busy || !canSubmit ? "disabled" : ""}>📤 ${submitLabel}</button>
        <p class="hint">保存与提交都会写入不可变版本；提交时本地 Mock 生成 AI 分析并把状态置为「待审阅」。${submittedWaiting ? "当前文章已在审阅中：保存新内容后，审阅人提交意见时会收到字段级冲突提示。" : ""}${locked ? "文章已通过归档，正文锁定；可在版本历史中回退。" : ""}</p>
        <div class="ai-section-title">协作提示</div>
        <ul class="hint" style="padding-left:18px;margin:0">
          <li>退回意见中的 📍 定位按钮会滚动并选中对应段落/引文。</li>
          <li>两人同时修改时，保存会返回字段级冲突，可逐字段合并。</li>
          <li>版本历史支持查看快照与一键回退（回退生成新版本，不删历史）。</li>
        </ul>
      </div>
    </section>`;
  }

  function reviewPanel(state) {
    const a = state.article;
    if (a.status !== "submitted") {
      const last = a.reviews[a.reviews.length - 1];
      return `
      <section class="card review-card">
        <div class="card-head"><h3>审批操作</h3><span class="mock-tag">审阅人视角</span></div>
        <div class="card-body outcome-card">
          <div class="outcome-icon">${a.status === "approved" ? "✅" : a.status === "returned" ? "↩️" : "📎"}</div>
          <h4>当前状态：${statusLabel(a.status)}</h4>
          ${last ? `<p class="hint" style="max-width:320px;margin:6px auto">最近一次操作：<strong>${actionLabel(last.action)}</strong>（${esc(last.reviewer)} · v${last.versionNo}）。修改后的文章由编辑重新提交后，可再次审批。</p>` : `<p class="hint">文章尚未进入待审阅状态。</p>`}
          <button type="button" class="btn" data-action="goto-timeline">查看审批记录</button>
        </div>
      </section>`;
    }
    const form = state.reviewForm;
    const anchors = form.anchors.map((an, i) => `
      <div class="anchor-edit-item">
        <div class="ae-top">
          <span class="loc-chip">📍 ${paraLabel(a, an.paragraphId)}${an.quote ? ` · “${esc(truncate(an.quote, 16))}”` : ""}</span>
          <button type="button" class="btn tiny danger" data-action="remove-anchor" data-index="${i}">移除</button>
        </div>
        ${an.note ? `<p class="anchor-note" style="margin-top:4px">${esc(an.note)}</p>` : ""}
      </div>`).join("");
    return `
    <section class="card review-card" id="reviewPanel">
      <div class="card-head"><h3>审批操作</h3><span class="state-pill status-badge status-submitted">待审阅 · v${a.versionNo}</span></div>
      <div class="card-body">
        <div class="action-options" role="radiogroup" aria-label="审批动作">
          <label class="action-opt approve"><input type="radio" name="reviewAction" value="approve" ${form.action === "approve" ? "checked" : ""}><span class="opt-icon">✅</span>通过</label>
          <label class="action-opt return"><input type="radio" name="reviewAction" value="return" ${form.action === "return" ? "checked" : ""}><span class="opt-icon">↩️</span>退回</label>
          <label class="action-opt supplement"><input type="radio" name="reviewAction" value="supplement" ${form.action === "supplement" ? "checked" : ""}><span class="opt-icon">📎</span>要求补充</label>
        </div>
        <label class="form-label" for="reviewComment">审批意见（随记录与版本永久保留）</label>
        <textarea id="reviewComment" class="form-textarea" rows="4" placeholder="请填写审批意见：结论、依据与修改要求…">${esc(form.comment)}</textarea>
        <label class="form-label">问题定位（${form.anchors.length}）</label>
        <div class="anchor-edit-list">${anchors || `<p class="hint" style="margin:0">尚未添加定位。切换到「预览 · 定位」，在正文中选中文字后点击「标记问题位置」。</p>`}</div>
        <button type="button" class="btn primary block big" data-action="submit-review" ${state.busy ? "disabled" : ""}>提交审批结果</button>
        <p class="hint">提交将记录动作、意见、锚点、所基于版本 <code>v${a.versionNo}</code> 与状态；若文章在此期间被编辑，服务器返回字段级冲突，可刷新后重新提交。</p>
      </div>
    </section>`;
  }

  window.Render = {
    esc, paraLabel, collectAnchors, anchorsForPid, highlightParagraph,
    articleList, loadingHtml, emptyHtml, workspace,
    detailHead, statusBanners, contentCard, editorView, previewView,
    timelineCard, aiCard, reviewPanel, editorActions, sideActionCard, pickAnalysis,
  };
})();
