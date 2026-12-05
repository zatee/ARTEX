package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
)

// clearProxyEnv removes the process proxy variables sharedBrowserAllowedInSandbox
// accepts as an explicit egress path, so a CI runner behind a proxy does not turn
// the "no gate, no proxy" cases into allowed ones.
func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "ARTEX_EGRESS_PROXY"} {
		t.Setenv(k, "")
	}
}

// seededBrowserMCP mirrors the browser MCP row db seeds (db/browser_mcp.go).
func seededBrowserMCP(extraArgs ...string) *db.MCPServer {
	args, _ := json.Marshal(append([]string{"--headless", "--browser", "chromium"}, extraArgs...))
	return &db.MCPServer{Name: browserMCPName, Transport: "stdio", Command: "playwright-mcp", Args: args, Enabled: true}
}

func gateCtx(on bool) context.Context {
	return intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID:  "t-sandbox-browser",
		Enabled: func() bool { return on },
	})
}

// docs/SANDBOX.md: in ARTEX_SANDBOX=required, local stdio MCP servers are skipped
// on the panel, but the opt-in shared browser MCP is attached when the task's
// target gate is on or an explicit egress proxy is configured. Before the fix the
// generic stdio skip ran first, so the shared browser was never attached.
func TestSandboxAttachesSharedBrowserMCPWithTargetGate(t *testing.T) {
	withSandboxRequired(t)
	clearProxyEnv(t)
	if skip, why := sandboxSkipMCP(gateCtx(true), seededBrowserMCP(), true); skip {
		t.Fatalf("shared browser MCP skipped with target_gate=on: %s", why)
	}
}

func TestSandboxAttachesSharedBrowserMCPWithExplicitProxy(t *testing.T) {
	withSandboxRequired(t)
	clearProxyEnv(t)
	m := seededBrowserMCP("--proxy-server", "http://127.0.0.1:8788")
	if skip, why := sandboxSkipMCP(context.Background(), m, true); skip {
		t.Fatalf("shared browser MCP with an explicit proxy skipped: %s", why)
	}
	t.Setenv("ARTEX_EGRESS_PROXY", "http://egress-guard:3128")
	if skip, why := sandboxSkipMCP(context.Background(), seededBrowserMCP(), true); skip {
		t.Fatalf("shared browser MCP with ARTEX_EGRESS_PROXY skipped: %s", why)
	}
}

func TestSandboxSkipsSharedBrowserMCPWithoutGateOrProxy(t *testing.T) {
	withSandboxRequired(t)
	clearProxyEnv(t)
	for name, ctx := range map[string]context.Context{
		"no target scope": context.Background(),
		"target gate off": gateCtx(false),
	} {
		skip, why := sandboxSkipMCP(ctx, seededBrowserMCP(), true)
		if !skip || !strings.Contains(why, "target_gate=on") {
			t.Errorf("%s: skip=%v why=%q, want a skip that names the target gate", name, skip, why)
		}
	}
}

// Without the shared browser opt-in, the browser MCP would launch a private
// headless browser on the panel: an ordinary local stdio process, so it stays off
// even when the target gate is on.
func TestSandboxSkipsPrivateBrowserMCP(t *testing.T) {
	withSandboxRequired(t)
	clearProxyEnv(t)
	skip, why := sandboxSkipMCP(gateCtx(true), seededBrowserMCP(), false)
	if !skip || !strings.Contains(why, "stdio") {
		t.Fatalf("private browser MCP skip=%v why=%q, want the stdio refusal", skip, why)
	}
}

// The shared browser exception is limited to the seeded Playwright browser MCP:
// any other stdio server stays off the panel, whatever the gate and proxy say,
// including one that reuses the "browser" name with another command.
func TestSandboxSharedBrowserExceptionDoesNotWidenToOtherStdioMCPs(t *testing.T) {
	withSandboxRequired(t)
	clearProxyEnv(t)
	t.Setenv("ARTEX_EGRESS_PROXY", "http://egress-guard:3128")
	shArgs, _ := json.Marshal([]string{"-c", "echo hi"})
	for _, m := range []*db.MCPServer{
		{Name: "other", Transport: "stdio", Command: "sh", Args: shArgs, Enabled: true},
		{Name: "other", Transport: "", Command: "sh", Args: shArgs, Enabled: true},
		{Name: browserMCPName, Transport: "stdio", Command: "sh", Args: shArgs, Enabled: true},
		func() *db.MCPServer { m := seededBrowserMCP(); m.Name = "browser2"; return m }(),
	} {
		if skip, _ := sandboxSkipMCP(gateCtx(true), m, true); !skip {
			t.Errorf("stdio MCP %q (%s) attached in required mode", m.Name, m.Command)
		}
	}
}

func TestSandboxSkipMCPLeavesRemoteAndUnsandboxedAlone(t *testing.T) {
	clearProxyEnv(t)
	t.Run("required mode keeps http and sse", func(t *testing.T) {
		withSandboxRequired(t)
		for _, tr := range []string{"http", "sse"} {
			if skip, why := sandboxSkipMCP(context.Background(), &db.MCPServer{Name: "remote", Transport: tr, URL: "https://mcp.example"}, false); skip {
				t.Errorf("%s MCP skipped in required mode: %s", tr, why)
			}
		}
	})
	t.Run("sandbox off keeps stdio", func(t *testing.T) {
		prev := agent.CurrentSandboxExecutor()
		agent.SetSandboxExecutor(nil)
		t.Cleanup(func() { agent.SetSandboxExecutor(prev) })
		for _, browserOn := range []bool{false, true} {
			if skip, why := sandboxSkipMCP(context.Background(), seededBrowserMCP(), browserOn); skip {
				t.Errorf("browser MCP skipped with the sandbox off (shared=%v): %s", browserOn, why)
			}
		}
	})
}
