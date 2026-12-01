#!/usr/bin/env bash
# End-to-end smoke check: builds the Go app, seeds a temp JSON store, starts
# the server on a free local port, and exercises the key API flows with curl.
# Usage: bash scripts/smoke.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BIN="$(mktemp -d)/focusreview"
DATA="$(mktemp -d)/store.json"
PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
ADDR="127.0.0.1:${PORT}"
BASE="http://${ADDR}"

echo "==> go build"
go build -o "$BIN" ./cmd/focusreview

"$BIN" -addr "$ADDR" -data "$DATA" -reset >"${DATA}.log" 2>&1 &
PID=$!
trap 'kill "$PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 60); do
  if curl -sf "${BASE}/api/meta" >/dev/null 2>&1; then break; fi
  sleep 0.25
done

echo "==> static assets"
curl -sf "${BASE}/" | grep -q "专注复盘"
curl -sf "${BASE}/app.js" | grep -q "buildReport"
curl -sf "${BASE}/styles.css" | grep -q "reason-bars"

echo "==> meta / rule comparability"
curl -sf "${BASE}/api/meta" | python3 -c '
import json,sys
d=json.load(sys.stdin)
assert d["currentRule"]["version"]=="v2"
w={x["weekId"]:x for x in d["weeks"]}
assert w["2026-W47"]["comparable"] is False
assert w["2026-W48"]["comparable"] is True
print("meta ok:", [(x["weekId"], x["comparable"]) for x in d["weeks"]])
'

echo "==> create session + save weekly review"
curl -sf -X POST "${BASE}/api/sessions" -H 'Content-Type: application/json' -d '{
  "date":"2026-12-02","taskId":"t_focus_review","taskName":"个人专注复盘页","taskVersion":"v3",
  "plannedMin":60,"actualMin":58,
  "interruptions":[{"rawReason":"手机通知","count":1},{"rawReason":"走神","count":1}]
}' | python3 -c 'import json,sys; d=json.load(sys.stdin); assert d["session"]["analysis"]["score"]>0; print("session ok:", d["session"]["id"])'

curl -sf -X PUT "${BASE}/api/weekly/2026-W49" -H 'Content-Type: application/json' -d '{
  "title":"W49 复盘","conclusion":"冒烟测试结论：手机干扰下降。",
  "adjustments":["专注前把手机放到抽屉","45 分钟切块"]
}' | python3 -c 'import json,sys; d=json.load(sys.stdin); assert d["review"]["comparable"] is True; print("review ok:", d["review"]["weekId"])'

echo "==> cross-week merge"
curl -sf -X POST "${BASE}/api/cross-week/report" -H 'Content-Type: application/json' -d '{"weekIds":["2026-W47","2026-W48","2026-W49"]}' | python3 -c '
import json,sys
r=json.load(sys.stdin)
phone=next(m for m in r["mergedReasons"] if m["reasonKey"]=="phone_notify")
assert phone["totalCount"]==13, phone["totalCount"]
w47=next(w for w in r["weeks"] if w["weekId"]=="2026-W47")
assert w47["comparable"] is False and w47["incomparableReason"]
focus=next(t for t in r["taskVersionAlignments"] if t["taskId"]=="t_focus_review")
assert [v["taskVersion"] for v in focus["versions"]]==["v1","v2","v3"]
assert r["preservedRecordCount"]==12
print("cross-week ok: phone=", phone["totalCount"], "aliases=", len(phone["aliases"]), "trend=", focus["trend"])
'

echo "==> smoke passed on ${BASE}"
