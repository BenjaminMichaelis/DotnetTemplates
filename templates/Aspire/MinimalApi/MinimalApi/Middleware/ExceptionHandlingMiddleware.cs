using Microsoft.AspNetCore.Mvc;

using MinimalApi.Core;

namespace MinimalApi.Middleware;

/// <summary>
/// Maps the domain's own exceptions (<see cref="NotFoundException"/>, <see cref="ConflictException"/>,
/// <see cref="ForbiddenException"/>) to their status codes, with their messages as the problem detail.
/// Writes RFC 9457 ProblemDetails responses via IProblemDetailsService so the error shape is consistent with
/// UseExceptionHandler() for all other errors.
/// </summary>
/// <remarks>
/// Only these types are mapped. Framework exceptions such as <see cref="InvalidOperationException"/> are thrown by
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
        catch (NotFoundException ex)
        {
            await WriteProblemDetailsAsync(context, ex, StatusCodes.Status404NotFound);
        }
        catch (ConflictException ex)
        {
            await WriteProblemDetailsAsync(context, ex, StatusCodes.Status409Conflict);
        }
        catch (ForbiddenException ex)
        {
            LogForbidden(logger, ex.Message);
            await WriteProblemDetailsAsync(context, ex, StatusCodes.Status403Forbidden);
        }
    }

    private async Task WriteProblemDetailsAsync(HttpContext context, Exception exception, int statusCode)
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
