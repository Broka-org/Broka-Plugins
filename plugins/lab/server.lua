if request.event == "describe" then
  return {meta={api="1", showLab="on", ["rule.count"]="30"}}
end
if request.role=="guest" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
