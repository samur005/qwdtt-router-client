const state = { csrf: "", page: "dashboard", cache: {} };

const $ = (sel, el = document) => el.querySelector(sel);
const $$ = (sel, el = document) => [...el.querySelectorAll(sel)];

async function api(path, opts = {}) {
  const headers = Object.assign({ "Accept": "application/json" }, opts.headers || {});
  if (opts.body && typeof opts.body !== "string") {
    headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(opts.body);
  }
  if (opts.method && opts.method !== "GET" && state.csrf) {
    headers["X-CSRF-Token"] = state.csrf;
  }
  const res = await fetch(path, Object.assign({ credentials: "same-origin" }, opts, { headers }));
  const ct = res.headers.get("content-type") || "";
  const data = ct.includes("application/json") ? await res.json() : await res.text();
  if (!res.ok) {
    const msg = data && data.error && data.error.message ? data.error.message : (res.status + " " + res.statusText);
    const err = new Error(msg);
    err.status = res.status;
    err.code = data && data.error && data.error.code;
    err.payload = data;
    throw err;
  }
  return data;
}

function fmtBytes(n) {
  n = Number(n || 0);
  const u = ["Б", "КиБ", "МиБ", "ГиБ"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return n.toFixed(i ? 1 : 0) + " " + u[i];
}
function fmtBps(n) { return fmtBytes(n) + "/с"; }
function esc(s) {
  return String(s == null ? "" : s).replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
function statePill(st) {
  const on = st === "CONNECTED";
  const bad = st === "ERROR";
  return `<span class="pill ${on ? "on" : bad ? "bad" : "off"}">${esc(st || "—")}</span>`;
}

async function boot() {
  $("#origin-label").textContent = location.origin;
  let setup = { required: true };
  try { setup = await api("/api/v1/auth/setup-required"); } catch (e) { /* show login anyway */ }
  let sess = { authenticated: false };
  try { sess = await api("/api/v1/auth/session"); } catch (e) {}
  if (setup.required) {
    showAuth(true);
    return;
  }
  if (!sess.authenticated) {
    showAuth(false);
    return;
  }
  try {
    const csrf = await api("/api/v1/auth/csrf");
    state.csrf = csrf.csrfToken;
  } catch (e) {
    showAuth(false);
    return;
  }
  showApp();
}

function showAuth(isSetup) {
  $("#auth").hidden = false;
  $("#app").hidden = true;
  $("#auth-lead").textContent = isSetup
    ? "Задайте пароль панели (не короче 8 символов). Пароль хранится только на этом роутере."
    : "Введите пароль панели.";
  $("#auth-password2-wrap").hidden = !isSetup;
  $("#auth-submit").textContent = isSetup ? "Создать пароль и войти" : "Войти";
  $("#auth-form").onsubmit = async (ev) => {
    ev.preventDefault();
    $("#auth-error").hidden = true;
    const password = $("#auth-password").value;
    if (isSetup && password !== $("#auth-password2").value) {
      $("#auth-error").hidden = false;
      $("#auth-error").textContent = "Пароли не совпадают.";
      return;
    }
    try {
      const data = await api(isSetup ? "/api/v1/auth/setup" : "/api/v1/auth/login", { method: "POST", body: { password } });
      state.csrf = data.csrfToken;
      showApp();
    } catch (e) {
      $("#auth-error").hidden = false;
      $("#auth-error").textContent = e.message;
    }
  };
}

function showApp() {
  $("#auth").hidden = true;
  $("#app").hidden = false;
  $("#logout").onclick = async () => {
    try { await api("/api/v1/auth/logout", { method: "POST" }); } catch (e) {}
    state.csrf = "";
    location.hash = "";
    showAuth(false);
  };
  $("#nav-toggle").onclick = () => $("#side").classList.toggle("open");
  window.addEventListener("hashchange", route);
  route();
  refreshTop();
  setInterval(refreshTop, 5000);
}

async function refreshTop() {
  try {
    const st = await api("/api/v1/status");
    $("#top-status").innerHTML = statePill(st.state) + " " + esc(st.profileName || st.serverHost || "");
    state.cache.status = st;
  } catch (e) {
    if (e.status === 401) showAuth(false);
  }
}

function route() {
  const page = (location.hash.replace(/^#\/?/, "").split("?")[0] || "dashboard");
  state.page = page;
  $$("#side a").forEach(a => a.classList.toggle("active", a.dataset.page === page));
  $("#side").classList.remove("open");
  const fn = pages[page] || pages.dashboard;
  fn();
}

const pages = {
  async dashboard() {
    $("#main").innerHTML = `<h2>Обзор</h2><p class="muted">Состояние туннеля и счётчики с интерфейса qwdtt0.</p><div id="dash">Загрузка…</div>`;
    const [st, stat] = await Promise.all([api("/api/v1/status"), api("/api/v1/statistics")]);
    $("#dash").innerHTML = `
      <div class="grid">
        <div class="card"><p class="eyebrow">Состояние</p><h3>${statePill(st.state)}</h3>
          <p>${esc(st.profileName || "Профиль не выбран")}<br>${esc(st.serverHost || "")} · ${esc(st.mode || "")}</p>
          <div class="row">
            <button class="btn primary" id="btn-connect">Подключить</button>
            <button class="btn" id="btn-disconnect">Отключить</button>
          </div>
          <p class="error" id="dash-err" hidden></p>
        </div>
        <div class="card"><p class="eyebrow">Трафик</p>
          <p>Приём: <strong>${fmtBytes(stat.rxBytes)}</strong> · ${fmtBps(stat.rxBps)}</p>
          <p>Отдача: <strong>${fmtBytes(stat.txBytes)}</strong> · ${fmtBps(stat.txBps)}</p>
          <p class="muted">TUN ${esc(stat.tunName || "qwdtt0")} · ${stat.tunUp ? "поднят" : "нет интерфейса"}</p>
        </div>
        <div class="card"><p class="eyebrow">Сессия</p>
          <p>Uptime: ${esc(stat.uptimeSeconds || 0)} с</p>
          <p>Переподключений: ${esc(stat.reconnectCount || 0)}</p>
          <p class="muted">${stat.lastError ? "Последняя ошибка: " + esc(stat.lastError) : "Ошибок нет"}</p>
        </div>
      </div>`;
    $("#btn-connect").onclick = () => actConnect();
    $("#btn-disconnect").onclick = () => actDisconnect();
  },
  async profiles() {
    $("#main").innerHTML = `<h2>Профили</h2>
      <div class="row">
        <button class="btn primary" id="p-add">Добавить</button>
        <button class="btn" id="p-import">Импорт URI / JSON</button>
        <button class="btn" id="p-sub">Подписка</button>
      </div>
      <div id="plist">Загрузка…</div>
      <div id="pform" hidden></div>`;
    await renderProfiles();
    $("#p-add").onclick = () => profileForm();
    $("#p-import").onclick = () => importForm();
    $("#p-sub").onclick = () => subForm();
  },
  async servers() {
    $("#main").innerHTML = `<h2>Серверы</h2><p class="muted">Проверка доступности — реальный TCP-замер. Если ответа нет, задержка не выдумывается.</p><div id="slist">Загрузка…</div>`;
    const data = await api("/api/v1/servers");
    const rows = (data.items || []).map(s => `<tr>
      <td>${esc(s.name)}<br><span class="muted">${esc(s.host)}:${esc(s.dtlsPort)}</span></td>
      <td>${s.reachable == null ? "—" : (s.reachable ? '<span class="ok">доступен</span>' : '<span class="error">нет ответа</span>')}</td>
      <td>${s.latencyMs == null ? "—" : (s.latencyMs + " мс")} <span class="muted">${esc(s.probeMethod || "")}</span></td>
      <td>${s.active ? '<span class="pill on">активен</span>' : ""}</td>
      <td class="row">
        <button class="btn" data-probe="${esc(s.id)}">Проверить</button>
        <button class="btn" data-act="${esc(s.id)}">Сделать активным</button>
      </td>
    </tr>`).join("");
    $("#slist").innerHTML = `<div class="card"><table><thead><tr><th>Сервер</th><th>Статус</th><th>Задержка</th><th></th><th></th></tr></thead><tbody>${rows || '<tr><td colspan="5">Нет серверов. Добавьте профиль.</td></tr>'}</tbody></table></div>`;
    $$("[data-probe]").forEach(b => b.onclick = async () => {
      b.disabled = true; b.textContent = "…";
      try { await api("/api/v1/servers/" + b.dataset.probe + "/probe", { method: "POST", body: {} }); pages.servers(); }
      catch (e) { alert(e.message); b.disabled = false; }
    });
    $$("[data-act]").forEach(b => b.onclick = async () => {
      try { await api("/api/v1/servers/" + b.dataset.act + "/activate", { method: "POST", body: {} }); pages.servers(); }
      catch (e) { alert(e.message); }
    });
  },
  async devices() {
    $("#main").innerHTML = `<h2>Устройства LAN</h2>
      <div class="row">
        <button class="btn primary" id="d-scan">Сканировать br0/br1</button>
        <button class="btn" id="d-add">Добавить вручную</button>
      </div>
      <div id="dlist">Загрузка…</div>`;
    const data = await api("/api/v1/devices");
    const rows = (data.items || []).map(d => `<tr>
      <td><strong>${esc(d.name || d.hostname || d.mac)}</strong><br><span class="muted">${esc((d.ipv4 || []).join(", "))} · ${esc(d.mac || "")} · ${esc(d.interface || "")}</span></td>
      <td>${esc(d.source)}</td>
      <td>
        <select data-policy="${esc(d.id)}">
          <option value="default"${d.policy === "default" || !d.policy ? " selected" : ""}>По политике</option>
          <option value="vpn"${d.policy === "vpn" ? " selected" : ""}>VPN</option>
          <option value="direct"${d.policy === "direct" ? " selected" : ""}>Напрямую</option>
        </select>
      </td>
    </tr>`).join("");
    $("#dlist").innerHTML = `<div class="card"><table><thead><tr><th>Устройство</th><th>Источник</th><th>Маршрут</th></tr></thead><tbody>${rows || '<tr><td colspan="3">Пока пусто. Нажмите «Сканировать».</td></tr>'}</tbody></table></div>`;
    $("#d-scan").onclick = async () => { $("#d-scan").disabled = true; try { await api("/api/v1/devices/scan", { method: "POST", body: {} }); pages.devices(); } catch (e) { alert(e.message); } };
    $("#d-add").onclick = () => {
      const name = prompt("Имя устройства");
      const mac = prompt("MAC (или оставьте пустым)");
      const ipv4 = prompt("IPv4 (или оставьте пустым)");
      if (!name && !mac && !ipv4) return;
      api("/api/v1/devices", { method: "POST", body: { name, mac, ipv4: ipv4 ? [ipv4] : [], interface: "br0" } })
        .then(() => pages.devices()).catch(e => alert(e.message));
    };
    $$("[data-policy]").forEach(sel => sel.onchange = async () => {
      try { await api("/api/v1/devices/" + sel.dataset.policy, { method: "PATCH", body: { policy: sel.value } }); }
      catch (e) { alert(e.message); }
    });
  },
  async routing() {
    $("#main").innerHTML = `<h2>Маршрутизация</h2>
      <p class="muted">Правила и готовые белые списки работают через routing-engine и domain→ipset. При режиме «VPN по умолчанию» включённый пресет DIRECT обходит туннель.</p>
      <div class="card" id="rmode"></div>
      <div class="card">
        <h3>Готовые пресеты DIRECT</h3>
        <p class="warn-box">Доменные правила не действуют, если устройство ходит в DNS мимо роутера (DoH/DoT).</p>
        <div id="presets">Загрузка…</div>
        <h3 style="margin-top:1.2rem">Импорт своего списка</h3>
        <p class="muted">Один домен или CIDR на строку, либо URL текстового списка. Действие — напрямую или в VPN.</p>
        <label>Имя<input id="imp-name" placeholder="Мой список"></label>
        <label>Действие
          <select id="imp-action"><option value="direct">DIRECT — напрямую</option><option value="vpn">VPN — в туннель</option></select>
        </label>
        <label>Список (текст)<textarea id="imp-text" placeholder="example.com&#10;10.0.0.0/8"></textarea></label>
        <label>Или URL<input id="imp-url" placeholder="https://"></label>
        <button class="btn primary" id="imp-go">Импортировать и включить</button>
        <p class="error" id="imp-err" hidden></p>
      </div>
      <div class="card" id="rrules"></div>`;
    const [rt, pr, set] = await Promise.all([
      api("/api/v1/routing"),
      api("/api/v1/routing/presets"),
      api("/api/v1/settings"),
    ]);
    $("#rmode").innerHTML = `<label>Глобальная политика
      <select id="mode">
        <option value="direct-default">Напрямую по умолчанию</option>
        <option value="vpn-default">VPN по умолчанию</option>
        <option value="exceptions-only">Только исключения</option>
      </select></label>
      <label class="switch"><input type="checkbox" id="ks" ${set.killSwitch ? "checked" : ""}> Kill Switch (блокировать LAN без туннеля; выключен по умолчанию)</label>`;
    $("#mode").value = rt.mode || "direct-default";
    $("#mode").onchange = async () => {
      try { await api("/api/v1/routing/mode", { method: "PUT", body: { mode: $("#mode").value } }); }
      catch (e) { alert(e.message); }
    };
    $("#ks").onchange = async () => {
      try { await api("/api/v1/settings", { method: "PATCH", body: { killSwitch: $("#ks").checked } }); }
      catch (e) { alert(e.message); }
    };
    const presets = pr.items || [];
    const highlight = "ru-whitelist-direct";
    $("#presets").innerHTML = presets.map(p => `
      <div class="card" style="${p.id === highlight ? "border-color: var(--accent);" : ""}">
        <div class="row">
          <div style="flex:1">
            <strong>${esc(p.name)}</strong>
            ${p.id === highlight ? ' <span class="pill on">единый белый список</span>' : ""}
            <span class="pill">${esc(p.action).toUpperCase()}</span>
            <span class="muted">${p.kind === "builtin" ? "встроенный" : "свой"}</span>
            <p class="muted">${esc(p.description || "")}</p>
            <p class="fine">${(p.domains || []).length} доменов · ${(p.cidrs || []).length} CIDR</p>
          </div>
          <label class="switch"><input type="checkbox" data-preset="${esc(p.id)}" ${p.enabled ? "checked" : ""}> Вкл</label>
          ${p.editable ? `<button class="btn danger" data-del="${esc(p.id)}">Удалить</button>` : ""}
        </div>
      </div>`).join("");
    $$("[data-preset]").forEach(inp => inp.onchange = async () => {
      const id = inp.dataset.preset;
      const path = inp.checked ? "/enable" : "/disable";
      inp.disabled = true;
      try { await api("/api/v1/routing/presets/" + id + path, { method: "POST", body: {} }); pages.routing(); }
      catch (e) { alert(e.message); inp.checked = !inp.checked; inp.disabled = false; }
    });
    $$("[data-del]").forEach(b => b.onclick = async () => {
      if (!confirm("Удалить свой список?")) return;
      try { await api("/api/v1/routing/presets/" + b.dataset.del, { method: "DELETE" }); pages.routing(); }
      catch (e) { alert(e.message); }
    });
    $("#imp-go").onclick = async () => {
      $("#imp-err").hidden = true;
      try {
        await api("/api/v1/routing/presets/import", { method: "POST", body: {
          name: $("#imp-name").value, action: $("#imp-action").value,
          text: $("#imp-text").value, url: $("#imp-url").value, enable: true
        }});
        pages.routing();
      } catch (e) {
        $("#imp-err").hidden = false;
        $("#imp-err").textContent = e.message;
      }
    };
    const rules = ((rt.rules && rt.rules.items) || rt.rules || []);
    $("#rrules").innerHTML = `<h3>Правила</h3>
      <table><thead><tr><th>Имя</th><th>Приоритет</th><th>Действие</th><th>Селектор</th><th></th></tr></thead>
      <tbody>${(Array.isArray(rules) ? rules : []).map(r => `<tr>
        <td>${esc(r.name)}</td><td>${esc(r.priority)}</td><td>${esc(r.action)}</td>
        <td>${esc(r.selector && r.selector.type)} ${esc((r.selector && (r.selector.cidr || r.selector.domain || r.selector.mac || (r.selector.domainList || []).length && ((r.selector.domainList || []).length + " доменов"))) || "")}</td>
        <td>${String(r.id || "").startsWith("preset:") ? "" : `<button class="btn danger" data-rid="${esc(r.id)}">×</button>`}</td>
      </tr>`).join("") || '<tr><td colspan="5">Правил пока нет</td></tr>'}</tbody></table>`;
    $$("[data-rid]").forEach(b => b.onclick = async () => {
      try { await api("/api/v1/routing/rules/" + b.dataset.rid, { method: "DELETE" }); pages.routing(); }
      catch (e) { alert(e.message); }
    });
  },
  async dns() {
    $("#main").innerHTML = `<h2>DNS</h2><div id="dns-box">Загрузка…</div>`;
    const d = await api("/api/v1/dns");
    $("#dns-box").innerHTML = `
      <div class="card">
        <p class="warn-box">${(d.warnings || []).map(esc).join("<br>")}</p>
        <label class="switch"><input type="checkbox" id="leak" ${d.leakProtect ? "checked" : ""}> Защита от утечки DNS (только для устройств класса VPN, не для всей LAN и не для адресов роутера)</label>
        <label>Резолвер VPN
          <select id="vpnr">
            <option value="tunnel">Из туннеля (RAWCONF / WG)</option>
            <option value="system">Системный резолвер роутера</option>
            <option value="explicit">Явный адрес</option>
          </select>
        </label>
        <label>Явный адрес VPN-резолвера<input id="vpna" value="${esc(d.vpnResolverAddr || "")}"></label>
        <button class="btn primary" id="dns-save">Сохранить политику</button>
        <p class="muted">${d.ipsetFallback ? esc(d.ipsetFallback) : (d.ipsetAvailable ? "ipset доступен" : "Состояние ipset пока не проверялось на этом хосте.")}</p>
      </div>
      <div class="card"><h3>Списки доменов</h3>
        <div>${(d.lists || []).map(l => `<p><strong>${esc(l.name)}</strong> · ${esc(l.action || "vpn")} · ${(l.domains || []).length} имён</p>`).join("") || "<p class='muted'>Списков нет. Их создают пресеты маршрутизации и ручное добавление.</p>"}</div>
        <button class="btn" id="dns-ref">Обновить резолв (A/CNAME → ipset)</button>
      </div>`;
    $("#vpnr").value = d.vpnResolver || "tunnel";
    $("#dns-save").onclick = async () => {
      try {
        await api("/api/v1/dns", { method: "PATCH", body: { leakProtect: $("#leak").checked, vpnResolver: $("#vpnr").value, vpnResolverAddr: $("#vpna").value } });
        alert("Сохранено");
      } catch (e) { alert(e.message); }
    };
    $("#dns-ref").onclick = async () => {
      try { await api("/api/v1/dns/refresh", { method: "POST", body: {} }); alert("Резолв выполнен"); }
      catch (e) { alert(e.message); }
    };
  },
  async logs() {
    $("#main").innerHTML = `<h2>Журнал</h2>
      <div class="row">
        <select id="lvl"><option value="">все уровни</option><option>info</option><option>warn</option><option>error</option><option>audit</option></select>
        <button class="btn" id="lref">Обновить</button>
      </div>
      <div class="card"><pre id="lout">Загрузка…</pre></div>`;
    const load = async () => {
      const q = $("#lvl").value ? ("?level=" + encodeURIComponent($("#lvl").value) + "&limit=200") : "?limit=200";
      const data = await api("/api/v1/logs" + q);
      $("#lout").textContent = (data.items || []).map(e => `${e.time} ${e.level} ${e.action || ""} ${e.message}`).join("\n") || "Пусто";
    };
    $("#lref").onclick = load;
    $("#lvl").onchange = load;
    await load();
  },
  async settings() {
    const set = await api("/api/v1/settings");
    $("#main").innerHTML = `<h2>Настройки</h2>
      <div class="card">
        <label class="switch"><input type="checkbox" id="s-auto" ${set.autostart ? "checked" : ""}> Автозапуск после загрузки роутера</label>
        <label class="switch"><input type="checkbox" id="s-ks" ${set.killSwitch ? "checked" : ""}> Kill Switch</label>
        <label>Режим по умолчанию
          <select id="s-mode"><option value="raw">RAW-IP</option><option value="wireguard">WireGuard (userspace)</option></select>
        </label>
        <button class="btn primary" id="s-save">Сохранить</button>
      </div>
      <div class="card">
        <h3>Пароль панели</h3>
        <label>Текущий<input type="password" id="pw-old"></label>
        <label>Новый<input type="password" id="pw-new" minlength="8"></label>
        <button class="btn" id="pw-go">Сменить пароль</button>
      </div>
      <div class="card">
        <h3>Бэкап и экспорт</h3>
        <p class="muted">Экспорт в браузер не содержит паролей профилей. Полный снимок пишется в каталог backups/ на роутере.</p>
        <div class="row">
          <button class="btn" id="s-export">Скачать экспорт</button>
          <button class="btn" id="s-bak">Сохранить снимок на роутере</button>
        </div>
      </div>`;
    $("#s-mode").value = set.defaultMode || "raw";
    $("#s-save").onclick = async () => {
      try { await api("/api/v1/settings", { method: "PATCH", body: { autostart: $("#s-auto").checked, killSwitch: $("#s-ks").checked, defaultMode: $("#s-mode").value } }); alert("Сохранено"); }
      catch (e) { alert(e.message); }
    };
    $("#pw-go").onclick = async () => {
      try { await api("/api/v1/auth/password", { method: "POST", body: { currentPassword: $("#pw-old").value, newPassword: $("#pw-new").value } }); alert("Пароль изменён"); }
      catch (e) { alert(e.message); }
    };
    $("#s-export").onclick = async () => {
      const data = await api("/api/v1/settings/export");
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = "qwdtt-export.json";
      a.click();
    };
    $("#s-bak").onclick = async () => {
      try { await api("/api/v1/settings/backup", { method: "POST", body: {} }); alert("Снимок записан в backups/"); }
      catch (e) { alert(e.message); }
    };
  }
};

async function renderProfiles() {
  const [pr, sub] = await Promise.all([api("/api/v1/profiles"), api("/api/v1/subscriptions")]);
  const rows = (pr.items || []).map(p => `<tr>
    <td><strong>${esc(p.name)}</strong><br><span class="muted">${esc(p.peer || p.host)}</span></td>
    <td>${p.active ? '<span class="pill on">активен</span>' : ""}</td>
    <td class="row">
      <button class="btn" data-actp="${esc(p.id)}">Выбрать</button>
      <button class="btn danger" data-delp="${esc(p.id)}">Удалить</button>
    </td>
  </tr>`).join("");
  $("#plist").innerHTML = `<div class="card"><table><tbody>${rows || '<tr><td>Профилей нет</td></tr>'}</tbody></table>
    <p class="muted">Подписки: ${(sub.items || []).length}</p></div>`;
  $$("[data-actp]").forEach(b => b.onclick = async () => {
    try { await api("/api/v1/profiles/" + b.dataset.actp + "/activate", { method: "POST", body: {} }); renderProfiles(); }
    catch (e) { alert(e.message); }
  });
  $$("[data-delp]").forEach(b => b.onclick = async () => {
    if (!confirm("Удалить профиль?")) return;
    try { await api("/api/v1/profiles/" + b.dataset.delp, { method: "DELETE" }); renderProfiles(); }
    catch (e) { alert(e.message); }
  });
}
function profileForm() {
  $("#pform").hidden = false;
  $("#pform").innerHTML = `<div class="card">
    <label>Имя<input id="pf-name"></label>
    <label>Хост<input id="pf-host" placeholder="vpn.example.com"></label>
    <label>Порт DTLS<input id="pf-dtls" value="56000"></label>
    <label>Пароль<input id="pf-pass" type="password"></label>
    <label>Hashes (через запятую)<input id="pf-hash"></label>
    <button class="btn primary" id="pf-go">Сохранить</button>
  </div>`;
  $("#pf-go").onclick = async () => {
    try {
      await api("/api/v1/profiles", { method: "POST", body: {
        name: $("#pf-name").value, host: $("#pf-host").value, dtlsPort: Number($("#pf-dtls").value),
        password: $("#pf-pass").value, hashes: $("#pf-hash").value.split(",").map(s => s.trim()).filter(Boolean), workers: 9
      }});
      $("#pform").hidden = true; renderProfiles();
    } catch (e) { alert(e.message); }
  };
}
function importForm() {
  $("#pform").hidden = false;
  $("#pform").innerHTML = `<div class="card"><label>URI или JSON<textarea id="pf-uri" placeholder="wdtt://… или qwdtt://config?…"></label>
    <button class="btn primary" id="pf-imp">Импортировать</button></div>`;
  $("#pf-imp").onclick = async () => {
    try { await api("/api/v1/profiles/import", { method: "POST", body: { link: $("#pf-uri").value } }); $("#pform").hidden = true; renderProfiles(); }
    catch (e) { alert(e.message); }
  };
}
function subForm() {
  $("#pform").hidden = false;
  $("#pform").innerHTML = `<div class="card"><label>URL подписки<input id="pf-sub" placeholder="https://"></label>
    <label>Имя<input id="pf-subn"></label>
    <button class="btn primary" id="pf-subgo">Добавить и обновить</button></div>`;
  $("#pf-subgo").onclick = async () => {
    try { await api("/api/v1/subscriptions", { method: "POST", body: { url: $("#pf-sub").value, name: $("#pf-subn").value } }); $("#pform").hidden = true; renderProfiles(); }
    catch (e) { alert(e.message); }
  };
}
async function actConnect() {
  try { await api("/api/v1/connect", { method: "POST", body: {} }); refreshTop(); pages.dashboard(); }
  catch (e) { const el = $("#dash-err"); if (el) { el.hidden = false; el.textContent = e.message; } else alert(e.message); }
}
async function actDisconnect() {
  try { await api("/api/v1/disconnect", { method: "POST", body: {} }); refreshTop(); pages.dashboard(); }
  catch (e) { alert(e.message); }
}

boot();
