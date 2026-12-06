#nullable enable
using System;
using Godot;

namespace SepCore.UI.Common;

/// <summary>纯逻辑星级槽位快照（便于脱离场景树单元测试）。</summary>
public readonly record struct StarBarState(
    bool Unlocked,
    int FilledStars,
    int EmptyStars,
    int MaxStars)
{
    public bool IsMaxed => Unlocked && MaxStars > 0 && FilledStars >= MaxStars;
}

/// <summary>
/// 通用像素星级养成条组件：以实心金星/暗铁空槽表示等级，以像素挂锁图标表示未解锁，
/// 彻底替代“Lv.xx”与“(未解锁)”等说明性文本。
/// </summary>
public partial class StarLevelBar : HBoxContainer
{
    private int _iconSizePx = 20;
    private StarBarState _state;

    public StarBarState State => _state;

    public StarLevelBar()
    {
    }

    public StarLevelBar(int iconSizePx)
    {
        _iconSizePx = Math.Max(12, iconSizePx);
    }

    public static StarBarState ComputeState(int currentLevel, int maxLevel = 5, bool unlocked = true)
    {
        var clampedMax = Math.Clamp(maxLevel, 1, 5);
        if (!unlocked)
            return new StarBarState(Unlocked: false, FilledStars: 0, EmptyStars: clampedMax, MaxStars: clampedMax);

        var filled = Math.Clamp(currentLevel, 1, clampedMax);
        return new StarBarState(
            Unlocked: true,
            FilledStars: filled,
            EmptyStars: clampedMax - filled,
            MaxStars: clampedMax);
    }

    public void Render(int currentLevel, int maxLevel = 5, bool unlocked = true, int iconSizePx = 20)
    {
        _iconSizePx = Math.Max(12, iconSizePx);
        _state = ComputeState(currentLevel, maxLevel, unlocked);

        MouseFilter = MouseFilterEnum.Ignore;
        TextureFilter = TextureFilterEnum.Nearest;
        Alignment = AlignmentMode.Center;
        AddThemeConstantOverride("separation", _iconSizePx <= 14 ? 2 : 4);

        foreach (var child in GetChildren())
        {
            RemoveChild(child);
            child.QueueFree();
        }

        if (!_state.Unlocked)
        {
            var lockIcon = UiIcons.CreatePixelIcon(UiIcons.LockPath, _iconSizePx);
            AddChild(lockIcon);
            for (var i = 0; i < _state.MaxStars; i++)
            {
                var empty = UiIcons.CreatePixelIcon(UiIcons.StarEmptyPath, _iconSizePx - 2);
                empty.Modulate = new Color(1f, 1f, 1f, 0.55f);
                AddChild(empty);
            }
            return;
        }

        for (var i = 0; i < _state.MaxStars; i++)
        {
            var isFilled = i < _state.FilledStars;
            var star = UiIcons.CreatePixelIcon(
                isFilled ? UiIcons.StarFilledPath : UiIcons.StarEmptyPath,
                _iconSizePx);
            if (isFilled && _state.IsMaxed)
                star.Modulate = new Color(1.06f, 1.02f, 0.88f, 1f);
            AddChild(star);
        }
    }
}
