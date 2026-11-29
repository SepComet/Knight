#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.UI.Auth.Services;
using SepCore.UI.Progression;
using SepCore.UI.Results;

namespace SepCore.UI.Common;

public partial class MainMenuView : ScreenView
{
    public event Action? StartRequested, SettingsRequested, QuitRequested, AccountRequested;
    public event Action? HistoryRequested, HistoryRefreshRequested, HistoryCloseRequested;
    public event Action? ShopRequested, ShopRefreshRequested, ShopCloseRequested;
    public event Action<uint>? UnlockCharacterRequested, UpgradeCharacterRequested;
    public event Action? LeaderboardRequested, LeaderboardRefreshRequested, LeaderboardCloseRequested;
    public event Action<string>? LeaderboardTypeChanged;

    public override void _Ready()
    {
        GetNode<Button>("%AccountButton").Pressed += () => AccountRequested?.Invoke();
        GetNode<Button>("%StartButton").Pressed += () => StartRequested?.Invoke();
        GetNode<Button>("%SettingsButton").Pressed += () => SettingsRequested?.Invoke();
        GetNode<Button>("%QuitButton").Pressed += () => QuitRequested?.Invoke();

        var historyBtn = GetNodeOrNull<Button>("%HistoryButton");
        if (historyBtn != null)
            historyBtn.Pressed += () => HistoryRequested?.Invoke();

        var refreshBtn = GetNodeOrNull<Button>("%MatchHistoryRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Pressed += () => HistoryRefreshRequested?.Invoke();

        var closeBtn = GetNodeOrNull<Button>("%MatchHistoryCloseButton");
        if (closeBtn != null)
            closeBtn.Pressed += () => HistoryCloseRequested?.Invoke();

        var shopBtn = GetNodeOrNull<Button>("%ShopButton");
        if (shopBtn != null)
            shopBtn.Pressed += () => ShopRequested?.Invoke();

        var leaderboardBtn = GetNodeOrNull<Button>("%LeaderboardButton");
        if (leaderboardBtn != null)
            leaderboardBtn.Pressed += () => LeaderboardRequested?.Invoke();

        var shopPanel = GetNodeOrNull<CharacterShopView>("%CharacterShopPanel");
        if (shopPanel != null)
        {
            shopPanel.UnlockRequested += id => UnlockCharacterRequested?.Invoke(id);
            shopPanel.UpgradeRequested += id => UpgradeCharacterRequested?.Invoke(id);
            shopPanel.RefreshRequested += () => ShopRefreshRequested?.Invoke();
            shopPanel.CloseRequested += () => ShopCloseRequested?.Invoke();
        }

        var leaderboardPanel = GetNodeOrNull<LeaderboardView>("%LeaderboardPanel");
        if (leaderboardPanel != null)
        {
            leaderboardPanel.TypeChanged += type => LeaderboardTypeChanged?.Invoke(type);
            leaderboardPanel.RefreshRequested += () => LeaderboardRefreshRequested?.Invoke();
            leaderboardPanel.CloseRequested += () => LeaderboardCloseRequested?.Invoke();
        }
    }

    public void RenderAccount(bool authenticated, string name, bool busy, int coins = 0)
    {
        GetNode<Label>("%AccountLabel").Text = busy ? "登录中…" : authenticated ? $"{name} · 退出登录" : "登录";
        var account = GetNode<Button>("%AccountButton");
        account.Disabled = busy;
        account.TooltipText = authenticated ? "退出登录" : "登录 / 注册";
        GetNode<Button>("%StartButton").Disabled = busy || !authenticated;

        var historyBtn = GetNodeOrNull<Button>("%HistoryButton");
        if (historyBtn != null)
            historyBtn.Disabled = busy || !authenticated;

        var shopBtn = GetNodeOrNull<Button>("%ShopButton");
        if (shopBtn != null)
            shopBtn.Disabled = busy || !authenticated;

        var coinsLabel = GetNodeOrNull<Label>("%CoinsLabel");
        if (coinsLabel != null)
        {
            coinsLabel.Visible = authenticated;
            coinsLabel.Text = $"蓝币：{coins}";
        }
    }

    public void RenderMatchHistory(bool visible, bool loading, string statusMessage, IReadOnlyList<MatchHistoryEntry> entries)
    {
        var panel = GetNodeOrNull<Control>("%MatchHistoryPanel");
        if (panel == null)
            return;

        panel.Visible = visible;
        if (!visible)
            return;

        var statusLabel = GetNodeOrNull<Label>("%MatchHistoryStatusLabel");
        if (statusLabel != null)
        {
            if (loading)
                statusLabel.Text = "正在加载历史战绩…";
            else if (!string.IsNullOrWhiteSpace(statusMessage))
                statusLabel.Text = statusMessage;
            else if (entries.Count == 0)
                statusLabel.Text = "暂无历史战绩记录";
            else
                statusLabel.Text = $"共 {entries.Count} 条历史战绩";
        }

        var refreshBtn = GetNodeOrNull<Button>("%MatchHistoryRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Disabled = loading;

        var list = GetNodeOrNull<VBoxContainer>("%MatchHistoryList");
        if (list == null)
            return;

        foreach (var child in list.GetChildren())
        {
            list.RemoveChild(child);
            child.QueueFree();
        }

        foreach (var entry in entries)
        {
            var row = new PanelContainer { CustomMinimumSize = new Vector2(0, 44) };
            var label = new Label
            {
                Text = $"#{entry.MatchId} [{entry.OutcomeText}] 耗时 {entry.FormattedDuration} · 击杀 {entry.Kills} · 输出 {entry.DamageDealt} · 承伤 {entry.DamageTaken} · {(entry.Alive ? "存活" : "阵亡")}",
                VerticalAlignment = VerticalAlignment.Center,
            };
            label.AddThemeFontSizeOverride("font_size", 14);
            label.Modulate = entry.IsVictory ? new Color("86efac") : new Color("fca5a5");
            row.AddChild(label);
            list.AddChild(row);
        }
    }

    public void RenderShop(
        bool visible,
        bool loading,
        string statusMessage,
        int coins,
        IReadOnlyList<OwnedCharacterData> ownedCharacters)
    {
        var shopPanel = GetNodeOrNull<CharacterShopView>("%CharacterShopPanel");
        shopPanel?.Render(visible, loading, statusMessage, coins, ownedCharacters);
    }

    public void RenderLeaderboard(
        bool visible,
        string boardType,
        bool loading,
        string statusMessage,
        IReadOnlyList<LeaderboardEntryData> entries)
    {
        var leaderboardPanel = GetNodeOrNull<LeaderboardView>("%LeaderboardPanel");
        leaderboardPanel?.Render(visible, boardType, loading, statusMessage, entries);
    }
}
