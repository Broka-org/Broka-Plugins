;(window.BrokaTools ||= []).push(api=>{
 const {avatar,moods,button,el,consent,me,writers,authors,state,$,people,t,run,read}=api
 if(!avatar)return
 const map={laugh:'laugh','😂':'laugh','♥':'love',like:'happy',wow:'wow',love:'love',sad:'sad','💡':'wow',thanks:'happy','👏':'happy','✨':'love'}
 for(let v of state.votes||[]){
 const post=document.getElementById(v.ref);if(!post)continue
 let row=$('.ai-votes',post)
 if(!row){row=el('div','inline ai-votes');($('.reactions',post)||post).append(row)}
 const icon=avatar(v.portrait,map[v.code]||'calm','hidden',26);icon.title+=' · '+v.code;row.append(icon)
 }
 for(let n of authors){
 const body=$('.rich,.prose,:scope > span[dir]',n),p=people.get(n.dataset.bkUser)
 if(!body||!p?.portrait)continue
 let walker=document.createTreeWalker(body,NodeFilter.SHOW_TEXT),nodes=[]
 while(walker.nextNode())if(!walker.currentNode.parentElement.closest('pre,code,a,math,.katex,blockquote'))nodes.push(walker.currentNode)
 let left=36
 for(let node of nodes){
 const pieces=node.data.split(/:me-(calm|happy|sad|love|wow|angry|laugh):/g)
 if(pieces.length<2||pieces.length>left*2+1)continue
 node.replaceWith(...pieces.map((x,i)=>i%2?(left--,avatar(p.portrait,x,'hidden',28)):x))
 }
 }
 for(let {tray,input,insert,out} of writers){
 if(me.portrait){
 const picker=el('details','ai-emoji');picker.append(el('summary','link',t('حالت من','My emoji')));tray.append(picker)
 for(let [m,label] of moods){let b=button(picker,'',()=>{insert(' :me-'+m+': ');picker.open=false},'plain');b.title=label;b.append(avatar(me.portrait,m,'hidden',32))}
 }
 if(consent('emoji'))button(tray,t('پیشنهاد ایموجی','Suggest emoji'),async()=>{
 if(!input.value.trim()){input.focus();return}
 let {mood,emoji}=read(await run('emoji',{text:input.value.slice(-5000)}))
 out.replaceChildren()
 if(typeof emoji==='string'&&emoji.length<=14&&/\p{Extended_Pictographic}/u.test(emoji))button(out,emoji,()=>insert(emoji),'plain')
 if(me.portrait&&moods.some(([m])=>m===mood))button(out,'',()=>insert(' :me-'+mood+': '),'plain').append(avatar(me.portrait,mood,'hidden',38))
 })
 }
})
