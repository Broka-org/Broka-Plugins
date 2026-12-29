if request.event == "describe" then
  return {meta={api="1", ["rule.topic"]="/topic", ["rule.reply"]="/reply"}}
end
return {meta={decision="allow"}}
