"use strict";
let inbox=null, smsEpoch=0, smsPending=false, smsRetry, selectedThread='', readPending=false;
let resumeThread=null;
const threadKey=m=>m.Thread||m.Sender||String(m.ID);
const labelFor=m=>m.Name||m.Sender||'Unknown sender';
// Hide only the short transport tag seen on these SMS. Preserve the source
// text for read-status verification and never alter the modem's stored copy.
function displaySMS(body=''){
 const text=body.replace(/^\*\/=[A-Za-z0-9_-]{6}(?=\s)[ \t]*|[ \t]*\*\/=[A-Za-z0-9_-]{6}\s*$/g,'');
 return text.trim()?text:body
}
function leaveSMS(){
 if(selectedThread)resumeThread={key:selectedThread,top:$('chatLog').scrollTop,list:$('smsRows').scrollTop};
 clearSMS()
}
function clearSMS(){
 smsEpoch++;smsPending=false;readPending=false;inbox=null;clearTimeout(smsRetry);
 closeThread();$('smsRows').replaceChildren();$('smsFind').value='';
 $('smsRefresh').disabled=false;$('smsUnread').setAttribute('aria-pressed','false');
 put('smsCount','SMS inbox');put('smsStamp','Checking…');put('smsHint','Checking the router…');$('smsHint').hidden=false
}
function closeThread(){
 selectedThread='';$('mailbox').classList.remove('threadOpen');$('smsIntro').hidden=false;$('smsChat').hidden=true;
 $('chatWho').replaceChildren();$('chatLog').replaceChildren();$('readStatus').textContent='';$('markSMS').hidden=true;
 for(const row of $('smsRows').children)row.removeAttribute('aria-current')
}
function avatar(m){
 const name=labelFor(m),a=el('span','senderAvatar');
 a.setAttribute('aria-hidden','true');
 if(/^\+?\d/.test(name)||!m.Sender){
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');
  svgPart(svg,'circle',{cx:12,cy:8,r:4});svgPart(svg,'path',{d:'M4 19v-1a4 4 0 0 1 4-4h8a4 4 0 0 1 4 4v1c-4 3-12 3-16 0Z'});a.append(svg)
 }else a.textContent=name.trim().split(/\s+/).slice(0,2).map(part=>[...part][0]).join('').toUpperCase();
 return a
}
function stamp(m,format){
 const d=new Date(m.Date);
 if(!Number.isFinite(d.getTime()))return format==='day'?'Unknown date':m.Date||'—';
 const now=new Date(),yesterday=new Date();yesterday.setDate(now.getDate()-1);
 const today=d.toDateString()===now.toDateString();
 if(format==='time'||(format==='recent'&&today))return d.toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'});
 if(today)return 'Today';
 if(d.toDateString()===yesterday.toDateString())return 'Yesterday';
 return d.toLocaleDateString([],format==='day'?{dateStyle:'medium'}:{month:'short',day:'numeric'})
}
function renderSMS(){
 if(!inbox)return;
 const needle=$('smsFind').value.trim().toLowerCase(),only=$('smsUnread').getAttribute('aria-pressed')==='true';
 const unread=inbox.filter(m=>m.Unread).length,groups=new Map();
 for(const m of inbox){
  const key=threadKey(m);
  if(!groups.has(key))groups.set(key,[]);
  groups.get(key).push(m)
 }
 put('smsCount',inbox.length+' message'+(inbox.length===1?'':'s')+(unread?' · '+unread+' unread':''));
 const list=$('smsRows'),scroll=list.scrollTop;
 list.replaceChildren();
 for(const [key,thread] of groups){
  const count=thread.filter(m=>m.Unread).length;
  if(only&&!count)continue;
  const hit=thread.find(m=>[m.Name,m.Sender,displaySMS(m.Body)].join(' ').toLowerCase().includes(needle));
  if(!hit)continue;
  const latest=thread[0],item=el('button',count?'hasUnread':''),info=el('span','senderInfo'),top=el('span','senderTop'),preview=el('span','previewLine');
  top.append(el('strong','',labelFor(latest)),el('time','',stamp(latest,'recent')));
  const line=el('span','snippet',displaySMS(hit.Body)||'No text content');line.dir='auto';preview.append(line);
  if(count){const badge=el('span','unreadCount',String(count));badge.setAttribute('aria-label',count+' unread');preview.append(badge)}
  info.append(top,preview);item.append(avatar(latest),info);
  if(key===selectedThread)item.setAttribute('aria-current','true');
  item.onclick=()=>openThread(key);
  list.append(item)
 }
 list.scrollTop=scroll;
 $('smsHint').hidden=!!list.childElementCount;
 if(!list.childElementCount)put('smsHint',inbox.length?'No matching messages':'No messages yet');
 if(selectedThread&&!groups.has(selectedThread))closeThread()
}
function renderThread(fresh=false){
 if(!selectedThread)return;
 const thread=inbox.filter(m=>threadKey(m)===selectedThread);
 if(!thread.length)return closeThread();
 const latest=thread[0],log=$('chatLog'),position=log.scrollTop;
 const bottom=fresh||log.scrollHeight-log.clientHeight-position<50;
 $('smsIntro').hidden=true;$('smsChat').hidden=false;$('mailbox').classList.add('threadOpen');
 const contact=el('div');contact.append(el('strong','',labelFor(latest)));
 if(latest.Name)contact.append(el('small','',latest.Sender));
 $('chatWho').replaceChildren(avatar(latest),contact);log.replaceChildren();
 let day='';
 for(const m of thread.reverse()){
  const date=stamp(m,'day');
  if(date!==day){log.append(el('div','chatDay',date));day=date}
  const bubble=el('div','incoming'),text=el('p','',displaySMS(m.Body)||'No text content');text.dir='auto';
  bubble.append(text,el('time','',stamp(m,'time')));log.append(bubble)
 }
 log.scrollTop=bottom?log.scrollHeight:position;
 const count=thread.filter(m=>m.Unread).length;
 put('readStatus',count?count+' unread':'All messages read');
 $('markSMS').hidden=!count;$('markSMS').disabled=readPending
}
function openThread(key){
 if(readPending)return;
 const changed=selectedThread!==key;
 selectedThread=key;renderSMS();renderThread(true);
 if(changed&&motionAllowed.matches&&$('smsChat').animate){
  const chat=$('smsChat');
  chat.getAnimations().forEach(a=>a.cancel());
  chat.animate([{opacity:.5,transform:'translateX(5px)'},{opacity:1,transform:'none'}],
   {duration:170,easing:'cubic-bezier(.2,.75,.2,1)'})
 }
 markOpened()
}
async function markOpened(){
 if(readPending||document.hidden||pageName!=='sms'||!selectedThread)return;
 const key=selectedThread,epoch=smsEpoch,thread=inbox.filter(m=>threadKey(m)===key);
 if(!thread.some(m=>m.Unread))return;
 readPending=true;$('markSMS').disabled=true;put('readStatus','Marking as read…');
 try{
  const result=await api('sms',{Action:'read',Target:key,Previous:thread[0].Revision});
  if(epoch!==smsEpoch)return;
  if(!result.OK)throw Error();
  for(const m of thread)m.Unread=false;
  renderSMS();if(selectedThread===key){put('readStatus','All messages read');$('markSMS').hidden=true}
 }catch{
  if(epoch===smsEpoch&&selectedThread===key)put('readStatus','Read status unconfirmed. Refresh and retry.')
 }finally{
  if(epoch===smsEpoch){readPending=false;$('markSMS').disabled=false}
 }
}
async function loadSMS(){
 if(pageName!=='sms'||document.hidden||$('dash').hidden||smsPending)return;
 clearTimeout(smsRetry);
 if(reading||busy||checking||networkWriting||readPending){smsRetry=setTimeout(loadSMS,600);return}
 const epoch=smsEpoch;
 smsPending=true;$('smsRefresh').disabled=true;
 try{
  const data=await api('sms');
  if(epoch!==smsEpoch)return;
  if(!Array.isArray(data))throw Error();
  if(!readPending&&JSON.stringify(data)!==JSON.stringify(inbox)){
   inbox=data;
   const restore=resumeThread;resumeThread=null;
   if(restore)selectedThread=restore.key;
   renderSMS();renderThread();
   if(restore&&selectedThread){
    $('smsRows').scrollTop=restore.list;
    $('chatLog').scrollTop=restore.top
   }
  }
  put('smsStamp','Updated '+timeText())
 }catch{
  if(epoch!==smsEpoch)return;
  put('smsStamp',inbox?'Refresh failed · Showing older messages':'Unavailable');
  if(!inbox)put('smsHint','Could not read the inbox. Select Refresh to retry.')
 }finally{
  if(epoch===smsEpoch){smsPending=false;$('smsRefresh').disabled=false;smsRetry=setTimeout(loadSMS,15000)}
 }
}
$('markSMS').onclick=markOpened;
$('smsBack').onclick=()=>{closeThread();$('smsFind').focus()};
$('smsRefresh').onclick=loadSMS;
$('smsFind').oninput=renderSMS;
$('smsUnread').onclick=()=>{
 $('smsUnread').setAttribute('aria-pressed',String($('smsUnread').getAttribute('aria-pressed')!=='true'));
 renderSMS()
};
document.addEventListener('visibilitychange',()=>{
 if(pageName!=='sms')return;
 if(document.hidden)clearTimeout(smsRetry);
 else loadSMS()
});
window.addEventListener('pagehide',()=>{resumeThread=null;clearSMS()});
