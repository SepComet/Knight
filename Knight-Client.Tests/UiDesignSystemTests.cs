using System;
using System.IO;
using System.Text.RegularExpressions;
using SepCore.Battle;
using SepCore.UI.Battle;
using SepCore.UI.Common;
using Xunit;

namespace SepCore.Tests;

public class UiDesignSystemTests
{
    private static string RepoRoot
    {
        get
        {
            var dir = new DirectoryInfo(AppContext.BaseDirectory);
            while (dir != null && !File.Exists(Path.Combine(dir.FullName, "AGENTS.md")))
                dir = dir.Parent;
            return dir?.FullName ?? throw new InvalidOperationException("Cannot locate repository root.");
        }
    }

    [Fact]
    public void PaletteSeparatesDualCurrencyColorsAndEnforcesFontScale()
    {
        var blue = UiPalette.ResolveCurrencyColor(CurrencyKind.BlueCoin, affordable: true);
        var gold = UiPalette.ResolveCurrencyColor(CurrencyKind.DungeonGold, affordable: true);
        var insufficient = UiPalette.ResolveCurrencyColor(CurrencyKind.BlueCoin, affordable: false);

        Assert.NotEqual(blue, gold);
        Assert.True(blue.B > blue.R, "BlueCoin must be ice-blue rather than yellow.");
        Assert.True(gold.R > gold.B, "DungeonGold must be warm amber-gold.");
        Assert.Equal(UiPalette.StatusDanger, insufficient);

        Assert.True(UiPalette.IsStandardFontSize(10));
        Assert.True(UiPalette.IsStandardFontSize(15));
        Assert.True(UiPalette.IsStandardFontSize(20));
        Assert.True(UiPalette.IsStandardFontSize(30));
        Assert.True(UiPalette.IsStandardFontSize(60));
        Assert.False(UiPalette.IsStandardFontSize(13));
        Assert.False(UiPalette.IsStandardFontSize(18));
        Assert.False(UiPalette.IsStandardFontSize(22));
    }

    [Fact]
    public void CurrencyBadgeFormatsPureNumbersWithoutExplanatoryWords()
    {
        var normal = CurrencyBadge.FormatNumber(1250);
        var reward = CurrencyBadge.FormatNumber(320, showPlusSign: true);
        var zero = CurrencyBadge.FormatNumber(0, showPlusSign: true);

        Assert.Equal("1,250", normal);
        Assert.Equal("+320", reward);
        Assert.Equal("0", zero);
        Assert.DoesNotContain("蓝币", normal);
        Assert.DoesNotContain("金币", normal);
        Assert.DoesNotContain("G", normal);
    }

    [Fact]
    public void StarLevelBarComputesLockedPartialAndMaxedStates()
    {
        var locked = StarLevelBar.ComputeState(currentLevel: 3, maxLevel: 5, unlocked: false);
        Assert.False(locked.Unlocked);
        Assert.Equal(0, locked.FilledStars);
        Assert.Equal(5, locked.EmptyStars);
        Assert.False(locked.IsMaxed);

        var mid = StarLevelBar.ComputeState(currentLevel: 3, maxLevel: 5, unlocked: true);
        Assert.True(mid.Unlocked);
        Assert.Equal(3, mid.FilledStars);
        Assert.Equal(2, mid.EmptyStars);
        Assert.False(mid.IsMaxed);

        var maxed = StarLevelBar.ComputeState(currentLevel: 9, maxLevel: 5, unlocked: true);
        Assert.True(maxed.IsMaxed);
        Assert.Equal(5, maxed.FilledStars);
        Assert.Equal(0, maxed.EmptyStars);
    }

    [Fact]
    public void BorderlessListRowAlternatesEvenOddAndPrioritizesSelection()
    {
        var even = BorderlessListRow.ResolveBackgroundColor(0, selected: false, hovered: false);
        var odd = BorderlessListRow.ResolveBackgroundColor(1, selected: false, hovered: false);
        var hovered = BorderlessListRow.ResolveBackgroundColor(1, selected: false, hovered: true);
        var selected = BorderlessListRow.ResolveBackgroundColor(0, selected: true, hovered: true);

        Assert.Equal(UiPalette.RowEven, even);
        Assert.Equal(UiPalette.RowOdd, odd);
        Assert.NotEqual(even, odd);
        Assert.Equal(UiPalette.RowHover, hovered);
        Assert.Equal(UiPalette.RowSelected, selected);
    }

    [Fact]
    public void KnightUiThemePreservesUidAndAllReferencedAssetsExist()
    {
        var clientDir = Path.Combine(RepoRoot, "Knight-Client");
        var themePath = Path.Combine(clientDir, "Prefabs", "UI", "KnightUI.tres");
        Assert.True(File.Exists(themePath));

        var content = File.ReadAllText(themePath);
        Assert.Contains("uid=\"uid://pngc76s6u1a\"", content);
        Assert.Contains("default_font_size = 20", content);

        foreach (var requiredVariation in new[]
        {
            "PrimaryButton/",
            "SecondaryButton/",
            "DangerButton/",
            "GhostButton/",
            "TabButton/",
            "CardPanel/",
            "RecessedPanel/",
            "BrandTitle/",
            "PrimaryTitle/",
            "SecondaryTitle/",
            "CaptionLabel/",
        })
        {
            Assert.Contains(requiredVariation, content);
        }

        // PrimaryButton and SecondaryButton must no longer share the exact same normal stylebox/texture.
        Assert.Contains("PrimaryButton/styles/normal = SubResource(\"PrimaryButton_normal\")", content);
        Assert.Contains("SecondaryButton/styles/normal = SubResource(\"SecondaryButton_normal\")", content);
        Assert.Contains("texture = ExtResource(\"tex_primary_normal\")", content);
        Assert.Contains("texture = ExtResource(\"tex_secondary_normal\")", content);

        var matches = Regex.Matches(content, "path=\"res://([^\"]+)\"");
        Assert.NotEmpty(matches);
        foreach (Match m in matches)
        {
            var rel = m.Groups[1].Value.Replace('/', Path.DirectorySeparatorChar);
            var fullPath = Path.Combine(clientDir, rel);
            Assert.True(File.Exists(fullPath), $"Missing theme external resource: {fullPath}");
        }

        foreach (var iconRes in new[]
        {
            UiIcons.CoinBluePath,
            UiIcons.CoinGoldPath,
            UiIcons.StarFilledPath,
            UiIcons.StarEmptyPath,
            UiIcons.LockPath,
            UiIcons.ClosePath,
            UiIcons.RefreshPath,
            UiIcons.AccountPath,
            UiIcons.SettingsPath,
            UiIcons.QuitPath,
            UiIcons.HpPath,
            UiIcons.ShieldPath,
            UiIcons.EnergyPath,
            UiIcons.AttackPath,
            UiIcons.SpeedPath,
            UiIcons.SwapPath,
        })
        {
            var rel = iconRes["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            var fullPath = Path.Combine(clientDir, rel);
            Assert.True(File.Exists(fullPath), $"Missing UI icon PNG: {fullPath}");
            Assert.True(File.Exists(fullPath + ".import"), $"Missing Godot .import metadata: {fullPath}.import");
            AssertPngDimensions(fullPath, expectedW: 24, expectedH: 24);
        }

        for (var weaponId = 1u; weaponId <= 7u; weaponId++)
        {
            var rel = UiIcons.GetWeaponIconPath(weaponId)["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            var fullPath = Path.Combine(clientDir, rel);
            Assert.True(File.Exists(fullPath), $"Missing weapon PNG: {fullPath}");
            Assert.True(File.Exists(fullPath + ".import"), $"Missing Godot .import metadata: {fullPath}.import");
            AssertPngDimensions(fullPath, expectedW: 48, expectedH: 24);
        }

        for (var charId = 1u; charId <= 4u; charId++)
        {
            var rel = UiActorArt.GetCharacterIdleSheetPath(charId)["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            Assert.True(File.Exists(Path.Combine(clientDir, rel)), $"Missing character sprite: {rel}");
        }

        var fontVariationPath = Path.Combine(
            clientDir, "Textures", "Ninja Adventure - Asset Pack", "Ui", "Font", "UIFont.tres");
        Assert.Contains("spacing_top = -4", File.ReadAllText(fontVariationPath));

        Assert.Equal(0, UiIcons.ResolveInlineIconTopOffset(UiPalette.FontBody));
        Assert.Equal(0, UiIcons.ResolveInlineIconTopOffset(UiPalette.FontCaption));
        Assert.Equal(0, UiIcons.ResolveInlineIconTopOffset(UiPalette.FontMicro));
    }

    [Fact]
    public void LobbyScenesUseUnifiedThemeAndEliminateLegacyTextAndBorders()
    {
        var uiDir = Path.Combine(RepoRoot, "Knight-Client", "Prefabs", "UI");
        foreach (var sceneName in new[]
        {
            "MainMenu.tscn",
            "LoginForm.tscn",
            "RoomPasswordDialog.tscn",
            "RoomSelection.tscn",
            "RoomListItem.tscn",
            "WaitingRoom.tscn",
            "WaitingPlayerItem.tscn",
        })
        {
            var text = File.ReadAllText(Path.Combine(uiDir, sceneName));
            Assert.DoesNotContain("Theme Wood/button_", text);
            Assert.DoesNotContain("蓝币余额：", text);
            Assert.DoesNotContain("出战角色：", text);
            Assert.DoesNotContain("初始武器：", text);
        }

        var waitingText = File.ReadAllText(Path.Combine(uiDir, "WaitingRoom.tscn"));
        Assert.DoesNotContain("OptionButton", waitingText);
        Assert.Contains("CharacterTiles", waitingText);
        Assert.DoesNotContain("WeaponTiles", waitingText);
        Assert.Contains("DangerButton", waitingText);

        LubanTestBootstrap.ReloadFromExportedTres();
        Assert.Equal(5, GameCatalog.MaxCharacterLevel);
        Assert.Equal(5, StarLevelBar.ComputeState(5, GameCatalog.MaxCharacterLevel, unlocked: true).FilledStars);
    }

    [Fact]
    public void BattleAndSettlementScenesUsePixelAssetsAndEliminateLegacyArtifacts()
    {
        var clientDir = Path.Combine(RepoRoot, "Knight-Client");
        var uiDir = Path.Combine(clientDir, "Prefabs", "UI");

        var battleAssets = new (string ResPath, int W, int H)[]
        {
            (UiIcons.JoystickBasePath, 192, 192),
            (UiIcons.JoystickKnobPath, 76, 76),
            (UiIcons.CircleAttackNormalPath, 132, 132),
            (UiIcons.CircleAttackPressedPath, 132, 132),
            (UiIcons.CirclePickupNormalPath, 132, 132),
            (UiIcons.CirclePickupPressedPath, 132, 132),
            (UiIcons.CircleBuyNormalPath, 132, 132),
            (UiIcons.CircleBuyPressedPath, 132, 132),
            (UiIcons.CircleSkillNormalPath, 92, 92),
            (UiIcons.CircleSkillPressedPath, 92, 92),
            (UiIcons.CircleSwitchNormalPath, 88, 88),
            (UiIcons.CircleSwitchPressedPath, 88, 88),
            (UiIcons.ActionAttackIconPath, 48, 48),
            (UiIcons.ActionPickupIconPath, 48, 48),
            (UiIcons.ActionBuyIconPath, 48, 48),
            (UiIcons.ActionSkillIconPath, 36, 36),
            (UiIcons.ActionSwitchIconPath, 36, 36),
            (UiIcons.MinimapCircleBgPath, 148, 148),
        };
        foreach (var (resPath, expectedW, expectedH) in battleAssets)
        {
            var rel = resPath["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            var fullPath = Path.Combine(clientDir, rel);
            Assert.True(File.Exists(fullPath), $"Missing battle PNG: {fullPath}");
            Assert.True(File.Exists(fullPath + ".import"), $"Missing Godot .import metadata: {fullPath}.import");
            AssertPngDimensions(fullPath, expectedW, expectedH);
        }

        var hudText = File.ReadAllText(Path.Combine(uiDir, "GameHUD.tscn"));
        Assert.DoesNotContain(".svg", hudText);
        Assert.DoesNotContain("corner_radius", hudText);
        Assert.DoesNotContain("金币 0 G", hudText);
        Assert.Contains("GoldBadgeHost", hudText);
        Assert.Contains("StatusBottomRow", hudText);
        Assert.DoesNotContain("[node name=\"StatusBottomRow\" type=\"HBoxContainer\" parent=\"StatusColumn/StatusPanel/Stats\"", hudText);
        Assert.Contains("[node name=\"StatusBottomRow\" type=\"HBoxContainer\" parent=\"StatusColumn/StatusBottomMargin\"", hudText);
        Assert.Contains("[node name=\"DungeonPanel\" type=\"VBoxContainer\"", hudText);
        Assert.Contains("icon_hp.png", hudText);
        Assert.Contains("icon_shield.png", hudText);
        Assert.Contains("icon_energy.png", hudText);

        var touchText = File.ReadAllText(Path.Combine(uiDir, "TouchControls.tscn"));
        Assert.DoesNotContain("BackgroundWood.png", touchText);
        Assert.DoesNotContain("BackgroundIron", touchText);
        Assert.DoesNotContain("Ui/Skill Icon/", touchText);
        foreach (var requiredUnique in new[]
        {
            "[node name=\"MoveJoystick\"",
            "[node name=\"JoystickKnob\"",
            "[node name=\"CombatActions\"",
            "[node name=\"AttackButton\"",
            "[node name=\"SwitchWeaponButton\"",
            "[node name=\"SkillButton\"",
            "[node name=\"InteractButton\"",
        })
        {
            Assert.Contains(requiredUnique, touchText);
        }
        Assert.Contains("btn_circle_switch_normal.png", touchText);
        Assert.Contains("icon_action_switch.png", touchText);
        Assert.DoesNotContain("WeaponPrimaryIcon", touchText);
        Assert.DoesNotContain("WeaponEnergyLabel", touchText);

        var resultText = File.ReadAllText(Path.Combine(uiDir, "GameResult.tscn"));
        Assert.DoesNotContain("corner_radius", resultText);
        Assert.DoesNotContain("CoinsBreakdownPanelStyle", resultText);
        Assert.Contains("StyleType = &\"PrimaryButton\"", resultText);
        Assert.Contains("icon_coin_blue.png", resultText);

        Assert.False(NetSyncDebugModel.Default.Expanded);

        // Circular minimap padding must keep all room corners strictly inside radius 74px.
        var circularMinimap = new DungeonMinimapModel(
            MajorStage: 1,
            MinorStage: 3,
            TotalMinorStages: 3,
            CurrentNodeId: 2,
            Nodes: new[]
            {
                new DungeonMinimapNode(1, 0, 0, 1, DungeonRoomRole.Start, DungeonDoorMask.East, true, true),
                new DungeonMinimapNode(2, 1, 0, 2, DungeonRoomRole.Shop, DungeonDoorMask.West | DungeonDoorMask.North | DungeonDoorMask.East, true, true),
                new DungeonMinimapNode(3, 1, 1, 3, DungeonRoomRole.Supply, DungeonDoorMask.South, false, false),
                new DungeonMinimapNode(4, 2, 0, 9, DungeonRoomRole.Boss, DungeonDoorMask.West, false, false),
            });
        var layout = DungeonMinimapLayoutCalculator.Build(circularMinimap, 148f, 148f, northIsPositiveY: true, padding: 27f);
        Assert.Equal(4, layout.Cells.Count);
        foreach (var cell in layout.Cells)
        {
            var pts = new[]
            {
                cell.Rect.Position,
                new Godot.Vector2(cell.Rect.End.X, cell.Rect.Position.Y),
                new Godot.Vector2(cell.Rect.Position.X, cell.Rect.End.Y),
                cell.Rect.End,
            };
            foreach (var p in pts)
            {
                var dx = p.X - 74f;
                var dy = p.Y - 74f;
                Assert.True(dx * dx + dy * dy <= 71f * 71f, $"Cell corner {p} overflows circular minimap.");
            }
        }
    }

    private static void AssertPngDimensions(string pngPath, int expectedW, int expectedH)
    {
        using var fs = File.OpenRead(pngPath);
        Span<byte> hdr = stackalloc byte[24];
        Assert.Equal(24, fs.Read(hdr));
        var w = (hdr[16] << 24) | (hdr[17] << 16) | (hdr[18] << 8) | hdr[19];
        var h = (hdr[20] << 24) | (hdr[21] << 16) | (hdr[22] << 8) | hdr[23];
        Assert.Equal(expectedW, w);
        Assert.Equal(expectedH, h);
    }
}
