using TUnit.Aspire;

namespace GoApi.AppHost.Tests;

/// <summary>
/// Starts the whole AppHost once per test session: PostgreSQL, the migrations and the Go API.
/// The Go service runs with <c>go run</c>, so Go must be installed, and Docker or Podman must be running.
/// </summary>
public class AppHostFixture : AspireFixture<Projects.GoApi_AppHost>
{
    /// <summary>
    /// A throwaway database: no persistent container and no shared data volume,
    /// so tests never touch the database your own <c>aspire run</c> uses.
    /// </summary>
    protected override string[] Args => ["--EphemeralDatabase=true"];

    /// <summary>
    /// The first run compiles the Go service and pulls the PostgreSQL image.
    /// </summary>
    protected override TimeSpan ResourceTimeout => TimeSpan.FromMinutes(5);

    /// <summary>
    /// Wait only for resources that report Healthy. goapi-migrate exits when it is done
    /// (Finished, never Healthy); goapi-api waits for it, so a failed migration fails here too.
    /// </summary>
    protected override ResourceWaitBehavior WaitBehavior => ResourceWaitBehavior.Named;

    protected override IEnumerable<string> ResourcesToWaitFor() => ["goapi-postgres", "goapi-api"];
}
