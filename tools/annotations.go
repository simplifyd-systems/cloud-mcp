package tools

import (
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tool annotations tell a client what calling a tool does before it calls it.
// Clients act on them: Claude runs read-only tools without asking and always
// confirms destructive ones, and ChatGPT shows the same distinction. Both
// directories reject a server whose tools carry no annotations, or whose
// annotations misdescribe the tool.
//
// Every tool must appear in exactly one of the three lists below; a test
// enforces it, so a new tool cannot ship unclassified. The lists are by name
// rather than on each mcp.Tool literal so the whole classification can be
// reviewed in one place.

// readOnlyTools only read. Calling one changes nothing a person would notice.
var readOnlyTools = toolSet(
	"get-gateway-zerodata-user-usage",
	"get-service-zerodata",
	"list-gateway-zerodata-keys",
	"list-gateway-zerodata-users",
	"list-gateway-routes",
	"get-deployment",
	"get-deployment-logs",
	"get-domain",
	"get-environment",
	"get-environment-metrics",
	"get-me",
	"get-my-role",
	"get-postgres-parameters",
	"get-project",
	"get-publishable-variables",
	"get-registry",
	"get-registry-retention",
	"get-service",
	"get-service-config",
	"get-service-metrics",
	"get-static-site",
	"get-static-site-files",
	"get-template",
	"get-video",
	"get-video-stats",
	"get-workspace",
	"get-workspace-transactions",
	"get-workspace-usage",
	"list-alerts",
	"list-deployments",
	"list-dns-records",
	"list-dns-zones",
	"list-domains",
	"list-email-domains",
	"list-env-variables",
	"list-environments",
	"list-postgres-extensions",
	"list-private-service-access",
	"list-projects",
	"list-registry-artifacts",
	"list-registry-credentials",
	"list-registry-repos",
	"list-registry-retention-runs",
	"list-service-configs",
	"list-service-variables",
	"list-services",
	"list-static-site-files",
	"list-templates",
	"list-tokens",
	"list-videos",
	"list-workspace-members",
	"list-workspaces",
	"preview-registry-retention",
	"quote-domain",
	"search-domains",
	"get-calls-usage",
	"get-github-build-logs",
	"get-github-build-price",
	"get-notification-settings",
	"get-service-firewall",
	"get-service-sign-in",
	"get-static-site-repository",
	"get-workspace-balance",
	"list-dns-networks",
	"list-dns-policies",
	"list-firewall-events",
	"list-github-builds",
	"list-github-repositories",
	"detect-github-repository",
	"list-sign-in-events",
	"list-workspace-tokens",
	"test-sign-in-provider",
)

// destructiveTools delete, overwrite, revoke access, or spend money. A tool
// belongs here if it can lose something the person had, even when the loss can
// be undone afterwards: a restored value is still one that was overwritten.
var destructiveTools = toolSet(
	"delete-gateway-route",
	"revoke-gateway-zerodata-key",
	"set-gateway-zerodata-headers", // turning off drops headers a backend may count on
	"set-service-zerodata",         // moves every custom domain off or onto the zero-rated edge
	"update-gateway-route",         // replaces the route's target
	"add-service-variable",         // replaces an existing variable's value
	"add-workspace-member",         // can send an invitation email
	"approve-service-changeset",
	"check-dns-zone",         // activates the zone and can replace its served DNS records
	"configure-mysql-backup", // an empty frequency turns backups off
	"delete-dns-record",
	"delete-dns-zone",
	"delete-env-variable",
	"delete-registry-tag",
	"delete-service",
	"delete-service-config",
	"delete-service-ingress",
	"delete-service-variable",
	"delete-service-volume",
	"delete-tcp-proxy",
	"delete-token",
	"deploy-service", // replaces the running deployment
	"deploy-static-site",
	"disable-postgres-extension",
	"discard-service-changeset",
	"redeploy-service", // replaces the running deployment, like deploy-service
	"register-domain",  // paid from the wallet
	"remove-email-domain",
	"remove-registry-credential",
	"remove-bucket-domain",
	"remove-static-site-domain",
	"remove-workspace-member",
	"renew-domain", // paid from the wallet
	"revoke-private-service-access",
	"set-bucket-public-access", // can expose a bucket's files, or break links to them
	"set-ingress-source-ranges",
	"set-registry-retention-enabled", // enabling deletes tags on the next run
	"set-service-variables",
	"set-static-site-domain", // can detach every custom domain
	"set-video-playback-domain",
	"undeploy-service",
	"update-dns-record",
	"update-domain", // turns off auto-renewal or the transfer lock
	"update-env-variable",
	"update-member-role",
	"update-postgres-parameters",
	"update-registry-credential",
	"update-service", // can replace or clear stored registry credentials
	"update-service-config",
	"update-service-volume",          // renaming switches to a different volume
	"add-firewall-rule",              // can turn visitors away at once
	"connect-static-site-repository", // the build replaces what the site serves
	"delete-dns-policy",
	"delete-firewall-rule",
	"delete-workspace-token",
	"disable-service-sign-in", // opens the service to anyone
	"disconnect-static-site-repository",
	"retry-github-build",   // a successful build replaces what is running
	"rotate-calls-key",     // revokes the old key
	"set-dns-policy",       // replaces the policy at that name, and can be charged for
	"set-service-delivery", // redeploys the service
	"set-service-notifications",
	"set-service-sign-in",             // can lock visitors out
	"set-static-site-domain-redirect", // the domain stops serving the site
	"sign-out-service-visitors",
	"update-firewall-rule",
	"update-notification-settings",
	"update-service-firewall", // can turn visitors away at once
)

// additiveTools write, but only add or change something without losing what
// was there: creating a resource, staging a change, or renaming.
var additiveTools = toolSet(
	"create-gateway-zerodata-key",
	"add-gateway-route", // takes effect only on deploy
	"add-dns-record",
	"add-dns-zone",
	"add-email-domain",
	"add-registry-credential",
	"add-service-config",
	"add-service-ingress",
	"add-bucket-domain",
	"add-service-volume",
	"add-shared-variable",
	"add-static-site-domain",
	"add-tcp-proxy",
	"add-video-captions",
	"create-env-variable",
	"create-environment",
	"create-postgres-backup",
	"create-project",
	"create-service",
	"create-static-site-upload",
	"create-token",
	"create-workspace",
	"deploy-template",
	"enable-postgres-extension",
	"fund-workspace", // only returns a payment link; nothing is charged
	"grant-private-service-access",
	"login",
	"update-environment",
	"update-project",
	"update-workspace",
	"upload-video",
	"verify-domain",       // records verification and puts the domain live
	"verify-email-domain", // records verification and enables sending from the domain
	"connect-github",      // only returns a link for the user to approve
	"connect-townsquare",
	"create-workspace-token",
	"deploy-laravel-app",   // creates new services
	"import-dns-zone-file", // existing records are kept
	"move-domain",          // records the check, and can ask for a certificate
)

// openWorldTools reach beyond the caller's own workspace: they change what the
// public internet sees (DNS, a public URL or port), pull from a registry the
// person controls, write to backup storage, or act through a third party such
// as a registrar, an email provider or a payment provider. Every other tool
// acts only on resources the caller's workspace owns. ChatGPT's review rejects
// a tool marked closed-world that does any of these.
var openWorldTools = toolSet(
	"set-service-zerodata", // rewrites the custom domains' public DNS
	"add-dns-record",
	"add-dns-zone",
	"add-bucket-domain",
	"add-email-domain",
	"add-service-ingress", // registers the public hostname with Cloudflare
	"add-static-site-domain",
	"add-tcp-proxy",
	"add-workspace-member",      // emails the invitation
	"approve-service-changeset", // rolls the change out, pulling the image
	"check-dns-zone",            // looks the domain's nameservers up in public DNS
	"configure-mysql-backup",
	"create-postgres-backup",
	"delete-dns-record",
	"delete-dns-zone",
	"delete-service", // tears down public routing when present
	"delete-service-ingress",
	"delete-tcp-proxy",
	"deploy-service", // pulls the image from its registry
	"deploy-static-site",
	"fund-workspace", // a Paystack or Stripe payment link
	"get-domain",     // reads nameservers and transfer-lock status from the registrar
	"quote-domain",
	"redeploy-service",
	"register-domain",
	"remove-bucket-domain",
	"remove-email-domain",
	"remove-static-site-domain",
	"renew-domain",
	"search-domains",
	"set-bucket-public-access", // changes what the public internet can read
	"set-ingress-source-ranges",
	"set-static-site-domain",
	"set-video-playback-domain",
	"undeploy-service",
	"update-dns-record",
	"update-domain", // changes the registrar's renewal and lock settings
	"verify-domain", // looks the TXT record up in public DNS
	"verify-email-domain",
	"add-firewall-rule",              // changes who on the internet gets through
	"connect-github",                 // links a GitHub account
	"connect-static-site-repository", // builds from GitHub and publishes
	"connect-townsquare",
	"delete-dns-policy",
	"delete-firewall-rule",
	"deploy-laravel-app",       // builds from GitHub
	"detect-github-repository", // reads the repository from GitHub
	"disable-service-sign-in",
	"disconnect-static-site-repository",
	"import-dns-zone-file",
	"list-github-repositories", // asks GitHub
	"move-domain",              // looks the record up in public DNS
	"retry-github-build",
	"set-dns-policy",
	"set-service-delivery",
	"set-service-sign-in",
	"set-static-site-domain-redirect",
	"test-sign-in-provider", // contacts the provider
	"update-firewall-rule",
	"update-service-firewall",
)

func toolSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

// annotate sets a tool's title and behaviour hints from its name.
//
// All three hints are set explicitly, false included: ChatGPT's review rejects
// a tool with any of them missing. A tool missing from every list is treated
// as destructive, so a client confirms it rather than running it unasked.
func annotate(t *mcp.Tool) {
	if t.Title == "" {
		t.Title = toolTitle(t.Name)
	}
	readOnly := readOnlyTools[t.Name]
	destructive := !readOnly && !additiveTools[t.Name]
	openWorld := openWorldTools[t.Name]
	t.Annotations = &mcp.ToolAnnotations{
		Title:           t.Title,
		ReadOnlyHint:    readOnly,
		DestructiveHint: &destructive,
		OpenWorldHint:   &openWorld,
	}
}

// titleWords spells out the words a plain capitalisation would get wrong.
var titleWords = map[string]string{
	"dns":        "DNS",
	"env":        "environment",
	"github":     "GitHub",
	"laravel":    "Laravel",
	"me":         "current user",
	"mysql":      "MySQL",
	"postgres":   "Postgres",
	"tcp":        "TCP",
	"townsquare": "Townsquare",
}

// toolTitle turns a tool name into the title clients show a person:
// "add-dns-zone" becomes "Add DNS zone".
func toolTitle(name string) string {
	words := strings.Split(name, "-")
	for i, word := range words {
		if spelled, ok := titleWords[word]; ok {
			words[i] = spelled
		}
	}
	title := strings.Join(words, " ")
	return strings.ToUpper(title[:1]) + title[1:]
}

// RegisterAll registers every tool group on s. local selects the stdio
// transport, where login, the domain purchase tools and upload-video are also
// available; see RegisterAuthTools, RegisterDomainTools and RegisterVideoTools.
func RegisterAll(s *mcp.Server, local bool) {
	RegisterAuthTools(s, local)
	RegisterWorkspaceTools(s)
	RegisterProjectTools(s)
	RegisterEnvironmentTools(s)
	RegisterServiceTools(s)
	RegisterPostgresExtensionTools(s)
	RegisterRegistryRetentionTools(s)
	RegisterRegistryCredentialTools(s)
	RegisterStaticSiteTools(s, local)
	RegisterBucketTools(s)
	RegisterDomainVerificationTools(s)
	RegisterGatewayTools(s)
	RegisterZeroDataTokenTools(s)
	RegisterFirewallTools(s)
	RegisterSignInTools(s)
	RegisterCallsTools(s)
	RegisterGitHubTools(s)
	RegisterDeliveryTools(s)
	RegisterDomainMoveTools(s)
	RegisterVideoTools(s, local)
	RegisterEmailTools(s)
	RegisterDomainTools(s, local)
	RegisterDNSTools(s)
	RegisterDNSPolicyTools(s)
	RegisterDeploymentTools(s)
	RegisterTokenTools(s)
	RegisterWorkspaceSettingsTools(s)
	RegisterAlertTools(s)
	RegisterMetricsTools(s)
	RegisterTemplateTools(s)
}
