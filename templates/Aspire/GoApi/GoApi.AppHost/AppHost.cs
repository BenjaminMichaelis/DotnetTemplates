// The AppHost is written in C# while the service is written in Go.
// C# AppHosts are the stable option today; Go AppHosts (apphost.go) are in preview
// and cannot use custom C# helpers such as dashboard commands.
//
// AddGoApp already sends telemetry to the dashboard (OTEL_* variables), sets HOST
// (localhost when run, 0.0.0.0 when published) and, when published, generates a
// Dockerfile for the service unless api/Dockerfile exists.

using Microsoft.Extensions.Configuration;

var builder = DistributedApplication.CreateBuilder(args);

// The AppHost tests pass --EphemeralDatabase=true so each run gets a throwaway database
// instead of the persistent container and the data volume your own runs use.
var ephemeralDatabase = builder.Configuration.GetValue<bool>("EphemeralDatabase");

builder.AddAzureContainerAppEnvironment("goapi-cae");

// Azure Database for PostgreSQL when published; a local container when run.
// Password authentication keeps the Go service on a plain connection URI.
// (Microsoft Entra authentication needs an access token per connection; see README.)
var postgres = builder.AddAzurePostgresFlexibleServer("goapi-postgres")
    .WithPasswordAuthentication()
    .RunAsContainer(container =>
    {
        if (!ephemeralDatabase)
        {
            container.WithLifetime(ContainerLifetime.Persistent)
                .WithDataVolume("goapi-database");
        }

        // pgweb is a database viewer in the dashboard; start it when you need it.
        container.WithPgWeb(pgweb => pgweb.WithExplicitStart());
    });

var database = postgres.AddDatabase("goapi-db");

// In Azure, require TLS and check the server's certificate. The local container has no TLS.
// UriExpression has no query string of its own, so "?" starts one.
var databaseUrl = builder.ExecutionContext.IsPublishMode
    ? ReferenceExpression.Create($"{database.Resource.UriExpression}?sslmode=verify-full")
    : database.Resource.UriExpression;

// When published, strip the symbol table and debug info from the binary (-s -w) for a
// smaller image. Local runs keep them, so debuggers still work.
var api = builder.AddGoApp(
        "goapi-api",
        "../api",
        "./cmd/api",
        ldFlags: builder.ExecutionContext.IsPublishMode ? "-s -w" : null)
    .WithHttpEndpoint(env: "PORT")
    .WithHttpHealthCheck("/health")
    .WithEnvironment("DATABASE_URL", databaseUrl)
    // The generated Dockerfile's build stage matches the Go version in go.mod. Its runtime
    // stage would use alpine:latest; stay on Alpine 3 so a new major version is a deliberate
    // change. A digest pin would be more exact, but nothing would update it here.
    .WithDockerfileBaseImage(runtimeImage: "alpine:3")
    .PublishAsAzureContainerApp((infra, app) => app.Template.Scale.MaxReplicas = 1);

if (builder.ExecutionContext.IsPublishMode)
{
    // Nothing runs a separate migration step after a deployment, so the API applies
    // pending goose migrations at startup. A database lock keeps replicas from racing.
    // The Container Apps ingress adds the caller's IP as the rightmost X-Forwarded-For
    // entry, so the rate limiter can count each client instead of the ingress itself.
    api.WithEnvironment("MIGRATE_ON_STARTUP", "true")
        .WithEnvironment("TRUST_FORWARDED_FOR", "true")
        .WithExternalHttpEndpoints();
}
else
{
    // Applies the goose migrations in api/internal/db/migrations, then exits.
    // The API waits for it, like the EF Core migrations resource in the .NET templates,
    // and its logs and result show in the dashboard.
    var migrations = builder.AddGoApp("goapi-migrate", "../api", "./cmd/migrate")
        .WithEnvironment("DATABASE_URL", databaseUrl)
        .WaitFor(database);

    api.WaitForCompletion(migrations);

    // Serve the Scalar API reference at /scalar, like the .NET templates do in
    // development, and link to it from the API's row in the dashboard.
    api.WithEnvironment("API_REFERENCE", "true")
        .WithUrlForEndpoint("http", _ => new() { Url = "/scalar", DisplayText = "API reference" });
}

builder.Build().Run();
