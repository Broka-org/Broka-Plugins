if request.event=="describe" then
  return {meta={api="1",access="public",storage="site"}}
end
if request.event~="page" then return {meta={decision="missing"}} end
local v={version=state.version or "0",scene=state.scene or "auto",weather=state.weather or "auto",
  delay=state.delay or "8",zone=state.zone or "Asia/Tehran",amount=state.amount or "calm",
  start=state.start or "",finish=state.finish or "",special=state.special or "haftsin",
  shower=state.shower or "blossoms"}
v.fnowruz=state.fnowruz or "on"
v.fhope=state.fhope or "on"
v.fnature=state.fnature or "on"
v.ffarvardin=state.ffarvardin or "on"
v.fordibehesht=state.fordibehesht or "on"
v.fmidSpring=state.fmidSpring or "on"
v.fkhordad=state.fkhordad or "on"
v.ftir=state.ftir or "on"
v.fmidSummer=state.fmidSummer or "on"
v.fmordad=state.fmordad or "on"
v.fshahrivar=state.fshahrivar or "on"
v.fharvest=state.fharvest or "on"
v.fmehr=state.fmehr or "on"
v.fayathrem=state.fayathrem or "on"
v.faban=state.faban or "on"
v.fazar=state.fazar or "on"
v.fyalda=state.fyalda or "on"
v.fkhorram=state.fkhorram or "on"
v.fdeyone=state.fdeyone or "on"
v.fdeytwo=state.fdeytwo or "on"
v.fdeythree=state.fdeythree or "on"
v.fbahman=state.fbahman or "on"
v.fsadeh=state.fsadeh or "on"
v.fsepandar=state.fsepandar or "on"
v.ftree=state.ftree or "on"
v.fsuri=state.fsuri or "on"
if request.method=="POST" then
  if request.role~="admin" then return {meta={decision="forbid"}} end
  if request.path~="" or form.version~=v.version then return {meta={decision="reject"}} end
  local scenes={auto=true,off=true,ice=true,pitch=true,haftsin=true,yalda=true,night=true,garden=true,water=true,harvest=true,fire=true,bonfire=true,rose=true,dawn=true,snowpeak=true}
  local weather={auto=true,off=true,snow=true,blossoms=true,leaves=true}
  local delays={["2"]=true,["5"]=true,["8"]=true,["15"]=true,["30"]=true}
  local zones={["Asia/Tehran"]=true,["Asia/Dubai"]=true,["Asia/Kabul"]=true,["Europe/London"]=true,["America/New_York"]=true,UTC=true}
  if not scenes[form.scene] or not scenes[form.special] or not weather[form.weather] or
    not weather[form.shower] or not delays[form.delay] or not zones[form.zone] or
    (form.amount~="calm" and form.amount~="full") then return {meta={decision="reject"}} end
  local a,b=form.start or "",form.finish or ""
  -- The restricted Lua runtime does not expose a date parser.
  local function validDate(value)
    if #value~=10 or value<"1900-01-01" or value>"9999-12-31" then return false end
    local low,high=1900,9999
    while low<high do
      local mid=(low+high+1)//2
      if value<mid.."-01-01" then high=mid-1 else low=mid end
    end
    local leap=low%4==0 and (low%100~=0 or low%400==0)
    local lengths={31,leap and 29 or 28,31,30,31,30,31,31,30,31,30,31}
    local function pad(n) return (n<10 and "0" or "")..n end
    for m=1,12 do
      local prefix=low.."-"..pad(m).."-"
      if value>=prefix.."01" and value<=prefix.."31" then
        for d=1,lengths[m] do if value==prefix..pad(d) then return true end end
      end
    end
    return false
  end
  if (a~="" or b~="") and (a>b or not validDate(a) or not validDate(b)) then return {meta={decision="reject"}} end
  local nextVersion
  for n=v.version,v.version do nextVersion=""..(n+1) end
  local out={version=nextVersion,scene=form.scene,weather=form.weather,zone=form.zone,
    delay=form.delay,amount=form.amount,start=a,finish=b,special=form.special,shower=form.shower}
  out.fnowruz=form.fnowruz=="skip" and "skip" or "on"
  out.fhope=form.fhope=="skip" and "skip" or "on"
  out.fnature=form.fnature=="skip" and "skip" or "on"
  out.ffarvardin=form.ffarvardin=="skip" and "skip" or "on"
  out.fordibehesht=form.fordibehesht=="skip" and "skip" or "on"
  out.fmidSpring=form.fmidSpring=="skip" and "skip" or "on"
  out.fkhordad=form.fkhordad=="skip" and "skip" or "on"
  out.ftir=form.ftir=="skip" and "skip" or "on"
  out.fmidSummer=form.fmidSummer=="skip" and "skip" or "on"
  out.fmordad=form.fmordad=="skip" and "skip" or "on"
  out.fshahrivar=form.fshahrivar=="skip" and "skip" or "on"
  out.fharvest=form.fharvest=="skip" and "skip" or "on"
  out.fmehr=form.fmehr=="skip" and "skip" or "on"
  out.fayathrem=form.fayathrem=="skip" and "skip" or "on"
  out.faban=form.faban=="skip" and "skip" or "on"
  out.fazar=form.fazar=="skip" and "skip" or "on"
  out.fyalda=form.fyalda=="skip" and "skip" or "on"
  out.fkhorram=form.fkhorram=="skip" and "skip" or "on"
  out.fdeyone=form.fdeyone=="skip" and "skip" or "on"
  out.fdeytwo=form.fdeytwo=="skip" and "skip" or "on"
  out.fdeythree=form.fdeythree=="skip" and "skip" or "on"
  out.fbahman=form.fbahman=="skip" and "skip" or "on"
  out.fsadeh=form.fsadeh=="skip" and "skip" or "on"
  out.fsepandar=form.fsepandar=="skip" and "skip" or "on"
  out.ftree=form.ftree=="skip" and "skip" or "on"
  out.fsuri=form.fsuri=="skip" and "skip" or "on"
  return {meta={decision="allow"},save=out}
end
if request.path=="options" then return {meta={decision="allow",format="json"},view=v} end
if request.path~="" then return {meta={decision="missing"}} end
if request.role=="admin" then v.admin="1" end
return {meta={decision="allow"},view=v}
