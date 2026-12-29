if request.event == "describe" then
  return {meta={api="1", showDiscovery="on"}}
end
if request.event=="showDiscovery" and form.scope=="0" then return {meta={decision="missing"}} end
return {meta={decision="allow"}}
