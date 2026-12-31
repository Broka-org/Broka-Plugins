;(window.BrokaTools ||= []).push(({consent,button,t,run,el,$})=>{
 let h=$('[data-bk-thread]')
 if(!h||!consent('summary'))return
 let section=el('details','panel box stack ai-box'),summary=el('summary','link',t('خلاصهٔ بحث','Discussion digest'))
 section.append(summary,el('small','',t('در هر مرحله تا ۴۰ نوشتهٔ عمومی با رضایت نویسندگان خوانده می‌شود. از تازه‌ترین نوشته شروع کنید و در صورت نیاز به عقب بروید. هر مرحله یک درخواست است.','Read up to 40 public posts from consenting authors per section, newest first. Each section costs one request.')))
 let out=el('output','ai-output');out.dir='auto'
 let before='',count=0
 button(section,t('ساخت چکیده','Generate digest'),async btn=>{
 if(!before){out.replaceChildren();count=0}
 const x=await run('summary',{tid:h.dataset.bkThread,before})
 count+=x.included
 let caption=t('تعداد نوشته‌ها در این بخش','Posts in section')+' · '+x.included
 if(x.shortened)caption+=t(' · برخی نوشته‌ها کوتاه شده‌اند',' · some posts truncated')
 if(!x.more)caption+=t(' · پایان، مجموع ',' · end, total ')+count
 out.prepend(el('strong','',caption),el('p','',x.text))
 out.scrollTop=0
 before=x.more?x.before:''
 btn.textContent=x.more?t('ادامه با نوشته‌های قدیمی‌تر','Summarize earlier posts'):t('از نو','Start over')
 })
 section.append(out);h.parentElement.after(section)
})
