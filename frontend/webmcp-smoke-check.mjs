export const webMCPCheck = `(async () => {
 const name = %s;
 const target = [...document.querySelectorAll('[data-webmcp-tool]')].find((node) => node.dataset.webmcpTool === name && node.getClientRects().length);
 if (!target) return { error: 'visible control missing' };
 const context = document.modelContext;
 if (!context) return { supported: false };
 if (typeof context.getTools !== 'function' || typeof context.executeTool !== 'function') return { supported: true, error: 'WebMCP inspection unavailable' };
 const expected = {
  'workspace-create-v1': { type:'object', properties:{name:{type:'string',minLength:1,maxLength:120}}, required:['name'], additionalProperties:false },
  'member-role-update-v1': { type:'object', properties:{memberId:{type:'string',pattern:'^[2-9a-hjkmnp-z]{4,}$'},role:{type:'string',enum:['admin','member']}},required:['memberId','role'],additionalProperties:false },
  'member-remove-v1': { type:'object',properties:{memberId:{type:'string',pattern:'^[2-9a-hjkmnp-z]{4,}$'}},required:['memberId'],additionalProperties:false },
  'ownership-transfer-v1': { type:'object',properties:{memberId:{type:'string',pattern:'^[2-9a-hjkmnp-z]{4,}$'}},required:['memberId'],additionalProperties:false },
  'invitation-revoke-v1': { type:'object',properties:{invitationId:{type:'string',pattern:'^[2-9a-hjkmnp-z]{4,}$'}},required:['invitationId'],additionalProperties:false },
  'token-revoke-v1': { type:'object',properties:{tokenId:{type:'string',pattern:'^[2-9a-hjkmnp-z]{4,}$'}},required:['tokenId'],additionalProperties:false },
  'session-revoke-v1': { type:'object',properties:{sessionId:{type:'string',pattern:'^[0-9a-f]{32}$'}},required:['sessionId'],additionalProperties:false },
  'workspace-export-v1': { type:'object',properties:{},additionalProperties:false }
 };
 const stable = (value) => JSON.stringify(value, (_, item) => item && typeof item === 'object' && !Array.isArray(item) ? Object.fromEntries(Object.entries(item).sort(([a],[b]) => a.localeCompare(b))) : item);
 let tool;
 for (let i = 0; i < 50 && !tool; i++) { tool = (await context.getTools()).find((item) => item.name === name); if (!tool) await new Promise((resolve) => setTimeout(resolve, 100)); }
 if (!tool) return { supported:true, error:'tool not registered' };
 if (stable(tool.inputSchema) !== stable(expected[name])) return { supported:true, error:'input schema changed: ' + stable(tool.inputSchema) };
 const idFields = {'member-role-update-v1':'memberId','member-remove-v1':'memberId','ownership-transfer-v1':'memberId','invitation-revoke-v1':'invitationId','token-revoke-v1':'tokenId','session-revoke-v1':'sessionId'};
 const input = idFields[name] ? { [idFields[name]]: target.dataset.webmcpId } : {};
 if (name === 'workspace-create-v1') input.name = 'WebMCP prepared workspace';
 if (name === 'member-role-update-v1') input.role = 'member';
 let activated = false, mutations = 0;
 const onClick = () => { activated = true };
 const onSubmit = () => { activated = true };
 document.addEventListener('click', onClick, true);
 document.addEventListener('submit', onSubmit, true);
 const fetchBefore = window.fetch;
 window.fetch = (...args) => { const method = ((args[1] && args[1].method) || (args[0] instanceof Request ? args[0].method : 'GET') || 'GET').toUpperCase(); if (method !== 'GET' && method !== 'HEAD') mutations++; return fetchBefore(...args) };
 try {
  const result = await context.executeTool(tool, input);
  await new Promise((resolve) => setTimeout(resolve, 50));
  const liveTarget = [...document.querySelectorAll('[data-webmcp-tool]')].find((el) => el.dataset.webmcpTool === name && (!idFields[name] || el.dataset.webmcpId === target.dataset.webmcpId)) || target;
  const activatedByTool = activated;
  const prepared = name === 'workspace-create-v1' ? liveTarget.querySelector('[name="name"]').value === input.name : name === 'member-role-update-v1' ? liveTarget.querySelector('[name="role"]').value === input.role : true;
  const expectedControl = name === 'workspace-create-v1' ? liveTarget.querySelector('[name="name"]') : liveTarget.matches('button,a,input') ? liveTarget : liveTarget.querySelector('button[data-webmcp-control],a[data-webmcp-control]');
  const focused = document.activeElement === expectedControl;
  const confirmed = [...liveTarget.querySelectorAll('input[type="checkbox"]')].some((checkbox) => checkbox.checked);
  return { supported:true, focused, prepared, activated:activatedByTool, confirmed, mutations, redacted: !/csrf|password|secret|oidc/i.test(JSON.stringify(result)) && !/csrf|password|secret|oidc/i.test(JSON.stringify({schema:tool.inputSchema, description:tool.description})) };
 } catch (error) { return { supported:true, error:String(error) } }
 finally { window.fetch = fetchBefore; document.removeEventListener('click', onClick, true); document.removeEventListener('submit', onSubmit, true); }
})()`
