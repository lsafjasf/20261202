let questions = [];
let rule = null;

const $ = (id) => document.getElementById(id);

function currentQuestion() {
  return questions.find((q) => q.id === $("questionSelect").value);
}

async function loadQuestions() {
  const res = await fetch("/api/questions");
  questions = await res.json();
  const sel = $("questionSelect");
  sel.innerHTML = "";
  for (const q of questions) {
    const opt = document.createElement("option");
    opt.value = q.id;
    opt.textContent = q.title;
    sel.appendChild(opt);
  }
  await Promise.all([loadRule(), loadSubmissions()]);
  syncVisibility();
}

function syncVisibility() {
  const q = currentQuestion();
  $("hideAnswer").checked = q ? q.hideAnswer : false;
}

async function loadRule() {
  const qid = $("questionSelect").value;
  if (!qid) return;
  const res = await fetch(`/api/questions/${qid}/rule`);
  rule = await res.json();
  $("ruleVersion").textContent = `（当前版本 v${rule.version}）`;
  const q = currentQuestion();
  const body = $("ruleBody");
  body.innerHTML = "";
  for (const kp of q.keyPoints) {
    const p = rule.points.find((x) => x.keyPointId === kp.id);
    const tr = document.createElement("tr");
    const tdText = document.createElement("td");
    tdText.textContent = kp.text;
    const tdWeight = document.createElement("td");
    const input = document.createElement("input");
    input.type = "number";
    input.min = "1";
    input.value = p ? p.weight : 10;
    input.dataset.keyPointId = kp.id;
    tdWeight.appendChild(input);
    tr.appendChild(tdText);
    tr.appendChild(tdWeight);
    body.appendChild(tr);
  }
}

async function saveRule() {
  const qid = $("questionSelect").value;
  const points = [...$("ruleBody").querySelectorAll("input")].map((i) => ({
    keyPointId: i.dataset.keyPointId,
    weight: parseInt(i.value, 10) || 0,
  }));
  const res = await fetch(`/api/questions/${qid}/rule`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ points }),
  });
  const data = await res.json();
  if (!res.ok) {
    alert(data.error || "保存失败");
    return;
  }
  rule = data;
  $("ruleVersion").textContent = `（当前版本 v${rule.version}）`;
  alert(`已保存，规则版本升级为 v${rule.version}`);
}

async function toggleVisibility() {
  const qid = $("questionSelect").value;
  const res = await fetch(`/api/questions/${qid}/visibility`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ hideAnswer: $("hideAnswer").checked }),
  });
  if (!res.ok) {
    alert("设置失败");
    return;
  }
  currentQuestion().hideAnswer = $("hideAnswer").checked;
}

async function loadSubmissions() {
  const qid = $("questionSelect").value;
  const res = await fetch(`/api/submissions?questionId=${encodeURIComponent(qid)}`);
  const list = await res.json();
  const body = $("subBody");
  body.innerHTML = "";
  for (const v of list) {
    const tr = document.createElement("tr");
    const answer = v.answer.length > 40 ? v.answer.slice(0, 40) + "…" : v.answer;
    const rejCell = v.rejudged
      ? `<span class="rejudge">${v.rejudged.score}/${v.rejudged.maxScore}（v${v.rejudged.ruleVersion}）</span>`
      : '<span class="muted">未重判</span>';
    tr.innerHTML =
      `<td>${v.studentId}</td><td>#${v.attempt}</td><td title=""></td>` +
      `<td>${v.history.score}/${v.history.maxScore}（v${v.history.ruleVersion}）</td>` +
      `<td>${rejCell}</td><td></td>`;
    tr.children[2].textContent = answer;
    tr.children[2].title = v.answer;
    const btn = document.createElement("button");
    btn.textContent = "按当前规则重判";
    btn.addEventListener("click", () => rejudge(v.id));
    tr.children[5].appendChild(btn);
    body.appendChild(tr);
  }
}

async function rejudge(id) {
  const res = await fetch(`/api/submissions/${id}/rejudge`, { method: "POST" });
  const data = await res.json();
  if (!res.ok) {
    alert(data.error || "重判失败");
    return;
  }
  loadSubmissions();
}

$("saveRuleBtn").addEventListener("click", saveRule);
$("hideAnswer").addEventListener("change", toggleVisibility);
$("questionSelect").addEventListener("change", () => {
  syncVisibility();
  loadRule();
  loadSubmissions();
});

loadQuestions();
