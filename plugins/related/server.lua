if request.event == "describe" then
  return {meta={api="1", showRelated="on", ["rule.blog"]="4", ["rule.forum"]="5"}}
end
if request.event=="showRelated" and request.product=="forum" then
 if form.page~="1" or form.tags=="0" then return {meta={decision="missing"}} end
end
return {meta={decision="allow"}}
