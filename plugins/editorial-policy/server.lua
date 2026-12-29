if request.event == "describe" then
  return {meta={api="1",beforeArticle="on",beforeTopic="on"}}
end
if request.role ~= "admin" and form.publish ~= "draft" and #(form.body or "") < 32 then
  return {meta={decision="reject"}}
end
return {meta={decision="allow"}}
