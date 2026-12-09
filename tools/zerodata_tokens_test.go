package tools

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestZeroDataTokenTools(t *testing.T) {
	const base = "/v1/workspaces/ws/projects/p/envs/dev/svcs/" + gwSlug
	var calls []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		switch r.Method + " " + r.URL.Path {
		case "GET " + base + "/zerodata/keys":
			_, _ = io.WriteString(w, `{"keys": [{"kid": "zdk_a", "name": "prod", "alg": "EdDSA", "public_key": "pk"}]}`)
		case "POST " + base + "/zerodata/keys":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"kid": "zdk_b", "name": "prod", "alg": "EdDSA", "public_key": "pk", "private_key": "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n"}`)
		case "DELETE " + base + "/zerodata/keys/zdk_b":
			_, _ = io.WriteString(w, `{"success": true}`)
		case "GET " + base + "/zerodata/users":
			_, _ = io.WriteString(w, `{"from": "2026-12-09", "to": "2026-12-09", "total": 1, "users": [{"user_ref": "u1", "zero_rated_bytes": 5}]}`)
		case "GET " + base + "/zerodata/usage":
			_, _ = io.WriteString(w, `{"user_ref": "u1", "days": []}`)
		case "PUT " + base + "/gateway-routes/r1":
			_, _ = io.WriteString(w, `{"slug": "r1", "path_prefix": "/", "external_host": "api.example.com", "external_tls": true, "backend_port": 443, "zerodata_token": "required"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	t.Setenv("SIMPLIFYD_API_URL", ts.URL)
	ctx := context.Background()
	coords := gatewayArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug}

	res, _, _ := handleListZeroDataKeys(ctx, httpRequest("Bearer tok"), coords)
	if out := resultText(t, res); res.IsError || !strings.Contains(out, `"kid": "zdk_a"`) {
		t.Fatalf("list: %s", out)
	}
	res, _, _ = handleCreateZeroDataKey(ctx, httpRequest("Bearer tok"), createZeroDataKeyArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, Name: " prod "})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, "BEGIN PRIVATE KEY") || !strings.Contains(out, "can't be shown again") || !strings.Contains(out, "EdDSA") {
		t.Fatalf("create: %s", out)
	}
	res, _, _ = handleRevokeZeroDataKey(ctx, httpRequest("Bearer tok"), revokeZeroDataKeyArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, Kid: "zdk_b"})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, `"revoked": "zdk_b"`) {
		t.Fatalf("revoke: %s", out)
	}
	if res, _, _ := handleRevokeZeroDataKey(ctx, httpRequest("Bearer tok"), revokeZeroDataKeyArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug}); !res.IsError {
		t.Fatal("revoke without a kid")
	}
	res, _, _ = handleListZeroDataUsers(ctx, httpRequest("Bearer tok"), zeroDataUsersArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, From: "2026-12-09", Limit: 10})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, `"user_ref": "u1"`) {
		t.Fatalf("users: %s", out)
	}
	res, _, _ = handleGetZeroDataUserUsage(ctx, httpRequest("Bearer tok"), zeroDataUserUsageArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, UserRef: "u/1"})
	if out := resultText(t, res); res.IsError {
		t.Fatalf("usage: %s", out)
	}
	if res, _, _ := handleGetZeroDataUserUsage(ctx, httpRequest("Bearer tok"), zeroDataUserUsageArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug}); !res.IsError {
		t.Fatal("usage without a user")
	}

	route := gatewayRouteArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, PathPrefix: "/", ExternalURL: "https://api.example.com", ZeroDataToken: "Required"}
	res, _, _ = handleUpdateGatewayRoute(ctx, httpRequest("Bearer tok"), updateGatewayRouteArgs{gatewayRouteArgs: route, Route: "r1"})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, `"zerodata_token": "required"`) {
		t.Fatalf("route update: %s", out)
	}
	route.ZeroDataToken = "sometimes"
	if res, _, _ := handleUpdateGatewayRoute(ctx, httpRequest("Bearer tok"), updateGatewayRouteArgs{gatewayRouteArgs: route, Route: "r1"}); !res.IsError {
		t.Fatal("an unknown token mode was sent")
	}

	want := []string{
		"GET " + base + "/zerodata/keys",
		"POST " + base + `/zerodata/keys {"name":"prod"}`,
		"DELETE " + base + "/zerodata/keys/zdk_b",
		"GET " + base + "/zerodata/users?from=2026-12-09&limit=10",
		"GET " + base + "/zerodata/usage?user_ref=u%2F1",
		"PUT " + base + `/gateway-routes/r1 {"path_prefix":"/","external_url":"https://api.example.com","strip_prefix":false,"priority":0,"zerodata_token":"required"}`,
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls =\n%s\nwant\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestZeroDataTokenToolsRegister(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	RegisterZeroDataTokenTools(s)
}
