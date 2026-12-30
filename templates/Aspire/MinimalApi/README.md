# Aspire Minimal API Template

This template creates a .NET Aspire solution with an ASP.NET Core Web API backend, EF Core, ASP.NET Core Identity, and Azure deployment assets.

## Template

Create a new app in your current directory by running:

```cli
> dotnet new bmichaelis.aspire.minimalapi
```

With Application Insights monitoring enabled:

```cli
> dotnet new bmichaelis.aspire.minimalapi --applicationInsights true
```

With Aspire integration tests:

```cli
> dotnet new bmichaelis.aspire.minimalapi --integrationTests true
```

Both options together:

```cli
> dotnet new bmichaelis.aspire.minimalapi --applicationInsights true --integrationTests true
```

## .NET SDK version

Generated projects target .NET 11 and C# 15. This template includes a `global.json` file selecting a .NET 11 SDK with `latestFeature` roll-forward. To update the SDK version used by generated projects and CI validation, update `global.json`.

Deployment hosts must meet .NET 11's CPU requirements: x86-64-v2 on x86/x64 and LSE on Windows Arm64.

### Parameters

[Default template options](https://learn.microsoft.com/dotnet/core/tools/dotnet-new#options)

| Parameter | Description | Default |
|-----------|-------------|---------|
| `--name` | Name of the project | Current directory name |
| `--applicationInsights` | Add Azure Application Insights monitoring | `false` |
| `--integrationTests` | Add ASP.NET Core API integration tests and Aspire AppHost tests using TUnit | `false` |

## What is included

- **API project** – ASP.NET Core Web API with controllers, CORS, OpenAPI, and Scalar API docs (development)
- **ASP.NET Core Identity** – Cookie + JWT authentication for API endpoints
- **EF Core** – SQL Server data layer with AppHost-native `AddEFMigrations` orchestration
- **Aspire AppHost** – Local orchestration with SQL Server container and DB viewer (dbGate)
- **ServiceDefaults** – Shared OpenTelemetry, health checks, service discovery, and a per-client-IP rate limit (see [Rate limiting](#rate-limiting))
- **Core + Core tests** – Business logic projects with TUnit unit tests (`MinimalApi.Core.Tests` references `MinimalApi.Core`)
- **API integration tests** *(optional, `--integrationTests true`)* – In-process ASP.NET Core HTTP tests in `MinimalApi.Api.Tests`
- **AppHost tests** *(optional, `--integrationTests true`)* – Aspire orchestration tests in `MinimalApi.AppHost.Tests`, validating startup and distributed app behavior
- **Terraform/Infra** – Azure Container Apps, Azure SQL, Application Insights, ACR
- **GitHub Actions CI/CD** – Build, test, migrate DB, push container image

The data project explicitly references `Microsoft.Data.SqlClient.Extensions.Azure` to retain Azure/Entra ID SQL authentication with SqlClient 7. EF tooling startup projects explicitly reference `Microsoft.EntityFrameworkCore.Design`, which is no longer supplied transitively by EF Tools.

## Running locally

The AppHost is a standard `Microsoft.NET.Sdk` project that references `Aspire.Hosting.AppHost` and `Aspire.Hosting.Dotnet`. Aspire 17 requires the Aspire CLI bundle for C# AppHosts, so install the Aspire CLI (see https://aspire.dev/get-started/install-cli/), or run `dotnet tool restore` to get the version pinned in `.config/dotnet-tools.json`. If no `aspire` command is on `PATH`, `dotnet run` and IDE launches fall back to the matching `Aspire.Cli` package through `dnx`.

```cli
> aspire run
```

When you run locally, AppHost executes pending EF Core migrations through the `MinimalApi-backend-migrations` resource and starts the backend only after migrations finish.

When you run `aspire publish`, AppHost emits migration artifacts under `efmigrations/` (SQL script + migration bundle).

In development, the API exposes:
- OpenAPI document: `/openapi/v1.json`
- Scalar UI: `/scalar`

### Running tests

The Core services read the time from an injected `TimeProvider`, never `DateTimeOffset.UtcNow`. Core unit tests swap in a `FakeTimeProvider` (`ServiceTestsBase.Clock`) and call `Clock.Advance(...)` instead of waiting.

Run all tests. Without `--integrationTests true`, only the Core unit test project is included:

```cli
> dotnet test
```

When generated with `--integrationTests true`, the solution includes the API and AppHost integration test projects. To run only Core unit tests:

```cli
> dotnet test --project MinimalApi.Core.Tests/MinimalApi.Core.Tests.csproj
```

To run only the ASP.NET Core API tests (in-process; no Docker containers):

```cli
> dotnet test --project MinimalApi.Api.Tests/MinimalApi.Api.Tests.csproj
```

To run only the Aspire AppHost tests:

```cli
> dotnet test --project MinimalApi.AppHost.Tests/MinimalApi.AppHost.Tests.csproj
```

CI also collects Cobertura code coverage for the Core unit tests (uploaded as the `code-coverage` artifact) and publishes a GitHub Actions test report. Locally:

```cli
> dotnet test --project MinimalApi.Core.Tests/MinimalApi.Core.Tests.csproj --coverage --coverage-output-format cobertura
```

**Requirements for Aspire AppHost tests**:
- Docker must be running (Aspire uses containers for infrastructure)
- Sufficient disk space for SQL Server and other service containers
- First run may take 1–2 minutes to download and start containers

The AppHost passes the backend auth signing key through a secret parameter (`Auth__SigningKey`).
Set it once for local development:

```cli
> aspire secret set Parameters:auth-signing-key "<at-least-32-char-secret>"
```

## Rate limiting

The API applies a global rate limit per client IP address, using ASP.NET Core's [rate limiting middleware](https://learn.microsoft.com/aspnet/core/performance/rate-limit). It's registered by `AddDefaultRateLimiting()` in `MinimalApi.ServiceDefaults/RateLimiting.cs` and turned on by `app.UseRateLimiter()` in `MinimalApi/Program.cs`. This guards against one client exhausting the API ([OWASP API4: unrestricted resource consumption](https://owasp.org/API-Security/editions/2023/en/0xa4-unrestricted-resource-consumption/)).

- Each client IP address can make **100 requests per 10-second fixed window**. Requests over the limit are rejected immediately; none are queued.
- A rejected request gets `429 Too Many Requests` with a `Retry-After` header (the seconds until the window resets) and an `application/problem+json` body.
- The health endpoints are exempt where the platform probes them, so a busy client can't fail the probes. With `HEALTH_PORT` set (as `Infra/` sets it), `/health` and `/alive` answer only on that port, ahead of the limiter. Without it, they're mapped on the public port: `/alive` stays exempt, but `/health` runs the database check, so it's rate limited like any other request.
- CORS preflight requests aren't counted, and 429 responses carry CORS headers and expose `Retry-After`, so browser clients can read both. Plain HTTP requests redirected to HTTPS aren't counted either, and 429 responses still carry HSTS, because the limiter runs after `UseHsts()` and `UseHttpsRedirection()`.
- The question-submission throttle in `MinimalApi.Core/QA/QuestionSubmissionThrottle.cs` (one question per client every 10 seconds) still applies separately.

Change the limits in the `RateLimiting` section of `MinimalApi/appsettings.json`, or with environment variables such as `RateLimiting__PermitLimit=300`:

```json
"RateLimiting": {
  "PermitLimit": 100,
  "Window": "00:00:10"
}
```

Both values must be greater than zero, or the app fails at startup. To change the algorithm (for example to a sliding window or token bucket), or to partition by signed-in user instead of by IP, edit `RateLimiting.cs`.

Limits are kept in memory by each app instance. With several replicas, a client can make up to `PermitLimit` requests per window on each replica. Use an API gateway or a shared store if you need one limit across replicas.

### Client IP addresses behind a proxy

The limiter partitions on `HttpContext.Connection.RemoteIpAddress`. Behind a reverse proxy or load balancer, that's the proxy's address unless the app processes `X-Forwarded-For`, and then **every client shares one partition**.

- **Azure Container Apps (`Infra/`)**: the container app sets `ASPNETCORE_FORWARDEDHEADERS_ENABLED=true`. This enables the [Forwarded Headers Middleware](https://learn.microsoft.com/aspnet/core/host-and-deploy/proxy-load-balancer) for `X-Forwarded-For` and `X-Forwarded-Proto` with `ForwardLimit` 1. The app takes the client address from the last `X-Forwarded-For` entry, which the ingress appends. That's safe only because the ingress is the only way to reach the app. The setting accepts forwarded headers from any address, so remove it if you expose the container some other way.
- **Other proxies**: configure `ForwardedHeadersOptions` to trust only your proxy (`KnownProxies` / `KnownNetworks`), and call `app.UseForwardedHeaders()` before `app.UseHsts()` and `app.UseRateLimiter()`. Don't set `ASPNETCORE_FORWARDEDHEADERS_ENABLED` when clients can reach the app without going through the proxy, or a client can spoof `X-Forwarded-For` to pick its own partition.
- **`docker run` with no proxy**: `RemoteIpAddress` is already the client's address; nothing to configure.

Each IPv6 address gets its own partition, so a client that controls a whole IPv6 prefix can spread its requests across many addresses. If that matters, partition on the network prefix in `RateLimiting.cs`, or enforce limits at the edge (for example Azure Front Door or API Management).

## Container / Docker

A `Dockerfile` is included in `MinimalApi/` for building the API image outside of Aspire (CI/CD pipelines, Docker Compose, manual builds).

**Build the image** (run from the solution root — `templates/Aspire/MinimalApi/`):

```sh
docker build -f MinimalApi/Dockerfile -t myapp:latest .
```

**Run the image** (connection strings and secrets must be provided at runtime — never bake them in):

```sh
docker run -p 8080:8080 \
  -e Auth__SigningKey="<at-least-32-char-secret>" \
  -e ConnectionStrings__MinimalApi-db="Server=...;Database=...;" \
  myapp:latest
```

### Security notes
- Runtime image is `mcr.microsoft.com/dotnet/aspnet:11.0-resolute-chiseled` — no shell, no package manager, non-root (`app`, UID 65532)
- HTTPS is **not** terminated in the container; configure TLS at your ingress/load balancer
- All secrets must be injected via environment variables or a secrets manager (Azure Key Vault, Kubernetes secrets, etc.)

### Aspire vs. standalone Docker
When running with `aspire run`, the AppHost uses `AddDotnetProject` and Aspire handles container publishing automatically (no Dockerfile required). The `Dockerfile` is for non-Aspire workflows only.

The included GitHub Actions workflow uses Docker Buildx with GitHub Actions cache (`cache-from`/`cache-to`) and BuildKit cache-mount persistence for faster repeat builds in CI.

## Azure deployment

Infrastructure is managed with Terraform under `Infra/`. See `Infra/README.md` for setup instructions.

CI/CD deploys automatically on push to `main` via `.github/workflows/build-and-deploy.yml`.

## Application Insights

`--applicationInsights true` adds Aspire resource provisioning and `Azure.Monitor.OpenTelemetry.Profiler` (preview).

ServiceDefaults already uses OpenTelemetry: local telemetry goes to the Aspire Dashboard; setting `APPLICATIONINSIGHTS_CONNECTION_STRING` enables Azure Monitor, even without the option.

Do not also call `AddApplicationInsightsTelemetry()`; it duplicates telemetry.
