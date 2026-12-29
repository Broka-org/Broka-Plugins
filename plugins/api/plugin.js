(() => {
 const $=s=>document.querySelector(s), $$=s=>document.querySelectorAll(s)
 const labels=document.getElementById("ui-text").dataset
 {
 const title=$('[data-suggest]')
 if(title){
  let debounce
  const matches=$('[data-matches]')
  title.addEventListener("input",()=>{
   clearTimeout(debounce)
   const q=title.value.trim();matches.hidden=true
   if(q.length<4)return
   debounce=setTimeout(async()=>{
    try{
     let r=await fetch("/api/v1/topics?q="+encodeURIComponent(q))
     let results=(await r.json()).topics.slice(0,3)
     if(q!==title.value.trim())return
     matches.querySelector("div").replaceChildren(...results.map(t=>{
      let a=document.createElement("a");a.href="/t/"+t.id;a.textContent=t.title;a.target="_blank";a.rel="noopener";return a
     }))
     matches.hidden=!results.length
    }catch{}
   },450)
  })
 }
}
})()
