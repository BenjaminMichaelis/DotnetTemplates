using AspireApp.Data;

using Microsoft.AspNetCore.SignalR;

namespace AspireApp.Core.Hubs;

/// <summary>Sends room changes to <see cref="RoomHub"/>'s groups.</summary>
public sealed class RoomHubNotifier(IHubContext<RoomHub, IRoomHubClient> hubContext) : IRoomNotifier
{
    public Task QuestionSubmittedAsync(Question question) =>
        hubContext.Clients.Group(RoomHub.OwnersGroup(question.RoomId)).QuestionSubmitted(question);

    public Task QuestionApprovedAsync(Question question) =>
        hubContext.Clients.Group(RoomHub.RoomGroup(question.RoomId)).QuestionApproved(question);

    public Task QuestionAnsweredAsync(Question question) =>
        hubContext.Clients.Group(RoomHub.RoomGroup(question.RoomId)).QuestionAnswered(question);

    public Task QuestionDeletedAsync(Guid roomId, Guid questionId) =>
        hubContext.Clients.Group(RoomHub.RoomGroup(roomId)).QuestionDeleted(questionId);

    public Task CurrentQuestionChangedAsync(Guid roomId, Question? question) =>
        hubContext.Clients.Group(RoomHub.RoomGroup(roomId)).CurrentQuestionChanged(question);
}
