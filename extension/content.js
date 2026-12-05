// AdhamGet content script: reports the real <video> players on a page to the extension.
// Players inside ad containers, and sources that point at ad servers, are marked as ads and never offered.
(() => {
  const api = (typeof browser !== "undefined") ? browser : chrome;
  if (window.__agContent) return;
  window.__agContent = true;

  function classOf(e) {
    const c = e.className;
    return (c && c.baseVal !== undefined ? c.baseVal : String(c || "")) + " " + (e.id || "");
  }
  // True when the player (or a wrapper up to 10 levels above) is an ad player.
  function inAdPlayer(v) {
    let e = v, i = 0;
    while (e && e.nodeType === 1 && i < 10) {
      if (AG_AD_CLASS.test(classOf(e))) return true;
      if (e.getAttribute && /(^|[\s_-])ad(s|vert)?([\s_-]|$)/i.test(e.getAttribute("data-ad") || e.getAttribute("data-role") || e.getAttribute("aria-label") || "")) return true;
      e = e.parentElement; i++;
    }
    return false;
  }
  function scan() {
    const list = [];
    document.querySelectorAll("video").forEach(v => {
      const srcs = [v.currentSrc, v.src].concat([...v.querySelectorAll("source")].map(s => s.src)).filter(Boolean);
      const src = srcs.find(s => /^https?:/i.test(s)) || "";
      const r = v.getBoundingClientRect();
      list.push({
        src, blob: srcs.some(s => s.startsWith("blob:")),
        duration: isFinite(v.duration) ? v.duration : 0,
        area: Math.round(r.width * r.height),
        ad: inAdPlayer(v) || srcs.some(s => agIsAdUrl(s)),
        title: v.getAttribute("title") || v.getAttribute("aria-label") || ""
      });
    });
    return list;
  }
  let timer = null;
  function report() {
    if (timer) return; // at most one report per 400 ms
    timer = setTimeout(() => {
      timer = null;
      try {
        const p = api.runtime.sendMessage({ type: "videos", top: window === window.top, frameUrl: location.href, list: scan() });
        if (p && p.catch) p.catch(() => {});
      } catch (e) {}
    }, 400);
  }
  ["loadedmetadata", "durationchange", "emptied", "play"].forEach(ev => document.addEventListener(ev, e => { if (e.target && e.target.tagName === "VIDEO") report(); }, true));
  new MutationObserver(report).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["src", "class"] });
  report();
})();
