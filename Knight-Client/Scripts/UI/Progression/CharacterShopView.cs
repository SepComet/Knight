#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Battle;
using SepCore.UI.Auth.Services;
using SepCore.UI.Common;

namespace SepCore.UI.Progression;

/// <summary>大厅「角色与养成」弹窗面板视图：展示像素立绘、5 星级槽、属性芯片与蓝晶图标标价按钮。</summary>
public partial class CharacterShopView : PanelContainer
{
    public event Action<uint>? UnlockRequested;
    public event Action<uint>? UpgradeRequested;
    public event Action? RefreshRequested;
    public event Action? CloseRequested;

    private bool _wired;
    private CurrencyBadge? _headerCoinsBadge;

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

        _headerCoinsBadge?.SetBalance(CurrencyKind.BlueCoin, coins);

        var legacyCoinsLabel = GetNodeOrNull<Label>("%ShopCoinsLabel");
        if (legacyCoinsLabel != null)
            legacyCoinsLabel.Visible = false;

        var statusLabel = GetNodeOrNull<Label>("%ShopStatusLabel");
        if (statusLabel != null)
        {
            if (loading)
                statusLabel.Text = "正在同步档案…";
            else if (!string.IsNullOrWhiteSpace(statusMessage))
                statusLabel.Text = statusMessage;
            else
                statusLabel.Text = $"已解锁 {ownedCharacters.Count}/{GameCatalog.Characters.Count}";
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
            ThemeTypeVariation = UiPalette.VarCardPanel,
            CustomMinimumSize = new Vector2(208f, 360f),
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            TooltipText = entry.Description,
        };

        var vbox = new VBoxContainer();
        vbox.AddThemeConstantOverride("separation", 10);
        card.AddChild(vbox);

        // 1. 顶部内凹像素立绘框
        var portraitWell = new PanelContainer
        {
            ThemeTypeVariation = UiPalette.VarRecessedPanel,
            CustomMinimumSize = new Vector2(0f, 84f),
        };
        var portraitCenter = new CenterContainer();
        portraitCenter.AddChild(UiActorArt.CreateCharacterPortrait(entry.Id, isOwned, sizePx: 52));
        portraitWell.AddChild(portraitCenter);
        vbox.AddChild(portraitWell);

        // 2. 角色名称（不拼 Lv.xx 或 (未解锁)）
        var title = new Label
        {
            Text = entry.DisplayName,
            HorizontalAlignment = HorizontalAlignment.Center,
        };
        title.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
        title.Modulate = isOwned ? new Color(entry.AccentColorHex) : UiPalette.TextSecondary;
        vbox.AddChild(title);

        // 3. 5 星像素等级条（未解锁显示锁图标 + 空星槽）
        var starBar = new StarLevelBar(iconSizePx: 18);
        starBar.SizeFlagsHorizontal = SizeFlags.ShrinkCenter;
        starBar.Render(level, GameCatalog.MaxCharacterLevel, isOwned, iconSizePx: 18);
        vbox.AddChild(starBar);

        // 4. 2x2 属性图标芯片
        var maxHp = entry.MaxHpAtLevel(level);
        var dmgPct = Math.Round((entry.DamageMultiplierAtLevel(level) - 1.0f) * 100f);
        var statsGrid = new GridContainer
        {
            Columns = 2,
            SizeFlagsHorizontal = SizeFlags.ShrinkCenter,
        };
        statsGrid.AddThemeConstantOverride("h_separation", 18);
        statsGrid.AddThemeConstantOverride("v_separation", 6);
        statsGrid.AddChild(new StatBadge(UiStatKind.Hp, $"{maxHp}", iconSizePx: 18, fontSizePx: UiPalette.FontBody));
        statsGrid.AddChild(new StatBadge(UiStatKind.Shield, $"{entry.BaseShield}", iconSizePx: 18, fontSizePx: UiPalette.FontBody));
        statsGrid.AddChild(new StatBadge(UiStatKind.Attack, $"+{dmgPct:0}%", iconSizePx: 18, fontSizePx: UiPalette.FontBody));
        statsGrid.AddChild(new StatBadge(UiStatKind.Speed, $"{entry.Speed:0.#}", iconSizePx: 18, fontSizePx: UiPalette.FontBody));
        vbox.AddChild(statsGrid);

        // 5. 主动技能标签（含能量小标）
        var skillRow = new HBoxContainer
        {
            Alignment = BoxContainer.AlignmentMode.Center,
            SizeFlagsVertical = SizeFlags.ExpandFill,
        };
        skillRow.AddThemeConstantOverride("separation", 5);
        skillRow.AddChild(UiIcons.CreateInlineIcon(UiIcons.EnergyPath, 16, UiPalette.FontCaption, out _));
        var skillLabel = new Label
        {
            Text = entry.SkillName,
            VerticalAlignment = VerticalAlignment.Center,
            ClipText = true,
        };
        skillLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        skillLabel.Modulate = UiPalette.TextSecondary;
        skillRow.AddChild(skillLabel);
        vbox.AddChild(skillRow);

        // 6. 底部蓝晶图标标价按钮（严格保留 UnlockChar_ / UpgradeChar_ 节点名兼容 DevAgent）
        var charId = entry.Id;
        Button actionBtn;
        if (!isOwned)
        {
            actionBtn = PixelButtonFactory.CreatePriceButton(
                "解锁",
                CurrencyKind.BlueCoin,
                entry.UnlockCost,
                coins,
                UiPalette.VarPrimaryButton,
                out _,
                new Vector2(0f, 42f));
            actionBtn.Name = $"UnlockChar_{charId}";
            actionBtn.Disabled = loading || coins < entry.UnlockCost;
            actionBtn.Pressed += () => UnlockRequested?.Invoke(charId);
        }
        else if (level >= GameCatalog.MaxCharacterLevel)
        {
            actionBtn = PixelButtonFactory.CreateButton("MAX", UiPalette.VarSecondaryButton, new Vector2(0f, 42f));
            actionBtn.Name = $"UpgradeChar_{charId}";
            actionBtn.Disabled = true;
        }
        else
        {
            var cost = GameCatalog.GetUpgradeCost(level);
            actionBtn = PixelButtonFactory.CreatePriceButton(
                "升级",
                CurrencyKind.BlueCoin,
                cost,
                coins,
                UiPalette.VarPrimaryButton,
                out _,
                new Vector2(0f, 42f));
            actionBtn.Name = $"UpgradeChar_{charId}";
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

        var coinsSlot = GetNodeOrNull<Control>("%ShopCoinsSlot");
        if (coinsSlot != null && _headerCoinsBadge == null)
        {
            _headerCoinsBadge = new CurrencyBadge(CurrencyKind.BlueCoin, iconSizePx: 22, fontSizePx: UiPalette.FontBody);
            coinsSlot.AddChild(_headerCoinsBadge);
            _headerCoinsBadge.SetBalance(CurrencyKind.BlueCoin, 0);
        }

        var refreshBtn = GetNodeOrNull<Button>("%ShopRefreshButton");
        if (refreshBtn != null)
        {
            AttachGhostIcon(refreshBtn, UiIcons.RefreshPath);
            refreshBtn.Pressed += () => RefreshRequested?.Invoke();
        }

        var closeBtn = GetNodeOrNull<Button>("%ShopCloseButton");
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
