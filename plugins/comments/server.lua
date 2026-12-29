if request.event == "describe" then
  return {meta={api="1", ["rule.submissions"]="5", ["rule.length"]="2000", ["rule.queue"]="80"}}
end
if request.event == "POST /studio" and request.role ~= "admin" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
