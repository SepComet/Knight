#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Battle;
using SepCore.UI.Auth.Services;

namespace SepCore.UI.Progression;

/// <summary>大厅「角色/商店」弹窗面板视图：展示蓝币余额、4 角色卡片及解锁/升级操作。</summary>
public partial class CharacterShopView : PanelContainer
{
    public event Action<uint>? UnlockRequested;
    public event Action<uint>? UpgradeRequested;
    public event Action? RefreshRequested;
    public event Action? CloseRequested;

    private bool _wired;

    public override void _Ready()
    {
        EnsureWired();
    }

    public void Render(
        bool visible,
        bool loading,
        string statusMessage,
        int coins,
        IReadOnlyList<OwnedCharacterData> ownedCharacters)
    {
        EnsureWired();
        Visible = visible;
        if (!visible)
            return;

        var coinsLabel = GetNodeOrNull<Label>("%ShopCoinsLabel");
        if (coinsLabel != null)
            coinsLabel.Text = $"蓝币余额：{coins}";

        var statusLabel = GetNodeOrNull<Label>("%ShopStatusLabel");
        if (statusLabel != null)
        {
            if (loading)
                statusLabel.Text = "正在同步角色档案…";
            else if (!string.IsNullOrWhiteSpace(statusMessage))
                statusLabel.Text = statusMessage;
            else
                statusLabel.Text = $"已持有 {ownedCharacters.Count}/{GameCatalog.Characters.Count} 名角色";
        }

        var refreshBtn = GetNodeOrNull<Button>("%ShopRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Disabled = loading;

        var container = GetNodeOrNull<Container>("%ShopCardContainer");
        if (container == null)
            return;

        foreach (var child in container.GetChildren())
        {
            container.RemoveChild(child);
            child.QueueFree();
        }

        var ownedMap = new Dictionary<uint, OwnedCharacterData>(ownedCharacters.Count);
        foreach (var ch in ownedCharacters)
            ownedMap[ch.CharacterId] = ch;

        foreach (var entry in GameCatalog.Characters)
        {
            var isOwned = ownedMap.TryGetValue(entry.Id, out var owned);
            var level = isOwned ? Math.Max(1, owned!.Level) : 1;
            var card = BuildCharacterCard(entry, isOwned, level, coins, loading);
            container.AddChild(card);
        }
    }

    private PanelContainer BuildCharacterCard(
        CharacterCatalogEntry entry,
        bool isOwned,
        int level,
        int coins,
        bool loading)
    {
        var card = new PanelContainer
        {
            Name = $"CharacterCard_{entry.Id}",
            CustomMinimumSize = new Vector2(165, 220),
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
        };

        var margin = new MarginContainer();
        margin.AddThemeConstantOverride("margin_left", 10);
        margin.AddThemeConstantOverride("margin_top", 10);
        margin.AddThemeConstantOverride("margin_right", 10);
        margin.AddThemeConstantOverride("margin_bottom", 10);
        card.AddChild(margin);

        var vbox = new VBoxContainer();
        vbox.AddThemeConstantOverride("separation", 6);
        margin.AddChild(vbox);

        var title = new Label
        {
            Text = isOwned ? $"{entry.DisplayName} Lv.{level}" : $"{entry.DisplayName} (未解锁)",
            HorizontalAlignment = HorizontalAlignment.Center,
        };
        title.AddThemeFontSizeOverride("font_size", 18);
        title.Modulate = new Color(entry.AccentColorHex);
        vbox.AddChild(title);

        var maxHp = entry.MaxHpAtLevel(level);
        var dmgPct = Math.Round((entry.DamageMultiplierAtLevel(level) - 1.0f) * 100f);
        var stats = new Label
        {
            Text = $"HP {maxHp} · 移速 {entry.Speed:0.0}\n伤害 +{dmgPct:0}%\n技能：{entry.SkillName}",
            AutowrapMode = TextServer.AutowrapMode.WordSmart,
        };
        stats.AddThemeFontSizeOverride("font_size", 13);
        vbox.AddChild(stats);

        var desc = new Label
        {
            Text = entry.Description,
            AutowrapMode = TextServer.AutowrapMode.WordSmart,
            SizeFlagsVertical = SizeFlags.ExpandFill,
        };
        desc.AddThemeFontSizeOverride("font_size", 12);
        desc.Modulate = new Color("cbd5e1");
        vbox.AddChild(desc);

        var actionBtn = new Button
        {
            CustomMinimumSize = new Vector2(0, 36),
        };

        var charId = entry.Id;
        if (!isOwned)
        {
            actionBtn.Name = $"UnlockChar_{charId}";
            actionBtn.Text = $"解锁 ({entry.UnlockCost} 蓝币)";
            actionBtn.Disabled = loading || coins < entry.UnlockCost;
            actionBtn.Pressed += () => UnlockRequested?.Invoke(charId);
        }
        else if (level >= GameCatalog.MaxCharacterLevel)
        {
            actionBtn.Name = $"UpgradeChar_{charId}";
            actionBtn.Text = "已满级";
            actionBtn.Disabled = true;
        }
        else
        {
            var cost = GameCatalog.GetUpgradeCost(level);
            actionBtn.Name = $"UpgradeChar_{charId}";
            actionBtn.Text = $"升级 ({cost} 蓝币)";
            actionBtn.Disabled = loading || coins < cost;
            actionBtn.Pressed += () => UpgradeRequested?.Invoke(charId);
        }

        vbox.AddChild(actionBtn);
        return card;
    }

    private void EnsureWired()
    {
        if (_wired)
            return;
        _wired = true;

        var refreshBtn = GetNodeOrNull<Button>("%ShopRefreshButton");
        if (refreshBtn != null)
            refreshBtn.Pressed += () => RefreshRequested?.Invoke();

        var closeBtn = GetNodeOrNull<Button>("%ShopCloseButton");
        if (closeBtn != null)
            closeBtn.Pressed += () => CloseRequested?.Invoke();
    }
}
