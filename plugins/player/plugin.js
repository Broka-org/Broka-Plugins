// A click is required before creating any media element or contacting another host.
;(()=>{
 const fa=document.documentElement.lang==='fa'
 let active
 const t=(f,e)=>fa?f:e
 const script=new URL(document.currentScript.src),base=script.pathname.split('/extension/')[0]
 const one=(tag,text)=>{const e=document.createElement(tag);e.textContent=text;return e}
 const btn=(name,action)=>{const b=one('button',name);b.type='button';b.onclick=action;return b}
 function activate(box){
  const start=box.querySelector('[data-listen]'),source=box.dataset.sound
  let player
  start.onclick=()=>{
   if(!player){
    player=document.createElement(box.dataset.kind==='video'?'video':'audio')
    player.controls=true;player.preload='none';player.playsInline=true;player.src=source
    const controls=one('div','');controls.className='playerTools'
    const speed=one('select','');speed.setAttribute('aria-label',t('سرعت پخش','Playback speed'))
    for(const i of [.5,.75,1,1.25,1.5,2])speed.add(new Option(i+'×',i,false,i===1))
    speed.onchange=()=>{player.playbackRate=Number(speed.value)}
    const status=one('small','');status.setAttribute('role','status')
    const loop=btn(t('تکرار','Loop'),()=>{player.loop=!player.loop;loop.setAttribute('aria-pressed',player.loop);loop.textContent=(player.loop?'✓ ':'')+t('تکرار','Loop')})
    controls.append(btn('−10 s',()=>player.currentTime=Math.max(0,player.currentTime-10)),btn('+10 s',()=>player.currentTime+=10),speed,loop)
    if(document.pictureInPictureEnabled&&player.tagName==='VIDEO')controls.append(btn(t('تصویر در تصویر','PiP'),async()=>{try{await player.requestPictureInPicture()}catch{status.textContent=t('هنوز آماده نیست','Not ready yet')}}))
    box.append(player,controls,status)
    player.onplay=()=>{if(active&&active!==player)active.pause();active=player;start.textContent=t('توقف','Pause');status.textContent=''}
    player.onpause=()=>{start.textContent=t('پخش','Play')}
    player.onerror=()=>{status.textContent=t('فایل در دسترس نیست یا مرورگر از کدک آن پشتیبانی نمی‌کند.','File unavailable or codec unsupported by this browser.')}
   }
   if(player.paused)player.play().catch(()=>{});else player.pause()
  }
 }
 document.querySelectorAll('[data-sound]').forEach(activate)
 for(const a of document.querySelectorAll('article a[href],.rich a[href]')){
  const u=new URL(a.href)
  if(u.origin!==location.origin||u.pathname!==base+'/sound'||!/^[a-f0-9-]{36}$/.test(u.searchParams.get('id')||''))continue
  const wrapper=one('div','');wrapper.className='soundbox'
  const id=u.searchParams.get('id')
  const title=one('strong',a.textContent),start=btn(t('پخش رسانه','Play media'),null)
  start.dataset.listen='';start.className='btn'
  wrapper.dataset.sound=base+'/play/'+id;wrapper.dataset.kind='video'
  wrapper.append(title,one('small',t('ممکن است فایل از میزبان خارجی دریافت شود.','Playback may contact an external media host.')),start)
  a.after(wrapper);activate(wrapper)
 }
})()
