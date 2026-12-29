if request.event=="describe" then
  return {meta={api="1",access="public",storage="site",widget="on"}}
end
if request.event=="widget" then
  local body=state.en or ""
  if (request.lang=="fa" and state.fa and state.fa~="") or body=="" then body=state.fa or "" end
  if body=="" then return {meta={decision="missing"}} end
  return {meta={decision="allow"},view={body=body}}
end
if request.event~="page" or (request.path~="" and request.path~="feed") then
  return {meta={decision="missing"}}
end
local version=state.version or "0"
local view={fa=state.fa or "",en=state.en or "",version=version}
if request.method=="POST" then
  if request.role~="admin" then return {meta={decision="forbid"}} end
  if form.version~=version or request.path~="" then return {meta={decision="reject"}} end
  -- Numeric for converts a stored decimal string without loading a standard library.
  local nextVersion
  for n=version,version do nextVersion=""..(n+1) end
  if form.action=="clear" then
    return {meta={decision="allow"},save={version=nextVersion}}
  end
  if form.action~="publish" or not form.fa or not form.en or
     #form.fa>8000 or #form.en>8000 or (form.fa=="" and form.en=="") then
    return {meta={decision="reject"}}
  end
  return {meta={decision="allow"},save={fa=form.fa,en=form.en,version=nextVersion}}
end
if request.path=="feed" then
  return {meta={decision="allow",format="json"},view=view}
end
if request.role=="admin" then view.edit="yes" end
view.body=view.en
if (request.lang=="fa" and view.fa~="") or view.en=="" then view.body=view.fa end
return {meta={decision="allow"},view=view}
