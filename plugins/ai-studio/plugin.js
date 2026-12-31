(()=>{
'use strict'
const $=(s,root=document)=>root.querySelector(s),all=(s,root=document)=>Array.from(root.querySelectorAll(s))
const t=(fa,en)=>document.documentElement.lang.startsWith('fa')?fa:en
const el=(tag,cls='',txt='')=>{let n=document.createElement(tag);if(cls)n.className=cls;n.textContent=txt;return n}
function box(parent,title,sub){
 let n=el('section','panel box stack ai-box')
 n.append(el('h2','',title))
 if(sub)n.append(el('small','',sub))
 parent.append(n);return n
}
function field(parent,text,type='text',v=''){
 const label=el('label',type==='checkbox'?'inline':'stack')
 let n=el(type==='textarea'?'textarea':Array.isArray(type)?'select':'input')
 if(Array.isArray(type)){for(let x of type)n.add(new Option(x[1],x[0]))}
 else if(type!=='textarea')n.type=type
 if(type==='checkbox')n.checked=!!v
 else if(type!=='file')n.value=v||''
 if(type==='color')n.dir='ltr'
 label.append(el('span','',text),n);parent.append(label)
 return n
}
function button(parent,title,job,style='btn alt'){
 const b=el('button',style,title);b.type='button';parent.append(b)
 b.addEventListener('click',async()=>{
 b.disabled=true;b.setAttribute('aria-busy','true')
 try{await job(b)}
 catch(e){alert(e instanceof Notice?e.message:t('عملیات انجام نشد. ورودی و اتصال را بررسی کنید.','Could not finish. Check your input and connection.'))}
 finally{b.disabled=false;b.removeAttribute('aria-busy')}
 })
 return b
}
class Notice extends Error{}
const on=ok=>ok?'on':''
async function post(path,data){
 let f=new FormData()
 f.append('csrf',$('[name=csrf]').value)
 for(let [k,v] of Object.entries(data))f.append(k,v)
 let r=await fetch(path,{method:'POST',body:f,redirect:'error',cache:'no-store',credentials:'same-origin'})
 if(!r.ok){
 let messages={
 403:t('اجازهٔ این عملیات را ندارید. تنظیمات رضایت را بازبینی کنید.','Permission denied. Check sharing settings.'),
 404:t('محتوا در دسترس نیست یا صاحب اثر اجازه نداده است.','Content unavailable or the author has not opted in.'),
 422:t('ورودی، نوع پرونده یا تعداد نوشته‌های مجاز را بررسی کنید.','Check input, file type and eligible public posts.'),
 429:t('سهمیه یا ظرفیت کافی نیست. بعداً امتحان کنید.','Quota or capacity reached. Try later.'),
 503:t('سرویس فعلاً در دسترس نیست. متن شما تغییری نکرد.','Provider unavailable. Your draft is unchanged.')}
 throw new Notice(messages[r.status]||t('خطای درخواست','Request failed'))
 }
 return r.json()
}
const save=async(op,values)=>{await post('/ai',{op,...values});location.reload()}
const read=data=>{
 try{return JSON.parse(data.text.replace(/^```(?:json)?\s*|\s*```$/gi,''))}
 catch{throw new Notice(t('پاسخ مدل قالب معتبر ندارد.','Invalid structured answer.'))}
}
function set(fields,values){
 for(let [key,input] of Object.entries(fields)){
 const v=values?.[key]
 if(input.type==='checkbox'){if(typeof v==='boolean')input.checked=v;continue}
 if(typeof v!=='string'||input.type==='color'&&!/^#[a-f0-9]{6}$/i.test(v))continue
 if(input.tagName==='SELECT'&&![...input.options].some(o=>o.value===v))continue
 input.value=v.slice(0,input.maxLength>0?input.maxLength:600)
 }
}
function values(fields){
 return Object.fromEntries(Object.entries(fields).map(([k,v])=>[k,v.type==='checkbox'?on(v.checked):v.value]))
}
const ids=nodes=>[...new Set(nodes.filter(x=>+x>0))].slice(0,100).join(',')
async function main(){
 const uid=document.body.dataset.bkId,studio=$('#ai-studio'),mine=+uid>0
 const authors=all('[data-bk-user]'),profile=$('[data-ai-profile]')
 const query=new URLSearchParams({ids:ids([uid,profile?.dataset.aiProfile,...authors.map(n=>n.dataset.bkUser)]),p:ids(all('.post[id^=p]').map(n=>n.id.slice(1))),s:ids(all('.bk-entry[id^=s]').map(n=>n.id.slice(1)))})
 let r=await fetch('/ai/context?'+query,{cache:'no-store',redirect:'error'})
 if(!r.ok)throw Error()
 const state=await r.json(),me=state.me||{},people=new Map((state.people||[]).map(x=>[String(x.id),x]))
 const labels={proof:t('بازبینی نگارش · متن انتخابی','Writing review · selected draft'),emoji:t('پیشنهاد ایموجی · پیش‌نویس','Emoji suggestions · draft'),avatar:t('طراحی چهره · عکس انتخابی','Portrait design · selected photo'),ink:t('تحلیل دست‌خط · تصویر نمونه','Handwriting analysis · sample image'),speech:t('رونوشت · دیکته، فایل انتخابی و اجازهٔ پردازش صدای عمومی من به درخواست دیگران','Transcription · dictation, uploads and letting members process my public recordings'),summary:t('خلاصه · اجازهٔ استفاده از نوشته‌های عمومی من در خلاصه‌ها برای سایر اعضا','Summaries · include my public posts in summaries for other members'),profile:t('پیش‌نویس معرفی · فعالیت عمومی من','Profile draft · my public activity'),badges:t('طراحی نشان · توضیح مدیر','Badge design · admin brief'),brand:t('طرح برند · توضیح مدیر','Brand design · admin brief')}
 const consent=k=>mine&&state.available[k]&&me.consent?.includes(k)
 async function run(feature,args){
 if(!consent(feature))throw new Notice(t('ابتدا در استودیو رضایت بدهید.','First opt in at /ai.'))
 return post('/ai/run',{feature,send:'on',endpoint:state.endpoint,...args})
 }
 if(studio){
 const primary=studio.dataset.primary==='true'
 const a=box(studio,t('کنترل داده‌ها','Sharing controls'),t('قابلیت‌ها اختیاری‌اند. پردازش در سرویس زیر انجام می‌شود. هیچ داده‌ای به بروکالب نمی‌رود. لغو رضایت ارسال‌های بعدی را متوقف می‌کند. پاسخ‌های مدل ممکن است خطا داشته باشند.','Processing is optional and uses the provider below. No data goes to Broka Lab. Revocation stops future sharing. AI results may be inaccurate.'))
 let site=el('b','ai-endpoint',state.endpoint||t('اتصال فعال نیست. ابزارهای محلی همچنان در دسترس‌اند.','No active connection. Local tools remain available.'));site.dir='ltr';a.append(site)
 if(primary){let link=el('a','link',t('مدیریت اتصال','Provider settings'));link.href='/admin/ai';a.append(link)}
 const toggles={},grid=el('div','ai-columns');a.append(grid)
 for(let [k,title] of Object.entries(labels)){
 if(!state.tools[k]||k==='brand'&&!primary||k==='badges'&&studio.dataset.admin!=='true')continue
 let input=field(grid,title,'checkbox',me.consent?.includes(k));input.disabled=!state.available[k]&&!input.checked
 if(!state.available[k])input.parentElement.append(el('small','',t('اتصال این ابزار فعال نیست','Provider tool disabled')))
 toggles[k]=input
 }
 if(state.tools.ink)toggles.default=field(a,t('همهٔ نوشته‌ها با فونت سایت نمایش داده شود','Always read in site typeface'),'checkbox',me.default_font)
 let row=el('div','inline');a.append(row)
 button(row,t('ذخیرهٔ انتخاب‌ها','Save preferences'),()=>save('consent',{endpoint:state.endpoint||'',...values(toggles)}),'btn')
 button(row,t('پاک کردن تنظیمات و آثار من','Erase my settings and creations'),()=>{if(confirm(t('اطلاعات استودیوی من پاک شود؟','Erase your studio settings and designs?')))return save('erase',{})},'link danger')
 }
 let writers=mine?all('form[data-draft] textarea[name=body],form[action="/social"] [name=body],form[action^="/p/"] textarea[name=body]').filter(n=>n.tagName==='TEXTAREA').map(input=>{
 let tray=el('div','inline ai-tray'),out=el('output','ai-output');out.dir='auto';out.setAttribute('aria-live','polite')
 const ref=input.closest('label')||input
 ref.after(tray,out)
 return {input,tray,out,insert:s=>{input.setRangeText(s,input.selectionStart,input.selectionEnd,'end');input.dispatchEvent(new Event('input',{bubbles:true}));input.focus()}}
 }):[]
 const api={uid,mine,me,state,people,authors,profile,studio,writers,consent,run,read,save,el,box,t,button,field,set,values,on,$,all,Notice}
 for(let fn of window.BrokaTools||[])try{await fn(api)}catch{if(studio)studio.append(el('p','',t('یکی از ابزارها بارگیری نشد.','A tool could not be loaded.')))}
 for(let {tray} of writers){
 if(state.tools.proof||state.tools.emoji||state.tools.speech||state.tools.ink){
 let link=el('a','link',t('✦ ابزارهای من','✦ My tools'));link.href='/ai';tray.append(link)
 }
 }
}
document.addEventListener('DOMContentLoaded',()=>main().catch(()=>{const n=$('#ai-studio');if(n)n.append(el('p','',t('بارگذاری نشد. صفحه را تازه کنید.','Refresh to load settings.')))}))
})()
