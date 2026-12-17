using TUnit.Aspire;

namespace GoApi.AppHost.Tests;

/// <summary>
/// End-to-end tests through the running AppHost. The Go tests in api/ cover the handlers
/// and queries in detail; these check that the pieces are wired together.
/// </summary>
[ClassDataSource<AppHostFixture>(Shared = SharedType.PerTestSession)]
public class AppHostTests(AppHostFixture fixture)
{
    [Test]
    public async Task HealthEndpointReturnsOk()
    {
        using var client = fixture.CreateHttpClient("goapi-api", "http");

        using var response = await client.GetAsync(new Uri("/health", UriKind.Relative));

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.OK);
    }

    [Test]
    public async Task ApiReferenceIsServedInLocalRuns()
    {
        using var client = fixture.CreateHttpClient("goapi-api", "http");

        using var response = await client.GetAsync(new Uri("/scalar", UriKind.Relative));

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.OK);
        await Assert.That(response.Content.Headers.ContentType?.MediaType).IsEqualTo("text/html");
    }

    [Test]
    public async Task MigrationsFinishSuccessfully()
    {
        var resourceEvent = await fixture.App.ResourceNotifications.WaitForResourceAsync(
            "goapi-migrate",
            e => KnownResourceStates.TerminalStates.Contains(e.Snapshot.State?.Text));

        await Assert.That(resourceEvent.Snapshot.ExitCode).IsEqualTo(0);
    }

    [Test]
    public async Task TodoCanBeCreatedReadAndDeleted()
    {
        using var client = fixture.CreateHttpClient("goapi-api", "http");

        using var created = await client.PostAsJsonAsync(
            new Uri("/api/todos", UriKind.Relative), new { title = "Written by the AppHost tests" });
        await Assert.That(created.StatusCode).IsEqualTo(HttpStatusCode.Created);
        var todo = await created.Content.ReadFromJsonAsync<Todo>();
        await Assert.That(todo).IsNotNull();
        await Assert.That(todo!.Title).IsEqualTo("Written by the AppHost tests");

        using var fetched = await client.GetAsync(new Uri($"/api/todos/{todo.Id}", UriKind.Relative));
        await Assert.That(fetched.StatusCode).IsEqualTo(HttpStatusCode.OK);

        using var deleted = await client.DeleteAsync(new Uri($"/api/todos/{todo.Id}", UriKind.Relative));
        await Assert.That(deleted.StatusCode).IsEqualTo(HttpStatusCode.NoContent);
    }

    private sealed record Todo(long Id, string Title, bool Completed);
}
