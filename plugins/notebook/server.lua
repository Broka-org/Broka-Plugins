if request.event == "describe" then return {meta={api="1",access="member"}} end
if request.event ~= "page" then return {meta={decision="missing"}} end
local answer={meta={decision="allow"}}
local section=form.section or "reading"
if section ~= "reading" and section ~= "drafts" and section ~= "ideas" then
  return {meta={decision="reject"}}
end
if request.method == "POST" then
  if form.action=="clear" then state[section]=nil
  elseif form.action=="write" and form.text and #form.text <= 12000 then state[section]=form.text
  else return {meta={decision="reject"}} end
  -- Post/redirect/get returns to the last selected section.
  state.active=section
  answer.save=state
else
  section=form.section or state.active or "reading"
  answer.view={text=state[section] or "",section=section}
end
return answer
