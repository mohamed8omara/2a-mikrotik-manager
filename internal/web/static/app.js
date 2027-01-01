const state = { data: null, selectedPackage: null, lastBatch: null };
let currentPeriod = "today";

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
  const gb = 1000 * 1000 * 1000, mbUnit = 1000 * 1000;
  if (bytes >= gb) return (bytes / gb) + " جيجا";
  return Math.round(bytes / mbUnit) + " ميجا";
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
    pill.textContent = "متصل";
  } else {
    pill.className = "pill pill-bad";
    pill.textContent = "مش متصل";
  }
  $("#version").textContent = "v" + d.version;

  const box = $("#router-box");
  box.innerHTML = "";
  if (d.mode === "mock") {
    box.append(kv("الوضع", "تجربة محلية"), kv("الراوتر", "غير مستخدم"), kv("ملف البيانات", d.data_dir));
    box.append(connectLink());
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
    box.append(connectLink());
  }

  const need = $("#gen-need-router");
  if (need) need.hidden = !(d.mode !== "mock" && !d.connected);

  const st = d.stats || {};
  $("#stat-today").textContent = st.today_cards ?? 0;
  $("#stat-total").textContent = st.total_cards ?? 0;
  $("#stat-revenue").textContent = st.revenue_egp ?? 0;
  $("#stat-batches").textContent = st.total_batches ?? 0;
}

// ---------- الاتصال ----------
const conn = { device: null };

function connectLink() {
  const b = el("button", "ghost", "شاشة الاتصال بالراوتر");
  b.addEventListener("click", () => switchView("connect"));
  return b;
}

function cbox() { return $("#connect-box"); }

function setHead(title, sub) {
  $("#connect-title").textContent = title;
  $("#connect-sub").textContent = sub || "";
}

function renderConnect() {
  const d = state.data;
  const box = cbox();
  box.hidden = true;
  box.innerHTML = "";
  $("#btn-find").hidden = false;
  $("#btn-find").textContent = "دوّر على الراوتر";
  if (!d) return;

  if (d.mode === "mock") {
    setHead("البرنامج على وضع التجربة", "مفيش اتصال بأي راوتر. الكروت اللي بتطلع هنا مش على الراوتر.");
    $("#btn-find").hidden = true;
    box.hidden = false;
    const back = el("button", "primary", "شغّل على الراوتر الحقيقي");
    back.addEventListener("click", () => setMode("router"));
    box.append(back);
    return;
  }

  if (d.connected && d.info) {
    setHead("متصل", "البرنامج جاهز يكتب كروت على الراوتر.");
    $("#btn-find").hidden = true;
    box.hidden = false;
    box.append(
      kv("الراوتر", d.info.identity || d.router.host),
      kv("الموديل", d.info.board_name || "—"),
      kv("إصدار RouterOS", d.info.version || "—"),
      kv("العنوان", d.router.host + ":" + d.router.port),
    );
    const again = el("button", "ghost", "تغيير الراوتر");
    again.addEventListener("click", startFind);
    box.append(again);
    return;
  }

  setHead("وصّل البرنامج بالراوتر", "اضغط الزرار، والبرنامج يدوّر على الراوتر اللي على نفس الشبكة.");
  if (d.router && d.router.host) {
    box.hidden = false;
    const row = el("div", "dev-row");
    const main = el("div", "dev-main");
    main.append(el("strong", "", "آخر راوتر: " + d.router.host));
    main.append(el("div", "dev-meta", "البرنامج بيجرّبه أول حاجة في كل تشغيل"));
    const go = el("button", "primary", "اتصل");
    go.addEventListener("click", () => askCredentials({ address: d.router.host, saved: true }));
    row.append(main, go);
    box.append(row);
    if (d.error_action) box.append(el("p", "line-err", d.error_action));
  }
}

async function startFind() {
  const btn = $("#btn-find");
  const box = cbox();
  btn.disabled = true;
  btn.textContent = "بيدوّر…";
  box.hidden = false;
  box.innerHTML = "";
  box.append(el("p", "muted", "بندوّر على الشبكة… ثواني"));
  try {
    renderFound(await api("/api/discover", { method: "POST" }));
  } catch (e) {
    box.innerHTML = "";
    box.append(el("p", "line-err", "البحث ما اشتغلش — جرّب تاني."));
  } finally {
    btn.disabled = false;
    btn.textContent = "دوّر على الراوتر تاني";
  }
}

function renderFound(res) {
  const box = cbox();
  box.hidden = false;
  box.innerHTML = "";
  $("#btn-find").hidden = true;
  const devs = res.devices || [];
  if (!devs.length) {
    setHead("مالقيناش راوتر", "");
    box.append(el("p", "", "مالقيتش راوتر على الشبكة. وصّل كابل الراوتر باللابتوب، أو اكتب عنوان الراوتر تحت."));
    box.append(manualHostForm());
    return;
  }
  setHead(devs.length === 1 ? "لقينا راوتر" : "لقينا " + devs.length + " أجهزة", "اختار الراوتر واضغط اتصل.");
  devs.forEach((d) => {
    const row = el("div", "dev-row");
    const main = el("div", "dev-main");
    main.append(el("strong", "", d.identity || (d.saved ? "الراوتر اللي بتستخدمه" : "راوتر ميكروتيك")));
    const bits = [d.address];
    if (d.board) bits.push(d.board);
    if (d.version) bits.push("RouterOS " + d.version);
    main.append(el("div", "dev-meta", bits.join(" — ")));
    const b = el("button", "primary", "اتصل");
    b.addEventListener("click", () => askCredentials(d));
    row.append(main, b);
    box.append(row);
  });
  const again = el("button", "ghost", "دوّر تاني");
  again.addEventListener("click", startFind);
  box.append(again);
}

function manualHostForm() {
  const wrap = el("div", "cred");
  const l = document.createElement("label");
  l.textContent = "عنوان الراوتر";
  const i = document.createElement("input");
  i.type = "text";
  i.dir = "ltr";
  i.id = "c-host";
  i.placeholder = "192.168.88.1";
  l.append(i);
  wrap.append(l);
  const go = el("button", "primary", "اتصل بالعنوان ده");
  go.addEventListener("click", () => {
    const host = i.value.trim();
    if (!host) { toast("اكتب عنوان الراوتر الأول", true); return; }
    askCredentials({ address: host });
  });
  wrap.append(go);
  return wrap;
}

function askCredentials(dev) {
  conn.device = dev;
  $("#btn-find").hidden = true;
  const box = cbox();
  box.hidden = false;
  box.innerHTML = "";
  setHead("بيانات الدخول", "اكتب يوزر الراوتر والباسورد مرة واحدة، وهنفتكرهم.");
  const wrap = el("div", "cred");
  const ul = document.createElement("label");
  ul.textContent = "يوزر الراوتر";
  const ui = document.createElement("input");
  ui.type = "text";
  ui.dir = "ltr";
  ui.id = "c-user";
  ui.value = (state.data && state.data.router && state.data.router.user) || "admin";
  ul.append(ui);
  const pl = document.createElement("label");
  pl.textContent = "الباسورد";
  const pi = document.createElement("input");
  pi.type = "password";
  pi.dir = "ltr";
  pi.id = "c-pass";
  pi.placeholder = (state.data && state.data.password_set) ? "الباسورد محفوظ — سيبه فاضي لو مش عايز تغيّره" : "";
  pl.append(pi);
  wrap.append(ul, pl);
  box.append(wrap);
  const go = el("button", "primary", "اتصل");
  const back = el("button", "ghost", "رجوع");
  const actions = el("div", "actions");
  actions.append(go, back);
  box.append(actions);
  go.addEventListener("click", () => tryConnect(dev, ui.value.trim(), pi.value));
  back.addEventListener("click", startFind);
  ui.focus();
}

async function tryConnect(dev, user, pass) {
  const box = cbox();
  let fp = dev.fingerprint_sha256 || "";
  if (!fp) {
    box.innerHTML = "";
    setHead("بنتأكد من الراوتر", "ثانية واحدة…");
    try {
      const info = await api("/api/probe", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ host: dev.address, port: 8729, timeout_sec: 5 }),
      });
      fp = info.fingerprint_sha256;
    } catch (e) {
      box.hidden = false;
      setHead("مش قادرين نوصل", "");
      const arabic = /[\u0600-\u06FF]/.test(e.message || "");
      box.append(el("p", "line-err", arabic
        ? e.message
        : "مش قادرين نوصل بالراوتر على 8729 — اتأكد إنه شغال وإن اللابتوب على نفس شبكته."));
      const back = el("button", "ghost", "رجوع");
      back.addEventListener("click", startFind);
      box.append(back);
      return;
    }
  }
  const saved = state.data && state.data.router && state.data.router.fingerprint_sha256;
  if (saved && saved.toLowerCase() === fp.toLowerCase()) {
    await sendConnect(dev, user, pass, fp);
    return;
  }
  confirmFingerprint(dev, user, pass, fp);
}

function confirmFingerprint(dev, user, pass, fp) {
  const box = cbox();
  $("#btn-find").hidden = true;
  box.hidden = false;
  box.innerHTML = "";
  setHead("نتأكد إن ده الراوتر بتاعك", "");
  box.append(el("p", "", "بصمة الراوتر: " + fp.slice(0, 16) + "…"));
  box.append(el("p", "muted small", "أول مرة بس: قارن البصمة باللي في WinBox ← System ← Certificates ← 2a-ssl. بعد كده مش هنسألك تاني."));
  const yes = el("button", "primary", "أيوه، ده الراوتر — اتصل");
  const no = el("button", "ghost", "مش متأكد");
  const actions = el("div", "actions");
  actions.append(yes, no);
  box.append(actions);
  yes.addEventListener("click", () => sendConnect(dev, user, pass, fp));
  no.addEventListener("click", () => {
    box.innerHTML = "";
    setHead("وقفنا", "قارن البصمة من WinBox الأول، وبعدين ارجع اضغط «دوّر على الراوتر».");
    const back = el("button", "ghost", "رجوع");
    back.addEventListener("click", startFind);
    box.append(back);
  });
}

async function sendConnect(dev, user, pass, fp) {
  const box = cbox();
  box.innerHTML = "";
  setHead("بنوصّل…", "");
  try {
    state.data = await api("/api/connect", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        mode: "router", host: dev.address, port: 8729, user, password: pass,
        fingerprint_sha256: fp, ca_file: "", server_name: "",
      }),
    });
    fillSettings();
    renderStatus();
    if (state.data.connected) {
      toast("اتصلنا بالراوتر");
      renderConnect();
      switchView("home");
    } else {
      renderConnect();
    }
  } catch (e) {
    box.hidden = false;
    box.append(el("p", "line-err", e.message));
  }
}

async function setMode(mode) {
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
  try {
    state.data = await api("/api/connect", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    fillSettings();
    renderStatus();
    renderConnect();
    toast(mode === "mock" ? "شغّلنا وضع التجربة" : "رجّعنا الاتصال بالراوتر");
  } catch (e) {
    toast(e.message, true);
  }
}

async function saveCap() {
  $("#cap-hint").textContent = "بيحفظ…";
  try {
    state.data = await api("/api/settings", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        package_cap_gb: parseFloat($("#f-cap").value) || 0,
        low_quota_percent: parseInt($("#f-lowq").value, 10) || 0,
      }),
    });
    $("#cap-hint").textContent = "تم";
    renderStatus();
  } catch (e) {
    $("#cap-hint").textContent = "";
    toast(e.message, true);
  }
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
  renderConnect();
}

function fillSettings() {
  const d = state.data;
  $("#f-host").value = d.router.host || "";
  $("#f-port").value = d.router.port || 8729;
  $("#f-user").value = d.router.user || "";
  $("#f-ca").value = d.router.ca_file || "";
  $("#f-fp").value = d.router.fingerprint_sha256 || "";
  $("#f-sn").value = d.router.server_name || "";
  if (document.activeElement !== $("#f-cap")) $("#f-cap").value = Math.round(d.package_cap_gb || 300);
  if (document.activeElement !== $("#f-lowq")) $("#f-lowq").value = d.low_quota_percent || 15;
  const note = $("#pass-note");
  if (d.password_store === "dpapi") {
    note.textContent = d.password_saved
      ? "الباسورد محفوظ مشفّر بحساب ويندوز بتاعك (DPAPI) — مش نص صريح في أي ملف."
      : "مفيش باسورد محفوظ. اكتبه هنا وهيتخزن مشفّر بحساب ويندوز بتاعك.";
  } else {
    note.textContent = "على النظام ده الباسورد مش بيتخزن — هيتحفظ في الذاكرة للجلسة دي بس وهتكتبه تاني بعد إعادة التشغيل.";
  }
}

async function loadBatches() {
  const { batches } = await api("/api/batches");
  const list = batches || [];
  const tbody = $("#batches-table tbody");
  tbody.innerHTML = "";
  $("#batches-empty").hidden = list.length > 0;
  list.forEach((b) => {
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
  const { cards: rawCards } = await api("/api/cards" + (q ? "?q=" + encodeURIComponent(q) : ""));
  const cards = rawCards || [];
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
  const { cards: rawBatchCards } = await api("/api/batches/" + id);
  const cards = rawBatchCards || [];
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
  const { events: rawEvents } = await api("/api/events");
  const events = rawEvents || [];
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
  const mode = (state.data && state.data.mode) || "router";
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
  if (name === "live") loadLive();
  if (name === "money") loadAccounting();
  if (name === "reports") loadReport(currentPeriod);
  if (name === "settings") loadEvents();
  if (name === "home") { loadBatches(); }
}

document.addEventListener("DOMContentLoaded", async () => {
  document.querySelectorAll(".tab").forEach((t) => t.addEventListener("click", () => switchView(t.dataset.view)));
  $("#btn-generate").addEventListener("click", generate);
  $("#btn-save").addEventListener("click", saveSettings);
  $("#btn-probe").addEventListener("click", probeCertificate);
  $("#btn-find").addEventListener("click", startFind);
  $("#btn-mock-on").addEventListener("click", () => setMode("mock"));
  $("#btn-mock-off").addEventListener("click", () => setMode("router"));
  $("#btn-save-cap").addEventListener("click", saveCap);
  $("#btn-go-connect").addEventListener("click", () => switchView("connect"));
  $("#btn-copy-setup").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText($("#router-setup").textContent);
      $("#copy-hint").textContent = "اتنسخت";
    } catch (e) {
      $("#copy-hint").textContent = "انسخها بإيدك من الصندوق";
    }
  });
  $("#btn-live-refresh").addEventListener("click", () => loadLive());
  $("#btn-money-refresh").addEventListener("click", () => loadAccounting());
  $("#btn-calc").addEventListener("click", runCalc);
  $("#btn-mock-usage").addEventListener("click", async () => {
    try { await api("/api/mock/usage", { method: "POST" }); toast("تم توليد استهلاك وهمي"); loadLive(); }
    catch (e) { toast(e.message, true); }
  });
  $("#live-search").addEventListener("input", (e) => { liveState.search = e.target.value; renderLive(); });
  document.querySelectorAll("#live-filters .chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      document.querySelectorAll("#live-filters .chip").forEach((c) => c.classList.remove("active"));
      chip.classList.add("active");
      liveState.filter = chip.dataset.filter;
      renderLive();
    });
  });
  document.querySelectorAll("#report-periods .chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      document.querySelectorAll("#report-periods .chip").forEach((c) => c.classList.remove("active"));
      chip.classList.add("active");
      currentPeriod = chip.dataset.period;
      loadReport(currentPeriod);
    });
  });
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
  if (start && document.getElementById("view-" + start)) {
    switchView(start);
  } else if (state.data && !state.data.connected) {
    switchView("connect");
  } else {
    switchView("home");
  }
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
      const ok = confirm(
        "البصمة دي اتقرأت من الشهادة من غير أي تحقق.\n\n" +
        "قبل ما تستخدمها مع باسورد حقيقي: افتح WinBox → System → Certificates → 2a-ssl " +
        "وقارن البصمة اللي هناك بالبصمة اللي فوق. لو مش متطابقة بالحرف، متستخدمهاش — " +
        "استخدم ملف CA متصدّر من الراوتر نفسه.\n\n" +
        "البصمة:\n" + info.fingerprint_sha256 + "\n\nتحطها في الخانة؟"
      );
      if (!ok) return;
      $("#f-fp").value = info.fingerprint_sha256;
      $("#f-ca").value = "";
      toast("البصمة اتحطت — لازم تطابق اللي على الراوتر قبل الحفظ");
    });
    box.append(use);
  } catch (e) {
    hint.textContent = "";
    box.hidden = true;
    toast(e.message, true);
  }
}

// ---------- المتابعة ----------
const liveState = { cards: [], filter: "all", search: "" };

const stateLabel = {
  active: "شغال دلوقتي",
  new: "لسه ما بدأش",
  idle: "مستخدم ومش متصل",
  finished: "خلص",
  disabled: "موقوف",
  missing: "مش على الراوتر",
};
const stateClass = {
  active: "tag", new: "tag", idle: "tag warn", finished: "tag off", disabled: "tag off", missing: "tag warn",
};

function mb(bytes) {
  // decimal, the same way the shop and the ISP count
  const mbUnit = 1000 * 1000, gbUnit = 1000 * mbUnit;
  if (bytes >= gbUnit) return (bytes / gbUnit).toFixed(2).replace(/\.00$/, "") + " جيجا";
  return Math.round(bytes / mbUnit) + " ميجا";
}

async function loadLive() {
  const data = await api("/api/live-cards");
  liveState.cards = data.cards || [];
  $("#live-mock-actions").hidden = data.mode !== "mock";
  renderLive();
}

function renderLive() {
  const tbody = $("#live-table tbody");
  tbody.innerHTML = "";
  const q = liveState.search.trim().toLowerCase();
  const rows = liveState.cards.filter((c) => {
    if (liveState.filter !== "all" && c.state !== liveState.filter) return false;
    if (!q) return true;
    return (c.code || "").toLowerCase().includes(q)
      || String(c.serial).includes(q)
      || (c.customer_name || "").toLowerCase().includes(q)
      || (c.customer_phone || "").includes(q);
  });
  $("#live-empty").hidden = rows.length > 0;
  rows.forEach((c) => {
    const tr = el("tr");
    tr.append(
      el("td", "", String(c.serial).padStart(6, "0")),
      el("td", "code", c.code),
      el("td", "", packageTitle(c.package_id)),
      (() => { const td = el("td"); td.append(el("span", stateClass[c.state] || "tag", stateLabel[c.state] || c.state)); return td; })(),
      (() => { const td = el("td", "num"); td.textContent = c.used_bytes ? mb(c.used_bytes) : "0"; return td; })(),
      (() => {
        const td = el("td");
        const pct = c.limit_bytes ? Math.max(0, Math.round((c.remaining_bytes / c.limit_bytes) * 100)) : 0;
        td.className = "num";
        td.append(el("div", "", c.limit_bytes ? mb(c.remaining_bytes) + " (" + pct + "%)" : "—"));
        const bar = el("div", "mini-bar");
        const fill = el("span", pct <= 15 ? "low" : "");
        fill.style.width = pct + "%";
        bar.append(fill);
        td.append(bar);
        return td;
      })(),
      (() => { const td = el("td"); td.dir = "ltr"; td.textContent = c.uptime || "—"; return td; })(),
      (() => { const td = el("td"); td.dir = "ltr"; td.textContent = c.active ? (c.address || "") + " " + (c.mac || "") : "—"; return td; })(),
      el("td", "", c.customer_name ? c.customer_name + (c.customer_phone ? " · " + c.customer_phone : "") : "—"),
    );
    const td = el("td");
    const ext = el("button", "link-btn", "تمدید");
    ext.addEventListener("click", () => extendCard(c.code, 100));
    const toggle = el("button", "link-btn", c.disabled ? "تشغيل" : "إيقاف");
    toggle.addEventListener("click", async () => {
      try {
        await api("/api/cards/" + c.code + (c.disabled ? "/enable" : "/disable"), { method: "POST" });
        toast("تم"); loadLive();
      } catch (e) { toast(e.message, true); }
    });
    const who = el("button", "link-btn", "زبون");
    who.addEventListener("click", () => setCustomer(c.code, c.customer_name, c.customer_phone));
    td.append(ext, toggle, who);
    tr.append(td);
    tbody.append(tr);
  });
}

async function extendCard(code, mbValue) {
  const input = prompt("تمدید كام ميجا للكارت " + code + "؟ (افتراضي 100)", String(mbValue));
  if (input === null) return;
  const val = parseInt(input, 10);
  if (!val || val <= 0) { toast("رقم غير صالح", true); return; }
  try {
    const res = await api("/api/cards/" + code + "/extend", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ bytes: val * 1024 * 1024 }),
    });
    toast("الحد الجديد " + mb(res.limit_bytes));
    loadLive();
  } catch (e) { toast(e.message, true); }
}

async function setCustomer(code, name, phone) {
  const n = prompt("اسم الزبون للكارت " + code + ":", name || "");
  if (n === null) return;
  const p = prompt("رقم التليفون (اختياري):", phone || "");
  if (p === null) return;
  try {
    await api("/api/cards/" + code + "/customer", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: n, phone: p }),
    });
    toast("تم حفظ بيانات الزبون");
    loadLive();
  } catch (e) { toast(e.message, true); }
}

// ---------- الحساب ----------
async function loadAccounting() {
  const a = await api("/api/accounting");
  $("#acc-total").textContent = a.total;
  $("#acc-total-value").textContent = a.total_value;
  $("#acc-opened").textContent = a.opened;
  $("#acc-opened-value").textContent = a.opened_value;
  $("#acc-stock").textContent = a.in_stock;
  $("#acc-stock-value").textContent = a.in_stock_value;
  $("#acc-today").textContent = a.today_value;
  $("#acc-today-count").textContent = a.today_opened;
  $("#acc-month").textContent = a.month_value;
  $("#acc-month-count").textContent = a.month_opened;
  const note = $("#acc-note");
  note.innerHTML = "";
  note.append((a.mode === "mock" ? "وضع تجربة — الأرقام من الراوتر الوهمي. " : "من الراوتر مباشرة. ") + "آخر تحديث ");
  const stamp = el("span", "", a.as_of);
  stamp.dir = "ltr";
  note.append(stamp);
  const tbody = $("#acc-table tbody");
  tbody.innerHTML = "";
  (a.by_package || []).forEach((p) => {
    const tr = el("tr");
    tr.append(
      el("td", "", p.title),
      el("td", "", p.price_egp + " جنيه"),
      el("td", "", String(p.total)),
      el("td", "", p.total_value + " جنيه"),
      el("td", "", String(p.opened)),
      el("td", "", p.opened_value + " جنيه"),
      el("td", "", String(p.in_stock)),
      el("td", "", p.in_stock_value + " جنيه"),
    );
    tbody.append(tr);
  });
}

// ---------- التقارير ----------
async function loadReport(period) {
  const rep = await api("/api/reports?period=" + period);
  $("#rep-revenue").textContent = rep.revenue_egp;
  $("#rep-sold").textContent = rep.cards_sold;
  $("#rep-drawer").textContent = rep.in_drawer;
  $("#rep-active").textContent = rep.active_now;
  $("#rep-finished").textContent = rep.finished;
  $("#rep-avg").textContent = rep.avg_used_bytes ? mb(rep.avg_used_bytes) : "0";
  const usedPct = rep.cap_bytes ? Math.min(100, (rep.consumed_bytes / rep.cap_bytes) * 100) : 0;
  const bar = $("#quota-bar");
  bar.style.width = usedPct.toFixed(1) + "%";
  bar.className = "bar-fill" + (rep.low_quota ? " low" : "");
  $("#quota-used").textContent = "مستهلك " + mb(rep.consumed_bytes) + " من " + mb(rep.cap_bytes);
  $("#quota-left").textContent = "فاضل " + rep.remaining_percent.toFixed(1) + "% (" + mb(rep.remaining_bytes) + ")";
  const banner = $("#quota-banner");
  if (rep.low_quota) {
    banner.hidden = false;
    banner.textContent = "تنبيه: فاضل " + rep.remaining_percent.toFixed(1) + "% من الباقة (أقل من " + rep.low_quota_percent + "%). جهّز تجديد الباقة.";
  } else {
    banner.hidden = true;
  }
  const tbody = $("#rep-table tbody");
  tbody.innerHTML = "";
  (rep.by_package || []).forEach((p) => {
    const tr = el("tr");
    tr.append(el("td", "", p.title), el("td", "", String(p.count)), el("td", "", p.revenue_egp + " جنيه"));
    tbody.append(tr);
  });
  $("#rep-top").textContent = rep.top_consumer_code
    ? "أكتر كارت استهلك: " + rep.top_consumer_code + " (" + mb(rep.top_consumer_bytes) + ")"
    : "";
}

async function runCalc() {
  const counts = {
    p500: parseInt($("#calc-p500").value, 10) || 0,
    p1g: parseInt($("#calc-p1g").value, 10) || 0,
  };
  const capGb = parseFloat($("#calc-cap").value) || 0;
  const { result } = await api("/api/calculator", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ counts, cap_gb: capGb }),
  });
  const box = $("#calc-box");
  box.hidden = false;
  box.innerHTML = "";
  box.append(
    kv("عدد الكروت", String(result.cards_total)),
    kv("هياخدوا", mb(result.used_bytes)),
    kv("من باقة", mb(result.cap_bytes)),
    kv("فاضل", mb(result.remaining_bytes)),
  );
  if (result.over_by > 0) {
    const d = el("div", "kv warn-box");
    d.append(el("span", "", "تحذير"), el("strong", "", "العدد ده أكبر من الباقة بـ " + mb(result.over_by)));
    box.append(d);
  }
  (state.data.packages || []).forEach((p) => {
    box.append(kv("يكفي كام كارت من " + p.title, String(result.possible[p.id] ?? 0)));
  });
}
