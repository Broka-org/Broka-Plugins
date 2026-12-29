(() => {
 const $=s=>document.querySelector(s), $$=s=>document.querySelectorAll(s)
 const labels=document.getElementById("ui-text").dataset
 {
$('.search-more')?.addEventListener("click",()=>{
 $(".filters").open=false
 $("#advanced").showModal()
})
$('button[data-close]')?.addEventListener("click",()=>$("#advanced").close())

}
})()
