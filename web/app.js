/* 123Panel 前端逻辑（原生 JS，无外部依赖，内网离线可用） */
"use strict";

const $ = (s) => document.querySelector(s);
const $$ = (s) => Array.from(document.querySelectorAll(s));

/* ---------- 通用 ---------- */
async function api(path, opts = {}) {
  const res = await fetch("/api" + path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  if (res.status === 401) { showLogin(); throw new Error("未登录"); }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || ("HTTP " + res.status));
  return data;
}

let toastTimer;
function toast(msg, ok = true) {
  const el = $("#toast");
  el.textContent = msg;
  el.className = "toast " + (ok ? "ok" : "bad");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add("hidden"), 2600);
}

function fmtBytes(n) {
  if (n == null) return "--";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return n.toFixed(n >= 100 || i === 0 ? 0 : 1) + " " + u[i];
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

/* ---------- 主题 ---------- */
const THEME_PRESETS = {
  dark: {
    skin: "dark", bgMain: "#0f1419", bgPanel: "#171d24", bgPanel2: "#1e2630",
    border: "#2a3441", text: "#d7dee6", muted: "#7c8b9d", accent: "#2f9dde", link: "#4ea1e0",
  },
  light: {
    skin: "light", bgMain: "#f2f4f7", bgPanel: "#ffffff", bgPanel2: "#e9edf2",
    border: "#d5dbe3", text: "#1c2530", muted: "#66717e", accent: "#2f9dde", link: "#1a6fb5",
  },
};
const THEME_VAR_MAP = {
  accent: "--accent", bgMain: "--bg", bgPanel: "--panel", bgPanel2: "--panel2",
  border: "--border", text: "--text", muted: "--muted", link: "--link",
};
const THEME_FIELD_IDS = {
  accent: "th-accent", bgMain: "th-bgmain", bgPanel: "th-bgpanel", bgPanel2: "th-bgpanel2",
  border: "th-border", text: "th-text", muted: "th-muted", link: "th-link",
};

// 将主题应用到 :root CSS 变量与登录页背景
function applyTheme(t) {
  if (!t) return;
  const root = document.documentElement;
  for (const k in THEME_VAR_MAP) {
    if (t[k]) root.style.setProperty(THEME_VAR_MAP[k], t[k]);
  }
  root.dataset.fs = ["sm", "md", "lg", "xl"].includes(t.fontSize) ? t.fontSize : "md";
  const lv = $("#login-view");
  if (lv) {
    if (t.loginBg) lv.style.backgroundImage = `url("${t.loginBg}")`;
    else lv.style.backgroundImage = "";
  }
}

// 公开接口读取主题（未登录时登录页背景也需要）
async function loadTheme() {
  try {
    const t = await fetch("/api/theme").then((r) => r.json());
    applyTheme(t);
    return t;
  } catch { return null; }
}

/* ---------- 登录 ---------- */
function showLogin() {
  $("#app-view").classList.add("hidden");
  $("#login-view").classList.remove("hidden");
  $("#login-pass").focus();
}

async function doLogin() {
  const pass = $("#login-pass").value;
  const err = $("#login-err");
  err.classList.add("hidden");
  try {
    await api("/login", { method: "POST", body: JSON.stringify({ password: pass }) });
    $("#login-view").classList.add("hidden");
    $("#app-view").classList.remove("hidden");
    enterApp();
  } catch (e) {
    err.textContent = e.message || "登录失败";
    err.classList.remove("hidden");
  }
}

$("#login-btn").addEventListener("click", doLogin);
$("#login-pass").addEventListener("keydown", (e) => { if (e.key === "Enter") doLogin(); });

$("#logout-btn").addEventListener("click", async () => {
  try { await api("/logout", { method: "POST" }); } catch {}
  location.reload();
});

/* ---------- 视图切换 ---------- */
const loaders = {};
function switchView(name) {
  $$(".sidebar nav a").forEach((a) => a.classList.toggle("active", a.dataset.view === name));
  $$(".view").forEach((v) => v.classList.add("hidden"));
  $("#view-" + name).classList.remove("hidden");
  if (loaders[name]) loaders[name]();
}
$$(".sidebar nav a").forEach((a) =>
  a.addEventListener("click", () => switchView(a.dataset.view)));

/* ---------- 概览 ---------- */
loaders.dashboard = async () => {
  refreshDashboard();
  clearInterval(loaders._dash);
  loaders._dash = setInterval(refreshDashboard, 4000);
};

async function refreshDashboard() {
  try {
    const s = await api("/system/stats");
    if (s.cpuPercent != null) {
      $("#sys-cpu").textContent = s.cpuPercent + " %";
      $("#sys-cpu-bar").style.width = Math.min(s.cpuPercent, 100) + "%";
    }
    if (s.memTotal) {
      $("#sys-mem").textContent = fmtBytes(s.memUsed) + " / " + fmtBytes(s.memTotal);
      $("#sys-mem-bar").style.width = s.memPercent + "%";
    }
    if (s.diskTotal) {
      $("#sys-disk").textContent = fmtBytes(s.diskUsed) + " / " + fmtBytes(s.diskTotal);
      $("#sys-disk-bar").style.width = s.diskPercent + "%";
    }
  } catch {}
  try {
    const i = await api("/system/info");
    $("#sys-containers").textContent = i.containersRunning + " / " + i.containers;
    $("#sys-containers-sub").textContent = "运行中 / 总数 · 镜像 " + i.images;
    $("#docker-info").innerHTML = [
      ["Docker 版本", esc(i.version)],
      ["系统", esc(i.operatingSystem)],
      ["架构", esc(i.arch)],
      ["内核", esc(i.kernelVersion)],
      ["主机名", esc(i.name)],
    ].map(([k, v]) => `<tr><td>${k}</td><td>${v}</td></tr>`).join("");
  } catch {}
}

/* ---------- 容器 ---------- */
loaders.containers = refreshContainers;
async function refreshContainers() {
  const all = $("#ct-all").checked;
  let list;
  try { list = await api("/containers"); } catch (e) { toast("容器列表加载失败: " + e.message, false); return; }
  if (!all) list = list.filter((c) => c.state === "running");
  const tbody = $("#ct-table tbody");
  if (!list.length) {
    tbody.innerHTML = `<tr><td colspan="7" class="muted">暂无容器</td></tr>`;
    return;
  }
  tbody.innerHTML = list.map((c) => {
    const name = ((c.names || [])[0] || "").replace(/^\//, "");
    const running = c.state === "running";
    const btns = [];
    if (running) {
      btns.push(`<button class="btn sm" data-act="stop" data-id="${c.id}">停止</button>`);
      btns.push(`<button class="btn sm" data-act="restart" data-id="${c.id}">重启</button>`);
      btns.push(`<button class="btn sm" data-act="pause" data-id="${c.id}">暂停</button>`);
      btns.push(`<button class="btn sm" data-act="logs" data-id="${c.id}" data-name="${esc(name)}">日志</button>`);
      btns.push(`<button class="btn sm" data-act="term" data-id="${c.id}" data-name="${esc(name)}">终端</button>`);
    } else if (c.state === "paused") {
      btns.push(`<button class="btn sm" data-act="unpause" data-id="${c.id}">恢复</button>`);
    } else if (c.state === "created" || c.state === "exited") {
      btns.push(`<button class="btn sm primary" data-act="start" data-id="${c.id}">启动</button>`);
    }
    btns.push(`<button class="btn sm danger" data-act="rm" data-id="${c.id}" data-name="${esc(name)}">删除</button>`);
    const mem = running ? fmtBytes(c.memUsage) + (c.memLimit ? " / " + fmtBytes(c.memLimit) : "") : "--";
    return `<tr>
      <td>${esc(name)}</td>
      <td class="muted">${esc(c.image)}</td>
      <td><span class="dot ${esc(c.state)}"></span>${esc(c.status)}</td>
      <td class="ports">${(c.ports || []).length ? (c.ports || []).map(esc).join("<br>") : "--"}</td>
      <td>${running ? c.cpuPercent + " %" : "--"}</td>
      <td>${mem}</td>
      <td><div class="actions">${btns.join("")}</div></td>
    </tr>`;
  }).join("");
}

$("#ct-all").addEventListener("change", refreshContainers);

$("#ct-table").addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-act]");
  if (!btn) return;
  const { act, id, name } = btn.dataset;
  try {
    if (act === "logs") return openLogs(id, name);
    if (act === "term") return openTerm(id, name);
    if (act === "rm") {
      if (!confirm(`确认删除容器 ${name || id}？`)) return;
      await api(`/containers/${id}`, { method: "DELETE" });
      toast("容器已删除");
    } else {
      await api(`/containers/${id}/${act}`, { method: "POST" });
      toast("操作成功");
    }
    refreshContainers();
  } catch (err) { toast(err.message, false); }
});

/* 创建容器 */
$("#ct-create-btn").addEventListener("click", async () => {
  // 动态填充网络选项
  try {
    const nets = await api("/networks");
    const sel = $("#cc-network");
    sel.innerHTML = `<option value="" selected>默认 (bridge)</option><option value="host">host</option><option value="none">none</option>` +
      nets.filter((n) => !["bridge", "host", "none"].includes(n.Name))
        .map((n) => `<option value="${esc(n.Name)}">${esc(n.Name)}</option>`).join("");
  } catch {}
  $("#cc-err").classList.add("hidden");
  $("#modal-create").classList.remove("hidden");
});

$("#cc-submit").addEventListener("click", async () => {
  const err = $("#cc-err");
  err.classList.add("hidden");
  const lines = (v) => v.split("\n").map((s) => s.trim()).filter(Boolean);
  const body = {
    image: $("#cc-image").value.trim(),
    name: $("#cc-name").value.trim(),
    ports: lines($("#cc-ports").value),
    env: lines($("#cc-env").value),
    volumes: lines($("#cc-vols").value),
    cmd: $("#cc-cmd").value.trim() ? $("#cc-cmd").value.trim().split(/\s+/) : [],
    restart: $("#cc-restart").value,
    networkMode: $("#cc-network").value,
    privileged: $("#cc-privileged").checked,
  };
  if (!body.image) { err.textContent = "请填写镜像"; err.classList.remove("hidden"); return; }
  const btn = $("#cc-submit");
  btn.disabled = true; btn.textContent = "创建中…（拉取镜像可能较慢）";
  try {
    await api("/containers", { method: "POST", body: JSON.stringify(body) });
    toast("容器创建成功");
    closeModals();
    switchView("containers");
  } catch (e) {
    err.textContent = e.message;
    err.classList.remove("hidden");
  } finally {
    btn.disabled = false; btn.textContent = "创建并启动";
  }
});

/* ---------- 镜像 ---------- */
loaders.images = async () => {
  let list;
  try { list = await api("/images"); } catch (e) { toast("镜像列表加载失败: " + e.message, false); return; }
  const tbody = $("#img-table tbody");
  if (!list.length) {
    tbody.innerHTML = `<tr><td colspan="5" class="muted">暂无镜像</td></tr>`;
    return;
  }
  tbody.innerHTML = list.map((im) => `<tr>
    <td>${(im.tags && im.tags.length ? im.tags : ["<none>"]).map(esc).join("<br>")}</td>
    <td class="muted">${esc(im.id)}</td>
    <td>${fmtBytes(im.size)}</td>
    <td class="muted">${new Date(im.created * 1000).toLocaleString()}</td>
    <td><button class="btn sm danger" data-id="${esc(im.id)}" data-tags="${esc((im.tags || []).join(","))}">删除</button></td>
  </tr>`).join("");
};

$("#img-table").addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-id]");
  if (!btn) return;
  if (!confirm(`确认删除镜像 ${btn.dataset.tags || btn.dataset.id}？`)) return;
  try {
    await api("/images/" + btn.dataset.id, { method: "DELETE" });
    toast("镜像已删除");
    loaders.images();
  } catch (err) { toast(err.message, false); }
});

$("#img-pull-btn").addEventListener("click", async () => {
  const name = prompt("输入镜像名称（如 nginx:alpine）：");
  if (!name) return;
  toast("开始拉取 " + name + " …（可能需要几分钟）");
  try {
    await api("/images/pull", { method: "POST", body: JSON.stringify({ image: name }) });
    toast("镜像拉取完成");
    loaders.images();
  } catch (err) { toast(err.message, false); }
});

/* ---------- 网络 / 存储卷 ---------- */
loaders.networks = async () => {
  let list;
  try { list = await api("/networks"); } catch (e) { toast("网络列表加载失败: " + e.message, false); return; }
  $("#net-table tbody").innerHTML = list.map((n) => {
    const subnets = (n.IPAM && n.IPAM.Config || []).map((c) => esc(c.Subnet)).join("<br>") || "--";
    const containers = Object.keys(n.Containers || {}).length;
    return `<tr><td>${esc(n.Name)}</td><td class="muted">${esc(n.Id.slice(0, 12))}</td>
      <td>${esc(n.Driver)}</td><td class="ports">${subnets}</td><td>${containers}</td></tr>`;
  }).join("");
};

loaders.volumes = async () => {
  let list;
  try { list = await api("/volumes"); } catch (e) { toast("存储卷列表加载失败: " + e.message, false); return; }
  const tbody = $("#vol-table tbody");
  if (!list.length) {
    tbody.innerHTML = `<tr><td colspan="4" class="muted">暂无存储卷</td></tr>`;
    return;
  }
  tbody.innerHTML = list.map((v) => `<tr>
    <td>${esc(v.Name)}</td><td>${esc(v.Driver)}</td>
    <td class="ports muted">${esc(v.Mountpoint)}</td>
    <td><button class="btn sm danger" data-name="${esc(v.Name)}">删除</button></td>
  </tr>`).join("");
};

$("#vol-table").addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-name]");
  if (!btn) return;
  if (!confirm(`确认删除存储卷 ${btn.dataset.name}？数据不可恢复！`)) return;
  try {
    await api("/volumes/" + encodeURIComponent(btn.dataset.name), { method: "DELETE" });
    toast("存储卷已删除");
    loaders.volumes();
  } catch (err) { toast(err.message, false); }
});

/* ---------- 设置 ---------- */
$("#pw-btn").addEventListener("click", async () => {
  const msg = $("#pw-msg");
  try {
    await api("/password", {
      method: "POST",
      body: JSON.stringify({ oldPassword: $("#pw-old").value, newPassword: $("#pw-new").value }),
    });
    msg.textContent = "密码已修改，下次登录生效。";
    $("#pw-old").value = $("#pw-new").value = "";
  } catch (err) { msg.textContent = err.message; }
});

/* 主题设置面板 */
function themeCollect() {
  const t = { skin: $("#th-skin").value, fontSize: $("#th-fs").value };
  for (const k in THEME_FIELD_IDS) t[k] = $("#" + THEME_FIELD_IDS[k]).value;
  t.loginBg = $("#th-loginbg").value.trim();
  return t;
}
function themeFill(t) {
  if (!t) return;
  $("#th-skin").value = t.skin === "light" ? "light" : "dark";
  $("#th-fs").value = ["sm", "md", "lg", "xl"].includes(t.fontSize) ? t.fontSize : "md";
  for (const k in THEME_FIELD_IDS) {
    const v = t[k];
    if (v) $("#" + THEME_FIELD_IDS[k]).value = v;
  }
  $("#th-loginbg").value = t.loginBg || "";
}
loaders.settings = async () => {
  themeFill(await loadTheme());
};

// 切换皮肤：重置颜色为预设默认值
$("#th-skin").addEventListener("change", () => {
  const p = THEME_PRESETS[$("#th-skin").value] || THEME_PRESETS.dark;
  const fs = $("#th-fs").value;
  themeFill({ ...p, fontSize: fs });
  applyTheme(themeCollect());
});
// 字号 / 颜色实时预览
$("#th-fs").addEventListener("change", () => applyTheme(themeCollect()));
for (const k in THEME_FIELD_IDS) {
  $("#" + THEME_FIELD_IDS[k]).addEventListener("input", () => applyTheme(themeCollect()));
}

$("#th-save-btn").addEventListener("click", async () => {
  try {
    const t = await api("/theme", { method: "PUT", body: JSON.stringify(themeCollect()) });
    applyTheme(t);
    themeFill(t);
    toast("主题已保存");
  } catch (err) { toast(err.message, false); }
});

$("#th-upload-btn").addEventListener("click", () => $("#th-file").click());
$("#th-file").addEventListener("change", async (e) => {
  const file = e.target.files[0];
  e.target.value = "";
  if (!file) return;
  try {
    const t = await api("/theme/login-bg", { method: "POST", body: file, headers: { "Content-Type": file.type || "image/png" } });
    applyTheme(t);
    themeFill(t);
    toast("登录页背景图已更新");
  } catch (err) { toast(err.message, false); }
});
$("#th-reset-bg-btn").addEventListener("click", async () => {
  $("#th-loginbg").value = "";
  try {
    const t = await api("/theme", { method: "PUT", body: JSON.stringify(themeCollect()) });
    applyTheme(t);
    themeFill(t);
    toast("已恢复默认背景图");
  } catch (err) { toast(err.message, false); }
});

/* ---------- 弹窗 ---------- */
function closeModals() {
  $$(".modal").forEach((m) => m.classList.add("hidden"));
  if (logsWs) { logsWs.close(); logsWs = null; }
  if (termWs) { termWs.close(); termWs = null; }
}
$$(".modal .close, .modal [data-close]").forEach((el) => el.addEventListener("click", closeModals));
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeModals(); });

/* ---------- 日志 ---------- */
let logsWs = null;
function openLogs(id, name) {
  $("#logs-title").textContent = "日志 · " + (name || id);
  $("#logs-body").textContent = "";
  $("#modal-logs").classList.remove("hidden");
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  logsWs = new WebSocket(`${proto}//${location.host}/api/ws/logs/${id}?tail=300`);
  logsWs.onmessage = (ev) => {
    const body = $("#logs-body");
    body.textContent += ev.data;
    if (body.textContent.length > 500000) body.textContent = body.textContent.slice(-300000);
    if ($("#logs-autoscroll").checked) body.scrollTop = body.scrollHeight;
  };
  logsWs.onclose = () => { $("#logs-title").textContent += "（已断开）"; };
}
$("#logs-clear").addEventListener("click", () => { $("#logs-body").textContent = ""; });

/* ---------- 终端（内置迷你 ANSI 渲染器） ---------- */
let termWs = null;
const TERM_STATE = { el: null, lines: [[]], col: 0, attrs: {} };

function termReset() {
  TERM_STATE.lines = [[]];
  TERM_STATE.col = 0;
  TERM_STATE.attrs = {};
  if (TERM_STATE.el) TERM_STATE.el.innerHTML = "";
}

function termLine() {
  return TERM_STATE.lines[TERM_STATE.lines.length - 1];
}

function termWriteChunk(text) {
  const st = TERM_STATE;
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "\x1b") {
      // 解析 ANSI 转义序列
      if (text[i + 1] === "[") {
        let j = i + 2;
        while (j < text.length && !/[A-Za-z]/.test(text[j])) j++;
        const cmd = text[j];
        const params = text.slice(i + 2, j);
        if (cmd === "m") applySGR(params);
        // 其余序列（光标移动/清屏等）忽略
        i = j + 1;
        continue;
      } else if (text[i + 1] === "]") {
        // OSC 序列，跳到 BEL 或 ST
        let j = i + 2;
        while (j < text.length && text[j] !== "\x07" && !(text[j] === "\x1b" && text[j + 1] === "\\")) j++;
        i = j + 2;
        continue;
      }
      i += 2;
      continue;
    }
    if (ch === "\n") {
      st.lines.push([]); st.col = 0; i++; continue;
    }
    if (ch === "\r") { st.col = 0; i++; continue; }
    if (ch === "\b") { if (st.col > 0) st.col--; i++; continue; }
    if (ch === "\t") { st.col += 8 - (st.col % 8); i++; continue; }
    // 可打印字符（含 CJK）
    const line = termLine();
    if (st.col >= line.length) line.push({ text: ch, attrs: { ...st.attrs } });
    else line[st.col] = { text: ch, attrs: { ...st.attrs } };
    st.col++;
    i++;
  }
  if (st.lines.length > 2000) st.lines = st.lines.slice(-1000);
}

const ANSI_FG = ["#d7dee6", "#f0564a", "#3fb950", "#d29922", "#5aa2f0", "#c678dd", "#2fbdbd", "#d7dee6",
  "#6e7a88", "#ff7a70", "#66d36a", "#e8b339", "#79b8ff", "#e091f5", "#56d4d4", "#ffffff"];

function applySGR(paramStr) {
  const nums = paramStr.split(";").map((n) => parseInt(n, 10) || 0);
  const a = TERM_STATE.attrs;
  for (const n of nums) {
    if (n === 0) TERM_STATE.attrs = {};
    else if (n === 1) a.bold = true;
    else if (n === 22) { delete a.bold; }
    else if (n >= 30 && n <= 37) a.fg = ANSI_FG[n - 30];
    else if (n >= 40 && n <= 47) a.bg = n;
    else if (n >= 90 && n <= 97) a.fg = ANSI_FG[n - 90 + 8];
  }
}

function termRender() {
  const st = TERM_STATE;
  if (!st.el) return;
  let html = st.lines.map((line) => {
    let out = "", lastAttrs = null;
    for (const cell of line) {
      if (!lastAttrs || cell.attrs.fg !== lastAttrs.fg || cell.attrs.bg !== lastAttrs.bg || !!cell.attrs.bold !== !!lastAttrs.bold) {
        if (lastAttrs) out += "</span>";
        const style = [];
        if (cell.attrs.fg) style.push("color:" + cell.attrs.fg);
        if (cell.attrs.bg) style.push("background:" + termBg(cell.attrs.bg));
        if (cell.attrs.bold) style.push("font-weight:700");
        out += `<span${style.length ? ` style="${style.join(";")}"` : ""}>`;
        lastAttrs = cell.attrs;
      }
      out += esc(cell.text);
    }
    if (lastAttrs) out += "</span>";
    return out || "&nbsp;";
  }).join("\n");
  st.el.innerHTML = html + `\n<span class="caret"></span>`;
  st.el.scrollTop = st.el.scrollHeight;
}

function termBg(n) {
  const colors = { 40: "#000", 41: "#a00", 42: "#0a0", 43: "#a50", 44: "#00a", 45: "#a0a", 46: "#0aa", 47: "#aaa" };
  return colors[n] || "transparent";
}

function openTerm(id, name) {
  $("#term-title").textContent = "终端 · " + (name || id);
  $("#modal-term").classList.remove("hidden");
  TERM_STATE.el = $("#term-body");
  termReset();
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  termWs = new WebSocket(`${proto}//${location.host}/api/ws/terminal/${id}`);
  termWs.binaryType = "arraybuffer";
  let renderPending = false;
  termWs.onmessage = (ev) => {
    if (typeof ev.data === "string") {
      try {
        const j = JSON.parse(ev.data);
        if (j.error) { toast(j.error, false); termWs.close(); }
        return;
      } catch {}
      termWriteChunk(ev.data);
    } else {
      const text = new TextDecoder().decode(ev.data);
      termWriteChunk(text);
    }
    if (!renderPending) {
      renderPending = true;
      requestAnimationFrame(() => { renderPending = false; termRender(); });
    }
  };
  termWs.onclose = () => { $("#term-title").textContent += "（已断开）"; };
  termWs.onerror = () => {};

  // 键盘输入
  const send = (data) => { if (termWs && termWs.readyState === 1) termWs.send(data); };
  $("#term-body").addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "Enter") { e.preventDefault(); send("\r"); }
    else if (e.key === "Backspace") { e.preventDefault(); send("\x7f"); }
    else if (e.key === "Tab") { e.preventDefault(); send("\t"); }
    else if (e.key === "Escape") { closeModals(); }
    else if (e.key.length === 1) { e.preventDefault(); send(e.key); }
    else {
      const map = { ArrowUp: "\x1b[A", ArrowDown: "\x1b[B", ArrowRight: "\x1b[C", ArrowLeft: "\x1b[D",
        Home: "\x1b[H", End: "\x1b[F", PageUp: "\x1b[5~", PageDown: "\x1b[6~", Delete: "\x1b[3~" };
      if (map[e.key]) { e.preventDefault(); send(map[e.key]); }
    }
  });

  // 初始 resize + 跟随窗口
  const doResize = () => {
    const el = $("#term-body");
    const cols = Math.max(40, Math.floor(el.clientWidth / 8));
    const rows = Math.max(10, Math.floor(el.clientHeight / 18));
    if (termWs && termWs.readyState === 1) {
      termWs.send(JSON.stringify({ type: "resize", cols, rows }));
    }
  };
  setTimeout(doResize, 300);
  window.addEventListener("resize", () => setTimeout(doResize, 100));
}

/* ---------- 启动 ---------- */
function enterApp() {
  switchView("dashboard");
  refreshContainers();
}

(async function init() {
  await loadTheme(); // 公开接口：登录页背景图也依赖主题
  try {
    await api("/system/info"); // 已登录则直接进入
    $("#login-view").classList.add("hidden");
    $("#app-view").classList.remove("hidden");
    enterApp();
  } catch {
    showLogin();
  }
})();