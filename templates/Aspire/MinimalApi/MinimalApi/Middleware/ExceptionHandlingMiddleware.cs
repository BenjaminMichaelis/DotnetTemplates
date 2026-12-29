using Microsoft.AspNetCore.Mvc;

using MinimalApi.Core;

namespace MinimalApi.Middleware;

/// <summary>
/// Maps the domain's own exceptions (<see cref="DomainException"/>) to their status codes, with their messages as the
/// problem detail.
/// Writes RFC 9457 ProblemDetails responses via IProblemDetailsService so the error shape is consistent with
/// UseExceptionHandler() for all other errors.
/// </summary>
/// <remarks>
/// Only domain exceptions are mapped. Framework exceptions such as <see cref="InvalidOperationException"/> are thrown by
/// EF Core, DI and ASP.NET Core for server-side faults, so mapping them would report bugs as the client's fault and
/// expose internal messages; they fall through to UseExceptionHandler() as a logged 500 with no details.
/// </remarks>
public partial class ExceptionHandlingMiddleware(
    RequestDelegate next,
    ILogger<ExceptionHandlingMiddleware> logger,
    IProblemDetailsService problemDetailsService)
{
    public async Task InvokeAsync(HttpContext context)
    {
        try
        {
            await next(context);
        }
        catch (DomainException ex)
        {
            if (ex is ForbiddenException)
            {
                LogForbidden(logger, ex.Message);
            }

            await WriteProblemDetailsAsync(context, ex, GetStatusCode(ex));
        }
    }

    // No discard arm: DomainException is closed, so the compiler warns here if a derived type isn't mapped.
    private static int GetStatusCode(DomainException exception) => exception switch
    {
        NotFoundException => StatusCodes.Status404NotFound,
        ConflictException => StatusCodes.Status409Conflict,
        ForbiddenException => StatusCodes.Status403Forbidden,
    };

    private async Task WriteProblemDetailsAsync(HttpContext context, DomainException exception, int statusCode)
    {
        context.Response.StatusCode = statusCode;
        await problemDetailsService.WriteAsync(new ProblemDetailsContext
        {
            HttpContext = context,
            Exception = exception,
            ProblemDetails = new ProblemDetails
            {
                Status = statusCode,
                Detail = exception.Message,
            },
        });
    }

    [LoggerMessage(Level = LogLevel.Warning, Message = "Forbidden: {Message}")]
    private static partial void LogForbidden(ILogger logger, string message);
}
