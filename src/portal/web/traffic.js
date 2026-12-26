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
function drawSpeed(id){
 const chart=$(id+'Graph'),summary=$(id+'Stats'),range=$(id+'Range');
 const values=historyPoints.map(p=>p[id]),[reading,unit]=units(values.at(-1));
 put(id,reading);put(id+'Unit',unit);
 chart.replaceChildren();range.replaceChildren();summary.replaceChildren();
 $(id+'P90').textContent='';put(id+'Age','Start');
 if(!values.length){summary.textContent='Waiting for two readings';return}
 const sorted=values.slice().sort((a,b)=>a-b);
 const percentile=f=>sorted[Math.ceil(sorted.length*f)-1];
 const peak=sorted.at(-1),p90=percentile(.9),max=peak||1;
 const first=historyPoints[0].start,span=historyPoints.at(-1).time-first;
 const x=t=>400*(t-first)/span,y=v=>154-142*v/max;
 const points=[[0,y(values[0])],...historyPoints.map(p=>[x(p.time),y(p[id])])];
 const coords=points.map(p=>p.join(',')).join(' ');
 const grad=svgPart(svgPart(chart,'defs',{}),'linearGradient',{id:id+'Fill',x1:0,x2:0,y1:0,y2:1});
 svgPart(grad,'stop',{offset:0,'stop-color':'currentColor','stop-opacity':.59});
 svgPart(grad,'stop',{offset:1,'stop-color':'currentColor','stop-opacity':.015});
 svgPart(chart,'polygon',{fill:'url(#'+id+'Fill)',stroke:'none',points:'0,160 '+coords+' 400,160'});
 if(values.length>=3){
  svgPart(chart,'line',{x1:0,x2:400,y1:y(p90),y2:y(p90),stroke:'#999','stroke-width':1,'stroke-dasharray':'4 3'});
  put(id+'P90','90th percentile · '+units(p90).join(' '))
 }
 svgPart(chart,'polyline',{points:coords,'vector-effect':'non-scaling-stroke'});
 for(const [cx,cy] of points.slice(1))svgPart(chart,'circle',{cx:Math.min(397,cx),cy,r:2.25,fill:'currentColor',stroke:'none'});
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
 put('rateStatus',rates?'Updated every 2s · '+historyPoints.length+(historyPoints.length===1?' sample':' samples'):baseline?'Collecting traffic samples…':'Traffic counters unavailable · Retrying')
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
 document.addEventListener('visibilitychange',pollTraffic);
 setInterval(pollTraffic,2000);pollTraffic()
}
