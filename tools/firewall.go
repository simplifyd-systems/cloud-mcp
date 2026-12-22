package tools

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// A service's firewall checks requests from the internet before they reach it.
// Its changes apply within seconds, without a deploy, so a mistake cuts
// visitors off at once: every tool that changes one is marked destructive.
//
// Results are returned unredacted. Redaction drops any field called "value",
// and a rule read without its header values can't be sent back intact.

const firewallMatchHelp = "What the rule matches. Every field given must match, and any one entry of a list is enough: " +
	"ips (addresses or CIDRs), countries (two-letter codes), asns, hosts, methods, path_prefixes, path_regex, " +
	"headers (name, op of present, absent, equals or contains, and value) and query_contains. An empty match is every request."

type updateFirewallArgs struct {
	svcArgs
	Enabled          *bool                             `json:"enabled,omitempty" jsonschema:"Turn the firewall on or off"`
	Mode             string                            `json:"mode,omitempty" jsonschema:"log records what would be blocked and blocks nothing; enforce blocks"`
	DefaultAction    string                            `json:"default_action,omitempty" jsonschema:"allow or block: what happens to a request no rule decides. block turns away everyone the rules don't allow."`
	ManagedMode      string                            `json:"managed_mode,omitempty" jsonschema:"Managed rules, which spot common attacks such as SQL injection: off, log or block"`
	ParanoiaLevel    int32                             `json:"paranoia_level,omitempty" jsonschema:"How strict the managed rules are, 1 to 4. Higher catches more, and more real visitors by mistake."`
	AnomalyThreshold int32                             `json:"anomaly_threshold,omitempty" jsonschema:"The score at which the managed rules act; lower is stricter"`
	InspectBody      *bool                             `json:"inspect_body,omitempty" jsonschema:"Whether the managed rules read request bodies"`
	Exclusions       *[]cloud.FirewallManagedExclusion `json:"exclusions,omitempty" jsonschema:"Managed rules to skip, by rule_ids, path_prefixes or both. Replaces the whole list; an empty list clears it."`
}

type addFirewallRuleArgs struct {
	svcArgs
	Name      string                   `json:"name" jsonschema:"Name for the rule"`
	Action    string                   `json:"action" jsonschema:"allow, block or log. log only records the request, and later rules still decide it."`
	Match     cloud.FirewallMatch      `json:"match" jsonschema:"What the rule matches"`
	RateLimit *cloud.FirewallRateLimit `json:"rate_limit,omitempty" jsonschema:"Only act once one address makes more than requests in period_seconds"`
	Priority  *int32                   `json:"priority,omitempty" jsonschema:"Rules are checked lowest number first. Left out, the rule goes last."`
	Enabled   *bool                    `json:"enabled,omitempty" jsonschema:"Default true"`
}

type updateFirewallRuleArgs struct {
	svcArgs
	Rule            string                   `json:"rule" jsonschema:"The rule's id, from get-service-firewall"`
	Name            *string                  `json:"name,omitempty" jsonschema:"New name; unchanged when left out"`
	Action          *string                  `json:"action,omitempty" jsonschema:"allow, block or log; unchanged when left out"`
	Match           *cloud.FirewallMatch     `json:"match,omitempty" jsonschema:"Replaces everything the rule matches; unchanged when left out"`
	RateLimit       *cloud.FirewallRateLimit `json:"rate_limit,omitempty" jsonschema:"New rate limit; unchanged when left out"`
	RemoveRateLimit bool                     `json:"remove_rate_limit,omitempty" jsonschema:"Take the rate limit off, so the rule acts on every matching request"`
	Priority        *int32                   `json:"priority,omitempty" jsonschema:"New priority; unchanged when left out"`
	Enabled         *bool                    `json:"enabled,omitempty" jsonschema:"Turn the rule on or off; unchanged when left out"`
}

type deleteFirewallRuleArgs struct {
	svcArgs
	Rule string `json:"rule" jsonschema:"The rule's id, from get-service-firewall"`
}

type firewallEventsArgs struct {
	svcArgs
	SinceMinutes int `json:"since_minutes,omitempty" jsonschema:"How far back to look, in minutes. Default 60."`
	Limit        int `json:"limit,omitempty" jsonschema:"Most events to return. Default 50."`
}

func firewallFor(api *cloud.Client, a svcArgs) *cloud.FirewallClient {
	return services(api, a.Workspace, a.Project, a.Env).Firewall(a.Service)
}

func handleGetServiceFirewall(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	fw, err := firewallFor(api, args).Get(ctx)
	if err != nil {
		return apiErr("get firewall", err), nil, nil
	}
	return jsonTextRaw(fw), nil, nil
}

func handleUpdateServiceFirewall(ctx context.Context, req *mcp.CallToolRequest, args updateFirewallArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	in := cloud.UpdateFirewallInput{Enabled: args.Enabled, Mode: cloud.FirewallMode(args.Mode), DefaultAction: cloud.FirewallAction(args.DefaultAction)}
	managed := cloud.UpdateManagedRulesInput{
		Mode: cloud.FirewallManagedMode(args.ManagedMode), ParanoiaLevel: args.ParanoiaLevel,
		AnomalyThreshold: args.AnomalyThreshold, InspectBody: args.InspectBody, Exclusions: args.Exclusions,
	}
	if managed != (cloud.UpdateManagedRulesInput{}) {
		in.ManagedRules = &managed
	}
	if in == (cloud.UpdateFirewallInput{}) {
		return toolError("nothing to change: give at least one setting"), nil, nil
	}
	fw, err := firewallFor(api, args.svcArgs).Update(ctx, in)
	if err != nil {
		return apiErr("update firewall", err), nil, nil
	}
	return jsonTextRaw(fw), nil, nil
}

func handleAddFirewallRule(ctx context.Context, req *mcp.CallToolRequest, args addFirewallRuleArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	rule, err := firewallFor(api, args.svcArgs).CreateRule(ctx, cloud.FirewallRuleInput{
		Name: args.Name, Action: cloud.FirewallAction(args.Action), Match: args.Match,
		RateLimit: args.RateLimit, Priority: args.Priority, Enabled: args.Enabled,
	})
	if err != nil {
		return apiErr("add firewall rule", err), nil, nil
	}
	return jsonTextRaw(rule), nil, nil
}

func handleUpdateFirewallRule(ctx context.Context, req *mcp.CallToolRequest, args updateFirewallRuleArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if args.RateLimit != nil && args.RemoveRateLimit {
		return toolError("give rate_limit or remove_rate_limit, not both"), nil, nil
	}
	client := firewallFor(api, args.svcArgs)
	fw, err := client.Get(ctx)
	if err != nil {
		return apiErr("update firewall rule", err), nil, nil
	}
	// The API replaces a rule whole, so start from what it holds now.
	var in *cloud.FirewallRuleInput
	for _, rule := range fw.Rules {
		if rule.ID == args.Rule {
			current := rule.Input()
			in = &current
		}
	}
	if in == nil {
		return errResult("the firewall has no rule with id %q; get-service-firewall shows the ids", args.Rule), nil, nil
	}
	if args.Name != nil {
		in.Name = *args.Name
	}
	if args.Action != nil {
		in.Action = cloud.FirewallAction(*args.Action)
	}
	if args.Match != nil {
		in.Match = *args.Match
	}
	if args.RateLimit != nil || args.RemoveRateLimit {
		in.RateLimit = args.RateLimit
	}
	if args.Priority != nil {
		in.Priority = args.Priority
	}
	if args.Enabled != nil {
		in.Enabled = args.Enabled
	}
	rule, err := client.UpdateRule(ctx, args.Rule, *in)
	if err != nil {
		return apiErr("update firewall rule", err), nil, nil
	}
	return jsonTextRaw(rule), nil, nil
}

func handleDeleteFirewallRule(ctx context.Context, req *mcp.CallToolRequest, args deleteFirewallRuleArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if strings.TrimSpace(args.Rule) == "" {
		return toolError("rule is required: a rule id from get-service-firewall"), nil, nil
	}
	if err := firewallFor(api, args.svcArgs).DeleteRule(ctx, args.Rule); err != nil {
		return apiErr("delete firewall rule", err), nil, nil
	}
	return text("Deleted the firewall rule."), nil, nil
}

func handleListFirewallEvents(ctx context.Context, req *mcp.CallToolRequest, args firewallEventsArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	since, limit := args.SinceMinutes, args.Limit
	if since <= 0 {
		since = 60
	}
	if limit <= 0 {
		limit = 50
	}
	now := time.Now()
	events, err := firewallFor(api, args.svcArgs).Events(ctx, cloud.FirewallEventQuery{
		From: now.Add(-time.Duration(since) * time.Minute), To: now, Limit: limit,
	})
	if err != nil {
		return apiErr("list firewall events", err), nil, nil
	}
	return jsonText(events), nil, nil
}

// RegisterFirewallTools adds the service firewall tools.
func RegisterFirewallTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name: "get-service-firewall",
		Description: "Get a service's firewall: whether it is on, its mode, its rules in the order they are checked, and " +
			"its managed rules. Docker services, HTTP gateways and static sites can have one.",
	}, handleGetServiceFirewall)
	addTool(s, &mcp.Tool{
		Name: "update-service-firewall",
		Description: "Turn a service's firewall on or off, or change its mode, default action or managed rules. Settings " +
			"left out keep their values. A firewall that is turned on starts in log mode, which blocks nothing: check " +
			"list-firewall-events before setting mode to enforce. Changes apply within seconds, without a deploy.",
	}, handleUpdateServiceFirewall)
	addTool(s, &mcp.Tool{
		Name: "add-firewall-rule",
		Description: "Add a rule to a service's firewall. " + firewallMatchHelp + " Rules are checked lowest priority " +
			"first, and the first allow or block that matches decides. In enforce mode it applies within seconds.",
	}, handleAddFirewallRule)
	addTool(s, &mcp.Tool{
		Name:        "update-firewall-rule",
		Description: "Change a firewall rule. What is left out keeps its value, but match is replaced whole. " + firewallMatchHelp,
	}, handleUpdateFirewallRule)
	addTool(s, &mcp.Tool{
		Name:        "delete-firewall-rule",
		Description: "Delete a rule from a service's firewall. Applies within seconds, without a deploy.",
	}, handleDeleteFirewallRule)
	addTool(s, &mcp.Tool{
		Name: "list-firewall-events",
		Description: "List what a service's firewall blocked, allowed by rule or recorded lately, with the rule, address, " +
			"country and path. enforced is false for requests that were only recorded, as in log mode.",
	}, handleListFirewallEvents)
}
