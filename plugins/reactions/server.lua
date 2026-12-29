if request.event == "describe" then
  return {meta={api="1"}}
end
if form.method == "POST" and request.role == "guest" then return {meta={decision="forbid"}} end
if request.event=="POST /p/{id}" and #(form.reaction or "")>120 then return {meta={decision="reject"}} end
return {meta={decision="allow"}}
