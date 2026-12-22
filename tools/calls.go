package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A Realtime Communication service (type "calls") carries voice and video
// calls. Its secret is not returned here: backends in the environment
// read it from the service's variables.

func handleGetCallsUsage(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	days, err := services(api, args.Workspace, args.Project, args.Env).Calls(args.Service).Usage(ctx)
	if err != nil {
		return apiErr("get calls usage", err), nil, nil
	}
	return jsonText(map[string]any{"days": days}), nil, nil
}

func handleRotateCallsKey(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	k, err := services(api, args.Workspace, args.Project, args.Env).Calls(args.Service).RotateKey(ctx)
	if err != nil {
		return apiErr("rotate calls key", err), nil, nil
	}
	return jsonText(map[string]any{
		"url": k.URL, "api_url": k.APIURL, "api_key": k.APIKey,
		"next_step": "redeploy the services that reference this service's RTC_ variables so they get the new key. For a " +
			"backend hosted elsewhere, the user can read the new secret in the console or with: edge service calls credentials",
	}), nil, nil
}

// RegisterCallsTools adds the Realtime Communication tools.
func RegisterCallsTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name:        "get-calls-usage",
		Description: "Get the last 30 days of a Realtime Communication service's usage by day: participant minutes, peak participants, data and recording minutes.",
	}, handleGetCallsUsage)
	addTool(s, &mcp.Tool{
		Name: "rotate-calls-key",
		Description: "Replace a Realtime Communication service's key. The old one is revoked at once: backends holding it can't " +
			"get join tokens until they have the new one. The secret isn't returned. Confirm with the user first.",
	}, handleRotateCallsKey)
}
