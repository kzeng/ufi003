"use strict";
const $=id=>document.getElementById(id), text=(id,value)=>$(id).textContent=value;
const days=["每天","每周一","每周二","每周三","每周四","每周五","每周六","每周日"];
const wifi={standby:"配网待机",setup:"配网热点",connected:"已连接",limited:"外网待查",connecting:"连接中",failed:"连接失败","no-network":"等待网络"};
let demo=false,editing="",loading=false,stopped=false;
function el(tag,value,cls){const n=document.createElement(tag);n.textContent=value;if(cls)n.className=cls;return n}
function notice(msg=""){$("notice").hidden=!msg;text("notice",msg)}
function show(on){
 for(const id of ["nav","app","logout"])$(id).hidden=!on;
 $("login").hidden=on;
 if(!on){$("editor").close();$("key").value="";$("key").focus()}
}
async function api(path,data){
 const opt={cache:"no-store",signal:AbortSignal.timeout(12000)};
 if(data){opt.method="POST";opt.headers={"X-Panel":"1","Content-Type":"application/json"};opt.body=JSON.stringify(data)}
 const res=await fetch("/api/"+path,opt);
 if(res.status===401)show(false);
 const v=await res.json().catch(()=>({error:"服务暂不可用"}));
 if(!res.ok)throw new Error(v.error||"请求失败");
 return v
}
function rows(id,values){
 $(id).replaceChildren(...values.map(([name,val])=>{
 const n=el("div","","row");n.append(el("span",name),el("b",val||"—"));return n
 }))
}
function value(id,v,unit){$(id).replaceChildren(String(v),el("small",unit))}
const mib=k=>Math.round(k/1024),gib=k=>(k/1048576).toFixed(2);
function bar(id,percent,used,total){
 const v=total?Math.round(100*used/total):0;
 $(id).value=v;text(percent,total?v+"%":"—")
}
function render(s){
 const up=s.Uptime;
 text("host",s.Host||"UFI003");text("system",s.OS+"  ·  "+s.Kernel);
 text("status",demo?"演示数据":"设备在线");text("age","已运行 "+Math.floor(up/86400)+" 天 "+Math.floor(up/3600%24)+" 小时 "+Math.floor(up/60%60)+" 分");
 text("clock",s.Cores+" 核 · "+(s.Frequency?s.Frequency+" MHz":"频率未知"));
 value("cpu",s.CPU<0?"—":s.CPU,"%");
 const trace=s.History||[];
 $("line").setAttribute("points",trace.map((v,i)=>(319-(trace.length-1-i)*13.2)+","+(57-v*.52)).join(" "));
 value("mem",mib(s.Total-s.Available),"MiB");bar("ram","memPct",s.Total-s.Available,s.Total);
 text("available","可用 "+mib(s.Available)+" / "+mib(s.Total)+" MiB");
 text("swap",s.Swap?"交换空间 "+mib(s.Swap-s.SwapFree)+" / "+mib(s.Swap)+" MiB":"未启用交换空间");
 const [disk,boot]=s.Disks||[];
 value("disk",disk?gib(disk.Used):"—","GiB");bar("space","diskPct",disk?.Used,disk?.Total);
 text("storage",disk?"已用 "+gib(disk.Used)+" / "+gib(disk.Total)+" GiB":"无法读取分区");
 text("boot",boot?"/boot  "+mib(boot.Used)+" / "+mib(boot.Total)+" MiB":"");
 const zones=s.Temps||[];
 text("hot",zones.length?Math.max(...zones.map(z=>z.Celsius)).toFixed(0)+"°C":"—");
 rows("temps",zones.length?zones.map(z=>[z.Name.replace("-thermal",""),z.Celsius.toFixed(1)+" °C"]):[["温度传感器","不可用"]]);
 rows("facts",[["平台","Qualcomm MSM8916"],["架构","Cortex-A53 × "+s.Cores],["设备树",s.Model],["系统",s.OS],["内核",s.Kernel],["负载均值",s.Load]]);
 rows("links",[["无线状态",wifi[s.WiFi]||"未知"],["wlan0",s.IPv4],["usb0",s.USB],["系统时间",s.Clock],["时间同步",s.Synced?"已校准":"等待校时"]]);
 $("sync").hidden=s.Synced;if(!s.Synced)text("sync","系统尚未同步时间，已暂停自动执行。同步后按北京时间运行，不补跑错过的任务。");
 text("processCount",s.Processes+" 个 · 按内存排序");
 $("proc").replaceChildren(...(s.Top||[]).map(p=>{const row=el("tr","");row.append(el("td",p.Name),el("td",p.PID),el("td",(p.KB/1024).toFixed(1)+" MiB"));return row}));
 text("updated",demo?"仅预览":"更新于 "+new Date().toLocaleTimeString("zh-CN"))
}
function tasks(list){
 for(const id of ["tasks","summary"]){
 const dst=$(id);dst.replaceChildren();
 if(!list.length)dst.append(el("p","暂无面板任务，可添加定时检查或重启。"));
 for(const task of list){
 const n=el("div","","task"),info=el("div","");
 info.append(el("b",task.Name),el("small",days[task.Day]+" "+task.At+" · "+(task.Action==="reboot"?"重启":"健康检查")+" · "+(task.Enabled?"已启用":"已停用")));
 if(task.Last)info.append(el("small",task.Last+"  "+task.Result));
 n.append(info);
 if(id==="tasks"){
 const actions=el("div","","actions");
 for(const [label,cb] of [["编辑",()=>edit(task)],[task.Enabled?"停用":"启用",()=>change({...task,Enabled:!task.Enabled})],["删除",()=>confirm("删除任务「"+task.Name+"」？")&&change(task,"delete")]]){
 const b=el("button",label);b.onclick=cb;actions.append(b)
 }n.append(actions)
 }
 dst.append(n)
 }
 }
}
async function refresh(){
 if(loading||stopped)return;
 loading=true;$("refresh").disabled=true;
 try{
 const d=await api("status");
 demo=d.demo;show(true);render(d.system);tasks(d.tasks);
 $("logout").hidden=demo;
 notice(demo?"本地演示 · 数据为示例，所有操作仅模拟。":"")
 }catch(e){text("status","连接中断");if($("login").hidden)notice("无法读取设备，当前数据可能已过期。请检查连接后刷新。")}
 finally{loading=false;$("refresh").disabled=false}
}
function tab(ctrl,py=false){
 $("overview").hidden=ctrl||py;$("control").hidden=!ctrl;$("python").hidden=!py;
 $("ctrl").setAttribute("aria-pressed",ctrl);$("dash").setAttribute("aria-pressed",!ctrl&&!py);
 $("pyTab").setAttribute("aria-pressed",py);
 if(py)pyRefresh()
}
$("ctrl").onclick=$("manage").onclick=()=>{tab(true);scrollTo(0,0)};
$("dash").onclick=()=>tab(false);
$("refresh").onclick=()=>{refresh();if(!$("python").hidden)pyRefresh()};
$("login").onsubmit=async e=>{e.preventDefault();try{await api("login",{Key:$("key").value.trim()});$("key").value="";stopped=false;await refresh()}catch(e){notice(e.message)}};
$("logout").onclick=async()=>{if(!pyDiscard())return;try{await api("logout",{});py.dirty=false;location.reload()}catch(e){notice(e.message)}};
$("open").onclick=e=>{if(demo){e.preventDefault();alert("演示环境不连接真实终端。")}};
$("terminal").onclick=()=>$("open").click();
days.forEach((d,i)=>$("day").add(new Option(d,i)));
function edit(t={}){
 editing=t.ID||"";text("title",editing?"编辑任务":"新建任务");text("formerror","");
 $("name").value=t.Name||"";$("at").value=t.At||"09:00";$("day").value=t.Day||0;$("action").value=t.Action||"health";$("enabled").checked=t.Enabled??true;
 $("editor").showModal()
}
$("add").onclick=()=>edit();
$("cancel").onclick=()=>$("editor").close();
async function change(t,op="save"){
 const reboot=op==="save"&&t.Action==="reboot"&&t.Enabled;
 if(reboot&&prompt("计划将在"+days[t.Day]+t.At+"重启主机，输入 REBOOT 确认")!=="REBOOT")return;
 try{tasks(await api("tasks",{Op:op,Task:t,Confirm:reboot?"REBOOT":""}));$("editor").close()}
 catch(e){if($("editor").open)text("formerror",e.message);else notice(e.message)}
}
$("edit").onsubmit=e=>{e.preventDefault();change({ID:editing,Name:$("name").value.trim(),Day:Number($("day").value),At:$("at").value,Action:$("action").value,Enabled:$("enabled").checked})};
$("reboot").onclick=async()=>{
 if(prompt("重启会中断当前连接，输入 REBOOT 确认")!=="REBOOT")return;
 try{await api("reboot",{Confirm:"REBOOT"});notice(demo?"演示完成，未重启设备。":"已发出重启请求，稍后请重新登录。");scrollTo(0,0)}
 catch(e){alert("未能确认重启请求，请检查设备状态。")}
};
refresh();setInterval(()=>{if(!document.hidden&&$("login").hidden)refresh()},5000);
const starter='import sys\nimport psutil\n\nprint("Hello, UFI003!")\nprint("Python", sys.version.split()[0])\nram = psutil.virtual_memory()\nprint(f"可用内存 {ram.available / 2**20:.1f} MiB")\n';
const py={id:"",rev:"",dirty:false,busy:false,ready:false,seq:0,current:"",active:false,init:false};
days.forEach((d,i)=>$("pyDay").add(new Option(d,i)));
$("pyManage").onclick=$("pyTab").onclick=()=>{tab(false,true);scrollTo(0,0)};
$("pyTerm").onclick=()=>$("open").click();
function pyMessage(msg="",error=false){
 text("pyMsg",msg);$("pyMsg").classList.toggle("error",error)
}
function pyButtons(){
 $("pyTitle").textContent=(py.id?"编辑脚本":"新建脚本")+(py.dirty?" · 未保存":"");
 $("pyRun").disabled=py.busy||py.active||!py.ready;
 text("runLabel",py.dirty||!py.id?"保存并运行":"运行");
 $("pyStop").hidden=!py.active;$("pyDelete").hidden=!py.id;
 $("pySave").disabled=py.busy||!py.ready;
 $("pyDelete").disabled=py.busy||(py.active&&py.current===py.id);
 for(const id of ["pyStop","pyNew","pyImport","pyName","pyCode","pyDay","pyAt","pyAuto","pyTimer"])$(id).disabled=py.busy;
 $("pyClock").hidden=$("pyDay").hidden=$("pyAt").hidden=!$("pyTimer").checked;
 $("pyAt").required=$("pyTimer").checked
}
function pySize(){
 const code=$("pyCode").value,n=code.split("\n").length;
 text("pySize",(new Blob([code]).size/1024).toFixed(1)+" / 64 KiB");
 if(n!==py.lines){py.lines=n;text("pyLines",Array.from({length:n},(_,i)=>i+1).join("\n"))}
 $("pyLines").scrollTop=$("pyCode").scrollTop
}
function pyFill(t={},dirty=false){
 py.id=t.ID||"";py.rev=t.Revision||"";py.dirty=dirty;py.init=true;
 $("pyName").value=t.Name||"hello.py";$("pyCode").value=t.Code??starter;
 $("pyAuto").checked=!!t.Auto;$("pyTimer").checked=!!t.At;
 $("pyAt").value=t.At||"09:00";$("pyDay").value=t.Day||0;
 $("pyCode").scrollTop=0;pySize();pyMessage();pyButtons();
 for(const b of $("pyList").children)b.setAttribute("aria-pressed",b.dataset.id===py.id)
}
function pyDiscard(){return !py.dirty||confirm("放弃尚未保存的修改？")}
async function pySelect(id){
 if(py.busy||!pyDiscard())return;
 py.seq++;py.busy=true;pyButtons();
 try{pyFill(id?await api("python?id="+encodeURIComponent(id)):{Name:py.init?"script.py":"hello.py",Code:py.init?"":starter})}
 catch(e){pyMessage(e.message,true)}
 finally{py.busy=false;pyButtons()}
}
function pyRender(d){
 const {Library:l,Job:j}=d;
 py.active=j.Active;py.current=l.Current;py.ready=true;
 text("pyCount",l.Items.length+" / 16");text("pyVersion",d.Version+" · 环境");
 text("pyClock",d.Synced?"按北京时间执行，忙碌时跳过。":"正在等待校时。同步后按北京时间执行，不补跑。");
 const current=l.Items.find(t=>t.ID===l.Current);
 const listKey=JSON.stringify([l.Items,l.Current,j.Active]);
 if(py.listKey!==listKey){
 py.listKey=listKey;
 $("pyList").replaceChildren(...l.Items.map(t=>{
 const b=el("button","");b.dataset.id=t.ID;b.setAttribute("aria-pressed",t.ID===py.id);
 const labels=[j.Active&&t.ID===l.Current?"运行中":"",t.Auto?"开机自启":"",t.At?days[t.Day]+" "+t.At:""].filter(Boolean);
 b.append(el("b",t.Name),el("small",labels.join(" · ")||"手动执行"));
 if(t.Result)b.append(el("small",[t.Last,t.Result].filter(Boolean).join(" · ")));
 b.onclick=()=>pySelect(t.ID);return b
 }));
 if(!l.Items.length)$("pyList").append(el("p","还没有脚本。保存示例或导入本地文件。"))
 }
 text("pyJob",current?current.Name+" · "+j.Status+(current.Revision!==l.RunRevision?" · 旧版本":""):"尚未运行");
 let metrics=l.Started;
 if(j.Active){
 const now=performance.now(),prev=py.sample;
 const pct=prev&&prev.start===l.Started&&j.CPU>=prev.cpu?Math.round((j.CPU-prev.cpu)/(now-prev.time)/10000)+"%":"采样中";
 py.sample={time:now,cpu:j.CPU,start:l.Started};
 metrics="CPU "+pct+" · "+(j.Memory/1048576).toFixed(1)+" MiB";
 }else py.sample=null;
 text("pyMetrics",current?metrics:"");
 const log=$("pyLog"),end=log.scrollHeight-log.scrollTop-log.clientHeight<6;
 const content=d.Log||(j.Active?"等待输出…":"运行脚本后，标准输出和错误信息会显示在这里。");
 if(log.textContent!==content){log.textContent=content;if(end||py.start!==l.Started)log.scrollTop=log.scrollHeight}
 py.start=l.Started;pyButtons()
}
async function pyRefresh(){
 if(py.busy||py.polling||$("python").hidden||!$("login").hidden)return;
 py.polling=true;
 const seq=++py.seq;
 try{
 const data=await api("python");
 if(seq!==py.seq)return;
 if(!py.ready)pyMessage();
 pyRender(data);
 if(!py.init)await pySelect(data.Library.Current||data.Library.Items[0]?.ID)
 }catch(e){if(seq===py.seq){py.ready=false;pyButtons();pyMessage(e.message,true)}}
 finally{py.polling=false}
}

async function pyAction(op){
 if(py.busy||!py.ready)return;
 if(op==="delete"&&!confirm("确认删除已保存的脚本和当前修改？"))return;
 if(op==="start"||op==="save"){
 if(!$("pyEdit").reportValidity())return;
 if(new Blob([$("pyCode").value]).size>65536)return pyMessage("脚本超过 64 KiB，请缩短后保存",true)
 }
 py.seq++;py.busy=true;pyButtons();pyMessage();
 try{
 if(op==="save"||op==="start"&&(py.dirty||!py.id)){
 const script={ID:py.id,Revision:py.rev,Name:$("pyName").value.trim(),Code:$("pyCode").value,
 Auto:$("pyAuto").checked,At:$("pyTimer").checked?$("pyAt").value:"",Day:Number($("pyDay").value)};
 pyFill(await api("python",{Op:"save",Script:script}));
 pyMessage("已保存 "+script.Name+(py.active&&py.id===py.current?"，下次运行时生效。":""))
 }
 if(op!=="save"){
 await api("python",{Op:op,Script:{ID:op==="stop"?py.current:py.id,Revision:py.rev}});
 if(op==="delete"){pyFill();py.init=false}
 pyMessage(demo?"仅演示，未运行代码。":{start:"已提交运行请求",stop:"已停止",delete:"已删除"}[op])
 }
 }catch(e){pyMessage(e.message,true)}
 finally{py.busy=false;pyButtons();await pyRefresh();if(op==="start"&&!$("pyMsg").classList.contains("error"))$("pyLog").scrollIntoView({block:"nearest"})}
}
$("pyNew").onclick=()=>pySelect("");
$("pyEdit").oninput=()=>{py.dirty=true;pyMessage();pyButtons();pySize()};
$("pyEdit").onsubmit=e=>{e.preventDefault();pyAction("save")};
$("pyRun").onclick=()=>pyAction("start");
$("pyStop").onclick=()=>pyAction("stop");
$("pyDelete").onclick=()=>pyAction("delete");
$("pyImport").onclick=()=>$("pyFile").click();
$("pyFile").onchange=async e=>{
 const file=e.target.files[0];e.target.value="";
 if(!file||!pyDiscard())return;
 if(!file.name.endsWith(".py")||file.size>65536||file.name.length>62)return pyMessage("请选择文件名不超过 62 个字符、最大 64 KiB 的 .py 文件",true);
 try{pyFill({Name:file.name,Code:new TextDecoder("utf-8",{fatal:true}).decode(await file.arrayBuffer())},true)}
 catch{pyMessage("请使用 UTF-8 编码",true)}
};
$("pyExport").onclick=()=>{
 const a=el("a","");a.href=URL.createObjectURL(new Blob([$("pyCode").value],{type:"text/plain"}));
 a.download=$("pyName").value||"script.py";a.click();setTimeout(()=>URL.revokeObjectURL(a.href),3000)
};
$("pyCode").onscroll=()=>$("pyLines").scrollTop=$("pyCode").scrollTop;
$("pyCode").onkeydown=e=>{
 if(e.key==="Tab"&&!e.shiftKey){
 e.preventDefault();e.target.setRangeText("    ",e.target.selectionStart,e.target.selectionEnd,"end");
 e.target.dispatchEvent(new Event("input",{bubbles:true}))
 }
 if((e.ctrlKey||e.metaKey)&&e.key==="s"){e.preventDefault();pyAction("save")}
};
window.addEventListener("beforeunload",e=>{if(py.dirty){e.preventDefault();e.returnValue=""}});
setInterval(()=>{if(!document.hidden&&!py.busy&&!$("python").hidden&&$("login").hidden)pyRefresh()},2000);
