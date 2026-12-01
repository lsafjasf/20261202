// 页面级状态与通用工具函数。
const state = {
  candidates: [],
  jobs: [],
  currentView: null,
};

const REASON_TEXT = {
  initial: "首次分析",
  weight_change: "权重/人工标记变化",
  job_version_change: "岗位版本变化",
};

const LEVEL_TEXT = { high: "高匹配", medium: "中匹配", low: "低匹配" };
const STATUS_TEXT = { matched: "匹配", weak: "依据较弱", gap: "缺口" };

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function showToast(message, isError = false) {
  const toast = document.getElementById("toast");
  toast.textContent = message;
  toast.className = `toast ${isError ? "error" : ""}`;
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => toast.classList.add("hidden"), 3200);
}

function selectedCandidateId() {
  return document.getElementById("candidate-select").value;
}

function selectedJobId() {
  return document.getElementById("job-select").value;
}

function findCandidate(id) {
  return state.candidates.find((c) => c.id === id);
}

function findJob(id) {
  return state.jobs.find((j) => j.id === id);
}

function findCase(candidate, caseId) {
  return candidate.cases.find((c) => c.id === caseId);
}
