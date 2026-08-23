#!/usr/bin/env bash
# 端到端示例：完整业务链 curl 演示。
# 前置：服务已在 $BASE（默认 http://localhost:8080）运行。
set -euo pipefail

BASE="${BASE:-http://localhost:8080}"
API="$BASE/api/v1"
NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)

echo "== 1. 线路建档 =="
LINE=$(curl -s -X POST "$API/lines" -H 'Content-Type: application/json' -d '{
  "code":"L500-DEMO","name":"500kV演示线","voltage_level":"500kV","region":"华北"}')
LINE_ID=$(echo "$LINE" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "线路 ID=$LINE_ID"

echo "== 2. 区段与回路 =="
S1=$(curl -s -X POST "$API/lines/$LINE_ID/sections" -d '{"code":"S01","seq_no":1,"start_tower":"T001","end_tower":"T020","length_km":8.5}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
S2=$(curl -s -X POST "$API/lines/$LINE_ID/sections" -d '{"code":"S02","seq_no":2,"start_tower":"T020","end_tower":"T041","length_km":9.0}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
C1=$(curl -s -X POST "$API/lines/$LINE_ID/circuits" -d "{\"code\":\"C1\",\"name\":\"一回\",\"section_ids\":[$S1,$S2]}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
echo "区段 $S1,$S2 回路 $C1"

echo "== 3. 气象站与规则 =="
WS=$(curl -s -X POST "$API/stations" -d "{\"code\":\"WS-DEMO\",\"name\":\"演示气象站\",\"line_id\":$LINE_ID,\"section_id\":$S1}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
RULE=$(curl -s -X POST "$API/rules" -d '{"version_no":"v1","warn_thickness_mm":10,"alarm_thickness_mm":20,"growth_rate_mm_per_h":2,"max_wind_ms":15,"safe_thickness_mm":5,"created_by":"demo"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
curl -s -X POST "$API/rules/$RULE/enable" -d '{"actor":"demo"}' > /dev/null
echo "气象站 $WS 规则 $RULE 已启用"

echo "== 4. 覆冰观测与预警 =="
curl -s -X POST "$API/observations" -d "{\"station_id\":$WS,\"section_id\":$S1,\"observed_at\":\"$NOW\",\"thickness_mm\":22,\"temperature_c\":-4,\"wind_ms\":6,\"humidity_pct\":90}"
echo
sleep 35  # 等待预警扫描（或调小 WARNING_SCAN_INTERVAL）
curl -s "$API/warnings?status=open" | python3 -m json.tool

echo "== 5. 设备与作业票 =="
DEV=$(curl -s -X POST "$API/devices" -d '{"code":"DC-DEMO","name":"直流融冰装置","device_type":"dc","voltage_level":"500kV","max_length_km":30,"max_sections":5}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
WS_START=$(date -u -v+1H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+1 hour' +%Y-%m-%dT%H:%M:%SZ)
WS_END=$(date -u -v+4H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+4 hours' +%Y-%m-%dT%H:%M:%SZ)
TK=$(curl -s -X POST "$API/tickets" -H 'Idempotency-Key: demo-ticket-1' -d "{\"ticket_no\":\"T-DEMO-1\",\"line_id\":$LINE_ID,\"circuit_id\":$C1,\"device_id\":$DEV,\"applicant\":\"调度员甲\",\"window_start\":\"$WS_START\",\"window_end\":\"$WS_END\"}")
TK_ID=$(echo "$TK" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
TK_V=$(echo "$TK" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
TK_V=$(curl -s -X POST "$API/tickets/$TK_ID/submit" -d "{\"version\":$TK_V,\"actor\":\"调度员甲\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
TK_V=$(curl -s -X POST "$API/tickets/$TK_ID/approve" -d "{\"version\":$TK_V,\"actor\":\"调度长\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
echo "作业票 $TK_ID 已审批"

echo "== 6. 措施（隔离+接地，覆盖窗口） =="
EFF_FROM=$(date -u -v+30M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+30 minutes' +%Y-%m-%dT%H:%M:%SZ)
EFF_UNTIL=$(date -u -v+5H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+5 hours' +%Y-%m-%dT%H:%M:%SZ)
for SEC in $S1 $S2; do
  for TYPE in isolation grounding; do
    M=$(curl -s -X POST "$API/tickets/$TK_ID/measures" -d "{\"section_id\":$SEC,\"type\":\"$TYPE\",\"applied_by\":\"运维乙\",\"effective_from\":\"$EFF_FROM\",\"effective_until\":\"$EFF_UNTIL\"}")
    M_ID=$(echo "$M" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
    M_V=$(echo "$M" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
    curl -s -X POST "$API/measures/$M_ID/confirm" -d "{\"version\":$M_V,\"confirmed_by\":\"运维丙\"}" > /dev/null
  done
done
echo "措施已布置并确认"

echo "== 7. 作业启用与融冰封存 =="
TK_V=$(curl -s -X POST "$API/tickets/$TK_ID/activate" -d "{\"version\":$TK_V,\"actor\":\"调度长\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
BATCH=$(curl -s -X POST "$API/tickets/$TK_ID/seal" -H 'Idempotency-Key: demo-seal-1' -d "{\"version\":$TK_V,\"actor\":\"调度长\"}")
BATCH_ID=$(echo "$BATCH" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
BATCH_V=$(echo "$BATCH" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
echo "批次 $BATCH_ID 已封存（快照冻结）"

echo "== 8. 巡检复测 =="
R1=$(date -u -v+2H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+2 hours' +%Y-%m-%dT%H:%M:%SZ)
R2=$(date -u -v+2H -v+30M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+2 hours 30 minutes' +%Y-%m-%dT%H:%M:%SZ)
curl -s -X POST "$API/batches/$BATCH_ID/readings" -d "{\"section_id\":$S1,\"measured_at\":\"$R1\",\"thickness_mm\":2.5,\"measured_by\":\"巡检丁\"}" > /dev/null
curl -s -X POST "$API/batches/$BATCH_ID/readings" -d "{\"section_id\":$S2,\"measured_at\":\"$R2\",\"thickness_mm\":2.0,\"measured_by\":\"巡检丁\"}" > /dev/null
BATCH_V=$(curl -s -X POST "$API/batches/$BATCH_ID/seal" -d "{\"version\":$BATCH_V,\"actor\":\"调度长\"}" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
echo "批次复测封存完成"

echo "== 9. 复电申请与复核签发 =="
RS=$(curl -s -X POST "$API/batches/$BATCH_ID/restorations" -H 'Idempotency-Key: demo-restore-1' -d '{"applicant":"申请人戊"}')
RS_ID=$(echo "$RS" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
RS_V=$(echo "$RS" | python3 -c 'import sys,json;print(json.load(sys.stdin)["version"])')
# 闭环全部预警后再复核（风险未消除不得复电）
for WID in $(curl -s "$API/warnings?status=open" | python3 -c 'import sys,json;print(" ".join(str(w["id"]) for w in json.load(sys.stdin)["items"]))'); do
  curl -s -X POST "$API/warnings/$WID/close" -d '{"actor":"运检"}' > /dev/null
done
curl -s -X POST "$API/restorations/$RS_ID/review" -d "{\"version\":$RS_V,\"reviewer\":\"复核人己\",\"approve\":true}" | python3 -m json.tool

echo "== 10. 业务查询 =="
curl -s "$API/queries/restoration-gaps" | python3 -m json.tool
curl -s "$API/queries/unfinished-sections" | python3 -m json.tool
