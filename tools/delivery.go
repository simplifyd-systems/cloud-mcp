package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// How a static site's or public bucket's files are delivered, and one site
// domain redirecting to another.

type deliveryArgs struct {
	svcArgs
	HTTP2       *bool `json:"http2,omitempty" jsonschema:"Serve over HTTP/2; unchanged when left out"`
	Compression *bool `json:"compression,omitempty" jsonschema:"Compress responses; unchanged when left out"`
}

type siteRedirectArgs struct {
	svcArgs
	Domain     string `json:"domain" jsonschema:"The site's domain to redirect, e.g. www.example.com"`
	RedirectTo string `json:"redirect_to" jsonschema:"Another of the site's domains, e.g. example.com. An empty string has the domain serve the site again."`
}

func handleSetDelivery(ctx context.Context, req *mcp.CallToolRequest, args deliveryArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	in := cloud.UpdateDeliveryInput{HTTP2Enabled: args.HTTP2, CompressionEnabled: args.Compression}
	if in == (cloud.UpdateDeliveryInput{}) {
		return toolError("nothing to change: give http2 or compression"), nil, nil
	}
	svcs := services(api, args.Workspace, args.Project, args.Env)
	svc, err := svcs.Get(ctx, args.Service)
	if err != nil {
		return apiErr("get service", err), nil, nil
	}
	var http2, compression bool
	switch svc.Type {
	case cloud.ServiceTypeStaticSite:
		site, err := svcs.StaticSite(args.Service).SetDelivery(ctx, in)
		if err != nil {
			return apiErr("set delivery", err), nil, nil
		}
		http2, compression = site.HTTP2Enabled, site.CompressionEnabled
	case cloud.ServiceTypeS3Bucket:
		bucket, err := svcs.Bucket(args.Service).SetDelivery(ctx, in)
		if err != nil {
			return apiErr("set delivery", err), nil, nil
		}
		http2, compression = bucket.HTTP2Enabled, bucket.CompressionEnabled
	default:
		return toolError("only static sites and buckets have delivery settings"), nil, nil
	}
	// The settings only take effect on the next deploy.
	if _, err := svcs.Deploy(ctx, args.Service, cloud.DeployOptions{AutoApproveChangeSets: true}); err != nil {
		return apiErr("the settings are saved, but deploying to apply them", err), nil, nil
	}
	return jsonText(map[string]any{
		"http2": http2, "compression": compression, "next_step": "nothing to do: the service was deployed to apply it, which can take a few minutes",
	}), nil, nil
}

func handleSetStaticSiteRedirect(ctx context.Context, req *mcp.CallToolRequest, args siteRedirectArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	from, to := requestedDomains(args.Domain, nil), requestedDomains(args.RedirectTo, nil)
	if len(from) == 0 {
		return toolError("domain is required"), nil, nil
	}
	target := ""
	if len(to) > 0 {
		target = to[0]
	}
	if target == from[0] {
		return errResult("%s can't redirect to itself", target), nil, nil
	}
	site, err := services(api, args.Workspace, args.Project, args.Env).StaticSite(args.Service).SetDomainRedirect(ctx, from[0], target)
	if err != nil {
		return apiErr(fmt.Sprintf("redirect %s", from[0]), err), nil, nil
	}
	return jsonText(map[string]any{"custom_domains": site.CustomDomains}), nil, nil
}

// RegisterDeliveryTools adds the delivery and redirect tools.
func RegisterDeliveryTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name:        "set-service-delivery",
		Description: "Turn HTTP/2 or compression on or off for a static site, or for a public S3 bucket's URL and custom domains. Deploys the service to apply it.",
	}, handleSetDelivery)
	addTool(s, &mcp.Tool{
		Name: "set-static-site-domain-redirect",
		Description: "Have one of a static site's custom domains send visitors to another, such as www.example.com to example.com, " +
			"with a permanent redirect that keeps the path and query; or have it serve the site again. Applies within seconds, without a deploy.",
	}, handleSetStaticSiteRedirect)
}
