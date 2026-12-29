if request.event=="describe" then
  return {meta={api="1",access="public",storage="site"}}
end
if request.event~="page" then return {meta={decision="missing"}} end
local v={version=state.version or "0",scene=state.scene or "auto",weather=state.weather or "auto",
  delay=state.delay or "8",zone=state.zone or "Asia/Tehran",amount=state.amount or "calm",
  start=state.start or "",finish=state.finish or "",special=state.special or "haftsin",
  shower=state.shower or "blossoms"}
if request.method=="POST" then
  if request.role~="admin" then return {meta={decision="forbid"}} end
  if request.path~="" or form.version~=v.version then return {meta={decision="reject"}} end
  local scenes={auto=true,off=true,ice=true,pitch=true,haftsin=true,yalda=true,night=true}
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
  return {meta={decision="allow"},save={version=nextVersion,scene=form.scene,weather=form.weather,zone=form.zone,
    delay=form.delay,amount=form.amount,start=a,finish=b,special=form.special,shower=form.shower}}
end
if request.path=="options" then return {meta={decision="allow",format="json"},view=v} end
if request.path~="" then return {meta={decision="missing"}} end
if request.role=="admin" then v.admin="1" end
return {meta={decision="allow"},view=v}
