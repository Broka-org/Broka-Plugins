;(window.BrokaTools ||= []).push(({$,all,consent,run,button,studio,box,el,field,t,writers,Notice})=>{
 if(!consent('speech'))return
 const transcribe=async(file)=>{
 if(file.size>20971520)throw new Notice(t('حداکثر ۲۰ مگابایت','20 MiB maximum'))
 return (await run('speech',{file})).text
 }
 if(studio){
 let n=box(studio,t('رونوشت صدا و ویدیو','Media transcript'),t('تا ۲۰ مگابایت · فقط فایل مجاز خودتان را انتخاب کنید. پشتیبانی از قالب به مدل بستگی دارد.','Up to 20 MiB. Choose media you have permission to share. Formats depend on the provider.'))
 let picker=field(n,t('انتخاب فایل','Choose media'),'file'),out=el('output','ai-output')
 picker.accept='audio/*,video/mp4,video/webm'
 button(n,t('ارسال و تبدیل به متن','Send and transcribe'),async()=>{if(picker.files[0])out.textContent=await transcribe(picker.files[0])})
 n.append(out)
 }
 for(let media of all('audio[src^="/asset/"],video[src^="/asset/"]')){
 let id=media.getAttribute('src').split('/').pop()
 let n=el('div','stack'),out=el('output','ai-output')
 media.after(n)
 button(n,t('رونوشت با اجازهٔ صاحب اثر','Transcribe with author consent'),async()=>{out.textContent=(await run('speech',{asset:id})).text},'link')
 n.append(out)
 }
 if(!navigator.mediaDevices?.getUserMedia||!window.MediaRecorder)return
 let active
 for(let {tray,insert,out} of writers){
 let rec,file,clip,timer
 const start=t('دیکته','Dictate'),stop=t('پایان ضبط','Stop recording')
 let mic=button(tray,start,async b=>{
 if(rec?.state==='recording'){rec.stop();return}
 if(active)return
 active=true
 let stream
 try{
 stream=await navigator.mediaDevices.getUserMedia({audio:true})
 const parts=[]
 rec=new MediaRecorder(stream)
 rec.ondataavailable=e=>{if(e.data.size)parts.push(e.data)}
 rec.onstop=()=>{
 active=false;clearTimeout(timer);stream.getTracks().forEach(x=>x.stop())
 file=new Blob(parts,{type:rec.mimeType});b.textContent=start
 out.replaceChildren()
 clip=el('audio');clip.controls=true;clip.src=URL.createObjectURL(file)
 out.append(clip)
 const clear=()=>{URL.revokeObjectURL(clip.src);out.replaceChildren();file=null;b.disabled=false}
 b.disabled=true
 button(out,t('ارسال برای تبدیل','Send for transcription'),async btn=>{
 cancel.disabled=true
 try{
 let text=await transcribe(file)
 clear();out.textContent=text
 button(out,t('درج در نوشته','Insert in draft'),()=>{insert(text);out.replaceChildren()})
 }finally{cancel.disabled=false}
 })
 let cancel=button(out,t('دور انداختن','Discard'),clear,'link')
 }
 rec.start();b.textContent=stop;timer=setTimeout(()=>{if(rec.state==='recording')rec.stop()},180000)
 }catch(e){active=false;stream?.getTracks().forEach(x=>x.stop());throw e}
 })
 addEventListener('pagehide',()=>{if(rec?.state==='recording')rec.stop();if(clip)URL.revokeObjectURL(clip.src)})
 }
})
