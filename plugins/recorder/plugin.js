(()=>{
 if(!window.MediaRecorder||!navigator.mediaDevices)return;
 const t=(a,b)=>document.documentElement.dir==='rtl'?a:b;
 for(const f of document.querySelectorAll('form[data-voice]')){
  const file=f.elements.asset,preview=document.createElement('video'),msg=document.createElement('small'),buttons=[];
  preview.controls=preview.hidden=preview.playsInline=true;
  const capture=document.createElement('input'),kind=document.createElement('input');
  capture.type=kind.type='hidden';capture.name='capture';kind.name='captureKind';
  let active,link,timer;
  const clear=()=>{capture.value=kind.value='';preview.hidden=true;if(link)URL.revokeObjectURL(link)};
  file.addEventListener('change',clear);
  for(const k of ['voice','video']){
   if(f.dataset[k]!=='true')continue;
   const b=document.createElement('button');b.type='button';b.className='btn';
   const label=k==='voice'?t('ضبط صدا','Record audio'):t('ضبط تصویر','Record video');b.textContent=label;
   b.onclick=async()=>{
    if(active){if(active.state==='recording')active.stop();return}
    const chunks=[];let stream;
    buttons.forEach(x=>x.disabled=true);
    const reset=()=>{clearTimeout(timer);stream?.getTracks().forEach(x=>x.stop());active=null;b.textContent=label;buttons.forEach(x=>x.disabled=false)};
    try{
     stream=await navigator.mediaDevices.getUserMedia({audio:true,video:k==='video'});
     const r=new MediaRecorder(stream);active=r;
     r.ondataavailable=e=>{if(e.data.size)chunks.push(e.data)};
     r.onerror=reset;
     r.onstop=()=>{
      reset();if(!chunks.length)return;
      const ext=r.mimeType.includes('mp4')?'mp4':r.mimeType.includes('ogg')?'ogg':'webm';
      const rec=new File(chunks,[k,ext].join('.'),{type:r.mimeType});
      const dt=new DataTransfer();dt.items.add(rec);file.files=dt.files;clear();
      capture.value='on';kind.value=k;link=URL.createObjectURL(rec);preview.src=link;preview.hidden=false;
      msg.textContent=t('پیش از ارسال بازبینی کنید.','Review before sending.')
     };
     r.start(1000);timer=setTimeout(()=>{if(r.state==='recording')r.stop()},120000);
     b.disabled=false;b.textContent=t('توقف ضبط','Stop recording');msg.textContent=t('حداکثر ۲ دقیقه','Up to 2 minutes');
    }catch{reset();msg.textContent=t('ضبط ممکن نشد. مجوز مرورگر را بررسی کنید.','Recording unavailable. Check permissions.')}
   };
   buttons.push(b);f.append(b)
  }
  f.addEventListener('submit',e=>{if(active)e.preventDefault()});
  window.addEventListener('pagehide',()=>{if(active?.state==='recording')active.stop();clear()});f.append(capture,kind,preview,msg)
 }
})();
