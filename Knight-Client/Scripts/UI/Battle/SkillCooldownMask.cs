#nullable enable
using System;
using Godot;

namespace SepCore.UI.Battle;

/// <summary>
/// 主动技能圆形扇形冷却进度遮罩（顺时针扫过剩余冷却比例，就绪时自动隐藏）。
/// </summary>
public partial class SkillCooldownMask : Control
{
    private float _cooldownRatio;
    private string _remainingText = "";
    private Label? _label;

    public float CooldownRatio => _cooldownRatio;
    public string RemainingText => _remainingText;

    public override void _Ready()
    {
        MouseFilter = MouseFilterEnum.Ignore;
        SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);

        _label = new Label
        {
            MouseFilter = MouseFilterEnum.Ignore,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Center,
            Visible = false,
        };
        _label.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        _label.AddThemeFontSizeOverride("font_size", SepCore.UI.Common.UiPalette.FontBody);
        _label.AddThemeConstantOverride("outline_size", 4);
        _label.AddThemeColorOverride("font_outline_color", new Color(0.04f, 0.06f, 0.10f, 0.96f));
        _label.Modulate = new Color("fef08a");
        AddChild(_label);
        Visible = false;
    }

    public void SetCooldown(float ratio, string remainingText, bool isReady)
    {
        var clamped = isReady || !float.IsFinite(ratio) ? 0f : Math.Clamp(ratio, 0f, 1f);
        var nextText = isReady ? "" : remainingText;
        if (MathF.Abs(clamped - _cooldownRatio) < 0.002f && nextText == _remainingText && Visible == !isReady)
            return;

        _cooldownRatio = clamped;
        _remainingText = nextText;
        Visible = !isReady && clamped > 0f;

        if (_label != null)
        {
            _label.Text = nextText;
            _label.Visible = Visible && !string.IsNullOrEmpty(nextText);
        }

        QueueRedraw();
    }

    public override void _Draw()
    {
        if (!Visible || _cooldownRatio <= 0.001f)
            return;

        var center = Size * 0.5f;
        var radius = MathF.Min(Size.X, Size.Y) * 0.44f;
        if (radius <= 2f)
            return;

        var fillColor = new Color(0.05f, 0.08f, 0.14f, 0.72f);
        var sweepAngle = Mathf.Tau * Math.Clamp(_cooldownRatio, 0f, 1f);
        const float startAngle = -Mathf.Pi * 0.5f; // 12 o'clock, sweeping clockwise
        var segments = Math.Max(8, (int)MathF.Ceiling(32f * _cooldownRatio));

        if (_cooldownRatio >= 0.999f)
        {
            DrawCircle(center, radius, fillColor);
        }
        else
        {
            var pts = new Vector2[segments + 2];
            pts[0] = center;
            for (var i = 0; i <= segments; i++)
            {
                var angle = startAngle + sweepAngle * (i / (float)segments);
                pts[i + 1] = center + new Vector2(MathF.Cos(angle), MathF.Sin(angle)) * radius;
            }
            DrawColoredPolygon(pts, fillColor);
        }

        // Crisp progress rim along remaining sweep
        DrawArc(center, radius, startAngle, startAngle + sweepAngle, segments + 2, new Color(0.99f, 0.88f, 0.35f, 0.85f), 2.5f);
    }
}
