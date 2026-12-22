package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

type moveDomainArgs struct {
	svcArgs
	Domain string `json:"domain" jsonschema:"The live domain to move, e.g. www.example.com. It must already be added to the service."`
	UseTXT bool   `json:"use_txt,omitempty" jsonschema:"Ask for a TXT record instead of the CNAME, for a DNS provider that can't hold it. The domain must be verified. Set it once, then call again without it."`
}

// moveStep says what is left to do before a domain is served here.
func moveStep(domain string, v *cloud.DomainVerification) string {
	point := fmt.Sprintf("point %s at the CNAME target shown for it", domain)
	if v.Edge != nil && v.Edge.Name != "" {
		point = fmt.Sprintf("point %s at %s", domain, v.Edge.Name)
	}
	a := v.ACME
	if a == nil {
		return fmt.Sprintf("%s can't be moved this way, as it has no certificate record; %s when the user is ready", domain, point)
	}
	switch a.HTTPS {
	case cloud.DomainHTTPSLive:
		return fmt.Sprintf("nothing to do: %s is live here, over HTTPS", domain)
	case cloud.DomainHTTPSReadyToSwitch:
		return fmt.Sprintf("the certificate is ready, so the domain can move now: %s", point)
	}
	if a.TXT != nil {
		if a.TXT.RecordValue == "" {
			return "the TXT record is being prepared; call move-domain again without use_txt in a minute"
		}
		return fmt.Sprintf("leave the domain pointing at its old host and publish a %s record named %s with the value %s before %s; "+
			"then call move-domain again without use_txt", a.TXT.RecordType, a.TXT.RecordName, a.TXT.RecordValue, a.TXT.Until.UTC().Format("2006-01-02 15:04 UTC"))
	}
	if a.Delegated {
		return "the record is in place and the certificate is being issued; leave the domain pointing at its old host and call move-domain again in a few minutes"
	}
	return fmt.Sprintf("leave the domain pointing at its old host and publish a %s record named %s with the value %s, which also "+
		"verifies the domain; then call move-domain again", a.RecordType, a.RecordName, a.RecordValue)
}

func handleMoveDomain(ctx context.Context, req *mcp.CallToolRequest, args moveDomainArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	names := requestedDomains(args.Domain, nil)
	if len(names) == 0 {
		return toolError("domain is required"), nil, nil
	}
	svcs := services(api, args.Workspace, args.Project, args.Env)
	var v *cloud.DomainVerification
	var err error
	if args.UseTXT {
		v, err = svcs.RequestCertificateTXT(ctx, args.Service, names[0])
	} else {
		v, err = svcs.CheckDomainVerification(ctx, args.Service, names[0])
	}
	if err != nil {
		return apiErr("move domain", err), nil, nil
	}
	return jsonText(map[string]any{"verification": v, "next_step": moveStep(names[0], v)}), nil, nil
}

// RegisterDomainMoveTools adds move-domain.
func RegisterDomainMoveTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name: "move-domain",
		Description: "Move a domain that is live elsewhere to a service here without downtime, one step at a time. Its HTTPS " +
			"certificate is issued while it still points at its old host. Add the domain to the service first, then call this: " +
			"next_step says which DNS record to publish, whether to wait, or when to point the domain here. Pass it on to the " +
			"user and call again after each step. Works for any service with custom domains.",
	}, handleMoveDomain)
}
