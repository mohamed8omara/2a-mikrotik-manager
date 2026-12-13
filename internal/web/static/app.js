const state = { data: null, selectedPackage: null, lastBatch: null };

const $ = (sel) => document.querySelector(sel);
const el = (tag, cls, text) => {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined) n.textContent = text;
  return n;
};

function toast(msg, isError) {
  const t = $("#toast");
  t.textContent = msg;
  t.className = "toast" + (isError ? " error" : "");
  t.hidden = false;
  clearTimeout(t._timer);
  t._timer = setTimeout(() => { t.hidden = true; }, 4200);
}

async function api(path, opts) {
  const res = await fetch(path, opts);
  let body = null;
  try { body = await res.json(); } catch (e) { body = null; }
  if (!res.ok) throw new Error((body && body.error) || ("خطأ " + res.status));
  return body;
}

function fmtDate(iso) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (isNaN(d)) return iso;
  const p2 = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}`;
}

function tdLtr(text) {
  const td = document.createElement("td");
  const span = document.createElement("span");
  span.dir = "ltr";
  span.textContent = text;
  td.append(span);
  return td;
}

function bytesLabel(bytes) {
  const gib = 1024 * 1024 * 1024, mib = 1024 * 1024;
  if (bytes >= gib) return (bytes / gib) + " جيجا";
  return Math.round(bytes / mib) + " ميجا";
}

function uptimeLabel(u) {
  const map = { "1h": "ساعة", "2h": "ساعتين", "3h": "3 ساعات", "4h": "4 ساعات", "6h": "6 ساعات", "12h": "12 ساعة", "1d": "يوم" };
  return map[u] || u;
}

function renderStatus() {
  const d = state.data;
  const pill = $("#status-pill");
  if (!d) return;
  if (d.mode === "mock") {
    pill.className = "pill pill-warn";
    pill.textContent = "وضع تجربة — مفيش راوتر";
  } else if (d.info) {
    pill.className = "pill pill-ok";
    pill.textContent = "متصل بالراوتر";
  } else {
    pill.className = "pill pill-bad";
    pill.textContent = "مش متصل";
  }
  $("#version").textContent = "v" + d.version;

  const box = $("#router-box");
  box.innerHTML = "";
  if (d.mode === "mock") {
    box.append(kv("الوضع", "تجربة محلية"), kv("الراوتر", "غير مستخدم"), kv("ملف البيانات", d.data_dir));
  } else if (d.info) {
    box.append(
      kv("الهوية", d.info.identity || "—"),
      kv("الإصدار", d.info.version || "—"),
      kv("الموديل", d.info.board_name || "—"),
      kv("مدة التشغيل", d.info.uptime || "—"),
      kv("الاتصال", d.info.transport),
      kv("التحقق", d.info.verified_by),
      kv("كروت على الراوتر", String(d.info.hotspot_users)),
    );
  } else {
    const err = el("div", "kv");
    err.append(el("span", "", "الخطأ"), el("strong", "", d.last_error || "مفيش اتصال"));
    box.append(err);
  }

  const st = d.stats || {};
  $("#stat-today").textContent = st.today_cards ?? 0;
  $("#stat-total").textContent = st.total_cards ?? 0;
  $("#stat-revenue").textContent = st.revenue_egp ?? 0;
  $("#stat-batches").textContent = st.total_batches ?? 0;
}

function kv(k, v) {
  const d = el("div", "kv");
  d.append(el("span", "", k), el("strong", "", v));
  return d;
}

function renderPackages() {
  const wrap = $("#package-options");
  wrap.innerHTML = "";
  (state.data.packages || []).forEach((p, i) => {
    const label = el("label", "package" + (i === 0 ? " selected" : ""));
    const input = el("input");
    input.type = "radio";
    input.name = "pkg";
    input.value = p.id;
    if (i === 0) { input.checked = true; state.selectedPackage = p.id; }
    input.addEventListener("change", () => {
      state.selectedPackage = p.id;
      document.querySelectorAll(".package").forEach((n) => n.classList.remove("selected"));
      label.classList.add("selected");
    });
    label.append(input,
      el("div", "pkg-title", p.title),
      el("div", "pkg-price", p.price_egp + " جنيه"),
      el("div", "pkg-meta", `${bytesLabel(p.limit_bytes_total)} · ${uptimeLabel(p.limit_uptime)} · سرعة ${p.rate_limit}`),
      el("div", "pkg-meta", "بروفايل: " + p.profile));
    wrap.append(label);
  });
}

async function loadState() {
  state.data = await api("/api/state");
  renderStatus();
  renderPackages();
  fillSettings();
}

function fillSettings() {
  const d = state.data;
  document.querySelectorAll('input[name=mode]').forEach((r) => { r.checked = r.value === d.mode; });
  $("#f-host").value = d.router.host || "";
  $("#f-port").value = d.router.port || 8729;
  $("#f-user").value = d.router.user || "";
  $("#f-ca").value = d.router.ca_file || "";
  $("#f-fp").value = d.router.fingerprint_sha256 || "";
  $("#f-sn").value = d.router.server_name || "";
}

async function loadBatches() {
  const { batches } = await api("/api/batches");
  const tbody = $("#batches-table tbody");
  tbody.innerHTML = "";
  $("#batches-empty").hidden = batches.length > 0;
  batches.forEach((b) => {
    const tr = el("tr");
    tr.append(
      el("td", "", String(b.id)),
      el("td", "", packageTitle(b.package_id)),
      el("td", "", String(b.qty)),
      el("td", "", b.price_egp * b.qty + " جنيه"),
      el("td", "", b.router_mode === "mock" ? "تجربة" : "راوتر"),
      tdLtr(fmtDate(b.created_at)),
    );
    const td = el("td");
    const a = el("a", "link-btn", "طباعة");
    a.href = "/api/print/" + b.id + ".pdf";
    a.target = "_blank";
    const view = el("button", "link-btn", "الكروت");
    view.addEventListener("click", () => showBatch(b.id));
    td.append(a, view);
    tr.append(td);
    tbody.append(tr);
  });
}

function packageTitle(id) {
  const p = (state.data.packages || []).find((x) => x.id === id);
  return p ? p.title : id;
}

async function loadCards(q) {
  const { cards } = await api("/api/cards" + (q ? "?q=" + encodeURIComponent(q) : ""));
  const tbody = $("#cards-table tbody");
  tbody.innerHTML = "";
  $("#cards-empty").hidden = cards.length > 0;
  cards.forEach((c) => {
    const tr = el("tr");
    tr.append(
      el("td", "", String(c.serial).padStart(6, "0")),
      el("td", "code", c.code),
      el("td", "", packageTitle(c.package_id)),
      el("td", "", c.price_egp + " جنيه"),
      el("td", "", c.on_router ? "نعم" : "لا"),
      el("td", "", c.disabled ? "موقوف" : "شغال"),
      tdLtr(fmtDate(c.created_at)),
    );
    const td = el("td");
    const toggle = el("button", "link-btn", c.disabled ? "تشغيل" : "إيقاف");
    toggle.addEventListener("click", () => cardAction(c.code, c.disabled ? "enable" : "disable"));
    const del = el("button", "link-btn danger", "حذف");
    del.addEventListener("click", () => {
      if (confirm("حذف الكارت " + c.code + " من الراوتر وقاعدة البيانات؟")) cardAction(c.code, "", "DELETE");
    });
    td.append(toggle, del);
    tr.append(td);
    tbody.append(tr);
  });
}

async function cardAction(code, action, method) {
  try {
    await api("/api/cards/" + code + (action ? "/" + action : ""), { method: method || "POST" });
    toast("تم");
    loadCards($("#card-search").value);
  } catch (e) { toast(e.message, true); }
}

async function showBatch(id) {
  const { cards } = await api("/api/batches/" + id);
  state.lastBatch = id;
  switchView("cards");
  const tbody = $("#cards-table tbody");
  tbody.innerHTML = "";
  $("#cards-empty").hidden = cards.length > 0;
  cards.forEach((c) => {
    const tr = el("tr");
    tr.append(
      el("td", "", String(c.serial).padStart(6, "0")),
      el("td", "code", c.code),
      el("td", "", packageTitle(c.package_id)),
      el("td", "", c.price_egp + " جنيه"),
      el("td", "", c.on_router ? "نعم" : "لا"),
      el("td", "", c.disabled ? "موقوف" : "شغال"),
      tdLtr(fmtDate(c.created_at)),
      el("td", "", c.router_error || ""),
    );
    tbody.append(tr);
  });
}

async function loadEvents() {
  const { events } = await api("/api/events");
  const ul = $("#events");
  ul.innerHTML = "";
  events.forEach((e) => {
    const li = el("li");
    const t = el("time", "", fmtDate(e.ts));
    t.dir = "ltr";
    li.append(t, el("span", "", e.message));
    ul.append(li);
  });
}

async function generate() {
  const btn = $("#btn-generate");
  const qty = parseInt($("#qty").value, 10);
  if (!qty || qty < 1) { toast("حدد عدد كروت صحيح", true); return; }
  btn.disabled = true;
  $("#gen-hint").textContent = "بيكتب الكروت…";
  try {
    const res = await api("/api/batches", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        package_id: state.selectedPackage,
        qty,
        trial: $("#trial").checked,
        note: $("#note").value,
      }),
    });
    const card = $("#result-card");
    card.hidden = false;
    const box = $("#result-box");
    box.innerHTML = "";
    box.append(kv("رقم الدفعة", String(res.batch_id)),
      kv("اتكتب على " + (res.mode === "mock" ? "وضع التجربة" : "الراوتر"), String(res.written)),
      kv("فشل", String(res.failed)));
    if (res.first_error) box.append(kv("أول خطأ", res.first_error));
    $("#btn-print").href = "/api/print/" + res.batch_id + ".pdf";
    $("#btn-show-batch").onclick = () => showBatch(res.batch_id);
    $("#gen-hint").textContent = "";
    toast("الدفعة " + res.batch_id + " جاهزة — " + res.written + " كارت");
    await loadState();
    await loadBatches();
    await loadEvents();
  } catch (e) {
    $("#gen-hint").textContent = "";
    toast(e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function saveSettings() {
  const mode = document.querySelector('input[name=mode]:checked').value;
  const body = {
    mode,
    host: $("#f-host").value,
    port: parseInt($("#f-port").value, 10) || 8729,
    user: $("#f-user").value,
    password: $("#f-pass").value,
    ca_file: $("#f-ca").value,
    fingerprint_sha256: $("#f-fp").value,
    server_name: $("#f-sn").value,
  };
  $("#save-hint").textContent = "بيحفظ…";
  try {
    state.data = await api("/api/connect", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    renderStatus();
    $("#f-pass").value = "";
    $("#save-hint").textContent = state.data.last_error ? "" : "تم";
    if (state.data.last_error) toast(state.data.last_error, true);
    else toast("تم حفظ الإعدادات والاتصال شغال");
    loadEvents();
  } catch (e) {
    $("#save-hint").textContent = "";
    toast(e.message, true);
  }
}

function switchView(name) {
  if (location.hash !== "#" + name) history.replaceState(null, "", "#" + name);
  document.querySelectorAll(".tab").forEach((t) => t.classList.toggle("active", t.dataset.view === name));
  document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === "view-" + name));
  if (name === "cards") loadCards($("#card-search").value);
  if (name === "settings") loadEvents();
  if (name === "home") { loadBatches(); }
}

document.addEventListener("DOMContentLoaded", async () => {
  document.querySelectorAll(".tab").forEach((t) => t.addEventListener("click", () => switchView(t.dataset.view)));
  $("#btn-generate").addEventListener("click", generate);
  $("#btn-save").addEventListener("click", saveSettings);
  $("#btn-probe").addEventListener("click", probeCertificate);
  $("#btn-refresh").addEventListener("click", async () => { await loadState(); await loadBatches(); });
  $("#btn-search").addEventListener("click", () => loadCards($("#card-search").value));
  $("#card-search").addEventListener("keydown", (e) => { if (e.key === "Enter") loadCards($("#card-search").value); });
  try {
    await loadState();
    await loadBatches();
    await loadEvents();
  } catch (e) {
    toast(e.message, true);
  }
  const start = (location.hash || "").replace("#", "");
  if (start && document.getElementById("view-" + start)) switchView(start);
});

async function probeCertificate() {
  const hint = $("#probe-hint");
  const box = $("#probe-box");
  hint.textContent = "بيتصل…";
  try {
    const info = await api("/api/probe", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        host: $("#f-host").value,
        port: parseInt($("#f-port").value, 10) || 8729,
        server_name: $("#f-sn").value,
      }),
    });
    hint.textContent = "";
    box.hidden = false;
    box.innerHTML = "";
    box.append(
      kv("البصمة SHA-256", info.fingerprint_sha256),
      kv("صادرة لـ", info.subject || "—"),
      kv("جهة الإصدار", info.issuer || "—"),
      kv("صالحة من", info.not_before),
      kv("صالحة لحد", info.not_after),
      kv("إصدار TLS", info.tls_version + " · " + info.cipher),
      kv("العنوان", info.address),
    );
    (info.warnings || []).forEach((w) => {
      const d = el("div", "kv warn-box");
      d.append(el("span", "", "تنبيه"), el("strong", "", w));
      box.append(d);
    });
    const use = el("button", "ghost", "استخدم البصمة دي");
    use.addEventListener("click", () => {
      $("#f-fp").value = info.fingerprint_sha256;
      $("#f-ca").value = "";
      toast("البصمة اتحطت — قارنها باللي على الراوتر قبل ما تحفظ");
    });
    box.append(use);
  } catch (e) {
    hint.textContent = "";
    box.hidden = true;
    toast(e.message, true);
  }
}
