#!/usr/bin/env bash
# LabBorrow contract smoke test.
#
# Requirements: bash, curl, jq. The server must already be running.
# Usage:
#   BASE_URL=http://127.0.0.1:8080 ./scripts/acceptance.sh
#
# The script creates one uniquely named test device because the API has no
# delete endpoint, then runs a full borrow/cancel/lifecycle sequence against it.

set -uo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

PASS=0
FAIL=0
LAST_STATUS=""
LAST_BODY=""

if ! command -v jq >/dev/null 2>&1; then
  echo "jq is required (sudo apt-get install -y jq)" >&2
  exit 2
fi
if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required" >&2
  exit 2
fi

green() { printf '\033[32m%s\033[0m\n' "$*"; }
red() { printf '\033[31m%s\033[0m\n' "$*"; }
dim() { printf '\033[2m%s\033[0m\n' "$*"; }

pass() {
  PASS=$((PASS + 1))
  green "  PASS  $*"
}

fail() {
  FAIL=$((FAIL + 1))
  red "  FAIL  $*"
  if [[ -n "${LAST_STATUS:-}" ]]; then
    dim "        HTTP ${LAST_STATUS} ${LAST_BODY:0:500}"
  fi
}

# api METHOD PATH TOKEN [BODY] [IDEMPOTENCY_KEY]
api() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}" key="${5:-}"
  local out_file="$TMP_DIR/response.json"
  local args=(-sS -o "$out_file" -w '%{http_code}' -X "$method" "$BASE_URL$path" -H 'Accept: application/json')
  [[ -n "$token" ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n "$key" ]] && args+=(-H "Idempotency-Key: $key")
  if [[ -n "$body" ]]; then
    args+=(-H 'Content-Type: application/json' --data-binary "$body")
  fi
  LAST_STATUS="$(curl "${args[@]}" 2>"$TMP_DIR/curl.err")" || {
    echo "curl failed: $(cat "$TMP_DIR/curl.err")" >&2
    LAST_STATUS="000"
    LAST_BODY=""
    return
  }
  LAST_BODY="$(cat "$out_file")"
}

assert_status() {
  local want="$1" label="$2"
  if [[ "$LAST_STATUS" == "$want" ]]; then
    pass "$label HTTP $want"
  else
    fail "$label expected HTTP $want, got $LAST_STATUS"
  fi
}

assert_code() {
  local want="$1" label="$2"
  local got
  got="$(jq -r '.code // "<missing>"' <<<"$LAST_BODY" 2>/dev/null || echo '<invalid-json>')"
  if [[ "$got" == "$want" ]]; then
    pass "$label code=$want"
  else
    fail "$label expected code=$want, got=$got"
  fi
}

assert_eq() {
  local got="$1" want="$2" label="$3"
  if [[ "$got" == "$want" ]]; then
    pass "$label ($got)"
  else
    fail "$label expected [$want], got [$got]"
  fi
}

json() {
  jq -r "$1" <<<"$LAST_BODY"
}

login() {
  local username="$1" password="$2"
  local body
  body="$(jq -nc --arg u "$username" --arg p "$password" '{username:$u,password:$p}')"
  api POST /api/auth/login "" "$body"
  if [[ "$LAST_STATUS" != "200" ]] || [[ "$(json '.code')" != "OK" ]]; then
    fail "login $username failed"
    echo "$LAST_BODY" >&2
    exit 1
  fi
  json '.data.accessToken'
}

echo "LabBorrow contract acceptance"
echo "Base URL: $BASE_URL"
echo

RUN_ID="$(date +%s)-$RANDOM"
FUTURE_START="$(date -d '+2 days 09:00' '+%Y-%m-%dT%H:%M:%S%:z')"
FUTURE_END="$(date -d '+2 days 11:00' '+%Y-%m-%dT%H:%M:%S%:z')"
SECOND_START="$(date -d '+3 days 13:00' '+%Y-%m-%dT%H:%M:%S%:z')"
SECOND_END="$(date -d '+3 days 15:00' '+%Y-%m-%dT%H:%M:%S%:z')"

echo "[1] 登录与鉴权"
api GET /api/equipments
assert_status 401 "未携带 token 查询设备"
assert_code UNAUTHORIZED "未携带 token 查询设备"

STU_A="$(login stu_a 'StuA@12345')"
STU_B="$(login stu_b 'StuB@12345')"
ADMIN="$(login admin 'Admin@12345')"
[[ -n "$STU_A" && -n "$STU_B" && -n "$ADMIN" ]] && pass "三个种子账号登录成功"

api GET "/api/equipments?size=50" "$STU_A"
assert_status 200 "设备列表"
assert_code OK "设备列表"
assert_eq "$(json '[.data.list | map(.id) | (index(1) != null and index(2) != null and index(3) != null)] | .[0]')" 'true' "种子设备 id 1/2/3 存在"
assert_eq "$(json '[.data.list[] | select(.id==3) | .status][0]')" 'MAINTENANCE' "3D 打印机处于维修中"

echo
echo "[2] 管理员创建设备与幂等"
EQUIP_BODY="$(jq -nc --arg n "验收设备-$RUN_ID" --arg m "ACCEPT-$RUN_ID" \
  '{name:$n,model:$m,category:"验收",totalQuantity:2,remark:"acceptance script"}')"
api POST /api/equipments "$STU_A" "$EQUIP_BODY" "stu-equip-$RUN_ID"
assert_status 403 "学生创建设备"
assert_code FORBIDDEN "学生创建设备"

api POST /api/equipments "$ADMIN" "$EQUIP_BODY"
assert_status 400 "创建设备缺少幂等键"
assert_code IDEMPOTENCY_KEY_REQUIRED "创建设备缺少幂等键"

EQUIP_KEY="equip-$RUN_ID"
api POST /api/equipments "$ADMIN" "$EQUIP_BODY" "$EQUIP_KEY"
assert_status 201 "创建设备"
assert_code OK "创建设备"
EQUIP_ID="$(json '.data.id')"
assert_eq "$(json '.data.availableQuantity')" '2' "创建设备可用数=总数"

api POST /api/equipments "$ADMIN" "$EQUIP_BODY" "$EQUIP_KEY"
assert_status 200 "设备创建幂等重放"
assert_code OK "设备创建幂等重放"
assert_eq "$(json '.data.id')" "$EQUIP_ID" "设备幂等重放 id 一致"

CONFLICT_EQUIP_BODY="$(jq -nc --arg n "验收设备-$RUN_ID" --arg m "ACCEPT-$RUN_ID" \
  '{name:$n,model:$m,category:"验收",totalQuantity:3,remark:"acceptance script"}')"
api POST /api/equipments "$ADMIN" "$CONFLICT_EQUIP_BODY" "$EQUIP_KEY"
assert_status 409 "同 key 不同设备请求体"
assert_code IDEMPOTENCY_KEY_CONFLICT "同 key 不同设备请求体"

api POST /api/equipments "$ADMIN" "$EQUIP_BODY" "equip-dup-$RUN_ID"
assert_status 409 "重复设备名称+型号"
assert_code DUPLICATE_EQUIPMENT "重复设备名称+型号"

echo
echo "[3] 学生提交申请与校验"
BORROW_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$FUTURE_START" --arg e "$FUTURE_END" \
  '{equipmentId:$id,quantity:1,startTime:$s,endTime:$e,purpose:"验收脚本借用"}')"
api POST /api/borrow-requests "$STU_A" "$BORROW_BODY"
assert_status 400 "提交申请缺少幂等键"
assert_code IDEMPOTENCY_KEY_REQUIRED "提交申请缺少幂等键"

BORROW_KEY="borrow-$RUN_ID"
api POST /api/borrow-requests "$STU_A" "$BORROW_BODY" "$BORROW_KEY"
assert_status 201 "提交借用申请"
assert_code OK "提交借用申请"
assert_eq "$(json '.data.state')" 'PENDING' "新申请状态为 PENDING"
REQ_ID="$(json '.data.id')"
assert_eq "$(json '.data.availableQuantity // "absent"')" 'absent' "BorrowRequest 无多余可用数字段"
assert_eq "$(json '.data.reviewerId')" 'null' "待审批 reviewerId 为 null"

api POST /api/borrow-requests "$STU_A" "$BORROW_BODY" "$BORROW_KEY"
assert_status 200 "申请幂等重放"
assert_eq "$(json '.data.id')" "$REQ_ID" "申请幂等重放 id 一致"

CONFLICT_BORROW_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$FUTURE_START" --arg e "$FUTURE_END" \
  '{equipmentId:$id,quantity:1,startTime:$s,endTime:$e,purpose:"不同用途"}')"
api POST /api/borrow-requests "$STU_A" "$CONFLICT_BORROW_BODY" "$BORROW_KEY"
assert_status 409 "同 key 不同申请请求体"
assert_code IDEMPOTENCY_KEY_CONFLICT "同 key 不同申请请求体"

BAD_ORDER_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$FUTURE_END" --arg e "$FUTURE_START" \
  '{equipmentId:$id,startTime:$s,endTime:$e,purpose:"时间倒置"}')"
api POST /api/borrow-requests "$STU_A" "$BAD_ORDER_BODY" "bad-order-$RUN_ID"
assert_status 400 "结束时间早于开始时间"
assert_code INVALID_TIME_RANGE "结束时间早于开始时间"

TOO_LONG_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$FUTURE_START" --arg e "$(date -d '+10 days 09:00' '+%Y-%m-%dT%H:%M:%S%:z')" \
  '{equipmentId:$id,startTime:$s,endTime:$e,purpose:"超长跨度"}')"
api POST /api/borrow-requests "$STU_A" "$TOO_LONG_BODY" "too-long-$RUN_ID"
assert_status 400 "跨度超过 7 天"
assert_code INVALID_TIME_RANGE "跨度超过 7 天"

PAST_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$(date -d '-2 hours' '+%Y-%m-%dT%H:%M:%S%:z')" --arg e "$(date -d '-1 hours' '+%Y-%m-%dT%H:%M:%S%:z')" \
  '{equipmentId:$id,startTime:$s,endTime:$e,purpose:"过去时间"}')"
api POST /api/borrow-requests "$STU_A" "$PAST_BODY" "past-$RUN_ID"
assert_status 400 "开始时间早于当前时间-5 分钟"
assert_code INVALID_TIME_RANGE "开始时间早于当前时间-5 分钟"

MAINT_BODY="$(jq -nc --arg s "$FUTURE_START" --arg e "$FUTURE_END" \
  '{equipmentId:3,quantity:1,startTime:$s,endTime:$e,purpose:"维修设备"}')"
api POST /api/borrow-requests "$STU_A" "$MAINT_BODY" "maint-$RUN_ID"
assert_status 409 "维修中设备拦截"
assert_code EQUIPMENT_UNAVAILABLE "维修中设备拦截"

echo
echo "[4] 我的申请与权限"
api GET "/api/borrow-requests/me?state=PENDING&page=1&size=10" "$STU_A"
assert_status 200 "我的申请列表"
assert_code OK "我的申请列表"
assert_eq "$(jq -r --argjson id "$REQ_ID" '[.data.list[] | select(.id==$id)] | length' <<<"$LAST_BODY")" '1' "我的申请包含刚提交记录"

api GET "/api/borrow-requests/$REQ_ID" "$STU_B"
assert_status 403 "学生查看他人申请"
assert_code NOT_OWNER "学生查看他人申请"

api POST "/api/borrow-requests/$REQ_ID/cancel" "$STU_B"
assert_status 403 "学生取消他人申请"
assert_code NOT_OWNER "学生取消他人申请"

api GET "/api/borrow-requests?state=PENDING" "$STU_A"
assert_status 403 "学生访问全部申请列表"
assert_code FORBIDDEN "学生访问全部申请列表"

api GET "/api/borrow-requests?state=PENDING" "$ADMIN"
assert_status 200 "管理员申请列表"
assert_code OK "管理员申请列表"

echo
echo "[5] 取消与名额释放"
api POST "/api/borrow-requests/$REQ_ID/cancel" "$STU_A"
assert_status 200 "本人取消 PENDING 申请"
assert_eq "$(json '.data.state')" 'CANCELLED' "取消后状态为 CANCELLED"

api POST "/api/borrow-requests/$REQ_ID/cancel" "$STU_A"
assert_status 409 "重复取消"
assert_code INVALID_STATE_TRANSITION "重复取消"

Q_START="$(jq -rn --arg v "$FUTURE_START" '$v|@uri')"
Q_END="$(jq -rn --arg v "$FUTURE_END" '$v|@uri')"
api GET "/api/equipments?startTime=$Q_START&endTime=$Q_END&page=1&size=50" "$STU_A"
assert_status 200 "按时段查询设备"
assert_eq "$(jq -r --argjson id "$EQUIP_ID" '[.data.list[] | select(.id==$id) | .availableQuantity][0]' <<<"$LAST_BODY")" '2' "取消后名额立即释放"

echo
echo "[6] 审批、领取、归还完整链路"
SECOND_BODY="$(jq -nc --argjson id "$EQUIP_ID" --arg s "$SECOND_START" --arg e "$SECOND_END" \
  '{equipmentId:$id,quantity:2,startTime:$s,endTime:$e,purpose:"完整链路验收"}')"
SECOND_KEY="borrow-flow-$RUN_ID"
api POST /api/borrow-requests "$STU_B" "$SECOND_BODY" "$SECOND_KEY"
assert_status 201 "提交第二笔申请"
SECOND_ID="$(json '.data.id')"

api POST "/api/borrow-requests/$SECOND_ID/review" "$ADMIN" '{"decision":"REJECTED"}'
assert_status 400 "驳回未填写理由"
assert_code VALIDATION_FAILED "驳回未填写理由"

api POST "/api/borrow-requests/$SECOND_ID/review" "$ADMIN" '{"decision":"APPROVED"}'
assert_status 200 "审批通过"
assert_eq "$(json '.data.state')" 'APPROVED' "审批后状态为 APPROVED"
assert_eq "$(json '.data.reviewerName')" 'admin' "记录审批人"

api POST "/api/borrow-requests/$SECOND_ID/pickup" "$ADMIN"
assert_status 200 "领取设备"
assert_eq "$(json '.data.state')" 'BORROWED' "领取后状态为 BORROWED"

api POST "/api/borrow-requests/$SECOND_ID/return" "$ADMIN"
assert_status 200 "归还设备"
assert_eq "$(json '.data.state')" 'RETURNED' "归还后状态为 RETURNED"
assert_eq "$(json '.data.overdue')" 'false' "未到期归还 overdue=false"

api POST "/api/borrow-requests/$SECOND_ID/return" "$ADMIN"
assert_status 409 "重复归还"
assert_code INVALID_STATE_TRANSITION "重复归还"

echo
echo "[7] 分页与错误信封"
api GET "/api/equipments?page=1&size=1000" "$STU_A"
assert_status 200 "size 上限收敛"
assert_eq "$(json '.data.size')" '50' "size 最大 50"

api GET "/api/equipments?page=abc" "$STU_A"
assert_status 400 "非数字 page"
assert_code VALIDATION_FAILED "非数字 page"
assert_eq "$(json '.data')" 'null' "错误响应 data 为 null"

TRACE_LEN="$(json '.traceId | length')"
if [[ "$TRACE_LEN" =~ ^[0-9]+$ ]] && (( TRACE_LEN >= 8 )); then
  pass "traceId 长度 >= 8 ($TRACE_LEN)"
else
  fail "traceId 长度不足或缺失: $TRACE_LEN"
fi

echo
echo "----------------------------------------"
if (( FAIL == 0 )); then
  green "全部通过：$PASS 项检查"
  exit 0
fi
red "失败 $FAIL 项，通过 $PASS 项"
exit 1
