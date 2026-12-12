using AspireApp.Core.QA;

using Microsoft.AspNetCore.Authorization;
using Microsoft.AspNetCore.SignalR;

namespace AspireApp.Core.Hubs;

/// <summary>
/// Pushes live room and question changes to the web app. Clients join a room's group to receive its events;
/// the services raise them through <see cref="IRoomNotifier"/>.
/// </summary>
public sealed class RoomHub(IRoomService roomService) : Hub<IRoomHubClient>
{
    /// <summary>The path the hub is mapped at; the web app connects to it (and the Vite dev server proxies it).</summary>
    public const string Path = "/hubs/room";

    /// <summary>The group every client watching a room joins.</summary>
    public static string RoomGroup(Guid roomId) => $"room:{roomId}";

    /// <summary>The group a room's owner joins, for events participants mustn't see (unapproved questions).</summary>
    public static string OwnersGroup(Guid roomId) => $"room:{roomId}:owners";

#pragma warning disable VSTHRD200 // Method names are the SignalR hub methods the client invokes; no Async suffix.
    public Task JoinRoom(Guid roomId) =>
        Groups.AddToGroupAsync(Context.ConnectionId, RoomGroup(roomId), Context.ConnectionAborted);

    public Task LeaveRoom(Guid roomId) =>
        Groups.RemoveFromGroupAsync(Context.ConnectionId, RoomGroup(roomId), Context.ConnectionAborted);

    [Authorize]
    public async Task JoinRoomAsOwner(Guid roomId)
    {
        var room = await roomService.GetRoomByIdAsync(roomId)
            ?? throw new HubException("Room not found");

        if (string.IsNullOrEmpty(Context.UserIdentifier) || room.CreatedByUserId != Context.UserIdentifier)
        {
            throw new HubException("Only the room owner can join as owner");
        }

        await Groups.AddToGroupAsync(Context.ConnectionId, RoomGroup(roomId), Context.ConnectionAborted);
        await Groups.AddToGroupAsync(Context.ConnectionId, OwnersGroup(roomId), Context.ConnectionAborted);
    }

    public async Task LeaveRoomAsOwner(Guid roomId)
    {
        await Groups.RemoveFromGroupAsync(Context.ConnectionId, OwnersGroup(roomId), Context.ConnectionAborted);
        await Groups.RemoveFromGroupAsync(Context.ConnectionId, RoomGroup(roomId), Context.ConnectionAborted);
    }
#pragma warning restore VSTHRD200
}
