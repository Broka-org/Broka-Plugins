(() => {
 const $=s=>document.querySelector(s), $$=s=>document.querySelectorAll(s)
 const labels=document.getElementById("ui-text").dataset
 {
const album=[...$$('img.attachment')]
if(album.length){
 const lightbox=document.createElement('dialog')
 lightbox.className='lightbox'
 const photo=new Image(),controls=document.createElement('div')
 controls.className='inline'
 let at=0
 function show(i){
  at=(i+album.length)%album.length
  photo.src=album[at].src
  photo.alt=album[at].alt||String(at+1)
  if(!lightbox.open)lightbox.showModal()
 }
 function control(label,fn){
  const b=document.createElement('button')
  b.className='btn alt';b.textContent=label;b.onclick=fn;controls.append(b)
 }
 control(labels.textClose,()=>lightbox.close())
 if(album.length>1){
  control(labels.textPrev,()=>show(at-1))
  control(labels.textNext,()=>show(at+1))
 }
 lightbox.onkeydown=e=>{
  if(e.key==='ArrowRight'||e.key==='ArrowLeft')show(at+((e.key==='ArrowRight')===(document.documentElement.dir==='ltr')?1:-1))
 }
 lightbox.append(photo,controls)
 document.body.append(lightbox)
 album.forEach((p,i)=>{
  p.tabIndex=0;p.setAttribute('role','button')
  p.setAttribute('aria-label',(labels.textEnlarge)+(i+1))
  p.onclick=()=>show(i)
  p.onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();show(i)}}
 })
}

}
})()
