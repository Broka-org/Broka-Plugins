(() => {
 const $=s=>document.querySelector(s), $$=s=>document.querySelectorAll(s)
 const labels=document.getElementById("ui-text").dataset
 if('serviceWorker' in navigator&&window.isSecureContext){
 const push=$('[data-push]')
 if(push&&'PushManager' in window){
  push.hidden=false
  push.onclick=async()=>{
   push.disabled=true
   try{
    const reg=await navigator.serviceWorker.ready
    let sub=await reg.pushManager.getSubscription()
    const data=new URLSearchParams({csrf:$('input[name=csrf]').value})
    if(push.dataset.enabled==='true'){
     if(sub)await sub.unsubscribe()
     data.set('action','remove')
    }else{
     if(!sub)sub=await reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:push.dataset.push})
     const info=sub.toJSON()
     for(const [k,v] of Object.entries({endpoint:info.endpoint,...info.keys}))data.set(k,v)
    }
    if(!(await fetch('/device',{method:'POST',body:data})).ok)throw Error()
    location.reload()
   }catch{push.disabled=false;push.textContent=labels.textNotify}
  }
 }
}
})()
