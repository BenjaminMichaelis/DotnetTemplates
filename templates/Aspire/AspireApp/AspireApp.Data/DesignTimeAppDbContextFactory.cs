using Microsoft.AspNetCore.Identity;
using Microsoft.EntityFrameworkCore;
using Microsoft.EntityFrameworkCore.Design;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.DependencyInjection;

namespace AspireApp.Data;

/// <summary>
/// Creates the context for EF Core tools. It lives next to the migrations so that every startup project
/// finds it, including the backend that <c>aspire publish</c> uses, without starting the application
/// (which needs a connection string and a signing key).
/// </summary>
public class DesignTimeAppDbContextFactory : IDesignTimeDbContextFactory<ApplicationDbContext>
{
    // Same value as ConnectionStrings.DatabaseKey in AspireApp.Core, which this project can't reference.
    private const string DatabaseKey = "Database";

    // Generating migrations, scripts and bundles needs no database, but Aspire's EF tool may still connect to
    // the configured one and apply migrations. Without a connection string, point at a server that can't exist.
    private const string UnreachableConnectionString =
        "Server=design-time.invalid;Database=DesignTime;Connect Timeout=1;ConnectRetryCount=0";

    public ApplicationDbContext CreateDbContext(string[] args)
    {
        var configuration = new ConfigurationBuilder()
            .AddEnvironmentVariables()
            .AddCommandLine(args)
            .Build();

        var connectionString = configuration.GetConnectionString(DatabaseKey)
            ?? UnreachableConnectionString;

        // Match runtime Identity options so migrations use the same schema.
        var services = new ServiceCollection();
        services.Configure<IdentityOptions>(options =>
            options.Stores.SchemaVersion = IdentitySchemaVersions.Version3);
        services.AddDbContext<ApplicationDbContext>(options => options.UseAzureSql(connectionString));
        return services.BuildServiceProvider().GetRequiredService<ApplicationDbContext>();
    }
}
