// AdhamGet browser extension: sends links to the AdhamGet app on this computer (127.0.0.1:6412).
if (typeof importScripts === "function") { try { importScripts("adrules.js"); } catch (e) {} }
const api = (typeof browser !== "undefined") ? browser : chrome;
const BASE = "http://127.0.0.1:6412";
const TIMEOUT_MS = 5000;

// Result: { ok: true } or { ok: false, reason: "app" | "url" | "rejected" | "timeout" | "unknown", detail }
const MESSAGES = {
  added: "تمت إضافة التنزيل / Download added",
  app: "شغّل برنامج AdhamGet أولاً / Start the AdhamGet app first",
  url: "هذا الرابط لا يمكن تنزيله (يجب أن يبدأ بـ http أو https) / This link can't be downloaded (needs http or https)",
  rejected: "البرنامج رفض الطلب / The app rejected the request",
  timeout: "البرنامج لا يرد، جرّب مرة أخرى / The app is not responding, try again",
  unknown: "حدث خطأ غير متوقع / Unexpected error"
};

function cleanUrl(u) {
  if (typeof u !== "string") return "";
  u = u.trim();
  return /^https?:\/\/\S+$/i.test(u) ? u : "";
}

async function request(path, init) {
  const ctl = new AbortController();
  const t = setTimeout(() => ctl.abort(), TIMEOUT_MS);
  try {
    return await fetch(BASE + path, Object.assign({ signal: ctl.signal, cache: "no-store" }, init));
  } finally {
    clearTimeout(t);
  }
}

async function post(url, referer) {
  return request("/api/add", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-AdhamGet": "1" },
    body: JSON.stringify({ url, referer: cleanUrl(referer), show: true })
  });
}

async function send(rawUrl, referer) {
  const url = cleanUrl(rawUrl);
  if (!url) return { ok: false, reason: "url" };
  let lastErr;
  // One retry: the app may be mid start-up or briefly busy.
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      const r = await post(url, referer);
      if (r.ok) return { ok: true };
      const detail = (await r.text().catch(() => "")).trim();
      if (r.status >= 500) { lastErr = { ok: false, reason: "rejected", detail }; }
      else return { ok: false, reason: r.status === 400 ? "url" : "rejected", detail };
    } catch (e) {
      lastErr = { ok: false, reason: e && e.name === "AbortError" ? "timeout" : "app", detail: String(e && e.message || e) };
    }
    await new Promise(res => setTimeout(res, 600));
  }
  return lastErr || { ok: false, reason: "unknown" };
}

async function ping() {
  try {
    const r = await request("/api/ping");
    if (!r.ok) return false;
    const j = await r.json();
    return !!(j && j.app);
  } catch (e) { return false; }
}

function note(message) {
  try {
    const p = api.notifications.create({ type: "basic", iconUrl: "icon128.png", title: "AdhamGet", message });
    if (p && p.catch) p.catch(() => {});
  } catch (e) {}
}
async function sendAndNotify(url, referer) {
  const res = await send(url, referer);
  note(res.ok ? MESSAGES.added : (MESSAGES[res.reason] || MESSAGES.unknown) + (res.detail && res.reason === "rejected" ? "\n" + res.detail.slice(0, 120) : ""));
  return res;
}

function createMenu(props) {
  try { api.contextMenus.create(props, () => { void (api.runtime.lastError); }); } catch (e) {}
}
function setup() {
  const done = () => {
    void (api.runtime.lastError);
    createMenu({ id: "ag-link", title: "التنزيل بواسطة AdhamGet / Download with AdhamGet", contexts: ["link"] });
    createMenu({ id: "ag-media", title: "التنزيل بواسطة AdhamGet / Download with AdhamGet", contexts: ["video", "audio", "image"] });
    createMenu({ id: "ag-page", title: "تنزيل هذه الصفحة بواسطة AdhamGet / Download page with AdhamGet", contexts: ["page"] });
  };
  try { api.contextMenus.removeAll(done); } catch (e) { done(); }
}
api.runtime.onInstalled.addListener(setup);
if (api.runtime.onStartup) api.runtime.onStartup.addListener(setup);
api.contextMenus.onClicked.addListener((info, tab) => {
  const url = info.linkUrl || info.srcUrl || info.pageUrl;
  sendAndNotify(url, tab && tab.url).catch(() => note(MESSAGES.unknown));
});
// ---- video detection -----------------------------------------------------
// Per tab we keep: direct media files seen on the network (mp4, webm, m3u8, mpd) and the players
// the content script found. Ad creatives are filtered out before anything reaches the popup.
const tabs = new Map(); // tabId -> { media: Map(url -> item), players: [], pageUrl, title }
// The Chrome service worker can be stopped at any time, so tab state is mirrored to session storage.
const store = api.storage && api.storage.session;
const ready = (async () => {
  try {
    const all = await store.get(null);
    for (const [k, v] of Object.entries(all || {})) {
      if (!k.startsWith("tab:")) continue;
      const id = Number(k.slice(4));
      if (!tabs.has(id)) tabs.set(id, { media: new Map(v.media || []), players: v.players || [], frames: v.frames || {}, pageUrl: v.pageUrl || "" });
    }
  } catch (e) {}
})();
function persist(id) {
  try {
    const st = tabs.get(id);
    if (st && store) { const p = store.set({ ["tab:" + id]: { media: [...st.media], players: st.players, frames: st.frames || {}, pageUrl: st.pageUrl || "" } }); if (p && p.catch) p.catch(() => {}); }
  } catch (e) {}
}
function tabState(id) {
  if (!tabs.has(id)) tabs.set(id, { media: new Map(), players: [] });
  return tabs.get(id);
}
const MEDIA_EXT = /\.(mp4|m4v|webm|mov|mkv|flv|m3u8|mpd)(\?|#|$)/i;
const MEDIA_CT = /^(video\/|application\/(vnd\.apple\.mpegurl|x-mpegurl|dash\+xml)|audio\/mpegurl|audio\/x-mpegurl)/i;
const SEGMENT = /\.(ts|m4s|aac|cmfv|cmfa)(\?|#|$)/i;
// Sites where the page link itself is the right thing to hand to the app (yt-dlp reads the real player data).
const PAGE_SITES = /^https?:\/\/([a-z0-9-]+\.)*(youtube\.com\/(watch|shorts|live|embed)|youtu\.be\/|vimeo\.com\/\d|dailymotion\.com\/video|facebook\.com\/(watch|[^/]+\/videos|reel)|fb\.watch\/|twitter\.com\/[^/]+\/status|x\.com\/[^/]+\/status|tiktok\.com\/@|instagram\.com\/(reel|p|tv)\/|twitch\.tv\/videos|reddit\.com\/r\/[^/]+\/comments|streamable\.com\/|soundcloud\.com\/)/i;
const YT_HOSTS = /(^|\.)googlevideo\.com$/i;

function kindOf(url, ct) {
  if (/\.m3u8(\?|#|$)/i.test(url) || /mpegurl/i.test(ct || "")) return "hls";
  if (/\.mpd(\?|#|$)/i.test(url) || /dash\+xml/i.test(ct || "")) return "dash";
  return "file";
}
function header(h, name) {
  const x = (h || []).find(i => i.name.toLowerCase() === name);
  return x ? x.value : "";
}
function onMedia(d) {
  try {
    if (d.tabId < 0 || (d.statusCode !== 200 && d.statusCode !== 206)) return;
    const url = d.url;
    if (!/^https?:/i.test(url) || SEGMENT.test(url.split("?")[0])) return;
    let host = ""; try { host = new URL(url).hostname; } catch (e) { return; }
    if (YT_HOSTS.test(host)) return;      // YouTube streams: use the page link instead
    if (agIsAdUrl(url)) return;           // ad creative: never offered
    const ct = header(d.responseHeaders, "content-type");
    if (!(MEDIA_CT.test(ct) || MEDIA_EXT.test(url.split("?")[0]))) return;
    const kind = kindOf(url, ct);
    let size = parseInt(header(d.responseHeaders, "content-length"), 10) || 0;
    const cr = header(d.responseHeaders, "content-range").match(/\/(\d+)$/);
    if (cr) size = parseInt(cr[1], 10);
    if (kind === "file" && size && size < 200 * 1024) return; // tiny pieces and previews
    const st = tabState(d.tabId);
    const key = url.split("#")[0];
    if (!st.media.has(key)) st.media.set(key, { url: key, kind, size, ct, at: Date.now(), referer: d.documentUrl || d.originUrl || "" });
    else if (size) st.media.get(key).size = size;
    persist(d.tabId);
    refreshBadge(d.tabId);
  } catch (e) {}
}
try {
  api.webRequest.onResponseStarted.addListener(onMedia, { urls: ["<all_urls>"], types: ["media", "xmlhttprequest", "other", "object"] }, ["responseHeaders"]);
} catch (e) {}

function realPlayers(st) {
  const ps = (st.players || []).filter(p => !p.ad);
  const longest = Math.max(0, ...ps.map(p => p.duration || 0));
  // A clip of 30 s or less next to a much longer player is treated as an ad.
  return ps.filter(p => !(ps.length > 1 && p.duration > 0 && p.duration <= 30 && longest >= 3 * p.duration));
}
// What the popup shows for a tab: real player sources, network media, and the page link route.
async function candidatesFor(tabId) {
  await ready;
  let tab = null;
  try { tab = await api.tabs.get(tabId); } catch (e) {}
  const st = tabState(tabId);
  const pageUrl = (tab && tab.url) || st.pageUrl || "";
  const title = (tab && tab.title) || "";
  const players = realPlayers(st);
  const out = { pageUrl, title, direct: [], page: false, adsSkipped: (st.players || []).filter(p => p.ad).length };
  // A file the page plays inside an ad player is an ad, even if its address looks harmless.
  const adSrcs = new Set((st.players || []).filter(p => p.ad && p.src).map(p => p.src.split("#")[0]));
  const seen = new Set();
  for (const m of st.media.values()) { if (adSrcs.has(m.url)) continue; out.direct.push(m); seen.add(m.url); }
  for (const p of players) {
    if (p.src && !seen.has(p.src) && !agIsAdUrl(p.src)) { out.direct.push({ url: p.src, kind: kindOf(p.src), size: 0, ct: "", referer: pageUrl, fromPlayer: true }); seen.add(p.src); }
  }
  out.page = /^https?:/i.test(pageUrl) && !agIsAdUrl(pageUrl) && (PAGE_SITES.test(pageUrl) || players.length > 0 || out.direct.length > 0);
  out.knownSite = PAGE_SITES.test(pageUrl);
  return out;
}
async function refreshBadge(tabId) {
  try {
    const c = await candidatesFor(tabId);
    const n = c.direct.length + (c.page && !c.direct.length ? 1 : 0);
    const text = n ? String(n) : "";
    if (api.action && api.action.setBadgeText) {
      const p = api.action.setBadgeText({ tabId, text });
      if (p && p.catch) p.catch(() => {});
      if (n && api.action.setBadgeBackgroundColor) { const q = api.action.setBadgeBackgroundColor({ tabId, color: "#2f9bff" }); if (q && q.catch) q.catch(() => {}); }
    }
  } catch (e) {}
}
try {
  api.tabs.onUpdated.addListener((tabId, info) => {
    if (!info.url) return;
    const st = tabs.get(tabId);
    if (!st || st.pageUrl !== info.url) tabs.set(tabId, { media: new Map(), players: [], pageUrl: info.url });
    persist(tabId);
    refreshBadge(tabId);
  });
  api.tabs.onRemoved.addListener(id => { tabs.delete(id); try { store && store.remove("tab:" + id); } catch (e) {} });
} catch (e) {}

async function probe(url, referer) {
  const ctl = new AbortController();
  const t = setTimeout(() => ctl.abort(), 100000);
  try {
    const r = await fetch(BASE + "/api/video/probe", { method: "POST", signal: ctl.signal, headers: { "Content-Type": "application/json", "X-AdhamGet": "1" }, body: JSON.stringify({ url, referer: cleanUrl(referer) }) });
    if (!r.ok) return { ok: false, reason: "rejected", detail: (await r.text().catch(() => "")).trim() };
    return { ok: true, info: await r.json() };
  } catch (e) {
    return { ok: false, reason: e && e.name === "AbortError" ? "timeout" : "app", detail: String(e && e.message || e) };
  } finally { clearTimeout(t); }
}
async function addVideo(msg) {
  try {
    const r = await request("/api/video/add", { method: "POST", headers: { "Content-Type": "application/json", "X-AdhamGet": "1" },
      body: JSON.stringify({ url: cleanUrl(msg.url), referer: cleanUrl(msg.referer), format: msg.format || "best", title: msg.title || "", size: msg.size || 0, entry: msg.entry || 0, show: true }) });
    if (r.ok) return { ok: true };
    return { ok: false, reason: r.status === 400 ? "url" : "rejected", detail: (await r.text().catch(() => "")).trim() };
  } catch (e) { return { ok: false, reason: e && e.name === "AbortError" ? "timeout" : "app", detail: String(e && e.message || e) }; }
}

// Messages from the popup and the content script. Answer with a result object; never leave the port open without a reply.
api.runtime.onMessage.addListener((msg, sender, reply) => {
  if (msg && msg.type === "videos") {
    if (sender && sender.tab && sender.tab.id >= 0) {
      const st = tabState(sender.tab.id);
      st.frames = st.frames || {};
      st.frames[sender.frameId || 0] = (msg.list || []).slice(0, 30);
      st.players = [].concat(...Object.values(st.frames));
      persist(sender.tab.id);
      refreshBadge(sender.tab.id);
    }
    return false;
  }
  if (msg && msg.type === "candidates") {
    ready.then(() => candidatesFor(msg.tabId)).then(reply, () => reply({ pageUrl: "", direct: [], page: false }));
    return true;
  }
  if (msg && msg.type === "probe") {
    probe(msg.url, msg.referer).then(reply, () => reply({ ok: false, reason: "unknown" }));
    return true;
  }
  if (msg && msg.type === "addvideo") {
    addVideo(msg).then(reply, () => reply({ ok: false, reason: "unknown" }));
    return true;
  }
  if (msg && msg.type === "add") {
    send(msg.url, msg.referer).then(reply, () => reply({ ok: false, reason: "unknown" }));
    return true;
  }
  if (msg && msg.type === "ping") {
    ping().then(reply, () => reply(false));
    return true;
  }
});
