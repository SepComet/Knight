#nullable enable
using Godot;

namespace SepCore.UI.Common;

/// <summary>双货币语义枚举：局外永久货币（灵魂蓝晶）与局内单局货币（地牢金币）。</summary>
public enum CurrencyKind
{
    BlueCoin = 0,
    DungeonGold = 1,
}

/// <summary>通用属性/状态芯片语义枚举。</summary>
public enum UiStatKind
{
    Hp = 0,
    Shield = 1,
    Energy = 2,
    Attack = 3,
    Speed = 4,
    Lock = 5,
    TrophyGold = 6,
    TrophySilver = 7,
}

/// <summary>
/// 全局 UI 视觉令牌唯一真源（对应 Docs/UI-视觉设计规范.md）。
/// 统一“暗铁石板 + 暖金琥珀”色彩体系、点阵整数倍字阶与 ThemeTypeVariation 常量。
/// </summary>
public static class UiPalette
{
    // 1. 像素倍率与规范字阶（基于 10px 中文点阵回退字体）
    public const int ArtPixelScale = 2;
    public const int FontBrand = 60;          // 6x
    public const int FontPrimaryTitle = 30;   // 3x
    public const int FontSecondaryTitle = 20; // 2x
    public const int FontBody = 20;           // 2x
    public const int FontCaption = 15;        // 1.5x 紧凑辅助说明
    public const int FontMicro = 10;          // 1x 世界空间极小标签

    // 2. 标准 ThemeTypeVariation 名称（使用 const string 避免脱离 Godot 引擎宿主执行纯 .NET 单元测试时触发 StringName 原生互操作崩溃）
    public const string VarPrimaryButton = "PrimaryButton";
    public const string VarSecondaryButton = "SecondaryButton";
    public const string VarDangerButton = "DangerButton";
    public const string VarGhostButton = "GhostButton";
    public const string VarTabButton = "TabButton";

    public const string VarCardPanel = "CardPanel";
    public const string VarRecessedPanel = "RecessedPanel";

    public const string VarBrandTitle = "BrandTitle";
    public const string VarPrimaryTitle = "PrimaryTitle";
    public const string VarSecondaryTitle = "SecondaryTitle";
    public const string VarCaptionLabel = "CaptionLabel";

    // 3. 容器与表面层色彩令牌
    public static readonly Color ScreenBackdrop = new("0b0f19");
    public static readonly Color ModalDimmer = new(0.02f, 0.031f, 0.067f, 0.72f); // #050811B8
    public static readonly Color PanelSurface = new("141b29");
    public static readonly Color CardSurface = new("1b2436");
    public static readonly Color RecessedSurface = new("0b0f18");

    public static readonly Color RowEven = new(0.09f, 0.125f, 0.188f, 0.60f);     // #17203099
    public static readonly Color RowOdd = new(0f, 0f, 0f, 0f);
    public static readonly Color RowHover = new(0.145f, 0.20f, 0.294f, 0.80f);    // #25334BCC
    public static readonly Color RowSelected = new("2e405e");
    public static readonly Color RowSelectedBar = new("f59e0b");
    public static readonly Color Divider = new("243044");

    // 4. 文本层级令牌
    public static readonly Color TextPrimary = new("f4efe6");
    public static readonly Color TextSecondary = new("94a3b8");
    public static readonly Color TextMuted = new("59657a");
    public static readonly Color TextWarmAccent = new("f8c662");

    // 5. 游戏业务语义色（双货币严格分离，严禁混用）
    public static readonly Color BlueCoin = new("38bdf8");
    public static readonly Color DungeonGold = new("fbbf24");
    public static readonly Color StarFilled = new("facc15");
    public static readonly Color StarEmpty = new("475569");

    public static readonly Color StatHp = new("ef4444");
    public static readonly Color StatShield = new("2dd4bf");
    public static readonly Color StatEnergy = new("3b82f6");
    public static readonly Color StatAtk = new("fb923c");
    public static readonly Color StatSpd = new("a3e635");

    public static readonly Color StatusReady = new("4ade80");
    public static readonly Color StatusWarning = new("f59e0b");
    public static readonly Color StatusDanger = new("f87171");

    public static readonly Color RankGold = new("fde047");
    public static readonly Color RankSilver = new("e2e8f0");
    public static readonly Color RankBronze = new("fdba74");

    public static bool IsStandardFontSize(int sizePx) =>
        sizePx is FontMicro or FontCaption or FontBody or FontPrimaryTitle or FontBrand;

    public static Color ResolveCurrencyColor(CurrencyKind kind, bool affordable = true)
    {
        if (!affordable)
            return StatusDanger;
        return kind == CurrencyKind.BlueCoin ? BlueCoin : DungeonGold;
    }

    public static Color ResolveStatColor(UiStatKind kind) => kind switch
    {
        UiStatKind.Hp => StatHp,
        UiStatKind.Shield => StatShield,
        UiStatKind.Energy => StatEnergy,
        UiStatKind.Attack => StatAtk,
        UiStatKind.Speed => StatSpd,
        UiStatKind.TrophyGold => RankGold,
        UiStatKind.TrophySilver => RankSilver,
        _ => TextSecondary,
    };

    public static Color ResolveRankColor(int rank) => rank switch
    {
        1 => RankGold,
        2 => RankSilver,
        3 => RankBronze,
        _ => TextPrimary,
    };
}
