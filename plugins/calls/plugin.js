(()=>{
'use strict';
let stream,init,relay,heartbeat,stopped=true,sending=false;
const peers=new Map(),panel=document.createElement('div'),warning=document.createElement('small');
window.BrokaCall=async(root,d,send,t)=>{
 const btn=(label,fn)=>{const b=document.createElement('button');b.className='btn';b.textContent=label;b.onclick=fn;return b};
 const error=()=>warning.textContent=t('اتصال برقرار نشد. مجوز و شبکه را بررسی کنید.','Check device access and network connectivity.');
 const remove=id=>{const p=peers.get(id);if(p){p.pc.close();p.view.remove();peers.delete(id)}};
 const finish=()=>{
  stopped=true;clearInterval(heartbeat);for(const id of peers.keys())remove(id);
  if(stream){stream.getTracks().forEach(x=>x.stop());stream=null;send({op:'hangup'}).catch(()=>{})}
  panel.replaceChildren();standby()
 };
 function standby(){
  const note=document.createElement('small');note.textContent=d.relayed?t('تماس از رلهٔ این سامانه عبور می‌کند.','This call uses the site relay.'):t('تماس مستقیم است. نشانی شبکهٔ شما ممکن است برای اعضا قابل مشاهده باشد.','Direct peer connections may reveal your network address to participants.');
  root.replaceChildren(note,btn(t('تماس صوتی','Voice call'),()=>start(false)),btn(t('تماس تصویری','Video call'),()=>start(true)),warning)
 }
 async function start(video){
  if(sending||stream)return;sending=true;
  try{
   warning.textContent='';
   stream=await navigator.mediaDevices.getUserMedia({audio:true,video:video?{width:{ideal:640},height:{ideal:360}}:false});
   relay=(await send({op:'presence'})).relay;if(d.relayed&&!relay)throw Error();stopped=false;
   heartbeat=setInterval(()=>send({op:'presence'}).catch(()=>{finish();error()}),13000);
   const v=document.createElement('video');v.autoplay=v.playsInline=v.muted=true;v.srcObject=stream;panel.append(v);
   root.replaceChildren(panel,btn(t('قطع تماس','Hang up'),finish),warning);
   for(const track of stream.getTracks()){
    const b=btn(track.kind==='audio'?t('میکروفن','Mic'):t('دوربین','Camera'),()=>{track.enabled=!track.enabled;b.setAttribute('aria-pressed',String(track.enabled))});
    b.setAttribute('aria-pressed','true');root.append(b)
   }
  }catch{finish();error()}finally{sending=false}
 }
 if(!init){window.BrokaEndCall=finish;init=true;standby();window.addEventListener('pagehide',finish)}
 if(stopped)return;
 async function signal(pc,id,desc){
  await pc.setLocalDescription(desc);
  if(pc.iceGatheringState!=='complete')await new Promise(resolve=>{
   const timer=setTimeout(resolve,4500);
   pc.onicegatheringstatechange=()=>{if(pc.iceGatheringState==='complete'){clearTimeout(timer);resolve()}}
  });
  if(!pc.localDescription?.sdp.includes('a=candidate:')){
    warning.textContent=t('مسیر ارتباطی پیدا نشد. تنظیمات رلهٔ TURN را بررسی کنید.','No network route. Check the TURN relay.');return
  }
  if(!stopped&&peers.get(id)?.pc===pc)await send({op:'signal',peer:id,body:JSON.stringify(pc.localDescription)})
 }
 function connect(id){
  const pc=new RTCPeerConnection(relay?{iceServers:[relay],iceTransportPolicy:'relay'}:{iceServers:[]}),view=document.createElement('video');
  view.autoplay=view.playsInline=view.controls=true;view.title=d.players.find(x=>x.id===id)?.name||'';
  pc.ontrack=event=>{view.srcObject=event.streams[0];panel.append(view)};
  pc.onconnectionstatechange=()=>{if(pc.connectionState==='failed'){remove(id);error()}};
  stream.getTracks().forEach(x=>pc.addTrack(x,stream));peers.set(id,{pc,view});return pc
 }
 const online=(d.peers||[]).map(x=>x.uid);
 for(const id of peers.keys())if(!online.includes(id))remove(id);
 for(const id of online)if(d.user<id&&!peers.has(id)){
  const pc=connect(id);pc.createOffer().then(o=>signal(pc,id,o)).catch(error)
 }
 for(const s of d.signals||[]){
  const id=s.sender;if(!online.includes(id)||stopped)continue;
  try{
   const msg=JSON.parse(s.body);
   if(msg.type==='offer'&&id<d.user){
    remove(id);const pc=connect(id);await pc.setRemoteDescription(msg);await signal(pc,id,await pc.createAnswer())
   }else if(msg.type==='answer'&&id>d.user){
    const pc=peers.get(id)?.pc;
    if(pc?.signalingState==='have-local-offer')await pc.setRemoteDescription(msg)
   }
  }catch{error()}
 }
};
})();
