/* 后端 API 客户端：同源 fetch，错误携带 status 与冲突载荷。 */
(function () {
  "use strict";

  class ApiError extends Error {
    constructor(message, status, data) {
      super(message);
      this.name = "ApiError";
      this.status = status;
      this.data = data || {};
    }
  }

  async function request(method, path, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    let res;
    try {
      res = await fetch(path, opts);
    } catch (networkErr) {
      throw new ApiError("无法连接服务器，请确认 Go 服务已启动（默认 :8080）", 0, {});
    }
    let data = null;
    const text = await res.text();
    if (text) {
      try { data = JSON.parse(text); } catch (_) { data = { message: text }; }
    }
    if (!res.ok) {
      const message = (data && data.message) || `请求失败（HTTP ${res.status}）`;
      throw new ApiError(message, res.status, data || {});
    }
    return data;
  }

  window.API = {
    ApiError,
    health: () => request("GET", "/api/health"),
    listArticles: () => request("GET", "/api/articles"),
    getArticle: (id) => request("GET", `/api/articles/${encodeURIComponent(id)}`),
    createArticle: (payload) => request("POST", "/api/articles", payload),
    saveArticle: (id, payload) => request("PUT", `/api/articles/${encodeURIComponent(id)}`, payload),
    submitArticle: (id, payload) => request("POST", `/api/articles/${encodeURIComponent(id)}/submit`, payload),
    addReview: (id, payload) => request("POST", `/api/articles/${encodeURIComponent(id)}/reviews`, payload),
    rollback: (id, payload) => request("POST", `/api/articles/${encodeURIComponent(id)}/rollback`, payload),
    analysis: (id, version) =>
      request("GET", `/api/articles/${encodeURIComponent(id)}/analysis${version ? `?version=${version}` : ""}`),
    reset: () => request("POST", "/api/reset"),
  };
})();
