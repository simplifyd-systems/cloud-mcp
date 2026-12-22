package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// An HTTP gateway routes its hostnames to several backends by path prefix: a
// service in its environment, or a server outside the platform. Its #Zerodata
// headers tell those backends which requests arrived zero-rated.

type gatewayArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Slug or name of the HTTP gateway"`
}

type gatewayRouteArgs struct {
	Workspace      string `json:"workspace"                 jsonschema:"Workspace slug or name"`
	Project        string `json:"project"                   jsonschema:"Project slug or name"`
	Env            string `json:"env"                       jsonschema:"Environment slug or name"`
	Service        string `json:"service"                   jsonschema:"Slug or name of the HTTP gateway"`
	PathPrefix     string `json:"path_prefix"               jsonschema:"Path prefix the route matches, starting with /, e.g. / or /api"`
	BackendService string `json:"backend_service,omitempty" jsonschema:"Slug or name of a service in the same environment to send requests to. Give this or external_url, not both."`
	BackendPort    uint   `json:"backend_port,omitempty"    jsonschema:"The backend service's port; not needed for a static site"`
	ExternalURL    string `json:"external_url,omitempty"    jsonschema:"A server outside the platform, e.g. https://api.example.com or http://203.0.113.10:8080: a public IP address or hostname, an optional port, no path. The server gets the visitor's Host unchanged, the gateway's own domain; over https:// its certificate must be valid for that domain, as when the domain points straight at it. Give this or backend_service, not both."`
	StripPrefix    bool   `json:"strip_prefix,omitempty"    jsonschema:"Remove the path prefix before forwarding"`
	Priority       int    `json:"priority,omitempty"        jsonschema:"Stored with the route; the longest matching prefix wins regardless"`
	ZeroDataToken  string `json:"zerodata_token,omitempty"  jsonschema:"#Zerodata tokens: off, optional (count each signed-in user's data) or required (also refuse zero-rated requests without a valid token, with a 401). Needs the gateway to have a signing key (create-gateway-zerodata-key). Left out, a new route is off and an updated one keeps its setting."`
}

type updateGatewayRouteArgs struct {
	gatewayRouteArgs
	Route string `json:"route" jsonschema:"Slug of the route to replace, from list-gateway-routes"`
}

type deleteGatewayRouteArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Slug or name of the HTTP gateway"`
	Route     string `json:"route"     jsonschema:"Slug of the route to delete, from list-gateway-routes"`
}

type setZeroDataArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Slug or name of the service"`
	Enabled   bool   `json:"enabled"   jsonschema:"true to turn it on, false to turn it off"`
}

type setServiceZeroDataArgs struct {
	setZeroDataArgs
	Domain string `json:"domain,omitempty" jsonschema:"Switch only this custom domain. Left out, every one of the service's custom domains is switched."`
}

const deployGatewayStep = "call deploy-service for the gateway: route changes take effect on deploy"

// routeBlockedReasons words GatewayRoute.Blocked for an agent to pass on.
var routeBlockedReasons = map[string]string{
	cloud.GatewayRouteBlockedLoops:      "the server's address leads back to Simplifyd Cloud, so requests would loop; use the server's own hostname or IP address",
	cloud.GatewayRouteBlockedNotPublic:  "the server's hostname resolves to a private address",
	cloud.GatewayRouteBlockedUnresolved: "the server's hostname doesn't resolve; check its DNS",
	cloud.GatewayRouteBlockedError:      "a fault on Simplifyd Cloud's side; deploying again may fix it",
	"":                                  "",
}

// routeInput checks a route's target and builds the request, resolving a
// backend service name to its slug.
func routeInput(ctx context.Context, api *cloud.Client, a gatewayRouteArgs) (cloud.GatewayRouteInput, string) {
	in := cloud.GatewayRouteInput{
		PathPrefix:    strings.TrimSpace(a.PathPrefix),
		BackendPort:   a.BackendPort,
		ExternalURL:   strings.TrimSpace(a.ExternalURL),
		StripPrefix:   a.StripPrefix,
		Priority:      a.Priority,
		ZeroDataToken: strings.ToLower(strings.TrimSpace(a.ZeroDataToken)),
	}
	backend := strings.TrimSpace(a.BackendService)
	switch in.ZeroDataToken {
	case "", cloud.ZeroDataTokenOff, cloud.ZeroDataTokenOptional, cloud.ZeroDataTokenRequired:
	default:
		return in, "zerodata_token must be off, optional or required"
	}
	switch {
	case in.PathPrefix == "":
		return in, "path_prefix is required, e.g. / or /api"
	case backend != "" && in.ExternalURL != "":
		return in, "give backend_service or external_url, not both: a route goes to one or the other"
	case backend == "" && in.ExternalURL == "":
		return in, "give backend_service (with backend_port) for a service in this environment, or external_url for a server outside the platform"
	case in.ExternalURL != "" && in.BackendPort != 0:
		return in, "backend_port is for a service; put an external server's port in external_url, e.g. https://api.example.com:8443"
	}
	if backend != "" {
		slug, err := resolveService(ctx, api, a.Workspace, a.Project, a.Env, backend)
		if err != nil {
			return in, err.Error()
		}
		in.BackendSlug = slug
	}
	return in, ""
}

func handleListGatewayRoutes(ctx context.Context, req *mcp.CallToolRequest, args gatewayArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	routes, err := services(api, args.Workspace, args.Project, args.Env).GatewayRoutes(args.Service).List(ctx)
	if err != nil {
		return apiErr("list gateway routes", err), nil, nil
	}
	out := make([]map[string]any, 0, len(routes))
	for _, route := range routes {
		entry := map[string]any{"route": route}
		if route.Blocked != "" {
			entry["not_serving_because"] = routeBlockedReasons[route.Blocked]
		}
		out = append(out, entry)
	}
	return jsonText(map[string]any{"routes": out}), nil, nil
}

func handleAddGatewayRoute(ctx context.Context, req *mcp.CallToolRequest, args gatewayRouteArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	in, problem := routeInput(ctx, api, args)
	if problem != "" {
		return toolError(problem), nil, nil
	}
	route, err := services(api, args.Workspace, args.Project, args.Env).GatewayRoutes(args.Service).Add(ctx, in)
	if err != nil {
		return apiErr("add gateway route", err), nil, nil
	}
	return jsonText(map[string]any{"route": route, "next_step": deployGatewayStep}), nil, nil
}

func handleUpdateGatewayRoute(ctx context.Context, req *mcp.CallToolRequest, args updateGatewayRouteArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.Route) == "" {
		return toolError("route is required: a route slug from list-gateway-routes"), nil, nil
	}
	in, problem := routeInput(ctx, api, args.gatewayRouteArgs)
	if problem != "" {
		return toolError(problem), nil, nil
	}
	route, err := services(api, args.Workspace, args.Project, args.Env).GatewayRoutes(args.Service).Update(ctx, args.Route, in)
	if err != nil {
		return apiErr("update gateway route", err), nil, nil
	}
	return jsonText(map[string]any{"route": route, "next_step": deployGatewayStep}), nil, nil
}

func handleDeleteGatewayRoute(ctx context.Context, req *mcp.CallToolRequest, args deleteGatewayRouteArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.Route) == "" {
		return toolError("route is required: a route slug from list-gateway-routes"), nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).GatewayRoutes(args.Service).Delete(ctx, args.Route); err != nil {
		return apiErr("delete gateway route", err), nil, nil
	}
	return jsonText(map[string]any{"deleted": args.Route, "next_step": deployGatewayStep}), nil, nil
}

func handleGetServiceZeroData(ctx context.Context, req *mcp.CallToolRequest, args gatewayArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	v, err := services(api, args.Workspace, args.Project, args.Env).ZeroData(ctx, args.Service)
	if err != nil {
		return apiErr("get #Zerodata", err), nil, nil
	}
	return jsonText(v), nil, nil
}

func handleSetServiceZeroData(ctx context.Context, req *mcp.CallToolRequest, args setServiceZeroDataArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if names := requestedDomains(args.Domain, nil); len(names) > 0 {
		v, err := services(api, args.Workspace, args.Project, args.Env).SetDomainZeroData(ctx, args.Service, names[0], args.Enabled)
		if err != nil {
			return apiErr("set #Zerodata for "+names[0], err), nil, nil
		}
		return jsonText(map[string]any{
			"domain": v, "next_step": "nothing to do: the domain moves to its new edge by itself within a few minutes",
		}), nil, nil
	}
	v, err := services(api, args.Workspace, args.Project, args.Env).SetZeroData(ctx, args.Service, args.Enabled)
	if err != nil {
		return apiErr("set #Zerodata", err), nil, nil
	}
	return jsonText(map[string]any{
		"zerodata": v,
		"next_step": "nothing to do: each custom domain moves to its new edge by itself within a few minutes, " +
			"and the setting can't be changed again until it has",
	}), nil, nil
}

func handleSetGatewayZeroDataHeaders(ctx context.Context, req *mcp.CallToolRequest, args setZeroDataArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	v, err := services(api, args.Workspace, args.Project, args.Env).SetZeroDataHeaders(ctx, args.Service, args.Enabled)
	if err != nil {
		return apiErr("set #Zerodata headers", err), nil, nil
	}
	step := "nothing to do: the gateway stops sending the headers without a deploy"
	if args.Enabled {
		step = fmt.Sprintf("nothing to do: without a deploy, every request the gateway forwards carries %s (true or false) "+
			"and %s (the visitor's mobile network, such as mtn_nigeria, or default). A visitor's own values are "+
			"replaced; when a request can't be classified both are left out, so the backend should treat a missing "+
			"header as unknown", cloud.ZeroDataTrafficHeader, cloud.ZeroDataCarrierHeader)
	}
	return jsonText(map[string]any{"zerodata": v, "next_step": step}), nil, nil
}

// RegisterGatewayTools adds the HTTP gateway route and #Zerodata tools.
func RegisterGatewayTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name: "list-gateway-routes",
		Description: "List an HTTP gateway's path routes. Each route sends requests whose path starts with its prefix " +
			"to a service in the gateway's environment (backend_slug, backend_port) or to a server outside the " +
			"platform (external_url). An external route that isn't serving has not_serving_because.",
	}, handleListGatewayRoutes)
	addTool(s, &mcp.Tool{
		Name: "add-gateway-route",
		Description: "Add a path route to an HTTP gateway, to a service in its environment (backend_service and " +
			"backend_port) or to a server outside the platform (external_url, such as https://api.example.com). " +
			"Private addresses, hostnames that lead back to Simplifyd Cloud, and blocked domains such as video and " +
			"social platforms are refused. Takes effect when the gateway is deployed with deploy-service.",
	}, handleAddGatewayRoute)
	addTool(s, &mcp.Tool{
		Name: "update-gateway-route",
		Description: "Replace every setting of an HTTP gateway route: give all the fields it should have, as for " +
			"add-gateway-route, except zerodata_token, which is kept when left out. Takes effect when the gateway is " +
			"deployed with deploy-service.",
	}, handleUpdateGatewayRoute)
	addTool(s, &mcp.Tool{
		Name:        "delete-gateway-route",
		Description: "Delete a path route from an HTTP gateway. Takes effect when the gateway is deployed with deploy-service.",
	}, handleDeleteGatewayRoute)
	addTool(s, &mcp.Tool{
		Name: "get-service-zerodata",
		Description: "Get a service's #Zerodata setting and each of its custom domains. With #Zerodata on, a domain is " +
			"free to reach on zero-rating mobile networks in Nigeria and Kenya. For an HTTP gateway, headers says " +
			"whether it sends its servers the #Zerodata headers.",
	}, handleGetServiceZeroData)
	addTool(s, &mcp.Tool{
		Name: "set-service-zerodata",
		Description: "Turn #Zerodata on or off for a service, moving every one of its custom domains, or only the one given as domain, between the " +
			"zero-rated and standard edges by DNS. Visitors on zero-rating mobile networks stop or start getting the " +
			"domains free. It can't be changed again for a few minutes.",
	}, handleSetServiceZeroData)
	addTool(s, &mcp.Tool{
		Name: "set-gateway-zerodata-headers",
		Description: "Switch whether an HTTP gateway adds X-Zerodata-Traffic (true or false) and X-Zerodata-Carrier " +
			"(the visitor's mobile network, such as mtn_nigeria, or default) to every request it forwards, so its " +
			"servers can count and limit each user's free data. Takes effect without a deploy.",
	}, handleSetGatewayZeroDataHeaders)
}
