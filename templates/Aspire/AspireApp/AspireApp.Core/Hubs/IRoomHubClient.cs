namespace AspireApp.Core.Hubs;

#pragma warning disable VSTHRD200 // Method names are the SignalR event names the client listens for; no Async suffix.

/// <summary>
/// The methods <see cref="RoomHub"/> calls on connected clients. Method names are the event names the web app
/// subscribes to (AspireApp.Web/src/services/roomHub.ts), so keep the two in step.
/// </summary>
public interface IRoomHubClient
{
    /// <summary>A participant submitted a question; sent to the room's owners only, since it isn't approved yet.</summary>
    Task QuestionSubmitted(QuestionDto question);

    Task QuestionApproved(QuestionDto question);

    Task QuestionAnswered(QuestionDto question);

    Task QuestionDeleted(Guid questionId);

    /// <summary>The room's current question changed; <see langword="null"/> when it was cleared.</summary>
    Task CurrentQuestionChanged(QuestionDto? question);
}
#pragma warning restore VSTHRD200
