/* 弹窗 HTML 构建：新建文章、锚点说明、版本历史、字段级冲突、通用确认。 */
(function () {
  "use strict";
  const U = window.U;
  const { esc, fmtTime, kindLabel } = U;

  function shell(inner, wide) {
    return `<div class="modal-mask" data-action="close-modal-mask">
      <div class="modal${wide ? " wide" : ""}" role="dialog" aria-modal="true">${inner}</div>
    </div>`;
  }

  function createArticle() {
    return shell(`
      <div class="modal-head">
        <h3>新建文章</h3>
        <button type="button" class="modal-close" data-action="close-modal" aria-label="关闭">×</button>
      </div>
      <label class="form-label" for="newTitle">文章标题</label>
      <input id="newTitle" class="form-input" type="text" maxlength="120" placeholder="例如：社区养老服务调研报告" autofocus>
      <label class="form-label" for="newBody">首段正文（可稍后在编辑器中分段）</label>
      <textarea id="newBody" class="form-textarea" rows="5" placeholder="输入第一段正文…"></textarea>
      <p class="hint">创建后生成 v1 版本与草稿状态；可继续添加段落并提交审批。</p>
      <div class="modal-actions">
        <button type="button" class="btn" data-action="close-modal">取消</button>
        <button type="button" class="btn primary" data-action="create-article">创建并编辑</button>
      </div>`);
  }

  function anchorComposer(selection, note) {
    return shell(`
      <div class="modal-head">
        <h3>添加问题定位</h3>
        <button type="button" class="modal-close" data-action="close-modal" aria-label="关闭">×</button>
      </div>
      <div class="ai-summary" style="margin-bottom:0">
        <strong>定位：</strong>${esc(selection.label)}<br>
        <strong>选中原文：</strong>“${esc(selection.quote)}”
      </div>
      <label class="form-label" for="anchorNote">问题说明 / 修改要求</label>
      <textarea id="anchorNote" class="form-textarea" rows="3" placeholder="例如：此处数据缺少来源，请补充样本量与统计口径…">${esc(note || "")}</textarea>
      <div class="modal-actions">
        <button type="button" class="btn" data-action="close-modal">取消</button>
        <button type="button" class="btn primary" data-action="save-anchor">加入审批意见清单</button>
      </div>`);
  }

  function history(article) {
    const versions = article.versions.slice().reverse().map((v) => {
      const current = v.no === article.versionNo;
      const snapshot = v.paragraphs.map((p, i) =>
        `<p><span class="snap-idx">${i + 1}.</span>${esc(p.text)}</p>`).join("");
      return `
      <li class="version-item${current ? " current" : ""}">
        <div class="version-top">
          <span class="version-no">v${v.no}</span>
          <span class="version-kind kind-${esc(v.kind)}">${kindLabel(v.kind)}</span>
          ${current ? `<span class="status-badge status-submitted" style="padding:1px 9px;font-size:11px">当前版本</span>` : ""}
          <span class="version-note">${esc(v.note || "")}</span>
        </div>
        <div class="version-meta">
          <span>${esc(v.author || "未知")}</span>
          <span>${fmtTime(v.createdAt)}</span>
          <span>修订 r${v.revision}</span>
          ${v.basedOn ? `<span>基于/回退自 v${v.basedOn}</span>` : ""}
        </div>
        <div class="version-actions">
          <button type="button" class="btn small" data-action="toggle-version" data-no="${v.no}">查看快照</button>
          <button type="button" class="btn primary small" data-action="rollback" data-no="${v.no}" ${current ? "disabled" : ""}>↩ 回退到此版本</button>
        </div>
        <div class="version-snapshot" id="snapshot-${v.no}" hidden>
          <h4>${esc(v.title)}</h4>${snapshot || "<p>（空正文）</p>"}
        </div>
      </li>`;
    }).join("");
    return shell(`
      <div class="modal-head">
        <h3>版本历史与回退</h3>
        <button type="button" class="modal-close" data-action="close-modal" aria-label="关闭">×</button>
      </div>
      <p class="hint" style="margin-top:-4px">每个版本都是不可变快照。回退会把旧版本内容复制为一个<strong>新版本</strong>（状态回到草稿，需重新提交），不会删除任何历史版本或审批意见。</p>
      <ul class="version-list">${versions}</ul>`, true);
  }

  function conflict(conflict, mode, choices) {
    const fields = conflict.fields.map((f) => fieldRow(f, choices)).join("");
    const resolveLabel = mode === "review" ? "基于最新版本重新提交意见" : "按选择合并并保存";
    const reloadLabel = mode === "review" ? "放弃本次意见并重载" : "放弃我的修改并刷新";
    return shell(`
      <div class="conflict-head">
        <span class="conflict-icon">⚠</span>
        <div>
          <h3>检测到并发修改 · 字段级冲突</h3>
          <p>你的操作基于修订 <code>r${conflict.baseRevision}</code>（内容 v${conflict.baseVersionNo}），服务器当前为 <code>r${conflict.currentRevision}</code>（内容 v${conflict.currentVersionNo}）。下列字段在并发期间发生变化，请逐字段选择保留方式。</p>
        </div>
      </div>
      <div class="conflict-fields">${fields}</div>
      <div class="conflict-actions">
        <button type="button" class="btn" data-action="conflict-history">🕘 查看版本 / 回退</button>
        <button type="button" class="btn" data-action="conflict-reload">${reloadLabel}</button>
        <button type="button" class="btn primary" data-action="conflict-resolve">${resolveLabel}</button>
      </div>`, true);
  }

  function fieldRow(f, choices) {
    const key = f.key;
    const choice = choices[key] || (f.change === "both" ? "mine" : "server");
    const tagClass = `cf-change-${f.change}`;
    const tagText = { both: "双方都改了 · 需选择", server: "服务器已更新", client: "仅你的修改" }[f.change] || f.change;

    if (f.kind === "reviews") {
      const reviews = (f.serverReviews || []).map((r) => `
        <div class="cf-review">
          <span class="action-badge action-${esc(r.action)}">${U.actionLabel(r.action)}</span>
          <strong>${esc(r.reviewer)}</strong> · ${fmtTime(r.createdAt)} · 基于 v${r.versionNo}
          <p>${esc(truncate(r.comment, 160))}</p>
        </div>`).join("");
      return `
      <div class="conflict-field">
        <div class="cf-field-head">
          <span class="cf-field-label">${esc(f.label)}</span>
          <span class="cf-change-tag ${tagClass}">${tagText}</span>
          <span class="hint" style="margin:0">基线 ${f.baseCount} 条意见 → 服务器 ${f.serverCount} 条；状态 ${U.statusLabel(f.baseStatus)} → ${U.statusLabel(f.serverStatus)}</span>
        </div>
        <div class="cf-review-list">${reviews || "<span class='hint'>无新增意见</span>"}</div>
        <div class="cf-choice"><span class="hint" style="margin:0">审批意见是独立留痕记录，合并正文不会覆盖或删除它们。</span></div>
      </div>`;
    }

    if (f.kind === "status") {
      return `
      <div class="conflict-field">
        <div class="cf-field-head">
          <span class="cf-field-label">${esc(f.label)}</span>
          <span class="cf-change-tag ${tagClass}">${tagText}</span>
        </div>
        <div class="cf-grid">
          <div class="cf-cell"><div class="cf-cell-label">基线状态</div><div class="cf-value">${U.statusLabel(f.baseStatus)}</div></div>
          <div class="cf-cell mine"><div class="cf-cell-label">你的操作</div><div class="cf-value">—</div></div>
          <div class="cf-cell server"><div class="cf-cell-label">服务器当前</div><div class="cf-value">${U.statusLabel(f.serverStatus)}</div></div>
        </div>
      </div>`;
    }

    const clientDisplay = f.change === "server" ? "（你未修改该字段，沿用基线）" : (f.client || "（空 / 已删除）");
    const serverDisplay = f.server || "（空 / 已删除）";
    let choiceHtml = "";
    if (f.change === "both") {
      choiceHtml = `
      <div class="cf-choice">
        <label><input type="radio" name="cf-choice-${esc(key)}" data-conflict-key="${esc(key)}" value="mine" ${choice === "mine" ? "checked" : ""}> 采用我的版本</label>
        <label><input type="radio" name="cf-choice-${esc(key)}" data-conflict-key="${esc(key)}" value="server" ${choice === "server" ? "checked" : ""}> 采用服务器版本</label>
      </div>`;
    }
    return `
    <div class="conflict-field">
      <div class="cf-field-head">
        <span class="cf-field-label">${esc(f.label)}</span>
        <span class="cf-change-tag ${tagClass}">${tagText}</span>
      </div>
      <div class="cf-grid">
        <div class="cf-cell"><div class="cf-cell-label">基线版本</div><div class="cf-value">${esc(f.base || "（空）")}</div></div>
        <div class="cf-cell mine"><div class="cf-cell-label">我的修改</div><div class="cf-value">${esc(clientDisplay)}</div></div>
        <div class="cf-cell server"><div class="cf-cell-label">服务器最新</div><div class="cf-value">${esc(serverDisplay)}</div></div>
      </div>
      ${choiceHtml}
    </div>`;
  }

  function confirm(opts) {
    return shell(`
      <div class="modal-head"><h3>${esc(opts.title || "请确认")}</h3></div>
      <p style="margin:0;color:var(--ink-2);line-height:1.8">${esc(opts.message || "")}</p>
      <div class="modal-actions">
        <button type="button" class="btn" data-action="confirm-cancel">${esc(opts.cancelText || "取消")}</button>
        <button type="button" class="btn ${opts.danger ? "danger" : "primary"}" data-action="confirm-ok">${esc(opts.confirmText || "确定")}</button>
      </div>`);
  }

  window.Modals = { shell, createArticle, anchorComposer, history, conflict, confirm };
})();
