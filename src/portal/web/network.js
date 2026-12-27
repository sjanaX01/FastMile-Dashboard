"use strict";
let radio=null,previousSample=null,pageName='overview',link=null,choice=null,networkWriting=false,reading=false,paused=false,timer,firstRead=true,preferredRadio='',lastGood=0;
const traces={LTE:{},NR:{}};
const modeNames=['Unknown','Auto','5G NSA','5G SA','4G only'];
const modeHints=['','Let the router choose','5G with a 4G anchor','Standalone 5G','Use LTE without 5G'];
const techName=s=>({NR5GSA:'5G SA',NR5GNSA:'5G NSA',LTE:'4G LTE'})[s]||s||'Searching';
const lockText=s=>({true:'Enabled',false:'Disabled'})[s]||'Unknown';
const timeText=()=>new Date().toLocaleTimeString([],{hour:'2-digit',minute:'2-digit',second:'2-digit'});
const duration=s=>{
 s=Math.floor(Number(s));
 if(!Number.isFinite(s)||s<=0)return '—';
 const d=Math.floor(s/86400),h=Math.floor(s%86400/3600),m=Math.floor(s%3600/60),sec=s%60;
 const parts=[];
 if(d)parts.push(d+'d');
 if(h||d)parts.push(h+'h');
 if(m||h||d)parts.push(m+'m');
 parts.push(sec+'s');
 return parts.join(' ');
};
const liveUptime=()=>radio?.Up>0?radio.Up+Math.max(0,Math.floor((Date.now()-lastGood)/1000)):0;
function facts(id,pairs){
 $(id).replaceChildren(...pairs.map(([name,value])=>{const box=el('div');box.append(el('small','',name),el('span','',value==null||value===''?'—':String(value)));return box}))
}
const motionAllowed=matchMedia('(prefers-reduced-motion: no-preference)');
let tabSlide;
function selectTab(name){
 const next=document.querySelector('[data-page="'+name+'"]'),line=$('tabLine');
 if(!next||!line)return;
 if(typeof SYSTEM_PAGES!=='undefined'&&SYSTEM_PAGES.includes(name)){
  if(!mobileNav.matches)setSystemMenu(true);
  if($('systemToggle'))$('systemToggle').setAttribute('data-active','true');
 }else if($('systemToggle')){
  $('systemToggle').removeAttribute('data-active');
 }
 if(next===line.parentElement)return;
 // Start from the visible position, even if another tab was tapped mid-slide.
 const move=motionAllowed.matches&&line.animate;
 const from=move&&line.getBoundingClientRect();
 tabSlide?.cancel();
 line.parentElement.removeAttribute('aria-current');
 next.setAttribute('aria-current','page');
 next.append(line);
 if(!from?.width)return;
 const to=line.getBoundingClientRect();
 const vertical=!mobileNav.matches;
 if(!vertical&&(next.closest('.navSub')||from.top<to.top-10))return;
 if(vertical&&to.height)tabSlide=line.animate([
  {transform:'translateY('+(from.top-to.top)+'px) scaleY('+(from.height/to.height)+')'},
  {transform:'none'}
 ],{duration:210,easing:'cubic-bezier(.2,.75,.2,1)'});
 else if(to.width)tabSlide=line.animate([
  {transform:'translateX('+(from.left-to.left)+'px) scaleX('+(from.width/to.width)+')'},
  {transform:'none'}
 ],{duration:210,easing:'cubic-bezier(.2,.75,.2,1)'})
}
function toPage(name){
 selectTab(name);
 if(mobileNav.matches)setSystemMenu(false);
 if(pageName==='sms'&&name!=='sms')leaveSMS();
 pageName=name;
 $('live').hidden=name!=='overview';
 if(name==='sms')loadSMS();
 if(name==='overview'&&!paused){pollTraffic();if(typeof loadSysInfo==='function')loadSysInfo(true)}
 document.querySelectorAll('.view').forEach(n=>n.hidden=n.id!==name);
 if(name==='network'){drawChanges();if(!radio||Date.now()-lastGood>4900)poll(true)}
 if(name==='device'){renderDevice();if(typeof loadSysInfo==='function')loadSysInfo(true)}
 if(name==='upgrade'&&typeof syncUpgradeMeta==='function')syncUpgradeMeta();
 if(name==='logs'&&typeof loadLogs==='function')loadLogs();
 if(name==='theme'&&typeof syncThemeUI==='function')syncThemeUI();
 if(name==='settings')loadSwitches();
 if(name==='profiles'&&!busy&&!reading){if(!state)refresh();else if(Date.now()-lastGood>4900)poll()}
 if(name==='overview'&&!paused&&(!radio||Date.now()-lastGood>4900))poll();
 const title=$(name).querySelector('h1');
 document.title=title.textContent+' · FastMile';
 title.tabIndex=-1;title.focus({preventScroll:true});
 window.scrollTo(0,0)
}
function graph(canvas,values,height=55){
 const points=values.slice(-36);
 canvas.replaceChildren();
 if(points.length<2)return;
 const a=Math.min(...points),b=Math.max(...points),range=b-a;
 const xy=points.map((v,i)=>[260*i/(points.length-1),range?height-4-(height-8)*(v-a)/range:height/2]);
 const line=document.createElementNS('http://www.w3.org/2000/svg','polyline');
 line.setAttribute('points',xy.map(([x,y])=>x.toFixed(1)+','+y.toFixed(1)).join(' '));line.setAttribute('vector-effect','non-scaling-stroke');canvas.append(line)
}
function collect(t){
 const delta=t.Time-previousSample?.Time;
 for(const k of ['LTE','NR']){
  if(!t[k].Band||previousSample?.[k].Band!==t[k].Band)traces[k]={};
  for(const f of ['RSRP','RSRQ','RSSI','SNR']){
   const v=t[k][f];const history=traces[k][f]??=[];
   if(v!==''&&Number.isFinite(Number(v))&&delta!==0){history.push(Number(v));if(history.length>36)history.shift()}
  }
 }
 previousSample=t
}
function renderSignal(){
 if(!radio)return;
 const available=['NR','LTE'].filter(key=>radio[key].Band||radio[key].RSRP);
 const primary=available[0]||(/NR|5G/i.test(radio.Tech||'')?'NR':'LTE');
 const k=available.includes(preferredRadio)?preferredRadio:primary;
 const r=radio[k],isNR=k==='NR';
 for(const x of ['NR','LTE']){
  const btn=$('choose'+x);
  btn.hidden=available.length<2;
  btn.setAttribute('aria-pressed',String(x===k));
 }
 $('singleRadio').hidden=available.length===2;
 put('singleRadio',available.length?(isNR?'5G':'LTE'):'No signal data');
 $('metrics').replaceChildren();
 for(const [f,title,unit] of [['RSRP','Signal power','dBm'],['RSRQ','Signal quality','dB'],['SNR','Signal to noise','dB'],['RSSI','Received power','dBm']]){
  const box=el('div'),measure=el('div','measure'),svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
  svg.setAttribute('viewBox','0 0 260 38');svg.setAttribute('preserveAspectRatio','none');
  svg.setAttribute('aria-hidden','true');graph(svg,traces[k][f]||[],38);
  measure.append(el('strong','',r[f]||'—'),el('span','',unit));box.append(el('small','',title+' · '+f),measure,svg);$('metrics').append(box)
 }
 facts('radioDetails',[['Band',r.Band],['Bandwidth',r.Width?.replace(/^([\d.]+)M$/,'$1 MHz')],['PCI',r.PCI],[isNR?'NR-ARFCN':'EARFCN',r.ARFCN],[isNR?'NCI':'LTE cell ID',r.Cell],[isNR?'gNB ID':'eNB ID',r.Station],['Tracking area',r.Area],['CQI / Rank',[r.CQI||'—',r.Rank||'—'].join(' / ')]]);
 // The connection indicator follows the primary radio even when inspecting the other band.
 const power=radio[primary].RSRP;
 const score=power?[ -125,-115,-105,-95,-85 ].filter(x=>Number(power)>=x).length:0;
 document.querySelector('.tower .reception').setAttribute('aria-label',power?score+' of 5 bars':'Signal unavailable');
 document.querySelectorAll('.reception').forEach(meter=>meter.querySelectorAll('rect').forEach((n,i)=>n.classList.toggle('lit',i<score)))
}
function renderDevice(){
 if(typeof renderDeviceDetails==='function')renderDeviceDetails();
 if($('export'))$('export').disabled=!radio
}
function present(t){
 collect(t);radio=t;showDataLine(t);
 const p=t.APNs?.find(a=>a.ConnectionState&&a.Services?.includes('INTERNET'))||t.APNs?.find(a=>a.ConnectionState)||t.APNs?.[0];
 const connected=!!t.DataSIM&&!(t.DataSIM==='USIM'&&state?.EID);
 put('connection',connected?'Data connected':t.RequestedSIM?'Data unconfirmed':t.Status==='Up'?'Radio up':'Data disconnected');
 $('connection').dataset.connected=String(connected);
 put('technology',techName(t.Tech));put('operator',t.Operator||state?.Carrier||'No operator');
 put('activeLine',[t.SIMType,t.SIMStatus,t.Combo||t.NR.Band||t.LTE.Band].filter(Boolean).join('  ·  ')||'Searching');
 facts('connectionDetails',[['Data APN',p?.AccessPointName],['Configured mode',modeNames[t.Access.AccessModeNo]],['Radio service',t.Service==='SRV'?'In service':t.Service],['Interface',t.Status],['Network (PLMN)',t.PLMN],['Roaming',t.Roaming],['IPv4',p?.IPv4Address],['IPv6',p?.IPv6Address]]);
 facts('quick',[['Data APN',p?.AccessPointName],['Network mode',modeNames[t.Access.AccessModeNo]],['Roaming',t.Roaming],['Router uptime',duration(liveUptime())]]);
 renderSignal();renderDevice();if(typeof renderHomeHealth==='function')renderHomeHealth();
 networkReading(t);
}
setInterval(()=>{
 if(!radio||radio.Up<=0||document.hidden||paused&&pageName==='overview')return;
 const u=duration(liveUptime());
 const q=$('quick')?.lastElementChild?.lastElementChild;
 if(q)q.textContent=u;
 const hw=$('sysUptime');
 if(hw)hw.textContent=u;
},1000);
function notice(id,s){$(id).textContent=s;$(id).hidden=!s}
function showLive(status){
 const current=paused?'paused':status;
 $('live').dataset.state=current;
 const label=({paused:'Paused',offline:'Offline',live:'Live',waiting:'Connecting…'})[current];
 if($('live').textContent!==label)put('live',label);
 $('live').title=status==='live'?'Last modem reading at '+timeText():'';
}
async function poll(manual=false){
 if(reading||networkWriting||busy||checking||document.hidden||$('dash').hidden||(!manual&&paused&&pageName==='overview'))return;
 reading=true;$('readNetwork').disabled=true;
 try{
  const t=await api('telemetry');
  if(!t.Status&&!t.Operator&&!t.Access?.AccessModeNo)throw Error('Modem unavailable');
  if(paused&&pageName==='overview'&&!manual&&!firstRead)return;
  lastGood=Date.now();present(t);
  notice('outage','');showLive('live')
 }catch(e){
  $('connection').dataset.connected='false';put('connection','Last known status');
  showDataLine(null);document.querySelectorAll('.netSignal .lit').forEach(n=>n.classList.remove('lit'));put('netLive','Connection unavailable · Refresh to retry');showLive('offline');notice('outage','Could not refresh. Any values shown are from the last successful reading.');
  if(pageName==='network')notice('networkNotice','Could not read the latest settings. Refresh to try again.')
 }finally{reading=false;$('readNetwork').disabled=false}
 if(firstRead||(!state&&pageName==='profiles')){firstRead=false;await refresh()}
 if(pageName==='settings')loadSwitches()
}
let bandRadio='5GSA';
const drafts=new Map();
const radioNames={'5GSA':'5G SA','5GNSA':'5G NSA',LTE:'4G LTE'};
const modeRadios={2:'5GNSA',3:'5GSA',4:'LTE'};
function internetAPNs(t){return (t?.APNs||[]).filter(p=>p.Services?.toUpperCase().includes('INTERNET'))}
function getAPN(){return internetAPNs(link).find(p=>p.APNInstanceID===Number($('instance').value))}
function editKey(action='mode'){
 if(action==='mode')return 'mode';
 return action==='apn'?'apn/'+$('instance').value:'bands/'+bandRadio
}
function savedValue(key,t=link){
 const [type,id]=key.split('/');
 if(type==='mode')return t?.Access.AccessModeNo||0;
 if(type==='apn')return internetAPNs(t).find(p=>p.APNInstanceID===Number(id))?.AccessPointName;
 return t?.Bands?.[id]
}
function displayValue(key,value){
 if(key==='mode')return modeNames[value]||'Unknown';
 return key.startsWith('bands/')?value?.split(',').join(', '):value
}
function changeDraft(value,action='mode'){
 const key=editKey(action),saved=savedValue(key);
 if(value===saved)drafts.delete(key);else drafts.set(key,value);
 drawChanges()
}
function validAPN(value){
 return value.length<=100&&!/^\d+\.\d+\.\d+\.\d+$/.test(value)&&value.split('.').every(part=>/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/i.test(part))
}
function pendingBandKeys(){
 return Array.from(drafts.keys()).filter(k=>k.startsWith('bands/'));
}
function drawChanges(){
 for(const b of document.querySelectorAll('[data-radio]'))b.classList.toggle('unsaved',drafts.has('bands/'+b.dataset.radio));
 for(const o of $('instance').options)o.textContent=o.dataset.label+(drafts.has('apn/'+o.value)?' · Edited':'');
 // Mode buttons state
 const modeSaved=savedValue('mode'),modeVal=drafts.get('mode')??modeSaved,modeAvail=!!modeSaved;
 for(const b of $('modes').children){
  b.setAttribute('aria-pressed',Number(b.dataset.mode)===modeVal);
  b.disabled=!modeAvail||networkWriting
 }
 // Band tools state
 const bKey=editKey('bands'),bSaved=savedValue(bKey),bVal=drafts.get(bKey)??bSaved,bAvail=!!bSaved;
 const count=bVal?bVal.split(',').length:0,total=$('bands').childElementCount;
 put('bandCount',!bAvail?'Bands unavailable':!count?'Select at least one band':count===1?'Lock to '+bVal:count+' of '+total+' selected');
 $('allBands').disabled=!bAvail||count===total||networkWriting;
 $('clearBands').disabled=!bAvail||!count||networkWriting;
 // Unified Mode + Bands save bar
 const modeChanged=drafts.has('mode');
 const bandKeys=pendingBandKeys().filter(k=>drafts.get(k)!==savedValue(k));
 const netChanged=modeChanged||bandKeys.length>0;
 const invalidBand=bandKeys.some(k=>!drafts.get(k));
 const currentSummary=[];
 if(link&&modeAvail)currentSummary.push('Mode · '+displayValue('mode',modeSaved));
 if(link&&bAvail)currentSummary.push(radioNames[bandRadio]+' · '+(bSaved?bSaved.split(',').length===total?'All bands':displayValue(bKey,bSaved):'Empty'));
 put('savedNet',!link?'Reading settings…':currentSummary.length?currentSummary.join('  ·  '):'Setting unavailable');
 const pendingParts=[];
 if(modeChanged)pendingParts.push('Mode → '+displayValue('mode',drafts.get('mode')));
 for(const k of bandKeys){
  const r=k.split('/')[1],v=drafts.get(k);
  if(v)pendingParts.push(radioNames[r]+' → '+displayValue(k,v));
 }
 notice('pendingNet',pendingParts.length?'New · '+pendingParts.join('  ·  '):'');
 $('discardNet').hidden=!netChanged;
 $('discardNet').disabled=networkWriting;
 const applying=$('networkControls').dataset.applying;
 put('reviewNet',applying==='net'||applying==='mode'||applying==='bands'?'Saving…':'Save');
 $('reviewNet').disabled=networkWriting||!netChanged||invalidBand||(!modeAvail&&!bAvail);
 // APN save bar
 const aKey=editKey('apn'),aSaved=savedValue(aKey),aChanged=drafts.has(aKey),aVal=drafts.get(aKey)??aSaved,aAvail=!!getAPN();
 const aInvalid=aChanged&&!validAPN(aVal);
 $('apn').setAttribute('aria-invalid',String(aInvalid));
 notice('apnError',aInvalid?(aVal?'Enter a valid APN using letters, numbers, dots and hyphens.':'Enter an APN name or choose a carrier preset.'):'');
 put('savedAPN',!link?'Reading settings…':!aAvail?'No editable data APN':'Current · '+(displayValue(aKey,aSaved)||'Empty'));
 notice('pendingAPN',aChanged&&aVal&&!aInvalid?'New · '+displayValue(aKey,aVal):'');
 $('discardAPN').hidden=!aChanged;
 $('discardAPN').disabled=networkWriting;
 put('reviewAPN',applying==='apn'?'Saving…':'Save');
 $('reviewAPN').disabled=networkWriting||!aChanged||!aAvail||!aVal||aInvalid
}
function drawAPN(){
 const p=getAPN(),value=drafts.get(editKey('apn'))??p?.AccessPointName??'';
 $('provider').disabled=$('apn').disabled=!p;
 $('apn').value=value;
 $('provider').value=Array.from($('provider').options).some(o=>o.value===value)?value:''
}
function drawBands(){
 const activeMode=drafts.get('mode')??link?.Access?.AccessModeNo??1;
 if(modeRadios[activeMode])bandRadio=modeRadios[activeMode];
 $('bandType').hidden=(activeMode!==1);
 put('bandsTitle',activeMode===1?'Band selection':radioNames[bandRadio]+' bands');
 const saved=link?.Bands?.[bandRadio],value=drafts.get(editKey('bands'))??saved??'';
 for(const b of document.querySelectorAll('[data-radio]'))b.setAttribute('aria-pressed',b.dataset.radio===bandRadio);
 $('bands').replaceChildren();
 for(const name of (link?.Allowed?.[bandRadio]||'').split(',').filter(Boolean)){
  const b=el('button','',name);
  b.setAttribute('aria-pressed',value.split(',').includes(name));
  b.disabled=!saved||networkWriting;
  b.onclick=()=>{b.setAttribute('aria-pressed',b.getAttribute('aria-pressed')!=='true');readBands()};
  $('bands').append(b)
 }
}
function readBands(){
 changeDraft(Array.from($('bands').querySelectorAll('[aria-pressed=true]')).map(n=>n.textContent).join(','),'bands')
}
function drawEditor(){
 drawBands();
 drawAPN();
 drawChanges()
}
function syncSettings(){
 if(!radio)return;
 const rows=internetAPNs(radio),previous=$('instance').value;
 const simChanged=link&&link.SIMType!==radio.SIMType;
 let conflict=false;
 for(const [key,value] of drafts){
  const latest=savedValue(key,radio);
  if(simChanged||latest!==savedValue(key)||latest===value){
   drafts.delete(key);
   if(latest!==value)conflict=true
  }
 }
 if(conflict)notice('networkNotice','The router settings changed. Check the new values before editing again.');
 if(!link||simChanged)bandRadio=modeRadios[radio.Access.AccessModeNo]||'5GSA';
 link=radio;
 $('instance').replaceChildren();
 for(const p of rows){
  const o=el('option');o.dataset.label='#'+p.APNInstanceID+' · '+(p.ConnectionState?'Connected':'Disconnected');o.value=p.APNInstanceID;
  o.selected=p.ConnectionState;$('instance').append(o)
 }
 if(!simChanged&&rows.some(p=>String(p.APNInstanceID)===previous))$('instance').value=previous;
 $('instanceField').hidden=rows.length<2;
 drawEditor()
}
function networkReading(t){
 const live=t.Status==='Up'&&internetAPNs(t).some(p=>p.ConnectionState);
 put('netLive',[t.Operator||'No operator',techName(t.Tech),t.Combo||t.NR.Band||t.LTE.Band,t.RequestedSIM&&!t.DataSIM?'Data unconfirmed':live?'Data connected':'Data offline'].filter(Boolean).join('  ·  '));
 // Keep focus, text selection and unsaved edits intact during telemetry updates.
 const config=r=>JSON.stringify([r.SIMType,r.Access.AccessModeNo,r.Bands,r.Allowed,internetAPNs(r).map(p=>[p.APNInstanceID,p.AccessPointName,p.ConnectionState])]);
 if(!link||config(link)!==config(t))syncSettings()
}
function startEditors(){
 for(let i=1;i<=4;i++){
  const b=el('button');b.dataset.mode=i;b.disabled=true;
  b.append(el('strong','',modeNames[i]),el('small','',modeHints[i]));
  b.onclick=()=>{
   if(modeRadios[i])bandRadio=modeRadios[i];
   changeDraft(i,'mode');
   drawEditor()
  };$('modes').append(b)
 }
 $('instance').onchange=drawEditor;
 $('provider').onchange=()=>{
  $('apn').value=$('provider').value;
  if(!$('apn').value)$('apn').focus();
  changeDraft($('apn').value,'apn')
 };
 $('apn').oninput=()=>{$('provider').value='';changeDraft($('apn').value.trim(),'apn')};
 for(const b of document.querySelectorAll('[data-radio]'))b.onclick=()=>{bandRadio=b.dataset.radio;drawEditor()};
 for(const id of ['allBands','clearBands'])$(id).onclick=()=>{
  for(const b of $('bands').children)b.setAttribute('aria-pressed',id==='allBands');
  readBands()
 };
 $('discardNet').onclick=()=>{
  drafts.delete('mode');
  for(const k of pendingBandKeys())drafts.delete(k);
  if(modeRadios[savedValue('mode')])bandRadio=modeRadios[savedValue('mode')];
  drawEditor()
 };
 $('reviewNet').onclick=()=>review('net');
 $('discardAPN').onclick=()=>{drafts.delete(editKey('apn'));drawEditor()};
 $('reviewAPN').onclick=()=>review('apn');
 drawChanges()
}
function review(action){
 if(networkWriting||busy||(!link&&action!=='reboot')){toast('Wait for the current reading to finish.');return}
 let title,warning,rows=[],reqs=[];
 const reboot=action==='reboot';
 if(reboot){
  reqs=[{Action:'reboot',Confirm:'REBOOT'}];
  title='Restart router?';
  warning='This will disconnect everyone using the router for a few minutes.'
 }else if(action==='net'){
  if($('reviewNet').disabled)return;
  if(drafts.has('mode')){
   const prev=String(savedValue('mode')),next=String(drafts.get('mode'));
   reqs.push({Action:'mode',Confirm:'APPLY',Previous:prev,Value:next});
   rows.push(['Mode',displayValue('mode',prev)+' → '+displayValue('mode',next)])
  }
  for(const k of pendingBandKeys()){
   const r=k.split('/')[1],prev=String(savedValue(k)),next=String(drafts.get(k));
   if(!next||next===prev)continue;
   reqs.push({Action:'bands',Target:r,Confirm:'APPLY',Previous:prev,Value:next});
   rows.push([radioNames[r]+' bands',displayValue(k,next)])
  }
  if(!reqs.length)return;
  title=reqs.length>1?'Save network mode & bands?':reqs[0].Action==='mode'?'Change network mode?':'Change '+radioNames[reqs[0].Target]+' bands?';
  warning=reqs.some(q=>q.Action==='bands')?'If these bands have no coverage, you may lose service. Reconnect over LAN and select all bands to undo the restriction.':'Mobile data may briefly disconnect. Choose Auto to let the router find service again.'
 }else if(action==='apn'){
  const key=editKey('apn');
  if($('reviewAPN').disabled||!drafts.has(key))return;
  const prev=String(savedValue(key)),next=String(drafts.get(key)),inst=getAPN().APNInstanceID;
  reqs=[{Action:'apn',Instance:inst,Confirm:'APPLY',Previous:prev,Value:next}];
  title=$('instance').length>1?'Change APN for connection #'+inst+'?':'Change data APN?';
  warning='An incorrect APN can disconnect mobile data and carrier management. Save your current APN before continuing.';
  rows=[['Current',prev||'Empty'],['New',next]]
 }
 choice=reqs;put('settingTitle',title);put('settingWarning',warning);
 $('diff').hidden=reboot;if(!reboot)facts('diff',rows);
 $('rebootConfirm').hidden=!reboot;$('restartWord').value='';$('applySetting').disabled=reboot;put('applySetting',reboot?'Restart router':'Save');$('settingsDialog').showModal()
}
async function commit(event){
 event.preventDefault();if(!choice||networkWriting||$('applySetting').disabled)return;
 const reqs=Array.isArray(choice)?choice:[choice];choice=null;$('settingsDialog').close();
 const isReboot=reqs[0].Action==='reboot';
 const target=isReboot?'deviceNotice':'networkNotice';
 networkWriting=true;if(isReboot)showHardware();notice(target,'Waiting for confirmation from the router…');$(target).scrollIntoView({block:'nearest'});
 if(!isReboot){$('networkControls').dataset.applying=reqs.length>1?'net':reqs[0].Action;$('networkControls').inert=true;$('readNetwork').disabled=true;drawChanges()}
 try{
  while(reading||busy)await new Promise(resolve=>setTimeout(resolve,150));
  let last=null;
  for(const q of reqs){
   last=await api('settings',q);
   if(!last.OK)break
  }
  notice(target,last.Message);toast(last.OK?'Request confirmed':'Check the current setting')
 }catch{notice(target,'No confirmation received. Refresh and verify the setting before trying again.')}
 finally{
  networkWriting=false;if(isReboot)showHardware();if(!isReboot){try{await poll(true)}finally{delete $('networkControls').dataset.applying;$('networkControls').inert=false;$('readNetwork').disabled=false;drawChanges()}}
 }
}
function exportSettings(){
 if(!radio)return;
 const data={saved:new Date().toISOString(),model:state?.Model,firmware:state?.Version,mode:radio.Access,bands:radio.Bands,apns:(radio.APNs||[]).map(({APNInstanceID,AccessPointName,Services,WorkMode,IPv4,IPv6,MTUSize})=>({APNInstanceID,AccessPointName,Services,WorkMode,IPv4,IPv6,MTUSize}))};
 data.device={manufacturer:state?.Manufacturer,hardware:state?.Hardware,productClass:state?.Class,uptime:radio.Up,lan:state?.LAN,firewallInputPolicy:state?.Firewall};
 data.cellular={operator:radio.Operator,technology:radio.Tech,interface:radio.Netdev,radioStatus:radio.Status,slot:radio.SIMType,simStatus:radio.SIMStatus,preferredSlot:state?.Preference,operatorLock:state?.OperatorLock,lte:radio.LTE,nr:radio.NR};
 const url=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}));const a=el('a');a.href=url;a.download='fastmile-network-settings.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),3000)
}
function startNetwork(){
 for(const b of document.querySelectorAll('[data-page],[data-jump]'))b.onclick=()=>toPage(b.dataset.page||b.dataset.jump);
 startEditors();
 for(const k of ['LTE','NR'])$('choose'+k).onclick=()=>{preferredRadio=k;renderSignal()};
 $('pause').onclick=()=>{
  paused=!paused;
  put('pauseText',paused?'Resume':'Pause');
  $('pause').setAttribute('aria-pressed',paused);
  showLive('waiting');
  put('rateStatus',paused?'Live updates paused':'Collecting traffic samples…');
  if(!paused){poll();pollTraffic();loadSysInfo(true)}
 };
 $('readNetwork').onclick=()=>{notice('networkNotice','');poll(true)};
 $('export').onclick=exportSettings;
 $('dismiss').onclick=()=>$('settingsDialog').close();$('restartWord').oninput=()=>$('applySetting').disabled=$('restartWord').value!=='REBOOT';
 $('settingsForm').onsubmit=commit;
 startSwitches();if(typeof startSystem==='function')startSystem();startTraffic();
 const run=()=>{if(pageName!=='settings'&&pageName!=='sms'&&!document.querySelector('dialog[open]'))poll(pageName==='profiles')};
 document.addEventListener('visibilitychange',run);timer=setInterval(run,5000);renderDevice();poll()
}
