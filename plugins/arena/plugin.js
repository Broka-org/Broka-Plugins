(() => {
"use strict";
const root=document.querySelector('#arena');
if(!root)return;
const t=(fa,en)=>document.documentElement.dir==='rtl'?fa:en;
function el(tag,txt='',cls=''){
 const e=document.createElement(tag);e.className=cls;e.textContent=txt;return e
}
function button(txt,action){
 const b=el('button',txt,'btn');b.type='button';b.onclick=action;return b
}
function field(label,max=90){
 const e=el('input');e.maxLength=max;e.placeholder=label;e.setAttribute("aria-label",label);return e
}
function choices(items){
 const e=el('select');for(const [v,k] of items)e.add(new Option(k,v));return e
}
const error=el('p','','arena-error'),body=el('div','','stack'),call=el('div','','stack');
error.role='alert';root.append(error,call,body);
const room=location.hash.slice(1),path='/arena?data=1';
let last='',busy=false,cursor=0,revision=0,csrf=root.dataset.csrf;
const title=k=>k==='meet'?t('تماس','Call'):window.BrokaGames?.[k]?.[document.documentElement.dir==='rtl'?0:1]||k;
async function request(values){
 const options=values?{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams({csrf,rev:revision,...values})}:{};
 options.headers={...options.headers,'X-Broka-Room':room};
 const r=await fetch(path+'&cursor='+cursor,{...options,redirect:'error',cache:'no-store'});
 if([401,403,404].includes(r.status)&&!values)window.BrokaEndCall?.();
 if(!r.ok)throw Error(({403:t('دسترسی ندارید','Permission denied'),404:t('اتاق بسته یا نامعتبر است','Room closed or invalid'),409:t('نوبت تغییر کرده است','Room changed'),422:t('مدیر باید ابتدا پرسش وارد کند','Ask staff to add prompts first')})[r.status]||t('درخواست نامعتبر یا حرکت غیرمجاز','Invalid request or move'));
 return r.json()
}
function enter(code){location.hash=code}
window.addEventListener('hashchange',()=>location.reload());
async function update(values){
 if(busy)return;
 busy=true;
 if(values)error.textContent='';
 try {
  const d=await request(values);csrf=d.csrf;
  if(d.closed)return enter('');
  if(d.code)return enter(d.code);
  if(!room){
   if(!last||values)lobby(d);
   last='lobby';return
  }
  if(d.seat<0)window.BrokaEndCall?.();
  if(d.calls&&d.seat>=0&&window.BrokaCall)await window.BrokaCall(call,d,request,t);
  for(const s of d.signals||[])cursor=Math.max(cursor,s.id);
  const marker=d.revision+':'+d.state.Phase;
  if(marker!==last){revision=d.revision;render(d);last=marker}
 }catch(e){error.textContent=e.message}
 finally{busy=false}
}
const act=(op,value='')=>update({op,value});
function lobby(d){
 body.replaceChildren();
 const game=choices((d.games||[]).map(k=>[k,title(k)])),name=field(t('نام اتاق','Room name')),check=el('input'),label=el('label',t('نمایش عمومی و ورود تماشاگر','List publicly with spectators'));
 check.type='checkbox';label.prepend(check);
 if(game.length){
  game.onchange=()=>{label.hidden=game.value==='meet'};game.onchange();
  body.append(el('h2',t('اتاق تازه','New room')),game,name,label,button(t('ساخت اتاق','Create room'),()=>update({op:'create',title:name.value,game:game.value,public:check.checked?'on':''})))
 }else body.append(el('p',t('یک افزونهٔ بازی یا تماس فعال کنید.','Enable a game or the call package.')));
 body.append(el('h2',t('اتاق‌ها','Rooms')),button(t('تازه‌سازی','Refresh'),()=>location.reload()));
 for(const x of d.tables||[])body.append(button(title(x.game)+' · '+x.title+' · '+x.seats,()=>enter(x.code)));
 if(!d.staff)return;
 const kind=choices([['truth',t('حقیقت','Truth')],['dare',t('جرئت','Dare')],['names',title('names')]]),prompt=field(t('متن پرسش یا حرف و دسته‌ها','Prompt or letter and categories'),360);
 body.append(el('h2',t('بانک پرسش‌ها','Prompts')),kind,prompt,button(t('افزودن','Add'),()=>update({op:'prompt',kind:kind.value,prompt:prompt.value})));
 for(const p of d.prompts||[])body.append(button('× '+p.kind+' · '+p.body,()=>update({op:'delete-prompt',id:p.id})))
}
function render(d){
 const s=d.state,g=d.game,active=d.seat>=0,turn=s.Turn===d.seat,done=s.Phase==='done',name=id=>d.players.find(p=>p.id==id)?.name||'#'+id;
 const link=field(t('پیوند خصوصی','Private link'));link.readOnly=true;link.value=location.href;link.onclick=()=>link.select();
 const menu=el('div','','inline');menu.append(button(t('بازگشت','Lobby'),()=>enter('')),button(t('کپی دعوت','Copy invitation'),()=>navigator.clipboard.writeText(link.value).catch(()=>link.select())));
 body.replaceChildren(el('h2',title(g)+' · '+d.title),menu,el('small',t('هرکس پیوند را داشته باشد می‌تواند وارد شود. آن را در گفت‌وگوی امن بفرستید.','Anyone with this link can enter. Share it in an encrypted message.')),link);
 body.append(el('strong',d.players.map((p,i)=>((s.Out||[]).includes(p.id)?'× ':i===s.Turn&&s.Phase&&!done&&!['mafia','bingo','names','bracket'].includes(g)?'● ':'')+p.name).join('   ·   ')));
 if(!active)body.append(el('p',t('تماشاگر','Spectator')));
 if(!s.Phase&&!d.host)menu.append(button(active?t('ترک صندلی','Leave seat'):t('پیوستن','Join'),()=>act(active?'leave':'join')));
 if(d.host){
  if(g!=='meet'&&(!s.Phase||done))menu.append(button(t('شروع دور','Start round'),()=>act('start')));
  menu.append(button(t('بستن اتاق','Close room'),()=>{if(confirm(t('اتاق حذف شود؟','Delete this room?')))act('end')}));
 }
 if(!s.Phase)return;
 body.append(el('h3',t('دور ','Round ')+s.Round+' · '+s.Phase+' '+s.Result));
 if(s.Prompt)body.append(el('strong',s.Prompt));
 if(g==='chess')chess(s.Fen,turn&&!done);
 if(g==='bingo'||g==='cards'){
  const card=n=>'23456789TJQKA'[Math.floor((n-1)/4)]+'♣♦♥♠'[(n-1)%4];
  body.append(el('strong',(s.Drawn||[]).map(n=>g==='cards'?card(n):n).join(' · ')));
  if(d.card)body.append(el('div',d.card.map(n=>((s.Drawn||[]).includes(n)?'✓':'')+n).join('  ')));
  if(!done&&turn)body.append(button(t('قرعه','Draw'),()=>act('draw')))
 }
 if(g==='mafia'&&active){
  body.append(el('strong',t('نقش من','My role')+' · '+d.role));
  if(!done&&!(s.Out||[]).includes(d.user)&&(s.Phase==='day'||d.role==='mafia'))for(const p of d.players)if(!(s.Out||[]).includes(p.id))body.append(button(t('رأی به ','Vote for ')+p.name,()=>act('vote',p.id)))
 }
 if(g==='bracket'&&!done){
  body.append(el('p',(s.Pairs||[]).map(name).join('   /   ')));
  if(d.host)for(const id of s.Pairs.slice(0,2))body.append(button(t('برنده ','Winner ')+name(id),()=>act('winner',id)))
 }
 if(g==='backgammon'){
  const grid=el('div','','arena-points');grid.dir='ltr';
  for(let i=0;i<26;i++){const n=s.Board[i];grid.append(el('span',i+' · '+(n>0?'●':n<0?'○':'')+Math.abs(n)))}
  body.append(grid);
  if(turn&&!done){
   if(!s.Dice?.length)body.append(button(t('تاس','Roll'),()=>act('roll')));
   else{const from=field(t('شمارهٔ خانه','Point number'),2);body.append(from);for(const n of new Set(s.Dice))body.append(button('⚄ '+n,()=>act('move',from.value+' '+n)))}
  }
 }
 if(!done&&active&&(g==='names'||g==='truth'&&turn)){
  if(s.Until)body.append(el('time',new Date(s.Until*1000).toLocaleTimeString()));
  if(!s.Prompt)body.append(button(t('جرئت','Dare'),()=>act('pick','dare')),button(t('حقیقت','Truth'),()=>act('pick','truth')));
  else{const a=field(t('پاسخ من','My answer'),500);body.append(a,button(t('ثبت پاسخ','Answer'),()=>act('answer',a.value)))}
 }
 for(const [id,val] of Object.entries(s.Answers||{}).concat(Object.entries(s.Roles||{})))body.append(el('p',name(id)+' · '+val));
 for(const line of (s.History||[]).slice(-12).reverse())body.append(el('small',line));
}
function chess(fen,enabled){
 const grid=el('div','','arena-board');grid.dir='ltr';let start='',piece='';
 const promotion=choices([['q','♕'],['r','♖'],['b','♗'],['n','♘']]);
 const pos=fen.split(' ')[0].replaceAll('/','').replace(/[0-9]/g,n=>' '.repeat(+n));
 [...pos].forEach((p,i)=>{
  const coord='abcdefgh'[i%8]+(8-Math.floor(i/8));
  const b=button(p===' '?'':'♔♕♖♗♘♙♚♛♜♝♞♟'['KQRBNPkqrbnp'.indexOf(p)],()=>{
   if(!start){if(p!==' '){start=coord;piece=p;b.classList.add('picked')}return}
   if(start!==coord)act('move',start+coord+(/[pP]/.test(piece)&&/[18]/.test(coord)?promotion.value:''));
   start='';grid.querySelector('.picked')?.classList.remove('picked')
  });b.className=(i+Math.floor(i/8))%2?'dark':'light';b.disabled=!enabled;b.title=coord;b.setAttribute('aria-label',coord+' '+p);grid.append(b)
 });body.append(grid,promotion)
}
update();if(room)setInterval(()=>{if(!document.hidden||call.querySelector('video'))update()},2000);
})();
