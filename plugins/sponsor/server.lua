if request.event == "describe" then
  return {meta={api="1", showBanner="on"}}
end
if request.event=="showBanner" then
 if form.label=="" or form.url=="" then return {meta={decision="missing"}} end
 return {meta={decision="allow"}}
end
if request.role ~= "admin" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
