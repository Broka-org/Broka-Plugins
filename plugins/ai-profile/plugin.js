;(window.BrokaTools ||= []).push(({studio,me,el,t,button,field,set,values,box,consent,read,run,save,people,profile})=>{
 if(profile){
 const p=people.get(profile.dataset.aiProfile)
 if(p?.introduction){
 let card=box(profile,t('به روایت من','In my words'))
 let bio=el('p','',p.introduction);bio.dir='auto';card.append(bio)
 let row=el('div','inline');card.append(row)
 for(let tag of p.tags.split(/[,،]/).filter(s=>s.trim()))row.append(el('span','pill',tag.trim()))
 }
 }
 if(!studio)return
 let n=box(studio,t('معرفی من','About me'),t('پیش‌نویس از حداکثر ۲۸ نوشتهٔ عمومی اخیر خودتان ساخته می‌شود. فقط آنچه تأیید کنید منتشر خواهد شد.','Uses up to 28 recent public contributions of your own. Review before publishing.'))
 let fields={bio:field(n,t('معرفی','Introduction'),'textarea',me.introduction),tags:field(n,t('برچسب‌ها با ویرگول','Comma-separated tags'),'text',me.tags)}
 fields.bio.maxLength=500;fields.tags.maxLength=150
 let row=el('div','inline');n.append(row)
 if(consent('profile'))button(row,t('پیشنهاد از روی فعالیت من','Suggest from my activity'),async()=>set(fields,read(await run('profile',{}))))
 button(row,t('انتشار در پروفایل','Publish on profile'),()=>save('profile',values(fields)),'btn')
 if(me.introduction)button(row,t('حذف معرفی','Remove introduction'),()=>save('profile',{clear:'on'}),'link danger')
})
