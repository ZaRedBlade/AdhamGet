const api = (typeof browser !== "undefined") ? browser : chrome;
const s = document.getElementById("s"), u = document.getElementById("u");
const TEXT = {
  app: "فشل: شغّل البرنامج / Failed: start the app",
  url: "الرابط غير صالح (http أو https فقط) / Invalid link (http or https only)",
  rejected: "البرنامج رفض الطلب / The app rejected the request",
  timeout: "البرنامج لا يرد / The app is not responding",
  unknown: "حدث خطأ / Something went wrong"
};
// Promise form works in Chrome (MV3) and Firefox; callbacks do not work on Firefox's browser.* namespace.
async function call(msg) {
  try { return await api.runtime.sendMessage(msg); } catch (e) { return undefined; }
}
async function activeTab() {
  const forced = new URLSearchParams(location.search).get("tab"); // ?tab=<id> lets the popup be opened in a tab for testing
  if (forced) { try { return await api.tabs.get(Number(forced)); } catch (e) {} }
  try { const t = await api.tabs.query({ active: true, currentWindow: true }); return t && t[0]; } catch (e) { return undefined; }
}
async function init() {
  s.textContent = "…";
  const ok = await call({ type: "ping" });
  s.textContent = ok ? "● متصل بالبرنامج / Connected" : "● البرنامج غير شغال / App not running";
  const t = await activeTab();
  if (t && t.url) u.value = t.url;
}
async function go(url) {
  url = (url || "").trim();
  if (!url) { s.textContent = TEXT.url; return; }
  s.textContent = "…";
  const r = await call({ type: "add", url });
  if (r && r.ok) s.textContent = "تمت الإضافة / Added";
  else s.textContent = TEXT[(r && r.reason) || "app"] || TEXT.unknown;
}
document.getElementById("go").onclick = () => go(u.value);
document.getElementById("pg").onclick = async () => { const t = await activeTab(); go(t && t.url); };
init();

// ---- video on this page ---------------------------------------------------
const vlist = document.getElementById("vlist"), vs = document.getElementById("vs"), vid = document.getElementById("vid");
const VT = {
  app: "شغّل برنامج AdhamGet أولاً / Start the AdhamGet app first",
  rejected: "تعذر قراءة الفيديو / Could not read the video",
  timeout: "البرنامج لا يرد / The app is not responding",
  unknown: "حدث خطأ / Something went wrong"
};
function esc(s) { return String(s).replace(/[&<>"]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c])); }
function fmtB(n) { if (!n) return ""; const u = ["B", "KB", "MB", "GB"]; let i = 0; while (n >= 1024 && i < 3) { n /= 1024; i++; } return n.toFixed(i ? 1 : 0) + " " + u[i]; }
function fmtT(s) { s = Math.round(s || 0); const h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60), x = s % 60; return (h ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(x).padStart(2, "0"); }
function fname(u) { try { const p = new URL(u).pathname.split("/").filter(Boolean).pop() || new URL(u).hostname; return decodeURIComponent(p); } catch (e) { return u; } }

function pageRow(c) {
  const row = document.createElement("div"); row.className = "row";
  row.innerHTML = '<div class="nm" dir="auto">' + esc(c.title || c.pageUrl) + '</div><div class="meta">فيديو الصفحة (بدون إعلانات) / Page video (no ads)</div><button class="find">البحث عن الجودات / Find qualities</button><div class="out"></div>';
  const btn = row.querySelector(".find"), out = row.querySelector(".out");
  btn.onclick = async () => {
    btn.disabled = true; btn.textContent = "… ";
    const r = await call({ type: "probe", url: c.pageUrl, referer: c.pageUrl });
    btn.disabled = false; btn.textContent = "البحث عن الجودات / Find qualities";
    if (!r || !r.ok) {
      out.innerHTML = '<div class="meta" style="color:#ff9b9b">' + esc((r && r.detail) || VT[(r && r.reason) || "unknown"] || VT.unknown) + '</div>'; return;
    }
    showInfo(out, r.info, c.pageUrl); btn.hidden = true;
  };
  return row;
}
function showInfo(out, info, referer) {
  const all = [info].concat(info.others || []);
  let cur = 0;
  function draw() {
    const x = all[cur];
    out.innerHTML = (all.length > 1 ? '<select class="ent">' + all.map((e, i) => '<option value="' + i + '"' + (i === cur ? " selected" : "") + ">" + esc(e.title) + (e.duration ? " (" + fmtT(e.duration) + ")" : "") + (e.maybeAd ? " ⚠" : "") + "</option>").join("") + "</select>" : "") +
      '<div class="meta" dir="auto">' + esc(x.title) + (x.duration ? " · " + fmtT(x.duration) : "") + (info.adsSkipped ? " · تم تجاهل إعلانات / ads ignored: " + info.adsSkipped : "") + (x.maybeAd ? " · قد يكون إعلانًا / may be an ad" : "") + '</div>' +
      '<select class="q">' + x.options.map(o => '<option value="' + esc(o.id) + '" data-size="' + (o.size || 0) + '">' + esc(o.label) + (o.size ? " · " + fmtB(o.size) : "") + "</option>").join("") + "</select>" +
      '<button class="dl">تنزيل / Download</button>';
    const sel = out.querySelector(".ent"); if (sel) sel.onchange = () => { cur = +sel.value; draw(); };
    out.querySelector(".dl").onclick = async e => {
      const b = e.target, o = out.querySelector(".q").selectedOptions[0];
      b.disabled = true;
      const r = await call({ type: "addvideo", url: info.url, referer, format: o.value, title: x.title, size: +o.dataset.size, entry: x.entry || 0 });
      b.disabled = false;
      b.textContent = r && r.ok ? "تمت الإضافة / Added ✓" : ((r && r.detail) || VT[(r && r.reason) || "unknown"] || VT.unknown);
    };
  }
  draw();
}
function directRow(m, pageUrl) {
  const row = document.createElement("div"); row.className = "row";
  const kind = m.kind === "file" ? "ملف / File" : m.kind === "hls" ? "HLS stream" : "DASH stream";
  row.innerHTML = '<div class="nm">' + esc(fname(m.url)) + '</div><div class="meta">' + kind + (m.size ? " · " + fmtB(m.size) : "") + '</div><button>تنزيل / Download</button>';
  row.querySelector("button").onclick = async e => {
    const b = e.target; b.disabled = true;
    const referer = m.referer || pageUrl;
    const r = m.kind === "file" ? await call({ type: "add", url: m.url, referer }) : await call({ type: "addvideo", url: m.url, referer, format: "best", title: fname(m.url).replace(/\.[a-z0-9]+$/i, "") });
    b.disabled = false;
    b.textContent = r && r.ok ? "تمت الإضافة / Added ✓" : ((r && r.detail) || TEXT[(r && r.reason) || "app"] || TEXT.unknown);
  };
  return row;
}
async function initVideo() {
  const t = await activeTab();
  if (!t || t.id === undefined) return;
  const c = await call({ type: "candidates", tabId: t.id });
  if (!c) return;
  const direct = c.direct || [];
  if (!c.page && !direct.length) return;
  vid.hidden = false;
  // A known video site: the page link is the real video. Otherwise show the files we saw first.
  if (c.page && (c.knownSite || !direct.length)) vlist.appendChild(pageRow(c));
  direct.forEach(m => vlist.appendChild(directRow(m, c.pageUrl)));
  if (c.page && !(c.knownSite || !direct.length)) vlist.appendChild(pageRow(c));
  if (c.adsSkipped) vs.textContent = "تم تجاهل " + c.adsSkipped + " فيديو إعلاني / " + c.adsSkipped + " ad video(s) ignored";
}
initVideo();
