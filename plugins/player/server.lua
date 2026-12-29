if request.event == "describe" then
  return {meta={api="1", ["rule.plays"]="180", ["rule.writes"]="12"}}
end
if form.method == "POST" and request.role == "guest" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
