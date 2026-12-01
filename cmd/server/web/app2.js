// Continued from app.js: task rendering, modals and event wiring.

function studentName(id) {
  const stu = state.data.students.find((s) => s.id === id);
  return stu ? `${stu.name} (${stu.id})` : id;
}

function renderTasks() {
  const tbody = document.getElementById("task-rows");
  const tasks = state.data.tasks;
  if (!tasks.length) {
    tbody.innerHTML = `<tr><td colspan="6" class="muted">暂无跟进任务</td></tr>`;
    return;
  }
  tbody.innerHTML = tasks.map((task) => `
    <tr>
      <td>
        <strong>${esc(task.title)}</strong>
        ${task.note ? `<div class="muted">${esc(task.note)}</div>` : ""}
      </td>
      <td>${esc(studentName(task.studentId))}</td>
      <td>${esc(task.owner)}</td>
      <td><span class="badge ${task.status}">${task.status === "open" ? "未完成" : "已完成"}</span></td>
      <td>${fmtTime(task.createdAt)}</td>
      <td>
        <div class="row-actions">
          <button class="btn subtle small" data-act="task-history" data-id="${task.id}">历史</button>
          ${task.status === "open" ? `<button class="btn small" data-act="task-done" data-id="${task.id}">完成</button>` : ""}
        </div>
      </td>
    </tr>`).join("");
}

function render() {
  const students = visibleStudents();
  renderSummary(visibleStudents());
  renderStudents(students, courseMap());
  renderTasks();
}

function openModal(html) {
  const root = document.getElementById("modal-root");
  root.innerHTML = `<div class="modal-backdrop"><div class="modal">${html}</div></div>`;
  root.querySelector(".modal-backdrop").addEventListener("click", (e) => {
    if (e.target.classList.contains("modal-backdrop")) closeModal();
  });
}
function closeModal() {
  document.getElementById("modal-root").innerHTML = "";
}

function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.style.background = isError ? "#991b1b" : "#111827";
  el.classList.remove("hidden");
  setTimeout(() => el.classList.add("hidden"), 2600);
}

async function safe(fn) {
  try {
    await fn();
  } catch (err) {
    toast(err.message, true);
  }
}

function userOptions(selected = "") {
  return state.data.users.map((u) =>
    `<option value="${esc(u)}" ${u === selected ? "selected" : ""}>${esc(u)}</option>`).join("");
}

function detailModal(stu) {
  const course = courseMap()[stu.courseId];
  const assnRows = stu.assignments.map((a) => `
    <tr><td>${esc(a.title)}</td><td>${ASSN_LABEL[a.status] || a.status}</td><td>${fmtTime(a.submittedAt)}</td>
      <td>${a.late ? "是" : "否"}</td></tr>`).join("");
  const stageRows = (course ? course.stages : []).map((stg) => `
    <tr><td>${esc(stg.name)}</td><td>${pct(stu.stageProgress[stg.id] || 0)}</td></tr>`).join("");
  const logs = (stu.recomputeLog || []).slice(-6).reverse().map((l) =>
    `<li>${esc(l)}</li>`).join("");
  openModal(`
    <h3>${esc(stu.name)} · 学员详情</h3>
    <p class="muted">编号 ${esc(stu.id)} ｜ 负责人 ${esc(stu.owner)} ｜ 最近活动 ${fmtTime(stu.lastActivityAt)}</p>
    <h4>阶段进度</h4>
    <table><thead><tr><th>阶段</th><th>完成度</th></tr></thead><tbody>${stageRows}</tbody></table>
    <h4>最近作业</h4>
    <table><thead><tr><th>作业</th><th>状态</th><th>提交时间</th><th>补交</th></tr></thead><tbody>${assnRows}</tbody></table>
    <h4>重新计算记录</h4>
    <ul class="timeline">${logs || "<li>暂无记录</li>"}</ul>
    <div class="modal-actions"><button class="btn subtle" onclick="closeModal()">关闭</button></div>
  `);
}

function submitModal(stu) {
  const options = stu.assignments.map((a) =>
    `<option value="${esc(a.id)}">${esc(a.title)}（${ASSN_LABEL[a.status] || a.status}）</option>`).join("");
  openModal(`
    <h3>提交 / 补交作业 · ${esc(stu.name)}</h3>
    <div class="field"><label>作业</label><select id="f-assn">${options}</select></div>
    <div class="field"><label><input type="checkbox" id="f-late" /> 标记为补交（触发重新分类）</label></div>
    <div class="modal-actions">
      <button class="btn subtle" onclick="closeModal()">取消</button>
      <button class="btn" id="f-confirm">确认提交</button>
    </div>`);
  document.getElementById("f-confirm").onclick = () => safe(async () => {
    await api(`/api/students/${encodeURIComponent(stu.id)}/submit`, {
      method: "POST",
      body: JSON.stringify({
        assignmentId: document.getElementById("f-assn").value,
        late: document.getElementById("f-late").checked,
      }),
    });
    closeModal();
    await refresh();
    toast("作业已提交，进度已重新计算");
  });
}
