;(window.BrokaTools ||= []).push(api=>{
 const {el,field,t,values,set,button,studio,box,me,people,authors,profile,uid,run,read,save,consent,$,state,all}=api
 const moods=[['calm',t('آرام','Calm')],['happy',t('شاد','Happy')],['laugh',t('خندان','Laugh')],['love',t('محبت','Love')],['wow',t('شگفت‌زده','Surprised')],['sad',t('غمگین','Sad')],['angry',t('خشمگین','Angry')]]
 const less=matchMedia('(prefers-reduced-motion: reduce)')
 function avatar(a,mood='calm',presence='hidden',size=44){
 const c=el('canvas','ai-face')
 c.width=c.height=216;c.style.width=c.style.height=size+'px'
 c.setAttribute('role','img')
 const label=(moods.find(x=>x[0]===mood)||moods[0])[1]
 c.title=label+({online:t(' · آنلاین',' · online'),away:t(' · دور',' · away'),sleep:t(' · خواب',' · asleep')}[presence]||'')
 c.setAttribute('aria-label',c.title)
 const g=c.getContext('2d');g.scale(2,2)
 const oval=(x,y,w,h,fill,outline)=>{g.beginPath();g.ellipse(x,y,w,h,0,0,Math.PI*2);if(fill){g.fillStyle=fill;g.fill()}if(outline){g.strokeStyle=outline;g.lineWidth=2;g.stroke()}}
 const dark='#342445'
 function draw(x=0,y=0,blink=false){
 g.clearRect(0,0,108,108)
 oval(54,54,51,51,a.accent)
 g.save();g.clip()
 oval(40,22,47,38,'#ffffff25')
 if(a.style==='long')oval(54,55,39,46,a.hair)
 oval(54,109,42,27,dark)
 oval(54,84,12,10,a.skin)
 for(let i of [19,89])oval(i,57,7,9,a.skin)
 oval(54,53,34,35,a.skin)
 if(a.style!=='none'){
 oval(54,29,34,16,a.hair);oval(27,37,8,15,a.hair)
 if(a.style==='wave')for(let [u,v] of [[34,28],[48,21],[65,24],[78,31]])oval(u,v,14,13,a.hair)
 if(a.style==='long')oval(84,39,8,22,a.hair)
 }
 for(let i of [38,70]){
 let closed=presence==='sleep'||mood==='laugh'||blink
 oval(i,55,8,closed?1:9,closed?dark:'#fff')
 if(!closed){oval(i+x,55+y,5,6,a.iris);oval(i+x+1,53+y,1.8,1.8,'#fff')}
 if(a.glasses===true||a.glasses==='on')oval(i,55,13,12,'',dark)
 if(mood==='angry'){g.beginPath();g.moveTo(i-9,i===38?42:49);g.lineTo(i+9,i===38?49:42);g.strokeStyle=dark;g.lineWidth=3;g.stroke()}
 oval(i,68,6,3,'#ec557052')
 }
 if(mood==='laugh'||mood==='wow')oval(54,73,6,7,dark)
 else{g.beginPath();g.moveTo(45,73);g.quadraticCurveTo(54,['angry','sad'].includes(mood)?62:['love','happy'].includes(mood)?88:77,63,73);g.strokeStyle=dark;g.lineCap='round';g.lineWidth=3;g.stroke()}
 g.restore()
 if(mood==='love'||presence==='sleep'){g.fillStyle='#fff';g.font='bold 22px sans-serif';g.textAlign='center';g.fillText(presence==='sleep'?'zZ':'♥',85,30)}
 if(['online','away'].includes(presence))oval(90,90,10,presence==='online'?'#14bd88':'#838393','#fff')
 }
 draw()
 c.addEventListener('pointermove',e=>{if(less.matches)return;const b=c.getBoundingClientRect();draw((e.clientX-b.left)/b.width*6-3,(e.clientY-b.top)/b.height*5-2.5)})
 c.addEventListener('pointerleave',()=>draw())
 c.addEventListener('pointerdown',()=>{if(!less.matches){draw(0,0,true);setTimeout(()=>draw(),210)}})
 return c
 }
 api.avatar=avatar;api.moods=moods
 function show(node,id){
 let p=people.get(id)
 if(!node||!p?.portrait)return
 const c=avatar(p.portrait,p.mood,p.presence);c.classList.add('avatar');node.replaceWith(c)
 }
 for(let n of authors)show($('.avatar',n),n.dataset.bkUser)
 show($('.usermenu .avatar'),uid)
 if(profile){
 const p=people.get(profile.dataset.aiProfile)
 if(p?.portrait)$('[data-bk-portrait] .avatar')?.replaceWith(avatar(p.portrait,p.mood,p.presence,78))
 }
 if(!studio)return
 let n=box(studio,t('چهرهٔ زنده','Living portrait'),t('طرح را دستی بسازید یا از روی عکس خودتان پیشنهاد بگیرید. عکس پس از کوچک‌سازی، فقط با کلیک روی تحلیل ارسال می‌شود. در بروکا فقط مشخصات طرح ذخیره می‌شود.','Customize by hand or get a design from your own photo. Only Analyze sends a resized photo. Broka stores the design parameters.'))
 const row=el('div','inline'),preview=el('div','ai-preview'),grid=el('div','ai-columns')
 n.append(preview,grid)
 const p=me.portrait||{}
 const f={skin:field(grid,t('چهره','Face'),'color',p.skin||'#e4ac8a'),hair:field(grid,t('مو','Hair'),'color',p.hair||'#382638'),accent:field(grid,t('زمینه','Backdrop'),'color',p.accent||'#739fec'),iris:field(grid,t('چشم','Eyes'),'color',p.iris||'#332c3d'),style:field(grid,t('مدل مو','Style'),[['short',t('کوتاه','Short')],['long',t('بلند','Long')],['wave',t('موج‌دار','Wavy')],['none',t('بدون مو','None')]],p.style||'wave'),glasses:field(grid,t('عینک','Glasses'),'checkbox',p.glasses),mood:field(grid,t('حالت چهره','Mood'),moods,me.mood||'calm'),presence:field(grid,t('نمایش حضور','Presence'),[['hidden',t('پنهان','Hidden')],['auto',t('فعالیت در ۵ دقیقهٔ اخیر','Active within five minutes')],['sleep',t('خواب','Asleep')]],me.presence||'hidden')}
 if(state.tools.emoji)f.reactions=field(grid,t('چهره‌ام کنار واکنش‌ها نمایش داده شود','Show my character with reactions'),'checkbox',me.reactions)
 function paint(){let a=values(f);preview.replaceChildren(avatar(a,a.mood,a.presence==='auto'?'online':a.presence,146))}
 grid.addEventListener('input',paint);paint()
 if(consent('avatar')){
 let picker=field(n,t('عکس خودم','My photo'),'file');picker.accept='image/jpeg,image/png,image/webp'
 button(n,t('تحلیل عکس و پیشنهاد طرح','Analyze photo and suggest design'),async()=>{
 let file=picker.files[0];if(!file)return
 let img=await createImageBitmap(file)
 let c=el('canvas');let k=Math.min(1,768/Math.max(img.width,img.height))
 c.width=img.width*k;c.height=img.height*k;let g=c.getContext('2d');g.drawImage(img,0,0,c.width,c.height);img.close()
 set(f,read(await run('avatar',{file:await new Promise(ok=>c.toBlob(ok,'image/jpeg',.9))})));paint()
 })
 }
 n.append(row)
 button(row,t('اعمال آواتار','Apply portrait'),()=>save('avatar',values(f)),'btn')
 if(me.portrait)button(row,t('بازگشت به تصویر اصلی','Restore original avatar'),()=>save('avatar',{clear:'on'}),'link danger')
})
