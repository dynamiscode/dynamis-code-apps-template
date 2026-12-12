package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/chromedp/chromedp"
)

type webMCPResult struct {
	Supported bool   `json:"supported"`
	Error     string `json:"error"`
	Focused   bool   `json:"focused"`
	Prepared  bool   `json:"prepared"`
	Activated bool   `json:"activated"`
	Confirmed bool   `json:"confirmed"`
	Mutations int    `json:"mutations"`
	Redacted  bool   `json:"redacted"`
}

func runWebMCP() error {
	base, email, password, workspace := os.Getenv("WEBMCP_BASE_URL"), os.Getenv("WEBMCP_EMAIL"), os.Getenv("WEBMCP_PASSWORD"), os.Getenv("WEBMCP_WORKSPACE_ID")
	if base == "" || email == "" || password == "" || workspace == "" {
		return fmt.Errorf("WEBMCP_BASE_URL, WEBMCP_EMAIL, WEBMCP_PASSWORD, and WEBMCP_WORKSPACE_ID are required: %w", errUsage)
	}
	for _, name := range strings.Split(envDefault("WEBMCP_BROWSERS", "chrome"), ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if err := chromeOnly(name); err != nil {
			return err
		}
		if err := runWebMCPChrome(name, base, email, password, workspace); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func runWebMCPChrome(label, base, email, password, workspace string) error {
	b, stop, err := newWebMCPBrowser()
	if err != nil {
		return err
	}
	defer stop()
	if err := b.goTo(base + "/login"); err != nil {
		return err
	}
	if err := b.typeText("#email", email); err != nil {
		return err
	}
	if err := b.typeText("#password", password); err != nil {
		return err
	}
	if err := b.click(`button[type="submit"]`); err != nil {
		return err
	}
	// Sign-in resolves "/" to the first workspace (approved flow); accept
	// either the workspace-selection page or a workspace home landing.
	if err := b.waitUntil(`location.pathname === "/" || location.pathname.startsWith("/workspaces/")`); err != nil {
		return err
	}

	workspacePath := "/workspaces/" + workspace
	checks := []struct{ path, name string }{
		{"/", "workspace-create-v1"},
		{workspacePath + "/settings/members", "member-role-update-v1"},
		{workspacePath + "/settings/members", "member-remove-v1"},
		{workspacePath + "/settings/members", "ownership-transfer-v1"},
		{workspacePath + "/settings/invitations", "invitation-revoke-v1"},
		{workspacePath + "/settings/tokens", "token-revoke-v1"},
		{"/account/sessions", "session-revoke-v1"},
		{workspacePath + "/settings/export", "workspace-export-v1"},
	}
	native := false
	for _, check := range checks {
		if err := b.goTo(base + check.path); err != nil {
			return err
		}
		selector := `[data-webmcp-tool="` + check.name + `"]`
		if err := b.waitFor(selector); err != nil {
			return fmt.Errorf("%s fallback: %w", check.name, err)
		}
		result, err := eval[webMCPResult](b, fmt.Sprintf(webMCPCheck, jsString(check.name)), chromedp.EvalAwaitPromise)
		if err != nil {
			return fmt.Errorf("%s: %w", check.name, err)
		}
		if result.Error != "" {
			return fmt.Errorf("%s: %s", check.name, result.Error)
		}
		if !result.Supported {
			continue
		}
		native = true
		if !result.Focused || !result.Prepared || result.Activated || result.Confirmed || result.Mutations != 0 || !result.Redacted {
			return fmt.Errorf("%s preparation failed: %+v", check.name, result)
		}
	}
	if err := b.goTo(base + workspacePath + "/settings/audit"); err != nil {
		return err
	}
	if err := b.waitFor("h1"); err != nil {
		return err
	}
	markers, err := eval[int](b, `document.querySelectorAll('[data-webmcp-tool]').length`)
	if err != nil {
		return err
	}
	if markers != 0 {
		return fmt.Errorf("audit page exposed WebMCP controls")
	}
	if !native {
		if os.Getenv("WEBMCP_REQUIRE_NATIVE") == "1" {
			return fmt.Errorf("native WebMCP unavailable")
		}
		fmt.Printf("%s: all eight ordinary controls present; WebMCP unavailable\n", label)
		return nil
	}
	fmt.Printf("%s: all eight WebMCP tools and ordinary controls passed\n", label)
	return nil
}

func newWebMCPBrowser() (*browser, func(), error) {
	opts := []chromedp.ExecAllocatorOption{
		chromedp.Flag("headless", true),
		chromedp.Flag("enable-experimental-web-platform-features", true),
		chromedp.Flag("enable-features", "WebMCPTesting,DevToolsWebMCPSupport"),
		chromedp.NoSandbox,
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.WindowSize(1280, 900),
	}
	if path := chromeExecPath(); path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelCtx := chromedp.NewContext(alloc)
	if err := chromedp.Do(ctx); err != nil {
		cancelCtx()
		cancelAlloc()
		return nil, nil, fmt.Errorf("starting Chrome: %w", err)
	}
	ctx, cancelTimeout := context.WithTimeout(ctx, runTimeout)
	return &browser{ctx: ctx}, func() { cancelTimeout(); cancelCtx(); cancelAlloc() }, nil
}

const webMCPCheck = `(async () => {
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
  if (name === 'invitation-revoke-v1' || name === 'token-revoke-v1') {
   expectedControl.click();
   await new Promise((resolve) => setTimeout(resolve, 200));
   
  }
  return { supported:true, focused, prepared, activated:activatedByTool, confirmed, mutations, redacted: !/csrf|password|secret|oidc/i.test(JSON.stringify(result)) && !/csrf|password|secret|oidc/i.test(JSON.stringify({schema:tool.inputSchema, description:tool.description})) };
 } catch (error) { return { supported:true, error:String(error) } }
 finally { window.fetch = fetchBefore; document.removeEventListener('click', onClick, true); document.removeEventListener('submit', onSubmit, true); }
})()`
