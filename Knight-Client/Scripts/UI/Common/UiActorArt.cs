#nullable enable
using Godot;

namespace SepCore.UI.Common;

/// <summary>角色正面像素站姿立绘与武器像素贴图构造辅助类。</summary>
public static class UiActorArt
{
    public static string GetCharacterIdleSheetPath(uint characterId) => characterId switch
    {
        2u => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/Hunter/SeparateAnim/Idle.png",
        3u => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/NinjaMageBlack/SeparateAnim/Idle.png",
        4u => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/Monk/SeparateAnim/Idle.png",
        5u => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/KnightGold/SeparateAnim/Idle.png",
        6u => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/NinjaDark/SeparateAnim/Idle.png",
        _ => "res://Textures/Ninja Adventure - Asset Pack/Actor/Character/Knight/SeparateAnim/Idle.png",
    };

    public static TextureRect CreateCharacterPortrait(uint characterId, bool unlocked = true, int sizePx = 48)
    {
        var sheet = UiIcons.Load(GetCharacterIdleSheetPath(characterId));
        Texture2D? frameTex = null;
        if (sheet != null)
        {
            frameTex = new AtlasTexture
            {
                Atlas = sheet,
                Region = new Rect2(0f, 0f, 16f, 16f),
            };
        }

        return new TextureRect
        {
            Texture = frameTex,
            CustomMinimumSize = new Vector2(sizePx, sizePx),
            ExpandMode = TextureRect.ExpandModeEnum.IgnoreSize,
            StretchMode = TextureRect.StretchModeEnum.KeepAspectCentered,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
            MouseFilter = Control.MouseFilterEnum.Ignore,
            SizeFlagsHorizontal = Control.SizeFlags.ShrinkCenter,
            SizeFlagsVertical = Control.SizeFlags.ShrinkCenter,
            Modulate = unlocked ? Colors.White : new Color(0.14f, 0.18f, 0.27f, 0.95f),
        };
    }

    public static TextureRect CreateWeaponSprite(uint weaponId, int widthPx = 48, int heightPx = 24)
    {
        return new TextureRect
        {
            Texture = UiIcons.Load(UiIcons.GetWeaponIconPath(weaponId)),
            CustomMinimumSize = new Vector2(widthPx, heightPx),
            ExpandMode = TextureRect.ExpandModeEnum.IgnoreSize,
            StretchMode = TextureRect.StretchModeEnum.KeepAspectCentered,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
            MouseFilter = Control.MouseFilterEnum.Ignore,
            SizeFlagsHorizontal = Control.SizeFlags.ShrinkCenter,
            SizeFlagsVertical = Control.SizeFlags.ShrinkCenter,
        };
    }
}
