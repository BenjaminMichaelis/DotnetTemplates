using Aspire.Hosting.EntityFrameworkCore;

using AspireApp.AppHost;
using AspireApp.Core;

using Microsoft.Extensions.DependencyInjection;

var builder = DistributedApplication.CreateBuilder(args);

builder.AddAzureContainerAppEnvironment("AspireApp-cae");

var docsGroup = builder.AddLogicalGroup("docs");
builder.AddAspireDocs().WithParentRelationship(docsGroup);
var authSigningKey = builder.AddParameter("auth-signing-key", secret: true);

IResourceBuilder<IResourceWithConnectionString> db;
IResourceBuilder<SqlServerServerResource>? sql = null;

//#if (applicationInsights)
// Application Insights is provisioned by Aspire in Azure and the connection string is
// injected automatically into all referencing projects as APPLICATIONINSIGHTS_CONNECTION_STRING.
// Locally, Aspire Dashboard receives all telemetry via OTLP instead.
IResourceBuilder<IResourceWithConnectionString>? appInsights = null;
//#endif

if (builder.ExecutionContext.IsPublishMode)
{
    //#if (applicationInsights)
    appInsights = builder.AddAzureApplicationInsights("appinsights");
    //#endif
    db = builder.AddAzureSqlServer().AddDatabase("AspireApp-db");
}
else
{
    sql = builder.AddSqlServer();
    db = sql.AddSqlDatabase();

    var disableDbGate = string.Equals(
        builder.Configuration["DisableDbGate"],
        "true",
        StringComparison.OrdinalIgnoreCase);

    if (!disableDbGate)
    {
        // DBGate is a database viewer.
        var dbGate = builder.AddContainer("dbgate", "dbgate/dbgate")
            .ExcludeFromManifest()
            .ExcludeFromMcp()
            .WithExplicitStart()
            .WithLifetime(ContainerLifetime.Persistent)
            .WithContainerName("AspireApp-db-gate")
            .WithHttpEndpoint(targetPort: 3000)
            .WaitFor(sql)
            .WithEnvironment("CONNECTIONS", "mssql")
            .WithEnvironment("LABEL_mssql", "MS SQL")
            .WithEnvironment("SERVER_mssql", "host.docker.internal")
            .WithEnvironment("PORT_mssql", () => $"{sql.Resource.PrimaryEndpoint.Port}")
            .WithEnvironment("USER_mssql", "sa")
            .WithEnvironment("PASSWORD_mssql", sql.Resource.PasswordParameter)
            .WithEnvironment("ENGINE_mssql", "mssql@dbgate-plugin-mssql")
            .WithParentRelationship(sql)
            .WithHttpHealthCheck("/");
    }
}

var backend = builder.AddDotnetProject(
        "AspireApp-backend",
        "../AspireApp/AspireApp.csproj",
        options => options.ExcludeLaunchProfile = true)
    .WaitFor(db)
    .PublishAsAzureContainerApp((infra, app) => app.Template.Scale.MaxReplicas = 1);

var backendMigrations = backend
    .AddEFMigrations(
        "AspireApp-backend-migrations",
        "AspireApp.Data.ApplicationDbContext")
    .WithMigrationsProject("../AspireApp.Data/AspireApp.Data.csproj")
    .RunDatabaseUpdateOnStart()
    // EF runs the migrations with the backend as its startup project, which reads ConnectionStrings__Database.
    .WithReference(db, ConnectionStrings.DatabaseKey)
    .PublishAsMigrationScript()
    // The bundle needs the ASP.NET Core runtime (for Identity), but Aspire defaults to the plain
    // dotnet/runtime image: https://github.com/microsoft/aspire/issues/18830
    // Update the tag when you change the target framework.
    .PublishAsMigrationBundle(publishContainer: true, baseImage: "mcr.microsoft.com/dotnet/aspnet:11.0");

backend.WithEnvironment("Auth__SigningKey", authSigningKey);

if (!builder.ExecutionContext.IsPublishMode)
{
    backend.WithEnvironment("ASPNETCORE_ENVIRONMENT", "Development");
    backend.WithEnvironment("DOTNET_ENVIRONMENT", "Development");
    backend.WithEnvironment(async context =>
    {
        context.EnvironmentVariables[$"ConnectionStrings__{ConnectionStrings.DatabaseKey}"] =
            await db.Resource.GetConnectionStringAsync(context.CancellationToken)
            ?? throw new InvalidOperationException($"Connection string '{ConnectionStrings.DatabaseKey}' could not be resolved.");
    });
    // The backend startup project (Program.cs) validates Auth:SigningKey at startup, so it must
    // be available when EF runs database update against the backend startup project.
    backendMigrations.WithEnvironment("Auth__SigningKey", authSigningKey);
}
else
{
    backend.WithEnvironment($"ConnectionStrings__{ConnectionStrings.DatabaseKey}", db);
}

backend.WithHttpEndpoint(port: 5285, targetPort: 5285, name: "http", env: "ASPNETCORE_HTTP_PORTS", isProxied: false);
backend.WithHttpHealthCheck("/alive");

if (builder.ExecutionContext.IsPublishMode)
{
    backend.WithExternalHttpEndpoints();
}

if (sql is not null)
{
    backendMigrations.WaitFor(sql);
}

backend.WaitForCompletion(backendMigrations);

//#if (applicationInsights)
if (appInsights is not null)
{
    backend.WithReference(appInsights);
}
//#endif

//#if (frontend != "none")
#pragma warning disable ASPIREBROWSERLOGS001
var frontendApp = builder.AddJavaScriptApp("AspireApp-frontend", "../AspireApp.Web", "dev")
    .WithNpm(install: true)
    .WithHttpEndpoint(env: "PORT")
    .WithExternalHttpEndpoints()
    .WithDependency(backend)
    .WithEnvironment("APP_BACKEND_HTTP", backend.GetEndpoint("http"))
    .WithEnvironment("APP_BACKEND_HTTPS", backend.GetEndpoint("https"));
#pragma warning restore ASPIREBROWSERLOGS001

//#if (applicationInsights)
if (appInsights is not null)
{
    frontendApp.WithReference(appInsights);
}
//#endif
//#endif

builder.Build().Run();
