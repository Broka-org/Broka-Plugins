// Encrypted conversations v1. No plaintext composer has a form name. The only
// network payload carrying a message is the signed envelope below.
;(()=>{
'use strict'
const el=s=>document.querySelector(s), root=el('#conversation')
if(!root)return
const {uid,csrf,view,channel,group,to}=root.dataset, tr=(fa,en)=>document.documentElement.lang==='fa'?fa:en
const error=el('#ms-error'), open=el('#ms-open'), lock=el('#ms-lock'), join=el('#ms-join'), unlock=el('#ms-unlock')
const enc=new TextEncoder(), utf=new TextDecoder('utf-8',{fatal:true})
const bytes=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0))
function b64(b){
 let s='',raw=new Uint8Array(b)
 for(let i=0;i<raw.length;i+=8192)s+=String.fromCharCode(...raw.subarray(i,i+8192))
 return btoa(s)
}
const rng=n=>crypto.getRandomValues(new Uint8Array(n))
const rsa={name:'RSA-OAEP',hash:'SHA-256'},ec={name:'ECDSA',namedCurve:'P-256'},sigAlg={name:'ECDSA',hash:'SHA-256'}
const api=globalThis.crypto?.subtle, keyname='broka:ms:v1:'+uid
const digest=async v=>Array.from(new Uint8Array(await api.digest('SHA-256',enc.encode(v))),n=>n.toString(16).padStart(2,'0')).join('')
const vaultAAD=pub=>enc.encode(JSON.stringify(['broka.vault.v1',pub.vault_uid||uid,pub.box,pub.sign]))
const header=p=>['broka.messenger.v1',p.from,p.scope,p.nonce,p.iv]
const signed=p=>enc.encode(JSON.stringify([...header(p),p.body,p.box,p.sign,p.keys]))
let self=null,bundle=null,active=false,joined=root.dataset.joined==='1'
const seen=new Map()
const deviceEvents=typeof BroadcastChannel==='function'?new BroadcastChannel(keyname):null
// Local navigation over messages already verified on this page. The search
// value never enters a form, URL, storage, analytics or a network request.
const toolbox=document.createElement('div')
toolbox.className='inline';toolbox.hidden=true
const query=document.createElement('input')
query.type='search';query.autocomplete='off';query.spellcheck=false
query.placeholder=tr('جستجو در پیام‌های بازشده','Search decrypted messages')
query.setAttribute('aria-label',query.placeholder)
const result=document.createElement('output')
result.setAttribute('aria-live','polite')
const next=document.createElement('button')
next.type='button';next.className='btn alt';next.textContent=tr('نتیجهٔ بعدی','Next match')
let selected=-1,focused=null
function clearMatch(){
 if(focused)focused.removeAttribute('tabindex')
 focused=null
}
function search(step){
 clearMatch()
 const term=query.value.normalize('NFKC').toLocaleLowerCase().trim()
 const rows=term&&active?Array.from(document.querySelectorAll('[data-packet][data-read="1"]')).filter(x=>x.textContent.normalize('NFKC').toLocaleLowerCase().includes(term)):[]
 next.disabled=!rows.length
 selected=step&&rows.length?(selected+1)%rows.length:-1
 result.textContent=term?((selected<0?'':(selected+1)+' / ')+rows.length):''
 if(selected>=0){focused=rows[selected];focused.tabIndex=-1;focused.focus();focused.scrollIntoView({block:'center'})}
}
query.oninput=()=>search(false)
query.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();search(true)}}
next.onclick=()=>search(true)
const idle=document.createElement('select')
idle.setAttribute('aria-label',tr('قفل خودکار','Auto-lock'))
for(const n of [2,5,10,30]){
 const o=document.createElement('option');o.value=n;o.textContent=tr('قفل پس از '+n+' دقیقه','Lock after '+n+' min');idle.append(o)
}
idle.value='10'
toolbox.append(query,next,result,idle)
root.append(toolbox)
let last=Date.now()
const idleKey=keyname+':idle'
try{const v=localStorage.getItem(idleKey);if(['2','5','10','30'].includes(v))idle.value=v}catch{}
idle.onchange=()=>{try{localStorage.setItem(idleKey,idle.value)}catch{}}
function expire(){
 if(!active)return
 if(Date.now()-last>=Number(idle.value)*60000)lock.click()
}
for(const type of ['pointerdown','keydown','touchstart']){
 addEventListener(type,ev=>{if(!ev.isTrusted||!active)return;expire();if(active)last=Date.now()},{capture:true,passive:true})
}
setInterval(expire,10000)
document.addEventListener('visibilitychange',expire)


function forget(){
 toolbox.hidden=true;query.value="";result.textContent="";clearMatch()
 active=false;self=null;controls()
 const quote=el('.chat-quote');if(quote){quote.hidden=true;quote.textContent=''}
 for(const n of document.querySelectorAll('[data-packet],[data-plain],#ms-pass,#ms-repeat')){
  if(n.hasAttribute('data-packet')){n.textContent='';delete n.dataset.read}
  else n.value=''
 }
}
if(deviceEvents)deviceEvents.onmessage=e=>{if(e.data==='lock'){forget();location.reload()}}
addEventListener('pagehide',forget)
addEventListener('pageshow',e=>{if(e.persisted)location.reload()})
function report(msg){error.textContent=msg; if(msg)error.scrollIntoView({block:'nearest'})}
const failure=tr('ارسال انجام نشد. عضویت و کلیدهای گیرندگان را بررسی کنید.','Delivery failed. Check membership and recipient keys.')
async function request(path,data){
 const opts={cache:'no-store',credentials:'same-origin',redirect:'error'}
 if(data){opts.method='POST';opts.body=new URLSearchParams({...data,csrf})}
 const r=await fetch('/messages/'+path,opts)
 if(!r.ok)throw Error(String(r.status))
 return r.status===204?null:r.json()
}
// Only non-exportable CryptoKey objects go into the optional local key store.
function device(action,arg){
 return new Promise((resolve,reject)=>{
  const req=indexedDB.open('broka-messenger-1',1)
  req.onupgradeneeded=()=>req.result.createObjectStore('keys')
  req.onerror=()=>reject(req.error)
  req.onsuccess=()=>{
   const db=req.result,tx=db.transaction('keys','readwrite'),s=tx.objectStore('keys')
   const op=action==='set'?s.put(arg,keyname):action==='clear'?s.delete(keyname):s.get(keyname)
   tx.oncomplete=()=>{db.close();resolve(op.result)}
   tx.onabort=()=>{db.close();reject(tx.error)}
  }
 })
}
async function protection(pass,salt){
 const key=await api.importKey('raw',enc.encode(pass),'PBKDF2',false,['deriveKey'])
 return api.deriveKey({name:'PBKDF2',salt,iterations:600000,hash:'SHA-256'},key,{name:'AES-GCM',length:256},false,['encrypt','decrypt'])
}
async function create(pass){
 const box=await api.generateKey({...rsa,modulusLength:3072,publicExponent:new Uint8Array([1,0,1])},true,['encrypt','decrypt'])
 const sign=await api.generateKey(ec,true,['sign','verify'])
 const salt=rng(16),iv=rng(12)
 const pub={box:b64(await api.exportKey('spki',box.publicKey)),sign:b64(await api.exportKey('spki',sign.publicKey))}
 const raw=enc.encode(JSON.stringify([b64(await api.exportKey('pkcs8',box.privateKey)),b64(await api.exportKey('pkcs8',sign.privateKey))]))
 const vault=b64(await api.encrypt({name:'AES-GCM',iv,additionalData:vaultAAD(pub)},await protection(pass,salt),raw))
 raw.fill(0)
 const res=await request('account',{...pub,salt:b64(salt),iv:b64(iv),vault})
 if(res.uid!==uid||res.bundle.box!==pub.box||res.bundle.sign!==pub.sign)throw Error('changed')
 bundle=res.bundle
}
async function restore(pass){
 const raw=await api.decrypt({name:'AES-GCM',iv:bytes(bundle.iv),additionalData:vaultAAD(bundle)},await protection(pass,bytes(bundle.salt)),bytes(bundle.vault))
 const [box,sign]=JSON.parse(utf.decode(raw))
 new Uint8Array(raw).fill(0)
 return {box:await api.importKey('pkcs8',bytes(box),rsa,false,['unwrapKey']),sign:await api.importKey('pkcs8',bytes(sign),ec,false,['sign']),fingerprint:await fingerprint(bundle)}
}
async function fingerprint(pub){return digest(pub.box+'.'+pub.sign)}
async function pin(id,pub){
 const fp=await fingerprint(pub),name=keyname+':peer:'+id
 if(seen.has(id)&&seen.get(id)!==fp)throw Error('pin')
 const old=localStorage.getItem(name)
 if((old&&old!==fp)||(id===uid&&fp!==self.fingerprint))throw Error('pin')
 if(!old)localStorage.setItem(name,fp)
 if(!seen.has(id)){
  seen.set(id,fp)
  const line=document.createElement('code')
  line.textContent='#'+id+'  '+fp.match(/.{4}/g).join(' ')
  el('#ms-prints').append(line)
 }
}
// Check the intended conversation independently of the downloaded key list.
function verifyRoster(data,kind,roster){
 const {peers,scope}=roster
 if(!Object.hasOwn(peers,uid))throw Error('roster')
 if(kind==='dm'){
  const ids=[uid,to].sort((a,b)=>a.length-b.length|| (a<b?-1:a>b?1:0))
  if(uid===to||data.get('to')!==to||!Object.hasOwn(peers,to)||Object.keys(peers).length!==2||scope!=='dm:'+ids.join(':'))throw Error('roster')
 }else if(kind==='new'){
  if(scope!=='group:'+data.get('seal')||Object.keys(peers).length!==2)throw Error('roster')
 }else if(kind==='group'){
  if(scope!==root.dataset.scope)throw Error('roster')
 }else if(kind==='chat'){
  if(scope!=='chat:'+channel+':'+(data.get('reply')||'0'))throw Error('roster')
 }else throw Error('roster')
}
async function seal(scope,peers,plain){
 const ids=Object.keys(peers).sort()
 if(!peers[uid]||ids.length>256)throw Error('roster')
 const p={v:1,from:uid,scope,nonce:b64(rng(16)),iv:b64(rng(12)),body:'',box:bundle.box,sign:bundle.sign,keys:[],sig:''}
 const secret=await api.generateKey({name:'AES-GCM',length:256},true,['encrypt'])
 const aad=enc.encode(JSON.stringify(header(p)))
 p.body=b64(await api.encrypt({name:'AES-GCM',iv:bytes(p.iv),additionalData:aad},secret,enc.encode(plain)))
 for(const id of ids){
  const pub=peers[id]
  await pin(id,pub)
  const key=await api.importKey('spki',bytes(pub.box),rsa,false,['wrapKey'])
  p.keys.push([id,b64(await api.wrapKey('raw',secret,key,{name:'RSA-OAEP',label:aad}))])
 }
 p.sig=b64(await api.sign(sigAlg,self.sign,signed(p)))
 return JSON.stringify(p)
}
async function read(node){
 if(!self||node.dataset.read)return
 const local=self
 try{
  const p=JSON.parse(node.dataset.packet)
  if(p.v!==1||p.scope!==node.dataset.scope||p.from!==(node.dataset.originalSender||node.dataset.sender))throw Error('sender')
  const verify=await api.importKey('spki',bytes(p.sign),ec,false,['verify'])
  if(!await api.verify(sigAlg,verify,bytes(p.sig),signed(p)))throw Error('signature')
  // Verify signed IDs as originally delivered, pin against the local identity.
  await pin(node.dataset.sender,p)
  const item=p.keys.find(([id])=>id===(node.dataset.originalReader||uid))
  if(!item){node.textContent=tr('پیش از عضویت شما','Not addressed to this account');return}
  const aad=enc.encode(JSON.stringify(header(p)))
  const secret=await api.unwrapKey('raw',bytes(item[1]),local.box,{name:'RSA-OAEP',label:aad},'AES-GCM',false,['decrypt'])
  const plain=await api.decrypt({name:'AES-GCM',iv:bytes(p.iv),additionalData:aad},secret,bytes(p.body))
  if(self!==local)return
  const text=utf.decode(plain)
  node.textContent=node.closest('blockquote')?text.slice(0,90):text
  inviteLinks(node,text)
  node.dataset.read='1'
 }catch{node.textContent=tr('پیام یا اثر انگشت تأیید نشد','Message or fingerprint could not be verified')}
}
window.brokaDecrypt=async container=>{
 if(!active)return
 for(const node of container.querySelectorAll('[data-packet]'))await read(node)
}
function controls(){
 for(const form of document.querySelectorAll('form[data-secure]')){
  const off=!active||form.dataset.secure==='chat'&&!joined
  form.querySelector('[data-plain]').disabled=off
  form.querySelector('button.btn').disabled=off
 }
 if(join){join.hidden=!active;join.textContent=joined?tr('ترک اتاق','Leave room'):tr('پیوستن به اتاق رمزگذاری‌شده','Join encrypted room')}
}
async function ready(keys){
 if(keys.fingerprint!==await fingerprint(bundle))throw Error('pin')
 self=keys;await pin(uid,bundle)
 if(to){
  try{
   const roster=await request('members',{kind:'dm',id:to})
   verifyRoster(new URLSearchParams({to}),'dm',roster)
   await pin(to,roster.peers[to])
  }catch(e){
   report(e.message==='pin'?tr('اثر انگشت گیرنده تغییر کرده است. ارسال متوقف شد.','Recipient fingerprint changed. Sending stopped.'):tr('کلید گیرنده در دسترس نیست. فعال بودن پیام‌های رمزگذاری‌شده گیرنده را بررسی کنید.','Recipient key unavailable. Check that they have enabled encrypted messaging.'))
  }
 }
 if(self!==keys)return
 active=true;last=Date.now();toolbox.hidden=false;unlock.hidden=true;lock.hidden=false
 el('[data-key-state]').textContent=tr('رمزگذاری سرتاسری','End-to-end encrypted')
 controls()
 await window.brokaDecrypt(document)
 const log=el('#chat-scroll')
 if(log)log.scrollTop=log.scrollHeight
}
if(join)join.onclick=async()=>{
 join.disabled=true
 try{await request('members',{kind:joined?'leave':'join',id:channel});joined=!joined;report('');controls()}
 catch{report(failure)}finally{join.disabled=false}
}
lock.onclick=async()=>{
 try{forget();await device('clear');deviceEvents?.postMessage('lock');location.reload()}catch{report(tr('امکان حذف کلید از این مرورگر نیست. داده‌های سایت را پاک کنید.','Clear site data to remove the browser key.'))}
}
open.onclick=async()=>{
 if(open.disabled)return
 const pass=el('#ms-pass').value
 if(pass.length<14||(!bundle&&pass!==el('#ms-repeat').value)){report(tr('حداقل ۱۴ نویسه وارد و عبارت را درست تکرار کنید.','Use at least 14 characters and match both entries.'));return}
 open.disabled=true;report('')
 try{
  if(!bundle)await create(pass)
  const keys=await restore(pass)
  if(el('#ms-remember').checked)await device('set',keys)
  el('#ms-pass').value=el('#ms-repeat').value=''
  await ready(keys)
 }catch(e){report(e.message==='pin'?tr('کلید حساب تغییر کرده است. پیش از ادامه اثر انگشت را بررسی کنید.','Key changed. Check fingerprints first.'):tr('عبارت یا کلید معتبر نیست، یا ارتباط برقرار نشد.','Check the passphrase, stored key and connection.'))}
 finally{open.disabled=false}
}
// An invitation stays in the local draft until the sender encrypts it.
// No conversation ID, participant list, or draft text goes to the game service.
function privateInvite(form){
 if(root.dataset.arena!=='1')return
 const field=form.querySelector('[data-plain]')
 if(!field)return
 const box=document.createElement('details'),label=document.createElement('summary')
 label.textContent=tr('دعوت به بازی یا تماس خصوصی','Invite to a private game or call')
 box.append(label);form.append(box)
 const names={chess:['شطرنج','Chess'],mafia:['مافیا','Mafia'],truth:['جرئت یا حقیقت','Truth or dare'],cards:['پاسور','High card'],names:['اسم فامیل','Categories'],bingo:['دبرنا','Bingo'],backgammon:['تخته نرد','Backgammon'],meet:['تماس خصوصی','Private call']}
 box.ontoggle=async()=>{
  if(!box.open||box.dataset.loaded)return
  if(!active||field.disabled){box.open=false;return}
  box.dataset.loaded='1'
  try{
   const res=await fetch('/arena?data=1',{redirect:'error',cache:'no-store'})
   if(!res.ok)throw Error()
   const data=await res.json(),options=document.createElement('select')
   options.setAttribute('aria-label',label.textContent)
   for(const game of data.games||[])if(Object.hasOwn(names,game))options.add(new Option(tr(...names[game]),game))
   if(!options.length)throw Error()
   const invite=document.createElement('button'),hint=document.createElement('p')
   hint.textContent=tr('هر کس پیوند را داشته باشد می‌تواند وارد شود. عنوان بازی و وضعیت اتاق برای سرور بازی قابل مشاهده است.','Anyone with the link can enter. The game server sees the game and room state.')
   invite.type='button';invite.className='btn alt';invite.dataset.invite='1'
   invite.textContent=tr('ساخت اتاق و درج پیوند در پیش‌نویس','Create room and insert invite in draft')
   invite.onclick=async()=>{
    if(!active||field.disabled||field.readOnly||invite.disabled)return
    if(field.maxLength>0&&field.value.length+location.origin.length+54>field.maxLength){report(tr('فضای کافی در پیام نیست.','Not enough space in this message.'));return}
    invite.disabled=true
    try{
     const game=options.value
     const req=await fetch('/arena?data=1',{method:'POST',body:new URLSearchParams({csrf,op:'create',game,title:tr(...names[game])}),redirect:'error',cache:'no-store'})
     if(!req.ok)throw Error()
     const {code}=await req.json()
     if(!active||field.disabled||field.readOnly||!/^[a-zA-Z0-9_-]{43}$/.test(code))return
     field.value+=(field.value.trim()?'\n':'')+location.origin+'/arena#'+code
     field.dispatchEvent(new Event('input',{bubbles:true}));field.focus();box.open=false
    }catch{report(tr('ساخت اتاق ممکن نشد.','Could not create a room.'))}
    finally{invite.disabled=false}
   }
   box.append(hint,options,invite)
  }catch{delete box.dataset.loaded;box.open=false;report(tr('بازی یا تماس فعالی پیدا نشد.','No active games or calls available.'))}
 }
}
function inviteLinks(node,text){
 if(root.dataset.arena!=='1'||node.closest('blockquote'))return
 const prefix=location.origin+'/arena#',lines=text.split('\n')
 if(!lines.some(line=>line.startsWith(prefix)))return
 const out=document.createDocumentFragment()
 for(const [i,line] of lines.entries()){
  if(i)out.append('\n')
  if(line.startsWith(prefix)&&/^[a-zA-Z0-9_-]{43}$/.test(line.slice(prefix.length))){
   const a=document.createElement('a')
   a.href=line;a.target='_blank';a.rel='noopener noreferrer';a.className='btn alt'
   a.textContent=tr('ورود به اتاق خصوصی','Enter private room');out.append(a)
  }else out.append(line)
 }
 node.replaceChildren(out)
}

for(const form of document.querySelectorAll('form[data-secure]')){
 privateInvite(form)
 form.onsubmit=async ev=>{
  ev.preventDefault()
  if(!active||form.dataset.busy)return
  const kind=form.dataset.secure, field=form.querySelector('[data-plain]'),plain=field.value.trim()
  if(!plain||field.disabled)return
  form.dataset.busy='1';field.readOnly=true;report('')
  try{
   const data=new URLSearchParams(new FormData(form))
   if(data.has('body')||data.has('message'))throw Error('unsafe')
   if(kind==='new')data.set('seal',crypto.randomUUID())
   if(kind==='new'||kind==='group')data.set('action',kind==='new'?'create':'send')
   const roster=await request('members',{...Object.fromEntries(data),kind,id:data.get('to')||data.get('room')||''})
   verifyRoster(data,kind,roster)
   const packet=await seal(roster.scope,roster.peers,plain)
   if(!active)throw Error('locked')
   data.set('envelope',packet)
   const res=await fetch(form.getAttribute('action'),{method:'POST',body:data,headers:{'X-Broka-Chat':'1'},cache:'no-store'})
   if(!res.ok)throw Error(String(res.status))
   field.value=''
   if(kind==='chat'){form.dispatchEvent(new Event('delivered'))}
   else if(kind==='new'||new URLSearchParams(location.search).has('before'))location.assign(res.url)
   else await refresh()
  }catch(e){report(e.message==='pin'?tr('اثر انگشت کلید تغییر کرده است. ارسال متوقف شد.','Fingerprint changed. Sending stopped.'):e.message==='409'?tr('گیرنده باید ابتدا پیام‌های رمزگذاری‌شده را فعال کند. در صورت تغییر عضویت، دوباره تلاش کنید.','Ask recipients to activate encrypted messaging, or retry after a membership change.'):e.message==='429'?tr('کمی صبر کنید و دوباره تلاش کنید.','Wait before trying again.'):failure)}
  finally{field.readOnly=false;delete form.dataset.busy}
 }
}
async function refresh(){
 const response=await fetch(location.href,{cache:'no-store'})
 if(!response.ok||response.redirected){location.reload();return}
 const page=new DOMParser().parseFromString(await response.text(),'text/html')
 const fresh=page.querySelector('#conversation')
 if(!fresh||fresh.dataset.uid!==uid){location.reload();return}
 const old=el('[data-ms-list]'),next=page.querySelector('[data-ms-list]')
 if(old&&next){old.replaceWith(next);await window.brokaDecrypt(next)}
}
let busy=false
if(view==='messages'||view==='rooms'&&group)setInterval(async()=>{
 if(!active||document.hidden||busy||new URLSearchParams(location.search).has('before'))return
 busy=true
 try{
  const v=await request('poll?'+new URLSearchParams({group,to}))
  if(v.last!==(el('[data-ms-id]')?.dataset.msId||'0'))await refresh()
 }catch(e){if(['401','403','404'].includes(e.message))location.reload()}finally{busy=false}
},6000)
async function init(){
 controls()
 if(!api){report(tr('برای پیام‌های رمزگذاری‌شده از HTTPS استفاده کنید.','Encrypted messages require HTTPS.'));return}
 const res=await request('account')
 if(res.uid!==uid)throw Error('account')
 bundle=res.bundle
 if(bundle){
  const saved=await device('get').catch(()=>null)
  if(saved){await ready(saved);return}
 }
 unlock.hidden=false
 el('#ms-repeat-box').hidden=!!bundle
 open.textContent=bundle?tr('باز کردن پیام‌ها','Unlock messages'):tr('ساخت کلید پیام‌های رمزگذاری‌شده','Create message key')
 el('[data-key-help]').textContent=bundle?tr('برای خواندن و ارسال، عبارت محرمانهٔ پیام‌های رمزگذاری‌شده را وارد کنید.','Enter your message passphrase to read and send.'):tr('عبارتی طولانی و متفاوت از رمز حساب انتخاب و در جای امن ذخیره کنید. بدون آن بازیابی کلید در دستگاه دیگر ممکن نیست.','Choose a long passphrase different from your login password. Save it securely. Without it you cannot restore the key on another device.')
}
init().catch(()=>report(tr('بررسی کلید انجام نشد. صفحه را تازه و کلید ذخیره‌شده را بررسی کنید.','Unable to verify keys. Reload and check the stored key.')))
})()
