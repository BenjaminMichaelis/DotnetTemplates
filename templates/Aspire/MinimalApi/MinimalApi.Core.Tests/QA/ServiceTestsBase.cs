using Microsoft.Extensions.Time.Testing;

using MinimalApi.Core.QA;
using MinimalApi.Data;

namespace MinimalApi.Core.Tests.QA;

public abstract class ServiceTestsBase
{
    protected AutoMocker Mocker { get; } = new();

    /// <summary>The clock the services under test read. Move it with <see cref="FakeTimeProvider.Advance"/>.</summary>
    protected FakeTimeProvider Clock { get; } = new(new DateTimeOffset(2026, 1, 1, 9, 0, 0, TimeSpan.Zero));

    [Before(Test)]
    public async Task Setup()
    {
        Mocker.WithDbContext<ApplicationDbContext>();
        Mocker.Use<TimeProvider>(Clock);
        // AutoMocker can't mock a sealed class, so give it a real throttle that reads the fake clock.
        Mocker.Use(new QuestionSubmissionThrottle(Clock));
    }

    [After(Test)]
    public async Task TearDown()
    {
        if (Mocker.AsDisposable() is { } disposable)
        {
            disposable.Dispose();
        }
    }

    protected async Task<ApplicationUser> CreateUserAsync(string userId = "test-user")
    {
        var user = new ApplicationUser
        {
            Id = userId,
            UserName = $"{userId}@example.com",
            Email = $"{userId}@example.com"
        };

        await Mocker.InDbScopeAsync(async context =>
        {
            context.Users.Add(user);
            await context.SaveChangesAsync();
        });
        return user;
    }

    protected async Task<Room> CreateRoomAsync(string userId, string friendlyName = "Test Room")
    {
        var room = new Room
        {
            Id = Guid.NewGuid(),
            FriendlyName = friendlyName,
            CreatedByUserId = userId,
            CreatedDate = Clock.GetUtcNow()
        };

        await Mocker.InDbScopeAsync(async context =>
        {
            context.Rooms.Add(room);
            await context.SaveChangesAsync();
        });

        return room;
    }

    protected async Task<Question> CreateQuestionAsync(
        Guid roomId,
        string questionText = "Test Question",
        string? authorName = "Test Author",
        bool isApproved = false,
        bool isAnswered = false)
    {
        var question = new Question
        {
            Id = Guid.NewGuid(),
            RoomId = roomId,
            QuestionText = questionText,
            AuthorName = authorName,
            IsApproved = isApproved,
            IsAnswered = isAnswered,
            CreatedDate = Clock.GetUtcNow()
        };

        await Mocker.InDbScopeAsync(async context =>
        {
            context.Questions.Add(question);
            await context.SaveChangesAsync();
        });

        return question;
    }
}


