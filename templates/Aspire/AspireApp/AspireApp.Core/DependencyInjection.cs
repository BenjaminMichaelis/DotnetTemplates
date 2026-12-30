using AspireApp.Core.Hubs;
using AspireApp.Core.QA;
using AspireApp.Data;

using Microsoft.AspNetCore.Identity;
using Microsoft.EntityFrameworkCore;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.DependencyInjection.Extensions;
using Microsoft.Extensions.Diagnostics.HealthChecks;
using Microsoft.Extensions.Hosting;

namespace AspireApp.Core;

public static class DependencyInjection
{
    /// <summary>The name Aspire registers the database health check under (the context's type name).</summary>
    public const string DatabaseHealthCheckName = nameof(ApplicationDbContext);

    /// <summary>How long the database health check may take before it reports unhealthy.</summary>
    public static readonly TimeSpan DatabaseHealthCheckTimeout = TimeSpan.FromSeconds(5);

    extension<TBuilder>(TBuilder builder) where TBuilder : IHostApplicationBuilder
    {
        public TBuilder AddDatabase()
        {
            var connectionString = builder.Configuration.GetConnectionString(ConnectionStrings.DatabaseKey)
                ?? throw new InvalidOperationException($"Connection string '{ConnectionStrings.DatabaseKey}' not found.");

            void BuildDbOptions(DbContextOptionsBuilder options)
            {
                options.UseAzureSql(connectionString);
            }
            builder.Services.AddDbContextFactory<ApplicationDbContext>(BuildDbOptions);
            builder.Services.AddDbContextPool<ApplicationDbContext>(BuildDbOptions);

            // Aspire's database health check, EF Core metrics and SqlClient tracing for the context registered above
            // (https://aspire.dev/integrations/databases/efcore/sql-server/sql-server-connect/).
            builder.EnrichSqlServerDbContext<ApplicationDbContext>(settings =>
            {
                // UseAzureSql already turns on EF Core's retrying execution strategy.
                settings.DisableRetry = true;
                // The Azure Monitor distro (ServiceDefaults) already instruments SqlClient; tracing it here too would
                // record each query twice.
                settings.DisableTracing = !string.IsNullOrEmpty(builder.Configuration["APPLICATIONINSIGHTS_CONNECTION_STRING"]);
            });
            // The check runs in /health (the startup probe; it isn't tagged "live", so /alive skips it). Bound it so a
            // retrying connection reports unhealthy instead of outlasting the probe's timeout (Infra container_app).
            builder.Services.PostConfigure<HealthCheckServiceOptions>(options =>
            {
                foreach (var registration in options.Registrations.Where(r => r.Name == DatabaseHealthCheckName))
                {
                    registration.Timeout = DatabaseHealthCheckTimeout;
                }
            });

            if (builder.Environment.IsDevelopment())
            {
                builder.Services.AddDatabaseDeveloperPageExceptionFilter();
            }

            builder.Services.AddIdentityCore<ApplicationUser>(options =>
            {
                options.SignIn.RequireConfirmedAccount = true;
                options.Stores.SchemaVersion = IdentitySchemaVersions.Version3;
            })
            .AddEntityFrameworkStores<ApplicationDbContext>()
            .AddSignInManager()
            .AddDefaultTokenProviders();

            return builder;
        }

        public TBuilder AddQAServices()
        {
            // Services read the time from TimeProvider instead of DateTimeOffset.UtcNow, so tests can substitute a
            // FakeTimeProvider (https://learn.microsoft.com/dotnet/standard/datetime/timeprovider-overview).
            // TryAdd keeps a TimeProvider registered earlier, such as the one AddAuthentication adds.
            builder.Services.TryAddSingleton(TimeProvider.System);
            builder.Services.AddSingleton<QuestionSubmissionThrottle>();
            builder.Services.AddScoped<IRoomService, RoomService>();
            builder.Services.AddScoped<IQuestionService, QuestionService>();

            // Live updates for the web app: the services raise room changes and RoomHub pushes them to clients.
            // Map the hub with app.MapHub<RoomHub>(RoomHub.Path).
            builder.Services.AddSignalR();
            builder.Services.AddSingleton<IRoomNotifier, RoomHubNotifier>();

            return builder;
        }
    }
}
