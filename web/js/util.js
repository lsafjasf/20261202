/* 原生 JS 工具集：无任何框架与依赖。 */
(function () {
  "use strict";

  function esc(value) {
    if (value === null || value === undefined) return "";
    return String(value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function escAttr(value) {
    return esc(value);
  }

  function truncate(text, n) {
    const s = String(text || "");
    return s.length > n ? s.slice(0, n) + "…" : s;
  }

  function pad(n) { return String(n).padStart(2, "0"); }

  function fmtTime(iso) {
    if (!iso) return "—";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return "—";
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function fmtRelative(iso) {
    if (!iso) return "—";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return "—";
    const diff = Date.now() - d.getTime();
    const min = Math.floor(diff / 60000);
    if (min < 1) return "刚刚";
    if (min < 60) return `${min} 分钟前`;
    const hour = Math.floor(min / 60);
    if (hour < 24) return `${hour} 小时前`;
    const day = Math.floor(hour / 24);
    if (day < 30) return `${day} 天前`;
    return fmtTime(iso);
  }

  function uid(prefix) {
    return `${prefix || "id"}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
  }

  function statusLabel(status) {
    return {
      draft: "草稿",
      submitted: "待审阅",
      approved: "已通过",
      returned: "已退回",
      supplement_requested: "要求补充",
    }[status] || status;
  }

  function actionLabel(action) {
    return { approve: "通过", return: "退回", supplement: "要求补充" }[action] || action;
  }

  function kindLabel(kind) {
    return { create: "创建", save: "保存", submit: "提交", rollback: "回退" }[kind] || kind;
  }

  function severityLabel(sev) {
    return { high: "高优先级", medium: "中优先级", low: "低优先级" }[sev] || sev;
  }

  function escapeRegExp(s) {
    return String(s).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  }

  // 字符级 LCS diff，返回 [{type:'del'|'add'|'same', text}]，供修改清单渲染。
  function charDiff(oldText, newText) {
    const a = Array.from(oldText || "");
    const b = Array.from(newText || "");
    const n = a.length, m = b.length;
    const dp = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) {
        dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
      }
    }
    const ops = [];
    let i = 0, j = 0;
    const push = (type, ch) => {
      const last = ops[ops.length - 1];
      if (last && last.type === type) last.text += ch;
      else ops.push({ type, text: ch });
    };
    while (i < n && j < m) {
      if (a[i] === b[j]) { push("same", a[i]); i++; j++; }
      else if (dp[i + 1][j] >= dp[i][j + 1]) { push("del", a[i]); i++; }
      else { push("add", b[j]); j++; }
    }
    while (i < n) { push("del", a[i]); i++; }
    while (j < m) { push("add", b[j]); j++; }
    return ops;
  }

  // 把 diff ops 压缩为按行/片段的 HTML（删除与新增分段展示）。
  function diffHtml(oldText, newText) {
    const ops = charDiff(oldText, newText);
    let del = "", add = "", sameBuffer = "";
    const flushSame = () => {
      if (sameBuffer) { del += esc(sameBuffer); add += esc(sameBuffer); sameBuffer = ""; }
    };
    for (const op of ops) {
      if (op.type === "same") {
        flushSame();
        del += esc(op.text);
        add += esc(op.text);
      } else if (op.type === "del") {
        del += `<span class="diff-del">${esc(op.text)}</span>`;
      } else {
        add += `<span class="diff-add">${esc(op.text)}</span>`;
      }
    }
    flushSame();
    return `<div class="diff-block"><div class="diff-line diff-del">${del || "（空）"}</div><div class="diff-line diff-add">${add || "（空）"}</div></div>`;
  }

  window.U = {
    esc, escAttr, truncate, fmtTime, fmtRelative, uid,
    statusLabel, actionLabel, kindLabel, severityLabel,
    escapeRegExp, charDiff, diffHtml,
  };
})();
