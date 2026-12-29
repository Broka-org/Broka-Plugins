if request.event == "describe" then
  return {meta={api="1"}}
end
if form.method == "POST" and request.role == "guest" then return {meta={decision="forbid"}} end
if request.role=="guest" then return {meta={decision="forbid"}} end
return {meta={decision="allow"}}
