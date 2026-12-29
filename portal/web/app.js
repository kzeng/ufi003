"use strict";
const el = id => document.getElementById(id);
const sheet=el("sheet"), password=el("pass"), ssid=el("ssid");
let token="", action="", preview=false, locked=false, selection="";
function icon(id) {
  const svg=document.createElementNS("http://www.w3.org/2000/svg","svg");
  svg.setAttribute("aria-hidden","true");
  svg.setAttribute("class",id);
  svg.innerHTML='<use href="#'+id+'"/>';
  return svg;
}
function wifi(signal) {
  const svg=icon("bars");
  svg.setAttribute("viewBox","0 0 24 24");
  svg.innerHTML='<path d="M2 8Q12 0 22 8" opacity="'+(signal>67?1:.2)+'"/><path d="M5.5 12Q12 6.5 18.5 12" opacity="'+(signal>35?1:.2)+'"/><path d="M9 16Q12 13.4 15 16"/><circle cx="12" cy="19.5" r="1.3" fill="currentColor" stroke="none"/>';
  return svg;
}
function notice(s,bad=false){
  el("notice").textContent=s;
  el("notice").hidden=!s;
  el("notice").className=bad?"bad":"";
}
function display(data){
  token=data.token;
  preview=data.preview;
  if(preview)el("mode").textContent="本地演示";
  const box=el("nets");box.replaceChildren();
  if(!data.networks.length){
    const tip=document.createElement("p");tip.className="empty";tip.textContent="暂时没有找到网络，可刷新或手动输入。";box.append(tip);
  }
  for(const n of data.networks){
    const b=document.createElement("button"),name=document.createElement("bdi");
    b.className="row";name.className="name";name.textContent=n.SSID;
    b.setAttribute("aria-label",n.SSID+"，信号 "+n.Signal+"%");
    b.append(wifi(n.Signal),name,icon("lock"),icon("arrow"));
    b.lastChild.classList.add("chev");
    b.onclick=()=>openSheet("join",n.SSID);box.append(b);
  }
  notice(data.message,/失败/.test(data.message));
}
async function request(path,opt={}){
  const ctl=new AbortController(), timer=setTimeout(()=>ctl.abort(),12000);
  try{
    const res=await fetch(path,{...opt,signal:ctl.signal,cache:"no-store"});
    if(!res.ok)throw new Error(res.status===409?"板子正在处理请求，请稍后重试。":res.status===403?"页面已过期，请重新打开配网页面。":"未能完成请求，请检查输入或刷新页面。");
    return await res.json();
  }catch(e){throw new Error(e instanceof TypeError||e.name==="AbortError"?"与小主机的连接已断开，请确认手机仍连接 ufi003-node 后重新打开。":e.message)}
  finally{clearTimeout(timer)}
}
function post(body){return request("/api/action",{method:"POST",headers:{"Content-Type":"application/json","X-Setup-Token":token},body:JSON.stringify(body)})}
// Only report interaction, never field contents. Send the first event right
// away, then coalesce a burst of typing and also report its last event.
let lastPing=-Infinity, pendingPing;
function sendActivity(){
  pendingPing=undefined;
  if(document.hidden||locked||preview||!token)return;
  lastPing=performance.now();
  post({Action:"activity"}).catch(()=>{});
}
function interacted(){
  if(document.hidden||locked||preview||!token)return;
  const wait=3000-(performance.now()-lastPing);
  if(wait<=0){clearTimeout(pendingPing);sendActivity()}
  else if(pendingPing===undefined)pendingPing=setTimeout(sendActivity,wait);
}
for(const event of ["pointerdown","keydown","input","scroll","visibilitychange"]){
  document.addEventListener(event,interacted,{capture:true,passive:true});
}
async function load(refresh=false){
  if(locked)return;
  el("refresh").disabled=true;
  try{
    if(refresh&&token)await post({Action:"refresh"});
    for(let i=0;i<20;i++){
      const d=await request("/api/status");
      if(!d.busy){display(d);return}
      await new Promise(resolve=>setTimeout(resolve,800));
    }
    notice("暂时无法刷新，可稍后重试。",true);
  }catch(e){notice(e.message,true)}
  finally{el("refresh").disabled=false}
}
function openSheet(op,selected=""){
  if(locked)return;
  if(!token){load();return}
  interacted();
  action=op;selection=selected;
  el("title").textContent=op==="join"?(selected||"手动连接"):op==="retry"?"重试已保存的网络":"重新扫描";
  el("fields").hidden=op!=="join";
  ssid.hidden=el("ssidLabel").hidden=!!selected;
  ssid.value=selected;
  password.value="";hidePass();
  el("error").textContent="";
  el("explain").textContent=op==="rescan"?"热点将短暂关闭。请等约 15 秒，重新连接 ufi003-node 并打开页面。":"切换时手机会断开配网热点。连接成功后绿灯常亮，失败后请重新连接 ufi003-node。";
  el("submit").textContent=op==="join"?"保存并连接":op==="retry"?"开始重试":"断开并扫描";
  el("submit").disabled=false;
  sheet.showModal();
  if(op==="join")(selected?password:ssid).focus();
}
function hidePass(){
  password.type="password";
  el("show").setAttribute("aria-label","显示密码");
  el("show").setAttribute("aria-pressed","false");
}
el("show").onclick=()=>{
  if(password.type==="text")hidePass();
  else{password.type="text";el("show").setAttribute("aria-label","隐藏密码");el("show").setAttribute("aria-pressed","true")}
};
el("entry").onsubmit=async e=>{
  e.preventDefault();
  if(locked)return;
  const body={Action:action};
  if(action==="join"){
    const value=selection||ssid.value;
    if(!value.trim()||new TextEncoder().encode(value).length>32){el("error").textContent="网络名称不能为空，且不能超过 32 字节。";return}
    if(!/^[ -~]{8,63}$/.test(password.value)){el("error").textContent="密码请用 8 至 63 位英文字母、数字、空格或半角符号。";return}
    body.SSID=value;
    body.Password=password.value;
  }
  el("submit").disabled=true;
  locked=true;
  clearTimeout(pendingPing);pendingPing=undefined;
  try{
    const result=await post(body);
    password.value="";
    sheet.close();
    if(result.preview){locked=false;notice("演示完成，没有更改设备。");return}
    el("nets").replaceChildren();
    for(const id of ["manual","rescan","retry","refresh"])el(id).disabled=true;
    el("mode").textContent="正在切换";
    notice(action==="rescan"?"正在重新扫描。请稍后重连 ufi003-node，打开 http://192.168.4.1。":"正在尝试连接，请观察小主机指示灯。\n绿灯常亮表示已连接路由器。若红灯连续闪三次，请等蓝灯慢闪或每 5 秒闪一次时重新连接 ufi003-node。");
    window.scrollTo(0,0);
  }catch(e){locked=false;el("error").textContent=e.message;el("submit").disabled=false}
};
el("close").onclick=()=>sheet.close();
sheet.onclose=()=>{password.value="";hidePass()};
el("manual").onclick=()=>openSheet("join");
el("rescan").onclick=()=>openSheet("rescan");
el("retry").onclick=()=>openSheet("retry");
el("refresh").onclick=()=>load(true);
load();
