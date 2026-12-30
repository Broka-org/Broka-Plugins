(() => {
 const path=new URL(document.currentScript.src).pathname.split('/extension/')[0]
 const t=(fa,en)=>document.documentElement.lang.startsWith('fa')?fa:en
 const key='broka:effects:'+path
 const reduce=matchMedia('(prefers-reduced-motion: reduce)')
 let paused=false,settings,stop=[],last='',timer
 const apps=window.BrokaSeasons||={effects:{}}
 try{paused=localStorage.getItem(key)==='pause'}catch{}
 const buttons=[]
 function toggle(){
  paused=!paused
  try{localStorage.setItem(key,paused?'pause':'on')}catch{}
  refresh()
 }
 function day(calendar,when=new Date()){
  const values={}
  const date=new Intl.DateTimeFormat('en-US',{timeZone:settings.zone,calendar,year:'numeric',month:'2-digit',day:'2-digit',numberingSystem:'latn'})
  for(const part of date.formatToParts(when)) values[part.type]=part.value
  return values
 }
 const festivals=[["nowruz", 101, "نوروز", "Nowruz", "haftsin"], ["hope", 106, "روز امید و زادروز زرتشت", "Day of Hope", "dawn"], ["nature", 113, "سیزده‌به‌در", "Nature Day", "garden"], ["farvardin", 119, "فروردینگان", "Farvardinegan", "garden"], ["ordibehesht", 203, "اردیبهشتگان", "Ordibeheshtegan", "fire"], ["midSpring", 215, "میدیوزرم، گاهنبار بهار", "Maidyozarem", "garden"], ["khordad", 306, "خردادگان", "Khordadegan", "water"], ["tir", 413, "تیرگان", "Tirgan", "water"], ["midSummer", 415, "میدیوشهم، گاهنبار تابستان", "Maidyoshem", "dawn"], ["mordad", 507, "امردادگان", "Amordadegan", "garden"], ["shahrivar", 604, "شهریورگان", "Shahrivargan", "fire"], ["harvest", 630, "پیتی‌شهیم، گاهنبار برداشت", "Paitishahem", "harvest"], ["mehr", 716, "مهرگان", "Mehregan", "harvest"], ["ayathrem", 730, "ایاثرم، گاهنبار پاییز", "Ayathrem", "harvest"], ["aban", 810, "آبانگان", "Abanagan", "water"], ["azar", 909, "آذرگان", "Azargan", "fire"], ["yalda", 930, "شب یلدا", "Yalda", "yalda"], ["khorram", 1001, "خرم‌روز", "Khorram Rooz", "dawn"], ["deyone", 1008, "دی به آذر", "Dey be Azar", "fire"], ["deytwo", 1015, "دی به مهر", "Dey be Mehr", "dawn"], ["deythree", 1023, "دی به دین", "Dey be Din", "snowpeak"], ["bahman", 1102, "بهمنگان", "Bahmangan", "snowpeak"], ["sadeh", 1110, "سده", "Sadeh", "fire"], ["sepandar", 1205, "سپندارمذگان", "Sepandarmazgan", "rose"], ["tree", 1215, "روز درختکاری", "Tree Planting Day", "garden"], ["suri", 0, "چهارشنبه‌سوری", "Chaharshanbe Suri", "bonfire"]]
 function lastTuesday(p){
   if(+p.month!==12||+p.day<22)return false
   const weekday=new Intl.DateTimeFormat('en-US',{weekday:'short',timeZone:settings.zone}).format(new Date())
   if(weekday!=='Tue')return false
   // The next Wednesday must still be in Esfand and the one after it in Farvardin.
   return +day('persian',new Date(Date.now()+86400000)).month===12 &&
    +day('persian',new Date(Date.now()+8*86400000)).month===1
 }
 function current(){
  const {year,month,day:dd}=day('gregory')
  const iso=[year,month,dd].join('-')
  const special=settings.start&&settings.finish&&iso>=settings.start&&iso<=settings.finish
  let scene=special?settings.special:settings.scene
  let weather=special?settings.shower:settings.weather
  const p=day('persian'),md=Number(p.month+''+p.day)
  let title=''
  const festival=lastTuesday(p)?festivals.at(-1):festivals.find(f=>f[1]===md)
  if(scene==='auto'&&festival&&settings['f'+festival[0]]!=='skip'){
   scene=festival[4];title=t(festival[2],festival[3])
  }
  if(scene==='auto'&&festival)scene='off'
  if(scene==='auto')scene=md>=1225||md<=112?'haftsin':md>1000?'ice':md<700?'pitch':'night'
  if(weather==='auto')weather=md>=1225||md<=331?'blossoms':md>=928?'snow':md>700?'leaves':'off'
  return {title,scene,weather,delay:Number(settings.delay)*1000,amount:settings.amount}
 }
 function clear(){for(const end of stop)end();stop=[];last=''}
 function refresh(){
  for(const b of buttons){
   b.textContent=reduce.matches?t('کاهش حرکت فعال است','Motion reduced'):paused?t('فعال‌سازی جلوه‌ها','Enable effects'):t('توقف جلوه‌ها','Pause effects')
   b.disabled=reduce.matches;b.setAttribute('aria-pressed',String(paused))
  }
  if(!settings||paused||reduce.matches||document.hidden){clear();return}
  const cfg=current()
  const next=JSON.stringify(cfg)
  if(last===next)return
  clear();last=next
  const fx=apps.effects[cfg.weather]
  if(fx && !document.querySelector('input[type=password]'))stop.push(weather(cfg,fx))
  if(apps.scene&&cfg.scene!=='off')stop.push(apps.scene(cfg))
 }
 function weather(cfg,draw){
  const canvas=document.createElement('canvas')
  canvas.className='bk-shower';canvas.setAttribute('aria-hidden','true')
  document.body.append(canvas)
  let frame,w,h,bits=[],prev=0
  function resize(){
   w=innerWidth;h=innerHeight
   canvas.width=w;canvas.height=h
   const count=Math.max(9,Math.min(cfg.amount==='full'?84:30,Math.floor(w*h/(cfg.amount==='full'?12000:27000))))
   bits=Array.from({length:count},()=>({x:Math.random()*w,y:Math.random()*h,r:1+3*Math.random(),a:Math.random()*6,v:18+26*Math.random()}))
  }
  resize()
  const c=canvas.getContext('2d')
  function run(now){
   frame=requestAnimationFrame(run)
   const dt=Math.min(.09,(now-prev)/1000)
   if(dt<.032)return
   prev=now;c.clearRect(0,0,w,h)
   for(const p of bits){
    p.a+=dt*.92;p.y+=dt*p.v;p.x+=Math.cos(p.a)*dt*16
    if(p.y>h+12){p.y=-15;p.x=Math.random()*w}
    c.save();c.translate(p.x,p.y);c.rotate(p.a);draw(c,p.r);c.restore()
   }
  }
  frame=requestAnimationFrame(run);window.addEventListener('resize',resize)
  return ()=>{cancelAnimationFrame(frame);window.removeEventListener('resize',resize);canvas.remove()}
 }
 document.addEventListener('DOMContentLoaded',async()=>{
  for(const b of document.querySelectorAll('[data-bk-pause]'))buttons.push(b)
  const footer=document.querySelector('footer')
  if(footer){
   const b=document.createElement('button');b.type='button';b.className='bk-pause'
   footer.append(b);buttons.push(b)
  }
  for(const b of buttons)b.addEventListener('click',toggle)
  reduce.addEventListener('change',refresh)
  document.addEventListener('visibilitychange',refresh)
  window.addEventListener('pagehide',clear)
  window.addEventListener('pageshow',refresh)
  window.addEventListener('storage',e=>{if(e.key===key){paused=e.newValue==='pause';refresh()}})
  refresh()
  try{
   const r=await fetch(path+'/x/season-studio/options',{redirect:'error',cache:'no-store',credentials:'same-origin'})
   if(!r.ok)return
   settings=await r.json();refresh()
   timer=setInterval(refresh,60000)
  }catch{clear()}
 })
})()
