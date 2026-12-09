package tools

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// #Zerodata tokens tell an HTTP gateway which of a customer's users each
// request is from. The customer's backend signs them with the gateway's
// signing keys; these tools manage the keys and read each user's data.
// Signing is left to the backend, so the private key passes through here only
// once, when it is created.

type createZeroDataKeyArgs struct {
	Workspace string `json:"workspace"      jsonschema:"Workspace slug or name"`
	Project   string `json:"project"        jsonschema:"Project slug or name"`
	Env       string `json:"env"            jsonschema:"Environment slug or name"`
	Service   string `json:"service"        jsonschema:"Slug or name of the HTTP gateway"`
	Name      string `json:"name,omitempty" jsonschema:"A name for the key, such as production; at most 64 characters"`
}

type revokeZeroDataKeyArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Slug or name of the HTTP gateway"`
	Kid       string `json:"kid"       jsonschema:"The key's ID, from list-gateway-zerodata-keys"`
}

type zeroDataUsersArgs struct {
	Workspace string `json:"workspace"       jsonschema:"Workspace slug or name"`
	Project   string `json:"project"         jsonschema:"Project slug or name"`
	Env       string `json:"env"             jsonschema:"Environment slug or name"`
	Service   string `json:"service"         jsonschema:"Slug or name of the HTTP gateway"`
	From      string `json:"from,omitempty"  jsonschema:"First UTC day, YYYY-MM-DD; with to left out, the only day. Both left out: today"`
	To        string `json:"to,omitempty"    jsonschema:"Last UTC day, YYYY-MM-DD; at most 400 days after from"`
	Limit     int    `json:"limit,omitempty" jsonschema:"Most users to return: default 50, at most 500"`
}

type zeroDataUserUsageArgs struct {
	Workspace string `json:"workspace"      jsonschema:"Workspace slug or name"`
	Project   string `json:"project"        jsonschema:"Project slug or name"`
	Env       string `json:"env"            jsonschema:"Environment slug or name"`
	Service   string `json:"service"        jsonschema:"Slug or name of the HTTP gateway"`
	UserRef   string `json:"user_ref"       jsonschema:"The user's ID: the sub of their tokens"`
	From      string `json:"from,omitempty" jsonschema:"First UTC day, YYYY-MM-DD. Both left out: the last 30 days"`
	To        string `json:"to,omitempty"   jsonschema:"Last UTC day, YYYY-MM-DD"`
}

const zeroDataTokenFormat = "The backend signs a JWT per signed-in user with the private key: header " +
	`{"alg":"EdDSA","typ":"JWT","kid":"<key ID>"}, claims {"sub":"<its own user ID, at most 128 bytes, not a phone ` +
	`number or email>","iat":<now>,"exp":<at most 24 hours later>}. The app sends it in the X-ZeroData-Token header, ` +
	"or as the zd_token cookie for page loads, images, video and websockets. Go backends can use the SDK's " +
	"ZeroDataTokenSigner."

func handleListZeroDataKeys(ctx context.Context, req *mcp.CallToolRequest, args gatewayArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	keys, err := services(api, args.Workspace, args.Project, args.Env).ZeroDataKeys(args.Service).List(ctx)
	if err != nil {
		return apiErr("list #Zerodata signing keys", err), nil, nil
	}
	if keys == nil {
		keys = []cloud.ZeroDataSigningKey{}
	}
	return jsonText(map[string]any{"keys": keys}), nil, nil
}

func handleCreateZeroDataKey(ctx context.Context, req *mcp.CallToolRequest, args createZeroDataKeyArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	key, err := services(api, args.Workspace, args.Project, args.Env).ZeroDataKeys(args.Service).Create(ctx, strings.TrimSpace(args.Name))
	if err != nil {
		return apiErr("create #Zerodata signing key", err), nil, nil
	}
	// Raw: the private key is the point of the call, and redaction would hide
	// it the one time it can be shown.
	return jsonTextRaw(map[string]any{
		"signing_key": key,
		"next_step": "give the person the key ID and private key now, to store in their backend's secrets: the " +
			"private key can't be shown again, and anyone with it can say who the gateway's users are. Don't repeat " +
			"it later in the conversation. Then set a route's zerodata_token to optional or required with " +
			"update-gateway-route and deploy the gateway. " + zeroDataTokenFormat,
	}), nil, nil
}

func handleRevokeZeroDataKey(ctx context.Context, req *mcp.CallToolRequest, args revokeZeroDataKeyArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.Kid) == "" {
		return toolError("kid is required: a key ID from list-gateway-zerodata-keys"), nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).ZeroDataKeys(args.Service).Revoke(ctx, args.Kid); err != nil {
		return apiErr("revoke #Zerodata signing key", err), nil, nil
	}
	return jsonText(map[string]any{
		"revoked":   args.Kid,
		"next_step": "nothing to do: tokens the key signed stop working within a minute",
	}), nil, nil
}

func handleListZeroDataUsers(ctx context.Context, req *mcp.CallToolRequest, args zeroDataUsersArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	users, err := services(api, args.Workspace, args.Project, args.Env).ZeroDataUsers(ctx, args.Service,
		cloud.ZeroDataUsageRange{From: args.From, To: args.To}, args.Limit)
	if err != nil {
		return apiErr("list #Zerodata users", err), nil, nil
	}
	return jsonText(users), nil, nil
}

func handleGetZeroDataUserUsage(ctx context.Context, req *mcp.CallToolRequest, args zeroDataUserUsageArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.UserRef) == "" {
		return toolError("user_ref is required: the sub of the user's tokens, as list-gateway-zerodata-users gives it"), nil, nil
	}
	usage, err := services(api, args.Workspace, args.Project, args.Env).ZeroDataUserUsage(ctx, args.Service, args.UserRef,
		cloud.ZeroDataUsageRange{From: args.From, To: args.To})
	if err != nil {
		return apiErr("get #Zerodata user usage", err), nil, nil
	}
	return jsonText(usage), nil, nil
}

// RegisterZeroDataTokenTools adds the #Zerodata token tools.
func RegisterZeroDataTokenTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name: "list-gateway-zerodata-keys",
		Description: "List an HTTP gateway's #Zerodata signing keys, without private keys. The customer's backend signs " +
			"a short-lived token per signed-in user with one, and routes whose zerodata_token is optional or required " +
			"then know which user each request is from. A key works on its own gateway only.",
	}, handleListZeroDataKeys)
	addTool(s, &mcp.Tool{
		Name: "create-gateway-zerodata-key",
		Description: "Create a #Zerodata signing key for an HTTP gateway. Returns the key ID and its private key (PKCS#8 " +
			"PEM), which is shown only this once. A gateway can have 5 keys. Needs the owner or developer role.",
	}, handleCreateZeroDataKey)
	addTool(s, &mcp.Tool{
		Name: "revoke-gateway-zerodata-key",
		Description: "Revoke an HTTP gateway's #Zerodata signing key. Tokens it signed stop working within a minute, so " +
			"on routes that require a token its users lose free data until the backend signs new ones with another " +
			"key. Can't be undone. Needs the owner or developer role.",
	}, handleRevokeZeroDataKey)
	addTool(s, &mcp.Tool{
		Name: "list-gateway-zerodata-users",
		Description: "List an HTTP gateway's signed-in users (the subs of valid #Zerodata tokens) over a range of UTC " +
			"days, most zero-rated data first: zero_rated_bytes their mobile network didn't charge them for, " +
			"other_bytes, requests. Updated every minute; kept 400 days.",
	}, handleListZeroDataUsers)
	addTool(s, &mcp.Tool{
		Name: "get-gateway-zerodata-user-usage",
		Description: "Get one signed-in user's data through an HTTP gateway per UTC day and mobile network, with totals " +
			"(default the last 30 days).",
	}, handleGetZeroDataUserUsage)
}
