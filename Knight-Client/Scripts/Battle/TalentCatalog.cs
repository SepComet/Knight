#nullable enable
using System;
using System.Collections.Generic;

namespace SepCore.Battle;

/// <summary>局内天赋分类：通用流派（1..7、13..16）与多人专属（8..12、17..18）。</summary>
public enum TalentCategory
{
    General = 1,
    Coop = 2,
}

/// <summary>单个局内天赋静态元数据（纯 C#，与服务端 18 个局内天赋 ID 1..18 严格对齐）。</summary>
public sealed record TalentCatalogEntry(
    uint Id,
    string Name,
    string ShortName,
    TalentCategory Category,
    string CategoryLabel,
    string Description,
    string AccentColorHex)
{
    public bool IsCoop => Category == TalentCategory.Coop;
}

/// <summary>
/// 局内三选一天赋静态目录（纯 C#，可脱离 Godot 单元测试）。
/// 精确定义 18 个局内天赋（ID 1..18）：
/// - 通用流派（1..7、13..16）：子弹反弹+1、暴击回蓝、精准暴击、近战强化、破盾冲击波、生命护盾扩容、技能极速、多重火力、剑气纵横、元素剧变、雷霆脉动；
/// - 多人专属（8..12、17..18）：并肩作战、场域共鸣回蓝、协战护盾、浴火救援、战术补给、巨化力场、元素共鸣弹。
/// </summary>
public static class TalentCatalog
{
    public const int TotalTalentCount = 18;
    public const uint MinTalentId = 1u;
    public const uint MaxTalentId = 18u;

    public const string GeneralCategoryLabel = "通用流派";
    public const string CoopCategoryLabel = "多人专属";

    /// <summary>通用流派徽章主色（暖金）。</summary>
    public const string GeneralBadgeColorHex = "f59e0b";

    /// <summary>多人专属徽章主色（翡翠青）。</summary>
    public const string CoopBadgeColorHex = "2dd4bf";

    private static readonly TalentCatalogEntry[] Entries =
    {
        // —— 通用流派（1..7）——
        new(
            Id: 1u,
            Name: "子弹反弹+1",
            ShortName: "弹反+1",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "远程子弹碰墙额外反弹 1 次，扩展覆盖角度并强化折射清场。",
            AccentColorHex: "f59e0b"),
        new(
            Id: 2u,
            Name: "暴击回蓝",
            ShortName: "暴回蓝",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "暴击命中敌人时回复 +4 能量（冷却 0.25 秒），保障重武器持续输出。",
            AccentColorHex: "38bdf8"),
        new(
            Id: 3u,
            Name: "精准暴击",
            ShortName: "精准暴",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "基础暴击率 +12%，远程武器散布收窄 35%，输出更精准致命。",
            AccentColorHex: "fbbf24"),
        new(
            Id: 4u,
            Name: "近战强化",
            ShortName: "近战强",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "近战范围 +25%，消弹每发回复 +3 能量（单次上限 +9）。",
            AccentColorHex: "fb923c"),
        new(
            Id: 5u,
            Name: "破盾冲击波",
            ShortName: "破盾波",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "护盾破碎瞬间引发 3.5u 范围 30 点冲击伤害并清除周围敌弹（冷却 5 秒）。",
            AccentColorHex: "f97316"),
        new(
            Id: 6u,
            Name: "生命护盾扩容",
            ShortName: "血盾扩",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "永久提升 +20 最大生命与 +15 最大护盾，并立即回复对应血盾。",
            AccentColorHex: "facc15"),
        new(
            Id: 7u,
            Name: "技能极速",
            ShortName: "技极速",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "主动技能冷却缩短 20%，更频繁施放核心战术技能。",
            AccentColorHex: "eab308"),

        // —— 多人专属（8..12）——
        new(
            Id: 8u,
            Name: "并肩作战",
            ShortName: "并肩战",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "靠近 4.5u 内任意存活站立队友时攻速 +15%，抱团推进火力全开。",
            AccentColorHex: "2dd4bf"),
        new(
            Id: 9u,
            Name: "场域共鸣回蓝",
            ShortName: "共鸣蓝",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "子弹穿过队友技能交互物时回复 +5 能量（冷却 0.3 秒），畅享协作增幅。",
            AccentColorHex: "34d399"),
        new(
            Id: 10u,
            Name: "协战护盾",
            ShortName: "协战盾",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "队友或自己击杀敌人时回复 +6 护盾（冷却 1 秒），前排推进更稳健。",
            AccentColorHex: "14b8a6"),
        new(
            Id: 11u,
            Name: "浴火救援",
            ShortName: "浴火救",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "救援队友或被拉起后，双方共同获得 5 秒狂暴增益（攻速/移速/暴击提升）。",
            AccentColorHex: "10b981"),
        new(
            Id: 12u,
            Name: "战术补给",
            ShortName: "战补给",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "进入新小关或清完战斗房时，全队存活玩家额外恢复 +15 护盾与 +20 能量。",
            AccentColorHex: "06b6d4"),

        // —— 高显性质变天赋（通用 13..16 / 多人专属 17..18）——
        new(
            Id: 13u,
            Name: "多重火力",
            ShortName: "多重弹",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "散射武器额外发射 +2 枚弹丸（扇角扩大 20%），单发远程与光束武器额外分裂 1 道 65% 伤害副弹道。",
            AccentColorHex: "f43f5e"),
        new(
            Id: 14u,
            Name: "剑气纵横",
            ShortName: "剑气斩",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "每次近战攻击额外斩出一道射程 6.0u、穿透 2 目标的 65% 伤害剑气；靠近增幅场域时升级为三道扇形剑气。",
            AccentColorHex: "38bdf8"),
        new(
            Id: 15u,
            Name: "元素剧变",
            ShortName: "元素爆",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "跨元素反应爆炸范围与伤害 +35%；击杀带有元素异常的敌人时引发 2.8u 元素瘟疫新星，传染异常并造成 22 点爆发伤害。",
            AccentColorHex: "a855f7"),
        new(
            Id: 16u,
            Name: "雷霆脉动",
            ShortName: "雷脉动",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "施放主动技能瞬间向周围 4.5u 内最多 3 名敌人劈下雷霆电弧，造成 28 点伤害并附加 3 秒感电。",
            AccentColorHex: "60a5fa"),
        new(
            Id: 17u,
            Name: "巨化力场",
            ShortName: "巨力场",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "部署的技能交互物（战旗、棱镜、圣光阵、转换光盾、暗影残像）作用范围扩大 35%，持续时间延长 +2 秒。",
            AccentColorHex: "22d3ee"),
        new(
            Id: 18u,
            Name: "元素共鸣弹",
            ShortName: "共鸣弹",
            Category: TalentCategory.Coop,
            CategoryLabel: CoopCategoryLabel,
            Description: "靠近 5.0u 内站立队友或子弹穿过队友交互物时，无属性普攻与子弹自动轮流附魔火、冰、雷元素，高频触发跨元素反应。",
            AccentColorHex: "34d399"),
    };

    private static readonly Dictionary<uint, TalentCatalogEntry> ById = BuildIndex();

    private static Dictionary<uint, TalentCatalogEntry> BuildIndex()
    {
        var map = new Dictionary<uint, TalentCatalogEntry>(Entries.Length);
        foreach (var entry in Entries)
            map[entry.Id] = entry;
        return map;
    }

    public static IReadOnlyList<TalentCatalogEntry> All { get; } = Array.AsReadOnly(Entries);

    public static bool TryGet(uint talentId, out TalentCatalogEntry entry)
        => ById.TryGetValue(talentId, out entry!);

    public static TalentCatalogEntry Get(uint talentId)
    {
        if (ById.TryGetValue(talentId, out var entry))
            return entry;
        return new TalentCatalogEntry(
            Id: talentId,
            Name: $"未知天赋 #{talentId}",
            ShortName: $"天赋{talentId}",
            Category: TalentCategory.General,
            CategoryLabel: GeneralCategoryLabel,
            Description: "局内强化效果。",
            AccentColorHex: GeneralBadgeColorHex);
    }

    public static string GetCategoryLabel(TalentCategory category)
        => category == TalentCategory.Coop ? CoopCategoryLabel : GeneralCategoryLabel;

    public static string GetCategoryBadgeColorHex(TalentCategory category)
        => category == TalentCategory.Coop ? CoopBadgeColorHex : GeneralBadgeColorHex;
}
