#nullable enable
using System;
using System.Collections.Generic;
using SepCore.UI.Auth.Services;
using SepCore.UI.Results;

namespace SepCore.UI.Common;

public sealed class MainMenuController : ScreenController<MainMenuView>
{
    public event Action? StartRequested, SettingsRequested, QuitRequested, AccountRequested;
    public event Action? HistoryRequested, HistoryRefreshRequested, HistoryCloseRequested;
    public event Action? ShopRequested, ShopRefreshRequested, ShopCloseRequested;
    public event Action<uint>? UnlockCharacterRequested, UpgradeCharacterRequested;
    public event Action? LeaderboardRequested, LeaderboardRefreshRequested, LeaderboardCloseRequested;
    public event Action<string>? LeaderboardTypeChanged;

    private bool _authenticated, _busy;
    private string _name = "";

    public int Coins { get; private set; }
    public IReadOnlyList<OwnedCharacterData> OwnedCharacters { get; private set; } = Array.Empty<OwnedCharacterData>();

    public bool HistoryVisible { get; private set; }
    public bool HistoryLoading { get; private set; }
    public string HistoryMessage { get; private set; } = "";
    public IReadOnlyList<MatchHistoryEntry> MatchHistory { get; private set; } = Array.Empty<MatchHistoryEntry>();

    public bool ShopVisible { get; private set; }
    public bool ShopLoading { get; private set; }
    public string ShopMessage { get; private set; } = "";

    public bool LeaderboardVisible { get; private set; }
    public string LeaderboardType { get; private set; } = "speedrun";
    public bool LeaderboardLoading { get; private set; }
    public string LeaderboardMessage { get; private set; } = "";
    public IReadOnlyList<LeaderboardEntryData> LeaderboardEntries { get; private set; } = Array.Empty<LeaderboardEntryData>();

    public string ActiveModalName =>
        ShopVisible ? "shop" :
        LeaderboardVisible ? "leaderboard" :
        HistoryVisible ? "match_history" :
        "";

    public void SetAccount(bool authenticated, string name, bool busy)
    {
        _authenticated = authenticated;
        _name = name;
        _busy = busy;
        View?.RenderAccount(authenticated, name, busy, Coins);
    }

    public void SetProfile(int coins, IReadOnlyList<OwnedCharacterData> ownedCharacters)
    {
        Coins = Math.Max(0, coins);
        OwnedCharacters = ownedCharacters ?? Array.Empty<OwnedCharacterData>();
        View?.RenderAccount(_authenticated, _name, _busy, Coins);
        View?.RenderShop(ShopVisible, ShopLoading, ShopMessage, Coins, OwnedCharacters);
    }

    public void SetMatchHistory(bool visible, bool loading, string message, IReadOnlyList<MatchHistoryEntry> entries)
    {
        HistoryVisible = visible;
        HistoryLoading = loading;
        HistoryMessage = message;
        MatchHistory = entries;
        View?.RenderMatchHistory(HistoryVisible, HistoryLoading, HistoryMessage, MatchHistory);
    }

    public void SetShop(bool visible, bool loading, string message)
    {
        ShopVisible = visible;
        ShopLoading = loading;
        ShopMessage = message;
        View?.RenderShop(ShopVisible, ShopLoading, ShopMessage, Coins, OwnedCharacters);
    }

    public void SetLeaderboard(bool visible, string boardType, bool loading, string message, IReadOnlyList<LeaderboardEntryData> entries)
    {
        LeaderboardVisible = visible;
        LeaderboardType = string.Equals(boardType, "kills", StringComparison.OrdinalIgnoreCase) ? "kills" : "speedrun";
        LeaderboardLoading = loading;
        LeaderboardMessage = message;
        LeaderboardEntries = entries ?? Array.Empty<LeaderboardEntryData>();
        View?.RenderLeaderboard(LeaderboardVisible, LeaderboardType, LeaderboardLoading, LeaderboardMessage, LeaderboardEntries);
    }

    protected override void Render(MainMenuView view, object? userData)
    {
        view.RenderAccount(_authenticated, _name, _busy, Coins);
        view.RenderMatchHistory(HistoryVisible, HistoryLoading, HistoryMessage, MatchHistory);
        view.RenderShop(ShopVisible, ShopLoading, ShopMessage, Coins, OwnedCharacters);
        view.RenderLeaderboard(LeaderboardVisible, LeaderboardType, LeaderboardLoading, LeaderboardMessage, LeaderboardEntries);
    }

    protected override void Wire(MainMenuView view)
    {
        view.StartRequested += () => { if (_authenticated && !_busy) StartRequested?.Invoke(); };
        view.AccountRequested += () => { if (!_busy) AccountRequested?.Invoke(); };
        view.SettingsRequested += () => SettingsRequested?.Invoke();
        view.QuitRequested += () => QuitRequested?.Invoke();
        view.HistoryRequested += () => { if (_authenticated && !_busy) HistoryRequested?.Invoke(); };
        view.HistoryRefreshRequested += () => { if (_authenticated && !_busy) HistoryRefreshRequested?.Invoke(); };
        view.HistoryCloseRequested += () => HistoryCloseRequested?.Invoke();
        view.ShopRequested += () => { if (_authenticated && !_busy) ShopRequested?.Invoke(); };
        view.ShopRefreshRequested += () => { if (_authenticated && !_busy) ShopRefreshRequested?.Invoke(); };
        view.ShopCloseRequested += () => ShopCloseRequested?.Invoke();
        view.UnlockCharacterRequested += id => { if (_authenticated && !_busy) UnlockCharacterRequested?.Invoke(id); };
        view.UpgradeCharacterRequested += id => { if (_authenticated && !_busy) UpgradeCharacterRequested?.Invoke(id); };
        view.LeaderboardRequested += () => LeaderboardRequested?.Invoke();
        view.LeaderboardTypeChanged += type => LeaderboardTypeChanged?.Invoke(type);
        view.LeaderboardRefreshRequested += () => LeaderboardRefreshRequested?.Invoke();
        view.LeaderboardCloseRequested += () => LeaderboardCloseRequested?.Invoke();
    }
}
