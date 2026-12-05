namespace MinimalApi.Core;

// Errors the domain raises on purpose, whose messages are safe to show the caller. The API maps each to a status code
// (ExceptionHandlingMiddleware); any other exception, including framework InvalidOperationExceptions, is a logged 500
// with no details.

/// <summary>The requested resource doesn't exist (404).</summary>
public sealed class NotFoundException(string message) : Exception(message);

/// <summary>The request conflicts with the resource's current state (409).</summary>
public sealed class ConflictException(string message) : Exception(message);

/// <summary>The caller isn't allowed to do this to the resource (403).</summary>
public sealed class ForbiddenException(string message) : Exception(message);
