// Ad rules shared by the background page and the content script (mirrors app/video.go isAdURL).
const AG_AD_HOSTS = ["doubleclick.net", "googlesyndication.com", "googleadservices.com", "imasdk.googleapis.com", "2mdn.net", "adnxs.com",
  "moatads.com", "spotxchange.com", "spotx.tv", "springserve.com", "adsrvr.org", "smartadserver.com", "fwmrm.net", "innovid.com", "teads.tv",
  "pubmatic.com", "rubiconproject.com", "openx.net", "serving-sys.com", "adform.net", "videoplaza.tv", "advertising.com", "adition.com",
  "criteo.com", "taboola.com", "outbrain.com", "yieldmo.com", "tremorhub.com", "bidswitch.net", "connatix.com", "primis.tech", "vidazoo.com",
  "jwpltx.com", "adcolony.com", "unityads.unity3d.com", "applovin.com", "vungle.com", "mgid.com"];
const AG_AD_PATH = /(^|[\/_.\-~])(ads?|adv|advert|adverts|advertisement|adserver|preroll|pre-roll|midroll|mid-roll|postroll|vast|vmap|sponsor|sponsored|commercial)([\/_.\-~]|$)|\/pagead\/|\/ima3|\/instream\/ad/i;
const AG_AD_QUERY = /[?&](ad_?type|ad_?format|adformat|ad_?unit|ad_?id|adid|adtagurl|advertising_?id|vast|vpaid|oad|ad_?break|ad_?position|ad_?cue)=|[?&]ctier=A\b|[?&]adsid=/i;
// Class or id words that mark an ad player wrapper (YouTube, IMA, JW Player, Video.js, Plyr and similar).
const AG_AD_CLASS = /(^|[\s_-])(ad|ads|advert|advertisement|ad-showing|ad-interrupting|ima-ad-container|video-ads|adcontainer|preroll|midroll|postroll|vast|jw-flag-ads|jw-flag-ads-vpaid|vjs-ad-playing|vjs-ad-loading|plyr--ad|sponsored)([\s_-]|$)|(^|[\s_-])ad[A-Z]\w*/;

function agIsAdUrl(raw) {
  let u;
  try { u = new URL(raw); } catch (e) { return false; }
  const host = u.hostname.toLowerCase();
  for (const h of AG_AD_HOSTS) if (host === h || host.endsWith("." + h)) return true;
  if (/^(ads?|adserver)\./.test(host)) return true;
  if (AG_AD_PATH.test(u.pathname)) return true;
  return AG_AD_QUERY.test(u.search || "");
}
if (typeof module !== "undefined") module.exports = { agIsAdUrl, AG_AD_CLASS };
