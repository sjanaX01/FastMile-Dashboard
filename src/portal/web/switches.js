"use strict";
let hw=null,checking=false,switchChoice=null,deadline=0,watchingUSB=false,refreshed=0;
function switchView(id,state,blocked=false){
 const button=$(id);
 button.setAttribute('aria-checked',String(state==='on'));
 button.querySelector('span').textContent=state==='on'?'On':state==='off'?'Off':'—';
 button.disabled=blocked||networkWriting||!['on','off'].includes(state);
}
function rememberTrial(ms){
 deadline=ms;watchingUSB=!!ms;
 if(ms)sessionStorage.setItem('usbTrial',String(ms));else sessionStorage.removeItem('usbTrial');
}
function showHardware(){
 const pending=!!hw?.Pending||watchingUSB;
 put('sessionLink',hw?'Connected via '+({'USB-C':'USB-C',Ethernet:'Ethernet'}[hw.Link]||'LAN'):'Connection unknown');
 const speed=hw?.Speed==='high-speed'?'High speed':hw?.Speed;
 const details=hw?.USB==='off'?(hw.Persistent?'Off after reboot':'Off until reboot'):
 hw?.State==='configured'?'USB device connected'+(speed?' · '+speed:''):hw?.USB==='on'?'Ready for a USB connection':'Port state unavailable';
 put('usbDetails',pending?'Waiting for confirmation':details);
 put('roamDetails',hw?.RoamingStatus?'Current status · '+hw.RoamingStatus:'Status unavailable');
 switchView('usbSwitch',hw?.USB,pending);
 put('ipaDetails',hw?.IPADetail||'Checking service…');
 switchView('ipaSwitch',hw?.IPA,pending);
 switchView('roamingSwitch',hw?.Roaming,pending);
 switchView('restart','off',pending||!hw);
 $('rebootNow').disabled=$('restart').disabled;
 $('usbTrial').hidden=!pending;
 $('readSwitches').disabled=networkWriting||checking;
 if(pending){
  const valid=hw?.Pending&&hw.Link==='Ethernet'&&hw.USB==='off'&&deadline>Date.now()&&Date.now()-refreshed<10000;
  $('keepUSB').disabled=networkWriting||!valid;
  $('keepBoot').disabled=networkWriting||!valid;
  $('restoreUSB').disabled=networkWriting||!hw?.Pending;
  put('recoveryHelp',valid?'Your Ethernet connection is verified. Keep USB off or restore it now.':'Connect over Ethernet and reopen Advance settings to keep USB off. Otherwise USB data will be restored automatically.');
  showTime()
 }else $('keepBoot').checked=false
}
function showTime(){
 if(!watchingUSB)return;
 const left=Math.ceil((deadline-Date.now())/1000);
 put('recoveryTime',left>0?'USB data restores in '+left+' s':'Checking USB recovery…');
 if(left<=0){$('keepUSB').disabled=true;$('keepBoot').disabled=true}
}
async function loadSwitches(){
 if(checking||networkWriting||busy||reading||document.hidden||pageName!=='settings')return;
 checking=true;$('readSwitches').disabled=true;
 try{
  const next=await api('hardware');
  const ended=watchingUSB&&!next.Pending;
  hw=next;refreshed=Date.now();rememberTrial(hw.Pending?Date.now()+hw.Seconds*1000:0);
  if(ended)notice('deviceNotice',hw.USB==='on'?'USB-C data is back on.':'USB-C data is off.');
  else if($('deviceNotice').dataset.retry==='yes')notice('deviceNotice','');
  $('deviceNotice').dataset.retry='no'
 }catch{
  hw=null;$('deviceNotice').dataset.retry='yes';
  notice('deviceNotice','Router unavailable. Reconnect over Ethernet to check the latest settings.')
 }finally{checking=false;showHardware()}
}
function reviewSwitch(action){
 if(!hw||networkWriting||hw.Pending)return;
 const [title,key]=({ipa:['IPA download offload','IPA'],usb:['USB-C data','USB'],roaming:['data roaming','Roaming']})[action];
 const current=hw[key];
 if(!['on','off'].includes(current))return;
 const off=current==='on',trial=action==='usb'&&off;
 const descriptions={
  ipa:off?'Ethernet may disconnect as the router returns to tagged VLAN 1999. Keep a USB connection available.':'FullSpeed will enable both LAN ports and disable the carrier tunnel. The router may restart.',
  usb:trial?'Turning off USB data also disables password recovery. Confirm over Ethernet within 90 seconds or USB will turn back on. This does not switch off power.':'The existing USB network connection will be restored, including after reboot.',
  roaming:off?'Mobile data may disconnect while roaming. The router currently reports '+(hw.RoamingStatus||'unknown status')+'.':'Your carrier may charge for data on a roaming network.'
 };
 switchChoice={Action:action,Previous:current,Value:off?'off':'on',Confirm:trial?'USB OFF':'APPLY'};
 put('settingTitle','Turn '+(off?'off ':'on ')+title+'?');
 put('settingWarning',descriptions[action]);
 $('diff').hidden=false;facts('diff',[['Current',off?'On':'Off'],['New',off?'Off':'On']]);
 $('rebootConfirm').hidden=true;
 $('applySetting').disabled=false;
 put('applySetting',trial?'Start 90-second trial':off?'Turn off':'Turn on');
 $('settingsDialog').showModal()
}
async function applySwitch(q){
 if(networkWriting||!q)return;
 networkWriting=true;
 const trial=q.Action==='usb'&&q.Value==='off';
 if(trial)rememberTrial(Date.now()+90000);
 showHardware();
 notice('deviceNotice',trial?'Switching USB off. Reconnect over Ethernet if this page stops responding.':'Applying setting…');
 try{
  while(checking||busy||reading)await new Promise(resolve=>setTimeout(resolve,100));
  const request=api('control',q);
  const result=await Promise.race([request,new Promise((_,reject)=>setTimeout(reject,trial?5500:22000))]);
  if(result.OK&&(q.Action==='keepUSBOff'||(q.Action==='usb'&&q.Value==='on')))rememberTrial(0);
  notice('deviceNotice',result.Message);
 }catch{
  notice('deviceNotice',trial?'Reconnect over Ethernet and open Advance settings to confirm. Otherwise USB will return automatically.':'Could not verify the change. Refresh before retrying.')
 }finally{
  networkWriting=false;if(pageName==='network')drawChanges();hw=null;showHardware();await loadSwitches()
 }
}
function startSwitches(){
 for(const name of ['usb','roaming','ipa'])$(name+'Switch').onclick=()=>reviewSwitch(name);
 $('readSwitches').onclick=loadSwitches;
 const upFile=$('updateFile'),upBtn=$('uploadUpdate');
 if(upFile&&upBtn){
  upFile.onchange=()=>{upBtn.disabled=!upFile.files?.length;put('updateStatus',upFile.files?.length?'Ready: '+upFile.files[0].name:'')};
  upBtn.onclick=async()=>{
   const file=upFile.files?.[0];
   if(!file||upBtn.disabled)return;
   if(file.size>20*1024*1024){put('updateStatus','File is larger than 20 MiB.');return}
   upBtn.disabled=true;upFile.disabled=true;put('updateStatus','Uploading and verifying…');
   try{
    const res=await fetch('/api/update',{method:'POST',headers:{'Content-Type':'application/octet-stream','X-Portal':'1'},body:file,cache:'no-store'});
    const data=await res.json().catch(()=>({OK:false,Message:'Unexpected server response.'}));
    if(!res.ok||!data.OK){put('updateStatus',data.Message||'Update failed.');upBtn.disabled=false;upFile.disabled=false;return}
    put('updateStatus','Update installed. Restarting dashboard…');
    toast('Dashboard updated. Reloading…');
    setTimeout(()=>location.reload(),4500)
   }catch{
    put('updateStatus','Upload failed or connection dropped. Refresh to check.');
    upBtn.disabled=false;upFile.disabled=false
   }
  }
 }
 $('keepUSB').onclick=()=>applySwitch({Action:'keepUSBOff',Confirm:'KEEP',Previous:'off',Value:$('keepBoot').checked?'persist':'until-reboot'});
 $('restoreUSB').onclick=()=>applySwitch({Action:'usb',Previous:hw?.USB,Value:'on',Confirm:'APPLY'});
 const form=$('settingsForm');
 form.onsubmit=event=>{
  if(!switchChoice){commit(event);return}
  event.preventDefault();const q=switchChoice;switchChoice=null;$('settingsDialog').close();applySwitch(q)
 };
 $('settingsDialog').addEventListener('close',()=>{
  switchChoice=null;showHardware()
 });
 $('rebootNow').onclick=$('restart').onclick=()=>{review('reboot');if($('settingsDialog').open)switchView('restart','on')};
 const saved=Number(sessionStorage.getItem('usbTrial'));
 if(saved&&saved>Date.now()-60000){rememberTrial(saved);toPage('settings')}
 setInterval(()=>{
  showTime();
  if(pageName==='settings'&&!document.querySelector('dialog[open]')&&Date.now()-refreshed>(watchingUSB?2200:12000))loadSwitches()
 },1000)
}
