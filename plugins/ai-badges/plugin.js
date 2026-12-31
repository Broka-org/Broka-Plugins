;(window.BrokaTools ||= []).push(({$,consent,el,button,t,run,set,read,field})=>{
 const f=$('#badge-editor')
 if(!f||!consent('badges'))return
 const n=el('div','inline ai-tray')
 f.querySelector('h2').after(n)
 const brief=field(n,t('توضیح برای طراح نشان','Badge design brief'))
 brief.maxLength=500
 button(n,t('ایجاد پیش‌نویس','Design badge'),async()=>{
 if(!brief.value.trim()){brief.focus();return}
 const fields={}
 for(const k of ['label','symbol','detail','color'])fields[k]=f.elements.namedItem(k)
 set(fields,read(await run('badges',{text:brief.value})))
 })
})
