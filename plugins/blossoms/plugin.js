(() => {
 const s=window.BrokaSeasons||={effects:{}}
 function petal(c,r,a,b){
  const g=c.createLinearGradient(-r,0,r*2,r*2);g.addColorStop(0,a);g.addColorStop(1,b)
  c.beginPath();c.moveTo(0,-2*r);c.bezierCurveTo(-3*r,-r,-r,3*r,0,2*r)
  c.bezierCurveTo(r,3*r,3*r,-r,0,-2*r);c.fillStyle=g;c.fill()
 }
 s.effects.blossoms=(c,r)=>petal(c,r,'#ffd7e8','#e34c94')
 s.effects.leaves=(c,r)=>{petal(c,r,'#ffd378','#bf501b');c.fillStyle='#85541d';c.fillRect(0,0,.8,2.7*r)}
})()
