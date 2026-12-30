// A decorative canvas lives above an idle, empty field. It never receives input.
(() => {
 const seasons=window.BrokaSeasons||={effects:{}}
 seasons.scene=({scene,delay,title})=>{
  const clean=[]
  const fields=document.querySelectorAll('textarea[name=comment],textarea[name=body],textarea[data-body],textarea[data-plain]')
  for(const field of fields){
   let frame,clock,visible=false,last=0,canvas,c,w,h,wrapper
   const blocked=()=>field.matches(':focus,:disabled,[readonly]')||field.textLength!==0||!visible||!field.isConnected||document.hidden
   const stop=()=>{clearTimeout(clock);cancelAnimationFrame(frame);canvas?.remove();canvas=null}
   const arm=()=>{stop();if(!blocked())clock=setTimeout(start,delay)}
   function start(){
    if(blocked()||!field.offsetWidth)return
    canvas=document.createElement('canvas');canvas.className='bk-scene';canvas.setAttribute('aria-hidden','true')
    field.after(canvas);c=canvas.getContext('2d');resize()
    frame=requestAnimationFrame(draw)
   }
   function resize(){
    if(!canvas)return
    w=field.offsetWidth;h=field.offsetHeight
    const scale=Math.min(2,devicePixelRatio||1)
    canvas.width=w*scale;canvas.height=h*scale
    Object.assign(canvas.style,{top:field.offsetTop+'px',left:field.offsetLeft+'px',width:w+'px',height:h+'px',borderRadius:getComputedStyle(field).borderRadius})
    c.setTransform(scale,0,0,scale,0,0)
   }
   function draw(now){
    if(blocked()){stop();return}
    frame=requestAnimationFrame(draw)
    if(now-last<40||!w||!h)return
    last=now
    const t=now/1000
    const rect=(x,y,a,b,color)=>{c.fillStyle=color;c.fillRect(x,y,a,b)}
    const oval=(x,y,a,b,color)=>{c.beginPath();c.ellipse(x,y,a,b,0,0,7);c.fillStyle=color;c.fill()}
    const path=(points,color,line=1)=>{
     c.beginPath();for(let i=0;i<points.length;i+=2)c.lineTo(points[i],points[i+1])
     c.lineWidth=line;c.strokeStyle=color;c.stroke()
    }
    const sky=(a,b)=>{const g=c.createLinearGradient(0,0,0,h);g.addColorStop(0,a);g.addColorStop(1,b);rect(0,0,w,h,g)}
    const stars=()=>{for(let i=1;i<58;i++)oval((i*113)%w,(i*i*37)%(h*.69),1,1,'rgba(250,248,255,'+(.55+.35*Math.cos(t*1.25+i))+')')}
    const triangle=(x,y,r,k,col)=>{
     c.fillStyle=col;c.beginPath();c.moveTo(x-r,y);c.lineTo(x,y-k);c.lineTo(x+r,y);c.fill()
    }
    if(['bonfire','fire','harvest','water','garden','rose','dawn','snowpeak'].includes(scene)){
     const fire=['fire','bonfire'].includes(scene),water=scene==='water',frost=scene==='snowpeak'
     const gold=scene==='harvest',rose=scene==='rose'
     const ground=h*.77
     sky(fire?'#1a143a':water?'#09527e':gold?'#9c452a':rose?'#673055':'#214879',fire?'#a64232':water?'#65d6dc':gold?'#ffd18d':'#f9bca6')
     if(fire||frost)stars()
     if(!fire)oval(w*.77,h*.4+Math.sin(t)*3,h*.17,h*.17,'#ffe8b7')
     for(let i=0;i<7;i++){
      const n=i*w/6,H=h*(.24+.19*Math.sin(i*8)**2)
      triangle(n,ground+3,w*.24,H,fire?'#352335':frost?'#6994bd':'#456761')
      if(frost)triangle(n,ground-H*.68,w*.075,H*.32,'#ecfaff')
     }
     rect(0,ground,w,h,fire?'#211e35':water?'#1276a1':frost?'#c7e9fd':gold?'#b17628':'#245545')
     if(fire){
      const count=scene==='bonfire'?3:1
      for(let j=1;j<=count;j++){
       const x=w*j/(1+count),y=ground+h*.09
       const light=c.createRadialGradient(x,y-16,0,x,y-16,54);light.addColorStop(0,'#ffb222a6');light.addColorStop(1,'#ff770000')
       rect(x-54,y-70,108,108,light)
       for(let i=0;i<11;i++){
        const f=(t*1.1+i*.122)%1
        oval(x+Math.sin(t*5+i)*9*(1-f),y-f*h*.37,9*(1-f),15*(1-f),i%2?'#ff8b25':'#ffdf55')
        oval(x+Math.sin(t+i)*13,y-f*h*.55,1,1,'#ffe580')
       }
       path([x-19,y+6,x+19,y-2],'#663925',6);path([x+19,y+7,x-18,y-2],'#a35428',5)
      }
     }else if(water){
      for(let i=0;i<55;i++){
       const u=(t*.63+i*.041)%1
       oval((w*.5+(u-.5)*w*1.25+i*5)%w,ground-(4*u*(1-u))*h*(.2+.22*Math.sin(i)**2),2,3,'#b3ffff')
       path([i*w/53,ground+8+(i%6)*5,i*w/53+12+4*Math.sin(t+i),ground+8+(i%6)*5],'#ace5f6',1)
      }
     }else if(!frost&&scene!=='dawn'){
      for(let i=0;i<w/9;i++){
       const x=i*9,y=h-i%5*4,k=12+Math.sin(i*47)**2*h*.21,dx=Math.sin(t*2+i*.15)*4
       path([x,y,x+dx,y-k],gold?'#ffe383':'#8aca70',1.8)
       if(gold){for(let j=0;j<4;j++)oval(x+dx+(j%2?2:-2),y-k-j*3,2,4,'#ffd77c')}
       else{for(let j=0;j<5;j++)oval(x+dx+Math.cos(j*1.26)*4,y-k+Math.sin(j*1.26)*4,3.8,3.8,rose?'#ff97bb':i%3?'#fb5541':'#fff9de');oval(x+dx,y-k,2,2,'#432635')}
      }
     }
    }else if(scene==='pitch'){
     rect(0,0,w,h,'#146e51')
     for(let i=0;i<12;i+=2)rect(i*w/12,0,w/12,h,'#1b7c55')
     const white='#e9ffd7bc',r=Math.min(h*.135,w*.07)
     c.lineWidth=1.3;c.strokeStyle=white;c.strokeRect(7,6,w-14,h-12)
     path([w/2,6,w/2,h-6],white)
     c.beginPath();c.arc(w/2,h/2,r,0,7);c.stroke()
     for(const side of [0,1]){
      const x=side?w-7:7,d=side?-1:1
      c.strokeRect(x,.24*h,d*w*.13,.52*h)
      c.strokeRect(x,.37*h,-d*5,.26*h)
      c.strokeRect(x,.34*h,d*w*.05,.32*h)
     }
     const passes=[[.08,.5],[.25,.25],[.41,.7],[.49,.31],[.67,.51],[.82,.33],[.972,.46],[.92,.5],[.67,.76],[.58,.4],[.4,.74],[.22,.55],[.018,.53]]
     const beat=t*.75,idx=Math.floor(beat)%passes.length,p=beat%1
     const from=passes[idx],to=passes[(idx+1)%passes.length]
     const bx=w*(from[0]+(to[0]-from[0])*p),by=h*(from[1]+(to[1]-from[1])*p)
     for(const side of [0,1]){
      const formation=[[.07,.5],[.21,.26],[.22,.72],[.38,.49],[.5,.23],[.52,.79],[.68,.46]]
      formation.forEach(([fx,fy],i)=>{
       const phase=side*17+i*5
       let x=(side?1-fx:fx)*w,y=fy*h
       x+=i?(.24*(bx-w*.5)+Math.cos(t*1.9+phase)*w*.024):0
       y+=i?Math.sin(t*2+phase)*h*.07:(by-h/2)*.24
       const a=Math.atan2(by-y,bx-x)
       c.save();c.translate(x,y);c.rotate(a)
       oval(1,2,5,4,'#102e3259')
       const run=Math.sin(t*9+phase)
       for(const leg of [-1,1])oval(run*leg*2.7,leg*2,2.4,1.3,'#20263d')
       oval(0,0,3.8,5,i?(side?'#ff785f':'#a8defa'):'#ffda58')
       oval(.7,0,2.4,2.4,'#522f24');c.restore()
      })
     }
     oval(bx,by+3,4,2,'#16352988');oval(bx,by-4*Math.sin(p*Math.PI),3.7,3.7,'white')
     oval(bx,by-4*Math.sin(p*Math.PI),1.6,1.6,'#1b2334')
    }else if(scene==='ice'||scene==='night'){
     const frost=scene==='ice'
     sky(frost?'#285381':'#111637',frost?'#d4f4ff':'#8c69bc');stars()
     oval(w*.78,h*.24,11,11,'#ffecbc')
     if(!frost)oval(w*.78-5,h*.24-3,10,10,'#302c5e')
     for(let i=0;i<9;i++){
      const x=i*w/8,y=h*.7,k=h*(.25+.17*Math.sin(i*9))
      triangle(x,y,w*.18,k,frost?'#5c82aa':'#373068')
      triangle(x,y-k*.71,w*.052,k*.29,frost?'#dffbff':'#b09bd5')
     }
     rect(0,h*.66,w,h*.34,frost?'#abe3ef':'#252a57')
     for(let i=0;i<19;i++){
      const x=(i*89+t*5)%w,y=h*(.675+(i*19%14)*.021)
      rect(x,y,10+6*(i%3),1,frost?'#fff9':'#b0a7fe78')
     }
     for(const x of [w*.06,w*.115,w*.9,w*.94]){
      const y=h*.76
      triangle(x,y,16,34,'#1b4354');triangle(x,y-12,13,31,frost?'#276276':'#182948')
     }
     if(frost){
      for(let i=0;i<9;i++){const x=i*w/8;path([x,h,x+12,h*.91,x-3,h*.87,x+15,h*.82],'#dffaff',1.2)}
      for(let i=0;i<37;i++)oval((i*93+Math.sin(t+i)*4)%w,(i*39+t*11)%h,1.3,1.3,'white')
     }else{
      const k=(t%6)/6
      if(k<.24)path([k*w*1.9,.12*h+k*h,k*w*1.9+30,.12*h+k*h+8],'#fff9',1.4)
     }
    }else{
     const y=h*.71,unit=Math.max(.56,Math.min(w/440,h/133,1.7)),yalda=scene==='yalda'
     sky(yalda?'#32132c':'#164b57',yalda?'#b83047':'#79c8ae');stars()
     rect(0,y-6,w,h,yalda?'#8a1931':'#dfedda')
     for(let x=0;x<w;x+=24)path([x,y+15,x+12,y+23,x+24,y+15],yalda?'#fcbd80':'#328a8c',2)
     c.save();c.translate(w/2,y);c.scale(unit,unit)
     function candle(x){
      const f=1.5*Math.sin(t*6+x)
      const glow=c.createRadialGradient(x,-51,2,x,-51,38)
      glow.addColorStop(0,'#ffd57dbb');glow.addColorStop(1,'#ffb12200')
      oval(x,-51,38,38,glow);rect(x-5,-42,10,38,'#fff0c8');oval(x,-4,12,4,'#d09750')
      oval(x+f/2,-49,4,9+f,'#ffae22');oval(x,-47,2,5,'#fff8cc')
     }
     candle(-161);candle(161)
     function fruit(x,y,col){oval(x,y,12,11,col);oval(x-4,y-4,2,3,'#fff6');rect(x-1,y-14,2,6,'#4e4730');oval(x+5,y-12,6,2,'#70b853')}
     if(yalda){
      for(const x of [-109,106]){
       fruit(x-9,-14,'#dc3448');fruit(x+9,-14,'#b91f3d');fruit(x,-32,'#ef4a55')
       oval(x,-3,31,5,'#ffc68c')
      }
      for(const [r,col] of [[54,'#2ea473'],[48,'#ecffca'],[43,'#ff4d63']]){
       c.fillStyle=col;c.beginPath();c.arc(0,-53,r,0,Math.PI);c.fill()
      }
      for(let i=0;i<9;i++)oval(Math.cos(.4+i*.29)*31,-53+Math.sin(.4+i*.29)*30,1.5,3,'#32152c')
     }else{
      oval(0,-43,32,38,'#f1c280');oval(0,-43,28,34,'#d0f3f5');path([-17,-47,0,-66,-8,-49,5,-58],'white',3)
      for(const x of [-117,-78,-39,0,39,78,117]){
       oval(x,0,18,6,'#327e87');oval(x,-5,16,6,'#fef4d4')
      }
      fruit(-117,-14,'#d03838');fruit(117,-14,'#e88d35')
      for(let i=0;i<18;i++)path([i-9,-10,i-12+Math.sin(t+i)*3,-25-6*Math.cos(i)],i%2?'#3ba458':'#207741',2.2)
      rect(-13,-12,26,4,'#b22c51')
      for(const x of [-78,-39,39,78])for(let i=0;i<5;i++)oval(x+Math.cos(i*2)*8,-11+Math.sin(i*2)*4,4,5,x===39?'#fff4d8':x<0?'#ab5e32':'#d7484f')
     }
     c.restore()
    }
    if(title&&h>55){c.font='bold 14px sans-serif';c.textAlign='center';const width=c.measureText(title).width+26;rect((w-width)/2,7,width,26,'#101834bb');c.fillStyle='#fff';c.fillText(title,w/2,25)}
   }
   const io=new IntersectionObserver(([entry])=>{visible=entry.isIntersecting;arm()})
   const ro=new ResizeObserver(resize)
   function bind(){
    if(!field.parentElement.classList.contains('bk-field')){
     wrapper=document.createElement('div');wrapper.className='bk-field';field.before(wrapper);wrapper.append(field)
    }
    io.observe(field);ro.observe(field)
   }
   bind()
   const mo=new MutationObserver(arm)
   mo.observe(field,{attributes:true,attributeFilter:['disabled','readonly']})
   for(const e of ['input','focus','blur','pointerdown','keydown','compositionstart','paste'])field.addEventListener(e,arm)
   clean.push(()=>{stop();io.disconnect();ro.disconnect();mo.disconnect()
    for(const e of ['input','focus','blur','pointerdown','keydown','compositionstart','paste'])field.removeEventListener(e,arm)
    if(wrapper&&wrapper.isConnected)wrapper.replaceWith(field)
   })
  }
  return ()=>clean.forEach(f=>f())
 }
})()
