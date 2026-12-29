namespace MinimalApi.Core;

// Errors the domain raises on purpose, whose messages are safe to show the caller. The API maps each to a status code
// (ExceptionHandlingMiddleware); any other exception, including framework InvalidOperationExceptions, is a logged 500
// with no details.

/// <summary>
/// Base of the domain's errors. It's closed, so the compiler knows every derived type and warns when a new one has no
/// status code in ExceptionHandlingMiddleware.
/// </summary>
public closed class DomainException(string message) : Exception(message);

/// <summary>The requested resource doesn't exist (404).</summary>
public sealed class NotFoundException(string message) : DomainException(message);

/// <summary>The request conflicts with the resource's current state (409).</summary>
public sealed class ConflictException(string message) : DomainException(message);

/// <summary>The caller isn't allowed to do this to the resource (403).</summary>
public sealed class ForbiddenException(string message) : DomainException(message);
