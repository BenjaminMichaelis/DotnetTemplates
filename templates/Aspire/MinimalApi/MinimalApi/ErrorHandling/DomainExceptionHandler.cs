using Microsoft.AspNetCore.Diagnostics;
using Microsoft.AspNetCore.Mvc;

using MinimalApi.Core;

namespace MinimalApi.ErrorHandling;

/// <summary>
/// Maps the domain's own exceptions (<see cref="NotFoundException"/>, <see cref="ConflictException"/>,
/// <see cref="ForbiddenException"/>) to their status codes, with their messages as the problem detail.
/// Writes RFC 9457 ProblemDetails responses via IProblemDetailsService so the error shape is consistent with
/// UseExceptionHandler() for all other errors.
/// </summary>
/// <remarks>
/// Registered with AddExceptionHandler and run by UseExceptionHandler(). Only these types are mapped. Framework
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
        int? statusCode = exception switch
        {
            NotFoundException => StatusCodes.Status404NotFound,
            ConflictException => StatusCodes.Status409Conflict,
            ForbiddenException => StatusCodes.Status403Forbidden,
            _ => null,
        };

        if (statusCode is not { } status)
        {
            return false;
        }

        if (exception is ForbiddenException)
        {
            LogForbidden(logger, exception.Message);
        }

        httpContext.Response.StatusCode = status;
        return await problemDetailsService.TryWriteAsync(new ProblemDetailsContext
        {
            HttpContext = httpContext,
            Exception = exception,
            ProblemDetails = new ProblemDetails
            {
                Status = status,
                Detail = exception.Message,
            },
        });
    }

    [LoggerMessage(Level = LogLevel.Warning, Message = "Forbidden: {Message}")]
    private static partial void LogForbidden(ILogger logger, string message);
}
