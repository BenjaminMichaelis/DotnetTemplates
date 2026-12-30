# AspireApp Template

This template creates a full-stack .NET Aspire solution with an ASP.NET Core Web API backend, an optional React frontend, EF Core, ASP.NET Core Identity, and Azure deployment assets.

## Requirements

- The .NET 11 SDK version pinned in `global.json`, or a later .NET 11 SDK; generated projects target .NET 11 and C# 15.
- Deployment hosts must support the .NET 11 CPU baseline: x86-64-v2 on x64, or LSE on Windows Arm64.

## Template

Create a new app in your current directory by running:

```cli
> dotnet new bmichaelis.aspire.app
```

With the default React frontend:

```cli
> dotnet new bmichaelis.aspire.app --frontend react
```

Without a frontend (API-only solution):

```cli
> dotnet new bmichaelis.aspire.app --frontend none
```

With Application Insights monitoring enabled:

```cli
> dotnet new bmichaelis.aspire.app --applicationInsights true
```

With Aspire integration tests:

```cli
> dotnet new bmichaelis.aspire.app --integrationTests true
```

Both options together:

```cli
> dotnet new bmichaelis.aspire.app --applicationInsights true --integrationTests true
```

### Parameters

[Default template options](https://learn.microsoft.com/dotnet/core/tools/dotnet-new#options)

| Parameter | Description | Default |
|-----------|-------------|---------|
| `--name` | Name of the project | Current directory name |
| `--frontend` | Frontend to generate: `react` for the default React + TypeScript app, or `none` for an API-only solution | `react` |
| `--applicationInsights` | Add Azure Application Insights monitoring | `false` |
| `--integrationTests` | Add Aspire integration tests using TUnit | `false` |

## What is included

- **API project** – ASP.NET Core Web API with controllers, CORS, OpenAPI, and Scalar API docs (development)
- **ASP.NET Core Identity** – Cookie + JWT authentication for API endpoints
- **EF Core** – SQL Server data layer with AppHost-native `AddEFMigrations` orchestration
- **Aspire AppHost** – Local orchestration with SQL Server container and DB viewer (dbGate)
- **ServiceDefaults** – Shared OpenTelemetry, health checks, service discovery, and a per-client-IP rate limit (see [Rate limiting](#rate-limiting))
- **Core + Tests** – Business logic projects with TUnit tests
- **API integration tests** *(optional, `--integrationTests true`)* – In-process ASP.NET Core HTTP tests in `AspireApp.Api.Tests`
- **Aspire integration tests** *(optional, `--integrationTests true`)* – TUnit-based tests that validate AppHost startup and distributed app behavior
- **Terraform/Infra** – Azure Container Apps, Azure SQL, Application Insights, ACR
- **GitHub Actions CI/CD** – Build, test, migrate DB, push container image

## Running locally

The AppHost is a standard `Microsoft.NET.Sdk` project that references `Aspire.Hosting.AppHost` and `Aspire.Hosting.Dotnet`. Aspire 17 requires the Aspire CLI bundle for C# AppHosts, so install the Aspire CLI (see https://aspire.dev/get-started/install-cli/), or run `dotnet tool restore` to get the version pinned in `.config/dotnet-tools.json`. If no `aspire` command is on `PATH`, `dotnet run` and IDE launches fall back to the matching `Aspire.Cli` package through `dnx`.

With the React frontend, install Node.js 24 and the pnpm version pinned in `AspireApp.Web/package.json`. From the solution root:

```cli
> npm install --global pnpm@11.1.3
```

Frontend builds restore dependencies using the frozen lockfile. The included build workflow provisions Node.js and the pinned pnpm automatically; API-only generated apps do not require either.

```cli
> aspire run
```

When you run locally, AppHost executes pending EF Core migrations through the `AspireApp-backend-migrations` resource and starts the backend only after migrations finish.

When you run `aspire publish`, AppHost emits migration artifacts under `efmigrations/` (SQL script + migration bundle).

In development, the API exposes:
- OpenAPI document: `/openapi/v1.json`
- Scalar UI: `/scalar`

### Running tests

For React apps, CI runs `pnpm run test:ts` to check the frontend source and Vite configuration without emitting JavaScript. To run the same check locally, from `AspireApp.Web`:

```cli
> pnpm install --frozen-lockfile
> pnpm run test:ts
```

The Core services read the time from an injected `TimeProvider`, never `DateTimeOffset.UtcNow`. Core unit tests swap in a `FakeTimeProvider` (`ServiceTestsBase.Clock`) and call `Clock.Advance(...)` instead of waiting.

Run all tests (unit tests only when generated without `--integrationTests`):

```cli
> dotnet test
```

When generated with `--integrationTests true`, `AspireApp.Api.Tests` and `AspireApp.Aspire.Tests` are part of the solution, so `dotnet test` runs both unit and integration tests. To run only unit tests without starting containers:

```cli
> dotnet test --project AspireApp.Core.Tests/AspireApp.Core.Tests.csproj
```

To run only the ASP.NET Core API tests (in-process; no Docker containers):

```cli
> dotnet test --project AspireApp.Api.Tests/AspireApp.Api.Tests.csproj
```

To run only the Aspire integration tests:

```cli
> dotnet test --project AspireApp.Aspire.Tests/AspireApp.Aspire.Tests.csproj
```

**Requirements for Aspire integration tests**:
- Docker must be running (Aspire uses containers for infrastructure)
- Sufficient disk space for SQL Server and other service containers
- First run may take 1–2 minutes to download and start containers

The AppHost passes the backend auth signing key through a secret parameter (`Auth__SigningKey`).
Set it once for local development:

```cli
> aspire secret set Parameters:auth-signing-key "<at-least-32-char-secret>"
```

## Rate limiting

The API applies a global rate limit per client IP address, using ASP.NET Core's [rate limiting middleware](https://learn.microsoft.com/aspnet/core/performance/rate-limit). It's registered by `AddDefaultRateLimiting()` in `AspireApp.ServiceDefaults/RateLimiting.cs` and turned on by `app.UseRateLimiter()` in `AspireApp/Program.cs`. This guards against one client exhausting the API ([OWASP API4: unrestricted resource consumption](https://owasp.org/API-Security/editions/2023/en/0xa4-unrestricted-resource-consumption/)).

- Each client IP address can make **100 requests per 10-second fixed window**. Requests over the limit are rejected immediately; none are queued.
- A rejected request gets `429 Too Many Requests` with a `Retry-After` header (the seconds until the window resets) and an `application/problem+json` body.
- The health endpoints are exempt where the platform probes them, so a busy client can't fail the probes. With `HEALTH_PORT` set (as `Infra/` sets it), `/health` and `/alive` answer only on that port, ahead of the limiter. Without it, they're mapped on the public port: `/alive` stays exempt, but `/health` runs the database check, so it's rate limited like any other request.
- CORS preflight requests aren't counted, and 429 responses carry CORS headers and expose `Retry-After`, so browser clients can read both. Plain HTTP requests redirected to HTTPS aren't counted either, and 429 responses still carry HSTS, because the limiter runs after `UseHsts()` and `UseHttpsRedirection()`.
- The question-submission throttle in `AspireApp.Core/QA/QuestionSubmissionThrottle.cs` (one question per client every 10 seconds) still applies separately.

Change the limits in the `RateLimiting` section of `AspireApp/appsettings.json`, or with environment variables such as `RateLimiting__PermitLimit=300`:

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

A `Dockerfile` is included in `AspireApp/` for building the API image outside of Aspire (CI/CD pipelines, Docker Compose, manual builds).

**Build the image** (run from the solution root — `templates/Aspire/AspireApp/`):

```sh
docker build -f AspireApp/Dockerfile -t myapp:latest .
```

**Run the image** (connection strings and secrets must be provided at runtime — never bake them in):

```sh
docker run -p 8080:8080 \
  -e Auth__SigningKey="<at-least-32-char-secret>" \
  -e ConnectionStrings__AspireApp-db="Server=...;Database=...;" \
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

The data project explicitly references `Microsoft.Data.SqlClient.Extensions.Azure` to retain Microsoft Entra authentication support, which is separate from the core SQL client in EF Core 11.

CI/CD deploys automatically on push to `main` via `.github/workflows/build-and-deploy.yml`.

## Application Insights

`--applicationInsights true` adds Aspire resource provisioning and `Azure.Monitor.OpenTelemetry.Profiler` (preview).

ServiceDefaults already uses OpenTelemetry: local telemetry goes to the Aspire Dashboard; setting `APPLICATIONINSIGHTS_CONNECTION_STRING` enables Azure Monitor, even without the option.

Do not also call `AddApplicationInsightsTelemetry()`; it duplicates telemetry.
