#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.UI.Common;

/// <summary>全局像素符号贴图路径字典与最近邻 TextureRect 构造器。</summary>
public static class UiIcons
{
    public const string CoinBluePath = "res://Textures/UI/Icons/icon_coin_blue.png";
    public const string CoinGoldPath = "res://Textures/UI/Icons/icon_coin_gold.png";
    public const string StarFilledPath = "res://Textures/UI/Icons/icon_star_filled.png";
    public const string StarEmptyPath = "res://Textures/UI/Icons/icon_star_empty.png";
    public const string LockPath = "res://Textures/UI/Icons/icon_lock.png";
    public const string ClosePath = "res://Textures/UI/Icons/icon_close.png";
    public const string RefreshPath = "res://Textures/UI/Icons/icon_refresh.png";
    public const string AccountPath = "res://Textures/UI/Icons/icon_account.png";
    public const string SettingsPath = "res://Textures/UI/Icons/icon_settings.png";
    public const string QuitPath = "res://Textures/UI/Icons/icon_quit.png";

    public const string HpPath = "res://Textures/UI/Icons/icon_hp.png";
    public const string ShieldPath = "res://Textures/UI/Icons/icon_shield.png";
    public const string EnergyPath = "res://Textures/UI/Icons/icon_energy.png";
    public const string AttackPath = "res://Textures/UI/Icons/icon_atk.png";
    public const string SpeedPath = "res://Textures/UI/Icons/icon_spd.png";
    public const string SwapPath = "res://Textures/UI/Icons/icon_swap.png";

    public const string JoystickBasePath = "res://Textures/UI/Battle/joystick_base.png";
    public const string JoystickKnobPath = "res://Textures/UI/Battle/joystick_knob.png";
    public const string CircleAttackNormalPath = "res://Textures/UI/Battle/btn_circle_attack_normal.png";
    public const string CircleAttackPressedPath = "res://Textures/UI/Battle/btn_circle_attack_pressed.png";
    public const string CirclePickupNormalPath = "res://Textures/UI/Battle/btn_circle_pickup_normal.png";
    public const string CirclePickupPressedPath = "res://Textures/UI/Battle/btn_circle_pickup_pressed.png";
    public const string CircleBuyNormalPath = "res://Textures/UI/Battle/btn_circle_buy_normal.png";
    public const string CircleBuyPressedPath = "res://Textures/UI/Battle/btn_circle_buy_pressed.png";
    public const string CircleSkillNormalPath = "res://Textures/UI/Battle/btn_circle_skill_normal.png";
    public const string CircleSkillPressedPath = "res://Textures/UI/Battle/btn_circle_skill_pressed.png";
    public const string CircleSwitchNormalPath = "res://Textures/UI/Battle/btn_circle_switch_normal.png";
    public const string CircleSwitchPressedPath = "res://Textures/UI/Battle/btn_circle_switch_pressed.png";
    public const string ActionAttackIconPath = "res://Textures/UI/Battle/icon_action_attack.png";
    public const string ActionPickupIconPath = "res://Textures/UI/Battle/icon_action_pickup.png";
    public const string ActionBuyIconPath = "res://Textures/UI/Battle/icon_action_buy.png";
    public const string ActionSkillIconPath = "res://Textures/UI/Battle/icon_action_skill.png";
    public const string ActionSwitchIconPath = "res://Textures/UI/Battle/icon_action_switch.png";
    public const string MinimapCircleBgPath = "res://Textures/UI/Battle/minimap_circle_bg.png";

    public const string GoldCupPath = "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/GoldCup.png";
    public const string SilverCupPath = "res://Textures/Ninja Adventure - Asset Pack/Items/Treasure/SilverCup.png";

    private static readonly Dictionary<string, Texture2D?> Cache = new();

    public static string GetCurrencyIconPath(CurrencyKind kind) =>
        kind == CurrencyKind.BlueCoin ? CoinBluePath : CoinGoldPath;

    public static string GetWeaponIconPath(uint weaponId)
    {
        return weaponId switch
        {
            <= 1u => "res://Textures/UI/Weapons/weapon_1.png",
            >= 2u and <= 14u => $"res://Textures/UI/Weapons/weapon_{weaponId}.png",
            15u => "res://Textures/UI/Weapons/weapon_5.png",   // 复合长弓
            16u => "res://Textures/UI/Weapons/weapon_7.png",   // 脉冲激光枪
            17u => "res://Textures/UI/Weapons/weapon_2.png",   // 凛冬喷射器
            18u => "res://Textures/UI/Weapons/weapon_12.png",  // 回旋飞刃
            19u => "res://Textures/UI/Weapons/weapon_4.png",   // 感应毒雷
            20u => "res://Textures/UI/Weapons/weapon_14.png",  // 震地重锤
            21u => "res://Textures/UI/Weapons/weapon_9.png",   // 圣光医疗枪
            22u => "res://Textures/UI/Weapons/weapon_7.png",   // 引力牵引枪
            23u => "res://Textures/UI/Weapons/weapon_8.png",   // 标记信号枪
            _ => "res://Textures/UI/Weapons/weapon_8.png",
        };
    }

    /// <summary>
    /// 字体 UIFont.tres 已通过 spacing_top = -4 收敛 NormalFont.ttf 的顶部多余留白，行内像素图标保持与文字中心齐平（0px 偏移）。
    /// </summary>
    public static int ResolveInlineIconTopOffset(int fontSizePx) => 0;

    public static string GetStatIconPath(UiStatKind kind) => kind switch
    {
        UiStatKind.Hp => HpPath,
        UiStatKind.Shield => ShieldPath,
        UiStatKind.Energy => EnergyPath,
        UiStatKind.Attack => AttackPath,
        UiStatKind.Speed => SpeedPath,
        UiStatKind.Lock => LockPath,
        UiStatKind.TrophyGold => GoldCupPath,
        UiStatKind.TrophySilver => SilverCupPath,
        _ => StarFilledPath,
    };

    public static Texture2D? Load(string resPath)
    {
        if (string.IsNullOrEmpty(resPath))
            return null;

        if (Cache.TryGetValue(resPath, out var cached) && cached != null)
            return cached;

        Texture2D? loaded = null;
        if (ResourceLoader.Exists(resPath))
        {
            loaded = GD.Load<Texture2D>(resPath);
        }
        if (loaded == null)
        {
            var absPath = ProjectSettings.GlobalizePath(resPath);
            if (System.IO.File.Exists(absPath))
            {
                var img = Image.LoadFromFile(absPath);
                if (img != null && !img.IsEmpty())
                    loaded = ImageTexture.CreateFromImage(img);
            }
        }

        if (loaded != null)
            Cache[resPath] = loaded;
        return loaded;
    }

    public static TextureRect CreatePixelIcon(string resPath, int sizePx = 22)
    {
        return new TextureRect
        {
            Texture = Load(resPath),
            CustomMinimumSize = new Vector2(sizePx, sizePx),
            ExpandMode = TextureRect.ExpandModeEnum.IgnoreSize,
            StretchMode = TextureRect.StretchModeEnum.KeepAspectCentered,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
            MouseFilter = Control.MouseFilterEnum.Ignore,
            SizeFlagsVertical = Control.SizeFlags.ShrinkCenter,
        };
    }

    public static MarginContainer CreateInlineIcon(
        string resPath,
        int sizePx,
        int fontSizePx,
        out TextureRect iconRect)
    {
        var holder = new MarginContainer
        {
            MouseFilter = Control.MouseFilterEnum.Ignore,
            SizeFlagsVertical = Control.SizeFlags.ShrinkCenter,
        };
        holder.AddThemeConstantOverride("margin_top", ResolveInlineIconTopOffset(fontSizePx));

        iconRect = CreatePixelIcon(resPath, sizePx);
        holder.AddChild(iconRect);
        return holder;
    }
}
