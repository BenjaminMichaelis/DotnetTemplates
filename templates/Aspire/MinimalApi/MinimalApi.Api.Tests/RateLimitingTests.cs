using System.Text.Json;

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

        await UseUpTheLimitAsync(client);

        using var response = await client.GetAsync("/");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);
        await Assert.That(response.Headers.RetryAfter?.Delta).IsNotNull();
        await Assert.That(response.Headers.RetryAfter!.Delta!.Value).IsGreaterThan(TimeSpan.Zero);
        await Assert.That(response.Content.Headers.ContentType?.MediaType).IsEqualTo("application/problem+json");

        using var content = JsonDocument.Parse(await response.Content.ReadAsStringAsync());
        await Assert.That(content.RootElement.GetProperty("status").GetInt32()).IsEqualTo((int)HttpStatusCode.TooManyRequests);
    }

    [Test]
    public async Task RequestOverTheLimit_FromAllowedOrigin_ExposesRetryAfter()
    {
        using var client = Factory.CreateClient();
        client.DefaultRequestHeaders.Add("Origin", "http://localhost:5173");

        await UseUpTheLimitAsync(client);

        using var response = await client.GetAsync("/");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.TooManyRequests);
        await Assert.That(response.Headers.GetValues("Access-Control-Allow-Origin")).Contains("http://localhost:5173");
        await Assert.That(response.Headers.GetValues("Access-Control-Expose-Headers")).Contains("Retry-After");
    }

    [Test]
    [Arguments("/alive")]
    [Arguments("/health")]
    public async Task HealthEndpoints_AreNotRateLimited(string path)
    {
        using var client = Factory.CreateClient();

        for (var i = 0; i <= LowRateLimitApiFactory.PermitLimit; i++)
        {
            using var response = await client.GetAsync(path);
            await Assert.That(response.StatusCode).IsNotEqualTo(HttpStatusCode.TooManyRequests);
        }
    }
    private static async Task UseUpTheLimitAsync(HttpClient client)
    {
        for (var i = 0; i < LowRateLimitApiFactory.PermitLimit; i++)
        {
            using var allowed = await client.GetAsync("/");
            await Assert.That(allowed.StatusCode).IsEqualTo(HttpStatusCode.OK);
        }
    }
}

/// <summary>Lowers the rate limit to a few requests a minute.</summary>
public sealed class LowRateLimitApiFactory : TestWebApplicationFactory<Program>
{
    public const int PermitLimit = 3;

    protected override void ConfigureStartupConfiguration(IConfigurationBuilder configurationBuilder)
    {
        configurationBuilder.AddInMemoryCollection(new Dictionary<string, string?>
        {
            ["ConnectionStrings:Database"] = "Server=localhost;Database=MinimalApiTests;TrustServerCertificate=True",
            ["Auth:SigningKey"] = "ThisIsATestSigningKeyAtLeast32CharactersLong",
            ["RateLimiting:PermitLimit"] = PermitLimit.ToString(System.Globalization.CultureInfo.InvariantCulture),
            ["RateLimiting:Window"] = "00:01:00",
        });
    }
}
