;(window.BrokaTools ||= []).push(({writers,consent,button,t,run})=>{
 if(!consent('proof'))return
 for(let {tray,input,out} of writers)button(tray,t('بررسی نگارش','Review writing'),async()=>{
 let text=input.value.substring(input.selectionStart,input.selectionEnd)||input.value
 if(!text.trim()){input.focus();return}
 out.textContent=(await run('proof',{text})).text
 })
})
