package tools

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

const (
	gwSlug  = "01a25843-3619-7d2c-9f2d-7fd45fc1adff"
	webSlug = "01a25842-a4dc-7bf6-8f04-2d6f73c77d92"
)

func newFakeGatewayAPI(t *testing.T) *[]string {
	t.Helper()
	var writes []string
	const base = "/v1/workspaces/ws/projects/p/envs/dev/svcs"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			writes = append(writes, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(body)))
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			_ = json.NewEncoder(w).Encode([]cloud.Service{{Slug: gwSlug, Name: "gw"}, {Slug: webSlug, Name: "web"}})
		case r.Method == http.MethodGet && r.URL.Path == base+"/"+gwSlug:
			_, _ = io.WriteString(w, `{"slug": "`+gwSlug+`", "type": "http_gateway", "http_gateway_svc": {"routes": [
				{"slug": "r1", "path_prefix": "/api", "backend_slug": "", "backend_port": 443, "external_url": "https://api.example.com", "blocked": "unresolved"},
				{"slug": "r2", "path_prefix": "/", "backend_slug": "`+webSlug+`", "backend_port": 8080}]}}`)
		case r.Method == http.MethodPost && r.URL.Path == base+"/"+gwSlug+"/gateway-routes":
			var in cloud.GatewayRouteInput
			_ = json.Unmarshal(body, &in)
			if in.ExternalURL != "" {
				_, _ = io.WriteString(w, `{"slug": "r3", "path_prefix": "`+in.PathPrefix+`", "backend_slug": "", "backend_port": 443, "external_host": "api.example.com", "external_tls": true}`)
				return
			}
			_ = json.NewEncoder(w).Encode(cloud.GatewayRoute{Slug: "r3", PathPrefix: in.PathPrefix, BackendSlug: in.BackendSlug, BackendPort: in.BackendPort})
		case r.Method == http.MethodPut && r.URL.Path == base+"/"+gwSlug+"/zerodata/headers":
			_, _ = io.WriteString(w, `{"enabled": true, "domains": [], "headers": true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	t.Setenv("SIMPLIFYD_API_URL", ts.URL)
	return &writes
}

func TestGatewayRouteTools(t *testing.T) {
	writes := newFakeGatewayAPI(t)
	ctx := context.Background()
	coords := gatewayArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug}

	res, _, _ := handleListGatewayRoutes(ctx, httpRequest("Bearer tok"), coords)
	out := resultText(t, res)
	if res.IsError || !strings.Contains(out, `"external_url": "https://api.example.com"`) || !strings.Contains(out, "doesn't resolve") {
		t.Fatalf("list: %s", out)
	}

	// A backend service named rather than given by slug is resolved.
	res, _, _ = handleAddGatewayRoute(ctx, httpRequest("Bearer tok"), gatewayRouteArgs{
		Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, PathPrefix: "/", BackendService: "web", BackendPort: 8080,
	})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, "deploy-service") {
		t.Fatalf("add to a service: %s", out)
	}
	res, _, _ = handleAddGatewayRoute(ctx, httpRequest("Bearer tok"), gatewayRouteArgs{
		Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, PathPrefix: "/api", ExternalURL: "https://api.example.com",
	})
	if out := resultText(t, res); res.IsError || !strings.Contains(out, `"external_url": "https://api.example.com"`) {
		t.Fatalf("add external: %s", out)
	}
	want := []string{
		`POST /v1/workspaces/ws/projects/p/envs/dev/svcs/` + gwSlug + `/gateway-routes {"path_prefix":"/","backend_slug":"` + webSlug + `","backend_port":8080,"strip_prefix":false,"priority":0}`,
		`POST /v1/workspaces/ws/projects/p/envs/dev/svcs/` + gwSlug + `/gateway-routes {"path_prefix":"/api","external_url":"https://api.example.com","strip_prefix":false,"priority":0}`,
	}
	if strings.Join(*writes, "\n") != strings.Join(want, "\n") {
		t.Fatalf("writes =\n%s\nwant\n%s", strings.Join(*writes, "\n"), strings.Join(want, "\n"))
	}

	for _, bad := range []gatewayRouteArgs{
		{PathPrefix: "/"},
		{PathPrefix: "/", BackendService: "web", ExternalURL: "https://api.example.com"},
		{PathPrefix: "/", ExternalURL: "https://api.example.com", BackendPort: 8443},
		{ExternalURL: "https://api.example.com"},
	} {
		bad.Workspace, bad.Project, bad.Env, bad.Service = "ws", "p", "dev", gwSlug
		if res, _, _ := handleAddGatewayRoute(ctx, httpRequest("Bearer tok"), bad); !res.IsError {
			t.Errorf("%+v should be refused", bad)
		}
	}
	if len(*writes) != 2 {
		t.Errorf("refused routes should not reach the API: %v", *writes)
	}
}

func TestSetGatewayZeroDataHeaders(t *testing.T) {
	writes := newFakeGatewayAPI(t)
	res, _, _ := handleSetGatewayZeroDataHeaders(context.Background(), httpRequest("Bearer tok"),
		setZeroDataArgs{Workspace: "ws", Project: "p", Env: "dev", Service: gwSlug, Enabled: true})
	out := resultText(t, res)
	if res.IsError || !strings.Contains(out, "X-ZeroData-Carrier") || !strings.Contains(out, `"headers": true`) {
		t.Fatalf("headers: %s", out)
	}
	if len(*writes) != 1 || !strings.HasSuffix((*writes)[0], `/zerodata/headers {"enabled":true}`) {
		t.Fatalf("writes = %v", *writes)
	}
}

// update-gateway-route's coordinates come from an embedded struct; they must
// still be resolved from names.
func TestUpdateGatewayRouteArgsResolve(t *testing.T) {
	const ws, proj, env = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "33333333-3333-3333-3333-333333333333"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/workspaces/"+ws+"/projects/"+proj+"/envs/"+env+"/svcs" {
			_ = json.NewEncoder(w).Encode([]cloud.Service{{Slug: gwSlug, Name: "gw"}})
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()
	t.Setenv("SIMPLIFYD_API_URL", ts.URL)
	api, _, _ := sdkFor(httpRequest("Bearer tok"))
	args := updateGatewayRouteArgs{gatewayRouteArgs: gatewayRouteArgs{Workspace: ws, Project: proj, Env: env, Service: "gw"}}
	if err := resolveArgs(context.Background(), api, &args); err != nil {
		t.Fatal(err)
	}
	if args.Service != gwSlug {
		t.Errorf("service resolved to %q", args.Service)
	}
}

func TestGatewayToolsRegister(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	RegisterGatewayTools(s)
}
