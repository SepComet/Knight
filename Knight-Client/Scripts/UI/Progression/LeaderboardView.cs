#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.UI.Auth.Services;

namespace SepCore.UI.Progression;

/// <summary>大厅「排行榜」弹窗面板视图：支持最快通关榜 (speedrun) 与总击杀榜 (kills) 切换。</summary>
public partial class LeaderboardView : PanelContainer
{
    public event Action<string>? TypeChanged;
    public event Action? RefreshRequested;
    public event Action? CloseRequested;

    private bool _wired;

    public override void _Ready()
    {
        EnsureWired();
    }

    public void Render(
        bool visible,
        string boardType,
        bool loading,
        string statusMessage,
        IReadOnlyList<LeaderboardEntryData> entries)
    {
        EnsureWired();
        Visible = visible;
        if (!visible)
            return;

        var isKills = string.Equals(boardType, "kills", StringComparison.OrdinalIgnoreCase);

        var speedrunBtn = GetNodeOrNull<Button>("%LeaderboardSpeedrunTabButton");
        if (speedrunBtn != null)
        {
            speedrunBtn.Disabled = loading || !isKills;
            speedrunBtn.Modulate = !isKills ? new Color("93c5fd") : Colors.White;
        }

        var killsBtn = GetNodeOrNull<Button>("%LeaderboardKillsTabButton");
        if (killsBtn != null)
        {
            killsBtn.Disabled = loading || isKills;
            killsBtn.Modulate = isKills ? new Color("93c5fd") : Colors.White;
        }

        var refreshBtn = GetNodeOrNull<Button>("%LeaderboardRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Disabled = loading;

        var statusLabel = GetNodeOrNull<Label>("%LeaderboardStatusLabel");
        if (statusLabel != null)
        {
            var title = isKills ? "总击杀榜" : "最快通关榜";
            if (loading)
                statusLabel.Text = $"正在加载{title}…";
            else if (!string.IsNullOrWhiteSpace(statusMessage))
                statusLabel.Text = statusMessage;
            else if (entries.Count == 0)
                statusLabel.Text = $"{title}暂无上榜记录";
            else
                statusLabel.Text = $"{title} · 共 {entries.Count} 条记录";
        }

        var list = GetNodeOrNull<VBoxContainer>("%LeaderboardList");
        if (list == null)
            return;

        foreach (var child in list.GetChildren())
        {
            list.RemoveChild(child);
            child.QueueFree();
        }

        foreach (var entry in entries)
        {
            var row = new PanelContainer { CustomMinimumSize = new Vector2(0, 40) };
            var label = new Label
            {
                VerticalAlignment = VerticalAlignment.Center,
            };
            label.AddThemeFontSizeOverride("font_size", 14);
            if (isKills)
            {
                label.Text = $"#{entry.Rank}  {entry.Name}  ·  总击杀 {entry.TotalKills}  ·  场次 {entry.Matches}";
            }
            else
            {
                var squad = entry.Players.Count > 0 ? string.Join(" / ", entry.Players) : "匿名小队";
                label.Text = $"#{entry.Rank}  耗时 {entry.FormattedDuration}  ·  队伍：{squad}  ·  对局 #{entry.MatchId}";
            }
            if (entry.Rank == 1)
                label.Modulate = new Color("fde047");
            else if (entry.Rank == 2)
                label.Modulate = new Color("e2e8f0");
            else if (entry.Rank == 3)
                label.Modulate = new Color("fdba74");

            row.AddChild(label);
            list.AddChild(row);
        }
    }

    private void EnsureWired()
    {
        if (_wired)
            return;
        _wired = true;

        var speedrunBtn = GetNodeOrNull<Button>("%LeaderboardSpeedrunTabButton");
        if (speedrunBtn != null)
            speedrunBtn.Pressed += () => TypeChanged?.Invoke("speedrun");

        var killsBtn = GetNodeOrNull<Button>("%LeaderboardKillsTabButton");
        if (killsBtn != null)
            killsBtn.Pressed += () => TypeChanged?.Invoke("kills");

        var refreshBtn = GetNodeOrNull<Button>("%LeaderboardRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Pressed += () => RefreshRequested?.Invoke();

        var closeBtn = GetNodeOrNull<Button>("%LeaderboardCloseButton");
        if (closeBtn != null)
            closeBtn.Pressed += () => CloseRequested?.Invoke();
    }
}
