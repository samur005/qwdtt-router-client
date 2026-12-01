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
  return String(s == null ? "" : s).replace(/[&<>"']/g, c => ({ "&": "&", "<": "<", ">": ">", '"': """, "'": "&#39;" }[c]));
}
function statePill(st) {
  const on = st === "CONNECTED";
  const bad = st === "ERROR";
  return `<span class="pill ${on ? "on" : bad ? "bad" : "off"}">${esc(st || "—")}</span>`;
}

async function boot() {
  try {
    const originEl = $("#origin-label");
    if (originEl) originEl.textContent = location.origin;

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
  } catch (e) {
    console.error("boot failed", e);
    showAuth(false);
  }
}

function showAuth(isSetup) {
  const authEl = document.getElementById("auth");
  const appEl = document.getElementById("app");
  if (authEl) {
    authEl.hidden = false;
    authEl.style.display = "grid";
  }
  if (appEl) {
    appEl.hidden = true;
    appEl.style.display = "none";
  }

  const lead = $("#auth-lead");
  if (lead) {
    lead.textContent = isSetup
      ? "Задайте пароль панели (не короче 8 символов). Пароль хранится только на этом роутере."
      : "Введите пароль панели.";
  }
  const pw2 = $("#auth-password2-wrap");
  if (pw2) pw2.hidden = !isSetup;
  const submit = $("#auth-submit");
  if (submit) submit.textContent = isSetup ? "Создать пароль и войти" : "Войти";

  const form = $("#auth-form");
  if (form) {
    form.onsubmit = async (ev) => {
      ev.preventDefault();
      const errEl = $("#auth-error");
      if (errEl) errEl.hidden = true;
      const password = ($("#auth-password") || {}).value || "";
      if (isSetup && password !== (($("#auth-password2") || {}).value || "")) {
        if (errEl) {
          errEl.hidden = false;
          errEl.textContent = "Пароли не совпадают.";
        }
        return;
      }
      try {
        const data = await api(isSetup ? "/api/v1/auth/setup" : "/api/v1/auth/login", { method: "POST", body: { password } });
        state.csrf = data.csrfToken;
        showApp();
      } catch (e) {
        if (errEl) {
          errEl.hidden = false;
          errEl.textContent = e.message || String(e);
        }
      }
    };
  }
}

function showApp() {
  const authEl = document.getElementById("auth");
  const appEl = document.getElementById("app");
  if (authEl) {
    authEl.hidden = true;
    authEl.style.display = "none";
  }
  if (appEl) {
    appEl.hidden = false;
    appEl.style.display = "";
  }

  const logout = $("#logout");
  if (logout) {
    logout.onclick = async () => {
      try { await api("/api/v1/auth/logout", { method: "POST" }); } catch (e) {}
      state.csrf = "";
      location.hash = "";
      showAuth(false);
    };
  }
  const navToggle = $("#nav-toggle");
  if (navToggle) navToggle.onclick = () => {
    const side = $("#side");
    if (side) side.classList.toggle("open");
  };

  window.addEventListener("hashchange", route);
  route();
  refreshTop();
  setInterval(refreshTop, 5000);
}

async function refreshTop() {
  try {
    const st = await api("/api/v1/status");
    const top = $("#top-status");
    if (top) top.innerHTML = statePill(st.state) + " " + esc(st.profileName || st.serverHost || "");
    state.cache.status = st;
  } catch (e) {
    if (e.status === 401) showAuth(false);
  }
}

function route() {
  const page = (location.hash.replace(/^#\/?/, "").split("?")[0] || "dashboard");
  state.page = page;
  $$("#side a").forEach(a => a.classList.toggle("active", a.dataset.page === page));
  const side = $("#side");
  if (side) side.classList.remove("open");
  const fn = pages[page] || pages.dashboard;
  if (fn) fn();
}

const pages = {
  async dashboard() {
    const main = $("#main");
    if (!main) return;
    main.innerHTML = `<h2>Обзор</h2><p class="muted">Состояние туннеля и счётчики с интерфейса qwdtt0.</p><div id="dash">Загрузка…</div>`;
    try {
      const [st, stat] = await Promise.all([api("/api/v1/status"), api("/api/v1/statistics")]);
      const dash = $("#dash");
      if (dash) {
        dash.innerHTML = `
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
      }
      const btnConnect = $("#btn-connect");
      const btnDisconnect = $("#btn-disconnect");
      if (btnConnect) btnConnect.onclick = () => actConnect && actConnect();
      if (btnDisconnect) btnDisconnect.onclick = () => actDisconnect && actDisconnect();
    } catch (e) {
      const dash = $("#dash");
      if (dash) dash.innerHTML = `<p class="error">Не удалось загрузить статус: ${esc(e.message || e)}</p>`;
    }
  }
};

boot();
