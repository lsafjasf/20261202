// Thin fetch wrapper around the Go standard-library HTTP API.
window.Api = (function () {
  async function request(method, url, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || ("请求失败: " + res.status));
    }
    return data;
  }

  return {
    state: () => request("GET", "/api/state"),
    importFile: async function (file) {
      const fd = new FormData();
      fd.append("file", file);
      const res = await fetch("/api/import", { method: "POST", body: fd });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "导入失败");
      return data;
    },
    editRow: (id, body) => request("PUT", "/api/rows/" + encodeURIComponent(id), body),
    confirm: (rowIds, note) => request("POST", "/api/confirm", { rowIds, note }),
    undo: (batchId) => request("POST", "/api/batches/" + encodeURIComponent(batchId) + "/undo"),
    split: (body) => request("POST", "/api/split", body),
    refund: (body) => request("POST", "/api/refund", body),
    rules: () => request("GET", "/api/rules"),
    saveRules: (rules) => request("PUT", "/api/rules", rules),
    recompute: () => request("POST", "/api/recompute"),
  };
})();
