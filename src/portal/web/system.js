"use strict";
const SYSTEM_PAGES=['device','upgrade','logs','theme','settings'];
const mobileNav=matchMedia('(max-width: 860px)');
let sysData=null,sysBusy=false,sysLast=0,logSource='system',logRaw='',logBusy=false;
const THEME_KEY='fm_theme',GLOW_KEY='fm_glow',DENSITY_KEY='fm_density';
const THEMES=[
 {id:'obsidian',name:'Obsidian',desc:'Balanced charcoal with cool blue accents',bg:'#0e0e11',card:'#16161a',accent:'#70a9ff'},
 {id:'midnight',name:'Midnight',desc:'Deep slate-navy with crisp cyan highlights',bg:'#0a0f18',card:'#111a28',accent:'#57d4f5'},
 {id:'emerald',name:'Emerald',desc:'Graphite dark tuned with signal green',bg:'#0b100e',card:'#131b17',accent:'#4de08a'},
 {id:'carbon',name:'Carbon',desc:'True OLED near-black with monochrome silver',bg:'#060607',card:'#101012',accent:'#e6e6eb'},
 {id:'amber',name:'Amber',desc:'Warm dark studio with soft amber accents',bg:'#100e0b',card:'#191611',accent:'#f4b663'}
];
function applyAppearance(){
 const theme=localStorage.getItem(THEME_KEY)||'obsidian';
 const glow=localStorage.getItem(GLOW_KEY)!=='off';
 const compact=localStorage.getItem(DENSITY_KEY)==='compact';
 const root=document.documentElement;
 root.dataset.theme=THEMES.some(t=>t.id===theme)?theme:'obsidian';
 root.dataset.glow=glow?'on':'off';
 root.dataset.density=compact?'compact':'normal';
}
applyAppearance();
function fmtBytes(n){
 n=Number(n);
 if(!Number.isFinite(n)||n<0)return '—';
 if(n<1024)return n+' B';
 if(n<1048576)return (n/1024).toFixed(1)+' KB';
 if(n<1073741824)return (n/1048576).toFixed(1)+' MB';
 return (n/1073741824).toFixed(2)+' GB';
}
function kvRow(label,value,id){
 const row=el('div','kvRow'),v=el('span','kvVal',value==null||value===''?'—':String(value));
 if(id)v.id=id;
 row.append(el('span','kvKey',label),v);
 return row;
}
function meterRow(label,rightText,pct,subPct){
 const wrap=el('div','mRow');
 const top=el('div','mTop');
 top.append(el('span','mLabel',label),el('span','mVal',rightText));
 const track=el('div','mTrack'),fill=el('div','mFill');
 const clamped=Math.max(0,Math.min(100,Number(pct)||0));
 fill.style.width=(clamped>0&&clamped<2?2:clamped)+'%';
 track.append(fill);
 if(subPct){
  const cap=el('div','mCap',subPct);
  wrap.append(top,track,cap);
 }else{
  wrap.append(top,track);
 }
 return wrap;
}
function renderDeviceDetails(){
 const box=$('sysHwRows');
 if(!box)return;
 const board=sysData?.Board||state?.Hardware||'—';
 const proc=sysData?.Processor||'ARMv7';
 const kernel=sysData?.Kernel||'—';
 const rootfs=sysData?.RootFS||'—';
 const rows=[
  ['Model',state?.Model?'Nokia '+state.Model:'Nokia FastMile'],
  ['Board',board],
  ['Processor',proc],
  ['Firmware',state?.Version],
  ['Kernel',kernel],
  ['Root file system',rootfs],
  ['Manufacturer',state?.Manufacturer],
  ['Serial number',state?.Serial],
  ['IMEI',state?.IMEI],
  ['LAN address',state?.LAN],
  ['Firewall policy',state?.Firewall],
  ['System uptime',duration(liveUptime()),'sysUptime'],
  ['Modem temperature',radio?.Temperature?radio.Temperature+' °C':'—'],
  ['IPA pump',({Y:'Enabled',N:'Disabled'})[radio?.Pump]||'Not loaded'],
  ['WAN interface',radio?.Netdev]
 ];
 box.replaceChildren(...rows.map(([k,v,id])=>kvRow(k,v,id)));
 if($('export'))$('export').disabled=!radio;
 syncUpgradeMeta();
}
const RING_CIRC=2*Math.PI*29;
let cpuHistory=[];
function accentHex(){
 return getComputedStyle(document.documentElement).getPropertyValue('--accent').trim()||'#70a9ff';
}
function drawCPUGraph(color){
 const svg=$('cpuGraph');if(!svg)return;
 const ns='http://www.w3.org/2000/svg';
 const W=600;
 svg.replaceChildren();
 const add=(tag,attrs,parent=svg)=>{
  const n=document.createElementNS(ns,tag);
  for(const [k,v] of Object.entries(attrs))n.setAttribute(k,v);
  parent.append(n);return n;
 };
 if(!cpuHistory.length){put('cpuAge','Start');$('cpuP90').textContent='';return}
 const values=cpuHistory.map(p=>p.v);
 const sorted=values.slice().sort((a,b)=>a-b);
 const pctile=f=>sorted[Math.ceil(sorted.length*f)-1];
 const peak=sorted.at(-1),p90=pctile(.9);
 const max=Math.min(100,Math.max(20,peak*1.18));
 const first=cpuHistory[0].t,last=cpuHistory.at(-1).t,span=Math.max(last-first,1);
 const x=t=>cpuHistory.length===1?W:W*(t-first)/span;
 const y=v=>112-100*Math.max(0,Math.min(max,v))/max;
 const pts=cpuHistory.length===1?[[0,y(values[0])],[W,y(values[0])]]:cpuHistory.map(p=>[x(p.t),y(p.v)]);
 const path=curve(pts);
 const grad=add('linearGradient',{id:'cpuGrad',x1:0,x2:0,y1:0,y2:1},add('defs',{}));
 add('stop',{offset:'0%','stop-color':color,'stop-opacity':'.28'},grad);
 add('stop',{offset:'100%','stop-color':color,'stop-opacity':'.02'},grad);
 add('path',{fill:'url(#cpuGrad)',stroke:'none',d:path+' L600,120 H0 Z'});
 if(values.length>=3){
  const py90=y(p90).toFixed(1);
  add('line',{x1:0,x2:W,y1:py90,y2:py90,stroke:'rgba(255,255,255,.36)','stroke-width':1,'stroke-dasharray':'4 3'});
  put('cpuP90','P90 '+Math.round(p90)+'% · Peak '+Math.round(peak)+'%');
 }else{
  $('cpuP90').textContent='';
 }
 add('path',{d:path,fill:'none',stroke:color,'stroke-width':1.8,'vector-effect':'non-scaling-stroke'});
 put('cpuAge',cpuHistory.length>1?Math.round(span/1000)+'s ago':'Start');
}
function setRing(id,pct,color){
 const el=$(id);if(!el)return;
 const p=Math.max(0,Math.min(100,Number(pct)||0));
 el.style.strokeDashoffset=(RING_CIRC*(1-p/100)).toFixed(2);
 if(color)el.style.stroke=color;
}
function renderHomeHealth(pushSample=false){
 // Temperature comes from telemetry (radio.Temperature)
 const tRaw=Number(radio?.Temperature);
 if(Number.isFinite(tRaw)&&tRaw>0){
  const tColor=tRaw>=65?'#ff6b6b':tRaw>=50?'#f4b663':'#4de08a';
  const tLabel=tRaw>=65?'High thermal load':tRaw>=50?'Warm':'Optimal range';
  put('homeTemp',tRaw.toFixed(1)+'°C');
  put('homeTempState',tLabel);
  setRing('ringTemp',((tRaw-20)/70)*100,tColor);
  if($('homeTempState'))$('homeTempState').style.color=tColor;
 }else{
  put('homeTemp','—');
  put('homeTempState','Waiting for reading');
  setRing('ringTemp',0,'#4de08a');
  if($('homeTempState'))$('homeTempState').style.color='';
 }
 if(!sysData)return;
 const cores=sysData.Cores||[];
 const cpuPct=cores.length?Math.round(cores.reduce((a,c)=>a+(c.Percent||0),0)/cores.length):0;
 const cpuColor=cpuPct>=85?'#ff6b6b':cpuPct>=65?'#f4b663':accentHex();
 const now=Date.now();
 if(!cores.length)cpuHistory=[];
 else if(pushSample||!cpuHistory.length){
  if(now-cpuHistory.at(-1)?.t>6500)cpuHistory=[];
  cpuHistory.push({t:now,v:cpuPct});
  cpuHistory=cpuHistory.filter(p=>now-p.t<60000);
 }
 put('homeCPU',cores.length?cpuPct+'%':'—');
 if($('homeCPU'))$('homeCPU').style.color=cpuPct>=65?cpuColor:'';
 put('homeCPULoad','Load average  '+(sysData.Load||'—'));
 $('homeCPUSub').textContent=cores.length?cores.length+(cores.length===1?' core':' cores'):'';
 drawCPUGraph(cpuColor);
 const memPct=sysData.MemTotal?Math.round((sysData.MemUsed/sysData.MemTotal)*100):0;
 const memColor=memPct>=88?'#ff6b6b':memPct>=72?'#f4b663':'';
 put('homeMem',sysData.MemTotal?memPct+'%':'—');
 put('homeMemVal',sysData.MemTotal?fmtBytes(sysData.MemUsed)+' of '+fmtBytes(sysData.MemTotal):'—');
 put('homeMemSub',sysData.SwapTotal>0?'Swap '+fmtBytes(sysData.SwapUsed)+' / '+fmtBytes(sysData.SwapTotal):'Cached '+fmtBytes(sysData.MemCached));
 setRing('ringMem',memPct,memColor||accentHex());
}
function renderSysInfo(){
 renderDeviceDetails();
 renderHomeHealth(true);
 if(!sysData)return;
 // Processor card
 const cores=sysData.Cores||[];
 const sec=sysData.SampleSec?Math.max(0.2,sysData.SampleSec).toFixed(sysData.SampleSec<1?1:0):'3';
 put('cpuSub',(cores.length||1)+(cores.length===1?' core':' cores')+', over the last '+sec+' s');
 const cpuBox=$('cpuRows');
 if(cpuBox){
  const nodes=cores.map(c=>{
   const row=el('div','coreRow');
   const track=el('div','mTrack coreTrack'),fill=el('div','mFill');
   const pct=Math.max(0,Math.min(100,c.Percent||0));
   fill.style.width=(pct>0&&pct<2?2:pct)+'%';
   track.append(fill);
   row.append(el('span','kvKey',c.Name),track,el('span','kvVal corePct',pct+'%'));
   return row;
  });
  nodes.push(kvRow('Load, 1 · 5 · 15 min',sysData.Load||'—'));
  cpuBox.replaceChildren(...nodes);
 }
 // Memory card
 put('memSub',sysData.MemTotal?fmtBytes(sysData.MemTotal)+' in all':'Memory details');
 const memBox=$('memRows');
 if(memBox){
  const pct=sysData.MemTotal?(sysData.MemUsed/sysData.MemTotal)*100:0;
  const nodes=[
   meterRow('In use',fmtBytes(sysData.MemUsed)+' of '+fmtBytes(sysData.MemTotal),pct),
   kvRow('Cached (freed when needed)',fmtBytes(sysData.MemCached)),
   kvRow('Buffered (freed when needed)',fmtBytes(sysData.MemBuffers))
  ];
  if(sysData.SwapTotal>0){
   nodes.push(meterRow('Swap (zram)',fmtBytes(sysData.SwapUsed)+' of '+fmtBytes(sysData.SwapTotal),(sysData.SwapUsed/sysData.SwapTotal)*100));
  }
  memBox.replaceChildren(...nodes);
 }
 // Storage and connections card
 const stBox=$('storageRows');
 if(stBox){
  const nodes=(sysData.Storage||[]).map(s=>meterRow(s.Label,fmtBytes(s.Used)+' of '+fmtBytes(s.Total),s.Total?(s.Used/s.Total)*100:0));
  if(sysData.ConntrackMax>0){
   nodes.push(meterRow('Tracked connections',sysData.ConntrackUsed.toLocaleString()+' of '+sysData.ConntrackMax.toLocaleString(),(sysData.ConntrackUsed/sysData.ConntrackMax)*100));
  }
  stBox.replaceChildren(...nodes);
 }
}
async function loadSysInfo(manual=false){
 if(sysBusy||document.hidden||(!manual&&pageName!=='device'&&pageName!=='overview'))return;
 sysBusy=true;
 if($('sysRefresh'))$('sysRefresh').disabled=true;
 try{
  const next=await api('sysinfo');
  if(pageName==='overview'&&paused)return;
  notice('healthNotice','');
  sysData=next;sysLast=Date.now();
  renderSysInfo();
 }catch{
  notice('healthNotice',sysData?'CPU and memory readings may be out of date.':'CPU and memory readings are unavailable.');
  renderDeviceDetails();
 }finally{
  sysBusy=false;
  if($('sysRefresh'))$('sysRefresh').disabled=false;
 }
}
async function openProcesses(){
 const dlg=$('procDialog'),body=$('procBody');
 if(!dlg||!body)return;
 const loading=el('tr'),td=el('td','','Loading processes…');td.colSpan=4;td.className='procEmpty';loading.append(td);
 body.replaceChildren(loading);
 if(!dlg.open)dlg.showModal();
 await refreshProcesses();
}
async function refreshProcesses(){
 const body=$('procBody');if(!body)return;
 if($('procRefresh'))$('procRefresh').disabled=true;
 try{
  const rows=await api('processes');
  if(!rows?.length){
   const tr=el('tr'),td=el('td','','No process data available.');td.colSpan=4;td.className='procEmpty';tr.append(td);
   body.replaceChildren(tr);return;
  }
  body.replaceChildren(...rows.map(p=>{
   const tr=el('tr');
   tr.append(el('td','mono',p.PID),el('td','',p.Command),el('td','num',p.CPU+'%'),el('td','num',p.Mem+'%'));
   return tr;
  }));
 }catch{
  const tr=el('tr'),td=el('td','','Could not load processes.');td.colSpan=4;td.className='procEmpty';tr.append(td);
  body.replaceChildren(tr);
 }finally{
  if($('procRefresh'))$('procRefresh').disabled=false;
 }
}
function syncUpgradeMeta(){
 if($('upgradeCurrent'))put('upgradeCurrent',state?.Version||'Nokia FastMile');
 if($('upgradeModel'))put('upgradeModel',state?.Model?'Nokia '+state.Model:'FastMile 5G ODU');
 if($('upgradeKernel'))put('upgradeKernel',sysData?.Kernel||'—');
}
function renderFilteredLogs(){
 const out=$('logOutput');if(!out)return;
 const q=($('logFilter')?.value||'').trim().toLowerCase();
 if(!logRaw){out.textContent='No log entries returned for this source.';put('logMeta','0 lines');return}
 const lines=logRaw.split('\n');
 const shown=q?lines.filter(l=>l.toLowerCase().includes(q)):lines;
 out.textContent=shown.length?shown.join('\n'):'No matching lines for "'+q+'".';
 put('logMeta',shown.length+(q?' of '+lines.length:'')+' lines');
 out.scrollTop=out.scrollHeight;
}
async function loadLogs(src){
 if(src)logSource=src;
 for(const b of document.querySelectorAll('[data-log]'))b.setAttribute('aria-pressed',String(b.dataset.log===logSource));
 if(logBusy)return;
 logBusy=true;
 if($('logRefresh'))$('logRefresh').disabled=true;
 put('logStamp','Reading…');
 try{
  const res=await api('logs',{Target:logSource});
  logRaw=res.Text||'';
  put('logStamp','Updated '+res.Updated);
  renderFilteredLogs();
 }catch{
  logRaw='';
  if($('logOutput'))$('logOutput').textContent='Could not load logs from router.';
  put('logStamp','Unavailable');
 }finally{
  logBusy=false;
  if($('logRefresh'))$('logRefresh').disabled=false;
 }
}
function syncThemeUI(){
 const active=document.documentElement.dataset.theme||'obsidian';
 const glow=document.documentElement.dataset.glow!=='off';
 const compact=document.documentElement.dataset.density==='compact';
 for(const b of document.querySelectorAll('[data-theme-pick]'))b.setAttribute('aria-pressed',String(b.dataset.themePick===active));
 if($('glowSwitch')){
  $('glowSwitch').setAttribute('aria-checked',String(glow));
  $('glowSwitch').querySelector('span').textContent=glow?'On':'Off';
 }
 if($('densitySwitch')){
  $('densitySwitch').setAttribute('aria-checked',String(compact));
  $('densitySwitch').querySelector('span').textContent=compact?'On':'Off';
 }
}
function setSystemMenu(open){
 const toggle=$('systemToggle'),sub=$('systemSub');
 if(!toggle||!sub)return;
 toggle.setAttribute('aria-expanded',String(open));
 sub.hidden=!open;
}
function startSystem(){
 // Theme swatches
 const grid=$('themeGrid');
 if(grid){
  grid.replaceChildren(...THEMES.map(t=>{
   const btn=el('button','themeCard');
   btn.type='button';btn.dataset.themePick=t.id;
   const sw=el('div','themeSwatch');
   sw.style.background=t.bg;
   const bar=el('div','swCard');bar.style.background=t.card;
   const dot=el('span','swDot');dot.style.background=t.accent;
   const ln=el('span','swLine');ln.style.background=t.accent;
   bar.append(dot,ln);sw.append(bar);
   const txt=el('div','themeInfo');
   txt.append(el('strong','',t.name),el('small','',t.desc));
   btn.append(sw,txt);
   btn.onclick=()=>{localStorage.setItem(THEME_KEY,t.id);applyAppearance();syncThemeUI();renderHomeHealth();toast('Theme: '+t.name)};
   return btn;
  }));
 }
 if($('glowSwitch'))$('glowSwitch').onclick=()=>{
  const next=document.documentElement.dataset.glow==='off';
  localStorage.setItem(GLOW_KEY,next?'on':'off');
  applyAppearance();syncThemeUI();
 };
 if($('densitySwitch'))$('densitySwitch').onclick=()=>{
  const next=document.documentElement.dataset.density!=='compact';
  localStorage.setItem(DENSITY_KEY,next?'compact':'normal');
  applyAppearance();syncThemeUI();
 };
 syncThemeUI();
 const smallHeader=matchMedia('(max-width:560px)');
 const placeStatus=()=>{
  if(smallHeader.matches)document.querySelector('header .top').append($('live'));
  else document.querySelector('.poll').prepend($('live'));
 };
 placeStatus();
 smallHeader.addEventListener('change',placeStatus);
 const resetMenu=()=>setSystemMenu(!mobileNav.matches);
 resetMenu();
 mobileNav.addEventListener('change',resetMenu);
 document.addEventListener('keydown',e=>{
  if(e.key==='Escape'&&!$('systemSub').hidden&&mobileNav.matches){
   setSystemMenu(false);$('systemToggle').focus();
  }
 });
 function dismissMenu(e){
  if(mobileNav.matches&&!$('systemGroup').contains(e.target))setSystemMenu(false);
 }
 document.addEventListener('pointerdown',dismissMenu);
 document.addEventListener('focusin',dismissMenu);
 // System dropdown toggle
 if($('systemToggle'))$('systemToggle').onclick=()=>{
  const open=$('systemToggle').getAttribute('aria-expanded')!=='true';
  setSystemMenu(open);
 };
 // System info actions
 if($('sysRefresh'))$('sysRefresh').onclick=()=>loadSysInfo(true);
 if($('openProcs'))$('openProcs').onclick=openProcesses;
 if($('procRefresh'))$('procRefresh').onclick=refreshProcesses;
 if($('procClose'))$('procClose').onclick=()=>$('procDialog').close();
 // Log actions
 for(const b of document.querySelectorAll('[data-log]'))b.onclick=()=>loadLogs(b.dataset.log);
 if($('logRefresh'))$('logRefresh').onclick=()=>loadLogs(logSource);
 if($('logFilter'))$('logFilter').oninput=renderFilteredLogs;
 if($('logCopy'))$('logCopy').onclick=async()=>{
  try{await navigator.clipboard.writeText($('logOutput').textContent||'');toast('Log copied')}catch{toast('Select text to copy manually.')}
 };
 if($('logDownload'))$('logDownload').onclick=()=>{
  const url=URL.createObjectURL(new Blob([$('logOutput').textContent||''],{type:'text/plain'}));
  const a=el('a');a.href=url;a.download='fastmile-'+logSource+'.log';a.click();
  setTimeout(()=>URL.revokeObjectURL(url),3000);
 };
 renderDeviceDetails();
 renderHomeHealth();
 loadSysInfo(true);
 setInterval(()=>{
  if((pageName==='device'||(pageName==='overview'&&!paused))&&!document.hidden&&!document.querySelector('dialog[open]')&&Date.now()-sysLast>1900)loadSysInfo();
 },2000);
}
