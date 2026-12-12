using Aspire.Hosting.Testing;

using TUnit.Aspire;

namespace AspireApp.Aspire.Tests;

/// <summary>
/// Integration tests for the AspireApp AppHost.
/// These tests validate that the distributed application components start correctly
/// and respond to HTTP requests through the orchestrated host.
/// </summary>
[ClassDataSource<AppFixture>(Shared = SharedType.PerTestSession)]
public class AppHostIntegrationTests(AppFixture fixture)
{
    /// <summary>
    /// Verifies that the backend is reachable through Aspire orchestration.
    /// The liveness endpoint proves HTTP reachability without coupling the test to database readiness checks.
    /// </summary>
    [Test]
    public async Task BackendAliveEndpointReturnsSuccess()
    {
        using var client = fixture.CreateHttpClient("AspireApp-backend", "http");

        using var response = await client.GetAsync("/alive");

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.OK);
    }

    /// <summary>
    /// Verifies that the backend serves the SignalR room hub the web app connects to for live updates.
    /// A successful negotiate proves the hub is registered and mapped at the path the client uses.
    /// </summary>
    [Test]
    public async Task RoomHubNegotiateReturnsSuccess()
    {
        using var client = fixture.CreateHttpClient("AspireApp-backend", "http");

        using var response = await client.PostAsync("/hubs/room/negotiate?negotiateVersion=1", content: null);

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.OK);
    }

    /// <summary>
    /// Verifies that the AppHost can resolve the database connection string.
    /// This validates that resource orchestration and connection string injection are configured correctly.
    /// </summary>
    [Test]
    public async Task DatabaseConnectionStringIsConfigured()
    {
        var connectionString = await fixture.App.GetConnectionStringAsync("AspireApp-db");
        await Assert.That(connectionString).IsNotNull().And.IsNotEmpty();
    }
}
