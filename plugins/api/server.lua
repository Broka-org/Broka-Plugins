if request.event == "describe" then
  return {meta={api="1", ["rule.writes"]="40", ["rule.pageSize"]="25"}}
end
return {meta={decision="allow"}}
