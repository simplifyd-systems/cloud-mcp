package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// Traffic policies, which answer a DNS name by who asks, and importing the
// records of a zone file.

type setDNSPolicyArgs struct {
	dnsZoneArgs
	Name        string                `json:"name" jsonschema:"The name the policy answers, relative to the domain: @ for the domain itself, app, *.api"`
	Pools       []cloud.DNSPolicyPool `json:"pools" jsonschema:"Named groups of servers, in failover order. Each target has a public IP address and an optional weight, 1 to 100. Healthy targets of equal weight are all returned; otherwise one is picked in proportion to weight."`
	Rules       []cloud.DNSPolicyRule `json:"rules,omitempty" jsonschema:"Which pool answers whom; the first that matches wins. A rule matches any of its networks (ids from list-dns-networks), asns, countries (NG) or continents (AF, AN, AS, EU, NA, OC, SA)."`
	DefaultPool string                `json:"default_pool,omitempty" jsonschema:"The pool for whoever no rule matches. Default: the first."`
	HealthCheck *cloud.DNSHealthCheck `json:"health_check,omitempty" jsonschema:"A request each server must answer with a 200, or it is left out of answers: protocol (http or https), and optionally port, path, host and expect (text the response must contain)"`
	TTL         uint32                `json:"ttl,omitempty" jsonschema:"Seconds. Default 60."`
}

type dnsPolicyArgs struct {
	dnsZoneArgs
	Name string `json:"name" jsonschema:"The policy's name, as list-dns-policies shows it, or its id"`
}

type importDNSZoneFileArgs struct {
	dnsZoneArgs
	ZoneFile string `json:"zone_file" jsonschema:"The text of a BIND zone file, the format DNS providers export"`
	DryRun   bool   `json:"dry_run,omitempty" jsonschema:"Show what would be added and left out, and change nothing"`
}

// zonePolicies finds a zone and reads its policies.
func zonePolicies(ctx context.Context, dns *cloud.DNSClient, ref string) (*cloud.DNSZone, []cloud.DNSTrafficPolicy, error) {
	zone, err := findZone(ctx, dns, ref)
	if err != nil {
		return nil, nil, err
	}
	policies, err := dns.TrafficPolicies(ctx, zone.Slug)
	return zone, policies, err
}

// findPolicy returns the policy with this id, or at this name: relative to the
// zone (app) or in full (app.acme.com).
func findPolicy(policies []cloud.DNSTrafficPolicy, zone, ref string) *cloud.DNSTrafficPolicy {
	name := relativeDNSName(ref, zone)
	for i, p := range policies {
		if p.Slug == ref || strings.EqualFold(p.Name, name) {
			return &policies[i]
		}
	}
	return nil
}

// relativeDNSName is a name as the zone holds it: @ for the domain itself, and
// without the domain otherwise.
func relativeDNSName(name, zone string) string {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == zone || name == "" {
		return "@"
	}
	return strings.TrimSuffix(name, "."+zone)
}

func handleListDNSPolicies(ctx context.Context, req *mcp.CallToolRequest, args dnsZoneArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	zone, policies, err := zonePolicies(ctx, api.Workspace(args.Workspace).DNS(), args.Zone)
	if err != nil {
		return customerErr("list DNS traffic policies", err), nil, nil
	}
	if len(policies) == 0 {
		return text(zone.Name + " has no traffic policies."), nil, nil
	}
	return jsonText(map[string]any{"zone": zone.Name, "policies": policies}), nil, nil
}

func handleSetDNSPolicy(ctx context.Context, req *mcp.CallToolRequest, args setDNSPolicyArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	dns := api.Workspace(args.Workspace).DNS()
	zone, policies, err := zonePolicies(ctx, dns, args.Zone)
	if err != nil {
		return customerErr("set DNS traffic policy", err), nil, nil
	}
	in := cloud.DNSTrafficPolicyInput{
		Name: relativeDNSName(args.Name, zone.Name), TTL: args.TTL,
		DNSTrafficPolicySpec: cloud.DNSTrafficPolicySpec{Pools: args.Pools, Rules: args.Rules, DefaultPool: args.DefaultPool, HealthCheck: args.HealthCheck},
	}
	result := "added"
	var p *cloud.DNSTrafficPolicy
	if existing := findPolicy(policies, zone.Name, args.Name); existing != nil {
		result = "replaced"
		p, err = dns.UpdateTrafficPolicy(ctx, zone.Slug, existing.Slug, in)
	} else {
		p, err = dns.CreateTrafficPolicy(ctx, zone.Slug, in)
	}
	if err != nil {
		return customerErr("set DNS traffic policy", err), nil, nil
	}
	return jsonText(map[string]any{result: p}), nil, nil
}

func handleDeleteDNSPolicy(ctx context.Context, req *mcp.CallToolRequest, args dnsPolicyArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	dns := api.Workspace(args.Workspace).DNS()
	zone, policies, err := zonePolicies(ctx, dns, args.Zone)
	if err != nil {
		return customerErr("delete DNS traffic policy", err), nil, nil
	}
	p := findPolicy(policies, zone.Name, args.Name)
	if p == nil {
		return errResult("%s has no traffic policy at %q; list-dns-policies shows them", zone.Name, args.Name), nil, nil
	}
	if err := dns.DeleteTrafficPolicy(ctx, zone.Slug, p.Slug); err != nil {
		return customerErr("delete DNS traffic policy", err), nil, nil
	}
	return text(fmt.Sprintf("Deleted the traffic policy for %s in %s. The name doesn't resolve until it has records.", p.Name, zone.Name)), nil, nil
}

func handleListDNSNetworks(ctx context.Context, req *mcp.CallToolRequest, args workspaceArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	networks, err := api.Workspace(args.Workspace).DNS().Networks(ctx)
	if err != nil {
		return customerErr("list DNS networks", err), nil, nil
	}
	return jsonText(map[string]any{"networks": networks}), nil, nil
}

func handleImportDNSZoneFile(ctx context.Context, req *mcp.CallToolRequest, args importDNSZoneFileArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	dns := api.Workspace(args.Workspace).DNS()
	zone, err := findZone(ctx, dns, args.Zone)
	if err != nil {
		return customerErr("import DNS zone file", err), nil, nil
	}
	result, err := dns.ImportZoneFile(ctx, zone.Slug, args.ZoneFile, args.DryRun)
	if err != nil {
		return customerErr("import DNS zone file", err), nil, nil
	}
	var b strings.Builder
	if result.DryRun {
		fmt.Fprintf(&b, "Nothing was changed. %d records would be added to %s and %d left out.\n", len(result.Added), zone.Name, len(result.Skipped))
	} else {
		fmt.Fprintf(&b, "Added %d records to %s and left out %d.\n", len(result.Added), zone.Name, len(result.Skipped))
	}
	for _, part := range []struct {
		title   string
		entries []cloud.DNSZoneImportEntry
	}{{"Added", result.Added}, {"Left out", result.Skipped}} {
		if len(part.entries) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s:\n", part.title)
		for _, e := range part.entries {
			value := e.Value
			if e.Priority != nil {
				value = fmt.Sprintf("%d %s", *e.Priority, value)
			}
			fmt.Fprintf(&b, "- %s %s %s", e.Name, e.Type, value)
			if e.Note != "" {
				fmt.Fprintf(&b, " (%s)", e.Note)
			}
			b.WriteByte('\n')
		}
	}
	return text(b.String()), nil, nil
}

// RegisterDNSPolicyTools adds the traffic policy and zone file tools.
func RegisterDNSPolicyTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name: "list-dns-policies",
		Description: "List a hosted DNS zone's traffic policies, which answer a name differently by mobile network, ASN, country " +
			"or continent, with weights and health checks.",
	}, handleListDNSPolicies)
	addTool(s, &mcp.Tool{
		Name: "set-dns-policy",
		Description: "Add a traffic policy at a name in a hosted DNS zone, or replace the whole policy already there. The name " +
			"can't also have A, AAAA, CNAME or ALIAS records. A workspace's first policy is free, up to 4 addresses; " +
			"after that policies are charged by the hour while their zone is live, so confirm with the user first.",
	}, handleSetDNSPolicy)
	addTool(s, &mcp.Tool{
		Name:        "delete-dns-policy",
		Description: "Delete a traffic policy. Its name stops resolving until it has records of its own.",
	}, handleDeleteDNSPolicy)
	addTool(s, &mcp.Tool{
		Name:        "list-dns-networks",
		Description: "List the mobile networks a DNS traffic policy's rules can name.",
	}, handleListDNSNetworks)
	addTool(s, &mcp.Tool{
		Name: "import-dns-zone-file",
		Description: "Add the records of a zone file exported from another DNS provider to a hosted zone. Records that can't be " +
			"added are listed with the reason, and existing records are kept. Use dry_run first to show the user what would happen.",
	}, handleImportDNSZoneFile)
}
