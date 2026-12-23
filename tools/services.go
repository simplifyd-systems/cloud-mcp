package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	cloud "github.com/simplifyd-systems/cloud-go-sdk"
)

// ---- common args ----

type svcArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Service slug or name"`
}

// services returns a ServicesClient scoped to the given workspace/project/env,
// built from the caller's client for this request.
func services(api *cloud.Client, workspace, project, env string) *cloud.ServicesClient {
	return api.Workspace(workspace).Project(project).Env(env).Services()
}

// ---- list-services ----

type listServicesArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
}

func handleListServices(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args listServicesArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	svcs, err := services(api, args.Workspace, args.Project, args.Env).List(ctx)
	if err != nil {
		return apiErr("list services", err), nil, nil
	}
	return jsonText(svcs), nil, nil
}

// ---- get-service ----

func handleGetService(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	svc, err := services(api, args.Workspace, args.Project, args.Env).Get(ctx, args.Service)
	if err != nil {
		return apiErr("get service", err), nil, nil
	}
	return jsonText(svc), nil, nil
}

// ---- create-postgres-backup ----

func handleCreatePostgresBackup(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	run, err := services(api, args.Workspace, args.Project, args.Env).CreatePostgresBackup(ctx, args.Service)
	if err != nil {
		return apiErr("create postgres backup", err), nil, nil
	}
	return jsonText(run), nil, nil
}

type postgresParametersArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Managed PostgreSQL service slug or name"`
}

func handleGetPostgresParameters(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args postgresParametersArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	parameters, err := services(api, args.Workspace, args.Project, args.Env).GetPostgresParameters(ctx, args.Service)
	if err != nil {
		return apiErr("get PostgreSQL parameters", err), nil, nil
	}
	return jsonText(parameters), nil, nil
}

type updatePostgresParametersArgs struct {
	Workspace  string            `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project    string            `json:"project"    jsonschema:"Project slug or name"`
	Env        string            `json:"env"        jsonschema:"Environment slug or name"`
	Service    string            `json:"service"    jsonschema:"Managed PostgreSQL service slug or name"`
	Parameters map[string]string `json:"parameters" jsonschema:"Complete replacement map of supported PostgreSQL parameter names to string values; use an empty map to restore platform defaults"`
}

func handleUpdatePostgresParameters(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args updatePostgresParametersArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	parameters, err := services(api, args.Workspace, args.Project, args.Env).UpdatePostgresParameters(
		ctx,
		args.Service,
		cloud.UpdatePostgresParametersInput{Parameters: args.Parameters},
	)
	if err != nil {
		return apiErr("update PostgreSQL parameters", err), nil, nil
	}
	return jsonText(parameters), nil, nil
}

// ---- create-service ----

type createServiceArgs struct {
	Workspace          string            `json:"workspace"    jsonschema:"Workspace slug or name"`
	Project            string            `json:"project"      jsonschema:"Project slug or name"`
	Env                string            `json:"env"          jsonschema:"Environment slug or name"`
	Name               string            `json:"name"         jsonschema:"Service display name. A postgres service is always named Postgres, whatever is given here."`
	Type               string            `json:"type"         jsonschema:"Service type: docker, postgres, mysql, redis, http_gateway, s3_bucket, static_site, email, or calls (Realtime Communication: voice and video calls; it takes only a name). For static_site prefer the deploy-static-site tool, which creates and publishes in one call. An email service sends through Why.email; add a domain to it with add-email-domain before anything can be sent."`
	Image              string            `json:"image,omitempty"          jsonschema:"Docker image without tag (required for docker type, e.g. nginx)"`
	Tag                string            `json:"tag,omitempty"            jsonschema:"Docker image tag (e.g. latest)"`
	StorageGB          *uint64           `json:"storage_gb,omitempty"    jsonschema:"Storage in GB (required for postgres, mysql and redis types, 1-1000). For mysql this is per server: each server holds a full copy of the data."`
	Mode               string            `json:"mode,omitempty"           jsonschema:"Postgres: replica or standalone. Redis: standalone, replication, or cluster."`
	RedisReplicas      *int              `json:"redis_replicas,omitempty" jsonschema:"Number of redis replicas (1-10, redis type only)"`
	MySQLInstances     *int              `json:"mysql_instances,omitempty" jsonschema:"Number of MySQL servers (mysql type only). Group Replication needs a majority to accept writes, so use 1, 3, 5, 7 or 9 — an even count costs a server without buying failure tolerance. Defaults to 1, a single server with no high availability."`
	MySQLRouters       *int              `json:"mysql_routers,omitempty"  jsonschema:"Number of MySQL routers (mysql type only, defaults to 1). Clients connect through the router, never to a server directly. Each router is billed as a separate instance, so a 3-server cluster with 1 router bills 4 instances."`
	MySQLVersion       string            `json:"mysql_version,omitempty"  jsonschema:"MySQL server version (mysql type only, e.g. 8.4.3). Defaults to the platform version; upgrades are never applied implicitly."`
	MySQLRestoreBucket string            `json:"mysql_restore_bucket,omitempty" jsonschema:"Slug or name of a Simplifyd bucket service holding a backup to seed the new database from (mysql type only). Must be in the same project and environment. Requires mysql_restore_path."`
	MySQLRestorePath   string            `json:"mysql_restore_path,omitempty"   jsonschema:"Path to ONE backup inside that bucket, e.g. mysql-3f9a1c5e7b2d4f608a1c-scheduled261223020000 (mysql type only). Each scheduled backup is a folder at the top level of the bucket and its name ends with the UTC time it started as YYMMDDHHMMSS. A finished backup has a file named @.done.json in it. If there is no backup at that path the new database does not start. Restoring is only possible when a database is created."`
	PostgresRestoreFromService string    `json:"postgres_restore_from_service,omitempty" jsonschema:"Slug or name of a Postgres service whose backups should seed the new database (postgres type only). The archive location and credentials are read from that service, so only its slug is needed. The source only has to have backups configured — its cluster does not have to be healthy or hold any data, which is what makes this the way to recover a database that was destroyed. Restoring is only possible when a service is created; an existing database cannot be restored into."`
	PostgresRestoreBackupID    string    `json:"postgres_restore_backup_id,omitempty"    jsonschema:"Select one base backup to restore, e.g. 20260905T020000 (postgres type only). Omit this and postgres_restore_target_time to recover to the end of the archived WAL, which is the most recent point available and usually what you want. Requires postgres_restore_from_service."`
	PostgresRestoreTargetTime  string    `json:"postgres_restore_target_time,omitempty"  jsonschema:"Recover to a point in time, RFC3339, e.g. 2026-09-05T18:55:00Z (postgres type only). Cannot be earlier than the archive's first recoverability point. Give this or postgres_restore_backup_id, never both. Requires postgres_restore_from_service."`
	BucketName         string            `json:"bucket_name,omitempty"    jsonschema:"Bucket name (s3_bucket type only)"`
	BucketRegion       string            `json:"bucket_region,omitempty"  jsonschema:"Bucket region (s3_bucket type only)"`
	ReadinessProbe     *serviceProbeArgs `json:"readiness_probe,omitempty" jsonschema:"Optional HTTP readiness probe for a Docker service; enables zero-downtime rolling deploys"`
}

type configureMySQLBackupArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Service slug or name of the MySQL service"`

	Frequency string `json:"frequency" jsonschema:"How often to back up: daily (02:00 UTC), twice_daily (02:00 and 14:00 UTC), weekly (Sunday 02:00 UTC), or an empty string to turn backups off. Turning them off keeps backups already written."`

	BucketService string `json:"bucket_service,omitempty" jsonschema:"Slug or name of a Simplifyd bucket service to back up into. It must be in the same project and environment as the database. Preferred over supplying keys: its credentials are read at each run, so rotating them does not break backups. Give this OR the explicit bucket fields, never both."`

	BucketName      string `json:"bucket_name,omitempty"       jsonschema:"Bucket name for an external S3-compatible destination"`
	EndpointURL     string `json:"endpoint_url,omitempty"      jsonschema:"S3 endpoint URL for an external destination"`
	Region          string `json:"region,omitempty"            jsonschema:"S3 region for an external destination"`
	AccessKeyID     string `json:"access_key_id,omitempty"     jsonschema:"Access key ID for an external destination"`
	SecretAccessKey string `json:"secret_access_key,omitempty" jsonschema:"Secret access key for an external destination"`
}

func handleConfigureMySQLBackup(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args configureMySQLBackupArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}

	usingBucket := args.BucketService != ""
	usingExplicit := args.BucketName != ""
	if args.Frequency != "" && usingBucket && usingExplicit {
		return toolError("give either bucket_service or bucket_name with credentials, not both"), nil, nil
	}
	if args.Frequency != "" && !usingBucket && !usingExplicit {
		return toolError("say where backups go: bucket_service (a bucket service in this environment), or bucket_name with endpoint_url and credentials"), nil, nil
	}

	in := cloud.MySQLBackupInput{
		Frequency:       cloud.MySQLBackupFrequency(args.Frequency),
		BucketSvcSlug:   args.BucketService,
		BucketName:      args.BucketName,
		EndpointURL:     args.EndpointURL,
		Region:          args.Region,
		AccessKeyID:     args.AccessKeyID,
		SecretAccessKey: args.SecretAccessKey,
	}

	svcs := services(api, args.Workspace, args.Project, args.Env)
	if err := svcs.ConfigureMySQLBackup(ctx, args.Service, in); err != nil {
		return apiErr("configure MySQL backup", err), nil, nil
	}

	if args.Frequency == "" {
		return text("Scheduled backups turned off. Backups already written are kept. Deploy the service to apply."), nil, nil
	}
	return text("Backup schedule saved. Deploy the service to apply it."), nil, nil
}

func handleCreateService(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args createServiceArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	in := cloud.CreateServiceInput{
		Name: args.Name,
		Type: cloud.ServiceType(args.Type),
	}
	if args.ReadinessProbe != nil && in.Type != cloud.ServiceTypeDocker {
		return text("readiness_probe is only supported for docker services"), nil, nil
	}
	switch in.Type {
	case cloud.ServiceTypeDocker:
		probe, probeErr := readinessProbeFromArgs(args.ReadinessProbe)
		if probeErr != nil {
			return text(probeErr.Error()), nil, nil
		}
		in.Docker = &cloud.DockerInput{Image: args.Image, Tag: args.Tag, ReadinessProbe: probe}
	case cloud.ServiceTypePostgres:
		pg := &cloud.PostgresInput{Mode: args.Mode}
		if args.StorageGB != nil {
			pg.StorageGB = *args.StorageGB
		}
		if args.PostgresRestoreBackupID != "" && args.PostgresRestoreTargetTime != "" {
			// Two recovery targets describe two different points; the server
			// rejects the pair rather than guessing which was meant.
			return text("give postgres_restore_backup_id or postgres_restore_target_time, not both"), nil, nil
		}
		if args.PostgresRestoreFromService == "" &&
			(args.PostgresRestoreBackupID != "" || args.PostgresRestoreTargetTime != "") {
			return text("a recovery target needs postgres_restore_from_service to say which archive to read"), nil, nil
		}
		if args.PostgresRestoreFromService != "" {
			pg.RestoreFromService = &cloud.PostgresRestoreFromServiceInput{
				SvcSlug:    args.PostgresRestoreFromService,
				BackupID:   args.PostgresRestoreBackupID,
				TargetTime: args.PostgresRestoreTargetTime,
			}
		}
		in.Postgres = pg
	case cloud.ServiceTypeRedis:
		redis := &cloud.RedisInput{Mode: args.Mode}
		if args.StorageGB != nil {
			redis.StorageGB = *args.StorageGB
		}
		if args.RedisReplicas != nil {
			redis.Replicas = *args.RedisReplicas
		}
		in.Redis = redis
	case cloud.ServiceTypeMySQL:
		mysql := &cloud.MySQLInput{Version: args.MySQLVersion}
		if args.StorageGB != nil {
			mysql.StorageGB = *args.StorageGB
		}
		if args.MySQLInstances != nil {
			mysql.Instances = *args.MySQLInstances
		}
		if args.MySQLRouters != nil {
			mysql.RouterInstances = *args.MySQLRouters
		}
		if args.MySQLRestoreBucket != "" || args.MySQLRestorePath != "" {
			// Both halves are required: a bucket with no path does not identify a
			// backup, and a path with no bucket has nowhere to read it from.
			if args.MySQLRestoreBucket == "" || args.MySQLRestorePath == "" {
				return text("restoring needs both mysql_restore_bucket and mysql_restore_path"), nil, nil
			}
			mysql.Restore = &cloud.MySQLRestoreInput{
				BucketSvcSlug: args.MySQLRestoreBucket,
				Path:          args.MySQLRestorePath,
			}
		}
		in.MySQL = mysql
	case cloud.ServiceTypeS3Bucket:
		in.S3Bucket = &cloud.S3BucketInput{Name: args.BucketName, Region: args.BucketRegion}
	case cloud.ServiceTypeStaticSite:
		in.StaticSite = &cloud.StaticSiteInput{Name: args.Name}
	case cloud.ServiceTypeEmail:
		in.Email = &cloud.EmailInput{Name: args.Name}
	case cloud.ServiceTypeCalls:
		in.Calls = &cloud.CallsInput{Name: args.Name}
	}

	svc, err := services(api, args.Workspace, args.Project, args.Env).Create(ctx, in)
	if err != nil {
		return apiErr("create service", err), nil, nil
	}
	return jsonText(svc), nil, nil
}

// ---- update-service ----

type updateServiceArgs struct {
	Workspace        string            `json:"workspace"                jsonschema:"Workspace slug or name"`
	Project          string            `json:"project"                  jsonschema:"Project slug or name"`
	Env              string            `json:"env"                      jsonschema:"Environment slug or name"`
	Service          string            `json:"service"                  jsonschema:"Service slug or name"`
	Action           string            `json:"action"                   jsonschema:"What to update: name, vcpus, gpus, replicas, memory, image, start_command, registry_credentials, clear_registry_credentials, readiness_probe, or delete_readiness_probe"`
	Name             string            `json:"name,omitempty"           jsonschema:"New service name (action: name)"`
	VCPUs            uint              `json:"vcpus,omitempty"          jsonschema:"Number of virtual CPUs (action: vcpus)"`
	GPUs             *uint             `json:"gpus,omitempty"           jsonschema:"action: gpus. GPUs for each replica of a Docker service; 0 removes them. Off until Simplifyd support turns GPUs on for the workspace."`
	Replicas         uint              `json:"replicas,omitempty"       jsonschema:"action: replicas. Docker: number of replicas, 1-8. Postgres: number of instances, 1-3 — a primary plus standbys on separate servers that take over if it fails; more than 1 needs a funded workspace."`
	Memory           uint              `json:"memory,omitempty"         jsonschema:"Memory in MiB (action: memory)"`
	Image            string            `json:"image,omitempty"          jsonschema:"Docker image without tag, e.g. nginx (action: image)"`
	Tag              string            `json:"tag,omitempty"            jsonschema:"Docker image tag, e.g. latest (action: image)"`
	StartCommand     string            `json:"start_command,omitempty"       jsonschema:"Container executable (action: start_command)"`
	StartCommandArgs []string          `json:"start_command_args,omitempty"  jsonschema:"Ordered arguments passed directly to the container executable (action: start_command)"`
	RegistryUsername string            `json:"registry_username,omitempty"   jsonschema:"Registry username for the service's own credentials (action: registry_credentials)"`
	RegistryPassword string            `json:"registry_password,omitempty"   jsonschema:"Registry password or access token for the service's own credentials (action: registry_credentials)"`
	Probe            *serviceProbeArgs `json:"probe,omitempty" jsonschema:"HTTP readiness probe configuration (required for action: readiness_probe)"`
}

type serviceProbeArgs struct {
	Path                string `json:"path"                  jsonschema:"Absolute HTTP path beginning with /"`
	Port                uint   `json:"port"                  jsonschema:"Container port, 1-65535"`
	InitialDelaySeconds int32  `json:"initial_delay_seconds,omitempty" jsonschema:"Seconds before the first probe, default 0"`
	PeriodSeconds       int32  `json:"period_seconds,omitempty"        jsonschema:"Seconds between probes, default 10"`
	TimeoutSeconds      int32  `json:"timeout_seconds,omitempty"       jsonschema:"Probe timeout in seconds, default 1"`
	FailureThreshold    int32  `json:"failure_threshold,omitempty"     jsonschema:"Consecutive failures before unready, default 3"`
	SuccessThreshold    int32  `json:"success_threshold,omitempty"     jsonschema:"Consecutive successes before ready, default 1"`
}

func readinessProbeFromArgs(input *serviceProbeArgs) (*cloud.ServiceProbe, error) {
	if input == nil {
		return nil, nil
	}
	if !strings.HasPrefix(input.Path, "/") {
		return nil, fmt.Errorf("probe.path must be an absolute HTTP path beginning with /")
	}
	if input.Port < 1 || input.Port > 65535 {
		return nil, fmt.Errorf("probe.port must be between 1 and 65535")
	}
	if input.InitialDelaySeconds < 0 || input.PeriodSeconds < 0 ||
		input.TimeoutSeconds < 0 || input.FailureThreshold < 0 ||
		input.SuccessThreshold < 0 {
		return nil, fmt.Errorf("probe timing and threshold values cannot be negative")
	}
	probe := &cloud.ServiceProbe{
		Path:                input.Path,
		Port:                input.Port,
		InitialDelaySeconds: input.InitialDelaySeconds,
		PeriodSeconds:       input.PeriodSeconds,
		TimeoutSeconds:      input.TimeoutSeconds,
		FailureThreshold:    input.FailureThreshold,
		SuccessThreshold:    input.SuccessThreshold,
	}
	if probe.PeriodSeconds == 0 {
		probe.PeriodSeconds = 10
	}
	if probe.TimeoutSeconds == 0 {
		probe.TimeoutSeconds = 1
	}
	if probe.FailureThreshold == 0 {
		probe.FailureThreshold = 3
	}
	if probe.SuccessThreshold == 0 {
		probe.SuccessThreshold = 1
	}
	return probe, nil
}

func handleUpdateService(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args updateServiceArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if args.Action == "gpus" && args.GPUs == nil {
		return text("gpus is required for action gpus; 0 removes them"), nil, nil
	}
	if args.Action == "readiness_probe" {
		if args.Probe == nil {
			return text("probe is required for action readiness_probe"), nil, nil
		}
	}
	svcs := services(api, args.Workspace, args.Project, args.Env)
	switch args.Action {
	case "registry_credentials":
		if args.RegistryUsername == "" || args.RegistryPassword == "" {
			return text("registry_username and registry_password are required for action registry_credentials; use clear_registry_credentials to remove the service's own credentials"), nil, nil
		}
		svc, err := svcs.SetRegistryCredentials(ctx, args.Service, args.RegistryUsername, args.RegistryPassword)
		if err != nil {
			return apiErr("update service", err), nil, nil
		}
		return jsonText(svc), nil, nil
	case "clear_registry_credentials":
		svc, err := svcs.ClearRegistryCredentials(ctx, args.Service)
		if err != nil {
			return apiErr("update service", err), nil, nil
		}
		return jsonText(svc), nil, nil
	}
	probe, probeErr := readinessProbeFromArgs(args.Probe)
	if probeErr != nil {
		return text(probeErr.Error()), nil, nil
	}
	svc, err := svcs.Update(ctx, args.Service, cloud.UpdateServiceInput{
		Action:           args.Action,
		Name:             args.Name,
		VCPUs:            args.VCPUs,
		GPUs:             args.GPUs,
		Replicas:         args.Replicas,
		Memory:           args.Memory,
		Image:            args.Image,
		Tag:              args.Tag,
		StartCommand:     args.StartCommand,
		StartCommandArgs: args.StartCommandArgs,
		Probe:            probe,
	})
	if err != nil {
		return apiErr("update service", err), nil, nil
	}
	return jsonText(svc), nil, nil
}

// ---- delete-service ----

func handleDeleteService(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Delete(ctx, args.Service); err != nil {
		return apiErr("delete service", err), nil, nil
	}
	return text("Service deleted successfully"), nil, nil
}

// ---- list-service-variables ----

func handleListServiceVariables(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	vars, err := services(api, args.Workspace, args.Project, args.Env).Variables(args.Service).List(ctx)
	if err != nil {
		return apiErr("list service variables", err), nil, nil
	}
	return jsonText(vars), nil, nil
}

// ---- set-service-variables ----

type setServiceVariablesArgs struct {
	Workspace string            `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string            `json:"project"    jsonschema:"Project slug or name"`
	Env       string            `json:"env"        jsonschema:"Environment slug or name"`
	Service   string            `json:"service"    jsonschema:"Service slug or name"`
	Variables map[string]string `json:"variables"  jsonschema:"Map of variable names to values to set (bulk)"`
}

func handleSetServiceVariables(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args setServiceVariablesArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Variables(args.Service).BulkSet(ctx, args.Variables); err != nil {
		return apiErr("set service variables", err), nil, nil
	}
	return text("Service variables updated successfully"), nil, nil
}

// ---- add-service-variable ----

type addSvcVarArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Name      string `json:"name"       jsonschema:"Variable name"`
	Value     string `json:"value"      jsonschema:"Variable value"`
	Sealed    *bool  `json:"sealed,omitempty" jsonschema:"Optional. Omitted: a new variable is sealed (its value can never be read back by anyone) and an existing one stays as it is. false: the user can reveal the value in the dashboard; use it only for a value the user will need to read, such as a login they chose you to generate"`
}

func handleAddServiceVariable(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addSvcVarArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	vars := services(api, args.Workspace, args.Project, args.Env).Variables(args.Service)
	// Upsert: the API's create endpoint rejects duplicate names.
	if slug, ok := findVariableSlug(ctx, vars.List, args.Name); ok {
		update := vars.Update
		if args.Sealed != nil {
			update = func(ctx context.Context, slug, value string) (*cloud.Variable, error) {
				return vars.UpdateSealed(ctx, slug, value, *args.Sealed)
			}
		}
		v, err := update(ctx, slug, args.Value)
		if err != nil {
			return apiErr("update service variable", err), nil, nil
		}
		return jsonText(v), nil, nil
	}
	set := vars.Set
	if args.Sealed != nil {
		set = func(ctx context.Context, name, value string) (*cloud.Variable, error) {
			return vars.SetSealed(ctx, name, value, *args.Sealed)
		}
	}
	v, err := set(ctx, args.Name, args.Value)
	if err != nil {
		return apiErr("add service variable", err), nil, nil
	}
	return jsonText(v), nil, nil
}

// ---- delete-service-variable ----

type deleteSvcVarArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Variable  string `json:"variable"   jsonschema:"Variable slug or ID to delete"`
}

func handleDeleteServiceVariable(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args deleteSvcVarArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	vars := services(api, args.Workspace, args.Project, args.Env).Variables(args.Service)
	if err := vars.Delete(ctx, resolveVariableSlug(ctx, vars.List, args.Variable)); err != nil {
		return apiErr("delete service variable", err), nil, nil
	}
	return text("Service variable deleted successfully"), nil, nil
}

// ---- add-shared-variable ----

type addSharedVarArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Variable  string `json:"variable"   jsonschema:"Shared environment variable slug to link to this service"`
}

func handleAddSharedVariable(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addSharedVarArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Variables(args.Service).AddShared(ctx, args.Variable); err != nil {
		return apiErr("add shared variable", err), nil, nil
	}
	return text("Shared variable linked successfully"), nil, nil
}

// ---- add-service-ingress ----

type addIngressArgs struct {
	Workspace  string `json:"workspace"             jsonschema:"Workspace slug or name"`
	Project    string `json:"project"               jsonschema:"Project slug or name"`
	Env        string `json:"env"                   jsonschema:"Environment slug or name"`
	Service    string `json:"service"               jsonschema:"Service slug or name"`
	CustomFQDN string `json:"custom_fqdn,omitempty" jsonschema:"Custom fully qualified domain name (leave empty for auto-generated subdomain). It is not routed until verified with the TXT record the result gives."`
	Port       int    `json:"port,omitempty"        jsonschema:"Container port to route traffic to"`
	Protocol   string `json:"protocol,omitempty"    jsonschema:"Protocol: http (default) or grpc"`
}

func handleAddServiceIngress(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addIngressArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	protocol := args.Protocol
	if protocol == "" {
		protocol = "http"
	}
	svcs := services(api, args.Workspace, args.Project, args.Env)
	ingress, err := svcs.Ingress(args.Service).Add(ctx, cloud.AddIngressInput{
		Protocol:   protocol,
		Port:       args.Port,
		CustomFQDN: args.CustomFQDN,
	})
	if err != nil {
		return apiErr("add service ingress", err), nil, nil
	}
	if strings.TrimSpace(args.CustomFQDN) == "" {
		return jsonText(ingress), nil, nil
	}
	out := ingressResult{IngressPort: ingress}
	if f := addedFQDN(ctx, svcs, args.Service, ingress, args.CustomFQDN); f != nil {
		out.Verification = f.Verification
		out.NextStep = domainStep{
			Domain: f.FQDN, CNAMETarget: f.CNAME, Zone: f.DNSZone, Verification: f.Verification,
		}.nextStep()
	}
	return jsonText(out), nil, nil
}

// ingressResult is the port a custom domain was added to, with what the user
// has left to do before the domain is routed.
type ingressResult struct {
	*cloud.IngressPort
	// Verification is the added domain's; it is also on the domain's entry in
	// custom_fqdns.
	Verification *cloud.DomainVerification `json:"verification,omitempty"`
	NextStep     string                    `json:"next_step,omitempty"`
}

// addedFQDN finds the custom domain just added: on the port Add returned, or
// else by reading the service again. Nil when it cannot be found, which only
// costs the next step.
func addedFQDN(ctx context.Context, svcs *cloud.ServicesClient, svcSlug string, port *cloud.IngressPort, name string) *cloud.FQDN {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	find := func(ports []cloud.IngressPort) *cloud.FQDN {
		for _, p := range ports {
			for i, f := range p.CustomFQDNs {
				if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(f.FQDN), "."), name) {
					return &p.CustomFQDNs[i]
				}
			}
		}
		return nil
	}
	if port != nil {
		if f := find([]cloud.IngressPort{*port}); f != nil {
			return f
		}
	}
	svc, err := svcs.Get(ctx, svcSlug)
	if err != nil {
		return nil
	}
	return find(svc.Ingress)
}

// ---- delete-service-ingress ----

type deleteIngressArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	FQDN      string `json:"fqdn"       jsonschema:"Fully qualified domain name to remove"`
}

func handleDeleteServiceIngress(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args deleteIngressArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Ingress(args.Service).DeleteFQDN(ctx, args.FQDN); err != nil {
		return apiErr("delete service ingress", err), nil, nil
	}
	return text(fmt.Sprintf("Ingress for %s removed successfully", args.FQDN)), nil, nil
}

// ---- add-tcp-proxy ----

type tcpProxyArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Port      uint   `json:"port"       jsonschema:"Container port to expose via TCP proxy"`
}

type addTCPProxyArgs struct {
	Workspace           string   `json:"workspace"                       jsonschema:"Workspace slug or name"`
	Project             string   `json:"project"                         jsonschema:"Project slug or name"`
	Env                 string   `json:"env"                             jsonschema:"Environment slug or name"`
	Service             string   `json:"service"                         jsonschema:"Service slug or name"`
	Port                uint     `json:"port"                            jsonschema:"Container port to expose via TCP proxy"`
	AllowedSourceRanges []string `json:"allowed_source_ranges,omitempty" jsonschema:"Client IPs/CIDRs allowed to connect (bare IPs treated as /32); empty means open to all"`
}

func handleAddTCPProxy(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addTCPProxyArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	// The response is only a success flag.
	if _, err := services(api, args.Workspace, args.Project, args.Env).AddTCPProxy(ctx, args.Service, args.Port, args.AllowedSourceRanges...); err != nil {
		return apiErr("add TCP proxy", err), nil, nil
	}
	// The proxy is staged, not live: say so, and where its address appears,
	// rather than echoing a bare success flag.
	return text(fmt.Sprintf(
		"TCP proxy for port %d staged. It takes effect on the next deploy (deploy-service); "+
			"get-service then lists it under ingress_ports with its public address.", args.Port)), nil, nil
}

// ---- set-ingress-source-ranges ----

type setIngressSourceRangesArgs struct {
	Workspace           string   `json:"workspace"             jsonschema:"Workspace slug or name"`
	Project             string   `json:"project"               jsonschema:"Project slug or name"`
	Env                 string   `json:"env"                   jsonschema:"Environment slug or name"`
	Service             string   `json:"service"               jsonschema:"Service slug or name"`
	Ingress             string   `json:"ingress"               jsonschema:"Ingress port slug (from get-service ingress list)"`
	AllowedSourceRanges []string `json:"allowed_source_ranges" jsonschema:"Client IPs/CIDRs allowed to connect (bare IPs treated as /32); empty list opens the port to all IPs"`
}

func handleSetIngressSourceRanges(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args setIngressSourceRangesArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	ranges := args.AllowedSourceRanges
	if ranges == nil {
		ranges = []string{}
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Ingress(args.Service).SetSourceRanges(ctx, args.Ingress, ranges); err != nil {
		return apiErr("set ingress source ranges", err), nil, nil
	}
	if len(ranges) == 0 {
		return text("IP allowlist cleared — port is open to all IPs"), nil, nil
	}
	return text(fmt.Sprintf("IP allowlist updated: %d range(s); applies to the live LoadBalancer without a redeploy", len(ranges))), nil, nil
}

// ---- delete-tcp-proxy ----

func handleDeleteTCPProxy(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args tcpProxyArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).DeleteTCPProxy(ctx, args.Service, args.Port); err != nil {
		return apiErr("delete TCP proxy", err), nil, nil
	}
	return text("TCP proxy removed successfully"), nil, nil
}

// ---- service configs ----

// The API has no separate read endpoint for config mounts: they come back,
// content included, as part of the service. These tools read them from there.
// Listing keeps the usual content redaction; get-service-config is the one
// place a config's content is disclosed, and only when asked for by name.

func handleListServiceConfigs(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	svc, err := services(api, args.Workspace, args.Project, args.Env).Get(ctx, args.Service)
	if err != nil {
		return apiErr("list service configs", err), nil, nil
	}
	cfgs := svc.Configs
	if cfgs == nil {
		cfgs = []cloud.ServiceConfig{}
	}
	return jsonText(cfgs), nil, nil
}

type getConfigArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Service slug or name"`
	Config    string `json:"config"    jsonschema:"Config slug, display name, or mount path"`
}

func handleGetServiceConfig(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args getConfigArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	svc, err := services(api, args.Workspace, args.Project, args.Env).Get(ctx, args.Service)
	if err != nil {
		return apiErr("get service config", err), nil, nil
	}
	for _, c := range svc.Configs {
		if c.Slug == args.Config || c.Name == args.Config || c.MountPath == args.Config {
			return jsonTextRaw(c), nil, nil
		}
	}
	return errResult("no config %q on service %q; use list-service-configs to see its configs", args.Config, args.Service), nil, nil
}

type addConfigArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Name      string `json:"name"       jsonschema:"Config file display name"`
	Content   string `json:"content"    jsonschema:"File content; supports ${{VAR_NAME}} interpolation of service variables at deploy time"`
	MountPath string `json:"mount_path" jsonschema:"Absolute path where the file is mounted in the container, e.g. /etc/nginx/nginx.conf"`
}

func handleAddServiceConfig(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addConfigArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	cfg, err := services(api, args.Workspace, args.Project, args.Env).Configs(args.Service).Create(ctx, cloud.CreateConfigInput{
		Name:      args.Name,
		Content:   args.Content,
		MountPath: args.MountPath,
	})
	if err != nil {
		return apiErr("add service config", err), nil, nil
	}
	return jsonText(cfg), nil, nil
}

type updateConfigArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Config    string `json:"config"     jsonschema:"Config slug to update"`
	Name      string `json:"name"       jsonschema:"Config file display name"`
	Content   string `json:"content"    jsonschema:"File content"`
	MountPath string `json:"mount_path" jsonschema:"Absolute mount path in the container"`
}

func handleUpdateServiceConfig(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args updateConfigArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	cfg, err := services(api, args.Workspace, args.Project, args.Env).Configs(args.Service).Update(ctx, args.Config, cloud.UpdateConfigInput{
		Name:      args.Name,
		Content:   args.Content,
		MountPath: args.MountPath,
	})
	if err != nil {
		return apiErr("update service config", err), nil, nil
	}
	return jsonText(cfg), nil, nil
}

type deleteConfigArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Config    string `json:"config"     jsonschema:"Config slug to delete"`
}

func handleDeleteServiceConfig(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args deleteConfigArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Configs(args.Service).Delete(ctx, args.Config); err != nil {
		return apiErr("delete service config", err), nil, nil
	}
	return text("Service config deleted successfully"), nil, nil
}

// ---- persistent volumes ----
//
// Kept apart from the config mounts above and from the database services'
// storage_gb, because attaching one changes what the service *is*: a volume is
// ReadWriteOnce, so the service becomes single-replica and its deploys stop the
// old pod before starting the new one. Both are enforced by the controller
// rather than being options, and a caller should be told before it asks.

type addVolumeArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Name      string `json:"name"       jsonschema:"Volume display name, e.g. data"`
	MountPath string `json:"mount_path" jsonschema:"Absolute path where the volume is mounted in the container, e.g. /data"`
	SizeGB    int    `json:"size_gb"    jsonschema:"Size in GB (1-1000). It can be raised later but never lowered."`
}

func handleAddServiceVolume(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args addVolumeArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	vol, err := services(api, args.Workspace, args.Project, args.Env).Volumes(args.Service).Create(ctx, cloud.CreateVolumeInput{
		Name:      args.Name,
		MountPath: args.MountPath,
		SizeGB:    args.SizeGB,
	})
	if err != nil {
		return apiErr("add service volume", err), nil, nil
	}
	return jsonText(vol), nil, nil
}

type updateVolumeArgs struct {
	Workspace string `json:"workspace"  jsonschema:"Workspace slug or name"`
	Project   string `json:"project"    jsonschema:"Project slug or name"`
	Env       string `json:"env"        jsonschema:"Environment slug or name"`
	Service   string `json:"service"    jsonschema:"Service slug or name"`
	Volume    string `json:"volume"     jsonschema:"Volume slug to update"`
	Name      string `json:"name"       jsonschema:"Volume display name"`
	MountPath string `json:"mount_path" jsonschema:"Absolute mount path in the container"`
	SizeGB    int    `json:"size_gb"    jsonschema:"Size in GB (1-1000). Raising it grows the volume on the next deploy; a smaller value is ignored rather than shrinking and losing data."`
}

func handleUpdateServiceVolume(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args updateVolumeArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	vol, err := services(api, args.Workspace, args.Project, args.Env).Volumes(args.Service).Update(ctx, args.Volume, cloud.UpdateVolumeInput{
		Name:      args.Name,
		MountPath: args.MountPath,
		SizeGB:    args.SizeGB,
	})
	if err != nil {
		return apiErr("update service volume", err), nil, nil
	}
	return jsonText(vol), nil, nil
}

type deleteVolumeArgs struct {
	Workspace string `json:"workspace" jsonschema:"Workspace slug or name"`
	Project   string `json:"project"   jsonschema:"Project slug or name"`
	Env       string `json:"env"       jsonschema:"Environment slug or name"`
	Service   string `json:"service"   jsonschema:"Service slug or name"`
	Volume    string `json:"volume"    jsonschema:"Volume slug to detach"`
}

func handleDeleteServiceVolume(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args deleteVolumeArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).Volumes(args.Service).Delete(ctx, args.Volume); err != nil {
		return apiErr("delete service volume", err), nil, nil
	}
	return text("Volume detached. Its data is kept until the service is deleted."), nil, nil
}

// ---- changesets ----

func handleApproveChangeset(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).ApproveChangeset(ctx, args.Service); err != nil {
		return apiErr("approve changeset", err), nil, nil
	}
	return text("Pending changeset approved"), nil, nil
}

func handleDiscardChangeset(
	ctx context.Context,
	req *mcp.CallToolRequest,
	args svcArgs,
) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).DiscardChangeset(ctx, args.Service); err != nil {
		return apiErr("discard changeset", err), nil, nil
	}
	return text("Pending changeset discarded"), nil, nil
}

// ---- cross-project private access ----

type grantPrivateAccessArgs struct {
	Workspace       string `json:"workspace"       jsonschema:"Workspace slug or name"`
	Project         string `json:"project"         jsonschema:"Destination service project slug"`
	Env             string `json:"env"             jsonschema:"Destination service environment slug or name"`
	Service         string `json:"service"         jsonschema:"Destination service slug or name"`
	ConsumerProject string `json:"consumer_project" jsonschema:"Consumer project slug or name, in the same workspace"`
	Protocol        string `json:"protocol"        jsonschema:"Private protocol: TCP or UDP"`
	Port            uint   `json:"port"            jsonschema:"Destination private port, 1-65535"`
}

func handleGrantPrivateServiceAccess(ctx context.Context, req *mcp.CallToolRequest, args grantPrivateAccessArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	grant, err := services(api, args.Workspace, args.Project, args.Env).CreatePrivateAccessGrant(ctx, args.Service, cloud.CreatePrivateAccessGrantInput{ConsumerProject: args.ConsumerProject, Protocol: args.Protocol, Port: args.Port})
	if err != nil {
		return apiErr("grant private service access", err), nil, nil
	}
	return jsonText(grant), nil, nil
}

func handleListPrivateServiceAccess(ctx context.Context, req *mcp.CallToolRequest, args svcArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	grants, err := services(api, args.Workspace, args.Project, args.Env).ListPrivateAccessGrants(ctx, args.Service)
	if err != nil {
		return apiErr("list private service access", err), nil, nil
	}
	return jsonText(grants), nil, nil
}

type revokePrivateAccessArgs struct {
	svcArgs
	Grant string `json:"grant" jsonschema:"Private access grant slug"`
}

func handleRevokePrivateServiceAccess(ctx context.Context, req *mcp.CallToolRequest, args revokePrivateAccessArgs) (*mcp.CallToolResult, any, error) {
	api, r, ok := sdkFor(req)
	if !ok {
		return r, nil, nil
	}
	if err := services(api, args.Workspace, args.Project, args.Env).DeletePrivateAccessGrant(ctx, args.Service, args.Grant); err != nil {
		return apiErr("revoke private service access", err), nil, nil
	}
	return text("Private service access revoked; the live network policy is removed without a redeploy"), nil, nil
}

// RegisterServiceTools registers all service-related MCP tools on s.
func RegisterServiceTools(s *mcp.Server) {
	addTool(s, &mcp.Tool{
		Name:        "list-services",
		Description: "List all services in an environment.",
	}, handleListServices)

	addTool(s, &mcp.Tool{
		Name:        "get-service",
		Description: "Get full details of a specific service including its status, config, variables, and ingress rules.",
	}, handleGetService)

	addTool(s, &mcp.Tool{
		Name:        "create-postgres-backup",
		Description: "Start an on-demand base backup for a Postgres service. Use before risky migrations or other operations that require a fresh recovery base. The service must already have a valid backup destination configured.",
	}, handleCreatePostgresBackup)

	addTool(s, &mcp.Tool{
		Name:        "get-postgres-parameters",
		Description: "Get customer-controlled PostgreSQL server parameters and the platform allowlist for a managed Postgres service.",
	}, handleGetPostgresParameters)

	addTool(s, &mcp.Tool{
		Name:        "update-postgres-parameters",
		Description: "Replace the complete customer-controlled PostgreSQL parameter map for a managed Postgres service. Values are validated against a platform allowlist; an empty map restores platform defaults. Deploy the service afterward to apply changes.",
	}, handleUpdatePostgresParameters)

	addTool(s, &mcp.Tool{
		Name:        "create-service",
		Description: "Create a new service (docker, postgres, mysql, redis, http_gateway, s3_bucket, static_site, email, or calls for Realtime Communication) in an environment. A mysql service may be seeded from a backup with mysql_restore_bucket and mysql_restore_path, and a postgres service from another Postgres service's backup archive with postgres_restore_from_service — both only at creation; an existing database cannot be restored into, so recovering one means creating a new service from its backups and moving traffic to it. Docker services may include readiness_probe to enable native rolling deployments from the first deploy. To publish an HTML/JS site, use deploy-static-site instead — it creates the site and uploads its files in one call.",
	}, handleCreateService)

	addTool(s, &mcp.Tool{
		Name: "update-service",
		Description: "Update one aspect of a service via its changeset: name, vcpus, gpus, replicas, memory, image, start_command, or readiness_probe; use delete_readiness_probe to remove readiness gating. A readiness probe enables zero-downtime rolling deploys; without one, each deploy stops the old version before starting the new one. Changes are staged and applied on the next deploy (or via approve-service-changeset). " +
			"registry_credentials gives a Docker image service registry credentials of its own, used instead of the workspace's (see list-registry-credentials), and clear_registry_credentials returns it to the workspace's; both take effect on the service's next deploy. The password passes through this conversation, so prefer a read-only token scoped to pulling images.",
	}, handleUpdateService)

	addTool(s, &mcp.Tool{
		Name:        "configure-mysql-backup",
		Description: "Configure scheduled backups for a managed MySQL service, or turn them off with an empty frequency. Backups are periodic dumps, not continuous archiving: recovery points are the backups that have run, and there is no point-in-time recovery. Restoring is not yet available. Changes apply on the next deploy.",
	}, handleConfigureMySQLBackup)

	addTool(s, &mcp.Tool{
		Name:        "delete-service",
		Description: "Delete a service and all its resources.",
	}, handleDeleteService)

	addTool(s, &mcp.Tool{Name: "list-private-service-access", Description: "List cross-project grants for a destination service, including consumer project, protocol, and port."}, handleListPrivateServiceAccess)
	addTool(s, &mcp.Tool{Name: "grant-private-service-access", Description: "Allow services in another project in the same workspace to connect to one TCP/UDP port on this service over its private hostname. Applies live without a redeploy."}, handleGrantPrivateServiceAccess)
	addTool(s, &mcp.Tool{Name: "revoke-private-service-access", Description: "Revoke a cross-project private service access grant. Applies live without a redeploy."}, handleRevokePrivateServiceAccess)

	addTool(s, &mcp.Tool{
		Name:        "list-service-variables",
		Description: "List all environment variables set directly on a service: names, and whether each is sealed or publishable. Values are never returned here. A sealed value can never be read by anyone; an unsealed one is revealed by the user in the Simplifyd dashboard, and publishable ones are returned by get-publishable-variables.",
	}, handleListServiceVariables)

	addTool(s, &mcp.Tool{
		Name:        "add-service-variable",
		Description: "Add a single environment variable to a service, or replace an existing one's value. New variables are sealed: the service gets the value but nobody can read it back. Pass sealed false only for a value the user must be able to reveal later.",
	}, handleAddServiceVariable)

	addTool(s, &mcp.Tool{
		Name:        "set-service-variables",
		Description: "Bulk-set environment variables on a service (replaces all existing variables with the provided map). New variables are sealed; existing ones stay sealed or not as they were.",
	}, handleSetServiceVariables)

	addTool(s, &mcp.Tool{
		Name:        "delete-service-variable",
		Description: "Delete a specific environment variable from a service.",
	}, handleDeleteServiceVariable)

	addTool(s, &mcp.Tool{
		Name:        "add-service-ingress",
		Description: "Create an HTTP/gRPC ingress rule for a service (exposes it via a public URL on Cloudflare DNS). " +
			"A custom_fqdn in a DNS zone the workspace hosts here (see list-dns-zones) gets its DNS record added automatically: " +
			"its entry in the result then has dns_zone set, and no record should be added by hand. " +
			"Otherwise the user must point a CNAME for it at the returned cname. Either way the domain is not routed " +
			"until it is verified: the result's next_step gives the TXT record to publish. Pass next_step on to the " +
			"user, then call verify-domain once the record is published.",
	}, handleAddServiceIngress)

	addTool(s, &mcp.Tool{
		Name:        "delete-service-ingress",
		Description: "Remove an ingress rule from a service by FQDN.",
	}, handleDeleteServiceIngress)

	addTool(s, &mcp.Tool{
		Name:        "add-tcp-proxy",
		Description: "Add a TCP proxy to expose a service port externally. Optionally restrict which client IPs/CIDRs may connect.",
	}, handleAddTCPProxy)

	addTool(s, &mcp.Tool{
		Name:        "set-ingress-source-ranges",
		Description: "Set (replace) the client IP allowlist on a TCP/UDP ingress port's public LoadBalancer. Empty list opens the port to all IPs. Applies live, no redeploy needed.",
	}, handleSetIngressSourceRanges)

	addTool(s, &mcp.Tool{
		Name:        "delete-tcp-proxy",
		Description: "Remove a TCP proxy from a service by container port.",
	}, handleDeleteTCPProxy)

	addTool(s, &mcp.Tool{
		Name:        "list-service-configs",
		Description: "List the static config file mounts on a service: slug, name, and mount path. File content is not included; read one with get-service-config.",
	}, handleListServiceConfigs)

	addTool(s, &mcp.Tool{
		Name:        "get-service-config",
		Description: "Read one static config file mount on a service, including its full content, by slug, name, or mount path. Content is returned as stored, so ${{VAR_NAME}} references appear unresolved.",
	}, handleGetServiceConfig)

	addTool(s, &mcp.Tool{
		Name:        "add-service-config",
		Description: "Add a static config file mount to a service. Content supports ${{VAR_NAME}} interpolation at deploy time.",
	}, handleAddServiceConfig)

	addTool(s, &mcp.Tool{
		Name:        "update-service-config",
		Description: "Update an existing config file mount on a service (name, content, and mount path are all required).",
	}, handleUpdateServiceConfig)

	addTool(s, &mcp.Tool{
		Name:        "delete-service-config",
		Description: "Delete a config file mount from a service.",
	}, handleDeleteServiceConfig)

	addTool(s, &mcp.Tool{
		Name:        "add-service-volume",
		Description: "Attach a volume to a docker service. Unlike ephemeral storage its contents survive restarts and redeploys. A service with a volume runs as a single instance and its deploys stop the old version before starting the new one (a few seconds of downtime), because a volume can be used by only one instance at a time. Takes effect on the next deploy.",
	}, handleAddServiceVolume)

	addTool(s, &mcp.Tool{
		Name:        "update-service-volume",
		Description: "Update a volume on a service (name, mount path and size are all required). The size can be raised but never lowered. Pass the existing name unchanged: the data belongs to the name, so renaming a volume attaches a new, empty one.",
	}, handleUpdateServiceVolume)

	addTool(s, &mcp.Tool{
		Name:        "delete-service-volume",
		Description: "Detach a volume from a service. The data is kept and is removed only when the service itself is deleted, so a volume detached by mistake can be reattached by adding a volume with the same name.",
	}, handleDeleteServiceVolume)

	addTool(s, &mcp.Tool{
		Name:        "approve-service-changeset",
		Description: "Approve a service's pending changeset, applying staged changes (resources, image, etc.).",
	}, handleApproveChangeset)

	addTool(s, &mcp.Tool{
		Name:        "discard-service-changeset",
		Description: "Discard a service's pending changeset without applying it.",
	}, handleDiscardChangeset)

	addTool(s, &mcp.Tool{
		Name:        "add-shared-variable",
		Description: "Link an existing environment-level shared variable into a specific service.",
	}, handleAddSharedVariable)
}
