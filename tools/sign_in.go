package tools

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// Sign-in has visitors prove who they are before they reach a Docker service's
// public HTTP port or a static site: as members of the workspace, or with the
// customer's own OpenID Connect provider.

type signInArgs struct {
	svcArgs
	Port uint `json:"port,omitempty" jsonschema:"The public HTTP port, for a Docker service with several"`
}

type setSignInArgs struct {
	signInArgs
	Mode           string `json:"mode" jsonschema:"members lets members of the workspace visit, signed in with their Simplifyd account. oidc uses your own OpenID Connect provider."`
	SessionSeconds int32  `json:"session_seconds,omitempty" jsonschema:"How long a visitor stays signed in, 300 to 604800; unchanged when left out"`
	// A list left out is unchanged; an empty one is cleared.
	PublicPaths    []string `json:"public_paths,omitempty" jsonschema:"Path prefixes anyone can visit without signing in, such as /health. Replaces the list."`
	AllowPreflight *bool    `json:"allow_preflight,omitempty" jsonschema:"Let browsers' CORS preflight requests through without signing in"`

	AllowedRoles []string `json:"allowed_roles,omitempty" jsonschema:"members mode: the workspace roles that may visit, such as owner and developer. An empty list lets every member in."`

	IssuerURL           string            `json:"issuer_url,omitempty" jsonschema:"oidc mode: the provider's issuer URL, such as https://accounts.google.com"`
	ClientID            string            `json:"client_id,omitempty" jsonschema:"oidc mode: the client ID the provider gave you"`
	ClientSecret        string            `json:"client_secret,omitempty" jsonschema:"oidc mode: the client secret. Needed the first time and when the issuer or client ID changes; otherwise the saved one is kept. It passes through this conversation."`
	Scopes              []string          `json:"scopes,omitempty" jsonschema:"oidc mode: scopes to ask the provider for"`
	AllowedEmails       []string          `json:"allowed_emails,omitempty" jsonschema:"oidc mode: email addresses that may visit"`
	AllowedEmailDomains []string          `json:"allowed_email_domains,omitempty" jsonschema:"oidc mode: email domains whose users may visit, such as example.com"`
	AllowedGroups       []string          `json:"allowed_groups,omitempty" jsonschema:"oidc mode: provider groups that may visit"`
	AllowedSubjects     []string          `json:"allowed_subjects,omitempty" jsonschema:"oidc mode: provider user IDs that may visit"`
	AllowAnyUser        *bool             `json:"allow_any_user,omitempty" jsonschema:"oidc mode: let in anyone the provider signs in. With a public provider such as Google, that is anyone with an account."`
	TokenAudiences      []string          `json:"token_audiences,omitempty" jsonschema:"oidc mode: accept the provider's bearer tokens for these audiences, for API clients"`
	AuthParams          map[string]string `json:"auth_params,omitempty" jsonschema:"oidc mode: extra parameters for the provider's sign-in page. Replaces those saved."`
}

type testSignInArgs struct {
	signInArgs
	IssuerURL string `json:"issuer_url" jsonschema:"The provider's issuer URL, such as https://accounts.google.com"`
}

type signInEventsArgs struct {
	signInArgs
	Outcome string `json:"outcome,omitempty" jsonschema:"Only this outcome: signed_in, refused, provider_error, signed_out, token_accepted or token_refused"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Most events to return. Default 50."`
	Cursor  string `json:"cursor,omitempty" jsonschema:"next_cursor from the previous page"`
}

// signInFor finds the sign-in settings of a static site or of a Docker
// service's HTTP port.
func signInFor(ctx context.Context, api *cloud.Client, a signInArgs) (*cloud.SignInClient, *mcp.CallToolResult) {
	svcs := services(api, a.Workspace, a.Project, a.Env)
	svc, err := svcs.Get(ctx, a.Service)
	if err != nil {
		return nil, apiErr("get service", err)
	}
	if svc.Type == cloud.ServiceTypeStaticSite {
		return svcs.StaticSite(a.Service).SignIn(), nil
	}
	port, err := signInPort(svc, a.Port)
	if err != nil {
		return nil, toolError(err.Error())
	}
	return svcs.SignIn(a.Service, port.Slug), nil
}

// signInPort picks the service's HTTP port, which has to be named when there
// are several: protecting the wrong one leaves the right one open.
func signInPort(svc *cloud.Service, port uint) (*cloud.IngressPort, error) {
	var found []*cloud.IngressPort
	var names []string
	for i, p := range svc.Ingress {
		if !strings.EqualFold(p.Protocol, "HTTP") {
			continue
		}
		names = append(names, strconv.Itoa(int(p.Port)))
		if port == 0 || p.Port == port {
			found = append(found, &svc.Ingress[i])
		}
	}
	switch {
	case len(names) == 0:
		return nil, fmt.Errorf("%s has no public HTTP port; add one with add-service-ingress", svc.Name)
	case len(found) == 0:
		return nil, fmt.Errorf("%s has no public HTTP port %d; it has %s", svc.Name, port, strings.Join(names, ", "))
	case len(found) > 1:
		return nil, fmt.Errorf("%s has several HTTP ports (%s); give port to choose one", svc.Name, strings.Join(names, ", "))
	}
	return found[0], nil
}

// signInInput applies what was given to the saved settings, because the API
// replaces them whole. Settings that belong to the other mode are dropped.
func signInInput(current *cloud.SignIn, a setSignInArgs) (cloud.UpdateSignInInput, error) {
	var in cloud.UpdateSignInInput
	mode := cloud.SignInMode(a.Mode)
	if mode != cloud.SignInModeMembers && mode != cloud.SignInModeOIDC {
		return in, fmt.Errorf("mode must be members or oidc")
	}
	saved := current.SignInSettings
	if current.Enabled && saved.Mode == "" {
		saved.Mode = cloud.SignInModeOIDC
	}
	sameMode := current.Enabled && saved.Mode == mode
	if sameMode {
		in.SignInSettings = saved
	} else if current.Enabled {
		in.PublicPaths, in.AllowPreflight, in.SessionSeconds = saved.PublicPaths, saved.AllowPreflight, saved.SessionSeconds
	}
	in.Mode = mode

	setList := func(to *[]string, from []string) {
		if from != nil {
			*to = from
		}
	}
	setList(&in.PublicPaths, a.PublicPaths)
	if a.AllowPreflight != nil {
		in.AllowPreflight = *a.AllowPreflight
	}
	if a.SessionSeconds != 0 {
		in.SessionSeconds = a.SessionSeconds
	}

	oidc := a.IssuerURL != "" || a.ClientID != "" || a.ClientSecret != "" || a.AllowAnyUser != nil || a.Scopes != nil || a.AllowedEmails != nil ||
		a.AllowedEmailDomains != nil || a.AllowedGroups != nil || a.AllowedSubjects != nil || a.TokenAudiences != nil || a.AuthParams != nil
	if mode == cloud.SignInModeMembers {
		if oidc {
			return in, fmt.Errorf("the provider settings and allowed_emails, allowed_groups and the like are for oidc mode; members mode takes allowed_roles")
		}
		setList(&in.AllowedRoles, a.AllowedRoles)
		return in, nil
	}
	if a.AllowedRoles != nil {
		return in, fmt.Errorf("allowed_roles is for members mode")
	}
	setList(&in.Scopes, a.Scopes)
	setList(&in.AllowedEmails, a.AllowedEmails)
	setList(&in.AllowedEmailDomains, a.AllowedEmailDomains)
	setList(&in.AllowedGroups, a.AllowedGroups)
	setList(&in.AllowedSubjects, a.AllowedSubjects)
	setList(&in.TokenAudiences, a.TokenAudiences)
	if a.AllowAnyUser != nil {
		in.AllowAnyUser = *a.AllowAnyUser
	}
	if a.AuthParams != nil {
		in.AuthParams = a.AuthParams
	}
	if a.IssuerURL != "" {
		in.IssuerURL = a.IssuerURL
	}
	if a.ClientID != "" {
		in.ClientID = a.ClientID
	}
	in.ClientSecret = a.ClientSecret
	if in.IssuerURL == "" || in.ClientID == "" {
		return in, fmt.Errorf("oidc mode needs issuer_url and client_id")
	}
	if !in.AllowAnyUser && len(in.AllowedEmails)+len(in.AllowedEmailDomains)+len(in.AllowedGroups)+len(in.AllowedSubjects) == 0 {
		return in, fmt.Errorf("say who may visit: allowed_emails, allowed_email_domains, allowed_groups, allowed_subjects or allow_any_user")
	}
	if in.ClientSecret == "" && !(sameMode && in.IssuerURL == saved.IssuerURL && in.ClientID == saved.ClientID) {
		return in, fmt.Errorf("client_secret is needed for a new issuer or client ID")
	}
	return in, nil
}

func handleGetServiceSignIn(ctx context.Context, req *mcp.CallToolRequest, args signInArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args)
	if problem != nil {
		return problem, nil, nil
	}
	s, err := client.Get(ctx)
	if err != nil {
		return apiErr("get sign-in", err), nil, nil
	}
	return jsonText(s), nil, nil
}

func handleSetServiceSignIn(ctx context.Context, req *mcp.CallToolRequest, args setSignInArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args.signInArgs)
	if problem != nil {
		return problem, nil, nil
	}
	current, err := client.Get(ctx)
	if err != nil {
		return apiErr("get sign-in", err), nil, nil
	}
	in, err := signInInput(current, args)
	if err != nil {
		return toolError(err.Error()), nil, nil
	}
	s, err := client.Update(ctx, in)
	if err != nil {
		return apiErr("set sign-in", err), nil, nil
	}
	out := map[string]any{"sign_in": s}
	if in.Mode == cloud.SignInModeOIDC && len(s.RedirectURIs) > 0 {
		out["next_step"] = "make sure these callback URLs are registered with the provider: " + strings.Join(s.RedirectURIs, ", ")
	}
	return jsonText(out), nil, nil
}

func handleDisableServiceSignIn(ctx context.Context, req *mcp.CallToolRequest, args signInArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args)
	if problem != nil {
		return problem, nil, nil
	}
	if err := client.Disable(ctx); err != nil {
		return apiErr("turn sign-in off", err), nil, nil
	}
	return text("Sign-in is off: anyone can visit."), nil, nil
}

func handleSignOutServiceVisitors(ctx context.Context, req *mcp.CallToolRequest, args signInArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args)
	if problem != nil {
		return problem, nil, nil
	}
	if err := client.SignOutAll(ctx); err != nil {
		return apiErr("sign visitors out", err), nil, nil
	}
	return text("Everyone is signed out and has to sign in again."), nil, nil
}

func handleTestSignInProvider(ctx context.Context, req *mcp.CallToolRequest, args testSignInArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args.signInArgs)
	if problem != nil {
		return problem, nil, nil
	}
	if err := client.TestConnection(ctx, args.IssuerURL); err != nil {
		return apiErr("test sign-in provider", err), nil, nil
	}
	return text("The provider can be reached and can be used for sign-in. The client ID and secret weren't tested."), nil, nil
}

func handleListSignInEvents(ctx context.Context, req *mcp.CallToolRequest, args signInEventsArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	client, problem := signInFor(ctx, api, args.signInArgs)
	if problem != nil {
		return problem, nil, nil
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 50
	}
	page, err := client.Events(ctx, cloud.SignInEventQuery{Outcome: args.Outcome, Limit: limit, Cursor: args.Cursor})
	if err != nil {
		return apiErr("list sign-in events", err), nil, nil
	}
	return jsonText(page), nil, nil
}

// RegisterSignInTools adds the visitor sign-in tools.
func RegisterSignInTools(s *mcp.Server) {
	const signedIn = " Needs an owner or developer who is signed in; a project token can't change sign-in."
	addTool(s, &mcp.Tool{
		Name: "get-service-sign-in",
		Description: "Get who can visit a Docker service's public HTTP port or a static site: anyone, when enabled is false, " +
			"or only visitors who sign in. protection_status is pending until the setting is in force.",
	}, handleGetServiceSignIn)
	addTool(s, &mcp.Tool{
		Name: "set-service-sign-in",
		Description: "Require visitors to sign in before they reach a Docker service's public HTTP port or a static site, or " +
			"change who may. Settings left out keep their values. Visitors who aren't allowed are turned away, and " +
			"changing mode signs everyone out." + signedIn,
	}, handleSetServiceSignIn)
	addTool(s, &mcp.Tool{
		Name: "disable-service-sign-in",
		Description: "Stop requiring sign-in, which makes the service or site open to anyone on the internet. Confirm with " +
			"the user first." + signedIn,
	}, handleDisableServiceSignIn)
	addTool(s, &mcp.Tool{
		Name:        "sign-out-service-visitors",
		Description: "Sign every visitor out of a service or static site that requires sign-in, so they have to sign in again." + signedIn,
	}, handleSignOutServiceVisitors)
	addTool(s, &mcp.Tool{
		Name:        "test-sign-in-provider",
		Description: "Check that an OpenID Connect provider can be reached and used for sign-in, before set-service-sign-in. Saves nothing." + signedIn,
	}, handleTestSignInProvider)
	addTool(s, &mcp.Tool{
		Name:        "list-sign-in-events",
		Description: "List recent sign-ins, refusals and provider errors for a service or static site that requires sign-in, newest first.",
	}, handleListSignInEvents)
}
