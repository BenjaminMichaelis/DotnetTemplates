using System.Collections.Concurrent;

namespace MinimalApi.Core.QA;

/// <summary>
/// Lets each client submit one question per <see cref="Window"/>. Register it as a singleton: it holds the last
/// submission time for every client.
/// </summary>
/// <remarks>
/// TODO: The state lives in this process's memory, so it does not horizontally scale.
/// </remarks>
public sealed class QuestionSubmissionThrottle(TimeProvider timeProvider)
{
    public static readonly TimeSpan Window = TimeSpan.FromSeconds(10);

    private readonly ConcurrentDictionary<string, DateTimeOffset> _lastSubmissionTimes = new();
    private long _nextPruneAtUtcTicks = timeProvider.GetUtcNow().Add(Window).UtcTicks;

    public bool TryAcquire(string clientId)
    {
        var now = timeProvider.GetUtcNow();
        PruneExpiredSubmissions(now);

        if (!_lastSubmissionTimes.TryGetValue(clientId, out var lastSubmission))
        {
            _lastSubmissionTimes[clientId] = now;
            return true;
        }

        var timeSinceLastSubmission = now - lastSubmission;

        if (timeSinceLastSubmission >= Window)
        {
            _lastSubmissionTimes[clientId] = now;
            return true;
        }

        return false;
    }

    private void PruneExpiredSubmissions(DateTimeOffset now)
    {
        var nextPruneAt = Interlocked.Read(ref _nextPruneAtUtcTicks);
        if (now.UtcTicks < nextPruneAt)
        {
            return;
        }

        var updatedNextPruneAt = now.Add(Window).UtcTicks;
        if (Interlocked.CompareExchange(ref _nextPruneAtUtcTicks, updatedNextPruneAt, nextPruneAt) != nextPruneAt)
        {
            return;
        }

        foreach (var submission in _lastSubmissionTimes)
        {
            if (now - submission.Value >= Window)
            {
                _lastSubmissionTimes.TryRemove(submission.Key, out _);
            }
        }
    }
}
