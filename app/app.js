const T = {
 ar:{owner:"من تطوير أدهم الزرقاني",add:"إضافة تنزيل",pauseAll:"إيقاف الكل",resumeAll:"استئناف الكل",clearDone:"مسح المكتمل",settings:"الإعدادات",
  name:"الاسم",size:"الحجم",progress:"التقدم",speed:"السرعة",eta:"المتبقي",status:"الحالة",empty:"لا توجد تنزيلات. اضغط «إضافة تنزيل» أو استخدم إضافة المتصفح.",
  addHelp:"ألصق رابطًا أو أكثر (رابط في كل سطر).",conns:"عدد الاتصالات",start:"ابدأ",cancel:"إلغاء",folder:"مجلد الحفظ",maxc:"تنزيلات متزامنة",save:"حفظ",
  queued:"في الطابور",downloading:"جارٍ التنزيل",paused:"متوقف",done:"مكتمل",error:"خطأ",pause:"إيقاف",resume:"استئناف",remove:"إزالة",folderBtn:"المجلد",open:"فتح",
  vFind:"البحث عن فيديو",vGo:"تنزيل الفيديو",vQuality:"الجودة",vOther:"فيديو آخر في الصفحة",vWait:"جارٍ قراءة الصفحة…",vMaybeAd:"هذا الفيديو قصير وقد يكون إعلانًا",vAds:"تم تجاهل إعلانات: ",vNoFF:"بدون ffmpeg الجودات المتاحة محدودة بالملفات الجاهزة",
  cookies:"كوكيز المتصفح (لمواقع تطلب تسجيل الدخول)",cookiesNone:"بدون",
  retry:"إعادة",win:"نافذة التنزيل",popup:"افتح نافذة منفصلة لكل تنزيل",
  edit:"تعديل الرابط",editHelp:"الصق الرابط الجديد. التنزيل يكمل من حيث وقف لو الملف هو نفسه.",
  unknown:"غير معروف",problem:"مشكلة؟ راسلني:",foot:"تنزيلات: ",speedTotal:"السرعة الكلية: ",noRange:"(اتصال واحد، الموقع لا يدعم الاستئناف)",del:"حذف مع الملف",confirmDel:"حذف الملف من الجهاز أيضًا؟"},
 en:{owner:"by Adham Elzorkani",add:"Add download",pauseAll:"Pause all",resumeAll:"Resume all",clearDone:"Clear finished",settings:"Settings",
  name:"Name",size:"Size",progress:"Progress",speed:"Speed",eta:"Time left",status:"Status",empty:"No downloads yet. Click “Add download” or use the browser extension.",
  addHelp:"Paste one or more links (one per line).",conns:"Connections",start:"Start",cancel:"Cancel",folder:"Save folder",maxc:"Simultaneous downloads",save:"Save",
  queued:"Queued",downloading:"Downloading",paused:"Paused",done:"Done",error:"Error",pause:"Pause",resume:"Resume",remove:"Remove",folderBtn:"Folder",open:"Open",
  vFind:"Find video",vGo:"Download video",vQuality:"Quality",vOther:"Another video on the page",vWait:"Reading the page…",vMaybeAd:"This clip is short and may be an ad",vAds:"Ads ignored: ",vNoFF:"Without ffmpeg only ready-made file qualities are offered",
  cookies:"Browser cookies (for sites that ask you to log in)",cookiesNone:"None",
  retry:"Retry",win:"Download window",popup:"Open a separate window for each download",
  edit:"Edit link",editHelp:"Paste the new link. The download continues where it stopped if it is the same file.",
  unknown:"Unknown",problem:"Problem? Email:",foot:"Downloads: ",speedTotal:"Total speed: ",noRange:"(single connection, server can't resume)",del:"Delete with file",confirmDel:"Also delete the file from disk?"}
};
let editId=null;
let lang = localStorage.getItem("lang") || "ar", cfg = null;
const $ = s => document.querySelector(s);
const t = k => T[lang][k] || k;
function post(path, body){return fetch(path,{method:"POST",headers:{"Content-Type":"application/json","X-AdhamGet":"1"},body:JSON.stringify(body)}).then(r=>{if(!r.ok)return r.text().then(x=>{throw new Error(x)});return r.json()});}
function fmtB(n){if(n<0)return t("unknown");const u=["B","KB","MB","GB","TB"];let i=0;while(n>=1024&&i<4){n/=1024;i++}return n.toFixed(i?1:0)+" "+u[i]}
function fmtT(s){if(s<0)return "-";const h=Math.floor(s/3600),m=Math.floor(s%3600/60),x=s%60;return (h?h+"h ":"")+(m?m+"m ":"")+x+"s"}
function esc(s){return String(s).replace(/[&<>"]/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"}[c]))}
function applyLang(){
  document.documentElement.lang=lang;document.documentElement.dir=lang==="ar"?"rtl":"ltr";
  document.querySelectorAll("[data-i]").forEach(e=>e.textContent=t(e.dataset.i));
  $("#bLang").textContent=lang==="ar"?"EN":"عربي";
  $("#empty").textContent=t("empty");
}
function render(d){
  cfg=d.settings;
  const rows=$("#rows");let html="",tot=0;
  d.items.slice().reverse().forEach(v=>{
    tot+=v.Speed;
    const pct=v.Size>0?v.Progress.toFixed(1):(v.State==="done"?100:0);
    let acts="";
    if(v.State==="downloading"||v.State==="queued")acts+=`<button data-a="pause" data-id="${v.ID}">${t("pause")}</button>`;
    if(v.State==="paused")acts+=`<button data-a="resume" data-id="${v.ID}">${t("resume")}</button>`;
    if(v.State==="error")acts+=`<button data-a="resume" data-id="${v.ID}">${t("retry")}</button>`;
    if(v.State==="done")acts+=`<button data-a="open" data-id="${v.ID}">${t("open")}</button>`;
    if(v.State!=="done")acts+=`<button data-a="edit" data-id="${v.ID}" data-url="${esc(v.URL)}">${t("edit")}</button>`;
    if(v.State!=="done")acts+=`<button data-a="window" data-id="${v.ID}">${t("win")}</button>`;
    acts+=`<button data-a="folder" data-id="${v.ID}">${t("folderBtn")}</button><button data-a="remove" data-id="${v.ID}">${t("remove")}</button><button data-a="delete" data-id="${v.ID}">${t("del")}</button>`;
    const note=(v.State==="downloading"&&!v.Ranges)?" "+t("noRange"):"";
    html+=`<tr class="${v.State}"><td class="name" title="${esc(v.URL)}">${esc(v.Name||v.URL)}</td>
      <td class="num">${v.State==="done"||v.Size>0?fmtB(v.Size):t("unknown")}</td>
      <td><div class="bar"><i style="width:${pct}%"></i></div><small class="num">${fmtB(v.Received)} · ${pct}%</small></td>
      <td class="num">${v.State==="downloading"?fmtB(v.Speed)+"/s":"-"}</td>
      <td class="num">${v.State==="downloading"?fmtT(v.ETA):"-"}</td>
      <td class="st-${v.State}">${t(v.State)}${v.Err?" — "+esc(v.Err):""}${v.Note?" — "+esc(v.Note):""}${note}</td>
      <td class="act">${acts}</td></tr>`;
  });
  rows.innerHTML=html;
  $("#empty").style.display=d.items.length?"none":"block";
  $("#foot").textContent=t("foot")+d.items.length+"   |   "+t("speedTotal")+"\u2066"+fmtB(tot)+"/s\u2069   |   AdhamGet \u2066"+d.version+"\u2069";
}
async function poll(){try{const r=await fetch("/api/list");render(await r.json())}catch(e){}setTimeout(poll,800)}
$("#rows").addEventListener("click",e=>{
  const b=e.target.closest("button");if(!b)return;
  if(b.dataset.a==="edit"){editId=b.dataset.id;$("#eUrl").value=b.dataset.url;$("#dEdit").showModal();return}
  if(b.dataset.a==="delete"&&!confirm(t("confirmDel")))return;
  post("/api/action",{id:b.dataset.id,action:b.dataset.a});
});
$("#bPauseAll").onclick=()=>post("/api/action",{action:"pauseall"});
$("#bResumeAll").onclick=()=>post("/api/action",{action:"resumeall"});
$("#bClear").onclick=()=>post("/api/action",{action:"clear"});
$("#bLang").onclick=()=>{lang=lang==="ar"?"en":"ar";localStorage.setItem("lang",lang);applyLang();post("/api/settings",{lang})};
$("#bAdd").onclick=()=>{$("#addConns").value=cfg?cfg.connections:8;$("#urls").value="";$("#dAdd").showModal();navigator.clipboard&&navigator.clipboard.readText().then(x=>{if(/^https?:\/\//.test(x.trim()))$("#urls").value=x.trim()}).catch(()=>{})};
$("#addGo").onclick=()=>{const urls=$("#urls").value.split(/\s+/).filter(Boolean);if(urls.length)post("/api/add",{urls,conns:+$("#addConns").value}).catch(e=>alert(e.message))};
$("#bSet").onclick=()=>{$("#sPopup").checked=cfg.popup!=="off";$("#sCookies").value=cfg.cookiesBrowser||"none";$("#sDir").value=cfg.dir;$("#sConns").value=cfg.connections;$("#sMax").value=cfg.maxConcurrent;$("#dSet").showModal()};
$("#setGo").onclick=()=>post("/api/settings",{dir:$("#sDir").value,connections:+$("#sConns").value,maxConcurrent:+$("#sMax").value,popup:$("#sPopup").checked?"on":"off",cookiesBrowser:$("#sCookies").value});
fetch("/api/settings").then(r=>r.json()).then(s=>{if(!localStorage.getItem("lang"))lang=s.lang||"ar";applyLang();poll()});
$("#editGo").onclick=()=>{post("/api/action",{id:editId,action:"seturl",url:$("#eUrl").value.trim()}).catch(e=>alert(e.message))};

// ---- video from a page link (YouTube and other sites; ads are never offered) ----
let vInfo=null;
function vShow(info){
  vInfo=info;$("#vBox").hidden=false;$("#vGo").hidden=false;$("#addGo").hidden=true;
  $("#vTitle").textContent=info.title+(info.duration?"  ("+fmtT(Math.round(info.duration))+")":"");
  const q=$("#vQ");q.innerHTML=info.options.map(o=>`<option value="${esc(o.id)}" data-size="${o.size||0}">${esc(o.label)}${o.size?" · "+fmtB(o.size):""}</option>`).join("");
  const all=[info].concat(info.others||[]);
  $("#vOthersL").hidden=all.length<2;
  $("#vOthers").innerHTML=all.map((x,i)=>`<option value="${i}">${esc(x.title)}${x.duration?" ("+fmtT(Math.round(x.duration))+")":""}</option>`).join("");
  $("#vOthers")._all=all;
  let note=info.adsSkipped?t("vAds")+info.adsSkipped:"";
  if(info.maybeAd)note+=(note?" · ":"")+t("vMaybeAd");
  if(!info.ffmpeg)note+=(note?" · ":"")+t("vNoFF");
  $("#vNote").textContent=note;
}
$("#vOthers").onchange=e=>{const all=e.target._all,i=+e.target.value,cur=all[i];const others=all.filter((_,k)=>k!==i);
  vShow(Object.assign({},cur,{others}));$("#vOthers").innerHTML=all.map((x,k)=>`<option value="${k}"${k===i?" selected":""}>${esc(x.title)}</option>`).join("");$("#vOthers")._all=all;};
$("#vFind").onclick=async()=>{
  const u=$("#urls").value.split(/\s+/).filter(Boolean)[0];if(!u)return;
  $("#vMsg").textContent=t("vWait");$("#vFind").disabled=true;
  try{vShow(await post("/api/video/probe",{url:u}));$("#vMsg").textContent=""}
  catch(e){$("#vMsg").textContent=e.message;$("#vBox").hidden=true;$("#vGo").hidden=true;$("#addGo").hidden=false}
  $("#vFind").disabled=false;
};
$("#vGo").onclick=()=>{const o=$("#vQ").selectedOptions[0];
  post("/api/video/add",{url:vInfo.url,format:o.value,title:vInfo.title,size:+o.dataset.size,entry:vInfo.entry||0}).catch(e=>alert(e.message))};
$("#dAdd").addEventListener("close",()=>{vInfo=null;$("#vBox").hidden=true;$("#vGo").hidden=true;$("#addGo").hidden=false;$("#vMsg").textContent=""});
