using System.Text;

using AspireApp.Core;
using AspireApp.Core.Hubs;
using AspireApp.Data;
using AspireApp.ErrorHandling;

//#if (applicationInsights)
using Azure.Monitor.OpenTelemetry.Profiler;

//#endif
using Microsoft.AspNetCore.Authentication.JwtBearer;
using Microsoft.AspNetCore.Identity;
using Microsoft.IdentityModel.Tokens;

using Scalar.AspNetCore;

var builder = WebApplication.CreateBuilder(args);

builder.AddServiceDefaults()
    .AddDatabase()
    .AddQAServices();

//#if (applicationInsights)
// The Azure Monitor OpenTelemetry Profiler (preview) captures CPU traces and uploads them to App Insights.
// It extends the UseAzureMonitor() pipeline in ServiceDefaults, so it only runs when
// APPLICATIONINSIGHTS_CONNECTION_STRING is set (auto-injected by Aspire in Azure).
if (!string.IsNullOrEmpty(builder.Configuration["APPLICATIONINSIGHTS_CONNECTION_STRING"]))
{
    builder.Services.AddOpenTelemetry().AddAzureMonitorProfiler();
}
//#endif

// Add services to the container.
builder.Services.AddControllers();
builder.Services.AddProblemDetails();
// Maps the domain exceptions (NotFound/Conflict/Forbidden) to 404/409/403 problem details. Any other exception
// falls through to UseExceptionHandler()'s logged 500, which carries a traceId but no exception details.
builder.Services.AddExceptionHandler<DomainExceptionHandler>();
builder.Services.AddOpenApi();

// Add CORS for cross-origin clients
builder.Services.AddCors(options =>
{
    options.AddPolicy("AllowedOrigins", policy =>
    {
        if (builder.Environment.IsDevelopment())
        {
            // In development, allow any localhost origin
            policy.SetIsOriginAllowed(origin => new Uri(origin).Host == "localhost")
                  .AllowAnyHeader()
                  .AllowAnyMethod()
                  .AllowCredentials()
                  // Lets browser clients read how long to wait after a 429 from the rate limiter.
                  .WithExposedHeaders("Retry-After");
        }
        else
        {
            // In production, restrict to specific origins from configuration
            var allowedOrigins = builder.Configuration.GetSection("AllowedOrigins").Get<string[]>()
                ?? ["https://yourdomain.com"];
            policy.WithOrigins(allowedOrigins)
                  .AllowAnyHeader()
                  .AllowAnyMethod()
                  .AllowCredentials()
                  // Lets browser clients read how long to wait after a 429 from the rate limiter.
                  .WithExposedHeaders("Retry-After");
        }
    });
});

builder.Services.AddAuthorization();

var signingKey = builder.Configuration["Auth:SigningKey"];
if (string.IsNullOrWhiteSpace(signingKey))
{
    throw new InvalidOperationException("Missing required configuration value 'Auth:SigningKey'.");
}

if (signingKey.Length < 32)
{
    throw new InvalidOperationException("Configuration value 'Auth:SigningKey' must be at least 32 characters.");
}

var authBuilder = builder.Services.AddAuthentication(options =>
{
    options.DefaultScheme = IdentityConstants.ApplicationScheme;
    options.DefaultSignInScheme = IdentityConstants.ExternalScheme;
});

authBuilder.AddIdentityCookies(options =>
{
    options.ApplicationCookie?.Configure(cookieOptions =>
    {
        cookieOptions.Cookie.SecurePolicy = CookieSecurePolicy.Always;

        if (builder.Environment.IsDevelopment())
        {
            // In development, clients may be cross-origin so we need SameSite=None
            cookieOptions.Cookie.SameSite = SameSiteMode.None;
        }
        else
        {
            // In production, clients are expected to be same-site (same eTLD+1),
            // so Lax cookies are sent on cross-origin fetch requests.
            // SameSite=None would be blocked by iOS Safari's ITP.
            cookieOptions.Cookie.SameSite = SameSiteMode.Lax;
        }
    });
});

authBuilder.AddJwtBearer(options =>
{
    options.TokenValidationParameters = new TokenValidationParameters
    {
        ValidateIssuer = true,
        ValidateAudience = true,
        ValidateLifetime = true,
        ValidateIssuerSigningKey = true,
        ValidIssuer = "AspireApp",
        ValidAudience = "AspireApp",
        IssuerSigningKey = new SymmetricSecurityKey(Encoding.UTF8.GetBytes(signingKey))
    };
});

// No-op email sender for now (can be replaced with real implementation)
builder.Services.AddScoped<IEmailSender<ApplicationUser>>(sp =>
    new NoOpEmailSender<ApplicationUser>());

var app = builder.Build();

app.MapDefaultEndpoints();

// Configure the HTTP request pipeline.
app.UseExceptionHandler();
// Gives empty-body error responses (unmatched route 404, 405, auth challenges) a problem details body.
app.UseStatusCodePages();

// Enable CORS
app.UseCors("AllowedOrigins");

if (app.Environment.IsDevelopment())
{
    app.MapOpenApi();
    app.MapScalarApiReference();
    app.UseMigrationsEndPoint();
}
else
{
    app.UseHsts();
    app.UseHttpsRedirection();
}

// Per-client-IP rate limit (AddDefaultRateLimiting in ServiceDefaults; limits in the "RateLimiting" configuration
// section). After UseCors so a 429 carries CORS headers the browser can read and preflights aren't counted, and after
// UseHsts/UseHttpsRedirection so a 429 still gets HSTS and plain HTTP is redirected rather than limited. Ahead of
// authentication so sign-in attempts count too. Behind a reverse proxy the client IP comes from forwarded headers;
// see the README.
app.UseRateLimiter();

app.UseAuthentication();
app.UseAuthorization();

app.MapGet("/", () => "API is running.");

app.MapControllers();
app.MapHub<RoomHub>(RoomHub.Path);

app.Run();

// Simple no-op email sender
internal sealed class NoOpEmailSender<TUser> : IEmailSender<TUser> where TUser : class
{
    public Task SendConfirmationLinkAsync(TUser user, string email, string confirmationLink) => Task.CompletedTask;
    public Task SendPasswordResetLinkAsync(TUser user, string email, string resetLink) => Task.CompletedTask;
    public Task SendPasswordResetCodeAsync(TUser user, string email, string resetCode) => Task.CompletedTask;
}

public partial class Program { }
