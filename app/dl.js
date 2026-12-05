const T={
 ar:{dstatus:"حالة التنزيل",status:"الحالة",size:"حجم الملف",downloaded:"تم تنزيل",speed:"سرعة التنزيل",eta:"الوقت المتبقي",resumable:"إمكانية الاستئناف",
  pause:"إيقاف مؤقت",resume:"استئناف",cancel:"إلغاء",hide:"<< إخفاء التفاصيل",show:"إظهار التفاصيل >>",open:"فتح",folderBtn:"المجلد",close:"إغلاق",
  segmap:"أجزاء الملف والاتصالات",info:"المعلومات",yes:"نعم",no:"لا",unknown:"غير معروف",
  queued:"في الطابور",downloading:"جارٍ استقبال البيانات…",paused:"متوقف مؤقتًا",done:"اكتمل التنزيل",error:"خطأ",problem:"مشكلة؟ راسلني:",
  cdone:"اكتمل",cwait:"في الانتظار",crecv:"جارٍ الاستقبال…",cpaused:"متوقف",notfound:"التنزيل غير موجود (اتشال من القايمة)"},
 en:{dstatus:"Download status",status:"Status",size:"File size",downloaded:"Downloaded",speed:"Transfer rate",eta:"Time left",resumable:"Resume capability",
  pause:"Pause",resume:"Resume",cancel:"Cancel",hide:"<< Hide details",show:"Show details >>",open:"Open",folderBtn:"Folder",close:"Close",
  segmap:"File parts and connections",info:"Info",yes:"Yes",no:"No",unknown:"Unknown",
  queued:"Queued",downloading:"Receiving data…",paused:"Paused",done:"Download complete",error:"Error",problem:"Problem? Email:",
  cdone:"Done",cwait:"Waiting",crecv:"Receiving data…",cpaused:"Stopped",notfound:"Download not found (removed from the list)"}
};
let lang=localStorage.getItem("lang")||"ar",cur=null,hidden=false;
const id=new URLSearchParams(location.search).get("id")||"";
const $=s=>document.querySelector(s),t=k=>T[lang][k]||k;
function post(body){return fetch("/api/action",{method:"POST",headers:{"Content-Type":"application/json","X-AdhamGet":"1"},body:JSON.stringify(body)})}
function fmtB(n){if(n<0)return t("unknown");const u=["B","KB","MB","GB","TB"];let i=0;while(n>=1024&&i<4){n/=1024;i++}return n.toFixed(i?2:0)+" "+u[i]}
function fmtT(s){if(s<0)return "-";const h=Math.floor(s/3600),m=Math.floor(s%3600/60),x=s%60;return (h?h+"h ":"")+(m?m+"m ":"")+x+"s"}
function esc(s){return String(s).replace(/[&<>"]/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;"}[c]))}
function applyLang(){
  document.documentElement.lang=lang;document.documentElement.dir=lang==="ar"?"rtl":"ltr";
  document.querySelectorAll("[data-i]").forEach(e=>{if(e.id!=="bHide")e.textContent=t(e.dataset.i)});
  $("#bHide").textContent=hidden?t("show"):t("hide");
}
function render(v){
  cur=v;document.title=(v.Size>0?v.Progress.toFixed(0)+"% ":"")+(v.Name||"AdhamGet");
  $("#name").textContent=v.Name||v.URL;
  const st=(v.State==="error"?t("error")+": "+v.Err:t(v.State))+(v.Note?" — "+v.Note:"");
  $("#st").textContent=st;$("#rep").hidden=v.State!=="error";$("#size").textContent=v.Size>0?fmtB(v.Size):t("unknown");
  const pct=v.Size>0?v.Progress:(v.State==="done"?100:0);
  $("#rec").textContent=fmtB(v.Received)+(v.Size>0?" ("+pct.toFixed(2)+"%)":"");
  $("#spd").textContent=v.State==="downloading"?fmtB(v.Speed)+"/s":"-";
  $("#eta").textContent=v.State==="downloading"?fmtT(v.ETA):"-";
  $("#res").textContent=v.Ranges?t("yes"):t("no");
  const big=$("#big");big.className="big "+(v.State==="error"?"err":v.State==="paused"?"paused":"");
  big.firstElementChild.style.width=pct+"%";$("#pct").textContent=pct.toFixed(1)+"%";
  const done=v.State==="done";
  $("#bPause").hidden=done;$("#bOpen").hidden=!done;$("#bFolder").hidden=!done;
  $("#bPause").textContent=(v.State==="paused"||v.State==="error")?t("resume"):t("pause");
  $("#bCancel").textContent=done?t("close"):t("cancel");
  // part map and connection list
  const segs=v.Segs||[];let map="",rows="";
  segs.forEach((s,i)=>{
    const len=s.end-s.start+1,w=v.Size>0?len/v.Size*100:100/segs.length,f=len>0?Math.min(100,s.done/len*100):0;
    map+=`<b style="width:${w}%"><i style="width:${f}%"></i></b>`;
    const fin=s.done>=len;
    const info=fin?t("cdone"):v.State==="downloading"?t("crecv"):v.State==="queued"?t("cwait"):t("cpaused");
    rows+=`<tr><td class="num">${i+1}</td><td class="num">${fmtB(s.done)}</td><td>${info}</td></tr>`;
  });
  $("#map").innerHTML=map;$("#conns").innerHTML=rows;
}
async function poll(){
  try{
    const r=await fetch("/api/item?id="+encodeURIComponent(id));
    if(r.status===404){$("#st").textContent=t("notfound");$("#bPause").hidden=true;return}
    render((await r.json()).item);
  }catch(e){}
  setTimeout(poll,700);
}
$("#bPause").onclick=()=>{if(!cur)return;post({id,action:(cur.State==="paused"||cur.State==="error")?"resume":"pause"})};
$("#bCancel").onclick=async()=>{if(cur&&cur.State!=="done")await post({id,action:"pause"});window.close()};
$("#bOpen").onclick=()=>post({id,action:"open"});
$("#bFolder").onclick=()=>post({id,action:"folder"});
$("#bHide").onclick=()=>{hidden=!hidden;$("#details").hidden=hidden;$("#bHide").textContent=hidden?t("show"):t("hide");
  try{window.resizeTo(window.outerWidth,hidden?330:600)}catch(e){}};
fetch("/api/settings").then(r=>r.json()).then(s=>{if(!localStorage.getItem("lang"))lang=s.lang||"ar";applyLang();poll()});
