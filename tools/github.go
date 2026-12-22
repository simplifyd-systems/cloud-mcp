package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// Deploying from GitHub: Laravel apps, and static sites built from a
// repository. It acts for a signed-in user through the GitHub connection they
// approved, so a project token can't use it.

type repositoryArgs struct {
	listServicesArgs
	Repository string `json:"repository" jsonschema:"The repository as owner/name, from list-github-repositories"`
	Branch     string `json:"branch,omitempty" jsonschema:"Branch to build. Default: the repository's default branch."`
	Directory  string `json:"directory,omitempty" jsonschema:"Directory of the repository to build. Default: its root."`
}

type deployLaravelArgs struct {
	repositoryArgs
	Name          string `json:"name" jsonschema:"Name for the app's services"`
	PHPVersion    string `json:"php_version,omitempty" jsonschema:"8.3, 8.4 or 8.5. Default 8.4."`
	Database      string `json:"database,omitempty" jsonschema:"Database to create: postgres or mysql. Default postgres."`
	MySQLDatabase string `json:"mysql_database,omitempty" jsonschema:"Name of the database; required for mysql"`
	HealthPath    string `json:"health_path,omitempty" jsonschema:"Path that must answer before a new version takes traffic"`
	Migrations    *bool  `json:"migrations,omitempty" jsonschema:"Run database migrations on each deploy. Default true."`
	Worker        bool   `json:"worker,omitempty" jsonschema:"Add a service that runs queued jobs"`
	Scheduler     bool   `json:"scheduler,omitempty" jsonschema:"Add a service that runs scheduled tasks"`
	Redis         bool   `json:"redis,omitempty" jsonschema:"Add Redis and connect the app to it"`
	Bucket        bool   `json:"bucket,omitempty" jsonschema:"Add a bucket for uploads and connect the app to it"`
	Email         bool   `json:"email,omitempty" jsonschema:"Add email sending and connect the app to it"`
}

type connectSiteRepositoryArgs struct {
	repositoryArgs
	Service         string             `json:"service" jsonschema:"Static site service slug or name. Create one first with create-service."`
	InstallCommand  *string            `json:"install_command,omitempty" jsonschema:"Installs dependencies. Left out, the detected one; empty, none."`
	BuildCommand    *string            `json:"build_command,omitempty" jsonschema:"Builds the site. Left out, the detected one; empty, none."`
	OutputDirectory string             `json:"output_directory,omitempty" jsonschema:"Where the build leaves the site, such as dist. Left out, the detected one."`
	NodeVersion     string             `json:"node_version,omitempty" jsonschema:"22 or 24. Default 22."`
	PreviewBranches bool               `json:"preview_branches,omitempty" jsonschema:"Also build every other branch, as a preview"`
	SPAFallback     *bool              `json:"spa_fallback,omitempty" jsonschema:"Serve the site's index for paths with no file, for a single-page app"`
	Variables       *map[string]string `json:"variables,omitempty" jsonschema:"Build variables. Replaces every saved one; left out, they are kept. A site's built files are public, so don't put secrets here."`
}

type githubBuildsArgs struct {
	listServicesArgs
	Service string `json:"service,omitempty" jsonschema:"A static site, by slug or name, for its builds. Left out, the environment's Laravel builds."`
}

type githubBuildArgs struct {
	githubBuildsArgs
	Build string `json:"build" jsonschema:"The build's id, from list-github-builds"`
}

func githubFor(api *cloud.Client, a listServicesArgs) *cloud.GitHubClient {
	return api.Workspace(a.Workspace).Project(a.Project).Env(a.Env).GitHub()
}

// selectRepository finds the repository named owner/name among those the
// user's connection can see.
func selectRepository(ctx context.Context, gh *cloud.GitHubClient, a repositoryArgs) (cloud.GitHubSelection, *mcp.CallToolResult) {
	var none cloud.GitHubSelection
	list, err := gh.Repositories(ctx)
	if err != nil {
		return none, apiErr("list GitHub repositories", err)
	}
	if !list.Connected {
		return none, toolError("GitHub isn't connected; call connect-github first")
	}
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(a.Repository), "https://github.com/"), ".git")
	for _, r := range list.Repositories {
		if strings.EqualFold(r.FullName, name) {
			branch := a.Branch
			if branch == "" {
				branch = r.DefaultBranch
			}
			return r.Select(branch, a.Directory), nil
		}
	}
	return none, errResult("no repository %q among those that can be deployed; the user can give Simplifyd Cloud access to it at %s", name, list.InstallationURL)
}

func handleConnectGitHub(ctx context.Context, req *mcp.CallToolRequest, args listServicesArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	c, err := githubFor(api, args).Connect(ctx)
	if err != nil {
		return apiErr("connect GitHub", err), nil, nil
	}
	return jsonText(map[string]any{
		"authorize_url": c.AuthorizeURL, "installation_url": c.InstallationURL,
		"next_step": "ask the user to open authorize_url and approve the connection within 20 minutes, and to choose at " +
			"installation_url which repositories Simplifyd Cloud can read. Then call list-github-repositories",
	}), nil, nil
}

func handleListGitHubRepositories(ctx context.Context, req *mcp.CallToolRequest, args listServicesArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	list, err := githubFor(api, args).Repositories(ctx)
	if err != nil {
		return apiErr("list GitHub repositories", err), nil, nil
	}
	if !list.Connected {
		return text("GitHub isn't connected. Call connect-github to start."), nil, nil
	}
	repos := make([]map[string]any, len(list.Repositories))
	for i, repo := range list.Repositories {
		repos[i] = map[string]any{"repository": repo.FullName, "default_branch": repo.DefaultBranch, "private": repo.Private}
	}
	return jsonText(map[string]any{"repositories": repos, "installation_url": list.InstallationURL}), nil, nil
}

func handleDetectGitHubRepository(ctx context.Context, req *mcp.CallToolRequest, args repositoryArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	sel, problem := selectRepository(ctx, gh, args)
	if problem != nil {
		return problem, nil, nil
	}
	d, err := gh.Detect(ctx, sel)
	if err != nil {
		return apiErr("detect GitHub repository", err), nil, nil
	}
	return jsonText(d), nil, nil
}

func buildStarted(id string) *mcp.CallToolResult {
	return jsonText(map[string]any{
		"build":     id,
		"next_step": "the build takes a few minutes; follow it with list-github-builds, and read its log with get-github-build-logs",
	})
}

func handleDeployLaravelApp(ctx context.Context, req *mcp.CallToolRequest, args deployLaravelArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	in := cloud.DeployLaravelInput{
		Name: args.Name, PHPVersion: args.PHPVersion, Database: cloud.ServiceType(args.Database), MySQLDatabase: args.MySQLDatabase,
		HealthPath: args.HealthPath, Migrations: args.Migrations == nil || *args.Migrations, Worker: args.Worker, Scheduler: args.Scheduler,
		Redis: args.Redis, Bucket: args.Bucket, Email: args.Email,
	}
	if in.PHPVersion == "" {
		in.PHPVersion = "8.4"
	}
	switch in.Database {
	case "":
		in.Database = cloud.ServiceTypePostgres
	case cloud.ServiceTypePostgres, cloud.ServiceTypeMySQL:
	default:
		return toolError("database must be postgres or mysql"), nil, nil
	}
	if (in.Database == cloud.ServiceTypeMySQL) != (in.MySQLDatabase != "") {
		return toolError("mysql_database goes with database mysql, which needs it"), nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	sel, problem := selectRepository(ctx, gh, args.repositoryArgs)
	if problem != nil {
		return problem, nil, nil
	}
	in.GitHubSelection = sel
	id, err := gh.DeployLaravel(ctx, in)
	if err != nil {
		return apiErr("deploy Laravel app", err), nil, nil
	}
	return buildStarted(id), nil, nil
}

func handleConnectSiteRepository(ctx context.Context, req *mcp.CallToolRequest, args connectSiteRepositoryArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	sel, problem := selectRepository(ctx, gh, args.repositoryArgs)
	if problem != nil {
		return problem, nil, nil
	}
	in := cloud.ConnectStaticSiteSourceInput{
		GitHubSelection: sel, OutputDirectory: args.OutputDirectory, NodeVersion: args.NodeVersion,
		PreviewBranches: args.PreviewBranches, SPAFallback: args.SPAFallback, Variables: args.Variables,
	}
	if args.InstallCommand == nil || args.BuildCommand == nil || args.OutputDirectory == "" {
		d, err := gh.Detect(ctx, sel)
		if err != nil {
			return apiErr("detect GitHub repository", err), nil, nil
		}
		in.InstallCommand, in.BuildCommand = d.InstallCommand, d.BuildCommand
		if in.OutputDirectory == "" {
			in.OutputDirectory = d.OutputDirectory
		}
		if in.SPAFallback == nil && d.SPAFallback {
			in.SPAFallback = &d.SPAFallback
		}
	}
	if args.InstallCommand != nil {
		in.InstallCommand = *args.InstallCommand
	}
	if args.BuildCommand != nil {
		in.BuildCommand = *args.BuildCommand
	}
	if in.OutputDirectory == "" {
		return toolError("couldn't tell where the build leaves the site; give output_directory, such as dist"), nil, nil
	}
	id, err := gh.ConnectStaticSiteSource(ctx, args.Service, in)
	if err != nil {
		return apiErr("connect static site repository", err), nil, nil
	}
	return buildStarted(id), nil, nil
}

func handleGetSiteRepository(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	src, err := githubFor(api, listServicesArgs{args.Workspace, args.Project, args.Env}).StaticSiteSource(ctx, args.Service)
	if err != nil {
		return apiErr("get static site repository", err), nil, nil
	}
	if src == nil || !src.Enabled {
		return text("The site isn't built from a repository."), nil, nil
	}
	return jsonText(src), nil, nil
}

func handleDisconnectSiteRepository(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := githubFor(api, listServicesArgs{args.Workspace, args.Project, args.Env}).DisconnectStaticSiteSource(ctx, args.Service); err != nil {
		return apiErr("disconnect static site repository", err), nil, nil
	}
	return text("The site is no longer built from its repository. It keeps serving what it has."), nil, nil
}

func handleListGitHubBuilds(ctx context.Context, req *mcp.CallToolRequest, args githubBuildsArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	var builds any
	var err error
	if args.Service == "" {
		builds, err = gh.Builds(ctx)
	} else {
		builds, err = gh.StaticSiteBuilds(ctx, args.Service)
	}
	if err != nil {
		return apiErr("list GitHub builds", err), nil, nil
	}
	return jsonText(map[string]any{"builds": builds}), nil, nil
}

// buildLogLimit keeps a long log from filling the conversation. What fails a
// build is at the end, so that is what is kept.
const buildLogLimit = 20_000

func handleGetGitHubBuildLogs(ctx context.Context, req *mcp.CallToolRequest, args githubBuildArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	var logs string
	var err error
	if args.Service == "" {
		logs, err = gh.BuildLogs(ctx, args.Build)
	} else {
		logs, err = gh.StaticSiteBuildLogs(ctx, args.Service, args.Build)
	}
	if err != nil {
		return apiErr("get GitHub build logs", err), nil, nil
	}
	if logs == "" {
		return text("The build has no log yet."), nil, nil
	}
	if len(logs) > buildLogLimit {
		logs = fmt.Sprintf("(the last %d of %d bytes)\n%s", buildLogLimit, len(logs), strings.ToValidUTF8(logs[len(logs)-buildLogLimit:], ""))
	}
	return text(logs), nil, nil
}

func handleRetryGitHubBuild(ctx context.Context, req *mcp.CallToolRequest, args githubBuildArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	gh := githubFor(api, args.listServicesArgs)
	var err error
	if args.Service == "" {
		err = gh.RetryBuild(ctx, args.Build)
	} else {
		err = gh.RetryStaticSiteBuild(ctx, args.Service, args.Build)
	}
	if err != nil {
		return apiErr("retry GitHub build", err), nil, nil
	}
	return buildStarted(args.Build), nil, nil
}

func handleGetGitHubBuildPrice(ctx context.Context, req *mcp.CallToolRequest, args listServicesArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	rate, err := githubFor(api, args).BuildPrice(ctx)
	if err != nil {
		return apiErr("get GitHub build price", err), nil, nil
	}
	return text(fmt.Sprintf("Building costs ₦%g a minute, charged by the second.", float64(rate)*60/10_000)), nil, nil
}

// RegisterGitHubTools adds the tools that deploy from GitHub.
func RegisterGitHubTools(s *mcp.Server) {
	const who = " Needs a signed-in owner or developer; project tokens are refused."
	addTool(s, &mcp.Tool{
		Name:        "connect-github",
		Description: "Start connecting the user's GitHub account. Returns a link the user has to open and approve themselves." + who,
	}, handleConnectGitHub)
	addTool(s, &mcp.Tool{
		Name:        "list-github-repositories",
		Description: "List the GitHub repositories the user can deploy, or say that GitHub isn't connected." + who,
	}, handleListGitHubRepositories)
	addTool(s, &mcp.Tool{
		Name: "detect-github-repository",
		Description: "Look into a GitHub repository to see what it is and how it would be built: a Laravel app, or a static site " +
			"with its suggested commands and output directory. missing lists files a Laravel app must commit first. Can take 45 seconds." + who,
	}, handleDetectGitHubRepository)
	addTool(s, &mcp.Tool{
		Name: "deploy-laravel-app",
		Description: "Build a Laravel app from GitHub and deploy it with a new database and the services chosen; pushes to the " +
			"branch deploy again. Building is charged by the second (see get-github-build-price) and the services as usual, so " +
			"confirm the choices with the user. An APP_KEY is made for the app; to bring an existing one, use the console " +
			"or the CLI, so it doesn't pass through this conversation." + who,
	}, handleDeployLaravelApp)
	addTool(s, &mcp.Tool{
		Name: "connect-static-site-repository",
		Description: "Build a static site from a GitHub repository, now and on every push to the branch, replacing what the site " +
			"serves once the build succeeds. Build settings left out are detected. Connecting again replaces the settings. " +
			"Building is charged by the second." + who,
	}, handleConnectSiteRepository)
	addTool(s, &mcp.Tool{
		Name:        "get-static-site-repository",
		Description: "Get the GitHub repository and build settings a static site is built from, if any. Build variables are listed by name only." + who,
	}, handleGetSiteRepository)
	addTool(s, &mcp.Tool{
		Name:        "disconnect-static-site-repository",
		Description: "Stop building a static site from its GitHub repository. The site keeps serving what it has." + who,
	}, handleDisconnectSiteRepository)
	addTool(s, &mcp.Tool{
		Name: "list-github-builds",
		Description: "List recent builds from GitHub with their status, commit, message and URL: an environment's Laravel builds, " +
			"or one static site's when service is given." + who,
	}, handleListGitHubBuilds)
	addTool(s, &mcp.Tool{
		Name:        "get-github-build-logs",
		Description: "Read the log of a build from GitHub. Give service for a static site's build. A long log is cut to its end." + who,
	}, handleGetGitHubBuildLogs)
	addTool(s, &mcp.Tool{
		Name:        "retry-github-build",
		Description: "Build a failed build from GitHub again, and deploy it if it succeeds. Give service for a static site's build. Building is charged by the second." + who,
	}, handleRetryGitHubBuild)
	addTool(s, &mcp.Tool{
		Name:        "get-github-build-price",
		Description: "Get what building from GitHub costs." + who,
	}, handleGetGitHubBuildPrice)
}
