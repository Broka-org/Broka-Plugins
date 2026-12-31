;(window.BrokaTools ||= []).push(({el,$,state,button,t,studio,box,field,values,consent,read,run,set,save})=>{
 let settings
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

 const logo=(a,size,pal)=>{
 const c=el('canvas','ai-mark'),g=c.getContext('2d')
 c.width=c.height=256;c.style.width=c.style.height=size+'px'
 const p=pal?.[0]||a.primary,q=pal?.[1]||a.accent
 g.translate(128,128)
 g.fillStyle=p
 g.beginPath()
 if(a.shape==='tile'){g.rotate(-.08);g.roundRect(-108,-108,216,216,60);g.fill();g.rotate(.08)}
 else if(a.shape==='orbit'){g.arc(0,0,110,0,Math.PI*2);g.fill();g.beginPath();g.ellipse(0,0,123,54,-.58,0,Math.PI*2);g.strokeStyle=q;g.lineWidth=7;g.stroke()}
 else for(let i=0;i<6;i++){g.rotate(Math.PI/3);g.beginPath();g.arc(0,58,60,0,2*Math.PI);g.fill()}
 g.fillStyle=q;g.beginPath();g.arc(77,-79,19,0,Math.PI*2);g.fill()
 const rgb=[1,3,5].map(x=>parseInt(p.slice(x,x+2),16))
 g.fillStyle=(rgb[0]*299+rgb[1]*587+rgb[2]*114)/1000>145?'#141c35':'#fff'
 g.textBaseline='middle';g.textAlign='center';g.font='bold 118px sans-serif'
 g.fillText(a.glyph,0,8,157)
 return c
 }
 if(state.brand){
 let icon=$('.brand img'),palettes={garden:['#13896c','#fbe278'],haftsin:['#178465','#ffae80'],harvest:['#914912','#ffe575'],fire:['#8e292d','#ffbf41'],bonfire:['#831833','#ff9349'],snowpeak:['#145679','#b1f1ff'],water:['#2455bf','#6be5fd'],rose:['#bf4180','#ffe68d'],yalda:['#b51c40','#7add96'],dawn:['#8467c0','#ffc073']}
 const apply=()=>{
 let s=settings?current():null
 let mark=logo(state.brand.design,43,s?.title?palettes[s.scene]:null)
 if(s?.title)mark.title=s.title
 if(icon){icon.replaceWith(mark);icon=mark}
 let fav=$('link[rel=icon]');if(fav)fav.href=mark.toDataURL()
 }
 apply()
 if(state.brand.seasonal)fetch('/x/season-studio/options',{redirect:'error'}).then(r=>r.json()).then(data=>{settings=data;apply();setInterval(apply,60000)}).catch(()=>{})
 }
 if(studio?.dataset.primary!=='true')return
 let n=box(studio,t('هویت بصری','Site identity'),t('طرح قبلی در تنظیمات سایت محفوظ می‌ماند. رنگ‌های مناسبتی از تقویم جلوه‌ها پیروی می‌کنند.','Your original branding stays saved. Occasion colors follow Season Studio.'))
 let a=state.brand?.design||{},grid=el('div','ai-columns'),preview=el('div','ai-preview')
 n.append(preview,grid)
 let f={glyph:field(grid,t('تک‌نگاره','Monogram'),'text',a.glyph||$('.brand span')?.textContent.trim().slice(0,1)),shape:field(grid,t('فرم','Shape'),[['tile',t('کاشی','Tile')],['petal',t('گلبرگ','Petal')],['orbit',t('مدار','Orbit')]],a.shape||'tile'),primary:field(grid,t('زمینه','Background'),'color',a.primary||'#423ea3'),accent:field(grid,t('تأکید','Accent'),'color',a.accent||'#72ffd9'),seasonal:field(grid,t('رنگ مناسبتی','Calendar colors'),'checkbox',state.brand?.seasonal)}
 f.glyph.maxLength=3
 const paint=()=>preview.replaceChildren(logo(values(f),120));grid.addEventListener('input',paint);paint()
 if(consent('brand')){
 let prompt=field(n,t('نام و ویژگی برند','Name and design brief'))
 prompt.maxLength=700
 button(n,t('پیشنهاد لوگو','Suggest logo'),async()=>{if(prompt.value.trim()){let data=read(await run('brand',{text:prompt.value}));delete data.seasonal;set(f,data);paint()}})
 }
 const row=el('div','inline');n.append(row)
 button(row,t('اعمال لوگو و آیکون','Use logo and favicon'),()=>save('brand',values(f)),'btn')
 if(state.brand)button(row,t('بازگشت به طرح اصلی','Restore previous design'),()=>save('brand',{clear:'on'}),'link danger')
})
