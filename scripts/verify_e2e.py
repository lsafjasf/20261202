#!/usr/bin/env python3
"""End-to-end verification for GoalFlow.

Runs against a live server (BASE_URL env, default http://127.0.0.1:29417)
and exercises the full reviewable loop over the JSON HTTP API:
  1. local mock suggestion + vague-span offsets
  2. employee create/edit/submit
  3. supervisor item-by-item conflict preview + revision
  4. progress preservation across versions (completed checkpoints)
  5. upper-goal change -> layer-by-layer propagation
  6. explicit align/keep/close resolution; descendants never auto-overwritten
  7. audit trail files and reset
"""
import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("BASE_URL", "http://127.0.0.1:29417").rstrip("/")
DATA_DIR = os.environ.get("DATA_DIR", "")
OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))

PASS = 0
FAIL = 0


def check(name, cond, detail=""):
    global PASS, FAIL
    if cond:
        PASS += 1
        print(f"  PASS  {name}")
    else:
        FAIL += 1
        print(f"  FAIL  {name}  {detail}")


def call(method, path, body=None, actor="u-linlan", expect_error=False):
    data = json.dumps(body, ensure_ascii=False).encode("utf-8") if body is not None else None
    req = urllib.request.Request(
        BASE + path, data=data, method=method,
        headers={"Content-Type": "application/json; charset=utf-8", "X-Actor-Id": actor},
    )
    try:
        with OPENER.open(req, timeout=10) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, (json.loads(raw) if raw else {})
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8")
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError:
            payload = {"raw": raw}
        if expect_error:
            return e.code, payload
        raise AssertionError(f"{method} {path} -> HTTP {e.code}: {raw[:500]}")


def state():
    _, d = call("GET", "/api/state")
    return d


def goal(st, gid):
    return next(g for g in st["goals"] if g["id"] == gid)


def patch_from(g):
    return {
        "title": g["title"], "statement": g.get("statement", ""), "metric": g["metric"],
        "baseline": g.get("baseline", ""), "targetValue": g["targetValue"],
        "weight": g.get("weight", 0), "quarter": g["quarter"],
        "checkpoints": [dict(c) for c in g["checkpoints"]],
    }


def cp_field(cpid, attr="deadline"):
    return f"checkpoint:{cpid}:{attr}"


def main():
    print(f"== GoalFlow e2e against {BASE} ==")
    st = state()
    check("seed users", {u["id"] for u in st["users"]} >= {"u-linlan", "u-zhouheng", "u-chenyuan"})
    check("seed tree goals", len(st["goals"]) >= 5, len(st["goals"]))
    g1 = goal(st, "g-emp-1")
    check("seed completed progress on g-emp-1",
          set(g1["doneCheckpointIds"]) == {"cp-e1-1", "cp-e1-2"}, g1.get("doneCheckpointIds"))
    check("seed progress records", len(st["progress"]) == 3, len(st["progress"]))

    # ---------- 1. mock suggestion ----------
    print("-- 1. mock suggestion + vague marking --")
    job = ("我负责订单系统后端开发，希望提升系统性能，优化接口响应速度，"
           "加强监控告警，做好代码质量，完善团队文档协作。")
    _, sug = call("POST", "/api/mock/suggest", {"text": job, "quarter": "2027Q1"})
    check("mock model name", sug["model"].startswith("local-mock-goal-model"), sug.get("model"))
    check("suggest >=3 measurable goals", len(sug["goals"]) >= 3, len(sug["goals"]))
    check("vague spans detected", len(sug["vagueSpans"]) >= 4,
          [v["term"] for v in sug["vagueSpans"]])
    runes = list(job)
    offsets_ok = all("".join(runes[v["start"]:v["end"]]) == v["term"] for v in sug["vagueSpans"])
    check("vague offsets are rune-accurate", offsets_ok)
    deadlines_ok = all(
        len(g["checkpoints"]) == 3 and all(len(c["deadline"]) == 10 for c in g["checkpoints"])
        for g in sug["goals"])
    check("each goal has 3 dated checkpoints", deadlines_ok)
    perf = next(g for g in sug["goals"] if "P95" in g["metric"] or "性能" in g["title"])
    check("performance goal quantifies target", "ms" in perf["targetValue"] or "%" in perf["targetValue"],
          perf["targetValue"])

    # ---------- 2. employee create/edit/submit ----------
    print("-- 2. employee create / edit / submit --")
    p = patch_from({**perf, "quarter": sug["quarter"]})
    p["quarter"] = "2027Q1"
    p["checkpoints"] = [
        {"id": f"cp-e2e-{i+1}", "title": c["title"], "deadline": c["deadline"], "deliverable": c["deliverable"]}
        for i, c in enumerate(perf["checkpoints"])
    ]
    code, created = call("POST", "/api/goals", {**p, "origin": "mock-suggested"}, actor="u-linlan")
    check("create 201", code == 201, code)
    gid = created["id"]
    check("new goal draft v1", created["status"] == "draft" and created["version"] == 1, created)
    p["title"] = p["title"] + "（员工细化）"
    _, edited = call("PUT", f"/api/goals/{gid}", p, actor="u-linlan")
    check("employee edit bumps version", edited["version"] == 2 and "员工细化" in edited["title"], edited["version"])
    _, submitted = call("POST", f"/api/goals/{gid}/submit", {}, actor="u-linlan")
    check("submit -> submitted", submitted["status"] == "submitted", submitted["status"])

    # ---------- 3. supervisor preview + revise ----------
    print("-- 3. supervisor item-by-item conflict preview/revise --")
    p2 = patch_from(submitted)
    p2["targetValue"] = "≤ 120ms（主管收紧）"
    p2["checkpoints"][1]["deadline"] = "2027-02-10"
    _, report = call("POST", f"/api/goals/{gid}/preview-change", p2, actor="u-zhouheng")
    check("review-edit mode", report["mode"] == "review-edit", report["mode"])
    check("preview finds >=2 item changes", report["summary"]["changedFields"] >= 2,
          report["summary"])
    check("preview item conflicts all on root goal",
          all(c["goalId"] == gid for c in report["conflicts"]))
    _, applied = call("POST", f"/api/goals/{gid}/apply-change",
                      {"patch": p2, "note": "主管审核收紧目标", "approve": False}, actor="u-zhouheng")
    check("apply creates v3", applied["goal"]["version"] == 3, applied["goal"]["version"])
    check("root conflicts recorded applied",
          all(c["status"] == "applied" and c["goalId"] == gid for c in applied["conflicts"]))
    _, approved = call("POST", f"/api/goals/{gid}/approve", {"note": "可以"}, actor="u-zhouheng")
    check("manager approve after revision", approved["status"] == "approved", approved["status"])
    st = state()
    revs = [r for r in st["revisions"] if r["goalId"] == gid]
    check("three content revisions kept", {r["version"] for r in revs} == {1, 2, 3},
          [r["version"] for r in revs])

    # ---------- 4. progress survives version change ----------
    print("-- 4. completed progress protected across revision --")
    g1 = goal(state(), "g-emp-1")
    p1 = patch_from(g1)
    p1["targetValue"] = "≤ 150ms"
    for c in p1["checkpoints"]:
        if c["id"] == "cp-e1-2":
            c["deadline"] = "2026-11-18"
    p1["checkpoints"] = [c for c in p1["checkpoints"] if c["id"] != "cp-e1-1"]  # drop completed cp
    _, rep1 = call("POST", "/api/goals/g-emp-1/preview-change", p1, actor="u-zhouheng")
    removal = next((c for c in rep1["conflicts"] if c["field"] == "checkpoint:cp-e1-1" and c["kind"] == "removed"), None)
    check("removing completed CP -> blocking conflict", removal and removal["severity"] == "blocking"
          and removal["hasProgress"], removal)
    date_conf = next((c for c in rep1["conflicts"] if c["field"] == cp_field("cp-e1-2")), None)
    check("date change on completed CP -> blocking", date_conf and date_conf["severity"] == "blocking", date_conf)
    _, res1 = call("POST", "/api/goals/g-emp-1/apply-change",
                   {"patch": p1, "note": "主管调整目标与节点", "approve": False}, actor="u-zhouheng")
    check("g-emp-1 revised to v2", res1["goal"]["version"] == 2)
    st = state()
    g1b = goal(st, "g-emp-1")
    prog1 = [p for p in st["progress"] if p["goalId"] == "g-emp-1"]
    check("progress records untouched (3)", len(prog1) == 3, len(prog1))
    check("completed ids still derived incl. removed cp",
          {"cp-e1-1", "cp-e1-2"} <= set(g1b["doneCheckpointIds"]), g1b.get("doneCheckpointIds"))
    rev_v1 = next(r for r in st["revisions"] if r["id"] == "rev-g-emp-1-v1")
    check("v1 snapshot retains removed checkpoint",
          any(c["id"] == "cp-e1-1" for c in rev_v1["goal"]["checkpoints"]))
    check("v2 snapshot has new target",
          next(r for r in st["revisions"] if r["goalId"] == "g-emp-1" and r["version"] == 2)["goal"]["targetValue"] == "≤ 150ms")

    # ---------- 5. cascade propagation ----------
    print("-- 5. upper-goal change propagates layer by layer --")
    call("POST", "/api/admin/reset", {}, actor="u-chenyuan")
    st = state()
    check("reset restores seed", len(st["conflicts"]) == 0 and goal(st, "g-co-q4")["version"] == 1)
    gco = goal(st, "g-co-q4")
    pco = patch_from(gco)
    pco["targetValue"] = "≥ 99.99%"
    for c in pco["checkpoints"]:
        if c["id"] == "cp-co-2":
            c["deadline"] = "2026-11-13"
    _, crep = call("POST", "/api/goals/g-co-q4/preview-change", pco, actor="u-chenyuan")
    check("upper-change mode", crep["mode"] == "upper-change", crep["mode"])
    check("four propagation layers", crep["summary"]["layers"] == 4, crep["summary"])
    layers_by_goal = {l["goalId"]: l["layer"] for l in crep["layers"]}
    check("layer depths company0/dept1/team2/personal3",
          layers_by_goal.get("g-co-q4") == 0 and layers_by_goal.get("g-dept-q4") == 1
          and layers_by_goal.get("g-team-q4") == 2 and layers_by_goal.get("g-emp-1") == 3,
          layers_by_goal)
    emp1_prop = next((c for c in crep["conflicts"] if c["goalId"] == "g-emp-1"
                      and c["field"] == cp_field("cp-e1-2")), None)
    check("propagation reaches employee completed checkpoint with blocking",
          emp1_prop and emp1_prop["newValue"] == "2026-11-13" and emp1_prop["severity"] == "blocking"
          and emp1_prop["hasProgress"], emp1_prop)
    check("propagation path chain length 4", emp1_prop and len(emp1_prop["path"]) == 4,
          emp1_prop and emp1_prop.get("path"))
    emp2_prop = next((c for c in crep["conflicts"] if c["goalId"] == "g-emp-2"), None)
    check("second employee goal affected", emp2_prop is not None)

    _, capp = call("POST", "/api/goals/g-co-q4/apply-change",
                   {"patch": pco, "note": "大促前收紧可用率与演练节点", "approve": False}, actor="u-chenyuan")
    open_conflicts = [c for c in capp["conflicts"] if c["status"] == "open"]
    applied_root = [c for c in capp["conflicts"] if c["status"] == "applied"]
    check("root revision v2", capp["goal"]["version"] == 2)
    check("root item conflicts applied (2)", len(applied_root) == 2, len(applied_root))
    check("descendant conflicts open (5)", len(open_conflicts) == 5,
          [(c["goalId"], c["field"]) for c in open_conflicts])

    st = state()
    check("descendant goals NOT auto-revised",
          goal(st, "g-dept-q4")["version"] == 1 and goal(st, "g-team-q4")["version"] == 1
          and goal(st, "g-emp-1")["version"] == 1 and goal(st, "g-emp-2")["version"] == 1)
    check("employee old commitments untouched",
          goal(st, "g-emp-1")["targetValue"] == "≤ 200ms"
          and next(c for c in goal(st, "g-emp-1")["checkpoints"] if c["id"] == "cp-e1-2")["deadline"] == "2026-11-20"
          and next(c for c in goal(st, "g-emp-2")["checkpoints"] if c["id"] == "cp-e2-2")["deadline"] == "2026-11-12")
    check("employee progress still present after cascade",
          set(goal(st, "g-emp-1")["doneCheckpointIds"]) == {"cp-e1-1", "cp-e1-2"})

    # permission: employee cannot apply an upper-goal revision
    code, err = call("POST", "/api/goals/g-team-q4/apply-change",
                     {"patch": patch_from(goal(st, "g-team-q4")) | {"targetValue": "≤ 999ms"},
                      "note": "x", "approve": False},
                     actor="u-linlan", expect_error=True)
    check("employee forbidden to revise upper goal (403)", code == 403, code)

    # ---------- 6. explicit resolution ----------
    print("-- 6. explicit conflict resolution --")
    st = state()
    c_emp1 = next(c for c in st["conflicts"] if c["goalId"] == "g-emp-1" and c["status"] == "open")
    c_emp2 = next(c for c in st["conflicts"] if c["goalId"] == "g-emp-2" and c["status"] == "open")
    _, r_align = call("POST", f"/api/conflicts/{c_emp1['id']}/resolve",
                      {"decision": "align", "note": "接受提前的演练对齐节点", "actorId": "u-linlan"},
                      actor="u-linlan")
    g_emp1_after = goal(state(), "g-emp-1")
    check("align cuts employee revision v2", g_emp1_after["version"] == 2, g_emp1_after["version"])
    check("align writes propagated deadline",
          next(c for c in g_emp1_after["checkpoints"] if c["id"] == "cp-e1-2")["deadline"] == "2026-11-13")
    check("align keeps completed progress",
          "cp-e1-2" in g_emp1_after["doneCheckpointIds"]
          and len([p for p in state()["progress"] if p["goalId"] == "g-emp-1"]) == 3)
    check("conflict marked aligned", r_align["conflict"]["status"] == "aligned")

    _, r_keep = call("POST", f"/api/conflicts/{c_emp2['id']}/resolve",
                     {"decision": "keep", "note": "质量批次节点维持原承诺，不随团队日期移动", "actorId": "u-linlan"},
                     actor="u-linlan")
    g_emp2_after = goal(state(), "g-emp-2")
    check("keep leaves goal version/content unchanged",
          g_emp2_after["version"] == 1
          and next(c for c in g_emp2_after["checkpoints"] if c["id"] == "cp-e2-2")["deadline"] == "2026-11-12")
    check("conflict marked kept", r_keep["conflict"]["status"] == "kept")

    st = state()
    remaining = [c for c in st["conflicts"] if c["status"] == "open"]
    for c in remaining:
        call("POST", f"/api/conflicts/{c['id']}/resolve",
             {"decision": "close", "note": "主管已与负责人确认对齐", "actorId": "u-zhouheng"},
             actor="u-zhouheng")
    st = state()
    check("all conflicts resolved/closed", all(c["status"] != "open" for c in st["conflicts"]),
          [(c["id"], c["status"]) for c in st["conflicts"]])

    # ---------- 7. audit + persistence files ----------
    print("-- 7. audit trail and JSON files --")
    _, audit = call("GET", "/api/audit")
    types = {e["type"] for e in audit["events"]}
    check("audit contains revision/conflict events",
          {"change_applied", "conflict_aligned", "conflict_kept", "conflict_closed"} <= types, types)
    if DATA_DIR:
        store_path = os.path.join(DATA_DIR, "store.json")
        audit_path = os.path.join(DATA_DIR, "audit.jsonl")
        check("store.json exists", os.path.exists(store_path))
        check("audit.jsonl exists and non-empty",
              os.path.exists(audit_path) and os.path.getsize(audit_path) > 0)
        with open(audit_path, encoding="utf-8") as f:
            lines = [ln for ln in f.read().splitlines() if ln.strip()]
        check("audit.jsonl has append-only event lines", len(lines) >= 15, len(lines))
        with open(store_path, encoding="utf-8") as f:
            persisted = json.load(f)
        check("store.json persists conflicts", len(persisted["conflicts"]) >= 7, len(persisted["conflicts"]))

    # ---------- 8. soft delete + checkin correction ----------
    print("-- 8. soft delete and check-in --")
    _, dg = call("POST", "/api/goals", {
        "title": "临时目标", "metric": "x", "targetValue": "1", "quarter": "2027Q1",
        "checkpoints": [{"id": "cp-tmp-1", "title": "节点", "deadline": "2027-02-01"}],
    }, actor="u-linlan")
    call("DELETE", f"/api/goals/{dg['id']}", actor="u-linlan")
    st = state()
    check("soft-deleted goal retained with status",
          next(g for g in st["goals"] if g["id"] == dg["id"])["status"] == "deleted")
    _, rec = call("POST", "/api/goals/g-emp-2/checkins",
                  {"checkpointId": "cp-e2-1", "kind": "update", "note": "评审规范初稿完成"},
                  actor="u-linlan")
    check("checkin appended", rec["id"].startswith("pr-"))
    call("DELETE", f"/api/checkins/{rec['id']}", actor="u-linlan")
    st = state()
    check("checkin correction removes record", all(p["id"] != rec["id"] for p in st["progress"]))

    print(f"\n== RESULT: {PASS} passed, {FAIL} failed ==")
    sys.exit(1 if FAIL else 0)


if __name__ == "__main__":
    main()
