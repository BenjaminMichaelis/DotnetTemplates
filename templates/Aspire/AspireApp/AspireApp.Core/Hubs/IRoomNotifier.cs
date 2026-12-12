using AspireApp.Data;

namespace AspireApp.Core.Hubs;

/// <summary>Tells clients watching a room about changes to it, after the change is saved.</summary>
public interface IRoomNotifier
{
    Task QuestionSubmittedAsync(Question question);

    Task QuestionApprovedAsync(Question question);

    Task QuestionAnsweredAsync(Question question);

    Task QuestionDeletedAsync(Guid roomId, Guid questionId);

    Task CurrentQuestionChangedAsync(Guid roomId, Question? question);
}
