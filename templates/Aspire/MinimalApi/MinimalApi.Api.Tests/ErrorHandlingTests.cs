using System.Collections.Concurrent;
using System.Text.Json;

using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.TestHost;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.DependencyInjection.Extensions;
using Microsoft.Extensions.Logging;

using MinimalApi.Core;
using MinimalApi.Core.QA;
using MinimalApi.Data;

using TUnit.AspNetCore;

namespace MinimalApi.Api.Tests;

/// <summary>
/// Errors reach the client as RFC 9457 problem details: the domain's own exceptions with their status and message, any
/// other exception as a logged 500 that reveals nothing internal, and empty-body errors such as an unmatched route
/// with a problem details body.
/// </summary>
public class ErrorHandlingTests : WebApplicationTest<ErrorHandlingApiFactory, Program>
{
    private const string ProblemJson = "application/problem+json";

    [Test]
    public async Task NotFoundException_Returns404ProblemDetailsWithMessage()
    {
        using var response = await GetRoomThatThrowsAsync(ThrowingRoomService.NotFoundId);

        await AssertProblemAsync(response, HttpStatusCode.NotFound, ThrowingRoomService.NotFoundMessage);
    }

    [Test]
    public async Task ConflictException_Returns409ProblemDetailsWithMessage()
    {
        using var response = await GetRoomThatThrowsAsync(ThrowingRoomService.ConflictId);

        await AssertProblemAsync(response, HttpStatusCode.Conflict, ThrowingRoomService.ConflictMessage);
    }

    [Test]
    public async Task ForbiddenException_Returns403ProblemDetailsWithMessageAndLogsWarning()
    {
        using var response = await GetRoomThatThrowsAsync(ThrowingRoomService.ForbiddenId);

        await AssertProblemAsync(response, HttpStatusCode.Forbidden, ThrowingRoomService.ForbiddenMessage);
        await Assert.That(Logs.Any(e =>
            e.Level == LogLevel.Warning && e.Message.Contains(ThrowingRoomService.ForbiddenMessage, StringComparison.Ordinal)))
            .IsTrue();
    }

    [Test]
    public async Task UnhandledException_Returns500WithoutDetailsAndIsLogged()
    {
        using var response = await GetRoomThatThrowsAsync(ThrowingRoomService.UnhandledId);

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.InternalServerError);
        await Assert.That(response.Content.Headers.ContentType?.MediaType).IsEqualTo(ProblemJson);

        var body = await response.Content.ReadAsStringAsync();
        await Assert.That(body).DoesNotContain(ThrowingRoomService.UnhandledMessage);
        await Assert.That(body).DoesNotContain(nameof(InvalidOperationException));

        using var problem = JsonDocument.Parse(body);
        await Assert.That(problem.RootElement.GetProperty("status").GetInt32()).IsEqualTo(500);
        await Assert.That(problem.RootElement.TryGetProperty("detail", out _)).IsFalse();
        await Assert.That(problem.RootElement.GetProperty("traceId").GetString()).IsNotNull().And.IsNotEmpty();

        // .NET 10+ suppresses UseExceptionHandler()'s error log only for exceptions an IExceptionHandler handles, so a
        // fault no handler takes must still be logged.
        await Assert.That(Logs.Any(e =>
            e.Level == LogLevel.Error && e.Exception?.Message == ThrowingRoomService.UnhandledMessage))
            .IsTrue();
    }

    [Test]
    public async Task HandledException_IsNotLoggedAsError()
    {
        using var response = await GetRoomThatThrowsAsync(ThrowingRoomService.ConflictId);

        await Assert.That(response.StatusCode).IsEqualTo(HttpStatusCode.Conflict);
        await Assert.That(Logs.Any(e =>
            e.Level >= LogLevel.Error && e.Exception?.Message == ThrowingRoomService.ConflictMessage))
            .IsFalse();
    }

    [Test]
    public async Task UnmatchedRoute_Returns404ProblemDetails()
    {
        using var client = Factory.CreateClient();

        using var response = await client.GetAsync("/no-such-path");

        await AssertProblemAsync(response, HttpStatusCode.NotFound, expectedDetail: null);
    }

    [Test]
    public async Task UnmatchedMethod_Returns405ProblemDetails()
    {
        using var client = Factory.CreateClient();

        using var response = await client.DeleteAsync("/");

        await AssertProblemAsync(response, HttpStatusCode.MethodNotAllowed, expectedDetail: null);
    }

    private IReadOnlyCollection<CapturedLogEntry> Logs => Factory.Services.GetRequiredService<CapturingLoggerProvider>().Entries;

    private async Task<HttpResponseMessage> GetRoomThatThrowsAsync(Guid id)
    {
        using var client = Factory.CreateClient();
        return await client.GetAsync($"/api/rooms/{id}");
    }

    private static async Task AssertProblemAsync(HttpResponseMessage response, HttpStatusCode expectedStatus, string? expectedDetail)
    {
        await Assert.That(response.StatusCode).IsEqualTo(expectedStatus);
        await Assert.That(response.Content.Headers.ContentType?.MediaType).IsEqualTo(ProblemJson);

        using var problem = JsonDocument.Parse(await response.Content.ReadAsStringAsync());
        await Assert.That(problem.RootElement.GetProperty("status").GetInt32()).IsEqualTo((int)expectedStatus);
        if (expectedDetail is not null)
        {
            await Assert.That(problem.RootElement.GetProperty("detail").GetString()).IsEqualTo(expectedDetail);
        }
    }
}

/// <summary>Swaps IRoomService for one that throws, and captures log entries (resolve CapturingLoggerProvider).</summary>
public sealed class ErrorHandlingApiFactory : TestWebApplicationFactory<Program>
{
    protected override void ConfigureStartupConfiguration(IConfigurationBuilder configurationBuilder)
    {
        configurationBuilder.AddInMemoryCollection(new Dictionary<string, string?>
        {
            ["ConnectionStrings:Database"] = "Server=localhost;Database=MinimalApiTests;TrustServerCertificate=True",
            ["Auth:SigningKey"] = "ThisIsATestSigningKeyAtLeast32CharactersLong"
        });
    }

    protected override void ConfigureWebHost(IWebHostBuilder builder)
    {
        base.ConfigureWebHost(builder);
        builder.ConfigureTestServices(services =>
        {
            services.Replace(ServiceDescriptor.Scoped<IRoomService, ThrowingRoomService>());
            services.AddSingleton<CapturingLoggerProvider>();
            services.AddSingleton<ILoggerProvider>(sp => sp.GetRequiredService<CapturingLoggerProvider>());
        });
    }
}

/// <summary>GetRoomByIdAsync throws a different exception for each of the well-known ids.</summary>
internal sealed class ThrowingRoomService : IRoomService
{
    public static readonly Guid NotFoundId = new("00000000-0000-0000-0000-000000000404");
    public static readonly Guid ConflictId = new("00000000-0000-0000-0000-000000000409");
    public static readonly Guid ForbiddenId = new("00000000-0000-0000-0000-000000000403");
    public static readonly Guid UnhandledId = new("00000000-0000-0000-0000-000000000500");

    public const string NotFoundMessage = "Room not found (test).";
    public const string ConflictMessage = "Room conflict (test).";
    public const string ForbiddenMessage = "Room forbidden (test).";
    public const string UnhandledMessage = "Internal connection string details (test).";

    public Task<Room?> GetRoomByIdAsync(Guid id) => throw (id switch
    {
        _ when id == NotFoundId => new NotFoundException(NotFoundMessage),
        _ when id == ConflictId => new ConflictException(ConflictMessage),
        _ when id == ForbiddenId => new ForbiddenException(ForbiddenMessage),
        _ => (Exception)new InvalidOperationException(UnhandledMessage),
    });

    public Task<IEnumerable<Room>> GetAllRoomsAsync() => throw new NotSupportedException();
    public Task<IEnumerable<Room>> GetRoomsByUserIdAsync(string userId) => throw new NotSupportedException();
    public Task<Room?> GetRoomByFriendlyNameAsync(string friendlyName) => throw new NotSupportedException();
    public Task<Room> CreateRoomAsync(string friendlyName, string userId, CancellationToken cancellationToken) => throw new NotSupportedException();
    public Task SetCurrentQuestionAsync(Guid roomId, Guid? questionId, string userId, CancellationToken cancellationToken) => throw new NotSupportedException();
    public Task DeleteRoomAsync(Guid roomId, string userId, CancellationToken cancellationToken) => throw new NotSupportedException();
}

public sealed record CapturedLogEntry(string Category, LogLevel Level, string Message, Exception? Exception);

public sealed class CapturingLoggerProvider : ILoggerProvider
{
    private readonly ConcurrentQueue<CapturedLogEntry> _entries = new();

    public IReadOnlyCollection<CapturedLogEntry> Entries => _entries;

    public ILogger CreateLogger(string categoryName) => new CapturingLogger(categoryName, _entries);

    public void Dispose()
    {
    }

    private sealed class CapturingLogger(string category, ConcurrentQueue<CapturedLogEntry> entries) : ILogger
    {
        public IDisposable? BeginScope<TState>(TState state) where TState : notnull => null;

        public bool IsEnabled(LogLevel logLevel) => logLevel != LogLevel.None;

        public void Log<TState>(LogLevel logLevel, EventId eventId, TState state, Exception? exception, Func<TState, Exception?, string> formatter) =>
            entries.Enqueue(new CapturedLogEntry(category, logLevel, formatter(state, exception), exception));
    }
}
