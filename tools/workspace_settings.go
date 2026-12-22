package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// A workspace's balance, notifications and API tokens. A project token can't
// use any of them.

type updateNotificationsArgs struct {
	workspaceArgs
	Email      *bool  `json:"email,omitempty" jsonschema:"Send notifications by email; unchanged when left out"`
	Townsquare *bool  `json:"townsquare,omitempty" jsonschema:"Send notifications to Townsquare; unchanged when left out"`
	Level      string `json:"level,omitempty" jsonschema:"What to send: all, failures or none; unchanged when left out"`
}

type serviceNotificationsArgs struct {
	svcArgs
	Level string `json:"level" jsonschema:"What this service sends: all, failures or none, or default to follow the workspace"`
}

type createWorkspaceTokenArgs struct {
	workspaceArgs
	Name   string   `json:"name" jsonschema:"Display name for the token"`
	Scopes []string `json:"scopes" jsonschema:"What it can manage: dns (records and traffic policies), domains (searching, buying, renewing and managing domains, which spends from the workspace's wallet), or both"`
}

type workspaceTokenArgs struct {
	workspaceArgs
	Token string `json:"token" jsonschema:"The token's slug, from list-workspace-tokens"`
}

// notificationLevel reads a level. "default", for one service only, follows
// the workspace's.
func notificationLevel(s string, allowDefault bool) (cloud.NotificationLevel, error) {
	switch level := cloud.NotificationLevel(strings.ToLower(strings.TrimSpace(s))); level {
	case cloud.NotifyAll, cloud.NotifyFailures, cloud.NotifyNone:
		return level, nil
	case "default":
		if allowDefault {
			return cloud.NotifyDefault, nil
		}
	}
	if allowDefault {
		return "", fmt.Errorf("level must be all, failures, none or default")
	}
	return "", fmt.Errorf("level must be all, failures or none")
}

// formatBalance writes a balance in the currency's major unit. The API counts
// in ten-thousandths; anything under a hundredth is dropped, toward zero.
func formatBalance(b *cloud.WorkspaceBalance) string {
	n, sign := b.Balance/100, ""
	if n < 0 {
		n, sign = -n, "-"
	}
	whole := fmt.Sprintf("%d", n/100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return fmt.Sprintf("%s%s %s.%02d", sign, b.Currency, whole, n%100)
}

func handleGetWorkspaceBalance(ctx context.Context, req *mcp.CallToolRequest, args workspaceArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	b, err := api.Workspace(args.Workspace).Balance(ctx)
	if err != nil {
		return apiErr("get workspace balance", err), nil, nil
	}
	return jsonText(map[string]any{
		"balance": formatBalance(b), "suspended": b.Suspended, "negative_balance_allowed": b.NegativeBalanceAllowed,
	}), nil, nil
}

func handleGetNotificationSettings(ctx context.Context, req *mcp.CallToolRequest, args workspaceArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	s, err := api.Workspace(args.Workspace).Notifications().Get(ctx)
	if err != nil {
		return apiErr("get notification settings", err), nil, nil
	}
	return jsonText(s), nil, nil
}

func handleUpdateNotificationSettings(ctx context.Context, req *mcp.CallToolRequest, args updateNotificationsArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if args.Email == nil && args.Townsquare == nil && args.Level == "" {
		return toolError("nothing to change: give email, townsquare or level"), nil, nil
	}
	client := api.Workspace(args.Workspace).Notifications()
	// The API replaces every setting, so start from what is there.
	s, err := client.Get(ctx)
	if err != nil {
		return apiErr("get notification settings", err), nil, nil
	}
	in := cloud.UpdateNotificationsInput{EmailEnabled: s.EmailEnabled, TownsquareEnabled: s.TownsquareEnabled, DefaultLevel: s.DefaultLevel}
	if args.Email != nil {
		in.EmailEnabled = *args.Email
	}
	if args.Townsquare != nil {
		in.TownsquareEnabled = *args.Townsquare
	}
	if args.Level != "" {
		if in.DefaultLevel, err = notificationLevel(args.Level, false); err != nil {
			return toolError(err.Error()), nil, nil
		}
	}
	if err := client.Update(ctx, in); err != nil {
		return apiErr("update notification settings", err), nil, nil
	}
	return jsonText(in), nil, nil
}

func handleSetServiceNotifications(ctx context.Context, req *mcp.CallToolRequest, args serviceNotificationsArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	level, err := notificationLevel(args.Level, true)
	if err != nil {
		return toolError(err.Error()), nil, nil
	}
	if err := api.Workspace(args.Workspace).Notifications().SetServiceLevel(ctx, args.Service, level); err != nil {
		return apiErr("set service notifications", err), nil, nil
	}
	if level == cloud.NotifyDefault {
		return text("The service follows the workspace's notification level."), nil, nil
	}
	return text(fmt.Sprintf("The service now sends: %s.", level)), nil, nil
}

func handleConnectTownsquare(ctx context.Context, req *mcp.CallToolRequest, args workspaceArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	link, err := api.Workspace(args.Workspace).Notifications().ConnectTownsquare(ctx)
	if err != nil {
		return apiErr("connect Townsquare", err), nil, nil
	}
	return jsonText(map[string]any{
		"url": link.URL, "expires_at": link.ExpiresAt, "next_step": "give the user url, which opens the workspace's room in Townsquare",
	}), nil, nil
}

func handleListWorkspaceTokens(ctx context.Context, req *mcp.CallToolRequest, args workspaceArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	tokens, err := api.Workspace(args.Workspace).Tokens().List(ctx)
	if err != nil {
		return apiErr("list workspace tokens", err), nil, nil
	}
	return jsonText(map[string]any{"tokens": tokens}), nil, nil
}

func handleCreateWorkspaceToken(ctx context.Context, req *mcp.CallToolRequest, args createWorkspaceTokenArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	// The API reads no scopes as every scope. Buying domains is not something
	// to hand out by leaving a field empty.
	if len(args.Scopes) == 0 {
		return toolError("scopes is required: dns, domains or both"), nil, nil
	}
	t, err := api.Workspace(args.Workspace).Tokens().Create(ctx, args.Name, args.Scopes...)
	if err != nil {
		return apiErr("create workspace token", err), nil, nil
	}
	return jsonTextRaw(t), nil, nil
}

func handleDeleteWorkspaceToken(ctx context.Context, req *mcp.CallToolRequest, args workspaceTokenArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.Token) == "" {
		return toolError("token is required: a slug from list-workspace-tokens"), nil, nil
	}
	if err := api.Workspace(args.Workspace).Tokens().Delete(ctx, args.Token); err != nil {
		return apiErr("delete workspace token", err), nil, nil
	}
	return text("Deleted the token. Whatever used it has stopped working."), nil, nil
}

// RegisterWorkspaceSettingsTools adds the balance, notification and workspace
// token tools.
func RegisterWorkspaceSettingsTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name:        "get-workspace-balance",
		Description: "Get a workspace's wallet balance, and whether it is suspended for lack of credit.",
	}, handleGetWorkspaceBalance)
	addTool(s, &mcp.Tool{
		Name: "get-notification-settings",
		Description: "Get where a workspace hears about deploys and builds (email, Townsquare), which of them (all, failures or " +
			"none), and the services with a level of their own. A service with no level follows the workspace.",
	}, handleGetNotificationSettings)
	addTool(s, &mcp.Tool{
		Name:        "update-notification-settings",
		Description: "Change where a workspace hears about deploys and builds, and which of them. Settings left out keep their values. Needs the owner or developer role.",
	}, handleUpdateNotificationSettings)
	addTool(s, &mcp.Tool{
		Name:        "set-service-notifications",
		Description: "Set which deploys and builds one service sends notifications about, or have it follow the workspace again. Needs the owner or developer role.",
	}, handleSetServiceNotifications)
	addTool(s, &mcp.Tool{
		Name:        "connect-townsquare",
		Description: "Send a workspace's notifications to a Townsquare room, and get the link the user opens to join it.",
	}, handleConnectTownsquare)
	addTool(s, &mcp.Tool{
		Name:        "list-workspace-tokens",
		Description: "List a workspace's API tokens (sk_ws_), which manage its domains and DNS. For a project's tokens, use list-tokens.",
	}, handleListWorkspaceTokens)
	addTool(s, &mcp.Tool{
		Name: "create-workspace-token",
		Description: "Create a workspace API token for managing domains or DNS from the user's own code. This explicitly reveals the full " +
			"token once, in this conversation. It acts as the owner who creates it, and with the domains scope it can spend from the " +
			"workspace's wallet: confirm the scopes with the user. Owner only. For deploying services, use create-token.",
	}, handleCreateWorkspaceToken)
	addTool(s, &mcp.Tool{
		Name:        "delete-workspace-token",
		Description: "Delete a workspace API token, so whatever uses it stops working. Owner only.",
	}, handleDeleteWorkspaceToken)
}
