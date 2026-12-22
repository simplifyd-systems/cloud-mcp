package tools

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

const (
	fWS, fProj, fEnv = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333"
	fSvc             = "44444444-4444-4444-8444-444444444444"
	fEnvPath         = "/v1/workspaces/" + fWS + "/projects/" + fProj + "/envs/" + fEnv
	fSvcPath         = fEnvPath + "/svcs/" + fSvc
	fZones           = "/v1/workspaces/" + fWS + "/dns/zones"
	fGitHub          = fEnvPath + "/github-deployments"
)

// featureAPI answers requests from replies, keyed by "METHOD path", and calls
// tools the way a client does: by name, through the server, so that argument
// schemas and name resolution are tested too.
type featureAPI struct {
	t       *testing.T
	replies map[string]string
	writes  []string
	session *mcp.ClientSession
}

func newFeatureAPI(t *testing.T, replies map[string]string) *featureAPI {
	a := &featureAPI{t: t, replies: replies}
	replies["GET "+fEnvPath+"/svcs"] = `[{"slug":"` + fSvc + `","name":"web"}]`
	withFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			a.writes = append(a.writes, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		}
		reply, ok := a.replies[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			reply = fmt.Sprintf(`{"message":"no reply for %s %s"}`, r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, reply)
	})
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	RegisterAll(server, true)
	serverEnd, clientEnd := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), serverEnd, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	a.session = session
	return a
}

// call runs a tool against the service "web", named rather than by slug.
func (a *featureAPI) call(tool string, args map[string]any) (string, bool) {
	a.t.Helper()
	a.writes = nil
	full := map[string]any{"workspace": fWS}
	if !strings.Contains(tool, "dns") && !strings.Contains(tool, "workspace") && tool != "update-notification-settings" {
		full["project"], full["env"] = fProj, fEnv
		if !strings.Contains(tool, "github") && tool != "deploy-laravel-app" && tool != "create-service" {
			full["service"] = "web"
		}
	}
	for k, v := range args {
		full[k] = v
	}
	res, err := a.session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: full})
	if err != nil {
		a.t.Fatalf("%s: %v", tool, err)
	}
	return resultText(a.t, res), res.IsError
}

// sends checks the last write a tool makes.
func (a *featureAPI) sends(tool string, args map[string]any, want string) string {
	a.t.Helper()
	out, failed := a.call(tool, args)
	if failed || len(a.writes) == 0 || a.writes[len(a.writes)-1] != want {
		a.t.Errorf("%s %v: failed=%v\n sent %s\n want %s\n%s", tool, args, failed, strings.Join(a.writes, "\n      "), want, out)
	}
	return out
}

// refuses checks that a tool says why it won't act, and changes nothing.
func (a *featureAPI) refuses(tool string, args map[string]any, want string) {
	a.t.Helper()
	out, failed := a.call(tool, args)
	if !failed || !strings.Contains(out, want) || len(a.writes) != 0 {
		a.t.Errorf("%s %v: failed=%v, sent %v\n%s\nwant %q", tool, args, failed, a.writes, out, want)
	}
}

type m = map[string]any

func TestFirewallTools(t *testing.T) {
	const rule = `{"id":"r1","name":"agents","priority":30,"action":"block","enabled":true,"match":{"headers":[{"name":"User-Agent","op":"contains","value":"curl"}]},"rate_limit":{"requests":10,"period_seconds":60}}`
	a := newFeatureAPI(t, map[string]string{
		"GET " + fSvcPath + "/firewall":             `{"enabled":true,"mode":"log","rules":[` + rule + `]}`,
		"PUT " + fSvcPath + "/firewall":             `{"enabled":true}`,
		"POST " + fSvcPath + "/firewall/rules":      rule,
		"PUT " + fSvcPath + "/firewall/rules/r1":    rule,
		"DELETE " + fSvcPath + "/firewall/rules/r1": `{}`,
		"GET " + fSvcPath + "/firewall/events":      `{"summary":[{"action":"block","enforced":false,"requests":3}]}`,
	})
	// A header's value has to be readable, or a rule can't be sent back whole.
	if out, failed := a.call("get-service-firewall", nil); failed || !strings.Contains(out, `"value": "curl"`) {
		t.Errorf("get: %s", out)
	}
	a.sends("update-service-firewall", m{"enabled": true}, `PUT `+fSvcPath+`/firewall {"enabled":true}`)
	a.sends("update-service-firewall", m{"managed_mode": "block", "exclusions": []any{}}, `PUT `+fSvcPath+`/firewall {"managed_rules":{"mode":"block","exclusions":[]}}`)
	a.refuses("update-service-firewall", nil, "nothing to change")
	a.sends("add-firewall-rule", m{"name": "abroad", "action": "block", "match": m{"countries": []string{"US"}, "asns": []int{29465}}},
		`POST `+fSvcPath+`/firewall/rules {"name":"abroad","action":"block","match":{"countries":["US"],"asns":[29465]}}`)
	a.sends("update-firewall-rule", m{"rule": "r1", "action": "log"},
		`PUT `+fSvcPath+`/firewall/rules/r1 {"name":"agents","priority":30,"action":"log","enabled":true,"match":{"headers":[{"name":"User-Agent","op":"contains","value":"curl"}]},"rate_limit":{"requests":10,"period_seconds":60}}`)
	a.sends("update-firewall-rule", m{"rule": "r1", "match": m{}, "remove_rate_limit": true},
		`PUT `+fSvcPath+`/firewall/rules/r1 {"name":"agents","priority":30,"action":"block","enabled":true,"match":{}}`)
	a.refuses("update-firewall-rule", m{"rule": "r9", "action": "log"}, "no rule with id")
	a.sends("delete-firewall-rule", m{"rule": "r1"}, `DELETE `+fSvcPath+`/firewall/rules/r1`)
	if out, failed := a.call("list-firewall-events", nil); failed || !strings.Contains(out, `"requests": 3`) {
		t.Errorf("events: %s", out)
	}
}

func TestSignInTools(t *testing.T) {
	const p1 = fSvcPath + "/ingress/p1/sign-in"
	a := newFeatureAPI(t, map[string]string{
		"GET " + fSvcPath: `{"slug":"` + fSvc + `","name":"web","type":"docker","ingress_ports":[{"slug":"t","protocol":"TCP","port":22},{"slug":"p1","protocol":"HTTP","port":80}]}`,
		"GET " + p1:       `{"enabled":true,"mode":"oidc","issuer_url":"https://id.example.com","client_id":"c","allowed_emails":["a@example.com"],"public_paths":["/health"]}`,
		"PUT " + p1:       `{"enabled":true,"redirect_uris":["https://web.example.com/cb"]}`,
		"DELETE " + p1:    ``,
	})
	// What was saved is sent again, and the saved secret still fits.
	out := a.sends("set-service-sign-in", m{"mode": "oidc", "allowed_email_domains": []string{"example.com"}},
		`PUT `+p1+` {"mode":"oidc","issuer_url":"https://id.example.com","client_id":"c","allowed_emails":["a@example.com"],"allowed_email_domains":["example.com"],"public_paths":["/health"]}`)
	if !strings.Contains(out, "https://web.example.com/cb") {
		t.Errorf("no callback URL: %s", out)
	}
	a.sends("set-service-sign-in", m{"mode": "members", "allowed_roles": []string{"owner"}, "public_paths": []string{}}, `PUT `+p1+` {"mode":"members","allowed_roles":["owner"]}`)
	a.refuses("set-service-sign-in", m{"mode": "members", "allowed_emails": []string{"a@example.com"}}, "for oidc mode")
	a.refuses("set-service-sign-in", m{"mode": "oidc", "allowed_emails": []string{}}, "who may visit")
	a.refuses("set-service-sign-in", m{"mode": "oidc", "client_id": "new"}, "client_secret is needed")
	a.refuses("set-service-sign-in", m{"mode": "off"}, "members or oidc")
	a.sends("disable-service-sign-in", nil, "DELETE "+p1)

	a.replies["GET "+fSvcPath] = `{"slug":"` + fSvc + `","name":"web","type":"docker","ingress_ports":[{"slug":"p1","protocol":"HTTP","port":80},{"slug":"p2","protocol":"HTTP","port":81}]}`
	a.refuses("disable-service-sign-in", nil, "80, 81")
	a.sends("disable-service-sign-in", m{"port": 80}, "DELETE "+p1)
}

func TestGitHubTools(t *testing.T) {
	site := fGitHub + "/static-sites/" + fSvc
	a := newFeatureAPI(t, map[string]string{
		"GET " + fGitHub + "/repositories":  `{"connected":true,"installation_url":"https://i","repositories":[{"id":1,"installation":2,"full_name":"acme/shop","default_branch":"main"}]}`,
		"POST " + fGitHub + "/connect":      `{"id":"c1","authorize_url":"https://github.com/approve"}`,
		"POST " + fGitHub + "/detect":       `{"framework":"vite","install_command":"npm ci","build_command":"npm run build","output_directory":"dist","spa_fallback":true}`,
		"POST " + fGitHub + "/import":       `{"id":"b1"}`,
		"POST " + site + "/source":          `{"id":"b2"}`,
		"GET " + site + "/source":           `{"source":null}`,
		"GET " + site + "/builds":           `[{"id":"b2","status":"failed"}]`,
		"POST " + site + "/builds/b2/retry": ``,
		"GET " + fGitHub + "/b1/logs":       `{"logs":"` + strings.Repeat("x", buildLogLimit) + `the end"}`,
		"GET " + fGitHub + "/build-pricing": `{"rate_centi_kobo_per_second":500}`,
	})
	a.sends("deploy-laravel-app", m{"repository": "https://github.com/Acme/shop", "name": "shop", "worker": true},
		`POST `+fGitHub+`/import {"repository_id":1,"installation":2,"branch":"main","name":"shop","php_version":"8.4","database":"postgres","worker":true,"scheduler":false,"migrations":true,"redis":false,"bucket":false,"email":false}`)
	a.refuses("deploy-laravel-app", m{"repository": "acme/shop", "name": "shop", "database": "mysql"}, "mysql_database")
	a.refuses("deploy-laravel-app", m{"repository": "acme/other", "name": "shop"}, "https://i")
	a.sends("connect-static-site-repository", m{"service": "web", "repository": "acme/shop", "build_command": ""},
		`POST `+site+`/source {"repository_id":1,"installation":2,"branch":"main","install_command":"npm ci","output_directory":"dist","preview_branches":false,"spa_fallback":true}`)
	a.sends("connect-static-site-repository", m{"service": "web", "repository": "acme/shop", "install_command": "", "build_command": "make", "output_directory": "out", "variables": m{}},
		`POST `+site+`/source {"repository_id":1,"installation":2,"branch":"main","build_command":"make","output_directory":"out","preview_branches":false,"variables":{}}`)
	a.sends("retry-github-build", m{"service": "web", "build": "b2"}, "POST "+site+"/builds/b2/retry")
	for tool, want := range map[string]string{
		"connect-github": "https://github.com/approve", "list-github-repositories": "acme/shop", "get-github-build-price": "₦3 a minute",
	} {
		if out, failed := a.call(tool, nil); failed || !strings.Contains(out, want) {
			t.Errorf("%s: %s", tool, out)
		}
	}
	if out, _ := a.call("get-github-build-logs", m{"build": "b1"}); !strings.HasSuffix(out, "the end") || !strings.HasPrefix(out, "(the last") {
		t.Errorf("long log: %.60s", out)
	}
	if out, _ := a.call("get-static-site-repository", nil); !strings.Contains(out, "isn't built") {
		t.Errorf("no source: %s", out)
	}
	if out, _ := a.call("list-github-builds", m{"service": "web"}); !strings.Contains(out, "failed") {
		t.Errorf("builds: %s", out)
	}
	a.replies["GET "+fGitHub+"/repositories"] = `{"connected":false}`
	a.refuses("deploy-laravel-app", m{"repository": "acme/shop", "name": "shop"}, "connect-github")
}

func TestDNSPolicyTools(t *testing.T) {
	const policy = `{"slug":"y1","name":"app","ttl":60,"pools":[{"name":"a","targets":[{"address":"203.0.113.1"}]}]}`
	a := newFeatureAPI(t, map[string]string{
		"GET " + fZones:                        `{"zones":[{"slug":"z1","name":"acme.com","status":"active","delegation":{"state":"elsewhere","nameservers":["ns.old.com"]}}]}`,
		"GET " + fZones + "/z1/policies":       `{"policies":[` + policy + `]}`,
		"POST " + fZones + "/z1/policies":      `{"policy":` + policy + `}`,
		"PUT " + fZones + "/z1/policies/y1":    `{"policy":` + policy + `}`,
		"DELETE " + fZones + "/z1/policies/y1": ``,
		"POST " + fZones + "/z1/import":        `{"import":{"dry_run":true,"added":[{"name":"@","type":"MX","value":"mx.acme.com","priority":10}],"skipped":[{"name":"x","type":"NS","value":"ns.x","note":"kept by the platform"}]}}`,
	})
	pools := []any{m{"name": "a", "targets": []any{m{"address": "203.0.113.1", "weight": 2}}}}
	const body = `"pools":[{"name":"a","targets":[{"address":"203.0.113.1","weight":2}]}],"rules":[{"networks":["mtn-ng"],"pool":"a"}]}`
	rules := []any{m{"networks": []string{"mtn-ng"}, "pool": "a"}}
	a.sends("set-dns-policy", m{"zone": "acme.com", "name": "APP.acme.com", "pools": pools, "rules": rules}, `PUT `+fZones+`/z1/policies/y1 {"name":"app",`+body)
	a.sends("set-dns-policy", m{"zone": "acme.com", "name": "acme.com", "pools": pools, "rules": rules}, `POST `+fZones+`/z1/policies {"name":"@",`+body)
	a.sends("delete-dns-policy", m{"zone": "acme.com", "name": "app"}, `DELETE `+fZones+`/z1/policies/y1`)
	a.refuses("delete-dns-policy", m{"zone": "acme.com", "name": "www"}, "no traffic policy")
	out := a.sends("import-dns-zone-file", m{"zone": "acme.com", "zone_file": "@ MX 10 mx", "dry_run": true}, `POST `+fZones+`/z1/import {"zone_file":"@ MX 10 mx","dry_run":true}`)
	for _, want := range []string{"Nothing was changed", "@ MX 10 mx.acme.com", "x NS ns.x (kept by the platform)"} {
		if !strings.Contains(out, want) {
			t.Errorf("import doesn't say %q:\n%s", want, out)
		}
	}
	if out, _ := a.call("list-dns-zones", nil); !strings.Contains(out, "ns.old.com") {
		t.Errorf("an active zone delegated elsewhere isn't flagged: %s", out)
	}
}

func TestServiceSettingTools(t *testing.T) {
	a := newFeatureAPI(t, map[string]string{
		"GET " + fSvcPath:                               `{"slug":"` + fSvc + `","type":"static_site"}`,
		"PATCH " + fSvcPath:                             `{"gpus":1}`,
		"POST " + fEnvPath + "/svcs":                    `{"slug":"n"}`,
		"PUT " + fSvcPath + "/site/performance":         `{"http2_enabled":true}`,
		"POST " + fSvcPath + "/deployments":             `{"slug":"d1"}`,
		"PATCH " + fSvcPath + "/site/domains/www.a.com": `{}`,
		"PUT " + fSvcPath + "/domains/zerodata":         `{}`,
		"PUT " + fSvcPath + "/zerodata":                 `{}`,
		"POST " + fSvcPath + "/calls/key/rotate":        `{"api_key":"k","api_secret":"hidden"}`,
	})
	a.sends("update-service", m{"action": "gpus", "gpus": 0}, `PATCH `+fSvcPath+` {"action":"gpus","gpus":0}`)
	if out, _ := a.call("update-service", m{"action": "gpus"}); !strings.Contains(out, "gpus is required") || len(a.writes) != 0 {
		t.Errorf("gpus left out: %s %v", out, a.writes)
	}
	a.sends("create-service", m{"name": "rtc", "type": "calls"}, `POST `+fEnvPath+`/svcs {"name":"rtc","type":"calls","calls_svc":{"name":"rtc"}}`)
	a.sends("set-static-site-domain-redirect", m{"domain": "WWW.a.com", "redirect_to": "a.com"}, `PATCH `+fSvcPath+`/site/domains/www.a.com {"redirect_to":"a.com"}`)
	a.sends("set-static-site-domain-redirect", m{"domain": "www.a.com", "redirect_to": ""}, `PATCH `+fSvcPath+`/site/domains/www.a.com {"redirect_to":""}`)
	a.sends("set-service-zerodata", m{"enabled": true, "domain": "a.com"}, `PUT `+fSvcPath+`/domains/zerodata {"domain":"a.com","enabled":true}`)
	if out := a.sends("rotate-calls-key", nil, `POST `+fSvcPath+`/calls/key/rotate`); strings.Contains(out, "hidden") {
		t.Errorf("the secret was returned: %s", out)
	}
	if _, failed := a.call("set-service-delivery", m{"http2": true}); failed || len(a.writes) != 2 ||
		a.writes[0] != `PUT `+fSvcPath+`/site/performance {"http2_enabled":true}` || !strings.HasPrefix(a.writes[1], "POST "+fSvcPath+"/deployments") {
		t.Errorf("delivery: %v", a.writes)
	}
}

func TestWorkspaceSettingTools(t *testing.T) {
	const ws = "/v1/workspaces/" + fWS
	a := newFeatureAPI(t, map[string]string{
		"GET " + ws + "/balance":                        `{"balance":12345678900,"currency":"NGN"}`,
		"GET " + ws + "/notifications":                  `{"email_enabled":true,"townsquare_enabled":true,"default_level":"all"}`,
		"PUT " + ws + "/notifications":                  ``,
		"PUT " + ws + "/notifications/services/" + fSvc: ``,
		"POST " + ws + "/tokens":                        `{"token":{"name":"ci","key":"sk_ws_x"}}`,
		"GET " + ws + "/tokens":                         `{"tokens":[{"slug":"t1","masked_key":"sk_ws_…x"}]}`,
	})
	if out, _ := a.call("get-workspace-balance", nil); !strings.Contains(out, "NGN 1,234,567.89") {
		t.Errorf("balance: %s", out)
	}
	a.sends("update-notification-settings", m{"level": "failures"}, `PUT `+ws+`/notifications {"email_enabled":true,"townsquare_enabled":true,"default_level":"failures"}`)
	a.refuses("update-notification-settings", nil, "nothing to change")
	a.sends("set-service-notifications", m{"level": "default"}, `PUT `+ws+`/notifications/services/`+fSvc+` {"level":""}`)
	if out := a.sends("create-workspace-token", m{"name": "ci", "scopes": []string{"dns"}}, `POST `+ws+`/tokens {"name":"ci","scopes":["dns"]}`); !strings.Contains(out, "sk_ws_x") {
		t.Errorf("the new token wasn't shown: %s", out)
	}
	a.refuses("create-workspace-token", m{"name": "ci", "scopes": []string{}}, "scopes is required")
	if out, _ := a.call("list-workspace-tokens", nil); !strings.Contains(out, "t1") {
		t.Errorf("tokens: %s", out)
	}
}

func TestMoveStep(t *testing.T) {
	v := &cloud.DomainVerification{Edge: &cloud.DomainEdge{Name: "x.edge.example"}}
	v.ACME = &cloud.DomainACMEDelegation{RecordType: "CNAME", RecordName: "_acme-challenge.a.com", RecordValue: "v.example"}
	check := func(when, want string, pointHere bool) {
		t.Helper()
		if s := moveStep("a.com", v); !strings.Contains(s, want) || strings.Contains(s, "x.edge.example") != pointHere {
			t.Errorf("%s: %s", when, s)
		}
	}
	// Telling someone to point the domain here too early takes their site down.
	check("first step", "_acme-challenge.a.com", false)
	v.ACME.Delegated, v.ACME.HTTPS = true, cloud.DomainHTTPSIssuing
	check("issuing", "being issued", false)
	v.ACME.TXT = &cloud.DomainCertificateTXT{RecordType: "TXT", RecordName: "n"}
	check("TXT preparing", "being prepared", false)
	v.ACME.TXT.RecordValue = "abc"
	check("TXT", "the value abc", false)
	v.ACME.HTTPS = cloud.DomainHTTPSReadyToSwitch
	check("ready", "can move now", true)
	v.ACME.HTTPS = cloud.DomainHTTPSLive
	check("live", "nothing to do", false)
}
