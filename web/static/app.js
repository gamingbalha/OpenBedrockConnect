"use strict";

// The page talks to the JSON API under /api. Server data is only ever put
// into the page with textContent, never parsed as HTML.

const $ = (id) => document.getElementById(id);
const HINT_NEWER = "newer than this version";
let csrf = "";
let editing = null; // favourite being edited, or null when adding
let timer = null;
let update = {}; // what the service knows about newer versions

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (method !== "GET") opts.headers["X-CSRF-Token"] = csrf;
  if (body !== undefined) {
    if (typeof body === "string") {
      opts.body = body;
    } else {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
  }
  const res = await fetch(path, opts);
  let data = {};
  try { data = await res.json(); } catch { /* empty body */ }
  if (res.status === 401 && path !== "/api/login") {
    showLogin();
    throw new Error("Please log in.");
  }
  if (!res.ok) throw new Error(data.error || `Request failed (${res.status})`);
  return data;
}

function show(el, on) { el.hidden = !on; }

const num = (n) => n.toLocaleString("en");
const count = (n, word) => `${num(n)} ${word}${n === 1 ? "" : "s"}`;

// setText leaves an unchanged text alone, so a refresh does not undo a text selection.
function setText(el, text) { if (el.textContent !== text) el.textContent = text; }

// message shows an error, or with notice=true a neutral note.
function message(text, notice) {
  const el = $("message");
  el.textContent = text || "";
  el.classList.toggle("bad", !notice);
  show(el, Boolean(text));
}

function showLogin() {
  clearInterval(timer);
  timer = null;
  closeMenu();
  show($("btn-menu"), false);
  show($("app"), false);
  show($("login"), true);
  $("login-password").focus();
}

function closeMenu() { $("menu").hidePopover?.(); }

async function refresh() {
  const s = await api("GET", "/api/state");
  csrf = s.csrf;
  renderUpdate(s.update, s.supportedVersion);
  show($("login"), false);
  show($("app"), true);
  show($("btn-menu"), true);
  render(s.favourites || []);
  if (!timer) timer = setInterval(() => { if (!document.hidden) refresh().catch(() => {}); }, 5000);
}

function renderUpdate(u, minecraft) {
  update = u;
  setText($("version"), `${u.version ? `Version ${u.version}, supports` : "Supports"} Minecraft ${minecraft}`);
  setText($("update-text"), `Version ${u.newer} is out. You have ${u.version}.`);
  show($("update"), Boolean(u.newer));
  setText($("newer"), `A console with a newer Minecraft tried to join. ${u.latest ? "There is no newer version of Open Bedrock Connect yet." : "Update Open Bedrock Connect."}`);
  setText($("btn-ask"), `Update notices: ${u.ask ? "on" : "off"}`);
  show($("btn-ask"), Boolean(u.version)); // without a version of its own the service never asks
}

// render updates the rows in place, so a refresh takes away neither the
// keyboard focus nor a click that is under way.
function render(favs) {
  const list = $("list");
  const old = new Map([...list.children].map((row) => [row.fav.id, row]));
  const rows = favs.map((f) => fill(old.get(f.id) || newRow(), f));
  if (rows.length !== old.size || rows.some((row, i) => row !== list.children[i])) list.replaceChildren(...rows);

  const on = favs.filter((f) => f.running).length;
  setText($("summary"), favs.length ? `${on} of ${favs.length} shown on your consoles` : "");
  show($("empty"), favs.length === 0);
  show($("newer"), favs.some((f) => f.info && (f.info.Hint || "").includes(HINT_NEWER)));
}

function newRow() {
  const row = $("fav-template").content.firstElementChild.cloneNode(true);
  const toggle = row.querySelector(".fav-switch");
  toggle.addEventListener("change", () => act(toggle, `/api/favourites/${row.fav.id}/${toggle.checked ? "start" : "stop"}`));
  row.querySelector(".fav-edit").addEventListener("click", () => openForm(row.fav));
  return row;
}

function fill(row, f) {
  const q = (cls) => row.querySelector(cls);
  if (!row.fav || row.fav.name !== f.name) drawIcon(q(".fav-icon"), f.name);
  row.fav = f;
  row.classList.toggle("off", !f.running && !f.startError);
  setText(q(".fav-name"), f.name);
  setText(q(".fav-target"), `${f.host}:${f.port}`);

  const st = statusOf(f);
  q(".fav-main").className = `fav-main ${st.color}`;
  setText(q(".fav-main"), st.main);
  setText(q(".fav-facts"), st.facts);
  setText(q(".fav-why"), st.why);

  const toggle = q(".fav-switch");
  if (!toggle.disabled) toggle.checked = f.running; // disabled: its click is still being handled
  toggle.setAttribute("aria-label", `Show ${f.name} on consoles`);
  q(".fav-edit").setAttribute("aria-label", `Edit ${f.name}`);
  return row;
}

// statusOf puts a server's state into words: the main line and its color, the
// facts below it, and the reason if something needs attention.
function statusOf(f) {
  const info = f.info;
  if (f.startError) return { main: "Couldn't start", color: "bad", facts: "", why: f.startError };
  if (!info) return { main: "", color: "", facts: "Not shown on consoles", why: "" };

  let main = "Checking if consoles can join", color = "", problem = "";
  if (info.ConsoleProblem) {
    [main, color, problem] = ["Consoles can't join", "bad", `${info.ConsoleProblem} PCs may still get in.`];
  } else if (info.ConsoleChecked) {
    [main, color] = ["Consoles can join", "ok"];
  }

  let first = "";
  if (info.Online) first = `${num(info.Players)} of ${num(info.MaxPlayers)} players\n`;
  else if (info.LastError) first = "Not answering\n"; // empty until the first status request is back
  const version = info.Online && info.ServerVersion ? `Version ${info.ServerVersion}, ` : "";
  return { main, color, facts: `${first}${version}${count(info.Transfers, "console")} sent`, why: [info.Hint, problem].filter(Boolean).join(" ") };
}

// drawIcon draws mirrored blocks whose shape and color come only from the name.
// Only blue to pink: green, red and yellow mean a status on this page.
function drawIcon(svg, name) {
  let h = 2166136261;
  for (const c of name) h = Math.imul(h ^ c.codePointAt(0), 16777619);
  const next = () => { h ^= h << 13; h ^= h >>> 17; h ^= h << 5; return (h >>> 0) / 2 ** 32; };
  const hue = 180 + next() * 160;
  const blocks = [];
  for (let y = 0; y < 6; y++) {
    for (let x = 0; x < 3; x++) {
      const r = next();
      const light = r < 0.3 ? 30 : r < 0.62 ? 46 : r < 0.85 ? 58 : 74;
      for (const cx of [x, 5 - x]) {
        const block = document.createElementNS("http://www.w3.org/2000/svg", "rect");
        // A little wider than 1, so no gaps show between them.
        for (const [k, v] of Object.entries({ x: cx, y, width: 1.02, height: 1.02, fill: `hsl(${hue} 48% ${light}%)` })) block.setAttribute(k, v);
        blocks.push(block);
      }
    }
  }
  svg.replaceChildren(...blocks);
}

// act sends one click to the server and blocks the control until that is done.
async function act(control, path) {
  const focused = document.activeElement === control;
  control.disabled = true;
  try {
    await api("POST", path);
    message("");
  } catch (e) {
    message(e.message);
  }
  control.disabled = false;
  if (focused && document.activeElement === document.body) control.focus(); // disabling took the focus away
  refresh().catch(() => {});
}

function openForm(f) {
  editing = f || null;
  $("fav-dialog-title").textContent = f ? "Edit server" : "Add server";
  $("fav-name").value = f ? f.name : "";
  $("fav-host").value = f ? f.host : "";
  $("fav-port").value = f ? f.port : 19132;
  show($("fav-delete"), Boolean(f));
  show($("fav-error"), false);
  $("fav-dialog").showModal();
}

// sendForm closes the window if the request worked, and shows the error in it if not.
async function sendForm(method, path, body) {
  $("fav-save").disabled = $("fav-delete").disabled = true;
  try {
    await api(method, path, body);
    $("fav-dialog").close();
    message("");
  } catch (e) {
    $("fav-error").textContent = e.message;
    show($("fav-error"), true);
  }
  $("fav-save").disabled = $("fav-delete").disabled = false;
  refresh().catch(() => {});
}

function saveForm(ev) {
  ev.preventDefault();
  const body = { name: $("fav-name").value, host: $("fav-host").value, port: Number($("fav-port").value) };
  if (editing) sendForm("PUT", `/api/favourites/${editing.id}`, body);
  else sendForm("POST", "/api/favourites", body);
}

function deleteFav() {
  if (confirm(`Delete "${editing.name}"? Its LAN world disappears from all consoles.`)) sendForm("DELETE", `/api/favourites/${editing.id}`);
}

async function login(ev) {
  ev.preventDefault();
  try {
    const r = await api("POST", "/api/login", { password: $("login-password").value });
    csrf = r.csrf;
    $("login-password").value = "";
    message("");
    await refresh();
  } catch (e) {
    message(e.message);
  }
}

async function changePassword(ev) {
  ev.preventDefault();
  try {
    await api("POST", "/api/password", { current: $("pw-current").value, new: $("pw-new").value });
    $("pw-dialog").close();
    $("pw-form").reset();
    // The server ended every session, this one too.
    showLogin();
    message("Password changed. Log in with the new password.", true);
  } catch (e) {
    $("pw-error").textContent = e.message;
    show($("pw-error"), true);
  }
}

async function importFile() {
  const file = $("import-file").files[0];
  if (!file) return;
  try {
    const r = await api("POST", "/api/import", await file.text());
    message(`Imported. You now have ${count(r.count, "server")}.`, true);
  } catch (e) {
    message(e.message);
  }
  $("import-file").value = "";
  refresh().catch(() => {});
}

async function switchNotices() {
  const ask = !update.ask; // a refresh may change update meanwhile
  try {
    await api("PUT", "/api/update", { ask });
    message(`Update notices are ${ask ? "on" : "off"}.`, true);
  } catch (e) {
    message(e.message);
  }
  refresh().catch(() => {});
}

function openUpdate() {
  $("update-dialog-title").textContent = `Update to ${update.newer}`;
  $("update-copy").textContent = "Copy";
  $("update-dialog").showModal();
}

async function copyCommand() {
  getSelection().selectAllChildren($("update-command")); // if the browser refuses, it can still be copied by hand
  try {
    await navigator.clipboard.writeText($("update-command").textContent);
    $("update-copy").textContent = "Copied";
  } catch {
    $("update-copy").textContent = "Copy it by hand";
  }
}

document.addEventListener("DOMContentLoaded", () => {
  $("login-form").addEventListener("submit", login);
  for (const b of document.querySelectorAll("[data-all]")) b.addEventListener("click", () => act(b, `/api/${b.dataset.all}`));
  $("btn-add").addEventListener("click", () => openForm(null));
  $("fav-form").addEventListener("submit", saveForm);
  $("fav-cancel").addEventListener("click", () => $("fav-dialog").close());
  $("fav-delete").addEventListener("click", deleteFav);
  $("menu").addEventListener("click", (ev) => { if (ev.target !== $("menu")) closeMenu(); });
  $("btn-import").addEventListener("click", () => $("import-file").click());
  $("import-file").addEventListener("change", importFile);
  $("btn-ask").addEventListener("click", switchNotices);
  $("btn-update").addEventListener("click", openUpdate);
  $("update-copy").addEventListener("click", copyCommand);
  $("update-close").addEventListener("click", () => $("update-dialog").close());
  $("btn-password").addEventListener("click", () => {
    show($("pw-error"), false);
    $("pw-dialog").showModal();
  });
  $("pw-form").addEventListener("submit", changePassword);
  $("pw-cancel").addEventListener("click", () => $("pw-dialog").close());
  $("btn-logout").addEventListener("click", async () => {
    try { await api("POST", "/api/logout"); } catch { /* already logged out */ }
    showLogin();
  });
  refresh().catch(() => showLogin());
});
