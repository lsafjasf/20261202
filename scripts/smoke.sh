#!/usr/bin/env bash
# End-to-end smoke test for Meeting Agenda Studio.
# Builds the Go server, starts it on a random port with a temp DATA_DIR,
# and exercises generate -> locked recalc -> save fault -> retry.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-18099}"
BASE="http://127.0.0.1:${PORT}"
WORK="$(mktemp -d)"
DATA_DIR="${WORK}/data"
BIN="${WORK}/agenda-server"

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "${SERVER_PID}" 2>/dev/null; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -rf "${WORK}"
}
trap cleanup EXIT

log() { printf '\033[1;36m[smoke]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[smoke FAIL]\033[0m %s\n' "$*" >&2; exit 1; }

command -v go >/dev/null || fail "go not found"
command -v curl >/dev/null || fail "curl not found"
command -v jq >/dev/null || fail "jq not found (used to assert JSON)"

log "building server..."
(cd "${ROOT}" && go build -o "${BIN}" .)

log "starting server on ${BASE} (DATA_DIR=${DATA_DIR})"
ADDR=":${PORT}" DATA_DIR="${DATA_DIR}" MOCK_LATENCY_MS=40 "${BIN}" >"${WORK}/server.log" 2>&1 &
SERVER_PID=$!

for i in $(seq 1 50); do
  if curl -fsS "${BASE}/api/health" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "${BASE}/api/health" >/dev/null || { cat "${WORK}/server.log"; fail "server did not become healthy"; }

log "GET /api/meta has 4 goals"
META_GOALS="$(curl -fsS "${BASE}/api/meta" | jq '.goals | length')"
[[ "${META_GOALS}" == "4" ]] || fail "expected 4 goals, got ${META_GOALS}"

log "GET / serves index.html and /app.js"
curl -fsS "${BASE}/" | grep -q '会议议程生成器' || fail "index.html not served"
curl -fsS -o /dev/null -w '%{http_code}' "${BASE}/app.js" | grep -q '^200$' || fail "app.js not served"

log "POST /api/agendas/generate"
curl -fsS -X POST "${BASE}/api/agendas/generate" -H 'Content-Type: application/json' \
  -d @- >"${WORK}/gen.json" <<'JSON'
{
  "goalId": "decision",
  "startAt": "2026-12-02T10:00",
  "attendees": [{"id":"a1","name":"张三"},{"id":"a2","name":"李四"},{"id":"a3","name":"王五"}],
  "materials": [
    {"id":"m1","title":"方案对比","kind":"doc","pages":12},
    {"id":"m2","title":"数据周报","kind":"sheet","pages":8}
  ]
}
JSON
TOTAL="$(jq '.totalMin' "${WORK}/gen.json")"
[[ "${TOTAL}" == "49" ]] || fail "expected generated total 49, got ${TOTAL}"
ITEM_N="$(jq '.items | length' "${WORK}/gen.json")"
[[ "${ITEM_N}" == "4" ]] || fail "expected 4 items, got ${ITEM_N}"

log "lock material item to 30m and recalc with 8 attendees + new material"
jq '{
  goalId:.goalId, startAt:.startAt, title:.title,
  attendees:[{id:"a1",name:"张三"},{id:"a2",name:"李四"},{id:"a3",name:"王五"}]
    + [range(4;9) as $i | {id:("a\($i)"), name:("参会人\($i)")}],
  materials:.materials + [{id:"m3",title:"路线图",kind:"slides",pages:20}],
  items:[.items[] | if .sourceKey=="material:m1" then .+{locked:true,durationMin:30} else . end]
}' "${WORK}/gen.json" >"${WORK}/recalc.json"
curl -fsS -X POST "${BASE}/api/agendas/recalculate" -H 'Content-Type: application/json' \
  -d @"${WORK}/recalc.json" >"${WORK}/recalc_resp.json"
LOCKED_DUR="$(jq '.items[1].durationMin' "${WORK}/recalc_resp.json")"
LOCKED_OT="$(jq '.items[1].overtimeMin' "${WORK}/recalc_resp.json")"
TOTAL2="$(jq '.totalMin' "${WORK}/recalc_resp.json")"
[[ "${LOCKED_DUR}" == "30" ]] || fail "locked duration moved/overwritten: ${LOCKED_DUR}"
[[ "${LOCKED_OT}" == "8" ]] || fail "expected locked overtime 8, got ${LOCKED_OT}"
[[ "${TOTAL2}" == "100" ]] || fail "expected recalculated total 100, got ${TOTAL2}"

log "save succeeds and writes JSON file"
curl -fsS -X POST "${BASE}/api/agendas" -H 'Content-Type: application/json' \
  -d @"${WORK}/recalc_resp.json" >"${WORK}/save1.json"
AID="$(jq -r '.agenda.id' "${WORK}/save1.json")"
[[ -n "${AID}" && -f "${DATA_DIR}/agendas/${AID}.json" ]] || fail "agenda JSON file not written"
# The editor submits the bare agenda object (equivalent to the frontend's state).
jq '.agenda' "${WORK}/save1.json" >"${WORK}/agenda-body.json"

log "inject save fault -> 500 and file stays at version 1"
curl -fsS -X POST "${BASE}/api/dev/faults" -H 'Content-Type: application/json' -d '{"saveFault":true}' >/dev/null
set +e
FAULT_CODE="$(curl -s -o "${WORK}/fault.json" -w '%{http_code}' -X POST "${BASE}/api/agendas" \
  -H 'Content-Type: application/json' -d @"${WORK}/agenda-body.json")"
set -e
[[ "${FAULT_CODE}" == "500" ]] || fail "expected fault HTTP 500, got ${FAULT_CODE}"
jq -e '.error.code=="SAVE_FAILED"' "${WORK}/fault.json" >/dev/null || fail "unexpected fault body"
VER="$(jq '.version' "${DATA_DIR}/agendas/${AID}.json")"
[[ "${VER}" == "1" ]] || fail "failed save mutated state file (version=${VER})"

log "clear fault and resubmit same arrangement -> 200 version 2"
curl -fsS -X POST "${BASE}/api/dev/faults" -H 'Content-Type: application/json' -d '{"saveFault":false}' >/dev/null
curl -fsS -X POST "${BASE}/api/agendas" -H 'Content-Type: application/json' \
  -d @"${WORK}/agenda-body.json" >"${WORK}/save2.json"
RETRY_VER="$(jq '.agenda.version' "${WORK}/save2.json")"
RETRY_ID="$(jq -r '.agenda.id' "${WORK}/save2.json")"
[[ "${RETRY_VER}" == "2" && "${RETRY_ID}" == "${AID}" ]] || fail "retry upsert mismatch: id=${RETRY_ID} ver=${RETRY_VER}"

log "list / get / delete"
[[ "$(curl -fsS "${BASE}/api/agendas" | jq '.agendas | length')" == "1" ]] || fail "list should contain 1 agenda"
curl -fsS "${BASE}/api/agendas/${AID}" | jq -e '.agenda.id=="'${AID}'"' >/dev/null || fail "get failed"
curl -fsS -X DELETE "${BASE}/api/agendas/${AID}" >/dev/null
set +e
GONE="$(curl -s -o /dev/null -w '%{http_code}' "${BASE}/api/agendas/${AID}")"
set -e
[[ "${GONE}" == "404" ]] || fail "expected 404 after delete, got ${GONE}"

log "SMOKE OK: generate / lock-recalc / save-fault-retry / JSON persistence all verified"
