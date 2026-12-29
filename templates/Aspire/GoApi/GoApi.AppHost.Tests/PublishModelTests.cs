using Aspire.Hosting;

namespace GoApi.AppHost.Tests;

/// <summary>
/// Checks the app model that <c>aspire publish</c> and <c>aspire deploy</c> use.
/// Nothing starts, so these tests need no Docker, Go or Azure.
/// </summary>
public class PublishModelTests
{
    [Test]
    public async Task ApiMigratesAtStartupAndVerifiesTlsWhenPublished()
    {
        // Builds the publish-mode model only; nothing is published or written to disk.
        var builder = await DistributedApplicationTestingBuilder.CreateAsync<Projects.GoApi_AppHost>(["--operation", "publish"]);
        await Assert.That(builder.ExecutionContext.IsPublishMode).IsTrue();
        await using var app = await builder.BuildAsync();

        var model = app.Services.GetRequiredService<DistributedApplicationModel>();

        // No separate migration step is deployed: nothing would run it.
        await Assert.That(model.Resources.Any(r => r.Name == "goapi-migrate")).IsFalse();

        var api = model.Resources.Single(r => r.Name == "goapi-api");
        var context = new EnvironmentCallbackContext(builder.ExecutionContext);
        foreach (var callback in api.Annotations.OfType<EnvironmentCallbackAnnotation>())
        {
            await callback.Callback(context);
        }

        await Assert.That(context.EnvironmentVariables["MIGRATE_ON_STARTUP"]).IsEqualTo("true");
        // The rate limiter reads the client IP the Container Apps ingress adds to X-Forwarded-For.
        await Assert.That(context.EnvironmentVariables["TRUST_FORWARDED_FOR"]).IsEqualTo("true");
        var databaseUrl = (ReferenceExpression)context.EnvironmentVariables["DATABASE_URL"];
        await Assert.That(databaseUrl.ValueExpression).EndsWith("?sslmode=verify-full");

        // The API reference page loads its script from a public CDN; it's for local runs only.
        await Assert.That(context.EnvironmentVariables.ContainsKey("API_REFERENCE")).IsFalse();
    }
}
