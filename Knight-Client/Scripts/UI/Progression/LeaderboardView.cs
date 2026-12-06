#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.UI.Auth.Services;
using SepCore.UI.Common;

namespace SepCore.UI.Progression;

/// <summary>大厅「排行榜」弹窗面板视图：使用真实 TabButton 页签与去框化奖杯分列列表。</summary>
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
            speedrunBtn.Modulate = Colors.White;
        }

        var killsBtn = GetNodeOrNull<Button>("%LeaderboardKillsTabButton");
        if (killsBtn != null)
        {
            killsBtn.Disabled = loading || isKills;
            killsBtn.Modulate = Colors.White;
        }

        var refreshBtn = GetNodeOrNull<Button>("%LeaderboardRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Disabled = loading;

        var statusLabel = GetNodeOrNull<Label>("%LeaderboardStatusLabel");
        if (statusLabel != null)
        {
            var title = isKills ? "总击杀榜" : "最快通关";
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

        for (var i = 0; i < entries.Count; i++)
        {
            var entry = entries[i];
            var row = new BorderlessListRow(i, interactive: false, showBottomDivider: i < entries.Count - 1, minHeight: 46f);
            var rankColor = UiPalette.ResolveRankColor(entry.Rank);

            // 1. 排名列（1/2 名显示像素奖杯图标，其余显示 #排名）
            var rankSlot = new HBoxContainer
            {
                CustomMinimumSize = new Vector2(56f, 0f),
                Alignment = BoxContainer.AlignmentMode.Center,
                MouseFilter = MouseFilterEnum.Ignore,
            };
            if (entry.Rank == 1)
            {
                rankSlot.AddChild(UiIcons.CreateInlineIcon(UiIcons.GoldCupPath, 22, UiPalette.FontBody, out _));
            }
            else if (entry.Rank == 2)
            {
                rankSlot.AddChild(UiIcons.CreateInlineIcon(UiIcons.SilverCupPath, 22, UiPalette.FontBody, out _));
            }
            else
            {
                var rankLabel = new Label
                {
                    Text = $"#{entry.Rank}",
                    VerticalAlignment = VerticalAlignment.Center,
                };
                rankLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
                rankLabel.Modulate = rankColor;
                rankSlot.AddChild(rankLabel);
            }
            row.ContentRow.AddChild(rankSlot);

            if (isKills)
            {
                var nameLabel = new Label
                {
                    Text = entry.Name,
                    SizeFlagsHorizontal = SizeFlags.ExpandFill,
                    VerticalAlignment = VerticalAlignment.Center,
                    ClipText = true,
                };
                nameLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
                nameLabel.Modulate = rankColor;
                row.ContentRow.AddChild(nameLabel);

                var killsBadge = new StatBadge(UiStatKind.Attack, $"{entry.TotalKills:N0}", iconSizePx: 18, fontSizePx: UiPalette.FontBody);
                killsBadge.CustomMinimumSize = new Vector2(110f, 0f);
                row.ContentRow.AddChild(killsBadge);

                var matchesLabel = new Label
                {
                    Text = $"{entry.Matches} 场",
                    CustomMinimumSize = new Vector2(88f, 0f),
                    HorizontalAlignment = HorizontalAlignment.Right,
                    VerticalAlignment = VerticalAlignment.Center,
                };
                matchesLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
                matchesLabel.Modulate = UiPalette.TextSecondary;
                row.ContentRow.AddChild(matchesLabel);
            }
            else
            {
                var squad = entry.Players.Count > 0 ? string.Join(" / ", entry.Players) : "匿名小队";
                var squadLabel = new Label
                {
                    Text = squad,
                    SizeFlagsHorizontal = SizeFlags.ExpandFill,
                    VerticalAlignment = VerticalAlignment.Center,
                    ClipText = true,
                };
                squadLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
                squadLabel.Modulate = rankColor;
                row.ContentRow.AddChild(squadLabel);

                var durationLabel = new Label
                {
                    Text = entry.FormattedDuration,
                    CustomMinimumSize = new Vector2(96f, 0f),
                    HorizontalAlignment = HorizontalAlignment.Right,
                    VerticalAlignment = VerticalAlignment.Center,
                };
                durationLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
                durationLabel.Modulate = UiPalette.TextPrimary;
                row.ContentRow.AddChild(durationLabel);

                var matchIdLabel = new Label
                {
                    Text = $"#{entry.MatchId}",
                    CustomMinimumSize = new Vector2(72f, 0f),
                    HorizontalAlignment = HorizontalAlignment.Right,
                    VerticalAlignment = VerticalAlignment.Center,
                };
                matchIdLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
                matchIdLabel.Modulate = UiPalette.TextSecondary;
                row.ContentRow.AddChild(matchIdLabel);
            }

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
        {
            AttachGhostIcon(refreshBtn, UiIcons.RefreshPath);
            refreshBtn.Pressed += () => RefreshRequested?.Invoke();
        }

        var closeBtn = GetNodeOrNull<Button>("%LeaderboardCloseButton");
        if (closeBtn != null)
        {
            AttachGhostIcon(closeBtn, UiIcons.ClosePath);
            closeBtn.Pressed += () => CloseRequested?.Invoke();
        }
    }

    private static void AttachGhostIcon(Button btn, string iconResPath)
    {
        if (btn.GetNodeOrNull<Control>("GhostIconCenter") != null)
            return;
        btn.Text = "";
        var center = new CenterContainer
        {
            Name = "GhostIconCenter",
            MouseFilter = MouseFilterEnum.Ignore,
        };
        center.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        center.AddChild(UiIcons.CreatePixelIcon(iconResPath, 20));
        btn.AddChild(center);
    }
}
