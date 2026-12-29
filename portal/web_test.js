// Run with Node 18+. Minimal DOM to test JS behavior without a browser or network.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const html = fs.readFileSync(__dirname+"/web/index.html","utf8");
const app = fs.readFileSync(__dirname+"/web/app.js","utf8");
class Element {
  constructor(){this.children=[];this.classList={add(){}};this.value="";this.textContent="";}
  setAttribute(k,v){this[k]=v}
  append(...els){this.children.push(...els);this.lastChild=this.children.at(-1)}
  replaceChildren(){this.children=[]}
  showModal(){this.open=true}
  close(){this.open=false;this.onclose?.()}
  focus(){}
}
const elements=Object.fromEntries(Array.from(html.matchAll(/id="([^"]+)"/g),m=>[m[1],new Element()]));
const malicious='<img src=x onerror=alert(1)>';
let sent=[],pings=[],now=0;
const events={};
const document={addEventListener(name,fn){events[name]=fn},getElementById(id){assert.ok(elements[id],id);return elements[id]},
 createElement:()=>new Element(),createElementNS:()=>new Element()};
const env={document,performance:{now:()=>now},window:{scrollTo(){}},TextEncoder,AbortController,clearTimeout,setTimeout,
 async fetch(url,opts){
   if(url==="/api/status")return {ok:true,json:async()=>({networks:[{SSID:malicious,Signal:78}],token:"fresh",busy:false,message:""})};
   assert.equal(url,"/api/action");assert.equal(opts.headers["X-Setup-Token"],"fresh");
   const data=JSON.parse(opts.body);
   (data.Action==="activity"?pings:sent).push(data);return {ok:true,json:async()=>({preview:true})}
 }};
vm.runInNewContext(app,env);
async function exercise(){
 const e=elements;
 const submit=()=>e.entry.onsubmit({preventDefault(){}});
 const first=e.nets.children[0];
 assert.equal(first.children[1].textContent,malicious);
 assert(!first.children[1].innerHTML);
 first.onclick();assert(e.sheet.open&&e.ssid.hidden);
 assert.deepEqual(pings,[{Action:"activity"}]);
 e.pass.value="secret-in-progress";now=3100;events.input();events.keydown();
 assert.deepEqual(pings,[{Action:"activity"},{Action:"activity"}]);
 document.hidden=true;now=7000;events.visibilitychange();assert.equal(pings.length,2);
 document.hidden=false;events.visibilitychange();assert.equal(pings.length,3);
 e.pass.value="short";await submit();assert.match(e.error.textContent,/8/);assert.equal(sent.length,0);
 e.pass.value="demo-only";e.show.onclick();assert.equal(e.pass.type,"text");e.show.onclick();
 await submit();assert.equal(e.pass.value,"");assert(!e.sheet.open);
 assert.equal(sent[0].SSID,malicious);
 e.manual.onclick();assert(!e.ssid.hidden);
 e.ssid.value="网".repeat(11);await submit();assert.match(e.error.textContent,/32/);
 e.ssid.value="我的路由器";e.pass.value="demo-only";await submit();assert.equal(sent[1].SSID,"我的路由器");
 e.rescan.onclick();await submit();e.retry.onclick();await submit();await e.refresh.onclick();
 assert.deepEqual(sent.map(s=>s.Action),["join","join","rescan","retry","refresh"]);
 console.log("UI logic passed: activity throttling and privacy, names as text, input limits, show/hide, clear password, join, manual, rescan, retry, refresh");
}
setImmediate(()=>exercise().catch(e=>{console.error(e);process.exitCode=1}));
