// End to end test: headless Chrome with this extension loaded, the real AdhamGet app and a local site with an ad player, a main player and an HLS file.
// Paths at the top of main() are the ones used on the test machine; edit them to run elsewhere.
const {spawn,execSync}=require('child_process');const http=require('http');const fs=require('fs');
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
let msgId=0;
function connect(url){return new Promise(res=>{const ws=new WebSocket(url);const cbs=new Map();const ev=[];
 ws.onmessage=m=>{const d=JSON.parse(m.data);if(d.id&&cbs.has(d.id)){cbs.get(d.id)(d);cbs.delete(d.id)}else ev.push(d)};
 ws.onopen=()=>res({send:(method,params={},sessionId)=>new Promise(r=>{const id=++msgId;cbs.set(id,r);ws.send(JSON.stringify({id,method,params,sessionId}))}),ev,ws})});}
(async()=>{
 const env={...process.env,HOME:'/tmp/h',ADHAMGET_DATA:'/tmp/agdata2',ADHAMGET_LOGS:'/tmp/aglogs2',ADHAMGET_YTDLP:'/usr/local/bin/yt-dlp',PATH:process.env.PATH+':/opt/instinct/media/bin'};
 execSync('rm -rf /tmp/agdata2 /tmp/aglogs2 /tmp/ud /tmp/dlout');
 const app=spawn('/tmp/ag',['-nogui'],{env});
 const web=spawn('python3',['-m','http.server','8765'],{cwd:'/tmp/site'});
 await sleep(1500);
 const chrome=spawn('google-chrome',['--headless=new','--no-sandbox','--no-proxy-server','--disable-gpu','--remote-debugging-port=9333','--user-data-dir=/tmp/ud','--enable-unsafe-extension-debugging','--autoplay-policy=no-user-gesture-required','about:blank'],{stdio:'ignore'});
 await sleep(3000);
 const ver=await (await fetch('http://127.0.0.1:9333/json/version')).json();
 const c=await connect(ver.webSocketDebuggerUrl);
 const lu=await c.send('Extensions.loadUnpacked',{path:'/tmp/AdhamGet/extension'});console.log('LOAD',JSON.stringify(lu));let targets=(await c.send('Target.getTargets')).result.targetInfos;
 console.log('targets',targets.map(t=>t.type+' '+t.url.slice(0,70)));
 const EXT=(lu.result&&lu.result.id)||'x';await c.send('Target.createTarget',{url:'chrome-extension://'+EXT+'/popup.html'});await sleep(4000);targets=(await c.send('Target.getTargets')).result.targetInfos;console.log(targets.filter(t=>t.url.includes(EXT)).map(t=>t.type+' '+t.url));{const pp=targets.find(t=>t.url.includes(EXT)&&t.type==='page');const ps=(await c.send('Target.attachToTarget',{targetId:pp.targetId,flatten:true})).result.sessionId;const r=await c.send('Runtime.evaluate',{expression:"chrome.runtime.sendMessage({type:'ping'}).then(x=>'ping:'+x,e=>'err:'+e.message)+' | '+document.getElementById('s').textContent",awaitPromise:true,returnByValue:true},ps);console.log('POPUPDBG',JSON.stringify(r.result));await sleep(1500);targets=(await c.send('Target.getTargets')).result.targetInfos;console.log(targets.filter(t=>t.url.includes(EXT)).map(t=>t.type+' '+t.url));}const sw=targets.find(t=>t.type==='service_worker'&&t.url.includes(EXT));
 if(!sw){console.log('NO EXTENSION LOADED');process.exit(2)}
 const extId=sw.url.split('/')[2];console.log('ext',extId);
 const swS=(await c.send('Target.attachToTarget',{targetId:sw.targetId,flatten:true})).result.sessionId;
 await c.send('Runtime.enable',{},swS);const evalSW=async expr=>{const r=await c.send('Runtime.evaluate',{expression:expr,awaitPromise:true,returnByValue:true},swS);return r.result.result.value??r.result};
 async function open(url){const t=(await c.send('Target.createTarget',{url})).result.targetId;const s=(await c.send('Target.attachToTarget',{targetId:t,flatten:true})).result.sessionId;return{t,s}}
 async function tabIdFor(urlPart){return evalSW(`api.tabs.query({}).then(ts=>{const t=ts.find(t=>(t.url||'').includes(${JSON.stringify(urlPart)}));return t&&t.id})`)}
 console.log('DBG',JSON.stringify(await evalSW("typeof api+' '+typeof candidatesFor+' '+typeof chrome")));console.log('DBG2',JSON.stringify(await evalSW("chrome.tabs.query({}).then(ts=>JSON.stringify(ts.map(t=>[t.id,t.url])))")));const results={};
 for(const p of ['t1','t2','t3']){
  const pg=await open('http://127.0.0.1:8765/'+p+'.html');await sleep(3500);
  console.log('TABS',JSON.stringify(await evalSW("chrome.tabs.query({}).then(ts=>JSON.stringify(ts.map(t=>[t.id,t.url,t.title])))")));const id=await tabIdFor(p+'.html');
  const cand=await evalSW(`candidatesFor(${id}).then(c=>JSON.stringify(c))`);
  if(typeof cand!=='string'){console.log('RAW',JSON.stringify(cand).slice(0,600));continue}results[p]=JSON.parse(cand);
  console.log('==',p,'tab',id,JSON.stringify(results[p],null,1).slice(0,1500));
  if(p==='t1'){
    const pop=await open(`chrome-extension://${extId}/popup.html?tab=${id}`);await sleep(1500);
    await c.send('Emulation.setDeviceMetricsOverride',{width:380,height:600,deviceScaleFactor:1,mobile:false},pop.s);
    await sleep(500);
    const shot=await c.send('Page.captureScreenshot',{format:'png'},pop.s);fs.writeFileSync('/tmp/e2e/popup_t1.png',Buffer.from(shot.result.data,'base64'));
    // click "Download" on the m3u8 row and the file row via DOM
    const js=`(async()=>{const rows=[...document.querySelectorAll('#vlist .row')];const out=rows.map(r=>r.querySelector('.nm').textContent+' | '+r.querySelector('.meta').textContent);return out})()`;
    console.log('popup rows',JSON.stringify((await c.send('Runtime.evaluate',{expression:js,awaitPromise:true,returnByValue:true},pop.s)).result.result.value));
    // click the first direct file Download button (file row), then hls row
    const clicks=`(async()=>{const rows=[...document.querySelectorAll('#vlist .row')];for(const r of rows){const b=r.querySelector('button');if(b&&!r.querySelector('.find')){b.click();await new Promise(r=>setTimeout(r,1500))}};return document.querySelectorAll('#vlist .row button').length})()`;
    await c.send('Runtime.evaluate',{expression:clicks,awaitPromise:true,returnByValue:true},pop.s);
    // page route: find qualities
    const find=`(async()=>{const r=document.querySelector('.find');if(r){r.click();await new Promise(r=>setTimeout(r,6000))};return document.querySelector('#vlist').innerText})()`;
    console.log('after find:',JSON.stringify((await c.send('Runtime.evaluate',{expression:find,awaitPromise:true,returnByValue:true},pop.s)).result.result.value));
    const shot2=await c.send('Page.captureScreenshot',{format:'png'},pop.s);fs.writeFileSync('/tmp/e2e/popup_t1b.png',Buffer.from(shot2.result.data,'base64'));
  }
 }
 await sleep(3000);
 const list=await (await fetch('http://127.0.0.1:6412/api/list')).json();
 console.log('APP LIST',JSON.stringify(list.items.map(i=>({name:i.Name,url:i.URL.slice(0,60),state:i.State,size:i.Size,err:i.Err}))));
 chrome.kill();app.kill();web.kill();process.exit(0);
})().catch(e=>{console.error('ERR',e);process.exit(1)});
