(() => {
 const tools=window.BrokaTools||={packs:[],games:[]}
 tools.games.push({icon:'◎',title:['مدار ماه','Moon orbit'],hint:['در لحظهٔ عبور از حلقه بزنید','Tap as the moon crosses the ring'],start({body,status,el,button,t}){
  const canvas=el('canvas','bk-orbit')
  canvas.width=canvas.height=600;const c=canvas.getContext('2d')
  canvas.setAttribute('aria-label',t('ماه و حلقهٔ هدف','Moon and target ring'))
  let frame,angle=0,target=1,points=0,left=3,running=false,then=0
  function circle(x,y,r,fill){c.beginPath();c.arc(x,y,r,0,Math.PI*2);c.fillStyle=fill;c.fill()}
  function draw(now){
   if(running&&!document.hidden)angle+=Math.min((now-then)/1000,.04)*(1.55+points*.14)
   then=now
   c.fillStyle='#141731';c.fillRect(0,0,600,600)
   for(let i=0;i<70;i++)circle((i*149)%600,(i*i*113)%600,1+i%3,'#c7caff75')
   circle(300,300,214,'#515987');circle(300,300,209,'#161d3f')
   circle(300,300,94,'#303a6b');circle(300,300,86,'#6268cf')
   c.fillStyle='#fff';c.font='bold 64px system-ui';c.textAlign='center';c.fillText(points,300,323)
   const x=a=>300+211*Math.cos(a),y=a=>300+211*Math.sin(a)
   circle(x(target),y(target),49,'#70f9d1');circle(x(target),y(target),41,'#164e55')
   circle(x(angle),y(angle),23,'#ffd979')
   c.fillStyle='#ff9986';c.font='30px system-ui';c.fillText('♥ '.repeat(left),300,558)
   if(running)frame=requestAnimationFrame(draw)
  }
  const action=button(t('شروع','Start'),tap)
  function tap(){
   if(!running){
    running=true;angle=0;points=0;left=3;target=2;then=performance.now()
    action.textContent=t('حالا!','Tap!');status.textContent=t('برای حرکت از کلید فاصله هم می‌توانید استفاده کنید.','You can also use Space on the button.');draw(then);return
   }
   if(Math.cos(angle-target)>Math.cos(.24)){
    points++;target=angle+1.3+Math.random()*3.2
    status.textContent=t('امتیاز ','Score ')+points
   }else if(--left===0){
    running=false;cancelAnimationFrame(frame);draw(performance.now())
    action.textContent=t('دوباره','Try again');status.textContent=t('پایان بازی · امتیاز ','Final score ')+points
   }
  }
  canvas.addEventListener('click',tap)
  body.append(canvas,action)
  draw(performance.now())
  return ()=>cancelAnimationFrame(frame)
 }})
})()
