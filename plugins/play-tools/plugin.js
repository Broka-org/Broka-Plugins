// Entries are registered by installed bundles. No analytics, chat history or network calls.
(() => {
  const fa = document.documentElement.lang.startsWith('fa')
  const t = (a,b) => fa ? a : b
  const el = (tag, cls, text) => {
    const n = document.createElement(tag)
    if (cls) n.className = cls
    if (text !== undefined) n.textContent = text
    if (tag === 'button') n.type = 'button'
    return n
  }
  const button = (text, fn, cls='bk-action') => {
    const b = el('button',cls,text)
    b.addEventListener('click',fn)
    return b
  }
  const tools = window.BrokaTools ||= {packs:[], games:[]}
  const selector='textarea[data-plain],textarea[name=comment],textarea[name=body],textarea[data-body]'
  const dialog=el('dialog','bk-pop')
  let cleanup=()=>{}
  function clear(){cleanup();cleanup=()=>{};dialog.replaceChildren()}
  dialog.addEventListener('close',clear)
  document.body.append(dialog)
  function show(title,field) {
    clear()
    const heading=el('div','bk-title')
    const h=el('strong','',title)
    const close=button('×',()=>dialog.close(),'bk-close')
    close.setAttribute('aria-label',t('بستن','Close'))
    heading.append(h,close)
    const body=el('div','bk-body')
    const status=el('div','bk-status')
    status.setAttribute('role','status')
    dialog.setAttribute('aria-label',title)
    dialog.append(heading,body,status)
    if(!dialog.open) dialog.showModal()
    const insert=text=>{
      if(!field || !field.isConnected || field.disabled || field.readOnly){
        status.textContent=t('ابتدا کادر نوشتن را فعال کنید.','Enable the composer first.')
        return
      }
      if(field.maxLength>0&&field.textLength-(field.selectionEnd-field.selectionStart)+text.length>field.maxLength){
        status.textContent=t('متن از حد مجاز طولانی‌تر می‌شود.','This would exceed the message limit.')
        return
      }
      field.setRangeText(text,field.selectionStart,field.selectionEnd,'end')
      field.dispatchEvent(new Event('input',{bubbles:true}))
      dialog.close()
      field.focus()
    }
    return {body,status,el,button,t,insert,canInsert:!!field}
  }
  function face(ctx,x,y,r,color){
    ctx.fillStyle=color;ctx.beginPath();ctx.arc(x,y,r,0,Math.PI*2);ctx.fill()
  }
  function draw(canvas,kind,i){
    const c=canvas.getContext('2d')
    const ink=kind==='pixel'?'#281c4a':'#43283c'
    if (kind==='pixel'){
      const tones=['#ffc16d','#81edce','#efaff6','#abbafa']
      for(let y=-6;y<=6;y++)for(let x=-6;x<=6;x++){
        if(x*x+y*y>39) continue
        c.fillStyle=x*x+y*y>29 ? ink:tones[i%4]
        c.fillRect(30+x*4,30+y*4,4,4)
      }
    }else{
      const gold=kind==='gold'
      const g=c.createRadialGradient(25,14,2,32,31,31)
      g.addColorStop(0,gold?'#fffbd3':'#e4faff')
      g.addColorStop(.63,gold?'#ffdd39':'#80cfff')
      g.addColorStop(1,gold?'#f68d0f':'#4379dd')
      face(c,32,32,30,gold?'#c16b12':'#295990')
      face(c,32,31,28,g)
      face(c,20,13,4,'#ffffff95')
    }
    c.fillStyle=ink;c.strokeStyle=ink;c.lineWidth=3.4;c.lineCap='round'
    const arc=(x,y,r,a,b)=>{c.beginPath();c.arc(x,y,r,a,b);c.stroke()}
    if(i===4){
      c.fillRect(10,22,44,4)
      ;[12,34].forEach(x=>{c.beginPath();c.roundRect(x,21,18,12,5);c.fill()})
    }else for(const x of [22,42]){
      if(i===3){c.fillStyle='#ca225a';c.font='bold 19px sans-serif';c.fillText('♥',x-8,32)}
      else if(i===1||i===7||i===10||i===2&&x===42)arc(x,28,5,Math.PI,2*Math.PI)
      else if(i===9||i===11){c.beginPath();c.moveTo(x-4,27);c.lineTo(x+4,27);c.stroke()}
      else face(c,x,26,i===5?4.7:3.3,ink)
    }
    c.fillStyle=ink
    if([1,3,7].includes(i)){c.beginPath();c.arc(32,35,12,0,Math.PI);c.fill();face(c,32,43,4,'#ee6683')}
    else if(i===5||i===9)face(c,32,41,5,ink)
    else if(i===8||i===11)arc(32,49,10,Math.PI+.4,2*Math.PI-.4)
    else arc(32,33,12,.32,Math.PI-.32)
    if(i===6)face(c,35,45,5,'#ef5675')
    if(i===8||i===1)face(c,47,35,4,'#18a5ed')
    if(i===10){face(c,15,34,4,'#f59680');face(c,49,34,4,'#f59680')}
    if(i===9){c.font='bold 18px monospace';c.fillText('z',48,16)}
    if(i===11)for(const x of [22,42]){c.beginPath();c.moveTo(x-6,x===22?17:22);c.lineTo(x+6,x===22?22:17);c.stroke()}
  }
  function pick(field){
    const {body,insert}=show(t('شکلک‌ها','Emoticons'),field)
    const tabs=el('div','bk-switch')
    const grid=el('div','bk-faces')
    const labels=t('لبخند،خنده،چشمک،عاشق،عینک،تعجب،شیطنت،شادی،گریه،خواب،خجالت،عصبانیت','Smile,Laugh,Wink,Love,Cool,Surprise,Playful,Joy,Cry,Sleep,Blush,Angry').split(fa?'،':',')
    for(const pack of tools.packs){
      const b=button(t(...pack.title),()=>{
        for(const x of tabs.children)x.setAttribute('aria-pressed',String(x===b))
        grid.replaceChildren()
        ;[...'🙂😂😉😍😎😮😛😄😢😴😊😠'].forEach((emoji,i)=>{
          const item=button('',()=>insert(emoji),'bk-face')
          const canvas=el('canvas');canvas.width=canvas.height=64
          draw(canvas,pack.kind,i);item.append(canvas)
          item.title=labels[i]+' '+emoji;item.setAttribute('aria-label',item.title)
          grid.append(item)
        })
        for(const emoji of pack.extra) grid.append(button(emoji,()=>insert(emoji),'bk-face'))
      })
      tabs.append(b)
    }
    body.append(tabs,grid,el('small','',t('شکلک‌ها به‌صورت یونیکد ارسال می‌شوند.','Sent as Unicode for compatibility.')))
    tabs.firstChild.click()
  }
  function games(field){
    const ui=show(t('اتاق بازی','Game room'),field)
    for(const g of tools.games){
      const tile=button(t(...g.title),()=>{
        const screen=show(t(...g.title),field)
        screen.body.before(button(t('بازگشت به بازی‌ها','All games'),()=>games(field),'bk-back'))
        cleanup=g.start(screen)||(()=>{})
      },'bk-game')
      tile.prepend(el('span','bk-symbol',g.icon))
      tile.append(el('small','',t(...g.hint)))
      ui.body.append(tile)
    }
  }
  function mount(field){
    if(field.dataset.bkReady)return
    field.dataset.bkReady='1'
    const tray=el('div','bk-tray')
    const wrap=el('div','bk-field')
    field.before(wrap);wrap.append(field,tray)
    if(tools.packs.length)tray.append(button(t('☻ شکلک','☻ Emoticons'),()=>pick(field),'bk-emoji'))
    if(tools.games.length)tray.append(button(t('◈ بازی','◈ Games'),()=>games(field),'bk-games'))
    const sync=()=>{ for(const child of tray.children) child.disabled=field.disabled||field.readOnly }
    new MutationObserver(sync).observe(field,{attributes:true,attributeFilter:['disabled','readonly']})
    sync()
    if(!tray.childElementCount)tray.hidden=true
  }
  document.addEventListener('DOMContentLoaded',()=>{
    for(const field of document.querySelectorAll(selector))mount(field)
    if(tools.games.length&&!document.querySelector(selector)&&!document.querySelector('input[type=password]')){
      const target=document.querySelector('main')
      if(target){
        const open=button(t('◈ اتاق بازی','◈ Game room'),()=>games(null),'bk-action bk-launch')
        target.append(open)
      }
    }
  })
})()
