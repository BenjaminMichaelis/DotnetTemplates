using Microsoft.AspNetCore.Diagnostics;
using Microsoft.AspNetCore.Mvc;

using MinimalApi.Core;

namespace MinimalApi.ErrorHandling;

/// <summary>
/// Maps the domain's own exceptions (<see cref="DomainException"/>) to their status codes, with their messages as the
/// problem detail.
/// Writes RFC 9457 ProblemDetails responses via IProblemDetailsService so the error shape is consistent with
/// UseExceptionHandler() for all other errors.
/// </summary>
/// <remarks>
/// Registered with AddExceptionHandler and run by UseExceptionHandler(). Only domain exceptions are mapped. Framework
/// exceptions such as <see cref="InvalidOperationException"/> are thrown by EF Core, DI and ASP.NET Core for
/// server-side faults, so mapping them would report bugs as the client's fault and expose internal messages; this
/// handler returns false for them and UseExceptionHandler() writes a logged 500 with no details.
/// UseExceptionHandler() doesn't log the exceptions this handler handles (its default SuppressDiagnosticsCallback),
/// as they are expected outcomes, not faults.
/// </remarks>
public sealed partial class DomainExceptionHandler(
    ILogger<DomainExceptionHandler> logger,
    IProblemDetailsService problemDetailsService) : IExceptionHandler
{
    public async ValueTask<bool> TryHandleAsync(HttpContext httpContext, Exception exception, CancellationToken cancellationToken)
    {
        if (exception is not DomainException domainException)
        {
            return false;
        }

        if (domainException is ForbiddenException)
        {
            LogForbidden(logger, domainException.Message);
        }

        var statusCode = GetStatusCode(domainException);
        httpContext.Response.StatusCode = statusCode;
        return await problemDetailsService.TryWriteAsync(new ProblemDetailsContext
        {
            HttpContext = httpContext,
            Exception = domainException,
            ProblemDetails = new ProblemDetails
            {
                Status = statusCode,
                Detail = domainException.Message,
            },
        });
    }

    // No discard arm: DomainException is closed, so the compiler warns here if a derived type isn't mapped.
    private static int GetStatusCode(DomainException exception) => exception switch
    {
        NotFoundException => StatusCodes.Status404NotFound,
        ConflictException => StatusCodes.Status409Conflict,
        ForbiddenException => StatusCodes.Status403Forbidden,
    };

    [LoggerMessage(Level = LogLevel.Warning, Message = "Forbidden: {Message}")]
    private static partial void LogForbidden(ILogger logger, string message);
}
