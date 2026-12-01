(function () {
  "use strict";

  let state = { rows: [], batches: [], rules: {}, lowConfidenceThreshold: 0.7 };

  const $ = (id) => document.getElementById(id);
  const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const money = (row) =>
    (row.amount < 0 ? "-" : "") + row.currency + " " + Math.abs(row.amount).toFixed(2);
  const scoreClass = (row) =>
    row.suggestion.score >= state.lowConfidenceThreshold ? "high" : "low";
  const statusLabel = {
    pending: "待确认", confirmed: "已确认", split: "已拆分", reversed: "已冲正",
  };

  async function refresh() {
    state = await Api.state();
    render();
  }

  function render() {
    $("ruleVersion").textContent = state.rules.version || "-";
    $("threshold").textContent = state.lowConfidenceThreshold;
    renderLowTable();
    renderAllTable();
    renderBatches();
  }

  const locked = (row) => row.status === "confirmed";
  const isLow = (row) => row.status === "pending" &&
    row.suggestion.score < state.lowConfidenceThreshold;

  function actionButtons(row) {
    const btns = [];
    if (!locked(row)) {
      btns.push(`<button data-act="edit" data-id="${row.id}">修改</button>`);
      if (row.txnType === "expense") {
        btns.push(`<button data-act="split" data-id="${row.id}">拆分</button>`);
      }
      if (row.txnType !== "refund") {
        btns.push(`<button data-act="refund" data-id="${row.id}">退款</button>`);
      }
    } else {
      btns.push(`<button data-act="evidence" data-id="${row.id}">证据</button>`);
    }
    return btns.join(" ");
  }

  function rowClass(row) {
    if (row.txnType === "split") return "split-row";
    if (row.txnType === "refund") return "refund-row";
    return "";
  }

  function renderLowTable() {
    const rows = state.rows.filter(isLow);
    $("lowCount").textContent = rows.length;
    const tbody = $("lowTable").querySelector("tbody");
    tbody.innerHTML = rows.map((row) => `
      <tr class="${rowClass(row)}">
        <td><input type="checkbox" class="low-check" value="${row.id}"></td>
        <td>${esc(row.id)}</td>
        <td>${esc(row.merchant)}</td>
        <td class="wrap">${esc(row.desc)}</td>
        <td>${esc(money(row))}</td>
        <td>${esc(row.suggestion.category)}</td>
        <td>${esc(row.suggestion.project)}</td>
        <td class="wrap">${esc(row.suggestion.basis)}</td>
        <td class="wrap">${esc(row.suggestion.reason)}</td>
        <td class="score ${scoreClass(row)}">${row.suggestion.score.toFixed(2)}</td>
        <td>${actionButtons(row)}</td>
      </tr>`).join("") ||
      `<tr><td colspan="11" style="text-align:center;color:#6b7580">暂无低置信度记录</td></tr>`;
  }

  function renderAllTable() {
    const filter = $("statusFilter").value;
    const rows = state.rows.filter((r) => filter === "all" || r.status === filter);
    $("totalCount").textContent = state.rows.length;
    const tbody = $("allTable").querySelector("tbody");
    tbody.innerHTML = rows.map((row) => `
      <tr class="${rowClass(row)}">
        <td>${locked(row) ? "" : `<input type="checkbox" class="all-check" value="${row.id}">`}</td>
        <td>${esc(row.id)}</td>
        <td>${esc(row.merchant)}</td>
        <td class="wrap">${esc(row.desc)}</td>
        <td>${esc(money(row))}</td>
        <td>${esc({ expense: "费用", split: "拆分", refund: "退款" }[row.txnType])}</td>
        <td>${esc(row.suggestion.category)}</td>
        <td>${esc(row.suggestion.project)}</td>
        <td class="wrap">${esc(row.suggestion.basis)}</td>
        <td class="score ${scoreClass(row)}">${row.suggestion.score.toFixed(2)}</td>
        <td><span class="status ${row.status}">${statusLabel[row.status] || row.status}</span></td>
        <td>${actionButtons(row)}</td>
      </tr>`).join("") ||
      `<tr><td colspan="12" style="text-align:center;color:#6b7580">暂无记录</td></tr>`;
  }

  function renderBatches() {
    const el = $("batches");
    if (!state.batches.length) {
      el.innerHTML = `<p class="hint">尚无确认批次。</p>`;
      return;
    }
    el.innerHTML = state.batches.slice().reverse().map((b) => `
      <div class="batch ${b.undone ? "undone" : ""}">
        <div class="info">
          <b>${esc(b.id)}</b>
          <span>${b.rowIds.length} 行</span>
          <span>${esc(b.createdAt)}</span>
          ${b.note ? `<span>备注：${esc(b.note)}</span>` : ""}
          ${b.undone ? `<span class="status reversed">已撤销</span>` : ""}
        </div>
        <button data-act="undo" data-id="${b.id}" ${b.undone ? "disabled" : ""}>
          ${b.undone ? "已撤销" : "撤销整批"}
        </button>
      </div>`).join("");
  }

  function setMsg(id, text, ok) {
    const el = $(id);
    el.textContent = text || "";
    el.className = "msg " + (text ? (ok ? "ok" : "err") : "");
  }

  function checkedValues(selector) {
    return Array.from(document.querySelectorAll(selector + ":checked")).map((c) => c.value);
  }

  async function confirmRows(ids, note) {
    if (!ids.length) {
      alert("请先勾选要确认的行");
      return;
    }
    const res = await Api.confirm(ids, note || "");
    await refresh();
    return res.locked;
  }

  // ---- modal helpers -----------------------------------------------------
  function openModal(title, html, onOk) {
    $("modalTitle").textContent = title;
    $("modalContent").innerHTML = html;
    $("modal").classList.remove("hidden");
    $("modalOk").onclick = async () => {
      try {
        await onOk();
        $("modal").classList.add("hidden");
        await refresh();
      } catch (err) {
        alert(err.message);
      }
    };
  }
  $("modalCancel").onclick = () => $("modal").classList.add("hidden");

  function editModal(row) {
    openModal("修改分类 - " + row.id, `
      <label>类别<input id="mCategory" value="${esc(row.suggestion.category)}"></label>
      <label>项目<input id="mProject" value="${esc(row.suggestion.project)}"></label>
      <label>理由<textarea id="mReason" rows="3">${esc(row.suggestion.reason)}</textarea></label>
    `, async () => {
      await Api.editRow(row.id, {
        category: $("mCategory").value.trim(),
        project: $("mProject").value.trim(),
        reason: $("mReason").value.trim(),
      });
    });
  }

  function evidenceModal(row) {
    const ev = row.evidence || {};
    const snap = ev.snapshot || {};
    openModal("确认证据 - " + row.id, `
      <div class="evidence">
        <div>确认时间：${esc(ev.confirmedAt)}</div>
        <div>确认批次：${esc(ev.confirmBatch)}</div>
        <div>是否人工修改过：${ev.manualEdit ? "是" : "否"}</div>
        <div>锁定类别 / 项目：${esc(snap.category)} / ${esc(snap.project)}</div>
        <div>分类依据：${esc(snap.basis)}</div>
        <div>理由：${esc(snap.reason)}</div>
        <div>规则版本：${esc(snap.ruleVer)}，模型来源：${esc(snap.source)}</div>
        <div>原始商户：${esc(ev.originalMerchant)}</div>
        <div>原始描述：${esc(ev.originalDesc)}</div>
        <div>原始金额：${esc(ev.originalAmount)}</div>
        <div>输入哈希：<code>${esc(ev.inputHash)}</code></div>
      </div>
      <p class="hint">规则版本变化或重算不会修改以上证据，只有撤销批次才会解锁。</p>
    `, async () => {});
  }

  function splitModal(row) {
    openModal("拆分费用 - " + row.id, `
      <p class="hint">各部分金额合计须等于 ${row.amount.toFixed(2)}，至少拆成两部分。</p>
      <div id="splitParts"></div>
      <button type="button" id="addPart">+ 添加一行</button>
    `, async () => {
      const parts = Array.from(document.querySelectorAll(".split-part")).map((el) => ({
        amount: parseFloat(el.querySelector(".p-amount").value),
        category: el.querySelector(".p-category").value.trim(),
        project: el.querySelector(".p-project").value.trim(),
        reason: el.querySelector(".p-reason").value.trim(),
      }));
      await Api.split({ rowId: row.id, parts });
    });
    const wrap = $("splitParts");
    const addPart = (amount) => {
      const div = document.createElement("div");
      div.className = "split-part";
      div.innerHTML = `
        <label>金额<input class="p-amount" type="number" step="0.01" value="${amount ?? ""}"></label>
        <label>类别<input class="p-category"></label>
        <label>项目<input class="p-project"></label>
        <label>理由<input class="p-reason"></label>`;
      wrap.appendChild(div);
    };
    addPart(+(row.amount / 2).toFixed(2));
    addPart(+(row.amount / 2).toFixed(2));
    $("addPart").onclick = () => addPart();
  }

  function refundModal(row) {
    openModal("退款冲正 - " + row.id, `
      <label>退款金额（正数）<input id="rfAmount" type="number" step="0.01" value="${row.amount}"></label>
      <label>冲正理由<textarea id="rfReason" rows="3"></textarea></label>
      <p class="hint">退款行以负数金额加入并按当前规则分类；已确认的原始行保持锁定与证据不变。</p>
    `, async () => {
      await Api.refund({
        rowId: row.id,
        amount: parseFloat($("rfAmount").value),
        reason: $("rfReason").value.trim(),
      });
    });
  }

  // ---- events ------------------------------------------------------------
  $("importForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const file = $("csvFile").files[0];
    if (!file) return;
    try {
      const res = await Api.importFile(file);
      await refresh();
      const skip = res.skipped && res.skipped.length
        ? "；跳过 " + res.skipped.length + " 行重复记录" : "";
      const n = res.state.rows.length;
      setMsg("importMsg", "导入完成，当前共 " + n + " 条记录" + skip, true);
    } catch (err) {
      setMsg("importMsg", err.message, false);
    }
  });

  $("confirmLow").onclick = async () => {
    try {
      const n = await confirmRows(checkedValues(".low-check"), "低置信度复核批量确认");
      setMsg("importMsg", "已确认 " + (n || 0) + " 行，可在批次中撤销", true);
    } catch (err) { alert(err.message); }
  };

  $("confirmAllPending").onclick = async () => {
    const ids = state.rows.filter((r) => !locked(r) && r.status === "pending").map((r) => r.id);
    try {
      const n = await confirmRows(ids, "全部待确认批量确认");
      alert("已确认 " + (n || 0) + " 行");
    } catch (err) { alert(err.message); }
  };

  $("statusFilter").onchange = renderAllTable;

  $("lowSelectAll").onchange = (e) =>
    document.querySelectorAll(".low-check").forEach((c) => (c.checked = e.target.checked));
  $("allSelectAll").onchange = (e) =>
    document.querySelectorAll(".all-check").forEach((c) => (c.checked = e.target.checked));

  document.addEventListener("click", async (e) => {
    const btn = e.target.closest("button[data-act]");
    if (!btn) return;
    const row = state.rows.find((r) => r.id === btn.dataset.id);
    try {
      switch (btn.dataset.act) {
        case "edit": editModal(row); break;
        case "evidence": evidenceModal(row); break;
        case "split": splitModal(row); break;
        case "refund": refundModal(row); break;
        case "undo": {
          const res = await Api.undo(btn.dataset.id);
          await refresh();
          alert("已撤销，恢复 " + res.restored + " 行为待确认");
          break;
        }
      }
    } catch (err) { alert(err.message); }
  });

  // ---- rules editor ------------------------------------------------------
  function loadRulesEditor() {
    const copy = JSON.parse(JSON.stringify(state.rules));
    delete copy.version;
    delete copy.updatedAt;
    $("rulesEditor").value = JSON.stringify(copy, null, 2);
  }

  $("saveRules").onclick = async () => {
    try {
      const rules = JSON.parse($("rulesEditor").value);
      const res = await Api.saveRules(rules);
      await refresh();
      loadRulesEditor();
      setMsg("rulesMsg",
        "已保存新版本 " + res.recompute.ruleVersion +
        "，重算 " + res.recompute.recomputed + " 行，跳过已确认 " +
        res.recompute.skippedLocked + " 行", true);
    } catch (err) {
      setMsg("rulesMsg", "规则无效：" + err.message, false);
    }
  };

  $("recompute").onclick = async () => {
    try {
      const res = await Api.recompute();
      await refresh();
      setMsg("rulesMsg",
        "重算完成：更新 " + res.recompute.recomputed +
        " 行，已确认跳过 " + res.recompute.skippedLocked + " 行", true);
    } catch (err) {
      setMsg("rulesMsg", err.message, false);
    }
  };

  refresh().then(loadRulesEditor).catch((err) =>
    setMsg("importMsg", "初始化失败: " + err.message, false));

  window.__app = { refresh, get state() { return state; } };
})();
