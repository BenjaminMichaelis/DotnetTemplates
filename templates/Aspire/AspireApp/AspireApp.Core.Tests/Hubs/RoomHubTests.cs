using AspireApp.Core.Hubs;
using AspireApp.Core.QA;
using AspireApp.Data;

using Microsoft.AspNetCore.SignalR;

namespace AspireApp.Core.Tests.Hubs;

public sealed class RoomHubTests
{
    private const string ConnectionId = "connection-1";

    private readonly AutoMocker _mocker = new();

    private RoomHub CreateHub(string? userId)
    {
        var context = _mocker.GetMock<HubCallerContext>();
        context.SetupGet(x => x.ConnectionId).Returns(ConnectionId);
        context.SetupGet(x => x.UserIdentifier).Returns(userId);

        var hub = _mocker.CreateInstance<RoomHub>();
        hub.Context = context.Object;
        hub.Groups = _mocker.Get<IGroupManager>();
        return hub;
    }

    private void SetupRoom(Guid roomId, string ownerId) =>
        _mocker.Setup<IRoomService, Task<Room?>>(x => x.GetRoomByIdAsync(roomId))
            .ReturnsAsync(new Room { Id = roomId, FriendlyName = "Room", CreatedByUserId = ownerId });

    [Test]
    public async Task JoinRoom_AddsConnectionToRoomGroup()
    {
        var roomId = Guid.NewGuid();
        using var hub = CreateHub(userId: null);

        await hub.JoinRoom(roomId);

        _mocker.Verify<IGroupManager>(x => x.AddToGroupAsync(ConnectionId, RoomHub.RoomGroup(roomId), It.IsAny<CancellationToken>()), Times.Once());
        _mocker.Verify<IGroupManager>(x => x.AddToGroupAsync(ConnectionId, RoomHub.OwnersGroup(roomId), It.IsAny<CancellationToken>()), Times.Never());
    }

    [Test]
    public async Task JoinRoomAsOwner_AddsConnectionToRoomAndOwnersGroups_WhenUserOwnsRoom()
    {
        var roomId = Guid.NewGuid();
        SetupRoom(roomId, "owner");
        using var hub = CreateHub("owner");

        await hub.JoinRoomAsOwner(roomId);

        _mocker.Verify<IGroupManager>(x => x.AddToGroupAsync(ConnectionId, RoomHub.RoomGroup(roomId), It.IsAny<CancellationToken>()), Times.Once());
        _mocker.Verify<IGroupManager>(x => x.AddToGroupAsync(ConnectionId, RoomHub.OwnersGroup(roomId), It.IsAny<CancellationToken>()), Times.Once());
    }

    [Test]
    public async Task JoinRoomAsOwner_Throws_WhenUserDoesNotOwnRoom()
    {
        var roomId = Guid.NewGuid();
        SetupRoom(roomId, "owner");
        using var hub = CreateHub("other-user");

        await Assert.That(async () => await hub.JoinRoomAsOwner(roomId))
            .Throws<HubException>()
            .WithMessage("Only the room owner can join as owner");
        _mocker.Verify<IGroupManager>(x => x.AddToGroupAsync(It.IsAny<string>(), It.IsAny<string>(), It.IsAny<CancellationToken>()), Times.Never());
    }

    [Test]
    public async Task JoinRoomAsOwner_Throws_WhenRoomNotFound()
    {
        using var hub = CreateHub("owner");

        await Assert.That(async () => await hub.JoinRoomAsOwner(Guid.NewGuid()))
            .Throws<HubException>()
            .WithMessage("Room not found");
    }
}
