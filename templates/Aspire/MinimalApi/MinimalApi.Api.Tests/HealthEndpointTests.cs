using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Hosting;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Diagnostics.HealthChecks;
using Microsoft.Extensions.Options;

using MinimalApi.Core;

using TUnit.AspNetCore;

namespace MinimalApi.Api.Tests;

/// <summary>
/// With HEALTH_PORT set (as Infra sets it), the health endpoints answer only connections to that port, so they aren't
/// reachable through the public ingress.
/// </summary>
public class HealthEndpointTests : WebApplicationTest<HealthPortApiFactory, Program>
{
    [Test]
    [Arguments("/health")]
    [Arguments("/alive")]
    public async Task HealthEndpoints_RequestOnAnotherPort_AnswerLikeAnUnmappedPath(string path)
    {
        using var client = Factory.CreateClient();

        using var response = await client.GetAsync(path);
        using var unmapped = await client.GetAsync("/no-such-path");

        await Assert.That(response.StatusCode).IsEqualTo(unmapped.StatusCode);
        await Assert.That(response.StatusCode).IsNotEqualTo(HttpStatusCode.OK);
    }

    [Test]
    public async Task DatabaseHealthCheck_InHealthNotAliveAndBounded()
    {
        // /health (the startup probe) checks the database; /alive (liveness, readiness) doesn't, so a database outage
        // doesn't restart a running app.
        var options = Factory.Services.GetRequiredService<IOptions<HealthCheckServiceOptions>>().Value;

        var database = options.Registrations.SingleOrDefault(r => r.Name == DependencyInjection.DatabaseHealthCheckName);

        await Assert.That(database).IsNotNull();
        await Assert.That(database!.Tags.Contains("live")).IsFalse();
        await Assert.That(database.Timeout).IsEqualTo(DependencyInjection.DatabaseHealthCheckTimeout);
    }

    [Test]
    public async Task Alive_RequestOnHealthPort_ReturnsOk()
    {
        using var client = Factory.CreateClient();
        client.DefaultRequestHeaders.Add(HealthPortApiFactory.LocalPortHeader, HealthPortApiFactory.HealthPort);

        using var response = await client.GetAsync("/alive");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.OK);
    }
}

/// <summary>
/// Sets HEALTH_PORT. TestServer connections have no local port, so a test-only header stands in for the port a
/// connection arrived on.
/// </summary>
public sealed class HealthPortApiFactory : TestWebApplicationFactory<Program>
{
    public const string HealthPort = "8081";
    public const string LocalPortHeader = "X-Test-Local-Port";

    protected override void ConfigureStartupConfiguration(IConfigurationBuilder configurationBuilder)
    {
        configurationBuilder.AddInMemoryCollection(new Dictionary<string, string?>
        {
            ["ConnectionStrings:Database"] = "Server=localhost;Database=MinimalApiTests;TrustServerCertificate=True",
            ["Auth:SigningKey"] = "ThisIsATestSigningKeyAtLeast32CharactersLong",
            [Microsoft.Extensions.Hosting.Extensions.HealthPortKey] = HealthPort,
        });
    }

    protected override void ConfigureWebHost(IWebHostBuilder builder)
    {
        base.ConfigureWebHost(builder);
        builder.ConfigureServices(services => services.AddTransient<IStartupFilter, LocalPortFromHeader>());
    }

    private sealed class LocalPortFromHeader : IStartupFilter
    {
        public Action<IApplicationBuilder> Configure(Action<IApplicationBuilder> next) => app =>
        {
            app.Use((context, nextMiddleware) =>
            {
                if (int.TryParse(context.Request.Headers[LocalPortHeader], out var port))
                {
                    context.Connection.LocalPort = port;
                }

                return nextMiddleware(context);
            });
            next(app);
        };
    }
}
