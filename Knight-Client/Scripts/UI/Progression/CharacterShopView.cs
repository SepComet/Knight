#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Battle;
using SepCore.UI.Auth.Services;
using SepCore.UI.Common;

namespace SepCore.UI.Progression;

/// <summary>大厅「角色与养成」弹窗面板视图：展示像素立绘、7 星级槽、属性芯片、被动天赋、阶梯里程碑预览与蓝晶图标标价按钮。</summary>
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
            CustomMinimumSize = new Vector2(340f, 268f),
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            TooltipText = entry.Description,
        };

        var vbox = new VBoxContainer();
        vbox.AddThemeConstantOverride("separation", 6);
        card.AddChild(vbox);

        // 1. 顶部：左侧像素立绘 + 右侧名称/7 星等级条/主动技能
        var topRow = new HBoxContainer();
        topRow.AddThemeConstantOverride("separation", 10);

        var portraitWell = new PanelContainer
        {
            ThemeTypeVariation = UiPalette.VarRecessedPanel,
            CustomMinimumSize = new Vector2(64f, 64f),
        };
        var portraitCenter = new CenterContainer();
        portraitCenter.AddChild(UiActorArt.CreateCharacterPortrait(entry.Id, isOwned, sizePx: 46));
        portraitWell.AddChild(portraitCenter);
        topRow.AddChild(portraitWell);

        var headerCol = new VBoxContainer
        {
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            SizeFlagsVertical = SizeFlags.ShrinkCenter,
        };
        headerCol.AddThemeConstantOverride("separation", 4);

        var nameRow = new HBoxContainer();
        nameRow.AddThemeConstantOverride("separation", 6);
        var title = new Label
        {
            Text = entry.DisplayName,
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
        };
        title.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
        title.Modulate = isOwned ? new Color(entry.AccentColorHex) : UiPalette.TextSecondary;
        nameRow.AddChild(title);

        var skillRow = new HBoxContainer { Alignment = BoxContainer.AlignmentMode.End };
        skillRow.AddThemeConstantOverride("separation", 4);
        skillRow.AddChild(UiIcons.CreateInlineIcon(UiIcons.EnergyPath, 14, UiPalette.FontCaption, out _));
        var skillLabel = new Label
        {
            Text = entry.SkillName,
            VerticalAlignment = VerticalAlignment.Center,
        };
        skillLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        skillLabel.Modulate = UiPalette.TextWarmAccent;
        skillRow.AddChild(skillLabel);
        nameRow.AddChild(skillRow);
        headerCol.AddChild(nameRow);

        var starBar = new StarLevelBar(iconSizePx: 14);
        starBar.SizeFlagsHorizontal = SizeFlags.ShrinkBegin;
        starBar.Render(level, GameCatalog.MaxCharacterLevel, isOwned, iconSizePx: 14);
        headerCol.AddChild(starBar);
        topRow.AddChild(headerCol);
        vbox.AddChild(topRow);

        // 2. 当前等级三围（HP / 护盾 / 能量）与暴击 / 移速
        var maxHp = entry.MaxHpAtLevel(level);
        var maxShield = entry.MaxShieldAtLevel(level);
        var maxEnergy = entry.MaxEnergyAtLevel(level);
        var critPct = Math.Round(entry.CritRateAtLevel(level) * 100f);
        var statsGrid = new GridContainer
        {
            Columns = 3,
            SizeFlagsHorizontal = SizeFlags.ShrinkCenter,
        };
        statsGrid.AddThemeConstantOverride("h_separation", 12);
        statsGrid.AddThemeConstantOverride("v_separation", 4);
        statsGrid.AddChild(new StatBadge(UiStatKind.Hp, $"{maxHp}", iconSizePx: 15, fontSizePx: UiPalette.FontCaption));
        statsGrid.AddChild(new StatBadge(UiStatKind.Shield, $"{maxShield}", iconSizePx: 15, fontSizePx: UiPalette.FontCaption));
        statsGrid.AddChild(new StatBadge(UiStatKind.Energy, $"{maxEnergy}", iconSizePx: 15, fontSizePx: UiPalette.FontCaption));
        statsGrid.AddChild(new StatBadge(UiStatKind.Attack, $"暴{critPct:0}%", iconSizePx: 15, fontSizePx: UiPalette.FontCaption));
        statsGrid.AddChild(new StatBadge(UiStatKind.Speed, $"{entry.Speed:0.#}", iconSizePx: 15, fontSizePx: UiPalette.FontCaption));
        vbox.AddChild(statsGrid);

        // 3. Lv6 被动天赋（未解锁暗色 / 已解锁亮色）
        var passiveUnlocked = isOwned && entry.IsPassiveUnlockedAtLevel(level);
        var passivePanel = new PanelContainer
        {
            ThemeTypeVariation = UiPalette.VarRecessedPanel,
            SizeFlagsVertical = SizeFlags.ExpandFill,
        };
        var passiveVBox = new VBoxContainer();
        passiveVBox.AddThemeConstantOverride("separation", 2);
        var passiveTitle = new Label
        {
            Text = string.IsNullOrWhiteSpace(entry.PassiveName)
                ? "专属被动"
                : $"Lv6 被动 · {entry.PassiveName}{(passiveUnlocked ? " [已解锁]" : "")}",
            ClipText = true,
        };
        passiveTitle.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        passiveTitle.Modulate = passiveUnlocked ? new Color("fde047") : UiPalette.TextMuted;
        passiveVBox.AddChild(passiveTitle);

        var passiveDesc = new Label
        {
            Text = entry.PassiveDescription,
            AutowrapMode = TextServer.AutowrapMode.WordSmart,
        };
        passiveDesc.AddThemeFontSizeOverride("font_size", UiPalette.FontMicro);
        passiveDesc.Modulate = passiveUnlocked ? UiPalette.TextPrimary : new Color(0.55f, 0.60f, 0.70f, 0.78f);
        passiveVBox.AddChild(passiveDesc);
        passivePanel.AddChild(passiveVBox);
        vbox.AddChild(passivePanel);

        // 4. 下一级里程碑简述
        var milestoneText = !isOwned
            ? $"解锁后 Lv2：{GameCatalog.GetMilestoneDescription(entry, 2)}"
            : (level >= GameCatalog.MaxCharacterLevel
                ? "已达最高星级 · 全里程碑解锁"
                : $"Lv{level + 1}：{GameCatalog.GetMilestoneDescription(entry, level + 1)}");
        var milestoneLabel = new Label
        {
            Text = milestoneText,
            HorizontalAlignment = HorizontalAlignment.Center,
            ClipText = true,
        };
        milestoneLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontMicro);
        milestoneLabel.Modulate = level >= GameCatalog.MaxCharacterLevel && isOwned
            ? new Color("4ade80")
            : new Color("7dd3fc");
        vbox.AddChild(milestoneLabel);

        // 5. 底部蓝晶图标标价按钮（严格保留 UnlockChar_ / UpgradeChar_ 节点名兼容 DevAgent）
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
                new Vector2(0f, 38f));
            actionBtn.Name = $"UnlockChar_{charId}";
            actionBtn.Disabled = loading || coins < entry.UnlockCost;
            actionBtn.Pressed += () => UnlockRequested?.Invoke(charId);
        }
        else if (level >= GameCatalog.MaxCharacterLevel)
        {
            actionBtn = PixelButtonFactory.CreateButton("MAX", UiPalette.VarSecondaryButton, new Vector2(0f, 38f));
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
                new Vector2(0f, 38f));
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
