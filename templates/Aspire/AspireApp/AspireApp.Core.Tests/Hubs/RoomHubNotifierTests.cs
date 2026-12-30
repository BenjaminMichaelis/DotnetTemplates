using AspireApp.Core.Hubs;
using AspireApp.Data;

using Microsoft.AspNetCore.SignalR;

namespace AspireApp.Core.Tests.Hubs;

public sealed class RoomHubNotifierTests
{
    private readonly AutoMocker _mocker = new();
    private readonly Mock<IRoomHubClient> _roomClients = new();
    private readonly Mock<IRoomHubClient> _ownerClients = new();
    private readonly Question _question = new()
    {
        Id = Guid.NewGuid(),
        RoomId = Guid.NewGuid(),
        QuestionText = "Question",
        CreatedDate = new DateTimeOffset(2026, 1, 1, 9, 0, 0, TimeSpan.Zero),
    };

    private RoomHubNotifier CreateNotifier()
    {
        var clients = _mocker.GetMock<IHubClients<IRoomHubClient>>();
        clients.Setup(x => x.Group(RoomHub.RoomGroup(_question.RoomId))).Returns(_roomClients.Object);
        clients.Setup(x => x.Group(RoomHub.OwnersGroup(_question.RoomId))).Returns(_ownerClients.Object);
        _mocker.Setup<IHubContext<RoomHub, IRoomHubClient>, IHubClients<IRoomHubClient>>(x => x.Clients).Returns(clients.Object);
        return _mocker.CreateInstance<RoomHubNotifier>();
    }

    [Test]
    public async Task QuestionSubmittedAsync_SendsToOwnersOnly()
    {
        await CreateNotifier().QuestionSubmittedAsync(_question);

        _ownerClients.Verify(x => x.QuestionSubmitted(It.Is<QuestionDto>(q => q.Id == _question.Id)), Times.Once());
        _roomClients.Verify(x => x.QuestionSubmitted(It.IsAny<QuestionDto>()), Times.Never());
    }

    [Test]
    public async Task QuestionApprovedAsync_SendsToRoom()
    {
        await CreateNotifier().QuestionApprovedAsync(_question);

        _roomClients.Verify(x => x.QuestionApproved(It.Is<QuestionDto>(q => q.Id == _question.Id)), Times.Once());
    }

    [Test]
    public async Task QuestionDeletedAsync_SendsQuestionIdToRoom()
    {
        await CreateNotifier().QuestionDeletedAsync(_question.RoomId, _question.Id);

        _roomClients.Verify(x => x.QuestionDeleted(_question.Id), Times.Once());
    }

    [Test]
    public async Task CurrentQuestionChangedAsync_SendsNull_WhenCleared()
    {
        await CreateNotifier().CurrentQuestionChangedAsync(_question.RoomId, null);

        _roomClients.Verify(x => x.CurrentQuestionChanged(null), Times.Once());
    }
}
