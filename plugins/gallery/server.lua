if request.event == "describe" then
  return {meta={api="1", ["rule.pageSize"]="24"}}
end
return {meta={decision="allow"}}
