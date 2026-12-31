;(window.BrokaTools ||= []).push(async({studio,el,field,button,box,t,me,uid,writers,run,read,save,people,consent,authors,$,all,on})=>{
 const applied=new Map()
 async function use(id){
 if(!applied.has(id)){
 const face=new FontFace('BrokaInk'+id,'url("/ai/font/'+id+'")')
 applied.set(id,face.load().then(x=>{document.fonts.add(x);return x.family}))
 }
 return applied.get(id)
 }
 if(!me.default_font){
 let apply=(node,id)=>{
 if(!people.get(String(id))?.ink||!node)return
 use(id).then(name=>{node.style.fontFamily=name+', '+getComputedStyle(node).fontFamily}).catch(()=>{})
 }
 for(let a of authors)if(a.dataset.siteType!=="true")apply($('.rich,.prose,:scope > span[dir]',a),a.dataset.bkUser)
 for(let {input} of writers)apply(input,uid)
 for(let n of all('[data-broka-ink]'))apply(n,n.dataset.brokaInk)
 document.addEventListener('broka:ink',e=>{if(e.target instanceof HTMLElement)apply(e.target,e.detail?.uid)})
 }
 if(me.ink&&me.hasfont)for(let {input,tray} of writers){
 const form=input.form
 if(!form?.matches('[data-draft]')&&!form?.querySelector('input[value="create"]'))continue
 const opt=field(tray,t('فونت معمولی برای این نوشته','Use site font for this post'),'checkbox')
 opt.name='site_type'
 opt.onchange=async()=>{input.style.fontFamily=opt.checked||me.default_font?'':await use(uid)+',sans-serif'}
 }
 if(!studio)return
 let n=box(studio,t('کارگاه دست‌خط','Handwriting workshop'),t('هر حرف را روی خط بنویسید یا تصویرش را وارد کنید. برای فارسی شکل‌های پیوسته را جدا ثبت کنید. نویسه‌های آموزش‌ندیده با قلم معمولی خوانده می‌شوند. فونت منتشرشده قابل دریافت و کپی است.','Draw each character on the baseline or import a scan. Add Arabic joining forms separately. Missing characters use the regular typeface. Published fonts can be copied.'))
 const samples=me.hasfont?await fetch('/ai/font/'+uid+'?source=1',{redirect:'error'}).then(r=>r.json()):{}
 const alphabet='اآأإءؤئبپتثجچحخدذرزژسشصضطظعغفقکگلمنوهیيكة۰۱۲۳۴۵۶۷۸۹abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'
 const form=el('div','ai-columns');n.append(form)
 const ch=field(form,t('حرف','Character'),'text',alphabet[0]),variant=field(form,t('جایگاه','Form'),[['',t('پایه','Base')],['init',t('ابتدا','Initial')],['medi',t('میان','Medial')],['fina',t('پایان','Final')]])
 ch.maxLength=1
 let pad=el('canvas','ai-pad'),g=pad.getContext('2d',{willReadFrequently:true});pad.width=320;pad.height=400
 let controls=el('div','inline'),row=el('div','inline'),gallery=el('div','ai-samples'),feedback=el('output','ai-output')
 let key=()=>ch.value.charCodeAt(0)+(variant.value?':'+variant.value:'')
 function reset(){g.fillStyle='white';g.fillRect(0,0,320,400);feedback.textContent=''}
 function show(){
 reset()
 let sample=samples[key()]
 if(!sample)return
 let b=atob(sample);g.fillStyle='#182336'
 for(let i=0;i<1280;i++)if(b.charCodeAt(i>>3)&(128>>(i%8)))g.fillRect(i%32*10,(i>>5)*10,10,10)
 }
 function list(){
 gallery.replaceChildren(el('b','',String(Object.keys(samples).length)))
 for(let k in samples){
 let [code,form]=k.split(':'),s=String.fromCharCode(Number(code))
 button(gallery,s+(form?'.'+form:''),()=>{ch.value=s;variant.value=form||'';show()},'pill')
 }
 }
 const stack=el('div','ai-padwrap');stack.append(pad);n.append(stack,feedback,controls,gallery);list();show()
 ch.addEventListener('input',show);variant.addEventListener('change',show)
 const pen=e=>{let b=pad.getBoundingClientRect();return [(e.clientX-b.left)*320/b.width,(e.clientY-b.top)*400/b.height]}
 pad.onpointerdown=e=>{
 pad.setPointerCapture(e.pointerId);g.beginPath();g.lineWidth=16;g.lineJoin=g.lineCap='round';g.strokeStyle='#182336'
 let [x,y]=pen(e);g.moveTo(x,y);g.lineTo(x+.1,y+.1);g.stroke()
 }
 pad.onpointermove=e=>{if(pad.hasPointerCapture(e.pointerId)){g.lineTo(...pen(e));g.stroke()}}
 let threshold=165
 function trace(){
 let c=el('canvas');c.width=32;c.height=40
 let ctx=c.getContext('2d');ctx.drawImage(pad,0,0,32,40)
 let pix=ctx.getImageData(0,0,32,40).data,b=new Uint8Array(160)
 for(let i=0;i<1280;i++)if((pix[4*i]+pix[4*i+1]+pix[4*i+2])/3<threshold)b[i>>3]|=128>>(i%8)
 if(!b.some(x=>x))return ''
 return btoa(String.fromCharCode(...b))
 }
 button(controls,t('ثبت و بعدی','Add & next'),()=>{
 let v=trace()
 if(!v||!ch.value.trim())return
 if(variant.value&&!samples[ch.value.charCodeAt(0)]){feedback.textContent=t('ابتدا شکل پایه را ثبت کنید.','Add the base first.');return}
 samples[key()]=v
 ch.value=alphabet[alphabet.indexOf(ch.value)+1]||alphabet[0];show();list()
 })
 button(controls,t('پاک کردن بوم','Clear pad'),reset)
 button(controls,t('حذف نمونه','Remove sample'),()=>{
 for(let k in samples)if(k===key()||k.startsWith(key()+':'))delete samples[k]
 show();list()
 },'link danger')
 const picker=field(n,t('تصویر یک حرف، تیره روی کاغذ روشن','One dark letter on light paper'),'file')
 picker.accept='image/jpeg,image/png,image/webp'
 picker.onchange=async()=>{
 if(!picker.files[0])return
 let img=await createImageBitmap(picker.files[0]),k=Math.min(300/img.width,340/img.height)
 reset();g.drawImage(img,(320-k*img.width)/2,(400-k*img.height)/2,img.width*k,img.height*k);img.close()
 }
 if(consent('ink'))button(n,t('تحلیل تصویر و تنظیم شیب و کنتراست','Analyze sample and tune slant and contrast'),async()=>{
 let res=read(await run('ink',{file:await new Promise(ok=>pad.toBlob(ok,'image/jpeg',.94))}))
 threshold=Math.min(240,Math.max(50,Number(res.threshold)||165))
 const k=Math.tan(Math.min(15,Math.max(-15,Number(res.slant)||0))*Math.PI/180)
 const tmp=await createImageBitmap(pad)
 reset();g.save();g.transform(1,0,k,1,-200*k,0);g.drawImage(tmp,0,0);g.restore();tmp.close()
 feedback.textContent=String(res.tip||'').slice(0,260)
 })
 let publish=field(n,t('نمایش روی نوشته‌هایم برای دیگران','Use on my public posts'),'checkbox',me.ink)
 n.append(row)
 button(row,t('ساخت و ذخیرهٔ قلم','Build and save typeface'),()=>{
 if(!Object.keys(samples).length){feedback.textContent=t('ابتدا دست‌کم یک حرف را ثبت کنید.','Add at least one sample first.');return}
 return save('ink',{font:JSON.stringify(samples),ink:on(publish.checked)})
 },'btn')
 if(me.hasfont){
 let link=el('a','link',t('دریافت TTF','Download TTF'));link.href='/ai/font/'+uid+'?download=1';row.append(link)
 button(row,t('حذف قلم','Remove font'),()=>save('ink',{clear:'on'}),'link danger')
 let test=field(n,t('آزمون قلم ذخیره‌شده','Try saved typeface'),'textarea')
 test.style.fontFamily=await use(uid)+', '+getComputedStyle(test).fontFamily;test.style.fontSize='1.8rem'
 }
})
