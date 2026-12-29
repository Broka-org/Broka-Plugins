if request.event == "describe" then
  return {meta={api="1"}}
end
if #(form.by or "") > 200 or #(form.after or "")>10 or #(form.minimum or "")>16 then return {meta={decision="reject"}} end
if form.titles and form.titles~="" and form.titles~="1" then return {meta={decision="reject"}} end
return {meta={decision="allow"}}
