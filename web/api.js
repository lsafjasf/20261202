// 所有后端接口调用集中在此，保持页面逻辑与请求细节分离。
const api = {
  async request(method, url, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(url, opts);
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      throw new Error(data.error || `请求失败：${resp.status}`);
    }
    return data;
  },

  candidates() {
    return this.request("GET", "/api/candidates");
  },
  jobs() {
    return this.request("GET", "/api/jobs");
  },
  matches() {
    return this.request("GET", "/api/matches");
  },
  createMatch(candidateId, jobId) {
    return this.request("POST", "/api/matches", {
      candidate_id: candidateId,
      job_id: jobId,
    });
  },
  getMatch(candidateId, jobId) {
    return this.request("GET", `/api/matches/${candidateId}/${jobId}`);
  },
  recalculate(candidateId, jobId, weights) {
    return this.request(
      "POST",
      `/api/matches/${candidateId}/${jobId}/recalculate`,
      { weights },
    );
  },
  saveMarks(candidateId, jobId, marks) {
    return this.request(
      "PUT",
      `/api/matches/${candidateId}/${jobId}/marks`,
      { marks },
    );
  },
  saveManual(candidateId, jobId, payload) {
    return this.request(
      "PUT",
      `/api/matches/${candidateId}/${jobId}/manual`,
      payload,
    );
  },
  overview(candidateId) {
    return this.request("GET", `/api/candidates/${candidateId}/overview`);
  },
  bumpJobVersion(jobId, requirements) {
    return this.request("POST", `/api/jobs/${jobId}/version`, { requirements });
  },
};
