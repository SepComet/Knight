#nullable enable
using System;
using Godot;
using SepCore.UI.Common;

namespace SepCore.UI.Battle;

/// <summary>
/// HUD 右上角纯圆形半透 2D 网格小地图自绘控件（挂入 GameHUD.tscn 的唯一名 %MinimapCanvas）。
/// - 已探索房：实心角色配色方格；
/// - 当前房：高亮脉冲边框（门开启时青蓝，门锁定时琥珀橙） + 中心指示点；
/// - 已发现未进入邻接房：暗灰框 + 专属角色图标（Boss/商店/矿石/补给/传送门/精英）；
/// - 未发现节点：迷雾隐藏。
/// </summary>
public partial class DungeonMinimapControl : Control
{
    private DungeonMinimapModel _model = DungeonMinimapModel.Empty;
    private DungeonMinimapLayout _layout = DungeonMinimapLayout.Empty;
    private Vector2 _lastSize;
    private float _pulseTime;
    private bool _northIsPositiveY = true;
    private bool _doorOpen = true;
    private Texture2D? _circleBackdrop;

    public DungeonMinimapModel Model => _model;
    public DungeonMinimapLayout CurrentLayout => _layout;

    public bool NorthIsPositiveY
    {
        get => _northIsPositiveY;
        set
        {
            if (_northIsPositiveY == value)
                return;
            _northIsPositiveY = value;
            RebuildLayout();
        }
    }

    public override void _Ready()
    {
        MouseFilter = MouseFilterEnum.Ignore;
        TextureFilter = TextureFilterEnum.Nearest;
        _circleBackdrop = UiIcons.Load(UiIcons.MinimapCircleBgPath);
        RebuildLayout();
    }

    public void SetModel(DungeonMinimapModel? model)
    {
        _model = model ?? DungeonMinimapModel.Empty;
        RebuildLayout();
    }

    public void SetDoorOpen(bool doorOpen)
    {
        if (_doorOpen == doorOpen)
            return;
        _doorOpen = doorOpen;
        QueueRedraw();
    }

    public override void _Process(double delta)
    {
        if (!_model.HasLayout)
            return;

        if (_lastSize != Size)
            RebuildLayout();

        _pulseTime += (float)Math.Clamp(delta, 0.0, 0.1) * 4.5f;
        QueueRedraw();
    }

    private void RebuildLayout()
    {
        _lastSize = Size;
        var w = Size.X > 1f ? Size.X : CustomMinimumSize.X;
        var h = Size.Y > 1f ? Size.Y : CustomMinimumSize.Y;
        var pad = MathF.Round(MathF.Min(w, h) * 0.185f);
        _layout = DungeonMinimapLayoutCalculator.Build(_model, w, h, _northIsPositiveY, padding: pad);
        QueueRedraw();
    }

    public override void _Draw()
    {
        var bounds = new Rect2(Vector2.Zero, Size);
        if (bounds.Size.X <= 1f || bounds.Size.Y <= 1f)
            return;

        // 半透明圆形像素底盘（去除矩形外框）
        _circleBackdrop ??= UiIcons.Load(UiIcons.MinimapCircleBgPath);
        if (_circleBackdrop != null)
        {
            DrawTextureRect(_circleBackdrop, bounds, tile: false);
        }
        else
        {
            var center = bounds.GetCenter();
            var radius = MathF.Min(bounds.Size.X, bounds.Size.Y) * 0.5f - 1f;
            DrawCircle(center, radius, new Color(0.043f, 0.059f, 0.094f, 0.58f));
            DrawArc(center, radius, 0f, Mathf.Tau, 48, new Color(0.22f, 0.282f, 0.40f, 0.72f), 2f);
        }

        if (_layout.Cells.Count == 0)
            return;

        // 1. 先绘制连接走廊线段
        foreach (var corridor in _layout.Corridors)
        {
            var lineColor = corridor.BothVisited
                ? new Color(0.58f, 0.84f, 0.94f, 0.85f)
                : new Color(0.45f, 0.53f, 0.62f, 0.55f);
            DrawLine(corridor.Start, corridor.End, lineColor, corridor.BothVisited ? 3.2f : 2.2f);
        }

        // 2. 再绘制可见房间方格与角色图标（当前房脉冲色直接反馈门锁/开启状态）
        var pulse = 0.5f + 0.5f * MathF.Sin(_pulseTime);
        foreach (var cell in _layout.Cells)
        {
            var fill = new Color(cell.FillHex);
            var border = new Color(cell.BorderHex);

            if (cell.FogState == DungeonMinimapFogState.Discovered)
                fill.A = 0.62f;

            DrawRect(cell.Rect, fill);

            if (cell.FogState == DungeonMinimapFogState.Current)
            {
                var baseGlow = _doorOpen ? new Color(0.35f, 0.92f, 1.0f) : new Color(0.96f, 0.62f, 0.04f);
                var glow = new Color(baseGlow.R, baseGlow.G, baseGlow.B, 0.38f + 0.45f * pulse);
                DrawRect(cell.Rect.Grow(2f), glow, false, 2.0f);
                DrawRect(cell.Rect, _doorOpen ? border : new Color("fde047"), false, 2.0f);
            }
            else
            {
                DrawRect(cell.Rect, border, false, cell.FogState == DungeonMinimapFogState.Visited ? 1.5f : 1.2f);
            }

            DrawRoleIcon(cell.Rect, cell.Role, cell.FogState, new Color(cell.IconHex), pulse);
        }
    }

    private void DrawRoleIcon(
        Rect2 rect,
        DungeonRoomRole role,
        DungeonMinimapFogState fogState,
        Color iconColor,
        float pulse)
    {
        var c = rect.GetCenter();
        var r = MathF.Min(rect.Size.X, rect.Size.Y) * 0.28f;
        if (fogState == DungeonMinimapFogState.Discovered)
            iconColor.A = 0.92f;

        switch (role)
        {
            case DungeonRoomRole.Boss:
                // 红色菱形王冠/骷髅核心
                var crown = new[]
                {
                    c + new Vector2(-r, r * 0.65f),
                    c + new Vector2(-r, -r * 0.55f),
                    c + new Vector2(-r * 0.35f, 0f),
                    c + new Vector2(0f, -r * 0.95f),
                    c + new Vector2(r * 0.35f, 0f),
                    c + new Vector2(r, -r * 0.55f),
                    c + new Vector2(r, r * 0.65f),
                };
                DrawColoredPolygon(crown, iconColor);
                break;

            case DungeonRoomRole.Shop:
                // 金币圆章 + 中心竖杠
                DrawCircle(c, r * 0.95f, iconColor);
                DrawCircle(c, r * 0.52f, new Color(0.18f, 0.12f, 0.02f, 0.9f));
                DrawLine(c + new Vector2(0f, -r * 0.55f), c + new Vector2(0f, r * 0.55f), iconColor, 1.6f);
                break;

            case DungeonRoomRole.Ore:
                // 蓝/金晶簇菱形
                var gem = new[]
                {
                    c + new Vector2(0f, -r),
                    c + new Vector2(r * 0.85f, 0f),
                    c + new Vector2(0f, r),
                    c + new Vector2(-r * 0.85f, 0f),
                };
                DrawColoredPolygon(gem, iconColor);
                break;

            case DungeonRoomRole.Supply:
                // 宝箱矩形 + 中缝扣环
                var box = new Rect2(c.X - r * 0.9f, c.Y - r * 0.7f, r * 1.8f, r * 1.4f);
                DrawRect(box, iconColor);
                DrawLine(new Vector2(box.Position.X, c.Y), new Vector2(box.End.X, c.Y), new Color(0.06f, 0.16f, 0.12f), 1.4f);
                DrawRect(new Rect2(c.X - 1.5f, c.Y - 1.5f, 3f, 3f), new Color("fef08a"));
                break;

            case DungeonRoomRole.Portal:
                // 蓝紫双环传送门法阵
                DrawArc(c, r * (0.95f + 0.1f * pulse), 0f, Mathf.Tau, 16, iconColor, 1.8f);
                DrawCircle(c, r * 0.42f, iconColor.Lightened(0.25f));
                break;

            case DungeonRoomRole.Elite:
                // 橙色感叹号
                DrawLine(c + new Vector2(0f, -r * 0.9f), c + new Vector2(0f, r * 0.2f), iconColor, 2.2f);
                DrawCircle(c + new Vector2(0f, r * 0.72f), 1.4f, iconColor);
                break;

            case DungeonRoomRole.Start:
                // 起点小方点
                DrawCircle(c, r * 0.48f, iconColor);
                break;

            default:
                if (fogState == DungeonMinimapFogState.Current)
                    DrawCircle(c, r * 0.42f, new Color("f8fafc"));
                break;
        }
    }
}
