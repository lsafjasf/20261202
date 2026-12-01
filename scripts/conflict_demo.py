#!/usr/bin/env python3
"""字段级并发冲突演示（仅用 Python 标准库）。

用法：
    python3 scripts/conflict_demo.py                 # 默认 http://127.0.0.1:8080
    BASE_URL=http://127.0.0.1:18080 python3 scripts/conflict_demo.py

脚本会自建一篇文章，模拟“编辑保存”与“审阅人提交意见”并发：
1. 编辑基于 r1 提交 -> v2/r2；
2. 编辑再次保存（r2 -> r3/v3）；
3. 审阅人仍基于旧基线 r2 提交审批 -> 期望 409，打印字段级冲突；
4. 审阅人基于最新 r3 重新提交 -> 201，意见与版本留痕。
"""
import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("BASE_URL", "http://127.0.0.1:8080").rstrip("/")


def call(method, path, body=None):
    data = json.dumps(body, ensure_ascii=False).encode("utf-8") if body is not None else None
    req = urllib.request.Request(
        BASE + path, data=data, method=method,
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read().decode("utf-8"))


def main():
    status, health = call("GET", "/api/health")
    if status != 200 or not health.get("ok"):
        print(f"无法连接服务 {BASE}：{status} {health}")
        return 1
    print(f"[1] 服务健康检查通过：{BASE}")

    status, data = call("POST", "/api/articles", {
        "title": "并发冲突演示文章",
        "owner": "林岚",
        "paragraphs": [{"text": "第一段：原始内容，包含 TODO 占位。"}],
    })
    assert status == 201, (status, data)
    article = data["article"]
    aid, rev = article["id"], article["revision"]
    pid = article["paragraphs"][0]["id"]
    print(f"[2] 已创建文章 {aid}，基线 r{rev}，段落 {pid}")

    status, data = call("POST", f"/api/articles/{aid}/submit", {
        "title": "并发冲突演示文章",
        "baseRevision": rev, "author": "林岚",
        "paragraphs": [{"id": pid, "text": "第一段：已补充演示数据 100 条，来源为台账。"}],
    })
    assert status == 200, (status, data)
    rev = data["article"]["revision"]
    print(f"[3] 编辑提交完成：v{data['article']['versionNo']} / r{rev}，AI 分析已生成")

    status, data = call("PUT", f"/api/articles/{aid}", {
        "title": "并发冲突演示文章",
        "baseRevision": rev, "author": "林岚", "note": "审阅期间继续修改",
        "paragraphs": [{"id": pid, "text": "第一段：编辑在审阅期间改写，数据更新为 120 条。"}],
    })
    assert status == 200, (status, data)
    latest_rev = data["article"]["revision"]
    print(f"[4] 编辑并发保存完成：v{data['article']['versionNo']} / r{latest_rev}")

    stale_rev = rev
    status, data = call("POST", f"/api/articles/{aid}/reviews", {
        "action": "return", "comment": "请核对第一段数据来源。", "reviewer": "周明",
        "baseRevision": stale_rev,
        "anchors": [{"paragraphId": pid, "quote": "100 条", "note": "数据已被编辑更新，请以最新版本为准"}],
    })
    print(f"[5] 审阅人基于旧基线 r{stale_rev} 提交 -> HTTP {status}")
    assert status == 409 and data.get("error") == "conflict", (status, data)
    conflict = data["conflict"]
    print(f"    冲突范围：基线 r{conflict['baseRevision']}（v{conflict['baseVersionNo']}）"
          f" -> 服务器 r{conflict['currentRevision']}（v{conflict['currentVersionNo']}）")
    for field in conflict["fields"]:
        print(f"    - 字段 {field['key']}（{field['label']}）变更类型={field['change']}")
        if field["kind"] == "paragraph":
            print(f"        基线: {field.get('base', '')[:50]}")
            print(f"        服务器: {field.get('server', '')[:50]}")
    print("    前端会逐字段展示 基线/我的/服务器 三列，并提供合并或刷新入口。")

    status, data = call("POST", f"/api/articles/{aid}/reviews", {
        "action": "return", "comment": "已基于最新版本审阅：第一段数据请附来源。",
        "reviewer": "周明", "baseRevision": latest_rev,
        "anchors": [{"paragraphId": pid, "quote": "120 条", "note": "请补充数据来源"}],
    })
    assert status == 201, (status, data)
    review = data["review"]
    print(f"[6] 审阅人基于最新 r{latest_rev} 重新提交成功：{review['action']}，"
          f"意见基于 v{review['versionNo']} / r{review['revision']}，"
          f"文章状态 -> {data['article']['status']}")

    status, data = call("GET", f"/api/articles/{aid}")
    final = data["article"]
    print(f"[7] 最终留痕：版本 {len(final['versions'])} 个，审批意见 {len(final['reviews'])} 条，"
          f"锚点 {len(final['reviews'][-1]['anchors'])} 个，状态 {final['status']}")
    print("CONFLICT_DEMO_OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
