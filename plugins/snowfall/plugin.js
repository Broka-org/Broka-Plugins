(() => {
 const s=window.BrokaSeasons||={effects:{}}
 s.effects.snow=(c,r)=>{
  c.beginPath();c.arc(0,0,r*.8,0,Math.PI*2);c.fillStyle='#fff';c.fill()
  c.strokeStyle='#89b6df';c.lineWidth=.85;c.stroke()
  if(r>2.7){
   c.beginPath()
   for(let i=0;i<6;i++){c.rotate(Math.PI/3);c.moveTo(0,0);c.lineTo(0,r*1.6);c.moveTo(-2,r);c.lineTo(0,r*1.35);c.lineTo(2,r)}
   c.stroke()
  }
 }
})()
