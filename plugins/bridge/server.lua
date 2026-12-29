if request.event == "describe" then
  return {meta={api="1"}}
end
if request.event == "POST /studio" and request.role ~= "admin" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
