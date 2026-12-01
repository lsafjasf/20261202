let questions = [];

const $ = (id) => document.getElementById(id);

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
  renderQuestion();
  loadHistory();
}

function currentQuestion() {
  return questions.find((q) => q.id === $("questionSelect").value);
}

function renderQuestion() {
  const q = currentQuestion();
  if (!q) return;
  $("qTitle").textContent = q.title;
  $("qPrompt").textContent = q.prompt;
  $("feedbackCard").classList.add("hidden");
  $("retryBtn").classList.add("hidden");
}

function renderFeedback(fb, q) {
  $("feedbackCard").classList.remove("hidden");
  $("fbScore").textContent = fb.score;
  $("fbMax").textContent = fb.maxScore;
  $("fbRule").textContent = `（评分规则 v${fb.ruleVersion}）`;

  const errs = $("fbErrors");
  errs.innerHTML = "<h3>错误位置</h3>";
  if (!fb.errors || fb.errors.length === 0) {
    errs.innerHTML += "<p>没有发现错误，做得很好！</p>";
  } else {
    for (const e of fb.errors) {
      const div = document.createElement("div");
      div.className = "error-item";
      div.textContent = `【${e.location}】${e.message}`;
      errs.appendChild(div);
    }
  }

  const hints = $("fbHints");
  hints.innerHTML = "";
  if (!fb.hints || fb.hints.length === 0) {
    hints.innerHTML = '<p class="muted">暂无提示</p>';
  } else {
    fb.hints.forEach((h, i) => {
      const d = document.createElement("details");
      const sum = document.createElement("summary");
      sum.textContent = `提示 ${i + 1}`;
      d.appendChild(sum);
      const p = document.createElement("p");
      p.textContent = h;
      d.appendChild(p);
      hints.appendChild(d);
    });
  }

  const secs = $("fbSections");
  secs.innerHTML = "";
  if (!fb.reviewSections || fb.reviewSections.length === 0) {
    secs.innerHTML = '<p class="muted">无需复习，全部要点已覆盖</p>';
  } else {
    for (const s of fb.reviewSections) {
      const div = document.createElement("div");
      div.className = "section-item";
      div.textContent = s;
      secs.appendChild(div);
    }
  }

  const ref = $("fbReference");
  if (q.referenceAnswer) {
    ref.innerHTML = "";
    const d = document.createElement("details");
    const sum = document.createElement("summary");
    sum.textContent = "参考答案";
    d.appendChild(sum);
    const p = document.createElement("p");
    p.textContent = q.referenceAnswer;
    d.appendChild(p);
    ref.appendChild(d);
  } else {
    ref.innerHTML = '<p class="muted">教师已隐藏参考答案</p>';
  }
}

async function submitAnswer() {
  const body = {
    questionId: $("questionSelect").value,
    studentId: $("studentId").value.trim(),
    answer: $("answer").value.trim(),
  };
  if (!body.studentId || !body.answer) {
    alert("请填写学号和答案");
    return;
  }
  const res = await fetch("/api/submissions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) {
    alert(data.error || "提交失败");
    return;
  }
  renderFeedback(data.feedback, currentQuestion());
  $("retryBtn").classList.remove("hidden");
  loadHistory();
}

async function loadHistory() {
  const sid = $("studentId").value.trim();
  if (!sid) return;
  const res = await fetch(`/api/submissions?studentId=${encodeURIComponent(sid)}`);
  const list = await res.json();
  const box = $("historyList");
  if (!list.length) {
    box.textContent = "暂无";
    return;
  }
  box.innerHTML = "";
  list.slice().reverse().forEach((v) => {
    const q = questions.find((x) => x.id === v.questionId);
    const div = document.createElement("div");
    div.className = "history-item";
    let text = `#${v.attempt} ${q ? q.title : v.questionId} — ${v.history.score}/${v.history.maxScore} 分（规则 v${v.history.ruleVersion}）`;
    if (v.rejudged) {
      text += `；重判后 ${v.rejudged.score}/${v.rejudged.maxScore} 分（规则 v${v.rejudged.ruleVersion}）`;
    }
    div.textContent = text;
    box.appendChild(div);
  });
}

$("submitBtn").addEventListener("click", submitAnswer);
$("retryBtn").addEventListener("click", () => {
  $("answer").value = "";
  $("answer").focus();
  $("feedbackCard").classList.add("hidden");
});
$("questionSelect").addEventListener("change", () => {
  renderQuestion();
  loadHistory();
});
$("studentId").addEventListener("change", loadHistory);

loadQuestions();
