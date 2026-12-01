// Continued from app2.js: owner change, task forms and event wiring.

function ownerModal(stu) {
  const changes = state.data.ownerChanges
    .filter((c) => c.studentId === stu.id)
    .slice(-5)
    .reverse()
    .map((c) => `<li>${fmtTime(c.at)} ${esc(c.from)} → ${esc(c.to)}${c.reason ? " · " + esc(c.reason) : ""}</li>`)
    .join("");
  openModal(`
    <h3>变更负责人 · ${esc(stu.name)}</h3>
    <p class="muted">当前负责人：${esc(stu.owner)}。未完成跟进任务将自动转移，历史记录保留。</p>
    <div class="field"><label>新负责人</label><select id="f-owner">${userOptions()}</select></div>
    <div class="field"><label>变更原因</label><input id="f-reason" placeholder="选填" /></div>
    <h4>历史变更</h4>
    <ul class="timeline">${changes || "<li>暂无变更</li>"}</ul>
    <div class="modal-actions">
      <button class="btn subtle" onclick="closeModal()">取消</button>
      <button class="btn" id="f-confirm">确认变更</button>
    </div>`);
  document.getElementById("f-confirm").onclick = () => safe(async () => {
    const owner = document.getElementById("f-owner").value;
    const reason = document.getElementById("f-reason").value;
    await api(`/api/students/${encodeURIComponent(stu.id)}/owner`, {
      method: "POST",
      body: JSON.stringify({ owner, reason }),
    });
    closeModal();
    await refresh();
    toast("负责人已变更，未完成任务已转移");
  });
}

function taskModal(stu) {
  openModal(`
    <h3>分派跟进任务 · ${esc(stu.name)}</h3>
    <div class="field"><label>负责人</label><select id="f-owner">${userOptions(stu.owner)}</select></div>
    <div class="field"><label>任务标题</label><input id="f-title" placeholder="如：电话回访确认学习计划" /></div>
    <div class="field"><label>备注</label><textarea id="f-note"></textarea></div>
    <div class="modal-actions">
      <button class="btn subtle" onclick="closeModal()">取消</button>
      <button class="btn" id="f-confirm">分派</button>
    </div>`);
  document.getElementById("f-confirm").onclick = () => safe(async () => {
    const title = document.getElementById("f-title").value.trim();
    if (!title) throw new Error("任务标题必填");
    await api("/api/tasks", {
      method: "POST",
      body: JSON.stringify({
        studentId: stu.id,
        owner: document.getElementById("f-owner").value,
        title,
        note: document.getElementById("f-note").value.trim(),
      }),
    });
    closeModal();
    await refresh();
    toast("跟进任务已分派");
  });
}

function taskHistoryModal(task) {
  const items = task.history.map((e) => {
    const route = e.from ? `${esc(e.from)} → ${esc(e.to)}` : (e.to ? `→ ${esc(e.to)}` : "");
    return `<li>${fmtTime(e.at)} <strong>${esc(e.action)}</strong> ${route}
      ${e.detail ? "<div class=\"muted\">" + esc(e.detail) + "</div>" : ""}</li>`;
  }).join("");
  openModal(`
    <h3>任务历史 · ${esc(task.title)}</h3>
    <p class="muted">学员 ${esc(studentName(task.studentId))} ｜ 当前负责人 ${esc(task.owner)}</p>
    <ul class="timeline">${items}</ul>
    <div class="modal-actions"><button class="btn subtle" onclick="closeModal()">关闭</button></div>
  `);
}

const SAMPLE_STUDENT = {
  id: "ST-004",
  name: "周磊",
  courseId: "C-GO101",
  enrolledAt: "2026-11-15T09:00:00Z",
  lastActivityAt: "2026-11-29T09:00:00Z",
  stageProgress: { S1: 1, S2: 0.4 },
  assignments: [
    { id: "A1", stageId: "S1", title: "语法测验", status: "submitted", submittedAt: "2026-11-20T09:00:00Z" },
    { id: "A2", stageId: "S2", title: "goroutine 练习", status: "pending" },
  ],
};

async function importSample() {
  await api("/api/students/import", {
    method: "POST",
    body: JSON.stringify({ students: [SAMPLE_STUDENT] }),
  });
  await refresh();
  toast("示例学员已导入并完成分类");
}

function bind() {
  document.getElementById("search").addEventListener("input", (e) => {
    state.filter.q = e.target.value;
    render();
  });
  document.getElementById("status-filter").addEventListener("change", (e) => {
    state.filter.status = e.target.value;
    render();
  });
  document.getElementById("btn-export").addEventListener("click", () => {
    const params = new URLSearchParams(state.filter);
    window.location.href = `/api/export?${params.toString()}`;
  });
  document.getElementById("btn-seed").addEventListener("click", () => safe(async () => {
    await api("/api/seed", { method: "POST" });
    await refresh();
    toast("已载入 Mock 数据");
  }));
  document.getElementById("btn-import").addEventListener("click", () => safe(importSample));

  document.body.addEventListener("click", (e) => {
    const btn = e.target.closest("button[data-act]");
    if (!btn) return;
    const { act, id } = btn.dataset;
    safe(async () => {
      const stu = state.data.students.find((s) => s.id === id);
      if (act === "pause") { await api(`/api/students/${id}/pause`, { method: "POST" }); await refresh(); toast("课程已暂停并重新分类"); }
      else if (act === "resume") { await api(`/api/students/${id}/resume`, { method: "POST" }); await refresh(); toast("课程已恢复并重新分类"); }
      else if (act === "detail") detailModal(stu);
      else if (act === "submit") submitModal(stu);
      else if (act === "task") taskModal(stu);
      else if (act === "owner") ownerModal(stu);
      else if (act === "task-done") { await api(`/api/tasks/${id}/complete`, { method: "POST" }); await refresh(); toast("任务已完成"); }
      else if (act === "task-history") {
        const task = state.data.tasks.find((t) => t.id === id);
        taskHistoryModal(task);
      }
    });
  });
}

window.closeModal = closeModal;

bind();
refresh().catch((err) => toast(err.message, true));
