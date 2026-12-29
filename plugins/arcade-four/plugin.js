(() => {
 const tools=window.BrokaTools||={packs:[],games:[]}
 tools.games.push({icon:'●',title:['چهار مهره','Four in line'],hint:['با دوست یا رایانه · ارسال نوبت','Local, computer or share a turn'],start({body,status,el,button,t,canInsert,insert}){
  let moves='',mode='local',busy=false,timer,handed=false
  const grid=el('div','bk-grid bk-four')
  const controls=el('div','bk-switch')
  const code=el('input','bk-code');code.placeholder='B4-1234';code.maxLength=45;code.autocomplete='off'
  code.setAttribute('aria-label',t('کد بازی','Game code'))
  const buttons=[]
  function state(seq){
   const board=Array(42).fill(0)
   let win=[]
   for(let n=0;n<seq.length;n++){
    if(win.length)return null
    const col=Number(seq[n])-1,p=n%2+1
    let row=5
    while(row>=0&&board[row*7+col])row--
    if(row<0)return null
    board[row*7+col]=p
    for(const [x,y] of [[1,0],[1,1],[0,1],[1,-1]]){
     const line=[row*7+col]
     for(const sign of [-1,1]){
      let a=col+x*sign,b=row+y*sign
      while(a>=0&&a<7&&b>=0&&b<6&&board[b*7+a]===p){
       line.push(b*7+a);a+=x*sign;b+=y*sign
      }
     }
     if(line.length>=4)win=line
    }
   }
   return {board,win}
  }
  function render(){
   const {board,win}=state(moves)
   const done=win.length||moves.length===42
   grid.replaceChildren()
   for(let j=0;j<board.length;j++){
    const col=j%7
    const b=button('',()=>move(String(col+1)),'bk-tile')
    b.dataset.p=board[j]
    b.disabled=!!(done||busy||handed||board[col])
    b.tabIndex=j<7?0:-1
    b.setAttribute('aria-label',t('ستون ','Column ')+(col+1)+', '+['○','● 1','● 2'][board[j]])
    if(win.includes(j))b.dataset.win='1'
    grid.append(b)
   }
   code.value=moves?'B4-'+moves:''
   status.textContent=win.length?(moves.length%2?t('قرمز برنده شد','Red wins'):t('زرد برنده شد','Yellow wins')):done?t('مساوی','Draw'):busy?t('نوبت رایانه','Thinking…'):handed?t('کد را برای نفر بعد بفرستید','Share this turn'):moves.length%2?t('نوبت زرد','Yellow to move'):t('نوبت قرمز','Red to move')
   buttons.forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.mode===mode)))
   share.hidden=!moves||!canInsert
  }
  function move(column){
   if(busy||handed||!state(moves+column))return
   moves+=column
   if(mode==='relay')handed=true
   if(mode==='cpu'&&!state(moves).win.length&&moves.length<42){
    busy=true
    timer=setTimeout(()=>{
     const choices=['4','3','5','2','6','1','7'].filter(c=>state(moves+c))
     const pick=choices.find(c=>state(moves+c).win.length)||choices.find(c=>!choices.some(d=>state(moves+c+d)?.win.length))||choices[0]
     moves+=pick;busy=false;render()
    },320)
   }
   render()
  }
  function reset(next){clearTimeout(timer);moves='';busy=false;handed=false;mode=next;render()}
  for(const [key,label] of [['local',t('دونفره','Local')],['cpu',t('رایانه','CPU')],['relay',t('نوبتی در چت','Chat turns')]]){
   const b=button(label,()=>reset(key));b.dataset.mode=key;controls.append(b);buttons.push(b)
  }
  const load=button(t('ادامه از کد','Load code'),()=>{
   const value=code.value.trim()
   if(!/^B4-[1-7]{1,42}$/.test(value)||!state(value.slice(3))){status.textContent=t('کد بازی معتبر نیست','Invalid game code');return}
   reset('relay');moves=value.slice(3);render()
  })
  const share=button(t('درج کد در پیام','Insert turn in draft'),()=>insert('B4-'+moves))
  body.append(controls,grid,el('small','',t('برای بازی در گفتگو، کد پیام دوستتان را اینجا بچسبانید. پس از یک حرکت، کد تازه را ارسال کنید.','Paste a friend’s code, make one move, then share the new code.')),code,load,share,button(t('از نو','Restart'),()=>reset(mode)))
  render()
  return ()=>clearTimeout(timer)
 }})
})()
