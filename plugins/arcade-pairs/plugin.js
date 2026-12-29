(() => {
 const tools=window.BrokaTools||={packs:[],games:[]}
 tools.games.push({icon:'✿',title:['جفت‌های رنگی','Color pairs'],hint:['هشت جفت را پیدا کنید','Find eight matching pairs'],start({body,status,el,button,t}){
  const grid=el('div','bk-grid bk-pairs')
  let timer
  function start(){
   clearTimeout(timer)
   grid.replaceChildren()
   const symbols=Array.from('🦋🌼🌈🍉🪁🐬🍀🪐'.repeat(2))
   for(let i=15;i>0;i--){const j=Math.floor(Math.random()*(i+1));[symbols[i],symbols[j]]=[symbols[j],symbols[i]]}
   let first=null,busy=false,turns=0,n=0
   function score(){status.textContent=(n===8?t('آفرین! ','Complete! '):'')+n+'/8 · '+turns+t(' حرکت',' turns')}
   symbols.forEach((face,i)=>{
    const card=button('✧',()=>{
     if(busy||card.disabled||first===card)return
     card.textContent=face;card.setAttribute('aria-label',face)
     if(!first){first=card;return}
     turns++
     if(first.textContent===face){
      first.disabled=card.disabled=true;n++;first=null;score();return
     }
     score();busy=true
     timer=setTimeout(()=>{for(const tile of [first,card]){tile.textContent='✧';tile.setAttribute('aria-label',tile.dataset.label)}first=null;busy=false},700)
    },'bk-tile')
    card.dataset.label=t('کارت ','Card ')+(i+1);card.setAttribute('aria-label',card.dataset.label)
    grid.append(card)
   })
   score()
  }
  body.append(grid,button(t('چیدمان تازه','Shuffle and restart'),start));start()
  return ()=>clearTimeout(timer)
 }})
})()
