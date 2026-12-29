using System.Globalization;
using System.Threading.RateLimiting;

using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Microsoft.AspNetCore.Mvc;
using Microsoft.AspNetCore.RateLimiting;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Options;

namespace Microsoft.Extensions.Hosting;

/// <summary>
/// The default per-client-IP request limit, bound from the <c>RateLimiting</c> configuration section.
/// </summary>
public sealed class RateLimitingOptions
{
    public const string SectionName = "RateLimiting";

    /// <summary>Requests one client IP address may make in each <see cref="Window"/>.</summary>
    public int PermitLimit { get; set; } = 100;

    /// <summary>The fixed window the <see cref="PermitLimit"/> applies to.</summary>
    public TimeSpan Window { get; set; } = TimeSpan.FromSeconds(10);
}

// A global fixed-window limiter partitioned by client IP address, so one client can't exhaust the API for everyone
// (OWASP API4: unrestricted resource consumption). Requests over the limit get 429 Too Many Requests with a
// Retry-After header and a problem details body. Call app.UseRateLimiter() in the request pipeline; endpoints that
// call DisableRateLimiting() (the health checks) aren't limited.
// https://learn.microsoft.com/aspnet/core/performance/rate-limit
public static class RateLimitingExtensions
{
    extension<TBuilder>(TBuilder builder) where TBuilder : IHostApplicationBuilder
    {
        public TBuilder AddDefaultRateLimiting()
        {
            builder.Services.AddOptions<RateLimitingOptions>()
                .BindConfiguration(RateLimitingOptions.SectionName)
                .Validate(options => options.PermitLimit > 0, $"{RateLimitingOptions.SectionName}:{nameof(RateLimitingOptions.PermitLimit)} must be greater than 0.")
                .Validate(options => options.Window > TimeSpan.Zero, $"{RateLimitingOptions.SectionName}:{nameof(RateLimitingOptions.Window)} must be greater than 0.")
                .ValidateOnStart();

            builder.Services.AddRateLimiter(options =>
            {
                options.RejectionStatusCode = StatusCodes.Status429TooManyRequests;
                options.OnRejected = WriteRejectionAsync;
            });

            builder.Services.AddOptions<RateLimiterOptions>()
                .Configure<IOptions<RateLimitingOptions>>((options, settings) =>
                {
                    var limits = settings.Value;
                    options.GlobalLimiter = PartitionedRateLimiter.Create<HttpContext, string>(context =>
                        RateLimitPartition.GetFixedWindowLimiter(
                            // Behind a reverse proxy this is the proxy's address unless forwarded headers are
                            // processed first (see the README), and then every client shares one partition.
                            context.Connection.RemoteIpAddress?.ToString() ?? "unknown",
                            _ => new FixedWindowRateLimiterOptions
                            {
                                PermitLimit = limits.PermitLimit,
                                Window = limits.Window,
                                QueueLimit = 0,
                                AutoReplenishment = true,
                            }));
                });

            return builder;
        }
    }

    private static async ValueTask WriteRejectionAsync(OnRejectedContext context, CancellationToken cancellationToken)
    {
        var httpContext = context.HttpContext;
        httpContext.Response.StatusCode = StatusCodes.Status429TooManyRequests;

        if (context.Lease.TryGetMetadata(MetadataName.RetryAfter, out var retryAfter))
        {
            httpContext.Response.Headers.RetryAfter =
                ((long)Math.Ceiling(retryAfter.TotalSeconds)).ToString(NumberFormatInfo.InvariantInfo);
        }

        var problemDetails = new ProblemDetails
        {
            Status = StatusCodes.Status429TooManyRequests,
            Title = "Too many requests",
            Detail = "The request rate limit was exceeded. Retry after the time in the Retry-After header.",
        };

        if (httpContext.RequestServices.GetService<IProblemDetailsService>() is { } problemDetailsService
            && await problemDetailsService.TryWriteAsync(new ProblemDetailsContext
            {
                HttpContext = httpContext,
                ProblemDetails = problemDetails,
            }))
        {
            return;
        }

        // The problem details writers decline when the client's Accept header doesn't allow JSON (Accept: text/plain,
        // say); write the problem details anyway so a 429 never has an empty body.
        await httpContext.Response.WriteAsJsonAsync(problemDetails, options: null, contentType: "application/problem+json", cancellationToken);
    }
}
