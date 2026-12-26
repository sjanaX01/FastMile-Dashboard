"use strict";
const $=id=>document.getElementById(id);
const put=(id,value)=>{$(id).textContent=value||'Unavailable'};
let state=null,busy=false,pending=null,toastTimer,idle;
const actions={enable:'Enable',disable:'Disable',delete:'Delete',install:'Install'};
const icon='<svg viewBox="0 0 24 24"><rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 5V3H5a2 2 0 0 0-2 2v10h2"/></svg>';
function toast(txt){put('toast',txt);$('toast').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>$('toast').hidden=true,2600)}
function feedback(txt){$('feedback').textContent=txt;$('feedback').hidden=!txt}
function el(tag,cls,txt){const n=document.createElement(tag);if(cls)n.className=cls;if(txt)n.textContent=txt;return n}
function signedIn(ok){
 clearTimeout(idle);$('login').hidden=true;$('account').hidden=true;$('dash').hidden=false;
 startNetwork()
}
async function api(path,data={}){
 const response=await fetch('/api/'+path,{method:'POST',headers:{'Content-Type':'application/json','X-Portal':'1'},body:JSON.stringify(data),cache:'no-store'});
 if(response.status===401){
  if(path==='login')throw Error('Incorrect password. Please try again.');
  if(path==='password')throw Error('Check your current password or sign in again.');
  if(path==='session')return false;location.reload();throw Error('Sign in again.')
 }
 if(path==='setup'||path==='reset'){
  if(response.status===403)throw Error('USB-C connection not detected. Use a data cable, disconnect Ethernet and Wi-Fi, then try again.');
  if(response.status===409)throw Error('Setup status changed. Reload this page.');
 }
 if(response.status===422)throw Error('Choose a different password.');
 if(response.status===503)throw Error('Another sign-in is in progress. Try again shortly.');
 if(response.status===429)throw Error('Please wait one minute before trying again.');
 if(response.status===409)throw Error('Another modem check is running. Try again shortly.');
 if(!response.ok)throw Error('The router could not complete this request.');
 return response.status===204?true:response.json()
}
function copyValue(key){return key==='EID'?state?.EID||state?.StoredEID:state?.[key]}
function showDataLine(t){
 const names={USIM:'Physical SIM',ESIM:'eSIM'};
 const active=t?.DataSIM==='USIM'&&state?.EID?'':t?.DataSIM;
 const chosen=names[t?.RequestedSIM];
 for(const [id,kind] of [['physical','USIM'],['embedded','ESIM']]){
  $(id).setAttribute('aria-pressed',String(active===kind))
 }
 put('slotTitle',names[active]?[t.Operator||state?.Carrier,names[active],'Data connected'].filter(Boolean).join(' · '):chosen?chosen+' selected · Data unconfirmed':'Mobile data unconfirmed');
 put('slotHint',names[active]?'Choose which SIM supplies mobile data. Switching disconnects the current line. The boot preference stays unchanged.':chosen?'Wait for registration. If data stays offline, check the carrier APN and network mode or select the other SIM.':'Choose a data SIM. Keep both installed and connect over LAN or USB during a switch.');
}
function updateIds(){
 const live=!!state?.EID;
 put('eid',copyValue('EID'));put('iccid',state?.ICCID);
 put('eidLabel',!live&&state?.StoredEID?'Saved eSIM chip ID (EID)':'eSIM chip ID (EID)');
 put('readerStatus',live?'eSIM reader connected':'eSIM reader unavailable');
 showDataLine(Date.now()-lastGood<12000?radio:null);
 document.querySelectorAll('[data-copy]').forEach(n=>n.disabled=!copyValue(n.dataset.copy));
 put('source',state?.ProfileSource||'Unavailable');
 $('profileNote').hidden=!state?.ProfileWarning;
 if(state?.ProfileWarning)put('profileNote','Nokia’s profile manager returned '+state.ProfileWarning+'. The router configuration and active SIM agree on this list. The modem may still reject changes.');
 facts('simFacts',[['Mobile number',state?.Phone||'Not reported by the SIM'],['Current carrier',state?.Carrier||radio?.Operator],['Modem-reported SIM',state?.SIMType==='USIM'?'Physical SIM (USIM)':state?.SIMType],['SIM status',state?.SIMStatus],['Preferred slot',({USIM:'Physical SIM',ESIM:'eSIM'})[state?.Preference]||state?.Preference],['Selection mode',state?.Mode],['Operator lock',lockText(state?.OperatorLock)],['Firmware',state?.Version]]);
 renderDevice()
}
function message(title,body,code){
 const box=el('div','empty'),image=el('div','empty-icon');
 image.innerHTML='<svg viewBox="0 0 24 24"><rect x="4" y="3" width="16" height="18" rx="4"/><path d="M12 8v5m0 3v.15"/></svg>';
 box.append(image,el('h3','',title),el('p','',body));if(code)box.append(el('span','tag',code));$('list').replaceChildren(box)
}
function profileRows(){
 $('list').replaceChildren();const problem=state.Error;
 $('help').hidden=false;
 if(problem){
 if(state.InstallOnly){
  message('Profile list unavailable','Nokia can read this chip but cannot list its profiles. You can request a download with Add eSIM. The chip may reject it. Enabling, disabling and deleting remain unavailable.',problem);return
 }
 if(state.SIMType==='USIM'&&!state.EID){
  message('Connect the eSIM reader','Select eSIM above to access the chip without removing your physical SIM. Select Physical SIM to return.',problem);return
 }
 const text=problem==='FORMAT'?'Nokia returned an unfamiliar profile format. No changes can be made until the list is verified.':problem==='0x2003'?'Nokia rejected the list request and its configuration could not verify the profiles. Add and edit are paused. Refresh to retry.':'The router could not read the installed profiles. Refresh to try again.';
 message('Profile list unavailable',text,problem==='0x2003'?'0x2003 · LPA_ERROR_INVALID_SW':problem);return
 }
 if(!state.Profiles?.length){message('No profiles installed','Use Add eSIM with an activation code from your carrier.');return}
 for(const p of state.Profiles){
 const row=el('div','row'),info=el('div'),controls=el('div','rowbuttons'),enabled=p.State==='enabled';
 info.append(el('strong','',p.Name||'eSIM profile'),el('code','','ICCID '+p.ICCID));
 controls.append(el('span','pill'+(enabled?' active':''),enabled?'Enabled':'Disabled'));
 for(const action of enabled?['disable']:['enable','delete']){
 const b=el('button','',''+actions[action]);b.disabled=busy;b.onclick=()=>openConfirm(action,p);controls.append(b)}
 row.append(info,controls);$('list').append(row)
 }
}
function setBusy(v){
 busy=v;$('refresh').disabled=v;$('add').disabled=v||!state;
 $('physical').disabled=v;
 $('embedded').disabled=v||state?.Mode!=='Adaptive';
 $('add').title=!state?.EID?'Connect the eSIM reader':state?.Error&&!state?.InstallOnly?'View setup steps':'Install an eSIM profile';
 for(const b of document.querySelectorAll('.row button'))b.disabled=v;
}
async function refresh(keep=false){
 if(busy||networkWriting)return;setBusy(true);if(!keep)feedback('');put('stamp','Reading router…');
 if(!state)message('Checking the eSIM','Reading SIM information from the Nokia modem.');
 try{
 state=await api('status');
 put('model','Nokia '+(state.Model||'FastMile'));
 put('stamp','Checked '+new Date().toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'}));updateIds();profileRows()
 }catch(e){
 state=null;updateIds();
 put('stamp','Check failed');message('Router unavailable',e.message+' Reconnect to your LAN and refresh.')
 }finally{setBusy(false)}
}
function openConfirm(action,p){
 if(busy||networkWriting||!state||(state.Error&&!(action==='install'&&state.InstallOnly)))return;
 const adding=action==='install',suffix=adding?'INSTALL':p.ICCID.slice(-4);
 pending={action,iccid:p?.ICCID||'',suffix,target:adding?state.EID:''};
 $('confirm').reset();$('installFields').hidden=!adding;$('code').required=adding;
 $('check').inputMode=adding?'text':'numeric';$('check').maxLength=suffix.length;
 put('context',adding?'Nokia FastMile':'ICCID ending '+suffix);
 put('title',actions[action]+' profile?');put('apply',actions[action]+' profile');
 put('warning',({
 enable:'This can switch the active subscription and interrupt mobile data. Your carrier must allow the profile.',
 disable:state.ProfileWarning?'This is your working connection. If you disable it, mobile data may stop and the profile manager error may prevent re-enabling it here. Have a recovery plan first.':'If this profile carries your connection, mobile data may stop until another profile is enabled.',
 delete:'This permanently removes the disabled profile from the chip. You may need a new activation code from the carrier to reinstall it.',
 install:(state.Error||state.ProfileWarning?'Nokia rejected the profile list. You may be unable to activate a new profile. A one-time code could be consumed. ':'')+'This downloads without enabling. Check internet access and carrier approval first.'
 })[action]);
 put('checkLabel',adding?'Type INSTALL to confirm':'Enter the last four digits of the ICCID');
 $('apply').disabled=true;$('modal').showModal();$(adding?'code':'check').focus()
}
function reviewSlot(target){
 if(busy||networkWriting||reading||checking)return toast('Wait for the current reading to finish.');
 const embedded=target==='ESIM';
 $('confirm').reset();pending={action:'slot',suffix:'SWITCH',target,iccid:''};
 $('installFields').hidden=true;$('code').required=false;
 put('context','SIM selection');put('title',embedded?'Switch to eSIM?':'Switch to physical SIM?');
 put('warning','Mobile data will disconnect. Stay connected over LAN or USB. '+(embedded?'The embedded profile may have no data service. Select Physical SIM here to return.':'Keep the physical card inserted.')+' This does not change any profiles or the boot preference.');
 put('checkLabel','Type SWITCH to confirm');$('check').maxLength=6;$('check').inputMode='text';
 put('apply','Switch SIM');$('apply').disabled=true;$('modal').showModal();$('check').focus()
}
$('physical').onclick=()=>reviewSlot('USIM');
$('embedded').onclick=()=>reviewSlot('ESIM');
$('confirm').oninput=()=>{$('apply').disabled=$('check').value!==pending?.suffix||(pending?.action==='install'&&!$('code').value.trim())};
$('cancel').onclick=()=>$('modal').close();
$('modal').onclose=()=>{$('confirm').reset();pending=null};
$('confirm').onsubmit=async e=>{
 e.preventDefault();if(busy||!pending||$('apply').disabled)return;
 const payload={Action:pending.action,Target:pending.target,ICCID:pending.iccid,Confirm:$('check').value,Code:$('code').value.trim()};
 $('modal').close();setBusy(true);feedback('Waiting for Nokia to confirm the change. Keep this tab open.');
 try{const result=await api('change',payload);feedback(result.Message)}catch(e){feedback('Change unconfirmed. Check the current state before trying again.')}
 finally{payload.Code='';setBusy(false);if(payload.Action==='slot'){lastGood=0;showDataLine(null);$('feedback').scrollIntoView({block:'nearest'})}await refresh(true);if(payload.Action==='slot')await poll(true)}
};
$('refresh').onclick=()=>refresh();
$('add').onclick=()=>{
 if(!state?.EID&&state?.Mode==='Adaptive'){reviewSlot('ESIM');return}
 if(!state?.EID||(state?.Error&&!state.InstallOnly)){
  $('help').open=true;$('help').querySelector('summary').focus();$('list').scrollIntoView({block:'start'});return
 }
 openConfirm('install')
};

for(const n of document.querySelectorAll('[data-copy]')){
 n.innerHTML=icon;n.onclick=async()=>{try{await navigator.clipboard.writeText(copyValue(n.dataset.copy));toast(n.dataset.copy+' copied')}catch{toast('Select the ID to copy it manually.')}}
}
$('reveal').onclick=()=>{const hide=$('password').type==='text';$('password').type=hide?'password':'text';put('reveal',hide?'Show':'Hide')};
function passwordProblem(value){
 const size=[...value].length;
 if(size<6)return 'Enter at least 6 characters.';
 if(size>128)return 'Enter no more than 128 characters.';
 if(!value.trim())return 'Use more than just spaces.';
 return ''
}
function authMode(mode){
 const login=mode==='login',first=mode==='setup';
 $('login').dataset.mode=mode;
 put('authTitle',login?'Sign in':first?'Create a password':'Reset password');
 $('authHelp').hidden=login;
 $('authHelp').textContent=login?'':'Connect directly to the router by USB-C. '+(first?'Choose a password for this dashboard.':'Saving signs out all other devices.');
 put('passwordLabel',login?'Dashboard password':'New password');
 $('password').autocomplete=login?'current-password':'new-password';
 $('password').value='';$('password').type='password';put('reveal','Show');
 put('authSubmit',login?'Sign in':first?'Create password':'Reset password');
 $('forgot').hidden=first;put('forgot',login?'Forgot password?':'Back to sign in');
 $('loginmsg').textContent='';$('password').focus()
}
$('forgot').onclick=()=>authMode($('login').dataset.mode==='login'?'reset':'login');
$('signin').onsubmit=async e=>{
 e.preventDefault();
 const button=e.currentTarget.querySelector('.primary'),mode=$('login').dataset.mode;
 if(button.disabled)return;
 const password=$('password').value,login=mode==='login';
 const problem=login?'':passwordProblem(password);
 if(problem)return put('loginmsg',problem);
 button.disabled=$('forgot').disabled=true;$('loginmsg').textContent='';
 try{
  await api(mode,login?{Password:password}:{NewPassword:password});
  signedIn(true);
  if(!login)toast('Dashboard password saved.')
 }catch(error){put('loginmsg',error.message)}finally{button.disabled=$('forgot').disabled=false}
};
$('changePassword').onclick=()=>{
 $('passwordForm').reset();$('passwordError').textContent='';
 $('passwordDialog').showModal();$('current').focus()
};
$('closePassword').onclick=()=>$('passwordDialog').close();
$('passwordDialog').oncancel=e=>{if($('savePassword').disabled)e.preventDefault()};
$('passwordDialog').onclose=()=>$('passwordForm').reset();
$('passwordForm').onsubmit=async e=>{
 e.preventDefault();
 const previous=$('current').value,next=$('newPassword').value;
 const problem=passwordProblem(next);
 if(problem)return put('passwordError',problem);
 if(next!==$('repeatPassword').value)return put('passwordError','The new passwords do not match.');
 if(previous===next)return put('passwordError','Choose a different password.');
 $('passwordError').textContent='';$('savePassword').disabled=$('closePassword').disabled=true;
 put('savePassword','Saving…');
 try{
  await api('password',{Password:previous,NewPassword:next});
  sessionStorage.setItem('passwordUpdated','yes')
  location.reload()
 }catch(err){put('passwordError',err.message)}
 finally{put('savePassword','Save password');$('savePassword').disabled=$('closePassword').disabled=false}
};
$('logout').onclick=async()=>{try{await api('logout');location.reload()}catch{toast('Sign out failed. Reconnect and try again.')}};
signedIn(true);
