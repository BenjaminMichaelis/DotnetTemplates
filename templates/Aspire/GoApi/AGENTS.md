# Copilot instructions

This repository is set up to use Aspire. Aspire is an orchestrator for the entire application and will take care of configuring dependencies, building, and running the application. The resources that make up the application are defined in `GoApi.AppHost/AppHost.cs` including application code and external dependencies.

## General recommendations for working with Aspire
1. Before making any changes always run the apphost using `aspire run` and inspect the state of resources to make sure you are building from a known state.
1. Changes to the _AppHost.cs_ file will require a restart of the application to take effect.
2. Make changes incrementally and run the aspire application using the `aspire run` command to validate changes.
3. Use the Aspire MCP tools to check the status of resources and debug issues.

## Running the application
To run the application run the following command:

```
aspire run
```

If there is already an instance of the application running it will prompt to stop the existing instance. You only need to restart the application if code in `AppHost.cs` is changed, but if you experience problems it can be useful to reset everything to the starting state.

## Checking resources
To check the status of resources defined in the app model use the _list resources_ tool. This will show you the current state of each resource and if there are any issues. If a resource is not running as expected you can use the _execute resource command_ tool to restart it or perform other actions.

## Listing integrations
IMPORTANT! When a user asks you to add a resource to the app model you should first use the _list integrations_ tool to get a list of the current versions of all the available integrations. You should try to use the version of the integration which aligns with the version of the Aspire.Hosting.AppHost package. Some integration versions may have a preview suffix. Once you have identified the correct integration you should always use the _get integration docs_ tool to fetch the latest documentation for the integration and follow the links to get additional guidance.

## Debugging issues
IMPORTANT! Aspire is designed to capture rich logs and telemetry for all resources defined in the app model. Use the following diagnostic tools when debugging issues with the application before making changes to make sure you are focusing on the right things.

1. _list structured logs_; use this tool to get details about structured logs.
2. _list console logs_; use this tool to get details about console logs.
3. _list traces_; use this tool to get details about traces.
4. _list trace structured logs_; use this tool to get logs related to a trace

## Other Aspire MCP tools

1. _select apphost_; use this tool if working with multiple app hosts within a workspace.
2. _list apphosts_; use this tool to get details about active app hosts.

## Updating the app host
The user may request that you update the Aspire apphost. You can do this using the `aspire update` command. This will update the apphost to the latest version and some of the Aspire specific packages in referenced projects, however you may need to manually update other packages in the solution to ensure compatibility. You can consider using the `dotnet-outdated` with the users consent. To install the `dotnet-outdated` tool use the following command:

```
dotnet tool install --global dotnet-outdated-tool
```

## Persistent containers
IMPORTANT! Consider avoiding persistent containers early during development to avoid creating state management issues when restarting the app.

## Aspire workload
IMPORTANT! The aspire workload is obsolete. You should never attempt to install or use the Aspire workload.

## Official documentation
IMPORTANT! Always prefer official documentation when available. The following sites contain the official documentation for Aspire and related components

1. https://aspire.dev
2. https://learn.microsoft.com/dotnet/aspire
3. https://nuget.org (for specific integration package details)


## Go service (`api/`)

The API is written in Go. Follow these rules; CI enforces most of them.

- Run `task check` before finishing any change. It runs the same gates as CI: tidy modules, up-to-date generated code, `sqlc vet`, `go vet`, golangci-lint (lint and formatting), govulncheck, nilaway and the tests with the coverage thresholds in `api/.testcoverage.yml`. After changing `GoApi.AppHost`, also run `dotnet test`.
- Add tests with new code so coverage stays above the thresholds; do not lower a threshold to make a change pass.
- Never edit generated files: `internal/httpapi/api.gen.go` and the sqlc files in `internal/db` (`db.go`, `models.go`, `querier.go`, `*.sql.go`). Change the source and run `task generate`:
  - API changes start in `api/openapi.yaml`, then implement the new method on `TodoServer`-style handlers.
  - Database queries go in `api/internal/db/queries/*.sql`.
  - Schema changes are new goose migrations: `task migration:new -- <name>`. Never edit, rename or delete a migration that has been merged; CI rejects it. Write a `-- +goose Down` that undoes the `Up` exactly: a test applies, rolls back and reapplies every migration.
- Return errors with context (`fmt.Errorf("doing x: %w", err)`); never ignore an error. Handlers return problem details (RFC 9457); unexpected errors become a 500 with no internal detail. Write problem responses with `writeProblem` (or `newProblem` with the request context) so they get the `traceId`. Panics are caught by `Recover`, but return errors instead of panicking.
- Pass `*slog.Logger` and `context.Context` explicitly. Do not use slog's global logger.
- Never start a goroutine without knowing what stops it. Give it an owner that waits for it on shutdown, and stop it through context cancellation. For concurrent work that must finish together, use `golang.org/x/sync/errgroup` (`errgroup.WithContext`, and `SetLimit` to bound it) instead of bare `go` statements and `sync.WaitGroup`.
- Keep interfaces small and declare them in the package that uses them, not the one that implements them. Accept interfaces and return concrete types. Add an interface only when a second implementation or a test needs one.
- Do not suppress a lint finding unless there is no better fix, and then only with `//nolint:<linter> // <reason>`.
- Fix nilaway findings in the code (an explicit nil check, or return a value instead of nil). It has no `//nolint`; excluding a file is a last resort that needs the user's agreement.
- SQL queries:
  - Use `:execrows` for `UPDATE` and `DELETE` (or `:one`/`:many` with `RETURNING`), and turn 0 rows into a not-found error. `sqlc vet` rejects `:exec` for them.
  - Use `sqlc.narg('name')` for an optional filter, for example `WHERE (sqlc.narg('title')::text IS NULL OR title = sqlc.narg('title'))`. sqlc gives a plain `$1` a non-nullable Go type, so callers can't pass NULL through it.
  - sqlc can type a column from the right-hand table of a `LEFT JOIN` as NOT NULL, and the scan then fails at run time when that table has no matching row. Test such queries with rows where the joined side is missing.
  - Put data rules in the schema (`NOT NULL`, `CHECK`, foreign keys, unique indexes) as well as in Go, so a bug can't write bad rows.
  - Do not add `-- @sqlc-vet-disable` unless the rule is wrong for that query, and say why in a comment next to it.
- Do not add an ORM or another PostgreSQL driver; the stack is pgx + sqlc (depguard enforces this).
- Pin new code generators or CLI tools in `api/tools/go.mod` (`go get -tool -modfile=tools/go.mod <pkg>@<version>`), not in `api/go.mod`, and add the tool to the `allow` list for `/api/tools` in `.github/dependabot.yml` so Dependabot updates it. golangci-lint has its own module, `api/tools/lint/go.mod`.

Style references, in order of precedence: [Effective Go](https://go.dev/doc/effective_go), [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), the [Google Go Style Guide](https://google.github.io/styleguide/go/) and the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md).
