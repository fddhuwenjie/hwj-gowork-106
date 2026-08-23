// 通用 API 工具
const API = "/api/v1";

async function apiGet(path) {
  const res = await fetch(API + path);
  return handle(res);
}

async function apiPost(path, body) {
  const res = await fetch(API + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
  });
  return handle(res);
}

async function handle(res) {
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = data.error ? `[${data.error.code}] ${data.error.message}` : `HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

function badge(text) {
  return `<span class="badge ${text}">${text}</span>`;
}

function fmtTime(t) {
  if (!t) return "-";
  return new Date(t).toLocaleString("zh-CN", { hour12: false });
}

// 稳定分页游标栈
function makePager(loadFn, prevBtn, nextBtn) {
  const stack = [""];
  let pos = 0;
  prevBtn.onclick = async () => {
    if (pos > 0) { pos--; await loadFn(stack[pos]); }
  };
  nextBtn.onclick = async () => {
    const next = await loadFn(stack[pos]);
    if (next) { stack[pos + 1] = next; pos++; }
  };
  return () => loadFn(stack[pos]);
}

// ============ 覆冰预警看板 ============
async function initWarningPage() {
  const rows = document.getElementById("warningRows");
  const statusSel = document.getElementById("warnStatus");

  async function load(cursor) {
    const status = statusSel.value;
    const q = `?limit=10${cursor ? "&cursor=" + cursor : ""}${status ? "&status=" + status : ""}`;
    const data = await apiGet("/warnings" + q);
    rows.innerHTML = data.items.map(w => `
      <tr>
        <td>${w.id}</td><td>${w.section_id}</td>
        <td>${badge(w.level)}</td>
        <td>${w.message}</td>
        <td>${badge(w.status)}</td>
        <td>${fmtTime(w.created_at)}</td>
        <td>${w.status === "open" ? `<button onclick="ackWarning(${w.id})">确认</button>` : ""}
            ${w.status !== "closed" ? `<button onclick="closeWarning(${w.id})">闭环</button>` : ""}</td>
      </tr>`).join("");
    return data.has_more ? data.next_cursor : null;
  }

  const reload = makePager(load,
    document.getElementById("warnPrev"),
    document.getElementById("warnNext"));
  document.getElementById("refreshWarnings").onclick = reload;
  statusSel.onchange = reload;
  await reload();

  // 趋势查询
  document.getElementById("loadTrend").onclick = async () => {
    const sid = document.getElementById("trendSectionId").value;
    const box = document.getElementById("trendResult");
    try {
      const t = await apiGet(`/queries/icing-trend?section_id=${sid}&limit=10`);
      box.innerHTML = `样本 ${t.sample_count} 条，
        连续增长：<b style="color:${t.growing ? "#ef4444" : "#22c55e"}">${t.growing ? "是" : "否"}</b>，
        增速：${t.growth_rate_mm_per_h.toFixed(2)} mm/h<br>` +
        t.observations.map(o => `${fmtTime(o.observed_at)} → ${o.thickness_mm}mm`).join("<br>");
    } catch (e) { box.textContent = e.message; }
  };

  // 上报观测
  document.getElementById("obsForm").onsubmit = async (ev) => {
    ev.preventDefault();
    const f = new FormData(ev.target);
    const msg = document.getElementById("obsMsg");
    try {
      const o = await apiPost("/observations", {
        station_id: Number(f.get("station_id")),
        section_id: Number(f.get("section_id")),
        observed_at: new Date(f.get("observed_at")).toISOString(),
        thickness_mm: Number(f.get("thickness_mm")),
        temperature_c: Number(f.get("temperature_c")),
        wind_ms: Number(f.get("wind_ms")),
        humidity_pct: Number(f.get("humidity_pct")),
      });
      msg.className = "msg";
      msg.textContent = `观测已记录：ID=${o.id}，等级=${o.level}${o.late ? "（迟到观测，已归档批次 " + o.batch_id + "）" : ""}`;
    } catch (e) {
      msg.className = "msg error";
      msg.textContent = e.message;
    }
  };
}

window.ackWarning = async (id) => { await apiPost(`/warnings/${id}/ack`, {}); location.reload(); };
window.closeWarning = async (id) => { await apiPost(`/warnings/${id}/close`, {}); location.reload(); };

// ============ 融冰编排 ============
async function initOrchestrationPage() {
  const rows = document.getElementById("batchRows");
  const statusSel = document.getElementById("batchStatus");

  async function load(cursor) {
    const status = statusSel.value;
    const q = `?limit=10${cursor ? "&cursor=" + cursor : ""}${status ? "&status=" + status : ""}`;
    const data = await apiGet("/batches" + q);
    rows.innerHTML = data.items.map(b => `
      <tr>
        <td>${b.id}</td><td>${b.batch_no}</td><td>${b.ticket_id}</td>
        <td>${badge(b.status)}</td><td>${fmtTime(b.sealed_at)}</td>
        <td><button onclick="showBatch(${b.id})">详情</button></td>
      </tr>`).join("");
    return data.has_more ? data.next_cursor : null;
  }

  const reload = makePager(load,
    document.getElementById("batchPrev"),
    document.getElementById("batchNext"));
  document.getElementById("refreshBatches").onclick = reload;
  statusSel.onchange = reload;
  await reload();

  document.getElementById("loadBatch").onclick = () =>
    showBatch(Number(document.getElementById("batchIdInput").value));

  document.getElementById("readingForm").onsubmit = async (ev) => {
    ev.preventDefault();
    const batchID = Number(document.getElementById("batchIdInput").value);
    const f = new FormData(ev.target);
    const msg = document.getElementById("readingMsg");
    try {
      const rd = await apiPost(`/batches/${batchID}/readings`, {
        section_id: Number(f.get("section_id")),
        measured_at: new Date(f.get("measured_at")).toISOString(),
        thickness_mm: Number(f.get("thickness_mm")),
        measured_by: f.get("measured_by"),
      });
      msg.className = "msg";
      msg.textContent = `读数已记录：seq=${rd.seq}`;
    } catch (e) {
      msg.className = "msg error";
      msg.textContent = e.message;
    }
  };

  document.getElementById("loadUnfinished").onclick = async () => {
    const data = await apiGet("/queries/unfinished-sections");
    document.getElementById("unfinishedRows").innerHTML = data.items.map(u => `
      <tr><td>${u.batch_no}</td><td>${u.section_id}</td><td>${u.section_code}</td><td>${u.reason}</td></tr>`).join("");
  };
}

window.showBatch = async (id) => {
  const detail = document.getElementById("batchDetail");
  document.getElementById("batchIdInput").value = id;
  document.getElementById("readingForm").classList.remove("hidden");
  const b = await apiGet("/batches/" + id);
  const readings = await apiGet(`/batches/${id}/readings`);
  detail.textContent = JSON.stringify({ batch: b, readings: readings.items }, null, 2);
};

// ============ 复电风险查询 ============
async function initRestorationPage() {
  document.getElementById("loadGaps").onclick = async () => {
    const data = await apiGet("/queries/restoration-gaps");
    document.getElementById("gapRows").innerHTML = data.items.map(g => `
      <tr><td>${g.batch_id}</td><td>${g.batch_no}</td>
      <td>${badge(g.batch_status)}</td><td>${g.gaps.join("、")}</td></tr>`).join("");
  };

  document.getElementById("loadExpiring").onclick = async () => {
    const h = document.getElementById("withinHours").value;
    const data = await apiGet(`/queries/expiring-measures?within_hours=${h}`);
    document.getElementById("expiringRows").innerHTML = data.items.map(e => `
      <tr><td>${e.ticket_no}</td><td>${e.measure.section_id}</td>
      <td>${e.measure.type}</td><td>${fmtTime(e.measure.effective_until)}</td>
      <td>${e.remaining_hours.toFixed(1)}</td></tr>`).join("");
  };

  document.getElementById("loadPermits").onclick = async () => {
    const status = document.getElementById("permitStatus").value;
    const data = await apiGet(`/permits?limit=50${status ? "&status=" + status : ""}`);
    document.getElementById("permitRows").innerHTML = data.items.map(p => `
      <tr><td>${p.id}</td><td>${p.permit_no}</td><td>${p.batch_id}</td>
      <td>${p.issued_by}</td><td>${fmtTime(p.expires_at)}</td><td>${badge(p.status)}</td></tr>`).join("");
  };

  document.getElementById("loadGaps").click();
  document.getElementById("loadExpiring").click();
  document.getElementById("loadPermits").click();
}
