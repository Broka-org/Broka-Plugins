if request.event == "describe" then
  return {meta={api="1", ["rule.limit"]="30"}}
end
return {meta={decision="allow"}}
