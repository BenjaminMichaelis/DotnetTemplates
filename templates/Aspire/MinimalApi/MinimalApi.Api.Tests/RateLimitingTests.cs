using System.Globalization;
using System.Text.Json;

using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Hosting;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Diagnostics.HealthChecks;
using Microsoft.Extensions.Hosting;

using TUnit.AspNetCore;

namespace MinimalApi.Api.Tests;

/// <summary>
/// The global per-client-IP limiter (AddDefaultRateLimiting in ServiceDefaults), with a low limit so a test can
/// exceed it.
/// </summary>
public class RateLimitingTests : WebApplicationTest<LowRateLimitApiFactory, Program>
{
    [Test]
    [Arguments(null)]
    [Arguments("text/plain")]
    public async Task RequestsOverTheLimit_Return429WithRetryAfterAndProblemDetails(string? accept)
    {
        using var client = Factory.CreateClient();
        if (accept is not null)
        {
            client.DefaultRequestHeaders.Accept.ParseAdd(accept);
        }

        await LowRateLimitApiFactory.UseUpTheLimitAsync(client);

        using var response = await client.GetAsync("/");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);
        await Assert.That(response.Headers.RetryAfter?.Delta).IsNotNull();
        await Assert.That(response.Headers.RetryAfter!.Delta!.Value).IsGreaterThan(TimeSpan.Zero);
        await Assert.That(response.Content.Headers.ContentType?.MediaType).IsEqualTo("application/problem+json");

        using var content = JsonDocument.Parse(await response.Content.ReadAsStringAsync());
        await Assert.That(content.RootElement.GetProperty("status").GetInt32()).IsEqualTo((int)HttpStatusCode.TooManyRequests);
    }

    [Test]
    public async Task ClientsAtDifferentIpAddresses_HaveSeparateLimits()
    {
        using var clientA = Factory.CreateClient();
        clientA.DefaultRequestHeaders.Add(LowRateLimitApiFactory.RemoteIpHeader, "203.0.113.10");
        using var clientB = Factory.CreateClient();
        clientB.DefaultRequestHeaders.Add(LowRateLimitApiFactory.RemoteIpHeader, "203.0.113.20");

        await LowRateLimitApiFactory.UseUpTheLimitAsync(clientA);
        using var limited = await clientA.GetAsync("/");
        await Assert.That(limited.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);

        // B still gets its full quota after A has used up A's.
        await LowRateLimitApiFactory.UseUpTheLimitAsync(clientB);
    }

    [Test]
    [Arguments("/", true)]
    [Arguments("/health", true)] // On the public port /health runs the database check, so it counts like any request.
    [Arguments("/alive", false)] // No dependencies, and what the AppHost polls.
    public async Task PublicEndpoint_AfterTheLimitIsUsedUp_IsRateLimitedUnlessExempt(string path, bool rateLimited)
    {
        using var client = Factory.CreateClient();
        await LowRateLimitApiFactory.UseUpTheLimitAsync(client);

        using var response = await client.GetAsync(path);

        await Assert.That(response.StatusCode == HttpStatusCode.TooManyRequests).IsEqualTo(rateLimited);
    }

    [Test]
    public async Task RequestOverTheLimit_FromAllowedOrigin_ExposesRetryAfter()
    {
        using var client = Factory.CreateClient();
        await RateLimitingAssertions.CrossOrigin429ExposesRetryAfterAsync(client, LowRateLimitApiFactory.DevelopmentOrigin);
    }
}

/// <summary>
/// The production CORS policy, which allows only the configured origins, also exposes Retry-After.
/// </summary>
public class RateLimitingProductionTests : WebApplicationTest<LowRateLimitProductionApiFactory, Program>
{
    [Test]
    public async Task RequestOverTheLimit_FromAllowedOrigin_ExposesRetryAfter()
    {
        using var client = Factory.CreateClient();
        await RateLimitingAssertions.CrossOrigin429ExposesRetryAfterAsync(client, LowRateLimitProductionApiFactory.AllowedOrigin);
    }
}

/// <summary>
/// With HEALTH_PORT set, as Infra sets it, the health checks are middleware on that port, ahead of the rate limiter.
/// </summary>
public class RateLimitingHealthPortTests : WebApplicationTest<LowRateLimitHealthPortApiFactory, Program>
{
    [Test]
    [Arguments("/alive")]
    [Arguments("/health")]
    public async Task HealthEndpointOnHealthPort_AfterTheApiLimitIsUsedUp_StillAnswers(string path)
    {
        using var client = Factory.CreateClient();
        await LowRateLimitApiFactory.UseUpTheLimitAsync(client);
        using var limited = await client.GetAsync("/");
        await Assert.That(limited.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);

        client.DefaultRequestHeaders.Add(LowRateLimitApiFactory.LocalPortHeader, LowRateLimitHealthPortApiFactory.HealthPort);
        using var response = await client.GetAsync(path);

        // The health check ran and reported a status (the test database is unreachable, so /health may be Unhealthy).
        await Assert.That(await response.Content.ReadAsStringAsync()).IsIn(Enum.GetNames<HealthStatus>());
    }
}

internal static class RateLimitingAssertions
{
    public static async Task CrossOrigin429ExposesRetryAfterAsync(HttpClient client, string origin)
    {
        client.DefaultRequestHeaders.Add("Origin", origin);

        await LowRateLimitApiFactory.UseUpTheLimitAsync(client);

        using var response = await client.GetAsync("/");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);
        await Assert.That(response.Headers.GetValues("Access-Control-Allow-Origin")).Contains(origin);
        await Assert.That(response.Headers.GetValues("Access-Control-Expose-Headers")).Contains("Retry-After");
    }
}

/// <summary>
/// Lowers the rate limit to a few requests a minute. TestServer connections have no addresses, so test-only headers
/// stand in for the client's IP address and the port a connection arrived on.
/// </summary>
public class LowRateLimitApiFactory : TestWebApplicationFactory<Program>
{
    public const int PermitLimit = 3;
    public const string RemoteIpHeader = "X-Test-Remote-Ip";
    public const string LocalPortHeader = "X-Test-Local-Port";

    /// <summary>In Development the CORS policy allows any localhost origin.</summary>
    public const string DevelopmentOrigin = "http://localhost:5173";

    /// <summary>Makes <see cref="PermitLimit"/> requests, each of which must succeed.</summary>
    public static async Task UseUpTheLimitAsync(HttpClient client)
    {
        for (var i = 0; i < PermitLimit; i++)
        {
            using var allowed = await client.GetAsync("/");
            await Assert.That(allowed.StatusCode).IsEqualTo(HttpStatusCode.OK);
        }
    }

    protected virtual void AddConfiguration(IDictionary<string, string?> configuration)
    {
    }

    protected override void ConfigureStartupConfiguration(IConfigurationBuilder configurationBuilder)
    {
        var configuration = new Dictionary<string, string?>
        {
            ["ConnectionStrings:Database"] = "Server=localhost;Database=MinimalApiTests;TrustServerCertificate=True",
            ["Auth:SigningKey"] = "ThisIsATestSigningKeyAtLeast32CharactersLong",
            ["RateLimiting:PermitLimit"] = PermitLimit.ToString(CultureInfo.InvariantCulture),
            ["RateLimiting:Window"] = "00:01:00",
        };
        AddConfiguration(configuration);
        configurationBuilder.AddInMemoryCollection(configuration);
    }

    protected override void ConfigureWebHost(IWebHostBuilder builder)
    {
        base.ConfigureWebHost(builder);
        builder.ConfigureServices(services => services.AddTransient<IStartupFilter, ConnectionFromHeaders>());
    }

    private sealed class ConnectionFromHeaders : IStartupFilter
    {
        public Action<IApplicationBuilder> Configure(Action<IApplicationBuilder> next) => app =>
        {
            app.Use((context, nextMiddleware) =>
            {
                if (IPAddress.TryParse(context.Request.Headers[RemoteIpHeader], out var remoteIp))
                {
                    context.Connection.RemoteIpAddress = remoteIp;
                }

                if (int.TryParse(context.Request.Headers[LocalPortHeader], out var localPort))
                {
                    context.Connection.LocalPort = localPort;
                }

                return nextMiddleware(context);
            });
            next(app);
        };
    }
}

/// <summary>Also sets HEALTH_PORT.</summary>
public sealed class LowRateLimitHealthPortApiFactory : LowRateLimitApiFactory
{
    public const string HealthPort = "8081";

    protected override void AddConfiguration(IDictionary<string, string?> configuration) =>
        configuration[Microsoft.Extensions.Hosting.Extensions.HealthPortKey] = HealthPort;
}

/// <summary>Runs in Production, where the CORS policy allows only the configured origins.</summary>
public sealed class LowRateLimitProductionApiFactory : LowRateLimitApiFactory
{
    public const string AllowedOrigin = "https://app.example.test";

    protected override void AddConfiguration(IDictionary<string, string?> configuration) =>
        configuration["AllowedOrigins:0"] = AllowedOrigin;

    protected override void ConfigureWebHost(IWebHostBuilder builder)
    {
        base.ConfigureWebHost(builder);
        builder.UseEnvironment(Environments.Production);
    }
}
