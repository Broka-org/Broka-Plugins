if request.event == "describe" then
  return {meta={api="1", validatePoll="on", ["rule.options"]="8", ["rule.length"]="120"}}
end
if form.method == "POST" and request.role == "guest" then return {meta={decision="forbid"}} end
if request.event=="validatePoll" and form.count=="1" then return {meta={decision="reject"}} end
return {meta={decision="allow"}}
