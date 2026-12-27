"use strict";
// Only keep one minute in this browser tab. Time is monotonic on the router.
let baseline=null, historyPoints=[], fetchingTraffic=false;
function deltaRates(a,b){
 if(!a?.Valid||!b?.Valid)return null;
 const ms=b.Time-a.Time;
 if(!Number.isFinite(ms)||ms<500||ms>6500)return null;
 for(const field of ['RX','TX']){
  if(!Number.isSafeInteger(a[field])||!Number.isSafeInteger(b[field])||b[field]<a[field]||a[field]<0)return null;
 }
 return {time:b.Time,start:a.Time,down:(b.RX-a.RX)*8000/ms,up:(b.TX-a.TX)*8000/ms}
}
function units(bps){
 if(bps==null)return ['—','Mbps'];
 const [scale,label]=bps>=1e9?[1e9,'Gbps']:bps>=1e6||bps===0?[1e6,'Mbps']:bps>=1e3?[1e3,'kbps']:[1,'bps'];
 const value=bps/scale;
 return [value.toFixed(value>=100||scale===1||!value?0:value>=10?1:2),label]
}
function svgPart(parent,tag,attrs){
 const node=document.createElementNS('http://www.w3.org/2000/svg',tag);
 for(const [key,value] of Object.entries(attrs))node.setAttribute(key,value);
 parent.append(node);return node
}
// Horizontal tangents round the corners without exceeding measured peaks.
function curve(points){
 let path='M'+points[0].join(',');
 for(let i=1;i<points.length;i++){
  const [a,b]=points[i-1],[x,y]=points[i],dx=(x-a)*.32;
  path+=' C'+[a+dx,b,x-dx,y,x,y].join(' ');
 }
 return path;
}
function inspectSample(id){
 const plot=$(id+'Graph').parentElement,probe=plot.querySelector('.probe');
 const pos=plot.dataset.position;
 probe.hidden=pos===undefined||!historyPoints.length;
 if(probe.hidden)return;
 const end=historyPoints.at(-1).time,start=historyPoints[0].start;
 const time=start+Number(pos)*(end-start);
 const point=historyPoints.reduce((a,b)=>Math.abs(a.time-time)<Math.abs(b.time-time)?a:b);
 const pct=(point.time-start)/(end-start);
 probe.style.left=(pct*100)+'%';
 probe.classList.toggle('flip',pct>.5);
 probe.firstElementChild.textContent=units(point[id]).join(' ')+' · '+Math.round((end-point.time)/1000)+'s ago';
}
function enableInspector(id){
 const plot=$(id+'Graph').parentElement;
 let hold;
 const clear=()=>{clearTimeout(hold);delete plot.dataset.position;inspectSample(id)};
 plot.onpointermove=plot.onpointerdown=e=>{
  clearTimeout(hold);
  const rect=plot.getBoundingClientRect();
  plot.dataset.position=Math.min(1,Math.max(0,(e.clientX-rect.left)/rect.width));
  inspectSample(id);
 };
 plot.onpointerleave=e=>{
  if(e.pointerType==='touch')hold=setTimeout(clear,2300);
  else clear();
 };
 plot.onpointercancel=plot.onblur=clear;
 plot.onkeydown=e=>{
  if(e.key==='Escape')return clear();
  if(!historyPoints.length||!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;
  e.preventDefault();
  const first=historyPoints[0].start,span=historyPoints.at(-1).time-first;
  const pos=Number(plot.dataset.position??1);
  const idx=historyPoints.findIndex(p=>(p.time-first)/span>=pos);
  const next=e.key==='Home'?0:e.key==='End'?historyPoints.length-1:idx+(e.key==='ArrowLeft'?-1:1);
  const point=historyPoints[Math.max(0,Math.min(next,historyPoints.length-1))];
  plot.dataset.position=(point.time-first)/span;
  inspectSample(id);
 };
}
function drawSpeed(id){
 const chart=$(id+'Graph'),summary=$(id+'Stats'),range=$(id+'Range');
 const values=historyPoints.map(p=>p[id]),[reading,unit]=units(values.at(-1));
 put(id,reading);put(id+'Unit',unit);
 inspectSample(id);
 chart.replaceChildren();range.replaceChildren();summary.replaceChildren();
 $(id+'P90').textContent='';put(id+'Age','Start');
 if(!values.length){chart.setAttribute('aria-label','Waiting for data');summary.textContent='Waiting for two readings';return}
 const sorted=values.slice().sort((a,b)=>a-b);
 const percentile=f=>sorted[Math.ceil(sorted.length*f)-1];
 const peak=sorted.at(-1),p90=percentile(.9),max=peak||1;
 const first=historyPoints[0].start,span=historyPoints.at(-1).time-first;
 const x=t=>400*(t-first)/span,y=v=>154-142*v/max;
 const points=[[0,y(values[0])],...historyPoints.map(p=>[x(p.time),y(p[id])])];
 const path=curve([[-80,points[0][1]],...points]);
 const grad=svgPart(svgPart(chart,'defs',{}),'linearGradient',{id:id+'Fill',x1:0,x2:0,y1:0,y2:1});
 svgPart(grad,'stop',{offset:0,'stop-color':'currentColor','stop-opacity':.59});
 svgPart(grad,'stop',{offset:1,'stop-color':'currentColor','stop-opacity':.015});
 const area=svgPart(chart,'path',{fill:'url(#'+id+'Fill)',stroke:'none',d:path+' L400,160 H-80 Z'});
 if(values.length>=3){
  svgPart(chart,'line',{x1:0,x2:400,y1:y(p90),y2:y(p90),stroke:'currentColor','stroke-opacity':.42,'stroke-width':1,'stroke-dasharray':'4 3'});
  put(id+'P90','P90  '+units(p90).join(' '))
 }
 const line=svgPart(chart,'path',{d:path,'vector-effect':'non-scaling-stroke'});
 const dot=svgPart(chart,'circle',{cx:396,cy:points.at(-1)[1],r:4,fill:'currentColor',stroke:'none'});
 // Slide in only the newest interval. Keep the inspection cursor aligned to the data.
 const step=400-points.at(-2)[0];
 if(motionAllowed.matches&&line.animate&&step<80&&chart.parentElement.dataset.position===undefined){
  const timing={duration:320,easing:'cubic-bezier(.2,.75,.2,1)'};
  for(const node of [area,line])node.animate([{transform:'translateX('+step+'px)'},{transform:'none'}],timing);
  dot.animate([{opacity:0},{opacity:1}],timing);
 }
 chart.setAttribute('aria-label',(id==='down'?'Download':'Upload')+' over '+Math.round(span/1000)+' seconds. Peak '+units(peak).join(' '));
 put(id+'Age',Math.round(span/1000)+'s ago');
 const pos=f=>6+388*percentile(f)/max;
 svgPart(range,'line',{x1:6+388*sorted[0]/max,x2:pos(1),y1:15,y2:15});
 svgPart(range,'rect',{x:pos(.25),y:8,width:Math.max(1,pos(.75)-pos(.25)),height:14,fill:'currentColor','fill-opacity':.35});
 for(const v of [sorted[0],percentile(.5),peak])svgPart(range,'line',{x1:6+388*v/max,x2:6+388*v/max,y1:8,y2:22});
 values.forEach((v,i)=>svgPart(range,'circle',{cx:6+388*v/max,cy:32+i%3*3,r:2,fill:'currentColor',stroke:'none'}));
 for(const [title,v] of [['Median',percentile(.5)],['90th percentile',p90],['Peak',peak]]){
  const item=el('div');item.append(el('small','',title),el('b','',units(v).join(' ')));summary.append(item)
 }
}
function acceptTraffic(t){
 if(t?.Valid&&baseline?.Time===t.Time)return;
 const rates=deltaRates(baseline,t);
 baseline=t?.Valid?t:null;
 if(rates){
  historyPoints.push(rates);
  historyPoints=historyPoints.filter(p=>rates.time-p.time<60000);
 }else historyPoints=[];
 for(const id of ['down','up'])drawSpeed(id);
 put('rateStatus',rates?'All devices · Updated every 2s':baseline?'Collecting traffic samples…':'Traffic counters unavailable · Retrying')
}
function trafficActive(){
 return !paused&&!document.hidden&&!$('dash').hidden&&pageName==='overview'&&!networkWriting
}
async function pollTraffic(){
 if(fetchingTraffic||!trafficActive())return;
 fetchingTraffic=true;
 try{
  const t=await api('traffic');
  if(trafficActive())acceptTraffic(t)
 }catch{
  if(trafficActive())acceptTraffic(null)
 }finally{fetchingTraffic=false}
}
function startTraffic(){
 for(const id of ['down','up'])enableInspector(id);
 document.addEventListener('visibilitychange',pollTraffic);
 setInterval(pollTraffic,2000);pollTraffic()
}
